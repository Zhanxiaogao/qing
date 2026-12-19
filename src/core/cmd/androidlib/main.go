//go:build android

package main

/*
#cgo LDFLAGS: -llog
#include <stdlib.h>
#include "jni_bridge.h"
*/
import "C"

import (
	"context"
	"crypto/md5"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"qing/core/internal/ai"
	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
	"qing/core/internal/tunbridge"
	"qing/core/internal/uisrv"
)

type coreRuntime struct {
	mu        sync.Mutex
	running   bool
	dataDir   string
	certMgr   *certmgr.Manager
	proxySrv  *proxy.Server
	uiSrv     *uisrv.Server
	apiServer *http.Server
	apiLn     net.Listener
	apiAddr   string
	proxyAddr string
	caPath    string
	caHash    string

	bridge     *tunbridge.Bridge
	tunRunning bool
	mode       string
	collabAddr string
}

var rt = &coreRuntime{
	mode: tunbridge.ModeStandalone,
}

func jsonOut(v any) *C.char {
	b, err := json.Marshal(v)
	if err != nil {
		return C.CString(`{"ok":false,"error":"marshal error"}`)
	}
	return C.CString(string(b))
}

func jsonErr(err error) *C.char {
	return jsonOut(map[string]any{"ok": false, "error": err.Error()})
}

func computeAndroidCertHash(pemBytes []byte) string {
	blk, _ := pem.Decode(pemBytes)
	if blk == nil {
		return ""
	}
	cert, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		return ""
	}
	sum := md5.Sum(cert.RawSubject)
	h := binary.LittleEndian.Uint32(sum[:4])
	return fmt.Sprintf("%08x.0", h)
}

func queryPackageFromJNI(proto int, srcIP string, srcPort int, dstIP string, dstPort int) string {
	cSrc := C.CString(srcIP)
	cDst := C.CString(dstIP)
	defer C.free(unsafe.Pointer(cSrc))
	defer C.free(unsafe.Pointer(cDst))

	res := C.qing_jni_query_package(C.int(proto), cSrc, C.int(srcPort), cDst, C.int(dstPort))
	if res == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(res))
	return C.GoString(res)
}

func protectFDFromJNI(fd int) bool {
	return C.qing_jni_protect_fd(C.int(fd)) != 0
}

func protectLanFDFromJNI(fd int) bool {
	return C.qing_jni_protect_lan_fd(C.int(fd)) != 0
}

func encryptSecretFromJNI(plain string) (string, error) {
	cPlain := C.CString(plain)
	defer C.free(unsafe.Pointer(cPlain))
	res := C.qing_jni_encrypt_secret(cPlain)
	if res == nil {
		return "", fmt.Errorf("Android Keystore 加密回调不可用")
	}
	defer C.free(unsafe.Pointer(res))
	out := C.GoString(res)
	if strings.HasPrefix(out, "err:") {
		return "", fmt.Errorf("Android Keystore 加密失败：%s", strings.TrimPrefix(out, "err:"))
	}
	if out == "" {
		return "", fmt.Errorf("Android Keystore 返回空密文")
	}
	return out, nil
}

func decryptSecretFromJNI(cipher string) (string, error) {
	cCipher := C.CString(cipher)
	defer C.free(unsafe.Pointer(cCipher))
	res := C.qing_jni_decrypt_secret(cCipher)
	if res == nil {
		return "", fmt.Errorf("Android Keystore 解密回调不可用")
	}
	defer C.free(unsafe.Pointer(res))
	out := C.GoString(res)
	if strings.HasPrefix(out, "err:") {
		return "", fmt.Errorf("Android Keystore 解密失败：%s", strings.TrimPrefix(out, "err:"))
	}
	return out, nil
}

