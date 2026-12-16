package proxy

// HTTP 尾字段（trailers）转发测试。
//
// 为什么必须端到端而不是只断言「函数把字段传下去了」：
// trailers 是**报文级**的东西，能丢在四个地方，任何一处静默丢掉都不报错：
// 1. 请求方向：标准库只有 chunked 请求才写尾字段（`if !chunked { t.Trailer = nil }`），
// 长度已知时设了也白设 —— 只有真跑起来才知道上游有没有收到；
// 2. 响应方向：framing 选错（写了 Content-Length）就再也装不下尾字段；
// 3. h2 腿：尾字段是独立的尾部 HEADERS 帧，与 h1 的 chunked 终止块是两套机制；
// 4. 记录进 Flow：值要等 body 读到 EOF 才有，早读会读到空表。
//
// 所以这里全部用「上游真的收到 / 客户端真的收到」来断言，并顺带核对 Flow 里的记录。

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// chunkedRequestWithTrailers 造一条「带尾字段的 chunked 上传」请求。
//
// 必须用 http.ReadRequest 解析而不是手搓 *http.Request：尾字段的值是读 body 到 EOF
// 时才由标准库填进 req.Trailer 的，手搓的结构体没有那套读取逻辑，测不到真实行为。
func chunkedRequestWithTrailers(t *testing.T, target, key, value string) *http.Request {
	t.Helper()
	raw := "POST " + target + " HTTP/1.1\r\n" +
		"Host: example.com\r\n" +
		"Content-Type: text/plain\r\n" +
		"Transfer-Encoding: chunked\r\n" +
		"Trailer: " + key + "\r\n" +
		"\r\n" +
		"4\r\nabcd\r\n" +
		"0\r\n" + key + ": " + value + "\r\n" +
		"\r\n"
	req, err := http.ReadRequest(bufio.NewReader(strings.NewReader(raw)))
	if err != nil {
		t.Fatalf("构造带尾字段的请求失败: %v", err)
	}
	// 前置断言：键此刻已声明（值为空），值要等 body 读完 —— 这正是转发时序的依据
	if _, ok := req.Trailer[http.CanonicalHeaderKey(key)]; !ok {
		t.Fatalf("前置条件不满足：req.Trailer 未声明 %s（实际 %v）", key, req.Trailer)
	}
	return req
}

// findFlow 从服务器里取回刚刚那条会话（测试里只产生一条）。
func findFlow(t *testing.T, s *Server) *Flow {
	t.Helper()
	flows := s.Flows()
	if len(flows) == 0 {
		t.Fatal("会话列表为空：该请求没有被记录")
	}
	return flows[len(flows)-1]
}

// trailerValue 从 [][2]string 里取某个键的值（测试用，键名大小写不敏感）。
func trailerValue(pairs [][2]string, key string) string {
	want := http.CanonicalHeaderKey(key)
	for _, p := range pairs {
		if http.CanonicalHeaderKey(p[0]) == want {
			return p[1]
		}
	}
	return ""
}

// ---------- 1. 请求方向：MITM（HTTPS）路径 ----------

func TestTrailer_RequestForwardedUpstream_MITM(t *testing.T) {
	var gotTrailer, gotBody string
	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body) // 必须先读到 EOF，尾字段才会被解出来
		gotBody = string(b)
		gotTrailer = r.Trailer.Get("X-Checksum")
		_, _ = io.WriteString(w, "ok")
	})

	req := chunkedRequestWithTrailers(t, "/upload", "X-Checksum", "deadbeef")
	res := runRaw(t, req, func(c net.Conn) {
		s.handleMITMRequest(c, req, "example.com:443", nil, "")
	})
	if res.protoErr != nil {
		t.Fatalf("%v", res.protoErr)
	}

	if gotBody != "abcd" {
		t.Fatalf("上游收到的正文 = %q，期望 \"abcd\"（改成 chunked 不能把 body 弄坏）", gotBody)
	}
	if gotTrailer != "deadbeef" {
		t.Fatalf("上游没有收到请求尾字段 X-Checksum（实际 %q）—— 请求方向的 trailers 被丢了", gotTrailer)
	}
	if f := findFlow(t, s); trailerValue(f.ReqTrailers, "X-Checksum") != "deadbeef" {
		t.Fatalf("Flow 未记录请求尾字段（reqTrailers=%v）", f.ReqTrailers)
	}
}

