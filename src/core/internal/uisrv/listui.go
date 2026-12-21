package uisrv

// 列表视图配置 API —— 列配置（B2-3 / 决策 D17）与保存的搜索条件（B2-2 / 决策 D4）。
//
// 端点：
//
// GET /api/listui 取列表视图配置 {"columns": …, "filters": […], "markRead": bool}
// PUT /api/listui 局部更新（只覆盖请求里**真的带了**的键，与 /api/rewrite/config 同款契约）
// POST /api/listui 同上（前端历史习惯，PUT/POST 一视同仁）
//
// 为什么这两件事共用一个端点（PLAN §20）：
// 它们都是「列表窗口的显示 / 筛选偏好」，生命周期一致（换个 WebView2 profile、换台机器就该跟着走），
// 而且都要从「前端 localStorage」迁到「配置文件」—— 合一个文件、一对读写函数，
// 比再摊两套「一号一文件」的散件更好收拾。
//
// 落盘位置 = config.json **同目录**的 listui.json，走 atomicWriteFile
// （同目录临时文件 → fsync → rename，读者只会看到完整内容）。
// 目录直接取 configPath 的父目录 —— chooseConfigPath 已经处理好了
// 「全局目录 %APPDATA%\qing / QING_CONFIG_DIR 覆盖 / 旧版回退」三件事，这里不另建一套路径决策；
// 于是单测沿用既有的 t.Setenv("QING_CONFIG_DIR", dir) 隔离方式即自动生效。
//
// 刻意**不**放进 internal/proxy：列配置与保存的搜索条件都不参与抓包 / 改写判定，
// 内核的 MITM 主链路对它们一无所知 —— 放进 proxy 只会让「改一个界面偏好」也去碰抓包状态机。
//
// 语义上还有一条硬约定：**筛选的执行者始终是前端**（select 后的 passFilter 在浏览器里跑）。
// 内核只负责「原样存下来、原样交回去」，不解释 filter 的 type / matchType 取值 ——
// 见 SPEC/ref §10

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"qing/core/internal/i18n"
)

// listUIFileName 是列表视图配置的文件名（落在 config.json 同目录）。
const listUIFileName = "listui.json"

// ListUI 是列表视图的可持久化偏好。两个键各自独立更新。
type ListUI struct {
	// Columns 是列表列配置（前端 colState 的持久化形态）。
	// 为 nil 表示「从来没有存过列配置」—— 前端据此决定要不要做一次性迁移
	// （把老版本留在 localStorage 里的那份顶上来）。
	Columns *ListUIColumns `json:"columns"`
	// 空数组与 nil 对前端都表示「没有保存过条件」。
	Filters []SearchFilter `json:"filters"`
	//
	// 用 *bool 而不是 bool：必须能区分「请求里没带这个键」（沿用现值）与
	// 「显式写成 false」（用户把它关掉了）—— 后者与「缺失」落成同一个零值就永远关不掉。
	// nil（从未配置过）时由**前端**按出厂默认「开」处理，内核不替用户决定。
	MarkRead *bool `json:"markRead,omitempty"`

	// Tables 是「共享层列表」(table.qlist-table) 的列宽，按表 id 分片。
	// nil = 从未存过；合并语义：每个 PUT 只覆盖自己那几个 id，不会把别的表冲掉。
	Tables map[string]ListUITable `json:"tables,omitempty"`

	// QuickBar 是主窗口右上角快捷操作栏的排序与显隐配置。
	QuickBar *ListUIQuickBar `json:"quickbar,omitempty"`

	// Shortcuts 是主窗口快捷键自定义配置（高亮修饰键 + 覆盖映射）。
	Shortcuts *ListUIShortcuts `json:"shortcuts,omitempty"`
}

// ListUIQuickBar 是主窗口右上角快捷操作栏的排序与显隐配置。
type ListUIQuickBar struct {
	Order  []string `json:"order"`
	Hidden []string `json:"hidden"`
}

