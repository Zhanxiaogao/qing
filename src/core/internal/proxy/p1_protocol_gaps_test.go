package proxy

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
	pkcs12 "software.sslmate.com/src/go-pkcs12"

	"qing/core/internal/certmgr"
)

func compressZstd(t *testing.T, plain []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatalf("zstd.NewWriter: %v", err)
	}
	if _, err := zw.Write(plain); err != nil {
		t.Fatalf("zstd write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zstd close: %v", err)
	}
	return buf.Bytes()
}

func compressGzip(t *testing.T, plain []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	_, _ = gw.Write(plain)
	_ = gw.Close()
	return buf.Bytes()
}

func compressBrotli(t *testing.T, plain []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	bw := brotli.NewWriter(&buf)
	_, _ = bw.Write(plain)
	_ = bw.Close()
	return buf.Bytes()
}

func TestP1_DecodeBodyBytes_ZstdAndMultiLayer(t *testing.T) {
	plain := []byte(`{"ok":true,"msg":"hello zstd & layered encoding 你好世界"}`)

	// 1. 单层 zstd 与 x-zstd
	z := compressZstd(t, plain)
	for _, enc := range []string{"zstd", "ZSTD", "x-zstd"} {
		got, err := DecodeBodyBytes(z, enc, 1<<20)
		if err != nil {
			t.Fatalf("DecodeBodyBytes(%q): %v", enc, err)
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("DecodeBodyBytes(%q) mismatch: got %q want %q", enc, got, plain)
		}
	}

	// 2. 多层叠加：先 gzip 再 zstd（头写成 "gzip, zstd"，逆序先解 zstd 再解 gzip）
	layered := compressZstd(t, compressGzip(t, plain))
	got, err := DecodeBodyBytes(layered, "gzip, zstd", 1<<20)
	if err != nil {
		t.Fatalf("DecodeBodyBytes(gzip, zstd): %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("layered decode mismatch: got %q want %q", got, plain)
	}

	// 3. 三层叠加 + identity 忽略
	triple := compressGzip(t, compressBrotli(t, compressZstd(t, plain)))
	got3, err := DecodeBodyBytes(triple, "zstd, identity, br, gzip", 1<<20)
	if err != nil {
		t.Fatalf("DecodeBodyBytes(triple): %v", err)
	}
	if !bytes.Equal(got3, plain) {
		t.Fatalf("triple decode mismatch: got %q want %q", got3, plain)
	}

	// 4. 防压缩炸弹：解压后超 limit 必须报 ErrBodyTooLarge
	bigPlain := bytes.Repeat([]byte("A"), 4096)
	bigZstd := compressZstd(t, bigPlain)
	if _, err := DecodeBodyBytes(bigZstd, "zstd", 512); !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("expected ErrBodyTooLarge, got %v", err)
	}
}

func TestP1_LocalhostCaptureAndSelfPortBypass(t *testing.T) {
	devSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "dev-local-ok")
	}))
	defer devSrv.Close()

	uiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "self-ui-ok")
	}))
	defer uiSrv.Close()

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:0", cm)
	s.AddSelfAddr(uiSrv.Listener.Addr().String())
	proxyAddr := startProxy(t, s)

	proxyURL, _ := url.Parse("http://" + proxyAddr)
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}

	// 默认（skipLocalhost=false）：本地开发服务应被捕获
	resp, err := client.Get(devSrv.URL + "/api/ping")
	if err != nil {
		t.Fatalf("GET devSrv via proxy: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(b) != "dev-local-ok" {
		t.Fatalf("devSrv body=%q", b)
	}
	if len(s.Flows()) != 1 || s.Flows()[0].Path != "/api/ping" {
		t.Fatalf("expected local dev server to be captured, got %d flows", len(s.Flows()))
	}

	// 自身 UI 端口恒豁免：仍可正常访问，但绝不进抓包列表
	resp2, err := client.Get(uiSrv.URL + "/api/health")
	if err != nil {
		t.Fatalf("GET uiSrv via proxy: %v", err)
	}
	b2, _ := io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()
	if string(b2) != "self-ui-ok" {
		t.Fatalf("uiSrv body=%q", b2)
	}
	if len(s.Flows()) != 1 {
		t.Fatalf("self UI port must never be captured, got %d flows", len(s.Flows()))
	}

	// 打开「跳过本机回环」开关后，本地开发服务也不再进列表
	s.SetSkipLocalhost(true)
	resp3, err := client.Get(devSrv.URL + "/api/skipped")
	if err != nil {
		t.Fatalf("GET devSrv (skipLocalhost=true): %v", err)
	}
	_, _ = io.ReadAll(resp3.Body)
	_ = resp3.Body.Close()
	if len(s.Flows()) != 1 {
		t.Fatalf("skipLocalhost=true should not capture localhost, got %d flows", len(s.Flows()))
	}
}

