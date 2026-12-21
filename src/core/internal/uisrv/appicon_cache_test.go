package uisrv

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
	"testing"
	"time"
)

func mustDecodeTestPNG(t *testing.T) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(testIconB64)
	if err != nil {
		t.Fatalf("decode testIconB64: %v", err)
	}
	return b
}

func TestAppIconCache_DesktopAndMobileRoundtrip(t *testing.T) {
	dir := t.TempDir()
	c := newAppIconCache(dir)
	png := mustDecodeTestPNG(t)

	// 本机进程大小写不敏感存取
	c.PutDesktop("Chrome.exe", png)
	if !c.HasDesktop("chrome.exe") {
		t.Fatalf("HasDesktop 应命中已落盘图标")
	}
	if c.HasDesktop("missing.exe") {
		t.Fatalf("HasDesktop 不应命中不存在的图标")
	}
	if got := c.GetDesktop("chrome.exe"); !bytes.Equal(got, png) {
		t.Fatalf("GetDesktop 大小写不敏感读取失败")
	}
	if appIconCacheMaxFiles != 2000 || appIconCacheMaxBytes != 64<<20 {
		t.Fatalf("图标缓存默认上限不符合预期：files=%d bytes=%d", appIconCacheMaxFiles, appIconCacheMaxBytes)
	}

	// 非 PNG 脏数据被拒绝落盘
	c.PutDesktop("bad.exe", []byte("not-a-png"))
	if got := c.GetDesktop("bad.exe"); got != nil {
		t.Fatalf("非 PNG 数据不应写入缓存")
	}

	// 手机应用图标与元数据存取
	c.PutMobile("com.tencent.mm", png)
	if got := c.GetMobile("com.tencent.mm"); !bytes.Equal(got, png) {
		t.Fatalf("GetMobile 读取失败")
	}
	c.PutMobile("../evil", png)
	if got := c.GetMobile("../evil"); got != nil {
		t.Fatalf("非法包名不应写入缓存")
	}

	c.SaveMobileMeta(map[string]string{
		"com.tencent.mm": "微信",
		"../evil":        "穿越",
	})
	meta := c.LoadMobileMeta()
	if len(meta) != 1 || meta["com.tencent.mm"] != "微信" {
		t.Fatalf("LoadMobileMeta 结果不对：%v", meta)
	}
}

func TestAppIconCache_PruneByFileCountAndBytes(t *testing.T) {
	dir := t.TempDir()
	c := newAppIconCache(dir)
	c.maxFiles = 3
	c.maxBytes = 20 << 20
	png := mustDecodeTestPNG(t)

	base := time.Now().Add(-10 * time.Hour)
	for i := 0; i < 5; i++ {
		name := fmt.Sprintf("app%d.exe", i)
		c.PutDesktop(name, png)
		_, p := c.desktopPath(name)
		mt := base.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatalf("chtimes: %v", err)
		}
	}
	c.prune()

	// 最旧的 app0 / app1 应被淘汰，保留较新的 app2 / app3 / app4
	for i := 0; i < 2; i++ {
		if got := c.GetDesktop(fmt.Sprintf("app%d.exe", i)); got != nil {
			t.Fatalf("最旧图标 app%d.exe 应被 LRU 淘汰", i)
		}
	}
	for i := 2; i < 5; i++ {
		if got := c.GetDesktop(fmt.Sprintf("app%d.exe", i)); !bytes.Equal(got, png) {
			t.Fatalf("较新图标 app%d.exe 应被保留", i)
		}
	}

	// 再测按总字节上限裁剪：先重置明确的时间顺序（距今 < 1h 避免被读命中刷新）再裁到只容 1 个文件
	recent := time.Now().Add(-10 * time.Minute)
	for i := 2; i < 5; i++ {
		_, p := c.desktopPath(fmt.Sprintf("app%d.exe", i))
		mt := recent.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatalf("chtimes recent: %v", err)
		}
	}
	c.maxFiles = 100
	c.maxBytes = int64(len(png))
	c.prune()
	kept := 0
	for i := 2; i < 5; i++ {
		if c.GetDesktop(fmt.Sprintf("app%d.exe", i)) != nil {
			kept++
		}
	}
	if kept != 1 || c.GetDesktop("app4.exe") == nil {
		t.Fatalf("按字节上限裁剪后期望仅保留最新 app4.exe，实际 kept=%d", kept)
	}
}

func newServerInDir(t *testing.T, dir string) *Server {
	t.Helper()
	t.Setenv("QING_CONFIG_DIR", dir)
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	p := proxy.New("127.0.0.1:0", cm)
	return New(p, cm, Config{
		ProxyType: "http",
		ListenIP:  "127.0.0.1",
		Port:      9000,
		Theme:     "dark",
		AutoDebug: false,
	})
}

