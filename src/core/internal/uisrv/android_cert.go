package uisrv

import (
	"qing/core/internal/i18n"
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// embeddedAndroidCertModuleZip 在 embed_desktop.go / embed_android.go 中按平台定义。

const (
	androidCertModuleID                = "qing-cert-magisk"
	androidCertModuleTargetVersion     = "v1.0.0"
	androidCertModuleTargetVersionCode = 10000
	androidCertModuleDir               = "/data/adb/modules/qing-cert-magisk"
	androidCertModuleCtl               = "/data/adb/modules/qing-cert-magisk/bin/ctl.sh"
	androidCertModuleLib               = "/data/adb/modules/qing-cert-magisk/bin/lib.sh"
	androidCertModuleStoreDir          = "/data/adb/cacerts-store/certs"
)

var androidADBRun = func(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "adb", args...)
	applyHideWindow(cmd)
	if len(input) > 0 {
		cmd.Stdin = bytes.NewReader(input)
	}
	return cmd.Output()
}

func androidADB(ctx context.Context, args ...string) ([]byte, error) {
	return androidADBRun(ctx, nil, args...)
}

var (
	androidNumber       = regexp.MustCompile(`^[0-9]+$`)
	androidCertFileName = regexp.MustCompile(`^[0-9a-f]{8}\.[0-9]{1,2}$`)
)

type androidModuleCert struct {
	FileName    string `json:"fileName"`
	SubjectCN   string `json:"subjectCN"`
	NotAfter    string `json:"notAfter"`
	SHA256      string `json:"sha256"`
	IsCurrentCA bool   `json:"isCurrentCA"`
	Expired     bool   `json:"expired"`
	Stale       bool   `json:"stale"`
}

type androidCertStatus struct {
	OK                         bool                `json:"ok"`
	Status                     string              `json:"status"`
	Root                       string              `json:"root"`
	HasRoot                    bool                `json:"hasRoot"`
	RootMode                   string              `json:"rootMode"`
	RootType                   string              `json:"rootType"`
	RootFramework              string              `json:"rootFramework"`
	InstallReason              string              `json:"installReason"`
	CanInstall                 bool                `json:"canInstall"`
	DirectCanInstall           bool                `json:"directCanInstall"`
	DirectAlreadyInstalled     bool                `json:"directAlreadyInstalled"`
	DirectReason               string              `json:"directReason"`
	DirectNeedsRemount         bool                `json:"directNeedsRemount"`
	ModuleInstalled            bool                `json:"moduleInstalled"`
	ModuleState                string              `json:"moduleState"`
	ModuleVersion              string              `json:"moduleVersion"`
	ModuleVersionCode          int                 `json:"moduleVersionCode"`
	ModuleTargetVersion        string              `json:"moduleTargetVersion"`
	ModuleTargetVersionCode    int                 `json:"moduleTargetVersionCode"`
	ModuleNeedsUpgrade         bool                `json:"moduleNeedsUpgrade"`
	ModuleCanInstall           bool                `json:"moduleCanInstall"`
	ModuleReason               string              `json:"moduleReason"`
	ModuleCerts                []androidModuleCert `json:"moduleCerts"`
	CurrentCAInstalledInModule bool                `json:"currentCAInstalledInModule"`
	CurrentCertFileName        string              `json:"currentCertFileName"`
	Serial                     string              `json:"serial"`
	Transport                  string              `json:"transport"`
	Fingerprint                string              `json:"fingerprint"`
	DeviceFingerprint          string              `json:"deviceFingerprint"`
	User                       string              `json:"user"`
	Model                      string              `json:"model"`
	SDK                        string              `json:"sdk"`
	SDKInt                     int                 `json:"sdkInt"`
	Release                    string              `json:"release"`
	SystemMatch                bool                `json:"-"`
}

func shSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func androidRootShell(ctx context.Context, transport, rootMode string, input []byte, script string) ([]byte, error) {
	switch rootMode {
	case "adbd":
		return androidADBRun(ctx, input, "-t", transport, "shell", script)
	case "su":
		return androidADBRun(ctx, input, "-t", transport, "shell", "su -c "+shSingleQuote(script))
	case "su0":
		return androidADBRun(ctx, input, "-t", transport, "shell", "su 0 sh -c "+shSingleQuote(script))
	default:
		return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreAndroidNoRootPerm))
	}
}

func androidPushBytes(ctx context.Context, transport, remotePath string, data []byte) error {
	tmp, err := os.CreateTemp("", "qing-adb-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_, err = androidADB(ctx, "-t", transport, "push", tmpPath, remotePath)
	return err
}

// buildAndroidCertModuleZip 基于内嵌的 qing-cert-magisk-v1.0.0.zip 模板动态打包：
// 注入当前正在运行的 qing 根 CA（<subject_hash_old>.0）。
func buildAndroidCertModuleZip(der []byte) ([]byte, string, error) {
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreAndroidParseCaErr, "err", err))
	}
	certName := fmt.Sprintf("%08x.0", subjectHashOfName(cert.RawSubject))
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})

	zr, err := zip.NewReader(bytes.NewReader(embeddedAndroidCertModuleZip), int64(len(embeddedAndroidCertModuleZip)))
	if err != nil {
		return nil, "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreAndroidReadModZipErr, "err", err))
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	hasBuiltinDir := false
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "builtin-certs/") {
			if f.Name == "builtin-certs/" {
				hasBuiltinDir = true
			} else {
				// 跳过模板中旧的静态内置证书，替换为当前本机 CA
				continue
			}
		}
		hdr := f.FileHeader
		w, err := zw.CreateHeader(&hdr)
		if err != nil {
			_ = zw.Close()
			return nil, "", err
		}
		if !f.FileInfo().IsDir() {
			rc, err := f.Open()
			if err != nil {
				_ = zw.Close()
				return nil, "", err
			}
			_, copyErr := io.Copy(w, rc)
			_ = rc.Close()
			if copyErr != nil {
				_ = zw.Close()
				return nil, "", copyErr
			}
		}
	}
	if !hasBuiltinDir {
		dh := &zip.FileHeader{Name: "builtin-certs/", Method: zip.Store}
		dh.SetMode(os.ModeDir | 0755)
		if _, err := zw.CreateHeader(dh); err != nil {
			_ = zw.Close()
			return nil, "", err
		}
	}
	ch := &zip.FileHeader{
		Name:     "builtin-certs/" + certName,
		Method:   zip.Deflate,
		Modified: time.Now(),
	}
	ch.SetMode(0644)
	cw, err := zw.CreateHeader(ch)
	if err != nil {
		_ = zw.Close()
		return nil, "", err
	}
	if _, err := cw.Write(pemBytes); err != nil {
		_ = zw.Close()
		return nil, "", err
	}
	if err := zw.Close(); err != nil {
		return nil, "", err
	}
	return out.Bytes(), certName, nil
}

