package proxy

import (
	"errors"
	"io"
	"net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// autoBypassStrikeWindow 是「静默断连」判定的短窗：无 TLS Alert 的证书固定
	// 只会表现为握手失败或握手成功后立即断连，这类现象在正常流量里也会零星出现，
	// 只有同一设备同一域名在短窗内反复出现才算证据。
	autoBypassStrikeWindow = 15 * time.Second
	// autoBypassStrikeWaveGap 是并发波次合并间隔：冷启动并发建连或连接池去重时，
	// 同一秒内可能同时关闭多条 0 字节冗余连接，它们属于同一波次而非多次独立重试。
	autoBypassStrikeWaveGap = 1 * time.Second
	// autoBypassStrikeThreshold 是短窗内达到后升级为临时绕行的独立波次数。
	// 取 3 而非 1/2：预连接、连接池回收、h2 空闲关闭都是 1~2 次量级，计入即误伤。
	autoBypassStrikeThreshold = 3
	// autoBypassQuickCloseWindow 定义「握手成功后立刻断连」的窗口：
	// 超过这个时间再断开更像空闲回收，不再作为疑似证书固定的证据。
	autoBypassQuickCloseWindow = 500 * time.Millisecond
	// autoBypassSuccessCap 限制「成功解密免疫」缓存上限（单次运行内长期有效，满时淘汰最旧）。
	autoBypassSuccessCap = 4096
	// autoBypassForcedCap 限制手动移除后的「本次运行强制解密」保护表上限。
	autoBypassForcedCap = 1024
	// autoBypassParentWindow 限制同父域多子域联动的时间窗口，
	// 避免偶发网络波动把不同子域的失败拼到一起、误把父域拉入绕行表。
	autoBypassParentWindow = 60 * time.Second
	// autoBypassParentPromoteThreshold 同父域在窗口内达到该数量的不同子域**均被证书告警拒认**后，
	// 才晋升一条 *.parent 通配绕行；取 3 而非 2 以降低误伤整棵子域树的风险。
	autoBypassParentPromoteThreshold = 3
	// autoBypassTTL 临时绕行条目从**写入时刻**起算的固定存活时长（不随命中续期）：
	// 过期后下一次连接会重新尝试 MITM，让误判能自愈、证书固定类应用恢复后也能重新被解密。
	autoBypassTTL = 10 * time.Minute
	// autoBypassMaxEntries 限制绕行表体积，避免大量偶发失败域名无限累积。
	autoBypassMaxEntries = 512
	// autoBypassParentTrackerCap 限制父域联动跟踪表体积。
	autoBypassParentTrackerCap = 256
)

// 触发类型：让界面与 AI 能区分「明确证书告警」「静默证书固定」与「父域联动」三种来源，
// 排查误伤时不必再猜是哪条路径写入的。
const (
	AutoBypassTriggerCertAlert      = "cert_alert"
	AutoBypassTriggerSilentPin      = "silent_pin"
	AutoBypassTriggerParentWildcard = "parent_wildcard"
)

// AutoBypassEntry 记录因客户端拒认 MITM 证书或连续握手失败而自动加入的临时绕行域名。
// 仅驻留内存，应用重启后自动清空。
//
// 主键是「设备 + 域名」：同一域名在不同设备上的证书记忆互不影响，
// 否则一台装了自定义根证书的设备成功解密会把另一台证书固定的设备一起拉进绕行。
type AutoBypassEntry struct {
	DeviceID    string `json:"deviceId"`
	DeviceName  string `json:"deviceName,omitempty"` // 仅 API 层动态填充（别名 / IP）
	ClientIP    string `json:"clientIp,omitempty"`
	Host        string `json:"host"`
	Reason      string `json:"reason"`
	TriggerKind string `json:"triggerKind"` // cert_alert | silent_pin | parent_wildcard
	FirstAt     int64  `json:"firstAt"`
	LastAt      int64  `json:"lastAt"`
	ExpiresAt   int64  `json:"expiresAt"`
	HitCount    int    `json:"hitCount"`
	BypassCount int64  `json:"bypassCount"`
}

// autoBypassKey 是绕行表主键。DeviceID 为空表示「不限设备」（仅供旧包装与旧测试使用）。
type autoBypassKey struct {
	DeviceID string
	Host     string
}

// autoBypassRecord 是表内可变记录：ExpiresAt 等元数据只在写入时定一次，
// 计数与最近时间走 atomic，读路径（每条连接都走）只持 RLock。
type autoBypassRecord struct {
	deviceID    string
	clientIP    string
	host        string
	reason      string
	trigger     string
	firstAt     int64
	expiresAt   int64
	lastAt      atomic.Int64
	hitCount    atomic.Int64
	bypassCount atomic.Int64
}

