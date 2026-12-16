package uisrv

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 1x1 PNG（与 ai 包测试用的是同一张）
const tinyPNG64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

// captureRawModel 记录每次请求的**原始 body**（带图时 content 是数组，按字符串抓不到）。
func captureRawModel(t *testing.T, got *[]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		*got = append(*got, string(raw))
		w.Header().Set("Content-Type", "text/event-stream")
		frame, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": "ok"}}}})
		_, _ = io.WriteString(w, "data: "+string(frame)+"\n\ndata: [DONE]\n\n")
	}))
}

func TestAIChatWithImagesAndHistory(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)
	var raws []string
	model := captureRawModel(t, &raws)
	defer model.Close()

	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodPost, "/api/ai/config",
		strings.NewReader(`{"profiles":[{"id":"p1","name":"t","baseUrl":`+jsonStr(model.URL)+`,"model":"m","apiKey":"k"}],"activeProfile":"p1"}`)))
	if rec.Code != 200 {
		t.Fatalf("配置失败: %d %s", rec.Code, rec.Body.String())
	}

	imgBody := `{"conversationId":"ci1","message":"看这张图","permission":"readonly","images":[{"mime":"image/png","dataBase64":"` + tinyPNG64 + `","name":"a.png"}]}`
	rec2 := httptest.NewRecorder()
	s.handleAIChat(rec2, httptest.NewRequest(http.MethodPost, "/api/ai/chat", strings.NewReader(imgBody)))
	if rec2.Code != 200 {
		t.Fatalf("带图 chat 状态码 = %d: %s", rec2.Code, rec2.Body.String())
	}
	if len(raws) != 1 {
		t.Fatalf("模型调用次数 = %d", len(raws))
	}
	if !strings.Contains(raws[0], `"type":"image_url"`) || !strings.Contains(raws[0], "data:image/png;base64,") {
		t.Fatalf("模型没收到图片 parts:\n%s", raws[0][:minIntLocal(400, len(raws[0]))])
	}

	// 历史：应记下 1 条 + 1 张图片文件名，且文件真的落盘
	recH := httptest.NewRecorder()
	s.handleAIHistory(recH, httptest.NewRequest(http.MethodGet, "/api/ai/history", nil))
	var hist struct {
		Records []aiHistoryRecord `json:"records"`
	}
	if err := json.Unmarshal(recH.Body.Bytes(), &hist); err != nil {
		t.Fatalf("历史解析: %v", err)
	}
	if len(hist.Records) != 1 || len(hist.Records[0].Images) != 1 {
		t.Fatalf("历史未记下图片: %+v", hist.Records)
	}
	name := hist.Records[0].Images[0]
	day := time.Now().Format("2006-01-02")
	p := filepath.Join(dir, "ai-history", "images", day, name)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("图片未落盘 %s: %v", p, err)
	}
	want, _ := base64.StdEncoding.DecodeString(tinyPNG64)
	if !bytes.Equal(data, want) {
		t.Fatalf("落盘内容不一致: %d vs %d 字节", len(data), len(want))
	}

	// 读回：正常 200 + mime；非法参数 400；不存在 404
	recI := httptest.NewRecorder()
	s.handleAIHistoryImage(recI, httptest.NewRequest(http.MethodGet, "/api/ai/history/image?date="+day+"&name="+name, nil))
	if recI.Code != 200 || recI.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("读图失败: %d %s", recI.Code, recI.Header().Get("Content-Type"))
	}
	for _, bad := range []string{
		"/api/ai/history/image?date=../..&name=" + name,
		"/api/ai/history/image?date=" + day + "&name=../../config.json",
		"/api/ai/history/image?date=" + day + "&name=zz.png",
	} {
		rr := httptest.NewRecorder()
		s.handleAIHistoryImage(rr, httptest.NewRequest(http.MethodGet, bad, nil))
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("非法参数应 400: %s → %d", bad, rr.Code)
		}
	}
	rr404 := httptest.NewRecorder()
	s.handleAIHistoryImage(rr404, httptest.NewRequest(http.MethodGet, "/api/ai/history/image?date="+day+"&name=0000000000000000.png", nil))
	if rr404.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，得到 %d", rr404.Code)
	}

	// （不带图）⇒ 只发该轮：正文带占位、**不再带 base64**
	rec3 := httptest.NewRecorder()
	s.handleAIChat(rec3, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
		strings.NewReader(`{"conversationId":"ci1","message":"继续","permission":"readonly"}`)))
	if rec3.Code != 200 {
		t.Fatalf("第二轮状态码 = %d", rec3.Code)
	}
	if len(raws) != 2 {
		t.Fatalf("应有 2 次模型调用，得到 %d", len(raws))
	}
	if strings.Contains(raws[1], tinyPNG64) {
		t.Fatal("第二轮不该再发历史图片的 base64")
	}
	if !strings.Contains(raws[1], "[图片]") {
		t.Fatalf("第二轮应留 [图片] 占位:\n%s", raws[1][:minIntLocal(400, len(raws[1]))])
	}
}

// 服务端兜底校验：非法图片直接 400，不进模型。
func TestAIChatRejectsBadImages(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	model := captureRawModel(t, &[]string{})
	defer model.Close()
	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodPost, "/api/ai/config",
		strings.NewReader(`{"profiles":[{"id":"p1","name":"t","baseUrl":`+jsonStr(model.URL)+`,"model":"m","apiKey":"k"}],"activeProfile":"p1"}`)))
	if rec.Code != 200 {
		t.Fatalf("配置失败: %d", rec.Code)
	}
	cases := []string{
		`{"conversationId":"c","message":"x","permission":"readonly","images":[{"mime":"image/svg+xml","dataBase64":"AA"}]}`,
		`{"conversationId":"c","message":"x","permission":"readonly","images":[{"mime":"image/png"}]}`,
		`{"conversationId":"c","message":"","permission":"readonly"}`,
	}
	for _, body := range cases {
		rr := httptest.NewRecorder()
		s.handleAIChat(rr, httptest.NewRequest(http.MethodPost, "/api/ai/chat", strings.NewReader(body)))
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("应 400: %s → %d", body, rr.Code)
		}
	}
}

func minIntLocal(a, b int) int {
	if a < b {
		return a
	}
	return b
}
