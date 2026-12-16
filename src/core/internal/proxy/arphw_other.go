//go:build !windows && !darwin

package proxy

// 非 Windows 平台没有 ARP 表读取通道：一律按 IP 绑定（行为与只用 IP 一致）。

func lookupMAC(ip string) string { return "" }
