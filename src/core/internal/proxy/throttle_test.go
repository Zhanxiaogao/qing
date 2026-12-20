package proxy

// 网速限制的语义测试。
//
// 这组测试锁的是**最容易在后续改动里被悄悄改坏**的五件事：
// ① 10 个内置预设的带宽/延迟/丢包参数保持稳定且顺序一致；
// 对着薄改数值，用户感知是「限速不准」；
// ② 落盘 → 载入 能完整往返，且 index 越界时被夹住（否则前端拿到越界下标会崩）；
// ③ 总开关关 / 无规则 / 域名不匹配 时**不得**包装连接（不能白白拖慢用户流量）；
// ④ 丢包是**每请求一次**；离线 = 丢包 100% ⇒ 每个请求必失败；
// ⑤ 延迟只在**读到数据**时才付，读到 0 字节不付（否则一次小响应会被多次空读放大 6 倍）。

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/time/rate"
	"qing/core/internal/testutil"
)

func TestThrottlePresets_Builtins(t *testing.T) {
	// 10 个内置网络限速预设（含「离线（无响应）」与「离线（断开）」）。
	if len(ThrottlePresets) != 10 {
		t.Fatalf("预设必须恰好 10 个，实际 %d", len(ThrottlePresets))
	}
	wantOrder := []string{ThrottleOffline, ThrottleOfflineDrop, ThrottleBad, ThrottleSlow, ThrottleFast,
		Throttle2G, Throttle3G, Throttle4G, Throttle5G, ThrottleWiFi}
	for i, m := range wantOrder {
		if ThrottlePresets[i].Mode != m {
			t.Fatalf("第 %d 个预设应为 %s，实际 %s", i+1, m, ThrottlePresets[i].Mode)
		}
	}
	// 两个离线的显示名就是行为说明（下拉直接用它渲染），改错会让用户误解
	if ThrottlePresets[0].Name != "离线（无响应）" || ThrottlePresets[1].Name != "离线（断开）" {
		t.Fatalf("离线预设名不对：%q / %q", ThrottlePresets[0].Name, ThrottlePresets[1].Name)
	}
	type row struct {
		mode             string
		upMin, upMax     float64
		downMin, downMax float64
		latency          int
		loss             float64
	}
	rows := []row{
		{ThrottleOffline, 0, 0, 0, 0, 0, 1},
		{ThrottleOfflineDrop, 0, 0, 0, 0, 0, 1}, // qing 扩展：数值同离线
		{ThrottleBad, 0, 1000, 0, 1000, 1000, 0.10},
		{ThrottleSlow, 1000, 5000, 1000, 5000, 100, 0},
		{ThrottleFast, 5000, 20000, 5000, 20000, 30, 0},
		{Throttle2G, 0, 240, 0, 200, 1200, 0.025},
		{Throttle3G, 0, 780, 0, 330, 400, 0},
		{Throttle4G, 30000, 50000, 5000, 10000, 50, 0},
		{Throttle5G, 40000, 70000, 7000, 15000, 0, 0},
		{ThrottleWiFi, 25000, 40000, 15000, 30000, 0, 0},
	}
	for _, r := range rows {
		p, ok := ThrottlePresetOf(r.mode)
		if !ok {
			t.Fatalf("缺少预设 %s", r.mode)
		}
		if p.Up.MinKbps != r.upMin || p.Up.MaxKbps != r.upMax ||
			p.Down.MinKbps != r.downMin || p.Down.MaxKbps != r.downMax ||
			p.Up.LatencyMs != r.latency || p.Down.LatencyMs != r.latency ||
			p.Up.Loss != r.loss || p.Down.Loss != r.loss {
			t.Fatalf("预设 %s 数值不对：up=%+v down=%+v，期望 up=[%v~%v] down=[%v~%v] 延迟=%d 丢包=%v",
				r.mode, p.Up, p.Down, r.upMin, r.upMax, r.downMin, r.downMax, r.latency, r.loss)
		}
	}
}

func TestThrottleProfile_CustomSpecsWin(t *testing.T) {
	p := ThrottleProfile{Mode: ThrottleCustom,
		Up:   ThrottleSpec{MinKbps: 2000, MaxKbps: 5000, LatencyMs: 300, Loss: 0.01},
		Down: ThrottleSpec{MinKbps: 10000, MaxKbps: 20000, LatencyMs: 50, Loss: 0}}
	up, down := p.ThrottleSpecs()
	if up.MaxKbps != 5000 || down.MaxKbps != 20000 || up.LatencyMs != 300 {
		t.Fatalf("自定义模式必须用自己的参数，实际 up=%+v down=%+v", up, down)
	}
	// 预设模式即使带了自定义字段也必须以预置表为准（防止配置漂移）
	pre := ThrottleProfile{Mode: ThrottleBad,
		Up: ThrottleSpec{MaxKbps: 999999}}
	up2, _ := pre.ThrottleSpecs()
	if up2.MaxKbps != 1000 {
		t.Fatalf("预设模式必须用内置值，实际 %+v", up2)
	}
}

func TestThrottleConfig_PersistRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "throttle.json")
	s := &Server{}
	s.SetThrottleFilePathForTest(path)

	in := &ThrottleConfig{Enabled: true, Index: 1, Profiles: []ThrottleProfile{
		{ID: "a", Name: "甲", Host: "example.com", Mode: ThrottleBad},
		{ID: "b", Name: "乙", Host: "*.test.com", Mode: ThrottleCustom,
			Up: ThrottleSpec{MinKbps: 100, MaxKbps: 200, LatencyMs: 10, Loss: 0.5}},
	}}
	s.SetThrottleConfig(in)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("配置文件应已落盘：%v", err)
	}

	s2 := &Server{}
	s2.SetThrottleFilePathForTest(path)
	c := s2.LoadThrottleConfig()
	if !c.Enabled || len(c.Profiles) != 2 || c.Index != 1 {
		t.Fatalf("往返后配置不符：%+v", c)
	}
	if c.Profiles[1].Up.Loss != 0.5 || c.Profiles[1].Mode != ThrottleCustom {
		t.Fatalf("自定义参数未能往返：%+v", c.Profiles[1])
	}

	// index 越界必须被夹住，否则前端拿到越界下标会崩
	s2.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 99, Profiles: []ThrottleProfile{{ID: "x", Host: "a", Mode: ThrottleBad}}})
	if got := s2.ThrottleConfig().Index; got != 0 {
		t.Fatalf("越界 index 应夹到 0，实际 %d", got)
	}
	// 空列表 ⇒ index = -1（无生效规则）
	s2.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 3, Profiles: nil})
	if got := s2.ThrottleConfig().Index; got != -1 {
		t.Fatalf("空规则列表 index 应为 -1，实际 %d", got)
	}
}

func TestWrapThrottle_OnlyWhenActiveAndMatched(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	s := &Server{}
	// 未初始化 ⇒ 不包装
	if got := s.wrapThrottle(c1, "example.com"); got != c1 {
		t.Fatalf("未启用时不应包装连接")
	}

	// 启用 + 匹配 *.example.com ⇒ 包装
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p", Host: "*.example.com", Mode: ThrottleSlow},
	}})
	if got := s.wrapThrottle(c1, "api.example.com"); got == c1 {
		t.Fatalf("命中规则时必须包装连接")
	}
	// 不匹配 ⇒ 不包装
	if got := s.wrapThrottle(c1, "other.test"); got != c1 {
		t.Fatalf("不匹配时不应包装连接")
	}
	// 总开关关 ⇒ 不包装
	s.SetThrottleConfig(&ThrottleConfig{Enabled: false, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p", Host: "*.example.com", Mode: ThrottleSlow},
	}})
	if got := s.wrapThrottle(c1, "api.example.com"); got != c1 {
		t.Fatalf("总开关关闭时不应包装连接")
	}
}