func androidReadCertDirectory(ctx context.Context, transport, dir, hash string, der []byte) (bool, error) {
	command := "[ -d " + dir + " ] && [ -r " + dir + " ] && [ -x " + dir + " ] || exit 1; i=0; while [ $i -lt 128 ]; do f=" + dir + "/" + hash + ".$i; [ -e \"$f\" ] || [ -L \"$f\" ] || break; [ -f \"$f\" ] && [ -r \"$f\" ] && cat \"$f\" || exit 1; i=$((i+1)); done; [ $i -lt 128 ]"
	data, err := androidADB(ctx, "-t", transport, "exec-out", "sh", "-c", "'"+command+"'")
	if err != nil {
		return false, err
	}
	for len(data) > 0 {
		block, rest := pem.Decode(data)
		if block == nil {
			break
		}
		data = rest
		if block.Type == "CERTIFICATE" && bytes.Equal(block.Bytes, der) {
			return true, nil
		}
	}
	return false, nil
}

// androidUSBDevices 保留用于识别纯 USB 设备（供兼容与既有单测使用）。
func androidUSBDevices(out, usbSerial string) []map[string]string {
	devices := make([]map[string]string, 0)
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[1] != "device" {
			continue
		}
		usb, model, transport := usbSerial != "" && fields[0] == usbSerial, i18n.TActive(i18n.KeyCoreAndroidUnknownModel), ""
		for _, field := range fields[2:] {
			if strings.HasPrefix(field, "usb:") {
				usb = true
			}
			if strings.HasPrefix(field, "model:") {
				model = strings.ReplaceAll(strings.TrimPrefix(field, "model:"), "_", " ")
			}
			if strings.HasPrefix(field, "transport_id:") {
				transport = strings.TrimPrefix(field, "transport_id:")
			}
		}
		if usb {
			devices = append(devices, map[string]string{"serial": fields[0], "model": model, "transport": transport, "conn": "usb"})
		}
	}
	return devices
}

// androidAllDevices 解析 adb devices -l 输出的所有已授权设备（同时兼容 USB 与无线 ADB）。
func androidAllDevices(out, usbSerial string) []map[string]string {
	devices := make([]map[string]string, 0)
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[1] != "device" {
			continue
		}
		usb := usbSerial != "" && fields[0] == usbSerial
		model, transport := i18n.TActive(i18n.KeyCoreAndroidUnknownModel), ""
		for _, field := range fields[2:] {
			if strings.HasPrefix(field, "usb:") {
				usb = true
			}
			if strings.HasPrefix(field, "model:") {
				model = strings.ReplaceAll(strings.TrimPrefix(field, "model:"), "_", " ")
			}
			if strings.HasPrefix(field, "transport_id:") {
				transport = strings.TrimPrefix(field, "transport_id:")
			}
		}
		conn := "wifi"
		if usb {
			conn = "usb"
		}
		devices = append(devices, map[string]string{
			"serial":    fields[0],
			"model":     model,
			"transport": transport,
			"conn":      conn,
		})
	}
	return devices
}

func androidDeviceList(ctx context.Context) ([]map[string]string, error) {
	out, err := androidADB(ctx, "devices", "-l")
	if err != nil {
		return nil, err
	}
	usb, _ := androidADB(ctx, "-d", "get-serialno")
	return androidAllDevices(string(out), strings.TrimSpace(string(usb))), nil
}

func androidDetectRoot(ctx context.Context, transport, adbdUID string) (hasRoot bool, rootMode, rootFramework, rootType string) {
	if adbdUID == "0" {
		hasRoot = true
		rootMode = "adbd"
	} else {
		if out, err := androidADB(ctx, "-t", transport, "shell", "su -c 'id -u'"); err == nil && strings.TrimSpace(string(out)) == "0" {
			hasRoot = true
			rootMode = "su"
		} else if out, err := androidADB(ctx, "-t", transport, "shell", "su 0 id -u"); err == nil && strings.TrimSpace(string(out)) == "0" {
			hasRoot = true
			rootMode = "su0"
		}
	}
	if !hasRoot {
		return false, "", "", i18n.TActive(i18n.KeyCoreAndroidNoRoot)
	}
	fwProbe := "if [ -d /data/adb/ksu ] || command -v ksud >/dev/null 2>&1; then echo ksu; elif [ -d /data/adb/ap ] || command -v apd >/dev/null 2>&1; then echo apatch; elif [ -d /data/adb/magisk ] || command -v magisk >/dev/null 2>&1; then echo magisk; else echo generic; fi"
	fwOut, _ := androidRootShell(ctx, transport, rootMode, nil, fwProbe)
	fw := strings.TrimSpace(string(fwOut))
	switch fw {
	case "ksu":
		return true, rootMode, "ksu", "KernelSU / SukiSU"
	case "apatch":
		return true, rootMode, "apatch", "APatch"
	case "magisk":
		return true, rootMode, "magisk", "Magisk"
	default:
		if rootMode == "adbd" {
			return true, rootMode, "adbd", "ADB Root (uid 0)"
		}
		return true, rootMode, "su", "Root (su)"
	}
}

