package uisrv

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestIIFESplitModuleSymbols 守护拆分为多文件 IIFE 的前端模块组（detail.js 与 rest.js）：
//  1. 后续文件解构共享命名空间对象时，所需符号在加载顺序上均已提前导出；
//  2. 拆出文件若直接引用同组其它文件的 IIFE 私有声明（如辅助函数 $id），必须经共享对象导出并解构，
//     避免运行时抛 ReferenceError 导致详情面板或 REST 视图静默空白。
func TestIIFESplitModuleSymbols(t *testing.T) {
	groups := []struct {
		name      string
		nsVar     string
		topIndent string
		files     []string
	}{
		{
			name:      "detail",
			nsVar:     "_QD",
			topIndent: "  ",
			files: []string{
				"detail.js",
				"web/js/detail_viewers.js",
				"web/js/detail_preview.js",
				"web/js/detail_render.js",
			},
		},
		{
			name:      "rest",
			nsVar:     "_QR",
			topIndent: "",
			files: []string{
				"rest.js",
				"web/js/rest_editor.js",
				"web/js/rest_response.js",
				"web/js/rest_ws.js",
				"web/js/rest_sidebar.js",
			},
		},
	}

	identRe := regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*`)

	for _, grp := range groups {
		grp := grp
		t.Run(grp.name, func(t *testing.T) {
			fnDeclRe := regexp.MustCompile(`(?m)^` + grp.topIndent + `(?:async\s+)?function\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*\(`)
			varDeclRe := regexp.MustCompile(`(?m)^` + grp.topIndent + `(?:const|let|var)\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*=`)
			destructRe := regexp.MustCompile(`const\s*\{([\s\S]*?)\}\s*=\s*` + regexp.QuoteMeta(grp.nsVar) + `\b`)
			assignObjRe := regexp.MustCompile(`Object\.assign\([^,]+,\s*\{([\s\S]*?)\}\)`)
			assignPropRe := regexp.MustCompile(`\b` + regexp.QuoteMeta(grp.nsVar) + `\.([A-Za-z_$][A-Za-z0-9_$]*)\s*=`)

			rawByFile := make(map[string]string, len(grp.files))
			declsByFile := make(map[string]map[string]bool, len(grp.files))
			importsByFile := make(map[string][]string, len(grp.files))
			allDecls := make(map[string]string)

			exportedSoFar := make(map[string]bool)

			for _, rel := range grp.files {
				data, err := uiFS.ReadFile(rel)
				if err != nil {
					t.Fatalf("读取 %s 失败: %v", rel, err)
				}
				src := string(data)
				rawByFile[rel] = src

				// 先校验解构导入：所有被解构的符号必须已由更早加载的文件导出。
				for _, m := range destructRe.FindAllStringSubmatch(src, -1) {
					for _, sym := range identRe.FindAllString(m[1], -1) {
						importsByFile[rel] = append(importsByFile[rel], sym)
						if !exportedSoFar[sym] {
							t.Errorf("%s 解构了尚未导出的符号 %q（请检查加载顺序与共享对象导出清单）", rel, sym)
						}
					}
				}

				decls := make(map[string]bool)
				for _, m := range fnDeclRe.FindAllStringSubmatch(src, -1) {
					decls[m[1]] = true
				}
				for _, m := range varDeclRe.FindAllStringSubmatch(src, -1) {
					if m[1] == grp.nsVar {
						continue
					}
					decls[m[1]] = true
				}
				declsByFile[rel] = decls
				for sym := range decls {
					if _, exists := allDecls[sym]; !exists {
						allDecls[sym] = rel
					}
				}

				// 累加当前文件对共享命名空间的导出。
				for _, m := range assignObjRe.FindAllStringSubmatch(src, -1) {
					for _, sym := range identRe.FindAllString(m[1], -1) {
						exportedSoFar[sym] = true
					}
				}
				for _, m := range assignPropRe.FindAllStringSubmatch(src, -1) {
					exportedSoFar[m[1]] = true
				}
			}

			// 再检查每个文件是否直接引用了同组其它文件的私有顶层声明。
			for _, rel := range grp.files {
				local := make(map[string]bool, len(declsByFile[rel])+len(importsByFile[rel]))
				for sym := range declsByFile[rel] {
					local[sym] = true
				}
				for _, sym := range importsByFile[rel] {
					local[sym] = true
				}

				cleaned := stripJSCommentsAndQuotes(rawByFile[rel])
				var missing []string
				for sym, owner := range allDecls {
					if local[sym] {
						continue
					}
					if hasBareJSIdentUse(cleaned, sym) {
						missing = append(missing, sym+" (定义于 "+owner+")")
					}
				}
				if len(missing) > 0 {
					sort.Strings(missing)
					t.Errorf("%s 直接引用了未通过 %s 导出/解构的同组私有符号: %s",
						rel, grp.nsVar, strings.Join(missing, ", "))
				}
			}
		})
	}
}

// stripJSCommentsAndQuotes 移除 JS 注释与单/双引号字符串内容，保留换行与代码骨架，
// 降低静态标识符扫描的误报。
func stripJSCommentsAndQuotes(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	n := len(src)
	for i := 0; i < n; {
		c := src[i]
		if c == '/' && i+1 < n && src[i+1] == '/' {
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '*' {
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				if src[i] == '\n' {
					b.WriteByte('\n')
				}
				i++
			}
			if i+1 < n {
				i += 2
			}
			continue
		}
		if c == '\'' || c == '"' {
			q := c
			i++
			b.WriteByte(' ')
			for i < n && src[i] != q {
				if src[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if src[i] == '\n' {
					b.WriteByte('\n')
				}
				i++
			}
			if i < n {
				i++
			}
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func isJSIdentChar(c byte) bool {
	return (c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') ||
		c == '_' || c == '$'
}

// hasBareJSIdentUse 判断 cleaned 中是否存在对 sym 的裸标识符引用，
// 排除属性访问（.sym）与对象字面量键（sym:）。
func hasBareJSIdentUse(cleaned, sym string) bool {
	if sym == "" {
		return false
	}
	offset := 0
	for {
		idx := strings.Index(cleaned[offset:], sym)
		if idx < 0 {
			return false
		}
		pos := offset + idx
		end := pos + len(sym)
		offset = end

		if pos > 0 {
			prev := cleaned[pos-1]
			if isJSIdentChar(prev) || prev == '.' {
				continue
			}
		}
		if end < len(cleaned) && isJSIdentChar(cleaned[end]) {
			continue
		}
		// 跳过对象字面量键（紧跟空白后的单个冒号，不含三元运算符前常见的复杂表达式以外的情况）。
		j := end
		for j < len(cleaned) && (cleaned[j] == ' ' || cleaned[j] == '\t') {
			j++
		}
		if j < len(cleaned) && cleaned[j] == ':' {
			continue
		}
		return true
	}
}
