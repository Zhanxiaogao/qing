package proxy

// Phase 4 F1：DNS 完整结构化解码（UDP:53、TCP:53 2 字节长度前缀、DoH application/dns-message）。
// 复用 golang.org/x/net/dns/dnsmessage（零新增外部依赖）。

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
)

// DNSQuestion 表示一条 DNS 查询问题记录。
type DNSQuestion struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Class string `json:"class"`
}

// DNSRecord 表示一条 DNS 资源记录（Answer / Authority / Additional）。
type DNSRecord struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Class string `json:"class"`
	TTL   uint32 `json:"ttl"`
	Data  string `json:"data"`
}

// DNSPacket 是一份完整解码后的 DNS 报文。
type DNSPacket struct {
	ID                 uint16        `json:"id"`
	Response           bool          `json:"response"`
	OpCode             string        `json:"opCode"`
	RCode              string        `json:"rCode"`
	Authoritative      bool          `json:"authoritative,omitempty"`
	Truncated          bool          `json:"truncated,omitempty"`
	RecursionDesired   bool          `json:"recursionDesired,omitempty"`
	RecursionAvailable bool          `json:"recursionAvailable,omitempty"`
	Questions          []DNSQuestion `json:"questions"`
	Answers            []DNSRecord   `json:"answers,omitempty"`
	Authorities        []DNSRecord   `json:"authorities,omitempty"`
	Additionals        []DNSRecord   `json:"additionals,omitempty"`
}

// DNSDecoded 聚合一条会话的请求与响应 DNS 解码结果。
type DNSDecoded struct {
	Query    *DNSPacket `json:"query,omitempty"`
	Response *DNSPacket `json:"response,omitempty"`
	Summary  string     `json:"summary,omitempty"`
	Error    string     `json:"error,omitempty"`
}

// IsDNSContentType 判断是否为 DoH 二进制 DNS 内容类型。
func IsDNSContentType(ct string) bool {
	return strings.Contains(strings.ToLower(ct), "application/dns-message")
}

// ExtractDoHQueryParam 从 DoH GET 请求 URL 中提取 `?dns=<base64url>` 原始 DNS 字节。
func ExtractDoHQueryParam(rawURL string) ([]byte, bool) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, false
	}
	v := strings.TrimSpace(u.Query().Get("dns"))
	if v == "" {
		return nil, false
	}
	if b, err := base64.RawURLEncoding.DecodeString(v); err == nil && len(b) >= 12 {
		return b, true
	}
	if b, err := base64.URLEncoding.DecodeString(v); err == nil && len(b) >= 12 {
		return b, true
	}
	return nil, false
}

// DecodeDNSWire 解析单条 DNS 原始报文；tcpPrefixed=true 时自动剥离前 2 字节大端长度前缀。
func DecodeDNSWire(raw []byte, tcpPrefixed bool) (*DNSPacket, error) {
	data := raw
	if tcpPrefixed && len(data) >= 2 {
		n := int(binary.BigEndian.Uint16(data[:2]))
		if n > 0 && 2+n <= len(data) {
			data = data[2 : 2+n]
		}
	}
	if len(data) < 12 {
		return nil, fmt.Errorf("DNS 报文长度不足（%d 字节）", len(data))
	}

	var p dnsmessage.Parser
	hdr, err := p.Start(data)
	if err != nil {
		return nil, err
	}
	pkt := &DNSPacket{
		ID:                 hdr.ID,
		Response:           hdr.Response,
		OpCode:             dnsOpCodeName(hdr.OpCode),
		RCode:              dnsRCodeName(hdr.RCode),
		Authoritative:      hdr.Authoritative,
		Truncated:          hdr.Truncated,
		RecursionDesired:   hdr.RecursionDesired,
		RecursionAvailable: hdr.RecursionAvailable,
	}

	qs, err := p.AllQuestions()
	if err != nil {
		return nil, err
	}
	for _, q := range qs {
		pkt.Questions = append(pkt.Questions, DNSQuestion{
			Name:  strings.TrimSuffix(q.Name.String(), "."),
			Type:  dnsTypeName(q.Type),
			Class: dnsClassName(q.Class),
		})
	}

	if ans, err := p.AllAnswers(); err == nil {
		for _, r := range ans {
			pkt.Answers = append(pkt.Answers, formatDNSResource(r))
		}
	}
	if auths, err := p.AllAuthorities(); err == nil {
		for _, r := range auths {
			pkt.Authorities = append(pkt.Authorities, formatDNSResource(r))
		}
	}
	if adds, err := p.AllAdditionals(); err == nil {
		for _, r := range adds {
			pkt.Additionals = append(pkt.Additionals, formatDNSResource(r))
		}
	}
	return pkt, nil
}