func (r *autoBypassRecord) expired(now time.Time) bool {
	return r == nil || now.UnixMilli() >= r.expiresAt
}

func (r *autoBypassRecord) toEntry() AutoBypassEntry {
	return AutoBypassEntry{
		DeviceID:    r.deviceID,
		ClientIP:    r.clientIP,
		Host:        r.host,
		Reason:      r.reason,
		TriggerKind: r.trigger,
		FirstAt:     r.firstAt,
		LastAt:      r.lastAt.Load(),
		ExpiresAt:   r.expiresAt,
		HitCount:    int(r.hitCount.Load()),
		BypassCount: r.bypassCount.Load(),
	}
}

type parentSubTracker struct {
	subs map[string]time.Time
}

// autoBypassStore 是并发安全的内存临时绕行表。
// 采用 RWMutex 并在热路径查询未命中时只加读锁，避免普通抓包流量产生写锁竞争。
type autoBypassStore struct {
	mu            sync.RWMutex
	entries       map[autoBypassKey]*autoBypassRecord
	strikes       map[autoBypassKey][]time.Time       // 静默断连独立波次计次（键含设备）
	successes     map[autoBypassKey]time.Time         // 本次运行已成功解密的记录（全程免疫静默断连）
	forcedDecrypt map[autoBypassKey]time.Time         // 用户手动移除后记入本次运行强制解密保护
	parentSubs    map[autoBypassKey]*parentSubTracker // key.Host 存父域
	nowFn         func() time.Time                    // 默认 time.Now，便于单测确定性推进时间窗口
}

func newAutoBypassStore() *autoBypassStore {
	return &autoBypassStore{
		entries:       make(map[autoBypassKey]*autoBypassRecord),
		strikes:       make(map[autoBypassKey][]time.Time),
		successes:     make(map[autoBypassKey]time.Time),
		forcedDecrypt: make(map[autoBypassKey]time.Time),
		parentSubs:    make(map[autoBypassKey]*parentSubTracker),
		nowFn:         time.Now,
	}
}

func (st *autoBypassStore) now() time.Time {
	if st != nil && st.nowFn != nil {
		return st.nowFn()
	}
	return time.Now()
}

// normalizeAutoBypassHost 将 host 剥离端口、去尾点并转为小写，统一作为绕行表主键。
func normalizeAutoBypassHost(host string) string {
	h := stripPort(host)
	h = strings.ToLower(strings.TrimSpace(h))
	return strings.TrimSuffix(h, ".")
}

// certRejectionKeywords 仅保留纯证书校验拒认类 TLS 告警文本；
// 剔除 bad record mac / decrypt error / insufficient security / access denied 等非纯证书错误，
// 避免协议版本或套件不兼容被误判为证书固定。
var certRejectionKeywords = []string{
	"bad certificate",
	"unknown ca",
	"unknown certificate authority",
	"certificate unknown",
	"unknown certificate",
	"certificate expired",
	"expired certificate",
	"certificate revoked",
	"revoked certificate",
	"unsupported certificate",
	"certificate required",
}

// isCertRejectionErr 判断客户端发来的 TLS Alert 是否明确属于证书校验拒认类错误。
// 命中后无需等待第二次失败，第 1 次即可立刻加入临时绕行表。
func isCertRejectionErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, kw := range certRejectionKeywords {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}

// isTLS13NoReqCertReject 判断 TLS 握手成功后「客户端 0 请求即断连」的首读错误是否确为证书被拒认。
// 只认明确的证书类告警文本：EOF / connection reset / broken pipe 等绝大多数是预连接、连接池回收、
// h2 空闲关闭等正常断连，绝不据此把域名拉入临时绕行，否则会误伤大量本可正常解密的域名。
func isTLS13NoReqCertReject(err error) bool {
	return isCertRejectionErr(err)
}

// isSilentHandshakeStrikeErr 判断「握手失败」能否作为静默证书固定的证据。
// 仅接受客户端主动中断类连接错误（EOF / reset / broken pipe / aborted），
// 排除超时、本地关闭及协议版本/套件/记录格式等非证书错误，防止误判。
func isSilentHandshakeStrikeErr(err error) bool {
	return isSilentCloseErr(err)
}

// isSilentCloseErr 判断「握手成功后 0 请求即断连」的读错误是否属于客户端主动断开
// （EOF / reset / broken pipe）。这类现象才是静默证书固定的表现，超时与本地关闭都不算。
func isSilentCloseErr(err error) bool {
	if err == nil {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return false
	}
	if errors.Is(err, net.ErrClosed) {
		return false
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "use of closed network connection") {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	return strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "forcibly closed") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "connection aborted")
}

