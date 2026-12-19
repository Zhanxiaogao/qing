package uisrv

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
)

func newMenuSnapshotTestServer(t *testing.T) (*Server, *proxy.Server) {
	t.Helper()
	tmp := t.TempDir()
	cm, err := certmgr.NewManager(tmp)
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	ps := proxy.New("127.0.0.1:0", cm)
	s := &Server{
		srv: ps,
		cfg: Config{
			ProxyType:        "http",
			SysProxyRule:     1,
			SysProxyLoopback: true,
		},
	}
	return s, ps
}

func TestMenu_KernelSnapshotDefaultsAndBareServer(t *testing.T) {
	bare := &Server{}
	snap := bare.MenuKernelSnapshot()
	if snap.ProxyType != "http" {
		t.Fatalf("default ProxyType=%q, want http", snap.ProxyType)
	}
	if snap.SysProxyRule != 1 {
		t.Fatalf("default SysProxyRule=%d, want 1", snap.SysProxyRule)
	}
	if snap.Upstream.Status != proxy.UpstreamStateDisabled || snap.Upstream.Enabled {
		t.Fatalf("default Upstream=%+v, want disabled", snap.Upstream)
	}

	wantFolder := map[string]bool{
		"mirror":       true,
		"script":       true,
		"rewrite":      true,
		"breakpoint":   true,
		"gateway":      false,
		"reverseproxy": false,
		"throttle":     false,
		"hosts":        false,
	}
	if len(snap.Engines) != len(wantFolder) {
		t.Fatalf("len(Engines)=%d, want %d", len(snap.Engines), len(wantFolder))
	}
	for kind, wantHas := range wantFolder {
		eng, ok := snap.Engines[kind]
		if !ok {
			t.Fatalf("missing engine %q", kind)
		}
		if eng.Kind != kind || eng.HasFolders != wantHas {
			t.Errorf("engine %q: Kind=%q HasFolders=%v, want HasFolders=%v", kind, eng.Kind, eng.HasFolders, wantHas)
		}
		if eng.Folders == nil || eng.Items == nil {
			t.Errorf("engine %q slices must be non-nil", kind)
		}
	}
}