// ---------- 2. 响应方向：MITM 路径（h1 上游、chunked 尾字段） ----------

func TestTrailer_ResponseForwardedToClient_MITM(t *testing.T) {
	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		// 上游按 RFC 9112 §7.1.2 先声明再发：声明必须在写响应头之前
		w.Header().Set("Trailer", "X-Total-Sum")
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "body-part")
		w.Header().Set("X-Total-Sum", "42") // body 之后赋值 → 落进尾字段区
	})

	req := httptest.NewRequest(http.MethodGet, "http://example.com/sum", nil)
	res := runRaw(t, req, func(c net.Conn) {
		s.handleMITMRequest(c, req, "example.com:443", nil, "")
	})
	if res.protoErr != nil {
		t.Fatalf("%v（原始字节 %d）", res.protoErr, len(res.raw))
	}
	mustFramed(t, res.raw)
	if string(res.body) != "body-part" {
		t.Fatalf("正文 = %q，期望 \"body-part\"", string(res.body))
	}
	if got := res.resp.Trailer.Get("X-Total-Sum"); got != "42" {
		t.Fatalf("客户端没有收到响应尾字段 X-Total-Sum（实际 %q，Trailer=%v）—— 尾字段被静默丢弃",
			got, res.resp.Trailer)
	}
	if !strings.Contains(string(res.raw), "0\r\nX-Total-Sum: 42\r\n\r\n") {
		t.Fatalf("报文里没有按 RFC 9112 布局的尾字段区:\n%q", string(res.raw))
	}
	f := findFlow(t, s)
	if trailerValue(f.RespTrailers, "X-Total-Sum") != "42" {
		t.Fatalf("Flow 未记录响应尾字段（respTrailers=%v）", f.RespTrailers)
	}
}

// ---------- 3. 响应方向：隧道内明文路径（另一条手工分帧的实现） ----------

func TestTrailer_ResponseForwardedToClient_PlainTunnel(t *testing.T) {
	s, _ := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Trailer", "X-Cursor")
		_, _ = io.WriteString(w, "page1")
		w.Header().Set("X-Cursor", "next-page")
	})

	req := httptest.NewRequest(http.MethodGet, "http://example.com/list", nil)
	res := runRaw(t, req, func(c net.Conn) {
		s.handlePlainTunnelRequest(c, req, "example.com:80", nil, "")
	})
	if res.protoErr != nil {
		t.Fatalf("%v（原始字节 %d）", res.protoErr, len(res.raw))
	}
	mustFramed(t, res.raw)
	if string(res.body) != "page1" {
		t.Fatalf("正文 = %q，期望 \"page1\"", string(res.body))
	}
	if got := res.resp.Trailer.Get("X-Cursor"); got != "next-page" {
		t.Fatalf("隧道内明文路径没把响应尾字段转给客户端（实际 %q，Trailer=%v）", got, res.resp.Trailer)
	}
	if !strings.Contains(string(res.raw), "0\r\nX-Cursor: next-page\r\n\r\n") {
		t.Fatalf("报文里没有按 RFC 9112 布局的尾字段区:\n%q", string(res.raw))
	}
}

// ---------- 4. 请求方向：隧道内明文路径 ----------

func TestTrailer_RequestForwardedUpstream_PlainTunnel(t *testing.T) {
	var gotTrailer string
	s, _ := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		gotTrailer = r.Trailer.Get("X-Sig")
		_, _ = io.WriteString(w, "ok")
	})

	req := chunkedRequestWithTrailers(t, "/upload", "X-Sig", "s1g")
	res := runRaw(t, req, func(c net.Conn) {
		s.handlePlainTunnelRequest(c, req, "example.com:80", nil, "")
	})
	if res.protoErr != nil {
		t.Fatalf("%v", res.protoErr)
	}
	if gotTrailer != "s1g" {
		t.Fatalf("上游没有收到请求尾字段 X-Sig（实际 %q）", gotTrailer)
	}
}

// ---------- 5. h2 端到端：gRPC 形态的响应尾字段 ----------
//
// 这是 A5 最要紧的场景：gRPC 的 grpc-status / grpc-message 只在尾字段里，
// 而 gRPC 客户端**不会**预先声明 trailer 头 —— 上游用 TrailerPrefix 直接发，
// 正好覆盖「未声明也要能收、能转」这条路径。

