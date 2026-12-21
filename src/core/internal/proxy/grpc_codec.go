package proxy

// Phase 3 A4：gRPC & gRPC-Web 长度前缀帧解析、grpc-encoding 解压与无 Schema wire-format 降级树。
//
// 支持格式：
// - application/grpc / application/grpc+proto / application/grpc+json
// - application/grpc-web / application/grpc-web+proto
// - application/grpc-web-text / application/grpc-web-text+proto（支持多个连续 base64 块拼接）
// - 5 字节帧头：[flag:1B][length:4B big-endian]
//   - flag & 0x80 != 0 → gRPC-Web Trailer 帧（解析为 [][2]string）
//   - flag & 0x01 != 0 → 按 grpc-encoding（gzip/deflate/zstd/identity）解压

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"unicode/utf8"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	MaxGRPCFrames            = 512
	MaxGRPCFrameDecodedBytes = 16 * 1024 * 1024
	MaxGRPCDecodedTotalBytes = 32 * 1024 * 1024
	MaxWireNodes             = 10000
	MaxWireHexPreviewBytes   = 4096
	jsMaxSafeUint64          = uint64(1)<<53 - 1
)

// IsGRPCContentType 判断 Content-Type 是否为 gRPC 或 gRPC-Web。
func IsGRPCContentType(ct string) bool {
	c := strings.ToLower(strings.TrimSpace(ct))
	if idx := strings.IndexByte(c, ';'); idx >= 0 {
		c = strings.TrimSpace(c[:idx])
	}
	return c == "application/grpc" ||
		strings.HasPrefix(c, "application/grpc+") ||
		c == "application/grpc-web" ||
		strings.HasPrefix(c, "application/grpc-web+") ||
		c == "application/grpc-web-text" ||
		strings.HasPrefix(c, "application/grpc-web-text+")
}

// IsGRPCWebText 判断是否为 Base64 编码的 gRPC-Web Text 格式。
func IsGRPCWebText(ct string) bool {
	c := strings.ToLower(strings.TrimSpace(ct))
	if idx := strings.IndexByte(c, ';'); idx >= 0 {
		c = strings.TrimSpace(c[:idx])
	}
	return c == "application/grpc-web-text" || strings.HasPrefix(c, "application/grpc-web-text+")
}

// GRPCFrame 表示一条已解帧（并按需解压）的 gRPC 消息帧。
type GRPCFrame struct {
	Index         int    `json:"index"`
	Compressed    bool   `json:"compressed"`
	Encoding      string `json:"encoding,omitempty"`
	RawSize       int    `json:"rawSize"`
	DecodedSize   int    `json:"decodedSize"`
	Payload       []byte `json:"-"`
	MessageType   string `json:"messageType,omitempty"`
	SchemaMatched bool   `json:"schemaMatched,omitempty"`
	JSON          any    `json:"json,omitempty"`
	Wire          any    `json:"wire,omitempty"`
	Error         string `json:"error,omitempty"`
}

// GRPCDecoded 是 gRPC / gRPC-Web / 裸 Protobuf 的统一解码结果。
type GRPCDecoded struct {
	IsGRPC        bool        `json:"isGrpc"`
	IsGRPCWeb     bool        `json:"isGrpcWeb,omitempty"`
	IsGRPCWebText bool        `json:"isGrpcWebText,omitempty"`
	GRPCEncoding  string      `json:"grpcEncoding,omitempty"`
	Frames        []GRPCFrame `json:"frames"`
	Trailers      [][2]string `json:"trailers,omitempty"`
	MatchedBy     string      `json:"matchedBy,omitempty"` // "explicit" | "rule" | "service" | "wire"
	Warning       string      `json:"warning,omitempty"`
}

