package uisrv

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleApps_AggregatesMobileAndLocal(t *testing.T) {
	ui := newTestServerWithProxy(t)
	forceCapturingOff(t, ui)

	png := mustDecodeTestPNG(t)
	if ui.appIconCache == nil {
		ui.appIconCache = newAppIconCache(t.TempDir())
	}
	// 仅给 MyBrowser.exe 提供图标，NoIcon.exe 无图标应被过滤。
	ui.appIconCache.PutDesktop("MyBrowser.exe", png)

	// 预置多条手机应用元数据：仅「有图标 + 非包名真实名称」应保留。
	ui.appMetaMu.Lock()
	ui.appMetaCache = map[string]appMeta{
		"com.tencent.mm":           {label: "微信", iconPNG: png},
		"com.idle.app":             {label: "后台应用", iconPNG: png},
		"com.noicon.app":           {label: "有名字无图标"},
		"com.android.overlay.test": {label: "com.android.overlay.test", iconPNG: png},
	}
	ui.appMetaMu.Unlock()

	// 写入模拟活跃会话：包含合格/不合格的本机进程与手机包名。
	f1 := seedBodyFlow(t, ui, "APP_TEST_1", "RESP_1")
	f1.AppName = "MyBrowser.exe"
	f1.AppPackage = ""
	f2 := seedBodyFlow(t, ui, "APP_TEST_2", "RESP_2")
	f2.AppName = ""
	f2.AppPackage = "com.tencent.mm"
	f3 := seedBodyFlow(t, ui, "APP_TEST_3", "RESP_3")
	f3.AppName = "NoIconLocalApp_NotExist.exe"
	f3.AppPackage = ""
	f4 := seedBodyFlow(t, ui, "APP_TEST_4", "RESP_4")
	f4.AppName = ""
	f4.AppPackage = "com.noicon.app"
	f5 := seedBodyFlow(t, ui, "APP_TEST_5", "RESP_5")
	f5.AppName = ""
	f5.AppPackage = "com.empty.label"

	rec := httptest.NewRecorder()
	ui.handleApps(rec, httptest.NewRequest(http.MethodGet, "/api/apps", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/apps status = %d, want 200", rec.Code)
	}
	var out struct {
		Count int            `json:"count"`
		Apps  []knownAppItem `json:"apps"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal /api/apps: %v", err)
	}
	byVal := map[string]knownAppItem{}
	for _, it := range out.Apps {
		byVal[it.Value] = it
	}
	b, ok := byVal["MyBrowser.exe"]
	if !ok || b.Kind != "local" || b.Label != "MyBrowser" || !b.InFlows {
		t.Fatalf("MyBrowser.exe 聚合异常: %+v", b)
	}
	mm, ok := byVal["com.tencent.mm"]
	if !ok || mm.Kind != "mobile" || mm.Label != "微信" || !mm.InFlows {
		t.Fatalf("com.tencent.mm 聚合异常: %+v", mm)
	}
	idle, ok := byVal["com.idle.app"]
	if !ok || idle.Kind != "mobile" || idle.Label != "后台应用" || idle.InFlows {
		t.Fatalf("com.idle.app 聚合异常: %+v", idle)
	}
	for _, excluded := range []string{"NoIconLocalApp_NotExist.exe", "com.noicon.app", "com.android.overlay.test", "com.empty.label"} {
		if _, found := byVal[excluded]; found {
			t.Fatalf("不符合「有完整图标且有真实名称」的条目不应出现在 /api/apps：%s", excluded)
		}
	}
	// inFlows 条目应排在非活跃条目之前
	mmIdx, idleIdx := -1, -1
	for i, it := range out.Apps {
		if it.Value == "com.tencent.mm" {
			mmIdx = i
		}
		if it.Value == "com.idle.app" {
			idleIdx = i
		}
	}
	if mmIdx < 0 || idleIdx < 0 || mmIdx > idleIdx {
		t.Fatalf("活跃会话应用应排在前面：mmIdx=%d idleIdx=%d", mmIdx, idleIdx)
	}
}
