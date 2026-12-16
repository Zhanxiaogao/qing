package ai

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// 出厂默认：什么都没配时也要给出可用的护栏值与默认发送模式。
func TestStoreDefaults(t *testing.T) {
	s := NewStoreInDir(t.TempDir())
	snap := s.Snapshot()
	if snap.MaxSteps != DefaultMaxSteps || snap.DefaultPermission != PermApprove {
		t.Fatalf("默认值不对: steps=%d perm=%q", snap.MaxSteps, snap.DefaultPermission)
	}
	if snap.SendMode != SendModeQueue {
		t.Fatalf("默认发送模式应为 %q，实得 %q", SendModeQueue, snap.SendMode)
	}
	if DefaultSystemPrompt == "" {
		t.Fatal("默认系统提示词不应为空")
	}
	if snap.Configured {
		t.Fatal("没配任何 profile 时 Configured 应为 false")
	}
	if snap.Profiles == nil {
		t.Fatal("Profiles 应为空切片而非 nil")
	}
}

// 局部更新：只覆盖请求里真带了的键。
func TestStorePartialUpdate(t *testing.T) {
	dir := t.TempDir()
	s := NewStoreInDir(dir)
	active := "p1"
	if _, err := s.Update(UpdateInput{ActiveID: &active}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	snap := s.Snapshot()
	if snap.ActiveID != "p1" {
		t.Fatalf("ActiveID 未生效: %q", snap.ActiveID)
	}
	if snap.MaxSteps != DefaultMaxSteps {
		t.Fatalf("未指定的字段被覆盖了: %d", snap.MaxSteps)
	}
	// 重新打开（走磁盘）后仍在。
	s2 := NewStoreInDir(dir)
	if got := s2.Snapshot().ActiveID; got != "p1" {
		t.Fatalf("重新载入 ActiveID = %q", got)
	}
}

// 严格解析：写错字段名当场报错，而不是静默落一份空配置。
func TestDecodeUpdateStrictAndNonEmpty(t *testing.T) {
	if _, err := DecodeUpdate([]byte(`{"maxStepz":5}`)); err == nil {
		t.Fatal("未知字段应报错")
	}
	if _, err := DecodeUpdate([]byte(`{}`)); err == nil {
		t.Fatal("空更新应报错")
	}
	if _, err := DecodeUpdate([]byte(`{"maxSteps":5}`)); err != nil {
		t.Fatalf("合法更新被拒: %v", err)
	}
}

// Key 往返：明文进 → 磁盘上无明文 → hasKey=true → ResolveKey 还原。
func TestProfileKeyRoundTrip(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("linux 无密钥加密通道（dpapi_stub 落 plain）")
	}
	dir := t.TempDir()
	s := NewStoreInDir(dir)
	const secret = "sk-secret-1234567890"
	profiles := []Profile{{
		ID: "p1", Name: "test", BaseURL: "https://api.example.com/v1", Model: "m1", APIKey: secret,
	}}
	snap, err := s.Update(UpdateInput{Profiles: &profiles})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if len(snap.Profiles) != 1 || !snap.Profiles[0].HasKey {
		t.Fatalf("hasKey 应为 true: %+v", snap.Profiles)
	}
	if snap.Configured != true {
		t.Fatal("有 baseUrl+model 时 Configured 应为 true")
	}
	raw, err := os.ReadFile(filepath.Join(dir, AIConfigName))
	if err != nil {
		t.Fatalf("读 ai.json: %v", err)
	}
	if strings.Contains(string(raw), secret) {
		t.Fatal("明文 Key 出现在了磁盘文件里")
	}
	got, err := s.ResolveKey("p1")
	if err != nil || got != secret {
		t.Fatalf("ResolveKey = %q, %v", got, err)
	}
}

