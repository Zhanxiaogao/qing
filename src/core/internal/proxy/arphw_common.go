package proxy

// MAC 地址归一化与厂商识别是纯逻辑，Windows / macOS 共用。
// 从 arphw_windows.go 搬出（darwin 的 arp -an 解析需要同一套判据）。

import "strings"

func looksLikeIPv4(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 3 {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}

func normalizeMAC(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "-", ":")
	parts := strings.Split(s, ":")
	if len(parts) != 6 {
		return ""
	}
	for _, p := range parts {
		if len(p) != 2 {
			return ""
		}
		for _, c := range p {
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return ""
			}
		}
	}
	if s == "00:00:00:00:00:00" {
		return ""
	}
	return s
}

// deviceVendorOf 按 MAC 前缀做**尽力**厂商识别（未知就返回空，不猜）。
func deviceVendorOf(mac string) string {
	if len(mac) < 8 {
		return ""
	}
	switch mac[:8] {
	case "3c:22:fb", "a4:83:e7", "f0:18:98", "dc:a9:04", "b8:27:eb":
		return "Apple"
	case "64:cc:2e", "78:11:dc", "28:6c:07", "50:64:2b", "0c:1d:af":
		return "Xiaomi"
	case "8c:77:12", "34:23:ba", "38:aa:3c", "f4:9f:54":
		return "Samsung"
	case "00:e0:fc", "48:db:50", "70:72:3c", "a0:8c:fd":
		return "Huawei"
	case "64:a2:f9", "94:65:2d", "c0:9a:d0", "8c:85:80":
		return "OnePlus"
	case "50:8f:4c", "b0:e2:35", "78:02:f8":
		return "OPPO"
	case "3c:6a:9d", "f4:ee:14", "8c:0f:6f":
		return "vivo"
	case "f4:f5:d8", "54:60:09", "30:fd:38":
		return "Google"
	}
	return ""
}
