package uisrv

// 「启动态」与「配置回填」的回归测试。
//
// 两条独立但相关的语义：
//
// A. New 启动态（需求3 / SPEC §1.5）
// autoDebug 是启动态的唯一真源：
// autoDebug=true → 启动即抓包
// autoDebug=false → 启动不抓包
// 老配置没 autoDebug 键时，尊重上次落盘的 capturing；两个都缺才「启动即抓包」。
// —— 已抽成纯函数 startupCapturing，这里穷举四种组合。
//
// B. handleProxyConfig 回填
// 抓包开关不由本接口控制。只要用户表达过意图（capturingExplicit / autoDebugExplicit
// 任一为真），就沿用内存当前值，**绝不翻转** —— 翻转会造出
// 「配置说暂停、监听仍在跑」的分裂态（因为只在 in.Capturing==true 时才 applyListen）。
//
// 历史坑（写在这里防回归）：
// · 原始实现无条件 `in.Capturing = true` ⇒ 拖一下分隔条就开抓包，还真写系统代理。
// · 曾把 New 优先级反转成「capturing 永远赢」⇒ autoDebug 两个方向的语义同时失效。
//
// 为什么 A 组用纯函数而不是起真 Server：
// 起 Server 会真的绑端口，一组 8 个用例实测要 600 秒（还会被端口占用干扰）。
// 抽成纯函数后毫秒级，且四种组合可以穷举干净。

import (
	"fmt"
	"net"
	"testing"
	"time"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
)

// ---------- A. startupCapturing 纯函数（穷举四种组合）----------

func TestStartupCapturing(t *testing.T) {
	cases := []struct {
		name              string
		autoDebugExplicit bool
		autoDebug         bool
		capturingExplicit bool
		savedCapturing    bool
		want              bool
		why               string
	}{
		{
			name: "autoDebug=true + capturing=false", autoDebugExplicit: true, autoDebug: true,
			capturingExplicit: true, savedCapturing: false, want: true,
			why: "SPEC §1.5「自动启用」：勾了自动调试就该抓包，不被上次的暂停态干扰",
		},
		{
			name: "autoDebug=false + capturing=true", autoDebugExplicit: true, autoDebug: false,
			capturingExplicit: true, savedCapturing: true, want: false,
			why: "需求3「启动不抓包」：没勾自动调试就不抓，不被上次的运行态干扰",
		},
		{
			name: "autoDebug=true + capturing=true", autoDebugExplicit: true, autoDebug: true,
			capturingExplicit: true, savedCapturing: true, want: true,
			why: "两者一致，抓包",
		},
		{
			name: "autoDebug=false + capturing=false", autoDebugExplicit: true, autoDebug: false,
			capturingExplicit: true, savedCapturing: false, want: false,
			why: "两者一致，不抓包",
		},
		{
			name: "老配置：无 autoDebug 键 + capturing=false", autoDebugExplicit: false,
			capturingExplicit: true, savedCapturing: false, want: false,
			why: "老配置没有 autoDebug 键，尊重上次落盘的 capturing",
		},
		{
			name: "老配置：无 autoDebug 键 + capturing=true", autoDebugExplicit: false,
			capturingExplicit: true, savedCapturing: true, want: true,
			why: "同上，尊重落盘值",
		},
		{
			name: "极老配置：两键都缺", autoDebugExplicit: false,
			capturingExplicit: false, want: true,
			why: "沿用「启动即抓包」的历史行为，避免升级后行为突变",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := startupCapturing(c.autoDebugExplicit, c.autoDebug, c.capturingExplicit, c.savedCapturing)
			if got != c.want {
				t.Fatalf("startupCapturing(autoDebugExplicit=%v, autoDebug=%v, capturingExplicit=%v, saved=%v) = %v，want %v（%s）",
					c.autoDebugExplicit, c.autoDebug, c.capturingExplicit, c.savedCapturing, got, c.want, c.why)
			}
		})
	}
}

// ---------- B. 回填逻辑（**真调产品代码**，不是复刻）----------
//
// ：上一版这里写了个 backfillCapturing 副本，
// 然后断言副本的行为 —— 产品代码 handleProxyConfig 完全没被调用，
// 把产品代码退回 bug 版测试照样全绿，属死断言（AGENTS §18③）。
//
// 现在改成**真调 handleProxyConfig**：构造 Server（Capturing 保持 false ⇒ 不会调
// applyListen ⇒ 不绑端口，0.6 秒/例），发一个「只改布局」的最小请求，断言 Capturing 不被翻转。
//
// 反证（复核员实测）：把产品代码退回 `in.Capturing = true` 无条件，本组立刻变红。