func androidInspectModule(ctx context.Context, transport, rootMode string, currentDER []byte) (installed bool, state, ver string, verCode int, certs []androidModuleCert, currentInMod bool) {
	certs = make([]androidModuleCert, 0)
	script := `if [ -d /data/adb/modules/qing-cert-magisk ]; then
  echo "MOD_PRESENT=1"
  if [ -f /data/adb/modules/qing-cert-magisk/remove ]; then echo "MOD_STATE=removing"
  elif [ -f /data/adb/modules/qing-cert-magisk/disable ]; then echo "MOD_STATE=disabled"
  else echo "MOD_STATE=active"; fi
  if [ -f /data/adb/modules/qing-cert-magisk/module.prop ]; then
    grep -E '^(version|versionCode)=' /data/adb/modules/qing-cert-magisk/module.prop 2>/dev/null || true
  fi
else
  echo "MOD_PRESENT=0"
fi
for d in /data/adb/cacerts-store/certs /data/adb/modules/qing-cert-magisk/certs; do
  [ -d "$d" ] || continue
  for f in "$d"/*; do
    [ -f "$f" ] || continue
    n="${f##*/}"
    case "$n" in
      [0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f].[0-9]|[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f].[0-9][0-9])
        echo "===CERT_BEGIN:$n==="
        cat "$f" 2>/dev/null || true
        echo ""
        echo "===CERT_END==="
      ;;
    esac
  done
  break
done`
	out, err := androidRootShell(ctx, transport, rootMode, nil, script)
	if err != nil {
		return false, "not_installed", "", 0, certs, false
	}
	state = "not_installed"
	lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
	var curName string
	var pemBuf strings.Builder
	seen := make(map[string]struct{})
	for _, line := range lines {
		if strings.HasPrefix(line, "===CERT_BEGIN:") && strings.HasSuffix(line, "===") {
			curName = strings.TrimSuffix(strings.TrimPrefix(line, "===CERT_BEGIN:"), "===")
			pemBuf.Reset()
			continue
		}
		if line == "===CERT_END===" {
			if curName != "" {
				if _, dup := seen[curName]; !dup {
					seen[curName] = struct{}{}
					mc := parseAndroidModuleCert(curName, []byte(pemBuf.String()), currentDER)
					if mc.IsCurrentCA {
						currentInMod = true
					}
					certs = append(certs, mc)
				}
			}
			curName = ""
			pemBuf.Reset()
			continue
		}
		if curName != "" {
			pemBuf.WriteString(line)
			pemBuf.WriteByte('\n')
			continue
		}
		line = strings.TrimSpace(line)
		switch {
		case line == "MOD_PRESENT=1":
			installed = true
		case strings.HasPrefix(line, "MOD_STATE="):
			state = strings.TrimPrefix(line, "MOD_STATE=")
		case strings.HasPrefix(line, "version="):
			ver = strings.TrimPrefix(line, "version=")
		case strings.HasPrefix(line, "versionCode="):
			if n, err := strconv.Atoi(strings.TrimPrefix(line, "versionCode=")); err == nil {
				verCode = n
			}
		}
	}
	sort.Slice(certs, func(i, j int) bool {
		if certs[i].IsCurrentCA != certs[j].IsCurrentCA {
			return certs[i].IsCurrentCA
		}
		return certs[i].FileName < certs[j].FileName
	})
	return installed, state, ver, verCode, certs, currentInMod
}

func parseAndroidModuleCert(fileName string, pemBytes, currentDER []byte) androidModuleCert {
	mc := androidModuleCert{FileName: fileName, SubjectCN: i18n.TActive(i18n.KeyCoreAndroidUnknownCert)}
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "CERTIFICATE" {
		return mc
	}
	sum := sha256.Sum256(block.Bytes)
	mc.SHA256 = strings.ToUpper(hex.EncodeToString(sum[:]))
	mc.IsCurrentCA = len(currentDER) > 0 && bytes.Equal(block.Bytes, currentDER)
	if parsed, err := x509.ParseCertificate(block.Bytes); err == nil {
		cn := strings.TrimSpace(parsed.Subject.CommonName)
		if cn == "" && len(parsed.Subject.Organization) > 0 {
			cn = strings.TrimSpace(parsed.Subject.Organization[0])
		}
		if cn == "" {
			cn = strings.TrimSpace(parsed.Subject.String())
		}
		if cn != "" {
			mc.SubjectCN = cn
		}
		mc.NotAfter = parsed.NotAfter.Format("2006-01-02")
		mc.Expired = time.Now().After(parsed.NotAfter)
		isQing := strings.Contains(strings.ToLower(mc.SubjectCN), "qing")
		mc.Stale = mc.Expired || (isQing && !mc.IsCurrentCA)
	}
	return mc
}

