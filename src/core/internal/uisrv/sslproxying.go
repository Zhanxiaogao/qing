package uisrv

// SSL 解密策略（SSL Proxying）配置 API。
//
// 端点：
//
// GET /api/sslproxying 取配置 {"profiles":[…],"index":N,"isEnabled":bool}
// PUT /api/sslproxying 整表覆盖（profile 增删改/选中/总开关都在这里）
// POST /api/sslproxying 同上（前端习惯，PUT/POST 一视同仁）
//
// 为什么独立文件而不是塞 config.json：
// 1. 形状与 config.json 的扁平键值完全不同（这里是 profiles 数组 + 索引）；
// 2. 改动它要动的是「MITM 判定」，与 proxyPort 这类网络设置生命周期不同；
// 3. 策略配置独立落盘存储，便于单独导入导出与备份。
//
// 落盘 = config.json 同目录的 sslproxying.json，走 atomicWriteFile（与 listui.json 同款）。
//
// ⚠ 与旧 `config.json` 的 `ignoreHosts` 关系：
// 首次启动时把 `ignoreHosts` 字符串**迁移**成一个 exclude 模式的 profile，
// 迁移成功后**从 config.json 里删掉该字段**（不是删整个文件）。
// 迁移逻辑见 migrateIgnoreHostsLocked。

import (
	"qing/core/internal/i18n"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"qing/core/internal/proxy"
)

// sslProxyingFileName 是 SSL 解密策略的落盘文件名（落在 config.json 同目录）。
const sslProxyingFileName = "sslproxying.json"

// SSLProxying 是本模块的可持久化状态。
type SSLProxying struct {
	// Cfg 是 SSL 解密策略配置本体。
	Cfg proxy.SSLProxyingConfig `json:"-"`

	// mu 保护 Cfg 与 Applied 的一致性（写盘 + 下发内核要成对发生）。
	mu sync.Mutex
	// applied 记录「上一次成功下发给内核的配置指纹」，避免重复下发。
	applied string
}

// sslProxyingPath 返回 sslproxying.json 的落盘路径；空串 = 没有配置目录。
func (a *Server) sslProxyingPath() string {
	if a.configPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.configPath), sslProxyingFileName)
}

// loadSSLProxying 首次读盘（或返回默认）。调用方必须持有 a.sslmu。
//
// 三种情况：
// 1. 文件存在且合法 → 用它
// 2. 文件不存在 → DefaultSSLProxyingConfig
// 3. 文件存在但解析失败 → 记日志 + 用默认（**不覆盖**文件，等用户下次保存才重写）
func (a *Server) loadSSLProxying() *SSLProxying {
	if a.sslui != nil {
		return a.sslui
	}
	s := &SSLProxying{Cfg: proxy.DefaultSSLProxyingConfig()}
	a.sslui = s

	p := a.sslProxyingPath()
	if p == "" {
		return s
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("读取 %s 失败（用默认配置）：%v", sslProxyingFileName, err)
		}
		return s
	}
	var cfg proxy.SSLProxyingConfig
	if uerr := json.Unmarshal(raw, &cfg); uerr != nil {
		log.Printf("%s 解析失败（用默认配置，不覆盖文件）：%v", sslProxyingFileName, uerr)
		return s
	}
	if verr := cfg.Validate(); verr != nil {
		log.Printf("%s 内容非法（用默认配置）：%v", sslProxyingFileName, verr)
		return s
	}
	s.Cfg = cfg
	return s
}

// saveSSLProxyingLocked 原子写盘。调用方必须持有 a.sslmu。
//
// 写盘失败只记日志不返回错误：内存里已经是新值，下一次保存会再试；
// 若这里返回错误，上层会回滚内存值，反而与用户刚做的操作不一致。
func (a *Server) saveSSLProxyingLocked() {
	p := a.sslProxyingPath()
	if p == "" {
		return
	}
	raw, err := json.MarshalIndent(a.sslui.Cfg, "", "  ")
	if err != nil {
		log.Printf("序列化 %s 失败：%v", sslProxyingFileName, err)
		return
	}
	raw = append(raw, '\n')
	if werr := atomicWriteFile(p, raw, 0o644); werr != nil {
		log.Printf("写 %s 失败：%v", sslProxyingFileName, werr)
	}
}