// 离线 = 丢包 100%：现在是**请求层**每请求掷一次（连接层不再掷骰）。
// 定板：不再回 502，而是**挂住不响应**（客户端自己超时）。
// 定板：挂住是「离线（无响应）」预设专属 —— 自定义 100% 与「离线（断开）」都走断开。
func TestThrottleOffline_HangsEveryRequest(t *testing.T) {
	p := ThrottleProfile{Mode: ThrottleOffline}
	if got := p.LossRate(); got != 1 {
		t.Fatalf("离线模式丢包率必须为 1，实际 %v", got)
	}
	s := &Server{}
	s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p", Host: "example.com", Mode: ThrottleOffline},
	}})
	for i := 0; i < 50; i++ {
		if got := s.throttleBeforeRequest(context.Background(), nil, "example.com"); got != throttleHang {
			t.Fatalf("离线（无响应）必须每个请求都判为挂住，第 %d 次得到 %v", i, got)
		}
	}
	// 自定义 100% / 离线（断开）：一律断开（判据看模式，不看丢包率）
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "c", Host: "example.com", Mode: ThrottleCustom, Loss: 1},
	}})
	for i := 0; i < 10; i++ {
		if got := s.throttleBeforeRequest(context.Background(), nil, "example.com"); got != throttleDrop {
			t.Fatalf("自定义 100%% 应断开，第 %d 次得到 %v", i, got)
		}
	}
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "od", Host: "example.com", Mode: ThrottleOfflineDrop},
	}})
	for i := 0; i < 10; i++ {
		if got := s.throttleBeforeRequest(context.Background(), nil, "example.com"); got != throttleDrop {
			t.Fatalf("离线（断开）应每个请求都断开，第 %d 次得到 %v", i, got)
		}
	}
	// 域名不匹配 / 总开关关 ⇒ 放行
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p", Host: "example.com", Mode: ThrottleOffline},
	}})
	if got := s.throttleBeforeRequest(context.Background(), nil, "other.test"); got != throttlePass {
		t.Fatalf("域名不匹配时应放行，实际 %v", got)
	}
	s.SetThrottleConfig(&ThrottleConfig{Enabled: false, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p", Host: "example.com", Mode: ThrottleOffline},
	}})
	if got := s.throttleBeforeRequest(context.Background(), nil, "example.com"); got != throttlePass {
		t.Fatalf("总开关关闭时应放行，实际 %v", got)
	}
}

// 丢包粒度：标称 10% 必须在统计上接近 10%（连接层按读/写掷骰时实测 35%~100%）。
func TestThrottleBeforeRequest_LossIsPerRequest(t *testing.T) {
	s := &Server{}
	s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p", Host: "example.com", Mode: ThrottleCustom, Loss: 0.10},
	}})
	const n = 2000
	drops := 0
	for i := 0; i < n; i++ {
		if s.throttleBeforeRequest(context.Background(), nil, "example.com") == throttleDrop {
			drops++
		}
	}
	// 2000 次、p=0.1 ⇒ 期望 200，标准差 ≈13.4；取 [150,250] 约 4σ，避免偶发抖动误判。
	if drops < 150 || drops > 250 {
		t.Fatalf("10%% 丢包在 %d 次请求里命中 %d 次，偏离统计区间 [150,250]（粒度又退回按块了？）", n, drops)
	}
}

// 规则级丢包值优先；旧配置（值散在 Up/Down）回落到较大者 —— 不丢信息。
func TestThrottleProfile_LossRate(t *testing.T) {
	if got := (ThrottleProfile{Mode: ThrottleBad}).LossRate(); got != 0.10 {
		t.Fatalf("弱网预设丢包率应为 0.10，实际 %v", got)
	}
	if got := (ThrottleProfile{Mode: Throttle2G}).LossRate(); got != 0.025 {
		t.Fatalf("2G 预设丢包率应为 0.025，实际 %v", got)
	}
	if got := (ThrottleProfile{Mode: ThrottleCustom, Loss: 0.3}).LossRate(); got != 0.3 {
		t.Fatalf("自定义规则级丢包应生效，实际 %v", got)
	}
	// 旧配置：还没有规则级字段，值在上/下行 spec 里
	old := ThrottleProfile{Mode: ThrottleCustom,
		Up:   ThrottleSpec{Loss: 0.02},
		Down: ThrottleSpec{Loss: 0.15}}
	if got := old.LossRate(); got != 0.15 {
		t.Fatalf("旧配置应回落到 Up/Down 较大者(0.15)，实际 %v", got)
	}
	// 越界值被夹住
	if got := (ThrottleProfile{Mode: ThrottleCustom, Loss: 3}).LossRate(); got != 1 {
		t.Fatalf("越界丢包率应夹到 1，实际 %v", got)
	}
}

// 延迟放行：区间取值、边界、越界夹取。
func TestThrottleDelayRange_Duration(t *testing.T) {
	if d := (DelayRange{MinMs: 0, MaxMs: 0}).Duration(); d != 0 {
		t.Fatalf("0/0 应为 0，实际 %v", d)
	}
	if d := (DelayRange{MinMs: 120, MaxMs: 120}).Duration(); d != 120*time.Millisecond {
		t.Fatalf("相等应为固定值 120ms，实际 %v", d)
	}
	for i := 0; i < 200; i++ {
		d := (DelayRange{MinMs: 100, MaxMs: 300}).Duration()
		if d < 100*time.Millisecond || d > 300*time.Millisecond {
			t.Fatalf("区间随机越界：%v", d)
		}
	}
	if d := (DelayRange{MinMs: -5, MaxMs: -1}).Duration(); d != 0 {
		t.Fatalf("负数应视为 0，实际 %v", d)
	}
	if d := (DelayRange{MinMs: 900000, MaxMs: 900000}).Duration(); d != throttleDelayMaxMs*time.Millisecond {
		t.Fatalf("超上限应夹到 %dms，实际 %v", throttleDelayMaxMs, d)
	}
	// Max < Min 时按 Min 处理（不 panic、不倒挂）
	if d := (DelayRange{MinMs: 50, MaxMs: 10}).Duration(); d != 50*time.Millisecond {
		t.Fatalf("Max<Min 应按 Min 处理，实际 %v", d)
	}
}

// 请求前延迟真的等；ctx 取消时立刻返回 abort（客户端断开不该被吊住）。
func TestThrottleBeforeRequest_DelayAndCancel(t *testing.T) {
	s := &Server{}
	s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p", Host: "example.com", Mode: ThrottleDelay,
			ReqDelay: DelayRange{MinMs: 120, MaxMs: 120}},
	}})
	start := time.Now()
	if got := s.throttleBeforeRequest(context.Background(), nil, "example.com"); got != throttlePass {
		t.Fatalf("应放行，实际 %v", got)
	}
	if el := time.Since(start); el < 110*time.Millisecond {
		t.Fatalf("请求延迟未生效：%v", el)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start = time.Now()
	if got := s.throttleBeforeRequest(ctx, nil, "example.com"); got != throttleAbort {
		t.Fatalf("ctx 已取消应返回 throttleAbort，实际 %v", got)
	}
	if el := time.Since(start); el > testutil.RelaxUpper(60*time.Millisecond) {
		t.Fatalf("取消后必须立即返回，实际耗时 %v", el)
	}
}

