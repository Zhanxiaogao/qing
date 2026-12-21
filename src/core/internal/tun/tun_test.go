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
	// 写入一个已退出 PID 且路由表中实际已无残留（指定不存在的 LUID）的快照：
	// RecoverStaleRoutes 应静默清理死快照文件并返回 recovered=false, err=nil（不会误报普通权限提权提示）。
	b, _ := json.Marshal(map[string]any{
		"pid":           99999999,
		"interfaceName": "QingTUN_NonExistent_Test",
		"interfaceLuid": uint64(0x00ff00ff00ff00ff),
		"ipv4":          "198.18.0.1",
		"prefixLen":     16,
		"routes":        []string{"0.0.0.0/1", "128.0.0.0/1"},
	})
	if err := os.WriteFile(snapPath, b, 0o600); err != nil {
		t.Fatal(err)
	}
	recovered, err := RecoverStaleRoutes(snapPath)
	if err != nil {
		t.Fatalf("expected nil error for non-active stale snapshot, got: %v", err)
	}
	if recovered {
		t.Fatalf("expected recovered=false when routes are already absent from OS routing table")
	}
	if _, err := os.Stat(snapPath); !os.IsNotExist(err) {
		t.Fatalf("expected dead snapshot file removed after verification")
	}
}

func TestTUN_ConfigPatchPreservesFieldsAndEmbeddedWintun(t *testing.T) {
	cfg := DefaultConfig()
	dns := "9.9.9.9:53"
	v6 := false
	cidrs := []string{"10.0.0.0/8", "192.168.1.100"}
	cfg = cfg.ApplyPatch(ConfigPatch{
		DNSUpstream: &dns,
		IPv6Enabled: &v6,
		BypassCIDRs: &cidrs,
	})
	if cfg.DNSUpstream != "9.9.9.9:53" || cfg.IPv6Enabled {
		t.Fatalf("first patch not applied: %+v", cfg)
	}
	if len(cfg.BypassCIDRs) != 2 || cfg.BypassCIDRs[1] != "192.168.1.100/32" {
		t.Fatalf("CIDR normalization mismatch: %v", cfg.BypassCIDRs)
	}

	inc := []string{"curl.exe"}
	cfg = cfg.ApplyPatch(ConfigPatch{
		IncludeProcesses: &inc,
	})
	if cfg.DNSUpstream != "9.9.9.9:53" || cfg.IPv6Enabled || len(cfg.BypassCIDRs) != 2 {
		t.Fatalf("second patch clobbered existing fields: %+v", cfg)
	}

	if runtime.GOOS == "windows" {
		if !HasEmbeddedWintun() {
			t.Fatalf("expected embedded wintun.dll on Windows")
		}
		tmpDir := t.TempDir()
		t.Setenv("LOCALAPPDATA", tmpDir)
		dllPath, ok, err := EnsureWintunDLL()
		if err != nil || !ok || dllPath == "" {
			t.Fatalf("EnsureWintunDLL failed: path=%q ok=%v err=%v", dllPath, ok, err)
		}
		// 篡改释放后的 DLL 并验证 EnsureWintunDLL 能自动检测并自愈覆盖
		if err := os.WriteFile(dllPath, []byte("corrupted"), 0o644); err != nil {
			t.Fatal(err)
		}
		repairedPath, ok2, err2 := EnsureWintunDLL()
		if err2 != nil || !ok2 || repairedPath != dllPath {
			t.Fatalf("EnsureWintunDLL failed to heal tampered DLL: path=%q ok=%v err=%v", repairedPath, ok2, err2)
		}
	}
}