// applySSLProxyingLocked 把配置下发给内核。调用方必须持有 a.sslmu。
//
// 只把「当前生效 profile」的判定结果编译成内核需要的两样东西：
// - 是否解密由内核的 SSLProxying 快照决定（见 proxy.SetSSLProxying）
// - silent 影响「绕行是否进列表」
func (a *Server) applySSLProxyingLocked() {
	if a.srv == nil || a.sslui == nil {
		return
	}
	a.srv.SetSSLProxying(&a.sslui.Cfg)
}

// ---- HTTP 处理 ----

// handleSSLProxying 处理 /api/sslproxying。
func (a *Server) handleSSLProxying(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.sslmu.Lock()
		s := a.loadSSLProxying()
		cfg := s.Cfg
		a.sslmu.Unlock()
		writeJSON(w, 200, cfg)

	case http.MethodPut, http.MethodPost:
		var in proxy.SSLProxyingConfig
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		if err := in.Validate(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		a.sslmu.Lock()
		s := a.loadSSLProxying()
		// 内置策略（全部拦截 / 全部绕行）**只读**：
		// 它们是「全部解密 / 全部不解密」的锚点，被改写成任意规则后就再也拿不回来了。
		if bad := internalProfilesChanged(s.Cfg.Profiles, in.Profiles); bad != "" {
			a.sslmu.Unlock()
			http.Error(w, a.tReq(r, i18n.KeyCoreErrSslBuiltinReadonly, "name", bad), http.StatusBadRequest)
			return
		}
		s.Cfg = in
		a.saveSSLProxyingLocked()
		a.applySSLProxyingLocked()
		cfg := s.Cfg
		a.sslmu.Unlock()
		a.broadcastConfigChanged("ssl")
		writeJSON(w, 200, cfg)

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

const (
	autoBypassPromoteProfileID   = "auto-bypass-promoted"
	autoBypassPromoteProfileName = "自动绕行转永久"
)

// handleSSLAutoBypass 处理 /api/sslproxying/autobypass：
// GET：查询自动绕行开关与当前内存临时绕行列表（带 ?host= 时附带 matched 命中条目）；
// DELETE：?host= 移除单条（&deviceId= 精准到设备；&match=1 一并移出命中的 *.parent 规则），不带 host 或 ?all=1 清空全部；
// POST：{"action":"promote","host":"...","deviceId":"..."} 转为永久绕行规则并从临时表移除。
//
// 条目主键是「设备 + 域名」，所以查询/移除都可以带 deviceId（或 clientIp）精确定位；
// 不带时按域名处理全部设备，保证老的调用方（只看域名）行为不变。
func (a *Server) handleSSLAutoBypass(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		items := a.srv.AutoBypassList()
		if items == nil {
			items = []proxy.AutoBypassEntry{}
		}
		for i := range items {
			a.fillAutoBypassDeviceFields(&items[i])
		}
		resp := map[string]any{
			"enabled":       a.srv.AutoBypassEnabled(),
			"silentPin":     a.srv.AutoBypassSilentPinEnabled(),
			"promoteParent": a.srv.AutoBypassPromoteParentEnabled(),
			"items":         items,
		}
		// 带 host 时附带 matched：让主窗口会话详情页直接判断该会话命中的是精确域名还是 *.parent 通配符。
		if host := normalizeAutoBypassHostInput(q.Get("host")); host != "" {
			devID := a.autoBypassDeviceIDFromQuery(q)
			if e, ok := a.srv.MatchAutoBypassDevice(devID, host); ok {
				a.fillAutoBypassDeviceFields(&e)
				resp["matched"] = e
			} else {
				resp["matched"] = nil
			}
		}
		writeJSON(w, 200, resp)

	case http.MethodDelete:
		q := r.URL.Query()
		host := normalizeAutoBypassHostInput(q.Get("host"))
		all := q.Get("all") == "1"
		devID := a.autoBypassDeviceIDFromQuery(q)
		if host != "" && !all {
			if q.Get("match") == "1" {
				// match=1：精确项或命中的 *.parent 临时绕行规则一并移出，供详情页按具体域名精准恢复 MITM。
				removedHost, ok := a.srv.RemoveAutoBypassMatchingDevice(devID, host)
				a.broadcastConfigChanged("ssl")
				writeJSON(w, 200, map[string]any{
					"ok":       true,
					"removed":  ok,
					"host":     removedHost,
					"deviceId": devID,
				})
				return
			}
			removed := false
			if devID != "" {
				removed = a.srv.RemoveAutoBypassDevice(devID, host)
			} else {
				// 不带 deviceId：移除该域名在所有设备上的条目（界面列表里的一行就是一条）。
				removed = a.srv.RemoveAutoBypassByHost(host) > 0
			}
			a.broadcastConfigChanged("ssl")
			writeJSON(w, 200, map[string]any{
				"ok":       true,
				"removed":  removed,
				"host":     host,
				"deviceId": devID,
			})
			return
		}
		cleared := a.srv.ClearAutoBypass()
		a.broadcastConfigChanged("ssl")
		writeJSON(w, 200, map[string]any{
			"ok":      true,
			"cleared": cleared,
		})

	case http.MethodPost:
		var in struct {
			Action   string `json:"action"`
			Host     string `json:"host"`
			DeviceID string `json:"deviceId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		if in.Action != "promote" {
			http.Error(w, "unsupported action: "+in.Action, http.StatusBadRequest)
			return
		}
		host := normalizeAutoBypassHostInput(in.Host)
		if host == "" {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrHostRequired), http.StatusBadRequest)
			return
		}
		devID := strings.TrimSpace(in.DeviceID)
		profileName := a.promoteAutoBypassHost(host, devID)
		writeJSON(w, 200, map[string]any{
			"ok":       true,
			"host":     host,
			"profile":  profileName,
			"deviceId": devID,
		})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// autoBypassDeviceIDFromQuery 从查询参数解析设备 id：deviceId 优先，其次 clientIp（只查不建）。
// 两者都没有时返回空串 = 不限设备（按域名处理全部设备）。
func (a *Server) autoBypassDeviceIDFromQuery(q url.Values) string {
	if id := strings.TrimSpace(q.Get("deviceId")); id != "" {
		return id
	}
	if ip := strings.TrimSpace(q.Get("clientIp")); ip != "" && a.srv != nil {
		return a.srv.AutoBypassDeviceIDForIP(ip)
	}
	return ""
}

// fillAutoBypassDeviceFields 用设备注册表动态补 deviceName（别名优先，其次 IP）与 clientIp，
// 让界面不必再为每条绕行记录单独查一次设备。
func (a *Server) fillAutoBypassDeviceFields(e *proxy.AutoBypassEntry) {
	if e == nil || a.srv == nil || e.DeviceID == "" {
		return
	}
	d := a.srv.DeviceByID(e.DeviceID)
	if d == nil {
		return
	}
	if d.Name != "" {
		e.DeviceName = d.Name
	} else if d.IP != "" {
		e.DeviceName = d.IP
	}
	if e.ClientIP == "" {
		e.ClientIP = d.IP
	}
}

// promoteAutoBypassHost 将临时绕行域名写入永久 exclude 策略，下发内核后从临时表移除。
// devID 非空时只移除该设备的临时条目，其他设备的证书记忆不受影响。
func (a *Server) promoteAutoBypassHost(host, devID string) string {
	a.sslmu.Lock()
	s := a.loadSSLProxying()
	var targetName string
	if act := s.Cfg.Active(); act != nil && !act.Internal && act.Mode == proxy.SSLModeExclude {
		idx := s.Cfg.Index
		if !containsHostFold(s.Cfg.Profiles[idx].Rules, host) {
			s.Cfg.Profiles[idx].Rules = append(s.Cfg.Profiles[idx].Rules, host)
		}
		targetName = s.Cfg.Profiles[idx].Name
	} else {
		foundIdx := -1
		for i := range s.Cfg.Profiles {
			p := s.Cfg.Profiles[i]
			if !p.Internal && p.Mode == proxy.SSLModeExclude &&
				(p.Name == autoBypassPromoteProfileName || p.ID == autoBypassPromoteProfileID) {
				foundIdx = i
				break
			}
		}
		if foundIdx >= 0 {
			if !containsHostFold(s.Cfg.Profiles[foundIdx].Rules, host) {
				s.Cfg.Profiles[foundIdx].Rules = append(s.Cfg.Profiles[foundIdx].Rules, host)
			}
			s.Cfg.Index = foundIdx
			targetName = s.Cfg.Profiles[foundIdx].Name
		} else {
			p := proxy.SSLProxyingProfile{
				ID:    autoBypassPromoteProfileID,
				Name:  autoBypassPromoteProfileName,
				Mode:  proxy.SSLModeExclude,
				Rules: []string{host},
			}
			s.Cfg.Profiles = append(s.Cfg.Profiles, p)
			s.Cfg.Index = len(s.Cfg.Profiles) - 1
			targetName = p.Name
		}
	}
	a.saveSSLProxyingLocked()
	a.applySSLProxyingLocked()
	a.sslmu.Unlock()

	if a.srv != nil {
		// 转永久时一并移出精确项或命中的 *.parent 临时绕行，且不写入强制解密保护。
		a.srv.RemoveAutoBypassForPromote(devID, host)
	}
	a.broadcastConfigChanged("ssl")
	return targetName
}

func normalizeAutoBypassHostInput(raw string) string {
	h := strings.TrimSpace(raw)
	if h == "" {
		return ""
	}
	if strings.Contains(h, "://") {
		if u, err := url.Parse(h); err == nil && u.Hostname() != "" {
			return strings.ToLower(strings.TrimSpace(u.Hostname()))
		}
	}
	if host, _, err := net.SplitHostPort(h); err == nil && host != "" {
		h = host
	}
	h = strings.TrimPrefix(strings.TrimSuffix(h, "]"), "[")
	if i := strings.IndexByte(h, '/'); i >= 0 {
		h = h[:i]
	}
	return strings.ToLower(strings.TrimSpace(h))
}

func containsHostFold(rules []string, target string) bool {
	for _, r := range rules {
		if strings.EqualFold(strings.TrimSpace(r), target) {
			return true
		}
	}
	return false
}

// ---- 旧 ignoreHosts 迁移 ----

// migrateIgnoreHostsLocked 把旧 `config.json` 里的 ignoreHosts 迁成 profile。
//
// 调用时机：启动初始化、且 sslproxying.json **还没写过**时（避免每次启动都覆盖用户的新配置）。
// 调用方必须持有 a.sslmu。
//
// 语义（保持逐字节等价）：
// - 旧语义是「命中列表就跳过解密」= exclude 模式
// - 所以迁成 {mode: exclude, rules: 旧列表}
// - 若旧列表为空（或全空白）→ 什么都不做，沿用默认（两个内置 profile）
//
// ⚠ 用户 定板：**迁移后把 config.json 里的 ignoreHosts 删掉**（不保留旧字段）。
// 这里用「返回是否发生了迁移」让调用方决定何时删字段 —— 本函数只负责构建 profile，
// 不直接改 config.json（那是 uisrv.go 的 Config 结构体的事）。
func (a *Server) migrateIgnoreHostsLocked(oldSpec string) bool {
	// 已经有 sslproxying.json 就别迁（用户的现配置优先）
	if p := a.sslProxyingPath(); p != "" {
		if _, err := os.Stat(p); err == nil {
			return false
		}
	}
	pats := splitHostSpec(oldSpec)
	if len(pats) == 0 {
		return false // 没东西可迁
	}

	s := a.loadSSLProxying()
	// 迁移结果 = 一个自定义 profile（exclude 模式），插在内置两个之后，并选中它
	migrated := proxy.SSLProxyingProfile{
		ID:     "migrated-ignore-hosts",
		Name:   "跳过解密（从旧版迁移）",
		Rules:  pats,
		Mode:   proxy.SSLModeExclude,
		Silent: false,
	}
	s.Cfg.Profiles = append(s.Cfg.Profiles, migrated)
	s.Cfg.Index = len(s.Cfg.Profiles) - 1
	s.Cfg.IsEnabled = true // 旧 autoDecrypt 默认开，迁移后保持开
	a.saveSSLProxyingLocked()
	a.applySSLProxyingLocked()
	log.Printf("已把旧的「跳过解密」列表迁移为 SSL 代理配置（%d 条规则）", len(pats))
	return true
}

// splitHostSpec 把「逗号/分号/换行/空白分隔」的模式串拆成列表（去空、去重、保序）。
// 与 policy.go 的 parseHostPatterns 同语义，但那边是 unexported 且属于 proxy 包，
// 这里为了不导出内核内部实现，复刻一份最小版本（12 行，不值得为此加导出面）。
func splitHostSpec(spec string) []string {
	fields := strings.FieldsFunc(spec, func(r rune) bool {
		switch r {
		case ',', ';', ' ', '\t', '\r', '\n':
			return true
		}
		return false
	})
	out := make([]string, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

// dropIgnoreHostsFromDisk 从 config.json 里删掉 `ignoreHosts` 这个键（保留其它一切）。
// 为什么必须单独做一次「读-删-写」而不是等下次 saveConfig：
//
// saveConfig 走的是 Config 结构体的 Marshal，而结构体里 ignoreHosts 带 omitempty，
// 只要 a.cfg.IgnoreHosts 被清空，下次保存自然就不写它。
// 但用户可能**很久不保存设置**，这期间磁盘上仍留着旧值 —— 一旦用户回滚到旧版本，
// 旧版会读到它并再次生效，造成「明明迁移过了却又回来了」的困惑。
// ⇒ 迁移当下就清掉，语义最干净。
//
// 失败只记日志：删不掉旧键不影响新功能（新逻辑已不再读它）。
func (a *Server) dropIgnoreHostsFromDisk() {
	if a.configPath == "" {
		return
	}
	raw, err := os.ReadFile(a.configPath)
	if err != nil {
		return
	}
	var m map[string]json.RawMessage
	if uerr := json.Unmarshal(raw, &m); uerr != nil {
		log.Printf("清理旧 ignoreHosts 时解析 config.json 失败（跳过）：%v", uerr)
		return
	}
	if _, ok := m["ignoreHosts"]; !ok {
		return // 本来就没有
	}
	delete(m, "ignoreHosts")
	out, merr := json.MarshalIndent(m, "", "  ")
	if merr != nil {
		log.Printf("清理旧 ignoreHosts 时序列化失败（跳过）：%v", merr)
		return
	}
	out = append(out, '\n')
	if werr := atomicWriteFile(a.configPath, out, 0o644); werr != nil {
		log.Printf("清理旧 ignoreHosts 时写盘失败（跳过）：%v", werr)
		return
	}
	log.Printf("已从 config.json 移除旧字段 ignoreHosts（已迁移为 SSL 代理配置）")
}

// sslLegacySyncProfileID 是 那版「旧 ignoreHosts → profile 自动同步」留下的固定 id。
// 那段同步逻辑 已删除（它是「SSL 总被改成全部域名都不解密」的根因），
// 这里保留常量只为识别并清理历史脏数据，见 healSyncedIgnoreHostsLocked。
const sslLegacySyncProfileID = "synced-ignore-hosts"

// healSyncedIgnoreHostsLocked 清理「自催化循环」留下的脏数据。
//
// 旧链路：POST /api/proxy/config → 把 ignoreHosts 同步成一条 exclude profile 并选中；
// 设置面板又把「当前 profile 的规则」写回 ignoreHosts ⇒ 一路把自己推成 exclude "*"，
// 即「全部域名都不解密」。同步逻辑已删，这里把已经中毒的配置救回来。
//
// 删除条件（三条同时成立，避免误删用户真正想要的跳过列表）：
// 1. 存在 id == sslLegacySyncProfileID 的 profile；
// 2. 它的规则与 config.json 残留的 ignoreHosts 完全一致（同步出来的，不是手改的）；
// 3. 它的规则就是 ["*"]，或与某条内置策略的规则完全一致（抄的是「全部拦截/全部绕行」）。
//
// 返回是否真的删了东西（调用方据此清掉 config.json 里的旧字段）。调用方必须持有 a.sslmu。
func (a *Server) healSyncedIgnoreHostsLocked(oldSpec string) bool {
	pats := splitHostSpec(oldSpec)
	if len(pats) == 0 {
		return false
	}
	s := a.loadSSLProxying()
	idx := -1
	for i, p := range s.Cfg.Profiles {
		if p.ID == sslLegacySyncProfileID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	bad := s.Cfg.Profiles[idx]
	if !samePatterns(bad.Rules, pats) {
		return false
	}
	harmful := len(bad.Rules) == 1 && bad.Rules[0] == "*"
	if !harmful {
		for _, p := range s.Cfg.Profiles {
			if p.Internal && samePatterns(p.Rules, bad.Rules) {
				harmful = true
				break
			}
		}
	}
	if !harmful {
		return false
	}

	kept := make([]proxy.SSLProxyingProfile, 0, len(s.Cfg.Profiles)-1)
	for i, p := range s.Cfg.Profiles {
		if i == idx {
			continue
		}
		kept = append(kept, p)
	}
	s.Cfg.Profiles = kept
	switch {
	case len(kept) == 0:
		s.Cfg.Index = -1
	case s.Cfg.Index == idx:
		s.Cfg.Index = 0
	case s.Cfg.Index > idx:
		s.Cfg.Index--
	}
	if s.Cfg.Index >= len(kept) {
		s.Cfg.Index = 0
	}
	a.saveSSLProxyingLocked()
	log.Printf("已清理异常的 SSL 代理配置「%s」（规则=%v，会导致 SSL 全部不解密），当前选中 #%d",
		bad.Name, bad.Rules, s.Cfg.Index)
	return true
}

// internalProfilesChanged 比较「落盘的内部策略」与「客户端提交的内部策略」，
// 返回第一处不一致的说明；全部一致返回空串。
// 内置策略只读：它们是「全部解密 / 全部不解密」的锚点，
// 一旦被改写成任意规则就再也拿不回来了，所以后端直接拒绝而不是静默忽略。
func internalProfilesChanged(old, in []proxy.SSLProxyingProfile) string {
	inByID := make(map[string]proxy.SSLProxyingProfile, len(in))
	for _, p := range in {
		inByID[p.ID] = p
	}
	for _, p := range old {
		if !p.Internal {
			continue
		}
		q, ok := inByID[p.ID]
		if !ok {
			return i18n.TActive(i18n.KeyCoreErrSslMissingBuiltin, "name", p.Name)
		}
		if !q.Internal {
			return i18n.TActive(i18n.KeyCoreErrSslBuiltinDemoted, "name", p.Name)
		}
		if q.Name != p.Name {
			return i18n.TActive(i18n.KeyCoreErrSslBuiltinRenamed, "name", p.Name)
		}
		if q.Mode != p.Mode || q.Silent != p.Silent || !samePatterns(q.Rules, p.Rules) {
			return i18n.TActive(i18n.KeyCoreErrSslBuiltinRulesChanged, "name", p.Name)
		}
	}
	return ""
}

// samePatterns 判断两个规则列表是否逐项相同（顺序也参与比较）。
func samePatterns(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