// 响应前延迟真的等（同一规则的两个阶段互不影响）。
func TestThrottleBeforeResponse_Delay(t *testing.T) {
	s := &Server{}
	s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p", Host: "example.com", Mode: ThrottleDelay,
			RespDelay: DelayRange{MinMs: 120, MaxMs: 120}},
	}})
	start := time.Now()
	s.throttleBeforeResponse(context.Background(), nil, "example.com")
	if el := time.Since(start); el < 110*time.Millisecond {
		t.Fatalf("响应延迟未生效：%v", el)
	}
	// 非 delay 模式：ThrottleDelays 返回零区间，必须不等
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p", Host: "example.com", Mode: ThrottleBad,
			RespDelay: DelayRange{MinMs: 120, MaxMs: 120}},
	}})
	start = time.Now()
	s.throttleBeforeResponse(context.Background(), nil, "example.com")
	if el := time.Since(start); el > testutil.RelaxUpper(40*time.Millisecond) {
		t.Fatalf("非 delay 模式不应等待，实际 %v", el)
	}
}

// 延迟只在**读到数据**时才付：读到 0 字节不付（此前按每次 Read 调用睡，
// 一次小响应被 bufio 拆成 5~6 次读 ⇒ 预设「弱网 1000ms」实测 6 秒）。
type zeroReadConn struct {
	net.Conn
	steps []int
	i     int
}

func (c *zeroReadConn) Read(p []byte) (int, error) {
	if c.i >= len(c.steps) {
		return 0, io.EOF
	}
	n := c.steps[c.i]
	c.i++
	for j := 0; j < n && j < len(p); j++ {
		p[j] = 'x'
	}
	return n, nil
}
func (c *zeroReadConn) Write(p []byte) (int, error) { return len(p), nil }
func (c *zeroReadConn) Close() error                { return nil }

func TestThrottleConn_ZeroByteReadNotDelayed(t *testing.T) {
	stub := &zeroReadConn{steps: []int{0, 0, 4}}
	tc := newThrottleConn(stub, ThrottleSpec{}, ThrottleSpec{LatencyMs: 80})
	buf := make([]byte, 8)

	start := time.Now()
	if n, _ := tc.Read(buf); n != 0 {
		t.Fatalf("第一次应为 0 字节，实际 %d", n)
	}
	if n, _ := tc.Read(buf); n != 0 {
		t.Fatalf("第二次应为 0 字节，实际 %d", n)
	}
	if el := time.Since(start); el > testutil.RelaxUpper(30*time.Millisecond) {
		t.Fatalf("读到 0 字节不应付延迟，实际 %v", el)
	}
	start = time.Now()
	if n, _ := tc.Read(buf); n != 4 {
		t.Fatalf("第三次应读到 4 字节，实际 %d", n)
	}
	if el := time.Since(start); el < 70*time.Millisecond {
		t.Fatalf("读到数据时必须付延迟，实际 %v", el)
	}
}

// 连接关闭必须打断带宽等待（1kbps 下 64KB 要几百秒，不打断就是 goroutine 滞留）。
func TestThrottleConn_CloseCancelsBandwidthWait(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c2.Close()
	spec := ThrottleSpec{MinKbps: 1, MaxKbps: 1}
	tc := newThrottleConn(c1, spec, spec)
	done := make(chan error, 1)
	go func() {
		_, err := tc.Write(make([]byte, 64*1024))
		done <- err
	}()
	time.Sleep(60 * time.Millisecond)
	_ = tc.Close()
	select {
	case err := <-done:
		if err == nil {
			t.Fatalf("关闭后写入应返回错误")
		}
	case <-time.After(testutil.RelaxUpper(3 * time.Second)):
		t.Fatalf("连接关闭后带宽等待没有被打断（等待里用的是 Background ctx？）")
	}
}

func TestThrottleConn_LatencyApplied(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	go func() { _, _ = c2.Write([]byte("x")) }()

	spec := ThrottleSpec{MinKbps: 100000, MaxKbps: 100000, LatencyMs: 120}
	tc := newThrottleConn(c1, spec, spec)
	start := time.Now()
	buf := make([]byte, 4)
	if _, err := tc.Read(buf); err != nil {
		t.Fatalf("读取失败：%v", err)
	}
	if d := time.Since(start); d < 100*time.Millisecond {
		t.Fatalf("延迟未生效：耗时 %v（期望 ≥100ms）", d)
	}
}

func TestThrottleLimiter_BurstCoversChunk(t *testing.T) {
	// burst 必须 ≥ 分片等待的块大小，否则 WaitN 会报 "exceeds limiter's burst"
	// 。
	lim := limiterForSpec(ThrottleSpec{MinKbps: 1, MaxKbps: 1})
	if lim == nil {
		t.Fatalf("1kbps 应产生限速器")
	}
	if lim.Burst() < throttleWaitChunk {
		t.Fatalf("burst=%d 小于分片块 %d，低带宽下会 WaitN 报错", lim.Burst(), throttleWaitChunk)
	}
	// 0 带宽 ⇒ 不限速（离线靠丢包表达，不应该把连接降到 1kbps）
	if lim0 := limiterForSpec(ThrottleSpec{}); lim0 != nil {
		t.Fatalf("0 带宽应返回 nil（不限速），实际 %+v", lim0)
	}
}

func TestThrottleWait_ChunksPastBurst(t *testing.T) {
	// 直接盯回归点：burst 只有 16KB 时，一次 64KB 的等待必须**分片**通过；
	// 不分片的话 rate.Limiter.WaitN 会报 "exceeds limiter's burst"（产品里的真实缺口）。
	lim := rate.NewLimiter(rate.Limit(1024*1024), 16*1024)
	if err := throttleWait(context.Background(), lim, 64*1024); err != nil {
		t.Fatalf("分片等待失败（会表现为低速连接被判死）：%v", err)
	}
}

func TestThrottleConn_LargeTransfer(t *testing.T) {
	// 1MB 落地传输：专门盯「大块读写触发 WaitN burst 限制」这条路径。
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	const total = 1 << 20
	spec := ThrottleSpec{MinKbps: 20000, MaxKbps: 20000} // 20Mbps ≈ 2.5MB/s → 1MB 约 0.4s
	tc := newThrottleConn(c1, spec, spec)
	go func() {
		buf := make([]byte, 32*1024)
		sent := 0
		for sent < total {
			n, err := c2.Write(buf)
			if err != nil {
				return
			}
			sent += n
		}
	}()
	buf := make([]byte, 32*1024)
	got := 0
	deadline := time.Now().Add(15 * time.Second)
	for got < total {
		if time.Now().After(deadline) {
			t.Fatalf("传输超时，仅收到 %d / %d 字节", got, total)
		}
		n, err := tc.Read(buf)
		if err != nil {
			t.Fatalf("第 %d 字节处读取失败：%v（burst/分片等待逻辑有问题）", got, err)
		}
		got += n
	}
}

