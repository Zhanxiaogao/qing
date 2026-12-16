package proxy

// 重放前的 spec 改写钩子（uisrv 用它展开环境变量）的回归测试。
//
// 要守住的两件事：
// 1. 钩子必须在**校验之前**生效，且改写结果一路贯穿到「发出去的请求」与「记录的 Flow」
// —— 否则界面显示模板、上游收到真值，排查时会看不出实际发了什么；
// 2. 钩子为 nil 时行为与历史完全一致（默认路径不能因为多了这个能力而变化）。

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReplay_SpecResolverRewritesURLHeadersBody(t *testing.T) {
	var gotPath, gotHeader, gotBody string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotPath = r.URL.Path
		// 钩子连头名一起改写（X-OLD → X-NEW），这里按改写后的名字取
		gotHeader = r.Header.Get("X-NEW")
		gotBody = string(b)
		_, _ = io.WriteString(w, "ok")
	}))
	defer up.Close()

	s := newTestServer(512 * 1024)
	s.SetReplaySpecResolver(func(spec ReplaySpec) ReplaySpec {
		swap := func(v string) string { return strings.ReplaceAll(v, "OLD", "NEW") }
		spec.URL = swap(spec.URL)
		for i := range spec.Headers {
			spec.Headers[i][0] = swap(spec.Headers[i][0])
			spec.Headers[i][1] = swap(spec.Headers[i][1])
		}
		spec.Body = swap(spec.Body)
		return spec
	})

	f, err := s.Replay(ReplaySpec{
		Method:  "POST",
		URL:     up.URL + "/OLD/path",
		Headers: [][2]string{{"X-OLD", "OLD-value"}},
		Body:    `{"k":"OLD"}`,
	})
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}

	if gotPath != "/NEW/path" {
		t.Errorf("上游收到的路径未展开：%q", gotPath)
	}
	if gotHeader != "NEW-value" {
		t.Errorf("上游收到的头值未展开：%q", gotHeader)
	}
	if gotBody != `{"k":"NEW"}` {
		t.Errorf("上游收到的体未展开：%q", gotBody)
	}
	if !strings.HasSuffix(f.URL, "/NEW/path") {
		t.Errorf("Flow.URL 应记录展开后的地址：%q", f.URL)
	}
	if v := headerValue(f.ReqHeaders, "X-NEW"); v != "NEW-value" {
		t.Errorf("Flow.ReqHeaders 应记录展开后的头：%v", f.ReqHeaders)
	}
	if f.ReqBody != `{"k":"NEW"}` {
		t.Errorf("Flow.ReqBody 应记录展开后的体：%q", f.ReqBody)
	}
}

func TestReplay_SpecResolverNilKeepsOriginal(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer up.Close()

	s := newTestServer(512 * 1024)
	// 显式置 nil：模拟「uisrv 没注入」的老路径
	s.SetReplaySpecResolver(nil)

	f, err := s.Replay(ReplaySpec{
		Method:  "POST",
		URL:     up.URL + "/a",
		Headers: [][2]string{{"X-Raw", "<<keep>>"}},
		Body:    "<<keep>>",
	})
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}
	if !strings.HasSuffix(f.URL, "/a") || f.ReqBody != "<<keep>>" {
		t.Errorf("未注入钩子时不该改写任何内容：url=%q body=%q", f.URL, f.ReqBody)
	}
	if v := headerValue(f.ReqHeaders, "X-Raw"); v != "<<keep>>" {
		t.Errorf("未注入钩子时头不该被改写：%v", f.ReqHeaders)
	}
}
