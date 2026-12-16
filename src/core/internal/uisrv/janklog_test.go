package uisrv

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func parseJankLine(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("不是合法 JSON 行：%v（%q）", err, string(b))
	}
	return m
}

// jankLogPath 的优先级：QING_JANK_LOG > QING_CONFIG_DIR > %APPDATA% > 临时目录。
func TestJankPathPriority(t *testing.T) {
	t.Setenv("QING_JANK_LOG", `D:\explicit\jank.jsonl`)
	t.Setenv("QING_CONFIG_DIR", `D:\cfg`)
	if got := jankPath(); got != `D:\explicit\jank.jsonl` {
		t.Fatalf("QING_JANK_LOG 优先，got %q", got)
	}

	t.Setenv("QING_JANK_LOG", "")
	if got := jankPath(); got != filepath.Join(`D:\cfg`, "logs", "jank.jsonl") {
		t.Fatalf("QING_CONFIG_DIR 次之，got %q", got)
	}
}

// 档位：非法值回落轻量；detail→light 时裁回轻量预算。
func TestJankLevelSwitchAndTrim(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "jank.jsonl")
	t.Setenv("QING_JANK_LOG", path)

	SetJankLevel("bogus")
	if JankLevelName() != jankLevelLight {
		t.Fatalf("非法档位应回落 light，got %q", JankLevelName())
	}
	SetJankLevel("detail")
	if JankLevelName() != jankLevelDetail {
		t.Fatalf("detail 未生效")
	}

	// 造一个 5MB 的当前文件 + 3MB 的 .1：切回轻量后总量必须 ≤ 3 × 2MB
	line := strings.Repeat("x", 1024)
	var b strings.Builder
	for i := 0; i < 5*1024; i++ { // 5MB
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".1", []byte(strings.Repeat(line+"\n", 3*1024)), 0o644); err != nil {
		t.Fatal(err)
	}

	SetJankLevel(jankLevelLight)

	st := JankStatusNow()
	if st.Level != jankLevelLight {
		t.Fatalf("档位 = %q", st.Level)
	}
	if st.Bytes > 3*jankMaxBytesLight {
		t.Fatalf("切回轻量后占用 %d 超过 %d", st.Bytes, 3*jankMaxBytesLight)
	}
}

// 轮转：超上限写一次 ⇒ 出现 .1，且旧的最先被推到 .2。
func TestJankRotate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "jank.jsonl")
	t.Setenv("QING_JANK_LOG", path)

	jankFileMu.Lock()
	_ = os.WriteFile(path, []byte("{\"ev\":\"a\"}\n"), 0o644)
	_ = os.WriteFile(path+".1", []byte("{\"ev\":\"b\"}\n"), 0o644)
	jankRotateLocked(path)
	jankFileMu.Unlock()

	for _, want := range []struct{ p, substr string }{
		{path + ".2", `"b"`}, // 原 .1 变 .2
		{path + ".1", `"a"`}, // 原当前变 .1
	} {
		b, err := os.ReadFile(want.p)
		if err != nil {
			t.Fatalf("%s 不存在: %v", want.p, err)
		}
		if !strings.Contains(string(b), want.substr) {
			t.Fatalf("%s 内容 = %q，期望含 %s", want.p, string(b), want.substr)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("原文件应已被移走")
	}
}

// 写入触发滚动：上限调小后写一批，文件数不得超过 3。
func TestJankWriteRotatesBySize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "jank.jsonl")
	t.Setenv("QING_JANK_LOG", path)

	old := jankMaxBytesOverride
	jankMaxBytesOverride = 256
	defer func() { jankMaxBytesOverride = old }()

	line := []byte(`{"ev":"x","pad":"` + strings.Repeat("y", 120) + `"}`)
	for i := 0; i < 10; i++ {
		jankWrite([][]byte{line, line, line})
		jankFileMu.Lock()
		if st, err := os.Stat(path); err == nil && st.Size() >= jankMaxBytes() {
			jankRotateLocked(path)
		}
		jankFileMu.Unlock()
	}

	st := JankStatusNow()
	if st.Files > 3 {
		t.Fatalf("文件数 = %d，超过 3（%s）", st.Files, st.Path)
	}
}

// 清空：删除 .1/.2，写一行 cleared，并带上清除前的总量。
func TestJankClearLeavesMarkerWithTotals(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "jank.jsonl")
	t.Setenv("QING_JANK_LOG", path)

	_ = os.WriteFile(path, []byte("{\"ev\":\"a\"}\n{\"ev\":\"b\"}\n"), 0o644)
	_ = os.WriteFile(path+".1", []byte("{\"ev\":\"c\"}\n"), 0o644)

	bytesBefore, files, lines := JankClear()
	if bytesBefore <= 0 || files != 2 || lines != 3 {
		t.Fatalf("统计 = bytes:%d files:%d lines:%d，期望 >0 / 2 / 3", bytesBefore, files, lines)
	}
	if _, err := os.Stat(path + ".1"); !os.IsNotExist(err) {
		t.Fatalf(".1 应已删除")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{`"ev":"cleared"`, `"files":2`, `"lines":3`} {
		if !strings.Contains(s, want) {
			t.Fatalf("cleared 行缺 %s：%q", want, s)
		}
	}
}

