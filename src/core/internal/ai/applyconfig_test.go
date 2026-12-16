package ai

import (
	"testing"
	"time"
)

// ApplyConfig 是配置快照的**唯一生效入口**（初始化与热同步都走它）。
//
// 为什么要有它：此前这四个字段各有一个 setter、各记各的生效时机，
// MCP 侧只在 initMCP 里设过一次 ⇒ 用户改了权限档/工作目录/工具输出上限/审批超时
// 都得「重置 Token」才生效。实测过最危险的方向：把档位改成 readonly 之后，
// MCP 写工具**照样执行**。
func TestApplyConfig_AppliesWholeSnapshot(t *testing.T) {
	r := NewRunner(nil, NewRegistry())
	r.ApplyConfig(`D:\work`, 2048, PermReadOnly, 42*time.Second)

	if got := r.Permission_(); got != PermReadOnly {
		t.Fatalf("权限档 = %q，期望 %q", got, PermReadOnly)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.WorkDir != `D:\work` {
		t.Fatalf("WorkDir = %q", r.WorkDir)
	}
	if r.ToolOutputLimit != 2048 {
		t.Fatalf("ToolOutputLimit = %d", r.ToolOutputLimit)
	}
	if r.ApprovalTimeout != 42*time.Second {
		t.Fatalf("ApprovalTimeout = %v", r.ApprovalTimeout)
	}
}

// ⭐ 安全性质：非法 / 空的权限档**绝不能**覆盖掉已有的权限门。
// 权限档是安全边界，一次坏输入把它弄松 = 只读锁被打开。
func TestApplyConfig_NeverWidensPermissionGate(t *testing.T) {
	r := NewRunner(nil, NewRegistry())
	r.SetPermission(PermReadOnly)

	for _, bad := range []string{"", "root", "FULL", "ReadOnly", "只读"} {
		r.ApplyConfig(`D:\work`, 1024, bad, 30*time.Second)
		if got := r.Permission_(); got != PermReadOnly {
			t.Fatalf("传入非法权限档 %q 后被改成了 %q —— 权限门不许被坏输入弄松", bad, got)
		}
	}

	// 合法档位照常生效（别把门焊死）
	r.ApplyConfig(`D:\work`, 1024, PermFull, 30*time.Second)
	if got := r.Permission_(); got != PermFull {
		t.Fatalf("合法档位应生效，实得 %q", got)
	}
}

// 零值语义：工具输出上限 <=0 不动（不悄悄放宽/清零）；审批超时 <=0 用默认。
func TestApplyConfig_ZeroValueSemantics(t *testing.T) {
	r := NewRunner(nil, NewRegistry())
	r.ApplyConfig(`D:\work`, 4096, PermApprove, 90*time.Second)

	r.ApplyConfig(`D:\work`, 0, PermApprove, 0)

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ToolOutputLimit != 4096 {
		t.Fatalf("toolOutputLimit<=0 应保持原值 4096，实得 %d", r.ToolOutputLimit)
	}
	if r.ApprovalTimeout != time.Duration(DefaultApprovalTimeoutSec)*time.Second {
		t.Fatalf("approvalTimeout<=0 应用默认 %ds，实得 %v", DefaultApprovalTimeoutSec, r.ApprovalTimeout)
	}
}

// 对话进行中也可切 —— 与 SetPermission 的承诺一致（注释原话）。
func TestApplyConfig_WorksMidFlight(t *testing.T) {
	r := NewRunner(nil, NewRegistry())
	r.ApplyConfig("", 0, PermFull, 0)
	r.ApplyConfig("", 0, PermReadOnly, 0)
	if got := r.Permission_(); got != PermReadOnly {
		t.Fatalf("进行中切换未生效，实得 %q", got)
	}
}