// decodeGRPCWebTextBase64 解码 gRPC-Web-Text 负载。
// 按规范，服务端可能将多个独立 base64 编码的帧直接拼接在一起（中间出现 '=' 填充符），
// 因此不能只调一次 DecodeString，必须按 '=' 块切分逐段解码后拼回字节流。
func decodeGRPCWebTextBase64(raw []byte) ([]byte, error) {
	cleaned := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, string(raw))
	if cleaned == "" {
		return nil, nil
	}
	if b, err := base64.StdEncoding.DecodeString(cleaned); err == nil {
		return b, nil
	}
	// 分段解码（处理多个 padded base64 段拼接）
	var out []byte
	rem := cleaned
	for len(rem) > 0 {
		idx := strings.IndexByte(rem, '=')
		if idx < 0 {
			b, err := base64.StdEncoding.DecodeString(rem)
			if err != nil {
				b, err = base64.RawStdEncoding.DecodeString(rem)
				if err != nil {
					return nil, err
				}
			}
			out = append(out, b...)
			break
		}
		end := idx + 1
		for end < len(rem) && rem[end] == '=' {
			end++
		}
		seg := rem[:end]
		b, err := base64.StdEncoding.DecodeString(seg)
		if err != nil {
			return nil, err
		}
		out = append(out, b...)
		rem = rem[end:]
	}
	return out, nil
}

// parseGRPCWebTrailers 解析 gRPC-Web Trailer 帧正文（HTTP/1 风格 `key: value\r\n`）。
func parseGRPCWebTrailers(payload []byte) [][2]string {
	text := string(payload)
	lines := strings.Split(text, "\n")
	var out [][2]string
	for _, ln := range lines {
		ln = strings.TrimRight(ln, "\r")
		if strings.TrimSpace(ln) == "" {
			continue
		}
		if k, v, ok := strings.Cut(ln, ":"); ok {
			out = append(out, [2]string{strings.TrimSpace(k), strings.TrimSpace(v)})
		}
	}
	return out
}

// DecodeGRPCFrames 解析 gRPC / gRPC-Web 帧流，解压压缩帧，并提取 gRPC-Web Trailers。
func DecodeGRPCFrames(raw []byte, contentType, grpcEncoding string) (*GRPCDecoded, error) {
	return DecodeGRPCFramesWithOptions(raw, contentType, grpcEncoding, false)
}

