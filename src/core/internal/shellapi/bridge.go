package shellapi

import (
	"fmt"
	"strings"
)

// JS 桥的 HTTP 契约常量：端点路径与 token 头名。uisrv（工单 #6）的路由与
// 校验、以及 BridgeJS 模板，都以这里为单一定义源（一致性由测试锁定）。
const (
	// WindowBaseURL 是窗口操作端点的公共前缀。
	WindowBaseURL = "/api/shell/window"
	// WindowOpenURL / WindowCloseURL / WindowActivateURL 分别对应
	// Ops 的 Open / Close / Activate；请求体为 JSON {"name":"<Spec.Name>","id":"<实例 id 或空>"}。
	WindowOpenURL     = WindowBaseURL + "/open"
	WindowCloseURL    = WindowBaseURL + "/close"
	WindowActivateURL = WindowBaseURL + "/activate"
	// TokenHeader 是 /api/shell/* 的 token 校验头名（spec 复核修正②：uisrv 无
	// Origin 防护，跨域简单 POST 不受 CORS 拦截，必须凭随机 token 放行）。
	TokenHeader = "X-Qing-Shell-Token"
)

// 桥模板占位符：注入时由壳侧填充（RenderBridge）。
const (
	// TokenPlaceholder 填启动时生成的随机 token（仅桥与本地壳知晓）。
	// 壳侧须生成不含引号/反斜杠的字符（hex/base64url 即可），无需 JS 转义。
	TokenPlaceholder = "__QING_SHELL_TOKEN__"
	// SelfNamePlaceholder 填本窗在 Specs 表中的名字（主窗填 ""：主窗的自关闭
	// 函数不会被前端调用，壳侧对空名直接忽略）。
	SelfNamePlaceholder = "__QING_SHELL_SELF_NAME__"
	// SelfIDPlaceholder 填本窗的多实例 id（非多实例窗口填 ""）。
	SelfIDPlaceholder = "__QING_SHELL_SELF_ID__"
)

// bridgeHead 是桥源码的开窗赋值段之前的部分：占位符声明、post 收发原语与
// 三个形态化 helper（openFixed / activateFixed / closeSelf）。
const bridgeHead = `(function () {
  'use strict';
  // 壳加载完窗口后注入的本桥：把与 Windows 壳 Bind 同名的 window.* 函数
  // 实现为壳端点的薄封装。同步返回 true 表示请求已受理；内部 catch 一切异常
  // 返回 false。前端按同步 bool 消费，不等待请求结果。
  var TOKEN = '` + TokenPlaceholder + `';
  var SELF_NAME = '` + SelfNamePlaceholder + `';
  var SELF_ID = '` + SelfIDPlaceholder + `';
  var OPEN_URL = '` + WindowOpenURL + `';
  var CLOSE_URL = '` + WindowCloseURL + `';
  var ACTIVATE_URL = '` + WindowActivateURL + `';
  function post(url, name, id) {
    try {
      var xhr = new XMLHttpRequest();
      xhr.open('POST', url, true);
      xhr.setRequestHeader('Content-Type', 'application/json');
      xhr.setRequestHeader('` + TokenHeader + `', TOKEN);
      xhr.send(JSON.stringify({ name: name || '', id: id || '' }));
      return true;
    } catch (e) {
      return false;
    }
  }
  function openFixed(name) {
    return function () { return post(OPEN_URL, name, ''); };
  }
  function activateFixed(name) {
    return function () { return post(ACTIVATE_URL, name, ''); };
  }
  function closeSelf() {
    return post(CLOSE_URL, SELF_NAME, SELF_ID);
  }
  // —— 18 类开窗（由 bridgeWindowFnSource 遍历 Specs 生成，与 Windows 壳 Bind
  // 同名；多实例两类带实例 id）——
  // （多实例两类不得把 post 的第一实参写成字符串字面量——第一实参是端点 URL，
  // 工单 #9 冒烟才发现：曾误写成端点名 open 当 URL，请求落到不存在的相对路径
  // open 上 404，桥不消费响应照常 return true，窗口永远开不出来且无任何痕迹。
  // 赋值行因此改为 Specs 表驱动：单实例 openFixed(name)、多实例
  // post(OPEN_URL, name, id)——Specs 加行桥自动跟上，手写副本不再存在。）
`

