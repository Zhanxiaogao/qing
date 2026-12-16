package proxy

// 设备注册表
//
// 为什么需要：AI 独立规则要按「设备」绑定，而现有会话只有 clientIP（DHCP 一变就对不上）。
// 设备身份主键采用客户端 IP，
// 想要更稳只能靠自家 App 的协同令牌；qing 没有那层，所以在 IP 之上补一层 **ARP 表 → MAC**：
//
// - 新客户端第一次出现 → 先按 ip:<ip> 建条（立即可用，不阻塞请求）；
// - 后台异步读一次 ARP 表，读到 MAC 就把条目原地升级成 mac:<mac>，
// 并把 AI 规则里的 deviceId 一起迁过去（换 IP 自动跟随，规则不会断）；
// - 读不到（VPN / 跨网段 / 客户端隔离）就一直是 ip:<ip>，行为与只用 IP 一致。
//
// 别名（用户起的名字）从原来的前端 localStorage 迁到这里的 Name 字段：
// 后端与 AI 都要用，放前端等于 AI 永远看不到。

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 单条设备：固定（★）| 名称/IP/MAC/厂商 | 规则数 | 别名
type Device struct {
	ID        string    `json:"id"` // mac:<mac> 或 ip:<ip>
	MAC       string    `json:"mac,omitempty"`
	Vendor    string    `json:"vendor,omitempty"`
	IP        string    `json:"ip,omitempty"`
	Name      string    `json:"name,omitempty"` // 用户别名
	Pinned    bool      `json:"pinned,omitempty"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
}

// DeviceIDOfIP 返回该 IP 对应的设备 id（不存在则登记一条 ip:<ip>）。
// 每条请求都会走到这里，所以读路径只做一次 RWMutex 读。
func (s *Server) DeviceIDOfIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	now := time.Now()
	s.devMu.RLock()
	id := s.devIP[ip]
	d := s.devs[id]
	stale := d != nil && now.Sub(d.LastSeen) > 15*time.Second
	s.devMu.RUnlock()
	if id != "" {
		if stale {
			s.devMu.Lock()
			if dd := s.devs[id]; dd != nil {
				dd.LastSeen = now
			}
			s.devMu.Unlock()
			s.markDevicesDirty()
		}
		return id
	}
	return s.registerDeviceIP(ip, now)
}

func (s *Server) registerDeviceIP(ip string, now time.Time) string {
	s.devMu.Lock()
	if id := s.devIP[ip]; id != "" {
		s.devMu.Unlock()
		return id
	}
	id := "ip:" + ip
	if d := s.devs[id]; d != nil {
		d.LastSeen = now
		d.IP = ip
	} else {
		s.devs[id] = &Device{ID: id, IP: ip, FirstSeen: now, LastSeen: now}
	}
	s.devIP[ip] = id
	s.devMu.Unlock()
	s.markDevicesDirty()
	go s.resolveDeviceMAC(id, ip)
	return id
}

// resolveDeviceMAC 异步把 ip:<ip> 升级成 mac:<mac>（读到才升级）。
func (s *Server) resolveDeviceMAC(oldID, ip string) {
	mac := lookupMAC(strings.TrimSpace(ip))
	if mac == "" {
		return
	}
	newID := "mac:" + strings.ToLower(mac)
	s.devMu.Lock()
	old := s.devs[oldID]
	if old == nil || old.MAC != "" {
		s.devMu.Unlock()
		return
	}
	if ex := s.devs[newID]; ex != nil {
		// 同 MAC 的另一条（旧 IP）已存在 ⇒ 合并到它
		if ex.Name == "" {
			ex.Name = old.Name
		}
		// 固定状态不能因为「换了 IP 合并」就丢
		ex.Pinned = ex.Pinned || old.Pinned
		ex.IP = ip
		if old.LastSeen.After(ex.LastSeen) {
			ex.LastSeen = old.LastSeen
		}
		if old.FirstSeen.Before(ex.FirstSeen) || ex.FirstSeen.IsZero() {
			ex.FirstSeen = old.FirstSeen
		}
		delete(s.devs, oldID)
	} else {
		old.ID = newID
		old.MAC = strings.ToLower(mac)
		old.Vendor = deviceVendorOf(old.MAC)
		old.IP = ip
		s.devs[newID] = old
		delete(s.devs, oldID)
	}
	for k, v := range s.devIP {
		if v == oldID {
			s.devIP[k] = newID
		}
	}
	s.devMu.Unlock()

	// AI 规则里引用的旧 id 一起迁过去（否则换 IP 后规则静默失效）
	s.migrateAIDeviceID(oldID, newID)
	// 用户限速规则里的设备白名单同理（同样靠 ip:<ip> 建条，不迁就永久失配）
	s.migrateThrottleDeviceID(oldID, newID)
	// 临时绕行表按设备 id 建条目：不跟着迁，换 IP 后刚绕开的域名会重新反复握手失败
	s.migrateAutoBypassDeviceID(oldID, newID)
	// 设备 Hosts 配置里的黑白名单同理：ARP 升级 MAC 后同步迁移，避免换 IP 失配
	s.migrateHostsDeviceID(oldID, newID)
	s.markDevicesDirty()
}

// migrateThrottleDeviceID 把限速配置里所有 oldID 引用改成 newID，去重后落盘。
//
// 命中任何一处才写盘：绝大多数 ip→mac 升级时用户没配过设备白名单，
// 不该为此把 throttle.json 整个重写一遍（那会放大误写风险与 IO）。
func (s *Server) migrateThrottleDeviceID(oldID, newID string) {
	if oldID == "" || newID == "" || oldID == newID {
		return
	}
	cur := s.ThrottleConfig()
	next := *cur
	ids, changedGlobal := replaceThrottleDeviceID(cur.DeviceIDs, oldID, newID)
	next.DeviceIDs = ids
	next.Profiles = make([]ThrottleProfile, len(cur.Profiles))
	copy(next.Profiles, cur.Profiles)
	changed := changedGlobal
	for i := range next.Profiles {
		pids, hit := replaceThrottleDeviceID(cur.Profiles[i].DeviceIDs, oldID, newID)
		if hit {
			next.Profiles[i].DeviceIDs = pids
			changed = true
		}
	}
	if !changed {
		return
	}
	s.SetThrottleConfig(&next)
}

// migrateHostsDeviceID 把设备 Hosts 配置里所有 oldID 引用改成 newID，去重后落盘。
// 仅在确实命中旧 ID 时才写盘，避免无关 ARP 升级触发不必要的 hosts.json 重写。
func (s *Server) migrateHostsDeviceID(oldID, newID string) {
	if oldID == "" || newID == "" || oldID == newID {
		return
	}
	cur := s.HostsConfig()
	next := cloneHostsConfig(cur)
	ids, changedGlobal := replaceThrottleDeviceID(cur.DeviceIDs, oldID, newID)
	next.DeviceIDs = ids
	changed := changedGlobal
	for i := range next.Profiles {
		pids, hit := replaceThrottleDeviceID(cur.Profiles[i].DeviceIDs, oldID, newID)
		if hit {
			next.Profiles[i].DeviceIDs = pids
			changed = true
		}
	}
	if !changed {
		return
	}
	if err := s.SetHostsConfig(next); err != nil {
		log.Printf("迁移设备 Hosts 设备 ID(%s -> %s) 失败: %v", oldID, newID, err)
	}
}

// replaceThrottleDeviceID 把列表里的 oldID 换成 newID 并去重（保持原顺序）。
func replaceThrottleDeviceID(ids []string, oldID, newID string) ([]string, bool) {
	if len(ids) == 0 {
		return ids, false
	}
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	changed := false
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == oldID {
			id = newID
			changed = true
		}
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			changed = true
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		out = nil
	}
	return out, changed
}

// migrateAIDeviceID 把 AI 配置里所有 oldID 引用改成 newID。
func (s *Server) migrateAIDeviceID(oldID, newID string) {
	if oldID == "" || newID == "" || oldID == newID {
		return
	}
	s.mutateAI(func(c *AIConfig) {
		for i := range c.Rewrite {
			if c.Rewrite[i].DeviceID == oldID {
				c.Rewrite[i].DeviceID = newID
			}
		}
		for i := range c.Gateway {
			if c.Gateway[i].DeviceID == oldID {
				c.Gateway[i].DeviceID = newID
			}
		}
		for i := range c.Breakpoint {
			if c.Breakpoint[i].DeviceID == oldID {
				c.Breakpoint[i].DeviceID = newID
			}
		}
		for i := range c.Throttle {
			if c.Throttle[i].DeviceID == oldID {
				c.Throttle[i].DeviceID = newID
			}
		}
		for i := range c.Mirror {
			if c.Mirror[i].DeviceID == oldID {
				c.Mirror[i].DeviceID = newID
			}
		}
		for i := range c.Script {
			if c.Script[i].DeviceID == oldID {
				c.Script[i].DeviceID = newID
			}
		}
	})
}

// Devices 返回设备列表（最近活跃在前）。
func (s *Server) Devices() []*Device {
	s.devMu.RLock()
	out := make([]*Device, 0, len(s.devs))
	for _, d := range s.devs {
		cp := *d
		out = append(out, &cp)
	}
	s.devMu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	return out
}

// DeviceByID 返回设备副本。
func (s *Server) DeviceByID(id string) *Device {
	s.devMu.RLock()
	defer s.devMu.RUnlock()
	if d := s.devs[id]; d != nil {
		cp := *d
		return &cp
	}
	return nil
}

// DeviceIDByIP 只查不建。
func (s *Server) DeviceIDByIP(ip string) string {
	s.devMu.RLock()
	defer s.devMu.RUnlock()
	return s.devIP[ip]
}

// RenameDevice 设置/清空设备别名。
func (s *Server) RenameDevice(id, name string) bool {
	s.devMu.Lock()
	d := s.devs[id]
	if d == nil {
		s.devMu.Unlock()
		return false
	}
	d.Name = strings.TrimSpace(name)
	s.devMu.Unlock()
	s.persistDevices()
	return true
}

// SetDevicePinned 固定/取消固定一台设备（固定后设备管理里始终显示）。
func (s *Server) SetDevicePinned(id string, on bool) bool {
	s.devMu.Lock()
	d := s.devs[id]
	if d == nil {
		s.devMu.Unlock()
		return false
	}
	d.Pinned = on
	s.devMu.Unlock()
	s.persistDevices()
	return true
}

// SyncDevicesFromFlows 扫描当前会话列表里的客户端 IP，登记进注册表。
// 返回：这些设备 id（当前列表涉及的全部设备）+ 本次**新登记**的数量（界面提示用）。
//
// 用途：设备管理「刷新」——列表里已经出现过、但发生在 AI 功能开启之前的历史设备，
// 从没走过 ensureOrigin，注册表里没有；刷新时按当前抓包列表补登记。
func (s *Server) SyncDevicesFromFlows() ([]string, int) {
	s.mu.RLock()
	ips := make(map[string]struct{}, len(s.flows))
	for _, f := range s.flows {
		if f != nil && f.ClientIP != "" {
			ips[f.ClientIP] = struct{}{}
		}
	}
	s.mu.RUnlock()
	out := make([]string, 0, len(ips))
	added := 0
	for ip := range ips {
		if s.DeviceIDByIP(ip) == "" {
			added++
		}
		if id := s.DeviceIDOfIP(ip); id != "" {
			out = append(out, id)
		}
	}
	return out, added
}

// ResolveDeviceRef 把用户/AI 给的设备标识解析成注册表 id。
// 接受：mac:<mac> / mac 本身 / ip:<ip> / 裸 IP / 设备别名（精确匹配）。
func (s *Server) ResolveDeviceRef(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	s.devMu.RLock()
	defer s.devMu.RUnlock()
	if _, ok := s.devs[ref]; ok {
		return ref
	}
	if id := s.devIP[ref]; id != "" {
		return id
	}
	lower := strings.ToLower(ref)
	for _, d := range s.devs {
		if d.MAC != "" && d.MAC == lower {
			return d.ID
		}
	}
	for _, d := range s.devs {
		if d.Name != "" && d.Name == ref {
			return d.ID
		}
	}
	return ""
}

// ---- 持久化 ----

func (s *Server) devicesFilePath() string {
	if v, ok := s.devPathOverride.Load().(string); ok && v != "" {
		return v
	}
	if s.certMgr == nil {
		return "devices.json"
	}
	dir := filepath.Dir(s.certMgr.CAPEMPath())
	if dir == "" || dir == "." {
		return "devices.json"
	}
	return filepath.Join(dir, "devices.json")
}

func (s *Server) markDevicesDirty() {
	s.devSaveMu.Lock()
	defer s.devSaveMu.Unlock()
	if s.devClosed {
		return
	}
	if s.devTimer != nil {
		return
	}
	s.devTimer = time.AfterFunc(2*time.Second, func() {
		s.devSaveMu.Lock()
		closed := s.devClosed
		s.devTimer = nil
		s.devSaveMu.Unlock()
		if closed {
			return
		}
		s.persistDevices()
	})
}

func (s *Server) stopDevicesPersist() {
	s.devSaveMu.Lock()
	s.devClosed = true
	t := s.devTimer
	s.devTimer = nil
	s.devSaveMu.Unlock()
	if t != nil {
		t.Stop()
	}
}

func (s *Server) persistDevices() {
	s.devSaveMu.Lock()
	defer s.devSaveMu.Unlock()
	if s.devClosed {
		return
	}
	data, err := json.MarshalIndent(map[string]any{"devices": s.Devices()}, "", "  ")
	if err != nil {
		return
	}
	path := s.devicesFilePath()
	// 单测使用临时目录且可能未显式调用 Shutdown，父目录已销毁时跳过落盘避免噪声日志。
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			return
		}
	}
	writeJSONAtomic(path, data)
}

// LoadDevices 启动时载入设备注册表。
func (s *Server) LoadDevices() {
	var wrap struct {
		Devices []*Device `json:"devices"`
	}
	data, err := os.ReadFile(s.devicesFilePath())
	if err != nil {
		return
	}
	if e := json.Unmarshal(data, &wrap); e != nil {
		log.Printf("devices 解析失败，按空处理: %v", e)
		return
	}
	s.devMu.Lock()
	defer s.devMu.Unlock()
	for _, d := range wrap.Devices {
		if d == nil || d.ID == "" {
			continue
		}
		s.devs[d.ID] = d
		if d.IP != "" {
			s.devIP[d.IP] = d.ID
		}
	}
}

// ResetDevicesForTest 清空注册表（单测用）。
func (s *Server) ResetDevicesForTest() {
	s.devMu.Lock()
	s.devs = map[string]*Device{}
	s.devIP = map[string]string{}
	s.devMu.Unlock()
}

// SetAIPathForTest / SetDevicesPathForTest 把落盘路径钉到临时目录（单测用）。
func (s *Server) SetAIPathForTest(p string)      { s.aiPathOverride.Store(p) }
func (s *Server) SetDevicesPathForTest(p string) { s.devPathOverride.Store(p) }
