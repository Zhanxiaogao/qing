package uisrv

// 子窗首屏依赖裁剪。
//
// 背景：24 个子窗共用同一份 index.html，而 QRCode / CodeMirror(editor.bundle.js) /
// highlight.js 只有部分窗口真正使用；其余窗口每个都要下载+解析这 ~540 KB。
// 实测（隔离副本、同一 exe 用 QING_CHILD_LIBS 切 A/B、3 对交错）：
// · 无关窗 input→#bootMask.hide 中位 −290 ms（settings）、−322 ms（断点列表）；
// · 主窗 "/" 与 "/index.html" 原字节不变（下面显式跳过），file:// 不经过服务端、不受影响。
//
// 规则：
// · 只删「用不到」的静态 <script src> 标签，不移动/不重写其余字节 ⇒ 初始化顺序不变；
// · 依赖表来自代码检索 + 24 路功能定点验证（回退表单/编辑窗/主窗脚本均覆盖）；
// · 只处理已知子路由；未知路由 / 主窗 / 解析失败一律原字节返回；
// · 开关：QING_CHILD_LIBS=0/false/off/... 关闭（用于对照/排障），默认开启。

import (
	"bytes"
	"net/http"
	"os"
	"strings"
)

const childLibsEnv = "QING_CHILD_LIBS"

// childLibsEnabled 默认开启；只认显式否定值关闭（与 QING_UI_DISK 的约定一致）。
func childLibsEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(childLibsEnv))) {
	case "0", "false", "off", "no", "disable", "disabled":
		return false
	}
	return true
}

type childLibNeeds struct {
	qr            bool // qrcode.min.js
	editor        bool // editor.bundle.js (CodeMirror / window.QCM)
	hljs          bool // hljs.bundle.js
	detail        bool // detail.css + detail.js（仅主窗与 /detail 独立详情窗需要）
	rest          bool // rest.css + rest.js（仅主窗需要）
	ai            bool // ai_chat_settings.js + ai_cards_tasks.js（仅主窗与 /ai 需要）
	scripts       bool // rules_scripts.css + rules_scripts.js（仅主窗与脚本相关子窗需要）
	mirror        bool // rules_mirror.js（仅主窗与 /mirror 需要）
	throttleMcp   bool // rules_throttle_mcp.js（仅主窗、/ai 与 /throttlewin /mcpwin 需要）
	rewriteEditor bool // rules_rewrite_editor.js（仅主窗与 /rewrite /rewriteedit /dynassist 需要）
	toolWin       bool // tool_windows.js（仅主窗与 7 个工具子窗需要）
	detailDecode  bool // detail_ws_decode.js + detail_forms.js（仅主窗、/detail、/bpexec、/bpresp 需要）
	history       bool // history_workbench.js（仅主窗需要）
	hosts         bool // rules_hosts.css + rules_hosts.js（仅主窗与 /hostswin 需要）
	grpcWin       bool // grpc_proto.css + grpc_win.js（仅 /grpc 需要）
	protoWin      bool // grpc_proto.css + protobuf_win.js（仅 /protobuf 需要）
}

// childLibNeedsByRoute 是功能依赖核对后的子路由按需脚本清单。
var childLibNeedsByRoute = map[string]childLibNeeds{
	"/settings":     {ai: true, throttleMcp: true},
	"/breakpoint":   {},
	"/gateway":      {},
	"/mirror":       {mirror: true},
	"/script":       {scripts: true},
	"/rewrite":      {editor: true, hljs: true, rewriteEditor: true},
	"/bpedit":       {},
	"/ssl":          {},
	"/mcpwin":       {throttleMcp: true},
	"/throttlewin":  {throttleMcp: true},
	"/hostswin":     {throttleMcp: true, hosts: true},
	"/terminal":     {toolWin: true},
	"/devtools":     {toolWin: true},
	"/ipquery":      {toolWin: true},
	"/curlopt":      {toolWin: true},
	"/reverseproxy": {toolWin: true},
	"/upstream":     {},
	"/shortcuts":    {toolWin: true},
	"/codec":        {toolWin: true},
	"/grpc":         {editor: true, hljs: true, toolWin: true, grpcWin: true},
	"/protobuf":     {editor: true, hljs: true, toolWin: true, protoWin: true},
	"/dynassist":    {rewriteEditor: true},
	"/modassist":    {hljs: true, detail: true, detailDecode: true, rewriteEditor: true},

	"/qr": {qr: true},

	"/detail":      {editor: true, hljs: true, detail: true, detailDecode: true},
	"/bpexec":      {editor: true, hljs: true, detailDecode: true},
	"/bpresp":      {editor: true, hljs: true, detailDecode: true},
	"/rewriteedit": {editor: true, hljs: true, rewriteEditor: true},
	"/scriptedit":  {editor: true, hljs: true, scripts: true},
	"/scripttpl":   {hljs: true, scripts: true},
	"/ai":          {hljs: true, ai: true, throttleMcp: true},
}

