package rest

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	"qing/core/internal/proxy"
)

func TestAPIItemFromFlow_URLFallbackAndQueryAndHost(t *testing.T) {
	f := &proxy.Flow{
		ID:       "f1",
		Method:   "post",
		Scheme:   "https",
		Host:     "api.example.com",
		Path:     "/v1/items?a=1&b=100%ZZ&flag=#sec",
		Protocol: "HTTP/2",
		ReqHeaders: [][2]string{
			{":method", "POST"},
			{"Host", "api.example.com:443"},
			{"Content-Length", "15"},
			{"Cookie", "sid=abc; theme=dark"},
			{"Authorization", "Bearer tok-123"},
			{"Content-Type", "application/json"},
		},
		ReqBody: `{"ok":true}`,
	}
	item := APIItemFromFlow(f, nil, DefaultRequestSettings())
	if item.Method != "POST" {
		t.Fatalf("method = %q, want POST", item.Method)
	}
	if item.URL.Base != "https://api.example.com/v1/items" || item.URL.Fragment != "sec" {
		t.Fatalf("unexpected url spec: %+v", item.URL)
	}
	if len(item.URL.Query) != 3 || item.URL.Query[1].Value != "100%ZZ" {
		t.Fatalf("query decode fallback failed: %+v", item.URL.Query)
	}
	if item.Settings.Protocol != "http2" {
		t.Fatalf("protocol = %q, want http2", item.Settings.Protocol)
	}
	// Host 与伪头、Content-Length 应被剥离，Cookie 与 Authorization 应保留
	var hasCookie, hasAuth bool
	for _, h := range item.Headers {
		if strings.EqualFold(h.Key, "Host") || strings.HasPrefix(h.Key, ":") || strings.EqualFold(h.Key, "Content-Length") {
			t.Fatalf("unexpected auto header retained: %+v", h)
		}
		if strings.EqualFold(h.Key, "Cookie") {
			hasCookie = true
		}
		if strings.EqualFold(h.Key, "Authorization") {
			hasAuth = true
		}
	}
	if !hasCookie || !hasAuth {
		t.Fatalf("expected Cookie & Authorization preserved, got %+v", item.Headers)
	}
	if item.Body.Mode != "json" || item.Body.Text != `{"ok":true}` {
		t.Fatalf("unexpected body: %+v", item.Body)
	}
}

func TestAPIItemFromFlow_MultipartAndGzipAndBinary(t *testing.T) {
	// 1. Multipart 含单行、多行、自定义头与文件
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("title", "hello")
	_ = mw.WriteField("bio", "line1\nline2")
	ph := make(textproto.MIMEHeader)
	ph.Set("Content-Disposition", `form-data; name="meta"`)
	ph.Set("Content-Type", "application/json")
	pw, _ := mw.CreatePart(ph)
	_, _ = pw.Write([]byte(`{"a":1}`))
	fw, _ := mw.CreateFormFile("avatar", "pic.png")
	_, _ = fw.Write([]byte{0x89, 0x50, 0x4e, 0x47, 0x00, 0x01})
	_ = mw.Close()

	f := &proxy.Flow{
		ID:     "f-mp",
		Method: "POST",
		URL:    "https://up.example.com/upload",
		ReqHeaders: [][2]string{
			{"Content-Type", mw.FormDataContentType()},
			{"X-Trace", "1"},
		},
	}
	item := APIItemFromFlow(f, buf.Bytes(), DefaultRequestSettings())
	if item.Body.Mode != "multipart" || len(item.Body.Multiparts) != 4 {
		t.Fatalf("multipart parse failed: mode=%s len=%d", item.Body.Mode, len(item.Body.Multiparts))
	}
	if item.Body.Multiparts[1].Type != 1 || item.Body.Multiparts[3].Type != 2 || item.Body.Multiparts[3].FileName != "pic.png" {
		t.Fatalf("unexpected multipart parts: %+v", item.Body.Multiparts)
	}
	if len(item.Body.Multiparts[2].Headers) != 1 || item.Body.Multiparts[2].Headers[0].Value != "application/json" {
		t.Fatalf("part custom header lost: %+v", item.Body.Multiparts[2].Headers)
	}
	for _, h := range item.Headers {
		if strings.EqualFold(h.Key, "Content-Type") {
			t.Fatalf("old multipart Content-Type should be stripped")
		}
	}

	// 2. Gzip 请求体解压与剥离 Content-Encoding
	var gz bytes.Buffer
	gw := gzip.NewWriter(&gz)
	_, _ = gw.Write([]byte("a=1&b=hello+world"))
	_ = gw.Close()
	fgz := &proxy.Flow{
		ID:     "f-gz",
		Method: "POST",
		URL:    "https://api.example.com/form",
		ReqHeaders: [][2]string{
			{"Content-Type", "application/x-www-form-urlencoded"},
			{"Content-Encoding", "gzip"},
		},
		ReqBodyRawB64: base64.StdEncoding.EncodeToString(gz.Bytes()),
	}
	itemGz := APIItemFromFlow(fgz, nil, DefaultRequestSettings())
	if itemGz.Body.Mode != "urlencode" || len(itemGz.Body.Urlencodes) != 2 || itemGz.Body.Urlencodes[1].Value != "hello world" {
		t.Fatalf("gzip urlencode failed: %+v", itemGz.Body)
	}
	for _, h := range itemGz.Headers {
		if strings.EqualFold(h.Key, "Content-Encoding") {
			t.Fatalf("Content-Encoding should be stripped after decompression")
		}
	}

	// 3. Binary 请求体
	binBytes := []byte{0x00, 0x01, 0x02, 0xff}
	fbin := &proxy.Flow{
		ID:            "f-bin",
		Method:        "PUT",
		URL:           "https://api.example.com/files/payload.bin",
		ReqHeaders:    [][2]string{{"Content-Type", "application/octet-stream"}},
		ReqBodyRawB64: base64.StdEncoding.EncodeToString(binBytes),
	}
	itemBin := APIItemFromFlow(fbin, nil, DefaultRequestSettings())
	if itemBin.Body.Mode != "binary" || itemBin.Body.FileName != "payload.bin" || itemBin.Body.ContentB64 == "" {
		t.Fatalf("binary parse failed: %+v", itemBin.Body)
	}
}

