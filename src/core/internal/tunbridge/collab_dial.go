package tunbridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CollabPingResult 是 GET /qing/ping 的返回结构。
type CollabPingResult struct {
	Qing        bool     `json:"qing"`
	Version     int      `json:"version"`
	API         string   `json:"api"`
	Apps        int      `json:"apps"`
	InstanceID  string   `json:"instanceId,omitempty"`
	Name        string   `json:"name,omitempty"`
	ProxyPort   int      `json:"proxyPort,omitempty"`
	ProxyType   string   `json:"proxyType,omitempty"`
	UIPort      int      `json:"uiPort,omitempty"`
	Capturing   bool     `json:"capturing"`
	CASha256    string   `json:"caSha256,omitempty"`
	CAHashFile  string   `json:"caHashFile,omitempty"`
	PairToken   string   `json:"pairToken,omitempty"`
	IPs         []string `json:"ips,omitempty"`
	ProxyAddr   string   `json:"proxyAddr,omitempty"`
	ControlAddr string   `json:"controlAddr,omitempty"`
}

// AppInfoItem 是单条安卓应用元数据，对应 POST /qing/appinfo。
type AppInfoItem struct {
	Pkg   string `json:"pkg"`
	Label string `json:"label"`
	Icon  string `json:"icon,omitempty"`
}

type appInfoPushBody struct {
	Version     int           `json:"version"`
	Device      string        `json:"device"`
	GeneratedAt int64         `json:"generatedAt"`
	Apps        []AppInfoItem `json:"apps"`
}

// CollabTransportError 表示桌面端代理通道本身不可达或建链中断（区别于桌面端正常返回 403/502 等业务拒绝状态）。
type CollabTransportError struct {
	Err error
}

func (e *CollabTransportError) Error() string { return e.Err.Error() }
func (e *CollabTransportError) Unwrap() error { return e.Err }

func isCollabTransportError(err error) bool {
	var te *CollabTransportError
	return errors.As(err, &te)
}

func tuneTCPConn(c net.Conn) {
	tc, ok := c.(*net.TCPConn)
	if !ok {
		return
	}
	_ = tc.SetNoDelay(true)
	_ = tc.SetKeepAlive(true)
	_ = tc.SetKeepAlivePeriod(15 * time.Second)
}

// forwardViaCollab 将 TUN 截获的 TCP 连接经由 HTTP CONNECT 转发到桌面端 qing 代理，
// 并附带 X-Qing-App-Package 请求头以便桌面端识别真实安卓应用。
func forwardViaCollab(clientConn net.Conn, collabAddr, targetHost, pkg string, dialer *net.Dialer) error {
	return forwardViaCollabWithHook(clientConn, collabAddr, targetHost, pkg, dialer, nil)
}

