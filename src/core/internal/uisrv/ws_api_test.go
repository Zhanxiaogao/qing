package uisrv

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"qing/core/internal/history"
	"qing/core/internal/proxy"
)

func wsTestAccept(key string) string {
	h := sha1.New()
	h.Write([]byte(key))
	h.Write([]byte("258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func wsTestServerFrame(opcode byte, payload []byte) []byte {
	var b bytes.Buffer
	b.WriteByte(0x80 | opcode)
	switch {
	case len(payload) < 126:
		b.WriteByte(byte(len(payload)))
	case len(payload) <= 0xFFFF:
		b.WriteByte(126)
		_ = binary.Write(&b, binary.BigEndian, uint16(len(payload)))
	default:
		b.WriteByte(127)
		_ = binary.Write(&b, binary.BigEndian, uint64(len(payload)))
	}
	b.Write(payload)
	return b.Bytes()
}

func TestWSAPI_BinaryRawB64CloseParseAndLosslessWSMsg(t *testing.T) {
	srv := newTestServerWithProxy(t)
	probeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("分配测试端口失败: %v", err)
	}
	proxyAddr := probeLn.Addr().String()
	_ = probeLn.Close()
	if err := srv.srv.StartBackground(proxyAddr); err != nil {
		t.Fatalf("启动代理失败: %v", err)
	}
	defer srv.srv.Stop()

	rawBin := []byte{0x00, 0xff, 0xfe, 0x89, 'P', 'N', 'G', 0x0d, 0x0a}
	closePayload := make([]byte, 2+len("bye-now"))
	binary.BigEndian.PutUint16(closePayload[:2], 1000)
	copy(closePayload[2:], "bye-now")

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		c, brw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = brw.WriteString(
			"HTTP/1.1 101 Switching Protocols\r\n" +
				"Upgrade: websocket\r\n" +
				"Connection: Upgrade\r\n" +
				"Sec-WebSocket-Accept: " + wsTestAccept(r.Header.Get("Sec-WebSocket-Key")) + "\r\n\r\n",
		)
		_ = brw.Flush()
		_, _ = c.Write(wsTestServerFrame(0x2, rawBin))
		_, _ = c.Write(wsTestServerFrame(0x8, closePayload))
		time.Sleep(120 * time.Millisecond)
	}))
	defer up.Close()
	upAddr := strings.TrimPrefix(up.URL, "http://")

	c, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("连接代理失败: %v", err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	_, err = c.Write([]byte(
		"GET http://" + upAddr + "/ws HTTP/1.1\r\n" +
			"Host: " + upAddr + "\r\n" +
			"Upgrade: websocket\r\n" +
			"Connection: Upgrade\r\n" +
			"Sec-WebSocket-Version: 13\r\n" +
			"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n",
	))
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("WS 握手失败: resp=%v err=%v", resp, err)
	}
	// 读完服务端发出的两帧并等待会话记录落库
	buf := make([]byte, 256)
	_, _ = br.Read(buf)
	_ = c.Close()

	var wsFlow *proxy.Flow
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, f := range srv.srv.Flows() {
			if f.IsWebSocket && strings.Contains(f.URL, "/ws") {
				msgs, _, _, _ := f.SnapshotWS(0)
				if len(msgs) >= 2 {
					wsFlow = f
					break
				}
			}
		}
		if wsFlow != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if wsFlow == nil {
		t.Fatal("未等到包含 2 帧的 WS 会话")
	}

	// 1) 验证 GET /api/flow/{id}/ws 返回 rawB64 与 closeCode/closeReason
	req := httptest.NewRequest(http.MethodGet, "/api/flow/"+wsFlow.ID+"/ws?after=0", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /ws 状态码=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Messages []struct {
			Seq         int    `json:"seq"`
			Kind        string `json:"kind"`
			RawB64      string `json:"rawB64"`
			CloseCode   int    `json:"closeCode"`
			CloseReason string `json:"closeReason"`
		} `json:"messages"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("解析 /ws JSON 失败: %v", err)
	}
	if payload.Total < 2 || len(payload.Messages) < 2 {
		t.Fatalf("返回消息不足: %+v", payload)
	}
	if payload.Messages[0].Kind != "binary" || payload.Messages[0].RawB64 != base64.StdEncoding.EncodeToString(rawBin) {
		t.Fatalf("二进制帧 rawB64 异常: %+v", payload.Messages[0])
	}
	if payload.Messages[1].Kind != "close" || payload.Messages[1].CloseCode != 1000 || payload.Messages[1].CloseReason != "bye-now" {
		t.Fatalf("Close 帧解析异常: %+v", payload.Messages[1])
	}

	// 2) 验证 GET /api/flow/{id}/wsmsg?seq=0 在无日志副本时按 RawB64 输出无损原始字节
	req2 := httptest.NewRequest(http.MethodGet, "/api/flow/"+wsFlow.ID+"/wsmsg?seq=0", nil)
	req2.RemoteAddr = "127.0.0.1:12345"
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("GET /wsmsg 状态码=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if !bytes.Equal(rec2.Body.Bytes(), rawBin) {
		t.Fatalf("/wsmsg 字节失真: got=%x want=%x", rec2.Body.Bytes(), rawBin)
	}

	// 3) 验证归档历史 /api/history/batch/{bid}/flow/{fid}/wsmsg?seq=0 同样无损还原 RawB64
	snap, err := marshalWSSnapshot(wsFlow)
	if err != nil {
		t.Fatalf("marshalWSSnapshot 失败: %v", err)
	}
	h := history.New(t.TempDir())
	srv.hist = h
	b, _, err := h.Save(history.SaveInput{
		AppRunID:  "run-ws",
		StartedAt: 1000,
		Flows: []history.FlowInput{{
			Flow:   wsFlow,
			WSJSON: snap,
		}},
	})
	if err != nil {
		t.Fatalf("保存历史失败: %v", err)
	}
	req3 := httptest.NewRequest(http.MethodGet, "/api/history/batch/"+b.ID+"/flow/"+wsFlow.ID+"/wsmsg?seq=0", nil)
	req3.RemoteAddr = "127.0.0.1:12345"
	rec3 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("GET 历史 /wsmsg 状态码=%d body=%s", rec3.Code, rec3.Body.String())
	}
	if !bytes.Equal(rec3.Body.Bytes(), rawBin) {
		t.Fatalf("历史 /wsmsg 字节失真: got=%x want=%x", rec3.Body.Bytes(), rawBin)
	}
}
