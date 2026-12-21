package uisrv

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"qing/core/internal/grpcclient"
	"qing/core/internal/proxy"
	"qing/core/internal/rest"
	"qing/core/internal/testutil"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func newTestGRPCUIServer(t *testing.T) *Server {
	t.Helper()
	ps := proxy.New("127.0.0.1:0", nil)
	srv := &Server{
		srv:           ps,
		mux:           http.NewServeMux(),
		ui:            newUIAssets(),
		bundler:       newUIBundler(),
		cfgSubs:       make(map[chan configChangeEvent]struct{}),
		appMetaCache:  make(map[string]appMeta),
		appMetaPushed: make(map[string]struct{}),
		appMetaSubs:   make(map[chan int64]struct{}),
		pingBuckets:   make(map[string]*pingTokenBucket),
		configPath:    t.TempDir() + "/config.json",
	}
	srv.grpcStore = grpcclient.NewStore(t.TempDir())
	srv.grpcMgr = grpcclient.NewSessionManager(ps.ProtoRegistry())
	srv.restStore = rest.NewStore(t.TempDir())
	srv.mux.HandleFunc("/api/proto/config", srv.handleProtoConfig)
	srv.mux.HandleFunc("/api/proto/decode", srv.handleProtoDecode)
	srv.registerGRPCRoutes()
	srv.mux.HandleFunc("/", srv.handleUI)
	t.Cleanup(func() { srv.grpcMgr.CloseAll() })
	return srv
}

