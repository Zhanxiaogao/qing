package uisrv

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"qing/core/internal/i18n"
)

func TestAndroidInstallRejectsInvalidRequest(t *testing.T) {
	s := newTestServerWithProxy(t)
	w := httptest.NewRecorder()
	s.handleAndroidCertDevices(w, httptest.NewRequest(http.MethodPost, "/api/cert/android-devices", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid install request: got %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestAndroidReadOnlyUnsupportedDevice(t *testing.T) {
	s := newTestServerWithProxy(t)
	old := androidADBRun
	t.Cleanup(func() { androidADBRun = old })
	androidADBRun = func(_ context.Context, _ []byte, args ...string) ([]byte, error) {
		cmd := strings.Join(args, " ")
		switch {
		case cmd == "devices -l":
			return []byte("ABC device usb:1-2 model:PLU110 transport_id:12\n"), nil
		case cmd == "-d get-serialno":
			return []byte("ABC\n"), nil
		case strings.Contains(cmd, "getprop ro.build.version.sdk;"):
			return []byte("36\nuser\nOnePlus\ndevice/build\n2000\n0\n"), nil
		default:
			return nil, fmt.Errorf("unreadable")
		}
	}
	got := s.androidInspect(context.Background(), "ABC")
	wantRoot := i18n.T(s.EffectiveLocale(), i18n.KeyCoreAndroidRootDeniedUid, "uid", "2000")
	wantStatus := i18n.T(s.EffectiveLocale(), i18n.KeyCoreAndroidStatusCantReadDirs)
	if got.Root != wantRoot || got.Status != wantStatus || got.HasRoot {
		t.Fatalf("missing read-only result: %+v", got)
	}
}

func TestAndroidReadOnlyCertificateSlots(t *testing.T) {
	s := newTestServerWithProxy(t)
	old := androidADBRun
	t.Cleanup(func() { androidADBRun = old })
	match := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.certMgr.CADERBytes()})
	state := "slot1"
	androidADBRun = func(_ context.Context, _ []byte, args ...string) ([]byte, error) {
		cmd := strings.Join(args, " ")
		switch {
		case cmd == "devices -l":
			return []byte("ABC device usb:1-2 model:PLU110 transport_id:12\n"), nil
		case cmd == "-d get-serialno":
			return []byte("ABC\n"), nil
		case strings.Contains(cmd, "getprop ro.build.version.sdk;"):
			return []byte("36\nuser\nOnePlus\ndevice/build\n2000\n0\n"), nil
		case strings.Contains(cmd, "getprop ro.build.version.release"):
			return []byte("16\n"), nil
		case strings.Contains(cmd, "exec-out sh -c"):
			if state == "failure" {
				return nil, fmt.Errorf("unreadable")
			}
			if state == "slot1" && strings.Contains(cmd, "/apex/") {
				return append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("different")}), match...), nil
			}
			return nil, nil
		default:
			return nil, fmt.Errorf("unexpected: %s", cmd)
		}
	}
	loc := s.EffectiveLocale()
	wantNoRoot := i18n.T(loc, i18n.KeyCoreAndroidRootDeniedUid, "uid", "2000")
	for _, tt := range []struct{ state, want string }{
		{"slot1", i18n.T(loc, i18n.KeyCoreAndroidStatusHasCa)},
		{"empty", i18n.T(loc, i18n.KeyCoreAndroidStatusMissingCa)},
		{"failure", i18n.T(loc, i18n.KeyCoreAndroidStatusCantReadDirs)},
	} {
		t.Run(tt.state, func(t *testing.T) {
			state = tt.state
			got := s.androidInspect(context.Background(), "ABC")
			if got.Status != tt.want || got.Root != wantNoRoot || got.CanInstall || got.DirectCanInstall || got.ModuleCanInstall || got.Model != "PLU110" || got.SDK != "36" || got.Release != "16" {
				t.Fatalf("status: %+v", got)
			}
		})
	}
}

