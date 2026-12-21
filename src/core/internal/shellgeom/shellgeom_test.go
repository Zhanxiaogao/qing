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

func TestScaleDIPAndTargetChildSize(t *testing.T) {
	if got := ScaleDIP(1160, 0); got != 1160 {
		t.Fatalf("ScaleDIP(1160, 0) = %d, want 1160", got)
	}
	if got := ScaleDIP(1160, 96); got != 1160 {
		t.Fatalf("ScaleDIP(1160, 96) = %d, want 1160", got)
	}
	if got := ScaleDIP(1160, 120); got != 1450 {
		t.Fatalf("ScaleDIP(1160, 120) = %d, want 1450", got)
	}
	if got := ScaleDIP(1160, 144); got != 1740 {
		t.Fatalf("ScaleDIP(1160, 144) = %d, want 1740", got)
	}

	// 1920x1080 @ 100%（工作区 1920x1040，90% 上限 1728x936）：1160x760 不触发裁剪。
	w, h := TargetChildSize(1160, 760, 96, WorkArea{Left: 0, Top: 0, Right: 1920, Bottom: 1040})
	if w != 1160 || h != 760 {
		t.Fatalf("1080p@100%% TargetChildSize = %dx%d, want 1160x760", w, h)
	}

	// 1920x1080 @ 150%（工作区 1920x1020，90% 上限 1728x918）：1740x1140 封顶到 1728x918。
	w, h = TargetChildSize(1160, 760, 144, WorkArea{Left: 0, Top: 0, Right: 1920, Bottom: 1020})
	if w != 1728 || h != 918 {
		t.Fatalf("1080p@150%% TargetChildSize = %dx%d, want 1728x918", w, h)
	}

	// 2560x1440 @ 150%（工作区 2560x1380，90% 上限 2304x1242）：1740x1140 完整展开不裁剪。
	w, h = TargetChildSize(1160, 760, 144, WorkArea{Left: 0, Top: 0, Right: 2560, Bottom: 1380})
	if w != 1740 || h != 1140 {
		t.Fatalf("1440p@150%% TargetChildSize = %dx%d, want 1740x1140", w, h)
	}

	// 1366x768 @ 100%（工作区 1366x728，90% 上限 1229x655）：高度 760 封顶到 655。
	w, h = TargetChildSize(1160, 760, 96, WorkArea{Left: 0, Top: 0, Right: 1366, Bottom: 728})
	if w != 1160 || h != 655 {
		t.Fatalf("768p@100%% TargetChildSize = %dx%d, want 1160x655", w, h)
	}
}