func controlCaptureFromJNI(action string) (string, error) {
	cAct := C.CString(action)
	defer C.free(unsafe.Pointer(cAct))
	res := C.qing_jni_control_capture(cAct)
	if res == nil {
		return "", fmt.Errorf("Android VPN 控制回调不可用，请在 App 内手动开关抓包")
	}
	defer C.free(unsafe.Pointer(res))
	out := C.GoString(res)
	if strings.HasPrefix(out, "err:") {
		return "", fmt.Errorf("%s", strings.TrimPrefix(out, "err:"))
	}
	if out == "" {
		return "", fmt.Errorf("Android VPN 控制未响应，请在 App 内手动开关抓包")
	}
	return out, nil
}

func androidOutboundDialControl(network, address string, c syscall.RawConn) error {
	_ = network
	// 单体代理出站同样经由 VpnService.protect 保护（私网地址额外优先绑定物理局域网网卡），
	// 防止任何分应用边界或定制系统下回流进 TUN 死循环。
	d := tunbridge.NewProtectedDialer(10*time.Second, protectFDFromJNI, protectLanFDFromJNI, false)
	if d.Control != nil {
		return d.Control(network, address, c)
	}
	return nil
}

//export QingStartCore
func QingStartCore(cDataDir *C.char, proxyPort C.int, apiPort C.int) *C.char {
	dataDir := strings.TrimSpace(C.GoString(cDataDir))
	if dataDir == "" {
		return jsonErr(fmt.Errorf("dataDir is empty"))
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()

	if rt.running {
		return jsonOut(rt.statusLocked())
	}

	// 安卓进程没有默认 $HOME，必须把 HOME 与 QING_CONFIG_DIR 指向应用私有目录，
	// 避免内部日志/规则/配置落盘时报错。
	_ = os.Setenv("HOME", dataDir)
	_ = os.Setenv("QING_CONFIG_DIR", dataDir)

	certDir := filepath.Join(dataDir, "certs")
	cm, err := certmgr.NewManager(certDir)
	if err != nil {
		return jsonErr(fmt.Errorf("init certmgr: %w", err))
	}
	// 独立模式与桌面端证书彻底解耦：若磁盘中残留旧版配对写入的协同二级子 CA，
	// 启动时自动清退并恢复/生成手机本机专属独立根 CA，确保单体抓包始终稳定可用。
	if src, _ := cm.ActiveSource(); src == "collab" {
		_ = cm.ClearSubCA(false)
	}

	pPort := int(proxyPort)
	if pPort <= 0 {
		pPort = 19000
	}
	aPort := int(apiPort)
	if aPort <= 0 {
		aPort = 19001
	}

	proxyAddr := fmt.Sprintf("127.0.0.1:%d", pPort)
	srv := proxy.New(proxyAddr, cm)
	srv.SetOutboundDialControl(androidOutboundDialControl)
	srv.LoadRules()
	srv.LoadRewriteConfig()
	srv.LoadBreakpoints()
	srv.LoadGatewayConfig()
	srv.LoadReverseProxyConfig()
	srv.LoadThrottleConfig()
	srv.LoadExtRules()
	srv.LoadExtConfig()
	srv.InitAutoHL()

	// 必须在 uisrv.New（触发 initAI/initMCP 读取 ai.json）之前注入 Keystore 加解密钩子，
	// 确保已落盘的 ks: 密文令牌可正常解密。
	ai.SetSecretProtector(encryptSecretFromJNI, decryptSecretFromJNI)

	api := uisrv.New(srv, cm, uisrv.Config{
		ProxyType:   "http",
		ListenIP:    "127.0.0.1",
		Port:        pPort,
		AutoDecrypt: true,
		Capturing:   true,
		AutoDebug:   true,
		Theme:       "dark",
		StoragePath: dataDir,
	})
	api.SetCaptureController(controlCaptureFromJNI)
	srv.SetDirectHandler(api.CertPortalHandler())

	if err := srv.StartBackground(proxyAddr); err != nil {
		// 端口被占时自动回退动态端口
		if err2 := srv.StartBackground("127.0.0.1:0"); err2 != nil {
			return jsonErr(fmt.Errorf("start proxy: %w", err))
		}
		_, proxyAddr = srv.Status()
	}

	apiAddr := fmt.Sprintf("127.0.0.1:%d", aPort)
	ln, err := net.Listen("tcp", apiAddr)
	if err != nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			srv.Shutdown()
			return jsonErr(fmt.Errorf("listen api: %w", err))
		}
		apiAddr = ln.Addr().String()
	}
	api.SetAPIAddr(apiAddr)
	srv.AddSelfAddr(apiAddr)

	httpSrv := &http.Server{Handler: api.Handler()}
	go func() {
		_ = httpSrv.Serve(ln)
	}()

	rt.running = true
	rt.dataDir = dataDir
	rt.certMgr = cm
	rt.proxySrv = srv
	rt.uiSrv = api
	rt.apiServer = httpSrv
	rt.apiLn = ln
	rt.apiAddr = apiAddr
	rt.proxyAddr = proxyAddr
	rt.caPath = cm.CAPEMPath()
	rt.caHash = computeAndroidCertHash(cm.CAPEMBytes())

	return jsonOut(rt.statusLocked())
}