func TestAndroidInstallFakeADB(t *testing.T) {
	s := newTestServerWithProxy(t)
	old := androidADBRun
	t.Cleanup(func() { androidADBRun = old })
	state, sdk, uid, transport, user := "ready", "33", "0", "12", "0"
	var installed []byte
	writes := 0
	androidADBRun = func(_ context.Context, input []byte, args ...string) ([]byte, error) {
		cmd := strings.Join(args, " ")
		switch {
		case cmd == "devices -l":
			return []byte("List of devices attached\nABC device usb:1-2 model:Test transport_id:" + transport + "\n"), nil
		case cmd == "-d get-serialno":
			return []byte("ABC\n"), nil
		case strings.Contains(cmd, "getprop ro.build.version.sdk;"):
			return []byte(sdk + "\nuserdebug\ngeneric\ngeneric/test/test:13/test/test:userdebug/test-keys\n" + uid + "\n" + user + "\n"), nil
		case strings.Contains(cmd, "su -c") || strings.Contains(cmd, "su 0"):
			return nil, fmt.Errorf("no su")
		case strings.Contains(cmd, "/data/adb/ksu") && strings.Contains(cmd, "echo magisk"):
			return []byte("generic\n"), nil
		case strings.Contains(cmd, "MOD_PRESENT=1"):
			return []byte("MOD_PRESENT=0\n"), nil
		case strings.Contains(cmd, "exec-out sh -c"):
			if strings.Contains(cmd, "/apex/") {
				return nil, fmt.Errorf("not available")
			}
			if state == "occupied" {
				return installed, nil
			}
			return nil, nil
		case strings.Contains(cmd, "getprop ro.build.version.release"):
			return []byte("13\n"), nil
		case strings.Contains(cmd, "if [ ! -d /system/"):
			return []byte(state + "\n"), nil
		case strings.Contains(cmd, "mount -o rw,remount"):
			return nil, fmt.Errorf("read-only filesystem")
		case strings.Contains(cmd, "mktemp "):
			writes++
			if state != "ready" {
				return nil, fmt.Errorf("exists")
			}
			installed = append([]byte(nil), input...)
			state = "occupied"
			return nil, nil
		default:
			return nil, fmt.Errorf("unexpected fake adb command %s", cmd)
		}
	}
	request := func(method string, body any) *httptest.ResponseRecorder {
		var b bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&b).Encode(body)
		}
		w := httptest.NewRecorder()
		s.handleAndroidCertDevices(w, httptest.NewRequest(method, "/api/cert/android-devices?serial=ABC", &b))
		return w
	}
	read := func() androidCertStatus {
		var v androidCertStatus
		w := request("GET", nil)
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	ready := read()
	if !ready.CanInstall || !ready.DirectCanInstall || ready.DirectAlreadyInstalled || ready.Transport != "12" || ready.Fingerprint == "" {
		t.Fatalf("not ready: %+v", ready)
	}
	for _, scenario := range []struct {
		label string
		set   func()
		reset func()
	}{
		{"no root", func() { uid = "2000" }, func() { uid = "0" }},
		{"android 14+ apex direct rejected", func() { sdk = "34" }, func() { sdk = "33" }},
		{"readonly remount failed", func() { state = "readonly" }, func() { state = "ready" }},
		{"removed", func() { state = "removed" }, func() { state = "ready" }},
		{"collision", func() { state = "occupied"; installed = []byte("other") }, func() { state = "ready"; installed = nil }},
		{"transport changed", func() { transport = "13" }, func() { transport = "12" }},
		{"user changed", func() { user = "10" }, func() { user = "0" }},
		{"unknown state", func() { state = "unknown" }, func() { state = "ready" }},
	} {
		t.Run(scenario.label, func(t *testing.T) {
			scenario.set()
			defer scenario.reset()
			w := request("POST", ready)
			if w.Code != http.StatusConflict || writes != 0 {
				t.Fatalf("got %d writes=%d body=%s", w.Code, writes, w.Body.String())
			}
		})
	}
	wrongCA := ready
	wrongCA.Fingerprint = strings.Repeat("0", 64)
	if w := request("POST", wrongCA); w.Code != http.StatusConflict || writes != 0 {
		t.Fatalf("changed CA: %d writes=%d", w.Code, writes)
	}
	w := request("POST", ready)
	if w.Code != 200 || writes != 1 {
		t.Fatalf("install: %d writes=%d %s", w.Code, writes, w.Body.String())
	}
	if got := read(); got.CanInstall || got.DirectCanInstall || !got.DirectAlreadyInstalled || got.Status != i18n.T(s.EffectiveLocale(), i18n.KeyCoreAndroidStatusHasCa) {
		t.Fatalf("installed: %+v", got)
	}
	if w = request("POST", ready); w.Code != http.StatusConflict || writes != 1 {
		t.Fatalf("repeat: %d writes=%d", w.Code, writes)
	}
}

