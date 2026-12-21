package uisrv

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
	"qing/core/internal/testutil"
)

func newCollabTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", dir)
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := proxy.New("127.0.0.1:0", cm)
	t.Cleanup(func() { _ = srv.Shutdown() })
	s := New(srv, cm, Config{
		ProxyType: "http",
		ListenIP:  "0.0.0.0",
		Port:      9000,
		Capturing: false,
	})
	s.cfgMu.Lock()
	s.cfg.Capturing = false
	s.cfgMu.Unlock()
	return s
}

func TestCollabPingWorksOnUIPortWhenCaptureStopped(t *testing.T) {
	s := newCollabTestServer(t)
	h := s.Handler()

	// 公网来源必须拒绝 403
	pubReq := httptest.NewRequest(http.MethodGet, "http://192.168.1.10:9001/qing/ping", nil)
	pubReq.RemoteAddr = "203.0.113.5:55555"
	pubRec := httptest.NewRecorder()
	h.ServeHTTP(pubRec, pubReq)
	if pubRec.Code != http.StatusForbidden {
		t.Fatalf("public IP /qing/ping = %d, want 403", pubRec.Code)
	}

	// 私有局域网来源在停抓状态下通过 9001 必须 200，返回 capturing=false，且绝不泄露 pairToken
	lanReq := httptest.NewRequest(http.MethodGet, "http://192.168.1.10:9001/qing/ping", nil)
	lanReq.RemoteAddr = "192.168.1.50:55555"
	lanRec := httptest.NewRecorder()
	h.ServeHTTP(lanRec, lanReq)
	if lanRec.Code != http.StatusOK {
		t.Fatalf("LAN /qing/ping = %d, body=%s", lanRec.Code, lanRec.Body.String())
	}
	var ping map[string]any
	if err := json.Unmarshal(lanRec.Body.Bytes(), &ping); err != nil {
		t.Fatal(err)
	}
	if ping["qing"] != true {
		t.Fatalf("ping.qing != true: %v", ping)
	}
	if leaked, exists := ping["pairToken"]; exists && leaked != "" {
		t.Fatalf("安全违规：LAN /qing/ping 不得泄露 pairToken，实际=%v", leaked)
	}
	if ping["capturing"] != false {
		t.Fatalf("停抓状态下 capturing 应为 false，实际 %v", ping["capturing"])
	}

	// 局域网来源访问 /api/network 必须被 lanGuard 拒绝（403），防止旁路窃取 pairToken
	lanNetReq := httptest.NewRequest(http.MethodGet, "http://192.168.1.10:9001/api/network", nil)
	lanNetReq.RemoteAddr = "192.168.1.50:55555"
	lanNetRec := httptest.NewRecorder()
	h.ServeHTTP(lanNetRec, lanNetReq)
	if lanNetRec.Code != http.StatusForbidden {
		t.Fatalf("LAN /api/network = %d, want 403", lanNetRec.Code)
	}

	// 仅本机回环来源访问 /api/network 才返回 pairToken（供桌面端生成配对二维码）
	localNetReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:9001/api/network", nil)
	localNetReq.RemoteAddr = "127.0.0.1:55555"
	localNetRec := httptest.NewRecorder()
	h.ServeHTTP(localNetRec, localNetReq)
	if localNetRec.Code != http.StatusOK {
		t.Fatalf("loopback /api/network = %d, body=%s", localNetRec.Code, localNetRec.Body.String())
	}
	var netResp map[string]any
	if err := json.Unmarshal(localNetRec.Body.Bytes(), &netResp); err != nil {
		t.Fatal(err)
	}
	tok, _ := netResp["pairToken"].(string)
	if tok == "" {
		t.Fatalf("loopback /api/network 必须返回非空 pairToken")
	}

	// 局域网私有 IP 无需携带令牌即可访问 /qing/collab/pair-cert 签发专属二级子 CA（200）
	noTokReq := httptest.NewRequest(http.MethodPost, "http://192.168.1.10:9001/qing/collab/pair-cert", bytes.NewBufferString(`{"deviceId":"d0"}`))
	noTokReq.RemoteAddr = "192.168.1.50:55556"
	noTokRec := httptest.NewRecorder()
	h.ServeHTTP(noTokRec, noTokReq)
	if noTokRec.Code != http.StatusOK {
		t.Fatalf("LAN no-token pair-cert = %d, want 200, body=%s", noTokRec.Code, noTokRec.Body.String())
	}

	// 非私有公网 IP 访问 /qing/collab/pair-cert 必须被拒绝（403）
	pubPairReq := httptest.NewRequest(http.MethodPost, "http://192.168.1.10:9001/qing/collab/pair-cert", bytes.NewBufferString(`{"deviceId":"d0"}`))
	pubPairReq.RemoteAddr = "203.0.113.5:55556"
	pubPairRec := httptest.NewRecorder()
	h.ServeHTTP(pubPairRec, pubPairReq)
	if pubPairRec.Code != http.StatusForbidden {
		t.Fatalf("public IP pair-cert = %d, want 403", pubPairRec.Code)
	}

	// 携带令牌签发专属二级子 CA 必须 200 且可安装到手机 certmgr
	pairReq := httptest.NewRequest(http.MethodPost, "http://192.168.1.10:9001/qing/collab/pair-cert", bytes.NewBufferString(`{"deviceId":"d1","deviceName":"PhoneA"}`))
	pairReq.RemoteAddr = "192.168.1.50:55557"
	pairReq.Header.Set("X-Qing-Collab-Token", tok)
	pairRec := httptest.NewRecorder()
	h.ServeHTTP(pairRec, pairReq)
	if pairRec.Code != http.StatusOK {
		t.Fatalf("pair-cert = %d, body=%s", pairRec.Code, pairRec.Body.String())
	}
	var bundle struct {
		OK         bool   `json:"ok"`
		RootPEM    string `json:"rootPem"`
		SubCertPEM string `json:"subCertPem"`
		SubKeyPEM  string `json:"subKeyPem"`
		Desktop    string `json:"desktopName"`
	}
	if err := json.Unmarshal(pairRec.Body.Bytes(), &bundle); err != nil || !bundle.OK {
		t.Fatalf("decode pair-cert failed: %v, body=%s", err, pairRec.Body.String())
	}
	mobMgr, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := mobMgr.InstallSubCA([]byte(bundle.RootPEM), []byte(bundle.SubCertPEM), []byte(bundle.SubKeyPEM), bundle.Desktop); err != nil {
		t.Fatalf("mobile InstallSubCA failed: %v", err)
	}

	// 协同规则打包读取与重写总开关修改
	bundleReq := httptest.NewRequest(http.MethodGet, "http://192.168.1.10:9001/qing/collab/rules-bundle", nil)
	bundleReq.RemoteAddr = "192.168.1.50:55558"
	bundleReq.Header.Set("X-Qing-Collab-Token", tok)
	bundleRec := httptest.NewRecorder()
	h.ServeHTTP(bundleRec, bundleReq)
	if bundleRec.Code != http.StatusOK {
		t.Fatalf("rules-bundle = %d, body=%s", bundleRec.Code, bundleRec.Body.String())
	}
	var rb map[string]any
	if err := json.Unmarshal(bundleRec.Body.Bytes(), &rb); err != nil || rb["ok"] != true {
		t.Fatalf("rules-bundle invalid: %v %s", err, bundleRec.Body.String())
	}
	for _, k := range []string{"rewrite", "breakpoints", "gateway", "throttle", "breakpointTimeoutSec", "autoHighlight", "sslProxying"} {
		if _, exists := rb[k]; !exists {
			t.Fatalf("rules-bundle 缺少 %s 字段", k)
		}
	}

	// 协同上传重写本地响应文件
	upBody, _ := json.Marshal(map[string]any{
		"filename": "../mock_resp.json",
		"data":     base64.StdEncoding.EncodeToString([]byte(`{"ok":1}`)),
	})
	upReq := httptest.NewRequest(http.MethodPost, "http://192.168.1.10:9001/qing/collab/rewrite/upload", bytes.NewReader(upBody))
	upReq.RemoteAddr = "192.168.1.50:55559"
	upReq.Header.Set("X-Qing-Collab-Token", tok)
	upRec := httptest.NewRecorder()
	h.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("rewrite/upload = %d, body=%s", upRec.Code, upRec.Body.String())
	}
	var upResp struct {
		OK   bool   `json:"ok"`
		Path string `json:"path"`
		Name string `json:"name"`
		Size int    `json:"size"`
	}
	if err := json.Unmarshal(upRec.Body.Bytes(), &upResp); err != nil || !upResp.OK || upResp.Path == "" {
		t.Fatalf("rewrite/upload invalid resp: %s", upRec.Body.String())
	}
	savedBytes, err := os.ReadFile(upResp.Path)
	if err != nil || string(savedBytes) != `{"ok":1}` {
		t.Fatalf("uploaded file mismatch: err=%v content=%q", err, string(savedBytes))
	}

	// 协同断点超时读写与范围校验
	badToReq := httptest.NewRequest(http.MethodPut, "http://192.168.1.10:9001/qing/collab/breakpoints/timeout", bytes.NewBufferString(`{"timeoutSec":2}`))
	badToReq.RemoteAddr = "192.168.1.50:55560"
	badToReq.Header.Set("X-Qing-Collab-Token", tok)
	badToRec := httptest.NewRecorder()
	h.ServeHTTP(badToRec, badToReq)
	if badToRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid timeoutSec = %d, want 400", badToRec.Code)
	}

	okToReq := httptest.NewRequest(http.MethodPut, "http://192.168.1.10:9001/qing/collab/breakpoints/timeout", bytes.NewBufferString(`{"timeoutSec":90}`))
	okToReq.RemoteAddr = "192.168.1.50:55561"
	okToReq.Header.Set("X-Qing-Collab-Token", tok)
	okToRec := httptest.NewRecorder()
	h.ServeHTTP(okToRec, okToReq)
	if okToRec.Code != http.StatusOK {
		t.Fatalf("set timeoutSec = %d, body=%s", okToRec.Code, okToRec.Body.String())
	}

	getToReq := httptest.NewRequest(http.MethodGet, "http://192.168.1.10:9001/qing/collab/breakpoints/timeout", nil)
	getToReq.RemoteAddr = "192.168.1.50:55562"
	getToReq.Header.Set("X-Qing-Collab-Token", tok)
	getToRec := httptest.NewRecorder()
	h.ServeHTTP(getToRec, getToReq)
	var toResp map[string]any
	if err := json.Unmarshal(getToRec.Body.Bytes(), &toResp); err != nil || toResp["timeoutSec"] != float64(90) {
		t.Fatalf("get timeoutSec got %s, want 90", getToRec.Body.String())
	}
}

