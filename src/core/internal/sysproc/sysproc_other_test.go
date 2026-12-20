//go:build !windows && !darwin

package sysproc

import "testing"

// TestSysprocOtherStubContract 锁定 Linux 等非 Win/Mac 平台的进程与图标查询桩契约：
// 全部调用必须零 panic 且返回空值，让上层 UI/API 自然退化。
func TestSysprocOtherStubContract(t *testing.T) {
	if name, path := InfoByLocalPort(9000); name != "" || path != "" {
		t.Fatalf("InfoByLocalPort 桩应返回空值，实得 (%q, %q)", name, path)
	}
	if name := NameByLocalPort(9000); name != "" {
		t.Fatalf("NameByLocalPort 桩应返回空串，实得 %q", name)
	}
	RegisterApp("qing-linux-test", "/usr/bin/qing")
	if got := AppPath("qing-linux-test"); got != "" {
		t.Fatalf("AppPath 桩应返回空串，实得 %q", got)
	}
	if icon := AppIconByName("qing-linux-test"); icon != nil {
		t.Fatalf("AppIconByName 桩应返回 nil，实得 len=%d", len(icon))
	}
	if icon := ResolveAppIcon("qing-linux-test"); icon != nil {
		t.Fatalf("ResolveAppIcon 桩应返回 nil，实得 len=%d", len(icon))
	}
}