func TestBuildAndroidCertModuleZipReplacesWithCurrentCA(t *testing.T) {
	s := newTestServerWithProxy(t)
	der := s.certMgr.CADERBytes()
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	wantName := fmt.Sprintf("%08x.0", subjectHashOfName(cert.RawSubject))
	zipBytes, certName, err := buildAndroidCertModuleZip(der)
	if err != nil {
		t.Fatalf("buildAndroidCertModuleZip failed: %v", err)
	}
	if certName != wantName {
		t.Fatalf("certName = %s, want %s", certName, wantName)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatal(err)
	}
	var foundCurrent, foundCtl, foundExtraBuiltin bool
	for _, f := range zr.File {
		if f.Name == "bin/ctl.sh" {
			foundCtl = true
		}
		if strings.HasPrefix(f.Name, "builtin-certs/") && f.Name != "builtin-certs/" && f.Name != "builtin-certs/"+wantName {
			foundExtraBuiltin = true
		}
		if f.Name == "builtin-certs/"+wantName {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := io.ReadAll(rc)
			_ = rc.Close()
			blk, _ := pem.Decode(raw)
			if blk == nil || !bytes.Equal(blk.Bytes, der) {
				t.Fatalf("embedded cert DER mismatch")
			}
			foundCurrent = true
		}
	}
	if !foundCurrent || !foundCtl || foundExtraBuiltin {
		t.Fatalf("zip check failed: foundCurrent=%v foundCtl=%v foundExtraBuiltin=%v", foundCurrent, foundCtl, foundExtraBuiltin)
	}
}

