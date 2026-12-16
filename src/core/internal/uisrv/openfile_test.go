package uisrv

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 只测接口契约（不弹真对话框）：注入假钩子覆盖 501 / 成功 / 取消 / 失败 / 方法不对。

func postOpenFile(t *testing.T, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("编码请求失败: %v", err)
		}
	}
	rec := httptest.NewRecorder()
	(&Server{}).handleOpenFile(rec, httptest.NewRequest(http.MethodPost, "/api/openfile", &buf))
	return rec
}

func TestOpenFile_NoHookReturns501(t *testing.T) {
	SetOpenFileHook(nil)
	rec := postOpenFile(t, map[string]any{"title": "打开"})
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("无钩子应回 501，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if got := decodeBody(t, rec)["reason"]; got != "no-native-dialog" {
		t.Fatalf("reason 应为 no-native-dialog，实际 %v", got)
	}
}

func TestOpenFile_SuccessReturnsPathsAndDir(t *testing.T) {
	defer SetOpenFileHook(nil)
	var got OpenFileRequest
	SetOpenFileHook(func(req OpenFileRequest) ([]string, string, bool, error) {
		got = req
		return []string{`C:\a.har`, `C:\b.flow`}, `C:\`, false, nil
	})
	rec := postOpenFile(t, map[string]any{"dir": `C:\old`, "title": "打开会话文件"})
	if rec.Code != http.StatusOK {
		t.Fatalf("成功路径应为 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if got.Dir != `C:\old` || got.Title != "打开会话文件" {
		t.Fatalf("钩子收到的请求不对: %+v", got)
	}
	m := decodeBody(t, rec)
	if m["ok"] != true || m["dir"] != `C:\` {
		t.Fatalf("响应内容不对: %v", m)
	}
	paths, _ := m["paths"].([]any)
	if len(paths) != 2 || paths[0] != `C:\a.har` {
		t.Fatalf("paths 不对: %v", m["paths"])
	}
}

func TestOpenFile_Canceled(t *testing.T) {
	defer SetOpenFileHook(nil)
	SetOpenFileHook(func(OpenFileRequest) ([]string, string, bool, error) { return nil, "", true, nil })
	rec := postOpenFile(t, map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("取消应为 200，实际 %d", rec.Code)
	}
	if decodeBody(t, rec)["canceled"] != true {
		t.Fatalf("应带 canceled=true：%s", rec.Body.String())
	}
}

func TestOpenFile_HookErrorIs500(t *testing.T) {
	defer SetOpenFileHook(nil)
	SetOpenFileHook(func(OpenFileRequest) ([]string, string, bool, error) {
		return nil, "", false, errors.New("对话框失败")
	})
	rec := postOpenFile(t, map[string]any{})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("钩子报错应为 500，实际 %d", rec.Code)
	}
	if m := decodeBody(t, rec); m["error"] != "对话框失败" {
		t.Fatalf("错误信息应透出：%v", m)
	}
}

func TestOpenFile_MethodNotAllowed(t *testing.T) {
	SetOpenFileHook(nil)
	rec := httptest.NewRecorder()
	(&Server{}).handleOpenFile(rec, httptest.NewRequest(http.MethodGet, "/api/openfile", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET 应 405，实际 %d", rec.Code)
	}
}
