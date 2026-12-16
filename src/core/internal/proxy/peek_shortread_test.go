package proxy

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"
)

// makeClientHello 构造一条最小的、带 SNI 扩展的 TLS ClientHello 记录。
// 布局与 parseSNI 的期望严格对齐（见 proxy.go 的 parseSNI）：
//
// 记录层：0x16 0x03 0x01 len(2)
// 握手层：0x01 len(3) version(2) random(32) sidLen(1)=0
// csLen(2)=2 cs(2) compLen(1)=1 comp(1)=0
// extTotal(2) + server_name 扩展
func makeClientHello(sni string) []byte {
	name := []byte(sni)
	ext := make([]byte, 0, 5+len(name))
	ext = append(ext, 0x00, 0x00)              // 扩展类型 server_name
	ext = append(ext, 0x00, byte(len(name)+5)) // 扩展长度（大端：高字节在前）
	ext = append(ext, 0x00, byte(len(name)+3)) // server_name_list 长度（大端）
	ext = append(ext, 0x00)                    // name_type = host_name
	ext = append(ext, byte(len(name)>>8), byte(len(name)))
	ext = append(ext, name...)

	hs := make([]byte, 0, 64+len(ext))
	hs = append(hs, 0x01)                // ClientHello
	hs = append(hs, 0x00, 0x00, 0x00)    // 握手长度占位
	hs = append(hs, 0x03, 0x03)          // legacy_version
	hs = append(hs, make([]byte, 32)...) // random
	hs = append(hs, 0x00)                // session_id 长度 = 0
	hs = append(hs, 0x00, 0x02)          // cipher_suites 长度
	hs = append(hs, 0x13, 0x01)          // TLS_AES_128_GCM_SHA256
	hs = append(hs, 0x01, 0x00)          // compression: 长度 1, null
	hs = append(hs, byte(len(ext)>>8), byte(len(ext)))
	hs = append(hs, ext...)
	n := len(hs) - 4
	hs[1] = byte(n >> 16)
	hs[2] = byte(n >> 8)
	hs[3] = byte(n)

	rec := []byte{0x16, 0x03, 0x01, 0x00, 0x00}
	rec[3] = byte(len(hs) >> 8)
	rec[4] = byte(len(hs))
	return append(rec, hs...)
}

// 先证明构造器与 SNI 解析自洽 —— 否则下面三个用例的「回退到主机名」断言会掩盖构造错误。
func TestPeekClientHello_HelperParsesSNI(t *testing.T) {
	full := makeClientHello("helper.example")
	if got := parseSNI(full[5:]); got != "helper.example" {
		t.Fatalf("构造的 ClientHello 无法被 parseSNI 解析：got %q", got)
	}
}

// P2-4 回归 ①：记录头只到 3 字节就中断。
// 回放给上游的前缀必须**恰好**是实际读走的 3 字节。
// 旧实现返回整个 5 字节切片，末尾 2 个 0x00 是 make 出来的零值 —— 上游会收到
// 「前面多出零字节」的流，TLS 记录层直接判为非法，握手必失败。
func TestPeekClientHello_ShortHeaderReplaysExactly(t *testing.T) {
	full := makeClientHello("short.example")
	c1, c2 := net.Pipe()
	defer c1.Close()
	go func() {
		defer c2.Close()
		_, _ = c2.Write(full[:3])
	}()

	pre, sni := peekClientHello(c1, "connect-host:443")

	if len(pre) != 3 {
		t.Fatalf("前缀长度应为 3（实际只读走 3 字节），得到 %d：% x —— 未读到的零值被当成网络字节回放了",
			len(pre), pre)
	}
	if !bytes.Equal(pre, full[:3]) {
		t.Fatalf("前缀内容必须等于实际读走的字节\nwant % x\ngot  % x", full[:3], pre)
	}
	if sni != "connect-host" {
		t.Fatalf("拿不到 SNI 时应回退到 CONNECT 主机名（已去端口），得到 %q", sni)
	}
}

// P2-4 回归 ②：记录体读了 15-5=10 字节后中断。
// 已读走的 body 字节必须留在回放前缀里。
// 旧实现只回放 5 字节记录头，把这 10 字节**丢掉** —— 上游收到残缺 ClientHello。
func TestPeekClientHello_ShortBodyKeepsBytesAlreadyRead(t *testing.T) {
	full := makeClientHello("short-body.example")
	c1, c2 := net.Pipe()
	defer c1.Close()
	go func() {
		defer c2.Close()
		_, _ = c2.Write(full[:15]) // 5 字节记录头 + 10 字节记录体
	}()

	pre, _ := peekClientHello(c1, "h:443")

	if len(pre) != 15 {
		t.Fatalf("前缀长度应为 15（记录头 5 + 已读体 10），得到 %d：% x —— 已读走的 body 字节被丢弃了",
			len(pre), pre)
	}
	if !bytes.Equal(pre, full[:15]) {
		t.Fatalf("前缀内容必须与客户端发出的字节逐字节一致\nwant % x\ngot  % x", full[:15], pre)
	}
}

// P2-4 回归 ③（现实场景）：ClientHello 跨 TCP 段到达，第二段晚于读超时。
// 这是弱网 / 手机端首包慢的真实形态，也正是「抓不到包 + 上传失败」的现场。
//
// 断言两件事的合取：
// 1. 回放前缀是原始字节流的**前缀**（不多字节 —— 排除凭空补零）；
// 2. 前缀 + 之后从连接读到的字节 = 原始 ClientHello（不少字节 —— 排除丢弃）。
//
// 两条同时成立才说明这条连接的字节流没有被嗅探破坏。
func TestPeekClientHello_SlowSecondSegmentKeepsStreamIntact(t *testing.T) {
	old := peekTimeout
	peekTimeout = 80 * time.Millisecond
	defer func() { peekTimeout = old }()

	full := makeClientHello("slow-seg.example")
	const split = 9 // 记录头 5 + 记录体 4，第二段迟到

	c1, c2 := net.Pipe()
	defer c1.Close()
	go func() {
		defer c2.Close()
		if _, err := c2.Write(full[:split]); err != nil {
			return
		}
		time.Sleep(3 * peekTimeout) // 超过读超时 → 第一段读取必定以 timeout 结束
		_, _ = c2.Write(full[split:])
	}()

	pre, sni := peekClientHello(c1, "h:443")

	if !bytes.HasPrefix(full, pre) {
		t.Fatalf("回放前缀必须是原始字节流的前缀（不得凭空多出字节）\npre  = % x\nfull = % x", pre, full)
	}
	if sni != "h" {
		t.Fatalf("短读时拿不到 SNI，应回退到 CONNECT 主机名，得到 %q", sni)
	}

	rest, err := io.ReadAll(c1)
	if err != nil {
		t.Fatalf("读取剩余字节失败：%v", err)
	}
	got := append(append([]byte{}, pre...), rest...)
	if !bytes.Equal(got, full) {
		t.Fatalf("前缀 + 后续读取必须逐字节还原客户端发出的 ClientHello（不得丢字节）\nwant % x\ngot  % x",
			full, got)
	}
}
