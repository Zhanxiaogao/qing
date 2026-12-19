package sysops

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"testing"
	"time"
)

func TestParseNetworkServiceOrder_SkipsDisabled(t *testing.T) {
	raw := `An asterisk (*) denotes that a network service is disabled.
(1) *Thunderbolt Bridge
(Hardware Port: Thunderbolt Bridge, Device: bridge0)

(2) Wi-Fi
(Hardware Port: Wi-Fi, Device: en0)

(3) USB 10/100/1000 LAN
(Hardware Port: USB 10/100/1000 LAN, Device: en5)
`
	svcs := parseNetworkServiceOrder(raw)
	if len(svcs) != 3 {
		t.Fatalf("len(svcs) = %d, want 3", len(svcs))
	}
	if !svcs[0].disabled || svcs[0].name != "Thunderbolt Bridge" {
		t.Fatalf("first service = %+v, want disabled Thunderbolt Bridge", svcs[0])
	}
	if got := pickActiveNetworkService(svcs, "bridge0"); got != "Wi-Fi" {
		t.Fatalf("pickActiveNetworkService(disabled bridge0) = %q, want Wi-Fi", got)
	}
	if got := pickActiveNetworkService(svcs, "en5"); got != "USB 10/100/1000 LAN" {
		t.Fatalf("pickActiveNetworkService(en5) = %q, want USB 10/100/1000 LAN", got)
	}
}

func TestFormatDarwinProxyServer(t *testing.T) {
	web := []darwinProxyState{{kind: "web", enabled: true, server: "127.0.0.1", port: "9000"}}
	if got := formatDarwinProxyServer(web); got != "127.0.0.1:9000" {
		t.Fatalf("web = %q, want 127.0.0.1:9000", got)
	}
	socks := []darwinProxyState{{kind: "socks", enabled: true, server: "127.0.0.1", port: "9000"}}
	if got := formatDarwinProxyServer(socks); got != "socks=127.0.0.1:9000" {
		t.Fatalf("socks = %q, want socks=127.0.0.1:9000", got)
	}
	off := []darwinProxyState{{kind: "socks", enabled: false, server: "127.0.0.1", port: "9000"}}
	if got := formatDarwinProxyServer(off); got != "" {
		t.Fatalf("off = %q, want empty", got)
	}
}

func TestParseSecurityCertDump(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	makeCert := func(cn, org string, notAfter time.Time) ([]byte, string) {
		tmpl := &x509.Certificate{
			SerialNumber: big.NewInt(time.Now().UnixNano()),
			Subject:      pkix.Name{CommonName: cn, Organization: []string{org}},
			NotBefore:    time.Now().Add(-24 * time.Hour),
			NotAfter:     notAfter,
			IsCA:         true,
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		fp := fmt.Sprintf("%X", sha1.Sum(der))
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), fp
	}

	curPEM, curFP := makeCert("qing Root CA", "qing", time.Now().Add(365*24*time.Hour))
	oldPEM, oldFP := makeCert("qing Root CA", "qing", time.Now().Add(-1*time.Hour))
	otherPEM, _ := makeCert("Apple Root CA", "Apple Inc.", time.Now().Add(365*24*time.Hour))

	dump := append([]byte("SHA-1 hash: "+curFP+"\n"), curPEM...)
	dump = append(dump, []byte("SHA-1 hash: "+oldFP+"\n")...)
	dump = append(dump, oldPEM...)
	dump = append(dump, otherPEM...)

	got := parseSecurityCertDump(dump, curFP, "login")
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2 (filter out non-qing)", len(got))
	}
	if !got[0].IsCurrent || got[0].Stale {
		t.Fatalf("current cert flags wrong: %+v", got[0])
	}
	if got[1].IsCurrent || !got[1].Expired || !got[1].Stale {
		t.Fatalf("expired cert flags wrong: %+v", got[1])
	}
}
