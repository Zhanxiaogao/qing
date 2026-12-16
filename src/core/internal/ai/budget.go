package ai

// 上下文预算护栏。
//
// 为什么需要它：agent 循环每一轮都可能追加「工具结果」，而历史**只增不减**。
// 实测量级：MaxSteps 默认 30 × 单结果上限 64KB ≈ **1.9MB 文本**，远超任何模型窗口
// ⇒ provider 直接以「context too long」拒绝 ⇒ 该轮对话中断；更糟的是历史被存回
// 会话，**之后每一轮都会再失败**（粘性失败）。
//
// ① **只缩短旧工具结果**（工具结果是体积大头，且越旧越可丢）；
// ② 仍超预算则**按「组」从最旧丢消息**（组 = 一次 assistant(tool_calls) + 它的工具结果，
// 整组丢才不会留下孤儿 tool 消息 ⇒ 否则 provider 会因 tool_call_id 对不上而报错）；
// ③ 发送前裁剪，**历史本身不动**（早先的消息仍然存着，只是不再发给模型）。
//
// ⚠ 裁剪必须是「提供方无关」的：不同 provider 的窗口大小我们没有权威值，
// 所以用配置项 `TokenBudget` 当预算（默认 128000）。

import (
	"fmt"
	"strings"
)

// EstimateTokens 粗估一段文本的 token 数。
// 经验值：ASCII ≈ 4 字符/token；CJK ≈ 1.5 字符/token（即 字符数×2/3）。
// 宁可**高估**（早一点压缩比炸上下文好）。
func EstimateTokens(s string) int {
	if s == "" {
		return 0
	}
	ascii, other := 0, 0
	for _, r := range s {
		if r < 0x80 {
			ascii++
		} else {
			other++
		}
	}
	return ascii/4 + other*2/3 + 1
}

// EstimateMessagesTokens 估一组消息的 token（含每条固定的结构开销）。
func EstimateMessagesTokens(msgs []Message) int {
	total := 0
	for _, m := range msgs {
		total += EstimateTokens(m.Content) + 8 // 角色/工具名等结构开销
		for _, tc := range m.ToolCalls {
			total += EstimateTokens(tc.Function.Arguments) + EstimateTokens(tc.Function.Name) + 8
		}
	}
	return total
}

// TrimStats 记录本次裁剪做了什么（用于给用户一个可见的解释）。
type TrimStats struct {
	Shrunk  int  // 被缩短的旧工具结果条数
	Dropped int  // 被丢弃的消息条数（按「组」丢，这里记消息数）
	Trimmed bool // 是否发生了任何裁剪
}

// trimKeepTail 是「最近这么多条消息永不裁剪」的保底（当前任务上下文）。
const trimKeepTail = 6

// trimShrinkSizes 是旧工具结果被逐级压缩到的目标字符数（从宽到紧）。
var trimShrinkSizes = []int{2000, 800}

// trimMarker 是缩短/丢弃后留下的标记（断言会核对它）。
const (
	trimShrinkMarker = "[已缩短以节省上下文]"
	trimDropMarker   = "[已省略更早的对话]"
)

func isToolResult(m Message) bool {
	if m.Role == RoleTool {
		return true
	}
	// 文本工具协议下工具结果走 user 角色，带固定前缀。
	return m.Role == RoleUser && strings.HasPrefix(m.Content, "工具 ") && strings.Contains(m.Content, " 返回：\n")
}

// TrimMessages 把要发给模型的消息裁到预算内。返回**新切片**（不改入参）。
// budget <= 0 时用 DefaultTokenBudget。
func TrimMessages(msgs []Message, budget int) ([]Message, TrimStats) {
	var st TrimStats
	out := append([]Message{}, msgs...)
	if budget <= 0 {
		budget = DefaultTokenBudget
	}
	if EstimateMessagesTokens(out) <= budget {
		return out, st
	}

	// ① 缩短旧工具结果（保留最近 trimKeepTail 条不动），逐级加压。
	for _, size := range trimShrinkSizes {
		if EstimateMessagesTokens(out) <= budget {
			break
		}
		for i := range out {
			if i >= len(out)-trimKeepTail {
				break // 只动「较旧」的
			}
			if out[i].Role == RoleSystem || !isToolResult(out[i]) {
				continue
			}
			if len(out[i].Content) <= size {
				continue
			}
			orig := len(out[i].Content)
			out[i].Content = out[i].Content[:size] +
				fmt.Sprintf("\n%s（原 %d 字符，完整内容请用工具重新读取）", trimShrinkMarker, orig)
			st.Shrunk++
		}
	}
	if st.Shrunk > 0 {
		st.Trimmed = true
	}
	if EstimateMessagesTokens(out) <= budget {
		return out, st
	}

	// ② 仍超 ⇒ 按「组」从最旧丢（system 永远保留；最后一组永远保留）。
	groups := groupMessages(out[1:]) // out[0] 是 system
	head := out[:1]
	dropGroups := 0
	// 从最旧开始丢，直到估算值进预算（至少保留最后一组）。
	for dropGroups < len(groups)-1 {
		// 试算：丢掉前 dropGroups+1 组后的总量
		var probe []Message
		probe = append(probe, head...)
		probe = append(probe, Message{Role: RoleSystem, Content: trimDropMarker})
		for _, g := range groups[dropGroups+1:] {
			probe = append(probe, g...)
		}
		if EstimateMessagesTokens(probe) <= budget {
			break
		}
		dropGroups++
	}
	if dropGroups > 0 {
		kept := make([]Message, 0, len(out))
		kept = append(kept, head...)
		kept = append(kept, Message{Role: RoleSystem, Content: trimDropMarker})
		for _, g := range groups[dropGroups:] {
			kept = append(kept, g...)
		}
		for i := 0; i < dropGroups; i++ {
			st.Dropped += len(groups[i])
		}
		st.Trimmed = true
		out = kept
	}
	return out, st
}

// groupMessages 把消息切成「可整体丢弃」的组：
// assistant(with tool_calls) 与紧随其后的 tool 结果属于同一组（整组丢才不会留孤儿）。
func groupMessages(msgs []Message) [][]Message {
	var groups [][]Message
	i := 0
	for i < len(msgs) {
		if msgs[i].Role == RoleAssistant && len(msgs[i].ToolCalls) > 0 {
			j := i + 1
			for j < len(msgs) && msgs[j].Role == RoleTool {
				j++
			}
			groups = append(groups, msgs[i:j])
			i = j
			continue
		}
		groups = append(groups, msgs[i:i+1])
		i++
	}
	return groups
}

// LooksLikeContextTooLong 判断错误是否像「请求超出模型上下文」。
func LooksLikeContextTooLong(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	for _, kw := range []string{
		"context length", "context_length", "maximum context", "max context",
		"too many tokens", "token limit", "context window", "reduce the length",
		"prompt is too long", "request too large", "413",
	} {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}