func TestAndroidRootedRetailDeviceAndModuleWorkflow(t *testing.T) {
	s := newTestServerWithProxy(t)
	old := androidADBRun
	t.Cleanup(func() { androidADBRun = old })

	curDER := s.certMgr.CADERBytes()
	curPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: curDER}))
	// 另一张与当前 CA 指纹不同的证书，用于验证新增、多选删除与覆盖逻辑
	otherPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("other-ca-der-bytes-for-test")}))
	otherName := "deadbeef.0"
	modInstalled := false
	modVer := "v1.0.0"
	modVerCode := 10000
	modCerts := map[string]string{}
	pushed := 0
	flashed := 0
	rebooted := 0

	androidADBRun = func(_ context.Context, _ []byte, args ...string) ([]byte, error) {
		cmd := strings.Join(args, " ")
		switch {
		case cmd == "devices -l":
			return []byte("List of devices attached\n192.168.1.50:5555 device model:Xiaomi_15 transport_id:9\n"), nil
		case cmd == "-d get-serialno":
			return nil, fmt.Errorf("no usb")
		case strings.Contains(cmd, "getprop ro.build.version.sdk;"):
			// 真机 user 构建、Android 15 (SDK 35)、ADB uid 2000（无 adbd root，但有 su）
			return []byte("35\nuser\nXiaomi\nXiaomi/dada/dada:15/AQ3A/1:user/release-keys\n2000\n0\n"), nil
		case strings.Contains(cmd, "getprop ro.build.version.release"):
			return []byte("15\n"), nil
		case strings.Contains(cmd, "su -c 'id -u'"):
			return []byte("0\n"), nil
		case strings.Contains(cmd, "echo ksu"):
			return []byte("ksu\n"), nil
		case strings.Contains(cmd, "exec-out sh -c"):
			return nil, nil
		case strings.Contains(cmd, "MOD_PRESENT=1"):
			var b strings.Builder
			if modInstalled {
				b.WriteString("MOD_PRESENT=1\nMOD_STATE=active\n")
				fmt.Fprintf(&b, "version=%s\nversionCode=%d\n", modVer, modVerCode)
			} else {
				b.WriteString("MOD_PRESENT=0\n")
			}
			for n, p := range modCerts {
				fmt.Fprintf(&b, "===CERT_BEGIN:%s===\n%s\n===CERT_END===\n", n, strings.TrimSpace(p))
			}
			return []byte(b.String()), nil
		case len(args) >= 4 && args[2] == "push":
			pushed++
			return []byte("1 file pushed"), nil
		case strings.Contains(cmd, "ksud module install"):
			flashed++
			modInstalled = true
			return []byte("installed"), nil
		case strings.Contains(cmd, "ctl.sh put "):
			cert, _ := x509.ParseCertificate(curDER)
			modCerts[fmt.Sprintf("%08x.0", subjectHashOfName(cert.RawSubject))] = curPEM
			return []byte("name=ok\nmode=strict"), nil
		case strings.Contains(cmd, "ctl.sh rm "):
			for n := range modCerts {
				if strings.Contains(cmd, "rm "+n) {
					delete(modCerts, n)
				}
			}
			return []byte("mode=strict"), nil
		case strings.Contains(cmd, "ctl.sh apply"):
			return []byte("mode=strict"), nil
		case strings.Contains(cmd, "rm -f /data/local/tmp/"):
			return nil, nil
		case len(args) == 3 && args[2] == "reboot":
			rebooted++
			return nil, nil
		default:
			return nil, fmt.Errorf("unexpected cmd: %s", cmd)
		}
	}

	// 1. 无线 ADB 设备被正确发现
	wList := httptest.NewRecorder()
	s.handleAndroidCertDevices(wList, httptest.NewRequest(http.MethodGet, "/api/cert/android-devices", nil))
	var listResp struct {
		OK      bool                `json:"ok"`
		Devices []map[string]string `json:"devices"`
	}
	if err := json.Unmarshal(wList.Body.Bytes(), &listResp); err != nil || !listResp.OK || len(listResp.Devices) != 1 || listResp.Devices[0]["conn"] != "wifi" {
		t.Fatalf("device list failed: %s", wList.Body.String())
	}

	// 2. 真机 KernelSU Root 被正确识别，Android 15 直写被拒并提示切模块，模块方式可安装
	st := s.androidInspect(context.Background(), "192.168.1.50:5555")
	if !st.HasRoot || st.RootFramework != "ksu" || st.DirectCanInstall || !st.ModuleCanInstall || st.ModuleInstalled {
		t.Fatalf("unexpected inspect: %+v", st)
	}
	if st.DirectReason != i18n.T(s.EffectiveLocale(), i18n.KeyCoreAndroidReasonApexReadonly) {
		t.Fatalf("direct reason should guide to module: %s", st.DirectReason)
	}

	postAction := func(payload map[string]any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(payload)
		w := httptest.NewRecorder()
		s.handleAndroidCertDevices(w, httptest.NewRequest(http.MethodPost, "/api/cert/android-devices", bytes.NewReader(b)))
		return w
	}

	// 3. 首次刷入模块
	w1 := postAction(map[string]any{
		"serial": st.Serial, "transport": st.Transport, "fingerprint": st.Fingerprint, "deviceFingerprint": st.DeviceFingerprint,
		"mode": "module", "action": "install",
	})
	if w1.Code != 200 || flashed != 1 || pushed < 1 {
		t.Fatalf("module install failed: code=%d flashed=%d body=%s", w1.Code, flashed, w1.Body.String())
	}

	// 4. 模拟已有其他证书，测试多选删除非法文件名拦截
	modCerts[otherName] = otherPEM
	wBad := postAction(map[string]any{
		"serial": st.Serial, "transport": st.Transport, "fingerprint": st.Fingerprint, "deviceFingerprint": st.DeviceFingerprint,
		"mode": "module", "action": "delete_certs", "deleteNames": []string{"../etc/passwd"},
	})
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid cert filename, got %d", wBad.Code)
	}

	// 5. 已安装模块：执行新增并顺手删除其他证书
	wAdd := postAction(map[string]any{
		"serial": st.Serial, "transport": st.Transport, "fingerprint": st.Fingerprint, "deviceFingerprint": st.DeviceFingerprint,
		"mode": "module", "action": "add", "deleteNames": []string{otherName},
	})
	if wAdd.Code != 200 {
		t.Fatalf("module add failed: %d %s", wAdd.Code, wAdd.Body.String())
	}
	if _, stillOther := modCerts[otherName]; stillOther || len(modCerts) != 1 {
		t.Fatalf("expected other cert deleted and current CA added, got %v", modCerts)
	}

	// 6. 覆盖安装：额外放入另一张证书后执行 overwrite，应清空其他证书仅保留当前 CA
	modCerts["11223344.0"] = otherPEM
	wOv := postAction(map[string]any{
		"serial": st.Serial, "transport": st.Transport, "fingerprint": st.Fingerprint, "deviceFingerprint": st.DeviceFingerprint,
		"mode": "module", "action": "overwrite",
	})
	if wOv.Code != 200 {
		t.Fatalf("module overwrite failed: %d %s", wOv.Code, wOv.Body.String())
	}
	if _, still := modCerts["11223344.0"]; still || len(modCerts) != 1 {
		t.Fatalf("overwrite should keep only current CA, got %v", modCerts)
	}

	// 7. 重启指令
	wReb := postAction(map[string]any{
		"serial": st.Serial, "transport": st.Transport, "mode": "module", "action": "reboot",
	})
	if wReb.Code != 200 || rebooted != 1 {
		t.Fatalf("reboot failed: code=%d rebooted=%d body=%s", wReb.Code, rebooted, wReb.Body.String())
	}
}

