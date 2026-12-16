package uisrv

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 这些用例只测**接口契约**（不弹真对话框）：真对话框在 cmd/desktop，无头环境验不了。
// 覆盖：无钩子(501) / 成功 / 取消 / 钩子报错(500) / 参数非法(400) / 方法不对(405) /
// 两个端点各自的 DirOnly 口径。

func postPick(t *testing.T, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("编码请求失败: %v", err)
		}
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	rec := httptest.NewRecorder()
	s := &Server{}
	if path == "/api/pickdir" {
		s.handlePickDir(rec, req)
	} else {
		s.handlePickFile(rec, req)
	}
	return rec
}

func TestPick_NoHookReturns501(t *testing.T) {
	SetPickHook(nil)
	for _, p := range []string{"/api/pickdir", "/api/pickfile"} {
		rec := postPick(t, p, map[string]any{"title": "x"})
		if rec.Code != http.StatusNotImplemented {
			t.Fatalf("%s 无钩子应回 501，实际 %d（%s）", p, rec.Code, rec.Body.String())
		}
		if got := decodeBody(t, rec)["reason"]; got != "no-native-dialog" {
			t.Fatalf("%s reason 应为 no-native-dialog，实际 %v", p, got)
		}
	}
	if NativeDialogsAvailable() {
		t.Fatal("无钩子时 NativeDialogsAvailable() 应为 false")
	}
}

func TestPick_DirAndFilePassCorrectMode(t *testing.T) {
	defer SetPickHook(nil)
	var got PickRequest
	SetPickHook(func(req PickRequest) (string, bool, error) {
		got = req
		return `C:\data`, false, nil
	})

	rec := postPick(t, "/api/pickdir", map[string]any{
		"title": "选择保存路径", "initial": `C:\old`,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("pickdir 成功应为 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if !got.DirOnly {
		t.Fatal("pickdir 应把 DirOnly 置 true")
	}
	if got.Title != "选择保存路径" || got.Initial != `C:\old` {
		t.Fatalf("title/initial 没透传：%+v", got)
	}
	if m := decodeBody(t, rec); m["path"] != `C:\data` || m["ok"] != true {
		t.Fatalf("响应不对：%v", m)
	}

	if rec := postPick(t, "/api/pickfile", map[string]any{
		"title": "选择 CA 文件", "exts": []string{"pem", "crt"},
	}); rec.Code != http.StatusOK {
		t.Fatalf("pickfile 成功应为 200，实际 %d", rec.Code)
	}
	if got.DirOnly {
		t.Fatal("pickfile 不应把 DirOnly 置 true")
	}
	if len(got.Exts) != 2 || got.Exts[0] != "pem" || got.Exts[1] != "crt" {
		t.Fatalf("exts 没透传：%v", got.Exts)
	}

	if !NativeDialogsAvailable() {
		t.Fatal("注册钩子后 NativeDialogsAvailable() 应为 true")
	}
}

func TestPick_Canceled(t *testing.T) {
	defer SetPickHook(nil)
	SetPickHook(func(PickRequest) (string, bool, error) { return "", true, nil })
	rec := postPick(t, "/api/pickdir", map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("取消应为 200，实际 %d", rec.Code)
	}
	if decodeBody(t, rec)["canceled"] != true {
		t.Fatalf("应带 canceled=true：%s", rec.Body.String())
	}
}

func TestPick_EmptyPathTreatedAsCanceled(t *testing.T) {
	defer SetPickHook(nil)
	SetPickHook(func(PickRequest) (string, bool, error) { return "", false, nil })
	rec := postPick(t, "/api/pickdir", map[string]any{})
	if decodeBody(t, rec)["canceled"] != true {
		t.Fatalf("空路径应按取消处理：%s", rec.Body.String())
	}
}

func TestPick_HookErrorIs500(t *testing.T) {
	defer SetPickHook(nil)
	SetPickHook(func(PickRequest) (string, bool, error) {
		return "", false, errors.New("COM 初始化失败")
	})
	rec := postPick(t, "/api/pickdir", map[string]any{})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("钩子报错应为 500，实际 %d", rec.Code)
	}
	if m := decodeBody(t, rec); m["error"] != "COM 初始化失败" {
		t.Fatalf("错误信息应透出：%v", m)
	}
}

func TestPick_BadJSONAndMethod(t *testing.T) {
	defer SetPickHook(nil)
	SetPickHook(func(PickRequest) (string, bool, error) { return "", true, nil })

	req := httptest.NewRequest(http.MethodPost, "/api/pickdir", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()
	(&Server{}).handlePickDir(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/pickdir", nil)
	rec = httptest.NewRecorder()
	(&Server{}).handlePickDir(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET 应 405，实际 %d", rec.Code)
	}
}