func TestProtoAndGRPCRoutesAndChildLibs(t *testing.T) {
	srv := newTestGRPCUIServer(t)
	h := srv.mux

	// 1. /api/proto/config inline compile + /api/proto/tree + /api/proto/sample + /api/proto/encode + /api/proto/decode
	inline := map[string]any{
		"inline": []map[string]string{{
			"name":    "u.proto",
			"content": `syntax="proto3"; package u; message Hello { string name = 1; } service S { rpc Hi(Hello) returns (Hello); }`,
		}},
	}
	b, _ := json.Marshal(inline)
	req := httptest.NewRequest(http.MethodPost, "/api/proto/config", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("POST /api/proto/config failed: %d %s", rec.Code, rec.Body.String())
	}

	reqTree := httptest.NewRequest(http.MethodGet, "/api/proto/tree", nil)
	recTree := httptest.NewRecorder()
	h.ServeHTTP(recTree, reqTree)
	if recTree.Code != 200 || !strings.Contains(recTree.Body.String(), `u.S`) {
		t.Fatalf("GET /api/proto/tree failed: %d %s", recTree.Code, recTree.Body.String())
	}

	reqEnc := httptest.NewRequest(http.MethodPost, "/api/proto/encode", bytes.NewReader([]byte(`{"message":"u.Hello","json":"{\"name\":\"qing\"}","format":"grpc"}`)))
	reqEnc.Header.Set("Content-Type", "application/json")
	recEnc := httptest.NewRecorder()
	h.ServeHTTP(recEnc, reqEnc)
	var encResp struct {
		OK     bool   `json:"ok"`
		RawHex string `json:"rawHex"`
	}
	if err := json.Unmarshal(recEnc.Body.Bytes(), &encResp); err != nil || !encResp.OK || encResp.RawHex == "" {
		t.Fatalf("POST /api/proto/encode failed: %d %s", recEnc.Code, recEnc.Body.String())
	}

	decBody, _ := json.Marshal(map[string]string{
		"rawHex":  encResp.RawHex,
		"format":  "grpc",
		"message": "u.Hello",
	})
	reqDec := httptest.NewRequest(http.MethodPost, "/api/proto/decode", bytes.NewReader(decBody))
	reqDec.Header.Set("Content-Type", "application/json")
	recDec := httptest.NewRecorder()
	h.ServeHTTP(recDec, reqDec)
	if recDec.Code != 200 || !strings.Contains(recDec.Body.String(), `"qing"`) {
		t.Fatalf("POST /api/proto/decode failed: %d %s", recDec.Code, recDec.Body.String())
	}

	// 1b. grpc-web-text encode -> rawText -> decode(rawText) 往返验证（避免双重 Base64）
	reqEncWT := httptest.NewRequest(http.MethodPost, "/api/proto/encode", bytes.NewReader([]byte(`{"message":"u.Hello","json":"{\"name\":\"webtext\"}","format":"grpc-web-text"}`)))
	reqEncWT.Header.Set("Content-Type", "application/json")
	recEncWT := httptest.NewRecorder()
	h.ServeHTTP(recEncWT, reqEncWT)
	var encWTResp struct {
		OK      bool   `json:"ok"`
		RawText string `json:"rawText"`
	}
	if err := json.Unmarshal(recEncWT.Body.Bytes(), &encWTResp); err != nil || !encWTResp.OK || encWTResp.RawText == "" {
		t.Fatalf("POST /api/proto/encode grpc-web-text failed: %d %s", recEncWT.Code, recEncWT.Body.String())
	}
	decWTBody, _ := json.Marshal(map[string]string{
		"rawText": encWTResp.RawText,
		"format":  "grpc-web-text",
		"message": "u.Hello",
	})
	reqDecWT := httptest.NewRequest(http.MethodPost, "/api/proto/decode", bytes.NewReader(decWTBody))
	reqDecWT.Header.Set("Content-Type", "application/json")
	recDecWT := httptest.NewRecorder()
	h.ServeHTTP(recDecWT, reqDecWT)
	if recDecWT.Code != 200 || !strings.Contains(recDecWT.Body.String(), `"webtext"`) {
		t.Fatalf("POST /api/proto/decode grpc-web-text failed: %d %s", recDecWT.Code, recDecWT.Body.String())
	}

	// 2. /grpc & /protobuf HTML 路由与 childlibs 裁剪（必须保留 tool_shortcuts_export.js 避免卡 bootMask）
	for _, tc := range []struct {
		route string
		want  string
		drop  string
	}{
		{"/grpc", "grpc_win.js", "protobuf_win.js"},
		{"/protobuf", "protobuf_win.js", "grpc_win.js"},
	} {
		t.Setenv("QING_UI_BUNDLE", "0")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.route, nil))
		if rr.Code != 200 {
			t.Fatalf("GET %s code=%d", tc.route, rr.Code)
		}
		html := rr.Body.String()
		if !strings.Contains(html, tc.want) {
			t.Fatalf("%s missing %s", tc.route, tc.want)
		}
		if strings.Contains(html, tc.drop) {
			t.Fatalf("%s should trim %s", tc.route, tc.drop)
		}
		if !strings.Contains(html, "tool_shortcuts_export.js") {
			t.Fatalf("%s must keep tool_shortcuts_export.js for initToolWindows & hideBootMask", tc.route)
		}
	}
}

