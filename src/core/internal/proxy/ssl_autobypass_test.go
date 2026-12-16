package proxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"golang.org/x/net/http2"

	"qing/core/internal/certmgr"
)

func TestSSLProxying_AutoBypassEnabledDefaultAndOverride(t *testing.T) {
	var nilCfg *SSLProxyingConfig
	if nilCfg.AutoBypassEnabled() {
		t.Fatal("nil 配置应默认关闭自动绕行")
	}
	if nilCfg.AutoBypassSilentPinEnabled() {
		t.Fatal("nil 配置应默认关闭静默断连检测")
	}

	// 旧版 JSON 不含 autoBypassOnFail / autoBypassSilentPin 字段时，默认全部关闭。
	var legacy SSLProxyingConfig
	if err := json.Unmarshal([]byte(`{"profiles":[{"id":"p1","name":"all","rules":["*"],"mode":"include"}],"index":0,"isEnabled":true}`), &legacy); err != nil {
		t.Fatalf("unmarshal legacy: %v", err)
	}
	if legacy.AutoBypassEnabled() || legacy.AutoBypassSilentPinEnabled() {
		t.Fatal("旧配置缺少自动绕行字段时应默认关闭")
	}

	def := DefaultSSLProxyingConfig()
	if def.AutoBypassEnabled() {
		t.Fatal("DefaultSSLProxyingConfig 应默认关闭自动绕行")
	}
	if def.AutoBypassSilentPinEnabled() {
		t.Fatal("DefaultSSLProxyingConfig 应默认关闭静默断连检测")
	}

	on := true
	silentOn := true
	def.AutoBypassOnFail = &on
	def.AutoBypassSilentPin = &silentOn
	if !def.AutoBypassEnabled() || !def.AutoBypassSilentPinEnabled() {
		t.Fatal("显式设置为 true 时应返回 true")
	}

	// 验证 Server.SetSSLProxying 深拷贝指针，防止调用方后续改写影响内核快照。
	s := New("127.0.0.1:0", nil)
	s.SetDevicesPathForTest(filepath.Join(t.TempDir(), "devices.json"))
	if s.AutoBypassEnabled() {
		t.Fatal("未下发配置时 Server.AutoBypassEnabled 应默认 false")
	}
	s.SetSSLProxying(&def)
	if !s.AutoBypassEnabled() || !s.AutoBypassSilentPinEnabled() {
		t.Fatal("下发 true 后 Server 开关应生效")
	}
	on = false
	silentOn = false
	if !s.AutoBypassEnabled() || !s.AutoBypassSilentPinEnabled() {
		t.Fatal("修改调用方指针不应影响内核已保存配置")
	}

	// 关闭总开关时自动清空临时绕行表与强制解密保护。
	if !s.RecordTLSFailure("clear-on-off.test", errors.New("remote error: tls: bad certificate"), true) {
		t.Fatal("开启状态下证书告警应入表")
	}
	off := false
	def.AutoBypassOnFail = &off
	s.SetSSLProxying(&def)
	if len(s.AutoBypassList()) != 0 {
		t.Fatalf("关闭总开关后应立即清空临时绕行表，实际 %d 条", len(s.AutoBypassList()))
	}
}