func TestP1_StripAltSvc(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Alt-Svc", `h3=":443"; ma=86400`)
		_, _ = io.WriteString(w, "ok")
	}))
	defer up.Close()

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:0", cm)
	proxyAddr := startProxy(t, s)
	proxyURL, _ := url.Parse("http://" + proxyAddr)
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}

	// 默认关闭：保留 Alt-Svc
	r1, err := client.Get(up.URL + "/keep")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(r1.Body)
	_ = r1.Body.Close()
	if got := r1.Header.Get("Alt-Svc"); got == "" {
		t.Fatal("expected Alt-Svc to be preserved when stripAltSvc=false")
	}

	// 开启后：客户端收不到 Alt-Svc
	s.SetStripAltSvc(true)
	r2, err := client.Get(up.URL + "/strip")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(r2.Body)
	_ = r2.Body.Close()
	if got := r2.Header.Get("Alt-Svc"); got != "" {
		t.Fatalf("expected Alt-Svc to be stripped, got %q", got)
	}
}

func TestP1_QUICModeThreeTiers(t *testing.T) {
	s, proxyAddr := newSOCKSTestProxy(t)
	if err := s.SetQUICMode("invalid"); err == nil {
		t.Fatal("expected invalid QUIC mode to error")
	}
	if s.QUICMode() != QUICModeBlock {
		t.Fatalf("default QUIC mode = %q, want block", s.QUICMode())
	}

	// 启动本机 UDP 回显服务，测试 passthrough 模式下 QUIC 长包头可直通回包
	echo, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, rerr := echo.ReadFromUDP(buf)
			if rerr != nil {
				return
			}
			_, _ = echo.WriteToUDP(buf[:n], addr)
		}
	}()

	if err := s.SetQUICMode(QUICModePassthrough); err != nil {
		t.Fatal(err)
	}
	ctrl, relay, sock := socks5UDPAssociate(t, proxyAddr)
	defer ctrl.Close()
	defer sock.Close()

	quic := []byte{0xc0, 0, 0, 0, 1, 8}
	quic = append(quic, bytes.Repeat([]byte{0x11}, 8)...)
	quic = append(quic, 8)
	quic = append(quic, bytes.Repeat([]byte{0x22}, 8)...)
	quic = append(quic, 0xca, 0xfe)
	port := echo.LocalAddr().(*net.UDPAddr).Port
	if _, err := sock.WriteToUDP(makeSOCKS5UDPDatagram("127.0.0.1", port, quic), relay); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 2048)
	_ = sock.SetReadDeadline(time.Now().Add(3 * time.Second))
	rn, _, err := sock.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("QUICModePassthrough should relay QUIC packet, got err: %v", err)
	}
	_, _, payload, ok := parseSOCKS5UDPDatagram(buf[:rn])
	if !ok || !bytes.Equal(payload, quic) {
		t.Fatalf("unexpected passthrough reply: ok=%v len=%d", ok, len(payload))
	}
}