// 同签名 10 秒内合并：第二次不单独出队，聚合行带 n 与 worst。
func TestJankMergeSameSignature(t *testing.T) {
	// 隔离落盘路径：jankEmit 会入队并触发写协程，绝不能写进真实 %APPDATA%
	t.Setenv("QING_JANK_LOG", filepath.Join(t.TempDir(), "jank.jsonl"))
	// 清空全局聚合表，避免其它用例残留
	jankAggMu.Lock()
	jankAgg = map[string]*jankAggEntry{}
	jankAggMu.Unlock()

	sig := "unit-test-merge-" + t.Name()
	jankEmit(map[string]any{"ev": "loaf", "sig": sig, "d": 120})
	jankEmit(map[string]any{"ev": "loaf", "sig": sig, "d": 260})

	got := jankTakeAgg(time.Now().Add(11 * time.Second))
	var merged map[string]any
	for _, line := range got {
		if strings.Contains(string(line), sig) {
			merged = parseJankLine(t, line)
		}
	}
	if merged == nil {
		t.Fatalf("聚合行未产出：%v", got)
	}
	if n, _ := merged["n"].(float64); n != 2 {
		t.Fatalf("n = %v，期望 2", merged["n"])
	}
	if w, _ := merged["worst"].(float64); w != 260 {
		t.Fatalf("worst = %v，期望 260", merged["worst"])
	}
}

// 全局限流：同一秒内第 21 条必须被拒并计入 droppedRate。
func TestJankRateLimit(t *testing.T) {
	jankRateMu.Lock()
	jankRateWin = time.Time{}
	jankRateN = 0
	jankRateMu.Unlock()
	jankDroppedRate.Store(0)

	now := time.Now()
	for i := 0; i < jankRatePerSec; i++ {
		if !jankAllow(now) {
			t.Fatalf("第 %d 条不该被拒", i+1)
		}
	}
	if jankAllow(now) {
		t.Fatalf("第 %d 条应被限流", jankRatePerSec+1)
	}
	if jankDroppedRate.Load() == 0 {
		t.Fatalf("限流未计入 droppedRate")
	}
}

// 超长行直接丢弃（截断会切出非法 JSON）。
func TestJankOversizedLineDropped(t *testing.T) {
	m := map[string]any{"ev": "x", "pad": strings.Repeat("y", jankMaxLineBytes)}
	if got := jankMarshal(m); got != nil {
		t.Fatalf("超长行应丢弃，却得到 %d 字节", len(got))
	}
}

// 状态：路径/上限/文件数/档位都要有值。
func TestJankStatus(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "jank.jsonl")
	t.Setenv("QING_JANK_LOG", path)
	t.Setenv("QING_JANK_PROBE", "1")
	SetJankLevel(jankLevelLight)
	defer SetJankLevel(jankLevelLight)

	_ = os.WriteFile(path, []byte("{\"ev\":\"x\"}\n"), 0o644)
	st := JankStatusNow()
	if st.Files != 1 || st.Bytes <= 0 {
		t.Fatalf("files=%d bytes=%d", st.Files, st.Bytes)
	}
	if st.Limit != 3*jankMaxBytesLight {
		t.Fatalf("limit=%d，期望 %d", st.Limit, 3*jankMaxBytesLight)
	}
	if !st.Probe {
		t.Fatalf("QING_JANK_PROBE=1 时应报告 probe=true")
	}
	if filepath.Base(st.Path) != "jank.jsonl" {
		t.Fatalf("path=%q", st.Path)
	}
}

// 回归测试（crash.log 实锤）：同签名并发上报 jankEmit 不得触发 concurrent map read/write 致命崩溃。
func TestJankEmitConcurrentSameSigNoRace(t *testing.T) {
	t.Setenv("QING_JANK_LOG", filepath.Join(t.TempDir(), "jank.jsonl"))
	jankAggMu.Lock()
	jankAgg = map[string]*jankAggEntry{}
	jankAggMu.Unlock()

	const workers = 16
	const iters = 80
	var wg sync.WaitGroup
	wg.Add(workers)
	for g := 0; g < workers; g++ {
		go func(id int) {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				jankEmit(map[string]any{
					"ev":    "input-lag",
					"sig":   "input-pointerenter",
					"d":     120 + i,
					"ctx":   map[string]any{"worker": id, "i": i},
					"crumb": []string{"click", "toggle"},
				})
				if i%10 == 0 {
					_ = jankTakeAgg(time.Now().Add(jankMergeWin + time.Second))
				}
			}
		}(g)
	}
	wg.Wait()
}

// 回归测试：配置变更广播与 MCP 审批广播在并发退订（close(ch)）时不得触发 send on closed channel panic。
func TestBroadcastConfigAndMCPConcurrentUnsubscribeNoPanic(t *testing.T) {
	s := &Server{}
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		for i := 0; i < 400; i++ {
			ch := s.subscribeConfigChanged()
			s.unsubscribeConfigChanged(ch)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 400; i++ {
			s.broadcastConfigChanged("throttle")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 400; i++ {
			ch := s.SubscribeMCPApproval()
			s.UnsubscribeMCPApproval(ch)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 400; i++ {
			s.broadcastMCPApproval(mcpApprovalRequest{})
		}
	}()
	wg.Wait()
}