func TestAutoBypass_CertRejectionImmediate(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{io.EOF, false},
		{errors.New("read tcp: connection reset by peer"), false},
		{errors.New("remote error: tls: bad certificate"), true},
		{errors.New("remote error: tls: unknown certificate authority"), true},
		{errors.New("tls: UNKNOWN CA"), true},
		{errors.New("remote error: tls: certificate unknown"), true},
		{errors.New("remote error: tls: certificate expired"), true},
		{errors.New("remote error: tls: expired certificate"), true},
		{errors.New("remote error: tls: certificate revoked"), true},
		{errors.New("remote error: tls: certificate required"), true},
		// 非纯证书校验错误不得触发立即绕行
		{errors.New("remote error: tls: bad record mac"), false},
		{errors.New("remote error: tls: access denied"), false},
		{errors.New("remote error: tls: insufficient security"), false},
		{errors.New("remote error: tls: decrypt error"), false},
	}
	for _, tc := range cases {
		if got := isCertRejectionErr(tc.err); got != tc.want {
			t.Errorf("isCertRejectionErr(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}

	noReqCases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{io.EOF, false},
		{io.ErrUnexpectedEOF, false},
		{errors.New("read tcp 127.0.0.1:12345: connection reset by peer"), false},
		{errors.New("wsarecv: An existing connection was forcibly closed by the remote host."), false},
		{errors.New("write tcp: broken pipe"), false},
		{errors.New("remote error: tls: bad record mac"), false},
		{errors.New("remote error: tls: certificate required"), true},
		{errors.New("i/o timeout"), false},
	}
	for _, tc := range noReqCases {
		if got := isTLS13NoReqCertReject(tc.err); got != tc.want {
			t.Errorf("isTLS13NoReqCertReject(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}

	st := newAutoBypassStore()
	added := st.RecordTLSFailure("AppStore.Example.COM:443", errors.New("remote error: tls: bad certificate"), true)
	if !added {
		t.Fatal("证书拒认错误第 1 次应立即加入临时绕行表")
	}
	// MatchAutoBypass 只读不递增计数
	if e, ok := st.MatchAutoBypass("appstore.example.com:443"); !ok || e.BypassCount != 0 {
		t.Fatalf("MatchAutoBypass 应命中且不递增计数，实际 ok=%v entry=%+v", ok, e)
	}
	entry, ok := st.IsAutoBypassed("appstore.example.com:443")
	if !ok {
		t.Fatal("规范化后的域名应命中临时绕行表")
	}
	if entry.Host != "appstore.example.com" {
		t.Fatalf("Host = %q, want appstore.example.com", entry.Host)
	}
	if entry.Reason != "bad certificate" {
		t.Fatalf("Reason = %q, want bad certificate", entry.Reason)
	}
	if entry.HitCount != 1 || entry.BypassCount != 1 {
		t.Fatalf("HitCount=%d BypassCount=%d, want 1/1", entry.HitCount, entry.BypassCount)
	}
}

func TestAutoBypass_SilentStrikesRequireThreeInWindow(t *testing.T) {
	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	st := newAutoBypassStore()
	st.nowFn = func() time.Time { return now }

	// 1 秒内并发爆发 5 次 0 字节断连应合并为同一波次，绝不误触绕行。
	for i := 0; i < 5; i++ {
		now = now.Add(50 * time.Millisecond)
		if added, _ := st.recordFailureDevice("devA", "", "burst.test:443", io.EOF, false, false); added {
			t.Fatalf("1 秒内第 %d 条并发断连不应直接入表", i+1)
		}
	}
	if len(st.AutoBypassList()) != 0 {
		t.Fatalf("单波并发断连不应入表，实际: %+v", st.AutoBypassList())
	}

	// 无 TLS Alert 的静默断连：1~2 个独立波次绝不入表
	now = time.Date(2026, 5, 1, 10, 5, 0, 0, time.UTC)
	if added, _ := st.recordFailureDevice("devA", "", "flaky.test:443", io.EOF, false, false); added {
		t.Fatal("第 1 波静默断连不应加入临时绕行表")
	}
	now = now.Add(2 * time.Second)
	if added, _ := st.recordFailureDevice("devA", "", "flaky.test:443", errors.New("read: connection reset by peer"), false, false); added {
		t.Fatal("第 2 波静默断连不应加入临时绕行表")
	}
	if list := st.AutoBypassList(); len(list) != 0 {
		t.Fatalf("2 波静默断连不应产生条目，实际: %+v", list)
	}

	// 第 3 波（15 秒短窗内、距上一波 >= 1 秒）才升级为临时绕行，来源标为 silent_pin
	now = now.Add(2 * time.Second)
	if added, _ := st.recordFailureDevice("devA", "", "flaky.test:443", errors.New("write: broken pipe"), false, false); !added {
		t.Fatal("15 秒内第 3 波静默断连应加入临时绕行表")
	}
	e, ok := st.matchDevice("devA", "flaky.test")
	if !ok || e.TriggerKind != AutoBypassTriggerSilentPin {
		t.Fatalf("应命中 silent_pin 条目，实际 ok=%v entry=%+v", ok, e)
	}
	if strings.Contains(e.Reason, "certificate") {
		t.Fatalf("静默断连不应被描述成证书告警：%q", e.Reason)
	}

	// 次数被窗口摊开时永不累计到阈值
	now = time.Date(2026, 5, 1, 11, 0, 0, 0, time.UTC)
	st2 := newAutoBypassStore()
	st2.nowFn = func() time.Time { return now }
	for i := 0; i < 4; i++ {
		now = now.Add(16 * time.Second)
		if added, _ := st2.recordFailureDevice("devA", "", "slow.test", io.EOF, false, false); added {
			t.Fatalf("间隔超过 15 秒的第 %d 波静默断连不应入表", i+1)
		}
	}
	if len(st2.AutoBypassList()) != 0 {
		t.Fatalf("窗口外的失败不应产生条目，实际: %+v", st2.AutoBypassList())
	}
}

func TestAutoBypass_ParentPromotionAndPublicSuffixSkip(t *testing.T) {
	// 1) 父域提取与公共多租户/CDN 后缀排除
	extractCases := []struct {
		host string
		want string
	}{
		{"a1.mzstatic.com", "mzstatic.com"},
		{"p12-buy.itunes.apple.com:443", "itunes.apple.com"},
		{"mzstatic.com", ""},
		{"*.mzstatic.com", ""},
		{"127.0.0.1", ""},
		{"[::1]:443", ""},
		{"foo.com.cn", ""},
		{"a.foo.com.cn", "foo.com.cn"},
		{"foo.github.io", ""},
		{"raw.githubusercontent.com", ""},
		{"d1234.cloudfront.net", ""},
		{"bucket1.s3.amazonaws.com", ""},
		{"cdn1.azureedge.net", ""},
		{"a1.akamaized.net", ""},
		{"a1.fastly.net", ""},
		{"demo.workers.dev", ""},
		{"site.pages.dev", ""},
		{"site.netlify.app", ""},
		{"app.vercel.app", ""},
		{"app.herokuapp.com", ""},
		{"storage.googleapis.com", ""},
		{"demo.appspot.com", ""},
		{"b1.oss-cn-hangzhou.aliyuncs.com", ""},
		{"b1.cos.ap-guangzhou.myqcloud.com", ""},
		{"img1.qiniucdn.com", ""},
		{"p1.byteimg.com", ""},
		{"a1.cloudflare.com", ""},
		{"a1.akamaiedge.net", ""},
	}
	for _, tc := range extractCases {
		if got := extractAutoBypassParent(tc.host); got != tc.want {
			t.Errorf("extractAutoBypassParent(%q) = %q, want %q", tc.host, got, tc.want)
		}
	}

	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	st := newAutoBypassStore()
	st.nowFn = func() time.Time { return now }
	badCert := errors.New("remote error: tls: bad certificate")

	// 2) 默认关闭：同父域 3 个不同子域都被证书拒认也不晋升通配符
	st.recordFailureDevice("devA", "", "a1.mzstatic.com", badCert, true, false)
	st.recordFailureDevice("devA", "", "a2.mzstatic.com", badCert, true, false)
	st.recordFailureDevice("devA", "", "a4.mzstatic.com", badCert, true, false)
	if _, ok := st.matchDevice("devA", "a3.mzstatic.com"); ok {
		t.Fatal("开关未显式开启时不应晋升 *.mzstatic.com")
	}

	// 3) 显式开启后：同一子域重复失败不计数
	st.recordFailureDevice("devA", "", "b1.mzstatic.com", badCert, true, true)
	now = now.Add(5 * time.Second)
	st.recordFailureDevice("devA", "", "b1.mzstatic.com", badCert, true, true)
	if _, ok := st.matchDevice("devA", "b3.mzstatic.com"); ok {
		t.Fatal("同一子域重复失败不应晋升 *.mzstatic.com")
	}

	// 4) 60s 内第 3 个不同子域失败 → 自动写入 *.mzstatic.com（阈值 3，防误伤整棵子域树）
	now = now.Add(10 * time.Second)
	st.recordFailureDevice("devA", "", "b2.mzstatic.com", badCert, true, true)
	if _, ok := st.matchDevice("devA", "b3.mzstatic.com"); ok {
		t.Fatal("同父域仅 2 个不同子域拒认时不应晋升 *.mzstatic.com")
	}
	now = now.Add(5 * time.Second)
	st.recordFailureDevice("devA", "", "b4.mzstatic.com", badCert, true, true)
	matched, ok := st.isAutoBypassedDevice("devA", "b3.mzstatic.com")
	if !ok {
		t.Fatal("同父域 3 个不同子域拒认后，兄弟子域应命中 *.mzstatic.com")
	}
	if matched.Host != "*.mzstatic.com" || matched.BypassCount != 1 {
		t.Fatalf("应命中 *.mzstatic.com 且 BypassCount=1，实际: %+v", matched)
	}
	if matched.TriggerKind != AutoBypassTriggerParentWildcard {
		t.Fatalf("父域通配条目 TriggerKind = %q，want %q", matched.TriggerKind, AutoBypassTriggerParentWildcard)
	}
	if !strings.Contains(matched.Reason, "同父域多子域") {
		t.Fatalf("父域通配条目原因异常: %q", matched.Reason)
	}
	// 设备隔离：另一台设备不受这台设备的父域联动影响
	if _, ok := st.matchDevice("devB", "b3.mzstatic.com"); ok {
		t.Fatal("父域联动条目不得跨设备生效")
	}

	// 5) silent_pin 不参与父域联动（只有明确证书告警才算证据）
	st.recordFailureDevice("devA", "", "s1.cdnvendor.test", io.EOF, false, true)
	st.recordFailureDevice("devA", "", "s2.cdnvendor.test", io.EOF, false, true)
	st.recordFailureDevice("devA", "", "s4.cdnvendor.test", io.EOF, false, true)
	if _, ok := st.matchDevice("devA", "s3.cdnvendor.test"); ok {
		t.Fatal("静默断连不应晋升父域通配符")
	}

	// 6) 公共多租户后缀即使 ≥2 不同子域失败也绝不晋升通配符
	st.recordFailureDevice("devA", "", "d1.cloudfront.net", badCert, true, true)
	st.recordFailureDevice("devA", "", "d2.cloudfront.net", badCert, true, true)
	if _, ok := st.matchDevice("devA", "d3.cloudfront.net"); ok {
		t.Fatal("公共多租户后缀 cloudfront.net 不得晋升 *.cloudfront.net")
	}

	// 7) 超过 60s 窗口的不同子域不联动晋升
	st.recordFailureDevice("devA", "", "p1.itunes.apple.com", badCert, true, true)
	now = now.Add(65 * time.Second)
	st.recordFailureDevice("devA", "", "p2.itunes.apple.com", badCert, true, true)
	if _, ok := st.matchDevice("devA", "p3.itunes.apple.com"); ok {
		t.Fatal("超过 60s 窗口的 2 个子域不应晋升 *.itunes.apple.com")
	}

	// 8) 传兄弟子域可直接移出命中的 *.mzstatic.com
	removed, ok := st.removeMatchingDevice("devA", "b9.mzstatic.com:443", true)
	if !ok || removed != "*.mzstatic.com" {
		t.Fatalf("removeMatchingDevice(b9.mzstatic.com) = (%q, %v), want (*.mzstatic.com, true)", removed, ok)
	}
	if _, still := st.matchDevice("devA", "b3.mzstatic.com"); still {
		t.Fatal("移出 *.mzstatic.com 后兄弟子域不应再命中")
	}
}

func TestAutoBypass_RemoveAutoBypassMatchingClearsExactAndWildcard(t *testing.T) {
	s := newAutoBypassTestServer(t, nil)
	cfg := DefaultSSLProxyingConfig()
	on := true
	cfg.AutoBypassOnFail = &on
	cfg.AutoBypassPromoteParent = &on
	s.SetSSLProxying(&cfg)
	badCert := errors.New("remote error: tls: bad certificate")

	dev := s.AutoBypassDeviceIDForIP("192.0.2.11")
	other := s.AutoBypassDeviceIDForIP("192.0.2.12")
	s.RecordTLSFailureDevice(dev, "s1.vendor.test", badCert, true)
	s.RecordTLSFailureDevice(dev, "s2.vendor.test", badCert, true)
	s.RecordTLSFailureDevice(dev, "sx.vendor.test", badCert, true)

	// 此时 s1.vendor.test 既有精确项又有 *.vendor.test（第 3 个不同子域触发父域联动）
	if _, ok := s.MatchAutoBypassDevice(dev, "s3.vendor.test"); !ok {
		t.Fatal("应已晋升 *.vendor.test")
	}
	if _, ok := s.MatchAutoBypassDevice(other, "s3.vendor.test"); ok {
		t.Fatal("父域联动不得跨设备生效")
	}
	removed, ok := s.RemoveAutoBypassMatchingDevice(dev, "s1.vendor.test")
	if !ok || removed != "s1.vendor.test" {
		t.Fatalf("RemoveAutoBypassMatchingDevice = (%q, %v), want (s1.vendor.test, true)", removed, ok)
	}
	// 移出后 s1.vendor.test 必须立即不再命中绕行（连同 *.vendor.test 一并移出）
	if _, still := s.MatchAutoBypassDevice(dev, "s1.vendor.test"); still {
		t.Fatal("移除后 s1.vendor.test 仍命中绕行")
	}
	if _, still := s.MatchAutoBypassDevice(dev, "s3.vendor.test"); still {
		t.Fatal("连带移出 *.vendor.test 后 s3.vendor.test 不应再命中绕行")
	}
}

func TestAutoBypass_DisabledRemoveClearAndOrder(t *testing.T) {
	s := newAutoBypassTestServer(t, nil)
	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	s.autoBypass.nowFn = func() time.Time { return now }

	// 关闭开关时不允许加入
	cfg := DefaultSSLProxyingConfig()
	off := false
	cfg.AutoBypassOnFail = &off
	s.SetSSLProxying(&cfg)
	if s.RecordTLSFailure("disabled.test", errors.New("remote error: tls: bad certificate"), true) {
		t.Fatal("关闭 AutoBypassOnFail 后不应加入临时绕行表")
	}
	if len(s.AutoBypassList()) != 0 {
		t.Fatalf("关闭开关后列表应为空，实际 %d", len(s.AutoBypassList()))
	}

	// 重新开启开关
	on := true
	cfg.AutoBypassOnFail = &on
	s.SetSSLProxying(&cfg)

	s.RecordTLSFailure("a.test", errors.New("remote error: tls: bad certificate"), true)
	now = now.Add(time.Second)
	s.RecordTLSFailure("b.test", errors.New("remote error: tls: unknown ca"), true)
	now = now.Add(time.Second)
	s.RecordTLSFailure("c.test", errors.New("remote error: tls: certificate unknown"), true)

	list := s.AutoBypassList()
	if len(list) != 3 || list[0].Host != "c.test" || list[1].Host != "b.test" || list[2].Host != "a.test" {
		t.Fatalf("列表应按 LastAt 倒序，实际: %+v", list)
	}

	// 命中 a.test 后其 LastAt 最新，应排到最前
	now = now.Add(5 * time.Second)
	if _, ok := s.IsAutoBypassed("a.test"); !ok {
		t.Fatal("a.test 应命中")
	}
	list = s.AutoBypassList()
	if list[0].Host != "a.test" || list[0].BypassCount != 1 {
		t.Fatalf("命中后 a.test 应排第一且 BypassCount=1，实际: %+v", list[0])
	}

	// 单条移除
	if !s.RemoveAutoBypass("B.TEST:443") {
		t.Fatal("移除 b.test 应返回 true")
	}
	if s.RemoveAutoBypass("b.test") {
		t.Fatal("重复移除 b.test 应返回 false")
	}
	if len(s.AutoBypassList()) != 2 {
		t.Fatalf("移除后应剩 2 条，实际 %d", len(s.AutoBypassList()))
	}

	// 清空全部
	if cleared := s.ClearAutoBypass(); cleared != 2 {
		t.Fatalf("ClearAutoBypass 返回 %d, want 2", cleared)
	}
	if len(s.AutoBypassList()) != 0 {
		t.Fatalf("清空后应为 0 条，实际 %d", len(s.AutoBypassList()))
	}
}

func TestAutoBypass_ConcurrentRace(t *testing.T) {
	s := newAutoBypassTestServer(t, nil)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			host := fmt.Sprintf("svc-%d.vendor.test:443", id%4)
			for j := 0; j < 50; j++ {
				s.RecordTLSFailure(host, errors.New("remote error: tls: bad certificate"), j%2 == 0)
				_, _ = s.MatchAutoBypass(host)
				_, _ = s.IsAutoBypassed(host)
				_ = s.AutoBypassList()
				if j%15 == 0 {
					s.RemoveAutoBypass(host)
				}
				if j%20 == 0 {
					_, _ = s.RemoveAutoBypassMatching(host)
				}
				if j%25 == 0 {
					s.ClearAutoBypass()
				}
			}
		}(i)
	}
	wg.Wait()
}

// TestAutoBypass_TargetPrePeekDirectBypass 验证 BRANCH-2c-pre：
// 当 CONNECT 目标为非 IP 域名且已命中临时绕行（含 *.parent）时，ServeTunnel 在 peekClientHello 之前
// 直接盲转发透传，无需等待客户端首包即可把上游先发的 banner 立刻送达客户端。
func TestAutoBypass_TargetPrePeekDirectBypass(t *testing.T) {
	s := newAutoBypassTestServer(t, nil)
	// 父域联动默认关：这里显式打开，验证「命中 *.fastbypass.test 通配条目」也比首包嗅探快。
	cfg := DefaultSSLProxyingConfig()
	on := true
	cfg.AutoBypassOnFail = &on
	cfg.AutoBypassPromoteParent = &on
	s.SetSSLProxying(&cfg)
	badCert := errors.New("remote error: tls: bad certificate")
	s.autoBypass.recordFailureDevice("", "", "a1.fastbypass.test", badCert, true, true)
	s.autoBypass.recordFailureDevice("", "", "a2.fastbypass.test", badCert, true, true)
	s.autoBypass.recordFailureDevice("", "", "ax.fastbypass.test", badCert, true, true)

	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	clientProxySide, clientEnd := net.Pipe()
	upProxySide, upEnd := net.Pipe()
	defer clientEnd.Close()
	defer upEnd.Close()

	// 上游先说话（若误走 peekClientHello 会等超时或落入 RAW-TCP）；
	// 命中 BRANCH-2c-pre 后应直接进入 blindTunnel 立刻透传并标为「未解密（自动绕行）」。
	go func() {
		_, _ = upEnd.Write([]byte("UPSTREAM-HELLO"))
		buf := make([]byte, 32)
		n, _ := upEnd.Read(buf)
		if string(buf[:n]) == "CLIENT-PING" {
			_, _ = upEnd.Write([]byte("UPSTREAM-PONG"))
		}
		_ = upEnd.Close()
	}()

	done := make(chan struct{})
	go func() {
		defer close(done)
		s.ServeTunnel(clientProxySide, "a3.fastbypass.test:443", 443, "", "http", false, upProxySide)
	}()

	_ = clientEnd.SetDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 32)
	n, err := clientEnd.Read(buf)
	if err != nil || string(buf[:n]) != "UPSTREAM-HELLO" {
		t.Fatalf("应零等待收到上游 banner，实际 n=%d data=%q err=%v", n, string(buf[:n]), err)
	}
	_, _ = clientEnd.Write([]byte("CLIENT-PING"))
	n, err = clientEnd.Read(buf)
	if err != nil || string(buf[:n]) != "UPSTREAM-PONG" {
		t.Fatalf("回包异常: n=%d data=%q err=%v", n, string(buf[:n]), err)
	}
	_ = clientEnd.Close()
	<-done

	f := waitTunnelFlow(t, ch, func(f *Flow) bool {
		return f.StatusText == "未解密（自动绕行）"
	})
	if f.Error != "" {
		t.Fatalf("自动绕行隧道不应标红错误，实际 Error=%q", f.Error)
	}
	entry, ok := s.MatchAutoBypass("a3.fastbypass.test")
	if !ok || entry.Host != "*.fastbypass.test" || entry.BypassCount != 1 {
		t.Fatalf("应命中 *.fastbypass.test 且 BypassCount=1，实际 ok=%v entry=%+v", ok, entry)
	}
}

// TestAutoBypass_E2E_UntrustedClientFailThenBypass 端到端模拟不信任抓包根证书的客户端：
// 第 1 次经 MITM 收到伪造证书后拒认失败并立刻入临时绕行表；第 2 次重试直接盲转发透传成功，
// 且会话列表展示「未解密（自动绕行）」、不标红错误。
func TestAutoBypass_E2E_UntrustedClientFailThenBypass(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "direct-upstream-ok")
	}))
	defer up.Close()

	// 客户端只信任上游真实证书，不信任 qing 的 MITM CA。
	upPool := x509.NewCertPool()
	upPool.AddCert(up.Certificate())

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	s := newAutoBypassTestServer(t, cm)
	s.upCertFetch = func(host, sni string) (*x509.Certificate, error) {
		return nil, errors.New("test: skip upstream cert fetch")
	}
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)
	proxyAddr := startProxy(t, s)

	target := up.Listener.Addr().String()

	// 第 1 次连接：客户端不信任 MITM 叶子证书，握手被客户端拒认。
	conn1 := dialTunnel(t, proxyAddr, target)
	tls1 := tls.Client(conn1, &tls.Config{
		RootCAs:    upPool,
		ServerName: "example.com",
		NextProtos: []string{"http/1.1"},
	})
	if err := tls1.Handshake(); err == nil {
		_ = tls1.Close()
		t.Fatal("第 1 次 MITM 握手对不信任 CA 的客户端应当失败")
	}
	_ = conn1.Close()

	// 等待服务端记录失败会话并写入临时绕行表。
	failFlow := waitTunnelFlow(t, ch, func(f *Flow) bool {
		return strings.Contains(f.Error, "临时绕行")
	})
	if failFlow.Error == "" {
		t.Fatal("第 1 次失败会话应包含错误原因")
	}

	entries := s.AutoBypassList()
	if len(entries) != 1 || entries[0].Host != "example.com" {
		t.Fatalf("第 1 次拒认后 example.com 应立刻入临时绕行表，实际: %+v", entries)
	}

	// 第 2 次重试：自动命中临时绕行，直接盲转发至上游并成功完成真实 TLS 与 HTTP 请求。
	conn2 := dialTunnel(t, proxyAddr, target)
	defer conn2.Close()
	tls2 := tls.Client(conn2, &tls.Config{
		RootCAs:    upPool,
		ServerName: "example.com",
		NextProtos: []string{"http/1.1"},
	})
	if err := tls2.Handshake(); err != nil {
		t.Fatalf("第 2 次重试应走自动绕行直通上游，但握手失败: %v", err)
	}
	if _, err := io.WriteString(tls2, "GET /appstore HTTP/1.1\r\nHost: example.com\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatalf("写入请求失败: %v", err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(tls2), &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatalf("读取直通响应失败: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	_ = tls2.Close()

	if resp.StatusCode != http.StatusOK || string(body) != "direct-upstream-ok" {
		t.Fatalf("第 2 次直通响应异常: status=%d body=%q", resp.StatusCode, string(body))
	}

	bypassFlow := waitTunnelFlow(t, ch, func(f *Flow) bool {
		return f.StatusText == "未解密（自动绕行）"
	})
	if bypassFlow.Error != "" {
		t.Fatalf("自动绕行隧道不应标红错误，实际 Error=%q", bypassFlow.Error)
	}

	after := s.AutoBypassList()
	if len(after) != 1 || after[0].BypassCount < 1 {
		t.Fatalf("自动绕行放行后 BypassCount 应 >= 1，实际: %+v", after)
	}
}