func TestIsPrivateSourceCGNATAndSubnet(t *testing.T) {
	cases := []struct {
		addr string
		want bool
	}{
		{"127.0.0.1:1234", true},
		{"192.168.1.50:1234", true},
		{"192.168.1.100:1234", true},
		{"172.16.5.2:1234", true},
		{"100.64.0.1:1234", true},
		{"100.125.221.124:54321", true},
		{"100.127.255.254:80", true},
		{"100.63.255.254:80", false},
		{"100.128.0.1:80", false},
		{"203.0.113.5:55555", false},
	}
	for _, tc := range cases {
		if got := isPrivateSource(tc.addr); got != tc.want {
			t.Errorf("isPrivateSource(%q) = %v, want %v", tc.addr, got, tc.want)
		}
	}

	_, customNet, err := net.ParseCIDR("198.18.0.0/15")
	if err != nil {
		t.Fatal(err)
	}
	if !ipInSubnets(net.ParseIP("198.18.0.42"), []*net.IPNet{customNet}) {
		t.Fatal("ipInSubnets should allow IP inside local subnet")
	}
	if ipInSubnets(net.ParseIP("203.0.113.5"), []*net.IPNet{customNet}) {
		t.Fatal("ipInSubnets should reject IP outside local subnet")
	}

	// 验证 CGNAT 来源经完整中间件链（lanGuard）访问 /qing/ping 必须放行 200
	s := newCollabTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "http://100.125.221.124:9001/qing/ping", nil)
	req.RemoteAddr = "100.125.221.55:50001"
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("CGNAT /qing/ping = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
}