// publicMultiTenantSuffixes 列出常见多租户托管/CDN 后缀，禁止对其晋升 *.parent 通配符，
// 防止因单个站点拒认证书而误伤同一云平台上的其它无关域名。
var publicMultiTenantSuffixes = []string{
	"github.io",
	"githubusercontent.com",
	"cloudfront.net",
	"amazonaws.com",
	"azureedge.net",
	"akamaized.net",
	"fastly.net",
	"workers.dev",
	"pages.dev",
	"netlify.app",
	"vercel.app",
	"herokuapp.com",
	"googleapis.com",
	"appspot.com",
	"aliyuncs.com",
	"myqcloud.com",
	"qiniucdn.com",
	"byteimg.com",
	"cloudflare.com",
	"akamaiedge.net",
}

// publicMultiPartTLDs 列出常见二级公共后缀，防止 a.com.cn 被错误提取成 com.cn。
var publicMultiPartTLDs = map[string]struct{}{
	"co.uk":  {},
	"org.uk": {},
	"ac.uk":  {},
	"gov.uk": {},
	"com.cn": {},
	"net.cn": {},
	"org.cn": {},
	"gov.cn": {},
	"edu.cn": {},
	"ac.cn":  {},
	"com.hk": {},
	"com.tw": {},
	"co.jp":  {},
	"ne.jp":  {},
	"or.jp":  {},
	"com.au": {},
	"com.sg": {},
	"com.br": {},
	"co.kr":  {},
	"co.in":  {},
	"co.nz":  {},
	"co.za":  {},
}

func isPublicMultiTenantOrTLD(parent string) bool {
	if _, ok := publicMultiPartTLDs[parent]; ok {
		return true
	}
	for _, suf := range publicMultiTenantSuffixes {
		if parent == suf || strings.HasSuffix(parent, "."+suf) {
			return true
		}
	}
	return false
}

// extractAutoBypassParent 从 ≥3 段非 IP 域名保守提取直接归属父域（剥离最左一级标签）。
// 例如 a1.mzstatic.com → mzstatic.com，p12-buy.itunes.apple.com → itunes.apple.com；
// 命中公共多租户托管/CDN 后缀或二级公共 TLD 时返回空串，避免过度放大绕行范围。
func extractAutoBypassParent(host string) string {
	h := normalizeAutoBypassHost(host)
	if h == "" || strings.HasPrefix(h, "*.") || net.ParseIP(h) != nil {
		return ""
	}
	labels := strings.Split(h, ".")
	if len(labels) < 3 {
		return ""
	}
	for _, lb := range labels {
		if lb == "" {
			return ""
		}
	}
	parent := strings.Join(labels[1:], ".")
	if isPublicMultiTenantOrTLD(parent) {
		return ""
	}
	return parent
}

func summarizeAutoBypassReason(err error, immediate bool) string {
	if !immediate {
		return "连续 3 次握手/首包被客户端中断（疑似证书固定）"
	}
	if err == nil {
		return "证书被客户端拒认"
	}
	msg := strings.TrimSpace(err.Error())
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "bad certificate"):
		return "bad certificate"
	case strings.Contains(lower, "unknown certificate authority"), strings.Contains(lower, "unknown ca"):
		return "unknown ca"
	case strings.Contains(lower, "certificate unknown"), strings.Contains(lower, "unknown certificate"):
		return "certificate unknown"
	case strings.Contains(lower, "certificate expired"), strings.Contains(lower, "expired certificate"):
		return "certificate expired"
	case strings.Contains(lower, "certificate revoked"), strings.Contains(lower, "revoked certificate"):
		return "certificate revoked"
	case strings.Contains(lower, "unsupported certificate"):
		return "unsupported certificate"
	case strings.Contains(lower, "certificate required"):
		return "certificate required"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF),
		strings.Contains(lower, "connection reset"), strings.Contains(lower, "forcibly closed"),
		strings.Contains(lower, "broken pipe"):
		return "TLS 握手后客户端立即断开（疑似拒认证书）"
	default:
		if len(msg) > 120 {
			msg = msg[:120]
		}
		return msg
	}
}

// lookupHostLocked 在指定设备下精确查一个 host。devID 为空时取「最近触发」的那条（不限设备）。
func (st *autoBypassStore) lookupHostLocked(devID, host string) (autoBypassKey, *autoBypassRecord, bool) {
	if devID != "" {
		k := autoBypassKey{DeviceID: devID, Host: host}
		rec, ok := st.entries[k]
		return k, rec, ok
	}
	var bestKey autoBypassKey
	var bestRec *autoBypassRecord
	for k, rec := range st.entries {
		if k.Host != host || rec == nil {
			continue
		}
		if bestRec == nil || rec.lastAt.Load() > bestRec.lastAt.Load() {
			bestKey, bestRec = k, rec
		}
	}
	return bestKey, bestRec, bestRec != nil
}

