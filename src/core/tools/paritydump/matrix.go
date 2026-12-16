package main

// paritydump 纯函数层（工单 #14）：矩阵文档的渲染、生成段拼接、caps 与契约比对。
// 全部无 IO、无全局态——main.go 只做 flag 解析 / 文件读写 / HTTP GET 的接线，
// 这三个函数是可以单测的全部逻辑（见 matrix_test.go：期望值是手写字面量）。

import (
	"encoding/json"
	"fmt"
	"strings"

	"qing/core/internal/shellapi"
)

// renderWindowsTable 把 shellapi.Specs（或任意 Spec 切片）渲染成
// 跨端窗口能力矩阵 Markdown 表格。
//
// 列设计：前 8 列是**契约字段**（Spec 的逐一投影，两壳共享的单一事实），
// Windows / macOS 两列恒为 ✅——它们的含义不是「手工核对过的状态」，而是
// 结构性事实：
// - Windows：该行出自 Windows 壳实际 Bind 集（shellapi_test.go 的
// windowsSpecBaseline / windowsTitleBaseline 逐字基准锁定）；
// - macOS：mac 壳经 winmgr 表驱动消费同一张 Specs 表（注册 Ops 后
// GET /api/shell/caps 即返回本表；macos.yml 冒烟对 caps 做全量比对）。
//
// 已知的现实偏差（如 mac 标题栏明暗、多实例动态标题）**不在表里打 ❌**：
// 表 = 契约，偏差 = 现实，偏差一律写进文档的手写「已知边角」段（见
// PLATFORM-PARITY.md 维护规则）。这样 Specs 加一行 → 重跑生成 → 两端
// 自动同列，文档永不与代码脱节。
func renderWindowsTable(specs []shellapi.Spec) string {
	var b strings.Builder
	b.WriteString("| # | Bind 名 | 标题 | 路由 | 几何 key | 默认尺寸 | 多实例 | 关闭策略 | Windows | macOS |\n")
	b.WriteString("|---:|---|---|---|---|---|---|---|:---:|:---:|\n")
	for i, s := range specs {
		multi := "—"
		if s.MultiInstance {
			multi = "是（按 id）"
		}
		closePolicy := "隐藏 LRU"
		if s.DestroyOnClose {
			closePolicy = "销毁"
		}
		// 多实例路由带 ?id= 占位（PathFor 会拼 QueryEscape(id)，表里用 … 表示）
		path := s.Path
		if s.MultiInstance {
			path += "?id=…"
		}
		fmt.Fprintf(&b, "| %d | `%s` | %s | %s | `%s` | %d×%d | %s | %s | ✅ | ✅ |\n",
			i+1, s.Name, s.Title, path, s.GeomKey, s.DefaultW, s.DefaultH, multi, closePolicy)
	}
	return strings.TrimRight(b.String(), "\n")
}

// 生成段标记：文档里 `<!-- BEGIN GENERATED:<id> … -->` 与
// `<!-- END GENERATED:<id> … -->` 之间是机器段，其余是手写段。
// BEGIN 行允许尾注（生成器写入了来源与重生成命令提示），END 行同样允许；
// 判定只看前缀与整行是否以 --> 收尾。
const (
	genBeginMark = "<!-- BEGIN GENERATED:"
	genEndMark   = "<!-- END GENERATED:"
)

func isMarkerLine(line, prefix, id string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, prefix+id) && strings.HasSuffix(t, "-->")
}

// spliceGeneratedSection 把 doc 中 id 段的内容整体替换为 content（标记行保留）。
// 标记缺失 / 顺序颠倒时报错——宁可失败也不静默写坏文档。
// 幂等：同 content 重复拼接结果不变（测试锁定）。
func spliceGeneratedSection(doc, id, content string) (string, error) {
	lines := strings.Split(doc, "\n")
	begin, end := -1, -1
	for i, line := range lines {
		switch {
		case isMarkerLine(line, genBeginMark, id):
			if begin >= 0 {
				return "", fmt.Errorf("GENERATED 段 %q 出现多个 BEGIN 标记", id)
			}
			begin = i
		case isMarkerLine(line, genEndMark, id):
			if end >= 0 {
				return "", fmt.Errorf("GENERATED 段 %q 出现多个 END 标记", id)
			}
			end = i
		}
	}
	switch {
	case begin < 0 && end < 0:
		return "", fmt.Errorf("文档缺少 GENERATED 段 %q 的 BEGIN/END 标记（先在文档里放一对标记）", id)
	case begin < 0:
		return "", fmt.Errorf("GENERATED 段 %q 缺 BEGIN 标记", id)
	case end < 0:
		return "", fmt.Errorf("GENERATED 段 %q 缺 END 标记", id)
	case end < begin:
		return "", fmt.Errorf("GENERATED 段 %q 的 END 标记在 BEGIN 之前", id)
	}
	out := make([]string, 0, len(lines)+8)
	out = append(out, lines[:begin+1]...)
	out = append(out, strings.Split(strings.TrimRight(content, "\n"), "\n")...)
	out = append(out, lines[end:]...)
	return strings.Join(out, "\n"), nil
}

