package uisrv

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
)

func TestP3_ProtoConfigAndDecodeAPI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", dir)
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	pSrv := proxy.New("127.0.0.1:0", cm)
	ui := New(pSrv, cm, Config{ProxyType: "http", ListenIP: "127.0.0.1", Port: 9000, AutoDecrypt: true})

	// 1) POST /api/proto/config 使用内联 .proto 编译并落盘
	cfgBody := map[string]any{
		"inline": []map[string]string{
			{
				"name": "ping.proto",
				"content": `syntax = "proto3";
package test;
message PingReq { string msg = 1; }
message PingResp { string reply = 1; }
service PingService { rpc Ping(PingReq) returns (PingResp); }
`,
			},
		},
	}
	b, _ := json.Marshal(cfgBody)
	req := httptest.NewRequest(http.MethodPost, "/api/proto/config", bytes.NewReader(b))
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	ui.mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("POST /api/proto/config = %d, body=%s", rec.Code, rec.Body.String())
	}

	// 2) POST /api/proto/decode 用 rawB64 触发 gRPC 解帧 + Service 自动匹配
	var pb []byte
	pb = protowire.AppendTag(pb, 1, protowire.BytesType)
	pb = protowire.AppendString(pb, "pong-from-server")
	frame := make([]byte, 5+len(pb))
	binary.BigEndian.PutUint32(frame[1:5], uint32(len(pb)))
	copy(frame[5:], pb)

	decReq, _ := json.Marshal(map[string]any{
		"rawB64":      base64.StdEncoding.EncodeToString(frame),
		"contentType": "application/grpc",
		"path":        "/test.PingService/Ping",
		"side":        "resp",
	})
	req2 := httptest.NewRequest(http.MethodPost, "/api/proto/decode", bytes.NewReader(decReq))
	req2.RemoteAddr = "127.0.0.1:12345"
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	ui.mux.ServeHTTP(rec2, req2)
	if rec2.Code != 200 {
		t.Fatalf("POST /api/proto/decode = %d, body=%s", rec2.Code, rec2.Body.String())
	}
	var out struct {
		OK        bool   `json:"ok"`
		MatchedBy string `json:"matchedBy"`
		Frames    []struct {
			SchemaMatched bool           `json:"schemaMatched"`
			JSON          map[string]any `json:"json"`
		} `json:"frames"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal decode resp: %v", err)
	}
	if !out.OK || out.MatchedBy != "service" || len(out.Frames) != 1 || !out.Frames[0].SchemaMatched || out.Frames[0].JSON["reply"] != "pong-from-server" {
		t.Fatalf("unexpected decode result: %+v (raw=%s)", out, rec2.Body.String())
	}

	// 3) 重启恢复 proto_schemas.json 验证
	pSrv2 := proxy.New("127.0.0.1:0", cm)
	ui2 := New(pSrv2, cm, Config{ProxyType: "http", ListenIP: "127.0.0.1", Port: 9000, AutoDecrypt: true})
	st2 := ui2.srv.ProtoRegistry().Status()
	if st2.FileCount != 1 || len(st2.Methods) != 1 {
		t.Fatalf("expected persisted proto schemas to reload, got %+v", st2)
	}
}
