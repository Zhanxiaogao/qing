package proxy

// 「长度未知（分块传输）」响应体的**先缓冲后决定**。
//
// 要修的缺陷：响应体改写 / 响应断点 / 响应脚本都要求拿到**完整正文**，
// 而此前的门控写死成 `resp.ContentLength >= 0 && <= maxBodyCapture` ——
// 长度未知（= 上游 `Transfer-Encoding: chunked`，或 h2 上游没给 content-length）
// 的响应被**直接判定为无法整读**，于是规则静默失效，用户只看到
// 「配了响应改写却没反应」。而现代动态接口（Nginx 动态内容、gzip 流式、
// 反代未缓冲、HTTP/2 上游）大量是分块传输 → 命中面很大。
//
// 为什么不能简单地「无条件整读」：整读意味着**先把正文全部收下再回写**，
// 对无限长/超大的响应会把内存打爆、把 SSE 卡死。所以这里加三道保护：
//
// 1. 上限 maxBodyCapture（512KB）：读满立刻转流式，绝不无限攒；
// 2. 首字节超时 respBufFirstByte：上游迟迟不吐第一个字节（长轮询/挂起的连接）→ 放弃缓冲；
// 3. 缓冲总时长 respBufTotal：已开始吐但太慢 → 放弃缓冲。
//
// 放弃缓冲时返回的 Pre + Rest 保证**字节零改动、零丢失**，代价只是首字节被推迟
// （最多 respBufTotal）——绝不会出现「改不了还更慢」或「读到一半把响应截断」。
//
// 为什么必须用后台 goroutine 泵：同步 `Read` 一旦阻塞就无法「超时改走流式」，
// 而上游迟迟不吐数据时正需要在不丢字节的前提下转向。

