package uisrv

// 镜像三组策略（Host头 / SNI / 证书CN）的 API 层测试 。
//
// 为什么要这组：
// 内核侧已有 Decide/Validate（proxy/mirror.go + mirror_test.go），
// 但「API 能否正确往返这三个字段」与「保存前是否拒绝非法组合」是另一层 ——
// 少了这层，界面上配了策略也可能在保存时被静默丢掉，或非法值被写进磁盘。
//
// 与 ext_test.go 的分工：那边测通用契约（闸门 / 整包校验 / 局部更新），
// 这里只测镜像策略这三个新字段。

import (
	"net/http"
	"strings"
	"testing"

	"qing/core/internal/proxy"
)

// 三策略能原样往返（PUT 进去，GET 读回来值一致）。
func TestInterceptors_MirrorPolicyRoundTrip(t *testing.T) {
	srv := newTestServerWithProxy(t)

	body := `{"rules":[{
		"id":"m1","kind":"mirror","enabled":true,
		"filter":"~d mirror.example.com","target":"https://mirror.local:8443/base",
		"headerHost":"preserve","sni":"connect","certCN":"preserve"
	}]}`
	code, resp := itcPut(t, srv, body)
	if code != http.StatusOK {
		t.Fatalf("PUT = %d，期望 200，body=%s", code, resp)
	}

	_, rules := itcGet(t, srv)
	if len(rules) != 1 {
		t.Fatalf("规则数 = %d，期望 1", len(rules))
	}
	r := rules[0]
	if r.HeaderHost != "preserve" {
		t.Errorf("HeaderHost = %q，期望 preserve", r.HeaderHost)
	}
	if r.SNI != "connect" {
		t.Errorf("SNI = %q，期望 connect", r.SNI)
	}
	if r.CertCN != "preserve" {
		t.Errorf("CertCN = %q，期望 preserve", r.CertCN)
	}
	if r.Target != "https://mirror.local:8443/base" {
		t.Errorf("Target = %q", r.Target)
	}
}

// 证书CN 配成 connect/mirror 必须在保存前被拒
// （否则就是「配了永不生效」的开关 —— 那比拒绝保存更糟）。
func TestInterceptors_MirrorCertCNRejected(t *testing.T) {
	for _, v := range []string{"connect", "mirror"} {
		t.Run(v, func(t *testing.T) {
			srv := newTestServerWithProxy(t)
			body := `{"rules":[{
				"id":"m1","kind":"mirror","enabled":true,
				"filter":"~d a.com","target":"https://mirror.local",
				"certCN":"` + v + `"
			}]}`
			code, resp := itcPut(t, srv, body)
			if code != http.StatusBadRequest {
				t.Errorf("certCN=%q 应被拒绝(400)，实际 %d，body=%s", v, code, resp)
			}
			if !strings.Contains(resp, "证书CN") {
				t.Errorf("错误信息应说明是证书CN 的问题，实际：%s", resp)
			}
		})
	}
}

// Host/SNI 三个取值都应被接受。
func TestInterceptors_MirrorPolicyAllValuesAccepted(t *testing.T) {
	for _, v := range []string{"preserve", "connect", "mirror"} {
		t.Run(v, func(t *testing.T) {
			srv := newTestServerWithProxy(t)
			body := `{"rules":[{
				"id":"m1","kind":"mirror","enabled":true,
				"filter":"~d a.com","target":"https://mirror.local",
				"headerHost":"` + v + `","sni":"` + v + `","certCN":"preserve"
			}]}`
			code, resp := itcPut(t, srv, body)
			if code != http.StatusOK {
				t.Errorf("headerHost=sni=%q 应被接受(200)，实际 %d，body=%s", v, code, resp)
			}
		})
	}
}

// 老规则没有这三个字段时也必须能保存（向后兼容）。
func TestInterceptors_MirrorPolicyOmittedOK(t *testing.T) {
	srv := newTestServerWithProxy(t)
	body := `{"rules":[{"id":"m1","kind":"mirror","enabled":true,
		"filter":"~d a.com","target":"http://mirror.local"}]}`
	code, resp := itcPut(t, srv, body)
	if code != http.StatusOK {
		t.Fatalf("不填策略应可保存，实际 %d，body=%s", code, resp)
	}
	_, rules := itcGet(t, srv)
	if len(rules) != 1 {
		t.Fatalf("规则数 = %d", len(rules))
	}
	// 空值保持空；收敛为默认值是内核侧 normalize 的职责，不在存储层偷偷写值
	if rules[0].HeaderHost != "" || rules[0].SNI != "" || rules[0].CertCN != "" {
		t.Errorf("未配置时三字段应为空，实际 hh=%q sni=%q cn=%q",
			rules[0].HeaderHost, rules[0].SNI, rules[0].CertCN)
	}
}

// 非法取值（拼错）应被拒绝，而不是被静默收敛成默认值。
func TestInterceptors_MirrorPolicyInvalidValueRejected(t *testing.T) {
	srv := newTestServerWithProxy(t)
	body := `{"rules":[{
		"id":"m1","kind":"mirror","enabled":true,
		"filter":"~d a.com","target":"https://mirror.local",
		"headerHost":"bogus"
	}]}`
	code, resp := itcPut(t, srv, body)
	if code != http.StatusBadRequest {
		t.Errorf("headerHost=bogus 应被拒绝(400)，实际 %d，body=%s", code, resp)
	}
}

// 脚本规则的这三个字段应被忽略（它们只对镜像有意义）。
func TestInterceptors_ScriptIgnoresMirrorPolicy(t *testing.T) {
	srv := newTestServerWithProxy(t)
	body := `{"rules":[{
		"id":"s1","kind":"script","enabled":true,
		"filter":"~d a.com","script":"C:\\x.py",
		"headerHost":"bogus","sni":"bogus","certCN":"bogus"
	}]}`
	code, resp := itcPut(t, srv, body)
	if code != http.StatusOK {
		t.Errorf("脚本规则不该因镜像策略字段被拒，实际 %d，body=%s", code, resp)
	}
	_ = proxy.ExtKindScript
}
