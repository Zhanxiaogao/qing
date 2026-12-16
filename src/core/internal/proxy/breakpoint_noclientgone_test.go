package proxy

// ：断点「没点放行却在 15s 自动放行」的回归测试。
//
// 实测根因（用户报障 + 真机抓包取证）：
// App 用 okhttp（读超时 15s），断点把响应挂起后 App 到点自己断流
// ⇒ h2 的 r.Context 被取消 ⇒ 上一版 waitPendingAction 里的 `case <-doneCh`
// 立即返回 timedOut=true ⇒ 待办从执行器里瞬间消失，用户看到「没点放行就放行了」。
//
// 修法：把 ctx / 连接存活探测两个分支整体移除，只保留「用户处置」与「超时」。
//
// ⚠ 复核教训：
// 本文件最初的 TestWaitPendingAction_IgnoresClientGone 是**死断言** ——
// 它建了一个已 cancel 的 ctx，却从未传给被测函数（只写了 `_ = ctx` 消警告），
// 删掉全部 ctx 代码它照样绿，等于什么都没测。
// 现在改成三条**真能红**的测试：
// 1. 源码守门（HasNoClientGoneSignal）：签名必须是 (p, timeout) 两参、
// 函数体内不许出现 doneCh / aliveCh / ctx.Done / alive，
// 且客户端断开感知的三个符号（bpLiveness / connAliveProbe /
// bpAlivePollInterval）必须已删除 —— 有人把机制加回来就会红。
// 2. 行为测试（WaitsForUserAction）：用户处置到达前，等待方必须一直等着。
// ⚠ 它**不注入 ctx**（签名里已无 ctx 可接），所以它证明的是「等满了这 60ms」，
// 不是「ctx 取消不影响等待」—— 后者由第 1 条的源码守门负责。
// 3. 行为测试（WaitsFullTimeout）：没有任何信号时必须等满设定超时。
//
// 三条互补：守门管结构，行为管时长；缺任一条都有盲区。

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// srcFilePath 按「本测试文件所在目录」定位同包源码文件。
//
// 为什么不能直接 os.ReadFile("breakpoint.go")：
// 那依赖 cwd 是包目录。`go test` 确实会切到包目录，但项目发版闸门
// 当测试二进制以 -c 编译并在模块根目录运行时，
// 相对路径会 open 失败 ⇒ 稳定红。
// 用 runtime.Caller 拿本文件绝对路径，两种运行方式都对。
func srcFilePath(name string) string {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		return name
	}
	return filepath.Join(filepath.Dir(thisFile), name)
}

// 源码守门：waitPendingAction 不得再接收 ctx / 连接存活探测参数。
//
// 为什么用扫源码而不是纯行为：参数被移除后，行为测试无法表达「如果有人把
// ctx 分支加回来会怎样」—— 因为那时候签名已经变了、测试根本编译不过。
// 扫源码能在「有人改回去」的第一时间变红，且不依赖具体实现细节。
func TestWaitPendingAction_HasNoClientGoneSignal(t *testing.T) {
	b, err := os.ReadFile(srcFilePath("breakpoint.go"))
	if err != nil {
		t.Fatalf("读 breakpoint.go 失败: %v", err)
	}
	src := string(b)

	// 1) 签名里不许有 ctx / bpLiveness / alive 参数
	const sig = "func (s *Server) waitPendingAction(p *PendingBreakpoint, timeout time.Duration)"
	if !strings.Contains(src, sig) {
		t.Fatal("waitPendingAction 的签名变了 —— 必须保持 (p, timeout) 两参，" +
			"不得重新引入 ctx / 存活探测（那会让客户端断开时提前放行）")
	}

	// 2) 把扫描范围**收窄到函数体**，避免 breakpoint.go 他处（或注释）出现同名标识符时误报。
	// 取从签名开始、到下一个顶层 `func ` 之前的那一段。
	body := funcBodyAfter(src, sig)
	if body == "" {
		t.Fatal("无法定位 waitPendingAction 函数体 —— 源码结构变了，请更新本测试的定位逻辑")
	}
	// 2a) 函数体内不许出现这两个 channel
	if strings.Contains(body, "doneCh") || strings.Contains(body, "aliveCh") {
		t.Fatal("waitPendingAction 里又出现了 doneCh / aliveCh —— " +
			"客户端断开会把待办提前放走（15s 自动放行的根因）")
	}
	// 2b) 也不许再出现 ctx.Done / 存活探测调用
	for _, bad := range []string{"ctx.Done()", "alive()"} {
		if strings.Contains(body, bad) {
			t.Fatalf("waitPendingAction 里又出现了 %q —— 客户端断开感知不应存在", bad)
		}
	}

	// 3) 类型与常量也应已删除（全文件扫，因为这些符号本就只属于这套机制）
	for _, dead := range []string{"type bpLiveness", "func connAliveProbe", "bpAlivePollInterval"} {
		if strings.Contains(src, dead) {
			t.Fatalf("残留已删除的符号 %q —— 客户端断开感知不应存在", dead)
		}
	}
}

