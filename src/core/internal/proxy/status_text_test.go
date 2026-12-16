package proxy

import "testing"

func TestCleanStatusText(t *testing.T) {
	cases := []struct {
		code   int
		status string
		want   string
	}{
		{200, "200 OK", "OK"},
		{200, "OK", "OK"},
		{201, "201 Created", "Created"},
		{204, "204", "No Content"},
		{200, "", "OK"},
		{200, "2000 items", "2000 items"},
		{0, "Tunnel Established", "Tunnel Established"},
	}
	for _, tc := range cases {
		if got := cleanStatusText(tc.code, tc.status); got != tc.want {
			t.Errorf("cleanStatusText(%d, %q) = %q, want %q", tc.code, tc.status, got, tc.want)
		}
	}
}
