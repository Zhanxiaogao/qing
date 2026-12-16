package tunbridge

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// prefixConn 在底层 net.Conn 前重放已预读的字节，确保代理层看到完整首包。
// 显式透传 CloseWrite / CloseRead，避免包装后失去 TCP 半关闭语义导致客户端挂起。
type prefixConn struct {
	net.Conn
	buf []byte
}

func (c *prefixConn) Read(p []byte) (int, error) {
	if len(c.buf) > 0 {
		n := copy(p, c.buf)
		c.buf = c.buf[n:]
		return n, nil
	}
	return c.Conn.Read(p)
}

func (c *prefixConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return errors.New("underlying conn does not support CloseWrite")
}

func (c *prefixConn) CloseRead() error {
	if cr, ok := c.Conn.(interface{ CloseRead() error }); ok {
		return cr.CloseRead()
	}
	return errors.New("underlying conn does not support CloseRead")
}

// peekConnectionMeta 读取连接首包，尽量提取真实域名（TLS SNI > HTTP Host > DNS 缓存 > 原始目标 IP），
// 并返回一个无损重放首包的 net.Conn。
func peekConnectionMeta(conn net.Conn, dstIP string, dstPort int, dnsLookup func(string) string) (string, net.Conn) {
	fallback := net.JoinHostPort(dstIP, strconv.Itoa(dstPort))

	// 短超时预读首包：若为服务端先发 banner 的协议（SSH/SMTP 等），超时后立刻透传不阻塞。
	// 若首包是分片的 TLS ClientHello（单包未收齐 record 长度），在总预算内补读一次以保证 SNI 提取成功。
	deadline := time.Now().Add(220 * time.Millisecond)
	_ = conn.SetReadDeadline(deadline)
	buf := make([]byte, 4096)
	total := 0
	for total < len(buf) {
		n, err := conn.Read(buf[total:])
		if n > 0 {
			total += n
		}
		if err != nil || total == 0 {
			break
		}
		// 仅在看起来是 TLS Handshake 且尚未收齐完整 record 时继续补读，其它协议首包到位即止。
		if total >= 5 && buf[0] == 0x16 && buf[1] == 0x03 {
			need := 5 + int(binary.BigEndian.Uint16(buf[3:5]))
			if need > len(buf) {
				need = len(buf)
			}
			if total < need && time.Now().Before(deadline) {
				continue
			}
		}
		break
	}
	_ = conn.SetReadDeadline(time.Time{})

	var pre []byte
	if total > 0 {
		pre = buf[:total]
	}
	replay := net.Conn(conn)
	if len(pre) > 0 {
		replay = &prefixConn{Conn: conn, buf: pre}
	}

	// 1. TLS ClientHello -> SNI
	if sni := extractTLSClientHelloSNI(pre); sni != "" {
		return net.JoinHostPort(sni, strconv.Itoa(dstPort)), replay
	}

	// 2. 明文 HTTP -> Host 头
	if host := extractHTTPHost(pre); host != "" {
		if _, _, err := net.SplitHostPort(host); err == nil {
			return host, replay
		}
		return net.JoinHostPort(host, strconv.Itoa(dstPort)), replay
	}

	// 3. 被动 DNS 缓存兜底
	if dnsLookup != nil {
		if domain := dnsLookup(dstIP); domain != "" {
			return net.JoinHostPort(domain, strconv.Itoa(dstPort)), replay
		}
	}

	return fallback, replay
}

// extractTLSClientHelloSNI 从 TLS Record 中提取 ClientHello 的 SNI 域名（零外部依赖）。
func extractTLSClientHelloSNI(data []byte) string {
	// TLS record header: type(1)=0x16, version(2)=0x03 0x0x, length(2)
	if len(data) < 5 || data[0] != 0x16 || data[1] != 0x03 {
		return ""
	}
	recordLen := int(binary.BigEndian.Uint16(data[3:5]))
	if recordLen <= 0 {
		return ""
	}
	end := 5 + recordLen
	if end > len(data) {
		end = len(data)
	}
	hs := data[5:end]
	// Handshake header: msg_type(1)=0x01 (ClientHello), length(3)
	if len(hs) < 4 || hs[0] != 0x01 {
		return ""
	}
	pos := 4
	// client_version(2) + random(32)
	if pos+34 > len(hs) {
		return ""
	}
	pos += 34
	// session_id
	if pos+1 > len(hs) {
		return ""
	}
	sidLen := int(hs[pos])
	pos += 1 + sidLen
	// cipher_suites
	if pos+2 > len(hs) {
		return ""
	}
	csLen := int(binary.BigEndian.Uint16(hs[pos : pos+2]))
	pos += 2 + csLen
	// compression_methods
	if pos+1 > len(hs) {
		return ""
	}
	cmLen := int(hs[pos])
	pos += 1 + cmLen
	// extensions length
	if pos+2 > len(hs) {
		return ""
	}
	extTotal := int(binary.BigEndian.Uint16(hs[pos : pos+2]))
	pos += 2
	extEnd := pos + extTotal
	if extEnd > len(hs) {
		extEnd = len(hs)
	}
	for pos+4 <= extEnd {
		extType := binary.BigEndian.Uint16(hs[pos : pos+2])
		extLen := int(binary.BigEndian.Uint16(hs[pos+2 : pos+4]))
		pos += 4
		if pos+extLen > extEnd {
			break
		}
		if extType == 0x0000 { // server_name
			ext := hs[pos : pos+extLen]
			if len(ext) < 5 {
				return ""
			}
			ep := 2
			for ep+3 <= len(ext) {
				nameType := ext[ep]
				nameLen := int(binary.BigEndian.Uint16(ext[ep+1 : ep+3]))
				ep += 3
				if ep+nameLen > len(ext) {
					break
				}
				if nameType == 0x00 && nameLen > 0 {
					return sanitizeHostToken(string(ext[ep : ep+nameLen]))
				}
				ep += nameLen
			}
		}
		pos += extLen
	}
	return ""
}

var httpMethodPrefixes = [][]byte{
	[]byte("GET "),
	[]byte("POST "),
	[]byte("PUT "),
	[]byte("DELETE "),
	[]byte("HEAD "),
	[]byte("OPTIONS "),
	[]byte("PATCH "),
	[]byte("CONNECT "),
	[]byte("TRACE "),
}

// extractHTTPHost 从明文 HTTP 首包提取 Host 请求头。
func extractHTTPHost(data []byte) string {
	if len(data) < 12 {
		return ""
	}
	isHTTP := false
	for _, p := range httpMethodPrefixes {
		if bytes.HasPrefix(data, p) {
			isHTTP = true
			break
		}
	}
	if !isHTTP {
		return ""
	}
	lines := bytes.Split(data, []byte("\n"))
	for i := 1; i < len(lines); i++ {
		line := strings.TrimRight(string(lines[i]), "\r")
		if line == "" {
			break
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(line[:colon]), "Host") {
			return sanitizeHostToken(strings.TrimSpace(line[colon+1:]))
		}
	}
	return ""
}

func sanitizeHostToken(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 255 {
		return ""
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= 0x20 || c >= 0x7f || c == '/' || c == '\\' {
			return ""
		}
	}
	return s
}

// Ensure prefixConn satisfies io.Reader at compile time.
var _ io.Reader = (*prefixConn)(nil)
