package rest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAuditFix_AutoCookieAcrossRedirectHops(t *testing.T) {
	var seenCookieOnFinal string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "hop-secret", Path: "/"})
			http.Redirect(w, r, "/dashboard", http.StatusFound)
		case "/dashboard":
			seenCookieOnFinal = r.Header.Get("Cookie")
			http.SetCookie(w, &http.Cookie{Name: "pref", Value: "dark", Path: "/"})
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	store := NewStore(t.TempDir())
	client := NewClient(store, nil)

	item := APIItem{
		Method: "GET",
		URL:    URLSpec{Base: ts.URL + "/login"},
		Settings: RequestSettings{
			AutoCookie:  true,
			MaxRedirect: 5,
			TimeoutMs:   5000,
		},
	}
	res := client.Send(context.Background(), "req-cookie-redir", item)
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if !strings.Contains(seenCookieOnFinal, "sid=hop-secret") {
		t.Fatalf("redirect target did not receive intermediate Set-Cookie; got Cookie=%q", seenCookieOnFinal)
	}
	matched := MatchCookies(store.Cookies(), ts.URL+"/dashboard", time.Now())
	names := map[string]string{}
	for _, c := range matched {
		names[c.Name] = c.Value
	}
	if names["sid"] != "hop-secret" || names["pref"] != "dark" {
		t.Fatalf("expected both redirect hop and final cookies stored, got %+v", names)
	}
}

type errAfterChunkReader struct {
	sent bool
}

func (e *errAfterChunkReader) Read(p []byte) (int, error) {
	if !e.sent {
		e.sent = true
		n := copy(p, "data: hello\n\n")
		return n, nil
	}
	return 0, errors.New("upstream reset")
}

func TestAuditFix_RestSSEErrorsAndTruncation(t *testing.T) {
	// 1. 超过事件条数上限触发截断
	var sb strings.Builder
	for i := 0; i < maxSSEEvents+5; i++ {
		sb.WriteString(fmt.Sprintf("data: ev-%d\n\n", i))
	}
	evs, _, trunc, reason, err := readSSEStream(context.Background(), strings.NewReader(sb.String()))
	if err != nil {
		t.Fatalf("unexpected err on cap: %v", err)
	}
	if !trunc || reason == "" || len(evs) != maxSSEEvents {
		t.Fatalf("expected truncated at %d events, got trunc=%v reason=%q len=%d", maxSSEEvents, trunc, reason, len(evs))
	}

	// 2. 流读取错误必须透出，不再静默吞掉
	evs2, _, _, _, err2 := readSSEStream(context.Background(), &errAfterChunkReader{})
	if err2 == nil || len(evs2) != 1 {
		t.Fatalf("expected read error with 1 partial event, got err=%v len=%d", err2, len(evs2))
	}

	// 3. 端到端超时应返回非空 Error（ok=false）
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: first\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done()
	}))
	defer ts.Close()

	store := NewStore(t.TempDir())
	client := NewClient(store, nil)
	res := client.Send(context.Background(), "req-sse-timeout", APIItem{
		Method: "GET",
		URL:    URLSpec{Base: ts.URL},
		Settings: RequestSettings{
			TimeoutMs: 120,
		},
	})
	if res.Error == "" {
		t.Fatalf("expected timeout error for hanging SSE stream, got empty Error")
	}
}

func TestAuditFix_EnvironmentsSnapshotNoDataRace(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.SetVar("token", "v0", "global"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = store.SetVar("token", fmt.Sprintf("v-%d", i), "global")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			snap := store.Environments()
			m := EffectiveEnvMap(snap)
			if m["token"] == "" {
				t.Errorf("unexpected empty token")
			}
		}
	}()
	wg.Wait()
}