func TestCollabTokenPersistsAcrossRestartsAndConfigUpdate(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", dir)

	newSrv := func() *Server {
		cm, err := certmgr.NewManager(dir)
		if err != nil {
			t.Fatal(err)
		}
		srv := proxy.New("127.0.0.1:0", cm)
		t.Cleanup(func() { _ = srv.Shutdown() })
		s := New(srv, cm, Config{
			ProxyType: "http",
			ListenIP:  "127.0.0.1",
			Port:      9000,
			Capturing: false,
		})
		forceCapturingOff(t, s)
		return s
	}

	s1 := newSrv()
	tok1 := s1.collabPairToken()
	if tok1 == "" {
		t.Fatal("collabPairToken should generate non-empty token")
	}

	// 通过 /api/proxy/config 修改无关设置不得覆盖或清空持久化 collabToken
	cfgReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9001/api/proxy/config", bytes.NewBufferString(`{"theme":"light"}`))
	cfgReq.RemoteAddr = "127.0.0.1:50002"
	cfgReq.Header.Set("Content-Type", "application/json")
	cfgRec := httptest.NewRecorder()
	s1.Handler().ServeHTTP(cfgRec, cfgReq)
	if cfgRec.Code != http.StatusOK {
		t.Fatalf("POST /api/proxy/config = %d, body=%s", cfgRec.Code, cfgRec.Body.String())
	}

	// 模拟桌面端重启：新建 Server 应读回完全一致的 collabToken
	s2 := newSrv()
	tok2 := s2.collabPairToken()
	if tok2 != tok1 {
		t.Fatalf("restarted server collabToken = %q, want %q", tok2, tok1)
	}
}

