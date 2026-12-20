package uisrv

// 工具端点单测：
// - 编解码：Base64 / URL / Hex / HTML / Unicode 往返
// - Hash：8 种算法输出长度
// - HMAC：与标准库对照
// - 对称加解密：AES/DES/3DES 往返（含 GCM）
// - curl 解析：支持项通过、不支持项必须拒绝
// - charset：UTF-8/ASCII/ISO-8859-1/UTF-16 编码
// - p12：编码出的字节以 SEQUENCE 开头且能被解析出 OID

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"qing/core/internal/i18n"
)

func TestCodecTextRoundTrip(t *testing.T) {
	cases := []struct {
		algo string
		in   string
	}{
		{"base64", "hello 世界"},
		{"url", "a=1&b=中文 空格"},
		{"hex", "abc123"},
		{"html", `<a href="x">'&'</a>`},
		{"unicode", "中文 abc"},
	}
	for _, c := range cases {
		enc, err := runCodec(codecReq{Op: "encode", Algo: c.algo, Input: c.in})
		if err != nil {
			t.Fatalf("%s 编码失败: %v", c.algo, err)
		}
		dec, err := runCodec(codecReq{Op: "decode", Algo: c.algo, Input: enc})
		if err != nil {
			t.Fatalf("%s 解码失败: %v", c.algo, err)
		}
		if dec != c.in {
			t.Fatalf("%s 往返不一致：期望 %q，实际 %q（中间值 %q）", c.algo, c.in, dec, enc)
		}
	}
}

func TestCodecBase64URLSafeAndPadded(t *testing.T) {
	// URL-safe + 缺 padding 也要能解
	enc, err := runCodec(codecReq{Op: "encode", Algo: "base64", Input: "hi?"})
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	urlSafe := strings.NewReplacer("+", "-", "/", "_", "=", "").Replace(enc)
	dec, err := runCodec(codecReq{Op: "decode", Algo: "base64", Input: urlSafe})
	if err != nil {
		t.Fatalf("URL-safe 解码失败: %v", err)
	}
	if dec != "hi?" {
		t.Fatalf("期望 hi?，实际 %q", dec)
	}
}

func TestCodecHashLengths(t *testing.T) {
	cases := map[string]int{
		"md5":        32,
		"sha1":       40,
		"sha224":     56,
		"sha256":     64,
		"sha384":     96,
		"sha512":     128,
		"sha512_224": 56,
		"sha512_256": 64,
	}
	for algo, wantLen := range cases {
		out, err := runCodec(codecReq{Op: "hash", Algo: algo, Input: "abc"})
		if err != nil {
			t.Fatalf("%s 失败: %v", algo, err)
		}
		if len(out) != wantLen {
			t.Fatalf("%s 输出长度期望 %d，实际 %d", algo, wantLen, len(out))
		}
	}
	// MD5("abc") 的已知值
	md5abc, _ := runCodec(codecReq{Op: "hash", Algo: "md5", Input: "abc"})
	if md5abc != "900150983cd24fb0d6963f7d28e17f72" {
		t.Fatalf("MD5(abc) 期望 900150983cd24fb0d6963f7d28e17f72，实际 %s", md5abc)
	}
}

func TestCodecHMACMatchesStdlib(t *testing.T) {
	key := "secret"
	msg := "the message"
	got, err := runCodec(codecReq{Op: "hmac", Algo: "sha256", Input: msg, Key: key})
	if err != nil {
		t.Fatalf("HMAC 失败: %v", err)
	}
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(msg))
	want := hex.EncodeToString(mac.Sum(nil))
	if got != want {
		t.Fatalf("HMAC 与标准库不一致：期望 %s，实际 %s", want, got)
	}
}

func TestCodecHMACRequiresKey(t *testing.T) {
	if _, err := runCodec(codecReq{Op: "hmac", Algo: "sha256", Input: "x"}); err == nil {
		t.Fatal("缺密钥时应当报错")
	}
}