// TestAutoBypass_E2E_DisabledDoesNotBypass 验证关闭 autoBypassOnFail 后不自动加入也不直通。
func TestAutoBypass_E2E_DisabledDoesNotBypass(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer up.Close()

	upPool := x509.NewCertPool()
	upPool.AddCert(up.Certificate())

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	s := newAutoBypassTestServer(t, cm)
	cfg := DefaultSSLProxyingConfig()
	off := false
	cfg.AutoBypassOnFail = &off
	s.SetSSLProxying(&cfg)
	s.upCertFetch = func(host, sni string) (*x509.Certificate, error) {
		return nil, errors.New("test: skip upstream cert fetch")
	}
	proxyAddr := startProxy(t, s)

	target := up.Listener.Addr().String()
	for i := 0; i < 2; i++ {
		conn := dialTunnel(t, proxyAddr, target)
		tlsConn := tls.Client(conn, &tls.Config{
			RootCAs:    upPool,
			ServerName: "example.com",
			NextProtos: []string{"http/1.1"},
		})
		if err := tlsConn.Handshake(); err == nil {
			_ = tlsConn.Close()
			t.Fatalf("关闭自动绕行时第 %d 次握手不应直通成功", i+1)
		}
		_ = conn.Close()
	}
	if len(s.AutoBypassList()) != 0 {
		t.Fatalf("关闭自动绕行时临时绕行表应保持为空，实际: %+v", s.AutoBypassList())
	}
}

