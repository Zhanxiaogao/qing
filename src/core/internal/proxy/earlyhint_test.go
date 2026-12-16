package proxy

// 1xx 早期提示（103 Early Hints）采集测试。
//
// 为什么必须端到端：103 是**上游在最终响应之前**单独发的一段报文，而 net/http 的
// Transport **默认把它丢掉**（只把最终响应交给调用方），只有注册了 Got1xxResponse
// 回调才看得到。「回调被调用了」不能证明链路上真收得到 —— 所以这里让真实上游发真 103、
// 走真实代理转发，再断言**记录进 Flow 的那份数据**（与 trailer_e2e_test 同一套路）。
//
// 四层覆盖：
// 1. 上游发 1 条 103 → 客户端照样拿到最终响应（记录不干扰转发）+ Flow 记下这条 103；
// 2. 上游连发 2 条 103 → 按到达顺序**全部保留**（RFC 8297 允许多次）；
// 3. 非 103 的 1xx（100/102）**不采**（口径：100 是传输层握手、本内核自己也会生成）；
// 4. 单元层：回调写/apply 读的边界（IP 为空也必须写 hints）+ cloneFlow 深拷贝 + Summary 保留。

import (
	"io"
	"net/http"
	"net/textproto"
	"testing"
)

func hintByCode(hints []EarlyHint, code int) (EarlyHint, bool) {
	for _, h := range hints {
		if h.Code == code {
			return h, true
		}
	}
	return EarlyHint{}, false
}

func hintHeaderValue(h EarlyHint, key string) string {
	want := http.CanonicalHeaderKey(key)
	for _, p := range h.Headers {
		if http.CanonicalHeaderKey(p[0]) == want {
			return p[1]
		}
	}
	return ""
}

// ---------- 1. 端到端：上游 1 条 103 ----------

func TestEarlyHint_103CapturedFromUpstream(t *testing.T) {
	s, _ := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		// 1xx 必须在最终响应头之前写；Go 1.19+ 的 ResponseWriter 支持写 1xx
		w.Header().Set("Link", "</style.css>; rel=preload; as=style")
		w.Header().Set("X-Hint-From", "upstream")
		w.WriteHeader(103)
		// 1xx 的头**不会**被带进最终响应，所以要重新设
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(200)
		_, _ = io.WriteString(w, "final-body")
	})

	addr := startProxy(t, s)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)
	// 明文上游：httptest 的客户端 transport 会把 example.com:80 重写到测试服务器
	resp, err := proxyClient(t, addr).Get("http://example.com/hint")
	if err != nil {
		t.Fatalf("经代理请求失败: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "final-body" {
		t.Fatalf("客户端应拿到最终响应 200/final-body，实得 %d/%q（采集 1xx 不该干扰转发）",
			resp.StatusCode, string(body))
	}

	f := waitFlow(t, ch) // 订阅推的是**完整** Flow（含响应头）
	if len(f.EarlyHints) != 1 {
		t.Fatalf("Flow 应记下 1 条早期提示，实得 %d 条：%+v", len(f.EarlyHints), f.EarlyHints)
	}
	h := f.EarlyHints[0]
	if h.Code != 103 {
		t.Errorf("状态码应为 103，实得 %d", h.Code)
	}
	if h.Status != "103 Early Hints" {
		t.Errorf("原因短语应由本地补成 \"103 Early Hints\"，实得 %q", h.Status)
	}
	if got := hintHeaderValue(h, "Link"); got != "</style.css>; rel=preload; as=style" {
		t.Errorf("Link 头没记下来，实得 %q", got)
	}
	if got := hintHeaderValue(h, "X-Hint-From"); got != "upstream" {
		t.Errorf("自定义头没记下来，实得 %q", got)
	}
	// 早期提示必须与**最终响应**的头分开存放（不许污染「头部」页签）
	if hintHeaderValue(h, "Content-Type") != "" {
		t.Errorf("最终响应的头漏进了早期提示：%+v", h.Headers)
	}
	if trailerValue(f.RespHeaders, "Content-Type") == "" {
		// 订阅先推「进行中」那条（无响应头），再推完成那条 —— 取完整会话要看 FlowByID，
		// 而**详情面板读的就是 FlowByID**，所以这里正是「页签会拿到的那份数据」。
		full := s.FlowByID(f.ID)
		if full == nil {
			t.Fatal("FlowByID 取不到刚抓到的会话")
		}
		if trailerValue(full.RespHeaders, "Content-Type") != "text/plain" {
			t.Errorf("最终响应的头没记下来：%+v", full.RespHeaders)
		}
		if len(full.EarlyHints) != 1 {
			t.Errorf("完整会话里早期提示丢了：%+v", full.EarlyHints)
		}
	}

	// ⚠ 摘要形态（s.Flows = Summary）：响应头按设计被清空，但早期提示**必须留着** ——
	// 「历史批次」就是按 Summary 存进 IndexedDB 的，清了历史会话的页签就永远是空的。
	if sm := findFlow(t, s); len(sm.EarlyHints) != 1 {
		t.Errorf("摘要形态下早期提示必须保留（历史批次依赖它），实得 %+v", sm.EarlyHints)
	}
}

// ---------- 2. 多条 103：按到达顺序全部保留 ----------