func TestCodecCipherRoundTrip(t *testing.T) {
	cases := []struct {
		algo, key, iv, mode, padding, plain string
	}{
		{"aes", "0123456789abcdef", "abcdef0123456789", "cbc", "pkcs7", "hello aes cbc"},
		{"aes", "0123456789abcdef", "", "ecb", "pkcs7", "hello aes ecb"},
		{"aes", "0123456789abcdef", "abcdef0123456789", "cfb", "none", "hello aes cfb"},
		{"aes", "0123456789abcdef", "abcdef0123456789", "ofb", "none", "hello aes ofb"},
		{"aes", "0123456789abcdef", "abcdef0123456789", "ctr", "none", "hello aes ctr"},
		{"aes", "0123456789abcdef", "abcdefghijkl", "gcm", "none", "hello aes gcm"},
		{"des", "12345678", "abcdefgh", "cbc", "pkcs7", "hello des"},
		{"3des", "123456789012345678901234", "abcdefgh", "cbc", "pkcs7", "hello 3des"},
	}
	for _, c := range cases {
		enc, err := runCodec(codecReq{
			Op: "encrypt", Algo: c.algo, Input: c.plain,
			Key: c.key, IV: c.iv, Mode: c.mode, Padding: c.padding,
		})
		if err != nil {
			t.Fatalf("%s/%s 加密失败: %v", c.algo, c.mode, err)
		}
		raw, derr := base64.StdEncoding.DecodeString(enc)
		if derr != nil {
			t.Fatalf("%s/%s 密文不是 base64: %v", c.algo, c.mode, derr)
		}
		dec, err := runCodec(codecReq{
			Op: "decrypt", Algo: c.algo, InputB64: base64.StdEncoding.EncodeToString(raw),
			Key: c.key, IV: c.iv, Mode: c.mode, Padding: c.padding,
		})
		if err != nil {
			t.Fatalf("%s/%s 解密失败: %v", c.algo, c.mode, err)
		}
		if dec != c.plain {
			t.Fatalf("%s/%s 往返不一致：期望 %q，实际 %q", c.algo, c.mode, c.plain, dec)
		}
	}
}

func TestCodecCipherRejectsBadKeyLength(t *testing.T) {
	if _, err := runCodec(codecReq{Op: "encrypt", Algo: "aes", Input: "x", Key: "short", Mode: "cbc", IV: "abcdef0123456789"}); err == nil {
		t.Fatal("AES 短密钥应当报错")
	}
	if _, err := runCodec(codecReq{Op: "encrypt", Algo: "des", Input: "x", Key: "short", Mode: "cbc", IV: "abcdefgh"}); err == nil {
		t.Fatal("DES 短密钥应当报错")
	}
}

func TestCodecUnknownAlgo(t *testing.T) {
	if _, err := runCodec(codecReq{Op: "hash", Algo: "crc32", Input: "x"}); err == nil {
		t.Fatal("未知算法应当报错")
	}
	if _, err := runCodec(codecReq{Op: "wat", Algo: "md5", Input: "x"}); err == nil {
		t.Fatal("未知操作应当报错")
	}
}

func TestSplitCurlArgs(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`curl -X POST -H "Content-Type: application/json" -d '{"a":1}' https://x.com/a`,
			[]string{"curl", "-X", "POST", "-H", "Content-Type: application/json", "-d", `{"a":1}`, "https://x.com/a"}},
		{`curl 'https://x.com/a?b=1&c=2'`, []string{"curl", "https://x.com/a?b=1&c=2"}},
		{`curl a | grep x`, []string{"curl", "a", "|", "grep", "x"}},
	}
	for _, c := range cases {
		got, err := splitCurlArgs(c.in)
		if err != nil {
			t.Fatalf("切分失败 %q: %v", c.in, err)
		}
		if len(got) != len(c.want) {
			t.Fatalf("切分结果长度不符：%q → %#v（期望 %#v）", c.in, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("第 %d 项不符：%q → %q（期望 %q）", i, c.in, got[i], c.want[i])
			}
		}
	}
	if _, err := splitCurlArgs(`curl 'unterminated`); err == nil {
		t.Fatal("引号未闭合应当报错")
	}
}

