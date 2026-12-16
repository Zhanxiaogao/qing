package proxy

// 反向代理的白盒测试。
//
// 覆盖点（对应 reverseproxy.go 的每个语义承诺）：
// 1. 配置默认必须是「关」（老机器上没有 reverse_proxy.json）。
// 2. 规则校验：协议非法 / 缺远程地址 / 端口越界都拒绝整次保存。
// 3. 落盘是原子的（tmp + rename），且运行时字段（RuntimePort/RuntimeErr）不落盘。
// 4. 启停：开 → 真监听；关 → 端口释放干净；改端口不撞自己。
// 5. 转发：本地 listener 收到请求后真的转发到远程，路径/查询串保留。
// 6. 会话记录：抓到的会话 ProxyProto = "reverse"，可从 /api/flows 看到。
// 7. PreserveHost 语义：默认用远程 Host，勾选后保留客户端原始 Host。

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// rpTestServer 造一个最小 Server（只要 reverse proxy 需要的字段）。
func rpTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	s := New("127.0.0.1:0", nil)
	s.SetReverseProxyFilePathForTest(filepath.Join(dir, "reverse_proxy.json"))
	return s, dir
}

// TestReverseProxyDefaultOff：没有配置文件时必须默认关。
func TestReverseProxyDefaultOff(t *testing.T) {
	s, _ := rpTestServer(t)
	c := s.LoadReverseProxyConfig()
	if c.Enabled {
		t.Fatalf("默认必须是关，实际 Enabled=%v", c.Enabled)
	}
	if len(c.Rules) != 0 {
		t.Fatalf("默认规则必须为空，实际 %d 条", len(c.Rules))
	}
	if s.ReverseProxyEnabled() {
		t.Fatal("ReverseProxyEnabled 默认必须是 false")
	}
}

// TestReverseProxyValidation：三条非法输入都必须被拒绝。
func TestReverseProxyValidation(t *testing.T) {
	s, _ := rpTestServer(t)
	cases := []struct {
		name string
		rule ReverseProxyRule
		want string
	}{
		{"协议非法", ReverseProxyRule{Name: "a", Remote: "example.com", Protocol: "ftp"}, "协议非法"},
		{"缺远程地址", ReverseProxyRule{Name: "b", Remote: "  ", Protocol: "http"}, "缺少远程地址"},
		{"端口越界", ReverseProxyRule{Name: "c", Remote: "example.com", Protocol: "http", ListenPort: 70000}, "端口非法"},
	}
	for _, tc := range cases {
		err := s.SetReverseProxyConfig(&ReverseProxyConfig{Enabled: true, Rules: []ReverseProxyRule{tc.rule}})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s：期望包含 %q 的错误，实际 %v", tc.name, tc.want, err)
		}
	}
}

// TestReverseProxyPersistStripsRuntime：运行时字段不落盘。
func TestReverseProxyPersistStripsRuntime(t *testing.T) {
	s, dir := rpTestServer(t)
	r := ReverseProxyRule{
		ID: "r1", Name: "本地", Enabled: false, Remote: "example.com", Protocol: "http",
		RuntimePort: 12345, RuntimeErr: "假装失败",
	}
	if err := s.SetReverseProxyConfig(&ReverseProxyConfig{Enabled: false, Rules: []ReverseProxyRule{r}}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "reverse_proxy.json"))
	if err != nil {
		t.Fatalf("读配置失败: %v", err)
	}
	body := string(data)
	if strings.Contains(body, "runtimePort") || strings.Contains(body, "12345") {
		t.Fatalf("RuntimePort 不该落盘：\n%s", body)
	}
	if strings.Contains(body, "runtimeErr") {
		t.Fatalf("RuntimeErr 不该落盘：\n%s", body)
	}
	// tmp 文件必须已被 rename 掉
	if _, err := os.Stat(filepath.Join(dir, "reverse_proxy.json.tmp")); err == nil {
		t.Fatal("残留了 .tmp 文件")
	}
}

