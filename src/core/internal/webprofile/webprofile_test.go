package webprofile

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// makeProfile 伪造一个 WebView2 用户数据目录。
//
// 层级必须与真实结构一致：Local Storage 下再套一层 leveldb/，
// 数据文件（.log/.ldb）放在 leveldb/ 里。早期测试把文件直接写在
// Local Storage/ 下，导致测试全绿但真实环境判错，务必保持这个层级。
func makeProfile(t *testing.T, appData, name string, content string, modTime time.Time) string {
	t.Helper()
	dir := filepath.Join(appData, name)
	ls := filepath.Join(LocalStoreDir(dir), "leveldb")
	if err := os.MkdirAll(ls, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if content == "" {
		return dir // 造一个空 profile（有目录无数据）
	}
	f := filepath.Join(ls, "000003.log")
	if err := os.WriteFile(f, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.Chtimes(f, modTime, modTime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	return dir
}

func TestPickLegacy_PrefersHistoryOverNewer(t *testing.T) {
	appData := t.TempDir()
	now := time.Now()

	// 旧目录：更早，但含历史批次
	makeProfile(t, appData, "LegacyClone_20260916j.exe",
		"rc.history[{batch:1}]legacy-clone.columns", now.Add(-2*time.Hour))
	// 新目录：更晚，但没有历史批次（只有列宽偏好）
	makeProfile(t, appData, "LegacyClone.exe",
		"legacy-clone.columns{widths:{icon:98}}", now.Add(-time.Hour))

	best, all := PickLegacy(appData, "qing.exe")
	if len(all) != 2 {
		t.Fatalf("候选数应为 2，实际 %d", len(all))
	}
	if filepath.Base(best.Dir) != "LegacyClone_20260916j.exe" {
		t.Fatalf("应优先认领含历史批次的目录，实际选了 %s", filepath.Base(best.Dir))
	}
	if !best.HasHistory {
		t.Fatal("HasHistory 应为 true")
	}
}

func TestPickLegacy_FallsBackToNewestWhenNoHistory(t *testing.T) {
	appData := t.TempDir()
	now := time.Now()
	makeProfile(t, appData, "LegacyClone_20260915b.exe", "legacy-clone.layout", now.Add(-3*time.Hour))
	makeProfile(t, appData, "LegacyClone.exe", "legacy-clone.columns", now.Add(-time.Minute))

	best, _ := PickLegacy(appData, "qing.exe")
	if filepath.Base(best.Dir) != "LegacyClone.exe" {
		t.Fatalf("都没有历史时应取最新目录，实际 %s", filepath.Base(best.Dir))
	}
}

func TestPickLegacy_IgnoresCurrentExeAndNonExeDirs(t *testing.T) {
	appData := t.TempDir()
	now := time.Now()
	makeProfile(t, appData, "qing.exe", "qing.history[x]", now)          // 当前自己，应忽略
	makeProfile(t, appData, "SomeOtherApp", "legacy-clone.columns", now) // 非 .exe 目录，应忽略
	makeProfile(t, appData, "LegacyClone.exe", "rc.history[y]", now.Add(-time.Hour))

	best, all := PickLegacy(appData, "qing.exe")
	if len(all) != 1 {
		t.Fatalf("候选应只剩 1 个，实际 %d", len(all))
	}
	if filepath.Base(best.Dir) != "LegacyClone.exe" {
		t.Fatalf("选错目录: %s", filepath.Base(best.Dir))
	}
}

func TestPickLegacy_EmptyWhenNothingUsable(t *testing.T) {
	appData := t.TempDir()
	makeProfile(t, appData, "LegacyClone.exe", "", time.Now()) // 有目录无数据
	best, all := PickLegacy(appData, "qing.exe")
	if best.Dir != "" || len(all) != 0 {
		t.Fatalf("无可用目录时应返回空，实际 best=%q 候选=%d", best.Dir, len(all))
	}
}

func TestDecide_SkipWhenCurrentHasData(t *testing.T) {
	appData := t.TempDir()
	makeProfile(t, appData, "qing.exe", "qing.history[existing]", time.Now())
	makeProfile(t, appData, "LegacyClone.exe", "rc.history[old]", time.Now().Add(-time.Hour))

	plan := Decide(appData, "qing.exe")
	if plan.Action != "skip-has-data" {
		t.Fatalf("当前目录已有数据时应跳过，实际 %s", plan.Action)
	}
}

func TestDecide_FirstRunWhenNoCandidates(t *testing.T) {
	appData := t.TempDir()
	plan := Decide(appData, "qing.exe")
	if plan.Action != "first-run" {
		t.Fatalf("首次运行应为 first-run，实际 %s", plan.Action)
	}
}

func TestEnsure_AdoptsHistoryProfile(t *testing.T) {
	appData := t.TempDir()
	now := time.Now()
	srcContent := "rc.history[{\"id\":\"b1\"}]legacy-clone.columns"
	makeProfile(t, appData, "LegacyClone_20260916j.exe", srcContent, now.Add(-time.Hour))
	makeProfile(t, appData, "LegacyClone.exe", "legacy-clone.layout", now) // 更新但无历史

	plan, err := Ensure(appData, "qing.exe")
	if err != nil {
		t.Fatalf("Ensure 返回错误: %v", err)
	}
	if plan.Action != "adopt" {
		t.Fatalf("应执行认领，实际 %s", plan.Action)
	}
	if filepath.Base(plan.Source.Dir) != "LegacyClone_20260916j.exe" {
		t.Fatalf("认领来源不对: %s", filepath.Base(plan.Source.Dir))
	}

	// 数据确实被复制到当前目录
	got := filepath.Join(LocalStoreDir(plan.CurrentDir), "leveldb", "000003.log")
	data, err := os.ReadFile(got)
	if err != nil {
		t.Fatalf("读认领结果失败: %v", err)
	}
	if string(data) != srcContent {
		t.Fatalf("认领内容不一致: %q", string(data))
	}
	// 源目录仍在（只复制不删除）
	if _, err := os.Stat(plan.Source.Dir); err != nil {
		t.Fatalf("源目录不应被删除: %v", err)
	}
}

func TestEnsure_IdempotentWhenAlreadyHasData(t *testing.T) {
	appData := t.TempDir()
	makeProfile(t, appData, "qing.exe", "qing.history[mine]", time.Now())
	makeProfile(t, appData, "LegacyClone.exe", "rc.history[old]", time.Now().Add(-time.Hour))

	plan, err := Ensure(appData, "qing.exe")
	if err != nil {
		t.Fatalf("Ensure 返回错误: %v", err)
	}
	if plan.Action != "skip-has-data" {
		t.Fatalf("不应覆盖已有数据，实际 %s", plan.Action)
	}
	data, _ := os.ReadFile(filepath.Join(LocalStoreDir(plan.CurrentDir), "leveldb", "000003.log"))
	if string(data) != "qing.history[mine]" {
		t.Fatalf("原有数据被改动: %q", string(data))
	}
}

func TestHasHistory_FalseForEmptyProfile(t *testing.T) {
	appData := t.TempDir()
	dir := makeProfile(t, appData, "LegacyClone.exe", "legacy-clone.columns{}", time.Now())
	if HasHistory(dir) {
		t.Fatal("没有历史键时 HasHistory 应为 false")
	}
}

// LevelDB 里的键可能是 UTF-16LE 存储，只查 ASCII 会漏判（实测踩过的坑）。
func TestHasHistory_DetectsUTF16LEStoredKey(t *testing.T) {
	appData := t.TempDir()
	// 构造 UTF-16LE 形式的 "rc.history"
	key := "rc.history"
	u16 := make([]byte, 0, len(key)*2)
	for i := 0; i < len(key); i++ {
		u16 = append(u16, key[i], 0x00)
	}
	dir := makeProfile(t, appData, "LegacyClone.exe", string(u16)+"[{\"id\":\"b1\"}]", time.Now())
	if !HasHistory(dir) {
		t.Fatal("UTF-16LE 存储的历史键应被识别")
	}
}

func TestHasHistory_DetectsQingHistory(t *testing.T) {
	appData := t.TempDir()
	dir := makeProfile(t, appData, "qing.exe", "qing.history[{\"id\":\"b9\"}]", time.Now())
	if !HasHistory(dir) {
		t.Fatal("qing.history 应被识别")
	}
}