func TestEffectiveMinSizeAndTargetWindowSize(t *testing.T) {
	// 1. 1920x1080 @ 100%（工作区 1920x1040）：主窗 760x540、常规 640x480、极简 440x380 均不裁剪。
	w1080 := WorkArea{Left: 0, Top: 0, Right: 1920, Bottom: 1040}
	if w, h := EffectiveMinSize(760, 540, 96, w1080); w != 760 || h != 540 {
		t.Fatalf("1080p@100%% 主窗 EffectiveMinSize = %dx%d, want 760x540", w, h)
	}
	if w, h := EffectiveMinSize(640, 480, 96, w1080); w != 640 || h != 480 {
		t.Fatalf("1080p@100%% 常规 EffectiveMinSize = %dx%d, want 640x480", w, h)
	}
	if w, h := EffectiveMinSize(440, 380, 96, w1080); w != 440 || h != 380 {
		t.Fatalf("1080p@100%% 极简 EffectiveMinSize = %dx%d, want 440x380", w, h)
	}

	// 2. 1920x1080 @ 125%（半屏 960px）：主窗 760 DIP = 950px <= 960px，兼容 Aero Snap 半屏贴靠。
	w1080_125 := WorkArea{Left: 0, Top: 0, Right: 1920, Bottom: 1030}
	if w, h := EffectiveMinSize(760, 540, 120, w1080_125); w != 950 || h != 675 {
		t.Fatalf("1080p@125%% 主窗 EffectiveMinSize = %dx%d, want 950x675", w, h)
	}

	// 3. 1920x1080 @ 175%（工作区 1920x1010，90% 上限 1728x909）：主窗高度 945 封顶到 909。
	w1080_175 := WorkArea{Left: 0, Top: 0, Right: 1920, Bottom: 1010}
	if w, h := EffectiveMinSize(760, 540, 168, w1080_175); w != 1330 || h != 909 {
		t.Fatalf("1080p@175%% 主窗 EffectiveMinSize = %dx%d, want 1330x909", w, h)
	}

	// 4. 竖屏 1080x1920 @ 150%（工作区 1080x1860，90% 上限 972x1674）：主窗宽度 1140 封顶到 972。
	wPortrait := WorkArea{Left: 0, Top: 0, Right: 1080, Bottom: 1860}
	if w, h := EffectiveMinSize(760, 540, 144, wPortrait); w != 972 || h != 810 {
		t.Fatalf("竖屏 150%% 主窗 EffectiveMinSize = %dx%d, want 972x810", w, h)
	}

	// 5. 绝对底线保底：工作区 420x320 @ 100%，90% = 378x288 < 400x300，但工作区 >= 400x300 → 封顶保底到 400x300。
	wFloor := WorkArea{Left: 0, Top: 0, Right: 420, Bottom: 320}
	if w, h := EffectiveMinSize(760, 540, 96, wFloor); w != 400 || h != 300 {
		t.Fatalf("底线保底 EffectiveMinSize = %dx%d, want 400x300", w, h)
	}

	// 6. 极端小屏（工作区本身小于 400x300 DIP 底线）：退让至工作区 100%，不超屏。
	wTiny := WorkArea{Left: 0, Top: 0, Right: 600, Bottom: 360}
	if w, h := EffectiveMinSize(760, 540, 192, wTiny); w != 600 || h != 360 {
		t.Fatalf("极端小屏 EffectiveMinSize = %dx%d, want 600x360", w, h)
	}

	// 7. 主窗首次默认尺寸 1440x900 在 1366x768 @ 100%（工作区 1366x728）下以 90% 封顶：1229x655。
	w768 := WorkArea{Left: 0, Top: 0, Right: 1366, Bottom: 728}
	if w, h := TargetWindowSize(1440, 900, 760, 540, 96, w768); w != 1229 || h != 655 {
		t.Fatalf("768p 主窗 TargetWindowSize = %dx%d, want 1229x655", w, h)
	}
}

