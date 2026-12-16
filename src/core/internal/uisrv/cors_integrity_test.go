package uisrv

// 完整性修复回归测试。
//
// #10 CORS：管理 API 只允许 **桌面 UI 的两个精确来源** 携带凭据跨域读取。
// 早期实现按 Hostname 放行「任意本机端口 + http/https」—— 用户只要访问了本机
// 其它端口上的任意网页，那个页面就能直接读走 /api/flows 里抓到的全部明文流量。
//
// #8 配置原子写：写坏一半的 config.json 会让下次启动解析失败、用户「配置全丢」。

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestIsLocalOrigin_ExactUIOriginsOnly(t *testing.T) {
	cases := []struct {
		origin string
		want   bool
	}{
		{"http://127.0.0.1:9001", true},
		{"http://localhost:9001", true},
		{"http://127.0.0.1:9000", false},
		{"http://localhost:3000", false},
		{"https://127.0.0.1:9001", false},
		{"http://127.0.0.1:9001/", false},
		{"http://evil.example:9001", false},
		{"null", false},
	}
	for _, tc := range cases {
		if got := isLocalOrigin(tc.origin); got != tc.want {
			t.Errorf("isLocalOrigin(%q)=%v, want %v", tc.origin, got, tc.want)
		}
	}
}

func TestCORS_OnlyAllowsExactUIOrigins(t *testing.T) {
	h := cors(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	cases := []struct {
		origin string
		allow  string
	}{
		{"", ""},
		{"http://127.0.0.1:9001", "http://127.0.0.1:9001"},
		{"http://localhost:9001", "http://localhost:9001"},
		{"http://127.0.0.1:9000", ""},
		{"http://localhost:3000", ""},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tc.allow {
			t.Errorf("Origin %q: allow-origin=%q, want %q", tc.origin, got, tc.allow)
		}
	}
}

// atomicWriteFile 必须整份替换目标文件，且不留临时文件残渣。
func TestAtomicWriteFile_ReplacesAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	if err := atomicWriteFile(path, []byte(`{"v":1}`), 0o644); err != nil {
		t.Fatalf("首次写入失败: %v", err)
	}
	if err := atomicWriteFile(path, []byte(`{"v":2}`), 0o644); err != nil {
		t.Fatalf("覆盖写入失败: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if string(b) != `{"v":2}` {
		t.Fatalf("内容 = %q, want %q", string(b), `{"v":2}`)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("列目录失败: %v", err)
	}
	if len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("目录里应只剩目标文件，实际: %v", names)
	}
}
