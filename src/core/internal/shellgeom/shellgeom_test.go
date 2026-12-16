package shellgeom

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// currentOnDiskFixture 是 Windows 壳 saveWinGeom（json.MarshalIndent(g, "", " ")）
// 在磁盘上写出的**真实字节形状**：大写字段名（结构体无 json tag）+ 两空格缩进
// + 无结尾换行。既有 Windows 几何文件必须能被本包直读、且本包写出的文件能被
// 旧壳直读 —— 这两个方向都以这份字面量为准（独立事实来源，不重算期望值）。
const currentOnDiskFixture = `{
  "X": 100,
  "Y": 64,
  "W": 1440,
  "H": 900,
  "Maximized": true
}`

// TestMarshalIndentMatchesCurrentWindowsOnDiskFormat 验证写盘格式与既有 Windows 格式逐字节一致。
func TestMarshalIndentMatchesCurrentWindowsOnDiskFormat(t *testing.T) {
	g := Geom{X: 100, Y: 64, W: 1440, H: 900, Maximized: true}
	got, err := MarshalIndent(g)
	if err != nil {
		t.Fatalf("MarshalIndent: %v", err)
	}
	if !bytes.Equal(got, []byte(currentOnDiskFixture)) {
		t.Fatalf("落盘格式与既有 Windows 格式不一致\n--- got ---\n%s\n--- want ---\n%s", got, currentOnDiskFixture)
	}
}

// TestUnmarshalReadsCurrentWindowsFile 验证旧壳写出的真实形状文件可直读。
func TestUnmarshalReadsCurrentWindowsFile(t *testing.T) {
	g, err := Unmarshal([]byte(currentOnDiskFixture))
	if err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	want := Geom{X: 100, Y: 64, W: 1440, H: 900, Maximized: true}
	if g != want {
		t.Fatalf("got %+v, want %+v", g, want)
	}
}

// TestValidThresholdParity 锁定与旧 loadWinGeom 一致的校验阈值：W<400 || H<300 拒绝。
func TestValidThresholdParity(t *testing.T) {
	cases := []struct {
		g    Geom
		want bool
	}{
		{Geom{W: 400, H: 300}, true},   // 恰好在边界上：旧代码 `W < 400 || H < 300` 通过
		{Geom{W: 399, H: 600}, false},  // 宽度不足
		{Geom{W: 1440, H: 299}, false}, // 高度不足
		{Geom{}, false},                // 明显损坏（0×0）
		{Geom{X: 100, Y: 64, W: 1440, H: 900}, true},
		{Geom{X: 100, Y: 64, W: 1920, H: 1040, Maximized: true}, true},
	}
	for _, c := range cases {
		if got := c.g.Valid(); got != c.want {
			t.Fatalf("Geom%+v.Valid() = %v, want %v", c.g, got, c.want)
		}
	}
}

// ucSeam/uhSeam 是目录探测函数的可替换桩：per-OS 路径断言不依赖宿主 HOME。
func ucSeam(dir string) func() (string, error) {
	return func() (string, error) { return dir, nil }
}

func ucFail() (string, error) { return "", errors.New("boom") }

func uhSeam(home string) func() (string, error) {
	return func() (string, error) { return home, nil }
}

func uhFail() (string, error) { return "", errors.New("boom") }

// TestDirForPerOS 锁定三端目录约定：
//
// windows/other → os.UserConfigDir/qing（即既有 %APPDATA%\qing）；
// darwin → ~/Library/Application Support/qing。
func TestDirForPerOS(t *testing.T) {
	ucd := ucSeam("/ucd")
	uhd := uhSeam("/home/u")

	if got, want := dirFor("windows", ucd, uhd), filepath.FromSlash("/ucd/qing"); got != want {
		t.Fatalf("dirFor(windows) = %q, want %q", got, want)
	}
	if got, want := dirFor("linux", ucd, uhd), filepath.FromSlash("/ucd/qing"); got != want {
		t.Fatalf("dirFor(linux) = %q, want %q", got, want)
	}
	if got, want := dirFor("darwin", ucd, uhd), filepath.FromSlash("/home/u/Library/Application Support/qing"); got != want {
		t.Fatalf("dirFor(darwin) = %q, want %q", got, want)
	}

	// 探测失败 / 空目录 → ""（调用方按「无持久化」静默处理，与旧 winGeomFile 一致）。
	if got := dirFor("windows", ucFail, uhd); got != "" {
		t.Fatalf("dirFor(windows, fail) = %q, want empty", got)
	}
	if got := dirFor("windows", ucSeam(""), uhd); got != "" {
		t.Fatalf("dirFor(windows, empty) = %q, want empty", got)
	}
	if got := dirFor("darwin", ucd, uhFail); got != "" {
		t.Fatalf("dirFor(darwin, fail) = %q, want empty", got)
	}
}

// TestDirSmoke 在宿主平台上 smoke：目录要么为空（探测失败）要么绝对路径且以 qing 结尾。
func TestDirSmoke(t *testing.T) {
	d := Dir()
	if d == "" {
		return // 宿主环境探测失败：允许（与旧 winGeomFile 的失败姿态一致）
	}
	if !filepath.IsAbs(d) || filepath.Base(d) != "qing" {
		t.Fatalf("Dir() = %q, 期望绝对路径且以 qing 结尾", d)
	}
}