// TestReverseProxyForwardAndRecord：核心路径 —— 真监听 + 真转发 + 记会话。
func TestReverseProxyForwardAndRecord(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Upstream", "yes")
		_, _ = io.WriteString(w, "hello-from-upstream:"+r.URL.Path+"?"+r.URL.RawQuery)
	}))
	defer upstream.Close()

	s, _ := rpTestServer(t)
	r := ReverseProxyRule{ID: "r1", Name: "fwd", Enabled: true, Remote: upstream.URL, Protocol: RPProtoHTTP}
	if err := s.SetReverseProxyConfig(&ReverseProxyConfig{Enabled: true, Rules: []ReverseProxyRule{r}}); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	defer s.StopReverseProxy()

	// 取实际端口
	cfg := s.ReverseProxyConfig()
	if len(cfg.Rules) != 1 || cfg.Rules[0].RuntimePort == 0 {
		t.Fatalf("规则未真正监听：%+v", cfg.Rules)
	}
	port := cfg.Rules[0].RuntimePort

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/api/x?q=1")
	if err != nil {
		t.Fatalf("请求本地 listener 失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "hello-from-upstream:/api/x?q=1") {
		t.Fatalf("转发结果不对：%s", body)
	}
	if resp.Header.Get("X-Upstream") != "yes" {
		t.Fatal("响应头没透传")
	}

	// 会话记录：等 publish 落库
	var found *Flow
	for i := 0; i < 40; i++ {
		for _, f := range s.Flows() {
			if f.ProxyProto == "reverse" {
				found = f
				break
			}
		}
		if found != nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if found == nil {
		t.Fatal("没有记录到反向代理会话")
	}
	if found.Path != "/api/x" {
		t.Fatalf("记录的路径不对：%q", found.Path)
	}
	if found.StatusCode != 200 {
		t.Fatalf("记录的状态码不对：%d", found.StatusCode)
	}
}

// TestReverseProxyDisableReleasesPort：关闭后端口必须释放。
func TestReverseProxyDisableReleasesPort(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer upstream.Close()

	s, _ := rpTestServer(t)
	r := ReverseProxyRule{ID: "r1", Name: "rel", Enabled: true, Remote: upstream.URL, Protocol: RPProtoHTTP}
	if err := s.SetReverseProxyConfig(&ReverseProxyConfig{Enabled: true, Rules: []ReverseProxyRule{r}}); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	port := s.ReverseProxyConfig().Rules[0].RuntimePort
	if port == 0 {
		t.Fatal("未监听")
	}
	// 关闭总开关
	if err := s.SetReverseProxyConfig(&ReverseProxyConfig{Enabled: false, Rules: []ReverseProxyRule{r}}); err != nil {
		t.Fatalf("关闭失败: %v", err)
	}
	// 端口应能被重新监听
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("关闭后端口没释放: %v", err)
	}
	_ = ln.Close()
}

// TestReverseProxyPortConflict：指定端口被占用时必须报错而不是静默换端口。
func TestReverseProxyPortConflict(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("占位监听失败: %v", err)
	}
	defer ln.Close()
	busyPort := ln.Addr().(*net.TCPAddr).Port

	s, _ := rpTestServer(t)
	r := ReverseProxyRule{ID: "r1", Name: "busy", Enabled: true, ListenPort: busyPort, Remote: "example.com", Protocol: RPProtoHTTP}
	err = s.SetReverseProxyConfig(&ReverseProxyConfig{Enabled: true, Rules: []ReverseProxyRule{r}})
	if err == nil {
		t.Fatal("端口被占用时应当报错")
	}
	if !strings.Contains(err.Error(), "端口可能被占用") {
		t.Fatalf("错误信息应说明端口占用，实际：%v", err)
	}
	s.StopReverseProxy()
}

// TestReverseProxyPreserveHost：默认改 Host，勾选后保留。
func TestReverseProxyPreserveHost(t *testing.T) {
	var gotHost string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
	}))
	defer upstream.Close()

	for _, preserve := range []bool{false, true} {
		s, _ := rpTestServer(t)
		r := ReverseProxyRule{ID: "r1", Name: "host", Enabled: true, Remote: upstream.URL, Protocol: RPProtoHTTP, PreserveHost: preserve}
		if err := s.SetReverseProxyConfig(&ReverseProxyConfig{Enabled: true, Rules: []ReverseProxyRule{r}}); err != nil {
			t.Fatalf("启动失败: %v", err)
		}
		port := s.ReverseProxyConfig().Rules[0].RuntimePort
		req, _ := http.NewRequest("GET", "http://127.0.0.1:"+strconv.Itoa(port)+"/", nil)
		req.Host = "client-origin.example"
		resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
		if err != nil {
			t.Fatalf("请求失败: %v", err)
		}
		_ = resp.Body.Close()
		if preserve {
			if gotHost != "client-origin.example" {
				t.Fatalf("PreserveHost=true 时应保留原始 Host，实际 %q", gotHost)
			}
		} else {
			if strings.Contains(gotHost, "client-origin.example") {
				t.Fatalf("PreserveHost=false 时应改成远程 Host，实际 %q", gotHost)
			}
		}
		s.StopReverseProxy()
	}
}