//export QingStopCore
func QingStopCore() *C.char {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	if rt.bridge != nil {
		_ = rt.bridge.Close()
		rt.bridge = nil
		rt.tunRunning = false
	}
	if rt.uiSrv != nil {
		rt.uiSrv.StopMCPLan()
	}
	if rt.apiServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = rt.apiServer.Shutdown(ctx)
		cancel()
		rt.apiServer = nil
		rt.apiLn = nil
	}
	if rt.proxySrv != nil {
		_ = rt.proxySrv.Shutdown()
		rt.proxySrv = nil
	}
	rt.uiSrv = nil
	rt.running = false
	return jsonOut(map[string]any{"ok": true})
}

//export QingStartTun
func QingStartTun(tunFd C.int, mtu C.int, cMode *C.char, cCollabAddr *C.char, blockQuic C.int, cDns *C.char) *C.char {
	mode := strings.TrimSpace(C.GoString(cMode))
	collabAddr := strings.TrimSpace(C.GoString(cCollabAddr))
	dnsCsv := strings.TrimSpace(C.GoString(cDns))

	rt.mu.Lock()
	defer rt.mu.Unlock()

	if rt.bridge != nil {
		_ = rt.bridge.Close()
		rt.bridge = nil
		rt.tunRunning = false
	}

	tunRW, err := tunbridge.OpenTunFD(int(tunFd))
	if err != nil {
		return jsonErr(fmt.Errorf("open tun fd: %w", err))
	}

	m := uint32(mtu)
	if m < 1280 {
		m = 1500
	}
	if mode != tunbridge.ModeCollaborative {
		mode = tunbridge.ModeStandalone
	}

	var dnsList []string
	if dnsCsv != "" {
		for _, item := range strings.Split(dnsCsv, ",") {
			if s := strings.TrimSpace(item); s != "" {
				dnsList = append(dnsList, s)
			}
		}
	}

	b, err := tunbridge.New(tunRW, tunbridge.Config{
		MTU:            m,
		Mode:           mode,
		ProxyServer:    rt.proxySrv,
		CollabAddr:     collabAddr,
		BlockQUIC:      blockQuic != 0,
		DNSUpstream:    dnsCsv,
		DNSUpstreams:   dnsList,
		ResolvePackage: queryPackageFromJNI,
		ProtectFD:      protectFDFromJNI,
		ProtectLanFD:   protectLanFDFromJNI,
	})
	if err != nil {
		return jsonErr(fmt.Errorf("start tunbridge: %w", err))
	}

	rt.bridge = b
	rt.tunRunning = true
	rt.mode = mode
	rt.collabAddr = collabAddr
	return jsonOut(rt.statusLocked())
}

//export QingStopTun
func QingStopTun() *C.char {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	if rt.bridge != nil {
		_ = rt.bridge.Close()
		rt.bridge = nil
	}
	rt.tunRunning = false
	return jsonOut(rt.statusLocked())
}