// findMatchingKeyLocked 先查精确域名，再逐级向上查 *.parent 通配符条目。
func (st *autoBypassStore) findMatchingKeyLocked(devID, h string) (autoBypassKey, *autoBypassRecord, bool) {
	if k, rec, ok := st.lookupHostLocked(devID, h); ok {
		return k, rec, true
	}
	if strings.HasPrefix(h, "*.") || net.ParseIP(h) != nil {
		return autoBypassKey{}, nil, false
	}
	if strings.ContainsRune(h, '.') {
		if k, rec, ok := st.lookupHostLocked(devID, "*."+h); ok {
			return k, rec, true
		}
	}
	cur := h
	for {
		dot := strings.IndexByte(cur, '.')
		if dot <= 0 || dot+1 >= len(cur) {
			return autoBypassKey{}, nil, false
		}
		parent := cur[dot+1:]
		if !strings.ContainsRune(parent, '.') {
			return autoBypassKey{}, nil, false
		}
		if k, rec, ok := st.lookupHostLocked(devID, "*."+parent); ok {
			return k, rec, true
		}
		cur = parent
	}
}

func (st *autoBypassStore) isForcedDecryptLocked(devID, host string) bool {
	if _, ok := st.forcedDecrypt[autoBypassKey{DeviceID: devID, Host: host}]; ok {
		return true
	}
	if devID != "" {
		if _, ok := st.forcedDecrypt[autoBypassKey{DeviceID: "", Host: host}]; ok {
			return true
		}
	}
	return false
}

func (st *autoBypassStore) markForcedDecryptLocked(key autoBypassKey, now time.Time) {
	if key.Host == "" {
		return
	}
	if _, exists := st.forcedDecrypt[key]; !exists && len(st.forcedDecrypt) >= autoBypassForcedCap {
		var oldestKey autoBypassKey
		var oldestAt time.Time
		first := true
		for k, at := range st.forcedDecrypt {
			if first || at.Before(oldestAt) {
				oldestKey, oldestAt, first = k, at, false
			}
		}
		if !first {
			delete(st.forcedDecrypt, oldestKey)
		}
	}
	st.forcedDecrypt[key] = now
}

// recordParentPromotionLocked 统计同一设备同一父域 60 秒内触发绕行的不同子域数量，
// 达到阈值时自动写入一条 *.parent 临时绕行规则，减少同族多子域逐个重试失败。
// 只在开关显式开启、且触发来源是明确的证书告警时调用：累计的子域天然都带证书拒认证据。
func (st *autoBypassStore) recordParentPromotionLocked(devID, h string, now time.Time) bool {
	parent := extractAutoBypassParent(h)
	if parent == "" {
		return false
	}
	wildcard := "*." + parent
	if st.isForcedDecryptLocked(devID, wildcard) {
		return false
	}
	wkey := autoBypassKey{DeviceID: devID, Host: wildcard}
	if we, exists := st.entries[wkey]; exists {
		we.lastAt.Store(now.UnixMilli())
		return false
	}
	if len(st.parentSubs) > autoBypassParentTrackerCap {
		for k, tr := range st.parentSubs {
			for sub, ts := range tr.subs {
				if now.Sub(ts) > autoBypassParentWindow {
					delete(tr.subs, sub)
				}
			}
			if len(tr.subs) == 0 {
				delete(st.parentSubs, k)
			}
		}
	}
	pkey := autoBypassKey{DeviceID: devID, Host: parent}
	tr := st.parentSubs[pkey]
	if tr == nil {
		tr = &parentSubTracker{subs: make(map[string]time.Time, 2)}
		st.parentSubs[pkey] = tr
	}
	for sub, ts := range tr.subs {
		if now.Sub(ts) > autoBypassParentWindow {
			delete(tr.subs, sub)
		}
	}
	tr.subs[h] = now
	if len(tr.subs) >= autoBypassParentPromoteThreshold {
		nowMs := now.UnixMilli()
		rec := &autoBypassRecord{
			deviceID:  devID,
			host:      wildcard,
			reason:    "同父域多子域拒认证书，已自动联动绕行",
			trigger:   AutoBypassTriggerParentWildcard,
			firstAt:   nowMs,
			expiresAt: now.Add(autoBypassTTL).UnixMilli(),
		}
		rec.lastAt.Store(nowMs)
		rec.hitCount.Store(int64(len(tr.subs)))
		st.putRecordLocked(wkey, rec)
		delete(st.parentSubs, pkey)
		return true
	}
	return false
}

// putRecordLocked 写入条目并在超限时淘汰最旧的一条（调用方必须持有写锁）。
func (st *autoBypassStore) putRecordLocked(key autoBypassKey, rec *autoBypassRecord) {
	if _, exists := st.entries[key]; !exists && len(st.entries) >= autoBypassMaxEntries {
		st.evictOldestLocked()
	}
	st.entries[key] = rec
}

