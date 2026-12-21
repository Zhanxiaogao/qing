package grpcclient

// gRPC 客户端传输层：支持 TLS (h2)、明文 h2c、gRPC-Web、gRPC-Web-Text、
// 跳过证书校验、自定义 CA、mTLS 客户端证书以及走本机抓包代理。
// 零新增第三方依赖：复用 golang.org/x/net/http2 与标准库 net/http + crypto/tls。

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/net/http2"
)

// GRPCAuth 描述 gRPC / Reflection 调用的鉴权配置（与 REST 鉴权模式对齐）。
type GRPCAuth struct {
	Mode     string `json:"mode,omitempty"`     // "" | "none" | "bearer" | "basic" | "apikey"
	Token    string `json:"token,omitempty"`    // bearer token
	Username string `json:"username,omitempty"` // basic username
	Password string `json:"password,omitempty"` // basic password
	Key      string `json:"key,omitempty"`      // apikey metadata key
	Value    string `json:"value,omitempty"`    // apikey metadata value
}

// TransportOptions 描述一次 gRPC / Reflection 调用的传输与安全选项。
type TransportOptions struct {
	Target             string      `json:"target"`
	Protocol           string      `json:"protocol"` // grpc | grpc-h2c | grpc-web | grpc-web-text
	InsecureSkipVerify bool        `json:"insecureSkipVerify,omitempty"`
	CACertPath         string      `json:"caCertPath,omitempty"`
	ClientCertPath     string      `json:"clientCertPath,omitempty"`
	ClientKeyPath      string      `json:"clientKeyPath,omitempty"`
	UseLocalProxy      bool        `json:"useLocalProxy,omitempty"`
	LocalProxyAddr     string      `json:"localProxyAddr,omitempty"`
	Compression        string      `json:"compression,omitempty"` // "" | "gzip"
	TimeoutMs          int         `json:"timeoutMs,omitempty"`
	Metadata           [][2]string `json:"metadata,omitempty"`
	Auth               *GRPCAuth   `json:"auth,omitempty"`
	UseTLSForWeb       bool        `json:"useTlsForWeb,omitempty"`
}

// ApplyAuthToMetadata 将 GRPCAuth 合并进 Metadata 列表（不修改原切片；若存在同名键则覆盖）。
func ApplyAuthToMetadata(auth *GRPCAuth, metadata [][2]string) [][2]string {
	out := make([][2]string, 0, len(metadata)+1)
	out = append(out, metadata...)
	if auth == nil {
		return out
	}
	setPair := func(k, v string) {
		k = strings.TrimSpace(k)
		if k == "" {
			return
		}
		for i := range out {
			if strings.EqualFold(strings.TrimSpace(out[i][0]), k) {
				out[i][1] = v
				return
			}
		}
		out = append(out, [2]string{k, v})
	}
	switch strings.ToLower(strings.TrimSpace(auth.Mode)) {
	case "bearer":
		tok := strings.TrimSpace(auth.Token)
		if tok != "" {
			setPair("authorization", "Bearer "+tok)
		}
	case "basic":
		if auth.Username != "" || auth.Password != "" {
			encoded := base64.StdEncoding.EncodeToString([]byte(auth.Username + ":" + auth.Password))
			setPair("authorization", "Basic "+encoded)
		}
	case "apikey":
		k := strings.TrimSpace(auth.Key)
		if k != "" {
			setPair(k, auth.Value)
		}
	}
	return out
}

// NormalizeProtocol 归一协议名，默认返回 "grpc"。
func NormalizeProtocol(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "grpc-h2c", "h2c", "plaintext":
		return "grpc-h2c"
	case "grpc-web", "grpcweb":
		return "grpc-web"
	case "grpc-web-text", "grpcwebtext":
		return "grpc-web-text"
	default:
		return "grpc"
	}
}

// NormalizeTarget 清理目标地址并按协议返回 (scheme, hostPort, err)。
func NormalizeTarget(rawTarget, protocol string, useTLSForWeb bool) (scheme, hostPort string, err error) {
	t := strings.TrimSpace(rawTarget)
	if t == "" {
		return "", "", fmt.Errorf("target address is empty")
	}
	proto := NormalizeProtocol(protocol)
	explicitScheme := ""
	if strings.HasPrefix(strings.ToLower(t), "https://") {
		explicitScheme = "https"
		t = t[len("https://"):]
	} else if strings.HasPrefix(strings.ToLower(t), "http://") {
		explicitScheme = "http"
		t = t[len("http://"):]
	}
	t = strings.TrimRight(t, "/")
	if idx := strings.IndexByte(t, '/'); idx >= 0 {
		t = t[:idx]
	}
	if t == "" {
		return "", "", fmt.Errorf("target host is empty")
	}
	switch proto {
	case "grpc-h2c":
		scheme = "http"
	case "grpc-web", "grpc-web-text":
		if explicitScheme != "" {
			scheme = explicitScheme
		} else if useTLSForWeb || strings.HasSuffix(t, ":443") {
			scheme = "https"
		} else {
			scheme = "http"
		}
	default:
		scheme = "https"
	}
	// 补默认端口，方便 HTTP CONNECT 代理隧道建连
	if _, _, splitErr := net.SplitHostPort(t); splitErr != nil {
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			if scheme == "https" {
				t += ":443"
			} else {
				t += ":80"
			}
		} else if !strings.Contains(t, ":") {
			if scheme == "https" {
				t += ":443"
			} else {
				t += ":80"
			}
		}
	}
	return scheme, t, nil
}