// TestAutoBypass_E2E_NoRequestEOFDoesNotBypass 验证 TLS 1.3 握手成功但客户端 0 请求立即断连
// （预连接 / 连接池回收 / h2 空闲关闭等，含 h1 与 h2）**不会**被误判成证书拒认而加入临时绕行表。
// 这是「抓包中请求突然被整段盲转发」误伤的回归守护。
func TestAutoBypass_E2E_NoRequestEOFDoesNotBypass(t *testing.T) {
	for _, tc := range []struct {
		name   string
		protos []string
	}{
		{name: "h1", protos: []string{"http/1.1"}},
		{name: "h2", protos: []string{"h2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, "should-not-reach")
			}))
			defer up.Close()

			cm, err := certmgr.NewManager(t.TempDir())
			if err != nil {
				t.Fatalf("certmgr.NewManager: %v", err)
			}
			s := newAutoBypassTestServer(t, cm)
			s.upCertFetch = func(host, sni string) (*x509.Certificate, error) {
				return nil, errors.New("test: skip upstream cert fetch")
			}
			ch := s.Subscribe()
			defer s.Unsubscribe(ch)
			proxyAddr := startProxy(t, s)
			target := up.Listener.Addr().String()

			// 0 请求立即断连（EOF）：不应加入临时绕行表
			c1 := dialTunnel(t, proxyAddr, target)
			t1 := tls.Client(c1, &tls.Config{InsecureSkipVerify: true, ServerName: "example.com", NextProtos: tc.protos})
			if err := t1.Handshake(); err != nil {
				_ = c1.Close()
				t.Fatalf("握手失败: %v", err)
			}
			_ = t1.Close()
			_ = waitTunnelFlow(t, ch, func(f *Flow) bool {
				return strings.Contains(f.Error, "未发送 HTTP") && !strings.Contains(f.Error, "已加入临时绕行")
			})
			if list := s.AutoBypassList(); len(list) != 0 {
				t.Fatalf("0 请求 EOF 断连不应加入临时绕行表，实际: %+v", list)
			}
			if _, ok := s.MatchAutoBypass("example.com"); ok {
				t.Fatal("0 请求 EOF 断连后 example.com 不应命中绕行")
			}
		})
	}
}