// TestFilePathKeys 验证 FilePath = Dir + <key>.json，key 与 Windows 壳既有命名一致。
func TestFilePathKeys(t *testing.T) {
	defer func(orig func() string) { dirForHost = orig }(dirForHost)
	dirForHost = func() string { return "/tmp/geom-root" }

	want := filepath.FromSlash("/tmp/geom-root/main-window.json")
	if got := FilePath("main-window"); got != want {
		t.Fatalf("FilePath(main-window) = %q, want %q", got, want)
	}
	if got := FilePath("rewriteedit-__new__"); got != filepath.FromSlash("/tmp/geom-root/rewriteedit-__new__.json") {
		t.Fatalf("FilePath(rewriteedit-__new__) = %q", got)
	}
}

// redirectDir 把落盘目录整体重定向到临时目录，返回还原函数。
func redirectDir(t *testing.T, dir string) func() {
	orig := dirForHost
	dirForHost = func() string { return dir }
	return func() { dirForHost = orig }
}

// TestSaveLoadRoundTripAndOnDiskBytes 验证 Save→Load 往返 + 磁盘字节与既有格式逐字节一致。
func TestSaveLoadRoundTripAndOnDiskBytes(t *testing.T) {
	dir := t.TempDir()
	defer redirectDir(t, dir)()

	g := Geom{X: 100, Y: 64, W: 1440, H: 900, Maximized: true}
	Save("main-window", g)

	got, ok := Load("main-window")
	if !ok || got != g {
		t.Fatalf("Load = (%+v, %v), want (%+v, true)", got, ok, g)
	}

	// 磁盘上的字节必须就是旧壳 saveWinGeom 会写出的那份。
	data, err := os.ReadFile(FilePath("main-window"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !bytes.Equal(data, []byte(currentOnDiskFixture)) {
		t.Fatalf("磁盘字节格式漂移\n--- got ---\n%s\n--- want ---\n%s", data, currentOnDiskFixture)
	}

	if got := filepath.Base(FilePath("main-window")); got != "main-window.json" {
		t.Fatalf("FilePath base = %q, want main-window.json", got)
	}
}

// TestSaveCreatesDirAndPerm 验证 Save 自动建目录（0755）与文件权限（0644，非 Windows）。
func TestSaveCreatesDirAndPerm(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "sub")
	defer redirectDir(t, dir)()

	Save("main-window", Geom{W: 1440, H: 900})
	if _, ok := Load("main-window"); !ok {
		t.Fatal("Save 后 Load 应成功（含自动建目录）")
	}
	if runtime.GOOS == "windows" {
		return
	}
	fi, err := os.Stat(FilePath("main-window"))
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Fatalf("文件权限 = %v, want 0644", fi.Mode().Perm())
	}
}

// TestLoadRejectionCases 验证 Load 与旧 loadWinGeom 相同的拒绝面。
func TestLoadRejectionCases(t *testing.T) {
	dir := t.TempDir()
	orig := dirForHost
	defer func() { dirForHost = orig }()

	// 目录不可用：Save 静默 no-op，Load 恒 false。
	dirForHost = func() string { return "" }
	Save("main-window", Geom{W: 1440, H: 900})
	if _, ok := Load("main-window"); ok {
		t.Fatal("Dir 不可用时 Load 应为 false")
	}
	dirForHost = func() string { return dir }

	// 文件缺失。
	if _, ok := Load("settings-window"); ok {
		t.Fatal("缺失文件应为 false")
	}

	// 损坏 JSON。
	if err := os.WriteFile(FilePath("settings-window"), []byte("{broken"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, ok := Load("settings-window"); ok {
		t.Fatal("损坏 JSON 应为 false")
	}

	// 解析成功但几何明显损坏（W<400 || H<300）。
	if err := os.WriteFile(FilePath("settings-window"), []byte(`{"W":100,"H":50}`), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, ok := Load("settings-window"); ok {
		t.Fatal("过小几何应为 false")
	}

	// 旧壳真实形状 + 未写全字段（缺 Maximized）也能读。
	legacy := "{\n  \"X\": 12,\n  \"Y\": 34,\n  \"W\": 800,\n  \"H\": 600\n}"
	if err := os.WriteFile(FilePath("settings-window"), []byte(legacy), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	g, ok := Load("settings-window")
	if !ok || g != (Geom{X: 12, Y: 34, W: 800, H: 600}) {
		t.Fatalf("legacy 未写全字段: got (%+v, %v)", g, ok)
	}
}

// TestMarshalIndentMaximizedFalse 覆盖非最大化分支的字段拼写。
func TestMarshalIndentMaximizedFalse(t *testing.T) {
	got, err := MarshalIndent(Geom{X: -8, Y: -8, W: 1936, H: 1048, Maximized: false})
	if err != nil {
		t.Fatalf("MarshalIndent: %v", err)
	}
	want := `{
  "X": -8,
  "Y": -8,
  "W": 1936,
  "H": 1048,
  "Maximized": false
}`
	if !bytes.Equal(got, []byte(want)) {
		t.Fatalf("格式漂移\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}