func TestDialWithMap_AppliesThrottle(t *testing.T) {
	// 证明 wire 真的接上了：不只测 wrapThrottle，而是走 dialWithMap 的真实拨号路径。
	// 连接层负责带宽/每块延迟（丢包已移到请求层，见 throttle_flow.go），
	// 所以这里用一条带带宽的规则来断定「有没有包装」。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败：%v", err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()

	s := &Server{}
	s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p", Host: "127.0.0.1", Mode: Throttle3G},
	}})

	addr := ln.Addr().String()
	conn, err := s.dialWithMap(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatalf("拨号失败：%v", err)
	}
	defer conn.Close()
	if _, ok := conn.(*throttleConn); !ok {
		t.Fatalf("命中带宽规则时必须包装成 throttleConn，实际 %T", conn)
	}

	// 不匹配的域名照常可用（否则限速会把全部流量拖死）
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p", Host: "no-such-host.invalid", Mode: Throttle3G},
	}})
	conn2, err := s.dialWithMap(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatalf("拨号失败：%v", err)
	}
	defer conn2.Close()
	if _, ok := conn2.(*throttleConn); ok {
		t.Fatalf("未命中规则时不应包装连接")
	}
}

// throttleProbeWriter 只记录「有没有写过状态行/正文」。
// httptest.ResponseRecorder 的 Code 默认就是 200，区分不出「写了 200」与「一个字节没写」，
// 而本轮的判据正是「不发任何响应」。
type throttleProbeWriter struct {
	hdr   http.Header
	wrote bool
	code  int
}

func (w *throttleProbeWriter) Header() http.Header {
	if w.hdr == nil {
		w.hdr = http.Header{}
	}
	return w.hdr
}

func (w *throttleProbeWriter) WriteHeader(code int) {
	w.wrote = true
	w.code = code
}

func (w *throttleProbeWriter) Write(p []byte) (int, error) {
	w.wrote = true
	return len(p), nil
}

// 列表文案与详情备注：100% 丢包说「无响应」，部分丢包说「已断开连接」；
// 离线预设额外点明「离线」，备注里带规则名（多规则时能定位到是哪一条）。
func TestThrottleDrop_Labels(t *testing.T) {
	off := &Flow{}
	markThrottleDrop(off, &ThrottleProfile{ID: "p1", Name: "我的离线", Mode: ThrottleOffline}, true)
	if off.Error != "网络限制：离线（无响应，客户端已放弃）" {
		t.Fatalf("离线文案不对：%q", off.Error)
	}
	if len(off.Notes) != 1 || !strings.Contains(off.Notes[0], "我的离线") || !strings.Contains(off.Notes[0], "离线") {
		t.Fatalf("备注应写清规则名与模式，实际 %v", off.Notes)
	}

	all := &Flow{}
	markThrottleDrop(all, &ThrottleProfile{ID: "p2", Mode: ThrottleCustom, Loss: 1}, false)
	if all.Error != "网络限制：丢包（已断开连接）" {
		t.Fatalf("自定义 100%% 文案不对：%q", all.Error)
	}
	if len(all.Notes) != 1 || !strings.Contains(all.Notes[0], "丢包 100%") {
		t.Fatalf("自定义 100%% 的备注应写清比例，实际 %v", all.Notes)
	}

	od := &Flow{}
	markThrottleDrop(od, &ThrottleProfile{ID: "p4", Name: "离线断开", Mode: ThrottleOfflineDrop}, false)
	if od.Error != "网络限制：离线（已断开连接）" {
		t.Fatalf("离线（断开）文案不对：%q", od.Error)
	}
	if len(od.Notes) != 1 || !strings.Contains(od.Notes[0], "离线断开") {
		t.Fatalf("离线（断开）的备注应带规则名，实际 %v", od.Notes)
	}

	part := &Flow{}
	markThrottleDrop(part, &ThrottleProfile{ID: "p3", Name: "弱网规则", Mode: ThrottleBad}, false)
	if part.Error != "网络限制：丢包（已断开连接）" {
		t.Fatalf("部分丢包文案不对：%q", part.Error)
	}
	if len(part.Notes) != 1 || !strings.Contains(part.Notes[0], "弱网规则") || !strings.Contains(part.Notes[0], "丢包 10%") {
		t.Fatalf("备注应写清规则名与丢包比例，实际 %v", part.Notes)
	}
	// f 为 nil 时不得 panic（单测会直接调用 throttleBeforeRequest(nil)）
	markThrottleDrop(nil, &ThrottleProfile{Mode: ThrottleOffline}, true)
}

// 端到端：证明钩子真的接在请求路径上（单测只盯函数本身，容易被「插到死分支」骗过）。
// 走 handlePlainHTTP 的真实入口：上游是小响应，规则是延迟放行 + 丢包 100%。
func TestThrottleE2E_DelayAndDropOnPlainHTTP(t *testing.T) {
	var hits int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Length", "5")
		_, _ = w.Write([]byte("hello"))
	}))
	defer upstream.Close()

	s := newTestServer(1 << 20)
	s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
	stubUpstream(s, upstream)

	// ① 延迟放行：请求 100ms + 响应 100ms ⇒ 总耗时至少 190ms
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "d", Host: "example.com", Mode: ThrottleDelay,
		ReqDelay:  DelayRange{MinMs: 100, MaxMs: 100},
		RespDelay: DelayRange{MinMs: 100, MaxMs: 100},
	}}})
	req := httptest.NewRequest(http.MethodGet, "http://example.com/x", nil)
	rec := httptest.NewRecorder()
	start := time.Now()
	s.handlePlainHTTP(rec, req)
	el := time.Since(start)
	if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
		t.Fatalf("延迟放行不该改变响应：code=%d body=%q", rec.Code, rec.Body.String())
	}
	if el < 190*time.Millisecond {
		t.Fatalf("延迟放行没有作用在请求路径上：耗时 %v（期望 ≥190ms）", el)
	}

	// ② 离线（无响应）：挂住不响应（不再回 502），客户端放弃后记「无响应」。
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "d", Name: "离线规则", Host: "example.com", Mode: ThrottleOffline,
	}}})
	ctx2, cancel2 := context.WithCancel(context.Background())
	w2 := &throttleProbeWriter{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.handlePlainHTTP(w2, httptest.NewRequest(http.MethodGet, "http://example.com/x", nil).WithContext(ctx2))
	}()
	select {
	case <-done:
		t.Fatal("100% 丢包必须挂住，不能在客户端放弃前返回")
	case <-time.After(80 * time.Millisecond):
	}
	if w2.wrote {
		t.Fatalf("挂住档不许写任何响应（写了就不是断网），实际写了状态 %d", w2.code)
	}
	cancel2()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("客户端放弃后 handler 必须立刻返回")
	}
	if w2.wrote {
		t.Fatalf("挂住档在客户端放弃后也不许补写响应，实际写了 %d", w2.code)
	}
	fl := waitFlowMatch(t, s, func(f *Flow) bool {
		return strings.Contains(f.Error, "无响应")
	})
	if fl.StatusCode != 0 {
		t.Fatalf("无响应档的状态码必须为 0，实际 %d", fl.StatusCode)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("100%% 丢包必须在转发前命中，上游应只被访问过 1 次，实际 %d 次", got)
	}

	// ②b 部分丢包：断开连接（ErrAbortHandler），同样不发任何状态码。
	// loss 取 0.999999（<1 走断开档）；万一没掷中就重试，避免偶发红。
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "d2", Name: "弱网规则", Host: "example.com", Mode: ThrottleCustom, Loss: 0.999999,
	}}})
	dropped := false
	for i := 0; i < 20 && !dropped; i++ {
		w := &throttleProbeWriter{}
		panicked := func() (p any) {
			defer func() { p = recover() }()
			s.handlePlainHTTP(w, httptest.NewRequest(http.MethodGet, "http://example.com/partial", nil))
			return nil
		}()
		if panicked == nil {
			continue
		}
		dropped = true
		if panicked != http.ErrAbortHandler {
			t.Fatalf("部分丢包应以 ErrAbortHandler 断开（模拟网络中断），实际 %v", panicked)
		}
		if w.wrote {
			t.Fatalf("断开档不许写任何状态码，实际写了 %d", w.code)
		}
	}
	if !dropped {
		t.Fatal("20 次请求都没命中丢包（loss=0.999999，不应发生）")
	}

	// ②c 自定义 100%：也走断开，且是确定性的（不再靠概率）。
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "d3", Name: "全丢", Host: "example.com", Mode: ThrottleCustom, Loss: 1,
	}}})
	w3 := &throttleProbeWriter{}
	panicked3 := func() (p any) {
		defer func() { p = recover() }()
		s.handlePlainHTTP(w3, httptest.NewRequest(http.MethodGet, "http://example.com/all", nil))
		return nil
	}()
	if panicked3 != http.ErrAbortHandler {
		t.Fatalf("自定义 100%% 应断开（ErrAbortHandler），实际 %v", panicked3)
	}
	if w3.wrote {
		t.Fatalf("自定义 100%% 不许写任何状态码，实际写了 %d", w3.code)
	}

	// ③ 路径维度：空域名的 path 规则必须照样生效。
	// 这条走的是「真 Server + handlePlainHTTP」的完整链路 —— 只测 throttleRuleMatches
	// 抓不到「ActiveThrottle 把空域名判成假规则」这类前置丢弃。
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "p", Host: "", Match: ThrottleMatchPath, Path: "/pathonly/*", Mode: ThrottleDelay,
		RespDelay: DelayRange{MinMs: 250, MaxMs: 250},
	}}})
	rec3 := httptest.NewRecorder()
	start3 := time.Now()
	s.handlePlainHTTP(rec3, httptest.NewRequest(http.MethodGet, "http://other.example.com/pathonly/x", nil))
	el3 := time.Since(start3)
	if rec3.Code != http.StatusOK || rec3.Body.String() != "hello" {
		t.Fatalf("路径规则不该改变响应：code=%d body=%q", rec3.Code, rec3.Body.String())
	}
	if el3 < 240*time.Millisecond {
		t.Fatalf("路径维度规则没有生效（任意主机）：耗时 %v（期望 ≥240ms）", el3)
	}
	// 不同路径不命中同一个规则
	rec4 := httptest.NewRecorder()
	start4 := time.Now()
	s.handlePlainHTTP(rec4, httptest.NewRequest(http.MethodGet, "http://other.example.com/other", nil))
	if el4 := time.Since(start4); el4 > testutil.RelaxUpper(150*time.Millisecond) {
		t.Fatalf("不同路径不该被延迟：耗时 %v", el4)
	}
	if got := atomic.LoadInt32(&hits); got != 3 {
		t.Fatalf("路径规则命中应打到上游（累计 3 次），实际 %d 次", got)
	}
}