func TestMenu_RuleDisplayNameFallbackOrder(t *testing.T) {
	cases := []struct {
		name string
		idx  int
		in   []string
		want string
	}{
		{"name wins", 0, []string{"N", "H", "UP", "P", "U"}, "N"},
		{"host second", 1, []string{"", "H", "UP", "P", "U"}, "H"},
		{"urlPattern third", 2, []string{" ", "", "UP", "P", "U"}, "UP"},
		{"pattern fourth", 3, []string{"", "", "", "P", "U"}, "P"},
		{"url fifth", 4, []string{"", "", "", "", "U"}, "U"},
		{"fallback index+1", 2, []string{"", "", " ", "", ""}, "规则3"},
	}
	for _, tc := range cases {
		if got := menuRuleDisplayName(tc.idx, tc.in...); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestMenu_KernelSnapshotAllEightEngines(t *testing.T) {
	s, ps := newMenuSnapshotTestServer(t)
	s.cfg.Capturing = true
	s.cfg.Incognito = true
	s.cfg.AutoDebug = true
	s.cfg.ProxyType = "socks5"
	s.cfg.SysProxyRule = 3
	s.cfg.SysProxyLoopback = false
	s.cfg.SystemProxy = true

	// mirror & script
	ps.SetExtConfig(&proxy.ExtConfig{
		MirrorEnabled: true,
		ScriptEnabled: false,
		MirrorFolders: []string{"m-dir"},
		ScriptFolders: []string{"s-dir"},
	})
	ps.SetExtRules([]*proxy.ExtRule{
		{ID: "m1", Kind: proxy.ExtKindMirror, Name: "Mirror A", Folder: "m-dir", Enabled: true},
		{ID: "", Kind: proxy.ExtKindMirror, URL: "https://example.com/api", Enabled: false},
		{ID: "sc1", Kind: proxy.ExtKindScript, Name: "", URL: "", Enabled: true},
	})

	// rewrite
	ps.SetRewriteConfig(&proxy.RewriteConfig{Enabled: true, Folders: []string{"rw-dir"}})
	ps.SetRules([]*proxy.Rule{
		{ID: "r1", Name: "RW Named", URLPattern: "https://ignored", Folder: "rw-dir", Enabled: true},
		{ID: "", URLPattern: "https://api.test/*", Enabled: false},
	})

	// breakpoint
	ps.SetBreakpoints(&proxy.BreakpointStore{
		Enabled: true,
		Folders: []string{"bp-dir"},
		Items: []*proxy.Breakpoint{
			{ID: "b1", Name: "BP One", Folder: "bp-dir", Enabled: true},
			{ID: "b2", URLPattern: "https://bp.test", Enabled: false},
		},
	})

	// gateway (HasFolders must stay false even when Folders is populated)
	ps.SetGatewayConfig(&proxy.GatewayConfig{
		Enabled: true,
		Folders: []string{"gw-ignored-dir"},
		Entries: []proxy.GatewayEntry{
			{ID: "g1", Name: "Block Ads", Folder: "gw-ignored-dir", Enabled: true},
			{ID: "", Name: "", Enabled: false},
		},
	})

	// reverseproxy
	if err := ps.SetReverseProxyConfig(&proxy.ReverseProxyConfig{
		Enabled: false,
		Rules: []proxy.ReverseProxyRule{
			{ID: "rp1", Name: "Local 9001", Remote: "https://example.com", Protocol: proxy.RPProtoHTTP, Enabled: true},
		},
	}); err != nil {
		t.Fatalf("SetReverseProxyConfig: %v", err)
	}

	// throttle: ID must be idx:<i>, Enabled must be i == Index
	ps.SetThrottleConfig(&proxy.ThrottleConfig{
		Enabled: true,
		Index:   1,
		Profiles: []proxy.ThrottleProfile{
			{ID: "t0", Name: "Slow", Host: "*.a.com"},
			{ID: "t1", Host: "*.b.com"},
			{ID: "t2"},
		},
	})

	// hosts
	if err := ps.SetHostsConfig(proxy.HostsConfig{
		Enabled: true,
		Profiles: []proxy.HostsProfile{
			{ID: "h1", Name: "Staging", Enabled: true},
			{ID: "", Name: "", Enabled: false},
		},
	}); err != nil {
		t.Fatalf("SetHostsConfig: %v", err)
	}

	snap := s.MenuKernelSnapshot()
	if !snap.Capturing || !snap.Incognito || !snap.AutoDebug || !snap.SystemProxyCfg {
		t.Fatalf("unexpected bool flags: %+v", snap)
	}
	if snap.ProxyType != "socks5" || snap.SysProxyRule != 3 || snap.SysProxyLoopback {
		t.Fatalf("unexpected proxy config: type=%q rule=%d loopback=%v", snap.ProxyType, snap.SysProxyRule, snap.SysProxyLoopback)
	}

	// mirror
	mir := snap.Engines["mirror"]
	if !mir.Enabled || !mir.HasFolders || len(mir.Folders) != 1 || mir.Folders[0] != "m-dir" {
		t.Fatalf("mirror header mismatch: %+v", mir)
	}
	if len(mir.Items) != 2 || mir.Items[0].ID != "rule:m1" || mir.Items[0].Name != "Mirror A" || !mir.Items[0].Enabled || mir.Items[0].Folder != "m-dir" {
		t.Fatalf("mirror item[0] mismatch: %+v", mir.Items)
	}
	if mir.Items[1].ID != "idx:1" || mir.Items[1].Name != "https://example.com/api" || mir.Items[1].Enabled {
		t.Fatalf("mirror item[1] mismatch: %+v", mir.Items[1])
	}

	// script
	scr := snap.Engines["script"]
	if scr.Enabled || !scr.HasFolders || len(scr.Items) != 1 || scr.Items[0].ID != "rule:sc1" || scr.Items[0].Name != "规则1" {
		t.Fatalf("script mismatch: %+v", scr)
	}

	// rewrite
	rw := snap.Engines["rewrite"]
	if !rw.Enabled || !rw.HasFolders || len(rw.Folders) != 1 || len(rw.Items) != 2 {
		t.Fatalf("rewrite header mismatch: %+v", rw)
	}
	if rw.Items[0].ID != "rule:r1" || rw.Items[0].Name != "RW Named" || rw.Items[1].ID != "idx:1" || rw.Items[1].Name != "https://api.test/*" {
		t.Fatalf("rewrite items mismatch: %+v", rw.Items)
	}

	// breakpoint
	bp := snap.Engines["breakpoint"]
	if !bp.Enabled || !bp.HasFolders || len(bp.Items) != 2 || bp.Items[1].Name != "https://bp.test" {
		t.Fatalf("breakpoint mismatch: %+v", bp)
	}

	// gateway
	gw := snap.Engines["gateway"]
	if !gw.Enabled || gw.HasFolders || len(gw.Items) != 2 || gw.Items[0].ID != "rule:g1" || gw.Items[1].ID != "idx:1" || gw.Items[1].Name != "规则2" {
		t.Fatalf("gateway mismatch: %+v", gw)
	}

	// reverseproxy
	rp := snap.Engines["reverseproxy"]
	if rp.Enabled || rp.HasFolders || len(rp.Items) != 1 || rp.Items[0].ID != "rule:rp1" || rp.Items[0].Name != "Local 9001" {
		t.Fatalf("reverseproxy mismatch: %+v", rp)
	}

	// throttle
	th := snap.Engines["throttle"]
	if !th.Enabled || th.HasFolders || len(th.Items) != 3 {
		t.Fatalf("throttle header mismatch: %+v", th)
	}
	if th.Items[0].ID != "idx:0" || th.Items[0].Enabled || th.Items[0].Name != "Slow" {
		t.Fatalf("throttle item[0] mismatch: %+v", th.Items[0])
	}
	if th.Items[1].ID != "idx:1" || !th.Items[1].Enabled || th.Items[1].Name != "*.b.com" {
		t.Fatalf("throttle item[1] mismatch: %+v", th.Items[1])
	}
	if th.Items[2].ID != "idx:2" || th.Items[2].Enabled || th.Items[2].Name != "规则3" {
		t.Fatalf("throttle item[2] mismatch: %+v", th.Items[2])
	}

	// hosts (SetHostsConfig auto-generates ID when empty)
	hostsAfter := ps.HostsConfig()
	hs := snap.Engines["hosts"]
	if !hs.Enabled || hs.HasFolders || len(hs.Items) != 2 || hs.Items[0].ID != "rule:h1" || hs.Items[1].ID != "rule:"+hostsAfter.Profiles[1].ID || hs.Items[1].Name != "规则2" {
		t.Fatalf("hosts mismatch: %+v (profiles=%+v)", hs, hostsAfter.Profiles)
	}
}

func TestMenu_UpstreamSnapshotPresetsAndLegacyFallback(t *testing.T) {
	s, _ := newMenuSnapshotTestServer(t)

	// 1) legacy fallback when presets empty and UpstreamProxy non-empty
	on := true
	s.cfg.UpstreamProxyEnabled = &on
	s.cfg.UpstreamProxy = "http://127.0.0.1:7890"
	s.cfg.UpstreamProxyPresets = nil
	s.cfg.UpstreamProxyActiveID = ""
	if err := s.applyUpstreamConfig(s.cfg); err != nil {
		t.Fatalf("applyUpstreamConfig legacy: %v", err)
	}
	up := s.MenuKernelSnapshot().Upstream
	if !up.Enabled || up.Status != proxy.UpstreamStateOK {
		t.Fatalf("legacy enabled/status mismatch: %+v", up)
	}
	if len(up.Presets) != 1 || up.Presets[0].ID != "legacy" || up.Presets[0].URL != "http://127.0.0.1:7890" || !up.Presets[0].Active {
		t.Fatalf("legacy preset mismatch: %+v", up.Presets)
	}

	// 2) explicit presets matching activeId
	s.cfg.UpstreamProxyPresets = []UpstreamProxyPreset{
		{ID: "p1", Name: "Office", URL: "http://127.0.0.1:7890"},
		{ID: "p2", Name: "", URL: "http://127.0.0.1:8888"},
	}
	s.cfg.UpstreamProxyActiveID = "p2"
	up = s.MenuKernelSnapshot().Upstream
	if len(up.Presets) != 2 {
		t.Fatalf("presets len=%d, want 2", len(up.Presets))
	}
	if up.Presets[0].Active || !up.Presets[1].Active || up.Presets[1].Name != "http://127.0.0.1:8888" {
		t.Fatalf("activeId preset match mismatch: %+v", up.Presets)
	}

	// 3) without activeId, match by URL when enabled
	s.cfg.UpstreamProxyActiveID = ""
	up = s.MenuKernelSnapshot().Upstream
	if !up.Presets[0].Active || up.Presets[1].Active {
		t.Fatalf("url preset match mismatch: %+v", up.Presets)
	}

	// 4) disabled clears active flags
	off := false
	s.cfg.UpstreamProxyEnabled = &off
	if err := s.applyUpstreamConfig(s.cfg); err != nil {
		t.Fatalf("applyUpstreamConfig off: %v", err)
	}
	up = s.MenuKernelSnapshot().Upstream
	if up.Enabled || up.Status != proxy.UpstreamStateDisabled || up.Presets[0].Active || up.Presets[1].Active {
		t.Fatalf("disabled upstream mismatch: %+v", up)
	}
}

func TestMenu_DocsFolderStatus(t *testing.T) {
	prev := currentRevealHook()
	t.Cleanup(func() { SetRevealHook(prev) })

	tmp := t.TempDir()
	exe := filepath.Join(tmp, "qing")

	s := &Server{}
	SetRevealHook(nil)
	if ok, reason := s.docsFolderStatusAt(exe); ok || reason == "" {
		t.Fatalf("no hook should be unavailable with reason, got ok=%v reason=%q", ok, reason)
	}

	SetRevealHook(func(string) error { return nil })
	if ok, reason := s.docsFolderStatusAt(exe); ok || reason == "" {
		t.Fatalf("missing docs should be unavailable with reason, got ok=%v reason=%q", ok, reason)
	}

	docsDir := filepath.Join(tmp, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docsDir, "guide.md"), []byte("# qing"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, reason := s.docsFolderStatusAt(exe); !ok || reason != "" {
		t.Fatalf("valid docs should be available, got ok=%v reason=%q", ok, reason)
	}
}

func TestMenu_SubscribeConfigDomain(t *testing.T) {
	s := &Server{}
	ch, unsub := s.SubscribeConfigDomain()

	s.broadcastConfigChanged("proxy")
	s.broadcastConfigChanged("  rewrite  ")

	select {
	case d := <-ch:
		if d != "proxy" {
			t.Fatalf("first domain=%q, want proxy", d)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for proxy domain")
	}
	select {
	case d := <-ch:
		if d != "rewrite" {
			t.Fatalf("second domain=%q, want rewrite", d)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for rewrite domain")
	}

	// Slow consumer must not block broadcasts.
	for i := 0; i < 64; i++ {
		s.broadcastConfigChanged("hosts")
	}

	// Unsubscribe closes channel and is idempotent.
	unsub()
	unsub()
	for range ch {
		// drain buffered items until closed
	}
	s.broadcastConfigChanged("after-unsub")
}