// 前端不回传 Key 时（apiKey 为空且未 clearKey）必须保留原密文。
func TestProfileKeyKeptWhenNotResent(t *testing.T) {
	dir := t.TempDir()
	s := NewStoreInDir(dir)
	profiles := []Profile{{ID: "p1", Name: "a", BaseURL: "https://x/v1", Model: "m", APIKey: "k-1"}}
	if _, err := s.Update(UpdateInput{Profiles: &profiles}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	// 第二次：改了 Name，但没带 apiKey。
	profiles2 := []Profile{{ID: "p1", Name: "b", BaseURL: "https://x/v1", Model: "m"}}
	if _, err := s.Update(UpdateInput{Profiles: &profiles2}); err != nil {
		t.Fatalf("update2: %v", err)
	}
	if got, _ := s.ResolveKey("p1"); got != "k-1" {
		t.Fatalf("Key 未被保留: %q", got)
	}
	// 第三次：显式 clearKey。
	profiles3 := []Profile{{ID: "p1", Name: "b", BaseURL: "https://x/v1", Model: "m", ClearKey: true}}
	snap, err := s.Update(UpdateInput{Profiles: &profiles3})
	if err != nil {
		t.Fatalf("update3: %v", err)
	}
	if snap.Profiles[0].HasKey {
		t.Fatal("clearKey 后 hasKey 应为 false")
	}
	if got, _ := s.ResolveKey("p1"); got != "" {
		t.Fatalf("clearKey 后 ResolveKey 应空: %q", got)
	}
}

// 自动分配 ID。
func TestProfileAutoID(t *testing.T) {
	s := NewStoreInDir(t.TempDir())
	profiles := []Profile{{Name: "a", BaseURL: "https://x/v1", Model: "m"}}
	snap, err := s.Update(UpdateInput{Profiles: &profiles})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if snap.Profiles[0].ID == "" {
		t.Fatal("应自动分配 ID")
	}
}

// 非法枚举必须被拒。
func TestInvalidEnums(t *testing.T) {
	s := NewStoreInDir(t.TempDir())
	bad := "whatever"
	if _, err := s.Update(UpdateInput{DefaultPermission: &bad}); err == nil {
		t.Fatal("非法权限档应报错")
	}
	profiles := []Profile{{ID: "p1", ToolMode: "nope"}}
	if _, err := s.Update(UpdateInput{Profiles: &profiles}); err == nil {
		t.Fatal("非法工具模式应报错")
	}
}

// DPAPI/Keychain 往返（Windows 上走真 DPAPI；darwin 经 fakeKeychain 走 Keychain
// 语义但不碰真实 Keychain；linux 走 stub）。经 TestMain 注入的 fake 断言两条
// 命令契约：密码只出现在 stdin（且是两行一致的提示模式输入），argv 全程无明文。
func TestDPAPIRoundTrip(t *testing.T) {
	before := len(testKeychain.calls)
	for _, s := range []string{"", "hello", "包含中文的密钥🔑"} {
		enc, err := protectString(s)
		if err != nil {
			t.Fatalf("protect(%q): %v", s, err)
		}
		if s != "" && enc == s {
			t.Fatalf("加密结果与明文相同: %q", enc)
		}
		dec, err := unprotectString(enc)
		if err != nil {
			t.Fatalf("unprotect(%q): %v", s, err)
		}
		if dec != s {
			t.Fatalf("往返不一致: %q → %q → %q", s, enc, dec)
		}
	}
	// 空串不落库也不发命令。
	if _, err := protectString(""); err != nil {
		t.Fatalf("protect(\"\") 不应报错: %v", err)
	}

	// 只有走 Keychain 通道的平台（darwin）才有调用记录；stub/DPAPI 平台跳过
	// 命令契约断言（由各平台自己的实现测试覆盖）。
	calls := testKeychain.calls[before:]
	if len(calls) == 0 {
		return
	}
	for i, c := range calls {
		joined := strings.Join(c.argv, "\x00")
		for _, s := range []string{"hello", "包含中文的密钥🔑"} {
			if s != "" && strings.Contains(joined, s) {
				t.Fatalf("第 %d 次调用的 argv 里出现密码明文: %q", i+1, c.argv)
			}
		}
	}
	// add 调用：stdin 必须是两行一致的提示模式输入（密码 + 复核）。
	for i, c := range calls {
		if len(c.argv) < 2 || c.argv[1] != "add-generic-password" {
			continue
		}
		if c.argv[len(c.argv)-1] != "-w" {
			t.Fatalf("第 %d 次 add 的 -w 必须是最后一个参数（触发 stdin 提示模式）: %q", i+1, c.argv)
		}
		pw := strings.TrimSuffix(c.stdin, "\n")
		if lines := strings.Split(pw, "\n"); len(lines) != 2 || lines[0] != lines[1] || lines[0] == "" {
			t.Fatalf("第 %d 次 add 的 stdin 应为两行一致的非空密码: %q", i+1, c.stdin)
		}
	}
}

// 无前缀的老数据按明文放行（与 Windows 版 / dpapi_stub 的文档化契约一致，
// config.go 注释也这么写）——且这条路径不该碰 Keychain。
func TestUnprotectLegacyPlaintext(t *testing.T) {
	before := len(testKeychain.calls)
	got, err := unprotectString("sk-legacy-plain")
	if err != nil || got != "sk-legacy-plain" {
		t.Fatalf("老明文兼容失败: %q %v", got, err)
	}
	if after := len(testKeychain.calls); after != before {
		t.Fatalf("无前缀明文放行不应发 Keychain 命令，多出 %d 次调用", after-before)
	}
}

// 护栏值被夹到合法区间。
func TestClampGuards(t *testing.T) {
	s := NewStoreInDir(t.TempDir())
	zero := 0
	snap, err := s.Update(UpdateInput{MaxSteps: &zero})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if snap.MaxSteps < 1 {
		t.Fatalf("MaxSteps 应被夹到 >=1，得到 %d", snap.MaxSteps)
	}
}

// approvalTimeoutSec 的 0 必须解释成「用默认值」，不能被钳成 5。
//
// 修：此前这里用 clampInt(v, 5, 3600)，0/1/3 一律变 5；而
// mcp_bridge.approvalTimeoutOf 又把 0 当「默认 180 秒」—— 两层对 0 的解释不一致，
// 于是「想设默认」反而拿到 5 秒。现在 0 明确表示「用默认」，其余仍夹在 [5,3600]。
func TestApprovalTimeoutZeroMeansDefault(t *testing.T) {
	s := NewStoreInDir(t.TempDir())

	zero := 0
	snap, err := s.Update(UpdateInput{ApprovalTimeoutSec: &zero})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if snap.ApprovalTimeoutSec != DefaultApprovalTimeoutSec {
		t.Fatalf("0 应解释成默认值 %d，实得 %d", DefaultApprovalTimeoutSec, snap.ApprovalTimeoutSec)
	}

	one := 1
	if snap, err = s.Update(UpdateInput{ApprovalTimeoutSec: &one}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if snap.ApprovalTimeoutSec != 5 {
		t.Fatalf("非 0 仍要夹到下限 5，实得 %d", snap.ApprovalTimeoutSec)
	}

	over := 99999
	if snap, err = s.Update(UpdateInput{ApprovalTimeoutSec: &over}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if snap.ApprovalTimeoutSec != 3600 {
		t.Fatalf("应夹到上限 3600，实得 %d", snap.ApprovalTimeoutSec)
	}
}

// SendMode：默认 queue、支持切换 interrupt、空串回退 queue、非法值拒绝。
func TestSendModeConfig(t *testing.T) {
	dir := t.TempDir()
	s := NewStoreInDir(dir)
	if got := s.Snapshot().SendMode; got != SendModeQueue {
		t.Fatalf("默认 SendMode = %q，want %q", got, SendModeQueue)
	}

	in, err := DecodeUpdate([]byte(`{"sendMode":"interrupt"}`))
	if err != nil {
		t.Fatalf("DecodeUpdate(sendMode): %v", err)
	}
	snap, err := s.Update(in)
	if err != nil {
		t.Fatalf("Update(interrupt): %v", err)
	}
	if snap.SendMode != SendModeInterrupt {
		t.Fatalf("更新后 SendMode = %q，want %q", snap.SendMode, SendModeInterrupt)
	}
	if got := NewStoreInDir(dir).Snapshot().SendMode; got != SendModeInterrupt {
		t.Fatalf("重载后 SendMode = %q，want %q", got, SendModeInterrupt)
	}

	bad := "parallel"
	if _, err := s.Update(UpdateInput{SendMode: &bad}); err == nil {
		t.Fatal("非法 sendMode 应报错")
	}
	if got := s.Snapshot().SendMode; got != SendModeInterrupt {
		t.Fatalf("非法更新不应污染已有值: %q", got)
	}

	empty := ""
	snap, err = s.Update(UpdateInput{SendMode: &empty})
	if err != nil {
		t.Fatalf("Update(空串回退默认): %v", err)
	}
	if snap.SendMode != SendModeQueue {
		t.Fatalf("空串应回退 %q，实得 %q", SendModeQueue, snap.SendMode)
	}
}

// 兼容加载含历史 systemPrompt 键的旧 ai.json，且不再对外暴露或允许更新 systemPrompt。
func TestLegacySystemPromptIgnored(t *testing.T) {
	dir := t.TempDir()
	legacy := `{
  "systemPrompt": "legacy custom prompt",
  "maxSteps": 42,
  "historyEnabled": false,
  "sendMode": "invalid-legacy"
}`
	if err := os.WriteFile(filepath.Join(dir, AIConfigName), []byte(legacy), 0o600); err != nil {
		t.Fatalf("写入旧 ai.json: %v", err)
	}
	s := NewStoreInDir(dir)
	snap := s.Snapshot()
	if snap.MaxSteps != 42 || snap.HistoryEnabled {
		t.Fatalf("旧配置其余字段未保留: maxSteps=%d history=%v", snap.MaxSteps, snap.HistoryEnabled)
	}
	if snap.SendMode != SendModeQueue {
		t.Fatalf("旧文件非法 sendMode 应回退 %q，实得 %q", SendModeQueue, snap.SendMode)
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("Marshal PublicConfig: %v", err)
	}
	if strings.Contains(string(raw), "systemPrompt") {
		t.Fatalf("PublicConfig 不应再暴露 systemPrompt: %s", raw)
	}
	if _, err := DecodeUpdate([]byte(`{"systemPrompt":"hack"}`)); err == nil {
		t.Fatal("UpdateInput 移除 systemPrompt 后应拒绝该字段")
	}
}

// DefaultSystemPrompt 应列出关键原生工具与数据目录禁改约束。
func TestDefaultSystemPromptNativeTools(t *testing.T) {
	mustContain := []string{
		"get_app_config",
		"rewrite_rules_crud",
		"breakpoint_rules_crud",
		"gateway_rules_crud",
		"throttle_rules_crud",
		"mirror_rules_crud",
		"script_rules_crud",
		"ssl_proxying_crud",
		"capture_control",
		"list_flows",
		"get_flow",
		"get_raw",
		"replay",
		`%APPDATA%\qing\`,
	}
	for _, kw := range mustContain {
		if !strings.Contains(DefaultSystemPrompt, kw) {
			t.Errorf("DefaultSystemPrompt 缺少关键项 %q", kw)
		}
	}
}
