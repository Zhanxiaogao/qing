package proxy

// 网关「文件夹」单测 —— R2-b①。
//
// 文件夹在网关里是**纯展示性分组**：它决定列表里的归属与显示顺序，但**不参与任何判定**
// （判定只看 layer/action/ruleType/rules/position）。这组测试锁住三件事：
//
// ① 条目上的 folder 能落盘 / 读回；
// ② 导入时 folders 会合并进配置，条目引用了没声明的文件夹会被补进列表
// —— 否则导入进来的条目会静默掉到根目录，用户只看到「分组丢了」；
// ③ 文件夹**不影响**判定结果（防的是「顺手把分组写进匹配条件」这类回归）。
//
// 见 SPEC/ref §12
// 所以跨工具的导出必然丢分组，只有本工具自己的导出（?native=1）能完整还原。

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestGatewayEntryFolderRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := New("127.0.0.1:0", nil)
	s.SetGatewayFilePathForTest(filepath.Join(dir, "gateway.json"))
	s.SetGatewayConfig(&GatewayConfig{
		Enabled: true,
		Folders: []string{"广告", "空文件夹"},
		Entries: []GatewayEntry{
			func() GatewayEntry {
				e := gwEntry("组内", GWLayerL7, GWBypass, GWRuleDomain, "*ads.example.com*")
				e.Folder = "广告"
				return e
			}(),
			gwEntry("根上", GWLayerL7, GWBlock, GWRuleDomain, "*bad.example.com*"),
		},
	})

	s2 := New("127.0.0.1:0", nil)
	s2.SetGatewayFilePathForTest(filepath.Join(dir, "gateway.json"))
	c := s2.LoadGatewayConfig()
	if len(c.Folders) != 2 {
		t.Fatalf("文件夹列表应原样保留（含空文件夹），实际 %v", c.Folders)
	}
	if c.Entries[0].Folder != "广告" {
		t.Fatalf("条目的 folder 落盘丢失：%q", c.Entries[0].Folder)
	}
	if c.Entries[1].Folder != "" {
		t.Fatalf("根上条目的 folder 应为空：%q", c.Entries[1].Folder)
	}
}

// 本工具自己的导出 → 再导回来：文件夹分组（含空文件夹）必须完整还原。
func TestGatewayImportNativeMergesFolders(t *testing.T) {
	src := gwServer(t, &GatewayConfig{
		Enabled: true,
		Folders: []string{"广告", "内网"},
		Entries: []GatewayEntry{
			func() GatewayEntry {
				e := gwEntry("广告域名", GWLayerL7, GWBlock, GWRuleDomain, "*ads.example.com*")
				e.Folder = "广告"
				return e
			}(),
			gwEntry("游离", GWLayerL7, GWBypass, GWRuleDomain, "*github.com*"),
		},
	})
	blob, err := json.Marshal(src.GatewayConfig())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	dst := New("127.0.0.1:0", nil)
	added, err := dst.GatewayImportCompat(blob)
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if added != 2 {
		t.Fatalf("应导入 2 条，实际 %d", added)
	}
	c := dst.GatewayConfig()
	if len(c.Folders) != 2 || c.Folders[0] != "广告" || c.Folders[1] != "内网" {
		t.Fatalf("文件夹应保序合并且空文件夹也在，实际 %v", c.Folders)
	}
	var got string
	for _, e := range c.Entries {
		if e.Name == "广告域名" {
			got = e.Folder
		}
	}
	if got != "广告" {
		t.Fatalf("条目归属丢失：%q", got)
	}
}

// 条目引用了没声明的文件夹 ⇒ 补进文件夹列表，而不是把条目悄悄丢回根目录。
func TestGatewayImportNativeAddsUndeclaredFolder(t *testing.T) {
	blob := []byte(`{"enabled":true,"folders":[],"gateways":[
		{"id":"a","name":"孤儿","layer":"l7","action":"bypass","ruleType":"domain",
		 "folder":"没声明过","rules":[{"method":"","url":"*x.example.com*","wildcard":true,"enabled":true}],
		 "enabled":true}]}`)
	s := New("127.0.0.1:0", nil)
	if _, err := s.GatewayImportCompat(blob); err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	c := s.GatewayConfig()
	if len(c.Folders) != 1 || c.Folders[0] != "没声明过" {
		t.Fatalf("未声明的文件夹应被补进列表，实际 %v", c.Folders)
	}
	if c.Entries[0].Folder != "没声明过" {
		t.Fatalf("条目归属不应被抹掉：%q", c.Entries[0].Folder)
	}
}