func TestCollabStartCaptureRebindsStaleListenIP(t *testing.T) {
	s := newCollabTestServer(t)
	s.cfgMu.Lock()
	s.cfg.ListenIP = "198.51.100.99"
	s.cfg.Port = 0
	s.cfg.Capturing = false
	s.cfgMu.Unlock()

	if !shouldSwitchListenIPForCollab("198.51.100.99", "192.168.1.10:9001") {
		t.Fatal("stale non-local listenIP should trigger rebind to 0.0.0.0")
	}
	if !shouldSwitchListenIPForCollab("127.0.0.1", "192.168.1.10:9001") {
		t.Fatal("loopback listenIP should trigger rebind to 0.0.0.0")
	}
	if shouldSwitchListenIPForCollab("0.0.0.0", "192.168.1.10:9001") {
		t.Fatal("0.0.0.0 listenIP should not require rebind")
	}

	t.Run("rebind_wildcard", func(t *testing.T) {
		testutil.RequireWildcardBind(t)
		tok := s.collabPairToken()
		req := httptest.NewRequest(http.MethodPost, "http://100.125.221.124:9001/qing/collab/start-capture", bytes.NewBufferString(`{}`))
		req.RemoteAddr = "100.125.221.55:50003"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Qing-Collab-Token", tok)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("start-capture from CGNAT with stale listenIP = %d, body=%s", rec.Code, rec.Body.String())
		}
		if got := s.CurrentConfig().ListenIP; got != "0.0.0.0" {
			t.Fatalf("listenIP after collab start-capture = %q, want 0.0.0.0", got)
		}
	})
}

