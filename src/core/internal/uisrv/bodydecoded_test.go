package uisrv

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/andybalholm/brotli"

	"qing/core/internal/proxy"
)

func writeTemp(t *testing.T, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "body.bin")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatalf("写临时正文失败：%v", err)
	}
	return p
}

func gz(t *testing.T, raw []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	if _, err := zw.Write(raw); err != nil {
		t.Fatalf("gzip 写入失败：%v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip 关闭失败：%v", err)
	}
	return b.Bytes()
}

func br(t *testing.T, raw []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	bw := brotli.NewWriterLevel(&b, 5)
	if _, err := bw.Write(raw); err != nil {
		t.Fatalf("brotli 写入失败：%v", err)
	}
	if err := bw.Close(); err != nil {
		t.Fatalf("brotli 关闭失败：%v", err)
	}
	return b.Bytes()
}

// TestDecodeSpooledBody 钉住 新增的「解码后正文」端点核心：
// 落盘文件是传输态字节，图片预览必须拿到按 Content-Encoding 解压后的字节。
func TestDecodeSpooledBody(t *testing.T) {
	img := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 1, 2, 3, 4, 5}

	t.Run("no-encoding", func(t *testing.T) {
		body, st, msg := decodeSpooledBody(writeTemp(t, img), "")
		if st != http.StatusOK || msg != "" || !bytes.Equal(body, img) {
			t.Fatalf("未压缩正文应原样下发：st=%d msg=%q body=%x", st, msg, body)
		}
	})
	t.Run("gzip", func(t *testing.T) {
		body, st, msg := decodeSpooledBody(writeTemp(t, gz(t, img)), "gzip")
		if st != http.StatusOK || msg != "" || !bytes.Equal(body, img) {
			t.Fatalf("gzip 正文未解密：st=%d msg=%q body=%x", st, msg, body)
		}
	})
	t.Run("br", func(t *testing.T) {
		body, st, msg := decodeSpooledBody(writeTemp(t, br(t, img)), "br")
		if st != http.StatusOK || msg != "" || !bytes.Equal(body, img) {
			t.Fatalf("br 正文未解密：st=%d msg=%q body=%x", st, msg, body)
		}
	})
	t.Run("unknown-encoding-passthrough", func(t *testing.T) {
		body, st, _ := decodeSpooledBody(writeTemp(t, img), "identity")
		if st != http.StatusOK || !bytes.Equal(body, img) {
			t.Fatalf("未识别的编码应原样下发：st=%d body=%x", st, body)
		}
	})
	t.Run("corrupt-br", func(t *testing.T) {
		_, st, msg := decodeSpooledBody(writeTemp(t, img), "br")
		if st != http.StatusUnprocessableEntity || msg == "" {
			t.Fatalf("损坏的压缩体应回 422 并带说明：st=%d msg=%q", st, msg)
		}
	})
	t.Run("missing-file", func(t *testing.T) {
		_, st, msg := decodeSpooledBody(filepath.Join(t.TempDir(), "nope.bin"), "")
		if st != http.StatusNotFound || msg == "" {
			t.Fatalf("文件缺失应回 404：st=%d msg=%q", st, msg)
		}
	})
}

// TestRequestRawBytes 钉住请求体字节来源的优先级：
// ReqBodyBase64（multipart）→ ReqBodyRawB64（非法 UTF-8/压缩体）→ ReqBody 文本。
func TestRequestRawBytes(t *testing.T) {
	img := []byte{0x89, 'P', 'N', 'G', 0x00, 0x01, 0x02, 0x03}
	t.Run("base64", func(t *testing.T) {
		f := &proxy.Flow{ReqBodyBase64: base64.StdEncoding.EncodeToString(img)}
		raw, fromB64, ok := requestRawBytes(f)
		if !ok || !fromB64 || !bytes.Equal(raw, img) {
			t.Fatalf("ReqBodyBase64 应优先且标记 fromBase64：ok=%v fromB64=%v raw=%x", ok, fromB64, raw)
		}
	})
	t.Run("raw-b64", func(t *testing.T) {
		f := &proxy.Flow{ReqBodyRawB64: base64.StdEncoding.EncodeToString(img)}
		raw, fromB64, ok := requestRawBytes(f)
		if !ok || !fromB64 || !bytes.Equal(raw, img) {
			t.Fatalf("ReqBodyRawB64 应可用且标记 fromBase64：ok=%v fromB64=%v raw=%x", ok, fromB64, raw)
		}
	})
	t.Run("text", func(t *testing.T) {
		f := &proxy.Flow{ReqBody: "hello"}
		raw, fromB64, ok := requestRawBytes(f)
		if !ok || fromB64 || string(raw) != "hello" {
			t.Fatalf("纯文本应返回文本且不标记 fromBase64：ok=%v fromB64=%v raw=%q", ok, fromB64, raw)
		}
	})
	t.Run("empty", func(t *testing.T) {
		if _, _, ok := requestRawBytes(&proxy.Flow{}); ok {
			t.Fatal("空请求体不应返回 ok")
		}
	})
}

// TestDecodeRawBody_Gzip 钉住请求体按 Content-Encoding 解码（与响应 spool 共用）。
func TestDecodeRawBody_Gzip(t *testing.T) {
	img := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	body, st, msg := decodeRawBody(gz(t, img), "gzip")
	if st != http.StatusOK || msg != "" || !bytes.Equal(body, img) {
		t.Fatalf("gzip 请求体未解码：st=%d msg=%q body=%x", st, msg, body)
	}
}

func TestBodyDecodedMemoryFallbackAndRange(t *testing.T) {
	srv := newTestServerWithProxy(t)
	f := seedBodyFlow(t, srv, "", "%PDF-1.4\nhello-world")
	if f == nil || f.ID == "" {
		t.Fatal("seedBodyFlow 失败")
	}

	req := httptest.NewRequest(http.MethodGet, "/api/flow/"+f.ID+"/body/decoded", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Range", "bytes=0-3")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("期望 206 Partial Content，实得 %d (body=%s)", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "%PDF" {
		t.Fatalf("Range 片段错误：%q", rec.Body.String())
	}
	if ct := resolvePreviewContentType("", "", "https://example.com/doc/test.pdf?v=1", "/doc/test.pdf?v=1"); ct != "application/pdf" {
		t.Fatalf("MIME 后缀兜底错误：%q", ct)
	}
}