func TestGatewayImportCompatShapeHasNoFolders(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	if _, err := s.GatewayImportCompat([]byte(realCompatGateway)); err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	c := s.GatewayConfig()
	if len(c.Folders) != 0 {
		t.Fatalf("外部工具 形状不该带出文件夹，实际 %v", c.Folders)
	}
	if c.Entries[0].Folder != "" {
		t.Fatalf("外部工具 形状导入的条目应在根目录，实际 %q", c.Entries[0].Folder)
	}
}

func TestGatewayExportShapesAndFolders(t *testing.T) {
	e := gwEntry("广告域名", GWLayerL7, GWBlock, GWRuleDomain, "*ads.example.com*")
	e.Folder = "广告"
	s := gwServer(t, &GatewayConfig{Enabled: true, Folders: []string{"广告"}, Entries: []GatewayEntry{e}})

	native, err := json.Marshal(s.GatewayConfig())
	if err != nil {
		t.Fatalf("marshal native: %v", err)
	}
	var back GatewayConfig
	if err := json.Unmarshal(native, &back); err != nil {
		t.Fatalf("native 导出无法解析: %v", err)
	}
	if len(back.Folders) != 1 || back.Entries[0].Folder != "广告" {
		t.Fatalf("native 导出丢了文件夹：%v / %q", back.Folders, back.Entries[0].Folder)
	}

	rb, err := s.GatewayExportCompat()
	if err != nil {
		t.Fatalf("导出 外部工具 失败: %v", err)
	}
	var raw map[string]interface{}
	if err := json.Unmarshal(rb, &raw); err != nil {
		t.Fatalf("外部工具 导出无法解析: %v", err)
	}
	if _, has := raw["folders"]; has {
		t.Fatal("外部工具 形状里不应出现 folders（它的 capture_gateway 没有这个字段）")
	}
	gws := raw["gateways"].([]interface{})
	if _, has := gws[0].(map[string]interface{})["folder"]; has {
		t.Fatal("外部工具 形状的条目里不应出现 folder 键")
	}
}

// 文件夹是纯展示分组：同样的条目，分组与否判定结果必须完全一致。
// （顺序仍然有意义 —— 网关按列表自上而下取第一条命中 —— 所以这里保持数组顺序不变。）
func TestGatewayFolderDoesNotAffectDecisions(t *testing.T) {
	e1 := gwEntry("绕行", GWLayerL7, GWBypass, GWRuleDomain, "*github.com*")
	e2 := gwEntry("屏蔽", GWLayerL7, GWBlock, GWRuleDomain, "*ads.example.com*")
	e3 := gwEntry("L4 屏蔽", GWLayerL4, GWBlock, GWRuleDomain, "*blocked.example.com*")

	flat := gwServer(t, &GatewayConfig{Enabled: true, Entries: []GatewayEntry{e1, e2, e3}})

	g1, g2, g3 := e1, e2, e3
	g2.Folder = "广告"
	grouped := gwServer(t, &GatewayConfig{
		Enabled: true, Folders: []string{"广告"},
		Entries: []GatewayEntry{g1, g2, g3},
	})

	for _, host := range []string{"api.github.com:443", "ads.example.com:443", "blocked.example.com:443", "other.example.com:443"} {
		a, b := flat.GatewayL4Decision(host), grouped.GatewayL4Decision(host)
		if a != b {
			t.Fatalf("L4 判定受文件夹影响：%s flat=%+v grouped=%+v", host, a, b)
		}
	}
	mk := func(u, host string) *Flow {
		return &Flow{ID: "f", Method: "GET", Host: host, URL: u}
	}
	for _, c := range []struct{ u, host string }{
		{"https://api.github.com/x", "api.github.com"},
		{"https://ads.example.com/y", "ads.example.com"},
		{"https://other.example.com/z", "other.example.com"},
	} {
		a := flat.GatewayL7Decision(mk(c.u, c.host), false)
		b := grouped.GatewayL7Decision(mk(c.u, c.host), false)
		if a != b {
			t.Fatalf("L7 判定受文件夹影响：%s flat=%+v grouped=%+v", c.u, a, b)
		}
	}
}
