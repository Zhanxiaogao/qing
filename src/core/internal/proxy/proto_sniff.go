package proxy

// Phase 4 F3：常见二进制与底层协议首包嗅探 + 轻量结构化解码。
//
// 覆盖协议：
// - CBOR（application/cbor，RFC 8949，基于 fxamacker/cbor/v2）
// - MQTT 3.1.1 / 5.0（CONNECT / CONNACK / PUBLISH / SUBSCRIBE / PINGREQ / DISCONNECT）
// - Redis RESP2 / RESP3（命令数组与响应解析）
// - DNS over TCP（port 53 + 2B 长度前缀）
// - MySQL 握手初包（提取服务端版本号）
// - SSH（SSH-2.0-... 版本交换行）
// - SMTP / FTP（220 欢迎语 + 命令关键字）

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"github.com/fxamacker/cbor/v2"
)

// IsCBORContentType 判断 Content-Type 是否为 CBOR。
func IsCBORContentType(ct string) bool {
	c := strings.ToLower(strings.TrimSpace(ct))
	if idx := strings.IndexByte(c, ';'); idx >= 0 {
		c = strings.TrimSpace(c[:idx])
	}
	return c == "application/cbor" || c == "application/cbor-seq" || strings.HasSuffix(c, "+cbor")
}

// DecodeCBOR 将 CBOR 二进制字节解码为可安全 JSON 序列化的 Go 对象树。
func DecodeCBOR(raw []byte) (any, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty CBOR payload")
	}
	var v any
	if err := cbor.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return normalizeJSONValue(v), nil
}

// normalizeJSONValue 递归将 CBOR 解出的 map[any]any 转换为 map[string]any，保证 encoding/json 永不失败。
func normalizeJSONValue(v any) any {
	switch x := v.(type) {
	case map[any]any:
		m := make(map[string]any, len(x))
		for k, val := range x {
			m[fmt.Sprintf("%v", k)] = normalizeJSONValue(val)
		}
		return m
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, val := range x {
			m[k] = normalizeJSONValue(val)
		}
		return m
	case []any:
		arr := make([]any, len(x))
		for i, item := range x {
			arr[i] = normalizeJSONValue(item)
		}
		return arr
	case []byte:
		if isPrintableUTF8(x) {
			return string(x)
		}
		return map[string]any{"$bytes": len(x), "$hex": fmt.Sprintf("%x", x)}
	default:
		return x
	}
}

// SniffRawProtocol 根据端口与首包字节嗅探常见原始 TCP 应用层协议。
func SniffRawProtocol(port int, up, down []byte) (proto, summary string) {
	// 1) DNS over TCP（端口 53 且满足 2B 长度前缀 + 合法 DNS 报文）
	if port == 53 && (len(up) >= 14 || len(down) >= 14) {
		if len(up) >= 14 {
			if pkt, err := DecodeDNSWire(up, true); err == nil && len(pkt.Questions) > 0 {
				return "DNS", fmt.Sprintf("DNS-TCP %s %s", pkt.Questions[0].Type, pkt.Questions[0].Name)
			}
		}
	}

	// 2) SSH 版本交换行
	if bytes.HasPrefix(down, []byte("SSH-")) {
		return "SSH", firstLineSummary(down)
	}
	if bytes.HasPrefix(up, []byte("SSH-")) {
		return "SSH", firstLineSummary(up)
	}

	// 3) MQTT CONNECT 帧（固定头 0x10 + 剩余长度 + "MQTT" 或 "MQIsdp"）
	if s, ok := parseMQTTConnect(up); ok {
		return "MQTT", s
	}

	// 4) MySQL 服务端握手初包（[3B len][seq=0x00][protoVer=0x0a][version\0]）
	if ver, ok := parseMySQLHandshake(down); ok {
		return "MySQL", "MySQL Server " + ver
	}

	// 5) Redis RESP 命令 / 应答
	if cmd, ok := parseRESPCommand(up); ok {
		return "Redis", cmd
	}
	if port == 6379 && len(down) > 0 && (down[0] == '+' || down[0] == '-' || down[0] == ':' || down[0] == '$' || down[0] == '*') {
		return "Redis", firstLineSummary(down)
	}

	// 6) SMTP / FTP（220 欢迎横幅或典型命令）
	if bytes.HasPrefix(down, []byte("220")) {
		line := firstLineSummary(down)
		low := strings.ToLower(line)
		if port == 21 || strings.Contains(low, "ftp") {
			return "FTP", line
		}
		if port == 25 || port == 587 || port == 465 || strings.Contains(low, "smtp") || strings.Contains(low, "esmtp") {
			return "SMTP", line
		}
		if upLine := strings.ToUpper(firstLineSummary(up)); strings.HasPrefix(upLine, "EHLO ") || strings.HasPrefix(upLine, "HELO ") {
			return "SMTP", line
		}
		if upLine := strings.ToUpper(firstLineSummary(up)); strings.HasPrefix(upLine, "USER ") || strings.HasPrefix(upLine, "AUTH ") {
			return "FTP", line
		}
	}
	if upLine := strings.ToUpper(firstLineSummary(up)); strings.HasPrefix(upLine, "EHLO ") || strings.HasPrefix(upLine, "HELO ") {
		return "SMTP", firstLineSummary(up)
	}

	return "", ""
}

