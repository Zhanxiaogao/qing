package uisrv

import (
	"qing/core/internal/i18n"
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"qing/core/internal/proxy"
	"runtime"
	"sort"
	"strings"
	"time"
)

// ---------------- 路由注册 ----------------

// registerToolRoutes 在 New 里调用一次。
func (a *Server) registerToolRoutes() {
	a.mux.HandleFunc("/api/cert/install-java", a.handleCertInstallJava)
	a.mux.HandleFunc("/api/cert/android-devices", a.handleAndroidCertDevices)
	a.mux.HandleFunc("/api/cert/p12", a.handleCertP12)
	a.mux.HandleFunc("/api/codec", a.handleCodec)
	a.mux.HandleFunc("/api/terminal/curl", a.handleTerminalCurl)
	a.mux.HandleFunc("/api/reverseproxy", a.handleReverseProxy)
	a.mux.HandleFunc("/api/ipquery", a.handleIPQuery)
	a.mux.HandleFunc("/api/open-url", a.handleOpenURL)
}

// ---------------- 证书：Java VM / p12 ----------------

// handleCertInstallJava 把根 CA 导入本机 JDK/JRE 的 cacerts。
//
// 本机 JDK/工具链探测顺序：
// 1. 环境变量 JAVA_HOME
// 2. PATH 里的 keytool
// 3. 常见安装目录
//
// 找到 keytool 后执行：
//
// keytool -importcert -noprompt -trustcacerts -alias qing-proxy-ca \
// -file <ca.pem> -keystore <cacerts> -storepass changeit
//
// cacerts 的默认口令是 changeit（JDK 出厂值）；用户改过口令的情况无法处理，
// 会把 keytool 的 stderr 原样回显，让人自己判断。
func (a *Server) handleCertInstallJava(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	if a.certMgr == nil {
		a.writeAPIError(w, r, http.StatusInternalServerError, "CERT_MGR_UNINIT", i18n.KeyCoreErrCertMgrUninit)
		return
	}
	keytool, jdkHome, err := findKeytool()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    false,
			"code": "JAVA_KEYTOOL_MISSING", "error": a.tReq(r, i18n.KeyCoreErrJavaKeytoolMissing, "err", err.Error()),
		})
		return
	}
	cacerts := filepath.Join(jdkHome, "lib", "security", "cacerts")
	if _, statErr := os.Stat(cacerts); statErr != nil {
		// 老版本 JRE 的路径是 jre/lib/security
		alt := filepath.Join(jdkHome, "jre", "lib", "security", "cacerts")
		if _, altErr := os.Stat(alt); altErr == nil {
			cacerts = alt
		}
	}
	if info, err := os.Stat(cacerts); err != nil || !info.Mode().IsRegular() {
		a.writeAPIError(w, r, http.StatusOK, "JAVA_CACERTS_MISSING", i18n.KeyCoreErrJavaCacertsMissing, "path", cacerts)
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cacerts": cacerts, "keytool": keytool})
		return
	}
	var request struct {
		Cacerts string `json:"cacerts"`
	}
	if !decodeJSONBody(w, r, 4096, &request) {
		return
	}
	if request.Cacerts != cacerts {
		a.writeAPIError(w, r, http.StatusConflict, "JAVA_CACERTS_CHANGED", i18n.KeyCoreErrJavaCacertsChanged)
		return
	}
	a.importJavaCert(w, r, keytool, jdkHome, cacerts)
}

