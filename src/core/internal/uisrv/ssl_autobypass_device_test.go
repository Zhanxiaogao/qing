package uisrv

// 自动绕行 API 的「设备维度」回归：条目主键是「设备 + 域名」，
// 查询/移除既能精准到一台设备，也要在只给域名时按域名处理全部设备。

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"qing/core/internal/proxy"
)

func sslAutoBypassGet(t *testing.T, a *Server, rawURL string) (resp map[string]any, items []proxy.AutoBypassEntry) {
	t.Helper()
	rec := httptest.NewRecorder()
	a.handleSSLAutoBypass(rec, httptest.NewRequest(http.MethodGet, rawURL, nil))
	if rec.Code != 200 {
		t.Fatalf("GET %s status = %d: %s", rawURL, rec.Code, rec.Body.String())
	}
	var got struct {
		Enabled       bool                    `json:"enabled"`
		SilentPin     bool                    `json:"silentPin"`
		PromoteParent bool                    `json:"promoteParent"`
		Items         []proxy.AutoBypassEntry `json:"items"`
		Matched       *proxy.AutoBypassEntry  `json:"matched"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析 GET 响应失败: %v", err)
	}
	out := map[string]any{"enabled": got.Enabled, "silentPin": got.SilentPin, "promoteParent": got.PromoteParent}
	if got.Matched != nil {
		out["matched"] = *got.Matched
	} else {
		out["matched"] = nil
	}
	return out, got.Items
}

func TestSSLAutoBypassAPI_DeviceScopedReadAndRemove(t *testing.T) {
	a, _ := newSSLTestServer(t)
	cfg := proxy.DefaultSSLProxyingConfig()
	on := true
	cfg.AutoBypassOnFail = &on
	a.srv.SetSSLProxying(&cfg)

	devA := a.srv.DeviceIDOfIP("192.0.2.55")
	if !a.srv.RenameDevice(devA, "小王的手机") {
		t.Fatal("RenameDevice 失败")
	}
	devB := a.srv.DeviceIDOfIP("192.0.2.56")
	badCert := errors.New("remote error: tls: bad certificate")
	if !a.srv.RecordTLSFailureDevice(devA, "svc.example.com", badCert, true) {
		t.Fatal("设备 A 记录应入表")
	}
	if !a.srv.RecordTLSFailureDevice(devB, "svc.example.com", badCert, true) {
		t.Fatal("设备 B 记录应入表")
	}

	// items 里必须带 deviceId / deviceName（别名）/ clientIp / expiresAt / triggerKind
	_, items := sslAutoBypassGet(t, a, "/api/sslproxying/autobypass")
	if len(items) != 2 {
		t.Fatalf("items 条数 = %d, want 2", len(items))
	}
	seen := make(map[string]proxy.AutoBypassEntry, 2)
	for _, it := range items {
		seen[it.DeviceID] = it
	}
	ea, ok := seen[devA]
	if !ok {
		t.Fatalf("缺少设备 A 的条目: %+v", items)
	}
	if ea.DeviceName != "小王的手机" || ea.ClientIP != "192.0.2.55" {
		t.Fatalf("设备 A 详情 = name:%q ip:%q, want 小王的手机 / 192.0.2.55", ea.DeviceName, ea.ClientIP)
	}
	if ea.ExpiresAt <= ea.FirstAt || ea.TriggerKind != proxy.AutoBypassTriggerCertAlert {
		t.Fatalf("条目元数据异常: %+v", ea)
	}

	// ?host=&deviceId= 精准命中设备 A；设备 C 不命中
	got, _ := sslAutoBypassGet(t, a, "/api/sslproxying/autobypass?host=svc.example.com&deviceId="+devA)
	if m, ok := got["matched"].(proxy.AutoBypassEntry); !ok || m.DeviceID != devA {
		t.Fatalf("deviceId 精准查询命中异常: %+v", got["matched"])
	}
	gotOther, _ := sslAutoBypassGet(t, a, "/api/sslproxying/autobypass?host=svc.example.com&deviceId=ip:203.0.113.1")
	if gotOther["matched"] != nil {
		t.Fatalf("其他设备不应命中: %+v", gotOther["matched"])
	}
	// ?clientIp= 也能定位（只查不建）
	gotIP, _ := sslAutoBypassGet(t, a, "/api/sslproxying/autobypass?host=svc.example.com&clientIp=192.0.2.55")
	if m, ok := gotIP["matched"].(proxy.AutoBypassEntry); !ok || m.DeviceID != devA {
		t.Fatalf("clientIp 查询命中异常: %+v", gotIP["matched"])
	}

	// DELETE 带 deviceId：只移除设备 A
	recDel := httptest.NewRecorder()
	a.handleSSLAutoBypass(recDel, httptest.NewRequest(http.MethodDelete,
		"/api/sslproxying/autobypass?host=svc.example.com&deviceId="+devA, nil))
	if recDel.Code != 200 {
		t.Fatalf("DELETE status = %d", recDel.Code)
	}
	if _, still := a.srv.MatchAutoBypassDevice(devA, "svc.example.com"); still {
		t.Fatal("设备 A 的条目应已移除")
	}
	if _, still := a.srv.MatchAutoBypassDevice(devB, "svc.example.com"); !still {
		t.Fatal("移除设备 A 不得连带移除设备 B")
	}

	// DELETE 不带 deviceId：移除该域名全部设备条目
	recDelAll := httptest.NewRecorder()
	a.handleSSLAutoBypass(recDelAll, httptest.NewRequest(http.MethodDelete,
		"/api/sslproxying/autobypass?host=svc.example.com", nil))
	if recDelAll.Code != 200 {
		t.Fatalf("DELETE host status = %d", recDelAll.Code)
	}
	if _, still := a.srv.MatchAutoBypassDevice(devB, "svc.example.com"); still {
		t.Fatal("不带 deviceId 时应移除该域名全部设备条目")
	}
}

func TestSSLAutoBypassAPI_PromoteParentEchoAndPromoteDevice(t *testing.T) {
	a, _ := newSSLTestServer(t)

	// 默认全关：GET 必须回 enabled=false / silentPin=false / promoteParent=false
	got, _ := sslAutoBypassGet(t, a, "/api/sslproxying/autobypass")
	if got["enabled"] != false || got["silentPin"] != false || got["promoteParent"] != false {
		t.Fatalf("默认开关应全关，实际: %+v", got)
	}

	// 打开后 GET 必须回 true（前端复选框据此点亮）
	cfg := proxy.DefaultSSLProxyingConfig()
	on := true
	cfg.AutoBypassOnFail = &on
	cfg.AutoBypassSilentPin = &on
	cfg.AutoBypassPromoteParent = &on
	raw, _ := json.Marshal(cfg)
	recPut := httptest.NewRecorder()
	a.handleSSLProxying(recPut, httptest.NewRequest(http.MethodPut, "/api/sslproxying", bytes.NewReader(raw)))
	if recPut.Code != 200 {
		t.Fatalf("PUT sslproxying status = %d: %s", recPut.Code, recPut.Body.String())
	}
	got, _ = sslAutoBypassGet(t, a, "/api/sslproxying/autobypass")
	if got["enabled"] != true || got["silentPin"] != true || got["promoteParent"] != true {
		t.Fatalf("打开后开关回显异常: %+v", got)
	}

	// POST promote 带 deviceId：转永久 + 只清该设备的临时条目
	devA := a.srv.DeviceIDOfIP("192.0.2.77")
	devB := a.srv.DeviceIDOfIP("192.0.2.78")
	badCert := errors.New("remote error: tls: bad certificate")
	a.srv.RecordTLSFailureDevice(devA, "promote.example.com", badCert, true)
	a.srv.RecordTLSFailureDevice(devB, "promote.example.com", badCert, true)
	recProm := httptest.NewRecorder()
	a.handleSSLAutoBypass(recProm, httptest.NewRequest(http.MethodPost, "/api/sslproxying/autobypass",
		bytes.NewReader([]byte(`{"action":"promote","host":"promote.example.com","deviceId":"`+devA+`"}`))))
	if recProm.Code != 200 {
		t.Fatalf("POST promote status = %d: %s", recProm.Code, recProm.Body.String())
	}
	if _, still := a.srv.MatchAutoBypassDevice(devA, "promote.example.com"); still {
		t.Fatal("promote 后该设备的临时条目应已移出")
	}
	if _, still := a.srv.MatchAutoBypassDevice(devB, "promote.example.com"); !still {
		t.Fatal("promote 只应清该设备的临时条目")
	}
	if a.srv.ShouldDecrypt("promote.example.com") {
		t.Fatal("promote 后应永久绕行该域名")
	}

	// 关闭总开关（PUT autoBypassOnFail=false）必须立即清空剩余临时条目
	off := false
	cfg.AutoBypassOnFail = &off
	rawOff, _ := json.Marshal(cfg)
	recOff := httptest.NewRecorder()
	a.handleSSLProxying(recOff, httptest.NewRequest(http.MethodPut, "/api/sslproxying", bytes.NewReader(rawOff)))
	if recOff.Code != 200 {
		t.Fatalf("PUT off status = %d: %s", recOff.Code, recOff.Body.String())
	}
	gotAfterOff, itemsAfterOff := sslAutoBypassGet(t, a, "/api/sslproxying/autobypass")
	if gotAfterOff["enabled"] != false || len(itemsAfterOff) != 0 {
		t.Fatalf("关闭总开关后应自动清空列表，实际 enabled=%v items=%d", gotAfterOff["enabled"], len(itemsAfterOff))
	}
}