func TestResolveWindowGeom(t *testing.T) {
	work := WorkArea{Left: 0, Top: 0, Right: 1920, Bottom: 1040}

	// 1. 无记忆：按默认目标尺寸居中，不回写。
	g, usedSaved, persist := ResolveWindowGeom(Geom{}, false, 1160, 760, 640, 480, 96, work)
	wantDefault := Geom{X: 380, Y: 140, W: 1160, H: 760}
	if g != wantDefault || usedSaved || persist {
		t.Fatalf("无记忆 = (%+v, used=%v, persist=%v), want (%+v, false, false)", g, usedSaved, persist, wantDefault)
	}

	// 2. 历史记忆介于「最小与默认之间」（如用户缩小到 800x600）：原样保留，不抬回默认，不回写。
	savedBetween := Geom{X: 200, Y: 150, W: 800, H: 600}
	g, usedSaved, persist = ResolveWindowGeom(savedBetween, true, 1160, 760, 640, 480, 96, work)
	if g != savedBetween || !usedSaved || persist {
		t.Fatalf("最小与默认之间保留 = (%+v, used=%v, persist=%v), want (%+v, true, false)", g, usedSaved, persist, savedBetween)
	}

	// 3. 历史记忆小于有效最小尺寸且靠右下角：仅抬升至有效最小尺寸（640x480）并夹回工作区，要求回写。
	savedTooSmall := Geom{X: 1500, Y: 700, W: 480, H: 360}
	g, usedSaved, persist = ResolveWindowGeom(savedTooSmall, true, 1160, 760, 640, 480, 96, work)
	wantLifted := Geom{X: 1280, Y: 560, W: 640, H: 480}
	if g != wantLifted || !usedSaved || !persist {
		t.Fatalf("低于最小尺寸抬升 = (%+v, used=%v, persist=%v), want (%+v, true, true)", g, usedSaved, persist, wantLifted)
	}

	// 4. 单边不足（宽大于最小、高小于最小）：仅抬升高并保留 Maximized 标记。
	savedPartial := Geom{X: 100, Y: 100, W: 900, H: 400, Maximized: true}
	g, usedSaved, persist = ResolveWindowGeom(savedPartial, true, 1160, 760, 640, 480, 96, work)
	wantPartial := Geom{X: 100, Y: 100, W: 900, H: 480, Maximized: true}
	if g != wantPartial || !usedSaved || !persist {
		t.Fatalf("单边抬升 = (%+v, used=%v, persist=%v), want (%+v, true, true)", g, usedSaved, persist, wantPartial)
	}

	// 5. 整块出屏：自愈为默认居中并回写。
	savedOff := Geom{X: 2500, Y: 100, W: 1160, H: 760}
	g, usedSaved, persist = ResolveWindowGeom(savedOff, true, 1160, 760, 640, 480, 96, work)
	if g != wantDefault || usedSaved || !persist {
		t.Fatalf("出屏自愈 = (%+v, used=%v, persist=%v), want (%+v, false, true)", g, usedSaved, persist, wantDefault)
	}

	// 6. 超屏坏数据（如旧版 Maximize 存了 1936x1048）：自愈为默认居中并回写。
	savedOver := Geom{X: -8, Y: -8, W: 1936, H: 1048}
	g, usedSaved, persist = ResolveWindowGeom(savedOver, true, 1160, 760, 640, 480, 96, work)
	if g != wantDefault || usedSaved || !persist {
		t.Fatalf("超屏自愈 = (%+v, used=%v, persist=%v), want (%+v, false, true)", g, usedSaved, persist, wantDefault)
	}
}

func TestClampRuntimeGeom(t *testing.T) {
	work := WorkArea{Left: 0, Top: 0, Right: 1920, Bottom: 1040}

	// 1. 合法区间内且完全在屏内：不改动。
	curOK := Geom{X: 100, Y: 80, W: 900, H: 600}
	if got, changed := ClampRuntimeGeom(curOK, 760, 540, 96, work); changed || got != curOK {
		t.Fatalf("合法矩形不应改动: got=(%+v, %v)", got, changed)
	}

	// 2. 切到更高 DPI（150% → 主窗最小 1140x810）：温和抬升并夹回工作区。
	curLowDPI := Geom{X: 900, Y: 300, W: 800, H: 600}
	got, changed := ClampRuntimeGeom(curLowDPI, 760, 540, 144, work)
	want := Geom{X: 780, Y: 230, W: 1140, H: 810}
	if !changed || got != want {
		t.Fatalf("高 DPI 抬升 = (%+v, %v), want (%+v, true)", got, changed, want)
	}

	// 3. 拔掉外接副屏导致隐藏窗整块出屏：居中拉回当前屏工作区。
	curOff := Geom{X: 2400, Y: 100, W: 800, H: 600}
	got, changed = ClampRuntimeGeom(curOff, 640, 480, 96, work)
	wantCenter := Geom{X: 560, Y: 220, W: 800, H: 600}
	if !changed || got != wantCenter {
		t.Fatalf("出屏拉回居中 = (%+v, %v), want (%+v, true)", got, changed, wantCenter)
	}

	// 4. 标题栏顶边出屏（Y < work.Top）：夹回工作区顶部。
	curTopOut := Geom{X: 200, Y: -40, W: 800, H: 600}
	got, changed = ClampRuntimeGeom(curTopOut, 640, 480, 96, work)
	wantTop := Geom{X: 200, Y: 0, W: 800, H: 600}
	if !changed || got != wantTop {
		t.Fatalf("顶边夹回 = (%+v, %v), want (%+v, true)", got, changed, wantTop)
	}
}