// BuildTLSConfig 根据安全选项构造 tls.Config。
func BuildTLSConfig(opts TransportOptions, forH2 bool) (*tls.Config, error) {
	cfg := &tls.Config{
		InsecureSkipVerify: opts.InsecureSkipVerify,
		MinVersion:         tls.VersionTLS12,
	}
	if forH2 {
		cfg.NextProtos = []string{"h2"}
	}
	if caPath := strings.TrimSpace(opts.CACertPath); caPath != "" {
		pemData, err := os.ReadFile(caPath)
		if err != nil {
			return nil, fmt.Errorf("read CA cert failed: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemData) {
			return nil, fmt.Errorf("invalid CA cert PEM: %s", caPath)
		}
		cfg.RootCAs = pool
	}
	certPath := strings.TrimSpace(opts.ClientCertPath)
	keyPath := strings.TrimSpace(opts.ClientKeyPath)
	if certPath != "" || keyPath != "" {
		if certPath == "" || keyPath == "" {
			return nil, fmt.Errorf("mTLS requires both client certificate and private key")
		}
		cert, err := tls.LoadX509KeyPair(certPath, keyPath)
		if err != nil {
			return nil, fmt.Errorf("load client cert/key failed: %w", err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	return cfg, nil
}

// dialThroughHTTPProxy 通过 HTTP CONNECT 隧道建立到 targetAddr 的原始 TCP 连接。
func dialThroughHTTPProxy(ctx context.Context, proxyAddr, targetAddr string) (net.Conn, error) {
	d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("connect local proxy %s failed: %w", proxyAddr, err)
	}
	reqLine := fmt.Sprintf("CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Connection: keep-alive\r\n\r\n", targetAddr, targetAddr)
	if _, err := conn.Write([]byte(reqLine)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("proxy CONNECT response failed: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = conn.Close()
		return nil, fmt.Errorf("proxy CONNECT rejected: %s", resp.Status)
	}
	if br.Buffered() > 0 {
		return &bufferedConn{Conn: conn, r: br}, nil
	}
	return conn, nil
}

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}

// TransportCacheKey 生成用于复用 *http.Client / Transport 的指纹键（含证书文件修改时间防热替换陈旧）。
func TransportCacheKey(opts TransportOptions) string {
	proto := NormalizeProtocol(opts.Protocol)
	proxyAddr := ""
	if opts.UseLocalProxy {
		proxyAddr = strings.TrimSpace(opts.LocalProxyAddr)
	}
	fileStamp := func(p string) string {
		p = strings.TrimSpace(p)
		if p == "" {
			return ""
		}
		if st, err := os.Stat(p); err == nil {
			return fmt.Sprintf("%s@%d:%d", p, st.Size(), st.ModTime().UnixNano())
		}
		return p
	}
	return strings.Join([]string{
		proto,
		proxyAddr,
		fmt.Sprintf("%t", opts.InsecureSkipVerify),
		fileStamp(opts.CACertPath),
		fileStamp(opts.ClientCertPath),
		fileStamp(opts.ClientKeyPath),
	}, "\x00")
}

// BuildHTTPClient 构造适配目标协议与代理/TLS 策略的 *http.Client。
func BuildHTTPClient(opts TransportOptions) (*http.Client, error) {
	proto := NormalizeProtocol(opts.Protocol)
	proxyAddr := strings.TrimSpace(opts.LocalProxyAddr)
	useProxy := opts.UseLocalProxy && proxyAddr != ""

	switch proto {
	case "grpc-web", "grpc-web-text":
		tlsCfg, err := BuildTLSConfig(opts, false)
		if err != nil {
			return nil, err
		}
		tr := &http.Transport{
			TLSClientConfig:     tlsCfg,
			MaxIdleConns:        16,
			IdleConnTimeout:     60 * time.Second,
			TLSHandshakeTimeout: 15 * time.Second,
		}
		if useProxy {
			pu, err := url.Parse("http://" + proxyAddr)
			if err == nil {
				tr.Proxy = http.ProxyURL(pu)
			}
		}
		return &http.Client{Transport: tr}, nil

	case "grpc-h2c":
		d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
		tr := &http2.Transport{
			AllowHTTP: true,
			DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
				if useProxy {
					return dialThroughHTTPProxy(ctx, proxyAddr, addr)
				}
				return d.DialContext(ctx, network, addr)
			},
		}
		return &http.Client{Transport: tr}, nil

	default: // grpc (TLS h2)
		tlsCfg, err := BuildTLSConfig(opts, true)
		if err != nil {
			return nil, err
		}
		d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
		tr := &http2.Transport{
			TLSClientConfig: tlsCfg,
			DialTLSContext: func(ctx context.Context, network, addr string, cfg *tls.Config) (net.Conn, error) {
				var rawConn net.Conn
				var err error
				if useProxy {
					rawConn, err = dialThroughHTTPProxy(ctx, proxyAddr, addr)
				} else {
					rawConn, err = d.DialContext(ctx, network, addr)
				}
				if err != nil {
					return nil, err
				}
				host, _, splitErr := net.SplitHostPort(addr)
				if splitErr != nil {
					host = addr
				}
				tc := cfg.Clone()
				if tc.ServerName == "" {
					tc.ServerName = host
				}
				tconn := tls.Client(rawConn, tc)
				if err := tconn.HandshakeContext(ctx); err != nil {
					_ = rawConn.Close()
					return nil, err
				}
				return tconn, nil
			},
		}
		return &http.Client{Transport: tr}, nil
	}
}
