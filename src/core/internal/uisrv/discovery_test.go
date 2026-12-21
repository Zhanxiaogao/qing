package uisrv

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestQingPingIncludesNameAndPort(t *testing.T) {
	srv := &Server{
		cfg: Config{
			Port:      9000,
			ProxyType: "http",
		},
		appMetaPushed: map[string]struct{}{"com.demo.app": {}},
	}
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:9000/qing/ping", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec := httptest.NewRecorder()
	srv.handleQingPing(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if body["qing"] != true {
		t.Fatalf("expected qing=true, got %v", body["qing"])
	}
	if int(body["proxyPort"].(float64)) != 9000 {
		t.Fatalf("expected proxyPort=9000, got %v", body["proxyPort"])
	}
	if name, _ := body["name"].(string); name == "" {
		t.Fatalf("expected non-empty name in ping response")
	}
}

func TestLANDiscoveryResponder(t *testing.T) {
	srv := &Server{
		cfg: Config{
			Port:      9000,
			ProxyType: "http",
		},
	}
	ln, err := srv.startLANDiscoveryOn(net.IPv4(127, 0, 0, 1), 0)
	if err != nil {
		t.Fatalf("startLANDiscoveryOn: %v", err)
	}
	defer ln.Close()

	cli, err := net.DialUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0}, ln.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatalf("dial udp: %v", err)
	}
	defer cli.Close()

	if _, err := cli.Write([]byte(`{"qing_discover":1}`)); err != nil {
		t.Fatalf("write probe: %v", err)
	}
	_ = cli.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1024)
	n, err := cli.Read(buf)
	if err != nil {
		t.Fatalf("read discovery reply: %v", err)
	}
	var rep lanDiscoverReply
	if err := json.Unmarshal(buf[:n], &rep); err != nil {
		t.Fatalf("unmarshal reply: %v", err)
	}
	if !rep.Qing || rep.ProxyPort != 9000 || rep.Name == "" {
		t.Fatalf("unexpected reply: %+v", rep)
	}
}

func TestQingPingAllowsShortBurstBeforeRateLimit(t *testing.T) {
	srv := &Server{
		cfg: Config{
			Port:      9000,
			ProxyType: "http",
		},
	}
	for i := 0; i < 6; i++ {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:9001/qing/ping", nil)
		req.RemoteAddr = "192.168.1.66:54321"
		rec := httptest.NewRecorder()
		srv.handleQingPing(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("burst ping #%d got %d, want 200", i+1, rec.Code)
		}
	}
}