// ShortcutBinding 是一条可自定义快捷键的按键定义；Key 为空串表示显式解绑。
type ShortcutBinding struct {
	Ctrl  bool   `json:"ctrl"`
	Shift bool   `json:"shift"`
	Alt   bool   `json:"alt"`
	Meta  bool   `json:"meta"`
	Key   string `json:"key"`
}

// ListUIShortcuts 是主窗口快捷键自定义配置。
// Bindings 仅保存与默认不同的项；不存在表示使用默认，Key 为空表示已解绑。
type ListUIShortcuts struct {
	HlMod    string                     `json:"hlMod,omitempty"`
	Bindings map[string]ShortcutBinding `json:"bindings,omitempty"`
}

// ListUITable 是单张列表的完整列配置（QLIST 共享层：列宽 / 列序 / 显隐 / 排序）。
// 向后兼容旧版 listui.json（仅含 widths）。
type ListUITable struct {
	Widths  map[string]float64 `json:"widths"`            // 列 key → 像素宽度
	Order   []string           `json:"order,omitempty"`   // 列序（包含隐藏列）
	Visible []string           `json:"visible,omitempty"` // 可见列 key 列表（空 = 全部默认可见）
	Sort    *ListUISort        `json:"sort,omitempty"`    // 当前排序列与方向（nil = 默认顺序）
}

// ListUIColumns 是列表列配置。字段与前端 colState 一一对应。
type ListUIColumns struct {
	Visible []string           `json:"visible"` // 可见列的 key 列表
	Widths  map[string]float64 `json:"widths"`  // 列 key → 像素宽度
	// Order 是列序（B1-4 拖拽列序的结果）。空数组 = 用默认顺序。
	// ⚠ 它**包含隐藏列**（拖拽时把隐藏列挂在尾部），所以不能拿 Visible 推出来 ——
	// B2-3 从 localStorage 迁到后端时必须一起搬，否则用户的列序会静默丢失。
	Order []string   `json:"order"`
	Sort  ListUISort `json:"sort"` // 当前排序列与方向
}

// ListUISort 是列表当前的排序列与方向。
type ListUISort struct {
	Key string `json:"key"`
	Dir string `json:"dir"`
}

// capture_filter.searchFilters[] 逐字段一致（见 PLAN §1 D4 与 PLAN §20）。
//
// 见 SPEC/ref §10
//
// {"name":"…","options":{"options":[{"type":"url",
// "payload":{"keyword":"…","caseSensitive":false,"deepSearch":false,"matchType":"contains"},
// "isEnabled":true}],"logic":0}}
//
// 其中只有 type:"url" 与 matchType:"contains" 是直接观测到的取值；
// 其余标识符由前端按 captureSearchOptions 的历史键名与文档枚举【推断】补齐，见 index.html 的 FIND_TO_RQ。
type SearchFilter struct {
	Name    string            `json:"name"`
	Options SearchFilterGroup `json:"options"`
}

// SearchFilterGroup 是 searchFilters[] 里的 options 对象（一层名字不好起：
type SearchFilterGroup struct {
	Options []SearchFilterItem `json:"options"`
	// Logic 是组内条件之间的关系。0 = 与【推断】（全库只观测到 0，且文档说每组默认「与」）。
	Logic int `json:"logic"`
}

// SearchFilterItem 是一条条件。
type SearchFilterItem struct {
	Type      string              `json:"type"`
	Payload   SearchFilterPayload `json:"payload"`
	IsEnabled bool                `json:"isEnabled"`
}

// SearchFilterPayload 是一条条件的取值与匹配方式。
type SearchFilterPayload struct {
	Keyword       string `json:"keyword"`
	CaseSensitive bool   `json:"caseSensitive"`
	DeepSearch    bool   `json:"deepSearch"`
	MatchType     string `json:"matchType"`
}

