package uisrv

import (
	"bytes"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
)

func TestCertP12OpenSSLPublicOnly(t *testing.T) {
	openssl, err := exec.LookPath("openssl")
	if err != nil {
		openssl = `C:\Program Files\Git\usr\bin\openssl.exe`
		if _, err := os.Stat(openssl); err != nil {
			t.Skip("openssl unavailable")
		}
	}
	s := newTestServerWithProxy(t)
	w := httptest.NewRecorder()
	s.handleCertP12(w, httptest.NewRequest(http.MethodGet, "/api/cert/p12", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("P12 status: %d", w.Code)
	}
	decode := func(option string) []byte {
		t.Helper()
		cmd := exec.Command(openssl, "pkcs12", "-passin", "pass:", option, "-nodes")
		applyHideWindow(cmd)
		cmd.Stdin = bytes.NewReader(w.Body.Bytes())
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("openssl %s: %v: %s", option, err, stderr.String())
		}
		return out
	}
	certs := decode("-nokeys")
	block, rest := pem.Decode(certs)
	if block == nil || block.Type != "CERTIFICATE" || !bytes.Equal(block.Bytes, s.certMgr.CADERBytes()) {
		t.Fatalf("missing or incorrect CA certificate: %q", certs)
	}
	if next, _ := pem.Decode(rest); next != nil {
		t.Fatalf("unexpected extra PEM block: %s", next.Type)
	}
	if keys := decode("-nocerts"); len(bytes.TrimSpace(keys)) != 0 {
		t.Fatalf("unexpected private key: %q", keys)
	}
}
