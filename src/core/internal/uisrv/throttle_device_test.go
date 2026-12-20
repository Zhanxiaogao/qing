package uisrv

// 网速限制·按设备：接口层的规范化与拒绝口径。
//
// 锁两件事：
// ① 非法 deviceScope 一律归零（语义回到旧配置），设备白名单去空串 + 去重；
// ② 「已选指定设备却一台都没勾」必须 400 说明原因 —— 否则保存成功但一条都不生效。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"qing/core/internal/certmgr"
	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

func TestNormalizeThrottleDeviceScope(t *testing.T) {
	cases := []struct {
		name      string
		cfg       proxy.ThrottleConfig
		wantIdx   int
		wantMsg   bool
		wantScope string
		wantIDs   []string
	}{
		{
			name:      "老配置零值不动",
			cfg:       proxy.ThrottleConfig{},
			wantIdx:   -1,
			wantScope: "",
		},
		{
			name:      "非法范围归零",
			cfg:       proxy.ThrottleConfig{DeviceScope: "bogus", DeviceIDs: []string{"mac:a"}},
			wantIdx:   -1,
			wantScope: "",
			wantIDs:   []string{"mac:a"},
		},
		{
			name:      "白名单去空串与重复项",
			cfg:       proxy.ThrottleConfig{DeviceScope: proxy.ThrottleDeviceSelected, DeviceIDs: []string{" mac:a ", "", "mac:a", "mac:b"}},
			wantIdx:   -1,
			wantScope: proxy.ThrottleDeviceSelected,
			wantIDs:   []string{"mac:a", "mac:b"},
		},
		{
			name:    "全局指定但一台都没勾要拒",
			cfg:     proxy.ThrottleConfig{DeviceScope: proxy.ThrottleDeviceSelected, DeviceIDs: []string{"  "}},
			wantIdx: -1,
			wantMsg: true,
		},
		{
			name: "规则指定但一台都没勾要拒",
			cfg: proxy.ThrottleConfig{Profiles: []proxy.ThrottleProfile{
				{Host: "a.com", Mode: proxy.Throttle5G, DeviceScope: proxy.ThrottleDeviceSelected},
			}},
			wantIdx: 0,
			wantMsg: true,
		},
		{
			name: "规则跟随全局合法",
			cfg: proxy.ThrottleConfig{
				DeviceScope: proxy.ThrottleDeviceSelected, DeviceIDs: []string{"mac:a"},
				Profiles: []proxy.ThrottleProfile{{Host: "a.com", Mode: proxy.Throttle5G, DeviceScope: "INHERIT"}},
			},
			wantIdx:   -1,
			wantScope: proxy.ThrottleDeviceSelected,
			wantIDs:   []string{"mac:a"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			idx, msg := normalizeThrottleDeviceScope(&c.cfg)
			if c.wantMsg {
				if msg == "" {
					t.Fatal("应判为不合法，实际通过")
				}
				if idx != c.wantIdx {
					t.Fatalf("不合法下标应为 %d，实际 %d（msg=%s）", c.wantIdx, idx, msg)
				}
				return
			}
			if msg != "" {
				t.Fatalf("应判为合法，实际拒绝：第 %d 条 %s", idx, msg)
			}
			if c.wantScope != "" && c.cfg.DeviceScope != c.wantScope {
				t.Fatalf("全局范围应为 %q，实际 %q", c.wantScope, c.cfg.DeviceScope)
			}
			if c.wantIDs != nil && !slices.Equal(c.cfg.DeviceIDs, c.wantIDs) {
				t.Fatalf("白名单应为 %v，实际 %v", c.wantIDs, c.cfg.DeviceIDs)
			}
		})
	}
}