// 连接层不再掷丢包：即使 spec 里带着 Loss，conn 包装也不许让读写失败。
// 这条用例专门钉「半回滚」—— 请求层 + 连接层双掷会让标称 10% 又变成 19%+。
func TestThrottleConn_NoLossAtConnLayer(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	tc := newThrottleConn(c1, ThrottleSpec{Loss: 1}, ThrottleSpec{Loss: 1})
	go func() {
		buf := make([]byte, 16)
		for {
			if _, err := c2.Read(buf); err != nil {
				return
			}
		}
	}()
	for i := 0; i < 20; i++ {
		if _, err := tc.Write([]byte("x")); err != nil {
			t.Fatalf("连接层不该再掷丢包（第 %d 次写入失败：%v）", i, err)
		}
	}
	// 读方向单独钉一次：只测 Write 的话，「Read 侧又被加回丢包」抓不到。
	go func() { _, _ = c2.Write([]byte("hello")) }()
	buf := make([]byte, 8)
	if n, err := tc.Read(buf); err != nil || n != 5 {
		t.Fatalf("连接层不该再掷丢包（读失败：n=%d err=%v）", n, err)
	}
}

// 「最小耗时」：不够下限才补，慢接口不额外等。
func TestThrottleMinDuration_FloorE2E(t *testing.T) {
	cases := []struct {
		name     string
		upstream time.Duration
		target   int
		minWant  time.Duration
		maxWant  time.Duration
	}{
		{"快接口补齐到下限", 250 * time.Millisecond, 600, 590 * time.Millisecond, testutil.RelaxSlack(600*time.Millisecond, 300*time.Millisecond)},
		{"慢接口不再额外等", 700 * time.Millisecond, 600, 690 * time.Millisecond, testutil.RelaxSlack(700*time.Millisecond, 200*time.Millisecond)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(c.upstream)
				w.Header().Set("Content-Length", "2")
				_, _ = w.Write([]byte("ok"))
			}))
			defer upstream.Close()

			s := newTestServer(1 << 20)
			s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
			stubUpstream(s, upstream)
			s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
				ID: "m", Host: "example.com", Mode: ThrottleMinDur,
				MinDuration: DelayRange{MinMs: c.target, MaxMs: c.target},
			}}})

			rec := httptest.NewRecorder()
			start := time.Now()
			s.handlePlainHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.com/x", nil))
			el := time.Since(start)
			if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
				t.Fatalf("最小耗时不该改变响应：code=%d body=%q", rec.Code, rec.Body.String())
			}
			if el < c.minWant || el > c.maxWant {
				t.Fatalf("耗时 %v 不在期望区间 [%v, %v]（上游 %v / 下限 %dms）",
					el.Round(time.Millisecond), c.minWant, c.maxWant, c.upstream, c.target)
			}
		})
	}
}

// 直接盯函数本身：剩余时间才等、已超过立刻返回。
func TestThrottleBeforeResponseDeadline(t *testing.T) {
	s := &Server{}
	s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "m", Host: "example.com", Mode: ThrottleMinDur,
		MinDuration: DelayRange{MinMs: 300, MaxMs: 300},
	}}})
	// 已经过了 100ms ⇒ 只需再等约 200ms
	start := time.Now().Add(-100 * time.Millisecond)
	t0 := time.Now()
	s.throttleBeforeResponseDeadline(context.Background(), nil, "example.com", start)
	maxWait := testutil.RelaxSlack(200*time.Millisecond, 120*time.Millisecond)
	if el := time.Since(t0); el < 180*time.Millisecond || el > maxWait {
		t.Fatalf("应再等约 200ms（上限 %v），实际 %v", maxWait, el)
	}
	// 已经超过下限 ⇒ 不再等
	start = time.Now().Add(-500 * time.Millisecond)
	t0 = time.Now()
	s.throttleBeforeResponseDeadline(context.Background(), nil, "example.com", start)
	if el := time.Since(t0); el > testutil.RelaxUpper(50*time.Millisecond) {
		t.Fatalf("已超过下限不应再等，实际 %v", el)
	}
}

