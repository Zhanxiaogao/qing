package proxy

// AI 调试端口 + 调试会话 + 请求来源判定
//
// 用户要的是「每个请求都能说清是谁发的」。代理层能拿到的客观信号只有两个：
// ① 连接从哪个端口进来 —— 独立 AI 调试端口进来的流量必然是 AI 操控的（最精确）；
// ② 时间窗 —— AI 无法改手机代理时，用「调试会话」声明「这段时间我在操控这台设备」。
// 再加上 qing 自己发出的请求（replay）天然可标，就凑齐三档来源：
//
// user 空串（历史数据一致，不新增 JSON 字段）
// ai-local AI 自己发出的（Replay 等）
// ai-driven AI 操控设备期间的流量（AI 端口 / 调试会话）
//
// AI 独立规则只作用于后两档（见 aiOriginOK）。

import (
	"errors"
	"net"
	"net/http"
	"qing/core/internal/sysnet"
	"strings"
	"sync"
	"time"
)

// AISession 是一段「AI 正在操控某台设备」的时间窗。
type AISession struct {
	ID        string    `json:"id"`
	DeviceID  string    `json:"deviceId"`
	Note      string    `json:"note,omitempty"`
	StartedAt time.Time `json:"startedAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

const aiSessionDefaultTTL = 30 * time.Minute

// ---- AI 调试端口 ----

// originListener 记录「哪些连接来自 AI 调试端口」，用于判定 ai-driven。
// 用 RemoteAddr 作为键：Flow.ClientAddr 就是它，逐连接精确，不受端口复用影响。
type originListener struct {
	net.Listener
	s *Server
}

func (l *originListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	addr := c.RemoteAddr().String()
	l.s.aiConns.Store(addr, struct{}{})
	l.s.aiConnN.Add(1)
	return &originConn{Conn: c, s: l.s, addr: addr}, nil
}

type originConn struct {
	net.Conn
	s    *Server
	addr string
	once sync.Once
}

func (c *originConn) Close() error {
	c.once.Do(func() {
		c.s.aiConns.Delete(c.addr)
		c.s.aiConnN.Add(-1)
	})
	return c.Conn.Close()
}

// StartAIProxy 在 addr 上启动 AI 专用监听（可为空 addr = 不启动）。
func (s *Server) StartAIProxy(addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		s.StopAIProxy()
		return nil
	}
	s.aiPortMu.Lock()
	if s.aiLn != nil && s.aiAddr == addr {
		s.aiPortMu.Unlock()
		return nil
	}
	s.aiPortMu.Unlock()
	s.StopAIProxy()

	ln, err := sysnet.ListenTCP(addr)
	if err != nil {
		return err
	}
	mux := newProtoMuxListener(&originListener{Listener: ln, s: s}, s.socksAcceptorFn())
	srv := newProxyHTTPServer(http.HandlerFunc(s.handle))

	s.aiPortMu.Lock()
	s.aiLn = mux
	s.aiAddr = addr
	s.aiPortMu.Unlock()

	go func() {
		_ = srv.Serve(mux)
		s.aiPortMu.Lock()
		if s.aiLn == mux {
			s.aiLn = nil
			s.aiAddr = ""
		}
		s.aiPortMu.Unlock()
	}()
	return nil
}

// StopAIProxy 关闭 AI 专用监听（不影响主端口）。
func (s *Server) StopAIProxy() {
	s.aiPortMu.Lock()
	ln := s.aiLn
	s.aiLn = nil
	s.aiAddr = ""
	s.aiPortMu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
}

// AIProxyAddr 返回当前 AI 监听地址（空 = 未启用）。
func (s *Server) AIProxyAddr() string {
	s.aiPortMu.Lock()
	defer s.aiPortMu.Unlock()
	return s.aiAddr
}

// ---- 调试会话 ----

// BeginAISession 声明「从现在起 AI 在操控这台设备」。
func (s *Server) BeginAISession(deviceRef, note string, ttlSec int) (*AISession, error) {
	id := s.ResolveDeviceRef(deviceRef)
	if id == "" {
		return nil, errors.New("没找到这台设备；可用 list_devices 查看当前识别到的设备")
	}
	if ttlSec <= 0 {
		ttlSec = int(aiSessionDefaultTTL / time.Second)
	}
	if ttlSec > 12*3600 {
		ttlSec = 12 * 3600
	}
	now := time.Now()
	sess := &AISession{
		ID:        "ais-" + strings.ReplaceAll(now.Format("20060102150405.000000"), ".", ""),
		DeviceID:  id,
		Note:      strings.TrimSpace(note),
		StartedAt: now,
		ExpiresAt: now.Add(time.Duration(ttlSec) * time.Second),
	}
	s.aiSessMu.Lock()
	if _, exists := s.aiSessions[sess.ID]; !exists {
		s.aiSessN.Add(1)
	}
	s.aiSessions[sess.ID] = sess
	s.aiSessMu.Unlock()
	return sess, nil
}

// EndAISession 结束一个调试会话。
func (s *Server) EndAISession(id string) bool {
	s.aiSessMu.Lock()
	defer s.aiSessMu.Unlock()
	if _, ok := s.aiSessions[id]; !ok {
		return false
	}
	delete(s.aiSessions, id)
	s.aiSessN.Add(-1)
	return true
}

// ActiveAISessions 返回未过期的会话（顺手清理过期项）。
func (s *Server) ActiveAISessions() []*AISession {
	now := time.Now()
	s.aiSessMu.Lock()
	defer s.aiSessMu.Unlock()
	out := make([]*AISession, 0, len(s.aiSessions))
	for id, it := range s.aiSessions {
		if now.After(it.ExpiresAt) {
			delete(s.aiSessions, id)
			if s.aiSessN.Load() > 0 {
				s.aiSessN.Add(-1)
			}
			continue
		}
		cp := *it
		out = append(out, &cp)
	}
	return out
}

func (s *Server) sessionForDevice(deviceID string) *AISession {
	if deviceID == "" {
		return nil
	}
	now := time.Now()
	// 每条请求都会走到这里 ⇒ 只用读锁；过期项留给 ActiveAISessions / Begin 去清。
	s.aiSessMu.RLock()
	defer s.aiSessMu.RUnlock()
	for _, it := range s.aiSessions {
		if now.After(it.ExpiresAt) {
			continue
		}
		if it.DeviceID == deviceID {
			cp := *it
			return &cp
		}
	}
	return nil
}

// ---- 来源判定 ----

// ensureOrigin 在规则匹配之前把来源补上（只在为空时写，Replay 已预设 ai-local）。
func (s *Server) ensureOrigin(f *Flow) {
	if f == nil || f.Origin != "" {
		return
	}
	// 默认配置（AI 主开关关、没有 AI 调试端口连接、没有调试会话）下直接返回：
	// 不登记设备、不读 ARP、不写 devices.json，保证「AI 关闭 = 历史行为」。
	if !s.AIEnabled() && s.aiConnN.Load() == 0 && s.aiSessN.Load() == 0 {
		return
	}
	if f.ClientAddr != "" {
		if _, ok := s.aiConns.Load(f.ClientAddr); ok {
			f.Origin = AIOriginDriven
			return
		}
	}
	if sess := s.sessionForDevice(s.DeviceIDOfIP(f.ClientIP)); sess != nil {
		f.Origin = AIOriginDriven
		if f.AISession == "" {
			f.AISession = sess.ID
		}
	}
}

// AIOriginOfAddr 供没有 Flow 的路径使用（只看端口来源）。
func (s *Server) AIOriginOfAddr(addr string) string {
	if addr != "" {
		if _, ok := s.aiConns.Load(addr); ok {
			return AIOriginDriven
		}
	}
	return ""
}