// PUT / POST import 必须共用同一套设备校验：空白名单 = 400，合法值原样往返。
func TestThrottleAPI_DeviceScopeValidation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", dir)
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	pSrv := proxy.New("127.0.0.1:0", cm)
	api := New(pSrv, cm, Config{ProxyType: "http", ListenIP: "127.0.0.1", Port: 0, AutoDecrypt: true})

	call := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept-Language", "zh-CN")
		w := httptest.NewRecorder()
		api.Handler().ServeHTTP(w, req)
		return w
	}

	// 全局指定设备但没勾任何一台。
	wantPick := i18n.TActive(i18n.KeyCoreThPickDevice)
	w := call(http.MethodPut, "/api/throttle", `{"enabled":true,"index":0,"deviceScope":"selected","deviceIds":[],
		"profiles":[{"id":"p","host":"a.com","mode":"5g"}]}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), wantPick) {
		t.Fatalf("全局空白名单应 400 并说明原因，实际 %d %s", w.Code, w.Body.String())
	}

	// 规则指定设备但没勾任何一台（要带规则下标）。
	wantRuleMsg := throttleDeviceScopeMsg(0, wantPick)
	w = call(http.MethodPut, "/api/throttle", `{"enabled":true,"index":0,
		"profiles":[{"id":"p","host":"a.com","mode":"5g","deviceScope":"selected"}]}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), wantRuleMsg) {
		t.Fatalf("规则空白名单应 400 并带下标，实际 %d %s", w.Code, w.Body.String())
	}

	// 导入路径同一套口径。
	w = call(http.MethodPost, "/api/throttle/import", `{"enabled":true,
		"profiles":[{"id":"p","host":"a.com","mode":"5g","deviceScope":"selected","deviceIds":["  "]}]}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("导入空白名单应 400，实际 %d %s", w.Code, w.Body.String())
	}

	// 合法值：非法范围归零、白名单去重清洗，并且 GET 原样带回新字段。
	w = call(http.MethodPut, "/api/throttle", `{"enabled":true,"index":0,"deviceScope":"selected",
		"deviceIds":[" mac:a ","","mac:a","mac:b"],
		"profiles":[{"id":"p","host":"a.com","mode":"5g","deviceScope":"inherit"}]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("合法配置应保存成功，实际 %d %s", w.Code, w.Body.String())
	}

	got := api.Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/throttle", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	got.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/throttle 失败：%d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"deviceScope":"selected"`) || !strings.Contains(body, `"deviceIds":["mac:a","mac:b"]`) {
		t.Fatalf("GET 未带回设备范围与去重后的白名单：%s", body)
	}
}

// POST /api/devices/sync 必须保留网络限制（全局与规则级）已绑定的历史设备，
// 避免清空抓包列表或设备离线后被同步接口刷掉。
func TestDevicesSync_KeepsThrottleBoundDevices(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", dir)
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	pSrv := proxy.New("127.0.0.1:0", cm)
	api := New(pSrv, cm, Config{ProxyType: "http", ListenIP: "127.0.0.1", Port: 0, AutoDecrypt: true})

	// 登记两台历史设备（当前没有任何抓包流量，也未固定、未绑定 AI 规则）。
	globalDev := pSrv.DeviceIDOfIP("10.0.0.11")
	ruleDev := pSrv.DeviceIDOfIP("10.0.0.12")
	unrelatedDev := pSrv.DeviceIDOfIP("10.0.0.99")

	pSrv.SetThrottleConfig(&proxy.ThrottleConfig{
		Enabled:     true,
		Index:       0,
		DeviceScope: proxy.ThrottleDeviceSelected,
		DeviceIDs:   []string{globalDev},
		Profiles: []proxy.ThrottleProfile{
			{
				ID:          "p1",
				Host:        "example.com",
				Mode:        proxy.Throttle5G,
				DeviceScope: proxy.ThrottleDeviceSelected,
				DeviceIDs:   []string{ruleDev},
			},
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/devices/sync", bytes.NewBufferString(`{}`))
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/devices/sync 失败：%d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"`+globalDev+`"`) {
		t.Fatalf("sync 未保留全局限速已绑定设备 %s：%s", globalDev, body)
	}
	if !strings.Contains(body, `"`+ruleDev+`"`) {
		t.Fatalf("sync 未保留规则限速已绑定设备 %s：%s", ruleDev, body)
	}
	if strings.Contains(body, `"`+unrelatedDev+`"`) {
		t.Fatalf("sync 不应包含既无流量又未绑定的设备 %s：%s", unrelatedDev, body)
	}
}