// recordFailureDevice 记录一次「证书被判拒认」或「静默断连」的证据。
//
// immediate=true 表示读到明确的证书告警文本（bad certificate / unknown ca 等），第 1 次即写入临时绕行表；
// immediate=false 表示疑似证书固定的静默断连（无 TLS Alert），只在短窗内累计到阈值个独立波次时写入。
// 返回值 added 表示该 (设备,域名) 此刻是否已处于临时绕行表中；changed 表示是否新增了绕行条目或通配联动。
func (st *autoBypassStore) recordFailureDevice(devID, clientIP, host string, err error, immediate, promoteParent bool) (added, changed bool) {
	if st == nil {
		return false, false
	}
	h := normalizeAutoBypassHost(host)
	if h == "" {
		return false, false
	}

	st.mu.Lock()
	defer st.mu.Unlock()

	// 用户手动移出过的 (设备,域名) 本次运行期间强制尝试解密，不再自动拉回绕行表。
	if st.isForcedDecryptLocked(devID, h) {
		return false, false
	}

	now := st.now()
	nowMs := now.UnixMilli()
	key := autoBypassKey{DeviceID: devID, Host: h}

	if rec, ok := st.entries[key]; ok {
		if rec.expired(now) {
			delete(st.entries, key)
		} else {
			rec.lastAt.Store(nowMs)
			rec.hitCount.Add(1)
			if immediate {
				rec.reason = summarizeAutoBypassReason(err, true)
				rec.trigger = AutoBypassTriggerCertAlert
				delete(st.strikes, key)
			}
			promoted := false
			if promoteParent && immediate {
				promoted = st.recordParentPromotionLocked(devID, h, now)
			}
			return true, promoted
		}
	}

	st.pruneExpiredLocked(now)

	rec := &autoBypassRecord{
		deviceID:  devID,
		clientIP:  clientIP,
		host:      h,
		firstAt:   nowMs,
		expiresAt: now.Add(autoBypassTTL).UnixMilli(),
	}
	rec.lastAt.Store(nowMs)

	if immediate {
		rec.reason = summarizeAutoBypassReason(err, true)
		rec.trigger = AutoBypassTriggerCertAlert
		delete(st.strikes, key)
	} else {
		// 本次运行已成功解密（或收到过应用层明文字节）的域名全程免疫静默断连，
		// 避免后续预连接或连接池回收把正常业务域名误判为证书固定。
		if _, ok := st.successes[key]; ok {
			return false, false
		}
		times := make([]time.Time, 0, len(st.strikes[key])+1)
		for _, ts := range st.strikes[key] {
			if now.Sub(ts) <= autoBypassStrikeWindow {
				times = append(times, ts)
			}
		}
		// 1 秒内的多条并发 0 字节断连合并为同一波次，防止冷启动连接竞速瞬间攒满阈值。
		if len(times) > 0 && now.Sub(times[len(times)-1]) < autoBypassStrikeWaveGap {
			st.strikes[key] = times
			return false, false
		}
		times = append(times, now)
		if len(times) < autoBypassStrikeThreshold {
			st.strikes[key] = times
			return false, false
		}
		delete(st.strikes, key)
		rec.reason = summarizeAutoBypassReason(err, false)
		rec.trigger = AutoBypassTriggerSilentPin
	}
	rec.hitCount.Store(1)

	st.putRecordLocked(key, rec)
	if promoteParent && immediate {
		st.recordParentPromotionLocked(devID, h, now)
	}
	return true, true
}

// recordMITMSuccess 记录一次真正解密成功的证据，并清空该 (设备,域名) 的静默断连计次。
// 本次运行期间该键全程免疫静默断连误判。
func (st *autoBypassStore) recordMITMSuccess(devID, host string) {
	if st == nil {
		return
	}
	h := normalizeAutoBypassHost(host)
	if h == "" {
		return
	}
	key := autoBypassKey{DeviceID: devID, Host: h}
	now := st.now()

	// 热路径快速短路：已免疫且无挂起计次时无需写锁。
	st.mu.RLock()
	_, ok := st.successes[key]
	pending := len(st.strikes[key]) > 0
	st.mu.RUnlock()
	if ok && !pending {
		return
	}

	st.mu.Lock()
	if _, exists := st.successes[key]; !exists && len(st.successes) >= autoBypassSuccessCap {
		var oldestKey autoBypassKey
		var oldestAt time.Time
		first := true
		for k, at := range st.successes {
			if first || at.Before(oldestAt) {
				oldestKey, oldestAt, first = k, at, false
			}
		}
		if !first {
			delete(st.successes, oldestKey)
		}
	}
	st.successes[key] = now
	delete(st.strikes, key)
	st.mu.Unlock()
}

