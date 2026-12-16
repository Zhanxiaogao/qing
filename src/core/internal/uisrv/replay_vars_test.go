package uisrv

// 重放环境变量展开的单测。
//
// 重点在「什么该展开、什么必须原样放过」：文本类正文展开错了顶多内容不对，
// 二进制正文被当文本替换一次就是静默损坏（发出去不报错，上游拿到错字节），
// 所以两类路径都要有断言守着。

import (
	"encoding/base64"
	"testing"

	"qing/core/internal/proxy"
	"qing/core/internal/rest"
)

// newReplayVarsServer 构造一个只带 REST 环境变量库的 Server（不启动监听）。
func newReplayVarsServer(t *testing.T, envs rest.EnvStoreData) *Server {
	t.Helper()
	a := &Server{}
	a.cfg.Port = 9123
	a.restStore = rest.NewStore(t.TempDir())
	if err := a.restStore.SaveEnvironments(envs); err != nil {
		t.Fatalf("SaveEnvironments: %v", err)
	}
	return a
}

func testEnvStore() rest.EnvStoreData {
	return rest.EnvStoreData{
		Environments: []rest.Environment{{
			ID:   rest.GlobalEnvID,
			Name: "全局变量",
			Variables: []rest.EnvVar{
				{Name: "host", Value: "api.example.com", Enabled: true},
				{Name: "token", Value: "real-secret-token", Secret: true, Enabled: true},
				{Name: "hdr", Value: "X-Auth", Enabled: true},
				{Name: "user", Value: "wang", Enabled: true},
			},
		}},
	}
}

func TestResolveReplayVars_URLHeadersBody(t *testing.T) {
	a := newReplayVarsServer(t, testEnvStore())

	spec := a.resolveReplayVars(proxy.ReplaySpec{
		Method:  "POST",
		URL:     "https://<<host>>/api?u={{user}}",
		Headers: [][2]string{{"<<hdr>>", "Bearer <<token>>"}},
		Body:    `{"user":"<<user>>"}`,
	})

	if spec.URL != "https://api.example.com/api?u=wang" {
		t.Errorf("URL 未展开：%q", spec.URL)
	}
	if len(spec.Headers) != 1 || spec.Headers[0][0] != "X-Auth" || spec.Headers[0][1] != "Bearer real-secret-token" {
		t.Errorf("头名/头值未展开（secret 也要给真值）：%v", spec.Headers)
	}
	if spec.Body != `{"user":"wang"}` {
		t.Errorf("文本体未展开：%q", spec.Body)
	}
}

func TestResolveReplayVars_UnknownKeptAsIs(t *testing.T) {
	a := newReplayVarsServer(t, testEnvStore())

	spec := a.resolveReplayVars(proxy.ReplaySpec{
		URL:  "https://<<host>>/x?missing=<<nope>>",
		Body: "{{alsoMissing}}",
	})

	if spec.URL != "https://api.example.com/x?missing=<<nope>>" {
		t.Errorf("未命中的占位符应原样保留：%q", spec.URL)
	}
	if spec.Body != "{{alsoMissing}}" {
		t.Errorf("未命中的占位符应原样保留：%q", spec.Body)
	}
}

func TestResolveReplayVars_TextBase64Body(t *testing.T) {
	a := newReplayVarsServer(t, testEnvStore())
	raw := []byte(`{"user":"<<user>>","token":"<<token>>"}`)

	spec := a.resolveReplayVars(proxy.ReplaySpec{
		URL:     "https://<<host>>/x",
		Headers: [][2]string{{"Content-Type", "application/json; charset=utf-8"}},
		BodyB64: base64.StdEncoding.EncodeToString(raw),
	})

	got, err := base64.StdEncoding.DecodeString(spec.BodyB64)
	if err != nil {
		t.Fatalf("展开后 base64 不合法：%v", err)
	}
	if string(got) != `{"user":"wang","token":"real-secret-token"}` {
		t.Errorf("文本类 base64 体未展开：%q", string(got))
	}
}

func TestResolveReplayVars_BinaryBase64Untouched(t *testing.T) {
	a := newReplayVarsServer(t, testEnvStore())
	// PNG 头 + 一段含 <<user>> 的字节：即使字面上像占位符，二进制体也不能被当文本改
	raw := append([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, []byte("<<user>>")...)
	orig := base64.StdEncoding.EncodeToString(raw)

	spec := a.resolveReplayVars(proxy.ReplaySpec{
		URL:     "https://<<host>>/x",
		Headers: [][2]string{{"Content-Type", "image/png"}},
		BodyB64: orig,
	})

	if spec.BodyB64 != orig {
		t.Errorf("image/png 的 base64 体必须原样：%q", spec.BodyB64)
	}
	if spec.URL != "https://api.example.com/x" {
		t.Errorf("URL 仍应展开：%q", spec.URL)
	}
}

func TestResolveReplayVars_BodyFileUntouched(t *testing.T) {
	a := newReplayVarsServer(t, testEnvStore())

	spec := a.resolveReplayVars(proxy.ReplaySpec{
		URL:      "https://<<host>>/x",
		Headers:  [][2]string{{"Content-Type", "application/json"}},
		BodyFile: `C:\tmp\<<user>>.bin`,
	})

	if spec.BodyFile != `C:\tmp\<<user>>.bin` {
		t.Errorf("BodyFile 是落盘路径，不该被展开：%q", spec.BodyFile)
	}
}

func TestResolveReplayVars_NilStorePassThrough(t *testing.T) {
	a := &Server{}
	in := proxy.ReplaySpec{URL: "https://<<host>>/x", Body: "{{user}}"}
	out := a.resolveReplayVars(in)
	if out.URL != in.URL || out.Body != in.Body {
		t.Errorf("restStore 为 nil 时应原样返回：%+v", out)
	}
}

// 重复重放会把同一份 spec 反复交给 Replay；原地改 Headers 会污染调用方那份数据
// （第一次展开后第二次就成了「对已展开的值再展开」）。
func TestResolveReplayVars_DoesNotMutateCallerHeaders(t *testing.T) {
	a := newReplayVarsServer(t, testEnvStore())
	in := proxy.ReplaySpec{
		URL:     "https://<<host>>/x",
		Headers: [][2]string{{"<<hdr>>", "<<token>>"}},
	}
	out := a.resolveReplayVars(in)

	if in.Headers[0][0] != "<<hdr>>" || in.Headers[0][1] != "<<token>>" {
		t.Errorf("调用方的 Headers 被原地改写：%v", in.Headers)
	}
	if out.Headers[0][0] != "X-Auth" {
		t.Errorf("返回值的 Headers 未展开：%v", out.Headers)
	}
}
