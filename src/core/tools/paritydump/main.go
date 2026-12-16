// Command paritydump 是跨端窗口能力契约的导出与校验工具。
//
// 单一数据源是 core/internal/shellapi 的 Specs 表（见 shellapi_test.go）；
// 支持输出契约 JSON、按标记渲染 Markdown 矩阵以及在 CI 中对运行中桌面壳的
// /api/shell/caps 端点执行全量断言。
//
// 用法（在 src/core/ 目录下执行）：
//
// # 1) 打印契约 JSON（Specs 全表，含 caps 端点不含的 title 字段）
// go run -tags http2legacy ./tools/paritydump
//
// # 2) 重新生成文档的窗口矩阵段（先有标记对，再跑）
// go run -tags http2legacy ./tools/paritydump -mode gen
//
// # 2b) CI 检查模式：只比对不写回，文档过期则非零退出
// go run -tags http2legacy ./tools/paritydump -mode gen -check
//
// # 3) caps 断言（macos.yml 冒烟：起 .app 后对 /api/shell/caps 做全量比对，
// # 期望值就是 Specs 表，无任何手写副本）
// go run -tags http2legacy ./tools/paritydump -mode caps-check -caps-url http://127.0.0.1:9001
//
// 数据源优先级：矩阵正文**恒由 Specs 渲染**（Specs 含 title，
// caps 端点刻意不含标题字段）；caps 端点是**交叉校验源**——gen 模式带 -caps-url
// 时先跑 compareCaps，壳与契约不一致就拒绝写文档（防止对着漂移的壳「生成」出假一致）。
//
// 本工具是纯 Go 的 main 包，与 ./internal/... 共用 go.mod（qing/core 模块内），
// 不在 CI vet 目标里但 go vet/test 可覆盖：go test -tags http2legacy ./tools/paritydump。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"qing/core/internal/shellapi"
)

// defaultDocPath 默认为空；gen 模式需显式通过 -doc 指定目标文档路径。
const defaultDocPath = ""

// genSectionID 是 Markdown 窗口矩阵段的标记 id。
const genSectionID = "windows"

func main() {
	mode := flag.String("mode", "dump", "dump=打印 Specs 契约 JSON | gen=重生成文档窗口段 | caps-check=对运行中壳做 caps 全量断言")
	doc := flag.String("doc", defaultDocPath, "gen 模式的文档路径")
	capsURL := flag.String("caps-url", "", "caps 端点地址（gen 模式给此参数 = 生成前先做交叉校验；caps-check 模式必填）")
	checkOnly := flag.Bool("check", false, "gen 模式只校验不写回（文档过期则非零退出，供 CI/PR 自查）")
	timeout := flag.Duration("timeout", 10*time.Second, "caps 请求超时")
	flag.Parse()

	switch *mode {
	case "dump":
		if err := runDump(os.Stdout); err != nil {
			fatal(err)
		}
	case "gen":
		if err := runGen(*doc, *capsURL, *checkOnly, *timeout); err != nil {
			fatal(err)
		}
	case "caps-check":
		if *capsURL == "" {
			fatal(fmt.Errorf("caps-check 模式必须给 -caps-url（如 http://127.0.0.1:9001）"))
		}
		if err := runCapsCheck(*capsURL, *timeout); err != nil {
			fatal(err)
		}
		fmt.Println("caps 断言通过：ok/shell/ops + windows 全量与 shellapi.Specs 一致")
	default:
		fatal(fmt.Errorf("未知 -mode %q（可用：dump | gen | caps-check）", *mode))
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "paritydump:", err)
	os.Exit(1)
}

// runDump 打印 Specs 全表 JSON（小写 key，与 caps 端点同 key 风格，多出 title）。
// dump shape 是本函数的独有定义（无第二份副本）；键集与 shellapi.CapsWindow
// 的 caps 投影同风格 + title——title 刻意不进 caps，两 shape 的关系在此注明。
func runDump(w io.Writer) error {
	out := make([]map[string]any, 0, len(shellapi.Specs))
	for _, s := range shellapi.Specs {
		out = append(out, map[string]any{
			"name":           s.Name,
			"path":           s.Path,
			"geomKey":        s.GeomKey,
			"defaultW":       s.DefaultW,
			"defaultH":       s.DefaultH,
			"title":          s.Title,
			"multiInstance":  s.MultiInstance,
			"destroyOnClose": s.DestroyOnClose,
		})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// fetchCaps 拉取 caps 端点并跑全量比对；mismatch 非空时返回列出差异的错误。
func fetchCaps(url string, timeout time.Duration) ([]byte, error) {
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(strings.TrimRight(url, "/") + "/api/shell/caps")
	if err != nil {
		return nil, fmt.Errorf("caps 请求失败（先确认壳已起且端口正确）：%w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读 caps 响应失败：%w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("caps 端点 HTTP %d（501 = 该进程没注册壳 Ops，确认起的是 .app 而非 headless 内核）：%s", resp.StatusCode, string(body))
	}
	return body, nil
}

func runCapsCheck(capsURL string, timeout time.Duration) error {
	body, err := fetchCaps(capsURL, timeout)
	if err != nil {
		return err
	}
	if mism := compareCaps(body, shellapi.Specs); len(mism) > 0 {
		fmt.Fprintln(os.Stderr, "caps 与 shellapi.Specs 不一致：")
		for _, m := range mism {
			fmt.Fprintln(os.Stderr, "  -", m)
		}
		return fmt.Errorf("caps 断言失败（%d 处差异）", len(mism))
	}
	return nil
}

// runGen 重生成文档窗口段；capsURL 非空时先交叉校验；checkOnly 时只比对不写。
func runGen(docPath, capsURL string, checkOnly bool, timeout time.Duration) error {
	if strings.TrimSpace(docPath) == "" {
		return fmt.Errorf("gen 模式必须通过 -doc <path> 指定目标文档路径")
	}
	if capsURL != "" {
		if err := runCapsCheck(capsURL, timeout); err != nil {
			return fmt.Errorf("生成前 caps 交叉校验失败（壳与契约漂移，禁止生成）：%w", err)
		}
	}
	raw, err := os.ReadFile(docPath)
	if err != nil {
		return fmt.Errorf("读文档失败：%w（先建好带 GENERATED 标记对的文档）", err)
	}
	spliced, err := spliceGeneratedSection(string(raw), genSectionID, renderWindowsTable(shellapi.Specs))
	if err != nil {
		return err
	}
	if spliced == string(raw) {
		fmt.Printf("已是最新：%s（窗口矩阵 %d 行）\n", docPath, len(shellapi.Specs))
		return nil
	}
	if checkOnly {
		return fmt.Errorf("%s 的窗口矩阵已过期——先跑 go run -tags http2legacy ./tools/paritydump -mode gen 再提交", docPath)
	}
	// 保持文件原权限（0o644 只在新建时生效）
	if err := os.WriteFile(docPath, []byte(spliced), 0o644); err != nil {
		return fmt.Errorf("写文档失败：%w", err)
	}
	fmt.Printf("已重新生成：%s（窗口矩阵 %d 行）\n", docPath, len(shellapi.Specs))
	return nil
}
