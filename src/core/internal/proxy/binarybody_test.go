package proxy

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/andybalholm/brotli"
)

// TestIsBinaryAPIContentType 钉住 A18的判定面：
// 只认明确声明 protobuf / msgpack / grpc 的 Content-Type，不做激进猜测。
func TestIsBinaryAPIContentType(t *testing.T) {
	yes := []string{
		"application/x-protobuf",
		"application/x-google-protobuf",
		"application/protobuf",
		"application/msgpack",
		"application/x-msgpack",
		"application/grpc",
		"application/grpc+proto",
		"application/grpc-web+proto",
		"  Application/X-Protobuf  ", // 大小写 + 空白要归一
	}
	for _, ct := range yes {
		if !isBinaryAPIContentType(ct) {
			t.Errorf("isBinaryAPIContentType(%q) = false, 期望 true", ct)
		}
	}
	no := []string{
		"",
		"application/json",
		"text/html; charset=utf-8",
		"application/octet-stream",
		"image/png",
	}
	for _, ct := range no {
		if isBinaryAPIContentType(ct) {
			t.Errorf("isBinaryAPIContentType(%q) = true, 期望 false", ct)
		}
	}
	// 口径说明（有意为之，不是漏判）：实现用 strings.Contains，
	// 因此任何「参数里带 protobuf/msgpack/grpc 字样」的 CT 都会命中
	// （例如 application/vnd.google.protobuf、application/grpc-web-text）。
	// 这对本功能是安全的 —— 多留几份 base64 只多占内存，不会误判已有响应。
	for _, ct := range []string{
		"application/vnd.google.protobuf",
		"application/grpc-web-text",
		"application/msgpack+json",
	} {
		if !isBinaryAPIContentType(ct) {
			t.Logf("口径变化提示：%q 不再命中，请复核判定是否已改为精确匹配", ct)
		}
	}
}

// TestCaptureImageBody_BinaryAPITypes 钉住 A18：protobuf / msgpack / grpc 响应
// 也要留原始字节（base64），前端「解码」视图靠它还原结构。
// 同时守住既有语义：图片照留；普通文本 / JSON / 空体不留。
func TestCaptureImageBody_BinaryAPITypes(t *testing.T) {
	type tc struct {
		name string
		ct   string
		raw  []byte
		want bool
	}
	cases := []tc{
		{"protobuf", "application/x-protobuf", []byte{0x08, 0x96, 0x01}, true},
		{"msgpack", "application/msgpack", []byte{0x81, 0xa1, 0x61, 0x01}, true},
		{"grpc", "application/grpc", []byte{0x00, 0x00, 0x00, 0x00, 0x02, 0x08, 0x01}, true},
		{"png", "image/png", []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a}, true},
		{"json", "application/json", []byte(`{"a":1}`), false},
		{"html", "text/html", []byte("<html></html>"), false},
		{"octet", "application/octet-stream", []byte{1, 2, 3}, false},
		{"emptyCT", "", []byte{1, 2, 3}, false},
		{"emptyBody", "application/x-protobuf", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &Flow{}
			f.captureImageBody(c.ct, "", c.raw)
			got := f.RespBodyBase64 != ""
			if got != c.want {
				t.Fatalf("ct=%q rawLen=%d → 留 base64=%v，期望 %v", c.ct, len(c.raw), got, c.want)
			}
			if !c.want {
				return
			}
			back, err := base64.StdEncoding.DecodeString(f.RespBodyBase64)
			if err != nil {
				t.Fatalf("base64 解不开：%v", err)
			}
			if !bytes.Equal(back, c.raw) {
				t.Fatalf("bytes 往返不一致：%x != %x", back, c.raw)
			}
		})
	}
}