func TestEarlyHint_MultipleHintsKeptInOrder(t *testing.T) {
	s, _ := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", "</a.css>; rel=preload")
		w.WriteHeader(103)
		w.Header().Del("Link")
		w.Header().Set("Link", "</b.js>; rel=preload")
		w.WriteHeader(103)
		w.WriteHeader(200)
		_, _ = io.WriteString(w, "ok")
	})

	addr := startProxy(t, s)
	resp, err := proxyClient(t, addr).Get("http://example.com/multi")
	if err != nil {
		t.Fatalf("经代理请求失败: %v", err)
	}
	_, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	f := findFlow(t, s)
	if len(f.EarlyHints) != 2 {
		t.Fatalf("两条 103 都要留下（RFC 8297 允许多次），实得 %d 条：%+v", len(f.EarlyHints), f.EarlyHints)
	}
	if got := hintHeaderValue(f.EarlyHints[0], "Link"); got != "</a.css>; rel=preload" {
		t.Errorf("第 1 条顺序/内容不对：%q", got)
	}
	if got := hintHeaderValue(f.EarlyHints[1], "Link"); got != "</b.js>; rel=preload" {
		t.Errorf("第 2 条顺序/内容不对：%q", got)
	}
}

// ---------- 3. 其它 1xx 不采（100 / 102）----------

func TestEarlyHint_Other1xxNotCaptured(t *testing.T) {
	s, _ := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Processing", "sure")
		w.WriteHeader(102) // Processing：罕见，且页签名「早期提示」只对应 103
		w.Header().Set("X-Continue", "sure")
		w.WriteHeader(100) // Continue：传输层握手（本内核自己也会生成），收进来只会让人看不懂
		w.WriteHeader(200)
		_, _ = io.WriteString(w, "ok")
	})

	addr := startProxy(t, s)
	resp, err := proxyClient(t, addr).Get("http://example.com/other1xx")
	if err != nil {
		t.Fatalf("经代理请求失败: %v", err)
	}
	_, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	f := findFlow(t, s)
	if len(f.EarlyHints) != 0 {
		t.Fatalf("只应采集 103；100/102 不该出现在「早期提示」里，实得 %+v", f.EarlyHints)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("客户端仍应拿到最终 200，实得 %d", resp.StatusCode)
	}
}

// ---------- 4. 单元层：写/读边界 + 深拷贝 + Summary 保留 ----------

func TestEarlyHint_TraceCallbackAndApply(t *testing.T) {
	tr := &fetchTrace{}
	trace := tr.clientTrace()
	if trace.Got1xxResponse == nil {
		t.Fatal("clientTrace 没注册 Got1xxResponse —— 1xx 就永远收不到（这是本功能的前提）")
	}
	if err := trace.Got1xxResponse(103, textproto.MIMEHeader{
		"Link": {"<x.css>; rel=preload"},
	}); err != nil {
		t.Fatalf("回调不该返回错误（非 nil 会中止请求）: %v", err)
	}
	_ = trace.Got1xxResponse(100, textproto.MIMEHeader{"X-Ignore": {"1"}})

	// ⚠ 关键边界：本次出站没拿到 IP（比如走上游代理）时，**hints 仍然要写进 Flow**。
	// 老实现的 apply 是「IP 为空就提前 return」—— 直接把 hints 一起吞掉。
	f := &Flow{}
	tr.apply(f)
	if len(f.EarlyHints) != 1 || f.EarlyHints[0].Code != 103 {
		t.Fatalf("IP 为空时也必须写入 earlyHints，实得 %+v", f.EarlyHints)
	}
	if f.ServerIP != "" {
		t.Errorf("拿不到 IP 时不该编一个：%q", f.ServerIP)
	}

	// cloneFlow 必须深拷贝到每条的 Headers（否则后续写入会踩到已下发出去的快照）
	f.EarlyHints[0].Headers[0][1] = "<origin>"
	c := cloneFlow(f)
	c.EarlyHints[0].Headers[0][1] = "<clone>"
	if f.EarlyHints[0].Headers[0][1] != "<origin>" {
		t.Error("cloneFlow 没深拷贝到 Headers —— 改克隆体会污染原对象")
	}

	// Summary 保留（历史批次是按 Summary 存进 IndexedDB 的，清了历史会话页签就永远空）
	sm := f.Summary()
	if len(sm.EarlyHints) != 1 {
		t.Fatalf("Summary 必须保留早期提示（与 trailers 同理），实得 %+v", sm.EarlyHints)
	}
	if sm.RespHeaders != nil {
		t.Error("Summary 仍然要清掉响应头（体积考虑），本次改动不该动它")
	}
}

// ---------- 5. 端到端：h2 客户端腿（现代站点主路径）----------

func TestEarlyHint_103CapturedOnH2ClientLeg(t *testing.T) {
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", "</h2.css>; rel=preload")
		w.WriteHeader(103)
		w.WriteHeader(200)
		_, _ = io.WriteString(w, "h2-body")
	})
	s, cm, addr := newH2Proxy(t)
	useUpstream(t, s, up)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	c := proxyClientVia(t, addr, cm, true) // 客户端腿走 h2 → 上游腿也跟随 h2
	resp, err := c.Get("https://example.com/h2hint")
	if err != nil {
		t.Fatalf("经代理请求失败: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.Proto != "HTTP/2.0" {
		t.Fatalf("客户端腿协议 = %s，期望 HTTP/2.0（没协商成 h2 就测不到 h2 上游的 1xx）", resp.Proto)
	}
	if string(body) != "h2-body" {
		t.Fatalf("正文 = %q", string(body))
	}

	f := waitFlow(t, ch)
	if len(f.EarlyHints) != 1 {
		t.Fatalf("h2 上游腿也要采集 103（现代站点的主路径），实得 %+v", f.EarlyHints)
	}
	if got := hintHeaderValue(f.EarlyHints[0], "Link"); got != "</h2.css>; rel=preload" {
		t.Errorf("h2 的 103 头不对：%q", got)
	}
	if _, ok := hintByCode(f.EarlyHints, 103); !ok {
		t.Error("hintByCode 辅助函数没找到 103")
	}
}