// url 维度：主机 + 路径。路径按重写规则同一套通配语义；host 维度行为不变。
func TestThrottleRuleMatches_URL(t *testing.T) {
	p := &ThrottleProfile{ID: "u", Host: "api.example.com", Mode: ThrottleDelay,
		Match: ThrottleMatchURL, Path: "/g_inn_core/v2/dak/ScanCode/getPhone",
		RespDelay: DelayRange{MinMs: 100, MaxMs: 100}}
	f := &Flow{Host: "api.example.com", Path: "/g_inn_core/v2/dak/ScanCode/getPhone"}
	if !throttleRuleMatches(p, f, "api.example.com") {
		t.Fatalf("路径完全一致时应命中")
	}
	// 非通配是「子串」口径（与重写一致）：前缀 + query 都算
	for _, path := range []string{"/g_inn_core/v2/dak/ScanCode/getPhone/extra", "/x/g_inn_core/v2/dak/ScanCode/getPhone"} {
		f2 := &Flow{Host: "api.example.com", Path: path}
		if !throttleRuleMatches(p, f2, "api.example.com") {
			t.Fatalf("子串口径应命中 %q", path)
		}
	}
	// 别的路径 / 别的主机不命中
	if throttleRuleMatches(p, &Flow{Host: "api.example.com", Path: "/other"}, "api.example.com") {
		t.Fatalf("别的路径不该命中")
	}
	if throttleRuleMatches(p, &Flow{Host: "api2.example.com", Path: p.Path}, "api2.example.com") {
		t.Fatalf("别的主机不该命中")
	}
	// 通配：*/getPhone 只匹配这一段
	pw := &ThrottleProfile{ID: "w", Host: "*.example.com", Mode: ThrottleDelay,
		Match: ThrottleMatchURL, Path: "*/ScanCode/getPhone"}
	if !throttleRuleMatches(pw, &Flow{Host: "api.example.com", Path: "/v2/dak/ScanCode/getPhone"}, "api.example.com") {
		t.Fatalf("通配路径应命中")
	}
	if throttleRuleMatches(pw, &Flow{Host: "api.example.com", Path: "/v2/dak/ScanCode/getPhoneX"}, "api.example.com") {
		t.Fatalf("通配尾部应要求一致")
	}
	// query 不参与匹配（以 f.Path 为准）
	if !throttleRuleMatches(p, &Flow{Host: "api.example.com", Path: "/g_inn_core/v2/dak/ScanCode/getPhone", URL: "https://api.example.com/g_inn_core/v2/dak/ScanCode/getPhone?a=1"}, "api.example.com") {
		t.Fatalf("query 不该影响命中")
	}
	// 大小写敏感（wildcardMatch 与重写的 strings.Contains 都不归一）
	pc := &ThrottleProfile{ID: "c", Host: "api.example.com", Mode: ThrottleDelay,
		Match: ThrottleMatchURL, Path: "/GetPhone"}
	if throttleRuleMatches(pc, &Flow{Host: "api.example.com", Path: "/getphone"}, "api.example.com") {
		t.Fatalf("大小写不同不该命中（与重写规则一致）")
	}
	// 镜像：只给路径一侧做归一也必须能红（否则「模式小写、路径大写」这半边漏网）
	if throttleRuleMatches(&ThrottleProfile{ID: "c2", Host: "api.example.com", Mode: ThrottleDelay,
		Match: ThrottleMatchURL, Path: "/getphone"}, &Flow{Host: "api.example.com", Path: "/GetPhone"}, "api.example.com") {
		t.Fatalf("大小写不同不该命中（镜像用例）")
	}
	// 比的是原请求行里的路径：%2F 保留编码，不被拆成 /
	if throttleRuleMatches(p, &Flow{Host: "api.example.com", URL: "https://api.example.com/g_inn_core/v2%2Fdak/ScanCode/getPhone"}, "api.example.com") {
		t.Fatalf("%%2F 应按原编码比较，不该命中未编码的模式")
	}
	if !throttleRuleMatches(&ThrottleProfile{ID: "e", Host: "api.example.com", Mode: ThrottleDelay,
		Match: ThrottleMatchURL, Path: "/v2%2Fdak"}, &Flow{Host: "api.example.com", URL: "https://api.example.com/g_inn_core/v2%2Fdak/x"}, "api.example.com") {
		t.Fatalf("带 %%2F 的模式应按编码命中")
	}
}

// 「路径」维度：主机不参与，任意主机都算；旧 url 仍按主机 AND 路径。
func TestThrottleRuleMatches_PathOnly(t *testing.T) {
	p := &ThrottleProfile{ID: "p", Host: "", Mode: ThrottleDelay,
		Match: ThrottleMatchPath, Path: "/api/scan/*",
		RespDelay: DelayRange{MinMs: 100, MaxMs: 100}}
	// 别的主机同名路径：命中（主机不参与）
	if !throttleRuleMatches(p, &Flow{Host: "other.example.com", Path: "/api/scan/phone"}, "other.example.com") {
		t.Fatalf("路径维度应在任意主机上命中")
	}
	// 路径不符：不命中
	if throttleRuleMatches(p, &Flow{Host: "other.example.com", Path: "/api/other"}, "other.example.com") {
		t.Fatalf("路径不符不该命中")
	}
	// Path 为空：不命中（校验层也会拒绝）
	if throttleRuleMatches(&ThrottleProfile{Match: ThrottleMatchPath}, &Flow{Host: "a", Path: "/x"}, "a") {
		t.Fatalf("路径为空不该命中")
	}
	// 旧 url：主机不符即便路径一致也不命中
	old := &ThrottleProfile{ID: "o", Host: "api.example.com", Mode: ThrottleDelay,
		Match: ThrottleMatchURL, Path: "/api/scan/*"}
	if throttleRuleMatches(old, &Flow{Host: "other.example.com", Path: "/api/scan/phone"}, "other.example.com") {
		t.Fatalf("旧 url 维度仍要求主机匹配")
	}
	if !throttleRuleMatches(old, &Flow{Host: "api.example.com", Path: "/api/scan/phone"}, "api.example.com") {
		t.Fatalf("旧 url 维度主机+路径都对时应命中")
	}
}

// 路径维度必须能真正生效：ActiveThrottle 过去把「空域名」一律判为假规则，
// 而 path 维度的 Host 本来就该是空的 ⇒ 规则存得下、图标亮着，但一条请求都不命中。
func TestActiveThrottle_PathRuleNoHost(t *testing.T) {
	s := &Server{}
	s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "p", Host: "", Match: ThrottleMatchPath, Path: "/api/*", Mode: ThrottleDelay,
		RespDelay: DelayRange{MinMs: 100, MaxMs: 100},
	}}})
	if got := s.ActiveThrottle(); got == nil {
		t.Fatalf("路径维度规则不该因空域名被判无效（否则规则永不生效）")
	}
	if got := s.throttleFlowRule(&Flow{Host: "any.example.com", Path: "/api/x"}, "any.example.com"); got == nil {
		t.Fatalf("请求层的规则选择也不该把路径规则丢掉")
	}
	// 对照：域名维度空域名仍是假规则
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "h", Host: "", Mode: ThrottleBad,
	}}})
	if got := s.ActiveThrottle(); got != nil {
		t.Fatalf("域名维度空域名应视为无效")
	}
}

