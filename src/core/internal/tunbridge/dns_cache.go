package tunbridge

import (
	"encoding/binary"
	"net"
	"strings"
	"sync"
	"time"
)

type dnsEntry struct {
	domain string
	exp    time.Time
}

// DNSCache 维护被动嗅探到的「IP -> 域名」映射，用于非 SNI/HTTP 连接的域名补全。
type DNSCache struct {
	mu      sync.RWMutex
	entries map[string]dnsEntry
	ttl     time.Duration
	maxSize int
}

func NewDNSCache() *DNSCache {
	return &DNSCache{
		entries: make(map[string]dnsEntry, 256),
		ttl:     10 * time.Minute,
		maxSize: 4096,
	}
}

func (c *DNSCache) Put(ip, domain string) {
	domain = strings.TrimSuffix(strings.TrimSpace(domain), ".")
	if ip == "" || domain == "" {
		return
	}
	now := time.Now()
	c.mu.Lock()
	if len(c.entries) >= c.maxSize {
		for k, v := range c.entries {
			if now.After(v.exp) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= c.maxSize {
			// 仍然满时清半数，避免 map 无限增长
			n := 0
			for k := range c.entries {
				delete(c.entries, k)
				n++
				if n >= c.maxSize/2 {
					break
				}
			}
		}
	}
	c.entries[ip] = dnsEntry{domain: domain, exp: now.Add(c.ttl)}
	c.mu.Unlock()
}

func (c *DNSCache) Lookup(ip string) string {
	if c == nil || ip == "" {
		return ""
	}
	c.mu.RLock()
	e, ok := c.entries[ip]
	c.mu.RUnlock()
	if !ok || time.Now().After(e.exp) {
		return ""
	}
	return e.domain
}

// ObserveDNSResponse 解析标准 DNS UDP 响应包（RFC 1035），把 A/AAAA 记录写入缓存。
func (c *DNSCache) ObserveDNSResponse(pkt []byte) {
	if c == nil || len(pkt) < 12 {
		return
	}
	// QR bit must be 1 (response)
	if pkt[2]&0x80 == 0 {
		return
	}
	qdCount := int(binary.BigEndian.Uint16(pkt[4:6]))
	anCount := int(binary.BigEndian.Uint16(pkt[6:8]))
	if anCount == 0 {
		return
	}
	off := 12
	var queryDomain string
	for i := 0; i < qdCount; i++ {
		name, next, ok := readDNSName(pkt, off, 0)
		if !ok || next+4 > len(pkt) {
			return
		}
		if i == 0 {
			queryDomain = name
		}
		off = next + 4 // QTYPE + QCLASS
	}
	for i := 0; i < anCount; i++ {
		name, next, ok := readDNSName(pkt, off, 0)
		if !ok || next+10 > len(pkt) {
			return
		}
		rrType := binary.BigEndian.Uint16(pkt[next : next+2])
		rdLen := int(binary.BigEndian.Uint16(pkt[next+8 : next+10]))
		rdataStart := next + 10
		rdataEnd := rdataStart + rdLen
		if rdataEnd > len(pkt) {
			return
		}
		domain := queryDomain
		if domain == "" {
			domain = name
		}
		switch rrType {
		case 1: // A
			if rdLen == 4 {
				ip := net.IP(pkt[rdataStart:rdataEnd]).String()
				c.Put(ip, domain)
			}
		case 28: // AAAA
			if rdLen == 16 {
				ip := net.IP(pkt[rdataStart:rdataEnd]).String()
				c.Put(ip, domain)
			}
		}
		off = rdataEnd
	}
}

func readDNSName(pkt []byte, off int, depth int) (string, int, bool) {
	if depth > 8 {
		return "", 0, false
	}
	var labels []string
	jumped := false
	endOff := off
	for off < len(pkt) {
		l := int(pkt[off])
		if l == 0 {
			if !jumped {
				endOff = off + 1
			}
			return strings.Join(labels, "."), endOff, true
		}
		if l&0xc0 == 0xc0 {
			if off+1 >= len(pkt) {
				return "", 0, false
			}
			ptr := int(binary.BigEndian.Uint16(pkt[off:off+2]) & 0x3fff)
			if !jumped {
				endOff = off + 2
				jumped = true
			}
			rest, _, ok := readDNSName(pkt, ptr, depth+1)
			if !ok {
				return "", 0, false
			}
			if rest != "" {
				labels = append(labels, rest)
			}
			return strings.Join(labels, "."), endOff, true
		}
		off++
		if off+l > len(pkt) {
			return "", 0, false
		}
		labels = append(labels, string(pkt[off:off+l]))
		off += l
	}
	return "", 0, false
}
