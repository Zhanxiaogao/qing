package proxy

// 会话「用户元数据」：高亮与备注。
//
// 为什么放在后端，而不是像「收藏」那样只留前端 localStorage：
// 见 SPEC/ref §5
// /api/flows 下拉到的数据上做的 —— 只存前端的话，刷新后 state.flows 由后端重建，
// 用户会看到"刚设的高亮/备注没了"，并顺理成章地认为"搜索条件不生效"；
// 2. 多窗口（主窗口 / 详情窗口 / 断点窗口）要看到同一份数据；
//
// 写入口同样**先校验后落库**（与 A9 过滤表达式同一原则）：
// 非法高亮值一律 400 拒绝，绝不让"存进去了但没人认识"的值进内存 ——
// 那会让「高亮」这条搜索条件永远搜不出东西，正是本轮要消灭的那类问题。

import "fmt"

// 高亮的合法取值。
//
// 见 SPEC/ref §5
// 因为界面真正决定显示什么的是枚举，不是文档措辞。若将来要跟文档走，只需改这里 + 前端标签表。
const (
	HighlightNone   = ""       // 无高亮
	HighlightRed    = "red"    // 红色
	HighlightYellow = "yellow" // 黄色
	HighlightGreen  = "green"  // 绿色
	HighlightBlue   = "blue"   // 蓝色
	HighlightTeal   = "teal"   // 青色
	HighlightStrike = "strike" // 划线（删除线）
)

var highlightValues = []string{
	HighlightNone,
	HighlightRed,
	HighlightYellow,
	HighlightGreen,
	HighlightBlue,
	HighlightTeal,
	HighlightStrike,
}

// HighlightValues 返回合法高亮值的**副本**（供界面/测试取用，避免外部改到内部切片）。
func HighlightValues() []string {
	out := make([]string, len(highlightValues))
	copy(out, highlightValues)
	return out
}

// ValidateHighlight 校验一个高亮值。空串 = 取消高亮，合法。
func ValidateHighlight(v string) error {
	for _, x := range highlightValues {
		if v == x {
			return nil
		}
	}
	return fmt.Errorf("不支持的高亮取值：%q（可用：red / yellow / green / blue / teal / strike，留空 = 取消高亮）", v)
}

// FlowMetaPatch 描述一次「批量改会话元数据」要做的事。nil 字段 = 该项不改。
//
// 为什么用 patch 语义而不是两个方法：界面是多选后统一设置，将来还可能要
// 「只改备注不动高亮」这类组合；patch 能表达"哪项不动"，也便于继续加字段
// 而不必再开一个端点。
type FlowMetaPatch struct {
	Highlight *string
	Remark    *string
	// Read 是「已阅」标记。用指针表达"这次不动它"，
	// 与 Highlight / Remark 同一套 patch 语义。
	Read *bool
}

// PatchFlows 按 id 批量修改会话元数据，返回实际改到的条数。
//
// 语义与界面一致：**空 ids、或一个都没命中 → 返回 0**，不报错 ——
// 会话可能已因 5000 条上限被淘汰，这属于正常情形，不该让界面弹错误框。
//
// 锁的说明：本函数在 s.mu 写锁内改 f.Highlight / f.Remark。
// 这两个字段**只有**本函数会写（代理转发路径从不碰它们），
// 而读侧（Flows / FlowByID → Summary / cloneFlow）都在读锁内 —— 所以这两个字段
// 不存在与代理 goroutine 的竞争，可以安全地在锁内原地改。
func (s *Server) PatchFlows(ids []string, p FlowMetaPatch) int {
	if len(ids) == 0 {
		return 0
	}
	n := 0
	s.mu.Lock()
	for _, id := range ids {
		f := s.flowIdx[id]
		if f == nil {
			continue
		}
		if p.Highlight != nil {
			f.Highlight = *p.Highlight
		}
		if p.Remark != nil {
			f.Remark = *p.Remark
		}
		if p.Read != nil {
			f.Read = *p.Read
		}
		n++
	}
	s.mu.Unlock()
	return n
}
