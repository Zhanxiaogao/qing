//go:build windows

package sysproc

import (
	"net"
	"strings"
	"testing"
)

func TestInfoByLocalUDPPort_ResolvesCurrentProcess(t *testing.T) {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket udp4 failed: %v", err)
	}
	defer pc.Close()

	port := pc.LocalAddr().(*net.UDPAddr).Port
	name, exePath := InfoByLocalPortProto(17, port)
	if name == "" || exePath == "" {
		t.Fatalf("expected UDP port %d to resolve current test process, got name=%q path=%q", port, name, exePath)
	}
	if !strings.Contains(strings.ToLower(exePath), ".exe") {
		t.Fatalf("unexpected exePath=%q", exePath)
	}
	if got := NameByLocalPortProto(17, port); got != name {
		t.Fatalf("NameByLocalPortProto mismatch: got=%q want=%q", got, name)
	}
}