var (
	childLibTagQR               = []byte(`<script src="/qrcode.min.js"></script>`)
	childLibTagEditor           = []byte(`<script src="/editor.bundle.js"></script>`)
	childLibTagHLJS             = []byte(`<script src="/hljs.bundle.js"></script>`)
	childLibTagDetailCSS        = []byte(`<link rel="stylesheet" href="/detail.css">`)
	childLibTagDetailJS         = []byte(`<script src="/detail.js"></script>`)
	childLibTagDetailViewers    = []byte(`<script src="/web/js/detail_viewers.js"></script>`)
	childLibTagDetailPreview    = []byte(`<script src="/web/js/detail_preview.js"></script>`)
	childLibTagDetailRender     = []byte(`<script src="/web/js/detail_render.js"></script>`)
	childLibTagRestCSS          = []byte(`<link rel="stylesheet" href="/rest.css">`)
	childLibTagRestJS           = []byte(`<script src="/rest.js"></script>`)
	childLibTagRestEditor       = []byte(`<script src="/web/js/rest_editor.js"></script>`)
	childLibTagRestResponse     = []byte(`<script src="/web/js/rest_response.js"></script>`)
	childLibTagRestWS           = []byte(`<script src="/web/js/rest_ws.js"></script>`)
	childLibTagRestSidebar      = []byte(`<script src="/web/js/rest_sidebar.js"></script>`)
	childLibTagAIChat           = []byte(`<script src="/web/js/ai_chat_settings.js"></script>`)
	childLibTagAISettingsDrawer = []byte(`<script src="/web/js/ai_settings_drawer.js"></script>`)
	childLibTagAICards          = []byte(`<script src="/web/js/ai_cards_tasks.js"></script>`)
	childLibTagAITasksSettings  = []byte(`<script src="/web/js/ai_tasks_settings.js"></script>`)
	childLibTagScriptsCSS       = []byte(`<link rel="stylesheet" href="/web/css/rules_scripts.css">`)
	childLibTagScripts          = []byte(`<script src="/web/js/rules_scripts.js"></script>`)
	childLibTagMirror           = []byte(`<script src="/web/js/rules_mirror.js"></script>`)
	childLibTagThrottleMcp      = []byte(`<script src="/web/js/rules_throttle_mcp.js"></script>`)
	childLibTagThrottleWin      = []byte(`<script src="/web/js/rules_throttle_win.js"></script>`)
	childLibTagRewriteEditor    = []byte(`<script src="/web/js/rules_rewrite_editor.js"></script>`)
	childLibTagFilterCertProxy  = []byte(`<script src="/web/js/rules_filter_cert_proxy.js"></script>`)
	childLibTagDynAssist        = []byte(`<script src="/web/js/rules_dyn_assist.js"></script>`)
	childLibTagModAssist        = []byte(`<script src="/web/js/rules_mod_assist.js"></script>`)
	childLibTagToolWindows      = []byte(`<script src="/web/js/tool_windows.js"></script>`)
	childLibTagToolShortcuts    = []byte(`<script src="/web/js/tool_shortcuts_export.js"></script>`)
	childLibTagDetailWS         = []byte(`<script src="/web/js/detail_ws_decode.js"></script>`)
	childLibTagDetailStatusTLS  = []byte(`<script src="/web/js/detail_status_tls.js"></script>`)
	childLibTagDetailForms      = []byte(`<script src="/web/js/detail_forms.js"></script>`)
	childLibTagHistory          = []byte(`<script src="/web/js/history_workbench.js"></script>`)
	childLibTagWorkbenchTree    = []byte(`<script src="/web/js/workbench_tree.js"></script>`)
	childLibTagWorkbenchPan     = []byte(`<script src="/web/js/workbench_panels.js"></script>`)
	childLibTagHostsCSS         = []byte(`<link rel="stylesheet" href="/web/css/rules_hosts.css">`)
	childLibTagHostsJS          = []byte(`<script src="/web/js/rules_hosts.js"></script>`)
	childLibTagGrpcProtoCSS     = []byte(`<link rel="stylesheet" href="/web/css/grpc_proto.css">`)
	childLibTagGrpcWinJS        = []byte(`<script src="/web/js/grpc_win.js"></script>`)
	childLibTagProtoWinJS       = []byte(`<script src="/web/js/protobuf_win.js"></script>`)
)