// 通配符开关：关掉后 `*` 是字面量（与重写规则编辑器同义）。
func TestThrottlePathWildcardSwitch(t *testing.T) {
	off := false
	p := &ThrottleProfile{ID: "w", Mode: ThrottleDelay, Match: ThrottleMatchPath,
		Path: "/api/*", Wildcard: &off}
	if throttleRuleMatches(p, &Flow{Host: "a", Path: "/api/x"}, "a") {
		t.Fatalf("通配符关闭时 `*` 应按字面量比较，不该命中 /api/x")
	}
	if !throttleRuleMatches(p, &Flow{Host: "a", Path: "/x/api/*/y"}, "a") {
		t.Fatalf("通配符关闭时应按字面量子串命中含 /api/* 的路径")
	}
	on := true
	p.Wildcard = &on
	if !throttleRuleMatches(p, &Flow{Host: "a", Path: "/api/x"}, "a") {
		t.Fatalf("通配符开启时应命中 /api/*")
	}
}

// url 规则不进连接层：带宽/每块延迟是连接级的，按路径不可能成立。
func TestWrapThrottle_SkipsURLRules(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	s := &Server{}
	s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
	// ⚠ fixture 必须带**非零带宽**（custom + 上下行 100kbps）：
	// 用 delay 模式时 specEmpty 也会让 wrapThrottleProfile 返回原连接 ⇒ 把早退删掉照样绿（二义绿）。
	// 带宽生效、却仍不包装，才能证明是「按路径的规则不进连接层」这条早退在起作用。
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "u", Host: "*", Mode: ThrottleCustom, Match: ThrottleMatchURL, Path: "/api/*",
		Up: ThrottleSpec{MaxKbps: 100}, Down: ThrottleSpec{MaxKbps: 100},
	}}})
	if got := s.wrapThrottle(c1, "api.example.com"); got != c1 {
		t.Fatalf("url 规则不该包装连接（带宽无法按路径），实际 %T", got)
	}
	// 路径维度同理：连接层不知道路径，套上去等于限了整站
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "p", Host: "*", Mode: ThrottleCustom, Match: ThrottleMatchPath, Path: "/api/*",
		Up: ThrottleSpec{MaxKbps: 100}, Down: ThrottleSpec{MaxKbps: 100},
	}}})
	if got := s.wrapThrottle(c1, "api.example.com"); got != c1 {
		t.Fatalf("path 规则不该包装连接（带宽无法按路径），实际 %T", got)
	}
}

// 配置层不变量：总开关开着就一定有生效规则，否则就是「假启用」。
// 导入 / 外部 PUT / AI 删除都可能写进 {enabled:true, index:-1}，必须在配置层兜住。
func TestThrottleConfig_NoFakeEnable(t *testing.T) {
	s := &Server{}
	s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
	one := []ThrottleProfile{{ID: "a", Host: "a.com", Mode: ThrottleBad}}

	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: -1, Profiles: one})
	if got := s.ThrottleConfig().Index; got != 0 {
		t.Fatalf("启用但无生效项时应自动取第一条，实际 index=%d（假启用）", got)
	}
	// 关闭状态保留「无生效项」，不要替用户擅自选一条
	s.SetThrottleConfig(&ThrottleConfig{Enabled: false, Index: -1, Profiles: one})
	if got := s.ThrottleConfig().Index; got != -1 {
		t.Fatalf("关闭状态应保留 index=-1，实际 %d", got)
	}
	// 无规则 ⇒ index=-1（Enabled 保留：AI 独立限速需要 enabled=true + 0 条用户规则；
	// 用户看到的「假启用」由前端按有没有规则显示成已禁用）
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: nil})
	if got := s.ThrottleConfig().Index; got != -1 {
		t.Fatalf("无规则时 index 应为 -1，实际 %d", got)
	}

	// 直接落一份「坏配置」再载入：载入路径也必须兜住
	path := s.throttleFilePath()
	bad := `{"enabled":true,"index":-1,"profiles":[{"id":"a","host":"a.com","mode":"bad"}]}`
	if err := os.WriteFile(path, []byte(bad), 0o644); err != nil {
		t.Fatalf("写测试配置失败：%v", err)
	}
	s2 := &Server{}
	s2.SetThrottleFilePathForTest(path)
	c := s2.LoadThrottleConfig()
	if !c.Enabled || c.Index != 0 {
		t.Fatalf("载入坏配置后应归一为 enabled=true/index=0，实际 enabled=%v index=%d", c.Enabled, c.Index)
	}
}

func TestThrottleConfig_JSONShape(t *testing.T) {
	c := ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{
		{ID: "p1", Name: "n", Host: "a.com", Mode: Throttle2G},
	}}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("序列化失败：%v", err)
	}
	var back ThrottleConfig
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("反序列化失败：%v", err)
	}
	if back.Profiles[0].Host != "a.com" || back.Profiles[0].Mode != Throttle2G {
		t.Fatalf("字段不匹配：%+v", back)
	}
}

// 裸连接两条路径（明文隧道 / MITM）：100% 丢包必须挂住，且一个字节都不写。
func TestThrottleHang_RawPaths(t *testing.T) {
	for _, name := range []string{"plain-tunnel", "mitm"} {
		t.Run(name, func(t *testing.T) {
			s := newTestServer(1 << 20)
			s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
			s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
				ID: "off", Name: "离线", Host: "example.com", Mode: ThrottleOffline,
			}}})

			proxySide, clientSide := pairConns(t)
			br := bufio.NewReader(proxySide)
			req := httptest.NewRequest(http.MethodGet, "http://example.com/x", nil)
			if name == "mitm" {
				req = httptest.NewRequest(http.MethodGet, "https://example.com/x", nil)
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				if name == "mitm" {
					s.handleMITMRequest(proxySide, req, "example.com:443", br, "")
					return
				}
				s.handlePlainTunnelRequest(proxySide, req, "example.com:80", br, "")
			}()

			// 80ms 内不许返回，也不许向客户端写任何字节
			select {
			case <-done:
				t.Fatal("100% 丢包必须挂住，不能在客户端放弃前返回")
			case <-time.After(80 * time.Millisecond):
			}
			_ = clientSide.SetReadDeadline(time.Now().Add(80 * time.Millisecond))
			var buf [1]byte
			if n, err := clientSide.Read(buf[:]); n > 0 || err == nil {
				t.Fatalf("挂住档不许向客户端写任何字节，实际 n=%d err=%v", n, err)
			}
			// 客户端放弃（断开）→ handler 必须收尾并记「无响应」
			_ = clientSide.Close()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("客户端断开后 handler 必须返回")
			}
			fl := waitFlowMatch(t, s, func(f *Flow) bool { return strings.Contains(f.Error, "无响应") })
			if fl.StatusCode != 0 {
				t.Fatalf("无响应档的状态码必须为 0，实际 %d", fl.StatusCode)
			}
		})
	}
}

// 裸连接两条路径：部分丢包必须断开连接，且不发任何状态码（客户端读到 0 字节）。
func TestThrottleDrop_ClosesRawConn(t *testing.T) {
	for _, name := range []string{"plain-tunnel", "mitm"} {
		t.Run(name, func(t *testing.T) {
			s := newTestServer(1 << 20)
			s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
			// 万一没掷中（1e-6），让转发快速失败，避免真去连公网把测试挂住。
			s.transport = &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
				return nil, errors.New("test: 不允许转发")
			}}
			s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
				ID: "bad", Name: "弱网", Host: "example.com", Mode: ThrottleCustom, Loss: 0.999999,
			}}})

			got := false
			for i := 0; i < 20 && !got; i++ {
				proxySide, clientSide := pairConns(t)
				br := bufio.NewReader(proxySide)
				req := httptest.NewRequest(http.MethodGet, "http://example.com/x", nil)
				if name == "mitm" {
					req = httptest.NewRequest(http.MethodGet, "https://example.com/x", nil)
				}
				done := make(chan struct{})
				go func() {
					defer close(done)
					if name == "mitm" {
						s.handleMITMRequest(proxySide, req, "example.com:443", br, "")
						return
					}
					s.handlePlainTunnelRequest(proxySide, req, "example.com:80", br, "")
				}()
				_ = clientSide.SetReadDeadline(time.Now().Add(2 * time.Second))
				raw, _ := io.ReadAll(clientSide)
				<-done
				_ = clientSide.Close()
				if len(raw) == 0 {
					got = true
				}
			}
			if !got {
				t.Fatal("20 次请求都没命中丢包（loss=0.999999，不应发生）")
			}
			fl := waitFlowMatch(t, s, func(f *Flow) bool { return strings.Contains(f.Error, "已断开连接") })
			if fl.StatusCode != 0 {
				t.Fatalf("断开档的状态码必须为 0（不发任何响应），实际 %d", fl.StatusCode)
			}
		})
	}
}