// listUIPath 返回 listui.json 的落盘路径；空串 = 没有配置目录（例如单测里没设 QING_CONFIG_DIR）。
func (a *Server) listUIPath() string {
	if a.configPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.configPath), listUIFileName)
}

// listUILocked 取（必要时首次读盘）配置本体。调用方必须持有 listuiMu。
func (a *Server) listUILocked() *ListUI {
	if a.listui != nil {
		return a.listui
	}
	a.listui = &ListUI{}
	p := a.listUIPath()
	if p == "" {
		return a.listui
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return a.listui // 首次使用（或文件被删）→ 全空，不是错误
	}
	var cfg ListUI
	if uerr := json.Unmarshal(raw, &cfg); uerr != nil {
		// 解析失败**不覆盖**文件：用户下次保存时才会重写。
		// 与 config.json 的「半截 JSON = 配置全丢」是同一类事故，这里至少不让读失败顺带删数据。
		log.Printf("列表视图配置解析失败(%s): %v", p, uerr)
		return a.listui
	}
	a.listui = &cfg
	return a.listui
}

// saveListUILocked 落盘。调用方必须持有 listuiMu。
func (a *Server) saveListUILocked() {
	p := a.listUIPath()
	if p == "" {
		return
	}
	data, err := json.MarshalIndent(a.listui, "", "  ")
	if err != nil {
		log.Printf("列表视图配置序列化失败: %v", err)
		return
	}
	if err := atomicWriteFile(p, data, 0o644); err != nil {
		log.Printf("列表视图配置写入失败(%s): %v", p, err)
	}
}

// listUISnapshot 返回一份可以安全交出去的副本（外层切片都换新的），避免与后续写操作共享底层数组。
func (a *Server) listUISnapshot() *ListUI {
	a.listuiMu.Lock()
	defer a.listuiMu.Unlock()
	cur := a.listUILocked()
	out := &ListUI{Filters: append([]SearchFilter{}, cur.Filters...)}
	if cur.MarkRead != nil {
		v := *cur.MarkRead
		out.MarkRead = &v
	}
	if len(cur.Tables) > 0 {
		out.Tables = make(map[string]ListUITable, len(cur.Tables))
		for id, tb := range cur.Tables {
			w := make(map[string]float64, len(tb.Widths))
			for k, v := range tb.Widths {
				w[k] = v
			}
			cp := ListUITable{Widths: w}
			if len(tb.Order) > 0 {
				cp.Order = append([]string{}, tb.Order...)
			}
			if len(tb.Visible) > 0 {
				cp.Visible = append([]string{}, tb.Visible...)
			}
			if tb.Sort != nil && tb.Sort.Key != "" {
				s := *tb.Sort
				cp.Sort = &s
			}
			out.Tables[id] = cp
		}
	}
	if cur.Columns != nil {
		cols := *cur.Columns
		cols.Visible = append([]string{}, cols.Visible...)
		cols.Order = append([]string{}, cols.Order...)
		widths := make(map[string]float64, len(cols.Widths))
		for k, v := range cols.Widths {
			widths[k] = v
		}
		cols.Widths = widths
		out.Columns = &cols
	}
	if cur.QuickBar != nil {
		out.QuickBar = &ListUIQuickBar{
			Order:  append([]string{}, cur.QuickBar.Order...),
			Hidden: append([]string{}, cur.QuickBar.Hidden...),
		}
	}
	if cur.Shortcuts != nil {
		sc := &ListUIShortcuts{HlMod: cur.Shortcuts.HlMod}
		if len(cur.Shortcuts.Bindings) > 0 {
			sc.Bindings = make(map[string]ShortcutBinding, len(cur.Shortcuts.Bindings))
			for k, v := range cur.Shortcuts.Bindings {
				sc.Bindings[k] = v
			}
		}
		out.Shortcuts = sc
	}
	return out
}