// bridgeTail 是桥源码的开窗赋值段之后的部分：2 个置前别名 + 5 个子窗自关闭
// （这些名字不是 Spec.Name，是前端兼容别名/关闭别名，无表可循，保持手写）。
const bridgeTail = `  // —— 断点执行器置前（前端兼容别名；请求统一携带窗口的 Spec 名）——
  window.activateBreakpointExec = activateFixed('openBreakpointExecWindow');
  window.activateBreakpointResp = activateFixed('openBreakpointRespWindow');
  // —— 子窗自关闭（五个名字全量注入，一律关「本窗」；各页面只调自己的那个）——
  window.childWinClose = closeSelf;
  window.settingsWinClose = closeSelf;
  window.rewriteWinClose = closeSelf;
  window.detailWinClose = closeSelf;
  window.aiWinClose = closeSelf;
})();
`

// bridgeWindowFnSource 由 Specs 表生成 18 个开窗函数的 window.* 赋值行：
// 单实例窗口 = openFixed(name)（已存在则置前的端点封装）；多实例窗口 =
// 内联 function (id)，post 第一实参恒为 OPEN_URL 常量、第二实参才是 Spec 名
// 字面量（工单 #9 缺陷的根源防线：URL 与名字的错位在生成器里写死，不再靠
// 手抄）。顺序 = Specs 表序 = Windows 壳 main.go:322-411 的 Bind 顺序。
func bridgeWindowFnSource() string {
	var b strings.Builder
	for _, s := range Specs {
		if s.MultiInstance {
			fmt.Fprintf(&b, "  window.%s = function (id) { return post(OPEN_URL, '%s', id || ''); };\n", s.Name, s.Name)
		} else {
			fmt.Fprintf(&b, "  window.%s = openFixed('%s');\n", s.Name, s.Name)
		}
	}
	return b.String()
}

// BridgeJS 是注入每个窗口的 JS 桥源码模板（含占位符，注入前须经 RenderBridge 填充）。
//
// 开窗赋值段由 Specs 表生成（bridgeWindowFnSource），故是 var 而非 const：
// Go 的包级变量初始化按依赖序保证 Specs 先就绪；表初始化后不再变，运行期
// 语义与常量相同。生成消除了「Specs 加窗忘了改桥」这类手写漂移源。
//
// 设计要点（spec「JS 桥」节 + 复核修正①⑤）：
// - 与 Windows 壳 webview Bind 同名的 window.* 函数集：18 个开窗函数
// （Specs 表驱动）+ 2 个断点执行器置前函数 + 5 个子窗自关闭函数，
// 前端一行不改、typeof 探测自动激活。
// - 每个函数同步返回 true（已受理）或 false（内部 catch 一切异常）；
// 请求异步发出，前端按同步 bool 消费、不依赖请求结果。
// - 置前函数（activateBreakpointExec/activateBreakpointResp）是前端兼容别名：
// 请求体统一携带窗口的 Spec 名（activateBreakpointExec → openBreakpointExecWindow），
// 壳侧 Activate 的「置前失败就开窗」语义与 Windows Bind 一致。
// - 五个子窗自关闭函数全量注入到每个子窗，一律关闭「本窗」（body 携带注入时
// 填入的本窗身份）；各页面只调自己的那个，其余名字是冗余保险。
// - 窗口控制函数（最小化/最大化切换/自关/拖拽）与退出握手回调**不注入**：
// 前端探测不到即自动使用 mac 系统红绿灯标题栏，退出链走壳侧原生实现；
// 幽灵探测项同样不注入（Windows 从未 Bind，注入会让右键菜单多出菜单项）。
// - openRewriteEditWindow / openBreakpointEditWindow 的第二参数（规则/断点名）
// 在 Windows 壳只用于窗口标题，桥不转发（如需对齐标题由壳侧另行处理）。
var BridgeJS = bridgeHead + bridgeWindowFnSource() + bridgeTail

// RenderBridge 用实际 token 与本窗身份填充桥模板，返回可直接注入的脚本。
// token 须为不含引号/反斜杠的字符（壳侧生成 hex/base64url 即可）。
func RenderBridge(token, selfName, selfID string) string {
	s := strings.ReplaceAll(BridgeJS, TokenPlaceholder, token)
	s = strings.ReplaceAll(s, SelfNamePlaceholder, selfName)
	return strings.ReplaceAll(s, SelfIDPlaceholder, selfID)
}
