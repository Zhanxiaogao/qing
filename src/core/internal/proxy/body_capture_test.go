package proxy

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func readAllWithBuf(r io.Reader, bufSize int) ([]byte, error) {
	buf := make([]byte, bufSize)
	var out bytes.Buffer
	for {
		n, err := r.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
		}
		if err == io.EOF {
			return out.Bytes(), nil
		}
		if err != nil {
			return out.Bytes(), err
		}
	}
}

func TestDechunkReader_ValidChunked(t *testing.T) {
	raw := "4\r\nWiki\r\n5;ext=1\r\npedia\r\n0\r\n\r\n"
	dr := newDechunkReader(io.NopCloser(strings.NewReader(raw)))
	defer dr.Close()

	got, err := io.ReadAll(dr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != "Wikipedia" {
		t.Fatalf("got %q, want %q", string(got), "Wikipedia")
	}
}

func TestDechunkReader_PlainFallbackPassthrough(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		bufSize int
	}{
		{
			name:    "multiline JSON",
			input:   "{\n  \"status\": \"ok\",\n  \"count\": 2\n}",
			bufSize: 4096,
		},
		{
			name:    "leading blank lines and semicolon",
			input:   "\r\n\r\nvar a = 1; var b = 2;\r\nsecond line\r\n",
			bufSize: 4096,
		},
		{
			name:    "small 4-byte buffer without trailing newline",
			input:   `{"a":1,"b":2,"c":"hello;world"}`,
			bufSize: 4,
		},
		{
			name:    "small 4-byte buffer multiline HTML",
			input:   "<html>\r\n<body>Hello &amp; World</body>\r\n</html>\r\n",
			bufSize: 4,
		},
		{
			name:    "blank lines only",
			input:   "\r\n\r\n",
			bufSize: 4,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dr := newDechunkReader(io.NopCloser(strings.NewReader(tc.input)))
			defer dr.Close()

			got, err := readAllWithBuf(dr, tc.bufSize)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(got) != tc.input {
				t.Fatalf("got %q, want %q", string(got), tc.input)
			}
		})
	}
}
