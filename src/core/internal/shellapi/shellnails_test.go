package shellapi

// 接缝 C（spec #18「Testing Decisions」）：壳 Eval 字面量钉子（工单 #24）。
//
// Windows 桌面壳（src/core/cmd/desktop）包里的测试只在 Windows 平台编译，而 CI 没有
// Windows runner、crosscheck 的 Go 测试只跑 ./internal/...——钉子因此放在本包
// （平台无关、CI 实际执行），读取 Windows 壳的源码**文本**断言字面量逐字存在。
//
// 字面量与 e2e 假壳夹具共用同一份入库来源：testdata/shell-contract.json。
// 本文件只做验证：不手抄任何 Eval 字面量；开窗函数名一律从 Specs 表推导。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// desktopDir 是 Windows 壳源码目录（go test 的 cwd 恒为本包目录 src/core/internal/shellapi）。
const desktopDir = "../../cmd/desktop"

// evalFilePrefix 约定契约条目 file 字段的取值域：仓库根相对路径，且必须指向 Windows 壳。
const evalFilePrefix = "src/core/cmd/desktop/"

// desktopSources 拼接 Windows 壳的生产源码文本（跳过子目录与 _test.go——测试不是注入代码）。
func desktopSources(t *testing.T) string {
	t.Helper()
	entries, err := os.ReadDir(desktopDir)
	if err != nil {
		t.Fatalf("读 Windows 壳源码目录失败：%v", err)
	}
	var sb strings.Builder
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(desktopDir, name))
		if err != nil {
			t.Fatalf("读 Windows 壳源码 %s 失败：%v", name, err)
		}
		sb.Write(b)
		sb.WriteByte('\n')
	}
	return sb.String()
}

// TestShellEvalsPinnedInWindowsShellSource 锁定壳 → 页面方向的契约：
// 契约来源恰好 11 条字面量 Eval（Windows 壳 11 处字面量 .Eval( 调用点 + 1 处
// wmEvalPending 队列派发点 w.Eval(js)）；每条在其声明的壳源文件里逐字存在。
// 壳侧改动任何一段字面量、或新增/删减 Eval 调用点而不对账契约来源，都在这里失败（接缝 C 的钉子）。
func TestShellEvalsPinnedInWindowsShellSource(t *testing.T) {
	evals := ShellEvals()
	if len(evals) != 11 {
		t.Fatalf("壳 Eval 契约条数 = %d，want 11（Windows 壳共 11 处字面量 Eval）", len(evals))
	}
	seen := map[string]bool{}
	for _, e := range evals {
		if e.ID == "" || e.Script == "" {
			t.Fatalf("Eval 条目缺 id 或 script：%+v", e)
		}
		if seen[e.ID] {
			t.Errorf("Eval id 重复：%s", e.ID)
		}
		seen[e.ID] = true
		if !strings.HasPrefix(e.File, evalFilePrefix) {
			t.Errorf("Eval %s 的 file = %q，必须以 %s 开头", e.ID, e.File, evalFilePrefix)
		}
		b, err := os.ReadFile(filepath.Join(desktopDir, filepath.Base(e.File)))
		if err != nil {
			t.Fatalf("读壳源文件 %s 失败：%v", e.File, err)
		}
		srcText := strings.ReplaceAll(string(b), "\r\n", "\n")
		if !strings.Contains(srcText, e.Script) {
			t.Errorf("Eval %q（%s）未在壳源码中逐字出现——壳侧改了字面量或契约来源抄错：\n%s",
				e.ID, e.File, e.Script)
		}
	}
	// 完整性双向钉：壳源码字面量 .Eval( 调用点总数 == 契约条数（扣除 wmEvalPending 的 1 处 w.Eval(js) 队列派发点）。
	// 壳里多一处 = 有字面量没钉住；契约多一条 = 来源过期（或把注释/别的调用误当 Eval 调用点）。
	all := desktopSources(t)
	dispatchers := strings.Count(all, ".Eval(js)")
	if dispatchers != 1 {
		t.Errorf("Windows 壳源码 .Eval(js) 队列派发点 = %d，want 1", dispatchers)
	}
	if got := strings.Count(all, ".Eval(") - dispatchers; got != len(evals) {
		t.Errorf("Windows 壳源码字面量 .Eval( 调用点 = %d，契约条数 = %d——两侧不一致，须人工对账", got, len(evals))
	}
}

// injectedGroups 是注入名单 group 字段的取值域（contract.go 的 InjectedFunction.Group 注释）。
var injectedGroups = map[string]bool{
	"openWindow":    true, // Specs 独立窗口表的开窗函数
	"activate":      true, // 断点执行器置前（activateBreakpointExec / activateBreakpointResp）
	"windowControl": true, // 窗口控制（winMinimize 等，Windows 壳注入、mac 壳走系统红绿灯）
	"childClose":    true, // 子窗自关闭（childWinClose 等）
}

// TestInjectedFunctionsPinnedInWindowsShell 锁定假壳夹具注入名单（契约来源
// injectedFunctions）：名单里每个名字都真实出现在 Windows 壳的注入代码里
// （Bind("<名>" 形态，含尾引号防前缀误配），且名单以 Specs 独立窗口表为准
// 覆盖全部开窗函数——期望集从 Specs 推导，本测试不手抄窗口表。
func TestInjectedFunctionsPinnedInWindowsShell(t *testing.T) {
	fns := InjectedFunctions()
	if len(fns) == 0 {
		t.Fatal("假壳注入名单为空——假壳夹具将无函数可注入")
	}
	seen := map[string]string{}
	for _, f := range fns {
		if f.Name == "" {
			t.Fatalf("注入条目缺 name：%+v", f)
		}
		if !injectedGroups[f.Group] {
			t.Errorf("注入名单 %s 的 group = %q，不在约定取值域 %v", f.Name, f.Group, injectedGroups)
		}
		if prev, dup := seen[f.Name]; dup {
			t.Errorf("注入名单名字重复：%s（%s 与 %s）", f.Name, prev, f.Group)
		}
		seen[f.Name] = f.Group
	}
	all := desktopSources(t)
	for _, name := range InjectedFunctionNames() {
		if !strings.Contains(all, `Bind("`+name+`"`) {
			t.Errorf("注入名单里的 %s 未出现在 Windows 壳的注入代码中（应有 Bind(%q），名单与壳漂移", name, name)
		}
	}
	// 覆盖性：独立窗口表的全部开窗函数都必须在名单里，且分组为 openWindow。
	covered := 0
	for _, s := range Specs {
		group, ok := seen[s.Name]
		if !ok {
			t.Errorf("Specs 开窗函数 %s 不在注入名单里（名单须覆盖独立窗口表全部 %d 项）", s.Name, len(Specs))
			continue
		}
		if group != "openWindow" {
			t.Errorf("Specs 开窗函数 %s 的注入分组 = %q，want openWindow", s.Name, group)
		}
		covered++
	}
	if covered != len(Specs) {
		t.Fatalf("注入名单覆盖开窗函数 %d / %d", covered, len(Specs))
	}
}
