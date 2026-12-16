package uisrv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"qing/core/internal/proxy"
)

func TestC20_ReadFileBoundedSkipsOversized(t *testing.T) {
	dir := t.TempDir()
	small := filepath.Join(dir, "small.bin")
	big := filepath.Join(dir, "big.bin")

	if err := os.WriteFile(small, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(big, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}

	b, ok := readFileBounded(small, 5)
	if !ok || string(b) != "hello" {
		t.Fatalf("expected small file read ok, got ok=%v data=%q", ok, string(b))
	}
	if b2, ok2 := readFileBounded(big, 5); ok2 || b2 != nil {
		t.Fatalf("expected oversized file skipped, got ok=%v len=%d", ok2, len(b2))
	}
}

func TestC13_FlowSummaryDerivesCookieAndServer(t *testing.T) {
	longCookie := "a=" + strings.Repeat("x", 800)
	f := &proxy.Flow{
		ID: "f-c13",
		ReqHeaders: [][2]string{
			{"Cookie", longCookie},
		},
		RespHeaders: [][2]string{
			{"Server", "nginx/1.25"},
		},
	}
	sum := f.Summary()
	if len(sum.ReqHeaders) != 0 || len(sum.RespHeaders) != 0 {
		t.Fatal("Summary should clear full headers")
	}
	if len(sum.ReqCookie) != 512 || !strings.HasPrefix(sum.ReqCookie, "a=xxx") {
		t.Fatalf("expected ReqCookie truncated to 512B, got len=%d", len(sum.ReqCookie))
	}
	if sum.RespServer != "nginx/1.25" {
		t.Fatalf("expected RespServer=nginx/1.25, got %q", sum.RespServer)
	}
}