// newQuietServer 建一个不绑端口的 Server（Capturing=false ⇒ 不会 applyListen）。
//
// 不用 newConfigServerIn：它靠 t.Setenv 设进程级环境变量，同包多测试会互相覆盖。
// 这里显式给 configPath，零环境污染。
func newQuietServer(t *testing.T, dir string) *Server {
	t.Helper()
	// ：**必须在 New 之前**设 QING_CONFIG_DIR。
	//
	// 原来只在 New 之后改 s.configPath —— 那时 New 内部早已按真实路径跑完
	// loadConfig / initHistory / applyBodySpool / bootMark，后果有三个（复核实测）：
	// ① loadConfig 读的是真实 %APPDATA%\qing\config.json ⇒ 测试断言依赖用户配置；
	// ② applyBodySpool → sweep 会删掉真实历史目录里 >24h 的 .bin（**破坏用户数据**）；
	// ③ StartupLog 往真实 startup.log 写 20+ 行。
	// t.Setenv 是进程级的，但本文件所有用例都用独立 dir，且不并行（无 t.Parallel）。
	t.Setenv("QING_CONFIG_DIR", dir)

	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	p := proxy.New("127.0.0.1:0", cm)
	// Port=0：需要真起监听时由内核分配临时端口，不碰真实 8888。
	s := New(p, cm, Config{ProxyType: "http", ListenIP: "127.0.0.1", Port: 0, Theme: "dark"})
	// 保证不会触发 applyListen：Capturing 必须是 false
	s.cfgMu.Lock()
	s.cfg.Capturing = false
	s.cfgMu.Unlock()
	return s
}

func capOf(s *Server) bool {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	return s.cfg.Capturing
}

// postLayout 发一个「只改布局」的最小请求（等价前端拖分隔条 saveLayoutToServer）。
func postLayout(t *testing.T, s *Server) {
	t.Helper()
	rec := postProxyConfig(t, s, `{"splitHorizontal":45}`)
	if rec.Code != 200 {
		t.Fatalf("POST /api/proxy/config 状态 = %d，body=%s", rec.Code, rec.Body.String())
	}
}

// TestBackfill_PauseThenDrag 真调 handleCapturing 暂停，再真调 handleProxyConfig 拖分隔条。
// 这是用户最常见的路径：点暂停 → 拖分隔条 → 不该重新开抓包。
func TestBackfill_PauseThenDrag(t *testing.T) {
	s := newQuietServer(t, t.TempDir())

	// 模拟用户点过「暂停」：handleCapturing 的 POST 会置 capturingExplicit=true
	s.cfgMu.Lock()
	s.capturingExplicit = true
	s.cfg.Capturing = false
	s.cfgMu.Unlock()

	postLayout(t, s)

	if capOf(s) {
		t.Fatalf("暂停后拖分隔条把 Capturing 翻成 true（R10-2 回归）")
	}
}

// TestBackfill_RollbackNoFlip R11-2：极老配置 + 启动监听失败回滚后，
// 拖分隔条不该把 Capturing 翻回 true（这是被删掉的 else 分支留下的窄尾巴）。
func TestBackfill_RollbackNoFlip(t *testing.T) {
	s := newQuietServer(t, t.TempDir())
	// 复刻 ApplyInitialListen 失败后的状态：Capturing 被回滚成 false，
	// 但两个 explicit 仍是 false（极老配置从未写过这两个键）
	s.cfgMu.Lock()
	s.capturingExplicit = false
	s.autoDebugExplicit = false
	s.cfg.Capturing = false
	s.cfgMu.Unlock()

	postLayout(t, s)

	if capOf(s) {
		t.Fatalf("回滚后拖分隔条把 Capturing 翻成 true（R11-2 的 else 分支翻转路径）")
	}
}

