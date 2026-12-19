//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"testing"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
)

// 工单 #9 的可测接缝：启动配置装载（mac-parity KNOWN-ISSUES #3）。
//
// desktop-mac 此前漏调 srv.LoadBreakpoints（三个壳里只有 Windows cmd/desktop
// 调），断点窗口在 mac 上会拿到空配置——「启用断点」总开关与既有规则全部丢失。
// 该缺口是接线疏漏（静默失败、无任何报错），回归 prone，故以公开行为面锁定：
// loadStartupConfigs(srv) 跑完后，srv.Breakpoints 必须是磁盘配置的内容。
//
// 测试隔离：QING_CONFIG_DIR 与证书目录都指向临时目录，读写不触碰真实用户配置
// （breakpoints.json 与 CA 同目录——proxy.Server.breakpointsFilePath 的既有约定）。
func TestLoadStartupConfigsLoadsBreakpoints(t *testing.T) {
	t.Setenv("QING_CONFIG_DIR", t.TempDir())
	certDir := t.TempDir()
	cm, err := certmgr.NewManager(certDir)
	if err != nil {
		t.Fatalf("构造证书管理器失败: %v", err)
	}
	// 磁盘上预置一份断点配置：总开关开 + 1 条启用规则（schema 对齐
	// proxy.BreakpointStore 的 json tag）。
	bpJSON := `{"enabled":true,"items":[{"id":"b1","name":"测试断点","enabled":true,"method":"","urlPattern":"example.com"}]}`
	if err := os.WriteFile(filepath.Join(certDir, "breakpoints.json"), []byte(bpJSON), 0o600); err != nil {
		t.Fatalf("写断点配置失败: %v", err)
	}

	srv := proxy.New("127.0.0.1:0", cm)
	loadStartupConfigs(srv)

	st := srv.Breakpoints()
	if st == nil {
		t.Fatal("srv.Breakpoints() 为 nil（loadStartupConfigs 未装载断点配置）")
	}
	if !st.Enabled {
		t.Error("断点总开关 = false，磁盘配置的 enabled:true 未被载入（KNOWN-ISSUES #3 回归）")
	}
	if len(st.Items) != 1 || st.Items[0] == nil || st.Items[0].ID != "b1" {
		t.Errorf("断点条目未正确载入：want 1 条(id=b1)，got %v", st.Items)
	}
}

// 空配置目录（无 breakpoints.json）静默返回空配置、不报错不 panic——与
// Windows 壳「文件不存在时静默返回空配置」语义一致（LoadBreakpoints 内部行为，
// 这里锁定 mac 壳经过 loadStartupConfigs 后同样不炸）。
func TestLoadStartupConfigsEmptyConfigDirOK(t *testing.T) {
	t.Setenv("QING_CONFIG_DIR", t.TempDir())
	certDir := t.TempDir()
	cm, err := certmgr.NewManager(certDir)
	if err != nil {
		t.Fatalf("构造证书管理器失败: %v", err)
	}
	srv := proxy.New("127.0.0.1:0", cm)
	loadStartupConfigs(srv)
	st := srv.Breakpoints()
	if st == nil {
		t.Fatal("srv.Breakpoints() 为 nil")
	}
	if st.Enabled || len(st.Items) != 0 {
		t.Errorf("空目录应得到空配置：enabled=%v items=%d", st.Enabled, len(st.Items))
	}
}

func TestLocalAPIAddr(t *testing.T) {
	if got := localAPIAddr(":9001"); got != "127.0.0.1:9001" {
		t.Errorf("localAPIAddr(:9001) = %q", got)
	}
	if got := localAPIAddr("0.0.0.0:9001"); got != "127.0.0.1:9001" {
		t.Errorf("localAPIAddr(0.0.0.0:9001) = %q", got)
	}
	if got := localAPIAddr("127.0.0.1:9201"); got != "127.0.0.1:9201" {
		t.Errorf("localAPIAddr(127.0.0.1:9201) = %q", got)
	}
}