// trimIndexForChildRoute 按子路由裁剪无关的静态脚本与样式标签；
// 返回 ok=false 表示未知路由或主窗，调用方原字节返回。
func trimIndexForChildRoute(data []byte, route string) ([]byte, bool) {
	needs, ok := childLibNeedsByRoute[route]
	if !ok {
		return nil, false
	}
	out := data
	if !needs.qr {
		out = bytes.ReplaceAll(out, childLibTagQR, nil)
	}
	if !needs.editor {
		out = bytes.ReplaceAll(out, childLibTagEditor, nil)
	}
	if !needs.hljs {
		out = bytes.ReplaceAll(out, childLibTagHLJS, nil)
	}
	if !needs.detail {
		out = bytes.ReplaceAll(out, childLibTagDetailCSS, nil)
		out = bytes.ReplaceAll(out, childLibTagDetailJS, nil)
		out = bytes.ReplaceAll(out, childLibTagDetailViewers, nil)
		out = bytes.ReplaceAll(out, childLibTagDetailPreview, nil)
		out = bytes.ReplaceAll(out, childLibTagDetailRender, nil)
	}
	if !needs.rest {
		out = bytes.ReplaceAll(out, childLibTagRestCSS, nil)
		out = bytes.ReplaceAll(out, childLibTagRestJS, nil)
		out = bytes.ReplaceAll(out, childLibTagRestEditor, nil)
		out = bytes.ReplaceAll(out, childLibTagRestResponse, nil)
		out = bytes.ReplaceAll(out, childLibTagRestWS, nil)
		out = bytes.ReplaceAll(out, childLibTagRestSidebar, nil)
	}
	if !needs.ai {
		out = bytes.ReplaceAll(out, childLibTagAIChat, nil)
		out = bytes.ReplaceAll(out, childLibTagAISettingsDrawer, nil)
		out = bytes.ReplaceAll(out, childLibTagAICards, nil)
		out = bytes.ReplaceAll(out, childLibTagAITasksSettings, nil)
	}
	if !needs.scripts {
		out = bytes.ReplaceAll(out, childLibTagScriptsCSS, nil)
		out = bytes.ReplaceAll(out, childLibTagScripts, nil)
	}
	if !needs.mirror {
		out = bytes.ReplaceAll(out, childLibTagMirror, nil)
	}
	if !needs.throttleMcp {
		out = bytes.ReplaceAll(out, childLibTagThrottleMcp, nil)
		out = bytes.ReplaceAll(out, childLibTagThrottleWin, nil)
	}
	if !needs.rewriteEditor {
		out = bytes.ReplaceAll(out, childLibTagRewriteEditor, nil)
		out = bytes.ReplaceAll(out, childLibTagFilterCertProxy, nil)
		out = bytes.ReplaceAll(out, childLibTagDynAssist, nil)
		out = bytes.ReplaceAll(out, childLibTagModAssist, nil)
	}
	if !needs.toolWin {
		out = bytes.ReplaceAll(out, childLibTagToolWindows, nil)
		out = bytes.ReplaceAll(out, childLibTagToolShortcuts, nil)
	}
	if !needs.detailDecode {
		out = bytes.ReplaceAll(out, childLibTagDetailWS, nil)
		out = bytes.ReplaceAll(out, childLibTagDetailStatusTLS, nil)
		out = bytes.ReplaceAll(out, childLibTagDetailForms, nil)
	}
	if !needs.history {
		out = bytes.ReplaceAll(out, childLibTagHistory, nil)
		out = bytes.ReplaceAll(out, childLibTagWorkbenchTree, nil)
		out = bytes.ReplaceAll(out, childLibTagWorkbenchPan, nil)
	}
	if !needs.hosts {
		out = bytes.ReplaceAll(out, childLibTagHostsCSS, nil)
		out = bytes.ReplaceAll(out, childLibTagHostsJS, nil)
	}
	if !needs.grpcWin && !needs.protoWin {
		out = bytes.ReplaceAll(out, childLibTagGrpcProtoCSS, nil)
	}
	if !needs.grpcWin {
		out = bytes.ReplaceAll(out, childLibTagGrpcWinJS, nil)
	}
	if !needs.protoWin {
		out = bytes.ReplaceAll(out, childLibTagProtoWinJS, nil)
	}
	return out, true
}

// serveIndexWithChildLibs 只处理已知子路由；主窗（"/"、"/index.html"）由调用方跳过。
// 返回 false 表示「不归本函数处理」，调用方继续走原逻辑。
func serveIndexWithChildLibs(w http.ResponseWriter, data []byte, route string) bool {
	out, ok := trimIndexForChildRoute(data, route)
	if !ok {
		return false
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(out)
	return true
}