func (a *Server) androidInspect(ctx context.Context, serial string) androidCertStatus {
	t := func(key string, args ...any) string { return i18n.T(a.EffectiveLocale(), key, args...) }
	checkFailed := t(i18n.KeyCoreAndroidCheckFailed)
	s := androidCertStatus{
		OK:                      true,
		Serial:                  serial,
		Status:                  t(i18n.KeyCoreAndroidStatusUnknown),
		InstallReason:           checkFailed,
		DirectReason:            checkFailed,
		ModuleReason:            checkFailed,
		ModuleState:             "not_installed",
		ModuleTargetVersion:     androidCertModuleTargetVersion,
		ModuleTargetVersionCode: androidCertModuleTargetVersionCode,
		ModuleCerts:             make([]androidModuleCert, 0),
	}
	if a.certMgr == nil {
		s.InstallReason = t(i18n.KeyCoreErrCertMgrUninit)
		s.DirectReason = s.InstallReason
		s.ModuleReason = s.InstallReason
		return s
	}
	der := a.certMgr.CADERBytes()
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		s.InstallReason = t(i18n.KeyCoreAndroidCannotReadCa)
		s.DirectReason = s.InstallReason
		s.ModuleReason = s.InstallReason
		return s
	}
	hash := sha256.Sum256(der)
	s.Fingerprint = strings.ToUpper(hex.EncodeToString(hash[:]))
	hashName := fmt.Sprintf("%08x", subjectHashOfName(cert.RawSubject))
	s.CurrentCertFileName = hashName + ".0"

	devices, err := androidDeviceList(ctx)
	if err != nil {
		s.InstallReason = t(i18n.KeyCoreAndroidAdbNotFound)
		s.DirectReason = s.InstallReason
		s.ModuleReason = s.InstallReason
		return s
	}
	for _, d := range devices {
		if d["serial"] == serial {
			if s.Transport != "" {
				s.InstallReason = t(i18n.KeyCoreAndroidDupDevice)
				s.DirectReason = s.InstallReason
				s.ModuleReason = s.InstallReason
				return s
			}
			s.Transport = d["transport"]
			s.Model = d["model"]
		}
	}
	if !androidNumber.MatchString(s.Transport) {
		s.InstallReason = t(i18n.KeyCoreAndroidNotConnected)
		s.DirectReason = s.InstallReason
		s.ModuleReason = s.InstallReason
		return s
	}
	run := func(command string) (string, error) {
		out, e := androidADB(ctx, "-t", s.Transport, "shell", command)
		return strings.TrimSpace(string(out)), e
	}
	props, err := run("getprop ro.build.version.sdk; getprop ro.build.type; getprop ro.product.brand; getprop ro.build.fingerprint; id -u; am get-current-user")
	p := strings.Split(strings.ReplaceAll(props, "\r\n", "\n"), "\n")
	if err != nil || len(p) < 6 {
		s.InstallReason = t(i18n.KeyCoreAndroidSysinfoFail)
		s.DirectReason = s.InstallReason
		s.ModuleReason = s.InstallReason
		return s
	}
	for i := range p {
		p[i] = strings.TrimSpace(p[i])
	}
	s.SDK = p[0]
	s.SDKInt, _ = strconv.Atoi(p[0])
	s.DeviceFingerprint = p[3]
	s.Release, _ = run("getprop ro.build.version.release")
	if androidNumber.MatchString(p[5]) {
		s.User = p[5]
	} else {
		s.User = "0"
	}

	// 探测 Root（兼容 adb root 与真机 Magisk / KernelSU / SukiSU / APatch 的 su 提权）
	s.HasRoot, s.RootMode, s.RootFramework, s.RootType = androidDetectRoot(ctx, s.Transport, p[4])
	if s.HasRoot {
		s.Root = t(i18n.KeyCoreAndroidRootGranted, "type", s.RootType)
	} else if androidNumber.MatchString(p[4]) {
		s.Root = t(i18n.KeyCoreAndroidRootDeniedUid, "uid", p[4])
	} else {
		s.Root = t(i18n.KeyCoreAndroidRootUnknown)
	}

	systemFound, systemErr := androidReadCertDirectory(ctx, s.Transport, "/system/etc/security/cacerts", hashName, der)
	apexFound, apexErr := androidReadCertDirectory(ctx, s.Transport, "/apex/com.android.conscrypt/cacerts", hashName, der)
	s.SystemMatch = systemFound
	switch {
	case systemFound || apexFound:
		s.Status = t(i18n.KeyCoreAndroidStatusHasCa)
	case systemErr != nil && apexErr != nil:
		s.Status = t(i18n.KeyCoreAndroidStatusCantReadDirs)
	case systemErr != nil || apexErr != nil:
		s.Status = t(i18n.KeyCoreAndroidStatusPartialMissing)
	default:
		s.Status = t(i18n.KeyCoreAndroidStatusMissingCa)
	}

	// 未获取 Root 权限：两种方式均不可安装
	if !s.HasRoot {
		s.DirectReason = t(i18n.KeyCoreAndroidReasonNoRoot)
		s.ModuleReason = s.DirectReason
		s.InstallReason = s.DirectReason
		return s
	}

	// Android 版本基线检查（8.0 / API 26 及以上）
	if s.SDKInt < 26 {
		msg := t(i18n.KeyCoreAndroidReasonMinSdk)
		s.DirectReason = msg
		s.ModuleReason = msg
		s.InstallReason = msg
		return s
	}

	// 方式二：证书模块状态检查（支持 Android 8–17 / API 26–37）
	s.ModuleInstalled, s.ModuleState, s.ModuleVersion, s.ModuleVersionCode, s.ModuleCerts, s.CurrentCAInstalledInModule =
		androidInspectModule(ctx, s.Transport, s.RootMode, der)
	if s.ModuleInstalled && s.ModuleVersionCode > 0 && s.ModuleVersionCode < androidCertModuleTargetVersionCode {
		s.ModuleNeedsUpgrade = true
	}
	s.ModuleCanInstall = true
	s.ModuleReason = ""

	// 方式一：直写系统分区检查
	if s.SDKInt >= 34 {
		s.DirectCanInstall = false
		s.DirectReason = t(i18n.KeyCoreAndroidReasonApexReadonly)
	} else if !androidNumber.MatchString(p[5]) {
		s.DirectCanInstall = false
		s.DirectReason = t(i18n.KeyCoreAndroidReasonNoUser)
	} else if systemErr != nil {
		s.DirectCanInstall = false
		s.DirectReason = t(i18n.KeyCoreAndroidReasonCantReadCacerts)
	} else {
		name := s.CurrentCertFileName
		path := "/system/etc/security/cacerts/" + name
		removed := "/data/misc/user/" + s.User + "/cacerts-removed/" + name
		userDir := "/data/misc/user/" + s.User
		probe := "if [ ! -d /system/etc/security/cacerts ] || [ ! -r /system/etc/security/cacerts ] || [ ! -d " + userDir + " ] || [ ! -r " + userDir + " ] || [ ! -x " + userDir + " ] || { [ -e " + userDir + "/cacerts-removed ] && [ ! -r " + userDir + "/cacerts-removed ]; }; then echo unknown; elif [ -e " + removed + " ] || [ -L " + removed + " ]; then echo removed; elif [ -e " + path + " ] || [ -L " + path + " ]; then echo occupied; elif [ ! -w /system/etc/security/cacerts ]; then echo readonly; else echo ready; fi"
		stateBytes, perr := androidRootShell(ctx, s.Transport, s.RootMode, nil, probe)
		state := strings.TrimSpace(string(stateBytes))
		if perr != nil {
			s.DirectCanInstall = false
			s.DirectReason = t(i18n.KeyCoreAndroidReasonCantCheckCacerts)
		} else {
			switch state {
			case "removed":
				s.Status = t(i18n.KeyCoreAndroidStatusRemoved)
				s.DirectCanInstall = false
				s.DirectReason = t(i18n.KeyCoreAndroidReasonRemoved)
			case "readonly":
				if systemFound {
					s.DirectCanInstall = false
					s.DirectAlreadyInstalled = true
					s.DirectReason = t(i18n.KeyCoreAndroidReasonAlreadyInstalled)
				} else {
					s.DirectCanInstall = true
					s.DirectNeedsRemount = true
					s.DirectReason = t(i18n.KeyCoreAndroidReasonReadonlyRemount)
				}
			case "occupied":
				s.DirectCanInstall = false
				if systemFound {
					s.DirectAlreadyInstalled = true
					s.DirectReason = t(i18n.KeyCoreAndroidReasonAlreadyInstalled)
				} else {
					s.DirectReason = t(i18n.KeyCoreAndroidReasonOccupied)
				}
			case "ready":
				if systemFound {
					s.DirectCanInstall = false
					s.DirectAlreadyInstalled = true
					s.DirectReason = t(i18n.KeyCoreAndroidReasonAlreadyInstalled)
				} else {
					s.DirectCanInstall = true
					s.DirectReason = ""
				}
			default:
				s.DirectCanInstall = false
				s.DirectReason = t(i18n.KeyCoreAndroidReasonUnknownCacerts)
			}
		}
	}

	// 向后兼容旧字段 CanInstall / InstallReason（反映直写模式能力）
	s.CanInstall = s.DirectCanInstall && !s.DirectNeedsRemount
	s.InstallReason = s.DirectReason
	return s
}