func TestTrailer_ResponseForwardedToClient_H2(t *testing.T) {
	s, cm, proxyAddr := newH2Proxy(t)
	var upstreamProto string
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		upstreamProto = r.Proto
		w.Header().Set("Content-Type", "application/grpc")
		_, _ = w.Write([]byte{0, 0, 0, 0, 2, 0x08, 0x01}) // 假装一段 protobuf 消息
		// gRPC 的做法：不预声明，body 之后直接设尾字段
		w.Header().Set(http.TrailerPrefix+"Grpc-Status", "0")
		w.Header().Set(http.TrailerPrefix+"Grpc-Message", "OK")
	})
	useUpstream(t, s, up)

	client := proxyClientVia(t, proxyAddr, cm, true)
	resp, err := client.Get("https://example.com/helloworld.Greeter/SayHello")
	if err != nil {
		t.Fatalf("经代理请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.Proto != "HTTP/2.0" {
		t.Fatalf("客户端腿没走 h2：%s", resp.Proto)
	}
	if upstreamProto != "HTTP/2.0" {
		t.Fatalf("上游腿没走 h2：%s", upstreamProto)
	}
	if len(body) != 7 {
		t.Fatalf("响应体长度 = %d，期望 7", len(body))
	}
	if got := resp.Trailer.Get("Grpc-Status"); got != "0" {
		t.Fatalf("客户端没收到 grpc-status（实际 %q，Trailer=%v）—— gRPC 会报 missing grpc-status",
			got, resp.Trailer)
	}
	if got := resp.Trailer.Get("Grpc-Message"); got != "OK" {
		t.Fatalf("客户端没收到 grpc-message（实际 %q）", got)
	}
	f := findFlow(t, s)
	if trailerValue(f.RespTrailers, "Grpc-Status") != "0" {
		t.Fatalf("Flow 未记录 h2 响应尾字段（respTrailers=%v）", f.RespTrailers)
	}
}

// ---------- 6. 没有尾字段时，chunked 报文必须与补齐前逐字节一致 ----------

func TestTrailer_CloseWithoutTrailersIsByteIdentical(t *testing.T) {
	var buf strings.Builder
	cw := newChunkedWriter(&buf)
	if _, err := cw.Write([]byte("abc")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := cw.CloseWithTrailers(nil); err != nil {
		t.Fatalf("CloseWithTrailers(nil): %v", err)
	}
	if got, want := buf.String(), "3\r\nabc\r\n0\r\n\r\n"; got != want {
		t.Fatalf("无尾字段时的 chunked 报文变了：%q，期望 %q", got, want)
	}

	// 只声明没赋值（上游声明了却没发）→ 同样退化成原来的 `0\r\n\r\n`，
	// 绝不能凭空给客户端造一个空字段
	buf.Reset()
	cw = newChunkedWriter(&buf)
	_, _ = cw.Write([]byte("abc"))
	if err := cw.CloseWithTrailers(http.Header{"X-Never-Sent": nil}); err != nil {
		t.Fatalf("CloseWithTrailers(空值): %v", err)
	}
	if got, want := buf.String(), "3\r\nabc\r\n0\r\n\r\n"; got != want {
		t.Fatalf("只声明未赋值时不该写出尾字段：%q，期望 %q", got, want)
	}

	// 有值时按 `0\r\n` + 字段 + `\r\n` 布局，键名升序，多值拆成多行
	buf.Reset()
	cw = newChunkedWriter(&buf)
	_, _ = cw.Write([]byte("abc"))
	if err := cw.CloseWithTrailers(http.Header{"X-B": {"2", "3"}, "X-A": {"1"}}); err != nil {
		t.Fatalf("CloseWithTrailers: %v", err)
	}
	want := "3\r\nabc\r\n0\r\nX-A: 1\r\nX-B: 2\r\nX-B: 3\r\n\r\n"
	if got := buf.String(); got != want {
		t.Fatalf("尾字段区布局不对：%q，期望 %q", got, want)
	}

	// 重复 Close 不能重复写终止块（原实现的 done 语义必须保住）
	if err := cw.CloseWithTrailers(http.Header{"X-A": {"1"}}); err != nil {
		t.Fatalf("二次 Close: %v", err)
	}
	if got := buf.String(); got != want {
		t.Fatalf("二次 Close 写出了额外字节：%q", got)
	}
}
