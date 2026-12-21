package uisrv

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"qing/core/internal/proxy"
	"qing/core/internal/rest"
)

func newTestWSUIServer(t *testing.T) *Server {
	t.Helper()
	srv := &Server{
		mux:           http.NewServeMux(),
		cfgSubs:       make(map[chan configChangeEvent]struct{}),
		appMetaCache:  make(map[string]appMeta),
		appMetaPushed: make(map[string]struct{}),
		appMetaSubs:   make(map[chan int64]struct{}),
		pingBuckets:   make(map[string]*pingTokenBucket),
	}
	srv.restStore = rest.NewStore(t.TempDir())
	srv.restClient = rest.NewClient(srv.restStore, &uisrvRestBridge{a: srv})
	srv.wsClient = rest.NewWSManager(srv.restStore, &uisrvRestBridge{a: srv})
	srv.registerRESTRoutes()
	t.Cleanup(func() { srv.wsClient.CloseAll() })
	return srv
}

func TestWSClientAPI_SelfLoopBlocked(t *testing.T) {
	srv := newTestWSUIServer(t)
	body, _ := json.Marshal(map[string]interface{}{
		"tabKey": "ws:loop",
		"ws": rest.WSConfig{
			Type: "ws",
			URL:  rest.URLSpec{Base: "ws://127.0.0.1:9001/api/rest/ws/stream"},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/rest/ws/connect", bytes.NewReader(body))
	req.Host = "127.0.0.1:9001"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)

	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if out.OK || out.Error == "" {
		t.Fatalf("应拦截指向管理端口的 WS 连接，实际: %+v", out)
	}
}

func TestWSClientAPI_FromFlowReturnsWS(t *testing.T) {
	srv := newTestWSUIServer(t)
	body, _ := json.Marshal(map[string]interface{}{
		"flow": &proxy.Flow{
			ID:          "f-ws-1",
			Scheme:      "http",
			Host:        "example.com",
			Path:        "/ws",
			URL:         "http://example.com/ws",
			IsWebSocket: true,
			ReqHeaders: [][2]string{
				{"Upgrade", "websocket"},
				{"Sec-WebSocket-Protocol", "chat"},
			},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/rest/from-flow", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)

	var out struct {
		OK   bool          `json:"ok"`
		Kind string        `json:"kind"`
		WS   rest.WSConfig `json:"ws"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if !out.OK || out.Kind != "ws" || !strings.HasPrefix(out.WS.URL.Base, "ws://") {
		t.Fatalf("from-flow 未正确返回 ws 配置: %+v", out)
	}
	if len(out.WS.Subprotocols) != 1 || out.WS.Subprotocols[0] != "chat" {
		t.Fatalf("from-flow 子协议提取失败: %+v", out.WS.Subprotocols)
	}
}