// h2 路径（handleH2Request）：100% 丢包挂住、部分丢包 panic(ErrAbortHandler) 断流，
// 两条都不许写出任何状态码。
func TestThrottleH2_HangAndDrop(t *testing.T) {
	newH2 := func(t *testing.T, mode string, loss float64) (*Server, *http.Request, func()) {
		s := newTestServer(1 << 20)
		s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
		s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
			ID: "h2", Name: "h2规则", Host: "example.com", Mode: mode, Loss: loss,
		}}})
		// 万一没掷中，让转发快速失败，别去碰公网。
		s.transport = &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("test: 不允许转发")
		}}
		ctx, cancel := context.WithCancel(context.Background())
		req := httptest.NewRequest(http.MethodGet, "https://example.com/x", nil).WithContext(ctx)
		req.Proto, req.ProtoMajor, req.ProtoMinor = "HTTP/2.0", 2, 0
		req.Host = "example.com"
		return s, req, cancel
	}

	t.Run("hang", func(t *testing.T) {
		s, req, cancel := newH2(t, ThrottleOffline, 0)
		w := &throttleProbeWriter{}
		done := make(chan any, 1)
		go func() {
			defer func() { done <- recover() }()
			s.handleH2Request(w, req, "example.com:443", "", "127.0.0.1:1", tunnelOpt{})
		}()
		select {
		case p := <-done:
			t.Fatalf("100%% 丢包必须挂住，不能提前返回（recover=%v）", p)
		case <-time.After(80 * time.Millisecond):
		}
		if w.wrote {
			t.Fatalf("挂住档不许写任何状态码，实际 %d", w.code)
		}
		cancel()
		select {
		case p := <-done:
			if p != nil {
				t.Fatalf("挂住档不应 panic，实际 %v", p)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("客户端放弃后 handler 必须返回")
		}
		fl := waitFlowMatch(t, s, func(f *Flow) bool { return strings.Contains(f.Error, "无响应") })
		if fl.StatusCode != 0 {
			t.Fatalf("无响应档的状态码必须为 0，实际 %d", fl.StatusCode)
		}
	})

	t.Run("drop", func(t *testing.T) {
		for i := 0; i < 20; i++ {
			s, req, cancel := newH2(t, ThrottleCustom, 0.999999)
			w := &throttleProbeWriter{}
			done := make(chan any, 1)
			go func() {
				defer func() { done <- recover() }()
				s.handleH2Request(w, req, "example.com:443", "", "127.0.0.1:1", tunnelOpt{})
			}()
			var p any
			select {
			case p = <-done:
			case <-time.After(2 * time.Second):
				cancel()
				t.Fatal("断开档必须立即返回（不能挂住）")
			}
			cancel()
			if p == nil {
				continue // 没掷中丢包（1e-6），换个新连接重试
			}
			if p != http.ErrAbortHandler {
				t.Fatalf("部分丢包应以 ErrAbortHandler 断流，实际 %v", p)
			}
			if w.wrote {
				t.Fatalf("断开档不许写任何状态码，实际写了 %d", w.code)
			}
			fl := waitFlowMatch(t, s, func(f *Flow) bool { return strings.Contains(f.Error, "已断开连接") })
			if fl.StatusCode != 0 {
				t.Fatalf("断开档的状态码必须为 0，实际 %d", fl.StatusCode)
			}
			return
		}
		t.Fatal("20 次请求都没命中丢包（loss=0.999999，不应发生）")
	})
}

// 回归测试：关闭/变更网速限制开关时，已建连活跃 throttleConn 必须即时打断延迟等待并解除后续限速，
// 且不粗暴断开正在传输的连接。
func TestThrottleConn_DisableInterruptsDelayAndUnthrottles(t *testing.T) {
	s := &Server{}
	s.SetThrottleFilePathForTest(filepath.Join(t.TempDir(), "throttle.json"))
	s.SetThrottleConfig(&ThrottleConfig{
		Enabled: true,
		Index:   0,
		Profiles: []ThrottleProfile{{
			ID:   "slow",
			Host: "example.com",
			Mode: ThrottleCustom,
			Up:   ThrottleSpec{MinKbps: 8, MaxKbps: 8, LatencyMs: 5000},
			Down: ThrottleSpec{MinKbps: 8, MaxKbps: 8, LatencyMs: 5000},
		}},
	})

	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	wrapped := s.wrapThrottle(c1, "example.com")
	if wrapped == c1 {
		t.Fatal("期望被 throttleConn 包装")
	}

	// 写入端先投递 5 字节，触发 wrapped.Read 进入 5 秒 downDelay 等待。
	go func() {
		_, _ = c2.Write([]byte("hello"))
	}()

	start := time.Now()
	done := make(chan error, 1)
	buf := make([]byte, 16)
	var readN int
	go func() {
		var err error
		readN, err = wrapped.Read(buf)
		done <- err
	}()

	// 40ms 后关闭网速限制总开关：Read 应被即时唤醒，不报错、不等满 5 秒。
	time.Sleep(40 * time.Millisecond)
	s.SetThrottleConfig(&ThrottleConfig{Enabled: false, Index: -1, Profiles: s.ThrottleConfig().Profiles})

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("关闭限速不应报错断开连接: %v", err)
		}
		if readN != 5 || string(buf[:5]) != "hello" {
			t.Fatalf("读取结果异常: n=%d data=%q", readN, string(buf[:readN]))
		}
		if elapsed := time.Since(start); elapsed > testutil.RelaxUpper(time.Second) {
			t.Fatalf("关闭限速后等待未被即时打断，耗时 %v", elapsed)
		}
	case <-time.After(testutil.RelaxUpper(2 * time.Second)):
		t.Fatal("关闭限速后 throttleConn.Read 仍卡在旧延迟中")
	}

	// 后续在同一条连接上再次写读也应直接全速放行（不再付 5 秒 upDelay）。
	t2 := time.Now()
	wDone := make(chan error, 1)
	go func() {
		_, err := wrapped.Write([]byte("world"))
		wDone <- err
	}()
	rbuf := make([]byte, 5)
	if _, err := io.ReadFull(c2, rbuf); err != nil {
		t.Fatalf("对端读失败: %v", err)
	}
	if err := <-wDone; err != nil {
		t.Fatalf("关闭限速后 Write 失败: %v", err)
	}
	if elapsed := time.Since(t2); elapsed > testutil.RelaxUpper(500*time.Millisecond) {
		t.Fatalf("关闭限速后同一连接仍被限速，耗时 %v", elapsed)
	}
}
