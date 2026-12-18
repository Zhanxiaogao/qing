package proxy

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// SnapshotWS 增量导出 ws 消息（供 uisrv 跨包调用；wsSession 本身不导出）。
func (f *Flow) SnapshotWS(after int) (msgs []wsMessage, open bool, total, dropped int) {
	if f == nil || f.WS == nil {
		return nil, false, 0, 0
	}
	return f.WS.snapshot(after)
}

// WSMessageBySeq 取一条 ws 消息的完整记录（全文端点 /api/flow/{id}/wsmsg 用）。
func (f *Flow) WSMessageBySeq(seq int) (wsMessage, bool) {
	if f == nil || f.WS == nil {
		return wsMessage{}, false
	}
	s := f.WS
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.findLocked(seq); m != nil {
		return *m, true
	}
	return wsMessage{}, false
}

// ===========================================================================
// （A17）：供 uisrv 跨包调用的接口。
//
// 在 qing 里的等价物。放在这里而不是 uisrv，是因为所有状态都在 wsSession 上，
// 让 uisrv 直接摸 wsSession 会把并发假设泄漏到两个包里。
// ===========================================================================

// WSHoldConfig 挂起配置（界面侧）。
type WSHoldConfig struct {
	On        bool   `json:"on"`
	Up        bool   `json:"up"`
	Down      bool   `json:"down"`
	Pattern   string `json:"pattern"`
	TimeoutMs int    `json:"timeoutMs"`
}

// WSHoldView 一条挂起项（给界面渲染 + 定位动作）。
type WSHoldView struct {
	ID       int    `json:"id"`
	Seq      int    `json:"seq"`
	Dir      string `json:"dir"`
	Kind     string `json:"kind"`
	Opcode   int    `json:"opcode"`
	Size     int    `json:"size"`
	Text     string `json:"text"`
	RawB64   string `json:"rawB64,omitempty"`
	Trunc    bool   `json:"trunc,omitempty"`
	Deadline int64  `json:"deadline"`
}

// WSHoldCmd 界面对挂起项的动作。
type WSHoldCmd struct {
	ID     int    `json:"id"`
	Action string `json:"action"` // "allow" | "drop" | "modify"
	Text   string `json:"text,omitempty"`
	B64    string `json:"b64,omitempty"`
	Opcode int    `json:"opcode,omitempty"`
}

// WSSendCmd 界面的「主动发送」。
type WSSendCmd struct {
	Dir  string `json:"dir"`  // "up" | "down"
	Kind string `json:"kind"` // "text" | "binary"
	Text string `json:"text,omitempty"`
	B64  string `json:"b64,omitempty"`
}

// SetWSHold 更新挂起配置。Pattern 非法时返回错误**且不改动任何状态**
// （与 A9 过滤表达式的 fail closed 同口径：宁可拒绝，也不要留下半生效的配置）。
func (f *Flow) SetWSHold(c WSHoldConfig) error {
	if f == nil || f.WS == nil {
		return errors.New("不是 WebSocket 会话")
	}
	var re *regexp.Regexp
	if strings.TrimSpace(c.Pattern) != "" {
		var err error
		re, err = regexp.Compile(c.Pattern)
		if err != nil {
			return fmt.Errorf("正则表达式非法：%v", err)
		}
	}
	to := defaultWSHoldTimeout
	if c.TimeoutMs > 0 {
		if c.TimeoutMs < 1000 {
			c.TimeoutMs = 1000
		}
		to = time.Duration(c.TimeoutMs) * time.Millisecond
	}
	s := f.WS
	s.mu.Lock()
	s.holdOn, s.holdUp, s.holdDown = c.On, c.Up, c.Down
	s.holdPat, s.holdRE, s.holdTimeout = c.Pattern, re, to
	s.mu.Unlock()
	return nil
}

// WSHoldState 读回挂起配置（界面初始化用）。
func (f *Flow) WSHoldState() WSHoldConfig {
	if f == nil || f.WS == nil {
		return WSHoldConfig{}
	}
	s := f.WS
	s.mu.Lock()
	defer s.mu.Unlock()
	return WSHoldConfig{
		On: s.holdOn, Up: s.holdUp, Down: s.holdDown,
		Pattern: s.holdPat, TimeoutMs: int(s.holdTimeoutOfLocked() / time.Millisecond),
	}
}