func TestRunCurlSubsetRejectsUnsupported(t *testing.T) {
	bad := []string{
		`curl a | grep x`,
		`curl a > out.txt`,
		`curl $(whoami)`,
		`curl -o out.txt https://x.com`,
		`curl -d @/etc/passwd https://x.com`,
		`wget https://x.com`,
		`curl`,
		`curl -F file=@/etc/passwd https://x.com`,
	}
	for _, cmd := range bad {
		if _, err := runCurlSubset(cmd); err == nil {
			t.Fatalf("应当拒绝但通过了：%q", cmd)
		}
	}
}

func TestEncodeCharset(t *testing.T) {
	b, err := encodeCharset("abc", "utf-8")
	if err != nil || string(b) != "abc" {
		t.Fatalf("UTF-8 失败: %v %q", err, b)
	}
	if _, err := encodeCharset("中文", "ascii"); err == nil {
		t.Fatal("ASCII 遇到非 ASCII 应当报错")
	}
	b, err = encodeCharset("é", "iso-8859-1")
	if err != nil || len(b) != 1 || b[0] != 0xE9 {
		t.Fatalf("ISO-8859-1 失败: %v %v", err, b)
	}
	if _, err := encodeCharset("中", "gbk"); err == nil {
		t.Fatal("GBK 应当明确报不支持（不静默按 UTF-8 处理）")
	}
	le, _ := encodeCharset("A", "utf-16le")
	be, _ := encodeCharset("A", "utf-16be")
	if len(le) != 2 || le[0] != 'A' || le[1] != 0 {
		t.Fatalf("UTF-16LE 错误: %v", le)
	}
	if len(be) != 2 || be[0] != 0 || be[1] != 'A' {
		t.Fatalf("UTF-16BE 错误: %v", be)
	}
}

func TestPKCS7PadUnpad(t *testing.T) {
	for _, n := range []int{0, 1, 15, 16, 17, 32} {
		data := make([]byte, n)
		padded := pkcs7Pad(data, 16)
		if len(padded)%16 != 0 {
			t.Fatalf("n=%d 填充后长度 %d 不是 16 的倍数", n, len(padded))
		}
		un, err := pkcs7Unpad(padded, 16)
		if err != nil {
			t.Fatalf("n=%d 去填充失败: %v", n, err)
		}
		if len(un) != n {
			t.Fatalf("n=%d 去填充后长度 %d", n, len(un))
		}
	}
	if _, err := pkcs7Unpad([]byte{}, 16); err == nil {
		t.Fatal("空数据去填充应当报错")
	}
}

func TestClassifyIPScopeAndCleanInput(t *testing.T) {
	if got := cleanIPQueryInput(" [2001:db8::1]:443 "); got != "2001:db8::1" {
		t.Fatalf("IPv6 端口清洗错误：%q", got)
	}
	if got := cleanIPQueryInput(" 1.1.1.1:8080 "); got != "1.1.1.1" {
		t.Fatalf("IPv4 端口清洗错误：%q", got)
	}
	cases := []struct {
		ip    string
		ver   string
		scope string
		priv  bool
	}{
		{"127.0.0.1", "IPv4", i18n.TActive(i18n.KeyCoreIpScopeLoopback), true},
		{"10.0.0.1", "IPv4", i18n.TActive(i18n.KeyCoreIpScopePrivate), true},
		{"192.168.1.5", "IPv4", i18n.TActive(i18n.KeyCoreIpScopePrivate), true},
		{"100.64.0.1", "IPv4", i18n.TActive(i18n.KeyCoreIpScopePrivate), true},
		{"8.8.8.8", "IPv4", i18n.TActive(i18n.KeyCoreIpScopePublic), false},
		{"::1", "IPv6", i18n.TActive(i18n.KeyCoreIpScopeLoopback), true},
		{"2400:3200::1", "IPv6", i18n.TActive(i18n.KeyCoreIpScopePublic), false},
	}
	for _, c := range cases {
		ver, scope, priv := classifyIPScope(net.ParseIP(c.ip))
		if ver != c.ver || scope != c.scope || priv != c.priv {
			t.Fatalf("%s 分类错误：got (%s,%s,%v) want (%s,%s,%v)", c.ip, ver, scope, priv, c.ver, c.scope, c.priv)
		}
	}
}