func TestProtoMatchEndpointAndDescriptorUpload(t *testing.T) {
	srv := newTestGRPCUIServer(t)
	h := srv.mux

	fds := &descriptorpb.FileDescriptorSet{
		File: []*descriptorpb.FileDescriptorProto{{
			Name:    proto.String("ws.proto"),
			Package: proto.String("ws.v1"),
			Syntax:  proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{
				{
					Name: proto.String("UpFrame"),
					Field: []*descriptorpb.FieldDescriptorProto{{
						Name: proto.String("cmd"), Number: proto.Int32(1),
						Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Type:  descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
					}},
				},
				{
					Name: proto.String("DownFrame"),
					Field: []*descriptorpb.FieldDescriptorProto{{
						Name: proto.String("ack"), Number: proto.Int32(1),
						Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Type:  descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum(),
					}},
				},
			},
		}},
	}
	rawFDS, err := proto.Marshal(fds)
	if err != nil {
		t.Fatal(err)
	}

	cfgPayload, _ := json.Marshal(map[string]any{
		"descriptors": []map[string]string{{
			"name":    "ws.binpb",
			"dataB64": base64.StdEncoding.EncodeToString(rawFDS),
		}},
		"rules": []map[string]any{{
			"id":          "r-ws",
			"enabled":     true,
			"hostPattern": "ws.demo.local",
			"pathPattern": "/socket/*",
			"reqMessage":  "ws.v1.UpFrame",
			"respMessage": "ws.v1.DownFrame",
		}},
	})
	reqCfg := httptest.NewRequest(http.MethodPost, "/api/proto/config", bytes.NewReader(cfgPayload))
	reqCfg.Header.Set("Content-Type", "application/json")
	recCfg := httptest.NewRecorder()
	h.ServeHTTP(recCfg, reqCfg)
	if recCfg.Code != 200 || !strings.Contains(recCfg.Body.String(), `"ok":true`) {
		t.Fatalf("POST /api/proto/config with descriptor failed: %d %s", recCfg.Code, recCfg.Body.String())
	}

	reqMatch := httptest.NewRequest(http.MethodGet, "/api/proto/match?host=ws.demo.local&path=/socket/live", nil)
	recMatch := httptest.NewRecorder()
	h.ServeHTTP(recMatch, reqMatch)
	if recMatch.Code != 200 {
		t.Fatalf("GET /api/proto/match code=%d", recMatch.Code)
	}
	var matchResp struct {
		OK          bool   `json:"ok"`
		ReqMessage  string `json:"reqMessage"`
		RespMessage string `json:"respMessage"`
		MatchedReq  bool   `json:"matchedReq"`
		MatchedResp bool   `json:"matchedResp"`
	}
	if err := json.Unmarshal(recMatch.Body.Bytes(), &matchResp); err != nil {
		t.Fatalf("unmarshal matchResp: %v", err)
	}
	if !matchResp.OK || !matchResp.MatchedReq || !matchResp.MatchedResp ||
		matchResp.ReqMessage != "ws.v1.UpFrame" || matchResp.RespMessage != "ws.v1.DownFrame" {
		t.Fatalf("unexpected match response: %+v", matchResp)
	}
}