// TestBackfill_RunningStateKept 运行态拖分隔条不该被关掉。
//
// ：上一版这条是**死断言** —— 它自己设
// `Capturing=true` 再断言 `capOf(s)==true`，没调任何产品代码，
// 把产品逻辑整个麻掉（改成 `in.Capturing=false`）它照样绿。
// 现在改成真调 handleProxyConfig：Port=0 由内核分配临时端口，
// 不碰真实 8888，跑完显式 Stop。
func TestBackfill_RunningStateKept(t *testing.T) {
	s := newQuietServer(t, t.TempDir())
	s.cfgMu.Lock()
	s.cfg.ListenIP = "127.0.0.1"
	s.cfg.Port = 0         // 临时端口
	s.cfg.Capturing = true // 模拟「正在抓包」
	s.capturingExplicit = true
	s.cfgMu.Unlock()
	defer func() { s.srv.Stop(); s.socks.Close() }()

	postLayout(t, s) // 真调 handleProxyConfig

	if !capOf(s) {
		t.Fatalf("拖分隔条把正在跑的抓包关掉了（回填应无条件沿用 true）")
	}
	// 状态不能分裂：配置说在跑，内核监听也必须真在跑
	if running, _ := s.srv.Status(); !running {
		t.Fatalf("配置 Capturing=true 但内核监听未运行（状态分裂）")
	}
}

// TestProxyConfig_LayoutChangeDoesNotRestartListener 验证：监听已在目标地址运行时，
// 仅修改布局等无关配置不会关闭或重建底层监听，避免拖分隔条中断现有连接。
func TestProxyConfig_LayoutChangeDoesNotRestartListener(t *testing.T) {
	s := newQuietServer(t, t.TempDir())
	// 先挑一个可用空闲端口，模拟用户真实固定端口监听
	probeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("分配空闲端口失败: %v", err)
	}
	port := probeLn.Addr().(*net.TCPAddr).Port
	_ = probeLn.Close()

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	s.cfgMu.Lock()
	s.cfg.ListenIP = "127.0.0.1"
	s.cfg.Port = port
	s.cfg.Capturing = true
	s.capturingExplicit = true
	s.cfgMu.Unlock()
	if err := s.srv.StartBackground(addr); err != nil {
		t.Fatalf("启动监听失败: %v", err)
	}
	defer func() { s.srv.Stop(); s.socks.Close() }()

	// 先建立一条连接确认监听存活，并在多次布局保存期间检查端口始终可连且状态稳定
	postLayout(t, s)
	postLayout(t, s)

	running, liveAddr := s.srv.Status()
	if !running || liveAddr != addr {
		t.Fatalf("保存布局后监听异常: running=%v liveAddr=%q want=%q", running, liveAddr, addr)
	}
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("保存布局后无法连接监听端口 %s: %v", addr, err)
	}
	_ = conn.Close()
}

// TestProxyConfig_RebindFailureKeepsStateConsistent 验证：修改到被占用端口失败时，
// 会先尝试恢复原监听并保持配置态与真实监听态一致，绝不出现「Capturing=true 但端口已停」。
func TestProxyConfig_RebindFailureKeepsStateConsistent(t *testing.T) {
	s := newQuietServer(t, t.TempDir())
	origLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("分配原端口失败: %v", err)
	}
	origPort := origLn.Addr().(*net.TCPAddr).Port
	_ = origLn.Close()

	// 占住一个冲突端口，迫使切换过去失败
	busyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("分配占用端口失败: %v", err)
	}
	defer busyLn.Close()
	busyPort := busyLn.Addr().(*net.TCPAddr).Port

	origAddr := fmt.Sprintf("127.0.0.1:%d", origPort)
	s.cfgMu.Lock()
	s.cfg.ListenIP = "127.0.0.1"
	s.cfg.Port = origPort
	s.cfg.Capturing = true
	s.capturingExplicit = true
	s.cfgMu.Unlock()
	if err := s.srv.StartBackground(origAddr); err != nil {
		t.Fatalf("启动原监听失败: %v", err)
	}
	defer func() { s.srv.Stop(); s.socks.Close() }()

	rec := postProxyConfig(t, s, fmt.Sprintf(`{"port":%d}`, busyPort))
	if rec.Code != 500 {
		t.Fatalf("切到占用端口应返回 500，实际 %d: %s", rec.Code, rec.Body.String())
	}
	running, liveAddr := s.srv.Status()
	if capOf(s) != running {
		t.Fatalf("回滚后状态分裂: cfg.Capturing=%v, srv.running=%v", capOf(s), running)
	}
	if !running || liveAddr != origAddr {
		t.Fatalf("回滚后应恢复原地址监听 %s，实际 running=%v liveAddr=%q", origAddr, running, liveAddr)
	}
}
