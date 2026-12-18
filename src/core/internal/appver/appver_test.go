package appver

import "testing"

func TestCurrentFallback(t *testing.T) {
	orig := Version
	t.Cleanup(func() { Version = orig })

	Version = "  "
	if got := Current(); got != "dev" {
		t.Fatalf("Current() = %q, want %q", got, "dev")
	}
	Version = " v1.8.0 "
	if got := Current(); got != "v1.8.0" {
		t.Fatalf("Current() = %q, want %q", got, "v1.8.0")
	}
}

func TestParseAndCompareSemver(t *testing.T) {
	cases := []struct {
		name   string
		a, b   string
		want   int
		wantOK bool
	}{
		{"equal with v", "v1.8.0", "1.8.0", 0, true},
		{"minor newer", "v1.8.0", "v1.9.0", -1, true},
		{"major newer", "v1.9.9", "v2.0.0", -1, true},
		{"patch older", "v1.8.2", "v1.8.1", 1, true},
		{"two-part semver", "v1.8", "v1.8.0", 0, true},
		{"build metadata ignored", "v1.8.0+abc", "v1.8.0+def", 0, true},
		{"prerelease lower than release", "v1.8.0-rc.1", "v1.8.0", -1, true},
		{"prerelease numeric compare", "v1.8.0-rc.2", "v1.8.0-rc.10", -1, true},
		{"dev invalid", "dev", "v1.8.0", 0, false},
		{"garbage invalid", "v1.x.0", "v1.8.0", 0, false},
		{"empty prerelease invalid", "v1.8.0-", "v1.8.0", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := CompareSemver(tc.a, tc.b)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("CompareSemver(%q, %q) = (%d, %v), want (%d, %v)", tc.a, tc.b, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestHasNewerVersion(t *testing.T) {
	if has, isDev := HasNewerVersion("v1.8.0", "v1.9.0"); !has || isDev {
		t.Fatalf("got (%v, %v), want (true, false)", has, isDev)
	}
	if has, isDev := HasNewerVersion("v1.8.0", "v1.8.0"); has || isDev {
		t.Fatalf("got (%v, %v), want (false, false)", has, isDev)
	}
	if has, isDev := HasNewerVersion("dev", "v1.8.0"); has || !isDev {
		t.Fatalf("got (%v, %v), want (false, true)", has, isDev)
	}
}

func TestRepoMetadata(t *testing.T) {
	wantRepo := "https://github.com/qover12/qing"
	if got := RepoURL(); got != wantRepo {
		t.Fatalf("RepoURL() = %q, want %q", got, wantRepo)
	}
	if got := ReleasesURL(); got != wantRepo+"/releases" {
		t.Fatalf("ReleasesURL() = %q, want %q", got, wantRepo+"/releases")
	}
	if got := IssuesNewURL(); got != wantRepo+"/issues/new/choose" {
		t.Fatalf("IssuesNewURL() = %q, want %q", got, wantRepo+"/issues/new/choose")
	}
	if License != "MIT License" {
		t.Fatalf("License = %q, want %q", License, "MIT License")
	}
}
