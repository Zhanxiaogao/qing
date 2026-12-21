//go:build !windows

package tun

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTUN_OtherPlatformStubContract 锁定非 Windows 平台（含 Linux/macOS）的 Wintun 桩降级契约：
// 不得误报管理员权限、打开设备/发现默认出接口/配置路由必须返回明确错误、恢复/关闭安全无副作用。
func TestTUN_OtherPlatformStubContract(t *testing.T) {
	if IsAdmin() {
		t.Fatal("非 Windows 桩的 IsAdmin 应返回 false")
	}
	if _, _, _, err := DiscoverDefaultOutbound(); err == nil {
		t.Fatal("DiscoverDefaultOutbound 在非 Windows 桩上应返回错误")
	}
	if fn := MakeOutboundControl(1, 0); fn != nil {
		t.Fatal("MakeOutboundControl 在非 Windows 桩上应返回 nil")
	}
	if dev, err := OpenWintunDevice("QingTUN"); dev != nil || err == nil {
		t.Fatalf("OpenWintunDevice 在非 Windows 桩上应返回 (nil, err)，实得 (%v, %v)", dev, err)
	}
	var stubDev WintunDevice
	if _, err := stubDev.Read(make([]byte, 16)); err == nil {
		t.Fatal("WintunDevice.Read 桩应返回错误")
	}
	if _, err := stubDev.Write([]byte("pkt")); err == nil {
		t.Fatal("WintunDevice.Write 桩应返回错误")
	}
	if err := stubDev.Close(); err != nil {
		t.Fatalf("WintunDevice.Close 桩不应报错: %v", err)
	}
	if err := ConfigureInterfaceAndRoutes("QingTUN", 0, DefaultConfig(), 1); err == nil {
		t.Fatal("ConfigureInterfaceAndRoutes 桩应返回错误")
	}
	if err := RestoreRoutes("QingTUN", "198.18.0.1", []string{"0.0.0.0/1"}); err != nil {
		t.Fatalf("RestoreRoutes 桩不应报错: %v", err)
	}

	snapPath := filepath.Join(t.TempDir(), "tun_route_snapshot.json")
	if err := os.WriteFile(snapPath, []byte(`{"pid":99999999}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if recovered, err := RecoverStaleRoutes(snapPath); recovered || err != nil {
		t.Fatalf("RecoverStaleRoutes 在非 Windows 桩上应返回 (false, nil)，实得 (%v, %v)", recovered, err)
	}
}