// TestAutoBypass_H3QUICInterop 验证 HTTP/3（QUIC）与 TCP 自动绕行表双向互通：
// 1) 已被临时绕行的域名在 H3 MITM 握手时直接被拒绝（促其回落 TCP），且不重复写表/刷计数；
// 2) H3 客户端拒认 MITM 证书失败触发 markH3PinFallback 时，同步写入 AutoBypassList 供 TCP/H2 共享。
func TestAutoBypass_H3QUICInterop(t *testing.T) {
	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	s := newAutoBypassTestServer(t, cm)
	s.SetQUICMode(QUICModeMITM)
	s.upCertFetch = func(host, sni string) (*x509.Certificate, error) {
		return nil, errors.New("test: skip upstream cert fetch")
	}

	// 场景 1：H3 MITM 命中既有自动绕行表（含 *.parent）直接拒签，不额外创建精确条目也不刷计数
	// 条目按「设备 + 域名」隔离：QUIC 客户端是 127.0.0.1，必须用同一设备键记录才命中。
	qdev := s.autoBypassDeviceID("127.0.0.1")
	if qdev != "ip:127.0.0.1" {
		t.Fatalf("QUIC 设备键 = %q, want ip:127.0.0.1", qdev)
	}
	cfg := DefaultSSLProxyingConfig()
	on := true
	cfg.AutoBypassOnFail = &on
	cfg.AutoBypassPromoteParent = &on
	s.SetSSLProxying(&cfg)
	s.RecordTLSFailureDevice(qdev, "a1.h3skip.test", errors.New("remote error: tls: bad certificate"), true)
	s.RecordTLSFailureDevice(qdev, "a2.h3skip.test", errors.New("remote error: tls: bad certificate"), true)
	s.RecordTLSFailureDevice(qdev, "ax.h3skip.test", errors.New("remote error: tls: bad certificate"), true)
	pc1, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srvDone1 := make(chan struct{})
	go func() {
		defer close(srvDone1)
		_ = s.ServeHTTP3PacketConn(pc1, "a3.h3skip.test", 443, "", "tun-h3")
	}()

	ctx1, cancel1 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel1()
	if c, derr := quic.DialAddr(ctx1, pc1.LocalAddr().String(), &tls.Config{
		InsecureSkipVerify: true,
		ServerName:         "a3.h3skip.test",
		NextProtos:         []string{http3.NextProtoH3},
	}, nil); derr == nil {
		_ = c.CloseWithError(0, "unexpected")
		_ = pc1.Close()
		t.Fatal("已命中自动绕行的域名不应通过 H3 MITM 握手")
	}
	_ = pc1.Close()
	<-srvDone1
	if entry, ok := s.MatchAutoBypass("a3.h3skip.test"); !ok || entry.Host != "*.h3skip.test" || entry.BypassCount != 0 {
		t.Fatalf("H3 策略跳过不应刷计数或新增精确条目，实际 ok=%v entry=%+v", ok, entry)
	}

	// 场景 2：H3 客户端不信任 MITM CA 握手失败 → 触发 markH3PinFallback 并同步写入 AutoBypassList
	pc2, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srvDone2 := make(chan struct{})
	go func() {
		defer close(srvDone2)
		_ = s.ServeHTTP3PacketConn(pc2, "h3pinned.test", 443, "", "tun-h3")
	}()

	// 使用空 RootCAs，客户端一定拒认 qing CA 签发的叶子证书。
	emptyPool := x509.NewCertPool()
	ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()
	if c, derr := quic.DialAddr(ctx2, pc2.LocalAddr().String(), &tls.Config{
		RootCAs:    emptyPool,
		ServerName: "h3pinned.test",
		NextProtos: []string{http3.NextProtoH3},
	}, nil); derr == nil {
		_ = c.CloseWithError(0, "unexpected")
		_ = pc2.Close()
		t.Fatal("不信任 CA 的 H3 客户端不应握手成功")
	}
	// 关闭 pc2 让 ServeHTTP3PacketConn 返回并触发 h3PinFallback
	_ = pc2.Close()
	<-srvDone2

	if !s.isH3PinFallback("h3pinned.test") {
		t.Fatal("H3 握手失败后应标记 h3PinFallback")
	}
	if entry, ok := s.MatchAutoBypass("h3pinned.test"); ok {
		t.Fatalf("H3 握手失败不应直接写入自动绕行表（应由 TCP 路径按明确证书告警判定），实际 entry=%+v", entry)
	}
}