// handleListUI 读写列表视图配置。
func (a *Server) handleListUI(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, a.listUISnapshot())

	case http.MethodPut, http.MethodPost:
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
			return
		}
		// 严格解析（DisallowUnknownFields）：列名 / 字段名写错时**当场报错**，
		// 而不是静默落一份「字段全空」的配置把用户原来的值冲掉。
		// 之所以敢用严格模式：index.html 是 embed 进 exe 的，前后端永远同一个版本发出去，
		// 不存在「新前端配旧后端」的兼容窗口。
		var in struct {
			Columns   *ListUIColumns          `json:"columns"`
			Filters   *[]SearchFilter         `json:"filters"`
			MarkRead  *bool                   `json:"markRead"`
			Tables    *map[string]ListUITable `json:"tables"`
			QuickBar  *ListUIQuickBar         `json:"quickbar"`
			Shortcuts *ListUIShortcuts        `json:"shortcuts"`
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		if in.Columns == nil && in.Filters == nil && in.MarkRead == nil && in.Tables == nil && in.QuickBar == nil && in.Shortcuts == nil {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrListuiFieldsRequired), http.StatusBadRequest)
			return
		}
		if in.Shortcuts != nil && in.Shortcuts.HlMod != "" && in.Shortcuts.HlMod != "alt" && in.Shortcuts.HlMod != "ctrl" {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrListuiHlmodInvalid), http.StatusBadRequest)
			return
		}

		a.listuiMu.Lock()
		cur := a.listUILocked()
		if in.Tables != nil {
			// 按表 id **合并**：一次只写自己那几张表，别的窗口的表不会被冲掉。
			if cur.Tables == nil {
				cur.Tables = map[string]ListUITable{}
			}
			for id, tb := range *in.Tables {
				if tb.Widths == nil {
					tb.Widths = map[string]float64{}
				}
				if tb.Sort != nil && tb.Sort.Key == "" {
					tb.Sort = nil
				}
				cur.Tables[id] = tb
			}
		}
		if in.Columns != nil {
			cols := *in.Columns
			// 空值统一成空容器：前端拿它直接迭代 / 索引，见到 null 得自己兜底，
			// 在这里兜掉更省事（与 /api/gateway 的 Folders 做法一致）。
			if cols.Visible == nil {
				cols.Visible = []string{}
			}
			if cols.Order == nil {
				cols.Order = []string{}
			}
			if cols.Widths == nil {
				cols.Widths = map[string]float64{}
			}
			cur.Columns = &cols
		}
		if in.Filters != nil {
			// 注意这里是「带了 filters 键」而不是「filters 非空」：
			// 前端删掉最后一个保存条件时发的就是 {"filters":[]}，语义是**清空**，不能当成什么都没说。
			fs := *in.Filters
			if fs == nil {
				fs = []SearchFilter{}
			}
			cur.Filters = fs
		}
		if in.MarkRead != nil {
			v := *in.MarkRead
			cur.MarkRead = &v
		}
		if in.QuickBar != nil {
			qb := *in.QuickBar
			if qb.Order == nil {
				qb.Order = []string{}
			}
			if qb.Hidden == nil {
				qb.Hidden = []string{}
			}
			cur.QuickBar = &qb
		}
		if in.Shortcuts != nil {
			sc := ListUIShortcuts{HlMod: in.Shortcuts.HlMod}
			if sc.HlMod == "" {
				sc.HlMod = "alt"
			}
			sc.Bindings = make(map[string]ShortcutBinding, len(in.Shortcuts.Bindings))
			for k, v := range in.Shortcuts.Bindings {
				sc.Bindings[k] = v
			}
			cur.Shortcuts = &sc
		}
		a.saveListUILocked()
		out := *cur
		if out.Filters == nil {
			out.Filters = []SearchFilter{}
		}
		cols := out.Columns
		qb := out.QuickBar
		sc := out.Shortcuts
		a.listuiMu.Unlock()

		writeJSON(w, 200, map[string]interface{}{
			"status":    "ok",
			"columns":   cols,
			"filters":   out.Filters,
			"quickbar":  qb,
			"shortcuts": sc,
		})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