// pruneExpiredLocked 删除已过固定 TTL 的条目与过期的静默计次（调用方必须持有写锁）。
func (st *autoBypassStore) pruneExpiredLocked(now time.Time) {
	for k, rec := range st.entries {
		if rec.expired(now) {
			delete(st.entries, k)
		}
	}
	for k, times := range st.strikes {
		if len(times) == 0 {
			delete(st.strikes, k)
			continue
		}
		last := times[len(times)-1]
		if now.Sub(last) > autoBypassStrikeWindow {
			delete(st.strikes, k)
		}
	}
}

// evictOldestLocked 在表满时淘汰 LastAt 最旧的一条（调用方必须持有写锁）。
func (st *autoBypassStore) evictOldestLocked() {
	var oldest autoBypassKey
	var oldestAt int64 = 1<<63 - 1
	found := false
	for k, rec := range st.entries {
		if rec == nil {
			continue
		}
		if at := rec.lastAt.Load(); !found || at < oldestAt {
			oldestAt, oldest, found = at, k, true
		}
	}
	if found {
		delete(st.entries, oldest)
	}
}

// matchDevice 只读查询 (设备,域名) 是否命中临时绕行表（含 *.parent 通配符），不递增放行计数。
// 惰性过期：读路径只判定不删除，过期的条目按未命中处理，让下一次连接重新尝试 MITM。
func (st *autoBypassStore) matchDevice(devID, host string) (AutoBypassEntry, bool) {
	if st == nil {
		return AutoBypassEntry{}, false
	}
	h := normalizeAutoBypassHost(host)
	if h == "" {
		return AutoBypassEntry{}, false
	}
	now := st.now()
	st.mu.RLock()
	_, rec, ok := st.findMatchingKeyLocked(devID, h)
	if !ok || rec.expired(now) {
		st.mu.RUnlock()
		return AutoBypassEntry{}, false
	}
	entry := rec.toEntry()
	st.mu.RUnlock()
	return entry, true
}

// isAutoBypassedDevice 检查 (设备,域名) 是否命中临时绕行表；命中时递增放行计数与最近时间。
// 计数走 atomic，读路径只持 RLock；过期条目按未命中处理（由写路径顺手清理）。
func (st *autoBypassStore) isAutoBypassedDevice(devID, host string) (AutoBypassEntry, bool) {
	if st == nil {
		return AutoBypassEntry{}, false
	}
	h := normalizeAutoBypassHost(host)
	if h == "" {
		return AutoBypassEntry{}, false
	}
	now := st.now()
	nowMs := now.UnixMilli()
	st.mu.RLock()
	_, rec, ok := st.findMatchingKeyLocked(devID, h)
	if !ok || rec.expired(now) {
		st.mu.RUnlock()
		return AutoBypassEntry{}, false
	}
	rec.bypassCount.Add(1)
	rec.lastAt.Store(nowMs)
	entry := rec.toEntry()
	st.mu.RUnlock()
	return entry, true
}

// AutoBypassList 按 LastAt 倒序返回当前临时绕行表快照。
func (st *autoBypassStore) AutoBypassList() []AutoBypassEntry {
	if st == nil {
		return []AutoBypassEntry{}
	}
	st.mu.RLock()
	now := st.now()
	out := make([]AutoBypassEntry, 0, len(st.entries))
	for _, rec := range st.entries {
		if rec.expired(now) {
			continue
		}
		out = append(out, rec.toEntry())
	}
	st.mu.RUnlock()

	sort.Slice(out, func(i, j int) bool {
		if out[i].LastAt != out[j].LastAt {
			return out[i].LastAt > out[j].LastAt
		}
		if out[i].Host != out[j].Host {
			return out[i].Host < out[j].Host
		}
		return out[i].DeviceID < out[j].DeviceID
	})
	return out
}

// purgeHostStateLocked 清掉该键的失败计次以及作为父域时的联动状态（保留已证明的成功解密免疫）。
func (st *autoBypassStore) purgeHostStateLocked(key autoBypassKey) {
	delete(st.strikes, key)
	if strings.HasPrefix(key.Host, "*.") {
		delete(st.parentSubs, autoBypassKey{DeviceID: key.DeviceID, Host: strings.TrimPrefix(key.Host, "*.")})
	}
}