// TestBlindTunnel_LargeStream256KAndTCPNoDelay 验证 256 KB 缓冲盲转发大流完整性、
// 上下行精确字节计数以及 enableTCPNoDelay 穿透多层包装连接无异常。
func TestBlindTunnel_LargeStream256KAndTCPNoDelay(t *testing.T) {
	const payloadSize = 2 * 1024 * 1024 // 2 MB，跨越多个 256 KB 块
	upPayload := bytes.Repeat([]byte("UPLOAD-256K-CHUNK!"), payloadSize/18+1)[:payloadSize]
	downPayload := bytes.Repeat([]byte("DOWNLOAD-256K-DATA"), payloadSize/18+1)[:payloadSize]

	upLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upLn.Close()

	upRecvCh := make(chan []byte, 1)
	go func() {
		conn, aerr := upLn.Accept()
		if aerr != nil {
			return
		}
		defer conn.Close()
		go func() {
			_, _ = conn.Write(downPayload)
			_ = halfCloseWrite(conn)
		}()
		got, _ := io.ReadAll(conn)
		upRecvCh <- got
	}()

	// 用真实 loopback TCP 连接验证 enableTCPNoDelay 穿透 bufferedConn / prefixConn
	cLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer cLn.Close()

	clientSideCh := make(chan net.Conn, 1)
	go func() {
		c, aerr := cLn.Accept()
		if aerr == nil {
			clientSideCh <- c
		}
	}()
	clientEnd, err := net.Dial("tcp", cLn.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer clientEnd.Close()
	clientSide := <-clientSideCh
	defer clientSide.Close()

	wrappedClient := &bufferedConn{Conn: &prefixConn{Conn: clientSide}, r: bufio.NewReader(clientSide)}
	enableTCPNoDelay(wrappedClient)

	s := newAutoBypassTestServer(t, nil)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	tunnelDone := make(chan struct{})
	go func() {
		defer close(tunnelDone)
		s.blindTunnelWithPrefix(wrappedClient, upLn.Addr().String(), "bigfile.test", nil, "", false, tunnelOpt{
			bypassStatus: "未解密（自动绕行）",
		})
	}()

	downRecvCh := make(chan []byte, 1)
	go func() {
		got, _ := io.ReadAll(clientEnd)
		downRecvCh <- got
	}()

	if _, err := clientEnd.Write(upPayload); err != nil {
		t.Fatalf("客户端写大流失败: %v", err)
	}
	_ = halfCloseWrite(clientEnd)

	gotUp := <-upRecvCh
	gotDown := <-downRecvCh
	<-tunnelDone

	if !bytes.Equal(gotUp, upPayload) {
		t.Fatalf("上行大流字节不一致: got=%d want=%d", len(gotUp), len(upPayload))
	}
	if !bytes.Equal(gotDown, downPayload) {
		t.Fatalf("下行大流字节不一致: got=%d want=%d", len(gotDown), len(downPayload))
	}

	// 验证最终关闭更新后的 Flow 上下行计数准确无误
	f := waitTunnelFlow(t, ch, func(f *Flow) bool {
		return f.StatusText == "未解密（自动绕行）" && f.ReqSize == payloadSize && f.RespSize == payloadSize
	})
	if f.TotalSize != 2*payloadSize {
		t.Fatalf("TotalSize = %d, want %d", f.TotalSize, 2*payloadSize)
	}
}

// TestAutoBypass_EntryExpiresAfterFixedTTL 验证临时绕行条目按写入时刻起算固定 TTL 过期，
// 且命中（放行）**不续期** —— 高频轮询的域名不能因为一直被放行就永不过期。
func TestAutoBypass_EntryExpiresAfterFixedTTL(t *testing.T) {
	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	st := newAutoBypassStore()
	st.nowFn = func() time.Time { return now }

	if !st.RecordTLSFailure("pinned.test:443", errors.New("remote error: tls: bad certificate"), true) {
		t.Fatal("证书告警应首次即入表")
	}
	if _, ok := st.MatchAutoBypass("pinned.test"); !ok {
		t.Fatal("入表后应立即命中")
	}
	if e, ok := st.MatchAutoBypass("pinned.test"); !ok || e.ExpiresAt != now.Add(autoBypassTTL).UnixMilli() {
		t.Fatalf("ExpiresAt 应为写入时刻 + TTL，实际 ok=%v entry=%+v", ok, e)
	}

	// 临近 TTL 处反复命中：BypassCount 递增，但 ExpiresAt 一动不动
	now = now.Add(autoBypassTTL - time.Minute)
	for i := 0; i < 5; i++ {
		if _, ok := st.isAutoBypassedDevice("", "pinned.test"); !ok {
			t.Fatalf("TTL 内第 %d 次命中应成功", i+1)
		}
		now = now.Add(10 * time.Second)
	}
	if e, ok := st.MatchAutoBypass("pinned.test"); !ok || e.ExpiresAt != time.Date(2026, 5, 1, 10, 10, 0, 0, time.UTC).UnixMilli() {
		t.Fatalf("命中不得续期 ExpiresAt，实际 ok=%v entry=%+v", ok, e)
	} else if e.BypassCount != 5 {
		t.Fatalf("BypassCount = %d, want 5", e.BypassCount)
	}

	// 固定 TTL 到点即过期：Match / IsAutoBypassed 都按未命中处理，列表也不再展示
	now = now.Add(time.Minute)
	if _, ok := st.MatchAutoBypass("pinned.test"); ok {
		t.Fatal("超过固定 TTL 后 Match 应视为未命中")
	}
	if _, ok := st.IsAutoBypassed("pinned.test"); ok {
		t.Fatal("超过固定 TTL 后 IsAutoBypassed 应未命中")
	}
	if len(st.AutoBypassList()) != 0 {
		t.Fatalf("过期条目不应出现在列表，实际: %+v", st.AutoBypassList())
	}
	// 写路径顺手清理：过期条目不会在表里越积越多
	st.RecordTLSFailure("another.test", errors.New("remote error: tls: bad certificate"), true)
	st.mu.RLock()
	_, stale := st.entries[autoBypassKey{Host: "pinned.test"}]
	st.mu.RUnlock()
	if stale {
		t.Fatal("写路径应顺手清理过期条目")
	}
}

// TestAutoBypass_TableCapEvictsOldest 验证绕行表达到上限后淘汰最旧条目，避免无限累积。
func TestAutoBypass_TableCapEvictsOldest(t *testing.T) {
	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	st := newAutoBypassStore()
	st.nowFn = func() time.Time { return now }

	for i := 0; i < autoBypassMaxEntries+10; i++ {
		now = now.Add(time.Millisecond)
		st.RecordTLSFailure(fmt.Sprintf("h%d.test", i), errors.New("remote error: tls: bad certificate"), true)
	}
	if got := len(st.AutoBypassList()); got > autoBypassMaxEntries {
		t.Fatalf("绕行表条目数 %d 超过上限 %d", got, autoBypassMaxEntries)
	}
	if _, ok := st.MatchAutoBypass("h0.test"); ok {
		t.Fatal("表满后最早入表的条目应被淘汰")
	}
	if _, ok := st.MatchAutoBypass(fmt.Sprintf("h%d.test", autoBypassMaxEntries+9)); !ok {
		t.Fatal("表满后最新入表的条目应仍在表中")
	}
}

// newAutoBypassTestServer 构造一个设备注册表落在临时目录的 Server：
// 自动绕行现在按设备记录，任何一次设备解析都会触发 devices.json 防抖落盘，
// 不钉路径就会写到包目录里污染工作区。
func newAutoBypassTestServer(t *testing.T, cm *certmgr.Manager) *Server {
	t.Helper()
	s := New("127.0.0.1:0", cm)
	s.SetDevicesPathForTest(filepath.Join(t.TempDir(), "devices.json"))
	cfg := DefaultSSLProxyingConfig()
	on := true
	cfg.AutoBypassOnFail = &on
	s.SetSSLProxying(&cfg)
	return s
}

// TestAutoBypass_DeviceIsolation 验证条目按「设备 + 域名」隔离：A 设备入绕行不影响 B 设备。
func TestAutoBypass_DeviceIsolation(t *testing.T) {
	s := newAutoBypassTestServer(t, nil)
	devA := s.AutoBypassDeviceIDForIP("192.0.2.21")
	devB := s.AutoBypassDeviceIDForIP("192.0.2.22")
	badCert := errors.New("remote error: tls: bad certificate")

	if !s.RecordTLSFailureDevice(devA, "secure.example.com", badCert, true) {
		t.Fatal("A 设备证书告警应首次即入表")
	}
	if _, ok := s.MatchAutoBypassDevice(devB, "secure.example.com"); ok {
		t.Fatal("A 设备的临时绕行不得泄漏到 B 设备")
	}
	if _, ok := s.IsAutoBypassedDevice(devB, "secure.example.com"); ok {
		t.Fatal("B 设备不应命中 A 设备的绕行条目")
	}

	// B 自己的失败另起一条，互不覆盖
	if !s.RecordTLSFailureDevice(devB, "secure.example.com", badCert, true) {
		t.Fatal("B 设备证书告警应入表")
	}
	if list := s.AutoBypassList(); len(list) != 2 {
		t.Fatalf("两台设备应各有一条，实际 %d 条: %+v", len(list), list)
	}

	// 移除 A 只影响 A
	if !s.RemoveAutoBypassDevice(devA, "secure.example.com") {
		t.Fatal("移除 A 设备条目应返回 true")
	}
	if _, ok := s.MatchAutoBypassDevice(devA, "secure.example.com"); ok {
		t.Fatal("A 设备条目应已移除")
	}
	if _, ok := s.MatchAutoBypassDevice(devB, "secure.example.com"); !ok {
		t.Fatal("移除 A 设备条目不得连带移除 B 设备条目")
	}
}

// TestAutoBypass_MITMSuccessImmunity 验证「本次运行全程成功解密免疫」：
// 该设备该域名一旦真被解密过，本次运行期间（含长时间空闲后）静默断连一律不产生绕行条目；
// 成功解密还会立刻清空既有计次。
func TestAutoBypass_MITMSuccessImmunity(t *testing.T) {
	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	st := newAutoBypassStore()
	st.nowFn = func() time.Time { return now }

	st.recordMITMSuccess("devA", "ok.test")
	for i := 0; i < 6; i++ {
		now = now.Add(2 * time.Second)
		if added, _ := st.recordFailureDevice("devA", "", "ok.test", io.EOF, false, false); added {
			t.Fatalf("免疫状态下第 %d 波静默断连不应入表", i+1)
		}
	}
	// 即便推进 2 小时，本次运行内仍全程免疫静默断连。
	now = now.Add(2 * time.Hour)
	for i := 0; i < 4; i++ {
		now = now.Add(2 * time.Second)
		if added, _ := st.recordFailureDevice("devA", "", "ok.test", io.EOF, false, false); added {
			t.Fatalf("长时间空闲后第 %d 波静默断连仍应免疫", i+1)
		}
	}
	if list := st.AutoBypassList(); len(list) != 0 {
		t.Fatalf("成功解密免疫下不应产生 silent_pin 条目，实际: %+v", list)
	}

	// 但明确证书告警（如应用升级引入证书固定）仍能入表。
	if added, _ := st.recordFailureDevice("devA", "", "ok.test", errors.New("remote error: tls: bad certificate"), true, false); !added {
		t.Fatal("明确证书告警应能突破静默断连免疫")
	}

	// 成功解密必须立刻清空既有计次：否则后面波次会误凑满阈值。
	st2 := newAutoBypassStore()
	st2.nowFn = func() time.Time { return now }
	st2.recordFailureDevice("devA", "", "clear.test", io.EOF, false, false)
	now = now.Add(2 * time.Second)
	st2.recordFailureDevice("devA", "", "clear.test", io.EOF, false, false)
	st2.recordMITMSuccess("devA", "clear.test")
	now = now.Add(2 * time.Second)
	st2.recordFailureDevice("devA", "", "clear.test", io.EOF, false, false)
	now = now.Add(2 * time.Second)
	st2.recordFailureDevice("devA", "", "clear.test", io.EOF, false, false)
	if _, ok := st2.matchDevice("devA", "clear.test"); ok {
		t.Fatal("成功解密应清空计次，后续失败不应入表")
	}
}

// TestAutoBypass_IPFallbackDeviceKey 验证设备键兜底 ip:<clientIP> 可用，且设备升级时条目跟随迁移。
func TestAutoBypass_IPFallbackDeviceKey(t *testing.T) {
	s := newAutoBypassTestServer(t, nil)

	if got := s.autoBypassDeviceID("not-an-ip"); got != "" {
		t.Fatalf("非 IP 来源不应伪造设备键，got %q", got)
	}
	dev := s.autoBypassDeviceID("203.0.113.9")
	if dev != "ip:203.0.113.9" {
		t.Fatalf("设备键 = %q, want ip:203.0.113.9", dev)
	}
	s.RecordTLSFailureDevice(dev, "fallback.test", errors.New("remote error: tls: bad certificate"), true)
	if _, ok := s.MatchAutoBypassDevice("ip:203.0.113.9", "fallback.test"); !ok {
		t.Fatal("兜底 ip 键应能命中绕行条目")
	}
	if _, ok := s.MatchAutoBypassDevice("ip:203.0.113.10", "fallback.test"); ok {
		t.Fatal("另一个 IP 不应命中该条目")
	}

	// 读到 MAC 后设备 id 升级：条目必须跟着迁移，否则刚绕开的域名又回头握手失败
	s.migrateAutoBypassDeviceID(dev, "mac:aa-bb-cc-dd-ee-ff")
	if _, ok := s.MatchAutoBypassDevice("mac:aa-bb-cc-dd-ee-ff", "fallback.test"); !ok {
		t.Fatal("设备升级后条目应跟随新设备 id")
	}
	if _, ok := s.MatchAutoBypassDevice(dev, "fallback.test"); ok {
		t.Fatal("设备升级后旧 id 不应再命中")
	}
}

// TestAutoBypass_RemoveImmediatelyRestoresMITM 验证移除临时绕行后立即不再命中，
// 并同步清掉 H3 回落缓存（否则 TCP 恢复 MITM、QUIC 仍按旧缓存跳过）。
func TestAutoBypass_RemoveImmediatelyRestoresMITM(t *testing.T) {
	s := newAutoBypassTestServer(t, nil)
	dev := s.autoBypassDeviceID("198.51.100.7")
	s.RecordTLSFailureDevice(dev, "restore.test", errors.New("remote error: tls: bad certificate"), true)
	s.markH3PinFallback("restore.test")

	if _, ok := s.MatchAutoBypassDevice(dev, "restore.test"); !ok {
		t.Fatal("入表后应命中")
	}
	if !s.RemoveAutoBypassDevice(dev, "restore.test") {
		t.Fatal("移除应返回 true")
	}
	if _, ok := s.MatchAutoBypassDevice(dev, "restore.test"); ok {
		t.Fatal("移除后应立即不再命中（下次连接重新尝试 MITM）")
	}
	if s.isH3PinFallback("restore.test") {
		t.Fatal("移除临时绕行应同时清理 H3 回落缓存")
	}
	if s.RemoveAutoBypassDevice(dev, "restore.test") {
		t.Fatal("重复移除应返回 false")
	}

	// 按域名一次移除全部设备条目
	s.RecordTLSFailureDevice("ip:10.1.1.1", "bulk.test", errors.New("remote error: tls: bad certificate"), true)
	s.RecordTLSFailureDevice("ip:10.1.1.2", "bulk.test", errors.New("remote error: tls: bad certificate"), true)
	if n := s.RemoveAutoBypassByHost("bulk.test"); n != 2 {
		t.Fatalf("RemoveAutoBypassByHost 移除 %d 条, want 2", n)
	}
	if _, ok := s.MatchAutoBypassDevice("ip:10.1.1.1", "bulk.test"); ok {
		t.Fatal("按域名移除后不应再有残留条目")
	}
}

// TestAutoBypass_ConcurrentDeviceRace 在 -race 下并发跑设备维度的读写删，验证无数据竞争。
func TestAutoBypass_ConcurrentDeviceRace(t *testing.T) {
	s := newAutoBypassTestServer(t, nil)
	devs := []string{"ip:10.0.0.1", "ip:10.0.0.2", "ip:10.0.0.3"}
	badCert := errors.New("remote error: tls: bad certificate")

	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			dev := devs[id%len(devs)]
			host := fmt.Sprintf("svc-%d.race.test:443", id%4)
			for j := 0; j < 60; j++ {
				s.RecordTLSFailureDevice(dev, host, badCert, j%3 == 0)
				_, _ = s.MatchAutoBypassDevice(dev, host)
				_, _ = s.IsAutoBypassedDevice(dev, host)
				_ = s.AutoBypassList()
				if j%7 == 0 {
					s.RecordMITMSuccess(dev, host)
				}
				if j%15 == 0 {
					s.RemoveAutoBypassDevice(dev, host)
				}
				if j%25 == 0 {
					s.RemoveAutoBypassByHost(host)
				}
			}
		}(i)
	}
	wg.Wait()
	s.ClearAutoBypass()
}

