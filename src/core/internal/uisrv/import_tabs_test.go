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

	"qing/core/internal/proxy"
)

// 这些用例只测内存托管与接口契约：读/解析/搜索/正文/删除不碰用户磁盘。
// 关键不变量：删除与改元数据只改内存标签，绝不回写原始文件。

func writeImportTestFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("写临时文件失败: %v", err)
	}
	return path
}

func marshalHAR(t *testing.T, flows []*proxy.Flow) []byte {
	t.Helper()
	data, err := json.Marshal(flowsToHAR(flows))
	if err != nil {
		t.Fatalf("序列化 HAR 失败: %v", err)
	}
	return data
}

func TestImportTab_OpenHARAndReusePathID(t *testing.T) {
	s := newTestServerWithProxy(t)
	path := writeImportTestFile(t, "a.har", marshalHAR(t, []*proxy.Flow{
		{ID: "src-1", Method: "GET", URL: "http://example.com/a", RespBody: "hello"},
	}))

	tab, missing, err := s.importTabs.OpenPath("", path, "")
	if err != nil || missing {
		t.Fatalf("打开 HAR 失败: missing=%v err=%v", missing, err)
	}
	if tab.Kind != "har" {
		t.Fatalf("kind = %q，期望 har", tab.Kind)
	}
	if len(tab.Flows) != 1 || tab.Flows[0].ID != "f-1" {
		t.Fatalf("会话 id 应按 tab 内序号重排，实际 %+v", tab.Flows)
	}
	if !strings.HasPrefix(tab.ID, "file:") {
		t.Fatalf("id 应以 file: 开头，实际 %q", tab.ID)
	}
	if tab.Name != "a.har" {
		t.Fatalf("name = %q，期望文件名", tab.Name)
	}

	// 同一路径再打开必须复用 id，否则界面会多出重复标签。
	tab2, _, err := s.importTabs.OpenPath("", path, "")
	if err != nil {
		t.Fatalf("二次打开失败: %v", err)
	}
	if tab2.ID != tab.ID {
		t.Fatalf("同路径 id 不一致: %q != %q", tab2.ID, tab.ID)
	}
}

func TestImportTab_OpenMissingFile(t *testing.T) {
	s := newTestServerWithProxy(t)
	_, missing, err := s.importTabs.OpenPath("", filepath.Join(t.TempDir(), "nope.har"), "")
	if err != nil {
		t.Fatalf("不存在的文件不应返回硬错误: %v", err)
	}
	if !missing {
		t.Fatal("missing 应为 true")
	}
}

func TestImportTab_OpenFlowArrayAndMemory(t *testing.T) {
	s := newTestServerWithProxy(t)
	raw, _ := json.Marshal([]*proxy.Flow{{ID: "old", Method: "POST", URL: "http://x.test/api", ReqBody: "abc"}})
	path := writeImportTestFile(t, "a.flow", raw)

	tab, missing, err := s.importTabs.OpenPath("", path, "自定义名称")
	if err != nil || missing {
		t.Fatalf("打开 .flow 失败: missing=%v err=%v", missing, err)
	}
	if tab.Kind != "flow" || tab.Name != "自定义名称" {
		t.Fatalf("kind/name 不对: %q/%q", tab.Kind, tab.Name)
	}

	mem, err := s.importTabs.OpenMemory(string(raw), "", "")
	if err != nil {
		t.Fatalf("内存导入失败: %v", err)
	}
	if !mem.MemoryOnly || mem.Path != "" || !strings.HasPrefix(mem.ID, "file:mem-") {
		t.Fatalf("内存标签字段不对: %+v", mem)
	}
	// 相同文本两次导入不能互相覆盖。
	mem2, err := s.importTabs.OpenMemory(string(raw), "", "")
	if err != nil {
		t.Fatalf("二次内存导入失败: %v", err)
	}
	if mem2.ID == mem.ID {
		t.Fatal("相同内容的内存标签 id 不应重复")
	}
}

