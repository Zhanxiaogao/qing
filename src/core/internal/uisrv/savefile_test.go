package uisrv

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 这些用例只测**接口契约**（不弹真对话框）：用注入的假钩子覆盖
// 无钩子(501) / 成功 / 取消 / 写盘失败 / 参数非法(400) / 方法不对(405)。
// 真对话框（cmd/desktop）无法在无头环境验证，见 savefile_windows.go 文件头。

func postSave(t *testing.T, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("编码请求失败: %v", err)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/savefile", &buf)
	rec := httptest.NewRecorder()
	(&Server{}).handleSaveFile(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("响应不是合法 JSON: %v (%s)", err, rec.Body.String())
	}
	return m
}

func TestSaveFile_NoHookReturns501(t *testing.T) {
	SetSaveFileHook(nil)
	rec := postSave(t, map[string]any{"name": "a.txt", "b64": base64.StdEncoding.EncodeToString([]byte("hi"))})
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("无钩子应回 501，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if got := decodeBody(t, rec)["reason"]; got != "no-native-dialog" {
		t.Fatalf("reason 应为 no-native-dialog，实际 %v", got)
	}
}

func TestSaveFile_SuccessPassesBytesAndReturnsPath(t *testing.T) {
	defer SetSaveFileHook(nil)
	want := []byte{0x00, 0x01, 0xfe, 0xff, 'h', 'i'} // 二进制也要原样到钩子
	var gotName, gotDir string
	var gotData []byte
	SetSaveFileHook(func(req SaveFileRequest) (string, string, bool, error) {
		gotName, gotDir, gotData = req.Name, req.Dir, req.Data
		return `C:\Users\x\Downloads\a.bin`, `C:\Users\x\Downloads`, false, nil
	})
	rec := postSave(t, map[string]any{
		"name": "a.bin", "dir": `C:\Users\x\Downloads`, "b64": base64.StdEncoding.EncodeToString(want),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("成功路径应为 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if gotName != "a.bin" || gotDir != `C:\Users\x\Downloads` {
		t.Fatalf("钩子收到的 name/dir 不对：%q %q", gotName, gotDir)
	}
	if !bytes.Equal(gotData, want) {
		t.Fatalf("钩子收到的字节不对：%v", gotData)
	}
	m := decodeBody(t, rec)
	if m["ok"] != true || m["path"] != `C:\Users\x\Downloads\a.bin` || m["dir"] != `C:\Users\x\Downloads` {
		t.Fatalf("响应内容不对：%v", m)
	}
}

func TestSaveFile_Canceled(t *testing.T) {
	defer SetSaveFileHook(nil)
	SetSaveFileHook(func(SaveFileRequest) (string, string, bool, error) { return "", "", true, nil })
	rec := postSave(t, map[string]any{"name": "a.txt", "b64": ""})
	if rec.Code != http.StatusOK {
		t.Fatalf("取消应为 200，实际 %d", rec.Code)
	}
	if decodeBody(t, rec)["canceled"] != true {
		t.Fatalf("应带 canceled=true：%s", rec.Body.String())
	}
}

func TestSaveFile_HookErrorIs500(t *testing.T) {
	defer SetSaveFileHook(nil)
	SetSaveFileHook(func(SaveFileRequest) (string, string, bool, error) {
		return "", "", false, errors.New("磁盘满了")
	})
	rec := postSave(t, map[string]any{"name": "a.txt", "b64": ""})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("钩子报错应为 500，实际 %d", rec.Code)
	}
	if m := decodeBody(t, rec); m["error"] != "磁盘满了" {
		t.Fatalf("错误信息应透出：%v", m)
	}
}

func TestSaveFile_BadRequest(t *testing.T) {
	defer SetSaveFileHook(nil)
	SetSaveFileHook(func(SaveFileRequest) (string, string, bool, error) { return "", "", false, nil })

	// 缺文件名
	if rec := postSave(t, map[string]any{"b64": ""}); rec.Code != http.StatusBadRequest {
		t.Fatalf("缺文件名应 400，实际 %d", rec.Code)
	}
	// base64 非法
	if rec := postSave(t, map[string]any{"name": "a.txt", "b64": "!!!not-base64"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("base64 非法应 400，实际 %d", rec.Code)
	}
	// 方法不对
	req := httptest.NewRequest(http.MethodGet, "/api/savefile", nil)
	rec := httptest.NewRecorder()
	(&Server{}).handleSaveFile(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET 应 405，实际 %d", rec.Code)
	}
}