// DecodeGRPCFramesWithOptions 解析 gRPC / gRPC-Web 帧流，skipWire=true 时跳过无 Schema 的预解 Wire 以避免双倍 CPU 开销。
func DecodeGRPCFramesWithOptions(raw []byte, contentType, grpcEncoding string, skipWire bool) (*GRPCDecoded, error) {
	cLower := strings.ToLower(contentType)
	res := &GRPCDecoded{
		IsGRPC:        true,
		IsGRPCWeb:     strings.Contains(cLower, "grpc-web"),
		IsGRPCWebText: IsGRPCWebText(contentType),
		GRPCEncoding:  strings.TrimSpace(grpcEncoding),
	}

	data := raw
	if res.IsGRPCWebText {
		dec, err := decodeGRPCWebTextBase64(raw)
		if err != nil {
			return nil, fmt.Errorf("grpc-web-text base64 解码失败: %w", err)
		}
		data = dec
	}

	if len(data) == 0 {
		return res, nil
	}

	isJSONCodec := strings.Contains(cLower, "+json")
	offset := 0
	idx := 0
	var decompressedTotal int64
	for offset < len(data) {
		if idx >= MaxGRPCFrames {
			res.Warning = fmt.Sprintf("frame count exceeded limit (%d); remaining frames skipped", MaxGRPCFrames)
			break
		}
		if offset+5 > len(data) {
			res.Warning = fmt.Sprintf("尾部剩余 %d 字节不足 5 字节 gRPC 帧头（可能被截断）", len(data)-offset)
			break
		}
		flag := data[offset]
		msgLen := int(binary.BigEndian.Uint32(data[offset+1 : offset+5]))
		offset += 5
		if msgLen < 0 || offset+msgLen > len(data) {
			res.Warning = fmt.Sprintf("第 %d 帧声明长度 %d 字节，但实际仅剩 %d 字节（响应可能被截断）",
				idx+1, msgLen, len(data)-offset)
			if offset < len(data) {
				payload := data[offset:]
				res.Frames = append(res.Frames, GRPCFrame{
					Index:   idx,
					RawSize: len(payload),
					Payload: payload,
					Error:   "帧不完整（已截断）",
				})
			}
			break
		}
		payload := data[offset : offset+msgLen]
		offset += msgLen

		// gRPC-Web Trailer 帧：MSB（0x80）置位
		if flag&0x80 != 0 {
			tp := payload
			if flag&0x01 != 0 && res.GRPCEncoding != "" && !strings.EqualFold(res.GRPCEncoding, "identity") {
				remain := int64(MaxGRPCDecodedTotalBytes) - decompressedTotal
				if remain <= 0 {
					res.Warning = fmt.Sprintf("cumulative decompression limit (%d bytes) exceeded; trailer skipped", MaxGRPCDecodedTotalBytes)
					continue
				}
				capBytes := int64(MaxGRPCFrameDecodedBytes)
				if remain < capBytes {
					capBytes = remain
				}
				dec, err := DecodeBodyBytes(payload, res.GRPCEncoding, capBytes)
				if err != nil {
					res.Warning = fmt.Sprintf("gRPC-Web trailer(%s) decompress failed: %v", res.GRPCEncoding, err)
					continue
				}
				decompressedTotal += int64(len(dec))
				tp = dec
			}
			res.Trailers = append(res.Trailers, parseGRPCWebTrailers(tp)...)
			continue
		}

		frame := GRPCFrame{
			Index:      idx,
			Compressed: flag&0x01 != 0,
			RawSize:    len(payload),
		}
		idx++

		decodedPayload := payload
		if frame.Compressed {
			enc := res.GRPCEncoding
			if enc == "" {
				enc = "gzip"
			}
			frame.Encoding = enc
			remain := int64(MaxGRPCDecodedTotalBytes) - decompressedTotal
			if remain <= 0 {
				frame.Error = fmt.Sprintf("cumulative decompression limit (%d bytes) exceeded", MaxGRPCDecodedTotalBytes)
				res.Warning = frame.Error
				res.Frames = append(res.Frames, frame)
				break
			}
			capBytes := int64(MaxGRPCFrameDecodedBytes)
			if remain < capBytes {
				capBytes = remain
			}
			dec, derr := DecodeBodyBytes(payload, enc, capBytes)
			if derr != nil {
				frame.Error = fmt.Sprintf("grpc-encoding(%s) 解压失败: %v", enc, derr)
				if errors.Is(derr, ErrBodyTooLarge) && remain < int64(MaxGRPCFrameDecodedBytes) {
					res.Warning = fmt.Sprintf("cumulative decompression limit (%d bytes) exceeded", MaxGRPCDecodedTotalBytes)
					res.Frames = append(res.Frames, frame)
					break
				}
			} else {
				decompressedTotal += int64(len(dec))
				decodedPayload = dec
			}
		}
		frame.DecodedSize = len(decodedPayload)
		frame.Payload = decodedPayload
		if frame.Error == "" {
			if isJSONCodec {
				var jv any
				if jerr := json.Unmarshal(decodedPayload, &jv); jerr == nil {
					frame.JSON = jv
				}
			}
			if frame.JSON == nil && !skipWire {
				if wv, werr := DecodeProtobufWire(decodedPayload, 0); werr == nil {
					frame.Wire = wv
				} else {
					frame.Error = fmt.Sprintf("wire format 解析失败: %v", werr)
				}
			}
		}
		res.Frames = append(res.Frames, frame)
	}
	return res, nil
}

type wireBudget struct {
	nodes     int
	truncated bool
}

func jsSafeUint64(v uint64) any {
	if v > jsMaxSafeUint64 {
		return fmt.Sprintf("%d", v)
	}
	return v
}

func wireBytesPreview(sub []byte) map[string]any {
	preview := sub
	trunc := false
	if len(preview) > MaxWireHexPreviewBytes {
		preview = preview[:MaxWireHexPreviewBytes]
		trunc = true
	}
	m := map[string]any{
		"$bytes": len(sub),
		"$hex":   hex.EncodeToString(preview),
	}
	if trunc {
		m["$truncated"] = true
	}
	return m
}

