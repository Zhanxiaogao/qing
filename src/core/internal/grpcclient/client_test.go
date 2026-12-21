package grpcclient

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"qing/core/internal/proxy"
	"qing/core/internal/testutil"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

const testEchoProto = `
syntax = "proto3";
package echo;

message Msg {
  string text = 1;
}

service Echo {
  rpc Unary(Msg) returns (Msg);
  rpc ServerStream(Msg) returns (stream Msg);
  rpc ClientStream(stream Msg) returns (Msg);
  rpc Bidi(stream Msg) returns (stream Msg);
}
`

func newTestEchoRegistry(t *testing.T) *proxy.ProtoRegistry {
	t.Helper()
	reg := proxy.NewProtoRegistry()
	st := reg.Load(proxy.ProtoSchemaConfig{
		Inline: []proxy.InlineProto{{Name: "echo.proto", Content: testEchoProto}},
	})
	if len(st.Errors) > 0 {
		t.Fatalf("compile errors: %v", st.Errors)
	}
	return reg
}

func readOneFrame(r io.Reader, enc string) ([]byte, error) {
	var hdr [5]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	ln := binary.BigEndian.Uint32(hdr[1:5])
	buf := make([]byte, ln)
	if ln > 0 {
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
	}
	if hdr[0]&1 != 0 && enc == "gzip" {
		return proxy.DecodeBodyBytes(buf, "gzip", 4*1024*1024)
	}
	return buf, nil
}

func newFakeEchoH2CServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/echo.Echo/Unary", func(w http.ResponseWriter, r *http.Request) {
		enc := r.Header.Get("Grpc-Encoding")
		payload, err := readOneFrame(r.Body, enc)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", "application/grpc+proto")
		w.Header().Set("Trailer", "Grpc-Status, Grpc-Message")
		if r.Header.Get("X-Test-Meta") != "" {
			w.Header().Set("X-Echo-Meta", r.Header.Get("X-Test-Meta"))
		}
		if enc == "gzip" {
			w.Header().Set("Grpc-Encoding", "gzip")
		}
		out, _ := proxy.EncodeGRPCFrame(payload, "grpc", enc)
		_, _ = w.Write(out)
		w.Header().Set("Grpc-Status", "0")
		w.Header().Set("Grpc-Message", "ok")
	})
	mux.HandleFunc("/echo.Echo/ServerStream", func(w http.ResponseWriter, r *http.Request) {
		payload, _ := readOneFrame(r.Body, "")
		w.Header().Set("Content-Type", "application/grpc+proto")
		w.Header().Set("Trailer", "Grpc-Status")
		fl, _ := w.(http.Flusher)
		for i := 0; i < 3; i++ {
			fr, _ := proxy.EncodeGRPCFrame(payload, "grpc", "")
			_, _ = w.Write(fr)
			if fl != nil {
				fl.Flush()
			}
		}
		w.Header().Set("Grpc-Status", "0")
	})
	mux.HandleFunc("/echo.Echo/ClientStream", func(w http.ResponseWriter, r *http.Request) {
		var last []byte
		for {
			p, err := readOneFrame(r.Body, "")
			if err != nil {
				break
			}
			last = p
		}
		w.Header().Set("Content-Type", "application/grpc+proto")
		w.Header().Set("Trailer", "Grpc-Status")
		fr, _ := proxy.EncodeGRPCFrame(last, "grpc", "")
		_, _ = w.Write(fr)
		w.Header().Set("Grpc-Status", "0")
	})
	mux.HandleFunc("/echo.Echo/Bidi", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc+proto")
		w.Header().Set("Trailer", "Grpc-Status")
		fl, _ := w.(http.Flusher)
		for {
			p, err := readOneFrame(r.Body, "")
			if err != nil {
				break
			}
			fr, _ := proxy.EncodeGRPCFrame(p, "grpc", "")
			_, _ = w.Write(fr)
			if fl != nil {
				fl.Flush()
			}
		}
		w.Header().Set("Grpc-Status", "0")
	})
	srv := httptest.NewServer(h2c.NewHandler(mux, &http2.Server{}))
	t.Cleanup(srv.Close)
	return srv
}