// removeDevice 精确移除 (设备,域名) 的临时绕行记录。
// devID 为空表示移除该域名在**所有设备**上的精确条目；markForced 为 true 时写入本次运行强制解密保护。
func (st *autoBypassStore) removeDevice(devID, host string, markForced bool) bool {
	if st == nil {
		return false
	}
	h := normalizeAutoBypassHost(host)
	if h == "" {
		return false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	removed := false
	if devID != "" {
		key := autoBypassKey{DeviceID: devID, Host: h}
		_, ok := st.entries[key]
		delete(st.entries, key)
		st.purgeHostStateLocked(key)
		if markForced && ok {
			st.markForcedDecryptLocked(key, now)
		} else if !markForced {
			delete(st.forcedDecrypt, key)
		}
		removed = ok
		return removed
	}
	for k := range st.entries {
		if k.Host != h {
			continue
		}
		delete(st.entries, k)
		st.purgeHostStateLocked(k)
		if markForced {
			st.markForcedDecryptLocked(k, now)
		} else {
			delete(st.forcedDecrypt, k)
		}
		removed = true
	}
	if markForced && removed {
		st.markForcedDecryptLocked(autoBypassKey{DeviceID: "", Host: h}, now)
	} else if !markForced {
		for k := range st.forcedDecrypt {
			if k.Host == h {
				delete(st.forcedDecrypt, k)
			}
		}
	}
	// 没有条目也要清计次，避免「移出后立刻又被同一批失败拉回表」。
	for k := range st.strikes {
		if k.Host == h {
			delete(st.strikes, k)
		}
	}
	return removed
}

// removeMatchingDevice 移除 (设备,域名) 的精确项以及命中的 *.parent 通配符条目，
// 确保前端传具体域名点击「移出临时绕行」后立即恢复 MITM。
// markForced 为 true 时同步记入本次运行强制解密保护，转永久绕行路径传 false。
func (st *autoBypassStore) removeMatchingDevice(devID, host string, markForced bool) (removedHost string, ok bool) {
	if st == nil {
		return "", false
	}
	h := normalizeAutoBypassHost(host)
	if h == "" {
		return "", false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	exact := autoBypassKey{DeviceID: devID, Host: h}
	if devID == "" {
		for k := range st.entries {
			if k.Host == h {
				delete(st.entries, k)
				st.purgeHostStateLocked(k)
				if markForced {
					st.markForcedDecryptLocked(k, now)
				} else {
					delete(st.forcedDecrypt, k)
				}
				if !ok {
					removedHost = h
					ok = true
				}
			}
		}
	} else if _, exists := st.entries[exact]; exists {
		delete(st.entries, exact)
		st.purgeHostStateLocked(exact)
		if markForced {
			st.markForcedDecryptLocked(exact, now)
		} else {
			delete(st.forcedDecrypt, exact)
		}
		removedHost = h
		ok = true
	}
	for i := 0; i < 8; i++ {
		k, _, hit := st.findMatchingKeyLocked(devID, h)
		if !hit {
			break
		}
		delete(st.entries, k)
		st.purgeHostStateLocked(k)
		if markForced {
			st.markForcedDecryptLocked(k, now)
		} else {
			delete(st.forcedDecrypt, k)
		}
		if !ok {
			removedHost = k.Host
			ok = true
		}
	}
	if ok && markForced {
		st.markForcedDecryptLocked(exact, now)
	} else if !markForced {
		delete(st.forcedDecrypt, exact)
		if devID == "" {
			for k := range st.forcedDecrypt {
				if k.Host == h {
					delete(st.forcedDecrypt, k)
				}
			}
		}
	}
	if !ok {
		st.purgeHostStateLocked(exact)
	}
	return removedHost, ok
}

// removeByHost 移除该域名在所有设备上的临时绕行条目，返回移除条数。
func (st *autoBypassStore) removeByHost(host string, markForced bool) int {
	if st == nil {
		return 0
	}
	h := normalizeAutoBypassHost(host)
	if h == "" {
		return 0
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	n := 0
	for k := range st.entries {
		if k.Host != h {
			continue
		}
		delete(st.entries, k)
		st.purgeHostStateLocked(k)
		if markForced {
			st.markForcedDecryptLocked(k, now)
		} else {
			delete(st.forcedDecrypt, k)
		}
		n++
	}
	if markForced && n > 0 {
		st.markForcedDecryptLocked(autoBypassKey{DeviceID: "", Host: h}, now)
	} else if !markForced {
		for k := range st.forcedDecrypt {
			if k.Host == h {
				delete(st.forcedDecrypt, k)
			}
		}
	}
	for k := range st.strikes {
		if k.Host == h {
			delete(st.strikes, k)
		}
	}
	return n
}

// ClearAutoBypass 清空全部临时绕行记录、失败计次、父域联动与强制解密保护，返回清除的绕行条数。
// 保留已证实的成功解密免疫记录，避免关闭再开启开关后对正常域名重新误伤。
func (st *autoBypassStore) ClearAutoBypass() int {
	if st == nil {
		return 0
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	n := len(st.entries)
	st.entries = make(map[autoBypassKey]*autoBypassRecord)
	st.strikes = make(map[autoBypassKey][]time.Time)
	st.forcedDecrypt = make(map[autoBypassKey]time.Time)
	st.parentSubs = make(map[autoBypassKey]*parentSubTracker)
	return n
}

// migrateDeviceID 把设备升级（ip:<ip> → mac:<mac>）时已登记的条目与计次一起搬过去，
// 否则换 IP 后临时绕行会「凭空消失」，用户会看到刚绕开的域名又开始反复握手失败。
func (st *autoBypassStore) migrateDeviceID(oldID, newID string) {
	if st == nil || oldID == "" || newID == "" || oldID == newID {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()

	for k, rec := range st.entries {
		if k.DeviceID != oldID {
			continue
		}
		nk := autoBypassKey{DeviceID: newID, Host: k.Host}
		if ex := st.entries[nk]; ex != nil {
			ex.hitCount.Add(rec.hitCount.Load())
			ex.bypassCount.Add(rec.bypassCount.Load())
			if rec.lastAt.Load() > ex.lastAt.Load() {
				ex.lastAt.Store(rec.lastAt.Load())
			}
			if rec.expiresAt > ex.expiresAt {
				ex.expiresAt = rec.expiresAt
			}
		} else {
			rec.deviceID = newID
			st.entries[nk] = rec
		}
		delete(st.entries, k)
	}
	for k, v := range st.strikes {
		if k.DeviceID != oldID {
			continue
		}
		nk := autoBypassKey{DeviceID: newID, Host: k.Host}
		st.strikes[nk] = append(st.strikes[nk], v...)
		delete(st.strikes, k)
	}
	for k, v := range st.successes {
		if k.DeviceID != oldID {
			continue
		}
		nk := autoBypassKey{DeviceID: newID, Host: k.Host}
		if ex, ok := st.successes[nk]; !ok || v.After(ex) {
			st.successes[nk] = v
		}
		delete(st.successes, k)
	}
	for k, v := range st.forcedDecrypt {
		if k.DeviceID != oldID {
			continue
		}
		nk := autoBypassKey{DeviceID: newID, Host: k.Host}
		if ex, ok := st.forcedDecrypt[nk]; !ok || v.After(ex) {
			st.forcedDecrypt[nk] = v
		}
		delete(st.forcedDecrypt, k)
	}
	for k, v := range st.parentSubs {
		if k.DeviceID != oldID {
			continue
		}
		nk := autoBypassKey{DeviceID: newID, Host: k.Host}
		if ex := st.parentSubs[nk]; ex != nil && v != nil {
			if ex.subs == nil {
				ex.subs = make(map[string]time.Time)
			}
			for sub, ts := range v.subs {
				if cur, ok := ex.subs[sub]; !ok || ts.After(cur) {
					ex.subs[sub] = ts
				}
			}
		} else {
			st.parentSubs[nk] = v
		}
		delete(st.parentSubs, k)
	}
}

// ---- 旧 host-only 包装（proxy.go 里的导出方法与既有测试仍按域名调用）----
// devID 传空串表示「不限设备」，避免为旧签名再复制一套实现。

// RecordTLSFailure 是 host-only 兼容包装（不按设备过滤，且不启用父域联动）。
func (st *autoBypassStore) RecordTLSFailure(host string, err error, immediate bool) bool {
	added, _ := st.recordFailureDevice("", "", host, err, immediate, false)
	return added
}

// MatchAutoBypass 是 host-only 兼容包装。
func (st *autoBypassStore) MatchAutoBypass(host string) (AutoBypassEntry, bool) {
	return st.matchDevice("", host)
}

// IsAutoBypassed 是 host-only 兼容包装。
func (st *autoBypassStore) IsAutoBypassed(host string) (AutoBypassEntry, bool) {
	return st.isAutoBypassedDevice("", host)
}

// RemoveAutoBypass 是 host-only 兼容包装（精确移除，支持直接传 *.parent）。
func (st *autoBypassStore) RemoveAutoBypass(host string) bool {
	return st.removeDevice("", host, true)
}

// RemoveAutoBypassMatching 是 host-only 兼容包装。
func (st *autoBypassStore) RemoveAutoBypassMatching(host string) (string, bool) {
	return st.removeMatchingDevice("", host, true)
}

// readErrConn 包装 net.Conn 以捕获首次读取错误及累计读取的应用层字节数。
// 客户端发过任意解密后的应用层字节（如 H2 Preface / SETTINGS 或部分 HTTP 请求）
// 即说明证书校验已通过，不得再因无完整请求而误判为静默证书固定。
type readErrConn struct {
	net.Conn
	mu        sync.Mutex
	firstErr  error
	bytesRead atomic.Int64
}

func (c *readErrConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.bytesRead.Add(int64(n))
	}
	if err != nil {
		c.mu.Lock()
		if c.firstErr == nil {
			c.firstErr = err
		}
		c.mu.Unlock()
	}
	return n, err
}

func (c *readErrConn) FirstReadErr() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.firstErr
}

func (c *readErrConn) BytesRead() int64 {
	return c.bytesRead.Load()
}