// funcBodyAfter 从 src 中 sig 之后开始，截到下一个顶层 `func ` 之前。
// 用来把「源码守门」的扫描范围收窄到单个函数体，避免同名标识符在别处出现时误报。
//
// 边界说明：
// - 只认**行首** `func `，缩进的函数字面量（`\n\tfunc(`）不会误截；
// - 若 sig 是文件里最后一个函数，返回「到文件尾」—— 范围变大、不会漏检；
// - 切点在下一个函数的声明处，因此**下一个函数的文档注释**会被一并纳入。
// 这已是「全文件」到「单函数」的大幅收窄；真要彻底归零需解析 AST，
// 对一个守门测试而言不划算，故接受这个边界。
func funcBodyAfter(src, sig string) string {
	i := strings.Index(src, sig)
	if i < 0 {
		return ""
	}
	rest := src[i+len(sig):]
	// 下一个顶层函数（行首 func）
	j := strings.Index(rest, "\nfunc ")
	if j < 0 {
		return rest
	}
	return rest[:j]
}

// 行为测试：用户处置到达前的这段时间里，等待方必须**一直等着**，不许提前返回。
//
// ⚠ 命名说明：本测试**不注入 ctx** —— 因为被测函数的
// 签名里已经没有 ctx 可接（那正是修复本身）。所以它证明的是「60ms 后才处置，
// 等待方确实等满了这 60ms」，而不是「ctx 取消不影响等待」。
// 「不许把客户端断开感知加回来」由上面的源码守门（HasNoClientGoneSignal）负责，
// 两者互补：守门管结构，本测试管行为。
func TestWaitPendingAction_WaitsForUserAction(t *testing.T) {
	s := &Server{}
	p := newTestPending(s)

	// 60ms 后用户才处置。若实现有任何「提前放行」的旁路，会在这之前返回 timedOut。
	go func() {
		time.Sleep(60 * time.Millisecond)
		s.ResolvePending(p.ID, &BreakpointAction{Action: "resume"})
	}()

	begin := time.Now()
	act, timedOut := s.waitPendingAction(p, 2*time.Second)
	elapsed := time.Since(begin)

	if timedOut {
		t.Fatalf("不应按超时返回（等了 %v）—— 用户处置到达前不许提前放行", elapsed)
	}
	if act == nil || act.Action != "resume" {
		t.Fatalf("应当等到用户的 resume 处置，实际 act=%#v", act)
	}
	if elapsed < 50*time.Millisecond {
		t.Fatalf("等待时长 %v 过短 —— 存在提前返回的旁路", elapsed)
	}
}

// 没有任何信号时必须等满超时（不能因为「看起来没人在等」就提前返回）。
func TestWaitPendingAction_WaitsFullTimeout(t *testing.T) {
	s := &Server{}
	p := newTestPending(s)

	const timeout = 120 * time.Millisecond
	begin := time.Now()
	act, timedOut := s.waitPendingAction(p, timeout)
	elapsed := time.Since(begin)

	if !timedOut {
		t.Fatalf("无处置时应超时返回，实际 act=%#v", act)
	}
	// 允许调度误差，但不能明显短于设定值（15s 事故正是「远短于设定超时」）
	if elapsed < timeout-20*time.Millisecond {
		t.Fatalf("等待 %v 明显短于超时 %v —— 存在提前返回", elapsed, timeout)
	}
}