// gzipBytes / brBytes / deflateBytes 造压缩样本（测试用，体量小）。
func gzipBytes(t *testing.T, raw []byte) []byte {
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

func brBytes(t *testing.T, raw []byte) []byte {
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

func deflateBytes(t *testing.T, raw []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	fw, err := flate.NewWriter(&b, flate.DefaultCompression)
	if err != nil {
		t.Fatalf("flate 创建失败：%v", err)
	}
	if _, err := fw.Write(raw); err != nil {
		t.Fatalf("flate 写入失败：%v", err)
	}
	if err := fw.Close(); err != nil {
		t.Fatalf("flate 关闭失败：%v", err)
	}
	return b.Bytes()
}

// TestCaptureImageBody_DecodesContentEncoding 钉住 的修复：
// 图片响应的字节必须先按 Content-Encoding 解密再 base64 —— 否则前端拿到的是压缩块，
// <img> 破图、复制剪贴板报「不是合法 PNG」（实测 pgyer 二维码就是 Content-Encoding: br）。
// 同时守住边界：protobuf/msgpack 的 base64 仍是**传输态**（Hex / 解码视图依赖它）。
func TestCaptureImageBody_DecodesContentEncoding(t *testing.T) {
	// 一段带 PNG 魔数的假图片字节，够断言「解出来后与原始一致」
	img := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 'I', 'H', 'D', 'R', 1, 2, 3, 4}

	cases := []struct {
		name string
		enc  string
		body []byte
	}{
		{"br", "br", brBytes(t, img)},
		{"gzip", "gzip", gzipBytes(t, img)},
		{"deflate", "deflate", deflateBytes(t, img)},
		{"no-encoding", "", img},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &Flow{}
			f.captureImageBody("image/png", c.enc, c.body)
			back, err := base64.StdEncoding.DecodeString(f.RespBodyBase64)
			if err != nil {
				t.Fatalf("base64 解不开：%v", err)
			}
			if !bytes.Equal(back, img) {
				t.Fatalf("图片未按 Content-Encoding 解密：got=%x want=%x", back, img)
			}
		})
	}

	// 边界：protobuf 不解密（base64 仍是传输态字节）
	t.Run("protobuf-keeps-transfer-bytes", func(t *testing.T) {
		raw := []byte{0x08, 0x96, 0x01, 0x12, 0x03, 'a', 'b', 'c'}
		body := gzipBytes(t, raw)
		f := &Flow{}
		f.captureImageBody("application/x-protobuf", "gzip", body)
		back, err := base64.StdEncoding.DecodeString(f.RespBodyBase64)
		if err != nil {
			t.Fatalf("base64 解不开：%v", err)
		}
		if !bytes.Equal(back, body) {
			t.Fatalf("protobuf 的 base64 语义被改了：got=%x want=%x", back, body)
		}
	})

	// 解压失败 / 声明与实际不符：退回原始字节，不能把 base64 变空
	t.Run("decode-fail-falls-back", func(t *testing.T) {
		raw := []byte{0x89, 'P', 'N', 'G', 9, 9, 9}
		f := &Flow{}
		f.captureImageBody("image/png", "br", raw)
		back, err := base64.StdEncoding.DecodeString(f.RespBodyBase64)
		if err != nil {
			t.Fatalf("base64 解不开：%v", err)
		}
		if !bytes.Equal(back, raw) {
			t.Fatalf("解压失败应退回原始字节：got=%x want=%x", back, raw)
		}
	})
}

// TestDecodeBodyBytes 钉住解码器的边界：未声明 / 解压失败 / 超限都要返回错误。
func TestDecodeBodyBytes(t *testing.T) {
	raw := bytes.Repeat([]byte("qing-image-"), 64)
	if _, err := DecodeBodyBytes(raw, "", 1024); !errors.Is(err, ErrNoContentEncoding) {
		t.Fatalf("未声明 Content-Encoding 应返回 ErrNoContentEncoding，got %v", err)
	}
	if b, err := DecodeBodyBytes(gzipBytes(t, raw), "gzip", 1<<20); err != nil || !bytes.Equal(b, raw) {
		t.Fatalf("gzip 解码失败：%v", err)
	}
	if b, err := DecodeBodyBytes(brBytes(t, raw), "BR", 1<<20); err != nil || !bytes.Equal(b, raw) {
		t.Fatalf("brotli 解码失败（大小写不敏感）：%v", err)
	}
	if b, err := DecodeBodyBytes(deflateBytes(t, raw), "deflate", 1<<20); err != nil || !bytes.Equal(b, raw) {
		t.Fatalf("deflate 解码失败：%v", err)
	}
	if _, err := DecodeBodyBytes(gzipBytes(t, raw), "gzip", 8); !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("解压后超过 limit 必须返回 ErrBodyTooLarge（防压缩炸弹），got %v", err)
	}
	if _, err := DecodeBodyBytes([]byte("not-gzip"), "gzip", 1024); err == nil {
		t.Fatalf("损坏的压缩体必须返回错误")
	}
}