func TestAutoBypass_IsSilentCloseErrExcludesClosed(t *testing.T) {
	if isSilentCloseErr(net.ErrClosed) {
		t.Fatal("net.ErrClosed 属于本地/服务端关闭，不得计入静默断连")
	}
	if isSilentCloseErr(errors.New("read tcp 127.0.0.1:8888: use of closed network connection")) {
		t.Fatal("use of closed network connection 不得计入静默断连")
	}
	if !isSilentCloseErr(io.EOF) {
		t.Fatal("io.EOF 应识别为客户端静默断连")
	}
}

func TestAutoBypass_MigrateDeviceIDMergesAndPreservesClientIP(t *testing.T) {
	s := newAutoBypassTestServer(t, nil)
	now := time.Now()
	oldID := "ip:192.168.1.50"
	newID := "mac:aa:bb:cc:dd:ee:ff"

	// 预设 newID 已有较新的免疫成功时间、1 次 strike、1 个父域子域记录
	s.autoBypass.mu.Lock()
	s.autoBypass.successes[autoBypassKey{DeviceID: newID, Host: "keep.test"}] = now.Add(-10 * time.Second)
	s.autoBypass.successes[autoBypassKey{DeviceID: oldID, Host: "keep.test"}] = now.Add(-5 * time.Minute)
	s.autoBypass.strikes[autoBypassKey{DeviceID: newID, Host: "strike.test"}] = []time.Time{now.Add(-2 * time.Second)}
	s.autoBypass.strikes[autoBypassKey{DeviceID: oldID, Host: "strike.test"}] = []time.Time{now.Add(-4 * time.Second)}
	s.autoBypass.parentSubs[autoBypassKey{DeviceID: newID, Host: "p.test"}] = &parentSubTracker{
		subs: map[string]time.Time{"a.p.test": now.Add(-1 * time.Second)},
	}
	s.autoBypass.parentSubs[autoBypassKey{DeviceID: oldID, Host: "p.test"}] = &parentSubTracker{
		subs: map[string]time.Time{"b.p.test": now.Add(-3 * time.Second)},
	}
	s.autoBypass.mu.Unlock()

	s.autoBypass.migrateDeviceID(oldID, newID)

	s.autoBypass.mu.RLock()
	gotSucc := s.autoBypass.successes[autoBypassKey{DeviceID: newID, Host: "keep.test"}]
	gotStrikes := len(s.autoBypass.strikes[autoBypassKey{DeviceID: newID, Host: "strike.test"}])
	gotSubs := len(s.autoBypass.parentSubs[autoBypassKey{DeviceID: newID, Host: "p.test"}].subs)
	s.autoBypass.mu.RUnlock()

	if !gotSucc.Equal(now.Add(-10 * time.Second)) {
		t.Fatalf("migrateDeviceID 不应被旧免疫时间覆盖: got=%v want=%v", gotSucc, now.Add(-10*time.Second))
	}
	if gotStrikes != 2 {
		t.Fatalf("migrateDeviceID 应合并 strikes 切片: got=%d want=2", gotStrikes)
	}
	if gotSubs != 2 {
		t.Fatalf("migrateDeviceID 应合并 parentSubs 子域: got=%d want=2", gotSubs)
	}

	// 验证 RecordTLSFailureForClient 在 devID 为 mac: 时仍保留真实 clientIP
	if !s.RecordTLSFailureForClient(newID, "192.168.1.50", "pin.test", errors.New("remote error: tls: bad certificate"), true) {
		t.Fatal("RecordTLSFailureForClient 应立即入表")
	}
	ent, ok := s.MatchAutoBypassDevice(newID, "pin.test")
	if !ok {
		t.Fatal("入表后应命中")
	}
	if ent.ClientIP != "192.168.1.50" {
		t.Fatalf("ClientIP 应保留真实来源 IP，实际 %q", ent.ClientIP)
	}
}

// TestAutoBypass_SilentPinSubToggleAndHandshakeFilter 验证静默断连子开关默认关闭，
// 且非连接中断类握手错（协议版本/密码套件等）不计入静默断连。
func TestAutoBypass_SilentPinSubToggleAndHandshakeFilter(t *testing.T) {
	if isSilentHandshakeStrikeErr(errors.New("tls: client offered only unsupported versions")) {
		t.Fatal("协议版本不兼容不得计入静默断连")
	}
	if isSilentHandshakeStrikeErr(errors.New("tls: no cipher suite supported by both client and server")) {
		t.Fatal("套件不兼容不得计入静默断连")
	}
	if !isSilentHandshakeStrikeErr(io.EOF) {
		t.Fatal("io.EOF 应属于静默断连证据")
	}

	s := newAutoBypassTestServer(t, nil)
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	s.autoBypass.nowFn = func() time.Time { return now }

	// 总开关开、静默断连子开关默认关：连续 4 波 EOF 不得入表。
	for i := 0; i < 4; i++ {
		now = now.Add(2 * time.Second)
		if s.RecordTLSFailureDevice("ip:10.0.0.5", "silent-off.test", io.EOF, false) {
			t.Fatalf("静默断连子开关关闭时第 %d 波不应入表", i+1)
		}
	}
	if len(s.AutoBypassList()) != 0 {
		t.Fatalf("静默断连关闭时列表应为空，实际 %+v", s.AutoBypassList())
	}

	// 显式开启静默断连子开关后，3 个独立波次才入表。
	cfg := DefaultSSLProxyingConfig()
	on := true
	cfg.AutoBypassOnFail = &on
	cfg.AutoBypassSilentPin = &on
	s.SetSSLProxying(&cfg)
	for i := 0; i < 2; i++ {
		now = now.Add(2 * time.Second)
		if s.RecordTLSFailureDevice("ip:10.0.0.5", "silent-on.test", io.EOF, false) {
			t.Fatalf("第 %d 波不应提前入表", i+1)
		}
	}
	now = now.Add(2 * time.Second)
	if !s.RecordTLSFailureDevice("ip:10.0.0.5", "silent-on.test", io.EOF, false) {
		t.Fatal("显式开启静默断连后第 3 波应入表")
	}
}