// DecodeFlowDNS 分别解码一条 DNS 会话（UDP/TCP/DoH）的查询和应答报文。
func DecodeFlowDNS(reqRaw, respRaw []byte, isTCP bool) *DNSDecoded {
	out := &DNSDecoded{}
	var errs []string
	if len(reqRaw) > 0 {
		if q, err := DecodeDNSWire(reqRaw, isTCP); err == nil {
			out.Query = q
		} else {
			errs = append(errs, "Query: "+err.Error())
		}
	}
	if len(respRaw) > 0 {
		if r, err := DecodeDNSWire(respRaw, isTCP); err == nil {
			out.Response = r
		} else {
			errs = append(errs, "Response: "+err.Error())
		}
	}
	if out.Query == nil && out.Response == nil && len(errs) > 0 {
		out.Error = strings.Join(errs, "; ")
		return out
	}
	// 构造一行摘要（例如 "A example.com -> 93.184.216.34 (NOERROR)"）
	var qName, qType string
	if out.Query != nil && len(out.Query.Questions) > 0 {
		qName = out.Query.Questions[0].Name
		qType = out.Query.Questions[0].Type
	} else if out.Response != nil && len(out.Response.Questions) > 0 {
		qName = out.Response.Questions[0].Name
		qType = out.Response.Questions[0].Type
	}
	var ansStrs []string
	if out.Response != nil {
		for i, a := range out.Response.Answers {
			if i >= 3 {
				ansStrs = append(ansStrs, fmt.Sprintf("+%d", len(out.Response.Answers)-3))
				break
			}
			ansStrs = append(ansStrs, a.Data)
		}
	}
	if qName != "" {
		if len(ansStrs) > 0 {
			out.Summary = fmt.Sprintf("%s %s -> %s", qType, qName, strings.Join(ansStrs, ", "))
		} else if out.Response != nil {
			out.Summary = fmt.Sprintf("%s %s (%s)", qType, qName, out.Response.RCode)
		} else {
			out.Summary = fmt.Sprintf("%s %s", qType, qName)
		}
	}
	return out
}

func formatDNSResource(r dnsmessage.Resource) DNSRecord {
	rec := DNSRecord{
		Name:  strings.TrimSuffix(r.Header.Name.String(), "."),
		Type:  dnsTypeName(r.Header.Type),
		Class: dnsClassName(r.Header.Class),
		TTL:   r.Header.TTL,
	}
	switch body := r.Body.(type) {
	case *dnsmessage.AResource:
		rec.Data = net.IP(body.A[:]).String()
	case *dnsmessage.AAAAResource:
		rec.Data = net.IP(body.AAAA[:]).String()
	case *dnsmessage.CNAMEResource:
		rec.Data = strings.TrimSuffix(body.CNAME.String(), ".")
	case *dnsmessage.NSResource:
		rec.Data = strings.TrimSuffix(body.NS.String(), ".")
	case *dnsmessage.PTRResource:
		rec.Data = strings.TrimSuffix(body.PTR.String(), ".")
	case *dnsmessage.TXTResource:
		rec.Data = strings.Join(body.TXT, " ")
	case *dnsmessage.MXResource:
		rec.Data = fmt.Sprintf("%d %s", body.Pref, strings.TrimSuffix(body.MX.String(), "."))
	case *dnsmessage.SRVResource:
		rec.Data = fmt.Sprintf("%d %d %d %s", body.Priority, body.Weight, body.Port, strings.TrimSuffix(body.Target.String(), "."))
	case *dnsmessage.SOAResource:
		rec.Data = fmt.Sprintf("%s %s serial=%d refresh=%d retry=%d expire=%d minTTL=%d",
			strings.TrimSuffix(body.NS.String(), "."),
			strings.TrimSuffix(body.MBox.String(), "."),
			body.Serial, body.Refresh, body.Retry, body.Expire, body.MinTTL)
	case *dnsmessage.OPTResource:
		rec.Data = fmt.Sprintf("EDNS0 (%d options)", len(body.Options))
	case *dnsmessage.UnknownResource:
		rec.Data = "0x" + hex.EncodeToString(body.Data)
	default:
		rec.Data = fmt.Sprintf("%v", body)
	}
	return rec
}

func dnsOpCodeName(op dnsmessage.OpCode) string {
	switch op {
	case 0:
		return "QUERY"
	case 1:
		return "IQUERY"
	case 2:
		return "STATUS"
	case 4:
		return "NOTIFY"
	case 5:
		return "UPDATE"
	default:
		return fmt.Sprintf("OPCODE(%d)", op)
	}
}

func dnsRCodeName(rc dnsmessage.RCode) string {
	switch rc {
	case dnsmessage.RCodeSuccess:
		return "NOERROR"
	case dnsmessage.RCodeFormatError:
		return "FORMERR"
	case dnsmessage.RCodeServerFailure:
		return "SERVFAIL"
	case dnsmessage.RCodeNameError:
		return "NXDOMAIN"
	case dnsmessage.RCodeNotImplemented:
		return "NOTIMP"
	case dnsmessage.RCodeRefused:
		return "REFUSED"
	default:
		return fmt.Sprintf("RCODE(%d)", rc)
	}
}

func dnsTypeName(t dnsmessage.Type) string {
	s := t.String()
	return strings.TrimPrefix(s, "Type")
}

func dnsClassName(c dnsmessage.Class) string {
	s := c.String()
	return strings.TrimPrefix(s, "Class")
}