func TestAndroidUSBDevices(t *testing.T) {
	const listing = "List of devices attached\nABC123 device product:p model:Pixel_8 transport_id:2\n192.0.2.1:5555 device model:Wireless transport_id:3\nOFFLINE offline usb:4 model:Other\nDEF456 device usb:1-2 model:Tablet\n"
	got := androidUSBDevices(listing, "ABC123")
	if len(got) != 2 || got[0]["serial"] != "ABC123" || got[0]["model"] != "Pixel 8" || got[1]["serial"] != "DEF456" {
		t.Fatalf("unexpected devices: %#v", got)
	}
	got = androidUSBDevices(listing, "")
	if len(got) != 1 || got[0]["serial"] != "DEF456" {
		t.Fatalf("ambiguous USB devices: %#v", got)
	}
}

func TestEmbeddedCertModuleZipNoFlock(t *testing.T) {
	if len(embeddedAndroidCertModuleZip) == 0 {
		t.Fatal("embeddedAndroidCertModuleZip is empty")
	}
	zr, err := zip.NewReader(bytes.NewReader(embeddedAndroidCertModuleZip), int64(len(embeddedAndroidCertModuleZip)))
	if err != nil {
		t.Fatalf("open embedded module zip: %v", err)
	}
	var gotProp, gotLib, gotCtl string
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "builtin-certs/") && f.Name != "builtin-certs/" {
			t.Fatalf("embedded module template must not ship prebuilt static cert: %s", f.Name)
		}
		if f.Name == "module.prop" || f.Name == "bin/lib.sh" || f.Name == "bin/ctl.sh" {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open %s: %v", f.Name, err)
			}
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			switch f.Name {
			case "module.prop":
				gotProp = string(b)
			case "bin/lib.sh":
				gotLib = string(b)
			case "bin/ctl.sh":
				gotCtl = string(b)
			}
		}
	}
	if !strings.Contains(gotProp, "id=qing-cert-magisk") || !strings.Contains(gotProp, "version=v1.0.0") || !strings.Contains(gotProp, "versionCode=10000") {
		t.Fatalf("unexpected module.prop: %s", gotProp)
	}
	for _, line := range strings.Split(gotLib, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "#") {
			continue
		}
		if strings.Contains(trim, "exec 9>") || strings.Contains(trim, "flock") {
			t.Fatalf("bin/lib.sh still uses mksh-incompatible lock statement: %s", trim)
		}
	}
	if !strings.Contains(gotLib, "overlay_unlock()") || !strings.Contains(gotCtl, "overlay_unlock") {
		t.Fatalf("expected atomic lockdir + overlay_unlock in lib.sh/ctl.sh")
	}
}