func TestImportTab_HTTPOpenAndLiteFlows(t *testing.T) {
	s := newTestServerWithProxy(t)
	path := writeImportTestFile(t, "a.har", marshalHAR(t, []*proxy.Flow{
		{ID: "x", Method: "GET", URL: "http://example.com/a", RespBody: "hello", ReqBody: "q"},
	}))
	body := `{"path":` + jsonStr(path) + `}`
	rec := httptest.NewRecorder()
	s.handleImportTabOpen(rec, httptest.NewRequest(http.MethodPost, "/api/import/tab/open", strings.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("打开接口状态 = %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if out["ok"] != true || out["kind"] != "har" {
		t.Fatalf("打开响应不对: %v", out)
	}
	flows := out["flows"].([]any)
	f := flows[0].(map[string]any)
	for _, k := range []string{"respBody", "reqBody", "respBodyBase64", "reqBodyRaw"} {
		if _, exists := f[k]; exists {
			t.Fatalf("打开响应的会话不应带 %s", k)
		}
	}

	// 文件不存在时是 200 + missing=true，前端据此提示而不是当成网络错误。
	missingRec := httptest.NewRecorder()
	missingBody := `{"path":` + jsonStr(filepath.Join(t.TempDir(), "none.har")) + `}`
	s.handleImportTabOpen(missingRec, httptest.NewRequest(http.MethodPost, "/api/import/tab/open", strings.NewReader(missingBody)))
	if missingRec.Code != 200 {
		t.Fatalf("缺文件应回 200，实际 %d", missingRec.Code)
	}
	var miss map[string]any
	_ = json.Unmarshal(missingRec.Body.Bytes(), &miss)
	if miss["missing"] != true {
		t.Fatalf("应带 missing=true: %v", miss)
	}
}

func TestImportTab_SearchBodyAndDeleteFlowKeepsDisk(t *testing.T) {
	s := newTestServerWithProxy(t)
	raw := marshalHAR(t, []*proxy.Flow{
		{ID: "a", Method: "GET", URL: "http://example.com/one", RespBody: "needle-in-body"},
		{ID: "b", Method: "GET", URL: "http://example.com/two", RespBody: "other"},
	})
	path := writeImportTestFile(t, "a.har", raw)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读原文件失败: %v", err)
	}

	tab, _, err := s.importTabs.OpenPath("", path, "")
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}

	// 搜索走与历史批次同一套匹配器：正文命中也算。
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/import/tab/"+tab.ID+"/search?q=needle&fields=respBody", nil)
	s.handleImportTab(rec, req)
	if rec.Code != 200 {
		t.Fatalf("搜索状态 = %d: %s", rec.Code, rec.Body.String())
	}
	var sr struct {
		IDs        []string `json:"ids"`
		Done       bool     `json:"done"`
		NextCursor int      `json:"nextCursor"`
		TotalFlows int      `json:"totalFlows"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sr)
	if len(sr.IDs) != 1 || sr.IDs[0] != "f-1" || !sr.Done || sr.NextCursor != 2 || sr.TotalFlows != 2 {
		t.Fatalf("搜索结果不对: %+v", sr)
	}

	// 删除一条只动内存；原始文件必须逐字节不变。
	delRec := httptest.NewRecorder()
	s.handleImportTab(delRec, httptest.NewRequest(http.MethodDelete, "/api/import/tab/"+tab.ID+"/flow/f-1", nil))
	if delRec.Code != 200 {
		t.Fatalf("删除会话状态 = %d: %s", delRec.Code, delRec.Body.String())
	}
	if got := s.importTabs.Get(tab.ID); got == nil || len(got.Flows) != 1 {
		t.Fatalf("内存标签应只剩 1 条: %+v", got)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读原文件失败: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("删除内存会话不应改动原始文件")
	}

	// 元数据也只改内存。
	metaRec := httptest.NewRecorder()
	s.handleImportTab(metaRec, httptest.NewRequest(http.MethodPost, "/api/import/tab/"+tab.ID+"/flow/f-2/meta",
		strings.NewReader(`{"highlight":"red","remark":"r","read":true}`)))
	if metaRec.Code != 200 {
		t.Fatalf("元数据状态 = %d: %s", metaRec.Code, metaRec.Body.String())
	}
	f := s.importTabs.Flow(tab.ID, "f-2")
	if f == nil || f.Highlight != "red" || f.Remark != "r" || !f.Read {
		t.Fatalf("元数据未更新: %+v", f)
	}
}

func TestImportTab_BodyEndpoints(t *testing.T) {
	s := newTestServerWithProxy(t)
	bin := []byte{0x00, 0x01, 0xff}
	raw := marshalHAR(t, []*proxy.Flow{{
		ID: "a", Method: "GET", URL: "http://example.com/img",
		RespContentType: "application/octet-stream",
		RespBodyBase64:  base64.StdEncoding.EncodeToString(bin),
	}})
	path := writeImportTestFile(t, "a.har", raw)
	tab, _, err := s.importTabs.OpenPath("", path, "")
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}

	rec := httptest.NewRecorder()
	s.handleImportTab(rec, httptest.NewRequest(http.MethodGet, "/api/import/tab/"+tab.ID+"/flow/f-1/body", nil))
	if rec.Code != 200 {
		t.Fatalf("正文状态 = %d: %s", rec.Code, rec.Body.String())
	}
	got, _ := io.ReadAll(rec.Body)
	if !bytes.Equal(got, bin) {
		t.Fatalf("正文应逐字节还原，实际 %v", got)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}

	decRec := httptest.NewRecorder()
	s.handleImportTab(decRec, httptest.NewRequest(http.MethodGet, "/api/import/tab/"+tab.ID+"/flow/f-1/body/decoded", nil))
	if decRec.Code != 200 {
		t.Fatalf("解码正文状态 = %d: %s", decRec.Code, decRec.Body.String())
	}
	got2, _ := io.ReadAll(decRec.Body)
	if !bytes.Equal(got2, bin) {
		t.Fatalf("解码正文不对: %v", got2)
	}
}

func TestImportTab_DeleteTab(t *testing.T) {
	s := newTestServerWithProxy(t)
	path := writeImportTestFile(t, "a.har", marshalHAR(t, []*proxy.Flow{{ID: "a", Method: "GET", URL: "http://e/"}}))
	tab, _, err := s.importTabs.OpenPath("", path, "")
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}
	rec := httptest.NewRecorder()
	s.handleImportTab(rec, httptest.NewRequest(http.MethodDelete, "/api/import/tab/"+tab.ID, nil))
	if rec.Code != 200 {
		t.Fatalf("删除标签状态 = %d", rec.Code)
	}
	if s.importTabs.Get(tab.ID) != nil {
		t.Fatal("标签应已释放")
	}
}