func (a *Server) importJavaCert(w http.ResponseWriter, r *http.Request, keytool, jdkHome, cacerts string) {
	caPEM := a.certMgr.CAPEMPath()
	if _, statErr := os.Stat(caPEM); statErr != nil {
		a.writeAPIError(w, r, http.StatusOK, "JAVA_CA_MISSING", i18n.KeyCoreErrJavaCaMissing, "path", caPEM)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	check := exec.CommandContext(ctx, keytool, "-J-Duser.language=en", "-J-Duser.country=US", "-exportcert", "-alias", "qing-proxy-ca", "-keystore", cacerts, "-storepass", "changeit")
	applyHideWindow(check)
	var existing, checkErr bytes.Buffer
	check.Stdout = &existing
	check.Stderr = &checkErr
	if err := check.Run(); err == nil {
		if bytes.Equal(existing.Bytes(), a.certMgr.CADERBytes()) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": a.tReq(r, i18n.KeyCoreJavaCaInstalled, "path", cacerts)})
		} else {
			a.writeAPIError(w, r, http.StatusOK, "JAVA_ALIAS_CONFLICT", i18n.KeyCoreErrJavaAliasConflict)
		}
		return
	}
	// 先验证库及口令，避免 keytool 在目标库不存在时创建新库。
	list := exec.CommandContext(ctx, keytool, "-list", "-rfc", "-keystore", cacerts, "-storepass", "changeit")
	applyHideWindow(list)
	output, err := list.CombinedOutput()
	if err != nil {
		a.writeAPIError(w, r, http.StatusOK, "JAVA_READ_FAIL", i18n.KeyCoreErrJavaReadFail, "err", strings.TrimSpace(string(output)))
		return
	}
	for len(output) > 0 {
		block, rest := pem.Decode(output)
		if block == nil {
			break
		}
		output = rest
		if block.Type == "CERTIFICATE" && bytes.Equal(block.Bytes, a.certMgr.CADERBytes()) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": a.tReq(r, i18n.KeyCoreJavaCaInstalled, "path", cacerts)})
			return
		}
	}
	checkMessage := strings.ToLower(checkErr.String() + existing.String())
	if !strings.Contains(checkMessage, "does not exist") && !strings.Contains(checkMessage, "不存在") {
		a.writeAPIError(w, r, http.StatusOK, "JAVA_ALIAS_CHECK_FAIL", i18n.KeyCoreErrJavaAliasCheckFail, "err", strings.TrimSpace(checkErr.String()+existing.String()))
		return
	}
	cmd := exec.CommandContext(ctx, keytool,
		"-importcert", "-noprompt", "-trustcacerts",
		"-alias", "qing-proxy-ca",
		"-file", caPEM,
		"-keystore", cacerts,
		"-storepass", "changeit",
	)
	applyHideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	resp := map[string]any{
		"ok":      runErr == nil,
		"keytool": keytool,
		"cacerts": cacerts,
		"jdkHome": jdkHome,
		"stdout":  strings.TrimSpace(stdout.String()),
		"stderr":  strings.TrimSpace(stderr.String()),
	}
	if runErr != nil {
		errText := strings.ToLower(stderr.String() + stdout.String() + runErr.Error())
		if runtime.GOOS == "darwin" && (strings.Contains(errText, "permission denied") || strings.Contains(errText, "operation not permitted")) {
			resp["error"] = fmt.Sprintf("无权写入系统 Java 信任库（请用管理员权限执行）：sudo %q -importcert -noprompt -trustcacerts -alias qing-proxy-ca -file %q -keystore %q -storepass changeit", keytool, caPEM, cacerts)
		} else {
			resp["code"] = "JAVA_KEYTOOL_FAIL"
			resp["error"] = a.tReq(r, i18n.KeyCoreErrJavaKeytoolFail, "err", runErr.Error())
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	resp["message"] = "已把 qing 根证书导入 " + cacerts
	writeJSON(w, http.StatusOK, resp)
}

// handleCertP12 导出 PKCS#12 格式的根 CA。
//
// ⚠ 导出的是**只含公钥证书**的 p12（不含私钥）：用途是「装到浏览器/JVM 信任」，
// 不是「给别人当 CA 用」。私钥永远不离开 qing 的证书目录。
func (a *Server) handleCertP12(w http.ResponseWriter, r *http.Request) {
	if a.certMgr == nil {
		http.Error(w, "证书不可用", http.StatusInternalServerError)
		return
	}
	der := a.certMgr.CADERBytes()
	if len(der) == 0 {
		http.Error(w, "证书不可用", http.StatusInternalServerError)
		return
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		http.Error(w, "证书解析失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	blob, err := encodePKCS12PublicOnly(cert)
	if err != nil {
		http.Error(w, "p12 打包失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-pkcs12")
	w.Header().Set("Content-Disposition", `attachment; filename="qing-ca.p12"`)
	_, _ = w.Write(blob)
}

// findKeytool 探测本机 keytool，返回 (keytool 路径, JDK 根目录, error)。
func findKeytool() (string, string, error) {
	exe := "keytool"
	if runtime.GOOS == "windows" {
		exe = "keytool.exe"
	}
	// ① JAVA_HOME
	if home := strings.TrimSpace(os.Getenv("JAVA_HOME")); home != "" {
		p := filepath.Join(home, "bin", exe)
		if _, err := os.Stat(p); err == nil {
			return p, home, nil
		}
	}
	if runtime.GOOS == "darwin" {
		if jh, err := exec.Command("/usr/libexec/java_home").Output(); err == nil {
			home := strings.TrimSpace(string(jh))
			if home != "" {
				p := filepath.Join(home, "bin", exe)
				if _, stErr := os.Stat(p); stErr == nil {
					return p, home, nil
				}
			}
		}
	}
	// ② PATH（macOS 上 /usr/bin/keytool 是未装 JDK 时的系统占位桩，需跳过）
	if p, err := exec.LookPath("keytool"); err == nil {
		if runtime.GOOS != "darwin" || p != "/usr/bin/keytool" {
			return p, filepath.Dir(filepath.Dir(p)), nil
		}
	}
	// ③ 常见安装目录
	roots := make([]string, 0, 12)
	if runtime.GOOS == "windows" {
		for _, drv := range []string{"C", "D", "E", "F", "G", "H"} {
			for _, pf := range []string{"Program Files", "Program Files (x86)"} {
				roots = append(roots, drv+`:\`+pf+`\Java`,
					drv+`:\`+pf+`\Eclipse Adoptium`,
					drv+`:\`+pf+`\Microsoft`,
					drv+`:\`+pf+`\Amazon Corretto`,
					drv+`:\`+pf+`\Zulu`,
					drv+`:\`+pf+`\AdoptOpenJDK`)
			}
		}
	} else if runtime.GOOS == "darwin" {
		roots = []string{"/Library/Java/JavaVirtualMachines"}
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			roots = append(roots, filepath.Join(home, "Library", "Java", "JavaVirtualMachines"))
		}
		for _, hb := range []string{"/opt/homebrew/opt", "/usr/local/opt"} {
			if matches, gerr := filepath.Glob(filepath.Join(hb, "openjdk*", "libexec", "openjdk.jdk", "Contents", "Home")); gerr == nil {
				for _, m := range matches {
					p := filepath.Join(m, "bin", exe)
					if _, stErr := os.Stat(p); stErr == nil {
						return p, m, nil
					}
				}
			}
		}
	} else {
		roots = []string{"/usr/lib/jvm"}
	}
	var candidates []string
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			for _, p := range []string{
				filepath.Join(root, e.Name(), "bin", exe),
				filepath.Join(root, e.Name(), "Contents", "Home", "bin", exe),
			} {
				if _, err := os.Stat(p); err == nil {
					candidates = append(candidates, p)
				}
			}
		}
	}
	if len(candidates) > 0 {
		sort.Strings(candidates)
		p := candidates[len(candidates)-1]
		return p, filepath.Dir(filepath.Dir(p)), nil
	}
	return "", "", fmt.Errorf("未在 JAVA_HOME / PATH / 常见安装目录中找到 keytool")
}

// ---------------- 反向代理 HTTP 端点 ----------------

// handleReverseProxy 是 GET/PUT /api/reverseproxy。
func (a *Server) handleReverseProxy(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, a.srv.ReverseProxyConfig())
	case http.MethodPut, http.MethodPost:
		var in proxy.ReverseProxyConfig
		if !decodeJSONBody(w, r, 1<<20, &in) {
			return
		}
		if err := a.srv.SetReverseProxyConfig(&in); err != nil {
			// 监听失败也算「部分成功」：配置已落盘，但界面必须看到哪条起不来。
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":     false,
				"error":  err.Error(),
				"config": a.srv.ReverseProxyConfig(),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": a.srv.ReverseProxyConfig()})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
	}
}

// handleOpenURL 安全地在系统默认浏览器打开 http/https URL。
func (a *Server) handleOpenURL(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var req struct {
		URL string `json:"url"`
	}
	if !decodeJSONBody(w, r, 8192, &req) {
		return
	}
	raw := strings.TrimSpace(req.URL)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "仅支持打开 http/https URL"})
		return
	}
	if err := openExternalURL(u.String()); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