// capsResponse 是 GET /api/shell/caps 的响应 shape。windows 元素直接消费
// shellapi.CapsWindow（caps 投影的单一定义源，此前本地 struct 副本已删）——
// uisrv 的 caps 实现（map 构造）与本结构、shellapi.CapsWindow 三处 shape
// 契约互为镜像，改键集须同步（uisrv 契约测试 + 本包 compareCaps 双向锁定）。
type capsResponse struct {
	OK      bool                  `json:"ok"`
	Shell   bool                  `json:"shell"`
	Ops     []string              `json:"ops"`
	Windows []shellapi.CapsWindow `json:"windows"`
}

// wantOps 是 Ops 接口的全部能力位，单一来源 shellapi.OpsNames（与 uisrv caps
// 实现同源，杜绝两处手写漂移）。语义不变：caps.ops 必须恰好含这些位，缺一
// 多一都报 mismatch（见 compareCaps 的双向比对）。
var wantOps = func() map[string]bool {
	m := make(map[string]bool, 4)
	for _, op := range shellapi.OpsNames() {
		m[op] = true
	}
	return m
}()

// compareCaps 把一个 caps 响应与契约表（shellapi.Specs）逐字段比对，
// 返回全部 mismatch 文案（空 = 一致）。这是「文档不腐化」的运行时锚：
// macos.yml 起 .app 后用本函数断言壳能力全量；gen 模式带 -caps-url 时
// 也先跑它，壳与契约漂移就不允许生成文档。
func compareCaps(capsJSON []byte, specs []shellapi.Spec) []string {
	var caps capsResponse
	if err := json.Unmarshal(capsJSON, &caps); err != nil {
		return []string{"caps 响应不是合法 JSON：" + err.Error()}
	}
	var mism []string
	if !caps.OK {
		mism = append(mism, "caps.ok 应为 true")
	}
	if !caps.Shell {
		mism = append(mism, "caps.shell 应为 true（无壳时端点 501，先确认起的是桌面壳而非 headless 内核）")
	}
	gotOps := map[string]bool{}
	for _, op := range caps.Ops {
		gotOps[op] = true
	}
	for op := range wantOps {
		if !gotOps[op] {
			mism = append(mism, "caps.ops 缺能力位："+op)
		}
	}
	for op := range gotOps {
		if !wantOps[op] {
			mism = append(mism, "caps.ops 多出未知能力位："+op)
		}
	}
	if len(caps.Windows) != len(specs) {
		mism = append(mism, fmt.Sprintf("caps.windows 数量 %d，Specs 全表 %d", len(caps.Windows), len(specs)))
	}
	byName := make(map[string]shellapi.Spec, len(specs))
	for _, s := range specs {
		byName[s.Name] = s
	}
	seen := make(map[string]bool, len(caps.Windows))
	for _, w := range caps.Windows {
		if seen[w.Name] {
			mism = append(mism, "caps.windows 重复项："+w.Name)
		}
		seen[w.Name] = true
		s, ok := byName[w.Name]
		if !ok {
			mism = append(mism, "caps.windows 多出 Specs 之外的窗口："+w.Name)
			continue
		}
		fields := []struct {
			label string
			got   any
			want  any
		}{
			{"path", w.Path, s.Path},
			{"geomKey", w.GeomKey, s.GeomKey},
			{"defaultW", w.DefaultW, s.DefaultW},
			{"defaultH", w.DefaultH, s.DefaultH},
			{"multiInstance", w.MultiInstance, s.MultiInstance},
			{"destroyOnClose", w.DestroyOnClose, s.DestroyOnClose},
		}
		for _, f := range fields {
			if f.got != f.want {
				mism = append(mism, fmt.Sprintf("caps windows[%s] %s = %v，Specs = %v", w.Name, f.label, f.got, f.want))
			}
		}
	}
	for _, s := range specs {
		if !seen[s.Name] {
			mism = append(mism, "caps.windows 缺窗口："+s.Name)
		}
	}
	return mism
}
