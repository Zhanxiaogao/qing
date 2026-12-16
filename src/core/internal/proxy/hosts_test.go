package proxy

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"qing/core/internal/certmgr"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestValidateHostsConfig_SyntaxAndEmptyList(t *testing.T) {
	cases := []struct {
		name    string
		cfg     HostsConfig
		wantErr string
	}{
		{
			name: "valid_all_formats",
			cfg: HostsConfig{
				Enabled:     true,
				DeviceScope: "all",
				Profiles: []HostsProfile{
					{
						Name:        "测试方案",
						Enabled:     true,
						DeviceScope: "inherit",
						Rules: strings.Join([]string{
							"# 整行注释",
							"",
							"127.0.0.1 api.example.com web.example.com # 行尾注释",
							"10.0.0.8:8080 *.dev.example.com",
							"::1 ipv6.example.com",
							"[2001:db8::1]:8443 secure.example.com",
						}, "\r\n"),
					},
				},
			},
		},
		{
			name: "invalid_line_missing_domain",
			cfg: HostsConfig{
				Enabled: true,
				Profiles: []HostsProfile{
					{Name: "坏规则", Rules: "127.0.0.1 ok.com\n127.0.0.1"},
				},
			},
			wantErr: "第 2 行",
		},
		{
			name: "invalid_ip",
			cfg: HostsConfig{
				Enabled: true,
				Profiles: []HostsProfile{
					{Rules: "not-an-ip example.com"},
				},
			},
			wantErr: "第 1 行",
		},
		{
			name: "invalid_port_out_of_range",
			cfg: HostsConfig{
				Enabled: true,
				Profiles: []HostsProfile{
					{Rules: "127.0.0.1:70000 example.com"},
				},
			},
			wantErr: "第 1 行",
		},
		{
			name: "invalid_ipv6_port",
			cfg: HostsConfig{
				Enabled: true,
				Profiles: []HostsProfile{
					{Rules: "[::1]:0 example.com"},
				},
			},
			wantErr: "第 1 行",
		},
		{
			name: "invalid_domain_with_scheme",
			cfg: HostsConfig{
				Enabled: true,
				Profiles: []HostsProfile{
					{Rules: "127.0.0.1 https://example.com"},
				},
			},
			wantErr: "第 1 行",
		},
		{
			name: "global_whitelist_empty_devices",
			cfg: HostsConfig{
				Enabled:     true,
				DeviceScope: "whitelist",
				DeviceIDs:   []string{"  ", ""},
			},
			wantErr: "至少选择 1 台设备",
		},
		{
			name: "global_blacklist_empty_devices",
			cfg: HostsConfig{
				Enabled:     true,
				DeviceScope: "blacklist",
			},
			wantErr: "至少选择 1 台设备",
		},
		{
			name: "profile_whitelist_empty_devices",
			cfg: HostsConfig{
				Enabled:     true,
				DeviceScope: "all",
				Profiles: []HostsProfile{
					{Name: "白名单方案", DeviceScope: "whitelist", Rules: "127.0.0.1 a.com"},
				},
			},
			wantErr: "至少选择 1 台设备",
		},
		{
			name: "profile_blacklist_empty_devices",
			cfg: HostsConfig{
				Enabled:     true,
				DeviceScope: "all",
				Profiles: []HostsProfile{
					{Name: "黑名单方案", DeviceScope: "blacklist", DeviceIDs: []string{""}, Rules: "127.0.0.1 a.com"},
				},
			},
			wantErr: "至少选择 1 台设备",
		},
		{
			name: "invalid_global_scope",
			cfg: HostsConfig{
				DeviceScope: "unknown",
			},
			wantErr: "全局设备范围无效",
		},
		{
			name: "invalid_profile_scope",
			cfg: HostsConfig{
				Profiles: []HostsProfile{{Name: "P1", DeviceScope: "selected"}},
			},
			wantErr: "设备范围无效",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateHostsConfig(tc.cfg)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateHostsConfig unexpected err: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("ValidateHostsConfig expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("ValidateHostsConfig err = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestHostsConfig_NormalizePersistAndAutoLoad(t *testing.T) {
	dir := t.TempDir()
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	s := New("", cm)
	cfg := HostsConfig{
		Enabled:     true,
		DeviceScope: "",
		Profiles: []HostsProfile{
			{
				Name:        "默认继承",
				Enabled:     true,
				DeviceScope: "",
				Rules:       "10.1.1.1 a.example.com",
			},
			{
				Name:        "独立白名单",
				Enabled:     true,
				DeviceScope: "whitelist",
				DeviceIDs:   []string{" ip:10.0.0.1 ", "ip:10.0.0.1", "mac:aa:bb:cc:dd:ee:ff"},
				Rules:       "10.2.2.2:9000 *.b.example.com",
			},
		},
	}
	if err := s.SetHostsConfig(cfg); err != nil {
		t.Fatalf("SetHostsConfig: %v", err)
	}

	got := s.HostsConfig()
	if got.DeviceScope != HostsDeviceAll {
		t.Fatalf("normalized global DeviceScope = %q, want %q", got.DeviceScope, HostsDeviceAll)
	}
	if len(got.Profiles) != 2 {
		t.Fatalf("profiles len = %d, want 2", len(got.Profiles))
	}
	if got.Profiles[0].ID == "" || got.Profiles[1].ID == "" || got.Profiles[0].ID == got.Profiles[1].ID {
		t.Fatalf("auto-generated IDs invalid: %q, %q", got.Profiles[0].ID, got.Profiles[1].ID)
	}
	if got.Profiles[0].DeviceScope != HostsDeviceInherit {
		t.Fatalf("normalized profile[0].DeviceScope = %q, want %q", got.Profiles[0].DeviceScope, HostsDeviceInherit)
	}

	ids := s.HostsDeviceIDs()
	if len(ids) != 2 || ids[0] != "ip:10.0.0.1" || ids[1] != "mac:aa:bb:cc:dd:ee:ff" {
		t.Fatalf("HostsDeviceIDs() = %v, want [ip:10.0.0.1 mac:aa:bb:cc:dd:ee:ff]", ids)
	}

	// 新建 Server 传入同一 certMgr，应自动从 certs/hosts.json 恢复配置。
	if _, err := os.Stat(filepath.Join(dir, "hosts.json")); err != nil {
		t.Fatalf("hosts.json not persisted: %v", err)
	}
	s2 := New("", cm)
	reloaded := s2.HostsConfig()
	if !reloaded.Enabled || len(reloaded.Profiles) != 2 {
		t.Fatalf("auto-loaded config mismatch: %+v", reloaded)
	}
	if target, ok := s2.HostsTargetFor("10.0.0.1:54321", "sub.b.example.com", "443"); !ok || target != "10.2.2.2:9000" {
		t.Fatalf("reloaded HostsTargetFor = (%q, %v), want (10.2.2.2:9000, true)", target, ok)
	}
}

func TestHostsTargetFor_TwoTierPriorityAndScopes(t *testing.T) {
	s := New("", nil)
	s.SetHostsFilePathForTest(filepath.Join(t.TempDir(), "hosts.json"))

	// 故意把 inherit/all 方案排在独立设备方案之前，验证第一梯队（whitelist/blacklist）优先于第二梯队（inherit/all）。
	err := s.SetHostsConfig(HostsConfig{
		Enabled:     true,
		DeviceScope: "whitelist",
		DeviceIDs:   []string{"ip:10.0.0.10", "ip:10.0.0.20"},
		Profiles: []HostsProfile{
			{
				ID:          "p-inherit",
				Name:        "跟随全局",
				Enabled:     true,
				DeviceScope: "inherit",
				Rules:       "10.10.10.10 api.example.com\n10.10.10.11 only-global.example.com",
			},
			{
				ID:          "p-all",
				Name:        "全部设备",
				Enabled:     true,
				DeviceScope: "all",
				Rules:       "10.20.20.20 api.example.com\n10.20.20.21 fallback.example.com",
			},
			{
				ID:          "p-disabled",
				Name:        "禁用方案",
				Enabled:     false,
				DeviceScope: "whitelist",
				DeviceIDs:   []string{"ip:10.0.0.10"},
				Rules:       "10.99.99.99 api.example.com",
			},
			{
				ID:          "p-wl",
				Name:        "独立白名单",
				Enabled:     true,
				DeviceScope: "whitelist",
				DeviceIDs:   []string{"ip:10.0.0.10"},
				Rules:       "10.1.1.1:8080 API.Example.Com\n10.1.1.2 api.example.com",
			},
			{
				ID:          "p-bl",
				Name:        "独立黑名单",
				Enabled:     true,
				DeviceScope: "blacklist",
				DeviceIDs:   []string{"ip:10.0.0.20"},
				Rules:       "[::1]:8443 *.wildcard.example.com",
			},
		},
	})
	if err != nil {
		t.Fatalf("SetHostsConfig: %v", err)
	}

	cases := []struct {
		name     string
		clientIP string
		host     string
		port     string
		want     string
		wantOK   bool
	}{
		{
			name:     "tier1_whitelist_beats_tier2_inherit_and_first_line_wins",
			clientIP: "10.0.0.10",
			host:     "api.example.com",
			port:     "443",
			want:     "10.1.1.1:8080",
			wantOK:   true,
		},
		{
			name:     "tier2_inherit_hits_global_whitelist_device",
			clientIP: "10.0.0.20",
			host:     "api.example.com",
			port:     "443",
			want:     "10.10.10.10:443",
			wantOK:   true,
		},
		{
			name:     "tier2_all_hits_non_global_device",
			clientIP: "10.0.0.30",
			host:     "api.example.com",
			port:     "80",
			want:     "10.20.20.20:80",
			wantOK:   true,
		},
		{
			name:     "tier2_inherit_blocks_non_global_device",
			clientIP: "10.0.0.30",
			host:     "only-global.example.com",
			port:     "80",
			wantOK:   false,
		},
		{
			name:     "tier1_blacklist_excludes_listed_device",
			clientIP: "10.0.0.20",
			host:     "a.wildcard.example.com",
			port:     "443",
			wantOK:   false,
		},
		{
			name:     "tier1_blacklist_matches_other_device_with_ipv6_port",
			clientIP: "10.0.0.30:12345",
			host:     "sub.wildcard.example.com",
			port:     "443",
			want:     "[::1]:8443",
			wantOK:   true,
		},
		{
			name:     "loopback_ipv4_participates_equally",
			clientIP: "127.0.0.1:45678",
			host:     "fallback.example.com",
			port:     "443",
			want:     "10.20.20.21:443",
			wantOK:   true,
		},
		{
			name:     "loopback_ipv6_participates_equally",
			clientIP: "[::1]:45678",
			host:     "a.wildcard.example.com",
			port:     "443",
			want:     "[::1]:8443",
			wantOK:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := s.HostsTargetFor(tc.clientIP, tc.host, tc.port)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("HostsTargetFor(%q, %q, %q) = (%q, %v), want (%q, %v)",
					tc.clientIP, tc.host, tc.port, got, ok, tc.want, tc.wantOK)
			}
		})
	}

	// 总开关关闭时直接未命中。
	cfg := s.HostsConfig()
	cfg.Enabled = false
	if err := s.SetHostsConfig(cfg); err != nil {
		t.Fatalf("disable hosts: %v", err)
	}
	if got, ok := s.HostsTargetFor("10.0.0.10", "api.example.com", "443"); ok {
		t.Fatalf("disabled hosts should not match, got %q", got)
	}
}

func TestHostsLoopbackWhitelistAndBlacklist(t *testing.T) {
	s := New("", nil)
	s.SetHostsFilePathForTest(filepath.Join(t.TempDir(), "hosts.json"))

	if err := s.SetHostsConfig(HostsConfig{
		Enabled:     true,
		DeviceScope: "whitelist",
		DeviceIDs:   []string{"ip:127.0.0.1", "ip:::1"},
		Profiles: []HostsProfile{
			{Enabled: true, DeviceScope: "inherit", Rules: "10.9.9.9 local.example.com"},
		},
	}); err != nil {
		t.Fatalf("SetHostsConfig: %v", err)
	}
	if got, ok := s.HostsTargetFor("127.0.0.1", "local.example.com", "80"); !ok || got != "10.9.9.9:80" {
		t.Fatalf("127.0.0.1 whitelist = (%q, %v), want (10.9.9.9:80, true)", got, ok)
	}
	if got, ok := s.HostsTargetFor("::1", "local.example.com", "80"); !ok || got != "10.9.9.9:80" {
		t.Fatalf("::1 whitelist = (%q, %v), want (10.9.9.9:80, true)", got, ok)
	}

	// 黑名单排除 127.0.0.1 时应准确排除。
	if err := s.SetHostsConfig(HostsConfig{
		Enabled:     true,
		DeviceScope: "blacklist",
		DeviceIDs:   []string{"ip:127.0.0.1"},
		Profiles: []HostsProfile{
			{Enabled: true, DeviceScope: "inherit", Rules: "10.9.9.9 local.example.com"},
		},
	}); err != nil {
		t.Fatalf("SetHostsConfig blacklist: %v", err)
	}
	if _, ok := s.HostsTargetFor("127.0.0.1", "local.example.com", "80"); ok {
		t.Fatal("127.0.0.1 in blacklist should not match")
	}
	if got, ok := s.HostsTargetFor("::1", "local.example.com", "80"); !ok || got != "10.9.9.9:80" {
		t.Fatalf("::1 not in blacklist = (%q, %v), want (10.9.9.9:80, true)", got, ok)
	}
}

func TestMigrateHostsDeviceID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hosts.json")
	s := New("", nil)
	s.SetHostsFilePathForTest(path)

	if err := s.SetHostsConfig(HostsConfig{
		Enabled:     true,
		DeviceScope: "whitelist",
		DeviceIDs:   []string{"ip:192.168.1.50", "mac:11:22:33:44:55:66"},
		Profiles: []HostsProfile{
			{
				ID:          "p1",
				Enabled:     true,
				DeviceScope: "blacklist",
				DeviceIDs:   []string{"ip:192.168.1.50"},
				Rules:       "10.0.0.1 a.example.com",
			},
		},
	}); err != nil {
		t.Fatalf("SetHostsConfig: %v", err)
	}

	// 无关 ID 不应重写 hosts.json。
	st1, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat hosts.json: %v", err)
	}
	time.Sleep(15 * time.Millisecond)
	s.migrateHostsDeviceID("ip:192.168.1.99", "mac:aa:aa:aa:aa:aa:aa")
	st2, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat hosts.json after noop: %v", err)
	}
	if !st1.ModTime().Equal(st2.ModTime()) {
		t.Fatal("无关设备迁移不应重写 hosts.json")
	}

	// 命中旧 ID 时应迁移并去重。
	s.migrateHostsDeviceID("ip:192.168.1.50", "mac:11:22:33:44:55:66")
	got := s.HostsConfig()
	if len(got.DeviceIDs) != 1 || got.DeviceIDs[0] != "mac:11:22:33:44:55:66" {
		t.Fatalf("global DeviceIDs after migrate = %v, want [mac:11:22:33:44:55:66]", got.DeviceIDs)
	}
	if len(got.Profiles[0].DeviceIDs) != 1 || got.Profiles[0].DeviceIDs[0] != "mac:11:22:33:44:55:66" {
		t.Fatalf("profile DeviceIDs after migrate = %v, want [mac:11:22:33:44:55:66]", got.Profiles[0].DeviceIDs)
	}
}