func TestCollabRewriteAssistEndpoints(t *testing.T) {
	s := newCollabTestServer(t)
	h := s.Handler()
	tok := s.collabPairToken()

	// 公网来源访问协同助手端点必须被拒绝
	pubReq := httptest.NewRequest(http.MethodPost, "http://192.168.1.10:9001/qing/collab/rewrite/dynamic/inspect", bytes.NewBufferString(`{"raw":"{\"id\":1}"}`))
	pubReq.RemoteAddr = "203.0.113.5:50010"
	pubReq.Header.Set("Content-Type", "application/json")
	pubRec := httptest.NewRecorder()
	h.ServeHTTP(pubRec, pubReq)
	if pubRec.Code != http.StatusForbidden {
		t.Fatalf("public dynamic/inspect = %d, want 403", pubRec.Code)
	}

	// 1. 协同变量助手 inspect
	dynReq := httptest.NewRequest(http.MethodPost, "http://192.168.1.10:9001/qing/collab/rewrite/dynamic/inspect",
		bytes.NewBufferString(`{"raw":"{\"waybill_no\":\"YT001\"}","scope":"json","target":"YT001","template":"{\"ok\":true,\"no\":\"{{req.json.waybill_no}}\"}"}`))
	dynReq.RemoteAddr = "192.168.1.50:50011"
	dynReq.Header.Set("Content-Type", "application/json")
	dynReq.Header.Set("X-Qing-Collab-Token", tok)
	dynRec := httptest.NewRecorder()
	h.ServeHTTP(dynRec, dynReq)
	if dynRec.Code != http.StatusOK {
		t.Fatalf("collab dynamic/inspect = %d, body=%s", dynRec.Code, dynRec.Body.String())
	}
	var dynResp map[string]any
	if err := json.Unmarshal(dynRec.Body.Bytes(), &dynResp); err != nil || dynResp["ok"] != true {
		t.Fatalf("collab dynamic/inspect invalid: %v %s", err, dynRec.Body.String())
	}
	if dynResp["templatePreview"] == "" {
		t.Fatalf("collab dynamic/inspect missing templatePreview: %s", dynRec.Body.String())
	}

	// 2. 协同变量助手 & 修改助手 recent
	for _, ep := range []string{"/qing/collab/rewrite/dynamic/recent?limit=5", "/qing/collab/rewrite/modify/recent?limit=5"} {
		recReq := httptest.NewRequest(http.MethodGet, "http://192.168.1.10:9001"+ep, nil)
		recReq.RemoteAddr = "192.168.1.50:50012"
		recReq.Header.Set("X-Qing-Collab-Token", tok)
		recRec := httptest.NewRecorder()
		h.ServeHTTP(recRec, recReq)
		if recRec.Code != http.StatusOK {
			t.Fatalf("collab %s = %d, body=%s", ep, recRec.Code, recRec.Body.String())
		}
	}

	// 3. 协同修改助手 inspect + preview
	modInReq := httptest.NewRequest(http.MethodPost, "http://192.168.1.10:9001/qing/collab/rewrite/modify/inspect",
		bytes.NewBufferString(`{"side":"response","raw":"{\"code\":0,\"vip\":false}"}`))
	modInReq.RemoteAddr = "192.168.1.50:50013"
	modInReq.Header.Set("Content-Type", "application/json")
	modInReq.Header.Set("X-Qing-Collab-Token", tok)
	modInRec := httptest.NewRecorder()
	h.ServeHTTP(modInRec, modInReq)
	if modInRec.Code != http.StatusOK {
		t.Fatalf("collab modify/inspect = %d, body=%s", modInRec.Code, modInRec.Body.String())
	}

	modPrevReq := httptest.NewRequest(http.MethodPost, "http://192.168.1.10:9001/qing/collab/rewrite/modify/preview",
		bytes.NewBufferString(`{"side":"response","raw":"{\"code\":0,\"vip\":false}","mods":[{"scope":"body","action":"jsonSet","key":"vip","value":"true","valueType":"boolean","enabled":true}]}`))
	modPrevReq.RemoteAddr = "192.168.1.50:50014"
	modPrevReq.Header.Set("Content-Type", "application/json")
	modPrevReq.Header.Set("X-Qing-Collab-Token", tok)
	modPrevRec := httptest.NewRecorder()
	h.ServeHTTP(modPrevRec, modPrevReq)
	if modPrevRec.Code != http.StatusOK {
		t.Fatalf("collab modify/preview = %d, body=%s", modPrevRec.Code, modPrevRec.Body.String())
	}
	var prevResp map[string]any
	if err := json.Unmarshal(modPrevRec.Body.Bytes(), &prevResp); err != nil || prevResp["bodyChanged"] != true {
		t.Fatalf("collab modify/preview invalid: %v %s", err, modPrevRec.Body.String())
	}
}
