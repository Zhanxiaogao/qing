package proxy

// 「设备 + 域名」维度的临时绕行包装层。
//
// 为什么单开一个文件：proxy.go / devices.go 正被并行改造，本模块需要新增的
// 包装方法与设备解析辅助全部收敛在这里，避免与那些改动互相覆盖。

import (
	"net"
	"strings"
)

// clientIPOfAddr 从 "ip:port"（IPv6 形如 "[::1]:9000"）里取出纯 IP 字符串；
// 解析不到时原样返回，保证「解析失败」也不会把不同设备并成同一个键。
func clientIPOfAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ""
	}
	if ip := ipOfAddr(addr); ip != nil {
		return ip.String()
	}
	return strings.Trim(addr, "[]")
}

// remoteAddrString 取连接的远端地址串（nil 安全）。
func remoteAddrString(c net.Conn) string {
	if c == nil {
		return ""
	}
	if ra := c.RemoteAddr(); ra != nil {
		return ra.String()
	}
	return ""
}

// clientIPFromDeviceID 从兜底设备键 ip:<ip> 里还原客户端 IP（mac: 键没有 IP 信息）。
func clientIPFromDeviceID(devID string) string {
	if strings.HasPrefix(devID, "ip:") {
		return strings.TrimSpace(strings.TrimPrefix(devID, "ip:"))
	}
	return ""
}

// autoBypassDeviceID 把客户端 IP 解析成设备 id；解析不到时兜底 ip:<ip>，
// 确保条目按设备隔离，绝不因解析失败而退化成跨设备共享。
// 连接没有真实 IP（管道 / unix socket / 测试桩）时返回空串 —— 那是「不限设备」的历史语义，
// 拿一个假 id 反而会把无关连接并成同一台设备。
func (s *Server) autoBypassDeviceID(clientIP string) string {
	clientIP = strings.TrimSpace(clientIP)
	if i := strings.IndexByte(clientIP, '%'); i > 0 {
		clientIP = clientIP[:i]
	}
	if clientIP == "" || net.ParseIP(clientIP) == nil {
		return ""
	}
	if s != nil {
		if id := s.DeviceIDOfIP(clientIP); id != "" {
			return id
		}
	}
	return "ip:" + clientIP
}

// AutoBypassDeviceIDForIP 供 API 层把 clientIp 查询参数解析成设备 id（只查不建）。
func (s *Server) AutoBypassDeviceIDForIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	if s != nil {
		if id := s.DeviceIDByIP(ip); id != "" {
			return id
		}
	}
	return "ip:" + ip
}

// AutoBypassSilentPinEnabled 报告「静默断连检测（疑似证书固定）」子开关是否显式开启（默认关）。
func (s *Server) AutoBypassSilentPinEnabled() bool {
	if s == nil {
		return false
	}
	if v, ok := s.sslCfg.Load().(*SSLProxyingConfig); ok && v != nil {
		return v.AutoBypassSilentPinEnabled()
	}
	return false
}

// AutoBypassPromoteParentEnabled 报告「同父域自动联动」开关是否显式开启（默认关）。
func (s *Server) AutoBypassPromoteParentEnabled() bool {
	if s == nil {
		return false
	}
	if v, ok := s.sslCfg.Load().(*SSLProxyingConfig); ok && v != nil {
		return v.AutoBypassPromoteParentEnabled()
	}
	return false
}

// IsAutoBypassedDevice 检查 (设备,域名) 是否命中临时绕行表（含 *.parent 通配符）；
// 命中时递增放行计数并返回副本，但**不续期**过期时间。
func (s *Server) IsAutoBypassedDevice(devID, host string) (AutoBypassEntry, bool) {
	if s == nil || s.autoBypass == nil {
		return AutoBypassEntry{}, false
	}
	return s.autoBypass.isAutoBypassedDevice(devID, host)
}

// MatchAutoBypassDevice 只读查询 (设备,域名) 是否命中临时绕行表，不递增放行计数。
func (s *Server) MatchAutoBypassDevice(devID, host string) (AutoBypassEntry, bool) {
	if s == nil || s.autoBypass == nil {
		return AutoBypassEntry{}, false
	}
	return s.autoBypass.matchDevice(devID, host)
}