// 模拟重启：手机应用名 + 图标跨重启恢复，同时 /qing/ping 返回 apps=0 保持 CMFA 自愈重推。
func TestMobileAppMetaAndIconPersistAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	png := mustDecodeTestPNG(t)

	// 第一次运行：CMFA 推送微信名称与图标
	srv1 := newServerInDir(t, dir)
	rec := postAppInfo(t, srv1, "192.168.1.50:5555",
		`{"version":1,"apps":[{"pkg":"com.tencent.mm","label":"微信","icon":"`+testIconB64+`"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("推送失败：%d %s", rec.Code, rec.Body.String())
	}

	// 本轮推送后 /qing/ping 应返回 apps=1
	pingRec1 := httptest.NewRecorder()
	pingReq1 := httptest.NewRequest(http.MethodGet, "/qing/ping", nil)
	pingReq1.RemoteAddr = "192.168.1.50:5555"
	srv1.handleQingPing(pingRec1, pingReq1)
	var p1 map[string]any
	_ = json.Unmarshal(pingRec1.Body.Bytes(), &p1)
	if v, _ := p1["apps"].(float64); int(v) != 1 {
		t.Fatalf("首次推送后 /qing/ping apps = %v，期望 1", p1["apps"])
	}

	// 模拟重启：新建 Server 指向同一配置目录
	srv2 := newServerInDir(t, dir)

	// 1) /api/appmeta 应直接恢复「微信」
	metaRec := httptest.NewRecorder()
	srv2.handleAppMeta(metaRec, httptest.NewRequest(http.MethodGet, "/api/appmeta", nil))
	var metaOut struct {
		Count int               `json:"count"`
		Apps  map[string]string `json:"apps"`
	}
	_ = json.Unmarshal(metaRec.Body.Bytes(), &metaOut)
	if metaOut.Apps["com.tencent.mm"] != "微信" {
		t.Fatalf("重启后 /api/appmeta 未恢复应用名：%+v", metaOut)
	}

	// 2) /api/appicon?pkg=com.tencent.mm 应直接从磁盘缓存返回 200 PNG
	icoRec := httptest.NewRecorder()
	srv2.handleAppIcon(icoRec, httptest.NewRequest(http.MethodGet, "/api/appicon?pkg=com.tencent.mm", nil))
	if icoRec.Code != http.StatusOK || !bytes.Equal(icoRec.Body.Bytes(), png) {
		t.Fatalf("重启后手机图标未从磁盘恢复：code=%d len=%d", icoRec.Code, icoRec.Body.Len())
	}

	// 3) 关键：/qing/ping 必须返回 apps=0，确保 CMFA 仍能触发重启自愈重推
	pingRec2 := httptest.NewRecorder()
	pingReq2 := httptest.NewRequest(http.MethodGet, "/qing/ping", nil)
	pingReq2.RemoteAddr = "192.168.1.50:5555"
	srv2.handleQingPing(pingRec2, pingReq2)
	var p2 map[string]any
	_ = json.Unmarshal(pingRec2.Body.Bytes(), &p2)
	if v, _ := p2["apps"].(float64); int(v) != 0 {
		t.Fatalf("重启后尚未收到新推送时 /qing/ping apps = %v，期望 0", p2["apps"])
	}

	// 4) 重启后收到一条无图标改名推送，不得洗白磁盘旧图标
	postAppInfo(t, srv2, "192.168.1.50:5555",
		`{"version":1,"apps":[{"pkg":"com.tencent.mm","label":"WeChat","icon":""}]}`)
	icoRec2 := httptest.NewRecorder()
	srv2.handleAppIcon(icoRec2, httptest.NewRequest(http.MethodGet, "/api/appicon?pkg=com.tencent.mm", nil))
	if icoRec2.Code != http.StatusOK || !bytes.Equal(icoRec2.Body.Bytes(), png) {
		t.Fatalf("重启后无图标推送不应洗白磁盘旧图标：code=%d", icoRec2.Code)
	}

	// 5) 仅有磁盘图标、无 meta.json 记录时，回填内存不应让 /api/appmeta 返回空 label
	srv2.appIconCache.PutMobile("com.icon.only", png)
	if got := srv2.appIconByPackage("com.icon.only"); !bytes.Equal(got, png) {
		t.Fatalf("仅磁盘图标的包应能返回 PNG")
	}
	metaRec2 := httptest.NewRecorder()
	srv2.handleAppMeta(metaRec2, httptest.NewRequest(http.MethodGet, "/api/appmeta", nil))
	var metaOut2 struct {
		Apps map[string]string `json:"apps"`
	}
	_ = json.Unmarshal(metaRec2.Body.Bytes(), &metaOut2)
	if _, hasEmpty := metaOut2.Apps["com.icon.only"]; hasEmpty {
		t.Fatalf("空 label 不应出现在 /api/appmeta 响应中（会阻断前端轮询）")
	}
}

// 模拟重启看历史：sysproc 内存中无该进程登记，但磁盘缓存中有，/api/appicon?name= 应直接返回 200 PNG。
func TestDesktopAppIconPersistAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	png := mustDecodeTestPNG(t)

	srv1 := newServerInDir(t, dir)
	srv1.appIconCache.PutDesktop("HistoryOnlyApp.exe", png)
	// 确认确实落到了 <dir>/app-icons/desktop/ 下
	if entries, err := os.ReadDir(filepath.Join(dir, "app-icons", "desktop")); err != nil || len(entries) != 1 {
		t.Fatalf("桌面图标未写入预期目录：err=%v entries=%d", err, len(entries))
	}

	srv2 := newServerInDir(t, dir)
	rec := httptest.NewRecorder()
	srv2.handleAppIcon(rec, httptest.NewRequest(http.MethodGet, "/api/appicon?name=historyonlyapp.exe", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("重启后从磁盘恢复本机进程图标失败：status=%d", rec.Code)
	}
	if !bytes.Equal(rec.Body.Bytes(), png) {
		t.Fatalf("返回的 PNG 字节与写入不一致")
	}
}