func androidInstallModuleZip(ctx context.Context, transport, rootMode, rootFramework string, zipBytes []byte) (manualFallback bool, output string, err error) {
	const remoteTmp = "/data/local/tmp/qing-cert-module.zip"
	if err := androidPushBytes(ctx, transport, remoteTmp, zipBytes); err != nil {
		return false, "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreAndroidPushModFail, "err", err))
	}
	defer func() {
		_, _ = androidRootShell(ctx, transport, rootMode, nil, "rm -f "+remoteTmp)
	}()

	var cmd string
	switch rootFramework {
	case "magisk":
		cmd = `if command -v magisk >/dev/null 2>&1; then magisk --install-module ` + remoteTmp + `; elif command -v ksud >/dev/null 2>&1; then ksud module install ` + remoteTmp + `; elif command -v apd >/dev/null 2>&1; then apd module install ` + remoteTmp + `; else echo "__NO_CLI__"; exit 127; fi`
	case "ksu":
		cmd = `if command -v ksud >/dev/null 2>&1; then ksud module install ` + remoteTmp + `; elif [ -x /data/adb/ksud ]; then /data/adb/ksud module install ` + remoteTmp + `; elif command -v magisk >/dev/null 2>&1; then magisk --install-module ` + remoteTmp + `; else echo "__NO_CLI__"; exit 127; fi`
	case "apatch":
		cmd = `if command -v apd >/dev/null 2>&1; then apd module install ` + remoteTmp + `; elif [ -x /data/adb/apd ]; then /data/adb/apd module install ` + remoteTmp + `; elif command -v magisk >/dev/null 2>&1; then magisk --install-module ` + remoteTmp + `; else echo "__NO_CLI__"; exit 127; fi`
	default:
		cmd = `if command -v magisk >/dev/null 2>&1; then magisk --install-module ` + remoteTmp + `; elif command -v ksud >/dev/null 2>&1; then ksud module install ` + remoteTmp + `; elif [ -x /data/adb/ksud ]; then /data/adb/ksud module install ` + remoteTmp + `; elif command -v apd >/dev/null 2>&1; then apd module install ` + remoteTmp + `; elif [ -x /data/adb/apd ]; then /data/adb/apd module install ` + remoteTmp + `; else echo "__NO_CLI__"; exit 127; fi`
	}
	out, runErr := androidRootShell(ctx, transport, rootMode, nil, cmd)
	outStr := strings.TrimSpace(string(out))
	if runErr != nil {
		if strings.Contains(outStr, "__NO_CLI__") {
			// 未找到 Root 管理器命令行：退化为推送至手机 Download 目录供用户手动刷入
			_, _ = androidRootShell(ctx, transport, rootMode, nil, "mkdir -p /sdcard/Download && cp -f "+remoteTmp+" /sdcard/Download/qing-cert-module.zip")
			return true, outStr, nil
		}
		return false, outStr, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreAndroidFlashModFail, "out", outStr))
	}
	return false, outStr, nil
}

