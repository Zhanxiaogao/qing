package proxy

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"google.golang.org/protobuf/encoding/protowire"

	"qing/core/internal/certmgr"
	"qing/core/internal/testutil"
)

func buildGRPCFrame(flag byte, payload []byte) []byte {
	out := make([]byte, 5+len(payload))
	out[0] = flag
	binary.BigEndian.PutUint32(out[1:5], uint32(len(payload)))
	copy(out[5:], payload)
	return out
}

func buildSimpleProtoBytes(name string, code uint64) []byte {
	var b []byte
	b = protowire.AppendTag(b, 1, protowire.BytesType)
	b = protowire.AppendString(b, name)
	b = protowire.AppendTag(b, 2, protowire.VarintType)
	b = protowire.AppendVarint(b, code)
	return b
}

// TestP3_SSE_LiveIncrementalStream 验证 SSE 在长连接未结束时即可增量获取事件，结束后自动关闭。
func TestP3_SSE_LiveIncrementalStream(t *testing.T) {
	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:0", cm)
	s.SetSkipLocalhost(false)
	proxyAddr := startProxy(t, s)

	releaseSecond := make(chan struct{})
	releaseFinish := make(chan struct{})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fl, _ := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.WriteHeader(200)
		// 事件 1 跨两次 Write 发送，验证 chunk 边界拼接
		_, _ = io.WriteString(w, "id: ev-1\nevent: token\ndata: hel")
		fl.Flush()
		_, _ = io.WriteString(w, "lo\ndata: world\n\n")
		fl.Flush()

		<-releaseSecond
		_, _ = io.WriteString(w, "id: ev-2\nretry: 3000\ndata: {\"delta\":\"ok\"}\n\n")
		fl.Flush()

		<-releaseFinish
		_, _ = io.WriteString(w, "event: done\ndata: [DONE]\n\n")
		fl.Flush()
	}))
	defer up.Close()

	proxyURL, _ := url.Parse("http://" + proxyAddr)
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}

	doneCh := make(chan error, 1)
	go func() {
		resp, err := client.Get(up.URL + "/v1/chat/stream")
		if err != nil {
			doneCh <- err
			return
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		doneCh <- nil
	}()

	// 轮询等待第 1 条事件在流仍 open 时已落入 sseSession
	var flow *Flow
	deadline := time.Now().Add(testutil.RelaxUpper(3 * time.Second))
	for time.Now().Before(deadline) {
		for _, sm := range s.Flows() {
			if sm.Path == "/v1/chat/stream" {
				f := s.FlowByID(sm.ID)
				if f != nil && f.IsSSE {
					evs, open, _, _ := f.SnapshotSSE(0)
					if len(evs) >= 1 && open {
						flow = f
						break
					}
				}
			}
		}
		if flow != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if flow == nil {
		close(releaseSecond)
		close(releaseFinish)
		t.Fatalf("expected live SSE event while stream is still open")
	}
	evs1, open1, _, _ := flow.SnapshotSSE(0)
	if !open1 || len(evs1) != 1 || evs1[0].Event != "token" || evs1[0].ID != "ev-1" || evs1[0].Data != "hello\nworld" {
		t.Fatalf("unexpected live event 1: open=%v evs=%+v", open1, evs1)
	}

	// 放行第 2 条事件，验证 after=1 增量拉取
	close(releaseSecond)
	deadline = time.Now().Add(testutil.RelaxUpper(2 * time.Second))
	var evs2 []SSEEvent
	for time.Now().Before(deadline) {
		evs2, _, _, _ = flow.SnapshotSSE(1)
		if len(evs2) >= 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(evs2) != 1 || evs2[0].Retry != 3000 || evs2[0].Data != `{"delta":"ok"}` {
		t.Fatalf("unexpected incremental event 2: %+v", evs2)
	}

	// 结束流，验证全部 3 条且 open=false
	close(releaseFinish)
	if err := <-doneCh; err != nil {
		t.Fatalf("SSE client failed: %v", err)
	}
	all, openEnd, total, _ := flow.SnapshotSSE(0)
	if openEnd || total != 3 || len(all) != 3 || all[2].Event != "done" || all[2].Data != "[DONE]" {
		t.Fatalf("unexpected final SSE state: open=%v total=%d all=%+v", openEnd, total, all)
	}
}

// TestP3_GRPC_DeframeAndGzipZstdDecompress 验证多帧 gRPC 解帧 + gzip/zstd 解压 + wire 降级。
func TestP3_GRPC_DeframeAndGzipZstdDecompress(t *testing.T) {
	p1 := buildSimpleProtoBytes("alice", 42)
	p2 := buildSimpleProtoBytes("bob", 99)

	// gzip 压缩第 2 帧
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write(p2)
	_ = gw.Close()

	stream := append(buildGRPCFrame(0x00, p1), buildGRPCFrame(0x01, gzBuf.Bytes())...)
	dec, err := DecodeGRPCFrames(stream, "application/grpc+proto", "gzip")
	if err != nil {
		t.Fatalf("DecodeGRPCFrames(gzip): %v", err)
	}
	if len(dec.Frames) != 2 {
		t.Fatalf("frames = %d, want 2", len(dec.Frames))
	}
	w0 := dec.Frames[0].Wire.(map[string]any)
	w1 := dec.Frames[1].Wire.(map[string]any)
	if w0["1"] != "alice" || w0["2"] != uint64(42) {
		t.Fatalf("frame 0 wire mismatch: %+v", w0)
	}
	if !dec.Frames[1].Compressed || w1["1"] != "bob" || w1["2"] != uint64(99) {
		t.Fatalf("frame 1 wire mismatch: compressed=%v wire=%+v", dec.Frames[1].Compressed, w1)
	}

	// zstd 压缩验证
	var zBuf bytes.Buffer
	zw, _ := zstd.NewWriter(&zBuf)
	_, _ = zw.Write(p1)
	_ = zw.Close()
	decZ, err := DecodeGRPCFrames(buildGRPCFrame(0x01, zBuf.Bytes()), "application/grpc", "zstd")
	if err != nil || len(decZ.Frames) != 1 {
		t.Fatalf("DecodeGRPCFrames(zstd) failed: err=%v dec=%+v", err, decZ)
	}
	wz := decZ.Frames[0].Wire.(map[string]any)
	if wz["1"] != "alice" {
		t.Fatalf("zstd decoded frame mismatch: %+v", wz)
	}
}

// TestP3_GRPCWebText_MultiChunkAndTrailers 验证 grpc-web-text 多段 base64 拼接 + Trailer 帧提取。
func TestP3_GRPCWebText_MultiChunkAndTrailers(t *testing.T) {
	msgFrame := buildGRPCFrame(0x00, buildSimpleProtoBytes("web-user", 7))
	trailerFrame := buildGRPCFrame(0x80, []byte("grpc-status: 0\r\ngrpc-message: ok\r\n"))

	// 两个独立带 padding 的 base64 块直接拼接（浏览器 grpc-web 真实输出格式）
	joinedB64 := base64.StdEncoding.EncodeToString(msgFrame) + base64.StdEncoding.EncodeToString(trailerFrame)

	dec, err := DecodeGRPCFrames([]byte(joinedB64), "application/grpc-web-text+proto", "")
	if err != nil {
		t.Fatalf("DecodeGRPCFrames(grpc-web-text): %v", err)
	}
	if !dec.IsGRPCWeb || !dec.IsGRPCWebText || len(dec.Frames) != 1 {
		t.Fatalf("unexpected grpc-web-text meta: %+v", dec)
	}
	w0 := dec.Frames[0].Wire.(map[string]any)
	if w0["1"] != "web-user" {
		t.Fatalf("frame 0 wire = %+v", w0)
	}
	if len(dec.Trailers) != 2 || dec.Trailers[0][0] != "grpc-status" || dec.Trailers[0][1] != "0" {
		t.Fatalf("trailers mismatch: %+v", dec.Trailers)
	}
}

// TestP3_ProtoSchema_CompileAutoMatchAndRules 验证 .proto 编译、gRPC Service 自动匹配、规则匹配与手动覆盖。
func TestP3_ProtoSchema_CompileAutoMatchAndRules(t *testing.T) {
	dir := t.TempDir()
	protoSrc := `syntax = "proto3";
package demo;

message HelloReq {
  string user_name = 1;
  uint64 request_id = 2;
}

message HelloResp {
  string greeting = 1;
  uint64 status_code = 2;
}

service EchoService {
  rpc SayHello (HelloReq) returns (HelloResp);
}
`
	if err := os.WriteFile(filepath.Join(dir, "echo.proto"), []byte(protoSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	reg := NewProtoRegistry()
	st := reg.Load(ProtoSchemaConfig{
		Sources: []string{dir},
		Rules: []ProtoMatchRule{
			{
				ID:          "r1",
				Enabled:     true,
				HostPattern: "*.rawpb.test",
				PathPattern: "/v1/user/*",
				ReqMessage:  "demo.HelloReq",
				RespMessage: "demo.HelloResp",
			},
		},
	})
	if len(st.Errors) > 0 || st.FileCount != 1 || len(st.Methods) != 1 {
		t.Fatalf("unexpected compile status: %+v", st)
	}

	// 1) gRPC Service 路径零配置自动匹配
	reqFrame := buildGRPCFrame(0x00, buildSimpleProtoBytes("qing", 1001))
	dec1, err := reg.DecodePayload(reqFrame, "application/grpc", "", "api.demo.io", "/demo.EchoService/SayHello", "req", "")
	if err != nil {
		t.Fatalf("DecodePayload(service): %v", err)
	}
	if dec1.MatchedBy != "service" || len(dec1.Frames) != 1 || !dec1.Frames[0].SchemaMatched {
		t.Fatalf("expected service match, got %+v", dec1)
	}
	jm1 := dec1.Frames[0].JSON.(map[string]any)
	if jm1["user_name"] != "qing" {
		t.Fatalf("expected user_name=qing, got %+v", jm1)
	}

	// 2) 规则匹配裸 Protobuf
	respBytes := buildSimpleProtoBytes("hello qing", 200)
	dec2, err := reg.DecodePayload(respBytes, "application/x-protobuf", "", "api.rawpb.test", "/v1/user/info", "resp", "")
	if err != nil {
		t.Fatalf("DecodePayload(rule): %v", err)
	}
	if dec2.MatchedBy != "rule" || !dec2.Frames[0].SchemaMatched {
		t.Fatalf("expected rule match, got %+v", dec2)
	}
	jm2 := dec2.Frames[0].JSON.(map[string]any)
	if jm2["greeting"] != "hello qing" {
		t.Fatalf("expected greeting='hello qing', got %+v", jm2)
	}

	// 3) 显式指定 Message 覆盖
	dec3, err := reg.DecodePayload(respBytes, "application/x-protobuf", "", "unknown.host", "/other", "resp", "demo.HelloResp")
	if err != nil || dec3.MatchedBy != "explicit" || !dec3.Frames[0].SchemaMatched {
		t.Fatalf("expected explicit match, err=%v dec=%+v", err, dec3)
	}
}