// summarizeChunkByProto 按已识别的协议为单个 TCP 块生成可读单行摘要。
func summarizeChunkByProto(proto, dir string, data []byte) string {
	switch proto {
	case "MQTT":
		if s, ok := summarizeMQTTPacket(data); ok {
			return s
		}
	case "Redis":
		if s, ok := parseRESPCommand(data); ok {
			return s
		}
		if len(data) > 0 && (data[0] == '+' || data[0] == '-' || data[0] == ':') {
			return firstLineSummary(data)
		}
	case "SSH", "SMTP", "FTP":
		return firstLineSummary(data)
	case "MySQL":
		if dir == "down" {
			if v, ok := parseMySQLHandshake(data); ok {
				return "Handshake v" + v
			}
		} else if len(data) >= 5 && data[4] == 0x03 {
			// COM_QUERY (0x03)
			q := strings.TrimSpace(string(data[5:]))
			if len(q) > 120 {
				q = q[:120] + "…"
			}
			return "COM_QUERY: " + q
		}
	case "DNS":
		if pkt, err := DecodeDNSWire(data, true); err == nil && len(pkt.Questions) > 0 {
			return fmt.Sprintf("%s %s (%s)", pkt.Questions[0].Type, pkt.Questions[0].Name, pkt.RCode)
		}
	}
	return ""
}