func makeTestCertAndKey(t *testing.T, cn string, isCA bool, parent *x509.Certificate, parentKey any) (*x509.Certificate, *ecdsa.PrivateKey, []byte, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  isCA,
		DNSNames:              []string{cn, "host-a.test", "api.host-b.test"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	if isCA {
		tmpl.KeyUsage |= x509.KeyUsageCertSign
	}
	signerCert, signerKey := tmpl, any(key)
	if parent != nil {
		signerCert, signerKey = parent, parentKey
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, signerCert, &key.PublicKey, signerKey)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return cert, key, certPEM, keyPEM
}

func TestP1_PerHostMTLS_PEMAndPKCS12(t *testing.T) {
	dir := t.TempDir()
	caCert, caKey, _, _ := makeTestCertAndKey(t, "Test-mTLS-CA", true, nil, nil)
	_, _, certAPEM, keyAPEM := makeTestCertAndKey(t, "client-pem-A", false, caCert, caKey)
	certB, keyB, _, _ := makeTestCertAndKey(t, "client-p12-B", false, caCert, caKey)

	// 写 PEM 证书对 A
	certAPath := filepath.Join(dir, "a.pem")
	keyAPath := filepath.Join(dir, "a.key")
	_ = os.WriteFile(certAPath, certAPEM, 0o600)
	_ = os.WriteFile(keyAPath, keyAPEM, 0o600)

	// 编码带口令的 PKCS#12 证书 B
	p12Bytes, err := pkcs12.Modern.Encode(keyB, certB, []*x509.Certificate{caCert}, "s3cr3t")
	if err != nil {
		t.Fatalf("pkcs12.Modern.Encode: %v", err)
	}
	certBPath := filepath.Join(dir, "b.p12")
	_ = os.WriteFile(certBPath, p12Bytes, 0o600)

	// 启动要求 mTLS 的上游 HTTPS 服务
	caPool := x509.NewCertPool()
	caPool.AddCert(caCert)
	_, _, srvCertPEM, srvKeyPEM := makeTestCertAndKey(t, "127.0.0.1", false, caCert, caKey)
	srvPair, err := tls.X509KeyPair(srvCertPEM, srvKeyPEM)
	if err != nil {
		t.Fatal(err)
	}
	up := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cn := "none"
		if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
			cn = r.TLS.PeerCertificates[0].Subject.CommonName
		}
		_, _ = io.WriteString(w, cn)
	}))
	up.TLS = &tls.Config{
		Certificates: []tls.Certificate{srvPair},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    caPool,
	}
	up.StartTLS()
	defer up.Close()

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:0", cm)
	if err := s.SetUpstreamTLS(UpstreamTLSConfig{
		Insecure: true,
		HostCerts: []HostClientCert{
			{Host: "host-a.test", CertFile: certAPath, KeyFile: keyAPath},
			{Host: "*.host-b.test", CertFile: certBPath, Password: "s3cr3t"},
		},
	}); err != nil {
		t.Fatalf("SetUpstreamTLS: %v", err)
	}
	upAddr := up.Listener.Addr().String()
	if err := s.SetMapLocal(fmt.Sprintf("host-a.test = %s\n*.host-b.test = %s", upAddr, upAddr)); err != nil {
		t.Fatalf("SetMapLocal: %v", err)
	}
	proxyAddr := startProxy(t, s)

	proxyURL, _ := url.Parse("http://" + proxyAddr)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:           http.ProxyURL(proxyURL),
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}

	for _, tc := range []struct {
		u    string
		want string
	}{
		{"https://host-a.test/check", "client-pem-A"},
		{"https://api.host-b.test/check", "client-p12-B"},
	} {
		resp, err := client.Get(tc.u)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.u, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if string(body) != tc.want {
			t.Fatalf("GET %s presented client cert %q, want %q", tc.u, body, tc.want)
		}
	}
}