// RecordTLSFailureDevice 记录一次 TLS 失败证据（按设备隔离）。
// immediate=true 表示明确的证书告警（第 1 次即入表）；false 表示疑似证书固定的静默断连（短窗累计 3 次才入表）。
func (s *Server) RecordTLSFailureDevice(devID, host string, err error, immediate bool) bool {
	return s.RecordTLSFailureForClient(devID, clientIPFromDeviceID(devID), host, err, immediate)
}

// RecordTLSFailureForClient 记录一次 TLS 失败证据并保留真实客户端 IP（设备已升级为 mac: 时仍可展示来源 IP）。
func (s *Server) RecordTLSFailureForClient(devID, clientIP, host string, err error, immediate bool) bool {
	if s == nil || s.autoBypass == nil || !s.AutoBypassEnabled() {
		return false
	}
	if !immediate && !s.AutoBypassSilentPinEnabled() {
		return false
	}
	if s.IsExplicitlyIncludedHost(host) {
		return false
	}
	if clientIP == "" {
		clientIP = clientIPFromDeviceID(devID)
	}
	added, changed := s.autoBypass.recordFailureDevice(devID, clientIP, host, err, immediate,
		s.AutoBypassPromoteParentEnabled())
	if changed {
		s.notifyAutoBypassChange()
	}
	return added
}

// RecordMITMSuccess 记录一次「该设备该域名真的被成功解密」的证据（本次运行全程免疫静默断连）。
func (s *Server) RecordMITMSuccess(devID, host string) {
	if s == nil || s.autoBypass == nil || !s.AutoBypassEnabled() {
		return
	}
	s.autoBypass.recordMITMSuccess(devID, host)
}

// RemoveAutoBypassDevice 精确移除 (设备,域名) 的临时绕行记录并写入本次运行强制解密保护；
// devID 为空时移除该域名全部设备条目。同时清掉 H3 回落缓存，避免 TCP 已恢复 MITM 而 QUIC 仍按旧缓存跳过。
func (s *Server) RemoveAutoBypassDevice(devID, host string) bool {
	if s == nil || s.autoBypass == nil {
		return false
	}
	ok := s.autoBypass.removeDevice(devID, host, true)
	s.clearH3PinFallback(host)
	if ok {
		s.notifyAutoBypassChange()
	}
	return ok
}

// RemoveAutoBypassByHost 移除该域名在所有设备上的临时绕行条目并写入本次运行强制解密保护，返回移除条数。
func (s *Server) RemoveAutoBypassByHost(host string) int {
	if s == nil || s.autoBypass == nil {
		return 0
	}
	n := s.autoBypass.removeByHost(host, true)
	s.clearH3PinFallback(host)
	if n > 0 {
		s.notifyAutoBypassChange()
	}
	return n
}

// RemoveAutoBypassMatchingDevice 移除 (设备,域名) 的精确项及命中的 *.parent 通配符条目，
// 写入本次运行强制解密保护，返回被移出的条目 host。
func (s *Server) RemoveAutoBypassMatchingDevice(devID, host string) (string, bool) {
	if s == nil || s.autoBypass == nil {
		return "", false
	}
	removed, ok := s.autoBypass.removeMatchingDevice(devID, host, true)
	s.clearH3PinFallback(host)
	if ok {
		s.notifyAutoBypassChange()
	}
	return removed, ok
}

// RemoveAutoBypassForPromote 在「转永久绕行」时清理临时条目与强制解密标记（不写入强制解密保护）。
func (s *Server) RemoveAutoBypassForPromote(devID, host string) (string, bool) {
	if s == nil || s.autoBypass == nil {
		return "", false
	}
	removed, ok := s.autoBypass.removeMatchingDevice(devID, host, false)
	s.clearH3PinFallback(host)
	if ok {
		s.notifyAutoBypassChange()
	}
	return removed, ok
}

// migrateAutoBypassDeviceID 在设备 ip→mac 升级时把临时绕行条目一起迁移。
func (s *Server) migrateAutoBypassDeviceID(oldID, newID string) {
	if s == nil || s.autoBypass == nil {
		return
	}
	s.autoBypass.migrateDeviceID(oldID, newID)
}

// clearH3PinFallback 清掉某域名的 QUIC 证书固定回落缓存。
func (s *Server) clearH3PinFallback(host string) {
	key := strings.ToLower(stripPort(host))
	if key == "" || s == nil {
		return
	}
	s.h3PinMu.Lock()
	delete(s.h3PinUntil, key)
	s.h3PinMu.Unlock()
}