// forwardViaCollabWithHook 与 forwardViaCollab 等价，但在确认桌面端代理可达后立即回调 onConnected，
// 便于上层立刻清除连续失败计数；仅桌面端传输层不可达才返回 CollabTransportError。
func forwardViaCollabWithHook(clientConn net.Conn, collabAddr, targetHost, pkg string, dialer *net.Dialer, onConnected func()) error {
	if dialer == nil {
		dialer = &net.Dialer{Timeout: 6 * time.Second, KeepAlive: 15 * time.Second}
	}

	// Wi-Fi 瞬时切换或桌面端短暂重载监听时，首次拨号偶发瞬断；做 1 次短退避重试避免单包丢流。
	var (
		proxyConn net.Conn
		err       error
	)
	for attempt := 0; attempt < 2; attempt++ {
		perTry := 4 * time.Second
		if attempt == 1 {
			perTry = 3 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), perTry)
		proxyConn, err = dialer.DialContext(ctx, "tcp", collabAddr)
		cancel()
		if err == nil {
			break
		}
		if attempt == 0 {
			time.Sleep(180 * time.Millisecond)
		}
	}
	if err != nil {
		return &CollabTransportError{Err: fmt.Errorf("连接桌面代理 %s 失败: %w", collabAddr, err)}
	}
	defer proxyConn.Close()
	tuneTCPConn(proxyConn)

	var reqBuf strings.Builder
	reqBuf.WriteString("CONNECT ")
	reqBuf.WriteString(targetHost)
	reqBuf.WriteString(" HTTP/1.1\r\nHost: ")
	reqBuf.WriteString(targetHost)
	reqBuf.WriteString("\r\nProxy-Connection: keep-alive\r\n")
	if pkg != "" {
		reqBuf.WriteString("X-Qing-App-Package: ")
		reqBuf.WriteString(pkg)
		reqBuf.WriteString("\r\n")
	}
	reqBuf.WriteString("\r\n")

	_ = proxyConn.SetWriteDeadline(time.Now().Add(6 * time.Second))
	if _, err := io.WriteString(proxyConn, reqBuf.String()); err != nil {
		return &CollabTransportError{Err: fmt.Errorf("写入 CONNECT 请求失败: %w", err)}
	}
	_ = proxyConn.SetWriteDeadline(time.Time{})

	_ = proxyConn.SetReadDeadline(time.Now().Add(8 * time.Second))
	br := bufio.NewReaderSize(proxyConn, 16*1024)
	statusLine, err := br.ReadString('\n')
	if err != nil {
		return &CollabTransportError{Err: fmt.Errorf("读取 CONNECT 状态失败: %w", err)}
	}
	trimmedStatus := strings.TrimSpace(statusLine)
	if !strings.HasPrefix(trimmedStatus, "HTTP/") {
		return &CollabTransportError{Err: fmt.Errorf("桌面代理响应异常: %s", trimmedStatus)}
	}
	if !strings.Contains(trimmedStatus, " 200") {
		// 收到规范 HTTP 状态行（如 403 网关拦截 / 407 认证 / 502 上游不可达）证明桌面端本身连通，
		// 必须回调 onConnected 避免业务拦截误触协同断流告警。
		if onConnected != nil {
			onConnected()
		}
		return fmt.Errorf("CONNECT rejected: %s", trimmedStatus)
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return &CollabTransportError{Err: fmt.Errorf("读取 CONNECT 响应头失败: %w", err)}
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	_ = proxyConn.SetReadDeadline(time.Time{})
	if onConnected != nil {
		onConnected()
	}

	relayBidirectional(clientConn, proxyConn, br)
	return nil
}

// relayBidirectional 执行双向流转发：一侧正常 EOF 时先执行半关闭，并给对端设有限收尾超时，
// 防止某侧意外丢包后另一侧 goroutine 永久挂起导致连接泄漏。
func relayBidirectional(clientConn, proxyConn net.Conn, proxyReader io.Reader) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, copyErr := io.Copy(proxyConn, clientConn)
		if cw, ok := proxyConn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
		if copyErr != nil {
			_ = proxyConn.SetReadDeadline(time.Now().Add(3 * time.Second))
		} else {
			_ = proxyConn.SetReadDeadline(time.Now().Add(15 * time.Second))
		}
	}()
	go func() {
		defer wg.Done()
		_, copyErr := io.Copy(clientConn, proxyReader)
		if cw, ok := clientConn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
		if copyErr != nil {
			_ = clientConn.SetReadDeadline(time.Now().Add(3 * time.Second))
		} else {
			_ = clientConn.SetReadDeadline(time.Now().Add(15 * time.Second))
		}
	}()
	wg.Wait()
}

// PingCollab 探测目标地址是否为 qing 桌面端。
func PingCollab(rawAddr string, timeout time.Duration) (*CollabPingResult, error) {
	return PingCollabWithDialer(rawAddr, timeout, nil)
}

// PingCollabWithDialer 使用自定义受保护拨号器探测目标地址是否为 qing 桌面端：
//   - 支持完整 URL（如扫码得到的 http://192.168.1.10:9000/?ui=9001）或纯 host:port；
//   - 桌面端停抓时代理端口（9000）已停止监听，自动回退常驻控制端口（ui 参数或 9001）；
//   - VPN 运行中通过受保护且优先绑定物理局域网网卡的 dialer 发包，杜绝双网走错网卡或回环。
func PingCollabWithDialer(rawAddr string, timeout time.Duration, dialer *net.Dialer) (*CollabPingResult, error) {
	candidates, host, givenPort := buildPingCandidates(rawAddr)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("代理地址为空")
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	tr := &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
	}
	if dialer != nil {
		tr.DialContext = dialer.DialContext
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{
		Timeout:   timeout,
		Transport: tr,
	}
	var lastErr error
	for _, ep := range candidates {
		res, err := pingSingleEndpoint(client, ep)
		if err == nil && res != nil && res.Qing {
			pPort := res.ProxyPort
			if pPort <= 0 {
				pPort = givenPort
			}
			if pPort <= 0 {
				pPort = 9000
			}
			uiPort := res.UIPort
			if uiPort <= 0 {
				uiPort = 9001
			}
			if host != "" {
				res.ProxyAddr = net.JoinHostPort(host, strconv.Itoa(pPort))
				res.ControlAddr = net.JoinHostPort(host, strconv.Itoa(uiPort))
			} else {
				res.ProxyAddr = ep
				res.ControlAddr = ep
			}
			return res, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("无法连接桌面端 qing")
	}
	return nil, lastErr
}

func pingSingleEndpoint(client *http.Client, addr string) (*CollabPingResult, error) {
	resp, err := client.Get("http://" + addr + "/qing/ping")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var out CollabPingResult
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&out); err != nil {
		return nil, err
	}
	if !out.Qing {
		return nil, fmt.Errorf("目标不是 qing 抓包代理")
	}
	return &out, nil
}