func androidValidateCertNames(names []string) error {
	for _, n := range names {
		if !androidCertFileName.MatchString(n) {
			return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreAndroidBadCertName, "name", n))
		}
	}
	return nil
}

func (a *Server) handleAndroidCertDevices(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if r.Method == http.MethodGet {
		serial := r.URL.Query().Get("serial")
		if serial == "" {
			devices, err := androidDeviceList(ctx)
			if err != nil {
				writeJSON(w, 200, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrAdbUnavailable)})
				return
			}
			writeJSON(w, 200, map[string]any{"ok": true, "devices": devices, "usbNote": a.tReq(r, i18n.KeyCoreAndroidUsbNote)})
			return
		}
		writeJSON(w, 200, a.androidInspect(ctx, serial))
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		Serial            string   `json:"serial"`
		Transport         string   `json:"transport"`
		Fingerprint       string   `json:"fingerprint"`
		DeviceFingerprint string   `json:"deviceFingerprint"`
		User              string   `json:"user"`
		Mode              string   `json:"mode"`
		Action            string   `json:"action"`
		DeleteNames       []string `json:"deleteNames"`
		ForceReinstall    bool     `json:"forceReinstall"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req) != nil || req.Serial == "" || !androidNumber.MatchString(req.Transport) {
		writeJSON(w, 400, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrInvalidParams)})
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "direct"
	}

	// 方式二：证书模块相关操作
	if mode == "module" {
		a.handleAndroidCertModuleAction(ctx, w, r, req.Serial, req.Transport, req.Fingerprint, req.DeviceFingerprint, req.Action, req.DeleteNames, req.ForceReinstall)
		return
	}

	// 方式一：直写系统分区
	if !androidNumber.MatchString(req.User) || req.Fingerprint == "" || req.DeviceFingerprint == "" {
		writeJSON(w, 400, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrInvalidInstallReq)})
		return
	}
	s := a.androidInspect(ctx, req.Serial)
	if !s.DirectCanInstall || s.Transport != req.Transport || s.Fingerprint != req.Fingerprint || s.DeviceFingerprint != req.DeviceFingerprint || s.User != req.User {
		writeJSON(w, 409, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrDirectCondUnmet, "reason", s.DirectReason)})
		return
	}
	der := a.certMgr.CADERBytes()
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		writeJSON(w, 409, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrCaChanged)})
		return
	}
	h := sha256.Sum256(der)
	if strings.ToUpper(hex.EncodeToString(h[:])) != req.Fingerprint {
		writeJSON(w, 409, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrCaChanged)})
		return
	}
	if s.DirectNeedsRemount {
		remountCmd := "mount -o rw,remount /system 2>/dev/null || mount -o rw,remount / 2>/dev/null; [ -w /system/etc/security/cacerts ]"
		if _, rerr := androidRootShell(ctx, req.Transport, s.RootMode, nil, remountCmd); rerr != nil {
			writeJSON(w, 409, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrSysCertRo)})
			return
		}
	}
	name := fmt.Sprintf("%08x.0", subjectHashOfName(cert.RawSubject))
	path := "/system/etc/security/cacerts/" + name
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if s.RootMode == "adbd" {
		cmd := "u=$(am get-current-user); [ \"$u\" = " + req.User + " ] && [ \"$(id -u)\" = 0 ] && [ -w /system/etc/security/cacerts ] && [ -d /data/misc/user/$u ] && [ -r /data/misc/user/$u ] && [ -x /data/misc/user/$u ] && { [ ! -e /data/misc/user/$u/cacerts-removed ] || [ -r /data/misc/user/$u/cacerts-removed ]; } && [ ! -e /data/misc/user/$u/cacerts-removed/" + name + " ] && [ ! -L /data/misc/user/$u/cacerts-removed/" + name + " ] || exit 1; umask 022; d=$(mktemp -d /system/etc/security/cacerts/.qing-XXXXXXXX) || exit 1; trap 'rm -f \"$d/cert\"; rmdir \"$d\"' EXIT; cat > \"$d/cert\" && ln \"$d/cert\" " + path + " && chmod 644 " + path + " && (chcon u:object_r:system_file:s0 " + path + " 2>/dev/null || true)"
		_, err = androidADBRun(ctx, pemBytes, "-t", req.Transport, "shell", cmd)
	} else {
		const remotePem = "/data/local/tmp/qing-direct-ca.pem"
		if err = androidPushBytes(ctx, req.Transport, remotePem, pemBytes); err == nil {
			cmd := "[ -w /system/etc/security/cacerts ] && [ ! -e " + path + " ] && cp " + remotePem + " " + path + " && chmod 644 " + path + " && (chcon u:object_r:system_file:s0 " + path + " 2>/dev/null || true); rc=$?; rm -f " + remotePem + "; exit $rc"
			_, err = androidRootShell(ctx, req.Transport, s.RootMode, nil, cmd)
		}
	}
	if err != nil {
		writeJSON(w, 409, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrCaWriteFail)})
		return
	}
	check := a.androidInspect(ctx, req.Serial)
	if check.Transport != req.Transport || check.Fingerprint != req.Fingerprint || check.DeviceFingerprint != req.DeviceFingerprint || !check.SystemMatch {
		writeJSON(w, 500, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrCaVerifyFail)})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":      true,
		"status":  a.tReq(r, i18n.KeyCoreAndroidDirectInstalled),
		"inspect": check,
	})
}

func (a *Server) handleAndroidCertModuleAction(ctx context.Context, w http.ResponseWriter, r *http.Request, serial, transport, fingerprint, deviceFingerprint, action string, deleteNames []string, forceReinstall bool) {
	action = strings.ToLower(strings.TrimSpace(action))
	if action == "" {
		action = "install"
	}
	s := a.androidInspect(ctx, serial)
	if s.Transport != transport {
		writeJSON(w, 409, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrDeviceChanged)})
		return
	}
	if action == "reboot" {
		if _, err := androidADB(ctx, "-t", transport, "reboot"); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrRebootFail, "err", err.Error())})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "status": a.tReq(r, i18n.KeyCoreAndroidRebootSent)})
		return
	}
	if !s.ModuleCanInstall {
		writeJSON(w, 409, map[string]any{"ok": false, "error": s.ModuleReason})
		return
	}
	if fingerprint != "" && s.Fingerprint != fingerprint {
		writeJSON(w, 409, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrLocalCaChanged)})
		return
	}
	if deviceFingerprint != "" && s.DeviceFingerprint != deviceFingerprint {
		writeJSON(w, 409, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrDeviceStateChanged)})
		return
	}
	if err := androidValidateCertNames(deleteNames); err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	der := a.certMgr.CADERBytes()
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrParseLocalCaFail)})
		return
	}
	hash8 := fmt.Sprintf("%08x", subjectHashOfName(cert.RawSubject))
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})

	// 若设备已安装含旧版 flock/exec 9> 缺陷的 lib.sh，先静默热修补脚本（免重启修复 Android mksh 报错）
	hotPatchModuleScripts := func() {
		if len(embeddedAndroidCertModuleZip) == 0 {
			return
		}
		if _, err := androidRootShell(ctx, transport, s.RootMode, nil,
			fmt.Sprintf("[ -f %s ] && grep -qE 'exec 9>|flock -n' %s", androidCertModuleLib, androidCertModuleLib)); err != nil {
			return
		}
		zr, err := zip.NewReader(bytes.NewReader(embeddedAndroidCertModuleZip), int64(len(embeddedAndroidCertModuleZip)))
		if err != nil {
			return
		}
		targets := map[string][2]string{
			"bin/lib.sh":      {androidCertModuleDir + "/bin/lib.sh", "644"},
			"bin/ctl.sh":      {androidCertModuleDir + "/bin/ctl.sh", "755"},
			"post-fs-data.sh": {androidCertModuleDir + "/post-fs-data.sh", "755"},
		}
		if s.ModuleVersionCode >= 10023 {
			targets["module.prop"] = [2]string{androidCertModuleDir + "/module.prop", "644"}
		}
		for _, f := range zr.File {
			dst, ok := targets[f.Name]
			if !ok {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil || len(data) == 0 {
				continue
			}
			tmpRemote := "/data/local/tmp/qing-hp-" + strings.ReplaceAll(f.Name, "/", "_")
			if err := androidPushBytes(ctx, transport, tmpRemote, data); err != nil {
				continue
			}
			cmd := fmt.Sprintf("cp -f %s %s && chmod %s %s; rm -f %s /data/adb/cacerts-store/state/.lock",
				tmpRemote, dst[0], dst[1], dst[0], tmpRemote)
			_, _ = androidRootShell(ctx, transport, s.RootMode, nil, cmd)
		}
	}

	rmCerts := func(names []string) (int, error) {
		hotPatchModuleScripts()
		removed := 0
		for _, n := range names {
			cmd := fmt.Sprintf("if [ -x %s ]; then sh %s rm %s; else rm -f %s/%s; fi",
				androidCertModuleCtl, androidCertModuleCtl, n, androidCertModuleStoreDir, n)
			if out, err := androidRootShell(ctx, transport, s.RootMode, nil, cmd); err != nil {
				return removed, fmt.Errorf("%s", a.tReq(r, i18n.KeyCoreAndroidRmCertFail, "name", n, "out", strings.TrimSpace(string(out))))
			}
			removed++
		}
		return removed, nil
	}

	putCurrentCA := func() error {
		hotPatchModuleScripts()
		const remotePem = "/data/local/tmp/qing-mod-ca.pem"
		if err := androidPushBytes(ctx, transport, remotePem, pemBytes); err != nil {
			return fmt.Errorf("%s", a.tReq(r, i18n.KeyCoreAndroidPushCertFail, "err", err))
		}
		cmd := fmt.Sprintf("if [ -x %s ]; then sh %s put %s %s; rc=$?; else mkdir -p %s && cp -f %s %s/%s.0 && chmod 644 %s/%s.0; rc=$?; fi; rm -f %s; exit $rc",
			androidCertModuleCtl, androidCertModuleCtl, hash8, remotePem,
			androidCertModuleStoreDir, remotePem, androidCertModuleStoreDir, hash8,
			androidCertModuleStoreDir, hash8, remotePem)
		out, err := androidRootShell(ctx, transport, s.RootMode, nil, cmd)
		if err != nil {
			return fmt.Errorf("%s", a.tReq(r, i18n.KeyCoreAndroidWriteModCertFail, "out", strings.TrimSpace(string(out))))
		}
		return nil
	}

	switch action {
	case "delete_certs":
		if !s.ModuleInstalled {
			writeJSON(w, 409, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrModNotInstalled)})
			return
		}
		if len(deleteNames) == 0 {
			writeJSON(w, 400, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrModPickDel)})
			return
		}
		removed, err := rmCerts(deleteNames)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		check := a.androidInspect(ctx, serial)
		writeJSON(w, 200, map[string]any{
			"ok":          true,
			"needsReboot": false,
			"status":      a.tReq(r, i18n.KeyCoreAndroidModDeletedN, "n", removed),
			"inspect":     check,
		})
		return

	case "install":
		zipBytes, certName, err := buildAndroidCertModuleZip(der)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		manual, _, err := androidInstallModuleZip(ctx, transport, s.RootMode, s.RootFramework, zipBytes)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		check := a.androidInspect(ctx, serial)
		if manual {
			writeJSON(w, 200, map[string]any{
				"ok":             true,
				"manualFallback": true,
				"needsReboot":    true,
				"status":         a.tReq(r, i18n.KeyCoreAndroidModManualInstall, "cert", certName),
				"inspect":        check,
			})
			return
		}
		writeJSON(w, 200, map[string]any{
			"ok":          true,
			"needsReboot": true,
			"status":      a.tReq(r, i18n.KeyCoreAndroidModInstalled, "ver", androidCertModuleTargetVersion, "cert", certName),
			"inspect":     check,
		})
		return

	case "add":
		if !s.ModuleInstalled {
			writeJSON(w, 409, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrModFirstInstall)})
			return
		}
		delSet := make(map[string]struct{}, len(deleteNames))
		for _, n := range deleteNames {
			delSet[n] = struct{}{}
		}
		removed := 0
		if len(deleteNames) > 0 {
			var err error
			removed, err = rmCerts(deleteNames)
			if err != nil {
				writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
		stillHasCurrent := false
		for _, c := range s.ModuleCerts {
			if _, deleted := delSet[c.FileName]; deleted {
				continue
			}
			if c.IsCurrentCA {
				stillHasCurrent = true
				break
			}
		}
		added := false
		if !stillHasCurrent {
			if err := putCurrentCA(); err != nil {
				writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			added = true
		}
		check := a.androidInspect(ctx, serial)
		var msg string
		switch {
		case added && removed > 0:
			msg = a.tReq(r, i18n.KeyCoreAndroidModAddedAndRemoved, "n", removed)
		case added:
			msg = a.tReq(r, i18n.KeyCoreAndroidModAdded)
		case removed > 0:
			msg = a.tReq(r, i18n.KeyCoreAndroidModAlreadyAndRemoved, "n", removed)
		default:
			msg = a.tReq(r, i18n.KeyCoreAndroidModAlreadyExists)
		}
		writeJSON(w, 200, map[string]any{
			"ok":          true,
			"needsReboot": false,
			"status":      msg,
			"inspect":     check,
		})
		return

	case "overwrite":
		if !s.ModuleInstalled {
			writeJSON(w, 409, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrModFirstInstall)})
			return
		}
		// 收集并清空其他旧证书
		var toClear []string
		for _, c := range s.ModuleCerts {
			if !c.IsCurrentCA || s.ModuleNeedsUpgrade || forceReinstall {
				toClear = append(toClear, c.FileName)
			}
		}
		if len(toClear) > 0 {
			if _, err := rmCerts(toClear); err != nil {
				writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
		// 若模块版本落后或要求强制重刷，同时升级刷入模块包
		if s.ModuleNeedsUpgrade || forceReinstall {
			zipBytes, certName, err := buildAndroidCertModuleZip(der)
			if err != nil {
				writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			manual, _, err := androidInstallModuleZip(ctx, transport, s.RootMode, s.RootFramework, zipBytes)
			if err != nil {
				writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			check := a.androidInspect(ctx, serial)
			if manual {
				writeJSON(w, 200, map[string]any{
					"ok":             true,
					"manualFallback": true,
					"needsReboot":    true,
					"status":         a.tReq(r, i18n.KeyCoreAndroidModOverwriteManual),
					"inspect":        check,
				})
				return
			}
			writeJSON(w, 200, map[string]any{
				"ok":          true,
				"needsReboot": true,
				"status":      a.tReq(r, i18n.KeyCoreAndroidModOverwriteUpgraded, "ver", androidCertModuleTargetVersion, "cert", certName),
				"inspect":     check,
			})
			return
		}
		if !s.CurrentCAInstalledInModule {
			if err := putCurrentCA(); err != nil {
				writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		} else {
			_, _ = androidRootShell(ctx, transport, s.RootMode, nil, "if [ -x "+androidCertModuleCtl+" ]; then sh "+androidCertModuleCtl+" apply; fi")
		}
		check := a.androidInspect(ctx, serial)
		writeJSON(w, 200, map[string]any{
			"ok":          true,
			"needsReboot": false,
			"status":      a.tReq(r, i18n.KeyCoreAndroidModOverwritten),
			"inspect":     check,
		})
		return

	default:
		writeJSON(w, 400, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrModBadAction, "action", action)})
	}
}
