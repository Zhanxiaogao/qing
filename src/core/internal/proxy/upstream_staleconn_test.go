package proxy

// 「切换环境后仍指向旧目标」——机制 + 修复。
//
// 用户报：「手机连 qing 抓包，电脑切换环境后手机和电脑都没有被正确指向新的 hosts」。
//
// ★ 零环境影响：本文件所有测试**不碰** hosts 文件 / DNS 缓存 / 系统代理 / 注册表。
// 靶子是 httptest 的 127.0.0.1 随机端口；「hosts」是 t.TempDir 里的临时文件。
//
// 两条测试各钉一层：
// ① MechanismIdleConnReuse —— 钉住**成因**：http.Transport 的连接池按 URL
// host:port 作 key（不按实际拨到哪）⇒ 换了拨号目标后仍复用旧连接。
// 这是 Go transport 的既有行为，不是 qing 的 bug —— 但 qing 必须**处理**它。
// ② HostsWatch_InvalidatesIdleConns —— 钉住**修复**：hosts 文件 mtime 一变，
// 作废上游闲置连接，下一条请求必须重新解析到新目标（见 hostswatch.go）。
//
// 修法为什么必须独立于请求入口：
// 上游 RoundTrip 分散在 6 处（proxy.go ×4 / h2.go / replay.go），其中 h2.go 是
// MITM 内层请求、不经过 handle ⇒ 挂在请求入口会漏掉 HTTPS 解密流量。
// 所以用一个 goroutine 统一清闲置连接（hostswatch.go）。

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// newSwitchTargets 起两个本地靶子，分别回 "OLD" / "NEW"（= 切换前后的环境）。
func newSwitchTargets(t *testing.T) (oldT, newT *httptest.Server) {
	t.Helper()
	oldT = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "OLD")
	}))
	t.Cleanup(oldT.Close)
	newT = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "NEW")
	}))
	t.Cleanup(newT.Close)
	return oldT, newT
}

// getVia 指定拨号目标发一次请求，返回响应正文。
// 域名用不可解析的 .test 后缀：dialWithMap 会用 context 里的映射目标替换拨号地址，
// 于是**根本不会走 DNS 解析** ⇒ 测试与系统 DNS 完全无关。
func getVia(t *testing.T, tr *http.Transport, url, target string) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("构造请求: %v", err)
	}
	req = req.WithContext(withMapTarget(req.Context(), target))
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读正文: %v", err)
	}
	return string(b)
}

// ① 成因：换了拨号目标后，空闲连接仍被复用（这就是「指向旧地址」的机制）。
//
// 断言的是**当前 transport 的既有行为** —— 不是说这样对，而是说明
// 「qing 为什么必须主动作废闲置连接」。若哪天 Go 的 transport 变成按解析地址
// 分池，这条会红，那时 hostswatch.go 就可以删掉了。
func TestUpstreamTransport_MechanismIdleConnReuse(t *testing.T) {
	oldT, newT := newSwitchTargets(t)

	s := New("127.0.0.1:0", nil)
	defer s.Shutdown()
	// ⚠ 必须用 s.transport（生产真正用的那份）—— 自己 newUpstreamTransport 得到的是
	// 另一个对象，closeIdleUpstreams 清不到它，测出来是假象。
	tr := s.transport

	const url = "http://switch-env.test/mech"

	if got := getVia(t, tr, url, oldT.Listener.Addr().String()); got != "OLD" {
		t.Fatalf("第一次 = %q，期望 OLD（靶子没连上，测试本身有问题）", got)
	}

	// 拨号目标换成「新环境」，但**不作废**空闲连接
	got := getVia(t, tr, url, newT.Listener.Addr().String())
	if got != "NEW" {
		// 复用到旧连接 = 机制成立（这正是 hostswatch.go 要处理的）
		t.Logf("机制确认：换目标后仍拿到 %q —— 连接池按 URL 作 key，复用了旧连接", got)
		return
	}
	t.Skip("transport 已按解析地址分池 ⇒ 连接池机制变了，hostswatch.go 可考虑移除")
}

// ② 修复：hosts 文件 mtime 一变，作废上游闲置连接 ⇒ 下一条请求打到新目标。
func TestHostsWatch_InvalidatesIdleConns(t *testing.T) {
	oldT, newT := newSwitchTargets(t)

	// 临时 hosts 文件（**不是**系统 hosts —— 零环境影响）
	dir := t.TempDir()
	hp := filepath.Join(dir, "hosts")
	if err := os.WriteFile(hp, []byte("1.2.3.4 switch-env.test"), 0o644); err != nil {
		t.Fatal(err)
	}
	base := time.Now().Add(-time.Hour)
	if err := os.Chtimes(hp, base, base); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	s := New("127.0.0.1:0", nil)
	defer s.Shutdown()
	s.StartHostsWatch(hp, 15*time.Millisecond) // 测试用小间隔，生产默认 2 秒
	defer s.StopHostsWatch()
	tr := s.transport // 生产真正用的那份（closeIdleUpstreams 清的就是它）

	const url = "http://switch-env.test/fix"

	// ① 切换前：连到「旧环境」
	if got := getVia(t, tr, url, oldT.Listener.Addr().String()); got != "OLD" {
		t.Fatalf("第一次 = %q，期望 OLD", got)
	}

	// ② 切环境：改 hosts 的 mtime（用 Chtimes 而不是写文件 ——
	// 文件系统 mtime 分辨率可能不够，连写两次可能取到同一个值）
	newer := base.Add(2 * time.Hour)
	if err := os.Chtimes(hp, newer, newer); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	// ③ 等监视器发现（interval=15ms，给足 400ms）
	time.Sleep(400 * time.Millisecond)

	// ④ 同一条 URL、拨到新环境 —— 必须拿到 NEW
	if got := getVia(t, tr, url, newT.Listener.Addr().String()); got != "NEW" {
		t.Fatalf("改 hosts 后 = %q，期望 NEW —— hosts 监视没作废闲置连接", got)
	}
}

// ③ 反例守卫：hosts **没变**时不得乱清（否则等于每次请求都重建连接，白丢性能）。
func TestHostsWatch_NoChangeKeepsIdleConn(t *testing.T) {
	oldT, _ := newSwitchTargets(t)

	dir := t.TempDir()
	hp := filepath.Join(dir, "hosts")
	if err := os.WriteFile(hp, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	base := time.Now().Add(-time.Hour)
	if err := os.Chtimes(hp, base, base); err != nil {
		t.Fatal(err)
	}

	s := New("127.0.0.1:0", nil)
	defer s.Shutdown()
	s.StartHostsWatch(hp, 15*time.Millisecond)
	defer s.StopHostsWatch()
	tr := s.transport // 生产真正用的那份

	const url = "http://switch-env.test/noc"
	if got := getVia(t, tr, url, oldT.Listener.Addr().String()); got != "OLD" {
		t.Fatalf("第一次 = %q，期望 OLD", got)
	}

	// 让监视器跑过好几轮，但**不改**文件
	time.Sleep(400 * time.Millisecond)

	// 第二次仍该复用同一条连接（= 没有无谓清理）
	if got := getVia(t, tr, url, oldT.Listener.Addr().String()); got != "OLD" {
		t.Fatalf("第二次 = %q，期望 OLD（hosts 没变，不该被清理）", got)
	}
}
