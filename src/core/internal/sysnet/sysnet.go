// Package sysnet 提供跨平台的本机网络信息查询能力。
// 目前用于枚举本机可用的 IPv4 地址（供用户选择代理监听网卡）。
package sysnet

import (
	"net"
	"sort"
)

// LocalIP 描述一个本机网络接口地址。
type LocalIP struct {
	IP         string `json:"ip"`
	Interface  string `json:"iface"`
	IsLoopback bool   `json:"isLoopback"`
	IsPrivate  bool   `json:"isPrivate"`
}

// ListLocalIPs 返回本机所有可用的 IPv4 地址。
// 回环地址（127.0.0.1）排在最后，因为抓本机流量时通常优先用局域网 IP。
func ListLocalIPs() []LocalIP {
	var out []LocalIP
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil {
				continue
			}
			item := LocalIP{
				IP:         ip4.String(),
				Interface:  ifc.Name,
				IsLoopback: ip4.IsLoopback(),
				IsPrivate:  ip4.IsPrivate(),
			}
			out = append(out, item)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		// 局域网地址优先，回环最后
		if out[i].IsLoopback != out[j].IsLoopback {
			return !out[i].IsLoopback
		}
		return out[i].IP < out[j].IP
	})
	if len(out) == 0 {
		out = append(out, LocalIP{IP: "127.0.0.1", Interface: "loopback", IsLoopback: true})
	}
	return out
}
