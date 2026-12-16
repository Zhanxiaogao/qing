package tun

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
)

type memPacketDevice struct {
	ch     chan []byte
	closed chan struct{}
}

func newMemPacketDevice() *memPacketDevice {
	return &memPacketDevice{
		ch:     make(chan []byte, 16),
		closed: make(chan struct{}),
	}
}

func (m *memPacketDevice) Read(p []byte) (int, error) {
	select {
	case pkt := <-m.ch:
		return copy(p, pkt), nil
	case <-m.closed:
		return 0, io.EOF
	}
}

func (m *memPacketDevice) Write(p []byte) (int, error) {
	select {
	case <-m.closed:
		return 0, io.ErrClosedPipe
	default:
		return len(p), nil
	}
}

func (m *memPacketDevice) Close() error {
	select {
	case <-m.closed:
	default:
		close(m.closed)
	}
	return nil
}

func TestTUN_ProcessFilterAndSelfExempt(t *testing.T) {
	// 默认配置：始终豁免 qing.exe，其余放行抓取
	cfg := DefaultConfig()
	if !cfg.ShouldBypassProcess("qing.exe") || !cfg.ShouldBypassProcess("QING") {
		t.Fatalf("expected qing.exe always bypassed")
	}
	if cfg.ShouldBypassProcess("curl.exe") {
		t.Fatalf("expected curl.exe captured by default")
	}

	// 黑名单模式
	cfg.ExcludeProcesses = []string{"wechat.exe"}
	if !cfg.ShouldBypassProcess("WeChat.exe") || cfg.ShouldBypassProcess("chrome.exe") {
		t.Fatalf("exclude process filter mismatch")
	}

	// 白名单模式
	cfg.IncludeProcesses = []string{"curl.exe", "python"}
	if cfg.ShouldBypassProcess("curl.exe") || cfg.ShouldBypassProcess("python.exe") {
		t.Fatalf("include list processes should NOT be bypassed")
	}
	if !cfg.ShouldBypassProcess("chrome.exe") {
		t.Fatalf("non-included process should be bypassed")
	}
}

func TestTUN_VirtualDeviceLifecycle(t *testing.T) {
	dir := t.TempDir()
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := proxy.New("127.0.0.1:0", cm)
	ctrl := NewController(srv, filepath.Join(dir, "tun_route_snapshot.json"))

	dev := newMemPacketDevice()
	if err := ctrl.StartWithDevice(dev, DefaultConfig()); err != nil {
		t.Fatalf("StartWithDevice: %v", err)
	}
	st := ctrl.Status()
	if !st.Running || st.InterfaceName != "QingTUN" {
		t.Fatalf("unexpected running status: %+v", st)
	}
	if err := ctrl.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if ctrl.Status().Running {
		t.Fatalf("expected Running=false after Stop")
	}
}

func TestTUN_StaleRouteSnapshotRecovery(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("RecoverStaleRoutes 仅在 Windows 平台执行真实路由快照恢复")
	}
	dir := t.TempDir()
	snapPath := filepath.Join(dir, "tun_route_snapshot.json")
	// 写入一个已退出 PID 的模拟崩溃快照
	b, _ := json.Marshal(map[string]any{
		"pid":           99999999,
		"interfaceName": "QingTUN_NonExistent_Test",
		"ipv4":          "198.18.0.1",
		"prefixLen":     16,
		"routes":        []string{"0.0.0.0/1", "128.0.0.0/1"},
	})
	if err := os.WriteFile(snapPath, b, 0o600); err != nil {
		t.Fatal(err)
	}
	recovered, _ := RecoverStaleRoutes(snapPath)
	if !recovered {
		t.Fatalf("expected RecoverStaleRoutes=true for dead PID snapshot")
	}
	if _, err := os.Stat(snapPath); !os.IsNotExist(err) {
		t.Fatalf("expected stale snapshot file removed after recovery")
	}
}
