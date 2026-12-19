package sysproc

import "testing"

func TestParseLsofTCPPorts(t *testing.T) {
	raw := []byte(`p1234
n127.0.0.1:54321->127.0.0.1:9000
n[::1]:54322->[::1]:9000
n*:8080
p5678
n192.168.1.5:60001->10.0.0.2:443
p0
n127.0.0.1:11111->127.0.0.1:9000
`)
	got := parseLsofTCPPorts(raw)
	if got[54321] != 1234 {
		t.Fatalf("IPv4 local port 54321 pid = %d, want 1234", got[54321])
	}
	if got[54322] != 1234 {
		t.Fatalf("IPv6 local port 54322 pid = %d, want 1234", got[54322])
	}
	if got[8080] != 1234 {
		t.Fatalf("listen port 8080 pid = %d, want 1234", got[8080])
	}
	if got[60001] != 5678 {
		t.Fatalf("port 60001 pid = %d, want 5678", got[60001])
	}
	if _, ok := got[11111]; ok {
		t.Fatalf("pid=0 entry should be ignored")
	}
}

func TestMacDisplayNameFromPath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Versions/130/Helpers/Google Chrome Helper (Renderer).app/Contents/MacOS/Google Chrome Helper (Renderer)", "Google Chrome"},
		{"/Applications/Safari.app/Contents/MacOS/Safari", "Safari"},
		{"/usr/bin/curl", "curl"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := macDisplayNameFromPath(tc.in); got != tc.want {
			t.Errorf("macDisplayNameFromPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
