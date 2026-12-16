package webprofile

// White-box 补测：闭合未覆盖分支（ReadDir/ReadFile/Open/Create 错误路径、非目录跳过、
// Walk 错误传播）。全部使用 t.TempDir，绝不触碰真实 %APPDATA% 或 WebView 用户目录。
//
// 用符号链接（指向不存在的目标）制造「Lstat 成功但 Open/ReadFile 失败」的文件项：
// filepath.Walk 用 Lstat 判定，断链不会被当成目录，因此会走到文件分支并触发读取失败。

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// brokenSymlink 在 dir/name 处创建一条指向不存在目标的符号链接。
// 本机已验证具备创建文件符号链接的权限；若环境不允许则直接失败（绝不静默跳过）。
func brokenSymlink(t *testing.T, dir, name string) string {
	t.Helper()
	link := filepath.Join(dir, name)
	if err := os.Symlink(filepath.Join(dir, "no-such-target-"+name), link); err != nil {
		t.Fatalf("创建符号链接失败（本用例依赖文件符号链接权限）: %v", err)
	}
	// 断言前提成立：Lstat 成功且不是目录（否则 Walk 会跳过、覆盖不到目标分支）。
	fi, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("Lstat 断链失败: %v", err)
	}
	if fi.IsDir() {
		t.Fatalf("断链被当成目录，用例前提不成立: %s", link)
	}
	return link
}

// 覆盖 PickLegacy 第 136 行：os.ReadDir 失败 → 返回零值与 nil。
func TestPickLegacy_ReadDirErrorReturnsEmpty(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist-appdata")
	best, all := PickLegacy(missing, "qing.exe")
	if best.Dir != "" {
		t.Fatalf("ReadDir 失败时应返回零值 Candidate，实际 Dir=%q", best.Dir)
	}
	if all != nil {
		t.Fatalf("ReadDir 失败时应返回 nil 候选，实际 %v", all)
	}
}

// 覆盖 PickLegacy 第 141 行：appData 下的普通文件应被跳过，不参与候选。
func TestPickLegacy_SkipsRegularFilesInAppData(t *testing.T) {
	appData := t.TempDir()
	if err := os.WriteFile(filepath.Join(appData, "not-a-dir.log"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	makeProfile(t, appData, "LegacyClone.exe", "legacy-clone.columns", time.Now())

	best, all := PickLegacy(appData, "qing.exe")
	if len(all) != 1 {
		t.Fatalf("普通文件应被跳过，候选数应为 1，实际 %d", len(all))
	}
	if filepath.Base(best.Dir) != "LegacyClone.exe" {
		t.Fatalf("选错目录: %s", filepath.Base(best.Dir))
	}
}

// 覆盖 CopyDir 第 177-178 行：source 不存在 → Walk 回调收到 err 并原样返回。
func TestCopyDir_WalkErrorOnMissingSource(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "missing-src")
	dst := filepath.Join(base, "dst")
	if err := CopyDir(src, dst); err == nil {
		t.Fatal("源目录不存在时 CopyDir 应返回错误")
	}
}

// 覆盖 CopyDir 第 194-195 行：目标同名路径已被目录占用 → os.Create 失败。
func TestCopyDir_CreateErrorWhenTargetIsExistingDir(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src")
	dst := filepath.Join(base, "dst")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatalf("MkdirAll src: %v", err)
	}
	if err := os.WriteFile(filepath.Join(src, "collide"), []byte("real-data"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	// 在目标处预置一个与源文件同名的目录，使 os.Create(target) 必然失败。
	if err := os.MkdirAll(filepath.Join(dst, "collide"), 0o755); err != nil {
		t.Fatalf("MkdirAll dst/collide: %v", err)
	}
	if err := CopyDir(src, dst); err == nil {
		t.Fatal("目标同名路径已是目录时 CopyDir 应返回错误")
	}
	// 可区分断言：目标处仍是目录，未被改名/清空成文件。
	fi, err := os.Stat(filepath.Join(dst, "collide"))
	if err != nil || !fi.IsDir() {
		t.Fatalf("碰撞目录应保持为目录，实际 err=%v isDir=%v", err, err == nil && fi.IsDir())
	}
}

// 覆盖 CopyDir 第 189-190 行：文件项 os.Open 失败（断链符号链接）→ 返回错误。
func TestCopyDir_OpenErrorOnBrokenSymlink(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src")
	dst := filepath.Join(base, "dst")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatalf("MkdirAll src: %v", err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("WriteFile a.txt: %v", err)
	}
	brokenSymlink(t, src, "b.txt") // 排序在 a.txt 之后，保证先复制成功再失败

	if err := CopyDir(src, dst); err == nil {
		t.Fatal("断链文件应导致 CopyDir 返回错误")
	}
	// 可区分断言：排在前面的正常文件确实已被复制，说明错误发生在文件打开阶段而非更早。
	got, err := os.ReadFile(filepath.Join(dst, "a.txt"))
	if err != nil {
		t.Fatalf("a.txt 应已被复制: %v", err)
	}
	if string(got) != "alpha" {
		t.Fatalf("a.txt 内容不一致: %q", string(got))
	}
}

// 覆盖 HasHistory 第 103-104 行：某文件 ReadFile 失败被忽略，不误判为有历史。
func TestHasHistory_ReadFileErrorIsSkipped(t *testing.T) {
	appData := t.TempDir()
	dir := filepath.Join(appData, "LegacyClone.exe")
	ldb := filepath.Join(LocalStoreDir(dir), "leveldb")
	if err := os.MkdirAll(ldb, 0o755); err != nil {
		t.Fatalf("MkdirAll leveldb: %v", err)
	}
	// 正常文件：不含任何历史键
	if err := os.WriteFile(filepath.Join(ldb, "000005.ldb"), []byte("legacy-clone.columns{}"), 0o644); err != nil {
		t.Fatalf("WriteFile ldb: %v", err)
	}
	// 断链文件：ReadFile 必失败，应被跳过（否则会把错误当命中或 panic）
	brokenSymlink(t, ldb, "000007.log")

	if HasHistory(dir) {
		t.Fatal("无历史键且存在不可读文件时 HasHistory 应为 false")
	}
}

// 覆盖 Ensure 第 230-231 行：决定 adopt 但 CopyDir 失败 → 错误向上传播。
func TestEnsure_PropagatesCopyDirError(t *testing.T) {
	appData := t.TempDir()
	now := time.Now()
	// 旧目录：含历史键，正常文件（会被选中认领）
	makeProfile(t, appData, "LegacyClone.exe", `rc.history[{"id":"b1"}]`, now.Add(-time.Hour))
	// 当前目录：无有效数据，但在复制命中的确切文件路径预置同名目录 → CopyDir 必失败
	currentDir := filepath.Join(appData, "qing.exe")
	collide := filepath.Join(LocalStoreDir(currentDir), "leveldb", "000003.log")
	if err := os.MkdirAll(collide, 0o755); err != nil {
		t.Fatalf("MkdirAll collide: %v", err)
	}

	plan, err := Ensure(appData, "qing.exe")
	if plan.Action != "adopt" {
		t.Fatalf("当前目录无数据且存在旧目录时应决策为 adopt，实际 %s", plan.Action)
	}
	if plan.CurrentDir != currentDir {
		t.Fatalf("CurrentDir 应为 %s，实际 %s", currentDir, plan.CurrentDir)
	}
	if err == nil {
		t.Fatal("目标文件位置被同名目录占用时 Ensure 应向上返回错误")
	}
}
