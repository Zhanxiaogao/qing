package uisrv

import (
	"runtime/debug"
	"testing"
)

func TestParseMemLimitEnv(t *testing.T) {
	cases := []struct {
		in     string
		want   int64
		wantOK bool
	}{
		{"512", 512 << 20, true},
		{"768MiB", 768 << 20, true},
		{"1G", 1 << 30, true},
		{"1048576b", 1048576, true},
		{"0", 0, false},
		{"bad", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseMemLimitEnv(tc.in)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("parseMemLimitEnv(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestApplyDefaultMemLimit(t *testing.T) {
	prev := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(prev)

	t.Setenv("GOMEMLIMIT", "")
	t.Setenv("QING_GOMEMLIMIT", "640MiB")
	if got := ApplyDefaultMemLimit(); got != prev {
		// SetMemoryLimit returns previous limit; verify current limit separately.
		_ = got
	}
	if cur := debug.SetMemoryLimit(-1); cur != 640<<20 {
		t.Fatalf("current memory limit = %d, want %d", cur, 640<<20)
	}
}
