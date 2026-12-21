package uisrv

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
)

// lanDiscoveryPort 与移动端 tunbridge.DiscoveryPort 保持一致，用于同局域网自动发现桌面端 qing。
const lanDiscoveryPort = 19099

type lanDiscoverProbe struct {
	QingDiscover int `json:"qing_discover"`
}

type lanDiscoverReply struct {
	Qing       bool     `json:"qing"`
	Version    int      `json:"version"`
	Name       string   `json:"name"`
	ProxyPort  int      `json:"proxyPort"`
	ProxyType  string   `json:"proxyType"`
	UIPort     int      `json:"uiPort"`
	Capturing  bool     `json:"capturing"`
	CASha256   string   `json:"caSha256,omitempty"`
	CAHashFile string   `json:"caHashFile,omitempty"`
	IPs        []string `json:"ips,omitempty"`
}

var (
	lanDiscMu    sync.Mutex
	lanDiscConn  *net.UDPConn
	lanDiscOwner *Server
)

// StartLANDiscovery 启动局域网 UDP 发现应答器（幂等；端口被占时静默跳过，绝不阻塞主服务启动）。
func (a *Server) StartLANDiscovery() {
	if a.disableLANDiscovery {
		return
	}
	lanDiscMu.Lock()
	if lanDiscConn != nil && lanDiscOwner == a {
		lanDiscMu.Unlock()
		return
	}
	lanDiscMu.Unlock()
	_, _ = a.startLANDiscoveryAt(lanDiscoveryPort)
}

// StopLANDiscovery 释放本实例持有的局域网 UDP 发现监听。
func (a *Server) StopLANDiscovery() {
	lanDiscMu.Lock()
	if lanDiscOwner == a && lanDiscConn != nil {
		_ = lanDiscConn.Close()
		lanDiscConn = nil
		lanDiscOwner = nil
	}
	lanDiscMu.Unlock()
}

func (a *Server) startLANDiscoveryAt(port int) (*net.UDPConn, error) {
	return a.startLANDiscoveryOn(net.IPv4zero, port)
}

func (a *Server) startLANDiscoveryOn(ip net.IP, port int) (*net.UDPConn, error) {
	if ip == nil {
		ip = net.IPv4zero
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: port})
	if err != nil {
		return nil, err
	}
	if port == lanDiscoveryPort {
		lanDiscMu.Lock()
		if lanDiscConn != nil {
			_ = lanDiscConn.Close()
		}
		lanDiscConn = conn
		lanDiscOwner = a
		lanDiscMu.Unlock()
	}

	go func() {
		buf := make([]byte, 1024)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if from == nil || !isPrivateSource(from.String()) {
				continue
			}
			var probe lanDiscoverProbe
			if err := json.Unmarshal(buf[:n], &probe); err != nil || probe.QingDiscover <= 0 {
				continue
			}
			hostName, _ := os.Hostname()
			if strings.TrimSpace(hostName) == "" {
				hostName = "qing Desktop"
			}
			a.cfgMu.Lock()
			pPort := a.cfg.Port
			pType := a.cfg.ProxyType
			capturing := a.cfg.Capturing
			a.cfgMu.Unlock()
			if !capturing && a.srv != nil {
				if running, _ := a.srv.Status(); running {
					capturing = true
				}
			}
			if pPort <= 0 {
				pPort = 9000
			}
			if pType == "" {
				pType = "http"
			}
			caSha256 := ""
			caHashFile := ""
			if a.certMgr != nil {
				caSha256 = a.certMgr.CAInfo().SHA256
				if der := a.certMgr.CADERBytes(); len(der) > 0 {
					if h, err := subjectHashOld(der); err == nil {
						caHashFile = fmt.Sprintf("%08x.0", h)
					}
				}
			}
			// 仅下发非敏感服务发现与证书指纹元数据（绝不下发 pairToken），
			// 使移动端在桌面端切换 Wi-Fi 或 DHCP 换 IP 后可按指纹自动寻回并无感重连。
			rep, err := json.Marshal(lanDiscoverReply{
				Qing:       true,
				Version:    appInfoAPIVersion,
				Name:       hostName,
				ProxyPort:  pPort,
				ProxyType:  pType,
				UIPort:     a.uiPortNumber(),
				Capturing:  capturing,
				CASha256:   caSha256,
				CAHashFile: caHashFile,
				IPs:        currentLANIPv4Strings(),
			})
			if err == nil {
				_, _ = conn.WriteToUDP(rep, from)
			}
		}
	}()
	return conn, nil
}