func TestHandleIPQueryOnlineCacheAndFallback(t *testing.T) {
	origFetcher := ipGeoFetcher
	t.Cleanup(func() {
		ipGeoFetcher = origFetcher
		ipGeoMu.Lock()
		ipGeoCache = make(map[string]ipGeoCacheEntry)
		ipGeoMu.Unlock()
	})

	calls := 0
	ipGeoFetcher = func(_ context.Context, ip string) (ipGeoResult, error) {
		calls++
		if ip == "8.8.4.4" {
			return ipGeoResult{}, errors.New("network unreachable")
		}
		return ipGeoResult{
			Country: "美国",
			Region:  "加利福尼亚",
			City:    "山景城",
			ISP:     "Google LLC",
			ASN:     "AS15169 Google LLC",
			Source:  "ip-api.com",
		}, nil
	}

	srv := newTestServerWithProxy(t)
	get := func(path string) map[string]any {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "127.0.0.1:1234"
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("GET %s = %d", path, rec.Code)
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("JSON 解析失败: %v", err)
		}
		return out
	}

	// 内网 IP 不应触发在线查询
	priv := get("/api/ipquery?q=192.168.1.10&brief=1")
	if calls != 0 {
		t.Fatalf("内网 IP 不应发起联网查询，实际调用 %d 次", calls)
	}
	if _, hasIf := priv["interfaces"]; hasIf {
		t.Fatal("brief=1 时不应返回 interfaces")
	}
	info := priv["info"].(map[string]any)
	if info["scope"] != i18n.TActive(i18n.KeyCoreIpScopePrivate) || info["geoSource"] != "local" {
		t.Fatalf("内网 info 异常: %#v", info)
	}

	// 公网 IP 首次查询 + 二次命中缓存
	pub1 := get("/api/ipquery?q=8.8.8.8:443&brief=1")
	pub2 := get("/api/ipquery?q=8.8.8.8&brief=1")
	if calls != 1 {
		t.Fatalf("公网 IP 应命中缓存只查 1 次，实际 %d 次", calls)
	}
	info1 := pub1["info"].(map[string]any)
	info2 := pub2["info"].(map[string]any)
	if info1["location"] != "美国 · 加利福尼亚 · 山景城" || info1["cached"] == true {
		t.Fatalf("首次查询字段异常: %#v", info1)
	}
	if info2["cached"] != true {
		t.Fatalf("第二次查询应命中缓存 cached=true: %#v", info2)
	}

	// 联网失败自动降级本地
	fail := get("/api/ipquery?q=8.8.4.4&brief=1")
	infoFail := fail["info"].(map[string]any)
	if infoFail["geoSource"] != "local" || infoFail["geoError"] == "" || infoFail["scope"] != i18n.TActive(i18n.KeyCoreIpScopePublic) {
		t.Fatalf("失败应降级为 local 并保留本地分类: %#v", infoFail)
	}
}

func TestHandleOpenURLValidation(t *testing.T) {
	origOpen := openExternalURL
	t.Cleanup(func() { openExternalURL = origOpen })
	var opened string
	openExternalURL = func(raw string) error {
		opened = raw
		return nil
	}

	srv := newTestServerWithProxy(t)
	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/open-url", strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec
	}

	if rec := post(`{"url":"file:///etc/passwd"}`); rec.Code != 400 {
		t.Fatalf("file:// 应当拒绝 (400)，实得 %d", rec.Code)
	}
	if rec := post(`{"url":"javascript:alert(1)"}`); rec.Code != 400 {
		t.Fatalf("javascript: 应当拒绝 (400)，实得 %d", rec.Code)
	}
	if rec := post(`{"url":"https://example.com/a?x=1"}`); rec.Code != 200 || opened != "https://example.com/a?x=1" {
		t.Fatalf("合法 https URL 应放行并打开：code=%d opened=%q", rec.Code, opened)
	}
}