//export QingUpdateMode
func QingUpdateMode(cMode *C.char, cCollabAddr *C.char) *C.char {
	mode := strings.TrimSpace(C.GoString(cMode))
	collabAddr := strings.TrimSpace(C.GoString(cCollabAddr))
	if mode != tunbridge.ModeCollaborative {
		mode = tunbridge.ModeStandalone
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()

	rt.mode = mode
	rt.collabAddr = collabAddr
	if rt.bridge != nil {
		rt.bridge.SetMode(mode, collabAddr)
	}
	return jsonOut(rt.statusLocked())
}

//export QingUpdateNetwork
func QingUpdateNetwork(cDnsCsv *C.char) *C.char {
	dnsCsv := strings.TrimSpace(C.GoString(cDnsCsv))
	var dnsList []string
	if dnsCsv != "" {
		for _, item := range strings.Split(dnsCsv, ",") {
			if s := strings.TrimSpace(item); s != "" {
				dnsList = append(dnsList, s)
			}
		}
	}

	rt.mu.Lock()
	br := rt.bridge
	rt.mu.Unlock()
	if br != nil {
		br.NotifyNetworkChanged(dnsList)
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return jsonOut(rt.statusLocked())
}

//export QingGetStatus
func QingGetStatus() *C.char {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return jsonOut(rt.statusLocked())
}

//export QingDiscoverDesktops
func QingDiscoverDesktops(timeoutMs C.int) *C.char {
	ms := int(timeoutMs)
	if ms <= 0 {
		ms = 1200
	}
	list := tunbridge.DiscoverDesktopsWithProtect(time.Duration(ms)*time.Millisecond, protectLanFDFromJNI)
	if list == nil {
		list = []tunbridge.DiscoveredDesktop{}
	}
	return jsonOut(map[string]any{"ok": true, "desktops": list})
}

//export QingPingDesktop
func QingPingDesktop(cAddr *C.char) *C.char {
	addr := strings.TrimSpace(C.GoString(cAddr))
	dialer := tunbridge.NewProtectedDialer(3*time.Second, protectFDFromJNI, protectLanFDFromJNI, true)
	res, err := tunbridge.PingCollabWithDialer(addr, 3*time.Second, dialer)
	if err != nil {
		return jsonErr(err)
	}
	return jsonOut(map[string]any{"ok": true, "info": res})
}

//export QingPushAppInfo
func QingPushAppInfo(cAddr *C.char, cDevice *C.char, cAppsJson *C.char) *C.char {
	addr := strings.TrimSpace(C.GoString(cAddr))
	device := strings.TrimSpace(C.GoString(cDevice))
	raw := C.GoString(cAppsJson)

	var apps []tunbridge.AppInfoItem
	if err := json.Unmarshal([]byte(raw), &apps); err != nil {
		return jsonErr(fmt.Errorf("decode appsJson: %w", err))
	}

	// 若未指定目标地址，则推送至本机单体内核（让单体模式也能查到应用名和图标）
	preferLan := true
	if addr == "" {
		preferLan = false
		rt.mu.Lock()
		addr = rt.proxyAddr
		rt.mu.Unlock()
	}
	dialer := tunbridge.NewProtectedDialer(8*time.Second, protectFDFromJNI, protectLanFDFromJNI, preferLan)
	count, icons, err := tunbridge.PushAppInfoWithDialer(addr, device, apps, dialer)
	if err != nil {
		return jsonErr(err)
	}
	return jsonOut(map[string]any{"ok": true, "count": count, "icons": icons})
}

//export QingSetUpstreamProxy
func QingSetUpstreamProxy(cUpstream *C.char) *C.char {
	u := strings.TrimSpace(C.GoString(cUpstream))
	rt.mu.Lock()
	srv := rt.proxySrv
	rt.mu.Unlock()
	if srv == nil {
		return jsonErr(fmt.Errorf("core not running"))
	}
	if err := srv.SetUpstreamProxy(u); err != nil {
		return jsonErr(err)
	}
	return jsonOut(map[string]any{"ok": true, "upstream": u})
}

//export QingInstallCollabSubCA
func QingInstallCollabSubCA(cRootPEM *C.char, cSubCertPEM *C.char, cSubKeyPEM *C.char, cDesktopName *C.char) *C.char {
	rootPEM := []byte(C.GoString(cRootPEM))
	subCertPEM := []byte(C.GoString(cSubCertPEM))
	subKeyPEM := []byte(C.GoString(cSubKeyPEM))
	desktopName := strings.TrimSpace(C.GoString(cDesktopName))

	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.certMgr == nil {
		return jsonErr(fmt.Errorf("certmgr not initialized"))
	}
	if err := rt.certMgr.InstallSubCA(rootPEM, subCertPEM, subKeyPEM, desktopName); err != nil {
		return jsonErr(err)
	}
	rt.caPath = rt.certMgr.CAPEMPath()
	rt.caHash = computeAndroidCertHash(rt.certMgr.CAPEMBytes())
	return jsonOut(rt.statusLocked())
}

//export QingClearCollabSubCA
func QingClearCollabSubCA(regenerate C.int) *C.char {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.certMgr == nil {
		return jsonErr(fmt.Errorf("certmgr not initialized"))
	}
	if err := rt.certMgr.ClearSubCA(regenerate != 0); err != nil {
		return jsonErr(err)
	}
	rt.caPath = rt.certMgr.CAPEMPath()
	rt.caHash = computeAndroidCertHash(rt.certMgr.CAPEMBytes())
	return jsonOut(rt.statusLocked())
}

//export QingSetMCPLan
func QingSetMCPLan(enabled C.int, port C.int, autoEnableToken C.int) *C.char {
	rt.mu.Lock()
	api := rt.uiSrv
	rt.mu.Unlock()
	if api == nil {
		return jsonErr(fmt.Errorf("core not running"))
	}
	if enabled == 0 {
		st := api.StopMCPLan()
		return jsonOut(map[string]any{"ok": true, "lan": st})
	}
	_ = autoEnableToken
	st, err := api.StartMCPLan(int(port))
	if err != nil {
		return jsonOut(map[string]any{"ok": false, "error": err.Error(), "lan": st})
	}
	return jsonOut(map[string]any{"ok": true, "lan": st})
}

//export QingGetMCPLanStatus
func QingGetMCPLanStatus() *C.char {
	rt.mu.Lock()
	api := rt.uiSrv
	rt.mu.Unlock()
	if api == nil {
		return jsonOut(map[string]any{"ok": false, "error": "core not running"})
	}
	return jsonOut(map[string]any{"ok": true, "lan": api.MCPLanStatus()})
}

func (r *coreRuntime) statusLocked() map[string]any {
	var stats tunbridge.Stats
	if r.bridge != nil {
		stats = r.bridge.Stats()
	}
	caSource := "standalone"
	caDesktopName := ""
	caSha256 := ""
	caNotAfter := ""
	caExpired := false
	if r.certMgr != nil {
		info := r.certMgr.CAInfo()
		caSource = info.Source
		caDesktopName = info.DesktopName
		caSha256 = info.SHA256
		caNotAfter = info.NotAfter
		caExpired = info.Expired
	}
	mcpLanEnabled := false
	mcpLanPort := 19002
	if r.uiSrv != nil {
		lst := r.uiSrv.MCPLanStatus()
		mcpLanEnabled = lst.Enabled
		mcpLanPort = lst.Port
	}
	return map[string]any{
		"ok":                   true,
		"coreRunning":          r.running,
		"tunRunning":           r.tunRunning,
		"mode":                 r.mode,
		"collabAddr":           r.collabAddr,
		"apiAddr":              r.apiAddr,
		"proxyAddr":            r.proxyAddr,
		"mcpLanEnabled":        mcpLanEnabled,
		"mcpLanPort":           mcpLanPort,
		"caPath":               r.caPath,
		"caHash":               r.caHash,
		"caSource":             caSource,
		"caDesktopName":        caDesktopName,
		"caSha256":             caSha256,
		"caNotAfter":           caNotAfter,
		"caExpired":            caExpired,
		"activeConns":          stats.ActiveConns,
		"totalConns":           stats.TotalConns,
		"collabFailures":       stats.CollabTotalFailures,
		"collabConsecFailures": stats.CollabConsecFailures,
		"collabLastError":      stats.CollabLastError,
	}
}

func main() {}