func TestP1_LegacyTLS10Compat(t *testing.T) {
	// 启动仅支持 TLS 1.0 的模拟上游（Go 服务端显式放开 TLS 1.0）
	up := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "legacy-tls10-ok")
	}))
	up.TLS = &tls.Config{
		MinVersion: tls.VersionTLS10,
		MaxVersion: tls.VersionTLS10,
	}
	up.StartTLS()
	defer up.Close()

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:0", cm)
	if err := s.SetUpstreamTLS(UpstreamTLSConfig{
		Insecure:       true,
		AllowLegacyTLS: true,
	}); err != nil {
		t.Fatalf("SetUpstreamTLS(AllowLegacyTLS=true): %v", err)
	}
	proxyAddr := startProxy(t, s)
	proxyURL, _ := url.Parse("http://" + proxyAddr)

	client := &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
				MinVersion:         tls.VersionTLS10,
				MaxVersion:         tls.VersionTLS10,
			},
		},
	}
	resp, err := client.Get(up.URL + "/legacy")
	if err != nil {
		t.Fatalf("GET legacy TLS 1.0 via MITM failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "legacy-tls10-ok" {
		t.Fatalf("body=%q, want legacy-tls10-ok", body)
	}
	flows := s.Flows()
	if len(flows) == 0 {
		t.Fatalf("expected MITM capture of TLS 1.0 flow, got 0 flows")
	}
	full := s.FlowByID(flows[0].ID)
	if full == nil || full.RespBody != "legacy-tls10-ok" {
		t.Fatalf("expected MITM capture of TLS 1.0 flow body=legacy-tls10-ok, got %+v", full)
	}
}