// DecodeProtobufWire 将裸 Protobuf 二进制字节解为无 Schema 的字段树（字段号 → 值）。
// 内置总节点预算与 Hex 预览上限防炸弹/卡顿；超过 JS 安全整数的 uint64 输出十进制字符串。
func DecodeProtobufWire(b []byte, depth int) (map[string]any, error) {
	budget := &wireBudget{}
	return decodeProtobufWireBudget(b, depth, budget)
}

func decodeProtobufWireBudget(b []byte, depth int, budget *wireBudget) (map[string]any, error) {
	out := make(map[string]any)
	rem := b
	for len(rem) > 0 {
		if budget.nodes >= MaxWireNodes {
			budget.truncated = true
			out["$truncated"] = fmt.Sprintf("wire fields exceeded limit (%d)", MaxWireNodes)
			return out, nil
		}
		num, typ, n := protowire.ConsumeTag(rem)
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		if num <= 0 {
			return nil, fmt.Errorf("invalid field number %d", num)
		}
		rem = rem[n:]
		budget.nodes++
		var val any
		switch typ {
		case protowire.VarintType:
			v, m := protowire.ConsumeVarint(rem)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			rem = rem[m:]
			val = jsSafeUint64(v)
		case protowire.Fixed32Type:
			v, m := protowire.ConsumeFixed32(rem)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			rem = rem[m:]
			val = v
		case protowire.Fixed64Type:
			v, m := protowire.ConsumeFixed64(rem)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			rem = rem[m:]
			val = jsSafeUint64(v)
		case protowire.BytesType:
			sub, m := protowire.ConsumeBytes(rem)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			rem = rem[m:]
			// 仅对非纯可打印文本（避免把 "hi" 等短 ASCII 误展开为嵌套消息）尝试子消息递归
			if depth < 5 && len(sub) > 0 && !isPrintableUTF8(sub) && budget.nodes < MaxWireNodes {
				if nested, err := decodeProtobufWireBudget(sub, depth+1, budget); err == nil && len(nested) > 0 {
					val = nested
				}
			}
			if val == nil {
				if isPrintableUTF8(sub) {
					val = string(sub)
				} else {
					val = wireBytesPreview(sub)
				}
			}
		case protowire.StartGroupType:
			sub, m := protowire.ConsumeGroup(num, rem)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			rem = rem[m:]
			if depth < 5 && budget.nodes < MaxWireNodes {
				if nested, err := decodeProtobufWireBudget(sub, depth+1, budget); err == nil {
					val = nested
				}
			}
			if val == nil {
				pv := wireBytesPreview(sub)
				delete(pv, "$bytes")
				pv["$groupBytes"] = len(sub)
				val = pv
			}
		default:
			return nil, fmt.Errorf("unsupported wire type %d", typ)
		}

		key := fmt.Sprintf("%d", num)
		if existing, ok := out[key]; !ok {
			out[key] = val
		} else if arr, isArr := existing.([]any); isArr {
			out[key] = append(arr, val)
		} else {
			out[key] = []any{existing, val}
		}
	}
	return out, nil
}