// TestAutoBypass_ManualRemoveForcesDecryptUntilClear 验证手动「移除」后本次运行不再自动绕行，
// 且「清空全部」或关闭总开关会重置该保护，而转永久绕行不写入强制解密保护。
func TestAutoBypass_ManualRemoveForcesDecryptUntilClear(t *testing.T) {
	s := newAutoBypassTestServer(t, nil)
	dev := "ip:10.0.0.8"
	badCert := errors.New("remote error: tls: bad certificate")

	if !s.RecordTLSFailureDevice(dev, "keep-decrypt.test", badCert, true) {
		t.Fatal("首次明确证书告警应入表")
	}
	if !s.RemoveAutoBypassDevice(dev, "keep-decrypt.test") {
		t.Fatal("手动移除应返回 true")
	}
	// 手动移除后：即便是明确证书告警，本次运行内也不再自动绕行该 (设备,域名)。
	if s.RecordTLSFailureDevice(dev, "keep-decrypt.test", badCert, true) {
		t.Fatal("手动移除后本次运行内不应再次自动绕行")
	}
	// 不影响其他设备。
	if !s.RecordTLSFailureDevice("ip:10.0.0.9", "keep-decrypt.test", badCert, true) {
		t.Fatal("强制解密保护不得跨设备生效")
	}
	// 清空全部会重置强制解密保护，提供反悔重置入口。
	s.ClearAutoBypass()
	if !s.RecordTLSFailureDevice(dev, "keep-decrypt.test", badCert, true) {
		t.Fatal("清空全部后应重置强制解密保护，允许再次入表")
	}
	// 转永久绕行路径调用 RemoveAutoBypassForPromote，不写入强制解密保护。
	if _, ok := s.RemoveAutoBypassForPromote(dev, "keep-decrypt.test"); !ok {
		t.Fatal("RemoveAutoBypassForPromote 应移除临时条目")
	}
	if !s.RecordTLSFailureDevice(dev, "keep-decrypt.test", badCert, true) {
		t.Fatal("转永久绕行清理后不应留下强制解密阻塞")
	}
}

// TestAutoBypass_ExplicitCustomIncludeSkipsAutoBypass 验证用户自定义「拦截模式」中
// 明确指定的域名（非内置全部拦截 / 非通配 *）不参与自动绕行。
func TestAutoBypass_ExplicitCustomIncludeSkipsAutoBypass(t *testing.T) {
	s := newAutoBypassTestServer(t, nil)
	on := true
	cfg := DefaultSSLProxyingConfig()
	cfg.AutoBypassOnFail = &on
	cfg.Profiles = append(cfg.Profiles, SSLProxyingProfile{
		ID:    "custom-inc",
		Name:  "重点抓包域名",
		Mode:  SSLModeInclude,
		Rules: []string{"api2.example.test", "*.focus.test"},
	})
	cfg.Index = len(cfg.Profiles) - 1
	s.SetSSLProxying(&cfg)

	if !s.IsExplicitlyIncludedHost("api2.example.test") || !s.IsExplicitlyIncludedHost("a.focus.test") {
		t.Fatal("自定义拦截模式显式域名应判定为 ExplicitlyIncluded")
	}
	if s.RecordTLSFailureDevice("ip:10.0.0.20", "api2.example.test", errors.New("remote error: tls: bad certificate"), true) {
		t.Fatal("用户显式拦截的域名不应被写入自动绕行表")
	}

	// 切回内置「全部拦截 *」后恢复允许自动绕行。
	cfg.Index = 0
	s.SetSSLProxying(&cfg)
	if s.IsExplicitlyIncludedHost("api2.example.test") {
		t.Fatal("内置全部拦截不应视为显式自定义拦截")
	}
	if !s.RecordTLSFailureDevice("ip:10.0.0.20", "api2.example.test", errors.New("remote error: tls: bad certificate"), true) {
		t.Fatal("内置全部拦截下开启自动绕行时明确证书告警应可入表")
	}
}

// TestAutoBypass_E2E_H2ActiveConnImmediateImmunityAndPrefaceBytes 端到端回归核心误伤场景：
// 1) 一条长连接 HTTP/2 刚发出首条请求且连接尚未关闭时，免疫已立刻生效，此时后续多波冗余 0 字节断连不会误触发绕行；
// 2) 客户端发过 HTTP/2 Preface 等解密后的应用层字节后未发请求即断连，视为已信任证书，同样绝不触发绕行。
func TestAutoBypass_E2E_H2ActiveConnImmediateImmunityAndPrefaceBytes(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "h2-ok")
	}))
	defer up.Close()

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	s := newAutoBypassTestServer(t, cm)
	_ = s.SetUpstreamTLS(UpstreamTLSConfig{Insecure: true})
	cfg := DefaultSSLProxyingConfig()
	on := true
	cfg.AutoBypassOnFail = &on
	cfg.AutoBypassSilentPin = &on
	s.SetSSLProxying(&cfg)
	s.upCertFetch = func(host, sni string) (*x509.Certificate, error) {
		return nil, errors.New("test: skip upstream cert fetch")
	}
	now := time.Now()
	var nowMu sync.Mutex
	s.autoBypass.nowFn = func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	proxyAddr := startProxy(t, s)
	target := up.Listener.Addr().String()

	// 场景 1：客户端建立持久 H2 连接并完成 1 次请求，连接故意保持打开（serveH2Tunnel 尚未返回）。
	keepConn := dialTunnel(t, proxyAddr, target)
	defer keepConn.Close()
	keepTLS := tls.Client(keepConn, &tls.Config{
		InsecureSkipVerify: true,
		ServerName:         "h2-active.test",
		NextProtos:         []string{"h2"},
	})
	if err := keepTLS.Handshake(); err != nil {
		t.Fatalf("主 H2 连接握手失败: %v", err)
	}
	defer keepTLS.Close()
	tr := &http2.Transport{}
	cc, err := tr.NewClientConn(keepTLS)
	if err != nil {
		t.Fatalf("创建 H2 ClientConn 失败: %v", err)
	}
	defer cc.Close()
	req, _ := http.NewRequest(http.MethodGet, "https://"+target+"/ping", nil)
	resp, err := cc.RoundTrip(req)
	if err != nil {
		t.Fatalf("主 H2 请求失败: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "h2-ok" {
		t.Fatalf("主 H2 响应体 = %q, want h2-ok", string(body))
	}

	// 主 H2 连接仍保持打开期间，模拟 4 波 0 字节冗余连接秒关（每波推进 2 秒突破波次间隔）。
	for i := 0; i < 4; i++ {
		nowMu.Lock()
		now = now.Add(2 * time.Second)
		nowMu.Unlock()
		c := dialTunnel(t, proxyAddr, target)
		tc := tls.Client(c, &tls.Config{
			InsecureSkipVerify: true,
			ServerName:         "h2-active.test",
			NextProtos:         []string{"h2"},
		})
		if err := tc.Handshake(); err != nil {
			_ = c.Close()
			t.Fatalf("冗余连接 %d 握手失败: %v", i+1, err)
		}
		_ = tc.Close()
		_ = c.Close()
	}
	// 稍候服务端处理完断连回调。
	time.Sleep(100 * time.Millisecond)
	if list := s.AutoBypassList(); len(list) != 0 {
		t.Fatalf("主 H2 连接已成功解密首条请求，冗余连接秒关不得误触绕行，实际: %+v", list)
	}

	// 场景 2：冷启动未发过任何 HTTP 请求，但客户端发送了 H2 Client Preface 后立刻断连，
	// 属于已信任证书的预连接回收，4 波之后同样不得误触绕行。
	for i := 0; i < 4; i++ {
		nowMu.Lock()
		now = now.Add(2 * time.Second)
		nowMu.Unlock()
		c := dialTunnel(t, proxyAddr, target)
		tc := tls.Client(c, &tls.Config{
			InsecureSkipVerify: true,
			ServerName:         "preface-only.test",
			NextProtos:         []string{"h2"},
		})
		if err := tc.Handshake(); err != nil {
			_ = c.Close()
			t.Fatalf("preface 连接 %d 握手失败: %v", i+1, err)
		}
		_, _ = tc.Write([]byte(http2.ClientPreface))
		_ = tc.Close()
		_ = c.Close()
	}
	time.Sleep(100 * time.Millisecond)
	if list := s.AutoBypassList(); len(list) != 0 {
		t.Fatalf("已发送 H2 Preface 的预连接断连不得误触绕行，实际: %+v", list)
	}
}