import (
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// 响应体缓冲的三个阈值。
//
// 取值理由：正常 API 的首字节通常在几十毫秒内到达，2s 足够覆盖「后端慢查询」这类
// 一次性响应；5s 的总缓冲上限保证「上游慢慢吐」的场景最多只多等 5 秒就能回落到
// 现状的流式转发，不会把客户端吊到超时。
//
// 两个超时阈值以 Server 字段存放（默认取这里的常量），单测可以把它们调到毫秒级，
// 不必为了跑断言真等 7 秒。
const (
	defaultRespBufFirstByte = 2 * time.Second
	defaultRespBufTotal     = 5 * time.Second
	respPumpChunk           = 32 * 1024
)

// respBufResult 是 bufferUnknownRespBody 的结果。
//
// 两种互斥的形态：
// - Complete = true：Body 是**完整正文**（原始字节，未解码），调用方照常走
// 「解码 → 规则 → 断点 → 脚本 → 重算长度头」的整读分支；
// - Complete = false：调用方必须先原样写出 Pre，再从 Rest 继续流式转发。
type respBufResult struct {
	Complete bool
	Body     []byte
	Pre      []byte
	Rest     io.ReadCloser
	// Trunc 表示已缓冲字节达到 maxBodyCapture（展示副本按上限截断）。
	Trunc bool
	// GaveUp 表示是**超时**放弃（而非读满上限），用于生成提示文案。
	GaveUp bool
}

// isStreamingContentType 判断响应类型是否「本质上是流」——这类一律不缓冲。
//
// 判据刻意收窄：只认明确声明了流式语义的类型，不做「看起来像流」的猜测。
// SSE / ndjson 的响应**本来就没有「完整正文」的概念**（改写了也没意义，
// 而且一缓冲就把实时性毁掉），所以对它们保持现状的逐段 Flush 转发。
func isStreamingContentType(ct string) bool {
	c := strings.ToLower(strings.TrimSpace(ct))
	if c == "" {
		return false
	}
	if i := strings.IndexByte(c, ';'); i >= 0 {
		c = strings.TrimSpace(c[:i])
	}
	switch c {
	case "text/event-stream", // SSE
		"application/x-ndjson", "application/ndjson", "application/stream+json",
		"multipart/x-mixed-replace": // MJPEG 之类的持续替换流
		return true
	}
	return false
}

// isNoBufferRespContentType 判断未知长度响应是否应跳过「先缓冲再转发」。
// 在 SSE/ndjson 之外额外排除 gRPC/gRPC-Web（保实时流首字节），同时不影响 bodyspool 落盘历史解码。
func isNoBufferRespContentType(ct string) bool {
	return isStreamingContentType(ct) || IsGRPCContentType(ct)
}

// isBinaryProtoContentType 判断是否为不应经 decodeContent(escapeBinary) 改写回包的二进制协议类型。
func isBinaryProtoContentType(ct string) bool {
	if IsGRPCContentType(ct) {
		return true
	}
	c := strings.ToLower(strings.TrimSpace(ct))
	if i := strings.IndexByte(c, ';'); i >= 0 {
		c = strings.TrimSpace(c[:i])
	}
	return c == "application/x-protobuf" || c == "application/protobuf" || c == "application/grpc"
}

// respAllowsBody 判断该状态码是否**允许**带正文（RFC 9110）。
//
// 1xx / 204 / 304 不得带正文，对它们做「先缓冲后决定」会把 framing 头写错
// （例如给 204 补一个 Content-Length），因此这类响应直接跳过缓冲走原逻辑。
func respAllowsBody(resp *http.Response) bool {
	if resp == nil {
		return false
	}
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotModified {
		return false
	}
	return !(resp.StatusCode >= 100 && resp.StatusCode < 200)
}

// ---- 后台读泵 ----

// respPump 把响应体切成块投递到 channel，让「缓冲」与「流式」两种消费方式
// 共用同一份已读出的字节，从而做到放弃缓冲时**零丢失**。
type respPump struct {
	src  io.ReadCloser
	ch   chan []byte
	err  chan error
	done chan struct{}
	once sync.Once
}

func newRespPump(src io.ReadCloser) *respPump {
	p := &respPump{
		src:  src,
		ch:   make(chan []byte, 4),
		err:  make(chan error, 1),
		done: make(chan struct{}),
	}
	go p.run()
	return p
}

// run 持续读源并投递；读出错或 EOF 时先投错误再关 ch（顺序保证消费端
// 一定是「先读到全部数据、再拿到错误」，见 pumpReader.Read）。
func (p *respPump) run() {
	defer close(p.ch)
	for {
		buf := make([]byte, respPumpChunk)
		n, err := p.src.Read(buf)
		if n > 0 {
			select {
			case p.ch <- buf[:n]:
			case <-p.done:
				return
			}
		}
		if err != nil {
			select {
			case p.err <- err:
			case <-p.done:
			}
			return
		}
	}
}

// stop 让泵尽快退出（不关底层 body —— 那是调用方 defer 的职责）。
func (p *respPump) stop() { p.once.Do(func() { close(p.done) }) }

// lastErr 取走泵记录的结束原因；没有记录（被 stop 掐断）时按 EOF 处理。
func (p *respPump) lastErr() error {
	select {
	case e := <-p.err:
		if e == nil {
			return io.EOF
		}
		return e
	default:
		return io.EOF
	}
}

// pumpReader 把泵的块重新拼成 io.ReadCloser，直接喂给现有的流式转发循环。
//
// 读顺序天然正确：run 是在同一个 goroutine 里「先投数据块、再投错误、最后 close(ch)」，
// 所以这里只要一直从 ch 取到 `ok == false`，再从 err 取原因即可。
type pumpReader struct {
	p        *respPump
	cur      []byte
	finished bool
	err      error
}

func (r *pumpReader) Read(b []byte) (int, error) {
	for len(r.cur) == 0 {
		if r.finished {
			return 0, r.err
		}
		chunk, ok := <-r.p.ch
		if !ok {
			r.finished = true
			r.err = r.p.lastErr()
			return 0, r.err
		}
		r.cur = chunk
	}
	n := copy(b, r.cur)
	r.cur = r.cur[n:]
	return n, nil
}

func (r *pumpReader) Close() error {
	r.p.stop()
	return r.p.src.Close()
}

// ---- 主流程 ----

// bufFirstByteTimeout / bufTotalTimeout 取阈值，未初始化（零值）时回落到默认常量 ——
// 避免直接构造 `Server{}`（不经过 New）的地方拿到 0 导致「立刻超时」。
func (s *Server) bufFirstByteTimeout() time.Duration {
	if s.respBufFirstByte <= 0 {
		return defaultRespBufFirstByte
	}
	return s.respBufFirstByte
}

func (s *Server) bufTotalTimeout() time.Duration {
	if s.respBufTotal <= 0 {
		return defaultRespBufTotal
	}
	return s.respBufTotal
}

// bufferUnknownRespBody 对「长度未知」的响应体做先缓冲后决定。
//
// 调用前提：调用方已判定正文需要参与改写（wantRespBody）、长度未知、
// 且 Content-Type 不是流式类型。副作用：会立即开始读取 resp.Body。
func (s *Server) bufferUnknownRespBody(resp *http.Response) respBufResult {
	p := newRespPump(resp.Body)
	var buf []byte

	first := time.NewTimer(s.bufFirstByteTimeout())
	defer first.Stop()
	var total *time.Timer
	var totalC <-chan time.Time
	defer func() {
		if total != nil {
			total.Stop()
		}
	}()
	giveUp := func() respBufResult {
		return respBufResult{Pre: buf, Rest: &pumpReader{p: p}, GaveUp: true}
	}

	for {
		select {
		case chunk, ok := <-p.ch:
			if !ok {
				// 泵已结束：只有正常读完（EOF）才算「拿到完整正文」。
				// 中途出错（上游断流）时已收到的字节仍然有效，但不能当完整正文用 ——
				// 否则会被规则改写后按完整响应回写，客户端拿到的是半截。
				if err := p.lastErr(); err != nil && err != io.EOF {
					return respBufResult{Pre: buf, Rest: &pumpReader{p: p}}
				}
				return respBufResult{Complete: true, Body: buf}
			}
			if total == nil {
				// 首字节到了：之后的时限从此刻起算（前面那段等的是「上游肯不肯说话」）
				first.Stop()
				total = time.NewTimer(s.bufTotalTimeout())
				totalC = total.C
			}
			buf = append(buf, chunk...)
			if int64(len(buf)) >= s.maxBodyCapture {
				return respBufResult{Pre: buf, Rest: &pumpReader{p: p}, Trunc: true}
			}
		case <-first.C:
			return giveUp()
		case <-totalC:
			return giveUp()
		}
	}
}
