//go:build !windows && !darwin

package sysops

import "testing"

// TestSysopsOtherStubContract 锁定 Linux 等非 Win/Mac 平台的桩降级契约：
// 不得 panic、修改类操作返回明确错误、只读查询返回零值/false，且 ProxyServerValue 原样透传。
func TestSysopsOtherStubContract(t *testing.T) {
	if err := InstallCert("/tmp/nonexistent-ca.crt"); err == nil {
		t.Fatal("InstallCert 在 Linux 桩上应返回不支持错误")
	}
	if err := UninstallCert("Qing CA"); err == nil {
		t.Fatal("UninstallCert 在 Linux 桩上应返回不支持错误")
	}
	st := CheckCertInstalled("/tmp/nonexistent-ca.crt")
	if st.Installed || st.Verified || st.Error == "" {
		t.Fatalf("CheckCertInstalled 桩返回异常: %+v", st)
	}
	if certs, err := ListQingRootCerts("Qing"); err != nil || len(certs) != 0 {
		t.Fatalf("ListQingRootCerts 桩应返回空切片与 nil error，实得 (%v, %v)", certs, err)
	}
	if n, err := DeleteRootCerts([]string{"deadbeef"}); n != 0 || err == nil {
		t.Fatalf("DeleteRootCerts 桩应返回 (0, err)，实得 (%d, %v)", n, err)
	}

	if err := SetSystemProxy("127.0.0.1:9000"); err == nil {
		t.Fatal("SetSystemProxy 在 Linux 桩上应返回不支持错误")
	}
	opts := ProxyOptions{Server: "127.0.0.1:9000", Socks: true, Rule: 2, Loopback: true}
	if err := SetSystemProxyEx(opts); err == nil {
		t.Fatal("SetSystemProxyEx 在 Linux 桩上应返回不支持错误")
	}
	if got := opts.ProxyServerValue(); got != "127.0.0.1:9000" {
		t.Fatalf("ProxyServerValue 桩应返回 Server 原值，实得 %q", got)
	}
	if err := ClearSystemProxy(); err == nil {
		t.Fatal("ClearSystemProxy 在 Linux 桩上应返回不支持错误")
	}
	if err := ResetLocalSystemProxy(); err == nil {
		t.Fatal("ResetLocalSystemProxy 在 Linux 桩上应返回不支持错误")
	}
	if err := ResetOwnedSystemProxy(9000); err == nil {
		t.Fatal("ResetOwnedSystemProxy 在 Linux 桩上应返回不支持错误")
	}
	if err := ResetOwnedSystemProxyFor("127.0.0.1", 9000); err == nil {
		t.Fatal("ResetOwnedSystemProxyFor 在 Linux 桩上应返回不支持错误")
	}
	if cleared, err := ResetOwnedWinINETProxyFor("127.0.0.1", 9000); cleared || err != nil {
		t.Fatalf("ResetOwnedWinINETProxyFor 桩应返回 (false, nil)，实得 (%v, %v)", cleared, err)
	}
	if err := ResetOwnedWinHTTPProxyFor("127.0.0.1", 9000); err == nil {
		t.Fatal("ResetOwnedWinHTTPProxyFor 在 Linux 桩上应返回不支持错误")
	}
	ResetOwnedWinHTTPProxyAsync("127.0.0.1", 9000)

	if SystemProxyPointsTo("127.0.0.1", 9000) {
		t.Fatal("SystemProxyPointsTo 在 Linux 桩上应返回 false")
	}
	if SystemProxyEnabled() {
		t.Fatal("SystemProxyEnabled 在 Linux 桩上应返回 false")
	}
	if got := SystemProxyServer(); got != "" {
		t.Fatalf("SystemProxyServer 在 Linux 桩上应返回空串，实得 %q", got)
	}
	if cleared, err := ClearOwnedSystemProxyExact("127.0.0.1:9000"); cleared || err != nil {
		t.Fatalf("ClearOwnedSystemProxyExact 桩应返回 (false, nil)，实得 (%v, %v)", cleared, err)
	}
}