func firstLineSummary(b []byte) string {
	s := string(b)
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

// ---- MQTT 3.1.1 / 5.0 轻量解码 ----

func decodeMQTTVarInt(b []byte) (val int, n int, ok bool) {
	mult := 1
	for i := 0; i < len(b) && i < 4; i++ {
		val += int(b[i]&0x7F) * mult
		if b[i]&0x80 == 0 {
			return val, i + 1, true
		}
		mult *= 128
	}
	return 0, 0, false
}

func parseMQTTConnect(b []byte) (string, bool) {
	if len(b) < 10 || b[0] != 0x10 {
		return "", false
	}
	remLen, n, ok := decodeMQTTVarInt(b[1:])
	if !ok || remLen < 6 || 1+n+6 > len(b) {
		return "", false
	}
	body := b[1+n:]
	protoLen := int(binary.BigEndian.Uint16(body[0:2]))
	if 2+protoLen+4 > len(body) {
		return "", false
	}
	protoName := string(body[2 : 2+protoLen])
	if protoName != "MQTT" && protoName != "MQIsdp" {
		return "", false
	}
	level := body[2+protoLen]
	ver := "3.1.1"
	if level == 5 {
		ver = "5.0"
	} else if level == 3 {
		ver = "3.1"
	}
	// 尝试读取 ClientID（v3.1.1 紧跟在 4 字节头之后；v5.0 先过 Properties varint）
	off := 2 + protoLen + 4
	if level == 5 && off < len(body) {
		propLen, pn, pok := decodeMQTTVarInt(body[off:])
		if pok {
			off += pn + propLen
		}
	}
	clientID := ""
	if off+2 <= len(body) {
		clen := int(binary.BigEndian.Uint16(body[off : off+2]))
		if off+2+clen <= len(body) {
			clientID = string(body[off+2 : off+2+clen])
		}
	}
	if clientID != "" {
		return fmt.Sprintf("MQTT %s CONNECT clientId=%s", ver, clientID), true
	}
	return fmt.Sprintf("MQTT %s CONNECT", ver), true
}

func summarizeMQTTPacket(b []byte) (string, bool) {
	if len(b) < 2 {
		return "", false
	}
	pktType := b[0] >> 4
	flags := b[0] & 0x0F
	_, n, ok := decodeMQTTVarInt(b[1:])
	if !ok {
		return "", false
	}
	body := b[1+n:]
	switch pktType {
	case 1:
		return parseMQTTConnect(b)
	case 2:
		if len(body) >= 2 {
			return fmt.Sprintf("CONNACK rc=%d", body[1]), true
		}
		return "CONNACK", true
	case 3: // PUBLISH
		qos := (flags >> 1) & 0x03
		if len(body) >= 2 {
			tlen := int(binary.BigEndian.Uint16(body[0:2]))
			if 2+tlen <= len(body) {
				topic := string(body[2 : 2+tlen])
				off := 2 + tlen
				if qos > 0 && off+2 <= len(body) {
					off += 2 // packet identifier
				}
				payload := ""
				if off < len(body) {
					p := body[off:]
					if isPrintableUTF8(p) {
						payload = string(p)
						if len(payload) > 80 {
							payload = payload[:80] + "…"
						}
					} else {
						payload = fmt.Sprintf("<%d bytes>", len(p))
					}
				}
				return fmt.Sprintf("PUBLISH qos=%d topic=%s %s", qos, topic, payload), true
			}
		}
		return fmt.Sprintf("PUBLISH qos=%d", qos), true
	case 4:
		return "PUBACK", true
	case 8:
		return "SUBSCRIBE", true
	case 9:
		return "SUBACK", true
	case 10:
		return "UNSUBSCRIBE", true
	case 12:
		return "PINGREQ", true
	case 13:
		return "PINGRESP", true
	case 14:
		return "DISCONNECT", true
	default:
		return "", false
	}
}

// ---- MySQL 握手初包解码 ----

func parseMySQLHandshake(b []byte) (string, bool) {
	if len(b) < 10 {
		return "", false
	}
	pktLen := int(b[0]) | int(b[1])<<8 | int(b[2])<<16
	seq := b[3]
	protoVer := b[4]
	if seq != 0 || protoVer != 0x0a || pktLen < 20 || pktLen > 4096 {
		return "", false
	}
	nul := bytes.IndexByte(b[5:], 0)
	if nul <= 0 || nul > 64 {
		return "", false
	}
	ver := string(b[5 : 5+nul])
	if !isPrintableUTF8([]byte(ver)) {
		return "", false
	}
	return ver, true
}

// ---- Redis RESP2/RESP3 命令解析 ----

func parseRESPCommand(b []byte) (string, bool) {
	if len(b) < 4 || b[0] != '*' {
		return "", false
	}
	nl := bytes.Index(b, []byte("\r\n"))
	if nl <= 1 || nl > 12 {
		return "", false
	}
	count, err := strconv.Atoi(string(b[1:nl]))
	if err != nil || count <= 0 || count > 256 {
		return "", false
	}
	pos := nl + 2
	args := make([]string, 0, count)
	for i := 0; i < count && pos < len(b); i++ {
		if b[pos] != '$' {
			return "", false
		}
		nl2 := bytes.Index(b[pos:], []byte("\r\n"))
		if nl2 < 2 {
			return "", false
		}
		slen, err := strconv.Atoi(string(b[pos+1 : pos+nl2]))
		if err != nil || slen < 0 || slen > 65536 {
			return "", false
		}
		pos += nl2 + 2
		if pos+slen+2 > len(b) {
			break
		}
		arg := string(b[pos : pos+slen])
		if len(arg) > 48 {
			arg = arg[:48] + "…"
		}
		args = append(args, arg)
		pos += slen + 2
	}
	if len(args) == 0 {
		return "", false
	}
	// 校验首参像 ASCII 命令名，防止随机二进制误命中
	for _, r := range args[0] {
		if r < 0x20 || r > 0x7e {
			return "", false
		}
	}
	return strings.Join(args, " "), true
}