func TestGRPCEnvVarAndAuthExpansion(t *testing.T) {
	srv := newTestGRPCUIServer(t)
	h := srv.mux

	// Load schema
	st := srv.srv.ProtoRegistry().Load(proxy.ProtoSchemaConfig{
		Inline: []proxy.InlineProto{{
			Name:    "env.proto",
			Content: `syntax="proto3"; package env; message Req { string msg = 1; } service S { rpc Call(Req) returns (Req); }`,
		}},
	})
	if len(st.Errors) > 0 {
		t.Fatalf("compile errors: %v", st.Errors)
	}

	// Fake h2c upstream capturing Authorization, x-env-hdr and decoded request
	var gotAuth, gotCustom string
	var gotPayload []byte
	upMux := http.NewServeMux()
	upMux.HandleFunc("/env.S/Call", func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotCustom = r.Header.Get("X-Env-Hdr")
		var hdr [5]byte
		_, _ = r.Body.Read(hdr[:])
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(r.Body)
		gotPayload = buf.Bytes()
		w.Header().Set("Content-Type", "application/grpc+proto")
		w.Header().Set("Trailer", "Grpc-Status")
		fr, _ := proxy.EncodeGRPCFrame(gotPayload, "grpc", "")
		_, _ = w.Write(fr)
		w.Header().Set("Grpc-Status", "0")
	})
	upSrv := httptest.NewServer(h2c.NewHandler(upMux, &http2.Server{}))
	t.Cleanup(upSrv.Close)

	// Configure active REST environment
	envData := srv.restStore.Environments()
	envData.Environments = append(envData.Environments, rest.Environment{
		ID:   "env-staging",
		Name: "Staging",
		Variables: []rest.EnvVar{
			{Name: "grpc_host", Value: upSrv.Listener.Addr().String(), Enabled: true},
			{Name: "api_tok", Value: "secret-env-tok", Enabled: true},
			{Name: "hdr_val", Value: "from-env", Enabled: true},
			{Name: "greeting", Value: "hello-env", Enabled: true},
		},
	})
	envData.ActivatedID = "env-staging"
	if err := srv.restStore.SaveEnvironments(envData); err != nil {
		t.Fatal(err)
	}

	startBody, _ := json.Marshal(map[string]any{
		"sessionId":   "env-sess-1",
		"fullPath":    "/env.S/Call",
		"callType":    "unary",
		"payloadMode": "json",
		"payload":     `{"msg":"{{greeting}}"}`,
		"transport": map[string]any{
			"target":   "{{grpc_host}}",
			"protocol": "grpc-h2c",
			"metadata": [][2]string{{"X-Env-Hdr", "<<hdr_val>>"}},
			"auth": map[string]any{
				"mode":  "bearer",
				"token": "{{api_tok}}",
			},
		},
	})
	reqStart := httptest.NewRequest(http.MethodPost, "/api/grpc/session/start", bytes.NewReader(startBody))
	reqStart.Header.Set("Content-Type", "application/json")
	recStart := httptest.NewRecorder()
	h.ServeHTTP(recStart, reqStart)
	if recStart.Code != 200 || !strings.Contains(recStart.Body.String(), `"ok":true`) {
		t.Fatalf("POST /api/grpc/session/start failed: %d %s", recStart.Code, recStart.Body.String())
	}

	deadline := time.Now().Add(testutil.RelaxUpper(4 * time.Second))
	for time.Now().Before(deadline) {
		snap := srv.grpcMgr.State("env-sess-1", true)
		if snap.Status == "completed" || snap.Status == "error" {
			if snap.Status != "completed" {
				t.Fatalf("expected completed, got %+v", snap)
			}
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if gotAuth != "Bearer secret-env-tok" {
		t.Fatalf("expected expanded Bearer token, got %q", gotAuth)
	}
	if gotCustom != "from-env" {
		t.Fatalf("expected expanded metadata header, got %q", gotCustom)
	}
	if !bytes.Contains(gotPayload, []byte("hello-env")) {
		t.Fatalf("expected expanded payload containing hello-env, got %x", gotPayload)
	}
}

func TestGRPCDeleteThroughCSRFAndSummaryDetailAndEncodeBinary(t *testing.T) {
	srv := newTestGRPCUIServer(t)
	h := srv.csrfMiddleware(srv.mux)

	if err := srv.grpcStore.AddHistory(grpcclient.HistoryItem{
		ID:       "gh-csrf-1",
		Target:   "a:443",
		FullPath: "/pkg.S/Call",
		Payload:  `{"secret":"payload"}`,
		Status:   "completed",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.grpcStore.SavePreset(grpcclient.PresetItem{
		ID:       "gp-csrf-1",
		Name:     "P1",
		Target:   "a:443",
		FullPath: "/pkg.S/Call",
	}); err != nil {
		t.Fatal(err)
	}

	// Summary GET omits payload; detail ?id= returns full payload
	rrSum := httptest.NewRecorder()
	h.ServeHTTP(rrSum, httptest.NewRequest(http.MethodGet, "/api/grpc/history", nil))
	if rrSum.Code != 200 || strings.Contains(rrSum.Body.String(), "secret") {
		t.Fatalf("history summary must omit payload: %d %s", rrSum.Code, rrSum.Body.String())
	}
	rrDet := httptest.NewRecorder()
	h.ServeHTTP(rrDet, httptest.NewRequest(http.MethodGet, "/api/grpc/history?id=gh-csrf-1", nil))
	if rrDet.Code != 200 || !strings.Contains(rrDet.Body.String(), "secret") {
		t.Fatalf("history detail must return full payload: %d %s", rrDet.Code, rrDet.Body.String())
	}

	// DELETE without Content-Type must be rejected with 415
	rr415 := httptest.NewRecorder()
	h.ServeHTTP(rr415, httptest.NewRequest(http.MethodDelete, "/api/grpc/history?id=gh-csrf-1", nil))
	if rr415.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 without Content-Type, got %d", rr415.Code)
	}

	// DELETE with Content-Type: application/json succeeds through csrfMiddleware
	reqDelH := httptest.NewRequest(http.MethodDelete, "/api/grpc/history?id=gh-csrf-1", nil)
	reqDelH.Header.Set("Content-Type", "application/json")
	rrDelH := httptest.NewRecorder()
	h.ServeHTTP(rrDelH, reqDelH)
	if rrDelH.Code != 200 || strings.Contains(rrDelH.Body.String(), "gh-csrf-1") {
		t.Fatalf("DELETE history failed: %d %s", rrDelH.Code, rrDelH.Body.String())
	}

	reqDelP := httptest.NewRequest(http.MethodDelete, "/api/grpc/presets?id=gp-csrf-1", nil)
	reqDelP.Header.Set("Content-Type", "application/json")
	rrDelP := httptest.NewRecorder()
	h.ServeHTTP(rrDelP, reqDelP)
	if rrDelP.Code != 200 || strings.Contains(rrDelP.Body.String(), "gp-csrf-1") {
		t.Fatalf("DELETE preset failed: %d %s", rrDelP.Code, rrDelP.Body.String())
	}

	// POST /api/grpc/session/clear succeeds through csrfMiddleware
	reqClr := httptest.NewRequest(http.MethodPost, "/api/grpc/session/clear", strings.NewReader(`{"sessionId":"s-clr"}`))
	reqClr.Header.Set("Content-Type", "application/json")
	rrClr := httptest.NewRecorder()
	h.ServeHTTP(rrClr, reqClr)
	if rrClr.Code != 200 || !strings.Contains(rrClr.Body.String(), `"ok":true`) {
		t.Fatalf("POST /api/grpc/session/clear failed: %d %s", rrClr.Code, rrClr.Body.String())
	}

	// Binary encode omits rawText
	srv.srv.ProtoRegistry().Load(proxy.ProtoSchemaConfig{
		Inline: []proxy.InlineProto{{Name: "b.proto", Content: `syntax="proto3"; package b; message M { bytes data = 1; }`}},
	})
	reqEnc := httptest.NewRequest(http.MethodPost, "/api/proto/encode", strings.NewReader(`{"message":"b.M","json":"{\"data\":\"//8=\"}","format":"grpc"}`))
	reqEnc.Header.Set("Content-Type", "application/json")
	rrEnc := httptest.NewRecorder()
	h.ServeHTTP(rrEnc, reqEnc)
	if rrEnc.Code != 200 || strings.Contains(rrEnc.Body.String(), `"rawText"`) {
		t.Fatalf("binary grpc encode must omit rawText: %d %s", rrEnc.Code, rrEnc.Body.String())
	}

	// Save failure must NOT dirty in-memory ProtoRegistry
	badDir := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(badDir, []byte("not-a-dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv.configPath = filepath.Join(badDir, "config.json")
	reqFail := httptest.NewRequest(http.MethodPost, "/api/proto/config", strings.NewReader(`{"inline":[{"name":"dirty.proto","content":"syntax=\"proto3\"; package dirty; message ShouldNotExist { string x = 1; }"}]}`))
	reqFail.Header.Set("Content-Type", "application/json")
	rrFail := httptest.NewRecorder()
	h.ServeHTTP(rrFail, reqFail)
	if rrFail.Code != 500 {
		t.Fatalf("expected 500 on unwritable proto_schemas.json, got %d %s", rrFail.Code, rrFail.Body.String())
	}
	if _, ok := srv.srv.ProtoRegistry().MessageDescriptor("dirty.ShouldNotExist"); ok {
		t.Fatalf("failed save must not commit dirty schema to memory")
	}

	// Concurrent config Load and SetReflectionFiles smoke test (checked under -race)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			srv.srv.ProtoRegistry().Load(proxy.ProtoSchemaConfig{
				Inline: []proxy.InlineProto{{Name: "b.proto", Content: `syntax="proto3"; package b; message M { bytes data = 1; }`}},
			})
		}()
		go func() {
			defer wg.Done()
			srv.srv.ProtoRegistry().SetReflectionFiles(map[string][]*descriptorpb.FileDescriptorProto{
				"r:1": {{
					Name:    proto.String("r.proto"),
					Package: proto.String("r"),
					Syntax:  proto.String("proto3"),
					MessageType: []*descriptorpb.DescriptorProto{{
						Name: proto.String("Echo"),
					}},
				}},
			})
		}()
	}
	wg.Wait()
}