func buildPingCandidates(raw string) ([]string, string, int) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, "", 0
	}
	parseTarget := s
	if !strings.Contains(parseTarget, "://") {
		parseTarget = "http://" + parseTarget
	}
	var host string
	var port int
	var uiPort int
	if u, err := url.Parse(parseTarget); err == nil && u.Hostname() != "" {
		host = u.Hostname()
		if ps := u.Port(); ps != "" {
			port, _ = strconv.Atoi(ps)
		}
		if qs := strings.TrimSpace(u.Query().Get("ui")); qs != "" {
			uiPort, _ = strconv.Atoi(qs)
		}
	}
	if host == "" {
		norm := normalizeHostPort(s)
		if norm == "" {
			return nil, "", 0
		}
		h, ps, err := net.SplitHostPort(norm)
		if err == nil {
			host = h
			port, _ = strconv.Atoi(ps)
		} else {
			host = norm
		}
	}

	var out []string
	seen := map[string]struct{}{}
	add := func(p int) {
		if p <= 0 || host == "" {
			return
		}
		ep := net.JoinHostPort(host, strconv.Itoa(p))
		if _, ok := seen[ep]; !ok {
			seen[ep] = struct{}{}
			out = append(out, ep)
		}
	}
	// 优先探测常驻控制端口（停抓与抓包状态下始终在线），再回退代理端口，减少无谓拒绝往返。
	if uiPort > 0 {
		add(uiPort)
	}
	if port > 0 {
		add(port)
	}
	add(9001)
	if port == 0 {
		add(9000)
	}
	return out, host, port
}

// PushAppInfo 向目标 qing（桌面端或本机单体内核）推送应用名称与图标全量表。
func PushAppInfo(addr, device string, apps []AppInfoItem) (int, int, error) {
	return PushAppInfoWithDialer(addr, device, apps, nil)
}

// PushAppInfoWithDialer 使用受保护拨号器向目标 qing 推送应用名称与图标表。
func PushAppInfoWithDialer(addr, device string, apps []AppInfoItem, dialer *net.Dialer) (int, int, error) {
	addr = normalizeHostPort(addr)
	if addr == "" {
		return 0, 0, fmt.Errorf("代理地址为空")
	}
	payload := appInfoPushBody{
		Version:     1,
		Device:      device,
		GeneratedAt: time.Now().UnixMilli(),
		Apps:        apps,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, 0, err
	}
	tr := &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
	}
	if dialer != nil {
		tr.DialContext = dialer.DialContext
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{
		Timeout:   15 * time.Second,
		Transport: tr,
	}
	resp, err := client.Post("http://"+addr+"/qing/appinfo", "application/json", bytes.NewReader(body))
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return 0, 0, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var res struct {
		OK    bool `json:"ok"`
		Count int  `json:"count"`
		Icons int  `json:"icons"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 8*1024)).Decode(&res)
	return res.Count, res.Icons, nil
}

func normalizeHostPort(addr string) string {
	addr = strings.TrimSpace(addr)
	addr = strings.TrimPrefix(addr, "http://")
	addr = strings.TrimPrefix(addr, "https://")
	if idx := strings.IndexByte(addr, '/'); idx >= 0 {
		addr = addr[:idx]
	}
	if idx := strings.IndexByte(addr, '?'); idx >= 0 {
		addr = addr[:idx]
	}
	return strings.TrimSpace(addr)
}