func waitSessionDone(t *testing.T, mgr *SessionManager, sid string) SessionSnapshot {
	t.Helper()
	deadline := time.Now().Add(testutil.RelaxUpper(4 * time.Second))
	for time.Now().Before(deadline) {
		snap := mgr.State(sid, true)
		if snap.Status == "completed" || snap.Status == "error" || snap.Status == "cancelled" {
			return snap
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("session %s did not finish in time, last=%+v", sid, mgr.State(sid, true))
	return SessionSnapshot{}
}

func TestSessionManager_AllFourModesAndRawAndGzip(t *testing.T) {
	reg := newTestEchoRegistry(t)
	srv := newFakeEchoH2CServer(t)
	target := srv.Listener.Addr().String()
	mgr := NewSessionManager(reg)
	t.Cleanup(mgr.CloseAll)

	// 1. Unary + gzip + Metadata + Trailers
	_, err := mgr.Start(StartRequest{
		SessionID:   "u1",
		FullPath:    "/echo.Echo/Unary",
		PayloadMode: "json",
		Payload:     `{"text":"hi"}`,
		Transport: TransportOptions{
			Target:      target,
			Protocol:    "grpc-h2c",
			Compression: "gzip",
			Metadata:    [][2]string{{"X-Test-Meta", "abc"}},
		},
	})
	if err != nil {
		t.Fatalf("unary start failed: %v", err)
	}
	snap := waitSessionDone(t, mgr, "u1")
	if snap.Status != "completed" || snap.GRPCStatus != "0" || len(snap.Messages) != 2 {
		t.Fatalf("unexpected unary snap: %+v", snap)
	}

	// 2. Unary Raw Hex (no schema required)
	mgrNoSchema := NewSessionManager(nil)
	t.Cleanup(mgrNoSchema.CloseAll)
	rawBytes, err := reg.MarshalJSONToWire("echo.Msg", `{"text":"raw"}`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = mgrNoSchema.Start(StartRequest{
		SessionID:   "raw1",
		FullPath:    "/echo.Echo/Unary",
		CallType:    "unary",
		PayloadMode: "raw-hex",
		Payload:     hex.EncodeToString(rawBytes),
		Transport:   TransportOptions{Target: target, Protocol: "grpc-h2c"},
	})
	if err != nil {
		t.Fatalf("raw start failed: %v", err)
	}
	rSnap := waitSessionDone(t, mgrNoSchema, "raw1")
	if rSnap.Status != "completed" || len(rSnap.Messages) != 2 {
		t.Fatalf("unexpected raw snap: %+v", rSnap)
	}

	// 3. Server Stream
	_, err = mgr.Start(StartRequest{
		SessionID:   "ss1",
		FullPath:    "/echo.Echo/ServerStream",
		PayloadMode: "json",
		Payload:     `{"text":"stream"}`,
		Transport:   TransportOptions{Target: target, Protocol: "grpc-h2c"},
	})
	if err != nil {
		t.Fatalf("server stream start failed: %v", err)
	}
	ssSnap := waitSessionDone(t, mgr, "ss1")
	if len(ssSnap.Messages) != 4 { // 1 out + 3 in
		t.Fatalf("expected 4 messages in server stream, got %d", len(ssSnap.Messages))
	}

	// 4. Bidi Stream: send 2 messages -> half-close -> completed
	_, err = mgr.Start(StartRequest{
		SessionID:   "bd1",
		FullPath:    "/echo.Echo/Bidi",
		PayloadMode: "json",
		Transport:   TransportOptions{Target: target, Protocol: "grpc-h2c"},
	})
	if err != nil {
		t.Fatalf("bidi start failed: %v", err)
	}
	if _, err := mgr.Send(SendRequest{SessionID: "bd1", PayloadMode: "json", Payload: `{"text":"one"}`}); err != nil {
		t.Fatalf("bidi send 1 failed: %v", err)
	}
	if _, err := mgr.Send(SendRequest{SessionID: "bd1", PayloadMode: "json", Payload: `{"text":"two"}`}); err != nil {
		t.Fatalf("bidi send 2 failed: %v", err)
	}
	mgr.HalfClose("bd1")
	bdSnap := waitSessionDone(t, mgr, "bd1")
	if len(bdSnap.Messages) != 4 { // 2 out + 2 in
		t.Fatalf("expected 4 messages in bidi stream, got %d", len(bdSnap.Messages))
	}
}

func TestStoreHistoryAndPresets(t *testing.T) {
	st := NewStore(t.TempDir())
	if err := st.AddHistory(HistoryItem{Target: "a:1", FullPath: "/x.Y/Z", Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	if len(st.ListHistory()) != 1 {
		t.Fatalf("expected 1 history item")
	}
	p, err := st.SavePreset(PresetItem{Name: "MyCall", Target: "a:1", FullPath: "/x.Y/Z"})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.ListPresets()) != 1 || st.ListPresets()[0].ID != p.ID {
		t.Fatalf("expected saved preset")
	}
	if err := st.DeletePreset(p.ID); err != nil {
		t.Fatal(err)
	}
	if len(st.ListPresets()) != 0 {
		t.Fatalf("expected empty presets after delete")
	}
	_ = bytes.NewReader
}

func TestApplyAuthToMetadataAndE2EAuthHeader(t *testing.T) {
	// 1. Bearer overrides existing Authorization header (case-insensitive)
	meta := ApplyAuthToMetadata(&GRPCAuth{Mode: "bearer", Token: "tok-123"}, [][2]string{
		{"Authorization", "old"},
		{"x-trace", "1"},
	})
	if len(meta) != 2 || meta[0][1] != "Bearer tok-123" || meta[1][0] != "x-trace" {
		t.Fatalf("unexpected bearer metadata: %+v", meta)
	}

	// 2. Basic Auth
	basicMeta := ApplyAuthToMetadata(&GRPCAuth{Mode: "basic", Username: "alice", Password: "secret"}, nil)
	if len(basicMeta) != 1 || basicMeta[0][0] != "authorization" || basicMeta[0][1] != "Basic YWxpY2U6c2VjcmV0" {
		t.Fatalf("unexpected basic metadata: %+v", basicMeta)
	}

	// 3. API Key
	apiMeta := ApplyAuthToMetadata(&GRPCAuth{Mode: "apikey", Key: "x-api-key", Value: "k-999"}, nil)
	if len(apiMeta) != 1 || apiMeta[0][0] != "x-api-key" || apiMeta[0][1] != "k-999" {
		t.Fatalf("unexpected apikey metadata: %+v", apiMeta)
	}

	// 4. None / nil leaves metadata intact
	noneMeta := ApplyAuthToMetadata(&GRPCAuth{Mode: "none", Token: "ignored"}, [][2]string{{"a", "b"}})
	if len(noneMeta) != 1 || noneMeta[0][0] != "a" {
		t.Fatalf("unexpected none metadata: %+v", noneMeta)
	}

	// 5. E2E h2c call verifies Authorization header reaches server
	reg := newTestEchoRegistry(t)
	var gotAuth string
	mux := http.NewServeMux()
	mux.HandleFunc("/echo.Echo/Unary", func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		payload, _ := readOneFrame(r.Body, "")
		w.Header().Set("Content-Type", "application/grpc+proto")
		w.Header().Set("Trailer", "Grpc-Status")
		out, _ := proxy.EncodeGRPCFrame(payload, "grpc", "")
		_, _ = w.Write(out)
		w.Header().Set("Grpc-Status", "0")
	})
	srv := httptest.NewServer(h2c.NewHandler(mux, &http2.Server{}))
	t.Cleanup(srv.Close)

	mgr := NewSessionManager(reg)
	t.Cleanup(mgr.CloseAll)
	_, err := mgr.Start(StartRequest{
		SessionID:   "auth1",
		FullPath:    "/echo.Echo/Unary",
		PayloadMode: "json",
		Payload:     `{"text":"auth-ok"}`,
		Transport: TransportOptions{
			Target:   srv.Listener.Addr().String(),
			Protocol: "grpc-h2c",
			Auth:     &GRPCAuth{Mode: "bearer", Token: "live-token"},
		},
	})
	if err != nil {
		t.Fatalf("auth start failed: %v", err)
	}
	snap := waitSessionDone(t, mgr, "auth1")
	if snap.Status != "completed" || gotAuth != "Bearer live-token" {
		t.Fatalf("expected completed with Bearer live-token, got status=%s auth=%q", snap.Status, gotAuth)
	}
}

func TestStorePayloadTruncationLoadCapAndSummaries(t *testing.T) {
	dir := t.TempDir()
	// Pre-seed >200 history entries on disk to verify loadLocked truncation
	seed := make([]HistoryItem, 210)
	for i := range seed {
		seed[i] = HistoryItem{
			ID:        "seed-" + string(rune('a'+(i%26))) + "-" + time.Now().Format("150405"),
			Target:    "t:443",
			FullPath:  "/p.S/M",
			Status:    "completed",
			Payload:   strings.Repeat("x", 16),
			Transport: TransportOptions{Target: "t:443", Protocol: "grpc"},
		}
	}
	raw, _ := json.Marshal(seed)
	if err := os.WriteFile(filepath.Join(dir, "grpc_history.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	st := NewStore(dir)
	if got := len(st.ListHistory()); got != maxHistoryEntries {
		t.Fatalf("expected loadLocked to cap at %d, got %d", maxHistoryEntries, got)
	}

	// Add oversized payload (>256KB) with multibyte UTF-8
	bigPayload := strings.Repeat("中", 120000) // ~360KB
	if err := st.AddHistory(HistoryItem{
		ID:       "big-1",
		Target:   "big:443",
		FullPath: "/p.S/Big",
		Payload:  bigPayload,
		Status:   "completed",
	}); err != nil {
		t.Fatal(err)
	}
	item, ok := st.GetHistory("big-1")
	if !ok {
		t.Fatalf("expected GetHistory(big-1) found")
	}
	if !item.PayloadTruncated || len(item.Payload) > MaxHistoryPayloadBytes || item.PayloadSize != len(bigPayload) {
		t.Fatalf("unexpected truncation state: trunc=%v len=%d orig=%d", item.PayloadTruncated, len(item.Payload), item.PayloadSize)
	}
	sums := st.ListHistorySummaries()
	if len(sums) != maxHistoryEntries || sums[0].ID != "big-1" || !sums[0].PayloadTruncated {
		t.Fatalf("unexpected summaries: len=%d first=%+v", len(sums), sums[0])
	}
}

func TestSessionManager_TruncatedAndMissingStatusAndFakeLen(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/echo.Echo/TruncHdr", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc+proto")
		_, _ = w.Write([]byte{0x00, 0x00}) // only 2 bytes
	})
	mux.HandleFunc("/echo.Echo/NoStatus", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc+proto")
		// HTTP 200 without grpc-status trailer
		fr, _ := proxy.EncodeGRPCFrame([]byte{}, "grpc", "")
		_, _ = w.Write(fr)
	})
	mux.HandleFunc("/echo.Echo/FakeLen", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc+proto")
		var hdr [5]byte
		binary.BigEndian.PutUint32(hdr[1:5], 64*1024*1024) // claim 64MB, send 0 bytes
		_, _ = w.Write(hdr[:])
	})
	srv := httptest.NewServer(h2c.NewHandler(mux, &http2.Server{}))
	t.Cleanup(srv.Close)

	mgr := NewSessionManager(nil)
	t.Cleanup(mgr.CloseAll)
	target := srv.Listener.Addr().String()

	for _, tc := range []struct {
		id   string
		path string
	}{
		{"t1", "/echo.Echo/TruncHdr"},
		{"t2", "/echo.Echo/NoStatus"},
		{"t3", "/echo.Echo/FakeLen"},
	} {
		_, err := mgr.Start(StartRequest{
			SessionID:   tc.id,
			FullPath:    tc.path,
			CallType:    "unary",
			PayloadMode: "raw-hex",
			Payload:     "",
			Transport:   TransportOptions{Target: target, Protocol: "grpc-h2c"},
		})
		if err != nil {
			t.Fatalf("%s start failed: %v", tc.id, err)
		}
		snap := waitSessionDone(t, mgr, tc.id)
		if snap.Status == "completed" || snap.GRPCStatus == "0" {
			t.Fatalf("%s must not fabricate completed/0 OK on error, got %+v", tc.id, snap)
		}
	}
}
