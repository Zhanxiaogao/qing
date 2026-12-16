package rest

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestC15_ResponseOver16MiBMarkedTruncated(t *testing.T) {
	chunk := bytes.Repeat([]byte("a"), 1<<20) // 1 MiB
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		for i := 0; i < 16; i++ {
			_, _ = w.Write(chunk)
		}
		_, _ = w.Write([]byte("X")) // 16 MiB + 1 byte
	}))
	defer srv.Close()

	st := NewStore(t.TempDir())
	cli := NewClient(st, nil)
	item := APIItem{
		Method: http.MethodGet,
		URL:    URLSpec{Base: srv.URL},
		Settings: RequestSettings{
			Protocol:  "http1",
			Proxy:     ProxySetting{Type: "none"},
			TimeoutMs: 15000,
		},
	}
	res := cli.Send(context.Background(), "req-c15", item)
	if !res.Truncated {
		t.Fatalf("expected Truncated=true for >16MiB response, got %+v", res.Truncated)
	}
	if res.Size != maxBodyBytes {
		t.Fatalf("expected retained size=%d, got %d", maxBodyBytes, res.Size)
	}
}

func TestC16_CancelDuringResponseBodyMarksCancelled(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial-chunk"))
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()

	st := NewStore(t.TempDir())
	cli := NewClient(st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()
	item := APIItem{
		Method: http.MethodGet,
		URL:    URLSpec{Base: srv.URL},
		Settings: RequestSettings{
			Protocol:  "http1",
			Proxy:     ProxySetting{Type: "none"},
			TimeoutMs: 10000,
		},
	}
	res := cli.Send(ctx, "req-c16", item)
	if !res.Cancelled {
		t.Fatalf("expected Cancelled=true when canceled mid-body, got error=%q body=%q", res.Error, res.Body)
	}
	if res.Error == "" {
		t.Fatal("expected non-empty error message on mid-body cancellation")
	}
	if res.StatusCode != http.StatusOK || res.Body != "partial-chunk" {
		t.Fatalf("expected status 200 and partial body retained, got status=%d body=%q", res.StatusCode, res.Body)
	}
}

func TestC17_CookieJarHostOnlyAndDefaultPath(t *testing.T) {
	now := time.Now()
	entries := MergeCookiesFromSetCookie(nil, "https://example.test/account/login", []string{
		"sid=abc123; HttpOnly",
		"wide=ok; Domain=example.test; Path=/",
	}, now)

	if len(entries) != 2 {
		t.Fatalf("expected 2 cookies, got %d", len(entries))
	}
	// host-only + default-path (/account) 仅匹配 example.test/account*
	mExact := MatchCookies(entries, "https://example.test/account/profile", now)
	if len(mExact) != 2 {
		t.Fatalf("expected both cookies on example.test/account/profile, got %+v", mExact)
	}
	// 其它路径不应携带 sid
	mOtherPath := MatchCookies(entries, "https://example.test/public/info", now)
	if len(mOtherPath) != 1 || mOtherPath[0].Name != "wide" {
		t.Fatalf("host-only default-path cookie leaked to /public/info: %+v", mOtherPath)
	}
	// 子域不应携带 host-only 的 sid
	mSub := MatchCookies(entries, "https://sub.example.test/account/profile", now)
	if len(mSub) != 1 || mSub[0].Name != "wide" {
		t.Fatalf("host-only cookie leaked to subdomain: %+v", mSub)
	}
}

func TestC21_WorkspaceGlobalMaxRedirectZeroPreserved(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)
	ws := st.Workspace()
	if ws.Defaults.MaxRedirect != 10 {
		t.Fatalf("expected initial default MaxRedirect=10, got %d", ws.Defaults.MaxRedirect)
	}

	ws.Defaults.MaxRedirect = 0
	if err := st.SaveWorkspace(ws); err != nil {
		t.Fatalf("SaveWorkspace failed: %v", err)
	}

	st2 := NewStore(dir)
	if got := st2.Workspace().Defaults.MaxRedirect; got != 0 {
		t.Fatalf("expected persisted MaxRedirect=0 after reload, got %d", got)
	}
}