func TestP1_WS_PermessageDeflateContextTakeover(t *testing.T) {
	// 用同一个 flate.Writer 连续压缩 3 条高度重复的消息（保留 LZ77 滑窗），
	// 并按 RFC 7692 剥掉每条消息末尾的 00 00 FF FF。
	msgs := []string{
		"{\"topic\":\"market.depth\",\"symbol\":\"BTCUSDT\",\"payload\":\"0123456789abcdef0123456789abcdef\"}",
		"{\"topic\":\"market.depth\",\"symbol\":\"BTCUSDT\",\"payload\":\"0123456789abcdef0123456789abcdef\",\"seq\":2}",
		"{\"topic\":\"market.depth\",\"symbol\":\"BTCUSDT\",\"payload\":\"0123456789abcdef0123456789abcdef\",\"seq\":3}",
	}
	var wire bytes.Buffer
	var rawBuf bytes.Buffer
	fw, err := flate.NewWriter(&rawBuf, flate.DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range msgs {
		rawBuf.Reset()
		_, _ = fw.Write([]byte(m))
		_ = fw.Flush()
		chunk := bytes.TrimSuffix(rawBuf.Bytes(), []byte{0x00, 0x00, 0xff, 0xff})
		// 编码为 RSV1=true 的 WS 文本帧（服务端→客户端无掩码）
		wsEncodeFrame(&wire, wsOpText, true, true, chunk, false)
	}
	_ = fw.Close()

	// 验证第二条单靠无状态 wsInflate 确实解不开（确保用例真的测到了 context takeover！）
	sess := newWSSession()
	var forwarded bytes.Buffer
	relay := &wsRelay{
		sess:        sess,
		dir:         "down",
		maskOut:     false,
		dst:         &wsSink{w: &forwarded},
		zipped:      true,
		ctxTakeover: true,
		inflCtx:     &wsInflateContext{noContextTakeover: false},
	}
	relay.run(&wire)

	got, _, _, _ := sess.snapshot(0)
	if len(got) != len(msgs) {
		t.Fatalf("got %d ws messages, want %d", len(got), len(msgs))
	}
	for i, want := range msgs {
		if got[i].Opaque {
			t.Fatalf("msg[%d] marked Opaque, context takeover inflate failed", i)
		}
		if !got[i].Zipped {
			t.Fatalf("msg[%d] expected Zipped=true", i)
		}
		if got[i].Editable {
			t.Fatalf("msg[%d] under context takeover must keep Editable=false to protect LZ77 sync", i)
		}
		if got[i].Text != want {
			t.Fatalf("msg[%d] text=%q, want %q", i, got[i].Text, want)
		}
	}
}

func TestP1_ReverseProxyWS_CapturesFrames(t *testing.T) {
	// 启动真实 RFC 6455 WebSocket 回显服务端
	upLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upLn.Close()
	go func() {
		conn, aerr := upLn.Accept()
		if aerr != nil {
			return
		}
		defer conn.Close()
		br := bufio.NewReader(conn)
		req, rerr := http.ReadRequest(br)
		if rerr != nil {
			return
		}
		acc := wsAcceptKey(req.Header.Get("Sec-WebSocket-Key"))
		_, _ = fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", acc)
		// 读一帧客户端发来的消息，然后原样不加掩码回发
		fr, _, ferr := wsReadFrameRaw(br)
		if ferr != nil {
			return
		}
		var out bytes.Buffer
		wsEncodeFrame(&out, fr.Opcode, true, false, fr.Payload, false)
		_, _ = conn.Write(out.Bytes())
	}()

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:0", cm)
	defer s.StopReverseProxy()

	if err := s.SetReverseProxyConfig(&ReverseProxyConfig{
		Enabled: true,
		Rules: []ReverseProxyRule{
			{
				ID:         "rp-ws-1",
				Name:       "WS反代测试",
				Enabled:    true,
				ListenPort: 0,
				Remote:     "ws://" + upLn.Addr().String(),
				Protocol:   RPProtoWS,
			},
		},
	}); err != nil {
		t.Fatalf("SetReverseProxyConfig: %v", err)
	}
	rpCfg := s.ReverseProxyConfig()
	if len(rpCfg.Rules) != 1 || rpCfg.Rules[0].RuntimePort == 0 {
		t.Fatalf("reverse proxy did not bind port: %+v", rpCfg)
	}
	rpAddr := fmt.Sprintf("127.0.0.1:%d", rpCfg.Rules[0].RuntimePort)

	// 作为 WS 客户端连向反向代理端口
	c, err := net.DialTimeout("tcp", rpAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial rp ws: %v", err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = fmt.Fprintf(c, "GET /chat HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n", rpAddr)
	cbr := bufio.NewReader(c)
	resp, err := http.ReadResponse(cbr, &http.Request{Method: http.MethodGet})
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("expected 101 from reverse proxy ws, got resp=%v err=%v", resp, err)
	}

	var sendBuf bytes.Buffer
	wsEncodeFrame(&sendBuf, wsOpText, true, false, []byte("hello-rp-ws"), true)
	if _, err := c.Write(sendBuf.Bytes()); err != nil {
		t.Fatalf("write ws frame: %v", err)
	}
	echoFr, _, err := wsReadFrameRaw(cbr)
	if err != nil {
		t.Fatalf("read echoed ws frame: %v", err)
	}
	if string(echoFr.Payload) != "hello-rp-ws" {
		t.Fatalf("echoed payload=%q, want hello-rp-ws", echoFr.Payload)
	}
	_ = c.Close()

	// 等会话落完
	deadline := time.Now().Add(3 * time.Second)
	var wsFlow *Flow
	for time.Now().Before(deadline) {
		for _, f := range s.Flows() {
			if f.IsWebSocket && f.ProxyProto == "reverse" {
				wsFlow = s.FlowByID(f.ID)
				break
			}
		}
		if wsFlow != nil && !wsFlow.Pending {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if wsFlow == nil {
		t.Fatal("reverse proxy ws flow not recorded as IsWebSocket=true")
	}
	if wsFlow.StatusCode != 101 {
		t.Fatalf("status=%d, want 101", wsFlow.StatusCode)
	}
	msgs, _, _, _ := wsFlow.SnapshotWS(0)
	var upOK, downOK bool
	for _, m := range msgs {
		if m.Dir == "up" && m.Text == "hello-rp-ws" {
			upOK = true
		}
		if m.Dir == "down" && m.Text == "hello-rp-ws" {
			downOK = true
		}
	}
	if !upOK || !downOK {
		t.Fatalf("expected both up & down WS messages captured in reverse proxy, got: %+v", msgs)
	}
}