type mockDebugBridge struct {
	addr      string
	capturing bool
}

func (m *mockDebugBridge) ProxyAddr() string        { return m.addr }
func (m *mockDebugBridge) ProxyPort() int           { return 9000 }
func (m *mockDebugBridge) IsCapturing() bool        { return m.capturing }
func (m *mockDebugBridge) CACertPEM() []byte        { return nil }
func (m *mockDebugBridge) UpstreamProxyURL() string { return "" }
func (m *mockDebugBridge) ScriptEnv() proxy.ScriptEnv {
	return proxy.ScriptEnv{}
}

func TestClientDebugProxyWithoutCapturingAndMultipartPartHeaders(t *testing.T) {
	var sawProxy bool
	var gotPartCT string
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawProxy = true
		mr, err := r.MultipartReader()
		if err == nil {
			for {
				p, perr := mr.NextPart()
				if perr == io.EOF {
					break
				}
				if p.FormName() == "meta" {
					gotPartCT = p.Header.Get("Content-Type")
				}
				_ = p.Close()
			}
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer proxySrv.Close()

	addr := strings.TrimPrefix(proxySrv.URL, "http://")
	store := NewStore(t.TempDir())
	// 故意将 IsCapturing 设为 false，验证跟随调试只要端口可达仍走调试代理
	client := NewClient(store, &mockDebugBridge{addr: addr, capturing: false})

	item := APIItem{
		ID:     "dbg-1",
		Type:   "api",
		Method: "POST",
		URL:    URLSpec{Base: "http://upstream.invalid/test"},
		Body: BodySpec{
			Mode: "multipart",
			Multiparts: []MultipartItem{
				{
					Type:    0,
					Name:    "meta",
					Payload: `{"x":1}`,
					Headers: []KVItem{{Key: "Content-Type", Value: "application/json"}},
				},
			},
		},
		Settings: DefaultRequestSettings(),
	}
	item.Settings.Proxy = ProxySetting{Type: "debug"}

	res := client.Send(context.Background(), "req-dbg-1", item)
	if res.Error != "" || res.StatusCode != 200 {
		t.Fatalf("send failed: %+v", res)
	}
	if !sawProxy {
		t.Fatalf("expected request routed via debug proxy even when IsCapturing=false")
	}
	if gotPartCT != "application/json" {
		t.Fatalf("multipart part header lost, got %q", gotPartCT)
	}
}
