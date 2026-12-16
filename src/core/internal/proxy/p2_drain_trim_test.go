package proxy

// P2 修复的回归测试。
//
// - P2-g：`handleMITMRequest` 的「断点中止 / http.NewRequest 失败」两分支在**流式**请求体
// （`rb.cap != nil`）下未排空 → 残余 body 污染隧道读循环里的下一条请求。
// - P2-a。

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"strconv"
	"testing"
)

// TestMITMNewRequestFailureDrainsStreamingBody 复现 P2-g。
//
// 场景：同一条隧道里，客户端先发一个**超过捕获上限**的请求（走流式分支，body 不预读），
// 紧接着发第二个普通请求。代理在第一个请求上因「构造出站请求失败」提前 return ——
// 修复前 body 一个字节都没读走，残留在 bufio.Reader 里，第二个请求必然解析错乱。
//
// 触发「构造出站请求失败」的办法：把 CONNECT 目标 host 造出一个空格（hostForURL 只裁 `:443`），
// 于是 f.URL = "https://ex ample.com/up1" → url.Parse 报 invalid character in host name。
func TestMITMNewRequestFailureDrainsStreamingBody(t *testing.T) {
	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	s.maxBodyCapture = 1024 // 远小于下面的 4096 → 强制走流式分支

	proxySide, clientSide := pairConns(t)

	const bigLen = 4096
	big := bytes.Repeat([]byte("A"), bigLen)
	first := "POST /up1 HTTP/1.1\r\nHost: ex ample.com\r\nContent-Length: " +
		strconv.Itoa(bigLen) + "\r\n\r\n"
	second := "GET /second HTTP/1.1\r\nHost: ex ample.com\r\n\r\n"

	// 客户端把「第一个请求（含大 body）+ 第二个请求」一次性写进同一条连接。
	go func() {
		_, _ = io.WriteString(clientSide, first)
		_, _ = clientSide.Write(big)
		_, _ = io.WriteString(clientSide, second)
	}()

	br := bufio.NewReader(proxySide)
	req1, err := http.ReadRequest(br)
	if err != nil {
		t.Fatalf("读第一个请求失败：%v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		// br 必须与读 req1 的是同一个 —— body 就挂在这个 reader 上。
		s.handleMITMRequest(proxySide, req1, "ex ample.com:443", br, "")
	}()
	<-done

	// 关键断言：排空生效后，同一个 reader 上的第二个请求必须能正确解析。
	//
	// ⚠ 只查 path 是不够的（第一版就这么写、A/B 时漏判）：残余的 'A' 会被**吸收进方法名**
	// token（request-line 变成 "AAAA…AGET /second HTTP/1.1"），path 仍能解析成 /second。
	// 必须连 Method 一起校验，才能看出 method 被污染。
	req2, err := http.ReadRequest(br)
	if err != nil {
		t.Fatalf("第二个请求解析失败：%v —— 隧道被上一个请求的残余 body 污染了", err)
	}
	if req2.Method != http.MethodGet || req2.URL.Path != "/second" {
		t.Fatalf("第二个请求 = %s %s，want GET /second（串流错位：残余 body 被并进了方法名）",
			req2.Method, req2.URL.Path)
	}
}