// WSHolds 当前挂起项（界面轮询 /api/flow/{id}/ws 时一并返回）。
func (f *Flow) WSHolds() []WSHoldView {
	if f == nil || f.WS == nil {
		return nil
	}
	s := f.WS
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]WSHoldView, 0, len(s.holds))
	for _, h := range s.holds {
		// 挂起卡只显示预览；完整正文在挂起项的 Content 里（放行/改写用）。
		txt := wsPreview(h.Content)
		var rawB64 string
		if h.Kind == "binary" && len(h.Content) > 0 {
			preview := h.Content
			if len(preview) > wsPreviewMax {
				preview = preview[:wsPreviewMax]
			}
			rawB64 = base64.StdEncoding.EncodeToString(preview)
		}
		out = append(out, WSHoldView{
			ID: h.ID, Seq: h.Seq, Dir: h.Dir, Kind: h.Kind, Opcode: h.Opcode,
			Size: h.Size, Text: txt, RawB64: rawB64, Trunc: len(h.Content) > wsPreviewMax, Deadline: h.deadline,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ResolveWSHold 投递界面动作。返回 false = 该挂起项已不存在（多半已超时自动放行），
// 界面必须如实提示，不能假装成功。
func (f *Flow) ResolveWSHold(c WSHoldCmd) (bool, error) {
	if f == nil || f.WS == nil {
		return false, errors.New("不是 WebSocket 会话")
	}
	act := wsHoldAction{}
	switch strings.ToLower(strings.TrimSpace(c.Action)) {
	case "drop":
		act.Drop = true
	case "modify":
		act.Modify = true
		b, err := decodeWSBody(c.Text, c.B64)
		if err != nil {
			return false, err
		}
		act.Content = b
		act.Opcode = c.Opcode
	case "allow", "":
		// 放行且不改动 → 中继原样转发收到的帧字节
	default:
		return false, fmt.Errorf("未知动作 %q（可用：allow / drop / modify）", c.Action)
	}
	return f.WS.resolveHold(c.ID, act), nil
}

// 方向语义：dir="up" 是**冒充客户端**发给服务端（按 RFC 6455 必须加掩码），
// dir="down" 是冒充服务端发给客户端（必须不加掩码）。加错方向对端会直接断连，
// 所以掩码由这里按方向决定，调用方无从传错。
func (f *Flow) SendWS(c WSSendCmd) (int, error) {
	if f == nil || f.WS == nil {
		return -1, errors.New("不是 WebSocket 会话")
	}
	s := f.WS
	s.mu.Lock()
	toServer, toClient, open := s.toServer, s.toClient, s.open
	s.mu.Unlock()
	if !open {
		return -1, errors.New("该 WebSocket 连接已关闭，无法发送")
	}
	var dst *wsSink
	var dir string
	masked := false
	switch strings.ToLower(strings.TrimSpace(c.Dir)) {
	case "up":
		dst, dir, masked = toServer, "up", true
	case "down":
		dst, dir = toClient, "down"
	default:
		return -1, fmt.Errorf("方向只能是 up 或 down，收到 %q", c.Dir)
	}
	if dst == nil {
		return -1, errors.New("该方向的写出口尚未就绪")
	}
	body, err := decodeWSBody(c.Text, c.B64)
	if err != nil {
		return -1, err
	}
	op := wsOpText
	if strings.EqualFold(strings.TrimSpace(c.Kind), "binary") {
		op = wsOpBinary
	}
	// 刷新：我们发的载荷一律明文（RSV1=0）。RFC 7692 §7.2 允许在协商了
	// 压缩扩展之后**逐条**选择不压缩，所以即使对端开了 deflate 也合法。
	var buf bytes.Buffer
	(&wsFragmentizer{}).emit(&buf, op, body, masked)
	if _, err := dst.Write(buf.Bytes()); err != nil {
		return -1, fmt.Errorf("发送失败：%v", err)
	}
	seq := s.add(wsMessage{
		Dir: dir, Kind: wsMessageKind(op), Opcode: op, Size: len(body),
		Ts: time.Now().UnixMilli(), Injected: true, Editable: true,
	}, body)
	return seq, nil
}

// WSState 会话级的补充状态（界面用来解释"为什么这条消息不能改"）。
type WSState struct {
	Open       bool         `json:"open"`
	Deflate    bool         `json:"deflate"`
	OpaqueUp   bool         `json:"opaqueUp"`
	OpaqueDown bool         `json:"opaqueDown"`
	Hold       WSHoldConfig `json:"hold"`
}

func (f *Flow) WSState() WSState {
	if f == nil || f.WS == nil {
		return WSState{}
	}
	s := f.WS
	s.mu.Lock()
	defer s.mu.Unlock()
	return WSState{
		Open: s.open, Deflate: s.deflate.Enabled,
		OpaqueUp: s.opaqueUp, OpaqueDown: s.opaqueDown,
		Hold: WSHoldConfig{
			On: s.holdOn, Up: s.holdUp, Down: s.holdDown,
			Pattern: s.holdPat, TimeoutMs: int(s.holdTimeoutOfLocked() / time.Millisecond),
		},
	}
}

// decodeWSBody 二选一取正文：b64 优先（二进制安全），否则用 text。
func decodeWSBody(text, b64 string) ([]byte, error) {
	if strings.TrimSpace(b64) != "" {
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
		if err != nil {
			return nil, fmt.Errorf("base64 正文解码失败：%v", err)
		}
		return b, nil
	}
	return []byte(text), nil
}