func TestHosts_PoolIsolationAndBypassUpstream(t *testing.T) {
	backendA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("backend-A:" + r.Host))
	}))
	defer backendA.Close()

	backendB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("backend-B:" + r.Host))
	}))
	defer backendB.Close()

	var upstreamHits atomic.Int32
	upstreamProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		w.WriteHeader(http.StatusTeapot)
	}))
	defer upstreamProxy.Close()

	s := New("", nil)
	s.SetHostsFilePathForTest(filepath.Join(t.TempDir(), "hosts.json"))
	if err := s.SetUpstreamProxy(upstreamProxy.URL); err != nil {
		t.Fatalf("SetUpstreamProxy: %v", err)
	}
	s.SetUpstreamProxyEnabled(true)

	addrA := strings.TrimPrefix(backendA.URL, "http://")
	addrB := strings.TrimPrefix(backendB.URL, "http://")
	if err := s.SetHostsConfig(HostsConfig{
		Enabled:     true,
		DeviceScope: "all",
		Profiles: []HostsProfile{
			{
				ID:          "devA",
				Enabled:     true,
				DeviceScope: "whitelist",
				DeviceIDs:   []string{"ip:10.0.0.1"},
				Rules:       fmt.Sprintf("%s app.hosts.test", addrA),
			},
			{
				ID:          "devB",
				Enabled:     true,
				DeviceScope: "whitelist",
				DeviceIDs:   []string{"ip:10.0.0.2"},
				Rules:       fmt.Sprintf("%s app.hosts.test", addrB),
			},
		},
	}); err != nil {
		t.Fatalf("SetHostsConfig: %v", err)
	}

	fA := &Flow{ClientIP: "10.0.0.1", Host: "app.hosts.test"}
	fB := &Flow{ClientIP: "10.0.0.2", Host: "app.hosts.test"}
	fC := &Flow{ClientIP: "10.0.0.3", Host: "app.hosts.test"}

	// 命中设备 Hosts 的设备走隔离连接池，未命中的走共享连接池。
	trA := s.throttleTransportFor(s.transport, fA, "app.hosts.test")
	trB := s.throttleTransportFor(s.transport, fB, "app.hosts.test")
	trC := s.throttleTransportFor(s.transport, fC, "app.hosts.test")
	if trA == s.transport || !trA.DisableKeepAlives {
		t.Fatal("device A should use isolated transport with DisableKeepAlives=true")
	}
	if trB == s.transport || !trB.DisableKeepAlives {
		t.Fatal("device B should use isolated transport with DisableKeepAlives=true")
	}
	if trC != s.transport {
		t.Fatal("unmatched device C should keep shared transport")
	}

	// 同域名分别从设备 A 与设备 B 发出，均应直连各自 Hosts 目标且绕过二级代理，不串用连接池。
	sendReq := func(f *Flow) string {
		t.Helper()
		dial, ok := s.HostsTargetFor(f.ClientIP, "app.hosts.test", "80")
		if !ok {
			t.Fatalf("expected hosts match for %s", f.ClientIP)
		}
		req, err := http.NewRequest(http.MethodGet, "http://app.hosts.test/ping", nil)
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		req = req.WithContext(withDialFlow(withHostsTarget(req.Context(), dial), f))
		resp, err := s.roundTrip(s.throttleTransportFor(s.transport, f, "app.hosts.test"), req, f)
		if err != nil {
			t.Fatalf("roundTrip(%s): %v", f.ClientIP, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}

	if got := sendReq(fA); got != "backend-A:app.hosts.test" {
		t.Fatalf("device A got %q, want backend-A:app.hosts.test", got)
	}
	if got := sendReq(fB); got != "backend-B:app.hosts.test" {
		t.Fatalf("device B got %q, want backend-B:app.hosts.test", got)
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("hosts hit should bypass upstream proxy, got %d upstream hits", upstreamHits.Load())
	}

	// 验证非 MITM / SOCKS 隧道拨号（DialSOCKSTarget）按 clientAddr 命中设备 Hosts 并绕过二级代理。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	defer ln.Close()
	go func() {
		conn, aerr := ln.Accept()
		if aerr == nil {
			_, _ = conn.Write([]byte("PONG-HOSTS"))
			_ = conn.Close()
		}
	}()

	if err := s.SetHostsConfig(HostsConfig{
		Enabled:     true,
		DeviceScope: "all",
		Profiles: []HostsProfile{
			{
				ID:          "socks-p",
				Enabled:     true,
				DeviceScope: "whitelist",
				DeviceIDs:   []string{"ip:10.0.0.55"},
				Rules:       fmt.Sprintf("%s tcp.hosts.test", ln.Addr().String()),
			},
		},
	}); err != nil {
		t.Fatalf("SetHostsConfig socks: %v", err)
	}

	conn, err := s.DialSOCKSTarget("tcp.hosts.test", 9999, "10.0.0.55:43210")
	if err != nil {
		t.Fatalf("DialSOCKSTarget: %v", err)
	}
	defer conn.Close()
	buf, _ := io.ReadAll(conn)
	if string(buf) != "PONG-HOSTS" {
		t.Fatalf("DialSOCKSTarget read %q, want PONG-HOSTS", string(buf))
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("DialSOCKSTarget hosts hit should bypass upstream proxy, got %d hits", upstreamHits.Load())
	}
}