func isPrintableUTF8(b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	for _, r := range string(b) {
		if r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// GRPCStatusName 将标准 gRPC 数字状态码映射为规范枚举名。
func GRPCStatusName(code string) string {
	switch strings.TrimSpace(code) {
	case "0":
		return "OK"
	case "1":
		return "CANCELLED"
	case "2":
		return "UNKNOWN"
	case "3":
		return "INVALID_ARGUMENT"
	case "4":
		return "DEADLINE_EXCEEDED"
	case "5":
		return "NOT_FOUND"
	case "6":
		return "ALREADY_EXISTS"
	case "7":
		return "PERMISSION_DENIED"
	case "8":
		return "RESOURCE_EXHAUSTED"
	case "9":
		return "FAILED_PRECONDITION"
	case "10":
		return "ABORTED"
	case "11":
		return "OUT_OF_RANGE"
	case "12":
		return "UNIMPLEMENTED"
	case "13":
		return "INTERNAL"
	case "14":
		return "UNAVAILABLE"
	case "15":
		return "DATA_LOSS"
	case "16":
		return "UNAUTHENTICATED"
	default:
		return ""
	}
}

// ExtractGRPCStatus 从 Trailers（优先）或 Headers 提取 grpc-status 与 url-decoded grpc-message。
func ExtractGRPCStatus(trailers, headers [][2]string) (status, message string) {
	find := func(list [][2]string, want string) string {
		for _, kv := range list {
			if strings.EqualFold(strings.TrimSpace(kv[0]), want) {
				return strings.TrimSpace(kv[1])
			}
		}
		return ""
	}
	status = find(trailers, "grpc-status")
	if status == "" {
		status = find(headers, "grpc-status")
	}
	msg := find(trailers, "grpc-message")
	if msg == "" {
		msg = find(headers, "grpc-message")
	}
	if msg != "" {
		if unesc, err := url.PathUnescape(msg); err == nil {
			msg = unesc
		} else {
			msg = unescapePercentLenient(msg)
		}
	}
	return status, msg
}

func unescapePercentLenient(s string) string {
	var out bytes.Buffer
	out.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if b, err := hex.DecodeString(s[i+1 : i+3]); err == nil && len(b) == 1 {
				out.WriteByte(b[0])
				i += 2
				continue
			}
		}
		out.WriteByte(s[i])
	}
	return out.String()
}

// EncodeGRPCFrame 将单条裸 Protobuf 负载按指定格式与压缩方式封包。
// format: "raw" | "grpc" | "grpc-web" | "grpc-web-text"。
// grpcEncoding: "" | "identity" | "gzip"。
func EncodeGRPCFrame(payload []byte, format, grpcEncoding string) ([]byte, error) {
	return EncodeGRPCFrames([][]byte{payload}, format, grpcEncoding)
}

// EncodeGRPCFrames 将一条或多条裸 Protobuf 负载封包为 gRPC / gRPC-Web / gRPC-Web-Text 或裸字节。
func EncodeGRPCFrames(payloads [][]byte, format, grpcEncoding string) ([]byte, error) {
	fmtLower := strings.ToLower(strings.TrimSpace(format))
	if fmtLower == "" {
		fmtLower = "grpc"
	}
	encLower := strings.ToLower(strings.TrimSpace(grpcEncoding))
	useGzip := encLower == "gzip"
	if encLower != "" && encLower != "identity" && !useGzip {
		return nil, fmt.Errorf("unsupported grpc-encoding: %s", grpcEncoding)
	}

	compress := func(b []byte) ([]byte, error) {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		if _, err := zw.Write(b); err != nil {
			_ = zw.Close()
			return nil, err
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	if fmtLower == "raw" {
		var out bytes.Buffer
		for _, p := range payloads {
			if useGzip {
				cp, err := compress(p)
				if err != nil {
					return nil, err
				}
				out.Write(cp)
			} else {
				out.Write(p)
			}
		}
		return out.Bytes(), nil
	}

	if fmtLower != "grpc" && fmtLower != "grpc-web" && fmtLower != "grpc-web-text" {
		return nil, fmt.Errorf("unsupported format: %s", format)
	}

	var framed bytes.Buffer
	for _, p := range payloads {
		data := p
		var flag byte
		if useGzip {
			cp, err := compress(p)
			if err != nil {
				return nil, err
			}
			data = cp
			flag = 1
		}
		if uint64(len(data)) > math.MaxUint32 {
			return nil, fmt.Errorf("gRPC frame size %d exceeds uint32 max", len(data))
		}
		var hdr [5]byte
		hdr[0] = flag
		binary.BigEndian.PutUint32(hdr[1:5], uint32(len(data)))
		framed.Write(hdr[:])
		framed.Write(data)
	}

	if fmtLower == "grpc-web-text" {
		return []byte(base64.StdEncoding.EncodeToString(framed.Bytes())), nil
	}
	return framed.Bytes(), nil
}
