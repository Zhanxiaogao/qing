// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Chinese (`zh`).
class AppLocalizationsZh extends AppLocalizations {
  AppLocalizationsZh([String locale = 'zh']) : super(locale);

  @override
  String get commonAdd => '添加';

  @override
  String get commonAll => '全部';

  @override
  String commonAllCount(int count) {
    return '全部 ($count)';
  }

  @override
  String get commonApply => '应用';

  @override
  String get commonCancel => '取消';

  @override
  String get commonClear => '清除';

  @override
  String get commonClearSearch => '清空搜索';

  @override
  String get commonClose => '关闭';

  @override
  String get commonConfirm => '确认';

  @override
  String get commonCopied => '已复制';

  @override
  String commonCopiedLabel(String label) {
    return '已复制 $label';
  }

  @override
  String get commonCopy => '复制';

  @override
  String get commonCopyFailed => '复制失败';

  @override
  String get commonDelete => '删除';

  @override
  String get commonDeselectAll => '取消全选';

  @override
  String get commonDesktopOnlyExport => '仅桌面版支持导出';

  @override
  String get commonDisabled => '未开启';

  @override
  String get commonDone => '完成';

  @override
  String get commonEdit => '编辑';

  @override
  String get commonEnabled => '已开启';

  @override
  String get commonExportFailed => '导出失败';

  @override
  String get commonFollowSystem => '跟随系统';

  @override
  String get commonImportFailed => '导入失败';

  @override
  String commonImportFailedErr(String err) {
    return '导入失败：$err';
  }

  @override
  String commonImportFailedHttp(int code) {
    return '导入失败 (HTTP $code)';
  }

  @override
  String get commonInvalidRespFormat => '响应格式异常';

  @override
  String get commonManage => '管理';

  @override
  String commonNetworkErr(String err) {
    return '网络异常：$err';
  }

  @override
  String get commonNoContent => '无内容';

  @override
  String get commonNoResponse => '无响应';

  @override
  String get commonNotStarted => '未启动';

  @override
  String get commonNothingToCopy => '没有可复制的内容';

  @override
  String get commonOff => '已关';

  @override
  String get commonOn => '已开';

  @override
  String commonOpenFolderFailed(Object msg) {
    return '打开文件夹失败：$msg';
  }

  @override
  String commonParseFailedHttp(int code) {
    return '解析失败 (HTTP $code)';
  }

  @override
  String get commonReady => '已就绪';

  @override
  String get commonRefresh => '刷新';

  @override
  String get commonReload => '重新加载';

  @override
  String commonReqFailedErr(String err) {
    return '请求失败：$err';
  }

  @override
  String get commonRetry => '重试';

  @override
  String commonRootCount(int count) {
    return '根目录 ($count)';
  }

  @override
  String get commonRunning => '运行中';

  @override
  String get commonSave => '保存';

  @override
  String commonSaveFailed(Object msg) {
    return '保存失败：$msg';
  }

  @override
  String commonSaveFailedHttp(int code) {
    return '保存失败 (HTTP $code)';
  }

  @override
  String get commonSaveFailedPlain => '保存失败';

  @override
  String commonSavedTo(Object path) {
    return '已保存到 $path';
  }

  @override
  String get commonSelectAll => '全选';

  @override
  String commonSelectedCount(int count) {
    return '已选 $count 项';
  }

  @override
  String get commonShowInFolder => '打开文件夹';

  @override
  String get commonStopped => '已停止';

  @override
  String get commonUnknown => '未知';

  @override
  String get commonUnnamed => '未命名';

  @override
  String commonUploadFailedHttp(int code) {
    return '上传失败 (HTTP $code)';
  }

  @override
  String get errInvalidJson => '请求体不是合法 JSON';

  @override
  String errInvalidLocale(Object mode) {
    return '不支持的语言模式：$mode';
  }

  @override
  String get errInvalidPng => 'PNG 数据无效';

  @override
  String get errMethodNotAllowed => '不支持的请求方法';

  @override
  String get localeSystem => '跟随系统';

  @override
  String get aboutAllDownloads => '发行产物（未匹配到当前架构专属包）';

  @override
  String get aboutApplyRecheck => '应用并重试';

  @override
  String get aboutAutoCheckSub => '每 24 小时最多静默检查一次正式版，仅显示提示徽章不弹窗打扰';

  @override
  String get aboutAutoCheckTitle => '启动时自动检查更新';

  @override
  String get aboutBrowserDlBtn => '浏览器';

  @override
  String get aboutCannotOpenBrowser => '无法打开浏览器';

  @override
  String get aboutCheckFailedTitle => '检查更新失败';

  @override
  String get aboutCheckUpdates => '检查更新';

  @override
  String get aboutCheckingBtn => '正在检查更新…';

  @override
  String get aboutCheckingRelease => '正在查询 GitHub 最新正式版…';

  @override
  String get aboutChecksumTitle => '完整性校验';

  @override
  String get aboutCopiedEnv => '已复制版本与环境信息';

  @override
  String get aboutCopiedEnvOpening => '已复制环境信息，正在打开 GitHub Issues';

  @override
  String aboutCopiedKv(String label, String val) {
    return '已复制$label：$val';
  }

  @override
  String aboutCopiedLinkSuffix(String err) {
    return '$err，已将链接复制到剪贴板';
  }

  @override
  String get aboutCopyEnvOpenIssue => '复制环境信息并前往反馈';

  @override
  String get aboutCopyEnvOpenIssueSub => '自动复制版本、机型、ABI 与内核状态后打开 GitHub Issues';

  @override
  String get aboutCopyEnvShort => '复制环境';

  @override
  String get aboutCustomMirrorHint => '输入自定义镜像前缀（以 / 结尾）';

  @override
  String aboutDevBuildBadge(String ver) {
    return '当前为开发构建 · 最新正式版 $ver';
  }

  @override
  String aboutDevBuildLatest(String ver) {
    return '当前为开发构建，最新正式版 $ver';
  }

  @override
  String aboutDlAttempt(int cur, int total, String src) {
    return '线路 $cur/$total · $src';
  }

  @override
  String get aboutDlCancelBtn => '取消下载';

  @override
  String get aboutDlDoneVerified => 'SHA256 校验通过，可立即安装';

  @override
  String aboutDlProgress(int pct, String done, String total, String speed) {
    return '下载中 $pct%（$done / $total · $speed）';
  }

  @override
  String aboutDlProgressNosize(String done, String speed) {
    return '下载中 $done（$speed）';
  }

  @override
  String get aboutDlReused => '已复用本地缓存中校验通过的安装包';

  @override
  String get aboutDlStarting => '正在连接下载源…';

  @override
  String get aboutDlVerifying => '正在校验 SHA256…';

  @override
  String get aboutDownloadBtn => '下载';

  @override
  String get aboutEnvCardTitle => '版本与环境信息';

  @override
  String get aboutFeedbackItemSub => '提交 Bug 报告或功能建议（支持附带环境信息）';

  @override
  String get aboutFeedbackSub => '提 Issue 时附上环境信息可显著加快定位速度';

  @override
  String get aboutFeedbackTitle => '问题反馈';

  @override
  String aboutFooterTagline(String ver) {
    return '$ver · 仅限合法授权调试使用';
  }

  @override
  String aboutFoundNewVer(String ver) {
    return '发现新版本 $ver';
  }

  @override
  String get aboutGithubHome => 'GitHub 项目主页';

  @override
  String get aboutIgnoreVerBtn => '忽略此版本';

  @override
  String get aboutIgnoredVerSub => '不再在设置卡片与导航栏显示该版本提醒';

  @override
  String aboutIgnoredVerTitle(String ver) {
    return '已忽略版本 $ver';
  }

  @override
  String get aboutInappDlBtn => '下载安装';

  @override
  String get aboutInstallNowBtn => '立即安装';

  @override
  String aboutLastCheck(String time) {
    return '上次检查：$time';
  }

  @override
  String get aboutLastCheckFailed => '上次检查失败 · 点击重新检查';

  @override
  String get aboutLblCoreEngine => '内核引擎';

  @override
  String get aboutLblDevice => '设备型号';

  @override
  String get aboutLblLicense => '开源协议';

  @override
  String get aboutLblPackage => '应用包名';

  @override
  String get aboutLblPlatform => '运行平台';

  @override
  String get aboutLblSignature => '签名状态';

  @override
  String get aboutLblVersion => '当前版本';

  @override
  String get aboutLicCopiedAll => '已复制许可全文';

  @override
  String get aboutLicCopyAll => '复制全文';

  @override
  String get aboutLicFlutterSub => '查看框架与社区依赖库的完整授权文本';

  @override
  String get aboutLicFlutterTitle => 'Flutter 与 Dart 依赖许可';

  @override
  String get aboutLicMitSub => '读取 APK 内置的 LICENSE 全文';

  @override
  String get aboutLicMitTitle => '项目开源协议（MIT License）';

  @override
  String get aboutLicReadFail => '未能读取许可文件';

  @override
  String get aboutLicRepoOnline => '在线查看源代码仓库';

  @override
  String get aboutLicThirdSub => '读取 APK 内置的 THIRD_PARTY_NOTICES.md';

  @override
  String get aboutLicThirdTitle => '第三方开源组件声明';

  @override
  String get aboutLicViewMd => '排版视图';

  @override
  String get aboutLicViewRaw => '查看原文';

  @override
  String get aboutLicensesSub => 'MIT 协议、第三方组件声明与 Flutter 依赖许可';

  @override
  String get aboutLicensesTitle => '开源许可';

  @override
  String aboutNewVerFound(String ver, String time) {
    return '发现新版本 $ver · $time';
  }

  @override
  String get aboutNoBrowserCopied => '无法调用系统浏览器，已将链接复制到剪贴板';

  @override
  String get aboutOpenCnReleases => '国内镜像页';

  @override
  String get aboutOpenIssuesDirect => '直接打开 GitHub Issues';

  @override
  String get aboutOpenIssuesDirectSub => '前往问题与建议模板选择页';

  @override
  String get aboutOpenOfficialBtn => '打开官方原链';

  @override
  String get aboutOpenReleaseOne => '前往 Release 页面';

  @override
  String get aboutOpenReleasesAll => '前往 Releases 页面';

  @override
  String aboutOtherPlatforms(int count) {
    return '其他平台产物（$count 项）';
  }

  @override
  String aboutPillAbi(String abi) {
    return '架构 $abi';
  }

  @override
  String aboutPillCurrent(String tag) {
    return '当前 $tag';
  }

  @override
  String aboutPillLatest(String tag) {
    return '最新 $tag';
  }

  @override
  String get aboutPillProxyDirect => '直连';

  @override
  String get aboutPillProxySystem => '系统代理';

  @override
  String get aboutPillProxyUpstream => '二级代理';

  @override
  String aboutPillPublished(String date) {
    return '发布 $date';
  }

  @override
  String aboutPillSource(String src) {
    return '来源 $src';
  }

  @override
  String get aboutPrivDiscBody =>
      'Qing 基于 MIT License 开源提供，不对软件的适用性或无缺陷作任何明示或默示担保。请仅在你拥有或获得明确授权的设备、网络与应用上进行调试测试，严禁用于任何违法违规用途。';

  @override
  String get aboutPrivDiscTitle => '开源许可与免责声明';

  @override
  String get aboutPrivLocalBody =>
      '本工具的所有流量捕获、HTTPS 解密、规则重写与会话历史默认均在你的设备本地处理与存储，不会向开发者或任何第三方服务器上传抓包内容。在协同模式下，流量仅发送至你主动配对的桌面端地址。';

  @override
  String get aboutPrivLocalTitle => '本地抓包与零上传';

  @override
  String get aboutPrivNoTelBody =>
      '应用不包含任何广告 SDK、行为埋点、崩溃遥测或设备画像上报逻辑。所有运行偏好（主题、强调色、过滤规则、配对信息等）均仅保存在本机应用私有目录中。';

  @override
  String get aboutPrivNoTelTitle => '无遥测与广告';

  @override
  String get aboutPrivPermBody =>
      '• VPN 权限：用于本机流量接管与分析；\n• 应用列表查询：仅用于「分应用抓包过滤」与展示请求来源应用；\n• 相机权限：仅在协同扫码配对桌面端时按需申请；\n• 悬浮窗 / 通知权限：仅用于抓包状态展示与断点快捷操作。';

  @override
  String get aboutPrivPermTitle => '系统权限用途说明';

  @override
  String get aboutPrivSecSub => '了解漏洞报告与安全响应流程';

  @override
  String get aboutPrivSecTitle => '查看项目安全策略（SECURITY.md）';

  @override
  String get aboutPrivUpdBody =>
      '仅在启用「启动时自动检查更新」或你手动点击「检查更新」时，应用才会向 GitHub 官方接口（api.github.com）发起一次只读 GET 请求以获取最新正式版信息；不携带任何账号凭据、设备唯一标识或抓包数据。你可随时在「关于」页关闭自动检查。';

  @override
  String get aboutPrivUpdTitle => '检查更新联网说明';

  @override
  String get aboutPrivacySub => '本地抓包数据说明、无遥测政策与免责声明';

  @override
  String get aboutPrivacyTitle => '隐私与合规说明';

  @override
  String get aboutRateLimited => '请求频率受限';

  @override
  String get aboutRecDownloads => '推荐下载（已匹配当前设备架构）';

  @override
  String get aboutRecheck => '重新检查';

  @override
  String get aboutRecommendedBadge => '推荐';

  @override
  String get aboutReleaseNotesTitle => '更新说明';

  @override
  String get aboutReleasesPage => 'Releases 发行页';

  @override
  String get aboutReleasesSub => '查看全部历史版本、校验和与多平台安装包';

  @override
  String get aboutShaVerifiedBadge => 'SHA256 已校验';

  @override
  String get aboutSourceLabel => '更新源';

  @override
  String get aboutSrcAuto => '自动';

  @override
  String get aboutSrcCn => '国内加速';

  @override
  String get aboutSrcCustom => '自定义';

  @override
  String get aboutSrcGithub => 'GitHub 直连';

  @override
  String get aboutSrcNameCnb => 'CNB 国内直链';

  @override
  String get aboutSrcNameCustom => '自定义镜像';

  @override
  String get aboutSrcNameGithub => 'GitHub 原链';

  @override
  String get aboutSrcNameGithubApi => 'GitHub API';

  @override
  String get aboutSrcNameGithubRaw => 'GitHub Raw';

  @override
  String get aboutSrcNameJsdelivrCdn => '国内 CDN (jsDelivr)';

  @override
  String get aboutSrcNameJsdelivrFastly => '国内 CDN (Fastly)';

  @override
  String get aboutSrcNameMirror => '公益加速镜像';

  @override
  String get aboutSrcNamePages => 'GitHub Pages';

  @override
  String get aboutTitle => '关于';

  @override
  String get aboutUnsignedBadge => '未签名';

  @override
  String get aboutUnsignedWarn =>
      '提示：当前产物标注为未签名（unsigned），无法直接覆盖安装正式签名版；安装前请核对签名来源。';

  @override
  String aboutUpToDate(String time) {
    return '已是最新版本 · $time';
  }

  @override
  String get aboutUpToDateTitle => '当前已是最新版本';

  @override
  String get aboutValDesktopCollab => '桌面端协同';

  @override
  String get aboutValLocalStandalone => '本机单体';

  @override
  String get aboutViewCurNotes => '查看当前版本更新说明';

  @override
  String aboutViewCurPkgs(int count) {
    return '重新下载 / 查看安装包（$count 项）';
  }

  @override
  String aboutViewNewVer(String ver) {
    return '查看新版本 $ver';
  }

  @override
  String get accentBlue => '蓝色';

  @override
  String get accentBrown => '棕色';

  @override
  String get accentChocolate => '巧克力';

  @override
  String get accentCoral => '珊瑚色';

  @override
  String get accentDefaultYellow => '默认黄';

  @override
  String get accentForestGreen => '森绿色';

  @override
  String get accentGraphite => '石墨灰';

  @override
  String get accentGreen => '绿色';

  @override
  String get accentIndigo => '靛青色';

  @override
  String get accentOlive => '橄榄色';

  @override
  String get accentOrange => '橙色';

  @override
  String get accentPink => '粉色';

  @override
  String get accentPurple => '紫色';

  @override
  String get accentRed => '红色';

  @override
  String get accentTeal => '青色';

  @override
  String get accentYellow => '黄色';

  @override
  String get appTagline => '开源跨平台 HTTP/HTTPS 抓包与网络调试工具';

  @override
  String get appFilterAllModeHint =>
      '当前策略为「全部应用」（自动排除 Qing 自身，避免回环）。\n如需只抓单个测试 App 或排除聊天/系统应用，请切换为「仅抓选中」或「跳过选中」。';

  @override
  String get appFilterClearSelection => '清空选择';

  @override
  String get appFilterErrAllowlistEmpty => '「仅抓选中」模式下请至少选择 1 个应用，或切换为「全部应用」';

  @override
  String get appFilterModeAll => '全部应用';

  @override
  String get appFilterModeBlacklist => '跳过选中';

  @override
  String get appFilterModeWhitelist => '仅抓选中';

  @override
  String get appFilterReapplyFallback => '未完成 VPN 授权或重启未生效';

  @override
  String appFilterSaveErr(String err) {
    return '保存分应用策略失败：$err';
  }

  @override
  String get appFilterSavedOnly => '已保存分应用过滤策略';

  @override
  String get appFilterSavedReapplied => '已保存分应用策略并重新应用到 VPN';

  @override
  String appFilterSavedRestartFail(String err) {
    return '分应用策略已保存，但重启 VPN 失败：$err';
  }

  @override
  String get appFilterSearchHint => '搜索应用名称或包名…';

  @override
  String appFilterSelectedAppsCount(int count) {
    return '已选 $count 个应用';
  }

  @override
  String get appFilterSystemApps => '系统应用';

  @override
  String get appFilterTitle => '分应用抓包过滤';

  @override
  String get appearanceAccentButton => '强调色按钮效果';

  @override
  String get appearanceAccentCustom => '自定义';

  @override
  String get appearanceAccentHint => '默认与桌面端一致为琥珀黄 #FCB334，切换后同步更新悬浮窗配色。';

  @override
  String get appearanceAccentTitle => '主题强调色';

  @override
  String get appearanceCustomAccentError => '请输入合法 HEX（如 #1e88e5）';

  @override
  String get appearanceCustomAccentLabel => '十六进制颜色';

  @override
  String get appearanceCustomAccentTitle => '自定义强调色 (HEX)';

  @override
  String get appearanceLanguage => '界面语言';

  @override
  String get appearanceLanguageHint =>
      '选择「跟随系统」时将自动匹配系统语言（未支持语言回退为英文）；切换后立即生效。';

  @override
  String get appearancePreview => '实时预览';

  @override
  String get appearanceThemeDark => '深色';

  @override
  String get appearanceThemeLight => '浅色';

  @override
  String get appearanceThemeMode => '外观模式';

  @override
  String get appearanceThemeSystemHint => '选择「跟随系统」时将自动同步 Android 深浅色模式。';

  @override
  String get appearanceTitle => '外观与主题';

  @override
  String get breakpointAbortAllBtn => '全部中止';

  @override
  String breakpointAbortAllMsg(int count) {
    return '确定中止当前全部 $count 条挂起请求吗？';
  }

  @override
  String get breakpointAbortAllTitle => '全部中止挂起断点';

  @override
  String get breakpointAbortReq => '中止请求';

  @override
  String get breakpointAbortShort => '中止';

  @override
  String breakpointAbortedCount(int count) {
    return '已中止 $count 条挂起断点';
  }

  @override
  String get breakpointAbortedOne => '已中止该请求';

  @override
  String get breakpointAddField => '新增字段';

  @override
  String get breakpointAddParam => '添加参数';

  @override
  String get breakpointAddShort => '新增';

  @override
  String get breakpointApplyReplace => '应用替换';

  @override
  String get breakpointApplyResume => '应用修改并放行';

  @override
  String breakpointBatchDeleteMsg(int count) {
    return '确定删除已选中的 $count 条断点规则吗？此操作无法撤销。';
  }

  @override
  String get breakpointBatchDeleteTitle => '批量删除断点规则';

  @override
  String breakpointBodyFileReplaced(String name) {
    return '已将正文替换为文件「$name」，点击放行后生效';
  }

  @override
  String breakpointBodyMeta(String kind, String size, String repl) {
    return '正文：$kind · $size$repl';
  }

  @override
  String get breakpointBodyReplacedSuffix => ' · 已替换文件';

  @override
  String breakpointDefaultNamePrefix(String target) {
    return '断点 $target';
  }

  @override
  String get breakpointDeleteFolderTip => '删除文件夹（规则移回根目录）';

  @override
  String breakpointDeleteMsg(String title) {
    return '确定删除断点规则「$title」吗？此操作无法撤销。';
  }

  @override
  String get breakpointDeleteRowTip => '删除此行';

  @override
  String get breakpointDeleteTitle => '删除断点规则';

  @override
  String breakpointDeletedCount(int count) {
    return '已删除 $count 条断点规则';
  }

  @override
  String get breakpointDimAny => '默认(URL)';

  @override
  String get breakpointDimHost => '仅域名';

  @override
  String get breakpointDimRegex => '正则表达式';

  @override
  String get breakpointDimUrl => '完整 URL';

  @override
  String breakpointEditFormJsonTitle(String name) {
    return '编辑表单 JSON「$name」';
  }

  @override
  String get breakpointEditJsonTip => '作为 JSON 弹窗编辑';

  @override
  String breakpointEditPartTitle(int idx, String name) {
    return '编辑分段 #$idx$name';
  }

  @override
  String get breakpointEditResume => '编辑并放行';

  @override
  String get breakpointEditText => '编辑文本';

  @override
  String get breakpointEditorEditTitle => '编辑断点规则';

  @override
  String get breakpointEditorNewTitle => '新建断点规则';

  @override
  String get breakpointEmptyMasterOff => '断点总开关尚未开启';

  @override
  String get breakpointEmptyNoPending => '当前无挂起断点';

  @override
  String breakpointEmptyPendingSub(int sec) {
    return '当前默认挂起超时：$sec 秒（右上角菜单可调）。\n后台命中断点时自动弹出高优通知并提供放行/中止操作。';
  }

  @override
  String get breakpointEmptyResolvedHint => '下方可查看最近已处置或已超时失效的断点记录。';

  @override
  String get breakpointEmptyRulesSub =>
      '点击右下角「新建断点」添加 URL/域名/正则或高级过滤表达式（支持请求、响应或双阶段拦截）。';

  @override
  String get breakpointEmptyRulesTitle => '暂无断点规则';

  @override
  String get breakpointEnableWildcard => '启用通配符（* / ?）';

  @override
  String get breakpointErrBytesFail => '拉取正文字节失败（断点可能已超时）';

  @override
  String breakpointErrFilterSyntax(String err) {
    return '过滤表达式有误：$err';
  }

  @override
  String get breakpointErrInvalidJson => '当前正文不是合法 JSON';

  @override
  String get breakpointErrNeedFilter => '请填写高级过滤表达式';

  @override
  String get breakpointErrNeedPhase => '请至少勾选「请求」或「响应」其中一个阶段';

  @override
  String get breakpointErrNeedUrlMatch => '请填写 URL 匹配表达式';

  @override
  String get breakpointErrPartBytes => '拉取分段字节失败（断点可能已超时）';

  @override
  String get breakpointErrPartText => '拉取分段文本失败（断点可能已超时）';

  @override
  String get breakpointErrPreviewFail => '拉取正文预览失败（断点可能已超时）';

  @override
  String get breakpointErrTextNotJson => '当前文本不是合法 JSON';

  @override
  String get breakpointExecTitleReq => '断点执行器 · 请求阶段';

  @override
  String get breakpointExecTitleResp => '断点执行器 · 响应阶段';

  @override
  String get breakpointExportBinary => '导出二进制';

  @override
  String breakpointExportedCount(int count) {
    return '已导出 $count 条断点规则';
  }

  @override
  String breakpointExportedFile(String name) {
    return '已导出 $name';
  }

  @override
  String get breakpointExtended60s => '已延长挂起时间 +60 秒';

  @override
  String get breakpointFallbackName => '断点';

  @override
  String get breakpointFileFmtUnsupported => '文件格式不支持';

  @override
  String get breakpointFilterEnterExpr => '请输入过滤表达式';

  @override
  String get breakpointFilterExprHint =>
      '例：host == \"api.example.com\" && path contains \"/pay\"';

  @override
  String get breakpointFilterExprLabel => '过滤表达式 (Filter)';

  @override
  String get breakpointFilterValidOk => '表达式语法校验通过';

  @override
  String get breakpointFirst64kText => '前 64KB 文本';

  @override
  String get breakpointFmtEditJsonTip => '格式化编辑 JSON';

  @override
  String get breakpointFoldersSub => '支持新建、整组启停、重命名、排序与删除';

  @override
  String get breakpointFoldersTitle => '断点文件夹管理';

  @override
  String breakpointFormFieldsSec(int count) {
    return '表单字段 ($count) · 内嵌 JSON 支持弹窗格式化编辑';
  }

  @override
  String get breakpointFormKvMode => '表单键值态';

  @override
  String get breakpointGone => '已超时或已放行';

  @override
  String breakpointHeadersCountMode(String title, String mode) {
    return '$title ($mode)';
  }

  @override
  String breakpointHexTrunc(String shown, String total) {
    return '…（仅展示前 $shown，共 $total）';
  }

  @override
  String get breakpointHideHex => '隐藏 Hex';

  @override
  String breakpointHitSeqFallback(int seq) {
    return '断点 #$seq';
  }

  @override
  String get breakpointImageDecodeHint => '无法解码图片，可尝试 Hex 预览或导出查看。';

  @override
  String breakpointImagePreviewSize(String size) {
    return '图片预览 ($size)';
  }

  @override
  String get breakpointImportEmpty => '没有可导入的有效断点规则';

  @override
  String breakpointImportInvalidJson(String err) {
    return '文件不是合法 JSON：$err';
  }

  @override
  String get breakpointImportNoList => '文件中未找到断点规则列表';

  @override
  String breakpointImportedCount(int count) {
    return '已导入 $count 条断点规则';
  }

  @override
  String get breakpointInterceptReq => '拦截请求阶段 (Request)';

  @override
  String get breakpointInterceptResp => '拦截响应阶段 (Response)';

  @override
  String get breakpointJsonFormat => 'JSON 格式化';

  @override
  String get breakpointKeyHint => '字段名';

  @override
  String get breakpointLblReqUrl => '请求 URL';

  @override
  String get breakpointLblStatusCode => '状态码';

  @override
  String get breakpointLblStatusPhrase => '状态短语 (如 OK)';

  @override
  String breakpointLoadErrEx(String err) {
    return '读取断点配置异常：$err';
  }

  @override
  String get breakpointLoadErrLock => '无法从本地内核读取断点规则，已锁定写入以防覆盖原有规则。';

  @override
  String get breakpointLoadFailTitle => '加载断点配置失败';

  @override
  String get breakpointMatchDimLabel => '匹配维度';

  @override
  String get breakpointMenuExport => '导出断点 (.config)';

  @override
  String get breakpointMenuImport => '导入断点 (.config)';

  @override
  String breakpointMenuTimeoutSec(int sec) {
    return '挂起超时 (${sec}s)';
  }

  @override
  String get breakpointModeAdvFilter => '高级过滤表达式';

  @override
  String get breakpointModeStdUrl => '标准 URL 匹配';

  @override
  String get breakpointModeText => '文本';

  @override
  String breakpointMoveToFolderTitle(int count) {
    return '移动 $count 条规则到文件夹';
  }

  @override
  String breakpointMultipartMeta(int count, String size) {
    return 'Multipart 分段 ($count · $size)';
  }

  @override
  String get breakpointNoFolders => '暂无断点文件夹。';

  @override
  String get breakpointNoMatchRulesSub => '可尝试清空搜索词或切换文件夹查看。';

  @override
  String get breakpointNoMatchRulesTitle => '没有匹配的断点规则';

  @override
  String get breakpointNoQueryParams => '当前 URL 无 Query 参数，点右上角可添加。';

  @override
  String breakpointNonInlineBody(String kind, String ct, String size) {
    return '当前正文为非内联内容（$kind$ct，$size）。';
  }

  @override
  String breakpointPartFileReplaced(int idx, String name) {
    return '已将分段 #$idx 替换为「$name」';
  }

  @override
  String get breakpointPartUpdated => '已更新分段内容，点击放行后生效';

  @override
  String get breakpointPhaseReq => '请求阶段';

  @override
  String breakpointPhaseResp(int code) {
    return '响应 ($code)';
  }

  @override
  String get breakpointPickFileReplace => '选文件替换';

  @override
  String get breakpointPreviewImg => '预览图片';

  @override
  String get breakpointRawHeadersHint => '每行格式 Key: Value';

  @override
  String get breakpointReadonly64kHint => '只读预览（前 64KB，放行不会覆盖原报文）：';

  @override
  String breakpointRecentResolvedSec(int count) {
    return '最近已处置 / 超时失效 ($count)';
  }

  @override
  String get breakpointRenameTitle => '重命名断点规则';

  @override
  String get breakpointReplaceFile => '替换文件';

  @override
  String get breakpointReplaceImagePreview => '替换图片预览';

  @override
  String get breakpointReplaceWhole => '整包替换';

  @override
  String get breakpointReplaceWithLocal => '用本地文件替换';

  @override
  String get breakpointReplacedTag => '已替换';

  @override
  String breakpointReplacedWithLocalFile(String suffix) {
    return '已用本地文件替换正文$suffix';
  }

  @override
  String get breakpointResetDefault60 => '恢复默认(60s)';

  @override
  String get breakpointResumeAllBtn => '全部放行';

  @override
  String get breakpointResumeRaw => '原样放行';

  @override
  String breakpointResumedCount(int count) {
    return '已原样放行 $count 条挂起断点';
  }

  @override
  String get breakpointResumedOne => '已原样放行';

  @override
  String get breakpointSaveBlocked => '断点配置尚未成功载入，已禁止写回以防覆盖旧规则';

  @override
  String breakpointSaveErr(String err) {
    return '保存断点配置失败：$err';
  }

  @override
  String get breakpointSaveRuleBtn => '保存断点规则';

  @override
  String get breakpointSearchHint => '搜索断点名称、URL、表达式或文件夹…';

  @override
  String breakpointSelectedCount(int count) {
    return '已选 $count 条断点';
  }

  @override
  String get breakpointShowHex => 'Hex 预览';

  @override
  String get breakpointStateAborted => '已中止';

  @override
  String get breakpointStateResumed => '已放行';

  @override
  String get breakpointStateTimeout => '已失效';

  @override
  String get breakpointSwitchFormKv => '切为表单键值';

  @override
  String get breakpointSwitchKvTable => '切回键值表';

  @override
  String get breakpointSwitchRawText => '原始文本';

  @override
  String get breakpointSynced => '草稿已同步';

  @override
  String get breakpointSyncing => '同步中…';

  @override
  String breakpointTabPending(int count) {
    return '挂起队列 ($count)';
  }

  @override
  String breakpointTabRules(int count) {
    return '断点规则 ($count)';
  }

  @override
  String get breakpointTabStatus => '状态';

  @override
  String get breakpointTabUrlParams => 'URL/参数';

  @override
  String get breakpointTapZoomImage => '轻触图片可全屏双指缩放预览';

  @override
  String get breakpointTimeoutDesc =>
      '超过该时间未处置的断点将自动原样放行（范围 5~600 秒，填 0 恢复默认 60 秒）。';

  @override
  String get breakpointTimeoutResetOk => '已恢复默认超时 60 秒';

  @override
  String get breakpointTimeoutSecLabel => '超时秒数';

  @override
  String breakpointTimeoutSetOk(int sec) {
    return '已设置断点超时为 $sec 秒';
  }

  @override
  String get breakpointTimeoutTitle => '断点默认挂起超时';

  @override
  String get breakpointTitle => '断点拦截';

  @override
  String breakpointToggledCount(String state, int count) {
    return '已$state $count 条断点';
  }

  @override
  String get breakpointUndo => '撤销';

  @override
  String get breakpointUrlHostMatch => 'URL / 域名匹配';

  @override
  String get breakpointValHint => '字段值';

  @override
  String get breakpointValidateExpr => '校验表达式';

  @override
  String get breakpointValidating => '校验中…';

  @override
  String breakpointWaitingCount(int count) {
    return '共 $count 条等待处置';
  }

  @override
  String get captureListAddManageDesktop => '添加或管理桌面端';

  @override
  String get captureListAddNote => '添加备注';

  @override
  String get captureListAllMarkedRead => '当前列表已全部标为已阅';

  @override
  String get captureListAllMethods => '全部方法';

  @override
  String get captureListAppFilterTip => '分应用抓包过滤';

  @override
  String get captureListApplyFilterSort => '应用筛选与排序';

  @override
  String captureListArchiveFail(String err) {
    return '归档失败：$err';
  }

  @override
  String captureListArchivedCount(String count) {
    return '已归档 $count 条会话到历史记录';
  }

  @override
  String get captureListBarDiff => '对比';

  @override
  String get captureListBarHighlight => '高亮';

  @override
  String get captureListBarMarkRead => '标已阅';

  @override
  String get captureListBarSaveHistory => '存历史';

  @override
  String captureListBatchDeleteMsg(int count) {
    return '确定删除已选中的 $count 条抓包会话吗？此操作无法撤销。';
  }

  @override
  String get captureListBatchDeleteTitle => '批量删除会话';

  @override
  String captureListBatchEditNoteTitle(int count) {
    return '批量编辑备注 ($count 条)';
  }

  @override
  String captureListBatchHighlightSub(int count) {
    return '将应用于已选中的 $count 条会话';
  }

  @override
  String get captureListBatchHighlightTitle => '批量设置高亮';

  @override
  String get captureListBatteryBannerNormal =>
      '建议开启「忽略电池优化」，防止切后台或息屏时 VPN 被系统省电断开';

  @override
  String get captureListBatteryBannerRestricted =>
      '系统已限制后台运行，请解除后台限制并开启「忽略电池优化」';

  @override
  String captureListBpBannerPending(int count) {
    return '断点挂起中（$count 条），点击立即处理';
  }

  @override
  String get captureListBtnStartCapture => '开始抓包';

  @override
  String get captureListBtnStopCapture => '停止抓包';

  @override
  String get captureListByAppLabel => '按应用';

  @override
  String get captureListCaCertMgmt => 'CA 证书管理';

  @override
  String get captureListCaseSensitive => '区分大小写 Aa';

  @override
  String get captureListCertMgmtBtn => '证书管理';

  @override
  String get captureListChipErr => '错误/4xx+';

  @override
  String get captureListChipHighlighted => '高亮/备注';

  @override
  String get captureListChipIntercepted => '已拦截';

  @override
  String get captureListClearListFail => '清空列表失败，请确认本地内核已就绪';

  @override
  String captureListClearListMsg(int count) {
    return '确定清空当前全部已捕获流量（共 $count 条）吗？此操作无法撤销。';
  }

  @override
  String get captureListClearListTitle => '清空当前流量列表';

  @override
  String get captureListClearSelHighlight => '清除所选高亮';

  @override
  String get captureListCollabDesktopBtn => '协同桌面端';

  @override
  String get captureListCollabDisconnected => '协同连接已断开';

  @override
  String get captureListCollabExplain =>
      '协同模式下，手机流量经本地 TUN 携带真实应用包名直达桌面端 qing；即使电脑端当前未开抓包，点击「开始抓包」也会自动通知桌面端开启。';

  @override
  String get captureListCollabForwardErr => '协同转发异常（待恢复）';

  @override
  String get captureListCollabForwarding => '正在协同转发至桌面端';

  @override
  String get captureListCollabHealthy => '桌面端连接正常 · 后台自动守护中';

  @override
  String get captureListCollabNotConfigured => '尚未配置协同 / 外部代理地址';

  @override
  String get captureListCollabReady => '协同模式就绪';

  @override
  String get captureListCollabReconnecting => '正在自动重连桌面端…';

  @override
  String get captureListCollabRestored => '已恢复与桌面端协同抓包';

  @override
  String get captureListCollabStopped => '桌面端抓包已关闭';

  @override
  String get captureListCollabTokenInvalid => '协同连接需要更新';

  @override
  String get captureListComboSub => '支持多维组合过滤与同步桌面端保存筛选';

  @override
  String get captureListComboTitle => '组合筛选与排序';

  @override
  String get captureListCopiedFullUrl => '已复制完整 URL';

  @override
  String get captureListCopyFullUrl => '复制完整 URL';

  @override
  String get captureListDeepSearchHint => '例如 token、userId、^https://api\\.';

  @override
  String get captureListDeepSearchLabel => '搜索关键词 / 正则 / 通配符';

  @override
  String get captureListDeepSearchSub => '支持深度检索请求/响应头与正文、正则与排除匹配';

  @override
  String captureListDeepSearchSummary(
    String field,
    String neg,
    int count,
    String trunc,
  ) {
    return '全文检索：$field$neg · 命中 $count 条$trunc';
  }

  @override
  String get captureListDeepSearchTip => '内核全文搜索（头/体/正则）';

  @override
  String get captureListDeepSearchTitle => '内核全文搜索';

  @override
  String get captureListDeepSearching => '正在内核深度检索…';

  @override
  String captureListDeletedFlowsCount(int count) {
    return '已删除 $count 条会话';
  }

  @override
  String get captureListDiffBaseSetTip => '已设为对比基准，长按另一条会话选择「与对比基准 Diff」';

  @override
  String get captureListDiffMissing => '所选会话已不存在，无法对比';

  @override
  String get captureListDiffWithBase => '与对比基准 Diff';

  @override
  String get captureListEditNoteHint => '输入备注内容，留空可清除备注';

  @override
  String get captureListEditNoteTitle => '编辑会话备注';

  @override
  String get captureListEditReplay => '编辑并重发 (Composer)';

  @override
  String get captureListEmptyIdleSub =>
      '支持免 Root 单体抓包、桌面端 qing 协同转发，以及状态栏快捷磁贴一键启停。';

  @override
  String get captureListEmptyIdleTitle => '点击右下角「开始抓包」或下拉状态栏磁贴';

  @override
  String get captureListEmptyListeningSub =>
      '打开任意浏览器或目标 App 发起请求即可实时显示。\n若 HTTPS 无法解密，请先在「证书」页安装根 CA。';

  @override
  String get captureListEmptyListeningTitle => '正在监听流量，等待请求进入…';

  @override
  String get captureListEnterBatchMenu => '进入多选批量操作';

  @override
  String captureListErrCountBadge(int count) {
    return '$count 错';
  }

  @override
  String captureListExportFailErr(String err) {
    return '导出失败：$err';
  }

  @override
  String get captureListExportFlowFail => '导出 .flow 归档失败';

  @override
  String get captureListExportFlowSub => '保留高亮、备注、WS/SSE 元数据';

  @override
  String captureListExportFlowTitleCount(int count) {
    return '导出 .flow 归档（$count 条）';
  }

  @override
  String get captureListExportHarFail => '导出 HAR 失败';

  @override
  String get captureListExportHarSub => '通用标准格式';

  @override
  String captureListExportHarTitleCount(int count) {
    return '导出 HAR 1.2（$count 条）';
  }

  @override
  String get captureListExportSingleMenu => '导出单条 HAR / .flow';

  @override
  String captureListExportedFlowShared(int count) {
    return '已导出 $count 条 .flow 归档并拉起分享';
  }

  @override
  String captureListExportedHarShared(int count) {
    return '已导出 $count 条会话 HAR 并拉起分享';
  }

  @override
  String get captureListExtForwarding => '正在转发至外部代理';

  @override
  String get captureListExtHealthy => '外部代理转发运行中（不探测目标在线状态）';

  @override
  String get captureListExtProxyErr => '外部代理转发异常';

  @override
  String get captureListExtReady => '外部代理就绪';

  @override
  String get captureListFieldAll => '全部字段';

  @override
  String get captureListFieldRemark => '备注';

  @override
  String get captureListFieldReqBody => '请求体';

  @override
  String get captureListFieldReqHeader => '请求头';

  @override
  String get captureListFieldRespBody => '响应体';

  @override
  String get captureListFieldRespHeader => '响应头';

  @override
  String get captureListFieldUrl => 'URL / 路径';

  @override
  String get captureListFilterExprHint =>
      '表达式：host:api method:POST status:>=400';

  @override
  String get captureListFilterSort => '筛选/排序';

  @override
  String captureListFilterSortCount(int count) {
    return '筛选/排序 ($count)';
  }

  @override
  String get captureListGenCodeMenu => '生成多语言代码 (cURL / Python / Go / JS)';

  @override
  String get captureListGoPairDesktop => '前往配对桌面端';

  @override
  String get captureListGoRePairBtn => '前往重新扫码配对';

  @override
  String get captureListHighlightCleared => '已清除高亮';

  @override
  String get captureListHighlightFail => '设置高亮失败';

  @override
  String captureListHighlightMarked(String label) {
    return '已标记为$label';
  }

  @override
  String get captureListKernelStartErr => '本地内核启动异常';

  @override
  String captureListLastStartErr(String err) {
    return '上次启动异常：$err';
  }

  @override
  String get captureListManageDesktopBtn => '管理桌面端';

  @override
  String get captureListMarkRead => '标记为已阅';

  @override
  String captureListMarkedReadCount(int count) {
    return '已将 $count 条会话标为已阅';
  }

  @override
  String get captureListMatchContains => '包含';

  @override
  String get captureListMatchRegex => '正则 .*';

  @override
  String get captureListMatchWildcard => '通配 * ?';

  @override
  String get captureListMenuAutoHighlight => '自动高亮规则';

  @override
  String get captureListMenuBatchSelect => '多选批量操作';

  @override
  String get captureListMenuClearList => '清空当前列表';

  @override
  String get captureListMenuComposer => 'REST 请求构造器';

  @override
  String get captureListMenuDomainTree => '切换为域名树视图';

  @override
  String get captureListMenuFlatList => '切换为平铺列表';

  @override
  String get captureListMenuHighlightTitle => '高亮标记';

  @override
  String get captureListMenuHistoryHar => '历史记录与 HAR';

  @override
  String get captureListMenuMarkAllRead => '当前列表全部标为已阅';

  @override
  String get captureListMenuPauseUi => '暂停列表刷新';

  @override
  String get captureListMenuResumeUi => '恢复列表刷新';

  @override
  String get captureListMethodLabel => '方法';

  @override
  String get captureListModeCollabFull => '协同桌面端模式';

  @override
  String get captureListModeCollabSub => '连接电脑端 qing 抓包工具（需先配对）';

  @override
  String captureListModeCollabTitle(String name) {
    return '协同 · $name';
  }

  @override
  String get captureListModeStandaloneFull => '单体抓包模式';

  @override
  String get captureListModeStandaloneSub => '手机本机独立根 CA 解密，列表实时展示与分析';

  @override
  String get captureListModeStandaloneTitle => '单体抓包';

  @override
  String get captureListModeUnpaired => '未配对';

  @override
  String get captureListNegateMatch => '排除匹配 !';

  @override
  String get captureListNewBreakpoint => '新建断点';

  @override
  String get captureListNewGateway => '新建网关';

  @override
  String get captureListNewRewrite => '新建重写';

  @override
  String get captureListNewThrottle => '新建限速';

  @override
  String captureListNoMatchSub(int count) {
    return '当前共捕获 $count 条会话，可尝试清空搜索词或重置筛选条件。';
  }

  @override
  String get captureListNoMatchTitle => '没有匹配当前筛选条件的会话';

  @override
  String get captureListNoSavedFilters => '暂无已保存条件';

  @override
  String get captureListNoteCleared => '已清除备注';

  @override
  String get captureListNoteSaved => '已保存备注';

  @override
  String get captureListOverlayCloseTip => '关闭悬浮窗';

  @override
  String get captureListOverlayOpenTip => '打开悬浮窗';

  @override
  String get captureListOverlayPermFirst => '请先授予悬浮窗权限';

  @override
  String captureListPairedDesktopsCount(int count) {
    return '已配对桌面端（$count）';
  }

  @override
  String captureListPausedBannerBuffered(int count, String overflow) {
    return '已暂停刷新 · 已缓冲 $count 条$overflow';
  }

  @override
  String get captureListPausedBannerIdle => '列表实时刷新已暂停（新流量仍在后台记录）';

  @override
  String get captureListPausedOverflow => '（已达上限）';

  @override
  String get captureListPickModeTitle => '选择运行模式与协同桌面端';

  @override
  String get captureListQuickRuleHeader => '快捷创建规则（自动预填 URL / 域名）';

  @override
  String get captureListReconnectWakeBtn => '一键重连 / 唤起桌面';

  @override
  String get captureListReconnectingShort => '正在重连…';

  @override
  String get captureListRefreshListErr => '流量列表刷新失败';

  @override
  String captureListReplayFail(String err) {
    return '重发失败：$err';
  }

  @override
  String get captureListReplayNow => '一键重发此请求';

  @override
  String captureListReplayOk(int code) {
    return '重发成功 ($code)';
  }

  @override
  String get captureListRerefresh => '重新刷新';

  @override
  String get captureListReset => '重置';

  @override
  String get captureListResetAllFilters => '重置全部筛选';

  @override
  String get captureListRestartKernel => '重新启动内核';

  @override
  String get captureListResume => '恢复';

  @override
  String get captureListRunDeepSearch => '立即全文检索';

  @override
  String get captureListSavedFilterNameHint => '输入名称保存当前搜索词/表达式';

  @override
  String get captureListSavedFilterNeedBoth => '请先填写名称和顶部搜索关键词';

  @override
  String get captureListSavedFiltersTitle => '已保存筛选条件（/api/listui）';

  @override
  String get captureListSearchHint => '搜索 URL、域名、方法、状态码、备注或应用名…';

  @override
  String get captureListSearchMatchMode => '匹配方式';

  @override
  String get captureListSearchNegateTag => ' · 排除';

  @override
  String get captureListSearchScope => '搜索范围';

  @override
  String get captureListSearchTruncTag => '（已截断）';

  @override
  String get captureListSecContentType => '内容类型（多选）';

  @override
  String get captureListSecProtocol => '协议（多选）';

  @override
  String get captureListSecSort => '排序方式';

  @override
  String get captureListSecStatus => '状态码段（多选）';

  @override
  String captureListSelectedFlowsCount(int count) {
    return '已选 $count 条会话';
  }

  @override
  String get captureListSetDiffBase => '设为对比基准';

  @override
  String get captureListSingleDeleteMsg => '确定删除该条抓包会话吗？此操作无法撤销。';

  @override
  String get captureListSingleDeleteTitle => '删除此条会话';

  @override
  String get captureListSortDurDesc => '耗时降序';

  @override
  String get captureListSortSizeDesc => '大小降序';

  @override
  String get captureListSortStatusDesc => '状态码降序';

  @override
  String get captureListSortTimeAsc => '时间正序';

  @override
  String get captureListSortTimeDesc => '时间倒序';

  @override
  String get captureListStatusErr => '异常/错误';

  @override
  String get captureListSwitchFilterExprTip => '切换 Filter 表达式';

  @override
  String get captureListSwitchManageDesktop => '切换 / 管理桌面端';

  @override
  String get captureListSwitchNormalSearchTip => '切换回普通搜索';

  @override
  String get captureListSwitchedFilterExpr =>
      '已切至 Filter 表达式模式（支持 host:/method:/status:/path:/type:/app:/-取反）';

  @override
  String get captureListSwitchedNormalSearch => '已切回普通关键词搜索';

  @override
  String get captureListTypeBinary => '二进制/Proto';

  @override
  String get captureListTypeForm => '表单';

  @override
  String get captureListTypeImage => '图片';

  @override
  String get captureListUnmarkRead => '取消已阅标记';

  @override
  String get captureSettingsAntiCache => '反缓存 (Anti-Cache)';

  @override
  String get captureSettingsAntiCacheSub => '自动移除请求缓存头，确保每次获取最新响应';

  @override
  String get captureSettingsAutoDecrypt => '自动解密 HTTPS (MITM)';

  @override
  String get captureSettingsAutoDecryptOnSub => '开启后按已安装根证书实时解密 HTTPS 请求与响应';

  @override
  String get captureSettingsAutoRead => '查看详情后自动标已阅';

  @override
  String get captureSettingsAutoReadSub => '打开任意流量详情页时自动将该会话标记为已阅';

  @override
  String get captureSettingsAutoSaveHistory => '自动保存历史记录';

  @override
  String get captureSettingsAutoSaveHistorySub =>
      '单体抓包每 30 秒增量保存，停止时自动封存（无痕时不落盘）';

  @override
  String get captureSettingsCoreNotReadyCollab =>
      '当前为协同模式，以下内核项仅作用于本机嵌入式内核，启动单体抓包后可实时调整。';

  @override
  String get captureSettingsCoreNotReadyLocal => '协议解析与会话项暂为只读，启动单体抓包后可实时生效。';

  @override
  String get captureSettingsCoreNotReadyTitle => '本地内核尚未启动';

  @override
  String get captureSettingsDataDirTitle => '数据存储目录';

  @override
  String captureSettingsDiskSummary(
    String total,
    String bodies,
    String history,
  ) {
    return '当前磁盘占用：$total（正文 $bodies · 历史 $history）';
  }

  @override
  String get captureSettingsH2 => '启用 HTTP/2 协议支持';

  @override
  String get captureSettingsH2Sub => '支持 H2 多路复用与 WebSocket over H2';

  @override
  String get captureSettingsIncognito => '无痕隐私模式';

  @override
  String get captureSettingsIncognitoSub => '不落盘敏感历史与正文缓存';

  @override
  String get captureSettingsLimit10k => '1 万条';

  @override
  String get captureSettingsLimit50k => '5 万条';

  @override
  String get captureSettingsLimit5k => '5 千条';

  @override
  String get captureSettingsLimitUnlimited => '不限制';

  @override
  String get captureSettingsMaxFlows => '内存最大保留会话条数';

  @override
  String get captureSettingsMaxFlowsSub => '超过上限后自动滚动淘汰最早会话，降低高并发抓包时的内存占用。';

  @override
  String get captureSettingsNeedCoreAdjust => '需本地内核就绪后可调整';

  @override
  String get captureSettingsNeedCoreSub => '需本地嵌入式内核就绪后生效';

  @override
  String get captureSettingsOpenHistory => '打开历史记录管理';

  @override
  String get captureSettingsOpenHistorySub => '查看归档批次、搜索、导入导出 HAR / .flow 与清理';

  @override
  String get captureSettingsRefreshTip => '刷新内核配置';

  @override
  String captureSettingsRetentionSub(String label) {
    return '当前：$label · 星标批次豁免清理';
  }

  @override
  String get captureSettingsRetentionTitle => '历史自动保留时间';

  @override
  String get captureSettingsSaveCfgFail => '保存内核配置失败，请确认本地内核已就绪';

  @override
  String get captureSettingsSaveHttpsFail => '保存 HTTPS 自动解密开关失败，请确认内核已就绪';

  @override
  String get captureSettingsSecBasic => '基础抓包与阅读';

  @override
  String get captureSettingsSecCacheSticky => '缓存与会话粘性';

  @override
  String get captureSettingsSecHistory => '历史记录与存储';

  @override
  String get captureSettingsSecMemory => '内存与会话保留';

  @override
  String get captureSettingsSecProto => '协议与 TLS 传输';

  @override
  String get captureSettingsSkipVerify => '忽略上游证书校验';

  @override
  String get captureSettingsSkipVerifySub => '放行上游自签/测试证书并在详情告警';

  @override
  String get captureSettingsStickyAuth => '记住并自动携带 Authorization';

  @override
  String get captureSettingsStickyClearBtn => '清空记忆';

  @override
  String get captureSettingsStickyClearFail => '清空失败';

  @override
  String get captureSettingsStickyCleared => '已清空 Sticky 记忆体';

  @override
  String get captureSettingsStickyCookie => '记住并自动携带 Cookie';

  @override
  String get captureSettingsStickyEntrySub => '查看记忆状态、配置生效域名或一键清空';

  @override
  String get captureSettingsStickyHosts => '生效域名（逗号分隔，留空不限制）';

  @override
  String get captureSettingsStickySaved => '已保存会话粘性设置';

  @override
  String captureSettingsStickySub(int cookies, int auths) {
    return '当前内存记忆：$cookies 条 Cookie · $auths 个授权域名';
  }

  @override
  String get captureSettingsStickyTitle => 'Sticky Cookie / Auth（会话粘性）';

  @override
  String get captureSettingsStripAltSvc => '剥离 Alt-Svc 抑制 HTTP/3 升级';

  @override
  String get captureSettingsStripAltSvcSub =>
      '清除响应 Alt-Svc 头，避免客户端升级 QUIC 逃逸抓包';

  @override
  String get captureSettingsTitle => '抓包与协议';

  @override
  String get captureSettingsTlsLegacy => '兼容旧版 TLS 1.0 / 1.1';

  @override
  String get captureSettingsTlsLegacySub => '仅在调试老旧服务端握手失败时开启';

  @override
  String get certBadgeModule => '模块生效';

  @override
  String get certBadgeNotInstalled => '未安装';

  @override
  String get certBadgeSystem => '系统生效';

  @override
  String get certBadgeUser => '仅用户证';

  @override
  String certCleanAllStaleMsg(int count) {
    return '确定一键删除全部 $count 张过期或无主失效证书吗？';
  }

  @override
  String get certCleanOrphanBtn => '清理无主证书';

  @override
  String certCleanStaleDesc(int count) {
    return '即将清理以下 $count 张过期或无主旧证（本机当前 CA、已配对桌面端 CA 及第三方证书将被保留）：';
  }

  @override
  String get certCleanStaleShortTitle => '清理失效证书';

  @override
  String get certCleanStaleTitle => '清理过期与无主旧证';

  @override
  String get certConfirmClean => '确认清理';

  @override
  String get certCopiedSha256 => '已复制本机独立 CA SHA-256 指纹';

  @override
  String certDeleteErr(String err) {
    return '删除证书失败：$err';
  }

  @override
  String get certDeleteThisCert => '删除此证书';

  @override
  String get certDeleteTitle => '删除证书';

  @override
  String get certDeletedOne => '已删除证书';

  @override
  String get certDetailsSubHint => '查看指纹或管理模块内全部证书';

  @override
  String certDetailsSubMeta(String file, String date) {
    return '$file · 有效期至 $date';
  }

  @override
  String get certDetailsTitle => '本机证书详情与模块内共存证书';

  @override
  String get certExpiredShort => '已过期';

  @override
  String certExpiresTag(String date, String tag) {
    return '有效期至 $date · $tag';
  }

  @override
  String get certExportP12Btn => '导出 P12 证书';

  @override
  String certExportP12Ex(String err) {
    return '导出 P12 异常：$err';
  }

  @override
  String get certExportP12Fail => '导出 P12 失败，请确认内核已就绪';

  @override
  String certExportedDeskMsg(String name) {
    return '已导出「$name」证书，请在系统弹窗完成安装';
  }

  @override
  String certExportedLocalMsg(String path) {
    return '已导出本机证书至 $path，请在系统弹窗中完成安装';
  }

  @override
  String get certExportedP12 => '已导出 qing-ca.p12 并拉起分享';

  @override
  String get certFlashModule => '刷入模块';

  @override
  String get certForceDeleteBtn => '强制删除';

  @override
  String get certForceDeleteShort => '强制删除在用证书';

  @override
  String get certForceDeleteTitle => '高危操作：强制删除在用根证书';

  @override
  String certForceDeleteWarn(String cn, String file, String role) {
    return '警告：「$cn」($file) 是正在使用的$role。\n\n强制删除后，对应模式的 HTTPS 解密会立即失效，需要重新安装证书。确定强制删除吗？';
  }

  @override
  String get certHotAppendModule => '热追加到模块(共存)';

  @override
  String get certInstallDeskFail => '安装桌面端证书失败';

  @override
  String certInstallFailErr(String err) {
    return '安装失败：$err';
  }

  @override
  String certInstalledDeskOk(String name) {
    return '「$name」证书安装成功';
  }

  @override
  String get certLocalAvailableTag => '独立抓包可用';

  @override
  String get certLocalCaShort => '本机独立证书';

  @override
  String get certLocalCardDesc =>
      '本机独立根 CA 专用于手机单体模式解密 HTTPS（已与桌面端证书彻底解耦）。若使用证书模块安装，可与多台桌面端根 CA 无缝共存。';

  @override
  String get certLocalCardTitle => '手机本机独立根 CA';

  @override
  String get certLocalDecoupledNote =>
      '手机独立模式恒用本机专属根 CA，与下方桌面端协同证书彼此独立共存、互不覆盖。';

  @override
  String get certLocalExpiredWarn => '本机独立根 CA 已过期，HTTPS 解密不可用，请重新生成并安装证书。';

  @override
  String get certLocalReady => '本机独立证书已就绪';

  @override
  String get certManualRebootHint => '请手动重启设备以激活证书模块';

  @override
  String get certModOpFail => '证书模块操作失败';

  @override
  String get certModOpOk => '证书模块操作成功';

  @override
  String certModuleActiveVer(String ver) {
    return '证书模块生效 ($ver)';
  }

  @override
  String certModuleCertsSec(int count) {
    return '模块内共存证书（$count）';
  }

  @override
  String get certModuleNotMounted =>
      '检测到证书模块目录已存在，但当前系统信任库未挂载生效。请重启设备或点击下方按钮重新热应用。';

  @override
  String get certModuleRebootHint => '证书模块已刷入，重启设备后即可永久生效。';

  @override
  String get certNoRootDetected => '未检测到 Root';

  @override
  String get certNoStale => '当前没有可清理的过期或无主旧证';

  @override
  String get certNoSuHint => '提示：未检测到 su 权限时请先在 Magisk/KernelSU/模拟器中授予 Root。';

  @override
  String certNormalDeleteMsg(String cn, String file, String role) {
    return '确定删除证书「$cn」($file · $role) 吗？此操作将从模块与系统证书目录永久移除该文件。';
  }

  @override
  String get certOneTapClean => '一键清理';

  @override
  String get certOpt1Desc =>
      '基于与桌面端一致的 qing-cert-magisk 证书模块，支持同时共存手机独立 CA 与多台桌面端根 CA；刷入重启一次后，后续增删证书全部免重启热生效。';

  @override
  String certOpt1FlashBtn(String ver) {
    return '一键刷入证书模块并内置本机 CA（$ver）';
  }

  @override
  String get certOpt1HotAddBtn => '免重启热追加本机 CA 到模块（不影响桌面端证书）';

  @override
  String get certOpt1Title => '方案一：证书模块（推荐 · 多证书共存）';

  @override
  String get certOpt1UpgradeBtn => '升级证书模块并追加本机 CA';

  @override
  String get certOpt2BtnNoSu => '尝试 Root 注入（当前未检测到 su）';

  @override
  String get certOpt2BtnReady => 'Root 一键注入本机系统证书';

  @override
  String get certOpt2Desc =>
      '直接向系统证书目录注入本机独立 CA（Android 14+ 自动采用 APEX tmpfs 叠加挂载，无需重启即可生效；适合模拟器快速抓包）。';

  @override
  String get certOpt2Title => '方案二：Root 系统证书直装（免重启临时注入）';

  @override
  String get certOpt3Btn => '安装本机用户级证书 (.crt)';

  @override
  String get certOpt3Desc =>
      '适用于浏览器与配置了信任用户 CA 的调试版 App。导出本机独立证书至 Download 并拉起系统证书安装器。';

  @override
  String get certOpt3Title => '方案三：免 Root 用户级证书';

  @override
  String get certPairedDeskSec => '已配对桌面端证书（多电脑共存）';

  @override
  String get certPairedDeskSub => '协同抓包时需信任对应电脑根 CA';

  @override
  String get certPermanentTag => '永久生效';

  @override
  String get certRebootBtn => '重启';

  @override
  String get certRebootMsg => '确定立即重启设备以激活已刷入的系统证书模块吗？';

  @override
  String get certRebootTitle => '立即重启设备';

  @override
  String get certRefreshStatusTip => '重新检测证书状态';

  @override
  String get certRegenBtn => '重新生成';

  @override
  String certRegenFail(String err) {
    return '重新生成失败：$err';
  }

  @override
  String get certRegenFullBtn => '重新生成根 CA';

  @override
  String get certRegenMsg =>
      '重新生成后，旧根 CA 会立即失效，您需要在系统/证书模块中重新安装新证书才能继续解密 HTTPS。确定继续吗？';

  @override
  String get certRegenOk => '已重新生成本机根 CA，请重新安装证书';

  @override
  String get certRegenTitle => '重新生成本机根 CA';

  @override
  String get certRoleExpired => '已过期证书';

  @override
  String get certRoleLocal => '本机当前独立根证书';

  @override
  String certRolePairedDesk(String name) {
    return '已配对桌面端证书（$name）';
  }

  @override
  String get certRoleStale => '无主旧证';

  @override
  String get certRoleThirdParty => '第三方证书';

  @override
  String get certRootInstallFail => 'Root 安装失败';

  @override
  String get certRootSystemBtn => 'Root 系统直装';

  @override
  String get certRowModuleHasLocal => '证书模块（包含本机 CA）';

  @override
  String get certRowSystemVerified => '系统级 CA（SHA-256 核验）';

  @override
  String get certRowUserCa => '用户级 CA（部分 App 不可信）';

  @override
  String certSha256TapCopy(String sha) {
    return 'SHA-256（点击复制）：$sha';
  }

  @override
  String certStaleBanner(int count) {
    return '发现 $count 张过期或无主失效证书';
  }

  @override
  String certStaleItemMeta(String cn, String file, String date, String state) {
    return '$cn ($file) · 至 $date · $state';
  }

  @override
  String get certStaleOrphanTag => '无主/旧版遗留';

  @override
  String certSysFileLabel(String file) {
    return '本机系统证书文件名：$file';
  }

  @override
  String get certSysInstallOk => '系统级证书安装成功';

  @override
  String get certSystemActiveVerified => '系统级证书生效（SHA-256 已核验）';

  @override
  String get certTitle => 'CA 证书管理';

  @override
  String get certUserCertBtn => '用户证书';

  @override
  String get collabActiveTag => '当前启用';

  @override
  String get collabAddTargetDesc =>
      '无需配对令牌。直接输入 IP:端口（或扫码/局域网发现），自动识别 Qing 桌面端；若为其他支持 HTTP 代理的桌面抓包工具，将自动保存为通用 HTTP 代理。';

  @override
  String get collabAddTargetTitle => '添加协同 / 外部代理';

  @override
  String get collabAddrHint => '例如 192.168.1.100:8888 或 192.168.1.10:9000';

  @override
  String get collabAddrLabel => '代理地址 (IP:端口)';

  @override
  String collabAppsSynced(String apps, String icons) {
    return '已同步应用信息至桌面端（推送 $apps 应用 / $icons 图标）';
  }

  @override
  String collabAppsUpToDate(String count) {
    return '桌面端应用与图标已是最新（共 $count 项）';
  }

  @override
  String get collabBroadcastingHint => '正在局域网广播发现桌面端 qing…';

  @override
  String get collabCaActiveNote => ' · 该电脑根 CA 已在模块中生效';

  @override
  String get collabCaAutoAddedNote => ' · 已自动热追加该电脑根 CA 至证书模块（免重启，与本机 CA 共存）';

  @override
  String get collabCaNeedInstallNote => ' · 请前往「证书」页安装该桌面端根 CA 以解密 HTTPS';

  @override
  String get collabConnectBtn => '连接';

  @override
  String get collabConnectSaveBtn => '连接并保存';

  @override
  String collabConnectedDeskMsg(String name, String hint, String cert) {
    return '已连接 Qing 桌面端：$name · $hint$cert';
  }

  @override
  String get collabCurrentActionsSec => '当前协同操作';

  @override
  String get collabCustomNameHint => '例如：公司台式机 / 家里笔记本';

  @override
  String get collabCustomNameLabel => '自定义名称（留空则恢复默认名）';

  @override
  String get collabCustomNameTip => '自定义名称';

  @override
  String get collabCustomNameTitle => '自定义桌面端名称';

  @override
  String collabDefaultNameInfo(String name) {
    return '桌面端默认名称：$name';
  }

  @override
  String get collabDeskCapturing => '桌面端抓包监听运行中';

  @override
  String get collabDeskStoppedHint => '桌面端当前未开抓包（点击「开始抓包」将自动尝试开启）';

  @override
  String get collabDiscStateIdle => '已就绪(停抓中)';

  @override
  String get collabDiscStateRun => '抓包运行中';

  @override
  String get collabErrInvalidAddr => '请输入有效的 IP:端口 或扫描二维码';

  @override
  String get collabErrNeedPort => '请输入完整代理地址（包含端口，例如 192.168.1.100:8888）';

  @override
  String get collabLanDiscoveryTitle => '局域网 / 宿主机自动发现';

  @override
  String get collabNoLanFound => '暂未自动发现桌面端。请确认电脑端 qing 已启动，或直接扫码/手动输入电脑 IP。';

  @override
  String get collabNoteNameHint => '例如：开发机 / 测试机（留空自动识别或使用 IP:端口）';

  @override
  String get collabNoteNameLabel => '备注名称 (可选)';

  @override
  String collabOrigName(String name) {
    return '原名: $name';
  }

  @override
  String collabPushFail(String err) {
    return '推送失败：$err';
  }

  @override
  String get collabRefreshLanTip => '刷新局域网发现';

  @override
  String get collabRemoveBtn => '移除';

  @override
  String get collabRemoveDesktopTip => '移除桌面端';

  @override
  String collabRemoveErr(String err) {
    return '移除失败：$err';
  }

  @override
  String collabRemoveMsg(String name, String addr) {
    return '确定移除「$name」($addr) 吗？';
  }

  @override
  String get collabRemoveTitle => '移除已配对桌面端';

  @override
  String collabRemovedFail(String name) {
    return '移除「$name」失败，请重试';
  }

  @override
  String collabRemovedOk(String name) {
    return '已移除「$name」';
  }

  @override
  String get collabRenameFail => '修改名称失败';

  @override
  String get collabRescan => '重新扫描';

  @override
  String get collabRestoreDefault => '恢复默认';

  @override
  String get collabRestoredDefaultName => '已恢复默认名称';

  @override
  String get collabResyncAppsSub => '已开启自动按需增量同步与本地缓存；点击可强制全量刷新';

  @override
  String collabResyncAppsTitle(String name) {
    return '重新同步应用与图标至「$name」';
  }

  @override
  String collabSavedExtMsg(String name, String addr) {
    return '已保存为通用外部代理：$name（$addr）· 可配合其他支持 HTTP 代理的桌面抓包工具使用，点击「开始抓包」即可转发流量';
  }

  @override
  String collabSavedExtToast(String name) {
    return '已保存并切换至外部代理「$name」';
  }

  @override
  String collabSavedSwitchToast(String name) {
    return '已保存并切换至「$name」';
  }

  @override
  String collabSavedTargetsCount(int count) {
    return '已保存目标（$count）';
  }

  @override
  String get collabScanQrBtn => '扫描桌面端二维码添加/连接';

  @override
  String get collabSearching => '搜索中…';

  @override
  String get collabSwitchedCollab => '已切换至协同模式';

  @override
  String get collabSwitchedStandalone => '已切回单体抓包模式';

  @override
  String collabSwitchedTarget(String name) {
    return '已切换协同目标至「$name」';
  }

  @override
  String get collabTagExtProxy => '外部代理';

  @override
  String get collabTagQingDesktop => 'Qing 桌面端';

  @override
  String get collabTitle => '协同桌面端 qing';

  @override
  String get collabToggleCollabOff => '切换为「协同模式」';

  @override
  String get collabToggleCollabOn => '当前已设为「协同模式」（点击切回单体）';

  @override
  String get collabToggleCollabSub => '协同模式下拦截与网络控制只走桌面端设置，切回单体自动使用手机本机规则';

  @override
  String get composerAddHeaders => '添加请求头';

  @override
  String get composerAddMultipart => '添加 Multipart 分片';

  @override
  String get composerApiKeyInHeader => '放入 Header';

  @override
  String get composerApiKeyInQuery => '放入 Query';

  @override
  String get composerApiKeyName => 'Key 名（如 X-API-Key）';

  @override
  String get composerApiKeyVal => 'Key 值';

  @override
  String get composerAuthNone => '无鉴权';

  @override
  String get composerAuthTab => '鉴权';

  @override
  String composerBatchDesc(int count) {
    return '连续发送当前请求 $count 次，统计成功率与平均耗时。';
  }

  @override
  String composerBatchDone(int ok, int total, int avg) {
    return '批量发送完成：$ok/$total 成功 · 平均 ${avg}ms';
  }

  @override
  String composerBatchTimes(int count) {
    return '$count 次';
  }

  @override
  String get composerBatchTitle => '批量发送请求';

  @override
  String get composerBearerHint => 'Token (supports token var)';

  @override
  String get composerBodyInputHint => '输入请求体内容…';

  @override
  String get composerBodyTab => '正文';

  @override
  String get composerBuiltinDynVars => '内置动态变量';

  @override
  String get composerCancelled => '已取消';

  @override
  String get composerClearCookiesMsg => '确定清空全部已保存的 REST Cookie 吗？';

  @override
  String get composerClearCookiesTitle => '清空 Cookie Jar';

  @override
  String get composerClearHistory => '清空历史';

  @override
  String get composerColFallback => '集合';

  @override
  String get composerColHistorySub => '数据直连内核 /api/rest 持久化存储';

  @override
  String get composerColHistoryTitle => '集合与历史';

  @override
  String get composerCookieJarSub => 'REST 引擎自动携带与更新的 Cookie';

  @override
  String get composerCreateBtn => '创建';

  @override
  String composerCurrentEnv(String name) {
    return '当前环境：$name';
  }

  @override
  String get composerDefaultColName => '默认集合';

  @override
  String get composerEmptyRespBody => '<空响应体>';

  @override
  String get composerEnvNameLabel => '环境名（如 测试/生产）';

  @override
  String get composerEnvSub => '点击切换当前激活环境';

  @override
  String get composerEnvTip => '环境变量';

  @override
  String get composerEnvTitle => '环境变量（var）';

  @override
  String get composerFavoriteFallback => '收藏请求';

  @override
  String get composerFileTag => '文件';

  @override
  String composerHeadersTab(int count) {
    return '头($count)';
  }

  @override
  String get composerImportColOk => '导入集合成功';

  @override
  String get composerImportColTip => '导入 Postman / OpenAPI / Qing 集合';

  @override
  String get composerImportCurlTitle => '导入 cURL 命令';

  @override
  String get composerImportedCurl => '已导入 cURL';

  @override
  String get composerInitVarKey => '初始变量名';

  @override
  String get composerInitVarVal => '初始变量值';

  @override
  String get composerJsonSyntaxErr => 'JSON 语法有误';

  @override
  String get composerLegacyMigrated => '旧版迁移收藏';

  @override
  String get composerMenuBatchN => '批量发送 N 次';

  @override
  String get composerNeedUrl => '请先输入请求 URL';

  @override
  String get composerNewEnvBtn => '新建环境';

  @override
  String get composerNewEnvTitle => '新建环境变量集合';

  @override
  String get composerNoBinPicked => '未选择二进制文件';

  @override
  String get composerNoBodySent => '当前请求不发送 Body';

  @override
  String get composerNoColsSub => '点击右上角书签图标保存当前请求，或导入 Postman/OpenAPI 文件。';

  @override
  String get composerNoColsTitle => '暂无请求集合';

  @override
  String get composerNoCookiesSub => '发送带 Set-Cookie 响应的请求后会自动记录。';

  @override
  String get composerNoCookiesTitle => '暂无 Cookie';

  @override
  String get composerNoExtraAuth => '当前未启用额外鉴权头';

  @override
  String get composerNoFilePicked => '未选择文件';

  @override
  String get composerNoHistSub => '发送请求后会自动写入内核历史。';

  @override
  String get composerNoHistTitle => '暂无发送历史';

  @override
  String get composerNoSetCookie => '无 Set-Cookie 响应头';

  @override
  String get composerNone => '无';

  @override
  String composerParamsTab(int count) {
    return '参数($count)';
  }

  @override
  String get composerParseFill => '解析填充';

  @override
  String get composerPassword => '密码';

  @override
  String get composerReqFailed => '请求失败';

  @override
  String get composerReqNameLabel => '请求名称';

  @override
  String get composerRespBodyTab => '响应体';

  @override
  String composerRespHeadersTab(int count) {
    return '响应头($count)';
  }

  @override
  String get composerSaveCurrentTip => '保存当前请求';

  @override
  String get composerSaveToColTitle => '保存当前请求到集合';

  @override
  String composerSavedToCol(String name) {
    return '已保存到集合「$name」';
  }

  @override
  String get composerStartSend => '开始发送';

  @override
  String composerTabCols(int count) {
    return '集合 ($count)';
  }

  @override
  String composerTabHist(int count) {
    return '历史 ($count)';
  }

  @override
  String get composerTitle => 'REST 构造器';

  @override
  String get composerUrlHint => 'https://api.example.com/v1 (supports var)';

  @override
  String get composerUsername => '用户名';

  @override
  String composerVarCount(int count) {
    return '$count 个变量';
  }

  @override
  String get controllerCollabNeedDesktop => '请先在「协同」页添加桌面端地址';

  @override
  String get controllerCollabNeedTarget => '请先在「协同」页添加桌面端或自定义代理地址';

  @override
  String controllerCollabReconnectFailed(String err) {
    return '重连桌面端失败：$err';
  }

  @override
  String get controllerCollabReconnectTitle => 'Qing 协同重连失败';

  @override
  String get controllerCollabUnreachable => '无法连接桌面端或开启桌面端抓包';

  @override
  String get controllerHistoryAutoSave => '自动保存';

  @override
  String get controllerHistoryStopSave => '停止抓包';

  @override
  String controllerKernelInitFailed(String err) {
    return '初始化本地内核失败：$err';
  }

  @override
  String get controllerKernelNotReadyLater => '本地抓包内核未就绪，请稍后重试';

  @override
  String get controllerKernelNotReadyRetry => '本地抓包内核未就绪，请点击重试';

  @override
  String controllerRefreshFlowsFailed(String err) {
    return '刷新流量列表失败：$err';
  }

  @override
  String controllerStartErr(String err) {
    return '启动抓包异常：$err';
  }

  @override
  String get controllerStartFailed => '启动抓包失败';

  @override
  String controllerStopFailed(String err) {
    return '停止抓包失败：$err';
  }

  @override
  String get controllerSwitchDesktopFailed => '切换桌面端失败';

  @override
  String controllerSyncBpErr(String err) {
    return '同步断点失败：$err';
  }

  @override
  String controllerSyncBpMerge(int count) {
    return '断点 +$count 条';
  }

  @override
  String get controllerSyncBpReadErr => '读取本机断点配置失败，已取消合并以免覆盖现有规则';

  @override
  String controllerSyncBpReplace(int count) {
    return '断点 $count 条(覆盖)';
  }

  @override
  String controllerSyncDone(String summary) {
    return '已同步至本机：$summary';
  }

  @override
  String get controllerSyncEmpty => '未选择需要同步的规则模块';

  @override
  String controllerSyncFailed(String err) {
    return '同步失败：$err';
  }

  @override
  String get controllerSyncFetchFailed => '无法拉取桌面端规则，请检查网络连接';

  @override
  String controllerSyncGwErr(String err) {
    return '同步网关失败：$err';
  }

  @override
  String controllerSyncGwMerge(int count) {
    return '网关 +$count 条';
  }

  @override
  String get controllerSyncGwReadErr => '读取本机网关配置失败，已取消合并以免覆盖现有规则';

  @override
  String controllerSyncGwReplace(int count) {
    return '网关 $count 条(覆盖)';
  }

  @override
  String get controllerSyncHlDone => '自动高亮';

  @override
  String controllerSyncHlErr(String err) {
    return '同步自动高亮失败：$err';
  }

  @override
  String get controllerSyncNotCollab => '当前未连接到桌面端协同模式';

  @override
  String controllerSyncRewriteErr(String err) {
    return '同步重写失败：$err';
  }

  @override
  String get controllerSyncRewriteFolderErr => '保存本机重写文件夹配置失败';

  @override
  String controllerSyncRewriteMerge(int count) {
    return '重写 +$count 条';
  }

  @override
  String get controllerSyncRewriteReadErr => '读取本机重写规则失败，已取消合并以免覆盖现有规则';

  @override
  String controllerSyncRewriteReplace(int count) {
    return '重写 $count 条(覆盖)';
  }

  @override
  String get controllerSyncSslDone => 'SSL 代理策略';

  @override
  String controllerSyncSslErr(String err) {
    return '同步 SSL 代理失败：$err';
  }

  @override
  String controllerSyncThErr(String err) {
    return '同步限速失败：$err';
  }

  @override
  String controllerSyncThMerge(int count) {
    return '限速 +$count 条';
  }

  @override
  String get controllerSyncThReadErr => '读取本机限速配置失败，已取消合并以免覆盖现有规则';

  @override
  String controllerSyncThReplace(int count) {
    return '限速 $count 条(覆盖)';
  }

  @override
  String get controllerUnknownApp => '未知应用';

  @override
  String diagnosticsClipDiskLine(String total, String bodies, String history) {
    return '\n磁盘占用：$total（正文 $bodies · 历史 $history）';
  }

  @override
  String diagnosticsClipText(
    String mode,
    String core,
    String api,
    String proxy,
    String tun,
    int active,
    int total,
    String net,
    String overlay,
    int bp,
    String disk,
  ) {
    return '运行模式：$mode\n内核运行：$core\n本地 API：$api\n本地代理：$proxy\nTUN 状态：$tun（活跃 $active / 累计 $total）\n底层网络：$net\n悬浮窗：$overlay · 挂起断点：$bp$disk';
  }

  @override
  String get diagnosticsCopied => '已复制内核诊断信息';

  @override
  String get diagnosticsCopyFullBtn => '复制完整诊断信息';

  @override
  String get diagnosticsCopyTip => '复制诊断信息';

  @override
  String get diagnosticsDiskBodies => '正文缓存';

  @override
  String get diagnosticsDiskEmptyCoreOff => '本地内核未启动，启动后可查看正文缓存与历史归档占用。';

  @override
  String get diagnosticsDiskEmptyCoreOn => '暂未获取到磁盘占用统计，可点击右上角刷新重试。';

  @override
  String get diagnosticsDiskHistory => '历史归档';

  @override
  String get diagnosticsDiskTotal => '总磁盘占用';

  @override
  String get diagnosticsHeroReady => 'Qing 内核已就绪';

  @override
  String get diagnosticsHeroStopped => 'Qing 内核未启动';

  @override
  String diagnosticsHeroTunOff(int count) {
    return 'TUN 当前未开启 · 累计处理 $count 连接';
  }

  @override
  String diagnosticsHeroTunOn(int count) {
    return 'TUN 转发运行中 · 活跃 $count 连接';
  }

  @override
  String get diagnosticsLblConns => '连接统计';

  @override
  String get diagnosticsLblCore => '内核状态';

  @override
  String get diagnosticsLblLocalApi => '本地 API';

  @override
  String get diagnosticsLblLocalProxy => '本地代理';

  @override
  String get diagnosticsLblMode => '运行模式';

  @override
  String get diagnosticsLblNet => '底层网络';

  @override
  String get diagnosticsLblOverlay => '系统悬浮窗';

  @override
  String get diagnosticsLblPendingBp => '挂起断点';

  @override
  String get diagnosticsLblTun => 'TUN 状态';

  @override
  String get diagnosticsModeCollabShort => '协同';

  @override
  String get diagnosticsModeLocalShort => '单体';

  @override
  String get diagnosticsRefreshTip => '刷新状态';

  @override
  String get diagnosticsSecDisk => '磁盘与缓存占用';

  @override
  String get diagnosticsSecMetrics => '运行指标明细';

  @override
  String get diagnosticsTitle => '内核状态与诊断';

  @override
  String get diagnosticsValCollab => '协同模式';

  @override
  String diagnosticsValCollabAddr(String addr) {
    return '协同模式 ($addr)';
  }

  @override
  String diagnosticsValConns(int active, int total) {
    return '活跃 $active / 累计 $total';
  }

  @override
  String get diagnosticsValDetecting => '检测中';

  @override
  String get diagnosticsValLocal => '本机单体模式';

  @override
  String get diagnosticsValOverlayOff => '已关闭';

  @override
  String get diagnosticsValOverlayOn => '显示中';

  @override
  String diagnosticsValPendingBp(int count) {
    return '$count 条';
  }

  @override
  String get dnsEmptySub => '仅支持标准 DNS 或 DoH 二进制查询/响应。';

  @override
  String get dnsEmptyTitle => '暂无可解析的 DNS 报文';

  @override
  String get dnsSecDetail => 'DNS 解析详情';

  @override
  String get dnsSecRawJson => '原始 JSON';

  @override
  String get filterUnnamed => '未命名筛选';

  @override
  String get flowDetailAttrApp => '应用';

  @override
  String get flowDetailAttrClientAddr => '客户端地址';

  @override
  String get flowDetailAttrConnStream => '连接 / 流 ID';

  @override
  String get flowDetailAttrDuration => '总耗时';

  @override
  String get flowDetailAttrError => '错误信息';

  @override
  String flowDetailAttrFailed(String err) {
    return '失败: $err';
  }

  @override
  String get flowDetailAttrGateway => '网关处置';

  @override
  String get flowDetailAttrInProgress => '进行中';

  @override
  String get flowDetailAttrMethod => '请求方法';

  @override
  String get flowDetailAttrProtocol => '协议';

  @override
  String get flowDetailAttrReplayed => '重发请求';

  @override
  String get flowDetailAttrReqSize => '请求大小';

  @override
  String get flowDetailAttrReqType => '请求类型';

  @override
  String get flowDetailAttrRespSize => '响应大小';

  @override
  String get flowDetailAttrRespType => '响应类型';

  @override
  String get flowDetailAttrServerAddr => '服务器地址';

  @override
  String flowDetailAttrSizeBreakdown(String total, String hdr, String body) {
    return '$total (头 $hdr + 体 $body)';
  }

  @override
  String get flowDetailAttrSource => '来源标记';

  @override
  String get flowDetailAttrStatus => '状态码';

  @override
  String get flowDetailAttrTime => '发起时间';

  @override
  String get flowDetailAttrTotalSize => '传输总量';

  @override
  String get flowDetailBinB64Invalid => '二进制 Base64 数据无效或已截断，无法生成 Hex 视图';

  @override
  String flowDetailBinInvalidTextHint(int len) {
    return '二进制正文（Base64 数据无效或已截断，长度 $len），无法按文本解码。';
  }

  @override
  String flowDetailBinNoTextHint(int len, String imgHint) {
    return '二进制正文（共 $len B），无纯文本表示。\n请切换至「Hex」$imgHint视图查看，或点击右上角「复制」获取 Base64 原文。';
  }

  @override
  String flowDetailBinaryBodyHint(String size, int len, String tab) {
    return '<二进制正文 · $size · Base64 长度 $len，请切换至「$tab」页签以 Hex 或图片方式查看>';
  }

  @override
  String get flowDetailBodyTruncatedHint => '当前正文较大，已按轻量模式截断预览。';

  @override
  String get flowDetailCopiedBase64 => '已复制 Base64 正文';

  @override
  String get flowDetailCopiedBody => '已复制正文';

  @override
  String get flowDetailCopiedCookie => '已复制 Cookie';

  @override
  String get flowDetailCopiedCurl => '已复制 cURL 命令';

  @override
  String get flowDetailCopiedFormField => '已复制表单字段';

  @override
  String get flowDetailCopiedHex => '已复制 Hex 正文';

  @override
  String get flowDetailCopiedJson => '已复制 JSON';

  @override
  String get flowDetailCopiedRawReq => '已复制原始请求';

  @override
  String get flowDetailCopiedRawResp => '已复制原始响应';

  @override
  String get flowDetailDecodeErrEmpty => '解码失败或无数据';

  @override
  String flowDetailDecodeResultTitle(String kind) {
    return '$kind 解码结果';
  }

  @override
  String get flowDetailDiffBaseSetTip => '已设为对比基准，请在另一条会话选择「与基准对比」';

  @override
  String get flowDetailEditReplayTip => '编辑并重发';

  @override
  String get flowDetailEmbeddedJson => '内嵌 JSON';

  @override
  String get flowDetailEmbeddedJsonSub => '内嵌 JSON 格式化预览';

  @override
  String get flowDetailExportFlowOnlyLive => '导出 .flow 失败（仅支持实时库或历史批次会话）';

  @override
  String get flowDetailExportHarOnlyLive => '导出 HAR 失败（仅支持导出实时库或历史批次中的会话）';

  @override
  String get flowDetailExportedFlowShare => '已导出 .flow 并调用系统分享';

  @override
  String get flowDetailExportedHarShare => '已导出 HAR 并调用系统分享';

  @override
  String get flowDetailFieldDefault => '字段';

  @override
  String get flowDetailFmtJsonTip => '格式化查看 JSON';

  @override
  String flowDetailFormFieldTitle(String name) {
    return '表单字段「$name」';
  }

  @override
  String flowDetailHexTruncated(int len) {
    return '…（共 $len 字节，仅展示前 4KB）';
  }

  @override
  String get flowDetailHighlightSub => '高亮颜色将同步到列表与桌面端规则体系';

  @override
  String get flowDetailHighlightTitle => '设置会话高亮';

  @override
  String get flowDetailHitBreakpoint => '断点';

  @override
  String flowDetailHitCount(int count) {
    return '命中 $count 次';
  }

  @override
  String get flowDetailHitGate => '网关';

  @override
  String get flowDetailHitMapLocal => '本地映射';

  @override
  String get flowDetailHitMirror => '镜像';

  @override
  String get flowDetailHitRewrite => '重写';

  @override
  String get flowDetailHitScript => '脚本';

  @override
  String get flowDetailImageB64Invalid => '图片 Base64 数据无效或已截断，无法解码展示';

  @override
  String get flowDetailImageDecodeFail => '图片解码失败';

  @override
  String flowDetailImageMetaHint(String ct, String size) {
    return '$ct$size（点击图片可放大缩放）';
  }

  @override
  String get flowDetailImagePreview => '图片预览';

  @override
  String flowDetailJwtExpSub(String state, String time) {
    return '$state · 过期时间 $time';
  }

  @override
  String get flowDetailJwtExpired => '已过期';

  @override
  String get flowDetailJwtNoExp => '无 exp 过期字段';

  @override
  String get flowDetailJwtResultTitle => 'JWT 解码结果';

  @override
  String get flowDetailJwtValid => '有效';

  @override
  String flowDetailLoadDetailErr(String err) {
    return '加载详情失败：$err';
  }

  @override
  String get flowDetailLoadFullBody => '加载完整正文';

  @override
  String get flowDetailLoadFullBodyFail => '拉取完整解码正文失败（可能正文未落盘或已被清理）';

  @override
  String get flowDetailMenuCodeGen21 => '生成代码（21 种语言）';

  @override
  String get flowDetailMenuCopyCurl => '复制 cURL 命令';

  @override
  String get flowDetailMenuExportFlow => '导出单条 .flow 归档';

  @override
  String get flowDetailMenuExportHar => '导出单条 HAR 分享';

  @override
  String get flowDetailMenuHighlight => '高亮标色';

  @override
  String get flowDetailMenuJwt => '检测并解码 JWT';

  @override
  String get flowDetailMenuNewBp => '以此创建断点规则';

  @override
  String get flowDetailMenuNewGw => '以此创建网关规则';

  @override
  String get flowDetailMenuNewRw => '以此创建重写规则';

  @override
  String get flowDetailMenuNewTh => '以此创建限速规则';

  @override
  String get flowDetailModeAutoJson => '自动/JSON';

  @override
  String get flowDetailModeJsonTree => 'JSON 树';

  @override
  String get flowDetailModeText => '纯文本';

  @override
  String get flowDetailMsgPackErr => '无法按 MessagePack 解码';

  @override
  String get flowDetailMultipartErr => '无法解析 Multipart 分片内容';

  @override
  String flowDetailMultipartFile(String name) {
    return '文件: $name';
  }

  @override
  String get flowDetailNoBody => '无正文内容';

  @override
  String get flowDetailNoJwtFound => '当前会话头或正文中未检测到 JWT';

  @override
  String get flowDetailNone => '无';

  @override
  String get flowDetailNoteHint => '输入备注，留空可清除';

  @override
  String get flowDetailNoteTitle => '会话备注';

  @override
  String get flowDetailOrImageView => '或「图片」';

  @override
  String get flowDetailProtoCfgHint => 'JSON 格式的 /api/proto/config 配置';

  @override
  String get flowDetailProtoCfgSaved => '已保存 .proto Schema 配置';

  @override
  String get flowDetailProtoCfgTitle => '管理 .proto Schema 配置';

  @override
  String get flowDetailQueryLabel => 'Query 参数';

  @override
  String get flowDetailRawReqTitle => '原始请求报文';

  @override
  String get flowDetailRawRespTitle => '原始响应报文';

  @override
  String flowDetailReplayOkDetail(int code, int ms) {
    return '重发成功：$code · ${ms}ms';
  }

  @override
  String get flowDetailReplayTip => '一键重发';

  @override
  String get flowDetailSecAttrs => '基础属性';

  @override
  String flowDetailSecEarlyHints(int count) {
    return '早期提示 Early Hints ($count)';
  }

  @override
  String flowDetailSecForm(int count) {
    return 'Form 表单解析 ($count)';
  }

  @override
  String flowDetailSecHits(int count) {
    return '拦截器命中 ($count)';
  }

  @override
  String flowDetailSecNotes(int count) {
    return '控制台提示 ($count)';
  }

  @override
  String flowDetailSecQuery(int count) {
    return 'Query 参数 ($count)';
  }

  @override
  String flowDetailSecReqBody(String size) {
    return '请求体 ($size)';
  }

  @override
  String flowDetailSecReqHeaders(int count) {
    return '请求头 ($count)';
  }

  @override
  String flowDetailSecReqTrailers(int count) {
    return '请求尾部 Trailers ($count)';
  }

  @override
  String flowDetailSecRespBody(String size) {
    return '响应体 ($size)';
  }

  @override
  String flowDetailSecRespHeaders(int count) {
    return '响应头 ($count)';
  }

  @override
  String flowDetailSecRespTrailers(int count) {
    return '响应尾部 Trailers ($count)';
  }

  @override
  String get flowDetailSecTiming => '耗时分布';

  @override
  String get flowDetailSecTls => 'TLS 与服务端证书';

  @override
  String get flowDetailStatDuration => '耗时';

  @override
  String get flowDetailSummaryFallback => '未找到完整详情，当前基于摘要展示';

  @override
  String get flowDetailTabOverview => '总览';

  @override
  String get flowDetailTabRaw => '原始';

  @override
  String get flowDetailTabRequest => '请求';

  @override
  String get flowDetailTabResponse => '响应';

  @override
  String get flowDetailTabSse => '事件(SSE)';

  @override
  String get flowDetailTabWs => '消息(WS)';

  @override
  String flowDetailTimeRecv(int ms) {
    return '接收响应 ${ms}ms';
  }

  @override
  String flowDetailTimeSend(int ms) {
    return '请求发送 ${ms}ms';
  }

  @override
  String flowDetailTimeWait(int ms) {
    return '等待首包 ${ms}ms';
  }

  @override
  String get flowDetailTlsCipher => '加密套件';

  @override
  String get flowDetailTlsCn => '站点证书 CN';

  @override
  String get flowDetailTlsCopyLabel => 'TLS 信息';

  @override
  String get flowDetailTlsHandshakeErr => '握手错误';

  @override
  String get flowDetailTlsIssuer => '颁发机构';

  @override
  String get flowDetailTlsNotAfter => '有效期至';

  @override
  String get flowDetailTlsVersion => 'TLS 版本';

  @override
  String get flowDetailTlsWarning => '证书提示';

  @override
  String get flowDetailUnknownSize => '未知大小';

  @override
  String get flowDetailView => '查看';

  @override
  String flowDiffBinaryPlaceholder(String size) {
    return '[二进制内容 · 约 $size]';
  }

  @override
  String get flowDiffDisableJsonFmt => '关闭 JSON 格式化';

  @override
  String get flowDiffEnableJsonFmt => '开启 JSON 格式化';

  @override
  String get flowDiffHeadOverview => 'URL / 方法 / 状态 / 耗时 / 大小';

  @override
  String get flowDiffHeadReqBody => '请求体对比';

  @override
  String get flowDiffHeadReqHeaders => '请求头对比';

  @override
  String get flowDiffHeadRespBody => '响应体对比';

  @override
  String get flowDiffHeadRespHeaders => '响应头对比';

  @override
  String flowDiffLoadErr(String err) {
    return '加载会话详情失败：$err';
  }

  @override
  String flowDiffMissingFullBanner(String side) {
    return '$side完整详情未找到，当前基于摘要展示。';
  }

  @override
  String get flowDiffOnlyChanges => '仅看差异行';

  @override
  String get flowDiffShowAllLines => '显示全部行';

  @override
  String get flowDiffSideA => 'A 基准';

  @override
  String get flowDiffSideB => 'B 对比';

  @override
  String get flowDiffSideBoth => '两侧';

  @override
  String get flowDiffSummaryOnlyPlaceholder => '[摘要态未载入正文 · 请在详情页加载完整正文后对比]';

  @override
  String get flowDiffSwapTip => '交换 A/B';

  @override
  String get flowDiffTabOverview => '总览';

  @override
  String get flowDiffTabReqBody => '请求体';

  @override
  String get flowDiffTabReqHeaders => '请求头';

  @override
  String get flowDiffTabRespBody => '响应体';

  @override
  String get flowDiffTabRespHeaders => '响应头';

  @override
  String get flowDiffTitle => '会话对比 (Diff)';

  @override
  String get gatewayActAllow => '仅允许';

  @override
  String get gatewayActBlockIn => '屏蔽(入)';

  @override
  String get gatewayActBlockOut => '屏蔽(出)';

  @override
  String get gatewayActBlockShort => '屏蔽';

  @override
  String get gatewayActBypass => '绕行(不抓包)';

  @override
  String get gatewayActSuspendIn => '挂起(入)';

  @override
  String get gatewayActSuspendOut => '挂起(出)';

  @override
  String get gatewayActionPolicyLabel => '动作策略';

  @override
  String get gatewayAddTarget => '添加匹配项';

  @override
  String get gatewayBarMove => '移动';

  @override
  String gatewayBatchDeleteMsg(int count) {
    return '确定删除已选中的 $count 条网关规则吗？此操作无法撤销。';
  }

  @override
  String get gatewayBatchDeleteTitle => '批量删除网关规则';

  @override
  String gatewayDefaultNamePrefix(String host) {
    return '网关 $host';
  }

  @override
  String get gatewayDeleteFolderTip => '删除文件夹';

  @override
  String gatewayDeleteMsg(String title) {
    return '确定删除网关规则「$title」吗？此操作无法撤销。';
  }

  @override
  String get gatewayDeleteTitle => '删除网关规则';

  @override
  String gatewayDeletedCount(int count) {
    return '已删除 $count 条网关规则';
  }

  @override
  String get gatewayEditorEditTitle => '编辑网关规则';

  @override
  String get gatewayEditorNewTitle => '新建网关规则';

  @override
  String get gatewayEmptySub =>
      '支持 L4/L7 的「仅允许」「绕行」「屏蔽(出/入)」「挂起(出/入)」及域名、IP/CIDR、HTTP、WebSocket 匹配。\n优先级：仅允许 > 绕行 > 屏蔽 > 挂起。';

  @override
  String get gatewayEmptyTitle => '暂无网关规则';

  @override
  String get gatewayErrNeedRule => '请至少填写一条域名、IP/CIDR 或 URL 匹配项';

  @override
  String get gatewayExportFail => '导出网关规则失败';

  @override
  String get gatewayExportedShare => '已导出网关规则并调用系统分享';

  @override
  String get gatewayFallbackName => '网关';

  @override
  String gatewayFolderEnabledRatio(int enabled, int total) {
    return '$enabled / $total 条启用';
  }

  @override
  String get gatewayFolderLabel => '文件夹';

  @override
  String get gatewayFoldersSub => '支持新建、整组启停、排序、重命名与删除';

  @override
  String get gatewayFoldersTitle => '网关文件夹管理';

  @override
  String gatewayImportedCount(String count) {
    return '已导入 $count 条网关规则';
  }

  @override
  String get gatewayLayerL4 => '网络层 L4';

  @override
  String get gatewayLayerL7 => '应用层 L7';

  @override
  String get gatewayLayerLabel => '作用层级';

  @override
  String gatewayLoadErrEx(String err) {
    return '读取网关配置异常：$err';
  }

  @override
  String get gatewayLoadErrLock => '无法从本地内核读取网关配置，已锁定写入以防覆盖原有规则。';

  @override
  String get gatewayLoadFailTitle => '加载网关配置失败';

  @override
  String get gatewayMatchTypeLabel => '匹配类型';

  @override
  String get gatewayMenuBatchManage => '多选批量管理';

  @override
  String get gatewayMenuDelete => '删除规则';

  @override
  String get gatewayMenuEdit => '编辑规则';

  @override
  String get gatewayMenuExport => '导出网关配置';

  @override
  String get gatewayMenuFolders => '管理文件夹';

  @override
  String get gatewayMenuImport => '导入网关配置';

  @override
  String get gatewayMenuMoveDown => '下移优先级';

  @override
  String get gatewayMenuMoveFolder => '移动到文件夹';

  @override
  String get gatewayMenuMoveUp => '上移优先级';

  @override
  String gatewayMenuSuspendSec(int sec) {
    return '挂起超时 (${sec}s)';
  }

  @override
  String gatewayMoveToFolderTitle(int count) {
    return '移动 $count 条网关规则到文件夹';
  }

  @override
  String get gatewayMoveUpTip => '上移';

  @override
  String gatewayMovedTo(String dest) {
    return '已移动到「$dest」';
  }

  @override
  String get gatewayNewFolderLabel => '新建文件夹名称';

  @override
  String get gatewayNoFolders => '暂无网关文件夹。';

  @override
  String get gatewayNoMatchSub => '可尝试清空搜索词或切换文件夹。';

  @override
  String get gatewayNoMatchTitle => '没有匹配的网关规则';

  @override
  String get gatewayRenameFolderTitle => '重命名文件夹';

  @override
  String get gatewayRenameTitle => '重命名网关规则';

  @override
  String get gatewayRootShort => '根目录';

  @override
  String get gatewayRootUngrouped => '根目录（未分组）';

  @override
  String get gatewayRuleNameLabel => '规则名称';

  @override
  String get gatewaySaveBlocked => '网关配置尚未成功载入，已禁止写回以防覆盖旧规则';

  @override
  String gatewaySaveErr(String err) {
    return '保存网关配置失败：$err';
  }

  @override
  String get gatewaySaveRuleBtn => '保存网关规则';

  @override
  String get gatewaySearchHint => '搜索网关名称、域名/IP/URL、动作或文件夹…';

  @override
  String gatewaySelectedCount(int count) {
    return '已选 $count 条网关';
  }

  @override
  String get gatewayShowBlocked => '在抓包列表中显示被屏蔽的流量';

  @override
  String get gatewayStateDisable => '停用';

  @override
  String get gatewayStateEnable => '启用';

  @override
  String get gatewaySuspendDesc =>
      '命中「挂起(出/入)」规则时，不中断连接并等待指定秒数以模拟网络超时（默认 60 秒）。';

  @override
  String gatewaySuspendSaved(int sec) {
    return '已将网关挂起时长设为 $sec 秒';
  }

  @override
  String get gatewaySuspendSecLabel => '挂起秒数';

  @override
  String get gatewaySuspendTitle => '网关挂起超时时长';

  @override
  String gatewayTargetsSec(int count) {
    return '匹配目标列表（$count 项）';
  }

  @override
  String get gatewayTitle => '网关控制';

  @override
  String gatewayToggledCount(String state, int count) {
    return '已$state $count 条网关规则';
  }

  @override
  String get gatewayTypeDomain => '域名';

  @override
  String get gatewayUnitSec => '秒';

  @override
  String get gatewayWildcardHint => '通配符 * ?';

  @override
  String highlightClearColor(String label) {
    return '清空$label';
  }

  @override
  String get highlightColorBlue => '蓝色';

  @override
  String get highlightColorCyan => '青色';

  @override
  String get highlightColorGreen => '绿色';

  @override
  String get highlightColorRed => '红色';

  @override
  String get highlightColorStrike => '划线';

  @override
  String get highlightColorYellow => '黄色';

  @override
  String get highlightDesc =>
      '按优先级顺序匹配（红 > 黄 > 绿 > 蓝 > 青 > 划线），命中即停。四类条件之间为「与」，同一类内多选为「或」。保存后自动回溯，不会覆盖手动高亮。';

  @override
  String get highlightLoadErrLock => '读取自动高亮规则失败，已锁定保存以防覆盖旧配置。';

  @override
  String get highlightLoadFailSub => '请确认本地抓包内核运行正常。';

  @override
  String get highlightLoadFailTitle => '加载自动高亮失败';

  @override
  String get highlightSaveApplyBtn => '保存并应用';

  @override
  String get highlightSaveApplyTip => '保存并回溯应用';

  @override
  String get highlightSavedApplied => '已保存自动高亮规则并回溯应用';

  @override
  String get highlightSecContentType => '响应类型 (Content-Type)';

  @override
  String get highlightSecInterceptor => '命中拦截器 (Interceptor)';

  @override
  String get highlightSecMethod => '请求方法 (Method)';

  @override
  String get highlightSecStatus => '状态码 (Status)';

  @override
  String get highlightTitle => '自动高亮规则';

  @override
  String get highlightTypeAudio => '音频';

  @override
  String get highlightTypeBinary => '二进制';

  @override
  String get highlightTypeFont => '字体';

  @override
  String get highlightTypeForm => '表单';

  @override
  String get highlightTypeImage => '图片';

  @override
  String get highlightTypeText => '纯文本';

  @override
  String get highlightTypeVideo => '视频';

  @override
  String get historyActionCleanup => '清理';

  @override
  String get historyActionExport => '导出';

  @override
  String get historyActionImport => '导入';

  @override
  String get historyActionSnapshot => '保存快照';

  @override
  String get historyAutoSaveSub => '抓包每 30 秒增量保存 · 停止时封存';

  @override
  String get historyAutoSaveTitle => '自动保存历史';

  @override
  String get historyBatchDeleteBtn => '批量删除';

  @override
  String historyBatchDeleteMsg(int count) {
    return '确定永久删除选中的 $count 个历史批次吗？此操作无法撤销。';
  }

  @override
  String get historyBatchDeleteTitle => '批量删除历史批次';

  @override
  String historyBatchFallback(String id) {
    return '批次 $id';
  }

  @override
  String get historyBatchManageTip => '批量管理';

  @override
  String get historyBatchNameLabel => '批次名称';

  @override
  String get historyChipErr => '4xx/错';

  @override
  String get historyChipHl => '高亮';

  @override
  String get historyCleanExpiredForever => '当前为永久保留，不会自动过期';

  @override
  String historyCleanExpiredSub(String label) {
    return '清理超过 $label的非星标批次';
  }

  @override
  String get historyCleanExpiredTitle => '立即清理过期批次';

  @override
  String get historyCleanFail => '清理失败';

  @override
  String historyCleanedCount(int n) {
    return '已清理 $n 个过期批次';
  }

  @override
  String historyCleanupSub(int total, int star, String size) {
    return '当前共 $total 个批次（星标 $star 个）· 占用 $size';
  }

  @override
  String get historyCleanupTitle => '清理与维护';

  @override
  String historyClearFail(String err) {
    return '清空失败：$err';
  }

  @override
  String get historyClearSub => '默认保留星标批次（与桌面端一致），可按需切换为全部清空';

  @override
  String historyClearedAll(int removed) {
    return '已清空 $removed 个历史批次';
  }

  @override
  String historyClearedKeepStar(int removed, int star) {
    return '已清理 $removed 个批次（已保留 $star 个星标）';
  }

  @override
  String get historyCollabNotice => '当前为协同模式 · 仅显示手机本机历史记录。';

  @override
  String get historyCoreStoppedNotice => '本地内核尚未启动，启动抓包后即可查看、保存与管理历史记录。';

  @override
  String historyCountItems(int count) {
    return '$count 条';
  }

  @override
  String get historyDeepSearchTip => '内核深度全文搜索（含头/体）';

  @override
  String historyDeleteBatchMsg(String title, int count) {
    return '确定删除历史批次「$title」（共 $count 条会话）吗？此操作无法撤销。';
  }

  @override
  String get historyDeleteBatchTitle => '删除历史批次';

  @override
  String get historyDeleteFail => '删除失败';

  @override
  String get historyDeleteFlowMsg => '确定从当前历史批次中删除此条会话吗？';

  @override
  String get historyDeleteFlowTitle => '删除历史会话';

  @override
  String get historyDeleteFromBatch => '从批次删除';

  @override
  String get historyDeletedBatch => '已删除历史批次';

  @override
  String historyDeletedCount(int count) {
    return '已删除 $count 个历史批次';
  }

  @override
  String get historyEditRemarkTitle => '编辑备注';

  @override
  String get historyEmptyBatchesSub => '开启自动保存后每次抓包会自动归档，也可点击上方「保存快照」手动留档。';

  @override
  String get historyEmptyBatchesTitle => '暂无历史批次';

  @override
  String get historyExitSelectTip => '退出多选';

  @override
  String get historyExportArchiveTip => '导出归档';

  @override
  String historyExportBatchNamed(String label) {
    return '导出批次「$label」';
  }

  @override
  String get historyExportBatchTitle => '导出历史批次';

  @override
  String get historyExportCurrentTip => '导出当前抓包列表';

  @override
  String get historyExportFlowEmpty => '导出 .flow 归档失败（列表为空或内核暂不可用）';

  @override
  String get historyExportHarEmpty => '导出 HAR 失败（列表为空或内核暂不可用）';

  @override
  String get historyExportShareFlow => '导出并分享 .flow 归档';

  @override
  String get historyExportShareFlowSub => '保留高亮、备注、WS/SSE 等 Qing 完整元数据';

  @override
  String get historyExportShareHar => '导出并分享 HAR 1.2';

  @override
  String get historyExportShareHarSub => '通用标准格式，兼容 Chrome DevTools / Charles';

  @override
  String get historyExportSheetSub => '支持标准 HAR 1.2 与桌面端 Qing 完整 .flow 归档';

  @override
  String get historyFilterFlowsHint => '筛选 URL、域名、状态码或备注…';

  @override
  String get historyFlowRemarkLabel => '历史会话备注';

  @override
  String historyFlowSavedTo(String path) {
    return '.flow 已保存至 $path';
  }

  @override
  String get historyFlowShared => '.flow 归档已保存并拉起系统分享';

  @override
  String historyHarSavedTo(String path) {
    return 'HAR 已保存至 $path';
  }

  @override
  String get historyHarShared => 'HAR 已保存并拉起系统分享';

  @override
  String historyImportedSub(int count) {
    return '共 $count 条会话 · 点击筛选浏览';
  }

  @override
  String historyImportedTitle(String name) {
    return '已导入：$name';
  }

  @override
  String historyLoadMore(int loaded, int total) {
    return '加载更多（已载 $loaded/$total）';
  }

  @override
  String get historyLoading => '加载中…';

  @override
  String get historyMenuDeleteBatch => '删除此批次';

  @override
  String get historyMenuExportBoth => '导出 HAR / .flow';

  @override
  String get historyMenuRename => '重命名';

  @override
  String get historyMetricBatches => '历史批次';

  @override
  String get historyMetricDisk => '磁盘占用';

  @override
  String get historyMetricFlows => '累计会话';

  @override
  String get historyNoFileSelected => '未选择文件';

  @override
  String get historyNoFinishedFlows => '当前抓包列表没有已完成的会话可保存';

  @override
  String get historyNoFlowMatchSub => '请调整关键词或切换上方筛选标签。';

  @override
  String get historyNoFlowMatchTitle => '没有符合条件的会话';

  @override
  String get historyNoMatchBatchesSub => '请尝试清空搜索关键词或取消「星标」筛选。';

  @override
  String get historyNoMatchBatchesTitle => '没有匹配的批次';

  @override
  String historyParsedFile(String name, int count) {
    return '已解析 $name（共 $count 条会话）';
  }

  @override
  String get historyReadBatchFail => '读取批次失败';

  @override
  String historyReadFileFail(String err) {
    return '读取文件失败：$err';
  }

  @override
  String get historyRefreshBatchesTip => '刷新批次';

  @override
  String get historyRegrantStillNo => '仍未授予「所有文件访问权限」';

  @override
  String get historyRegranted => '已重新授予所有文件访问权限';

  @override
  String historyRemarkPrefix(String text) {
    return '备注：$text';
  }

  @override
  String get historyRenameFail => '重命名失败';

  @override
  String get historyRenameTitle => '重命名历史批次';

  @override
  String historyRenamedTo(String name) {
    return '已重命名为「$name」';
  }

  @override
  String get historyRetentionTitle => '保留时间';

  @override
  String get historySaveFlowLocal => '保存 .flow 到 Download/Qing';

  @override
  String get historySaveFlowLocalSub => '与桌面端 Qing 无损互导';

  @override
  String get historySaveHarLocal => '保存 HAR 到 Download/Qing';

  @override
  String get historySaveHarLocalSub => '直接落盘到本地下载目录';

  @override
  String historySaveShareFail(String err) {
    return '保存/分享失败：$err';
  }

  @override
  String historySaveSnapshotFail(String err) {
    return '保存失败：$err';
  }

  @override
  String historySavedSnapshot(String count) {
    return '已保存 $count 条会话到历史记录';
  }

  @override
  String get historySearchBatchHint => '搜索批次名称、来源或 ID…';

  @override
  String get historySearchEmptyWarn => '请先输入搜索关键词';

  @override
  String historySearchFail(String err) {
    return '搜索失败：$err';
  }

  @override
  String get historySecLocalBatches => '本地历史批次';

  @override
  String get historyStarChip => '星标';

  @override
  String get historyStarTip => '标星置顶';

  @override
  String get historyStarUpdateFail => '更新星标失败';

  @override
  String get historyStorageDirTap => '点击查看或切换目录';

  @override
  String historyStorageDirTitle(String loc) {
    return '存储目录 · $loc';
  }

  @override
  String get historyStorageLostSub => '当前自定义目录暂时无法读写，已保留原配置以免数据丢失。';

  @override
  String get historyStorageLostTitle => '存储目录访问权限已失效';

  @override
  String get historySwitchDefaultFail => '切回默认目录失败';

  @override
  String get historyTagAuto => '自动';

  @override
  String get historyTagCapture => '抓包';

  @override
  String get historyTagSnapshot => '快照';

  @override
  String get historyTitle => '历史记录';

  @override
  String get historyUnknownError => '未知错误';

  @override
  String get historyUnstarTip => '取消星标';

  @override
  String get historyStorageBtnAlreadyCurrent => '已是当前目录';

  @override
  String get historyStorageBtnMigrateApply => '迁移并应用';

  @override
  String get historyStorageBtnMigrating => '正在校验与迁移…';

  @override
  String get historyStorageBtnOpeningPicker => '正在打开系统选择器…';

  @override
  String get historyStorageBtnPickFolder => '选择文件夹';

  @override
  String get historyStorageBtnSwitchNoMigrate => '切回所选目录（不迁移）';

  @override
  String get historyStorageChangeFolder => '更换文件夹';

  @override
  String get historyStorageClearAllBtn => '全部清空';

  @override
  String historyStorageClearAllMsg(int total) {
    return '确定永久清空全部 $total 个历史批次吗？此操作无法撤销。';
  }

  @override
  String historyStorageClearKeepStarMsg(int del, int star) {
    return '将永久删除 $del 个非星标批次，保留 $star 个星标批次。';
  }

  @override
  String get historyStorageClearTitle => '清空历史记录';

  @override
  String get historyStorageClearUnstarredBtn => '清理非星标';

  @override
  String get historyStorageConfirmSwitchBack => '确认切回';

  @override
  String get historyStorageCurrentBadge => '当前';

  @override
  String historyStorageCustomAppendedSub(String raw) {
    return '已自动附加 Qing 子目录（原选：$raw）';
  }

  @override
  String get historyStorageCustomDays => '自定义天数';

  @override
  String get historyStorageCustomDaysHint => '输入天数（0 = 永久保留）';

  @override
  String get historyStorageCustomNote => '非 Qing 目录将自动创建 Qing 子目录；需「所有文件访问权限」。';

  @override
  String get historyStorageCustomPickerSub => '通过系统文件管理器选择本地文件夹';

  @override
  String get historyStorageCustomTitle => '自定义文件夹';

  @override
  String get historyStorageDirAppInternalLabel => '应用内部私有目录（默认）';

  @override
  String get historyStorageDirCustom => '自定义目录';

  @override
  String get historyStorageDirDefaultShort => '默认目录';

  @override
  String get historyStorageDirExternalApp => '外部应用专属目录';

  @override
  String get historyStorageDirInternalDefault => '内部私有目录（默认）';

  @override
  String get historyStorageDirUnusable => '无法使用所选文件夹';

  @override
  String get historyStorageErrDaysRange => '天数范围须在 0~3650 之间';

  @override
  String get historyStorageErrInvalidDays => '请输入有效天数（0~3650）';

  @override
  String get historyStorageExternalNote => '无需权限，可通过 USB / ADB 访问导出。';

  @override
  String get historyStorageInternalNote => '无需额外权限，稳定性最佳，卸载应用后自动清除。';

  @override
  String historyStorageKeepDays(int days) {
    return '$days 天';
  }

  @override
  String get historyStorageKeepForever => '永久保留';

  @override
  String get historyStorageKeepForeverShort => '永久';

  @override
  String get historyStorageKeepStarredOption => '保留星标批次（推荐）';

  @override
  String get historyStorageMigrateDesc => '正文（bodies）与历史记录（history）将统一迁移到新目录：';

  @override
  String get historyStorageMigrateFail => '迁移失败，请检查目录是否可写';

  @override
  String get historyStorageMigrateTitle => '迁移数据存储目录';

  @override
  String get historyStorageMigratedBackupKept => '已迁移至新目录（旧目录已保留作备份）';

  @override
  String get historyStorageMigratedCleaned => '已迁移至新目录并清理旧数据';

  @override
  String get historyStorageMigratedPartialClean => '已迁移至新目录（部分旧文件暂未清理）';

  @override
  String get historyStorageNewDir => '新目录';

  @override
  String get historyStorageNoAllFilesPick => '未授予「所有文件访问权限」，无法选择共享存储目录';

  @override
  String get historyStorageOldDir => '原目录';

  @override
  String historyStoragePendingMove(String size) {
    return '待搬运：$size';
  }

  @override
  String get historyStoragePermAllFilesBody =>
      '受 Android 分区存储限制，将历史记录与响应正文存放到 Documents / Download 等共享目录需要「所有文件访问权限」。\n\n授权后将自动打开系统文件夹选择器；如不需要共享目录，也可随时使用应用专属目录（零权限）。';

  @override
  String get historyStoragePermAllFilesTitle => '需要「所有文件访问权限」';

  @override
  String get historyStoragePermGoGrant => '前往授权';

  @override
  String get historyStoragePermLostSub => '原共享目录暂不可读写，配置已保留以免数据丢失。';

  @override
  String get historyStoragePermLostTitle => '「所有文件访问权限」已失效';

  @override
  String get historyStoragePermNotNow => '暂不';

  @override
  String get historyStorageQuickPresets => '快捷预设';

  @override
  String get historyStorageRegrantBtn => '前往重新授权';

  @override
  String get historyStorageRemoveOldSub =>
      '默认关闭以保留备份；勾选仅清理旧 bodies / history，保留配置与证书。';

  @override
  String get historyStorageRemoveOldToggle => '迁移成功后删除旧目录';

  @override
  String get historyStorageRetentionNote =>
      '说明：默认保留 3 天；标星批次豁免到期自动清理，始终保留直到手动删除。';

  @override
  String historyStorageRetentionSet(String label) {
    return '保留时间已设为$label';
  }

  @override
  String historyStorageRetentionSetRemoved(String label, int removed) {
    return '保留时间已设为$label，已清理 $removed 个过期批次';
  }

  @override
  String historyStorageRetentionSheetSub(String label) {
    return '当前：$label · 修改后立即清理过期非星标批次';
  }

  @override
  String get historyStorageRetentionSheetTitle => '历史记录保留时间';

  @override
  String get historyStorageSaveNeedCore => '保存失败，请确认本地内核已就绪';

  @override
  String historyStorageSizeDetail(String bodies, String history) {
    return '（正文 $bodies · 历史 $history）';
  }

  @override
  String get historyStorageSizeUnknownOk => '未知（不影响迁移）';

  @override
  String get historyStorageStartMigrate => '开始迁移';

  @override
  String get historyStorageStillNoAllFiles => '仍未授予「所有文件访问权限」，当前共享目录暂不可读写';

  @override
  String get historyStorageStorageSubDefault => '与桌面端对齐，正文与历史记录统一存放于同一根目录';

  @override
  String historyStorageStorageSubStats(String size) {
    return '当前占用 $size · bodies 与 history 统一存放';
  }

  @override
  String get historyStorageStorageTitle => '数据存储目录';

  @override
  String get historyStorageSwitchBackFail => '切回目录失败，请稍后重试';

  @override
  String historyStorageSwitchDefaultBody(String target) {
    return '当前共享目录暂时无法读写，切换为「$target」时将跳过旧文件迁移，原目录中的历史数据会保留不动（重新授权后仍可手动切回）。';
  }

  @override
  String get historyStorageSwitchDefaultBtn => '切回默认目录';

  @override
  String get historyStorageSwitchDefaultTitle => '切回默认目录？';

  @override
  String historyStorageSwitchedBackMsg(String label) {
    return '已切回$label（原目录数据已保留）';
  }

  @override
  String get historyStorageUnitDay => '天';

  @override
  String kernelApiActionFailedHttp(int code) {
    return '处理失败 (HTTP $code)';
  }

  @override
  String kernelApiExtendFailedHttp(int code) {
    return '延长失败 (HTTP $code)';
  }

  @override
  String get kernelApiInvalidExpr => '表达式无效';

  @override
  String kernelApiParseCurlErr(String err) {
    return '解析 cURL 异常：$err';
  }

  @override
  String get kernelApiParseCurlFailed => '解析 cURL 失败';

  @override
  String get kernelApiParseFlowFailed => '解析 .flow 失败';

  @override
  String kernelApiPreviewFailedErr(String err) {
    return '试算失败：$err';
  }

  @override
  String kernelApiPreviewFailedHttp(int code) {
    return '试算失败 (HTTP $code)';
  }

  @override
  String kernelApiReplaceFileFailedHttp(int code) {
    return '替换文件失败 (HTTP $code)';
  }

  @override
  String get kernelApiSaveNoteFailed => '保存备注失败';

  @override
  String kernelApiSaveNoteFailedHttp(int code) {
    return '保存备注失败 (HTTP $code)';
  }

  @override
  String kernelApiSaveTimeoutFailedHttp(int code) {
    return '保存超时失败 (HTTP $code)';
  }

  @override
  String kernelApiSearchErr(String err) {
    return '搜索异常：$err';
  }

  @override
  String kernelApiSearchFailedHttp(int code) {
    return '搜索失败 (HTTP $code)';
  }

  @override
  String kernelApiUndoReplaceFailedHttp(int code) {
    return '撤销替换失败 (HTTP $code)';
  }

  @override
  String kernelApiValidateFailedHttp(int code) {
    return '校验失败 (HTTP $code)';
  }

  @override
  String mcpAiChangesSec(int count) {
    return 'AI 改过你的规则（$count）';
  }

  @override
  String get mcpAiIndepSec => 'AI 独立功能';

  @override
  String get mcpAiIndepSheetTitle => 'AI 独立规则与改动台账';

  @override
  String get mcpAiIsolationSub => '勾选的功能由 AI 独立配置，仅对 AI 来源请求生效';

  @override
  String get mcpAiIsolationTitle => '启用 AI 独立规则隔离';

  @override
  String mcpAiPortClosed(int port) {
    return '未开启（配置端口 $port）';
  }

  @override
  String get mcpAiPortEnable => '启用独立调试端口';

  @override
  String get mcpAiPortEnableSub => '经过该端口的请求会自动标记为 AI 来源';

  @override
  String mcpAiPortFail(String err) {
    return '设置 AI 调试端口失败：$err';
  }

  @override
  String mcpAiPortListening(String addr) {
    return '监听中：$addr';
  }

  @override
  String get mcpAiPortOff => 'AI 调试端口已关闭';

  @override
  String mcpAiPortOn(String addr) {
    return 'AI 调试端口已开启：$addr';
  }

  @override
  String get mcpAiPortTitle => 'AI 调试端口';

  @override
  String get mcpAliasLabel => '别名';

  @override
  String get mcpAllDevices => '全设备';

  @override
  String mcpAuditSec(int count) {
    return '调用台账（$count）';
  }

  @override
  String get mcpBatteryTip => '建议开启「忽略电池优化」，避免切后台后局域网 MCP 断连';

  @override
  String get mcpBearerOffSub => '关闭后局域网/本机任何可访问端点的客户端均可直接调用';

  @override
  String get mcpBearerOnSub => '请求须携带 Bearer 令牌鉴权';

  @override
  String get mcpBearerPlaceholder => 'Bearer 您的令牌';

  @override
  String get mcpBearerToggleFail => '更新令牌开关失败';

  @override
  String get mcpBearerToggleTitle => '启用 Bearer 令牌校验';

  @override
  String get mcpChangePortBtn => '修改端口';

  @override
  String get mcpClearAiMsg => '将清空所有 AI 独立规则及还原记录，不可撤销。';

  @override
  String get mcpClearAiTitle => '清空 AI 独立配置';

  @override
  String mcpClientsRunning(int count) {
    return '$count 个 MCP 实例正在运行';
  }

  @override
  String get mcpCollabHosted => '当前为协同模式（数据由桌面端托管）';

  @override
  String get mcpConfigBtn => '配置';

  @override
  String get mcpCopiedAdb => '已复制 adb forward 命令';

  @override
  String get mcpCopiedDeskEp => '已复制桌面端 MCP 端点 URL';

  @override
  String get mcpCopiedDeskJson => '已复制桌面端 MCP JSON 配置';

  @override
  String get mcpCopiedEp => '已复制端点 URL';

  @override
  String get mcpCopiedJsonCfg => '已复制客户端 JSON 配置';

  @override
  String get mcpCopiedPlainToken => '已复制令牌明文';

  @override
  String mcpCopiedTokenNamed(String name) {
    return '已复制令牌 $name';
  }

  @override
  String get mcpCopyAddrBtn => '复制地址';

  @override
  String get mcpCopyJsonBtn => '复制 JSON';

  @override
  String get mcpCopyJsonCfgBtn => '复制 JSON 配置';

  @override
  String get mcpCopyPlainTip => '复制明文';

  @override
  String get mcpCopyTokenBtn => '复制令牌';

  @override
  String get mcpCopyUrlBtn => '复制 URL';

  @override
  String mcpDebugSession(String id) {
    return '调试会话 $id';
  }

  @override
  String get mcpDefaultPort9002 => '默认 9002';

  @override
  String mcpDeleteTokenMsg(String name) {
    return '确定删除令牌「$name」吗？使用该令牌的客户端将无法继续连接。';
  }

  @override
  String get mcpDeleteTokenTitle => '删除令牌';

  @override
  String get mcpDeskMetaMissing =>
      '未获取到桌面端 MCP 元数据，请确认电脑端 Qing 已启动并处于同一局域网。下方仍可查看手机本地嵌入式 MCP 状态。';

  @override
  String mcpDeskSummary(String name, String state, int tools, String tok) {
    return '桌面端：$name · $state · $tools 个工具 · $tok';
  }

  @override
  String mcpDeviceMeta(String ip, int rules) {
    return '$ip · $rules 条规则';
  }

  @override
  String get mcpDevicesTitle => '设备管理';

  @override
  String get mcpEditAliasTitle => '修改设备别名';

  @override
  String get mcpEndBtn => '结束';

  @override
  String mcpIndepRulesChanges(int count) {
    return '独立规则 / 还原 ($count)';
  }

  @override
  String mcpIndepRulesSec(int count) {
    return '独立规则（$count）';
  }

  @override
  String get mcpIndepRulesShort => '独立规则 / 还原';

  @override
  String get mcpLanListenOffSub => '关闭时仅允许本机回环 / adb forward 访问';

  @override
  String mcpLanListenOnSub(int port) {
    return '独立端口 $port 已开启（仅放行私有网段 /mcp）';
  }

  @override
  String get mcpLanListenTitle => '局域网 MCP 监听';

  @override
  String get mcpLanOff => '已关闭局域网 MCP';

  @override
  String get mcpLanOnNeedToken => '已开启局域网 MCP 并启用访问令牌校验，请先创建一条令牌';

  @override
  String mcpLanOnPort(int port) {
    return '已开启局域网 MCP（端口 $port）';
  }

  @override
  String mcpLanPortDisplay(int port) {
    return '局域网端口：$port';
  }

  @override
  String get mcpLoadFailTitle => '加载 MCP 状态失败';

  @override
  String mcpManageDevicesCount(int count) {
    return '管理设备 ($count)';
  }

  @override
  String get mcpNewBtn => '新建';

  @override
  String get mcpNewTokenTitle => '新建 MCP 访问令牌';

  @override
  String get mcpNoAudit => '暂无调用记录';

  @override
  String get mcpNoChanges => '暂无改动记录';

  @override
  String get mcpNoDevices => '暂未识别到设备';

  @override
  String get mcpNoIndepRules => '暂无 AI 独立规则';

  @override
  String get mcpNoTokensHint => '暂无访问令牌。开启局域网 MCP 时建议至少创建一条。';

  @override
  String get mcpNoTools => '（没有可用工具）';

  @override
  String get mcpPortHintDefault => '默认 19002（与本地管理端口隔离）';

  @override
  String get mcpPortLabel => '监听端口 (1–65535)';

  @override
  String mcpPortSavedLater(int port) {
    return '端口已保存为 $port，开启局域网 MCP 后生效';
  }

  @override
  String mcpPortSwitched(int port) {
    return '已切换局域网 MCP 端口为 $port';
  }

  @override
  String get mcpReadTokenFail => '读取令牌失败';

  @override
  String get mcpReady => 'MCP 就绪';

  @override
  String get mcpRestoreBtn => '还原';

  @override
  String mcpRestoreFail(String err) {
    return '还原失败：$err';
  }

  @override
  String get mcpSegLan => '局域网';

  @override
  String get mcpSegLocal => '本机';

  @override
  String get mcpServiceReadyIdle => 'MCP 服务就绪（暂无活跃实例）';

  @override
  String get mcpSetPortTitle => '设置局域网 MCP 端口';

  @override
  String get mcpTitle => 'MCP 服务器';

  @override
  String get mcpToggleLanFail => '切换局域网 MCP 失败';

  @override
  String get mcpTokenCopyNowHint => '请立即复制保存（已使用 Android Keystore 加密存储）：';

  @override
  String get mcpTokenCreatedTitle => '令牌已创建';

  @override
  String mcpTokenMeta(String masked, int count, String unused) {
    return '$masked · 调用 $count 次$unused';
  }

  @override
  String get mcpTokenNameHint => '例如：Cursor / Claude Code / 办公室电脑';

  @override
  String get mcpTokenNameLabel => '令牌名称';

  @override
  String get mcpTokenNoUse => ' · 无访问记录';

  @override
  String get mcpTokenOff => '未开启令牌';

  @override
  String get mcpTokenOn => '已开启令牌';

  @override
  String get mcpTokensSecTitle => '访问令牌（Keystore 加密存储）';

  @override
  String mcpToolsSec(int count) {
    return '可用工具（$count）';
  }

  @override
  String get mcpUnavailable => 'MCP 不可用';

  @override
  String get nativeAndroidDevice => 'Android 设备';

  @override
  String get nativeBuildDebug => '调试构建';

  @override
  String get nativeSigDebug => '调试签名';

  @override
  String get nativeSigRelease => '正式签名';

  @override
  String get nativeUnknownCert => '未知证书';

  @override
  String get navCapture => '抓包';

  @override
  String get navCert => '证书';

  @override
  String get navCollab => '协同';

  @override
  String get navSettings => '设置';

  @override
  String get navTools => '工具';

  @override
  String get networkSettingsBlockQuic => '屏蔽 QUIC (UDP 443)';

  @override
  String get networkSettingsBlockQuicSub => '促使 App 回落至 TCP HTTPS/H2，大幅提升抓包完整率';

  @override
  String get networkSettingsCustomDnsHint => '例如 223.5.5.5（留空跟随系统）';

  @override
  String get networkSettingsCustomDnsLabel => '自定义 DNS 地址';

  @override
  String get networkSettingsDnsAli => '阿里 223.5.5.5';

  @override
  String get networkSettingsDnsTencent => '腾讯 119.29.29.29';

  @override
  String get networkSettingsErrInvalidDns => '请输入合法的 IPv4 / IPv6 地址';

  @override
  String get networkSettingsErrInvalidDnsSnack =>
      'DNS 地址格式无效，请输入合法的 IPv4/IPv6 地址';

  @override
  String get networkSettingsHintFooter =>
      '提示：留空保存将恢复跟随当前网络默认 DNS；修改将在下次启动 VPN 抓包时生效。';

  @override
  String get networkSettingsQuickSelectDns => '快速选择常用 DNS';

  @override
  String networkSettingsSavedCustomDns(String dns) {
    return '已保存 DNS 配置：$dns';
  }

  @override
  String get networkSettingsSavedSystemDns => '已切换为跟随系统 DNS';

  @override
  String get networkSettingsSecQuic => 'QUIC 与传输控制';

  @override
  String get networkSettingsSecUpstreamDns => '上游 DNS 服务器';

  @override
  String get networkSettingsTitle => '网络与 DNS';

  @override
  String get permissionsBatterySubManual => '已手动确认系统省电放行（部分定制 ROM 不回写标准白名单）';

  @override
  String get permissionsBatterySubMissing =>
      '未在系统 Doze 白名单中；若已在系统耗电管理设为无限制可点「已开启」';

  @override
  String get permissionsBatterySubRestricted => '系统已限制后台运行，请解除后台限制并加入免优化白名单';

  @override
  String get permissionsBatterySubWhitelist => '已加入系统免优化白名单 · 息屏与切应用不易断连';

  @override
  String get permissionsBatteryTitle => '后台防断连（忽略电池优化）';

  @override
  String get permissionsConfirmed => '已确认';

  @override
  String get permissionsGoSettings => '去设置';

  @override
  String get permissionsNotifEnableBtn => '去开启通知';

  @override
  String get permissionsNotifSubOff => '未授权通知，后台断点放行与协同断流提醒将被系统静默拦截';

  @override
  String get permissionsNotifSubOn => '抓包常驻提醒、断点快捷放行与断流告警正常';

  @override
  String get permissionsNotifTitle => '前台状态与断点通知权限';

  @override
  String get permissionsOverlayNeedGrant => '请先在系统设置开启悬浮窗权限';

  @override
  String get permissionsOverlaySubGranted => '已授权 · 按需开启';

  @override
  String get permissionsOverlaySubNeed => '按需申请「显示在其他应用上层」权限';

  @override
  String get permissionsOverlaySubRunning => '运行中 · 支持实时计数、展开预览与断点红点闪烁';

  @override
  String get permissionsOverlayTitle => '可拖拽抓包悬浮窗';

  @override
  String get permissionsRestoreReminder => '恢复提醒';

  @override
  String get permissionsSecBg => '后台保活与通知权限';

  @override
  String get permissionsSecShortcuts => '快捷控制入口';

  @override
  String get permissionsTileAddBtn => '添加「Qing 抓包」到状态栏磁贴';

  @override
  String get permissionsTileDesc =>
      '下拉手机通知栏即可一键开关抓包，副标题实时显示单体或协同状态，长按磁贴可快速进入 App。';

  @override
  String get permissionsTileManualFallback => '请下拉状态栏编辑并拖入「Qing 抓包」磁贴';

  @override
  String get permissionsTileReqSent => '已弹出系统添加确认（若未弹出可下拉状态栏手动编辑添加「Qing 抓包」）';

  @override
  String get permissionsTileTitle => '状态栏快捷磁贴';

  @override
  String get permissionsTitle => '快捷方式与系统权限';

  @override
  String get qrHint => '请对准电脑端 qing「手机证书 / 二维码」弹窗，将自动解析 IP 与端口';

  @override
  String get qrTitle => '扫描桌面端 qing 二维码';

  @override
  String get rewriteActSetOverwrite => '设置（覆盖/新增）';

  @override
  String get rewriteAddFormField => '添加表单字段';

  @override
  String get rewriteAddJsonField => '添加 JSON 字段';

  @override
  String get rewriteAddRuleBtn => '添加规则';

  @override
  String rewriteAddScopeItem(String scope) {
    return '添加$scope项';
  }

  @override
  String rewriteAddSideHeader(String side) {
    return '添加$side头';
  }

  @override
  String get rewriteAddTextReplace => '添加文本/正则替换';

  @override
  String get rewriteAllStatusCodes => '全部状态码';

  @override
  String get rewriteAlreadyBottom => '已在同分组最底部';

  @override
  String get rewriteAlreadyTop => '已在同分组最顶部';

  @override
  String get rewriteBatchDeleteMenu => '批量删除';

  @override
  String get rewriteBatchDisable => '批量停用';

  @override
  String get rewriteBatchEnable => '批量启用';

  @override
  String get rewriteBatchExportMenu => '导出选中 (.config)';

  @override
  String get rewriteBatchMoveMenu => '移动到文件夹…';

  @override
  String get rewriteBodyModeDyn => '动态模板';

  @override
  String get rewriteBodyModeEmpty => '空正文';

  @override
  String get rewriteBodyModeFile => '本地文件';

  @override
  String get rewriteBodyModeText => '文本';

  @override
  String get rewriteClipNoHeaders => '剪贴板中未识别到有效 Header（支持 Name: Value 或 JSON）';

  @override
  String get rewriteCollabUploadTip => '协同模式下会自动将手机选中的文件上传至桌面端配置目录并关联绝对路径。';

  @override
  String rewriteCopiedHeaders(int count) {
    return '已复制 $count 条头部';
  }

  @override
  String get rewriteCreateMissingShort => '字段不存在时自动新增';

  @override
  String rewriteDefaultNamePrefix(String target) {
    return '重写 $target';
  }

  @override
  String rewriteDeleteFolderEmpty(String name) {
    return '确定删除空文件夹「$name」吗？';
  }

  @override
  String rewriteDeleteFolderNonEmpty(String name, int count) {
    return '确定删除文件夹「$name」及其下的 $count 条规则吗？删除后无法恢复。';
  }

  @override
  String get rewriteDeleteFolderTitle => '删除文件夹';

  @override
  String rewriteDeleteManyMsg(int count) {
    return '确定永久删除选中的 $count 条重写规则吗？此操作无法撤销。';
  }

  @override
  String rewriteDeleteOneMsg(String name) {
    return '确定永久删除重写规则「$name」吗？此操作无法撤销。';
  }

  @override
  String get rewriteDeleteOpTip => '删除此操作';

  @override
  String get rewriteDeleteTitle => '删除重写规则';

  @override
  String rewriteDeletedCount(int count) {
    return '已删除 $count 条规则';
  }

  @override
  String get rewriteDupRowTip => '复制一行';

  @override
  String get rewriteDynReqTplLabel => '动态请求 JSON 模板';

  @override
  String get rewriteDynRespTplLabel => '动态响应 JSON 模板';

  @override
  String get rewriteDynSideReq => '动态请求';

  @override
  String get rewriteDynSideResp => '动态响应';

  @override
  String get rewriteDynTplHint => '合法 JSON 模板；支持 | list 输出数组';

  @override
  String get rewriteDynVarsSupported =>
      '支持变量：req.data.*、req.json.*、req.form.*、req.query.*、req.headers.*、req.method、req.path、req.url、req.body';

  @override
  String get rewriteEditorEditTitle => '编辑重写规则';

  @override
  String get rewriteEditorNameHint => '例：Mock 用户信息接口';

  @override
  String get rewriteEditorNewTitle => '新建重写规则';

  @override
  String get rewriteEditorTypeLabel => '重写类型';

  @override
  String rewriteEmptyBodyWarn(String side) {
    return '命中后将把$side体替换为空内容（0 字节）。';
  }

  @override
  String rewriteEmptyHeadersWarn(String side) {
    return '当前列表为空，保存后将清空全部$side头（Content-Length 自动重算）。';
  }

  @override
  String get rewriteEmptySub =>
      '暂无重写规则。\n支持「替换请求 / 替换响应 / 重定向 / 修改请求 / 修改响应」全部 5 种桌面端重写类型、变量助手、修改助手与 .config 导入导出。';

  @override
  String rewriteEnableModScope(String scope) {
    return '启用修改$scope';
  }

  @override
  String rewriteEnableReplaceBody(String side) {
    return '启用替换$side体';
  }

  @override
  String rewriteEnableReplaceHeaders(String side) {
    return '启用替换$side头（整体替换，留空即清空全部头）';
  }

  @override
  String rewriteEnableReplaceLine(String side) {
    return '启用替换$side行';
  }

  @override
  String get rewriteErrAddOneMod => '请至少在已启用的页签中添加一条有效的修改规则';

  @override
  String get rewriteErrCheckMods => '请检查修改操作项';

  @override
  String rewriteErrDynTplEmpty(String side) {
    return '$side模板不能为空';
  }

  @override
  String rewriteErrDynTplJson(String side) {
    return '$side模板不是合法 JSON（占位符 req.xxx 除外）';
  }

  @override
  String rewriteErrEnableOnePart(String side) {
    return '请至少启用一项：$side行 / $side头 / $side体';
  }

  @override
  String get rewriteErrEnableOneReq => '请至少启用一项：参数 / 请求头 / 请求体';

  @override
  String get rewriteErrEnableOneResp => '请至少启用一项：响应头 / 响应体';

  @override
  String get rewriteErrEnterBodyFind => '请填写正文替换的「查找」内容';

  @override
  String get rewriteErrEnterFormField => '请填写表单字段名';

  @override
  String rewriteErrEnterFormMatch(String key) {
    return '请填写表单字段「$key」要替换的匹配文本';
  }

  @override
  String rewriteErrEnterInnerJsonPath(String field) {
    return '请填写表单字段「$field」内的 JSON 路径';
  }

  @override
  String get rewriteErrEnterJsonPath => '请填写 JSON 字段路径（如 data.user.isVip）';

  @override
  String rewriteErrEnterMatch(String side) {
    return '请填写$side「匹配」内容';
  }

  @override
  String get rewriteErrEnterOuterFormField => '请填写外层表单字段名（如 data / payload）';

  @override
  String get rewriteErrEnterReplaceHeader => '请填写要局部替换的头部名称';

  @override
  String rewriteErrEnterScopeName(String side) {
    return '请填写$side名称';
  }

  @override
  String rewriteErrFormJsonNum(String field, String key) {
    return '表单[$field] JSON 路径「$key」的数字值不合法';
  }

  @override
  String rewriteErrFormJsonSyntax(String field, String key) {
    return '表单[$field] JSON 路径「$key」的 JSON 值语法有误';
  }

  @override
  String get rewriteErrInvalidJsonFile => '文件不是合法 JSON';

  @override
  String rewriteErrJsonPathNum(String key) {
    return 'JSON 路径「$key」的数字值不合法';
  }

  @override
  String rewriteErrJsonPathSyntax(String key) {
    return 'JSON 路径「$key」的 JSON 值语法有误';
  }

  @override
  String get rewriteErrNeedFilePath => '请选择或填写本地文件路径';

  @override
  String get rewriteErrNeedFilterOrStd => '请填写过滤表达式，或切回标准 URL 匹配';

  @override
  String get rewriteErrNeedRedirectTo =>
      '请填写重定向目标 URL（例如 https://new.example.com/*）';

  @override
  String get rewriteErrNeedUrlRule => '请填写 URL 匹配规则';

  @override
  String get rewriteErrNoRulesInFile => '文件里没有重写规则';

  @override
  String get rewriteErrStatusRange => '响应状态码需为 100~599 之间的整数';

  @override
  String rewriteExportedCountName(int count, String name) {
    return '已导出 $count 条重写规则（$name）';
  }

  @override
  String get rewriteFallbackRuleName => '规则';

  @override
  String get rewriteFileUploadFail => '上传文件失败';

  @override
  String rewriteFileUploaded(String name, String size) {
    return '文件已上传至内核并关联路径（$name · $size B）';
  }

  @override
  String get rewriteFilterHint =>
      '例：host == \"api.example.com\" && method == \"POST\"';

  @override
  String rewriteFilterSummary(String filter) {
    return '过滤: $filter';
  }

  @override
  String get rewriteFindRegexMultiline => '查找内容 / 正则表达式（支持多行）';

  @override
  String get rewriteFolderEmpty => '该文件夹里暂无规则';

  @override
  String get rewriteFolderExists => '同名文件夹已存在';

  @override
  String rewriteFolderToggled(String state, String folder, int count) {
    return '已$state「$folder」下的 $count 条规则';
  }

  @override
  String get rewriteFoldersTitle => '重写规则文件夹';

  @override
  String get rewriteFormDelCond => '条件值（留空 = 无条件删除该表单字段）';

  @override
  String get rewriteFormFieldUrlEnc => '表单字段名（x-www-form-urlencoded）';

  @override
  String get rewriteFormSetHint => '目标表单值（自动保留其余字段原字节）';

  @override
  String get rewriteHeaderEx => '头部名（如 Authorization）';

  @override
  String get rewriteHeaderName => 'Header 名称';

  @override
  String get rewriteHeaderValue => 'Header 值';

  @override
  String rewriteImportedCount(int count) {
    return '已导入 $count 条重写规则';
  }

  @override
  String get rewriteJsonPathDelHint =>
      '要删除的 JSON 路径（如 data.debug 或 data.list[*].secret）';

  @override
  String get rewriteJsonPathHintFull =>
      'JSON 路径（如 data.user.isVip 或 data.list[*].status）';

  @override
  String get rewriteKeep => '保持';

  @override
  String get rewriteLegacyBody => '正文 Body';

  @override
  String get rewriteLegacyFindOverwrite => '查找文本（留空则整段覆盖正文）';

  @override
  String get rewriteLegacyHeader => '头部 Header';

  @override
  String get rewriteLegacyRedirect => '重定向 URL';

  @override
  String get rewriteLegacyRemoveHeader => '删除头';

  @override
  String get rewriteLegacyReplaceWith => '替换为';

  @override
  String get rewriteLegacySetOverwrite => '设置/覆盖';

  @override
  String get rewriteLegacySingleTarget => '旧单目标';

  @override
  String get rewriteLegacyStatus => '状态码 Status';

  @override
  String get rewriteLegacyTargetStatus => '目标状态码';

  @override
  String get rewriteLegacyTargetUrl => '目标 URL';

  @override
  String rewriteLoadErrEx(String err) {
    return '读取重写规则异常：$err';
  }

  @override
  String get rewriteLoadErrLock => '无法从本地内核读取重写规则，已锁定写入以防覆盖已有规则。';

  @override
  String get rewriteLoadFailTitle => '加载重写规则失败';

  @override
  String get rewriteLocalFileLabel => '本地文件路径（上传后自动填入）';

  @override
  String get rewriteMasterOff => '重写已禁用';

  @override
  String get rewriteMasterOffBanner => '重写总开关已禁用，下方规则暂不生效（仍可编辑与启停）。';

  @override
  String get rewriteMasterOn => '重写已启用';

  @override
  String get rewriteMatchAdvBtn => '高级表达式';

  @override
  String get rewriteMatchCondLabel => '匹配条件';

  @override
  String get rewriteMatchStdBtn => '标准匹配';

  @override
  String get rewriteMatchTextRegex => '匹配文本 / 正则';

  @override
  String get rewriteMenuBatchSelect => '批量选择管理';

  @override
  String get rewriteMenuExportAll => '导出全部 (.config)';

  @override
  String get rewriteMenuExportOne => '导出此规则 (.config)';

  @override
  String get rewriteMenuImport => '导入规则 (.config)';

  @override
  String get rewriteMenuReload => '重新载入';

  @override
  String rewriteModBodyReplace(String pat, String rep, String flags) {
    return '替换正文 $pat -> $rep$flags';
  }

  @override
  String rewriteModFormJsonRemove(String field, String key) {
    return '删除表单[$field] JSON $key';
  }

  @override
  String rewriteModFormJsonSet(String field, String key, String val) {
    return '表单[$field] JSON $key = $val';
  }

  @override
  String rewriteModFormRemove(String key, String suffix) {
    return '删除表单 $key$suffix';
  }

  @override
  String rewriteModFormReplace(
    String key,
    String pat,
    String rep,
    String flags,
  ) {
    return '替换表单 $key: $pat -> $rep$flags';
  }

  @override
  String rewriteModFormSet(String key, String val) {
    return '表单 $key = $val';
  }

  @override
  String get rewriteModHelperBtn => '修改助手';

  @override
  String rewriteModJsonRemove(String key) {
    return '删除 JSON $key';
  }

  @override
  String rewriteModRemoveHeader(String key, String suffix) {
    return '删除头部 $key$suffix';
  }

  @override
  String rewriteModRemoveParam(String key, String suffix) {
    return '删除参数 $key$suffix';
  }

  @override
  String rewriteModReplaceHeader(
    String key,
    String pat,
    String rep,
    String flags,
  ) {
    return '替换头部 $key: $pat -> $rep$flags';
  }

  @override
  String rewriteModReplaceParam(
    String prefix,
    String pat,
    String rep,
    String flags,
  ) {
    return '替换参数 $prefix$pat -> $rep$flags';
  }

  @override
  String get rewriteModScopeDisabledHint => '此部位修改未启用，开启上方开关或点「修改助手」从抓包点选字段。';

  @override
  String rewriteModSetHeader(String key, String val) {
    return '设置头部 $key: $val';
  }

  @override
  String rewriteModSetParam(String key, String val) {
    return '设置参数 $key=$val';
  }

  @override
  String get rewriteMoveDownTip => '下移';

  @override
  String get rewriteMovedBackRoot => '已移回根目录';

  @override
  String get rewriteNewMethod => '新方法';

  @override
  String get rewriteNewPath => '新路径（可含查询串，留空保持）';

  @override
  String get rewriteNewRuleBtn => '新建规则';

  @override
  String get rewriteNoFoldersHint => '暂无文件夹，可在上方新建用于分组管理重写规则。';

  @override
  String get rewriteNoHeadersToCopy => '当前没有可复制的头部';

  @override
  String rewriteNoMatchQuery(String query) {
    return '没有匹配「$query」的重写规则。';
  }

  @override
  String rewriteNoModItemsHint(String scope) {
    return '暂无$scope修改项，点击上方按钮添加。';
  }

  @override
  String get rewriteNotLoadedCancelled => '重写配置尚未成功载入，已取消写回';

  @override
  String get rewriteNotLoadedRefresh => '重写配置尚未成功载入，请先刷新后重试';

  @override
  String get rewriteNumHint => '数字（如 100 或 9.9）';

  @override
  String get rewriteOuterFormHintFull =>
      '外层表单字段名（如 data / payload / devDetail）';

  @override
  String get rewriteParamAllOpt => '参数名（留空 = 替换整条查询串）';

  @override
  String get rewriteParamEx => '参数名（如 env）';

  @override
  String rewritePartBody(String side) {
    return '$side体';
  }

  @override
  String rewritePartHeaders(String side) {
    return '$side头';
  }

  @override
  String rewritePartLine(String side) {
    return '$side行';
  }

  @override
  String get rewritePaste => '粘贴';

  @override
  String rewritePastedHeaders(int count) {
    return '已粘贴 $count 条头部';
  }

  @override
  String get rewritePickFileBtn => '选文件';

  @override
  String get rewritePickHttpStatus => '选择 HTTP 状态码';

  @override
  String get rewritePreserveHost => '保留原始 Host 请求头 (preserveHost)';

  @override
  String get rewriteRedirectExLabel => '排除 URL（可选，支持 * 通配）';

  @override
  String get rewriteRedirectToLabel => '重定向目标 URL（以 /* 结尾自动拼接子路径与参数）';

  @override
  String get rewriteRenameTitle => '重命名规则';

  @override
  String get rewriteReplaceEmptyDel => '替换为（留空=删除，正则支持 \$1 / \$0）';

  @override
  String get rewriteRespStatusRange => '响应状态码 (100~599)';

  @override
  String get rewriteRuleAdded => '规则已添加';

  @override
  String get rewriteRuleSaved => '规则已保存';

  @override
  String get rewriteSaveCfgFail => '保存重写配置失败';

  @override
  String get rewriteSaveMasterFail => '保存重写总开关失败';

  @override
  String get rewriteSaveRuleBtn => '保存规则';

  @override
  String rewriteSaveRuleErr(String err) {
    return '保存重写规则失败：$err';
  }

  @override
  String get rewriteScopeHeader => '头部';

  @override
  String get rewriteScopeQuery => '参数';

  @override
  String get rewriteSearchHint => '搜索规则名称 / URL / 过滤表达式 / 文件夹…';

  @override
  String get rewriteSelectAllCurrent => '全选当前列表';

  @override
  String rewriteSideBodyContentLabel(String side) {
    return '$side体内容（留空 = 置空$side体）';
  }

  @override
  String get rewriteSideReq => '请求';

  @override
  String get rewriteSideResp => '响应';

  @override
  String get rewriteSumClearReqBody => '置空请求体';

  @override
  String get rewriteSumClearRespBody => '置空响应体';

  @override
  String get rewriteSumDynReqTpl => '动态请求模板';

  @override
  String get rewriteSumDynRespTpl => '动态响应模板';

  @override
  String get rewriteSumEmptyBody => '空正文';

  @override
  String get rewriteSumEmptyRespBody => '空响应体';

  @override
  String rewriteSumExclude(String val) {
    return ' (排除 $val)';
  }

  @override
  String get rewriteSumFileBody => '文件正文';

  @override
  String rewriteSumLegacyHeader(
    String side,
    String op,
    String name,
    String rest,
  ) {
    return '$side头 $op $name$rest';
  }

  @override
  String rewriteSumLegacyOverwriteBody(String side) {
    return '覆盖$side体';
  }

  @override
  String rewriteSumLegacyReplaceBody(String side, String match, String rep) {
    return '替换$side体 \"$match\" → \"$rep\"';
  }

  @override
  String rewriteSumLegacyStatus(String val) {
    return '响应状态码 → $val';
  }

  @override
  String rewriteSumLegacyUrl(String val) {
    return '请求 URL → $val';
  }

  @override
  String get rewriteSumLocalFile => '本地文件';

  @override
  String rewriteSumModCount(String label, int count, String preview) {
    return '$label · $count 项 · $preview';
  }

  @override
  String rewriteSumModEmpty(String label) {
    return '$label · 未启用有效操作';
  }

  @override
  String get rewriteSumNoEnabledParts => '未启用项';

  @override
  String get rewriteSumPreserveHost => ' · 保留Host';

  @override
  String rewriteSumRedirect(String to, String ph, String ex) {
    return '重定向 → $to$ph$ex';
  }

  @override
  String rewriteSumReplaceReqWrap(String parts) {
    return '替换请求($parts)';
  }

  @override
  String rewriteSumReplaceRespWrap(String parts) {
    return '替换响应($parts)';
  }

  @override
  String rewriteSumReqBodyChars(int count) {
    return '请求体 $count 字符';
  }

  @override
  String get rewriteSumReqHeadersClear => '请求头 清空';

  @override
  String rewriteSumReqHeadersCnt(int count) {
    return '请求头 $count 条';
  }

  @override
  String rewriteSumReqLine(String val) {
    return '请求行 $val';
  }

  @override
  String rewriteSumRespBodyChars(int count) {
    return '响应体 $count 字符';
  }

  @override
  String get rewriteSumRespHeadersClear => '响应头 清空';

  @override
  String rewriteSumRespHeadersCnt(int count) {
    return '响应头 $count 条';
  }

  @override
  String rewriteSumStatus(String val) {
    return '状态 $val';
  }

  @override
  String get rewriteTargetFormReq => '目标表单字段名（必填）';

  @override
  String get rewriteTargetStrHint => '目标字符串值';

  @override
  String get rewriteTitle => '重写规则';

  @override
  String rewriteToggledCount(String state, int count) {
    return '已$state $count 条规则';
  }

  @override
  String get rewriteTypeLegacyReq => '请求(旧)';

  @override
  String get rewriteTypeLegacyResp => '响应(旧)';

  @override
  String get rewriteTypeModifyReq => '修改请求';

  @override
  String get rewriteTypeModifyResp => '修改响应';

  @override
  String get rewriteTypeRedirect => '重定向';

  @override
  String get rewriteTypeReplaceReq => '替换请求';

  @override
  String get rewriteTypeReplaceResp => '替换响应';

  @override
  String get rewriteUrlMatchExpr => 'URL / 域名匹配表达式';

  @override
  String get rewriteUrlQueryParams => 'URL 查询参数';

  @override
  String get rewriteValidJsonHint => '合法 JSON（如 a: 1）';

  @override
  String get rewriteVarHelperBtn => '变量助手';

  @override
  String get rewriteWildcardHelp => '启用通配符（* 任意字符，? 单字符）';

  @override
  String get rewriteDynamicAssistAppendBodyBtn => '追加到正文';

  @override
  String rewriteDynamicAssistAppendedBody(String expr) {
    return '已追加变量 $expr 到正文';
  }

  @override
  String get rewriteDynamicAssistAuto => '自动';

  @override
  String get rewriteDynamicAssistFilterRecentHint => '筛选最近抓包 URL / 方法…';

  @override
  String rewriteDynamicAssistLiveVal(String val) {
    return '实时取值：$val';
  }

  @override
  String get rewriteDynamicAssistLookupHint => '输入请求中的单号、ID 或字段名…';

  @override
  String get rewriteDynamicAssistLookupLabel => '按目标值 / 字段名反查变量';

  @override
  String get rewriteDynamicAssistMatchContainsKey => '字段包含';

  @override
  String get rewriteDynamicAssistMatchContainsValue => '值包含';

  @override
  String get rewriteDynamicAssistMatchExactKey => '字段名命中';

  @override
  String get rewriteDynamicAssistMatchExactValue => '值精确命中';

  @override
  String get rewriteDynamicAssistMatchListItem => '列表项命中';

  @override
  String get rewriteDynamicAssistMatchRule => '命中规则';

  @override
  String rewriteDynamicAssistMatchesSec(int count) {
    return '反查命中（$count 项，点击选中）';
  }

  @override
  String get rewriteDynamicAssistNeedTargetVal => '请先在上方填写要替换的目标值，或选择带值的字段';

  @override
  String get rewriteDynamicAssistNoRecentFlows =>
      '暂无最近抓包记录，可先发起一次请求或切换到「粘贴请求样本」。';

  @override
  String get rewriteDynamicAssistOutputList => '输出数组 | list';

  @override
  String get rewriteDynamicAssistPasteLabel =>
      '粘贴原始请求（HTTP 报文 / JSON / Form / Query / Header）';

  @override
  String get rewriteDynamicAssistPasteSample => '粘贴请求样本';

  @override
  String get rewriteDynamicAssistPreviewFail => '模板试算失败';

  @override
  String get rewriteDynamicAssistPreviewOk => '模板试算通过（同源内核渲染）';

  @override
  String get rewriteDynamicAssistRecentCaptures => '最近抓包';

  @override
  String get rewriteDynamicAssistRefreshFlowsTip => '刷新抓包列表';

  @override
  String get rewriteDynamicAssistRetryPreview => '重新试算';

  @override
  String get rewriteDynamicAssistSmartReplaceBtn => '智能替换正文值';

  @override
  String rewriteDynamicAssistSmartReplaced(int count) {
    return '已智能替换正文中的 $count 处内容';
  }

  @override
  String get rewriteDynamicAssistSub => '同源解析请求样本、反查变量路径并实时试算模板';

  @override
  String rewriteDynamicAssistTargetNotFound(String target) {
    return '正文中未找到匹配值「$target」，可使用「追加到正文」或复制后手动粘贴';
  }

  @override
  String get rewriteDynamicAssistTitleReq => '动态请求 · 变量助手';

  @override
  String get rewriteDynamicAssistTitleResp => '动态响应 · 变量助手';

  @override
  String rewriteDynamicAssistVarsTreeSec(int count) {
    return '可用变量树（共 $count 项，点击选用）';
  }

  @override
  String get rewriteModifyAssistActFormJsonRemove => '表单内嵌 JSON 删除';

  @override
  String get rewriteModifyAssistActFormJsonSet => '表单内嵌 JSON 设置';

  @override
  String get rewriteModifyAssistActFormRemove => '表单删除字段';

  @override
  String get rewriteModifyAssistActFormReplace => '表单替换字段值';

  @override
  String get rewriteModifyAssistActFormSet => '表单设置字段';

  @override
  String get rewriteModifyAssistActJsonRemove => 'JSON 删除';

  @override
  String get rewriteModifyAssistActJsonSet => 'JSON 设置值';

  @override
  String get rewriteModifyAssistActRemove => '删除';

  @override
  String get rewriteModifyAssistActReplace => '局部替换';

  @override
  String get rewriteModifyAssistActSet => '设置';

  @override
  String get rewriteModifyAssistActTextReplace => '文本/正则替换';

  @override
  String get rewriteModifyAssistAddAndPreview => '加入规则并试算';

  @override
  String rewriteModifyAssistAddedToRule(String summary) {
    return '已添加到规则：$summary';
  }

  @override
  String get rewriteModifyAssistAfterBody => '修改后正文';

  @override
  String rewriteModifyAssistAfterFormFields(int count) {
    return '修改后表单字段 ($count)';
  }

  @override
  String get rewriteModifyAssistAfterHeaders => '修改后头部';

  @override
  String rewriteModifyAssistApplyAllArray(String path) {
    return '应用到数组全部项 ($path)';
  }

  @override
  String get rewriteModifyAssistCreateMissing => '字段不存在时自动新增 (createMissing)';

  @override
  String get rewriteModifyAssistEmptyBody => '（正文为空）';

  @override
  String get rewriteModifyAssistEmptyFormFields => '暂无匹配的表单字段';

  @override
  String rewriteModifyAssistEmptyScopeItems(String scope) {
    return '暂无可点选的$scope项';
  }

  @override
  String rewriteModifyAssistExistingCount(int count) {
    return '当前规则已有 $count 项';
  }

  @override
  String get rewriteModifyAssistFilterFieldHint => '过滤字段名 / 路径 / 值…';

  @override
  String get rewriteModifyAssistLblAction => '动作';

  @override
  String get rewriteModifyAssistLblFindRegex => '查找内容 / 正则表达式';

  @override
  String get rewriteModifyAssistLblFormField => '表单字段名';

  @override
  String get rewriteModifyAssistLblFormFieldReq => '表单字段名（必填）';

  @override
  String get rewriteModifyAssistLblFormJsonPath =>
      '表单内嵌 JSON 路径（如 user.isVip 或 list[*].flag）';

  @override
  String get rewriteModifyAssistLblHeaderName => '头部名';

  @override
  String get rewriteModifyAssistLblHeaderReq => '头部名（必填）';

  @override
  String get rewriteModifyAssistLblJsonPath =>
      'JSON 路径（如 data.user.isVip 或 data.list[*].status）';

  @override
  String get rewriteModifyAssistLblNullFixed => '固定为 null';

  @override
  String get rewriteModifyAssistLblOuterForm => '外层表单字段名（如 data / payload）';

  @override
  String get rewriteModifyAssistLblParamName => '参数名';

  @override
  String get rewriteModifyAssistLblParamOpt => '参数名（留空=整串）';

  @override
  String get rewriteModifyAssistLblRemoveCond => '条件值（留空 = 无条件删除）';

  @override
  String get rewriteModifyAssistLblReplaceWith => '替换为（正则支持 \$1 / \$0）';

  @override
  String get rewriteModifyAssistLblScope => '部位';

  @override
  String get rewriteModifyAssistLblSetValHint => '目标值（存在即覆盖，不存在即新增）';

  @override
  String get rewriteModifyAssistLblTargetVal => '目标值';

  @override
  String get rewriteModifyAssistLblValueType => '值类型';

  @override
  String get rewriteModifyAssistNeedFieldOrPath => '请先选择或填写字段名 / JSON 路径';

  @override
  String get rewriteModifyAssistNeedOuterForm => '请先填写外层表单字段名';

  @override
  String get rewriteModifyAssistNeedSearchText => '请填写要查找的文本或正则';

  @override
  String get rewriteModifyAssistNoRecentFlows =>
      '暂无最近抓包记录，可切换到「粘贴报文样本」直接粘贴 JSON/HTTP 报文。';

  @override
  String get rewriteModifyAssistPasteReqLabel =>
      '粘贴请求报文（HTTP / JSON / Query / Headers）';

  @override
  String get rewriteModifyAssistPasteRespLabel =>
      '粘贴响应报文（HTTP / JSON / Headers / 文本）';

  @override
  String rewriteModifyAssistPreviewErrItem(String summary, String err) {
    return '$summary — 错误：$err';
  }

  @override
  String rewriteModifyAssistPreviewHit(int count) {
    return '同源试算命中（$count 项生效）';
  }

  @override
  String get rewriteModifyAssistPreviewNoChange => '试算完成（当前样本无变化）';

  @override
  String get rewriteModifyAssistQueryChanges => 'Query 变更';

  @override
  String get rewriteModifyAssistQuickGenHeader => '快捷生成修改项';

  @override
  String get rewriteModifyAssistRefreshPreview => '刷新试算';

  @override
  String get rewriteModifyAssistScopeParam => '参数';

  @override
  String get rewriteModifyAssistScopeReqBody => '请求体';

  @override
  String get rewriteModifyAssistScopeReqHeader => '请求头';

  @override
  String get rewriteModifyAssistScopeRespBody => '响应体';

  @override
  String get rewriteModifyAssistScopeRespHeader => '响应头';

  @override
  String get rewriteModifyAssistSub => '点选抓包字段一键生成修改项，并用同源内核实时试算前后 Diff';

  @override
  String get rewriteModifyAssistTapToFill => '点选字段填充上方';

  @override
  String get rewriteModifyAssistTitleReq => '修改请求 · 修改助手';

  @override
  String get rewriteModifyAssistTitleResp => '修改响应 · 修改助手';

  @override
  String get rewriteModifyAssistTypeBool => '布尔';

  @override
  String get rewriteModifyAssistTypeNumber => '数字';

  @override
  String get rewriteModifyAssistTypeString => '字符串';

  @override
  String get settingsBannerAction => '去配置';

  @override
  String get settingsBannerSub => '建议开启以防息屏断连或漏收后台断点通知，点击立即前往配置';

  @override
  String get settingsItemAbout => '关于 Qing 抓包工具';

  @override
  String get settingsItemAppFilter => '分应用抓包过滤';

  @override
  String get settingsItemAppearance => '外观与主题';

  @override
  String get settingsItemCaptureProto => '抓包与协议';

  @override
  String get settingsItemDiag => '内核状态与诊断';

  @override
  String get settingsItemHistoryStorage => '历史记录与存储';

  @override
  String get settingsItemNetDns => '网络与 DNS';

  @override
  String get settingsItemShortcutsPerm => '快捷方式与系统权限';

  @override
  String get settingsItemUpstream => '上游代理与预设';

  @override
  String settingsNewVersionBadge(String ver) {
    return '新版本 $ver';
  }

  @override
  String get settingsPendingConfig => '待配置';

  @override
  String get settingsSecCaptureNet => '抓包与网络';

  @override
  String get settingsSecExpSys => '体验与系统';

  @override
  String get settingsSecStatusAbout => '状态与关于';

  @override
  String get settingsSubBlacklist => '黑名单';

  @override
  String get settingsSubCoreNotStartedLocal => '内核未启动 · 仅本地偏好可调';

  @override
  String get settingsSubCoreReadyProto => '内核已就绪 · 点击配置 HTTPS 与协议选项';

  @override
  String settingsSubDiagDisk(String size) {
    return '已就绪 · 磁盘占用 $size';
  }

  @override
  String get settingsSubDiagReady => '已就绪 · 点击查看指标与复制诊断';

  @override
  String get settingsSubDiagStopped => '未启动 · 查看运行状态与诊断信息';

  @override
  String settingsSubDiagTunActive(int count) {
    return '已就绪 · TUN 运行中（$count 活跃）';
  }

  @override
  String get settingsSubDnsSystem => 'DNS 跟随系统';

  @override
  String get settingsSubFilterAll => '当前：全部应用';

  @override
  String settingsSubFilterCount(String mode, int count) {
    return '$mode（$count 个应用）';
  }

  @override
  String get settingsSubHistoryDefault => '保留策略 · 自定义目录 · 自动保存';

  @override
  String settingsSubHistoryRetention(String label, String sizePart) {
    return '保留$label$sizePart';
  }

  @override
  String settingsSubHistorySize(String size) {
    return ' · 占用 $size';
  }

  @override
  String get settingsSubHttpsOff => 'HTTPS 解密已关';

  @override
  String get settingsSubHttpsOn => 'HTTPS 解密已开';

  @override
  String get settingsSubIncognito => '无痕';

  @override
  String get settingsSubOverlayGranted => '悬浮窗已授权';

  @override
  String get settingsSubOverlayOff => '悬浮窗未开启';

  @override
  String get settingsSubOverlayRunning => '悬浮窗运行中';

  @override
  String get settingsSubPermBattery => '后台防断连权限待配置';

  @override
  String get settingsSubPermBoth => '后台防断连与通知权限待配置';

  @override
  String get settingsSubPermNotif => '前台状态与断点通知未开启';

  @override
  String get settingsSubQuicAllow => 'QUIC 放行';

  @override
  String get settingsSubQuicBlockOn => '屏蔽 QUIC 已开';

  @override
  String settingsSubShortcutTile(String overlay) {
    return '快捷磁贴 · $overlay';
  }

  @override
  String get settingsSubUpstreamDirect => '当前直连 · 点击配置预设与分流';

  @override
  String get settingsSubWhitelist => '白名单';

  @override
  String get settingsTitle => '设置';

  @override
  String settingsVersionLabel(String ver) {
    return '版本 $ver';
  }

  @override
  String settingsVersionUpgradable(String cur, String next) {
    return '当前 $cur · 可升级至 $next';
  }

  @override
  String get sseCopiedAll => '已复制全部 SSE 事件数据';

  @override
  String get sseCopiedEvent => '已复制事件内容';

  @override
  String get sseCopyAllBtn => '复制全部';

  @override
  String get sseCopyEventTip => '复制此事件';

  @override
  String get sseEmptySub => '服务端推送的 text/event-stream 事件将逐条解析展示。';

  @override
  String get sseEmptyTitle => '暂无 SSE 事件';

  @override
  String get sseNoMatchTitle => '没有匹配的 SSE 事件';

  @override
  String get sseSearchHint => '搜索事件类型、ID 或 Data 内容…';

  @override
  String get sseStateClosed => '事件流已结束';

  @override
  String get sseStateOpen => '事件流接收中';

  @override
  String sseStatusSummary(String state, int total) {
    return '$state · 共 $total 条事件';
  }

  @override
  String get sslProxyingAutoReject => 'TLS 拒认自动临时绕行';

  @override
  String get sslProxyingAutoRejectSub => '客户端因证书固定拒认 MITM 证书时自动绕过';

  @override
  String get sslProxyingBadgeExclude => '排除绕行';

  @override
  String get sslProxyingBadgeInclude => '仅包含';

  @override
  String get sslProxyingBypassClearFail => '清空临时绕过表失败';

  @override
  String get sslProxyingBypassCleared => '已清空临时绕过表';

  @override
  String get sslProxyingBypassEmptySub =>
      '开启「TLS 拒认自动临时绕行」后，触发证书固定的域名会实时出现在这里。';

  @override
  String get sslProxyingBypassEmptyTitle => '暂无自动绕过域名';

  @override
  String sslProxyingBypassMeta(String reason, int hits, int bypasses) {
    return '$reason · 命中 $hits 次 · 绕过 $bypasses 次';
  }

  @override
  String get sslProxyingClearAllBypassBtn => '清空全部临时绕过';

  @override
  String sslProxyingClearBypassMsg(int count) {
    return '确定清空全部 $count 条临时绕过域名吗？';
  }

  @override
  String get sslProxyingClearBypassTitle => '清空临时绕过表';

  @override
  String sslProxyingDeleteMsg(String name) {
    return '确定删除策略「$name」吗？';
  }

  @override
  String get sslProxyingDeleteTitle => '删除 SSL 策略';

  @override
  String get sslProxyingDomainRules => '域名规则（每行一条）';

  @override
  String get sslProxyingEditPolicy => '编辑 SSL 代理策略';

  @override
  String get sslProxyingErrNeedName => '请填写策略名称';

  @override
  String get sslProxyingErrNeedRule => '请至少填写一条域名规则';

  @override
  String get sslProxyingInternalReadonly => '内置只读策略';

  @override
  String get sslProxyingLoadErrLock => '无法读取 SSL 代理策略，已锁定写入以防覆盖旧配置。';

  @override
  String get sslProxyingLoadFail => '加载失败';

  @override
  String get sslProxyingMenuPromote => '转为永久排除规则';

  @override
  String get sslProxyingMenuRemoveBypass => '移除（恢复解密）';

  @override
  String get sslProxyingModeExclude => '排除（命中绕行）';

  @override
  String get sslProxyingModeInclude => '包含（仅命中解密）';

  @override
  String get sslProxyingNewPolicy => '新建 SSL 代理策略';

  @override
  String get sslProxyingNewPolicyBtn => '新建策略';

  @override
  String get sslProxyingPolicyName => '策略名称';

  @override
  String get sslProxyingPolicySub => '支持通配符 *.example.com 与 IP';

  @override
  String get sslProxyingPromoteWild => '同父域多子域联动绕行 (*.parent)';

  @override
  String get sslProxyingPromoteWildSub => '多子域同时被拒认时晋升父域通配绕行';

  @override
  String get sslProxyingPromotedOk => '已晋升为永久排除规则';

  @override
  String sslProxyingRulesPreview(int count, String preview) {
    return '$count 条规则：$preview';
  }

  @override
  String sslProxyingSaveErr(String err) {
    return '保存 SSL 策略失败：$err';
  }

  @override
  String get sslProxyingSavePolicyBtn => '保存策略';

  @override
  String sslProxyingSavedPolicyNamed(String name) {
    return '已保存 SSL 策略「$name」';
  }

  @override
  String sslProxyingSecProfiles(int count) {
    return '域名策略配置 ($count)';
  }

  @override
  String get sslProxyingSilentBypass => '静默绕行（绕行流量不进列表）';

  @override
  String get sslProxyingSilentDrop => '静默断连检测（疑似 Pinning）';

  @override
  String get sslProxyingSilentDropSub => '短窗内多次握手后立即断连时触发临时绕行';

  @override
  String sslProxyingTabBypassCount(int count) {
    return '自动绕过 ($count)';
  }

  @override
  String get sslProxyingTabPolicy => '代理策略';

  @override
  String get sslProxyingTitle => 'SSL 代理与自动绕过';

  @override
  String get tcpEmptySub => '未捕获到原始 TCP 数据分段。';

  @override
  String get tcpEmptyTitle => '暂无 TCP 消息流';

  @override
  String get tcpNoSegSub => '会话尚未传输数据。';

  @override
  String get tcpNoSegTitle => '暂无 TCP 分段消息';

  @override
  String tcpSniffedProto(String proto) {
    return '嗅探协议: $proto';
  }

  @override
  String get throttleActiveBadge => '生效中';

  @override
  String throttleBatchDeleteMsg(int count) {
    return '确定删除已选中的 $count 条限速方案吗？此操作无法撤销。';
  }

  @override
  String get throttleBatchDeleteTitle => '批量删除限速方案';

  @override
  String throttleCopiedNamed(String name) {
    return '已复制副本「$name」';
  }

  @override
  String get throttleCopySuffix => ' 副本';

  @override
  String throttleDefaultNamePrefix(String host) {
    return '限速 $host';
  }

  @override
  String throttleDeleteMsg(String title) {
    return '确定删除限速方案「$title」吗？此操作无法撤销。';
  }

  @override
  String get throttleDeleteSelected => '删除所选';

  @override
  String get throttleDeleteTitle => '删除限速方案';

  @override
  String throttleDeletedCount(int count) {
    return '已删除 $count 条限速方案';
  }

  @override
  String get throttleDownBandLat => '下行带宽与延迟';

  @override
  String get throttleEditorEditTitle => '编辑网速限制方案';

  @override
  String get throttleEditorModeLabel => '限速模式';

  @override
  String get throttleEditorNameHint => '例：弱网测试 / 支付接口最小耗时 2 秒';

  @override
  String get throttleEditorNewTitle => '新建网速限制方案';

  @override
  String get throttleEmptySub =>
      '可点上方内置弱网预设一键启用，或点右下角「新建限速」自定义带宽/丢包/延迟放行与最小耗时。';

  @override
  String get throttleEmptyTitle => '暂无限速方案';

  @override
  String get throttleErrNeedBothHostPath => '域名+路径组合模式请同时填写域名与路径';

  @override
  String get throttleErrNeedDelay => '延迟放行模式请至少填写一个大于 0 的毫秒数';

  @override
  String get throttleErrNeedHost => '请填写域名匹配（支持 * 通配符，* 表示全部）';

  @override
  String get throttleErrNeedMinDur => '最小耗时模式请填写大于 0 的毫秒数';

  @override
  String get throttleErrNeedPath => '请填写路径匹配表达式（例：/api/*）';

  @override
  String get throttleExportFail => '导出限速规则失败';

  @override
  String get throttleExportedShare => '已导出限速配置并调用系统分享';

  @override
  String throttleGlobalPresetName(String name) {
    return '全局 · $name';
  }

  @override
  String get throttleHostMatchLabel => '域名匹配（支持 * ? 通配符，* 表示全部）';

  @override
  String throttleImportedCount(String count) {
    return '已导入 $count 条限速方案';
  }

  @override
  String get throttleLblLatMs => '延迟 ms';

  @override
  String get throttleLblLossPct => '请求丢包率 (0~100%)';

  @override
  String get throttleLblMaxFloorMs => '最大下限 (ms)';

  @override
  String get throttleLblMaxKbps => '最大 kbps';

  @override
  String get throttleLblMaxMs => '最大 (ms)';

  @override
  String get throttleLblMinFloorMs => '最小下限 (ms)';

  @override
  String get throttleLblMinKbps => '最小 kbps';

  @override
  String get throttleLblMinMs => '最小 (ms)';

  @override
  String throttleLoadErrEx(String err) {
    return '读取限速配置异常：$err';
  }

  @override
  String get throttleLoadErrLock => '无法从本地内核读取限速配置，已锁定写入以防覆盖原有规则。';

  @override
  String get throttleLoadFailSub => '请确认本地抓包内核运行正常后重试。';

  @override
  String get throttleLoadFailTitle => '加载限速配置失败';

  @override
  String throttleLossSuffix(String pct) {
    return ' · 丢包 $pct%';
  }

  @override
  String get throttleMatchByHost => '按域名';

  @override
  String get throttleMatchByPath => '按路径';

  @override
  String get throttleMatchHostPath => '域名 + 路径';

  @override
  String get throttleMenuBatchDelete => '多选批量删除';

  @override
  String get throttleMenuDeleteProfile => '删除方案';

  @override
  String get throttleMenuDuplicate => '复制副本';

  @override
  String get throttleMenuEditProfile => '编辑方案';

  @override
  String get throttleMenuExport => '导出限速配置';

  @override
  String get throttleMenuImport => '导入限速配置';

  @override
  String get throttleMenuOfflineDrop => '一键离线（立即断开）';

  @override
  String get throttleMenuOfflineHang => '一键离线（挂起无响应）';

  @override
  String get throttleMenuSetActive => '设为生效并开启';

  @override
  String get throttleMenuSort => '拖拽排序';

  @override
  String get throttleMinDurRange => '请求最小总耗时区间 (ms)';

  @override
  String get throttleModeCustomDesc => '自定义带宽 / 延迟 / 丢包';

  @override
  String get throttleModeDelayDesc => '延迟放行（请求前/响应前额外等待）';

  @override
  String get throttleModeMinDurDesc => '最小耗时（不足下限时补齐等待）';

  @override
  String get throttleNoMatchSub => '可尝试清空搜索词查看全部方案。';

  @override
  String get throttleNoMatchTitle => '没有匹配的限速方案';

  @override
  String get throttleOfflineDropName => '离线（断开）';

  @override
  String get throttleOfflineHangName => '离线（无响应）';

  @override
  String get throttlePathMatchLabel => '路径匹配（不含查询串，例 /api/v1/*）';

  @override
  String get throttlePathWildcard => '路径启用通配符（* / ?）';

  @override
  String throttlePresetEnabled(String name) {
    return '已立即切换并启用「$name」弱网预设';
  }

  @override
  String get throttlePresetsSecTitle => '内置弱网预设（点选立即全局生效）';

  @override
  String get throttleProfileNameLabel => '方案名称';

  @override
  String get throttleRenameTitle => '重命名限速方案';

  @override
  String get throttleReqDelayRange => '请求前延迟区间 (ms)';

  @override
  String get throttleRespDelayRange => '响应前延迟区间 (ms)';

  @override
  String get throttleSaveBlocked => '限速配置尚未成功载入，已禁止写回以防覆盖旧规则';

  @override
  String throttleSaveErr(String err) {
    return '保存限速配置失败：$err';
  }

  @override
  String get throttleSaveProfileBtn => '保存限速方案';

  @override
  String throttleScopeHost(String host) {
    return '域名：$host';
  }

  @override
  String throttleScopeHostPath(String host, String path) {
    return '域名：$host · 路径：$path';
  }

  @override
  String throttleScopePath(String path) {
    return '路径：$path';
  }

  @override
  String get throttleSearchHint => '搜索限速方案名称、域名、路径或模式…';

  @override
  String throttleSelectedCount(int count) {
    return '已选 $count 条方案';
  }

  @override
  String get throttleSortTitle => '拖拽调整限速方案顺序';

  @override
  String throttleSumCustom(
    String up,
    int upLat,
    String down,
    int downLat,
    String loss,
  ) {
    return '自定义 · 上 $up(${upLat}ms) / 下 $down(${downLat}ms)$loss';
  }

  @override
  String throttleSumDelay(String req, String resp) {
    return '延迟放行 · 请求 $req / 响应 $resp';
  }

  @override
  String throttleSumMinDur(String val) {
    return '最小耗时 · ≥ $val';
  }

  @override
  String throttleSumPreset(String name, int down, int lat, String loss) {
    return '$name · 下行 ${down}kbps · 延迟 ${lat}ms$loss';
  }

  @override
  String get throttleTitle => '网速限制 / 弱网模拟';

  @override
  String get throttleUnsupportedFmt => '格式不支持';

  @override
  String get throttleUpBandLat => '上行带宽与延迟';

  @override
  String timeDaysAgo(int n) {
    return '$n 天前';
  }

  @override
  String timeHoursAgo(int n) {
    return '$n 小时前';
  }

  @override
  String get timeJustNow => '刚刚';

  @override
  String timeMinutesAgo(int n) {
    return '$n 分钟前';
  }

  @override
  String get timeNeverChecked => '尚未检查';

  @override
  String toolsBpPendingBanner(int count) {
    return '有 $count 条断点正在挂起等待处理';
  }

  @override
  String get toolsBpPendingBannerSub => '点击立即进入断点执行器编辑、放行或中止';

  @override
  String get toolsBpReadFail => '读取断点配置失败，已取消开关修改（防止覆盖既有规则）';

  @override
  String toolsBpSaveToggleFail(String err) {
    return '保存断点开关失败：$err';
  }

  @override
  String toolsBpSubIdle(int count) {
    return '已配置 $count 条 · 支持实时挂起编辑与放行/中止';
  }

  @override
  String toolsBpSubPending(int pending, int total) {
    return '挂起中 $pending 条 · 共 $total 条规则';
  }

  @override
  String get toolsCollabBannerAnon => '协同模式 · 由桌面端统一控制';

  @override
  String get toolsCollabBannerDesc =>
      '协同模式下，重写、断点、网关、网速限制全部走桌面端设置，手机端对应项已置灰禁用。';

  @override
  String toolsCollabBannerNamed(String name) {
    return '协同模式 · 由桌面端「$name」控制';
  }

  @override
  String get toolsComposerSub => '手动构造或编辑请求，经内嵌代理发送并即时查看响应';

  @override
  String get toolsDesktopControlled => '协同模式下由桌面端统一控制';

  @override
  String get toolsFetchRulesFail => '无法连接桌面端拉取规则，请确认电脑端 qing 已启动';

  @override
  String get toolsGwReadFail => '读取网关配置失败，已取消开关修改（防止覆盖既有规则）';

  @override
  String toolsGwSaveToggleFail(String err) {
    return '保存网关开关失败：$err';
  }

  @override
  String toolsGwSub(int count) {
    return '已配置 $count 条 · 域名/IP/HTTP 绕行、屏蔽或挂起超时';
  }

  @override
  String get toolsHistorySub => '归档快照、星标管理、导出 HAR / .flow 或导入浏览';

  @override
  String get toolsHistoryTitle => '历史记录与归档互通';

  @override
  String get toolsHlSub => '按方法 / 状态码 / 类型 / 拦截器自动为会话上色或划线';

  @override
  String get toolsManualSyncBtn => '手动同步桌面端规则到本机';

  @override
  String get toolsMcpLanOn => '局域网已开';

  @override
  String get toolsMcpSubCollab => '协同模式：查看桌面端 MCP 配置与本机端点状态';

  @override
  String get toolsMcpSubLocal => '暴露 18 个抓包/规则 MCP 工具，支持局域网、令牌与 AI 独立配置';

  @override
  String get toolsMcpTitle => 'MCP 服务器';

  @override
  String get toolsNeedPairSync => '请先在「协同」页配对桌面端后再同步规则';

  @override
  String get toolsOverlaySubOff => '按需开启，不启动时零占用';

  @override
  String get toolsOverlaySubOn => '已开启 · 支持拖拽、展开最近请求及断点红点闪烁提醒';

  @override
  String get toolsOverlayTitle => '系统悬浮窗';

  @override
  String get toolsRefreshTip => '刷新规则状态';

  @override
  String toolsRwSub(int count) {
    return '已配置 $count 条 · 实时改写请求/响应头、正文或重定向';
  }

  @override
  String get toolsRwToggleFail => '保存重写总开关失败，请确认本地内核已就绪';

  @override
  String get toolsSecAi => 'AI 与自动化';

  @override
  String get toolsSecDebug => '调试工具';

  @override
  String get toolsSecInterceptCollab => '拦截与网络控制（协同模式下已置灰，只走桌面端设置）';

  @override
  String get toolsSecInterceptLocal => '拦截与网络控制（本机嵌入式内核生效）';

  @override
  String get toolsSslSub => '域名包含/排除解密策略与 Pinning 拒认自动绕过表';

  @override
  String toolsSyncBpCount(int count) {
    return '断点拦截 ($count 条)';
  }

  @override
  String get toolsSyncDialogSub => '勾选要保存到手机本地的规则模块，切回单体抓包模式后即可使用。';

  @override
  String get toolsSyncDialogTitle => '同步桌面端规则到本机';

  @override
  String get toolsSyncFail => '同步失败';

  @override
  String toolsSyncGwCount(int count) {
    return '网关控制 ($count 条)';
  }

  @override
  String get toolsSyncModeMerge => '合并追加';

  @override
  String get toolsSyncModeReplace => '覆盖本机';

  @override
  String get toolsSyncNowBtn => '立即同步到本机';

  @override
  String get toolsSyncOk => '同步成功';

  @override
  String toolsSyncRwCount(int count) {
    return '重写规则 ($count 条)';
  }

  @override
  String toolsSyncThCount(int count) {
    return '网速限制 ($count 条)';
  }

  @override
  String get toolsThReadFail => '读取网速限制配置失败，已取消开关修改（防止覆盖既有规则）';

  @override
  String toolsThSaveToggleFail(String err) {
    return '保存网速限制开关失败：$err';
  }

  @override
  String toolsThSub(int count) {
    return '已配置 $count 条 · 2G/3G/弱网/离线预设与接口延迟放行';
  }

  @override
  String get toolsTitle => '调试与拦截工具';

  @override
  String uiKitCodeGenTitle(int count) {
    return '生成代码（$count 种）';
  }

  @override
  String get uiKitCollapseAll => '折叠全部';

  @override
  String uiKitCountItems(int count) {
    return '$count 项';
  }

  @override
  String get uiKitDiffNoChanges => '两边内容完全一致，无差异';

  @override
  String get uiKitExpandAll => '展开全部';

  @override
  String get uiKitFindClose => '收起查找';

  @override
  String get uiKitFindInContentHint => '在当前内容中查找…';

  @override
  String get uiKitFindNext => '下一处';

  @override
  String get uiKitFindOpen => '页内查找';

  @override
  String get uiKitFindPrev => '上一处';

  @override
  String get uiKitFindZero => '0 项';

  @override
  String get uiKitFormat => '格式化';

  @override
  String uiKitJsonErr(String err) {
    return 'JSON 格式错误：$err';
  }

  @override
  String uiKitJsonFixBeforeSave(String err) {
    return '保存前请修正 JSON 语法：$err';
  }

  @override
  String get uiKitMinify => '压缩为单行';

  @override
  String uiKitTextTruncated(String kb) {
    return '…（内容过长，仅展示前 ${kb}KB）';
  }

  @override
  String get uiKitWrapDisable => '关闭自动换行';

  @override
  String get uiKitWrapEnable => '开启自动换行';

  @override
  String get updateCheckFailed => '检查更新失败，请稍后重试或直接前往 Releases 页面查看';

  @override
  String updateCheckFailedErr(String err) {
    return '检查更新失败：$err';
  }

  @override
  String get updateInvalidResp => '更新响应格式无效，请稍后重试';

  @override
  String get updateNoRelease => '未找到可用的正式发行版，请前往 Releases 页面查看';

  @override
  String get upstreamAddPreset => '新增预设';

  @override
  String get upstreamBypassLan => '绕过局域网与回环地址';

  @override
  String upstreamDeleteMsg(String name) {
    return '确定删除上游预设「$name」吗？';
  }

  @override
  String get upstreamDeleteTitle => '删除预设';

  @override
  String get upstreamEditPreset => '编辑上游预设';

  @override
  String get upstreamEmptySub => '可将常用代理服务器保存为预设，一键切换。';

  @override
  String get upstreamEmptyTitle => '暂无上游预设';

  @override
  String get upstreamFallbackDirect => '上游不可用时自动回退直连';

  @override
  String upstreamLatencySuffix(int ms) {
    return '（延迟 ${ms}ms）';
  }

  @override
  String get upstreamModeAllow => '仅命中走上游';

  @override
  String get upstreamModeBypass => '命中绕开上游';

  @override
  String get upstreamNeedAddr => '请先填写上游代理地址';

  @override
  String get upstreamNewPreset => '新建上游预设';

  @override
  String get upstreamPresetName => '预设名称';

  @override
  String upstreamPresetsSec(int count) {
    return '常用预设 ($count)';
  }

  @override
  String get upstreamProxyAddr => '代理地址';

  @override
  String get upstreamProxyAddrProto => '上游代理地址 (HTTP / SOCKS5)';

  @override
  String get upstreamRetryConnect => '重试连接';

  @override
  String get upstreamRulesAllowLabel => '走上游的域名规则（留空 = 全部走上游）';

  @override
  String get upstreamRulesBypassLabel => '绕开上游直连的域名规则（每行一条）';

  @override
  String get upstreamRulesHintEmptyAll => '域名分流规则（留空表示全部走上游）';

  @override
  String get upstreamSaveConfigTip => '保存配置';

  @override
  String get upstreamSaved => '已保存上游代理配置';

  @override
  String get upstreamStateDegraded => '上游代理不可达（已降级直连）';

  @override
  String get upstreamStateDirect => '当前直连（未启用上游代理）';

  @override
  String get upstreamStateFailed => '上游代理连接失败（严格模式）';

  @override
  String get upstreamStateOk => '上游代理运行正常';

  @override
  String get upstreamTagGlobal => '全局';

  @override
  String get upstreamTagRules => '分流';

  @override
  String get upstreamTestBtn => '测试连通性';

  @override
  String upstreamTestFail(String err) {
    return '连接失败：$err';
  }

  @override
  String upstreamTestOk(String latency) {
    return '连接正常$latency';
  }

  @override
  String get upstreamTitle => '上游代理与预设';

  @override
  String get upstreamUnreachable => '无法连接';

  @override
  String get wsActionDrop => '丢弃';

  @override
  String get wsActionForward => '放行';

  @override
  String wsBinaryFrameSize(String size) {
    return '[二进制帧 · $size]';
  }

  @override
  String wsBinaryFrameTapHex(String size) {
    return '[二进制帧 · $size] 点击查看 Hex';
  }

  @override
  String wsBinaryShort(String size) {
    return '[二进制 · $size]';
  }

  @override
  String get wsCloseDefault => 'CLOSE 连接关闭';

  @override
  String get wsCollapse => '收起';

  @override
  String get wsConnClosed => '连接已关闭';

  @override
  String get wsConnOpen => '连接活跃';

  @override
  String get wsCopiedMsg => '已复制消息内容';

  @override
  String get wsDirDown => '下行 ↓';

  @override
  String get wsDirRecvLabel => '接收 ↓';

  @override
  String get wsDirRecvShort => '接收';

  @override
  String get wsDirSentLabel => '发送 ↑';

  @override
  String get wsDirSentShort => '发送';

  @override
  String get wsDirToClient => '下发客户端 ↓';

  @override
  String get wsDirToServer => '发往服务端 ↑';

  @override
  String get wsDirUp => '上行 ↑';

  @override
  String wsDroppedSuffix(int count) {
    return ' (已淘汰 $count)';
  }

  @override
  String get wsEmptyData => '<空数据>';

  @override
  String get wsEmptyMessage => '<空消息>';

  @override
  String get wsEmptyPayload => '<空载荷>';

  @override
  String get wsEmptySub => '连接建立后收发的消息将自动按增量实时展示在这里。';

  @override
  String get wsEmptyTitle => '暂无 WebSocket 消息帧';

  @override
  String get wsExpandFull => '展开全文';

  @override
  String get wsFilterDownOnly => '仅接收 ↓';

  @override
  String get wsFilterUpOnly => '仅发送 ↑';

  @override
  String wsHexTruncated(int len) {
    return '…（共 $len B，仅预览前 1KB）';
  }

  @override
  String get wsHideHeartbeat => '隐藏心跳 (PING/PONG)';

  @override
  String get wsHintBase64Frame => '输入 Base64 二进制帧…';

  @override
  String get wsHintTextFrame => '输入要发送的文本/JSON 帧…';

  @override
  String wsHoldBannerTitle(int count) {
    return '挂起拦截中 ($count 帧)';
  }

  @override
  String get wsHoldExpired => '该挂起帧已超时或已被处置';

  @override
  String get wsHoldOff => '已关闭 WS 帧拦截';

  @override
  String get wsHoldOn => '已开启 WS 帧拦截';

  @override
  String get wsHoldToggle => '拦截挂起';

  @override
  String get wsInjected => '已注入发送 WebSocket 帧';

  @override
  String get wsNoMatchSub => '可尝试清空搜索词或取消心跳/方向过滤。';

  @override
  String get wsNoMatchTitle => '没有匹配当前筛选的消息';

  @override
  String wsOpFailed(String err) {
    return '操作失败：$err';
  }

  @override
  String get wsPanelTitle => 'WS 主动发帧 & 拦截';

  @override
  String wsPanelTitleActive(String pending) {
    return 'WS 主动发帧 & 拦截（拦截中$pending）';
  }

  @override
  String wsPendingSuffix(int count) {
    return ' · $count 帧挂起';
  }

  @override
  String get wsSearchHint => '搜索 WebSocket 消息内容…';

  @override
  String get wsSendBtn => '发送';

  @override
  String wsSendFailed(String err) {
    return '发送失败：$err';
  }

  @override
  String wsSetFailed(String err) {
    return '设置失败：$err';
  }

  @override
  String wsStatusSummary(String state, int total, String dropped) {
    return '$state · 共 $total 帧$dropped';
  }

  @override
  String get wsViewChat => '对话气泡';

  @override
  String get wsViewList => '列表';

  @override
  String get wsZippedTag => ' · 已解压';
}

/// The translations for Chinese, as used in Taiwan (`zh_TW`).
class AppLocalizationsZhTw extends AppLocalizationsZh {
  AppLocalizationsZhTw() : super('zh_TW');

  @override
  String get commonAdd => '新增';

  @override
  String get commonAll => '全部';

  @override
  String commonAllCount(int count) {
    return '全部 ($count)';
  }

  @override
  String get commonApply => '套用';

  @override
  String get commonCancel => '取消';

  @override
  String get commonClear => '清除';

  @override
  String get commonClearSearch => '清空搜尋';

  @override
  String get commonClose => '關閉';

  @override
  String get commonConfirm => '確認';

  @override
  String get commonCopied => '已複製';

  @override
  String commonCopiedLabel(String label) {
    return '已複製 $label';
  }

  @override
  String get commonCopy => '複製';

  @override
  String get commonCopyFailed => '複製失敗';

  @override
  String get commonDelete => '刪除';

  @override
  String get commonDeselectAll => '取消全選';

  @override
  String get commonDesktopOnlyExport => '僅桌面版支援匯出';

  @override
  String get commonDisabled => '未開啟';

  @override
  String get commonDone => '完成';

  @override
  String get commonEdit => '編輯';

  @override
  String get commonEnabled => '已開啟';

  @override
  String get commonExportFailed => '匯出失敗';

  @override
  String get commonFollowSystem => '跟隨系統';

  @override
  String get commonImportFailed => '匯入失敗';

  @override
  String commonImportFailedErr(String err) {
    return '匯入失敗：$err';
  }

  @override
  String commonImportFailedHttp(int code) {
    return '匯入失敗 (HTTP $code)';
  }

  @override
  String get commonInvalidRespFormat => '回應格式異常';

  @override
  String get commonManage => '管理';

  @override
  String commonNetworkErr(String err) {
    return '網路異常：$err';
  }

  @override
  String get commonNoContent => '無內容';

  @override
  String get commonNoResponse => '無回應';

  @override
  String get commonNotStarted => '未啟動';

  @override
  String get commonNothingToCopy => '沒有可複製的內容';

  @override
  String get commonOff => '已關';

  @override
  String get commonOn => '已開';

  @override
  String commonOpenFolderFailed(Object msg) {
    return '開啟資料夾失敗：$msg';
  }

  @override
  String commonParseFailedHttp(int code) {
    return '解析失敗 (HTTP $code)';
  }

  @override
  String get commonReady => '已就緒';

  @override
  String get commonRefresh => '重新整理';

  @override
  String get commonReload => '重新載入';

  @override
  String commonReqFailedErr(String err) {
    return '請求失敗：$err';
  }

  @override
  String get commonRetry => '重試';

  @override
  String commonRootCount(int count) {
    return '根目錄 ($count)';
  }

  @override
  String get commonRunning => '執行中';

  @override
  String get commonSave => '儲存';

  @override
  String commonSaveFailed(Object msg) {
    return '儲存失敗：$msg';
  }

  @override
  String commonSaveFailedHttp(int code) {
    return '儲存失敗 (HTTP $code)';
  }

  @override
  String get commonSaveFailedPlain => '儲存失敗';

  @override
  String commonSavedTo(Object path) {
    return '已儲存至 $path';
  }

  @override
  String get commonSelectAll => '全選';

  @override
  String commonSelectedCount(int count) {
    return '已選 $count 項';
  }

  @override
  String get commonShowInFolder => '開啟資料夾';

  @override
  String get commonStopped => '已停止';

  @override
  String get commonUnknown => '未知';

  @override
  String get commonUnnamed => '未命名';

  @override
  String commonUploadFailedHttp(int code) {
    return '上傳失敗 (HTTP $code)';
  }

  @override
  String get errInvalidJson => '請求主體不是合法的 JSON';

  @override
  String errInvalidLocale(Object mode) {
    return '不支援的語言模式：$mode';
  }

  @override
  String get errInvalidPng => 'PNG 資料無效';

  @override
  String get errMethodNotAllowed => '不支援的請求方法';

  @override
  String get localeSystem => '跟隨系統';

  @override
  String get aboutAllDownloads => '發行產物（未比對到目前架構專屬包）';

  @override
  String get aboutApplyRecheck => '套用並重試';

  @override
  String get aboutAutoCheckSub => '每 24 小時最多靜默檢查一次正式版，僅顯示提示徽章不彈窗打擾';

  @override
  String get aboutAutoCheckTitle => '啟動時自動檢查更新';

  @override
  String get aboutBrowserDlBtn => '瀏覽器';

  @override
  String get aboutCannotOpenBrowser => '無法開啟瀏覽器';

  @override
  String get aboutCheckFailedTitle => '檢查更新失敗';

  @override
  String get aboutCheckUpdates => '檢查更新';

  @override
  String get aboutCheckingBtn => '正在檢查更新…';

  @override
  String get aboutCheckingRelease => '正在查詢 GitHub 最新正式版…';

  @override
  String get aboutChecksumTitle => '完整性校驗';

  @override
  String get aboutCopiedEnv => '已複製版本與環境資訊';

  @override
  String get aboutCopiedEnvOpening => '已複製環境資訊，正在開啟 GitHub Issues';

  @override
  String aboutCopiedKv(String label, String val) {
    return '已複製$label：$val';
  }

  @override
  String aboutCopiedLinkSuffix(String err) {
    return '$err，已將連結複製到剪貼簿';
  }

  @override
  String get aboutCopyEnvOpenIssue => '複製環境資訊並前往回報';

  @override
  String get aboutCopyEnvOpenIssueSub => '自動複製版本、機型、ABI 與核心狀態後開啟 GitHub Issues';

  @override
  String get aboutCopyEnvShort => '複製環境';

  @override
  String get aboutCustomMirrorHint => '輸入自訂鏡像前綴（以 / 結尾）';

  @override
  String aboutDevBuildBadge(String ver) {
    return '目前為開發建置 · 最新正式版 $ver';
  }

  @override
  String aboutDevBuildLatest(String ver) {
    return '目前為開發建置，最新正式版 $ver';
  }

  @override
  String aboutDlAttempt(int cur, int total, String src) {
    return '線路 $cur/$total · $src';
  }

  @override
  String get aboutDlCancelBtn => '取消下載';

  @override
  String get aboutDlDoneVerified => 'SHA256 校驗通過，可立即安裝';

  @override
  String aboutDlProgress(int pct, String done, String total, String speed) {
    return '下載中 $pct%（$done / $total · $speed）';
  }

  @override
  String aboutDlProgressNosize(String done, String speed) {
    return '下載中 $done（$speed）';
  }

  @override
  String get aboutDlReused => '已沿用本機快取中校驗通過的安裝包';

  @override
  String get aboutDlStarting => '正在連線下載來源…';

  @override
  String get aboutDlVerifying => '正在校驗 SHA256…';

  @override
  String get aboutDownloadBtn => '下載';

  @override
  String get aboutEnvCardTitle => '版本與環境資訊';

  @override
  String get aboutFeedbackItemSub => '提交 Bug 報告或功能建議（支援附帶環境資訊）';

  @override
  String get aboutFeedbackSub => '提 Issue 時附上環境資訊可顯著加快定位速度';

  @override
  String get aboutFeedbackTitle => '問題回報';

  @override
  String aboutFooterTagline(String ver) {
    return '$ver · 僅限合法授權除錯使用';
  }

  @override
  String aboutFoundNewVer(String ver) {
    return '發現新版本 $ver';
  }

  @override
  String get aboutGithubHome => 'GitHub 專案主頁';

  @override
  String get aboutIgnoreVerBtn => '忽略此版本';

  @override
  String get aboutIgnoredVerSub => '不再在設定卡片與導覽列顯示該版本提醒';

  @override
  String aboutIgnoredVerTitle(String ver) {
    return '已忽略版本 $ver';
  }

  @override
  String get aboutInappDlBtn => '下載安裝';

  @override
  String get aboutInstallNowBtn => '立即安裝';

  @override
  String aboutLastCheck(String time) {
    return '上次檢查：$time';
  }

  @override
  String get aboutLastCheckFailed => '上次檢查失敗 · 點擊重新檢查';

  @override
  String get aboutLblCoreEngine => '核心引擎';

  @override
  String get aboutLblDevice => '裝置型號';

  @override
  String get aboutLblLicense => '開源協議';

  @override
  String get aboutLblPackage => '應用程式套件名';

  @override
  String get aboutLblPlatform => '執行平台';

  @override
  String get aboutLblSignature => '簽章狀態';

  @override
  String get aboutLblVersion => '目前版本';

  @override
  String get aboutLicCopiedAll => '已複製授權全文';

  @override
  String get aboutLicCopyAll => '複製全文';

  @override
  String get aboutLicFlutterSub => '檢視框架與社群依賴庫的完整授權文字';

  @override
  String get aboutLicFlutterTitle => 'Flutter 與 Dart 依賴授權';

  @override
  String get aboutLicMitSub => '讀取 APK 內建的 LICENSE 全文';

  @override
  String get aboutLicMitTitle => '專案開源協議（MIT License）';

  @override
  String get aboutLicReadFail => '未能讀取授權檔案';

  @override
  String get aboutLicRepoOnline => '線上檢視原始碼儲存庫';

  @override
  String get aboutLicThirdSub => '讀取 APK 內建的 THIRD_PARTY_NOTICES.md';

  @override
  String get aboutLicThirdTitle => '第三方開源元件聲明';

  @override
  String get aboutLicViewMd => '排版檢視';

  @override
  String get aboutLicViewRaw => '檢視原文';

  @override
  String get aboutLicensesSub => 'MIT 協議、第三方元件聲明與 Flutter 依賴授權';

  @override
  String get aboutLicensesTitle => '開源授權';

  @override
  String aboutNewVerFound(String ver, String time) {
    return '發現新版本 $ver · $time';
  }

  @override
  String get aboutNoBrowserCopied => '無法呼叫系統瀏覽器，已將連結複製到剪貼簿';

  @override
  String get aboutOpenCnReleases => '國內鏡像頁';

  @override
  String get aboutOpenIssuesDirect => '直接開啟 GitHub Issues';

  @override
  String get aboutOpenIssuesDirectSub => '前往問題與建議範本選擇頁';

  @override
  String get aboutOpenOfficialBtn => '開啟官方原鏈';

  @override
  String get aboutOpenReleaseOne => '前往 Release 頁面';

  @override
  String get aboutOpenReleasesAll => '前往 Releases 頁面';

  @override
  String aboutOtherPlatforms(int count) {
    return '其他平台產物（$count 項）';
  }

  @override
  String aboutPillAbi(String abi) {
    return '架構 $abi';
  }

  @override
  String aboutPillCurrent(String tag) {
    return '目前 $tag';
  }

  @override
  String aboutPillLatest(String tag) {
    return '最新 $tag';
  }

  @override
  String get aboutPillProxyDirect => '直連';

  @override
  String get aboutPillProxySystem => '系統代理';

  @override
  String get aboutPillProxyUpstream => '二級代理';

  @override
  String aboutPillPublished(String date) {
    return '發布 $date';
  }

  @override
  String aboutPillSource(String src) {
    return '來源 $src';
  }

  @override
  String get aboutPrivDiscBody =>
      'Qing 基於 MIT License 開源提供，不對軟體的適用性或無缺陷作任何明示或默示擔保。請僅在你擁有或獲得明確授權的裝置、網路與應用程式上進行除錯測試，嚴禁用於任何違法違規用途。';

  @override
  String get aboutPrivDiscTitle => '開源授權與免責聲明';

  @override
  String get aboutPrivLocalBody =>
      '本工具的所有流量捕獲、HTTPS 解密、規則重寫與工作階段歷史預設均在你的裝置本機處理與儲存，不會向開發者或任何第三方伺服器上傳抓包內容。在協同模式下，流量僅傳送至你主動配對的桌面端位址。';

  @override
  String get aboutPrivLocalTitle => '本機抓包與零上傳';

  @override
  String get aboutPrivNoTelBody =>
      '應用程式不包含任何廣告 SDK、行為埋點、當機遙測或裝置畫像上報邏輯。所有執行偏好（主題、強調色、過濾規則、配對資訊等）均僅儲存在本機應用程式私有目錄中。';

  @override
  String get aboutPrivNoTelTitle => '無遙測與廣告';

  @override
  String get aboutPrivPermBody =>
      '• VPN 權限：用於本機流量接管與分析；\n• 應用程式清單查詢：僅用於「分應用程式抓包篩選」與展示請求來源應用程式；\n• 相機權限：僅在協同掃碼配對桌面端時按需申請；\n• 懸浮窗 / 通知權限：僅用於抓包狀態展示與斷點快捷操作。';

  @override
  String get aboutPrivPermTitle => '系統權限用途說明';

  @override
  String get aboutPrivSecSub => '了解漏洞報告與安全回應流程';

  @override
  String get aboutPrivSecTitle => '檢視專案安全策略（SECURITY.md）';

  @override
  String get aboutPrivUpdBody =>
      '僅在啟用「啟動時自動檢查更新」或你手動點擊「檢查更新」時，應用程式才會向 GitHub 官方介面（api.github.com）發起一次唯讀 GET 請求以取得最新正式版資訊；不攜帶任何帳號憑證、裝置唯一識別或抓包資料。你可隨時在「關於」頁關閉自動檢查。';

  @override
  String get aboutPrivUpdTitle => '檢查更新聯網說明';

  @override
  String get aboutPrivacySub => '本機抓包資料說明、無遙測政策與免責聲明';

  @override
  String get aboutPrivacyTitle => '隱私與合規說明';

  @override
  String get aboutRateLimited => '請求頻率受限';

  @override
  String get aboutRecDownloads => '推薦下載（已比對目前裝置架構）';

  @override
  String get aboutRecheck => '重新檢查';

  @override
  String get aboutRecommendedBadge => '推薦';

  @override
  String get aboutReleaseNotesTitle => '更新說明';

  @override
  String get aboutReleasesPage => 'Releases 發行頁';

  @override
  String get aboutReleasesSub => '檢視全部歷史版本、校驗和與多平台安裝包';

  @override
  String get aboutShaVerifiedBadge => 'SHA256 已校驗';

  @override
  String get aboutSourceLabel => '更新來源';

  @override
  String get aboutSrcAuto => '自動';

  @override
  String get aboutSrcCn => '國內加速';

  @override
  String get aboutSrcCustom => '自訂';

  @override
  String get aboutSrcGithub => 'GitHub 直連';

  @override
  String get aboutSrcNameCnb => 'CNB 國內直連';

  @override
  String get aboutSrcNameCustom => '自訂鏡像';

  @override
  String get aboutSrcNameGithub => 'GitHub 原鏈';

  @override
  String get aboutSrcNameGithubApi => 'GitHub API';

  @override
  String get aboutSrcNameGithubRaw => 'GitHub Raw';

  @override
  String get aboutSrcNameJsdelivrCdn => '國內 CDN (jsDelivr)';

  @override
  String get aboutSrcNameJsdelivrFastly => '國內 CDN (Fastly)';

  @override
  String get aboutSrcNameMirror => '公益加速鏡像';

  @override
  String get aboutSrcNamePages => 'GitHub Pages';

  @override
  String get aboutTitle => '關於';

  @override
  String get aboutUnsignedBadge => '未簽章';

  @override
  String get aboutUnsignedWarn =>
      '提示：目前產物標註為未簽章（unsigned），無法直接覆蓋安裝正式簽章版；安裝前請核對簽章來源。';

  @override
  String aboutUpToDate(String time) {
    return '已是最新版本 · $time';
  }

  @override
  String get aboutUpToDateTitle => '目前已是最新版本';

  @override
  String get aboutValDesktopCollab => '桌面端協同';

  @override
  String get aboutValLocalStandalone => '本機單體';

  @override
  String get aboutViewCurNotes => '檢視目前版本更新說明';

  @override
  String aboutViewCurPkgs(int count) {
    return '重新下載 / 檢視安裝包（$count 項）';
  }

  @override
  String aboutViewNewVer(String ver) {
    return '檢視新版本 $ver';
  }

  @override
  String get accentBlue => '藍色';

  @override
  String get accentBrown => '棕色';

  @override
  String get accentChocolate => '巧克力';

  @override
  String get accentCoral => '珊瑚色';

  @override
  String get accentDefaultYellow => '預設黃';

  @override
  String get accentForestGreen => '森綠色';

  @override
  String get accentGraphite => '石墨灰';

  @override
  String get accentGreen => '綠色';

  @override
  String get accentIndigo => '靛青色';

  @override
  String get accentOlive => '橄欖色';

  @override
  String get accentOrange => '橙色';

  @override
  String get accentPink => '粉紅';

  @override
  String get accentPurple => '紫色';

  @override
  String get accentRed => '紅色';

  @override
  String get accentTeal => '青色';

  @override
  String get accentYellow => '黃色';

  @override
  String get appTagline => '開源跨平台 HTTP/HTTPS 抓包與網路除錯工具';

  @override
  String get appFilterAllModeHint =>
      '目前策略為「全部應用」（自動排除 Qing 自身，避免迴圈）。\n如需只抓單個測試 App 或排除聊天/系統應用程式，請切換為「僅抓選取」或「跳過選取」。';

  @override
  String get appFilterClearSelection => '清空選擇';

  @override
  String get appFilterErrAllowlistEmpty => '「僅抓選取」模式下請至少選擇 1 個應用程式，或切換為「全部應用」';

  @override
  String get appFilterModeAll => '全部應用程式';

  @override
  String get appFilterModeBlacklist => '跳過選取';

  @override
  String get appFilterModeWhitelist => '僅抓選取';

  @override
  String get appFilterReapplyFallback => '未完成 VPN 授權或重啟未生效';

  @override
  String appFilterSaveErr(String err) {
    return '儲存分應用程式策略失敗：$err';
  }

  @override
  String get appFilterSavedOnly => '已儲存分應用程式過濾策略';

  @override
  String get appFilterSavedReapplied => '已儲存分應用程式策略並重新套用到 VPN';

  @override
  String appFilterSavedRestartFail(String err) {
    return '分應用程式策略已儲存，但重啟 VPN 失敗：$err';
  }

  @override
  String get appFilterSearchHint => '搜尋應用程式名稱或套件名…';

  @override
  String appFilterSelectedAppsCount(int count) {
    return '已選 $count 個應用程式';
  }

  @override
  String get appFilterSystemApps => '系統應用程式';

  @override
  String get appFilterTitle => '分應用程式抓包篩選';

  @override
  String get appearanceAccentButton => '強調色按鈕效果';

  @override
  String get appearanceAccentCustom => '自訂';

  @override
  String get appearanceAccentHint => '預設與桌面端一致為琥珀黃 #FCB334，切換後同步更新懸浮視窗配色。';

  @override
  String get appearanceAccentTitle => '主題強調色';

  @override
  String get appearanceCustomAccentError => '請輸入合法 HEX（如 #1e88e5）';

  @override
  String get appearanceCustomAccentLabel => '十六進位色彩';

  @override
  String get appearanceCustomAccentTitle => '自訂強調色 (HEX)';

  @override
  String get appearanceLanguage => '介面語言';

  @override
  String get appearanceLanguageHint =>
      '選擇「跟隨系統」時將自動匹配系統語言（未支援語言回退為英文）；切換後立即生效。';

  @override
  String get appearancePreview => '即時預覽';

  @override
  String get appearanceThemeDark => '深色';

  @override
  String get appearanceThemeLight => '淺色';

  @override
  String get appearanceThemeMode => '外觀模式';

  @override
  String get appearanceThemeSystemHint => '選擇「跟隨系統」時將自動同步 Android 深淺色模式。';

  @override
  String get appearanceTitle => '外觀與主題';

  @override
  String get breakpointAbortAllBtn => '全部中止';

  @override
  String breakpointAbortAllMsg(int count) {
    return '確定中止目前全部 $count 條掛起請求嗎？';
  }

  @override
  String get breakpointAbortAllTitle => '全部中止掛起斷點';

  @override
  String get breakpointAbortReq => '中止請求';

  @override
  String get breakpointAbortShort => '中止';

  @override
  String breakpointAbortedCount(int count) {
    return '已中止 $count 條掛起斷點';
  }

  @override
  String get breakpointAbortedOne => '已中止該請求';

  @override
  String get breakpointAddField => '新增欄位';

  @override
  String get breakpointAddParam => '新增參數';

  @override
  String get breakpointAddShort => '新增';

  @override
  String get breakpointApplyReplace => '套用替換';

  @override
  String get breakpointApplyResume => '套用修改並放行';

  @override
  String breakpointBatchDeleteMsg(int count) {
    return '確定刪除已選取的 $count 條斷點規則嗎？此操作無法復原。';
  }

  @override
  String get breakpointBatchDeleteTitle => '批次刪除斷點規則';

  @override
  String breakpointBodyFileReplaced(String name) {
    return '已將內文替換為檔案「$name」，點擊放行後生效';
  }

  @override
  String breakpointBodyMeta(String kind, String size, String repl) {
    return '內文：$kind · $size$repl';
  }

  @override
  String get breakpointBodyReplacedSuffix => ' · 已替換檔案';

  @override
  String breakpointDefaultNamePrefix(String target) {
    return '斷點 $target';
  }

  @override
  String get breakpointDeleteFolderTip => '刪除資料夾（規則移回根目錄）';

  @override
  String breakpointDeleteMsg(String title) {
    return '確定刪除斷點規則「$title」嗎？此操作無法復原。';
  }

  @override
  String get breakpointDeleteRowTip => '刪除此行';

  @override
  String get breakpointDeleteTitle => '刪除斷點規則';

  @override
  String breakpointDeletedCount(int count) {
    return '已刪除 $count 條斷點規則';
  }

  @override
  String get breakpointDimAny => '預設(URL)';

  @override
  String get breakpointDimHost => '僅網域';

  @override
  String get breakpointDimRegex => '正規運算式';

  @override
  String get breakpointDimUrl => '完整 URL';

  @override
  String breakpointEditFormJsonTitle(String name) {
    return '編輯表單 JSON「$name」';
  }

  @override
  String get breakpointEditJsonTip => '作為 JSON 彈窗編輯';

  @override
  String breakpointEditPartTitle(int idx, String name) {
    return '編輯分段 #$idx$name';
  }

  @override
  String get breakpointEditResume => '編輯並放行';

  @override
  String get breakpointEditText => '編輯文字';

  @override
  String get breakpointEditorEditTitle => '編輯斷點規則';

  @override
  String get breakpointEditorNewTitle => '新增斷點規則';

  @override
  String get breakpointEmptyMasterOff => '斷點總開關尚未開啟';

  @override
  String get breakpointEmptyNoPending => '目前無掛起斷點';

  @override
  String breakpointEmptyPendingSub(int sec) {
    return '目前預設掛起逾時：$sec 秒（右上角選單可調）。\n背景命中断點時自動彈出高優通知並提供放行/中止操作。';
  }

  @override
  String get breakpointEmptyResolvedHint => '下方可檢視最近已處置或已逾時失效的斷點記錄。';

  @override
  String get breakpointEmptyRulesSub =>
      '點擊右下角「新增斷點」新增 URL/網域/正規或進階過濾運算式（支援請求、回應或雙階段攔截）。';

  @override
  String get breakpointEmptyRulesTitle => '暫無斷點規則';

  @override
  String get breakpointEnableWildcard => '啟用萬用字元（* / ?）';

  @override
  String get breakpointErrBytesFail => '拉取內文位元組失敗（斷點可能已逾時）';

  @override
  String breakpointErrFilterSyntax(String err) {
    return '過濾運算式有誤：$err';
  }

  @override
  String get breakpointErrInvalidJson => '目前內文不是合法 JSON';

  @override
  String get breakpointErrNeedFilter => '請填寫進階過濾運算式';

  @override
  String get breakpointErrNeedPhase => '請至少勾選「請求」或「回應」其中一個階段';

  @override
  String get breakpointErrNeedUrlMatch => '請填寫 URL 比對運算式';

  @override
  String get breakpointErrPartBytes => '拉取分段位元組失敗（斷點可能已逾時）';

  @override
  String get breakpointErrPartText => '拉取分段文字失敗（斷點可能已逾時）';

  @override
  String get breakpointErrPreviewFail => '拉取內文預覽失敗（斷點可能已逾時）';

  @override
  String get breakpointErrTextNotJson => '目前文字不是合法 JSON';

  @override
  String get breakpointExecTitleReq => '斷點執行器 · 請求階段';

  @override
  String get breakpointExecTitleResp => '斷點執行器 · 回應階段';

  @override
  String get breakpointExportBinary => '匯出二進位';

  @override
  String breakpointExportedCount(int count) {
    return '已匯出 $count 條斷點規則';
  }

  @override
  String breakpointExportedFile(String name) {
    return '已匯出 $name';
  }

  @override
  String get breakpointExtended60s => '已延長掛起時間 +60 秒';

  @override
  String get breakpointFallbackName => '斷點';

  @override
  String get breakpointFileFmtUnsupported => '檔案格式不支援';

  @override
  String get breakpointFilterEnterExpr => '請輸入過濾運算式';

  @override
  String get breakpointFilterExprHint =>
      '例：host == \"api.example.com\" && path contains \"/pay\"';

  @override
  String get breakpointFilterExprLabel => '過濾運算式 (Filter)';

  @override
  String get breakpointFilterValidOk => '運算式語法校驗通過';

  @override
  String get breakpointFirst64kText => '前 64KB 文字';

  @override
  String get breakpointFmtEditJsonTip => '格式化編輯 JSON';

  @override
  String get breakpointFoldersSub => '支援新增、整組啟停、重新命名、排序與刪除';

  @override
  String get breakpointFoldersTitle => '斷點資料夾管理';

  @override
  String breakpointFormFieldsSec(int count) {
    return '表單欄位 ($count) · 內嵌 JSON 支援彈窗格式化編輯';
  }

  @override
  String get breakpointFormKvMode => '表單鍵值態';

  @override
  String get breakpointGone => '已逾時或已放行';

  @override
  String breakpointHeadersCountMode(String title, String mode) {
    return '$title ($mode)';
  }

  @override
  String breakpointHexTrunc(String shown, String total) {
    return '…（僅顯示前 $shown，共 $total）';
  }

  @override
  String get breakpointHideHex => '隱藏 Hex';

  @override
  String breakpointHitSeqFallback(int seq) {
    return '斷點 #$seq';
  }

  @override
  String get breakpointImageDecodeHint => '無法解碼圖片，可嘗試 Hex 預覽或匯出檢視。';

  @override
  String breakpointImagePreviewSize(String size) {
    return '圖片預覽 ($size)';
  }

  @override
  String get breakpointImportEmpty => '沒有可匯入的有效斷點規則';

  @override
  String breakpointImportInvalidJson(String err) {
    return '檔案不是合法 JSON：$err';
  }

  @override
  String get breakpointImportNoList => '檔案中找不到斷點規則清單';

  @override
  String breakpointImportedCount(int count) {
    return '已匯入 $count 條斷點規則';
  }

  @override
  String get breakpointInterceptReq => '攔截請求階段 (Request)';

  @override
  String get breakpointInterceptResp => '攔截回應階段 (Response)';

  @override
  String get breakpointJsonFormat => 'JSON 格式化';

  @override
  String get breakpointKeyHint => '欄位名';

  @override
  String get breakpointLblReqUrl => '請求 URL';

  @override
  String get breakpointLblStatusCode => '狀態碼';

  @override
  String get breakpointLblStatusPhrase => '狀態短語 (如 OK)';

  @override
  String breakpointLoadErrEx(String err) {
    return '讀取斷點設定異常：$err';
  }

  @override
  String get breakpointLoadErrLock => '無法從本機核心讀取斷點規則，已鎖定寫入以防覆蓋原有規則。';

  @override
  String get breakpointLoadFailTitle => '載入斷點設定失敗';

  @override
  String get breakpointMatchDimLabel => '比對維度';

  @override
  String get breakpointMenuExport => '匯出斷點 (.config)';

  @override
  String get breakpointMenuImport => '匯入斷點 (.config)';

  @override
  String breakpointMenuTimeoutSec(int sec) {
    return '掛起逾時 (${sec}s)';
  }

  @override
  String get breakpointModeAdvFilter => '進階過濾運算式';

  @override
  String get breakpointModeStdUrl => '標準 URL 比對';

  @override
  String get breakpointModeText => '文字';

  @override
  String breakpointMoveToFolderTitle(int count) {
    return '移動 $count 條規則到資料夾';
  }

  @override
  String breakpointMultipartMeta(int count, String size) {
    return 'Multipart 分段 ($count · $size)';
  }

  @override
  String get breakpointNoFolders => '暫無斷點資料夾。';

  @override
  String get breakpointNoMatchRulesSub => '可嘗試清空搜尋詞或切換資料夾檢視。';

  @override
  String get breakpointNoMatchRulesTitle => '沒有比對的斷點規則';

  @override
  String get breakpointNoQueryParams => '目前 URL 無 Query 參數，點右上角可新增。';

  @override
  String breakpointNonInlineBody(String kind, String ct, String size) {
    return '目前內文為非內聯內容（$kind$ct，$size）。';
  }

  @override
  String breakpointPartFileReplaced(int idx, String name) {
    return '已將分段 #$idx 替換為「$name」';
  }

  @override
  String get breakpointPartUpdated => '已更新分段內容，點擊放行後生效';

  @override
  String get breakpointPhaseReq => '請求階段';

  @override
  String breakpointPhaseResp(int code) {
    return '回應 ($code)';
  }

  @override
  String get breakpointPickFileReplace => '選檔案替換';

  @override
  String get breakpointPreviewImg => '預覽圖片';

  @override
  String get breakpointRawHeadersHint => '每行格式 Key: Value';

  @override
  String get breakpointReadonly64kHint => '唯讀預覽（前 64KB，放行不會覆蓋原報文）：';

  @override
  String breakpointRecentResolvedSec(int count) {
    return '最近已處置 / 逾時失效 ($count)';
  }

  @override
  String get breakpointRenameTitle => '重新命名斷點規則';

  @override
  String get breakpointReplaceFile => '替換檔案';

  @override
  String get breakpointReplaceImagePreview => '替換圖片預覽';

  @override
  String get breakpointReplaceWhole => '整包替換';

  @override
  String get breakpointReplaceWithLocal => '用本機檔案替換';

  @override
  String get breakpointReplacedTag => '已替換';

  @override
  String breakpointReplacedWithLocalFile(String suffix) {
    return '已用本機檔案替換內文$suffix';
  }

  @override
  String get breakpointResetDefault60 => '恢復預設(60s)';

  @override
  String get breakpointResumeAllBtn => '全部放行';

  @override
  String get breakpointResumeRaw => '原樣放行';

  @override
  String breakpointResumedCount(int count) {
    return '已原樣放行 $count 條掛起斷點';
  }

  @override
  String get breakpointResumedOne => '已原樣放行';

  @override
  String get breakpointSaveBlocked => '斷點設定尚未成功載入，已禁止寫回以防覆蓋舊規則';

  @override
  String breakpointSaveErr(String err) {
    return '儲存斷點設定失敗：$err';
  }

  @override
  String get breakpointSaveRuleBtn => '儲存斷點規則';

  @override
  String get breakpointSearchHint => '搜尋斷點名稱、URL、運算式或資料夾…';

  @override
  String breakpointSelectedCount(int count) {
    return '已選 $count 條斷點';
  }

  @override
  String get breakpointShowHex => 'Hex 預覽';

  @override
  String get breakpointStateAborted => '已中止';

  @override
  String get breakpointStateResumed => '已放行';

  @override
  String get breakpointStateTimeout => '已失效';

  @override
  String get breakpointSwitchFormKv => '切為表單鍵值';

  @override
  String get breakpointSwitchKvTable => '切回鍵值表';

  @override
  String get breakpointSwitchRawText => '原始文字';

  @override
  String get breakpointSynced => '草稿已同步';

  @override
  String get breakpointSyncing => '同步中…';

  @override
  String breakpointTabPending(int count) {
    return '掛起佇列 ($count)';
  }

  @override
  String breakpointTabRules(int count) {
    return '斷點規則 ($count)';
  }

  @override
  String get breakpointTabStatus => '狀態';

  @override
  String get breakpointTabUrlParams => 'URL/參數';

  @override
  String get breakpointTapZoomImage => '輕觸圖片可全螢幕雙指縮放預覽';

  @override
  String get breakpointTimeoutDesc =>
      '超過該時間未處置的斷點將自動原樣放行（範圍 5~600 秒，填 0 恢復預設 60 秒）。';

  @override
  String get breakpointTimeoutResetOk => '已恢復預設逾時 60 秒';

  @override
  String get breakpointTimeoutSecLabel => '逾時秒數';

  @override
  String breakpointTimeoutSetOk(int sec) {
    return '已設定斷點逾時為 $sec 秒';
  }

  @override
  String get breakpointTimeoutTitle => '斷點預設掛起逾時';

  @override
  String get breakpointTitle => '斷點攔截';

  @override
  String breakpointToggledCount(String state, int count) {
    return '已$state $count 條斷點';
  }

  @override
  String get breakpointUndo => '復原';

  @override
  String get breakpointUrlHostMatch => 'URL / 網域比對';

  @override
  String get breakpointValHint => '欄位值';

  @override
  String get breakpointValidateExpr => '校驗運算式';

  @override
  String get breakpointValidating => '校驗中…';

  @override
  String breakpointWaitingCount(int count) {
    return '共 $count 條等待處置';
  }

  @override
  String get captureListAddManageDesktop => '新增或管理桌面端';

  @override
  String get captureListAddNote => '新增備註';

  @override
  String get captureListAllMarkedRead => '目前清單已全部標為已閱';

  @override
  String get captureListAllMethods => '全部方法';

  @override
  String get captureListAppFilterTip => '分應用程式抓包篩選';

  @override
  String get captureListApplyFilterSort => '套用篩選與排序';

  @override
  String captureListArchiveFail(String err) {
    return '封存失敗：$err';
  }

  @override
  String captureListArchivedCount(String count) {
    return '已封存 $count 條工作階段到歷史記錄';
  }

  @override
  String get captureListBarDiff => '對比';

  @override
  String get captureListBarHighlight => '高光';

  @override
  String get captureListBarMarkRead => '標已閱';

  @override
  String get captureListBarSaveHistory => '存歷史';

  @override
  String captureListBatchDeleteMsg(int count) {
    return '確定刪除已選取的 $count 條抓包工作階段嗎？此操作無法復原。';
  }

  @override
  String get captureListBatchDeleteTitle => '批次刪除工作階段';

  @override
  String captureListBatchEditNoteTitle(int count) {
    return '批次編輯備註 ($count 條)';
  }

  @override
  String captureListBatchHighlightSub(int count) {
    return '將套用於已選取的 $count 條工作階段';
  }

  @override
  String get captureListBatchHighlightTitle => '批次設定高光';

  @override
  String get captureListBatteryBannerNormal =>
      '建議開啟「忽略電池最佳化」，防止切背景或熄屏時 VPN 被系統省電斷開';

  @override
  String get captureListBatteryBannerRestricted =>
      '系統已限制背景執行，請解除背景限制並開啟「忽略電池最佳化」';

  @override
  String captureListBpBannerPending(int count) {
    return '斷點掛起中（$count 條），點擊立即處理';
  }

  @override
  String get captureListBtnStartCapture => '開始抓包';

  @override
  String get captureListBtnStopCapture => '停止抓包';

  @override
  String get captureListByAppLabel => '按應用程式';

  @override
  String get captureListCaCertMgmt => 'CA 憑證管理';

  @override
  String get captureListCaseSensitive => '區分大小寫 Aa';

  @override
  String get captureListCertMgmtBtn => '憑證管理';

  @override
  String get captureListChipErr => '錯誤/4xx+';

  @override
  String get captureListChipHighlighted => '高光/備註';

  @override
  String get captureListChipIntercepted => '已攔截';

  @override
  String get captureListClearListFail => '清空清單失敗，請確認本機核心已就緒';

  @override
  String captureListClearListMsg(int count) {
    return '確定清空目前全部已捕獲流量（共 $count 條）嗎？此操作無法復原。';
  }

  @override
  String get captureListClearListTitle => '清空目前流量清單';

  @override
  String get captureListClearSelHighlight => '清除所選高光';

  @override
  String get captureListCollabDesktopBtn => '協同桌面端';

  @override
  String get captureListCollabDisconnected => '協同連線已中斷';

  @override
  String get captureListCollabExplain =>
      '協同模式下，手機流量經本機 TUN 攜帶真實應用程式套件名直達桌面端 qing；即使電腦端目前未開抓包，點擊「開始抓包」也會自動通知桌面端開啟。';

  @override
  String get captureListCollabForwardErr => '協同轉發異常（待恢復）';

  @override
  String get captureListCollabForwarding => '正在協同轉發至桌面端';

  @override
  String get captureListCollabHealthy => '桌面端連線正常 · 背景自動守護中';

  @override
  String get captureListCollabNotConfigured => '尚未設定協同 / 外部代理位址';

  @override
  String get captureListCollabReady => '協同模式就緒';

  @override
  String get captureListCollabReconnecting => '正在自動重連桌面端…';

  @override
  String get captureListCollabRestored => '已恢復與桌面端協同抓包';

  @override
  String get captureListCollabStopped => '桌面端抓包已關閉';

  @override
  String get captureListCollabTokenInvalid => '協同連線需要更新';

  @override
  String get captureListComboSub => '支援多維組合過濾與同步桌面端儲存篩選';

  @override
  String get captureListComboTitle => '組合篩選與排序';

  @override
  String get captureListCopiedFullUrl => '已複製完整 URL';

  @override
  String get captureListCopyFullUrl => '複製完整 URL';

  @override
  String get captureListDeepSearchHint => '例如 token、userId、^https://api\\.';

  @override
  String get captureListDeepSearchLabel => '搜尋關鍵字 / 正規 / 萬用字元';

  @override
  String get captureListDeepSearchSub => '支援深度檢索請求/回應標頭與內文、正規與排除比對';

  @override
  String captureListDeepSearchSummary(
    String field,
    String neg,
    int count,
    String trunc,
  ) {
    return '全文檢索：$field$neg · 命中 $count 條$trunc';
  }

  @override
  String get captureListDeepSearchTip => '核心全文搜尋（標頭/內文/正規）';

  @override
  String get captureListDeepSearchTitle => '核心全文搜尋';

  @override
  String get captureListDeepSearching => '正在核心深度檢索…';

  @override
  String captureListDeletedFlowsCount(int count) {
    return '已刪除 $count 條工作階段';
  }

  @override
  String get captureListDiffBaseSetTip => '已設為對比基準，長按另一條工作階段選擇「與對比基準 Diff」';

  @override
  String get captureListDiffMissing => '所選工作階段已不存在，無法對比';

  @override
  String get captureListDiffWithBase => '與對比基準 Diff';

  @override
  String get captureListEditNoteHint => '輸入備註內容，留空可清除備註';

  @override
  String get captureListEditNoteTitle => '編輯工作階段備註';

  @override
  String get captureListEditReplay => '編輯並重發 (Composer)';

  @override
  String get captureListEmptyIdleSub =>
      '支援免 Root 單體抓包、桌面端 qing 協同轉發，以及狀態列快捷圖塊一鍵啟停。';

  @override
  String get captureListEmptyIdleTitle => '點擊右下角「開始抓包」或下拉狀態列圖塊';

  @override
  String get captureListEmptyListeningSub =>
      '開啟任意瀏覽器或目標 App 發起請求即可即時顯示。\n若 HTTPS 無法解密，請先在「憑證」頁安裝根 CA。';

  @override
  String get captureListEmptyListeningTitle => '正在監聽流量，等待請求進入…';

  @override
  String get captureListEnterBatchMenu => '進入多選批次操作';

  @override
  String captureListErrCountBadge(int count) {
    return '$count 錯';
  }

  @override
  String captureListExportFailErr(String err) {
    return '匯出失敗：$err';
  }

  @override
  String get captureListExportFlowFail => '匯出 .flow 封存失敗';

  @override
  String get captureListExportFlowSub => '保留高光、備註、WS/SSE 中繼資料';

  @override
  String captureListExportFlowTitleCount(int count) {
    return '匯出 .flow 封存（$count 條）';
  }

  @override
  String get captureListExportHarFail => '匯出 HAR 失敗';

  @override
  String get captureListExportHarSub => '通用標準格式';

  @override
  String captureListExportHarTitleCount(int count) {
    return '匯出 HAR 1.2（$count 條）';
  }

  @override
  String get captureListExportSingleMenu => '匯出單條 HAR / .flow';

  @override
  String captureListExportedFlowShared(int count) {
    return '已匯出 $count 條 .flow 封存並拉起分享';
  }

  @override
  String captureListExportedHarShared(int count) {
    return '已匯出 $count 條工作階段 HAR 並拉起分享';
  }

  @override
  String get captureListExtForwarding => '正在轉發至外部代理';

  @override
  String get captureListExtHealthy => '外部代理轉發執行中（不探測目標線上狀態）';

  @override
  String get captureListExtProxyErr => '外部代理轉發異常';

  @override
  String get captureListExtReady => '外部代理就緒';

  @override
  String get captureListFieldAll => '全部欄位';

  @override
  String get captureListFieldRemark => '備註';

  @override
  String get captureListFieldReqBody => '請求內文';

  @override
  String get captureListFieldReqHeader => '請求標頭';

  @override
  String get captureListFieldRespBody => '回應內文';

  @override
  String get captureListFieldRespHeader => '回應標頭';

  @override
  String get captureListFieldUrl => 'URL / 路徑';

  @override
  String get captureListFilterExprHint =>
      '運算式：host:api method:POST status:>=400';

  @override
  String get captureListFilterSort => '篩選/排序';

  @override
  String captureListFilterSortCount(int count) {
    return '篩選/排序 ($count)';
  }

  @override
  String get captureListGenCodeMenu => '產生多語言程式碼 (cURL / Python / Go / JS)';

  @override
  String get captureListGoPairDesktop => '前往配對桌面端';

  @override
  String get captureListGoRePairBtn => '前往重新掃碼配對';

  @override
  String get captureListHighlightCleared => '已清除高光';

  @override
  String get captureListHighlightFail => '設定高光失敗';

  @override
  String captureListHighlightMarked(String label) {
    return '已標記為$label';
  }

  @override
  String get captureListKernelStartErr => '本機核心啟動異常';

  @override
  String captureListLastStartErr(String err) {
    return '上次啟動異常：$err';
  }

  @override
  String get captureListManageDesktopBtn => '管理桌面端';

  @override
  String get captureListMarkRead => '標記為已閱';

  @override
  String captureListMarkedReadCount(int count) {
    return '已將 $count 條工作階段標為已閱';
  }

  @override
  String get captureListMatchContains => '包含';

  @override
  String get captureListMatchRegex => '正規 .*';

  @override
  String get captureListMatchWildcard => '萬用字元 * ?';

  @override
  String get captureListMenuAutoHighlight => '自動高光規則';

  @override
  String get captureListMenuBatchSelect => '多選批次操作';

  @override
  String get captureListMenuClearList => '清空目前清單';

  @override
  String get captureListMenuComposer => 'REST 請求建構器';

  @override
  String get captureListMenuDomainTree => '切換為網域樹檢視';

  @override
  String get captureListMenuFlatList => '切換為平鋪清單';

  @override
  String get captureListMenuHighlightTitle => '高光標記';

  @override
  String get captureListMenuHistoryHar => '歷史記錄與 HAR';

  @override
  String get captureListMenuMarkAllRead => '目前清單全部標為已閱';

  @override
  String get captureListMenuPauseUi => '暫停清單重新整理';

  @override
  String get captureListMenuResumeUi => '恢復清單重新整理';

  @override
  String get captureListMethodLabel => '方法';

  @override
  String get captureListModeCollabFull => '協同桌面端模式';

  @override
  String get captureListModeCollabSub => '連線電腦端 qing 抓包工具（需先配對）';

  @override
  String captureListModeCollabTitle(String name) {
    return '協同 · $name';
  }

  @override
  String get captureListModeStandaloneFull => '單體抓包模式';

  @override
  String get captureListModeStandaloneSub => '手機本機獨立根 CA 解密，清單即時展示與分析';

  @override
  String get captureListModeStandaloneTitle => '單體抓包';

  @override
  String get captureListModeUnpaired => '未配對';

  @override
  String get captureListNegateMatch => '排除比對 !';

  @override
  String get captureListNewBreakpoint => '新增斷點';

  @override
  String get captureListNewGateway => '新增閘道';

  @override
  String get captureListNewRewrite => '新增重寫';

  @override
  String get captureListNewThrottle => '新增限速';

  @override
  String captureListNoMatchSub(int count) {
    return '目前共捕獲 $count 條工作階段，可嘗試清空搜尋詞或重設篩選條件。';
  }

  @override
  String get captureListNoMatchTitle => '沒有比對目前篩選條件的工作階段';

  @override
  String get captureListNoSavedFilters => '暫無已儲存條件';

  @override
  String get captureListNoteCleared => '已清除備註';

  @override
  String get captureListNoteSaved => '已儲存備註';

  @override
  String get captureListOverlayCloseTip => '關閉懸浮窗';

  @override
  String get captureListOverlayOpenTip => '開啟懸浮窗';

  @override
  String get captureListOverlayPermFirst => '請先授予懸浮窗權限';

  @override
  String captureListPairedDesktopsCount(int count) {
    return '已配對桌面端（$count）';
  }

  @override
  String captureListPausedBannerBuffered(int count, String overflow) {
    return '已暫停重新整理 · 已緩衝 $count 條$overflow';
  }

  @override
  String get captureListPausedBannerIdle => '清單即時重新整理已暫停（新流量仍在背景記錄）';

  @override
  String get captureListPausedOverflow => '（已達上限）';

  @override
  String get captureListPickModeTitle => '選擇執行模式與協同桌面端';

  @override
  String get captureListQuickRuleHeader => '快捷建立規則（自動預填 URL / 網域）';

  @override
  String get captureListReconnectWakeBtn => '一鍵重連 / 喚起桌面';

  @override
  String get captureListReconnectingShort => '正在重連…';

  @override
  String get captureListRefreshListErr => '流量清單重新整理失敗';

  @override
  String captureListReplayFail(String err) {
    return '重發失敗：$err';
  }

  @override
  String get captureListReplayNow => '一鍵重發此請求';

  @override
  String captureListReplayOk(int code) {
    return '重發成功 ($code)';
  }

  @override
  String get captureListRerefresh => '重新整理';

  @override
  String get captureListReset => '重設';

  @override
  String get captureListResetAllFilters => '重設全部篩選';

  @override
  String get captureListRestartKernel => '重新啟動核心';

  @override
  String get captureListResume => '恢復';

  @override
  String get captureListRunDeepSearch => '立即全文檢索';

  @override
  String get captureListSavedFilterNameHint => '輸入名稱儲存目前搜尋詞/運算式';

  @override
  String get captureListSavedFilterNeedBoth => '請先填寫名稱和頂部搜尋關鍵字';

  @override
  String get captureListSavedFiltersTitle => '已儲存篩選條件（/api/listui）';

  @override
  String get captureListSearchHint => '搜尋 URL、網域、方法、狀態碼、備註或應用程式名…';

  @override
  String get captureListSearchMatchMode => '比對方式';

  @override
  String get captureListSearchNegateTag => ' · 排除';

  @override
  String get captureListSearchScope => '搜尋範圍';

  @override
  String get captureListSearchTruncTag => '（已截斷）';

  @override
  String get captureListSecContentType => '內容類型（多選）';

  @override
  String get captureListSecProtocol => '協定（多選）';

  @override
  String get captureListSecSort => '排序方式';

  @override
  String get captureListSecStatus => '狀態碼段（多選）';

  @override
  String captureListSelectedFlowsCount(int count) {
    return '已選 $count 條工作階段';
  }

  @override
  String get captureListSetDiffBase => '設為對比基準';

  @override
  String get captureListSingleDeleteMsg => '確定刪除該條抓包工作階段嗎？此操作無法復原。';

  @override
  String get captureListSingleDeleteTitle => '刪除此條工作階段';

  @override
  String get captureListSortDurDesc => '耗時降序';

  @override
  String get captureListSortSizeDesc => '大小降序';

  @override
  String get captureListSortStatusDesc => '狀態碼降序';

  @override
  String get captureListSortTimeAsc => '時間正序';

  @override
  String get captureListSortTimeDesc => '時間倒序';

  @override
  String get captureListStatusErr => '異常/錯誤';

  @override
  String get captureListSwitchFilterExprTip => '切換 Filter 運算式';

  @override
  String get captureListSwitchManageDesktop => '切換 / 管理桌面端';

  @override
  String get captureListSwitchNormalSearchTip => '切換回普通搜尋';

  @override
  String get captureListSwitchedFilterExpr =>
      '已切至 Filter 運算式模式（支援 host:/method:/status:/path:/type:/app:/-取反）';

  @override
  String get captureListSwitchedNormalSearch => '已切回普通關鍵字搜尋';

  @override
  String get captureListTypeBinary => '二進位/Proto';

  @override
  String get captureListTypeForm => '表單';

  @override
  String get captureListTypeImage => '圖片';

  @override
  String get captureListUnmarkRead => '取消已閱標記';

  @override
  String get captureSettingsAntiCache => '反快取 (Anti-Cache)';

  @override
  String get captureSettingsAntiCacheSub => '自動移除請求快取標頭，確保每次取得最新回應';

  @override
  String get captureSettingsAutoDecrypt => '自動解密 HTTPS (MITM)';

  @override
  String get captureSettingsAutoDecryptOnSub => '開啟後按已安裝根憑證即時解密 HTTPS 請求與回應';

  @override
  String get captureSettingsAutoRead => '檢視詳情後自動標已閱';

  @override
  String get captureSettingsAutoReadSub => '開啟任意流量詳情頁時自動將該工作階段標記為已閱';

  @override
  String get captureSettingsAutoSaveHistory => '自動儲存歷史記錄';

  @override
  String get captureSettingsAutoSaveHistorySub =>
      '單體抓包每 30 秒增量儲存，停止時自動封存（無痕時不落盤）';

  @override
  String get captureSettingsCoreNotReadyCollab =>
      '目前為協同模式，以下核心項僅作用於本機內嵌核心，啟動單體抓包後可即時調整。';

  @override
  String get captureSettingsCoreNotReadyLocal => '協定解析與工作階段項暫為唯讀，啟動單體抓包後可即時生效。';

  @override
  String get captureSettingsCoreNotReadyTitle => '本機核心尚未啟動';

  @override
  String get captureSettingsDataDirTitle => '資料儲存目錄';

  @override
  String captureSettingsDiskSummary(
    String total,
    String bodies,
    String history,
  ) {
    return '目前磁碟佔用：$total（內文 $bodies · 歷史 $history）';
  }

  @override
  String get captureSettingsH2 => '啟用 HTTP/2 協定支援';

  @override
  String get captureSettingsH2Sub => '支援 H2 多工與 WebSocket over H2';

  @override
  String get captureSettingsIncognito => '無痕隱私模式';

  @override
  String get captureSettingsIncognitoSub => '不落盤敏感歷史與內文快取';

  @override
  String get captureSettingsLimit10k => '1 萬條';

  @override
  String get captureSettingsLimit50k => '5 萬條';

  @override
  String get captureSettingsLimit5k => '5 千條';

  @override
  String get captureSettingsLimitUnlimited => '不限制';

  @override
  String get captureSettingsMaxFlows => '記憶體最大保留工作階段條數';

  @override
  String get captureSettingsMaxFlowsSub => '超過上限後自動滾動淘汰最早工作階段，降低高併發抓包時的記憶體佔用。';

  @override
  String get captureSettingsNeedCoreAdjust => '需本機核心就緒後可調整';

  @override
  String get captureSettingsNeedCoreSub => '需本機內嵌核心就緒後生效';

  @override
  String get captureSettingsOpenHistory => '開啟歷史記錄管理';

  @override
  String get captureSettingsOpenHistorySub => '檢視封存批次、搜尋、匯入匯出 HAR / .flow 與清理';

  @override
  String get captureSettingsRefreshTip => '重新整理核心設定';

  @override
  String captureSettingsRetentionSub(String label) {
    return '目前：$label · 星標批次豁免清理';
  }

  @override
  String get captureSettingsRetentionTitle => '歷史自動保留時間';

  @override
  String get captureSettingsSaveCfgFail => '儲存核心設定失敗，請確認本機核心已就緒';

  @override
  String get captureSettingsSaveHttpsFail => '儲存 HTTPS 自動解密開關失敗，請確認核心已就緒';

  @override
  String get captureSettingsSecBasic => '基礎抓包與閱讀';

  @override
  String get captureSettingsSecCacheSticky => '快取與工作階段黏性';

  @override
  String get captureSettingsSecHistory => '歷史記錄與儲存';

  @override
  String get captureSettingsSecMemory => '記憶體與工作階段保留';

  @override
  String get captureSettingsSecProto => '協定與 TLS 傳輸';

  @override
  String get captureSettingsSkipVerify => '忽略上游憑證校驗';

  @override
  String get captureSettingsSkipVerifySub => '放行上游自簽/測試憑證並在詳情告警';

  @override
  String get captureSettingsStickyAuth => '記住並自動攜帶 Authorization';

  @override
  String get captureSettingsStickyClearBtn => '清空記憶';

  @override
  String get captureSettingsStickyClearFail => '清空失敗';

  @override
  String get captureSettingsStickyCleared => '已清空 Sticky 記憶體';

  @override
  String get captureSettingsStickyCookie => '記住並自動攜帶 Cookie';

  @override
  String get captureSettingsStickyEntrySub => '檢視記憶狀態、設定生效網域或一鍵清空';

  @override
  String get captureSettingsStickyHosts => '生效網域（逗號分隔，留空不限制）';

  @override
  String get captureSettingsStickySaved => '已儲存工作階段黏性設定';

  @override
  String captureSettingsStickySub(int cookies, int auths) {
    return '目前記憶體記憶：$cookies 條 Cookie · $auths 個授權網域';
  }

  @override
  String get captureSettingsStickyTitle => 'Sticky Cookie / Auth（工作階段黏性）';

  @override
  String get captureSettingsStripAltSvc => '剝離 Alt-Svc 抑制 HTTP/3 升級';

  @override
  String get captureSettingsStripAltSvcSub =>
      '清除回應 Alt-Svc 標頭，避免用戶端升級 QUIC 逃逸抓包';

  @override
  String get captureSettingsTitle => '抓包與協定';

  @override
  String get captureSettingsTlsLegacy => '相容舊版 TLS 1.0 / 1.1';

  @override
  String get captureSettingsTlsLegacySub => '僅在除錯老舊伺服端交握失敗時開啟';

  @override
  String get certBadgeModule => '模組生效';

  @override
  String get certBadgeNotInstalled => '未安裝';

  @override
  String get certBadgeSystem => '系統生效';

  @override
  String get certBadgeUser => '僅使用者證';

  @override
  String certCleanAllStaleMsg(int count) {
    return '確定一鍵刪除全部 $count 張過期或無主失效憑證嗎？';
  }

  @override
  String get certCleanOrphanBtn => '清理無主憑證';

  @override
  String certCleanStaleDesc(int count) {
    return '即將清理以下 $count 張過期或無主舊證（本机目前 CA、已配對桌面端 CA 及第三方憑證將被保留）：';
  }

  @override
  String get certCleanStaleShortTitle => '清理失效憑證';

  @override
  String get certCleanStaleTitle => '清理過期與無主舊證';

  @override
  String get certConfirmClean => '確認清理';

  @override
  String get certCopiedSha256 => '已複製本機獨立 CA SHA-256 指紋';

  @override
  String certDeleteErr(String err) {
    return '刪除憑證失敗：$err';
  }

  @override
  String get certDeleteThisCert => '刪除此憑證';

  @override
  String get certDeleteTitle => '刪除憑證';

  @override
  String get certDeletedOne => '已刪除憑證';

  @override
  String get certDetailsSubHint => '檢視指紋或管理模組內全部憑證';

  @override
  String certDetailsSubMeta(String file, String date) {
    return '$file · 有效期至 $date';
  }

  @override
  String get certDetailsTitle => '本機憑證詳情與模組內共存憑證';

  @override
  String get certExpiredShort => '已過期';

  @override
  String certExpiresTag(String date, String tag) {
    return '有效期至 $date · $tag';
  }

  @override
  String get certExportP12Btn => '匯出 P12 憑證';

  @override
  String certExportP12Ex(String err) {
    return '匯出 P12 異常：$err';
  }

  @override
  String get certExportP12Fail => '匯出 P12 失敗，請確認核心已就緒';

  @override
  String certExportedDeskMsg(String name) {
    return '已匯出「$name」憑證，請在系統彈窗完成安裝';
  }

  @override
  String certExportedLocalMsg(String path) {
    return '已匯出本機憑證至 $path，請在系統彈窗中完成安裝';
  }

  @override
  String get certExportedP12 => '已匯出 qing-ca.p12 並拉起分享';

  @override
  String get certFlashModule => '刷入模組';

  @override
  String get certForceDeleteBtn => '強制刪除';

  @override
  String get certForceDeleteShort => '強制刪除在用憑證';

  @override
  String get certForceDeleteTitle => '高危操作：強制刪除在用根憑證';

  @override
  String certForceDeleteWarn(String cn, String file, String role) {
    return '警告：「$cn」($file) 是正在使用的$role。\n\n強制刪除後，對應模式的 HTTPS 解密會立即失效，需要重新安裝憑證。確定強制刪除嗎？';
  }

  @override
  String get certHotAppendModule => '熱追加到模組(共存)';

  @override
  String get certInstallDeskFail => '安裝桌面端憑證失敗';

  @override
  String certInstallFailErr(String err) {
    return '安裝失敗：$err';
  }

  @override
  String certInstalledDeskOk(String name) {
    return '「$name」憑證安裝成功';
  }

  @override
  String get certLocalAvailableTag => '獨立抓包可用';

  @override
  String get certLocalCaShort => '本機獨立憑證';

  @override
  String get certLocalCardDesc =>
      '本機獨立根 CA 專用於手機單體模式解密 HTTPS（已與桌面端憑證徹底解耦）。若使用憑證模組安裝，可與多台桌面端根 CA 無縫共存。';

  @override
  String get certLocalCardTitle => '手機本機獨立根 CA';

  @override
  String get certLocalDecoupledNote =>
      '手機獨立模式恆用本機專屬根 CA，與下方桌面端協同憑證彼此獨立共存、互不覆蓋。';

  @override
  String get certLocalExpiredWarn => '本機獨立根 CA 已過期，HTTPS 解密不可用，請重新產生並安裝憑證。';

  @override
  String get certLocalReady => '本機獨立憑證已就緒';

  @override
  String get certManualRebootHint => '請手動重啟裝置以啟用憑證模組';

  @override
  String get certModOpFail => '憑證模組操作失敗';

  @override
  String get certModOpOk => '憑證模組操作成功';

  @override
  String certModuleActiveVer(String ver) {
    return '憑證模組生效 ($ver)';
  }

  @override
  String certModuleCertsSec(int count) {
    return '模組內共存憑證（$count）';
  }

  @override
  String get certModuleNotMounted =>
      '偵測到憑證模組目錄已存在，但目前系統信任庫未掛載生效。請重啟裝置或點擊下方按鈕重新熱套用。';

  @override
  String get certModuleRebootHint => '憑證模組已刷入，重啟裝置後即可永久生效。';

  @override
  String get certNoRootDetected => '未偵測到 Root';

  @override
  String get certNoStale => '目前沒有可清理的過期或無主舊證';

  @override
  String get certNoSuHint => '提示：未偵測到 su 權限時請先在 Magisk/KernelSU/模擬器中授予 Root。';

  @override
  String certNormalDeleteMsg(String cn, String file, String role) {
    return '確定刪除憑證「$cn」($file · $role) 嗎？此操作將從模組與系統憑證目錄永久移除該檔案。';
  }

  @override
  String get certOneTapClean => '一鍵清理';

  @override
  String get certOpt1Desc =>
      '基於與桌面端一致的 qing-cert-magisk 憑證模組，支援同時共存手機獨立 CA 與多台桌面端根 CA；刷入重啟一次後，後續增刪憑證全部免重啟熱生效。';

  @override
  String certOpt1FlashBtn(String ver) {
    return '一鍵刷入憑證模組並內建本機 CA（$ver）';
  }

  @override
  String get certOpt1HotAddBtn => '免重啟熱追加本機 CA 到模組（不影響桌面端憑證）';

  @override
  String get certOpt1Title => '方案一：憑證模組（推薦 · 多憑證共存）';

  @override
  String get certOpt1UpgradeBtn => '升級憑證模組並追加本機 CA';

  @override
  String get certOpt2BtnNoSu => '嘗試 Root 注入（目前未偵測到 su）';

  @override
  String get certOpt2BtnReady => 'Root 一鍵注入本機系統憑證';

  @override
  String get certOpt2Desc =>
      '直接向系統憑證目錄注入本機獨立 CA（Android 14+ 自動採用 APEX tmpfs 疊加掛載，無需重啟即可生效；適合模擬器快速抓包）。';

  @override
  String get certOpt2Title => '方案二：Root 系統憑證直裝（免重啟暫時注入）';

  @override
  String get certOpt3Btn => '安裝本機使用者級憑證 (.crt)';

  @override
  String get certOpt3Desc =>
      '適用於瀏覽器與設定了信任使用者 CA 的除錯版 App。匯出本機獨立憑證至 Download 並拉起系統憑證安裝器。';

  @override
  String get certOpt3Title => '方案三：免 Root 使用者級憑證';

  @override
  String get certPairedDeskSec => '已配對桌面端憑證（多電腦共存）';

  @override
  String get certPairedDeskSub => '協同抓包時需信任對應電腦根 CA';

  @override
  String get certPermanentTag => '永久生效';

  @override
  String get certRebootBtn => '重啟';

  @override
  String get certRebootMsg => '確定立即重啟裝置以啟用已刷入的系統憑證模組嗎？';

  @override
  String get certRebootTitle => '立即重啟裝置';

  @override
  String get certRefreshStatusTip => '重新偵測憑證狀態';

  @override
  String get certRegenBtn => '重新產生';

  @override
  String certRegenFail(String err) {
    return '重新產生失敗：$err';
  }

  @override
  String get certRegenFullBtn => '重新產生根 CA';

  @override
  String get certRegenMsg =>
      '重新產生後，舊根 CA 會立即失效，您需要在系統/憑證模組中重新安裝新憑證才能繼續解密 HTTPS。確定繼續嗎？';

  @override
  String get certRegenOk => '已重新產生本機根 CA，請重新安裝憑證';

  @override
  String get certRegenTitle => '重新產生本機根 CA';

  @override
  String get certRoleExpired => '已過期憑證';

  @override
  String get certRoleLocal => '本機目前獨立根憑證';

  @override
  String certRolePairedDesk(String name) {
    return '已配對桌面端憑證（$name）';
  }

  @override
  String get certRoleStale => '無主舊證';

  @override
  String get certRoleThirdParty => '第三方憑證';

  @override
  String get certRootInstallFail => 'Root 安裝失敗';

  @override
  String get certRootSystemBtn => 'Root 系統直裝';

  @override
  String get certRowModuleHasLocal => '憑證模組（包含本機 CA）';

  @override
  String get certRowSystemVerified => '系統級 CA（SHA-256 核驗）';

  @override
  String get certRowUserCa => '使用者級 CA（部分 App 不可信）';

  @override
  String certSha256TapCopy(String sha) {
    return 'SHA-256（點擊複製）：$sha';
  }

  @override
  String certStaleBanner(int count) {
    return '發現 $count 張過期或無主失效憑證';
  }

  @override
  String certStaleItemMeta(String cn, String file, String date, String state) {
    return '$cn ($file) · 至 $date · $state';
  }

  @override
  String get certStaleOrphanTag => '無主/舊版遺留';

  @override
  String certSysFileLabel(String file) {
    return '本機系統憑證檔名：$file';
  }

  @override
  String get certSysInstallOk => '系統級憑證安裝成功';

  @override
  String get certSystemActiveVerified => '系統級憑證生效（SHA-256 已核驗）';

  @override
  String get certTitle => 'CA 憑證管理';

  @override
  String get certUserCertBtn => '使用者憑證';

  @override
  String get collabActiveTag => '目前啟用';

  @override
  String get collabAddTargetDesc =>
      '無需配對權杖。直接輸入 IP:連接埠（或掃碼/區域網路發現），自動識別 Qing 桌面端；若為其他支援 HTTP 代理的桌面抓包工具，將自動儲存為通用 HTTP 代理。';

  @override
  String get collabAddTargetTitle => '新增協同 / 外部代理';

  @override
  String get collabAddrHint => '例如 192.168.1.100:8888 或 192.168.1.10:9000';

  @override
  String get collabAddrLabel => '代理位址 (IP:連接埠)';

  @override
  String collabAppsSynced(String apps, String icons) {
    return '已同步應用程式資訊至桌面端（推送 $apps 應用程式 / $icons 圖示）';
  }

  @override
  String collabAppsUpToDate(String count) {
    return '桌面端應用程式與圖示已是最新（共 $count 項）';
  }

  @override
  String get collabBroadcastingHint => '正在區域網路廣播發現桌面端 qing…';

  @override
  String get collabCaActiveNote => ' · 該電腦根 CA 已在模組中生效';

  @override
  String get collabCaAutoAddedNote => ' · 已自動熱追加該電腦根 CA 至憑證模組（免重啟，與本機 CA 共存）';

  @override
  String get collabCaNeedInstallNote => ' · 請前往「憑證」頁安裝該桌面端根 CA 以解密 HTTPS';

  @override
  String get collabConnectBtn => '連線';

  @override
  String get collabConnectSaveBtn => '連線並儲存';

  @override
  String collabConnectedDeskMsg(String name, String hint, String cert) {
    return '已連線 Qing 桌面端：$name · $hint$cert';
  }

  @override
  String get collabCurrentActionsSec => '目前協同操作';

  @override
  String get collabCustomNameHint => '例如：公司桌上型 / 家裡筆電';

  @override
  String get collabCustomNameLabel => '自訂名稱（留空則恢復預設名）';

  @override
  String get collabCustomNameTip => '自訂名稱';

  @override
  String get collabCustomNameTitle => '自訂桌面端名稱';

  @override
  String collabDefaultNameInfo(String name) {
    return '桌面端預設名稱：$name';
  }

  @override
  String get collabDeskCapturing => '桌面端抓包監聽執行中';

  @override
  String get collabDeskStoppedHint => '桌面端目前未開抓包（點擊「開始抓包」將自動嘗試開啟）';

  @override
  String get collabDiscStateIdle => '已就緒(停抓中)';

  @override
  String get collabDiscStateRun => '抓包執行中';

  @override
  String get collabErrInvalidAddr => '請輸入有效的 IP:連接埠 或掃描 QR 碼';

  @override
  String get collabErrNeedPort => '請輸入完整代理位址（包含連接埠，例如 192.168.1.100:8888）';

  @override
  String get collabLanDiscoveryTitle => '區域網路 / 宿主機自動發現';

  @override
  String get collabNoLanFound => '暫未自動發現桌面端。請確認電腦端 qing 已啟動，或直接掃碼/手動輸入電腦 IP。';

  @override
  String get collabNoteNameHint => '例如：開發機 / 測試機（留空自動識別或使用 IP:連接埠）';

  @override
  String get collabNoteNameLabel => '備註名稱 (可選)';

  @override
  String collabOrigName(String name) {
    return '原名: $name';
  }

  @override
  String collabPushFail(String err) {
    return '推送失敗：$err';
  }

  @override
  String get collabRefreshLanTip => '重新整理區域網路發現';

  @override
  String get collabRemoveBtn => '移除';

  @override
  String get collabRemoveDesktopTip => '移除桌面端';

  @override
  String collabRemoveErr(String err) {
    return '移除失敗：$err';
  }

  @override
  String collabRemoveMsg(String name, String addr) {
    return '確定移除「$name」($addr) 嗎？';
  }

  @override
  String get collabRemoveTitle => '移除已配對桌面端';

  @override
  String collabRemovedFail(String name) {
    return '移除「$name」失敗，請重試';
  }

  @override
  String collabRemovedOk(String name) {
    return '已移除「$name」';
  }

  @override
  String get collabRenameFail => '修改名稱失敗';

  @override
  String get collabRescan => '重新掃描';

  @override
  String get collabRestoreDefault => '恢復預設';

  @override
  String get collabRestoredDefaultName => '已恢復預設名稱';

  @override
  String get collabResyncAppsSub => '已開啟自動按需增量同步與本機快取；點擊可強制全量重新整理';

  @override
  String collabResyncAppsTitle(String name) {
    return '重新同步應用程式與圖示至「$name」';
  }

  @override
  String collabSavedExtMsg(String name, String addr) {
    return '已儲存為通用外部代理：$name（$addr）· 可配合其他支援 HTTP 代理的桌面抓包工具使用，點擊「開始抓包」即可轉發流量';
  }

  @override
  String collabSavedExtToast(String name) {
    return '已儲存並切換至外部代理「$name」';
  }

  @override
  String collabSavedSwitchToast(String name) {
    return '已儲存並切換至「$name」';
  }

  @override
  String collabSavedTargetsCount(int count) {
    return '已儲存目標（$count）';
  }

  @override
  String get collabScanQrBtn => '掃描桌面端 QR 碼新增/連線';

  @override
  String get collabSearching => '搜尋中…';

  @override
  String get collabSwitchedCollab => '已切換至協同模式';

  @override
  String get collabSwitchedStandalone => '已切回單體抓包模式';

  @override
  String collabSwitchedTarget(String name) {
    return '已切換協同目標至「$name」';
  }

  @override
  String get collabTagExtProxy => '外部代理';

  @override
  String get collabTagQingDesktop => 'Qing 桌面端';

  @override
  String get collabTitle => '協同桌面端 qing';

  @override
  String get collabToggleCollabOff => '切換為「協同模式」';

  @override
  String get collabToggleCollabOn => '目前已設為「協同模式」（點擊切回單體）';

  @override
  String get collabToggleCollabSub => '協同模式下攔截與網路控制只走桌面端設定，切回單體自動使用手機本機規則';

  @override
  String get composerAddHeaders => '新增請求標頭';

  @override
  String get composerAddMultipart => '新增 Multipart 分片';

  @override
  String get composerApiKeyInHeader => '放入 Header';

  @override
  String get composerApiKeyInQuery => '放入 Query';

  @override
  String get composerApiKeyName => 'Key 名（如 X-API-Key）';

  @override
  String get composerApiKeyVal => 'Key 值';

  @override
  String get composerAuthNone => '無鑑權';

  @override
  String get composerAuthTab => '鑑權';

  @override
  String composerBatchDesc(int count) {
    return '連續傳送目前請求 $count 次，統計成功率與平均耗時。';
  }

  @override
  String composerBatchDone(int ok, int total, int avg) {
    return '批次傳送完成：$ok/$total 成功 · 平均 ${avg}ms';
  }

  @override
  String composerBatchTimes(int count) {
    return '$count 次';
  }

  @override
  String get composerBatchTitle => '批次傳送請求';

  @override
  String get composerBearerHint => 'Token (supports token var)';

  @override
  String get composerBodyInputHint => '輸入請求內文內容…';

  @override
  String get composerBodyTab => '內文';

  @override
  String get composerBuiltinDynVars => '內建動態變數';

  @override
  String get composerCancelled => '已取消';

  @override
  String get composerClearCookiesMsg => '確定清空全部已儲存的 REST Cookie 嗎？';

  @override
  String get composerClearCookiesTitle => '清空 Cookie Jar';

  @override
  String get composerClearHistory => '清空歷史';

  @override
  String get composerColFallback => '集合';

  @override
  String get composerColHistorySub => '資料直連核心 /api/rest 持久化儲存';

  @override
  String get composerColHistoryTitle => '集合與歷史';

  @override
  String get composerCookieJarSub => 'REST 引擎自動攜帶與更新的 Cookie';

  @override
  String get composerCreateBtn => '建立';

  @override
  String composerCurrentEnv(String name) {
    return '目前環境：$name';
  }

  @override
  String get composerDefaultColName => '預設集合';

  @override
  String get composerEmptyRespBody => '<空回應內文>';

  @override
  String get composerEnvNameLabel => '環境名（如 測試/生產）';

  @override
  String get composerEnvSub => '點擊切換目前啟用環境';

  @override
  String get composerEnvTip => '環境變數';

  @override
  String get composerEnvTitle => '環境變數（var）';

  @override
  String get composerFavoriteFallback => '收藏請求';

  @override
  String get composerFileTag => '檔案';

  @override
  String composerHeadersTab(int count) {
    return '標頭($count)';
  }

  @override
  String get composerImportColOk => '匯入集合成功';

  @override
  String get composerImportColTip => '匯入 Postman / OpenAPI / Qing 集合';

  @override
  String get composerImportCurlTitle => '匯入 cURL 命令';

  @override
  String get composerImportedCurl => '已匯入 cURL';

  @override
  String get composerInitVarKey => '初始變數名';

  @override
  String get composerInitVarVal => '初始變數值';

  @override
  String get composerJsonSyntaxErr => 'JSON 語法有誤';

  @override
  String get composerLegacyMigrated => '舊版遷移收藏';

  @override
  String get composerMenuBatchN => '批次傳送 N 次';

  @override
  String get composerNeedUrl => '請先輸入請求 URL';

  @override
  String get composerNewEnvBtn => '新增環境';

  @override
  String get composerNewEnvTitle => '新增環境變數集合';

  @override
  String get composerNoBinPicked => '未選取二進位檔案';

  @override
  String get composerNoBodySent => '目前請求不傳送 Body';

  @override
  String get composerNoColsSub => '點擊右上角書籤圖示儲存目前請求，或匯入 Postman/OpenAPI 檔案。';

  @override
  String get composerNoColsTitle => '暫無請求集合';

  @override
  String get composerNoCookiesSub => '傳送帶 Set-Cookie 回應的請求後會自動記錄。';

  @override
  String get composerNoCookiesTitle => '暫無 Cookie';

  @override
  String get composerNoExtraAuth => '目前未啟用額外鑑權標頭';

  @override
  String get composerNoFilePicked => '未選取檔案';

  @override
  String get composerNoHistSub => '傳送請求後會自動寫入核心歷史。';

  @override
  String get composerNoHistTitle => '暫無傳送歷史';

  @override
  String get composerNoSetCookie => '無 Set-Cookie 回應標頭';

  @override
  String get composerNone => '無';

  @override
  String composerParamsTab(int count) {
    return '參數($count)';
  }

  @override
  String get composerParseFill => '解析填充';

  @override
  String get composerPassword => '密碼';

  @override
  String get composerReqFailed => '請求失敗';

  @override
  String get composerReqNameLabel => '請求名稱';

  @override
  String get composerRespBodyTab => '回應內文';

  @override
  String composerRespHeadersTab(int count) {
    return '回應標頭($count)';
  }

  @override
  String get composerSaveCurrentTip => '儲存目前請求';

  @override
  String get composerSaveToColTitle => '儲存目前請求到集合';

  @override
  String composerSavedToCol(String name) {
    return '已儲存到集合「$name」';
  }

  @override
  String get composerStartSend => '開始傳送';

  @override
  String composerTabCols(int count) {
    return '集合 ($count)';
  }

  @override
  String composerTabHist(int count) {
    return '歷史 ($count)';
  }

  @override
  String get composerTitle => 'REST 建構器';

  @override
  String get composerUrlHint => 'https://api.example.com/v1 (supports var)';

  @override
  String get composerUsername => '使用者名稱';

  @override
  String composerVarCount(int count) {
    return '$count 個變數';
  }

  @override
  String get controllerCollabNeedDesktop => '請先在「協同」頁新增桌面端位址';

  @override
  String get controllerCollabNeedTarget => '請先在「協同」頁新增桌面端或自訂代理位址';

  @override
  String controllerCollabReconnectFailed(String err) {
    return '重連桌面端失敗：$err';
  }

  @override
  String get controllerCollabReconnectTitle => 'Qing 協同重連失敗';

  @override
  String get controllerCollabUnreachable => '無法連線桌面端或開啟桌面端抓包';

  @override
  String get controllerHistoryAutoSave => '自動儲存';

  @override
  String get controllerHistoryStopSave => '停止抓包';

  @override
  String controllerKernelInitFailed(String err) {
    return '初始化本機核心失敗：$err';
  }

  @override
  String get controllerKernelNotReadyLater => '本機抓包核心未就緒，請稍後重試';

  @override
  String get controllerKernelNotReadyRetry => '本機抓包核心未就緒，請點擊重試';

  @override
  String controllerRefreshFlowsFailed(String err) {
    return '重新整理流量清單失敗：$err';
  }

  @override
  String controllerStartErr(String err) {
    return '啟動抓包異常：$err';
  }

  @override
  String get controllerStartFailed => '啟動抓包失敗';

  @override
  String controllerStopFailed(String err) {
    return '停止抓包失敗：$err';
  }

  @override
  String get controllerSwitchDesktopFailed => '切換桌面端失敗';

  @override
  String controllerSyncBpErr(String err) {
    return '同步斷點失敗：$err';
  }

  @override
  String controllerSyncBpMerge(int count) {
    return '斷點 +$count 條';
  }

  @override
  String get controllerSyncBpReadErr => '讀取本機斷點設定失敗，已取消合併以免覆蓋現有規則';

  @override
  String controllerSyncBpReplace(int count) {
    return '斷點 $count 條(覆蓋)';
  }

  @override
  String controllerSyncDone(String summary) {
    return '已同步至本機：$summary';
  }

  @override
  String get controllerSyncEmpty => '未選取需要同步的規則模組';

  @override
  String controllerSyncFailed(String err) {
    return '同步失敗：$err';
  }

  @override
  String get controllerSyncFetchFailed => '無法拉取桌面端規則，請檢查網路連線';

  @override
  String controllerSyncGwErr(String err) {
    return '同步閘道失敗：$err';
  }

  @override
  String controllerSyncGwMerge(int count) {
    return '閘道 +$count 條';
  }

  @override
  String get controllerSyncGwReadErr => '讀取本機閘道設定失敗，已取消合併以免覆蓋現有規則';

  @override
  String controllerSyncGwReplace(int count) {
    return '閘道 $count 條(覆蓋)';
  }

  @override
  String get controllerSyncHlDone => '自動高光';

  @override
  String controllerSyncHlErr(String err) {
    return '同步自動高光失敗：$err';
  }

  @override
  String get controllerSyncNotCollab => '目前未連線到桌面端協同模式';

  @override
  String controllerSyncRewriteErr(String err) {
    return '同步重寫失敗：$err';
  }

  @override
  String get controllerSyncRewriteFolderErr => '儲存本機重寫資料夾設定失敗';

  @override
  String controllerSyncRewriteMerge(int count) {
    return '重寫 +$count 條';
  }

  @override
  String get controllerSyncRewriteReadErr => '讀取本機重寫規則失敗，已取消合併以免覆蓋現有規則';

  @override
  String controllerSyncRewriteReplace(int count) {
    return '重寫 $count 條(覆蓋)';
  }

  @override
  String get controllerSyncSslDone => 'SSL 代理策略';

  @override
  String controllerSyncSslErr(String err) {
    return '同步 SSL 代理失敗：$err';
  }

  @override
  String controllerSyncThErr(String err) {
    return '同步限速失敗：$err';
  }

  @override
  String controllerSyncThMerge(int count) {
    return '限速 +$count 條';
  }

  @override
  String get controllerSyncThReadErr => '讀取本機限速設定失敗，已取消合併以免覆蓋現有規則';

  @override
  String controllerSyncThReplace(int count) {
    return '限速 $count 條(覆蓋)';
  }

  @override
  String get controllerUnknownApp => '未知應用程式';

  @override
  String diagnosticsClipDiskLine(String total, String bodies, String history) {
    return '\n磁碟佔用：$total（內文 $bodies · 歷史 $history）';
  }

  @override
  String diagnosticsClipText(
    String mode,
    String core,
    String api,
    String proxy,
    String tun,
    int active,
    int total,
    String net,
    String overlay,
    int bp,
    String disk,
  ) {
    return '執行模式：$mode\n核心執行：$core\n本機 API：$api\n本機代理：$proxy\nTUN 狀態：$tun（活躍 $active / 累計 $total）\n底層網路：$net\n懸浮窗：$overlay · 掛起斷點：$bp$disk';
  }

  @override
  String get diagnosticsCopied => '已複製核心診斷資訊';

  @override
  String get diagnosticsCopyFullBtn => '複製完整診斷資訊';

  @override
  String get diagnosticsCopyTip => '複製診斷資訊';

  @override
  String get diagnosticsDiskBodies => '內文快取';

  @override
  String get diagnosticsDiskEmptyCoreOff => '本機核心未啟動，啟動後可檢視內文快取與歷史封存佔用。';

  @override
  String get diagnosticsDiskEmptyCoreOn => '暫未取得磁碟佔用統計，可點擊右上角重新整理重試。';

  @override
  String get diagnosticsDiskHistory => '歷史封存';

  @override
  String get diagnosticsDiskTotal => '總磁碟佔用';

  @override
  String get diagnosticsHeroReady => 'Qing 核心已就緒';

  @override
  String get diagnosticsHeroStopped => 'Qing 核心未啟動';

  @override
  String diagnosticsHeroTunOff(int count) {
    return 'TUN 目前未開啟 · 累計處理 $count 連線';
  }

  @override
  String diagnosticsHeroTunOn(int count) {
    return 'TUN 轉發執行中 · 活躍 $count 連線';
  }

  @override
  String get diagnosticsLblConns => '連線統計';

  @override
  String get diagnosticsLblCore => '核心狀態';

  @override
  String get diagnosticsLblLocalApi => '本機 API';

  @override
  String get diagnosticsLblLocalProxy => '本機代理';

  @override
  String get diagnosticsLblMode => '執行模式';

  @override
  String get diagnosticsLblNet => '底層網路';

  @override
  String get diagnosticsLblOverlay => '系統懸浮窗';

  @override
  String get diagnosticsLblPendingBp => '掛起斷點';

  @override
  String get diagnosticsLblTun => 'TUN 狀態';

  @override
  String get diagnosticsModeCollabShort => '協同';

  @override
  String get diagnosticsModeLocalShort => '單體';

  @override
  String get diagnosticsRefreshTip => '重新整理狀態';

  @override
  String get diagnosticsSecDisk => '磁碟與快取佔用';

  @override
  String get diagnosticsSecMetrics => '執行指標明細';

  @override
  String get diagnosticsTitle => '核心狀態與診斷';

  @override
  String get diagnosticsValCollab => '協同模式';

  @override
  String diagnosticsValCollabAddr(String addr) {
    return '協同模式 ($addr)';
  }

  @override
  String diagnosticsValConns(int active, int total) {
    return '活躍 $active / 累計 $total';
  }

  @override
  String get diagnosticsValDetecting => '偵測中';

  @override
  String get diagnosticsValLocal => '本機單體模式';

  @override
  String get diagnosticsValOverlayOff => '已關閉';

  @override
  String get diagnosticsValOverlayOn => '顯示中';

  @override
  String diagnosticsValPendingBp(int count) {
    return '$count 條';
  }

  @override
  String get dnsEmptySub => '僅支援標準 DNS 或 DoH 二進位查詢/回應。';

  @override
  String get dnsEmptyTitle => '暫無可解析的 DNS 報文';

  @override
  String get dnsSecDetail => 'DNS 解析詳情';

  @override
  String get dnsSecRawJson => '原始 JSON';

  @override
  String get filterUnnamed => '未命名篩選';

  @override
  String get flowDetailAttrApp => '應用程式';

  @override
  String get flowDetailAttrClientAddr => '用戶端位址';

  @override
  String get flowDetailAttrConnStream => '連線 / 流 ID';

  @override
  String get flowDetailAttrDuration => '總耗時';

  @override
  String get flowDetailAttrError => '錯誤資訊';

  @override
  String flowDetailAttrFailed(String err) {
    return '失敗: $err';
  }

  @override
  String get flowDetailAttrGateway => '閘道處置';

  @override
  String get flowDetailAttrInProgress => '進行中';

  @override
  String get flowDetailAttrMethod => '請求方法';

  @override
  String get flowDetailAttrProtocol => '協定';

  @override
  String get flowDetailAttrReplayed => '重發請求';

  @override
  String get flowDetailAttrReqSize => '請求大小';

  @override
  String get flowDetailAttrReqType => '請求類型';

  @override
  String get flowDetailAttrRespSize => '回應大小';

  @override
  String get flowDetailAttrRespType => '回應類型';

  @override
  String get flowDetailAttrServerAddr => '伺服器位址';

  @override
  String flowDetailAttrSizeBreakdown(String total, String hdr, String body) {
    return '$total (標頭 $hdr + 內文 $body)';
  }

  @override
  String get flowDetailAttrSource => '來源標記';

  @override
  String get flowDetailAttrStatus => '狀態碼';

  @override
  String get flowDetailAttrTime => '發起時間';

  @override
  String get flowDetailAttrTotalSize => '傳輸總量';

  @override
  String get flowDetailBinB64Invalid => '二進位 Base64 資料無效或已截斷，無法產生 Hex 檢視';

  @override
  String flowDetailBinInvalidTextHint(int len) {
    return '二進位內文（Base64 資料無效或已截斷，長度 $len），無法按文字解碼。';
  }

  @override
  String flowDetailBinNoTextHint(int len, String imgHint) {
    return '二進位內文（共 $len B），無純文字表示。\n請切換至「Hex」$imgHint檢視查看，或點擊右上角「複製」取得 Base64 原文。';
  }

  @override
  String flowDetailBinaryBodyHint(String size, int len, String tab) {
    return '<二進位內文 · $size · Base64 長度 $len，請切換至「$tab」頁籤以 Hex 或圖片方式檢視>';
  }

  @override
  String get flowDetailBodyTruncatedHint => '目前內文較大，已按輕量模式截斷預覽。';

  @override
  String get flowDetailCopiedBase64 => '已複製 Base64 內文';

  @override
  String get flowDetailCopiedBody => '已複製內文';

  @override
  String get flowDetailCopiedCookie => '已複製 Cookie';

  @override
  String get flowDetailCopiedCurl => '已複製 cURL 命令';

  @override
  String get flowDetailCopiedFormField => '已複製表單欄位';

  @override
  String get flowDetailCopiedHex => '已複製 Hex 內文';

  @override
  String get flowDetailCopiedJson => '已複製 JSON';

  @override
  String get flowDetailCopiedRawReq => '已複製原始請求';

  @override
  String get flowDetailCopiedRawResp => '已複製原始回應';

  @override
  String get flowDetailDecodeErrEmpty => '解碼失敗或無資料';

  @override
  String flowDetailDecodeResultTitle(String kind) {
    return '$kind 解碼結果';
  }

  @override
  String get flowDetailDiffBaseSetTip => '已設為對比基準，請在另一條工作階段選擇「與基準對比」';

  @override
  String get flowDetailEditReplayTip => '編輯並重發';

  @override
  String get flowDetailEmbeddedJson => '內嵌 JSON';

  @override
  String get flowDetailEmbeddedJsonSub => '內嵌 JSON 格式化預覽';

  @override
  String get flowDetailExportFlowOnlyLive => '匯出 .flow 失敗（僅支援即時庫或歷史批次工作階段）';

  @override
  String get flowDetailExportHarOnlyLive => '匯出 HAR 失敗（僅支援匯出即時庫或歷史批次中的工作階段）';

  @override
  String get flowDetailExportedFlowShare => '已匯出 .flow 並呼叫系統分享';

  @override
  String get flowDetailExportedHarShare => '已匯出 HAR 並呼叫系統分享';

  @override
  String get flowDetailFieldDefault => '欄位';

  @override
  String get flowDetailFmtJsonTip => '格式化檢視 JSON';

  @override
  String flowDetailFormFieldTitle(String name) {
    return '表單欄位「$name」';
  }

  @override
  String flowDetailHexTruncated(int len) {
    return '…（共 $len 位元組，僅顯示前 4KB）';
  }

  @override
  String get flowDetailHighlightSub => '高光顏色將同步到清單與桌面端規則體系';

  @override
  String get flowDetailHighlightTitle => '設定工作階段高光';

  @override
  String get flowDetailHitBreakpoint => '斷點';

  @override
  String flowDetailHitCount(int count) {
    return '命中 $count 次';
  }

  @override
  String get flowDetailHitGate => '閘道';

  @override
  String get flowDetailHitMapLocal => '本機對應';

  @override
  String get flowDetailHitMirror => '鏡像';

  @override
  String get flowDetailHitRewrite => '重寫';

  @override
  String get flowDetailHitScript => '指令碼';

  @override
  String get flowDetailImageB64Invalid => '圖片 Base64 資料無效或已截斷，無法解碼展示';

  @override
  String get flowDetailImageDecodeFail => '圖片解碼失敗';

  @override
  String flowDetailImageMetaHint(String ct, String size) {
    return '$ct$size（點擊圖片可放大縮放）';
  }

  @override
  String get flowDetailImagePreview => '圖片預覽';

  @override
  String flowDetailJwtExpSub(String state, String time) {
    return '$state · 過期時間 $time';
  }

  @override
  String get flowDetailJwtExpired => '已過期';

  @override
  String get flowDetailJwtNoExp => '無 exp 過期欄位';

  @override
  String get flowDetailJwtResultTitle => 'JWT 解碼結果';

  @override
  String get flowDetailJwtValid => '有效';

  @override
  String flowDetailLoadDetailErr(String err) {
    return '載入詳情失敗：$err';
  }

  @override
  String get flowDetailLoadFullBody => '載入完整內文';

  @override
  String get flowDetailLoadFullBodyFail => '拉取完整解碼內文失敗（可能內文未落盤或已被清理）';

  @override
  String get flowDetailMenuCodeGen21 => '產生程式碼（21 種語言）';

  @override
  String get flowDetailMenuCopyCurl => '複製 cURL 命令';

  @override
  String get flowDetailMenuExportFlow => '匯出單條 .flow 封存';

  @override
  String get flowDetailMenuExportHar => '匯出單條 HAR 分享';

  @override
  String get flowDetailMenuHighlight => '高光標色';

  @override
  String get flowDetailMenuJwt => '偵測並解碼 JWT';

  @override
  String get flowDetailMenuNewBp => '以此建立斷點規則';

  @override
  String get flowDetailMenuNewGw => '以此建立閘道規則';

  @override
  String get flowDetailMenuNewRw => '以此建立重寫規則';

  @override
  String get flowDetailMenuNewTh => '以此建立限速規則';

  @override
  String get flowDetailModeAutoJson => '自動/JSON';

  @override
  String get flowDetailModeJsonTree => 'JSON 樹';

  @override
  String get flowDetailModeText => '純文字';

  @override
  String get flowDetailMsgPackErr => '無法按 MessagePack 解碼';

  @override
  String get flowDetailMultipartErr => '無法解析 Multipart 分片內容';

  @override
  String flowDetailMultipartFile(String name) {
    return '檔案: $name';
  }

  @override
  String get flowDetailNoBody => '無內文內容';

  @override
  String get flowDetailNoJwtFound => '目前工作階段標頭或內文中未偵測到 JWT';

  @override
  String get flowDetailNone => '無';

  @override
  String get flowDetailNoteHint => '輸入備註，留空可清除';

  @override
  String get flowDetailNoteTitle => '工作階段備註';

  @override
  String get flowDetailOrImageView => '或「圖片」';

  @override
  String get flowDetailProtoCfgHint => 'JSON 格式的 /api/proto/config 設定';

  @override
  String get flowDetailProtoCfgSaved => '已儲存 .proto Schema 設定';

  @override
  String get flowDetailProtoCfgTitle => '管理 .proto Schema 設定';

  @override
  String get flowDetailQueryLabel => 'Query 參數';

  @override
  String get flowDetailRawReqTitle => '原始請求報文';

  @override
  String get flowDetailRawRespTitle => '原始回應報文';

  @override
  String flowDetailReplayOkDetail(int code, int ms) {
    return '重發成功：$code · ${ms}ms';
  }

  @override
  String get flowDetailReplayTip => '一鍵重發';

  @override
  String get flowDetailSecAttrs => '基礎屬性';

  @override
  String flowDetailSecEarlyHints(int count) {
    return '早期提示 Early Hints ($count)';
  }

  @override
  String flowDetailSecForm(int count) {
    return 'Form 表單解析 ($count)';
  }

  @override
  String flowDetailSecHits(int count) {
    return '攔截器命中 ($count)';
  }

  @override
  String flowDetailSecNotes(int count) {
    return '主控台提示 ($count)';
  }

  @override
  String flowDetailSecQuery(int count) {
    return 'Query 參數 ($count)';
  }

  @override
  String flowDetailSecReqBody(String size) {
    return '請求內文 ($size)';
  }

  @override
  String flowDetailSecReqHeaders(int count) {
    return '請求標頭 ($count)';
  }

  @override
  String flowDetailSecReqTrailers(int count) {
    return '請求尾部 Trailers ($count)';
  }

  @override
  String flowDetailSecRespBody(String size) {
    return '回應內文 ($size)';
  }

  @override
  String flowDetailSecRespHeaders(int count) {
    return '回應標頭 ($count)';
  }

  @override
  String flowDetailSecRespTrailers(int count) {
    return '回應尾部 Trailers ($count)';
  }

  @override
  String get flowDetailSecTiming => '耗時分布';

  @override
  String get flowDetailSecTls => 'TLS 與伺服端憑證';

  @override
  String get flowDetailStatDuration => '耗時';

  @override
  String get flowDetailSummaryFallback => '找不到完整詳情，目前基於摘要展示';

  @override
  String get flowDetailTabOverview => '總覽';

  @override
  String get flowDetailTabRaw => '原始';

  @override
  String get flowDetailTabRequest => '請求';

  @override
  String get flowDetailTabResponse => '回應';

  @override
  String get flowDetailTabSse => '事件(SSE)';

  @override
  String get flowDetailTabWs => '訊息(WS)';

  @override
  String flowDetailTimeRecv(int ms) {
    return '接收回應 ${ms}ms';
  }

  @override
  String flowDetailTimeSend(int ms) {
    return '請求傳送 ${ms}ms';
  }

  @override
  String flowDetailTimeWait(int ms) {
    return '等待首包 ${ms}ms';
  }

  @override
  String get flowDetailTlsCipher => '加密套件';

  @override
  String get flowDetailTlsCn => '網站憑證 CN';

  @override
  String get flowDetailTlsCopyLabel => 'TLS 資訊';

  @override
  String get flowDetailTlsHandshakeErr => '交握錯誤';

  @override
  String get flowDetailTlsIssuer => '頒發機構';

  @override
  String get flowDetailTlsNotAfter => '有效期至';

  @override
  String get flowDetailTlsVersion => 'TLS 版本';

  @override
  String get flowDetailTlsWarning => '憑證提示';

  @override
  String get flowDetailUnknownSize => '未知大小';

  @override
  String get flowDetailView => '檢視';

  @override
  String flowDiffBinaryPlaceholder(String size) {
    return '[二進位內容 · 約 $size]';
  }

  @override
  String get flowDiffDisableJsonFmt => '關閉 JSON 格式化';

  @override
  String get flowDiffEnableJsonFmt => '開啟 JSON 格式化';

  @override
  String get flowDiffHeadOverview => 'URL / 方法 / 狀態 / 耗時 / 大小';

  @override
  String get flowDiffHeadReqBody => '請求內文對比';

  @override
  String get flowDiffHeadReqHeaders => '請求標頭對比';

  @override
  String get flowDiffHeadRespBody => '回應內文對比';

  @override
  String get flowDiffHeadRespHeaders => '回應標頭對比';

  @override
  String flowDiffLoadErr(String err) {
    return '載入工作階段詳情失敗：$err';
  }

  @override
  String flowDiffMissingFullBanner(String side) {
    return '$side完整詳情未找到，目前基於摘要展示。';
  }

  @override
  String get flowDiffOnlyChanges => '僅看差異行';

  @override
  String get flowDiffShowAllLines => '顯示全部行';

  @override
  String get flowDiffSideA => 'A 基準';

  @override
  String get flowDiffSideB => 'B 對比';

  @override
  String get flowDiffSideBoth => '兩側';

  @override
  String get flowDiffSummaryOnlyPlaceholder => '[摘要態未載入內文 · 請在詳情頁載入完整內文後對比]';

  @override
  String get flowDiffSwapTip => '交換 A/B';

  @override
  String get flowDiffTabOverview => '總覽';

  @override
  String get flowDiffTabReqBody => '請求內文';

  @override
  String get flowDiffTabReqHeaders => '請求標頭';

  @override
  String get flowDiffTabRespBody => '回應內文';

  @override
  String get flowDiffTabRespHeaders => '回應標頭';

  @override
  String get flowDiffTitle => '工作階段對比 (Diff)';

  @override
  String get gatewayActAllow => '僅允許';

  @override
  String get gatewayActBlockIn => '屏蔽(入)';

  @override
  String get gatewayActBlockOut => '屏蔽(出)';

  @override
  String get gatewayActBlockShort => '屏蔽';

  @override
  String get gatewayActBypass => '繞行(不抓包)';

  @override
  String get gatewayActSuspendIn => '掛起(入)';

  @override
  String get gatewayActSuspendOut => '掛起(出)';

  @override
  String get gatewayActionPolicyLabel => '動作策略';

  @override
  String get gatewayAddTarget => '新增比對項';

  @override
  String get gatewayBarMove => '移動';

  @override
  String gatewayBatchDeleteMsg(int count) {
    return '確定刪除已選取的 $count 條閘道規則嗎？此操作無法復原。';
  }

  @override
  String get gatewayBatchDeleteTitle => '批次刪除閘道規則';

  @override
  String gatewayDefaultNamePrefix(String host) {
    return '閘道 $host';
  }

  @override
  String get gatewayDeleteFolderTip => '刪除資料夾';

  @override
  String gatewayDeleteMsg(String title) {
    return '確定刪除閘道規則「$title」嗎？此操作無法復原。';
  }

  @override
  String get gatewayDeleteTitle => '刪除閘道規則';

  @override
  String gatewayDeletedCount(int count) {
    return '已刪除 $count 條閘道規則';
  }

  @override
  String get gatewayEditorEditTitle => '編輯閘道規則';

  @override
  String get gatewayEditorNewTitle => '新增閘道規則';

  @override
  String get gatewayEmptySub =>
      '支援 L4/L7 的「僅允許」「繞行」「屏蔽(出/入)」「掛起(出/入)」及網域、IP/CIDR、HTTP、WebSocket 比對。\n優先級：僅允許 > 繞行 > 屏蔽 > 掛起。';

  @override
  String get gatewayEmptyTitle => '暫無閘道規則';

  @override
  String get gatewayErrNeedRule => '請至少填寫一條網域、IP/CIDR 或 URL 比對項';

  @override
  String get gatewayExportFail => '匯出閘道規則失敗';

  @override
  String get gatewayExportedShare => '已匯出閘道規則並呼叫系統分享';

  @override
  String get gatewayFallbackName => '閘道';

  @override
  String gatewayFolderEnabledRatio(int enabled, int total) {
    return '$enabled / $total 條啟用';
  }

  @override
  String get gatewayFolderLabel => '資料夾';

  @override
  String get gatewayFoldersSub => '支援新增、整組啟停、排序、重新命名與刪除';

  @override
  String get gatewayFoldersTitle => '閘道資料夾管理';

  @override
  String gatewayImportedCount(String count) {
    return '已匯入 $count 條閘道規則';
  }

  @override
  String get gatewayLayerL4 => '網路層 L4';

  @override
  String get gatewayLayerL7 => '應用層 L7';

  @override
  String get gatewayLayerLabel => '作用層級';

  @override
  String gatewayLoadErrEx(String err) {
    return '讀取閘道設定異常：$err';
  }

  @override
  String get gatewayLoadErrLock => '無法從本機核心讀取閘道設定，已鎖定寫入以防覆蓋原有規則。';

  @override
  String get gatewayLoadFailTitle => '載入閘道設定失敗';

  @override
  String get gatewayMatchTypeLabel => '比對類型';

  @override
  String get gatewayMenuBatchManage => '多選批次管理';

  @override
  String get gatewayMenuDelete => '刪除規則';

  @override
  String get gatewayMenuEdit => '編輯規則';

  @override
  String get gatewayMenuExport => '匯出閘道設定';

  @override
  String get gatewayMenuFolders => '管理資料夾';

  @override
  String get gatewayMenuImport => '匯入閘道設定';

  @override
  String get gatewayMenuMoveDown => '下移優先級';

  @override
  String get gatewayMenuMoveFolder => '移動到資料夾';

  @override
  String get gatewayMenuMoveUp => '上移優先級';

  @override
  String gatewayMenuSuspendSec(int sec) {
    return '掛起逾時 (${sec}s)';
  }

  @override
  String gatewayMoveToFolderTitle(int count) {
    return '移動 $count 條閘道規則到資料夾';
  }

  @override
  String get gatewayMoveUpTip => '上移';

  @override
  String gatewayMovedTo(String dest) {
    return '已移動到「$dest」';
  }

  @override
  String get gatewayNewFolderLabel => '新增資料夾名稱';

  @override
  String get gatewayNoFolders => '暫無閘道資料夾。';

  @override
  String get gatewayNoMatchSub => '可嘗試清空搜尋詞或切換資料夾。';

  @override
  String get gatewayNoMatchTitle => '沒有比對的閘道規則';

  @override
  String get gatewayRenameFolderTitle => '重新命名資料夾';

  @override
  String get gatewayRenameTitle => '重新命名閘道規則';

  @override
  String get gatewayRootShort => '根目錄';

  @override
  String get gatewayRootUngrouped => '根目錄（未分組）';

  @override
  String get gatewayRuleNameLabel => '規則名稱';

  @override
  String get gatewaySaveBlocked => '閘道設定尚未成功載入，已禁止寫回以防覆蓋舊規則';

  @override
  String gatewaySaveErr(String err) {
    return '儲存閘道設定失敗：$err';
  }

  @override
  String get gatewaySaveRuleBtn => '儲存閘道規則';

  @override
  String get gatewaySearchHint => '搜尋閘道名稱、網域/IP/URL、動作或資料夾…';

  @override
  String gatewaySelectedCount(int count) {
    return '已選 $count 條閘道';
  }

  @override
  String get gatewayShowBlocked => '在抓包清單中顯示被屏蔽的流量';

  @override
  String get gatewayStateDisable => '停用';

  @override
  String get gatewayStateEnable => '啟用';

  @override
  String get gatewaySuspendDesc =>
      '命中「掛起(出/入)」規則時，不中斷連線並等待指定秒數以模擬網路逾時（預設 60 秒）。';

  @override
  String gatewaySuspendSaved(int sec) {
    return '已將閘道掛起時長設為 $sec 秒';
  }

  @override
  String get gatewaySuspendSecLabel => '掛起秒數';

  @override
  String get gatewaySuspendTitle => '閘道掛起逾時時長';

  @override
  String gatewayTargetsSec(int count) {
    return '比對目標清單（$count 項）';
  }

  @override
  String get gatewayTitle => '閘道控制';

  @override
  String gatewayToggledCount(String state, int count) {
    return '已$state $count 條閘道規則';
  }

  @override
  String get gatewayTypeDomain => '網域';

  @override
  String get gatewayUnitSec => '秒';

  @override
  String get gatewayWildcardHint => '萬用字元 * ?';

  @override
  String highlightClearColor(String label) {
    return '清空$label';
  }

  @override
  String get highlightColorBlue => '藍色';

  @override
  String get highlightColorCyan => '青色';

  @override
  String get highlightColorGreen => '綠色';

  @override
  String get highlightColorRed => '紅色';

  @override
  String get highlightColorStrike => '劃線';

  @override
  String get highlightColorYellow => '黃色';

  @override
  String get highlightDesc =>
      '按優先級順序比對（紅 > 黃 > 綠 > 藍 > 青 > 劃線），命中即停。四類條件之間為「與」，同一類內多選為「或」。儲存後自動回溯，不會覆蓋手動高光。';

  @override
  String get highlightLoadErrLock => '讀取自動高光規則失敗，已鎖定儲存以防覆蓋舊設定。';

  @override
  String get highlightLoadFailSub => '請確認本機抓包核心執行正常。';

  @override
  String get highlightLoadFailTitle => '載入自動高光失敗';

  @override
  String get highlightSaveApplyBtn => '儲存並套用';

  @override
  String get highlightSaveApplyTip => '儲存並回溯套用';

  @override
  String get highlightSavedApplied => '已儲存自動高光規則並回溯套用';

  @override
  String get highlightSecContentType => '回應類型 (Content-Type)';

  @override
  String get highlightSecInterceptor => '命中攔截器 (Interceptor)';

  @override
  String get highlightSecMethod => '請求方法 (Method)';

  @override
  String get highlightSecStatus => '狀態碼 (Status)';

  @override
  String get highlightTitle => '自動高光規則';

  @override
  String get highlightTypeAudio => '音訊';

  @override
  String get highlightTypeBinary => '二進位';

  @override
  String get highlightTypeFont => '字型';

  @override
  String get highlightTypeForm => '表單';

  @override
  String get highlightTypeImage => '圖片';

  @override
  String get highlightTypeText => '純文字';

  @override
  String get highlightTypeVideo => '影片';

  @override
  String get historyActionCleanup => '清理';

  @override
  String get historyActionExport => '匯出';

  @override
  String get historyActionImport => '匯入';

  @override
  String get historyActionSnapshot => '儲存快照';

  @override
  String get historyAutoSaveSub => '抓包每 30 秒增量儲存 · 停止時封存';

  @override
  String get historyAutoSaveTitle => '自動儲存歷史';

  @override
  String get historyBatchDeleteBtn => '批次刪除';

  @override
  String historyBatchDeleteMsg(int count) {
    return '確定永久刪除選取的 $count 個歷史批次嗎？此操作無法復原。';
  }

  @override
  String get historyBatchDeleteTitle => '批次刪除歷史批次';

  @override
  String historyBatchFallback(String id) {
    return '批次 $id';
  }

  @override
  String get historyBatchManageTip => '批次管理';

  @override
  String get historyBatchNameLabel => '批次名稱';

  @override
  String get historyChipErr => '4xx/錯';

  @override
  String get historyChipHl => '高光';

  @override
  String get historyCleanExpiredForever => '目前為永久保留，不會自動過期';

  @override
  String historyCleanExpiredSub(String label) {
    return '清理超過 $label的非星標批次';
  }

  @override
  String get historyCleanExpiredTitle => '立即清理過期批次';

  @override
  String get historyCleanFail => '清理失敗';

  @override
  String historyCleanedCount(int n) {
    return '已清理 $n 個過期批次';
  }

  @override
  String historyCleanupSub(int total, int star, String size) {
    return '目前共 $total 個批次（星標 $star 個）· 佔用 $size';
  }

  @override
  String get historyCleanupTitle => '清理與維護';

  @override
  String historyClearFail(String err) {
    return '清空失敗：$err';
  }

  @override
  String get historyClearSub => '預設保留星標批次（與桌面端一致），可按需切換為全部清空';

  @override
  String historyClearedAll(int removed) {
    return '已清空 $removed 個歷史批次';
  }

  @override
  String historyClearedKeepStar(int removed, int star) {
    return '已清理 $removed 個批次（已保留 $star 個星標）';
  }

  @override
  String get historyCollabNotice => '目前為協同模式 · 僅顯示手機本機歷史記錄。';

  @override
  String get historyCoreStoppedNotice => '本機核心尚未啟動，啟動抓包後即可檢視、儲存與管理歷史記錄。';

  @override
  String historyCountItems(int count) {
    return '$count 條';
  }

  @override
  String get historyDeepSearchTip => '核心深度全文搜尋（含標頭/內文）';

  @override
  String historyDeleteBatchMsg(String title, int count) {
    return '確定刪除歷史批次「$title」（共 $count 條工作階段）嗎？此操作無法復原。';
  }

  @override
  String get historyDeleteBatchTitle => '刪除歷史批次';

  @override
  String get historyDeleteFail => '刪除失敗';

  @override
  String get historyDeleteFlowMsg => '確定從目前歷史批次中刪除此條工作階段嗎？';

  @override
  String get historyDeleteFlowTitle => '刪除歷史工作階段';

  @override
  String get historyDeleteFromBatch => '從批次刪除';

  @override
  String get historyDeletedBatch => '已刪除歷史批次';

  @override
  String historyDeletedCount(int count) {
    return '已刪除 $count 個歷史批次';
  }

  @override
  String get historyEditRemarkTitle => '編輯備註';

  @override
  String get historyEmptyBatchesSub => '開啟自動儲存後每次抓包會自動封存，也可點擊上方「儲存快照」手動留檔。';

  @override
  String get historyEmptyBatchesTitle => '暫無歷史批次';

  @override
  String get historyExitSelectTip => '退出多選';

  @override
  String get historyExportArchiveTip => '匯出封存';

  @override
  String historyExportBatchNamed(String label) {
    return '匯出批次「$label」';
  }

  @override
  String get historyExportBatchTitle => '匯出歷史批次';

  @override
  String get historyExportCurrentTip => '匯出目前抓包清單';

  @override
  String get historyExportFlowEmpty => '匯出 .flow 封存失敗（清單為空或核心暫不可用）';

  @override
  String get historyExportHarEmpty => '匯出 HAR 失敗（清單為空或核心暫不可用）';

  @override
  String get historyExportShareFlow => '匯出並分享 .flow 封存';

  @override
  String get historyExportShareFlowSub => '保留高光、備註、WS/SSE 等 Qing 完整中繼資料';

  @override
  String get historyExportShareHar => '匯出並分享 HAR 1.2';

  @override
  String get historyExportShareHarSub => '通用標準格式，相容 Chrome DevTools / Charles';

  @override
  String get historyExportSheetSub => '支援標準 HAR 1.2 與桌面端 Qing 完整 .flow 封存';

  @override
  String get historyFilterFlowsHint => '篩選 URL、網域、狀態碼或備註…';

  @override
  String get historyFlowRemarkLabel => '歷史工作階段備註';

  @override
  String historyFlowSavedTo(String path) {
    return '.flow 已儲存至 $path';
  }

  @override
  String get historyFlowShared => '.flow 封存已儲存並拉起系統分享';

  @override
  String historyHarSavedTo(String path) {
    return 'HAR 已儲存至 $path';
  }

  @override
  String get historyHarShared => 'HAR 已儲存並拉起系統分享';

  @override
  String historyImportedSub(int count) {
    return '共 $count 條工作階段 · 點擊篩選瀏覽';
  }

  @override
  String historyImportedTitle(String name) {
    return '已匯入：$name';
  }

  @override
  String historyLoadMore(int loaded, int total) {
    return '載入更多（已載 $loaded/$total）';
  }

  @override
  String get historyLoading => '載入中…';

  @override
  String get historyMenuDeleteBatch => '刪除此批次';

  @override
  String get historyMenuExportBoth => '匯出 HAR / .flow';

  @override
  String get historyMenuRename => '重新命名';

  @override
  String get historyMetricBatches => '歷史批次';

  @override
  String get historyMetricDisk => '磁碟佔用';

  @override
  String get historyMetricFlows => '累計工作階段';

  @override
  String get historyNoFileSelected => '未選取檔案';

  @override
  String get historyNoFinishedFlows => '目前抓包清單沒有已完成的工作階段可儲存';

  @override
  String get historyNoFlowMatchSub => '請調整關鍵字或切換上方篩選標籤。';

  @override
  String get historyNoFlowMatchTitle => '沒有符合條件的工作階段';

  @override
  String get historyNoMatchBatchesSub => '請嘗試清空搜尋關鍵字或取消「星標」篩選。';

  @override
  String get historyNoMatchBatchesTitle => '沒有比對的批次';

  @override
  String historyParsedFile(String name, int count) {
    return '已解析 $name（共 $count 條工作階段）';
  }

  @override
  String get historyReadBatchFail => '讀取批次失敗';

  @override
  String historyReadFileFail(String err) {
    return '讀取檔案失敗：$err';
  }

  @override
  String get historyRefreshBatchesTip => '重新整理批次';

  @override
  String get historyRegrantStillNo => '仍未授予「所有檔案存取權限」';

  @override
  String get historyRegranted => '已重新授予所有檔案存取權限';

  @override
  String historyRemarkPrefix(String text) {
    return '備註：$text';
  }

  @override
  String get historyRenameFail => '重新命名失敗';

  @override
  String get historyRenameTitle => '重新命名歷史批次';

  @override
  String historyRenamedTo(String name) {
    return '已重新命名為「$name」';
  }

  @override
  String get historyRetentionTitle => '保留時間';

  @override
  String get historySaveFlowLocal => '儲存 .flow 到 Download/Qing';

  @override
  String get historySaveFlowLocalSub => '與桌面端 Qing 無損互導';

  @override
  String get historySaveHarLocal => '儲存 HAR 到 Download/Qing';

  @override
  String get historySaveHarLocalSub => '直接落盤到本機下載目錄';

  @override
  String historySaveShareFail(String err) {
    return '儲存/分享失敗：$err';
  }

  @override
  String historySaveSnapshotFail(String err) {
    return '儲存失敗：$err';
  }

  @override
  String historySavedSnapshot(String count) {
    return '已保存 $count 條工作階段到歷史記錄';
  }

  @override
  String get historySearchBatchHint => '搜尋批次名稱、來源或 ID…';

  @override
  String get historySearchEmptyWarn => '請先輸入搜尋關鍵字';

  @override
  String historySearchFail(String err) {
    return '搜尋失敗：$err';
  }

  @override
  String get historySecLocalBatches => '本機歷史批次';

  @override
  String get historyStarChip => '星標';

  @override
  String get historyStarTip => '標星置頂';

  @override
  String get historyStarUpdateFail => '更新星標失敗';

  @override
  String get historyStorageDirTap => '點擊檢視或切換目錄';

  @override
  String historyStorageDirTitle(String loc) {
    return '儲存目錄 · $loc';
  }

  @override
  String get historyStorageLostSub => '目前自訂目錄暫時無法讀寫，已保留原設定以免資料遺失。';

  @override
  String get historyStorageLostTitle => '儲存目錄存取權限已失效';

  @override
  String get historySwitchDefaultFail => '切回預設目錄失敗';

  @override
  String get historyTagAuto => '自動';

  @override
  String get historyTagCapture => '抓包';

  @override
  String get historyTagSnapshot => '快照';

  @override
  String get historyTitle => '歷史記錄';

  @override
  String get historyUnknownError => '未知錯誤';

  @override
  String get historyUnstarTip => '取消星標';

  @override
  String get historyStorageBtnAlreadyCurrent => '已是目前的目錄';

  @override
  String get historyStorageBtnMigrateApply => '遷移並套用';

  @override
  String get historyStorageBtnMigrating => '正在校驗與遷移…';

  @override
  String get historyStorageBtnOpeningPicker => '正在開啟系統選擇器…';

  @override
  String get historyStorageBtnPickFolder => '選擇資料夾';

  @override
  String get historyStorageBtnSwitchNoMigrate => '切回所選目錄（不遷移）';

  @override
  String get historyStorageChangeFolder => '更換資料夾';

  @override
  String get historyStorageClearAllBtn => '全部清空';

  @override
  String historyStorageClearAllMsg(int total) {
    return '確定永久清空全部 $total 個歷史批次嗎？此操作無法復原。';
  }

  @override
  String historyStorageClearKeepStarMsg(int del, int star) {
    return '將永久刪除 $del 個非星標批次，保留 $star 個星標批次。';
  }

  @override
  String get historyStorageClearTitle => '清空歷史記錄';

  @override
  String get historyStorageClearUnstarredBtn => '清理非星標';

  @override
  String get historyStorageConfirmSwitchBack => '確認切回';

  @override
  String get historyStorageCurrentBadge => '目前';

  @override
  String historyStorageCustomAppendedSub(String raw) {
    return '已自動附加 Qing 子目錄（原選：$raw）';
  }

  @override
  String get historyStorageCustomDays => '自訂天數';

  @override
  String get historyStorageCustomDaysHint => '輸入天數（0 = 永久保留）';

  @override
  String get historyStorageCustomNote => '非 Qing 目錄將自動建立 Qing 子目錄；需「所有檔案存取權限」。';

  @override
  String get historyStorageCustomPickerSub => '透過系統檔案管理器選擇本機資料夾';

  @override
  String get historyStorageCustomTitle => '自訂資料夾';

  @override
  String get historyStorageDirAppInternalLabel => '應用程式內部私有目錄（預設）';

  @override
  String get historyStorageDirCustom => '自訂目錄';

  @override
  String get historyStorageDirDefaultShort => '預設目錄';

  @override
  String get historyStorageDirExternalApp => '外部應用程式專屬目錄';

  @override
  String get historyStorageDirInternalDefault => '內部私有目錄（預設）';

  @override
  String get historyStorageDirUnusable => '無法使用所選資料夾';

  @override
  String get historyStorageErrDaysRange => '天數範圍須在 0~3650 之間';

  @override
  String get historyStorageErrInvalidDays => '請輸入有效天數（0~3650）';

  @override
  String get historyStorageExternalNote => '無需權限，可透過 USB / ADB 存取匯出。';

  @override
  String get historyStorageInternalNote => '無需額外權限，穩定性最佳，解除安裝後自動清除。';

  @override
  String historyStorageKeepDays(int days) {
    return '$days 天';
  }

  @override
  String get historyStorageKeepForever => '永久保留';

  @override
  String get historyStorageKeepForeverShort => '永久';

  @override
  String get historyStorageKeepStarredOption => '保留星標批次（推薦）';

  @override
  String get historyStorageMigrateDesc => '內文（bodies）與歷史記錄（history）將統一遷移到新目錄：';

  @override
  String get historyStorageMigrateFail => '遷移失敗，請檢查目錄是否可寫';

  @override
  String get historyStorageMigrateTitle => '遷移資料儲存目錄';

  @override
  String get historyStorageMigratedBackupKept => '已遷移至新目錄（舊目錄已保留作備份）';

  @override
  String get historyStorageMigratedCleaned => '已遷移至新目錄並清理舊資料';

  @override
  String get historyStorageMigratedPartialClean => '已遷移至新目錄（部分舊檔案暫未清理）';

  @override
  String get historyStorageNewDir => '新目錄';

  @override
  String get historyStorageNoAllFilesPick => '未授予「所有檔案存取權限」，無法選擇共享儲存目錄';

  @override
  String get historyStorageOldDir => '原目錄';

  @override
  String historyStoragePendingMove(String size) {
    return '待搬運：$size';
  }

  @override
  String get historyStoragePermAllFilesBody =>
      '受 Android 分區儲存限制，將歷史記錄與回應內文存放到 Documents / Download 等共享目錄需要「所有檔案存取權限」。\n\n授權後將自動開啟系統資料夾選擇器；如不需要共享目錄，也可隨時使用應用程式專屬目錄（零權限）。';

  @override
  String get historyStoragePermAllFilesTitle => '需要「所有檔案存取權限」';

  @override
  String get historyStoragePermGoGrant => '前往授權';

  @override
  String get historyStoragePermLostSub => '原共享目錄暫不可讀寫，設定已保留以免資料遺失。';

  @override
  String get historyStoragePermLostTitle => '「所有檔案存取權限」已失效';

  @override
  String get historyStoragePermNotNow => '暫不';

  @override
  String get historyStorageQuickPresets => '快捷預設';

  @override
  String get historyStorageRegrantBtn => '前往重新授權';

  @override
  String get historyStorageRemoveOldSub =>
      '預設關閉以保留備份；勾選僅清理舊 bodies / history，保留設定與憑證。';

  @override
  String get historyStorageRemoveOldToggle => '遷移成功後刪除舊目錄';

  @override
  String get historyStorageRetentionNote =>
      '說明：預設保留 3 天；標星批次豁免到期自動清理，始終保留直到手動刪除。';

  @override
  String historyStorageRetentionSet(String label) {
    return '保留時間已設為$label';
  }

  @override
  String historyStorageRetentionSetRemoved(String label, int removed) {
    return '保留時間已設為$label，已清理 $removed 個過期批次';
  }

  @override
  String historyStorageRetentionSheetSub(String label) {
    return '目前：$label · 修改後立即清理過期非星標批次';
  }

  @override
  String get historyStorageRetentionSheetTitle => '歷史記錄保留時間';

  @override
  String get historyStorageSaveNeedCore => '儲存失敗，請確認本機核心已就緒';

  @override
  String historyStorageSizeDetail(String bodies, String history) {
    return '（內文 $bodies · 歷史 $history）';
  }

  @override
  String get historyStorageSizeUnknownOk => '未知（不影響遷移）';

  @override
  String get historyStorageStartMigrate => '開始遷移';

  @override
  String get historyStorageStillNoAllFiles => '仍未授予「所有檔案存取權限」，目前共享目錄暫不可讀寫';

  @override
  String get historyStorageStorageSubDefault => '與桌面端對齊，內文與歷史記錄統一存放於同一根目錄';

  @override
  String historyStorageStorageSubStats(String size) {
    return '目前佔用 $size · bodies 與 history 統一存放';
  }

  @override
  String get historyStorageStorageTitle => '資料儲存目錄';

  @override
  String get historyStorageSwitchBackFail => '切回目錄失敗，請稍後重試';

  @override
  String historyStorageSwitchDefaultBody(String target) {
    return '目前共享目錄暫時無法讀寫，切換為「$target」時將跳過舊檔案遷移，原目錄中的歷史資料會保留不動（重新授權後仍可手動切回）。';
  }

  @override
  String get historyStorageSwitchDefaultBtn => '切回預設目錄';

  @override
  String get historyStorageSwitchDefaultTitle => '切回預設目錄？';

  @override
  String historyStorageSwitchedBackMsg(String label) {
    return '已切回$label（原目錄資料已保留）';
  }

  @override
  String get historyStorageUnitDay => '天';

  @override
  String kernelApiActionFailedHttp(int code) {
    return '處理失敗 (HTTP $code)';
  }

  @override
  String kernelApiExtendFailedHttp(int code) {
    return '延長失敗 (HTTP $code)';
  }

  @override
  String get kernelApiInvalidExpr => '運算式無效';

  @override
  String kernelApiParseCurlErr(String err) {
    return '解析 cURL 異常：$err';
  }

  @override
  String get kernelApiParseCurlFailed => '解析 cURL 失敗';

  @override
  String get kernelApiParseFlowFailed => '解析 .flow 失敗';

  @override
  String kernelApiPreviewFailedErr(String err) {
    return '試算失敗：$err';
  }

  @override
  String kernelApiPreviewFailedHttp(int code) {
    return '試算失敗 (HTTP $code)';
  }

  @override
  String kernelApiReplaceFileFailedHttp(int code) {
    return '替換檔案失敗 (HTTP $code)';
  }

  @override
  String get kernelApiSaveNoteFailed => '儲存備註失敗';

  @override
  String kernelApiSaveNoteFailedHttp(int code) {
    return '儲存備註失敗 (HTTP $code)';
  }

  @override
  String kernelApiSaveTimeoutFailedHttp(int code) {
    return '儲存逾時失敗 (HTTP $code)';
  }

  @override
  String kernelApiSearchErr(String err) {
    return '搜尋異常：$err';
  }

  @override
  String kernelApiSearchFailedHttp(int code) {
    return '搜尋失敗 (HTTP $code)';
  }

  @override
  String kernelApiUndoReplaceFailedHttp(int code) {
    return '撤銷替換失敗 (HTTP $code)';
  }

  @override
  String kernelApiValidateFailedHttp(int code) {
    return '校驗失敗 (HTTP $code)';
  }

  @override
  String mcpAiChangesSec(int count) {
    return 'AI 改過你的規則（$count）';
  }

  @override
  String get mcpAiIndepSec => 'AI 獨立功能';

  @override
  String get mcpAiIndepSheetTitle => 'AI 獨立規則與改動台帳';

  @override
  String get mcpAiIsolationSub => '勾選的功能由 AI 獨立設定，僅對 AI 來源請求生效';

  @override
  String get mcpAiIsolationTitle => '啟用 AI 獨立規則隔離';

  @override
  String mcpAiPortClosed(int port) {
    return '未開啟（設定連接埠 $port）';
  }

  @override
  String get mcpAiPortEnable => '啟用獨立除錯連接埠';

  @override
  String get mcpAiPortEnableSub => '經過該連接埠的請求會自動標記為 AI 來源';

  @override
  String mcpAiPortFail(String err) {
    return '設定 AI 除錯連接埠失敗：$err';
  }

  @override
  String mcpAiPortListening(String addr) {
    return '監聽中：$addr';
  }

  @override
  String get mcpAiPortOff => 'AI 除錯連接埠已關閉';

  @override
  String mcpAiPortOn(String addr) {
    return 'AI 除錯連接埠已開啟：$addr';
  }

  @override
  String get mcpAiPortTitle => 'AI 除錯連接埠';

  @override
  String get mcpAliasLabel => '別名';

  @override
  String get mcpAllDevices => '全裝置';

  @override
  String mcpAuditSec(int count) {
    return '呼叫台帳（$count）';
  }

  @override
  String get mcpBatteryTip => '建議開啟「忽略電池最佳化」，避免切背景後區域網路 MCP 斷連';

  @override
  String get mcpBearerOffSub => '關閉後區域網路/本機任何可存取端點的用戶端均可直接呼叫';

  @override
  String get mcpBearerOnSub => '請求須攜帶 Bearer 權杖鑑權';

  @override
  String get mcpBearerPlaceholder => 'Bearer 您的權杖';

  @override
  String get mcpBearerToggleFail => '更新權杖開關失敗';

  @override
  String get mcpBearerToggleTitle => '啟用 Bearer 權杖校驗';

  @override
  String get mcpChangePortBtn => '修改連接埠';

  @override
  String get mcpClearAiMsg => '將清空所有 AI 獨立規則及還原記錄，不可復原。';

  @override
  String get mcpClearAiTitle => '清空 AI 獨立設定';

  @override
  String mcpClientsRunning(int count) {
    return '$count 個 MCP 實例正在執行';
  }

  @override
  String get mcpCollabHosted => '目前為協同模式（資料由桌面端託管）';

  @override
  String get mcpConfigBtn => '設定';

  @override
  String get mcpCopiedAdb => '已複製 adb forward 命令';

  @override
  String get mcpCopiedDeskEp => '已複製桌面端 MCP 端點 URL';

  @override
  String get mcpCopiedDeskJson => '已複製桌面端 MCP JSON 設定';

  @override
  String get mcpCopiedEp => '已複製端點 URL';

  @override
  String get mcpCopiedJsonCfg => '已複製用戶端 JSON 設定';

  @override
  String get mcpCopiedPlainToken => '已複製權杖明文';

  @override
  String mcpCopiedTokenNamed(String name) {
    return '已複製權杖 $name';
  }

  @override
  String get mcpCopyAddrBtn => '複製位址';

  @override
  String get mcpCopyJsonBtn => '複製 JSON';

  @override
  String get mcpCopyJsonCfgBtn => '複製 JSON 設定';

  @override
  String get mcpCopyPlainTip => '複製明文';

  @override
  String get mcpCopyTokenBtn => '複製權杖';

  @override
  String get mcpCopyUrlBtn => '複製 URL';

  @override
  String mcpDebugSession(String id) {
    return '除錯工作階段 $id';
  }

  @override
  String get mcpDefaultPort9002 => '預設 9002';

  @override
  String mcpDeleteTokenMsg(String name) {
    return '確定刪除權杖「$name」嗎？使用該權杖的用戶端將無法繼續連線。';
  }

  @override
  String get mcpDeleteTokenTitle => '刪除權杖';

  @override
  String get mcpDeskMetaMissing =>
      '未取得到桌面端 MCP 中繼資料，請確認電腦端 Qing 已啟動並處於同一區域網路。下方仍可檢視手機本機內嵌 MCP 狀態。';

  @override
  String mcpDeskSummary(String name, String state, int tools, String tok) {
    return '桌面端：$name · $state · $tools 個工具 · $tok';
  }

  @override
  String mcpDeviceMeta(String ip, int rules) {
    return '$ip · $rules 條規則';
  }

  @override
  String get mcpDevicesTitle => '裝置管理';

  @override
  String get mcpEditAliasTitle => '修改裝置別名';

  @override
  String get mcpEndBtn => '結束';

  @override
  String mcpIndepRulesChanges(int count) {
    return '獨立規則 / 還原 ($count)';
  }

  @override
  String mcpIndepRulesSec(int count) {
    return '獨立規則（$count）';
  }

  @override
  String get mcpIndepRulesShort => '獨立規則 / 還原';

  @override
  String get mcpLanListenOffSub => '關閉時僅允許本機迴環 / adb forward 存取';

  @override
  String mcpLanListenOnSub(int port) {
    return '獨立連接埠 $port 已開啟（僅放行私有網段 /mcp）';
  }

  @override
  String get mcpLanListenTitle => '區域網路 MCP 監聽';

  @override
  String get mcpLanOff => '已關閉區域網路 MCP';

  @override
  String get mcpLanOnNeedToken => '已開啟區域網路 MCP 並啟用存取權杖校驗，請先建立一條權杖';

  @override
  String mcpLanOnPort(int port) {
    return '已開啟區域網路 MCP（連接埠 $port）';
  }

  @override
  String mcpLanPortDisplay(int port) {
    return '區域網路連接埠：$port';
  }

  @override
  String get mcpLoadFailTitle => '載入 MCP 狀態失敗';

  @override
  String mcpManageDevicesCount(int count) {
    return '管理裝置 ($count)';
  }

  @override
  String get mcpNewBtn => '新增';

  @override
  String get mcpNewTokenTitle => '新增 MCP 存取權杖';

  @override
  String get mcpNoAudit => '暫無呼叫記錄';

  @override
  String get mcpNoChanges => '暫無改動記錄';

  @override
  String get mcpNoDevices => '暫未識別到裝置';

  @override
  String get mcpNoIndepRules => '暫無 AI 獨立規則';

  @override
  String get mcpNoTokensHint => '暫無存取權杖。開啟區域網路 MCP 時建議至少建立一條。';

  @override
  String get mcpNoTools => '（沒有可用工具）';

  @override
  String get mcpPortHintDefault => '預設 19002（與本機管理連接埠隔離）';

  @override
  String get mcpPortLabel => '監聽連接埠 (1–65535)';

  @override
  String mcpPortSavedLater(int port) {
    return '連接埠已儲存為 $port，開啟區域網路 MCP 後生效';
  }

  @override
  String mcpPortSwitched(int port) {
    return '已切換區域網路 MCP 連接埠為 $port';
  }

  @override
  String get mcpReadTokenFail => '讀取權杖失敗';

  @override
  String get mcpReady => 'MCP 就緒';

  @override
  String get mcpRestoreBtn => '還原';

  @override
  String mcpRestoreFail(String err) {
    return '還原失敗：$err';
  }

  @override
  String get mcpSegLan => '區域網路';

  @override
  String get mcpSegLocal => '本機';

  @override
  String get mcpServiceReadyIdle => 'MCP 服務就緒（暫無活躍實例）';

  @override
  String get mcpSetPortTitle => '設定區域網路 MCP 連接埠';

  @override
  String get mcpTitle => 'MCP 伺服器';

  @override
  String get mcpToggleLanFail => '切換區域網路 MCP 失敗';

  @override
  String get mcpTokenCopyNowHint => '請立即複製儲存（已使用 Android Keystore 加密儲存）：';

  @override
  String get mcpTokenCreatedTitle => '權杖已建立';

  @override
  String mcpTokenMeta(String masked, int count, String unused) {
    return '$masked · 呼叫 $count 次$unused';
  }

  @override
  String get mcpTokenNameHint => '例如：Cursor / Claude Code / 辦公室電腦';

  @override
  String get mcpTokenNameLabel => '權杖名稱';

  @override
  String get mcpTokenNoUse => ' · 無存取記錄';

  @override
  String get mcpTokenOff => '未開啟權杖';

  @override
  String get mcpTokenOn => '已開啟權杖';

  @override
  String get mcpTokensSecTitle => '存取權杖（Keystore 加密儲存）';

  @override
  String mcpToolsSec(int count) {
    return '可用工具（$count）';
  }

  @override
  String get mcpUnavailable => 'MCP 不可用';

  @override
  String get nativeAndroidDevice => 'Android 裝置';

  @override
  String get nativeBuildDebug => '除錯建置';

  @override
  String get nativeSigDebug => '除錯簽章';

  @override
  String get nativeSigRelease => '正式簽章';

  @override
  String get nativeUnknownCert => '未知憑證';

  @override
  String get navCapture => '抓包';

  @override
  String get navCert => '憑證';

  @override
  String get navCollab => '協同';

  @override
  String get navSettings => '設定';

  @override
  String get navTools => '工具';

  @override
  String get networkSettingsBlockQuic => '封鎖 QUIC (UDP 443)';

  @override
  String get networkSettingsBlockQuicSub => '促使 App 回落至 TCP HTTPS/H2，大幅提升抓包完整率';

  @override
  String get networkSettingsCustomDnsHint => '例如 223.5.5.5（留空跟隨系統）';

  @override
  String get networkSettingsCustomDnsLabel => '自訂 DNS 位址';

  @override
  String get networkSettingsDnsAli => '阿里 223.5.5.5';

  @override
  String get networkSettingsDnsTencent => '騰訊 119.29.29.29';

  @override
  String get networkSettingsErrInvalidDns => '請輸入合法的 IPv4 / IPv6 位址';

  @override
  String get networkSettingsErrInvalidDnsSnack =>
      'DNS 位址格式無效，請輸入合法的 IPv4/IPv6 位址';

  @override
  String get networkSettingsHintFooter =>
      '提示：留空儲存將恢復跟隨目前網路預設 DNS；修改將在下次啟動 VPN 抓包時生效。';

  @override
  String get networkSettingsQuickSelectDns => '快速選擇常用 DNS';

  @override
  String networkSettingsSavedCustomDns(String dns) {
    return '已儲存 DNS 設定：$dns';
  }

  @override
  String get networkSettingsSavedSystemDns => '已切換為跟隨系統 DNS';

  @override
  String get networkSettingsSecQuic => 'QUIC 與傳輸控制';

  @override
  String get networkSettingsSecUpstreamDns => '上游 DNS 伺服器';

  @override
  String get networkSettingsTitle => '網路與 DNS';

  @override
  String get permissionsBatterySubManual => '已手動確認系統省電放行（部分客製 ROM 不回寫標準白名單）';

  @override
  String get permissionsBatterySubMissing =>
      '未在系統 Doze 白名單中；若已在系統耗電管理設為無限制可點「已開啟」';

  @override
  String get permissionsBatterySubRestricted => '系統已限制背景執行，請解除背景限制並加入免最佳化白名單';

  @override
  String get permissionsBatterySubWhitelist => '已加入系統免最佳化白名單 · 熄屏與切應用不易斷連';

  @override
  String get permissionsBatteryTitle => '背景防斷連（忽略電池最佳化）';

  @override
  String get permissionsConfirmed => '已確認';

  @override
  String get permissionsGoSettings => '去設定';

  @override
  String get permissionsNotifEnableBtn => '去開啟通知';

  @override
  String get permissionsNotifSubOff => '未授權通知，背景斷點放行與協同斷流提醒將被系統靜默攔截';

  @override
  String get permissionsNotifSubOn => '抓包常駐提醒、斷點快捷放行與斷流告警正常';

  @override
  String get permissionsNotifTitle => '前景狀態與斷點通知權限';

  @override
  String get permissionsOverlayNeedGrant => '請先在系統設定開啟懸浮窗權限';

  @override
  String get permissionsOverlaySubGranted => '已授權 · 按需開啟';

  @override
  String get permissionsOverlaySubNeed => '按需申請「顯示在其他應用程式上層」權限';

  @override
  String get permissionsOverlaySubRunning => '執行中 · 支援即時計數、展開預覽與斷點紅點閃爍';

  @override
  String get permissionsOverlayTitle => '可拖曳抓包懸浮窗';

  @override
  String get permissionsRestoreReminder => '恢復提醒';

  @override
  String get permissionsSecBg => '背景保活與通知權限';

  @override
  String get permissionsSecShortcuts => '快捷控制入口';

  @override
  String get permissionsTileAddBtn => '新增「Qing 抓包」到狀態列圖塊';

  @override
  String get permissionsTileDesc =>
      '下拉手機通知列即可一鍵開關抓包，副標題即時顯示單體或協同狀態，長按圖塊可快速進入 App。';

  @override
  String get permissionsTileManualFallback => '請下拉狀態列編輯並拖入「Qing 抓包」圖塊';

  @override
  String get permissionsTileReqSent => '已彈出系統新增確認（若未彈出可下拉狀態列手動編輯新增「Qing 抓包」）';

  @override
  String get permissionsTileTitle => '狀態列快捷圖塊';

  @override
  String get permissionsTitle => '捷徑與系統權限';

  @override
  String get qrHint => '請對準電腦端 qing「手機憑證 / 二維碼」彈窗，將自動解析 IP 與連接埠';

  @override
  String get qrTitle => '掃描桌面端 qing QR 碼';

  @override
  String get rewriteActSetOverwrite => '設定（覆蓋/新增）';

  @override
  String get rewriteAddFormField => '新增表單欄位';

  @override
  String get rewriteAddJsonField => '新增 JSON 欄位';

  @override
  String get rewriteAddRuleBtn => '新增規則';

  @override
  String rewriteAddScopeItem(String scope) {
    return '新增$scope項';
  }

  @override
  String rewriteAddSideHeader(String side) {
    return '新增$side標頭';
  }

  @override
  String get rewriteAddTextReplace => '新增文字/正規替換';

  @override
  String get rewriteAllStatusCodes => '全部狀態碼';

  @override
  String get rewriteAlreadyBottom => '已在同分組最底部';

  @override
  String get rewriteAlreadyTop => '已在同分組最頂部';

  @override
  String get rewriteBatchDeleteMenu => '批次刪除';

  @override
  String get rewriteBatchDisable => '批次停用';

  @override
  String get rewriteBatchEnable => '批次啟用';

  @override
  String get rewriteBatchExportMenu => '匯出選取 (.config)';

  @override
  String get rewriteBatchMoveMenu => '移動到資料夾…';

  @override
  String get rewriteBodyModeDyn => '動態範本';

  @override
  String get rewriteBodyModeEmpty => '空內文';

  @override
  String get rewriteBodyModeFile => '本機檔案';

  @override
  String get rewriteBodyModeText => '文字';

  @override
  String get rewriteClipNoHeaders => '剪貼簿中未識別到有效 Header（支援 Name: Value 或 JSON）';

  @override
  String get rewriteCollabUploadTip => '協同模式下會自動將手機選取的檔案上傳至桌面端設定目錄並關聯絕對路徑。';

  @override
  String rewriteCopiedHeaders(int count) {
    return '已複製 $count 條標頭';
  }

  @override
  String get rewriteCreateMissingShort => '欄位不存在時自動新增';

  @override
  String rewriteDefaultNamePrefix(String target) {
    return '重寫 $target';
  }

  @override
  String rewriteDeleteFolderEmpty(String name) {
    return '確定刪除空資料夾「$name」嗎？';
  }

  @override
  String rewriteDeleteFolderNonEmpty(String name, int count) {
    return '確定刪除資料夾「$name」及其下的 $count 條規則嗎？刪除後無法恢復。';
  }

  @override
  String get rewriteDeleteFolderTitle => '刪除資料夾';

  @override
  String rewriteDeleteManyMsg(int count) {
    return '確定永久刪除選取的 $count 條重寫規則嗎？此操作無法復原。';
  }

  @override
  String rewriteDeleteOneMsg(String name) {
    return '確定永久刪除重寫規則「$name」嗎？此操作無法復原。';
  }

  @override
  String get rewriteDeleteOpTip => '刪除此操作';

  @override
  String get rewriteDeleteTitle => '刪除重寫規則';

  @override
  String rewriteDeletedCount(int count) {
    return '已刪除 $count 條規則';
  }

  @override
  String get rewriteDupRowTip => '複製一行';

  @override
  String get rewriteDynReqTplLabel => '動態請求 JSON 範本';

  @override
  String get rewriteDynRespTplLabel => '動態回應 JSON 範本';

  @override
  String get rewriteDynSideReq => '動態請求';

  @override
  String get rewriteDynSideResp => '動態回應';

  @override
  String get rewriteDynTplHint => '合法 JSON 範本；支援 | list 輸出陣列';

  @override
  String get rewriteDynVarsSupported =>
      '支援變數：req.data.*、req.json.*、req.form.*、req.query.*、req.headers.*、req.method、req.path、req.url、req.body';

  @override
  String get rewriteEditorEditTitle => '編輯重寫規則';

  @override
  String get rewriteEditorNameHint => '例：Mock 使用者資訊介面';

  @override
  String get rewriteEditorNewTitle => '新增重寫規則';

  @override
  String get rewriteEditorTypeLabel => '重寫類型';

  @override
  String rewriteEmptyBodyWarn(String side) {
    return '命中後將把$side內文替換為空內容（0 位元組）。';
  }

  @override
  String rewriteEmptyHeadersWarn(String side) {
    return '目前清單為空，儲存後將清空全部$side標頭（Content-Length 自動重算）。';
  }

  @override
  String get rewriteEmptySub =>
      '暫無重寫規則。\n支援「替換請求 / 替換回應 / 重定向 / 修改請求 / 修改回應」全部 5 種桌面端重寫類型、變數助手、修改助手與 .config 匯入匯出。';

  @override
  String rewriteEnableModScope(String scope) {
    return '啟用修改$scope';
  }

  @override
  String rewriteEnableReplaceBody(String side) {
    return '啟用替換$side內文';
  }

  @override
  String rewriteEnableReplaceHeaders(String side) {
    return '啟用替換$side標頭（整體替換，留空即清空全部標頭）';
  }

  @override
  String rewriteEnableReplaceLine(String side) {
    return '啟用替換$side行';
  }

  @override
  String get rewriteErrAddOneMod => '請至少在已啟用的頁籤中新增一條有效的修改規則';

  @override
  String get rewriteErrCheckMods => '請檢查修改操作項';

  @override
  String rewriteErrDynTplEmpty(String side) {
    return '$side範本不能為空';
  }

  @override
  String rewriteErrDynTplJson(String side) {
    return '$side範本不是合法 JSON（佔位符 req.xxx 除外）';
  }

  @override
  String rewriteErrEnableOnePart(String side) {
    return '請至少啟用一項：$side行 / $side標頭 / $side內文';
  }

  @override
  String get rewriteErrEnableOneReq => '請至少啟用一項：參數 / 請求標頭 / 請求內文';

  @override
  String get rewriteErrEnableOneResp => '請至少啟用一項：回應標頭 / 回應內文';

  @override
  String get rewriteErrEnterBodyFind => '請填寫內文替換的「尋找」內容';

  @override
  String get rewriteErrEnterFormField => '請填寫表單欄位名';

  @override
  String rewriteErrEnterFormMatch(String key) {
    return '請填寫表單欄位「$key」要替換的比對文字';
  }

  @override
  String rewriteErrEnterInnerJsonPath(String field) {
    return '請填寫表單欄位「$field」內的 JSON 路徑';
  }

  @override
  String get rewriteErrEnterJsonPath => '請填寫 JSON 欄位路徑（如 data.user.isVip）';

  @override
  String rewriteErrEnterMatch(String side) {
    return '請填寫$side「比對」內容';
  }

  @override
  String get rewriteErrEnterOuterFormField => '請填寫外層表單欄位名（如 data / payload）';

  @override
  String get rewriteErrEnterReplaceHeader => '請填寫要局部替換的標頭名稱';

  @override
  String rewriteErrEnterScopeName(String side) {
    return '請填寫$side名稱';
  }

  @override
  String rewriteErrFormJsonNum(String field, String key) {
    return '表單[$field] JSON 路徑「$key」的數字值不合法';
  }

  @override
  String rewriteErrFormJsonSyntax(String field, String key) {
    return '表單[$field] JSON 路徑「$key」的 JSON 值語法有誤';
  }

  @override
  String get rewriteErrInvalidJsonFile => '檔案不是合法 JSON';

  @override
  String rewriteErrJsonPathNum(String key) {
    return 'JSON 路徑「$key」的數字值不合法';
  }

  @override
  String rewriteErrJsonPathSyntax(String key) {
    return 'JSON 路徑「$key」的 JSON 值語法有誤';
  }

  @override
  String get rewriteErrNeedFilePath => '請選擇或填寫本機檔案路徑';

  @override
  String get rewriteErrNeedFilterOrStd => '請填寫過濾運算式，或切回標準 URL 比對';

  @override
  String get rewriteErrNeedRedirectTo =>
      '請填寫重定向目標 URL（例如 https://new.example.com/*）';

  @override
  String get rewriteErrNeedUrlRule => '請填寫 URL 比對規則';

  @override
  String get rewriteErrNoRulesInFile => '檔案裡沒有重寫規則';

  @override
  String get rewriteErrStatusRange => '回應狀態碼需為 100~599 之間的整數';

  @override
  String rewriteExportedCountName(int count, String name) {
    return '已匯出 $count 條重寫規則（$name）';
  }

  @override
  String get rewriteFallbackRuleName => '規則';

  @override
  String get rewriteFileUploadFail => '上傳檔案失敗';

  @override
  String rewriteFileUploaded(String name, String size) {
    return '檔案已上傳至核心並關聯路徑（$name · $size B）';
  }

  @override
  String get rewriteFilterHint =>
      '例：host == \"api.example.com\" && method == \"POST\"';

  @override
  String rewriteFilterSummary(String filter) {
    return '篩選: $filter';
  }

  @override
  String get rewriteFindRegexMultiline => '尋找內容 / 正規運算式（支援多行）';

  @override
  String get rewriteFolderEmpty => '該資料夾裡暫無規則';

  @override
  String get rewriteFolderExists => '同名資料夾已存在';

  @override
  String rewriteFolderToggled(String state, String folder, int count) {
    return '已$state「$folder」下的 $count 條規則';
  }

  @override
  String get rewriteFoldersTitle => '重寫規則資料夾';

  @override
  String get rewriteFormDelCond => '條件值（留空 = 無條件刪除該表單欄位）';

  @override
  String get rewriteFormFieldUrlEnc => '表單欄位名（x-www-form-urlencoded）';

  @override
  String get rewriteFormSetHint => '目標表單值（自動保留其餘欄位原位元組）';

  @override
  String get rewriteHeaderEx => '標頭名（如 Authorization）';

  @override
  String get rewriteHeaderName => 'Header 名稱';

  @override
  String get rewriteHeaderValue => 'Header 值';

  @override
  String rewriteImportedCount(int count) {
    return '已匯入 $count 條重寫規則';
  }

  @override
  String get rewriteJsonPathDelHint =>
      '要刪除的 JSON 路徑（如 data.debug 或 data.list[*].secret）';

  @override
  String get rewriteJsonPathHintFull =>
      'JSON 路徑（如 data.user.isVip 或 data.list[*].status）';

  @override
  String get rewriteKeep => '保持';

  @override
  String get rewriteLegacyBody => '內文 Body';

  @override
  String get rewriteLegacyFindOverwrite => '尋找文字（留空則整段覆蓋內文）';

  @override
  String get rewriteLegacyHeader => '標頭 Header';

  @override
  String get rewriteLegacyRedirect => '重定向 URL';

  @override
  String get rewriteLegacyRemoveHeader => '刪除標頭';

  @override
  String get rewriteLegacyReplaceWith => '替換為';

  @override
  String get rewriteLegacySetOverwrite => '設定/覆蓋';

  @override
  String get rewriteLegacySingleTarget => '舊單目標';

  @override
  String get rewriteLegacyStatus => '狀態碼 Status';

  @override
  String get rewriteLegacyTargetStatus => '目標狀態碼';

  @override
  String get rewriteLegacyTargetUrl => '目標 URL';

  @override
  String rewriteLoadErrEx(String err) {
    return '讀取重寫規則異常：$err';
  }

  @override
  String get rewriteLoadErrLock => '無法從本機核心讀取重寫規則，已鎖定寫入以防覆蓋已有規則。';

  @override
  String get rewriteLoadFailTitle => '載入重寫規則失敗';

  @override
  String get rewriteLocalFileLabel => '本機檔案路徑（上傳後自動填入）';

  @override
  String get rewriteMasterOff => '重寫已禁用';

  @override
  String get rewriteMasterOffBanner => '重寫總開關已禁用，下方規則暫不生效（仍可編輯與啟停）。';

  @override
  String get rewriteMasterOn => '重寫已啟用';

  @override
  String get rewriteMatchAdvBtn => '進階運算式';

  @override
  String get rewriteMatchCondLabel => '比對條件';

  @override
  String get rewriteMatchStdBtn => '標準比對';

  @override
  String get rewriteMatchTextRegex => '比對文字 / 正規';

  @override
  String get rewriteMenuBatchSelect => '批次選擇管理';

  @override
  String get rewriteMenuExportAll => '匯出全部 (.config)';

  @override
  String get rewriteMenuExportOne => '匯出此規則 (.config)';

  @override
  String get rewriteMenuImport => '匯入規則 (.config)';

  @override
  String get rewriteMenuReload => '重新載入';

  @override
  String rewriteModBodyReplace(String pat, String rep, String flags) {
    return '替換內文 $pat -> $rep$flags';
  }

  @override
  String rewriteModFormJsonRemove(String field, String key) {
    return '刪除表單[$field] JSON $key';
  }

  @override
  String rewriteModFormJsonSet(String field, String key, String val) {
    return '表單[$field] JSON $key = $val';
  }

  @override
  String rewriteModFormRemove(String key, String suffix) {
    return '刪除表單 $key$suffix';
  }

  @override
  String rewriteModFormReplace(
    String key,
    String pat,
    String rep,
    String flags,
  ) {
    return '替換表單 $key: $pat -> $rep$flags';
  }

  @override
  String rewriteModFormSet(String key, String val) {
    return '表單 $key = $val';
  }

  @override
  String get rewriteModHelperBtn => '修改助手';

  @override
  String rewriteModJsonRemove(String key) {
    return '刪除 JSON $key';
  }

  @override
  String rewriteModRemoveHeader(String key, String suffix) {
    return '刪除標頭 $key$suffix';
  }

  @override
  String rewriteModRemoveParam(String key, String suffix) {
    return '刪除參數 $key$suffix';
  }

  @override
  String rewriteModReplaceHeader(
    String key,
    String pat,
    String rep,
    String flags,
  ) {
    return '替換標頭 $key: $pat -> $rep$flags';
  }

  @override
  String rewriteModReplaceParam(
    String prefix,
    String pat,
    String rep,
    String flags,
  ) {
    return '替換參數 $prefix$pat -> $rep$flags';
  }

  @override
  String get rewriteModScopeDisabledHint => '此部位修改未啟用，開啟上方開關或點「修改助手」從抓包點選欄位。';

  @override
  String rewriteModSetHeader(String key, String val) {
    return '設定標頭 $key: $val';
  }

  @override
  String rewriteModSetParam(String key, String val) {
    return '設定參數 $key=$val';
  }

  @override
  String get rewriteMoveDownTip => '下移';

  @override
  String get rewriteMovedBackRoot => '已移回根目錄';

  @override
  String get rewriteNewMethod => '新方法';

  @override
  String get rewriteNewPath => '新路徑（可含查詢串，留空保持）';

  @override
  String get rewriteNewRuleBtn => '新增規則';

  @override
  String get rewriteNoFoldersHint => '暫無資料夾，可在上方新增用於分組管理重寫規則。';

  @override
  String get rewriteNoHeadersToCopy => '目前沒有可複製的標頭';

  @override
  String rewriteNoMatchQuery(String query) {
    return '沒有比對「$query」的重寫規則。';
  }

  @override
  String rewriteNoModItemsHint(String scope) {
    return '暫無$scope修改項，點擊上方按鈕新增。';
  }

  @override
  String get rewriteNotLoadedCancelled => '重寫設定尚未成功載入，已取消寫回';

  @override
  String get rewriteNotLoadedRefresh => '重寫設定尚未成功載入，請先重新整理後重試';

  @override
  String get rewriteNumHint => '數字（如 100 或 9.9）';

  @override
  String get rewriteOuterFormHintFull =>
      '外層表單欄位名（如 data / payload / devDetail）';

  @override
  String get rewriteParamAllOpt => '參數名（留空 = 替換整條查詢串）';

  @override
  String get rewriteParamEx => '參數名（如 env）';

  @override
  String rewritePartBody(String side) {
    return '$side內文';
  }

  @override
  String rewritePartHeaders(String side) {
    return '$side標頭';
  }

  @override
  String rewritePartLine(String side) {
    return '$side行';
  }

  @override
  String get rewritePaste => '貼上';

  @override
  String rewritePastedHeaders(int count) {
    return '已貼上 $count 條標頭';
  }

  @override
  String get rewritePickFileBtn => '選檔案';

  @override
  String get rewritePickHttpStatus => '選擇 HTTP 狀態碼';

  @override
  String get rewritePreserveHost => '保留原始 Host 請求標頭 (preserveHost)';

  @override
  String get rewriteRedirectExLabel => '排除 URL（可選，支援 * 萬用字元）';

  @override
  String get rewriteRedirectToLabel => '重定向目標 URL（以 /* 結尾自動拼接子路徑與參數）';

  @override
  String get rewriteRenameTitle => '重新命名規則';

  @override
  String get rewriteReplaceEmptyDel => '替換為（留空=刪除，正規支援 \$1 / \$0）';

  @override
  String get rewriteRespStatusRange => '回應狀態碼 (100~599)';

  @override
  String get rewriteRuleAdded => '規則已新增';

  @override
  String get rewriteRuleSaved => '規則已儲存';

  @override
  String get rewriteSaveCfgFail => '儲存重寫設定失敗';

  @override
  String get rewriteSaveMasterFail => '儲存重寫總開關失敗';

  @override
  String get rewriteSaveRuleBtn => '儲存規則';

  @override
  String rewriteSaveRuleErr(String err) {
    return '儲存重寫規則失敗：$err';
  }

  @override
  String get rewriteScopeHeader => '標頭';

  @override
  String get rewriteScopeQuery => '參數';

  @override
  String get rewriteSearchHint => '搜尋規則名稱 / URL / 過濾運算式 / 資料夾…';

  @override
  String get rewriteSelectAllCurrent => '全選目前清單';

  @override
  String rewriteSideBodyContentLabel(String side) {
    return '$side內文內容（留空 = 置空$side內文）';
  }

  @override
  String get rewriteSideReq => '請求';

  @override
  String get rewriteSideResp => '回應';

  @override
  String get rewriteSumClearReqBody => '置空請求內文';

  @override
  String get rewriteSumClearRespBody => '置空回應內文';

  @override
  String get rewriteSumDynReqTpl => '動態請求範本';

  @override
  String get rewriteSumDynRespTpl => '動態回應範本';

  @override
  String get rewriteSumEmptyBody => '空內文';

  @override
  String get rewriteSumEmptyRespBody => '空回應內文';

  @override
  String rewriteSumExclude(String val) {
    return ' (排除 $val)';
  }

  @override
  String get rewriteSumFileBody => '檔案內文';

  @override
  String rewriteSumLegacyHeader(
    String side,
    String op,
    String name,
    String rest,
  ) {
    return '$side標頭 $op $name$rest';
  }

  @override
  String rewriteSumLegacyOverwriteBody(String side) {
    return '覆蓋$side內文';
  }

  @override
  String rewriteSumLegacyReplaceBody(String side, String match, String rep) {
    return '替換$side內文 \"$match\" → \"$rep\"';
  }

  @override
  String rewriteSumLegacyStatus(String val) {
    return '回應狀態碼 → $val';
  }

  @override
  String rewriteSumLegacyUrl(String val) {
    return '請求 URL → $val';
  }

  @override
  String get rewriteSumLocalFile => '本機檔案';

  @override
  String rewriteSumModCount(String label, int count, String preview) {
    return '$label · $count 項 · $preview';
  }

  @override
  String rewriteSumModEmpty(String label) {
    return '$label · 未啟用有效操作';
  }

  @override
  String get rewriteSumNoEnabledParts => '未啟用項';

  @override
  String get rewriteSumPreserveHost => ' · 保留Host';

  @override
  String rewriteSumRedirect(String to, String ph, String ex) {
    return '重新導向 → $to$ph$ex';
  }

  @override
  String rewriteSumReplaceReqWrap(String parts) {
    return '替換請求($parts)';
  }

  @override
  String rewriteSumReplaceRespWrap(String parts) {
    return '替換回應($parts)';
  }

  @override
  String rewriteSumReqBodyChars(int count) {
    return '請求內文 $count 字元';
  }

  @override
  String get rewriteSumReqHeadersClear => '請求標頭 清空';

  @override
  String rewriteSumReqHeadersCnt(int count) {
    return '請求標頭 $count 條';
  }

  @override
  String rewriteSumReqLine(String val) {
    return '請求行 $val';
  }

  @override
  String rewriteSumRespBodyChars(int count) {
    return '回應內文 $count 字元';
  }

  @override
  String get rewriteSumRespHeadersClear => '回應標頭 清空';

  @override
  String rewriteSumRespHeadersCnt(int count) {
    return '回應標頭 $count 條';
  }

  @override
  String rewriteSumStatus(String val) {
    return '狀態 $val';
  }

  @override
  String get rewriteTargetFormReq => '目標表單欄位名（必填）';

  @override
  String get rewriteTargetStrHint => '目標字串值';

  @override
  String get rewriteTitle => '重寫規則';

  @override
  String rewriteToggledCount(String state, int count) {
    return '已$state $count 條規則';
  }

  @override
  String get rewriteTypeLegacyReq => '請求(舊)';

  @override
  String get rewriteTypeLegacyResp => '回應(舊)';

  @override
  String get rewriteTypeModifyReq => '修改請求';

  @override
  String get rewriteTypeModifyResp => '修改回應';

  @override
  String get rewriteTypeRedirect => '重新導向';

  @override
  String get rewriteTypeReplaceReq => '替換請求';

  @override
  String get rewriteTypeReplaceResp => '替換回應';

  @override
  String get rewriteUrlMatchExpr => 'URL / 網域比對運算式';

  @override
  String get rewriteUrlQueryParams => 'URL 查詢參數';

  @override
  String get rewriteValidJsonHint => '合法 JSON（如 a: 1）';

  @override
  String get rewriteVarHelperBtn => '變數助手';

  @override
  String get rewriteWildcardHelp => '啟用萬用字元（* 任意字元，? 單字元）';

  @override
  String get rewriteDynamicAssistAppendBodyBtn => '追加到內文';

  @override
  String rewriteDynamicAssistAppendedBody(String expr) {
    return '已追加變數 $expr 到內文';
  }

  @override
  String get rewriteDynamicAssistAuto => '自動';

  @override
  String get rewriteDynamicAssistFilterRecentHint => '篩選最近抓包 URL / 方法…';

  @override
  String rewriteDynamicAssistLiveVal(String val) {
    return '即時取值：$val';
  }

  @override
  String get rewriteDynamicAssistLookupHint => '輸入請求中的單號、ID 或欄位名…';

  @override
  String get rewriteDynamicAssistLookupLabel => '按目標值 / 欄位名反查變數';

  @override
  String get rewriteDynamicAssistMatchContainsKey => '欄位包含';

  @override
  String get rewriteDynamicAssistMatchContainsValue => '值包含';

  @override
  String get rewriteDynamicAssistMatchExactKey => '欄位名命中';

  @override
  String get rewriteDynamicAssistMatchExactValue => '值精確命中';

  @override
  String get rewriteDynamicAssistMatchListItem => '清單項命中';

  @override
  String get rewriteDynamicAssistMatchRule => '命中規則';

  @override
  String rewriteDynamicAssistMatchesSec(int count) {
    return '反查命中（$count 項，點擊選取）';
  }

  @override
  String get rewriteDynamicAssistNeedTargetVal => '請先在上方填寫要替換的目標值，或選擇帶值的欄位';

  @override
  String get rewriteDynamicAssistNoRecentFlows =>
      '暫無最近抓包記錄，可先發起一次請求或切換到「貼上請求樣本」。';

  @override
  String get rewriteDynamicAssistOutputList => '輸出陣列 | list';

  @override
  String get rewriteDynamicAssistPasteLabel =>
      '貼上原始請求（HTTP 報文 / JSON / Form / Query / Header）';

  @override
  String get rewriteDynamicAssistPasteSample => '貼上請求樣本';

  @override
  String get rewriteDynamicAssistPreviewFail => '範本試算失敗';

  @override
  String get rewriteDynamicAssistPreviewOk => '範本試算通過（同源核心渲染）';

  @override
  String get rewriteDynamicAssistRecentCaptures => '最近抓包';

  @override
  String get rewriteDynamicAssistRefreshFlowsTip => '重新整理抓包清單';

  @override
  String get rewriteDynamicAssistRetryPreview => '重新試算';

  @override
  String get rewriteDynamicAssistSmartReplaceBtn => '智慧替換內文值';

  @override
  String rewriteDynamicAssistSmartReplaced(int count) {
    return '已智慧替換內文中的 $count 處內容';
  }

  @override
  String get rewriteDynamicAssistSub => '同源解析請求樣本、反查變數路徑並即時試算範本';

  @override
  String rewriteDynamicAssistTargetNotFound(String target) {
    return '內文中未找到比對值「$target」，可使用「追加到內文」或複製後手動貼上';
  }

  @override
  String get rewriteDynamicAssistTitleReq => '動態請求 · 變數助手';

  @override
  String get rewriteDynamicAssistTitleResp => '動態回應 · 變數助手';

  @override
  String rewriteDynamicAssistVarsTreeSec(int count) {
    return '可用變數樹（共 $count 項，點擊選用）';
  }

  @override
  String get rewriteModifyAssistActFormJsonRemove => '表單內嵌 JSON 刪除';

  @override
  String get rewriteModifyAssistActFormJsonSet => '表單內嵌 JSON 設定';

  @override
  String get rewriteModifyAssistActFormRemove => '表單刪除欄位';

  @override
  String get rewriteModifyAssistActFormReplace => '表單替換欄位值';

  @override
  String get rewriteModifyAssistActFormSet => '表單設定欄位';

  @override
  String get rewriteModifyAssistActJsonRemove => 'JSON 刪除';

  @override
  String get rewriteModifyAssistActJsonSet => 'JSON 設定值';

  @override
  String get rewriteModifyAssistActRemove => '刪除';

  @override
  String get rewriteModifyAssistActReplace => '局部替換';

  @override
  String get rewriteModifyAssistActSet => '設定';

  @override
  String get rewriteModifyAssistActTextReplace => '文字/正規替換';

  @override
  String get rewriteModifyAssistAddAndPreview => '加入規則並試算';

  @override
  String rewriteModifyAssistAddedToRule(String summary) {
    return '已新增到規則：$summary';
  }

  @override
  String get rewriteModifyAssistAfterBody => '修改後內文';

  @override
  String rewriteModifyAssistAfterFormFields(int count) {
    return '修改後表單欄位 ($count)';
  }

  @override
  String get rewriteModifyAssistAfterHeaders => '修改後標頭';

  @override
  String rewriteModifyAssistApplyAllArray(String path) {
    return '套用到陣列全部項 ($path)';
  }

  @override
  String get rewriteModifyAssistCreateMissing => '欄位不存在時自動新增 (createMissing)';

  @override
  String get rewriteModifyAssistEmptyBody => '（內文為空）';

  @override
  String get rewriteModifyAssistEmptyFormFields => '暫無比對的表單欄位';

  @override
  String rewriteModifyAssistEmptyScopeItems(String scope) {
    return '暫無可點選的$scope項';
  }

  @override
  String rewriteModifyAssistExistingCount(int count) {
    return '目前規則已有 $count 項';
  }

  @override
  String get rewriteModifyAssistFilterFieldHint => '過濾欄位名 / 路徑 / 值…';

  @override
  String get rewriteModifyAssistLblAction => '動作';

  @override
  String get rewriteModifyAssistLblFindRegex => '尋找內容 / 正規運算式';

  @override
  String get rewriteModifyAssistLblFormField => '表單欄位名';

  @override
  String get rewriteModifyAssistLblFormFieldReq => '表單欄位名（必填）';

  @override
  String get rewriteModifyAssistLblFormJsonPath =>
      '表單內嵌 JSON 路徑（如 user.isVip 或 list[*].flag）';

  @override
  String get rewriteModifyAssistLblHeaderName => '標頭名';

  @override
  String get rewriteModifyAssistLblHeaderReq => '標頭名（必填）';

  @override
  String get rewriteModifyAssistLblJsonPath =>
      'JSON 路徑（如 data.user.isVip 或 data.list[*].status）';

  @override
  String get rewriteModifyAssistLblNullFixed => '固定為 null';

  @override
  String get rewriteModifyAssistLblOuterForm => '外層表單欄位名（如 data / payload）';

  @override
  String get rewriteModifyAssistLblParamName => '參數名';

  @override
  String get rewriteModifyAssistLblParamOpt => '參數名（留空=整串）';

  @override
  String get rewriteModifyAssistLblRemoveCond => '條件值（留空 = 無條件刪除）';

  @override
  String get rewriteModifyAssistLblReplaceWith => '替換為（正規支援 \$1 / \$0）';

  @override
  String get rewriteModifyAssistLblScope => '部位';

  @override
  String get rewriteModifyAssistLblSetValHint => '目標值（存在即覆蓋，不存在即新增）';

  @override
  String get rewriteModifyAssistLblTargetVal => '目標值';

  @override
  String get rewriteModifyAssistLblValueType => '值類型';

  @override
  String get rewriteModifyAssistNeedFieldOrPath => '請先選擇或填寫欄位名 / JSON 路徑';

  @override
  String get rewriteModifyAssistNeedOuterForm => '請先填寫外層表單欄位名';

  @override
  String get rewriteModifyAssistNeedSearchText => '請填寫要尋找的文字或正規';

  @override
  String get rewriteModifyAssistNoRecentFlows =>
      '暫無最近抓包記錄，可切換到「貼上報文樣本」直接貼上 JSON/HTTP 報文。';

  @override
  String get rewriteModifyAssistPasteReqLabel =>
      '貼上請求報文（HTTP / JSON / Query / Headers）';

  @override
  String get rewriteModifyAssistPasteRespLabel =>
      '貼上回應報文（HTTP / JSON / Headers / 文字）';

  @override
  String rewriteModifyAssistPreviewErrItem(String summary, String err) {
    return '$summary — 錯誤：$err';
  }

  @override
  String rewriteModifyAssistPreviewHit(int count) {
    return '同源試算命中（$count 項生效）';
  }

  @override
  String get rewriteModifyAssistPreviewNoChange => '試算完成（目前樣本無變化）';

  @override
  String get rewriteModifyAssistQueryChanges => 'Query 變更';

  @override
  String get rewriteModifyAssistQuickGenHeader => '快捷產生修改項';

  @override
  String get rewriteModifyAssistRefreshPreview => '重新整理試算';

  @override
  String get rewriteModifyAssistScopeParam => '參數';

  @override
  String get rewriteModifyAssistScopeReqBody => '請求內文';

  @override
  String get rewriteModifyAssistScopeReqHeader => '請求標頭';

  @override
  String get rewriteModifyAssistScopeRespBody => '回應內文';

  @override
  String get rewriteModifyAssistScopeRespHeader => '回應標頭';

  @override
  String get rewriteModifyAssistSub => '點選抓包欄位一鍵產生修改項，並用同源核心即時試算前後 Diff';

  @override
  String get rewriteModifyAssistTapToFill => '點選欄位填充上方';

  @override
  String get rewriteModifyAssistTitleReq => '修改請求 · 修改助手';

  @override
  String get rewriteModifyAssistTitleResp => '修改回應 · 修改助手';

  @override
  String get rewriteModifyAssistTypeBool => '布林';

  @override
  String get rewriteModifyAssistTypeNumber => '數字';

  @override
  String get rewriteModifyAssistTypeString => '字串';

  @override
  String get settingsBannerAction => '去設定';

  @override
  String get settingsBannerSub => '建議開啟以防熄屏斷連或漏收背景斷點通知，點擊立即前往設定';

  @override
  String get settingsItemAbout => '關於 Qing 抓包工具';

  @override
  String get settingsItemAppFilter => '分應用程式抓包篩選';

  @override
  String get settingsItemAppearance => '外觀與主題';

  @override
  String get settingsItemCaptureProto => '抓包與協定';

  @override
  String get settingsItemDiag => '核心狀態與診斷';

  @override
  String get settingsItemHistoryStorage => '歷史記錄與儲存';

  @override
  String get settingsItemNetDns => '網路與 DNS';

  @override
  String get settingsItemShortcutsPerm => '捷徑與系統權限';

  @override
  String get settingsItemUpstream => '上游代理與預設';

  @override
  String settingsNewVersionBadge(String ver) {
    return '新版本 $ver';
  }

  @override
  String get settingsPendingConfig => '待設定';

  @override
  String get settingsSecCaptureNet => '抓包與網路';

  @override
  String get settingsSecExpSys => '體驗與系統';

  @override
  String get settingsSecStatusAbout => '狀態與關於';

  @override
  String get settingsSubBlacklist => '黑名單';

  @override
  String get settingsSubCoreNotStartedLocal => '核心未啟動 · 僅本機偏好可調';

  @override
  String get settingsSubCoreReadyProto => '核心已就緒 · 點擊設定 HTTPS 與協定選項';

  @override
  String settingsSubDiagDisk(String size) {
    return '已就緒 · 磁碟佔用 $size';
  }

  @override
  String get settingsSubDiagReady => '已就緒 · 點擊檢視指標與複製診斷';

  @override
  String get settingsSubDiagStopped => '未啟動 · 檢視執行狀態與診斷資訊';

  @override
  String settingsSubDiagTunActive(int count) {
    return '已就緒 · TUN 執行中（$count 活躍）';
  }

  @override
  String get settingsSubDnsSystem => 'DNS 跟隨系統';

  @override
  String get settingsSubFilterAll => '目前：全部應用程式';

  @override
  String settingsSubFilterCount(String mode, int count) {
    return '$mode（$count 個應用程式）';
  }

  @override
  String get settingsSubHistoryDefault => '保留策略 · 自訂目錄 · 自動儲存';

  @override
  String settingsSubHistoryRetention(String label, String sizePart) {
    return '保留$label$sizePart';
  }

  @override
  String settingsSubHistorySize(String size) {
    return ' · 佔用 $size';
  }

  @override
  String get settingsSubHttpsOff => 'HTTPS 解密已關';

  @override
  String get settingsSubHttpsOn => 'HTTPS 解密已開';

  @override
  String get settingsSubIncognito => '無痕';

  @override
  String get settingsSubOverlayGranted => '懸浮窗已授權';

  @override
  String get settingsSubOverlayOff => '懸浮窗未開啟';

  @override
  String get settingsSubOverlayRunning => '懸浮窗執行中';

  @override
  String get settingsSubPermBattery => '背景防斷連權限待設定';

  @override
  String get settingsSubPermBoth => '背景防斷連與通知權限待設定';

  @override
  String get settingsSubPermNotif => '前景狀態與斷點通知未開啟';

  @override
  String get settingsSubQuicAllow => 'QUIC 放行';

  @override
  String get settingsSubQuicBlockOn => '封鎖 QUIC 已開';

  @override
  String settingsSubShortcutTile(String overlay) {
    return '快捷圖塊 · $overlay';
  }

  @override
  String get settingsSubUpstreamDirect => '目前直連 · 點擊設定預設與分流';

  @override
  String get settingsSubWhitelist => '白名單';

  @override
  String get settingsTitle => '設定';

  @override
  String settingsVersionLabel(String ver) {
    return '版本 $ver';
  }

  @override
  String settingsVersionUpgradable(String cur, String next) {
    return '目前 $cur · 可升級至 $next';
  }

  @override
  String get sseCopiedAll => '已複製全部 SSE 事件資料';

  @override
  String get sseCopiedEvent => '已複製事件內容';

  @override
  String get sseCopyAllBtn => '複製全部';

  @override
  String get sseCopyEventTip => '複製此事件';

  @override
  String get sseEmptySub => '伺服端推送的 text/event-stream 事件將逐條解析展示。';

  @override
  String get sseEmptyTitle => '暫無 SSE 事件';

  @override
  String get sseNoMatchTitle => '沒有比對的 SSE 事件';

  @override
  String get sseSearchHint => '搜尋事件類型、ID 或 Data 內容…';

  @override
  String get sseStateClosed => '事件流已結束';

  @override
  String get sseStateOpen => '事件流接收中';

  @override
  String sseStatusSummary(String state, int total) {
    return '$state · 共 $total 條事件';
  }

  @override
  String get sslProxyingAutoReject => 'TLS 拒認自動暫時繞行';

  @override
  String get sslProxyingAutoRejectSub => '用戶端因憑證固定拒認 MITM 憑證時自動繞過';

  @override
  String get sslProxyingBadgeExclude => '排除繞行';

  @override
  String get sslProxyingBadgeInclude => '僅包含';

  @override
  String get sslProxyingBypassClearFail => '清空暫時繞過表失敗';

  @override
  String get sslProxyingBypassCleared => '已清空暫時繞過表';

  @override
  String get sslProxyingBypassEmptySub =>
      '開啟「TLS 拒認自動暫時繞行」後，觸發憑證固定的網域會即時出現在這裡。';

  @override
  String get sslProxyingBypassEmptyTitle => '暫無自動繞過網域';

  @override
  String sslProxyingBypassMeta(String reason, int hits, int bypasses) {
    return '$reason · 命中 $hits 次 · 繞過 $bypasses 次';
  }

  @override
  String get sslProxyingClearAllBypassBtn => '清空全部暫時繞過';

  @override
  String sslProxyingClearBypassMsg(int count) {
    return '確定清空全部 $count 條暫時繞過網域嗎？';
  }

  @override
  String get sslProxyingClearBypassTitle => '清空暫時繞過表';

  @override
  String sslProxyingDeleteMsg(String name) {
    return '確定刪除策略「$name」嗎？';
  }

  @override
  String get sslProxyingDeleteTitle => '刪除 SSL 策略';

  @override
  String get sslProxyingDomainRules => '網域規則（每行一條）';

  @override
  String get sslProxyingEditPolicy => '編輯 SSL 代理策略';

  @override
  String get sslProxyingErrNeedName => '請填寫策略名稱';

  @override
  String get sslProxyingErrNeedRule => '請至少填寫一條網域規則';

  @override
  String get sslProxyingInternalReadonly => '內建唯讀策略';

  @override
  String get sslProxyingLoadErrLock => '無法讀取 SSL 代理策略，已鎖定寫入以防覆蓋舊設定。';

  @override
  String get sslProxyingLoadFail => '載入失敗';

  @override
  String get sslProxyingMenuPromote => '轉為永久排除規則';

  @override
  String get sslProxyingMenuRemoveBypass => '移除（恢復解密）';

  @override
  String get sslProxyingModeExclude => '排除（命中繞行）';

  @override
  String get sslProxyingModeInclude => '包含（僅命中解密）';

  @override
  String get sslProxyingNewPolicy => '新增 SSL 代理策略';

  @override
  String get sslProxyingNewPolicyBtn => '新增策略';

  @override
  String get sslProxyingPolicyName => '策略名稱';

  @override
  String get sslProxyingPolicySub => '支援萬用字元 *.example.com 與 IP';

  @override
  String get sslProxyingPromoteWild => '同父域多子域連動繞行 (*.parent)';

  @override
  String get sslProxyingPromoteWildSub => '多子域同時被拒認時晉升父域通配繞行';

  @override
  String get sslProxyingPromotedOk => '已晉升為永久排除規則';

  @override
  String sslProxyingRulesPreview(int count, String preview) {
    return '$count 條規則：$preview';
  }

  @override
  String sslProxyingSaveErr(String err) {
    return '儲存 SSL 策略失敗：$err';
  }

  @override
  String get sslProxyingSavePolicyBtn => '儲存策略';

  @override
  String sslProxyingSavedPolicyNamed(String name) {
    return '已儲存 SSL 策略「$name」';
  }

  @override
  String sslProxyingSecProfiles(int count) {
    return '網域策略設定 ($count)';
  }

  @override
  String get sslProxyingSilentBypass => '靜默繞行（繞行流量不進清單）';

  @override
  String get sslProxyingSilentDrop => '靜默斷連偵測（疑似 Pinning）';

  @override
  String get sslProxyingSilentDropSub => '短窗內多次交握後立即斷連時觸發暫時繞行';

  @override
  String sslProxyingTabBypassCount(int count) {
    return '自動繞過 ($count)';
  }

  @override
  String get sslProxyingTabPolicy => '代理策略';

  @override
  String get sslProxyingTitle => 'SSL 代理與自動繞過';

  @override
  String get tcpEmptySub => '未捕獲到原始 TCP 資料分段。';

  @override
  String get tcpEmptyTitle => '暫無 TCP 訊息流';

  @override
  String get tcpNoSegSub => '工作階段尚未傳輸資料。';

  @override
  String get tcpNoSegTitle => '暫無 TCP 分段訊息';

  @override
  String tcpSniffedProto(String proto) {
    return '嗅探協定: $proto';
  }

  @override
  String get throttleActiveBadge => '生效中';

  @override
  String throttleBatchDeleteMsg(int count) {
    return '確定刪除已選取的 $count 條限速方案嗎？此操作無法復原。';
  }

  @override
  String get throttleBatchDeleteTitle => '批次刪除限速方案';

  @override
  String throttleCopiedNamed(String name) {
    return '已複製副本「$name」';
  }

  @override
  String get throttleCopySuffix => ' 副本';

  @override
  String throttleDefaultNamePrefix(String host) {
    return '限速 $host';
  }

  @override
  String throttleDeleteMsg(String title) {
    return '確定刪除限速方案「$title」嗎？此操作無法復原。';
  }

  @override
  String get throttleDeleteSelected => '刪除所選';

  @override
  String get throttleDeleteTitle => '刪除限速方案';

  @override
  String throttleDeletedCount(int count) {
    return '已刪除 $count 條限速方案';
  }

  @override
  String get throttleDownBandLat => '下行頻寬與延遲';

  @override
  String get throttleEditorEditTitle => '編輯網速限制方案';

  @override
  String get throttleEditorModeLabel => '限速模式';

  @override
  String get throttleEditorNameHint => '例：弱網測試 / 支付介面最小耗時 2 秒';

  @override
  String get throttleEditorNewTitle => '新增網速限制方案';

  @override
  String get throttleEmptySub => '可點上方內建弱網預設一鍵啟用，或點右下角「新增限速」自訂頻寬/丟包/延遲放行與最小耗時。';

  @override
  String get throttleEmptyTitle => '暫無限速方案';

  @override
  String get throttleErrNeedBothHostPath => '網域+路徑組合模式請同時填寫網域與路徑';

  @override
  String get throttleErrNeedDelay => '延遲放行模式請至少填寫一個大於 0 的毫秒數';

  @override
  String get throttleErrNeedHost => '請填寫網域比對（支援 * 萬用字元，* 表示全部）';

  @override
  String get throttleErrNeedMinDur => '最小耗時模式請填寫大於 0 的毫秒數';

  @override
  String get throttleErrNeedPath => '請填寫路徑比對運算式（例：/api/*）';

  @override
  String get throttleExportFail => '匯出限速規則失敗';

  @override
  String get throttleExportedShare => '已匯出限速設定並呼叫系統分享';

  @override
  String throttleGlobalPresetName(String name) {
    return '全域 · $name';
  }

  @override
  String get throttleHostMatchLabel => '網域比對（支援 * ? 萬用字元，* 表示全部）';

  @override
  String throttleImportedCount(String count) {
    return '已匯入 $count 條限速方案';
  }

  @override
  String get throttleLblLatMs => '延遲 ms';

  @override
  String get throttleLblLossPct => '請求丟包率 (0~100%)';

  @override
  String get throttleLblMaxFloorMs => '最大下限 (ms)';

  @override
  String get throttleLblMaxKbps => '最大 kbps';

  @override
  String get throttleLblMaxMs => '最大 (ms)';

  @override
  String get throttleLblMinFloorMs => '最小下限 (ms)';

  @override
  String get throttleLblMinKbps => '最小 kbps';

  @override
  String get throttleLblMinMs => '最小 (ms)';

  @override
  String throttleLoadErrEx(String err) {
    return '讀取限速設定異常：$err';
  }

  @override
  String get throttleLoadErrLock => '無法從本機核心讀取限速設定，已鎖定寫入以防覆蓋原有規則。';

  @override
  String get throttleLoadFailSub => '請確認本機抓包核心執行正常後重試。';

  @override
  String get throttleLoadFailTitle => '載入限速設定失敗';

  @override
  String throttleLossSuffix(String pct) {
    return ' · 丟包 $pct%';
  }

  @override
  String get throttleMatchByHost => '按網域';

  @override
  String get throttleMatchByPath => '按路徑';

  @override
  String get throttleMatchHostPath => '網域 + 路徑';

  @override
  String get throttleMenuBatchDelete => '多選批次刪除';

  @override
  String get throttleMenuDeleteProfile => '刪除方案';

  @override
  String get throttleMenuDuplicate => '複製副本';

  @override
  String get throttleMenuEditProfile => '編輯方案';

  @override
  String get throttleMenuExport => '匯出限速設定';

  @override
  String get throttleMenuImport => '匯入限速設定';

  @override
  String get throttleMenuOfflineDrop => '一鍵離線（立即斷開）';

  @override
  String get throttleMenuOfflineHang => '一鍵離線（掛起無回應）';

  @override
  String get throttleMenuSetActive => '設為生效並開啟';

  @override
  String get throttleMenuSort => '拖曳排序';

  @override
  String get throttleMinDurRange => '請求最小總耗時區間 (ms)';

  @override
  String get throttleModeCustomDesc => '自訂頻寬 / 延遲 / 丟包';

  @override
  String get throttleModeDelayDesc => '延遲放行（請求前/回應前額外等待）';

  @override
  String get throttleModeMinDurDesc => '最小耗時（不足下限時補齊等待）';

  @override
  String get throttleNoMatchSub => '可嘗試清空搜尋詞檢視全部方案。';

  @override
  String get throttleNoMatchTitle => '沒有比對的限速方案';

  @override
  String get throttleOfflineDropName => '離線（斷開）';

  @override
  String get throttleOfflineHangName => '離線（無回應）';

  @override
  String get throttlePathMatchLabel => '路徑比對（不含查詢串，例 /api/v1/*）';

  @override
  String get throttlePathWildcard => '路徑啟用萬用字元（* / ?）';

  @override
  String throttlePresetEnabled(String name) {
    return '已立即切換並啟用「$name」弱網預設';
  }

  @override
  String get throttlePresetsSecTitle => '內建弱網預設（點選立即全域生效）';

  @override
  String get throttleProfileNameLabel => '方案名稱';

  @override
  String get throttleRenameTitle => '重新命名限速方案';

  @override
  String get throttleReqDelayRange => '請求前延遲區間 (ms)';

  @override
  String get throttleRespDelayRange => '回應前延遲區間 (ms)';

  @override
  String get throttleSaveBlocked => '限速設定尚未成功載入，已禁止寫回以防覆蓋舊規則';

  @override
  String throttleSaveErr(String err) {
    return '儲存限速設定失敗：$err';
  }

  @override
  String get throttleSaveProfileBtn => '儲存限速方案';

  @override
  String throttleScopeHost(String host) {
    return '網域：$host';
  }

  @override
  String throttleScopeHostPath(String host, String path) {
    return '網域：$host · 路徑：$path';
  }

  @override
  String throttleScopePath(String path) {
    return '路徑：$path';
  }

  @override
  String get throttleSearchHint => '搜尋限速方案名稱、網域、路徑或模式…';

  @override
  String throttleSelectedCount(int count) {
    return '已選 $count 條方案';
  }

  @override
  String get throttleSortTitle => '拖曳調整限速方案順序';

  @override
  String throttleSumCustom(
    String up,
    int upLat,
    String down,
    int downLat,
    String loss,
  ) {
    return '自訂 · 上 $up(${upLat}ms) / 下 $down(${downLat}ms)$loss';
  }

  @override
  String throttleSumDelay(String req, String resp) {
    return '延遲放行 · 請求 $req / 回應 $resp';
  }

  @override
  String throttleSumMinDur(String val) {
    return '最小耗時 · ≥ $val';
  }

  @override
  String throttleSumPreset(String name, int down, int lat, String loss) {
    return '$name · 下行 ${down}kbps · 延遲 ${lat}ms$loss';
  }

  @override
  String get throttleTitle => '網速限制 / 弱網模擬';

  @override
  String get throttleUnsupportedFmt => '格式不支援';

  @override
  String get throttleUpBandLat => '上行頻寬與延遲';

  @override
  String timeDaysAgo(int n) {
    return '$n 天前';
  }

  @override
  String timeHoursAgo(int n) {
    return '$n 小時前';
  }

  @override
  String get timeJustNow => '剛剛';

  @override
  String timeMinutesAgo(int n) {
    return '$n 分鐘前';
  }

  @override
  String get timeNeverChecked => '尚未檢查';

  @override
  String toolsBpPendingBanner(int count) {
    return '有 $count 條斷點正在掛起等待處理';
  }

  @override
  String get toolsBpPendingBannerSub => '點擊立即進入斷點執行器編輯、放行或中止';

  @override
  String get toolsBpReadFail => '讀取斷點設定失敗，已取消開關修改（防止覆蓋既有規則）';

  @override
  String toolsBpSaveToggleFail(String err) {
    return '儲存斷點開關失敗：$err';
  }

  @override
  String toolsBpSubIdle(int count) {
    return '已設定 $count 條 · 支援即時掛起編輯與放行/中止';
  }

  @override
  String toolsBpSubPending(int pending, int total) {
    return '掛起中 $pending 條 · 共 $total 條規則';
  }

  @override
  String get toolsCollabBannerAnon => '協同模式 · 由桌面端統一控制';

  @override
  String get toolsCollabBannerDesc =>
      '協同模式下，重寫、斷點、閘道、網速限制全部走桌面端設定，手機端對應項已置灰禁用。';

  @override
  String toolsCollabBannerNamed(String name) {
    return '協同模式 · 由桌面端「$name」控制';
  }

  @override
  String get toolsComposerSub => '手動建構或編輯請求，經內嵌代理傳送並即時檢視回應';

  @override
  String get toolsDesktopControlled => '協同模式下由桌面端統一控制';

  @override
  String get toolsFetchRulesFail => '無法連線桌面端拉取規則，請確認電腦端 qing 已啟動';

  @override
  String get toolsGwReadFail => '讀取閘道設定失敗，已取消開關修改（防止覆蓋既有規則）';

  @override
  String toolsGwSaveToggleFail(String err) {
    return '儲存閘道開關失敗：$err';
  }

  @override
  String toolsGwSub(int count) {
    return '已設定 $count 條 · 網域/IP/HTTP 繞行、屏蔽或掛起逾時';
  }

  @override
  String get toolsHistorySub => '封存快照、星標管理、匯出 HAR / .flow 或匯入瀏覽';

  @override
  String get toolsHistoryTitle => '歷史記錄與封存互通';

  @override
  String get toolsHlSub => '按方法 / 狀態碼 / 類型 / 攔截器自動為工作階段上色或劃線';

  @override
  String get toolsManualSyncBtn => '手動同步桌面端規則到本機';

  @override
  String get toolsMcpLanOn => '區域網路已開';

  @override
  String get toolsMcpSubCollab => '協同模式：檢視桌面端 MCP 設定與本機端點狀態';

  @override
  String get toolsMcpSubLocal => '暴露 18 個抓包/規則 MCP 工具，支援區域網路、權杖與 AI 獨立設定';

  @override
  String get toolsMcpTitle => 'MCP 伺服器';

  @override
  String get toolsNeedPairSync => '請先在「協同」頁配對桌面端後再同步規則';

  @override
  String get toolsOverlaySubOff => '按需開啟，不啟動時零佔用';

  @override
  String get toolsOverlaySubOn => '已開啟 · 支援拖曳、展開最近請求及斷點紅點閃爍提醒';

  @override
  String get toolsOverlayTitle => '系統懸浮窗';

  @override
  String get toolsRefreshTip => '重新整理規則狀態';

  @override
  String toolsRwSub(int count) {
    return '已設定 $count 條 · 即時改寫請求/回應標頭、內文或重定向';
  }

  @override
  String get toolsRwToggleFail => '儲存重寫總開關失敗，請確認本機核心已就緒';

  @override
  String get toolsSecAi => 'AI 與自動化';

  @override
  String get toolsSecDebug => '除錯工具';

  @override
  String get toolsSecInterceptCollab => '攔截與網路控制（協同模式下已置灰，只走桌面端設定）';

  @override
  String get toolsSecInterceptLocal => '攔截與網路控制（本機內嵌核心生效）';

  @override
  String get toolsSslSub => '網域包含/排除解密策略與 Pinning 拒認自動繞過表';

  @override
  String toolsSyncBpCount(int count) {
    return '斷點攔截 ($count 條)';
  }

  @override
  String get toolsSyncDialogSub => '勾選要儲存到手機本機的規則模組，切回單體抓包模式後即可使用。';

  @override
  String get toolsSyncDialogTitle => '同步桌面端規則到本機';

  @override
  String get toolsSyncFail => '同步失敗';

  @override
  String toolsSyncGwCount(int count) {
    return '閘道控制 ($count 條)';
  }

  @override
  String get toolsSyncModeMerge => '合併追加';

  @override
  String get toolsSyncModeReplace => '覆蓋本機';

  @override
  String get toolsSyncNowBtn => '立即同步到本機';

  @override
  String get toolsSyncOk => '同步成功';

  @override
  String toolsSyncRwCount(int count) {
    return '重寫規則 ($count 條)';
  }

  @override
  String toolsSyncThCount(int count) {
    return '網速限制 ($count 條)';
  }

  @override
  String get toolsThReadFail => '讀取網速限制設定失敗，已取消開關修改（防止覆蓋既有規則）';

  @override
  String toolsThSaveToggleFail(String err) {
    return '儲存網速限制開關失敗：$err';
  }

  @override
  String toolsThSub(int count) {
    return '已設定 $count 條 · 2G/3G/弱網/離線預設與介面延遲放行';
  }

  @override
  String get toolsTitle => '除錯與攔截工具';

  @override
  String uiKitCodeGenTitle(int count) {
    return '產生程式碼（$count 種）';
  }

  @override
  String get uiKitCollapseAll => '摺疊全部';

  @override
  String uiKitCountItems(int count) {
    return '$count 項';
  }

  @override
  String get uiKitDiffNoChanges => '兩邊內容完全一致，無差異';

  @override
  String get uiKitExpandAll => '展開全部';

  @override
  String get uiKitFindClose => '收合尋找';

  @override
  String get uiKitFindInContentHint => '在目前內容中尋找…';

  @override
  String get uiKitFindNext => '下一處';

  @override
  String get uiKitFindOpen => '頁內尋找';

  @override
  String get uiKitFindPrev => '上一處';

  @override
  String get uiKitFindZero => '0 項';

  @override
  String get uiKitFormat => '格式化';

  @override
  String uiKitJsonErr(String err) {
    return 'JSON 格式錯誤：$err';
  }

  @override
  String uiKitJsonFixBeforeSave(String err) {
    return '儲存前請修正 JSON 語法：$err';
  }

  @override
  String get uiKitMinify => '壓縮為單行';

  @override
  String uiKitTextTruncated(String kb) {
    return '…（內容過長，僅顯示前 ${kb}KB）';
  }

  @override
  String get uiKitWrapDisable => '關閉自動換行';

  @override
  String get uiKitWrapEnable => '開啟自動換行';

  @override
  String get updateCheckFailed => '檢查更新失敗，請稍後重試或直接前往 Releases 頁面查看';

  @override
  String updateCheckFailedErr(String err) {
    return '檢查更新失敗：$err';
  }

  @override
  String get updateInvalidResp => '更新回應格式無效，請稍後重試';

  @override
  String get updateNoRelease => '找不到可用的正式發行版，請前往 Releases 頁面查看';

  @override
  String get upstreamAddPreset => '新增預設';

  @override
  String get upstreamBypassLan => '繞過區域網路與迴環位址';

  @override
  String upstreamDeleteMsg(String name) {
    return '確定刪除上游預設「$name」嗎？';
  }

  @override
  String get upstreamDeleteTitle => '刪除預設';

  @override
  String get upstreamEditPreset => '編輯上游預設';

  @override
  String get upstreamEmptySub => '可將常用代理伺服器儲存為預設，一鍵切換。';

  @override
  String get upstreamEmptyTitle => '暫無上游預設';

  @override
  String get upstreamFallbackDirect => '上游不可用時自動回退直連';

  @override
  String upstreamLatencySuffix(int ms) {
    return '（延遲 ${ms}ms）';
  }

  @override
  String get upstreamModeAllow => '僅命中走上游';

  @override
  String get upstreamModeBypass => '命中繞開上游';

  @override
  String get upstreamNeedAddr => '請先填寫上游代理位址';

  @override
  String get upstreamNewPreset => '新增上游預設';

  @override
  String get upstreamPresetName => '預設名稱';

  @override
  String upstreamPresetsSec(int count) {
    return '常用預設 ($count)';
  }

  @override
  String get upstreamProxyAddr => '代理位址';

  @override
  String get upstreamProxyAddrProto => '上游代理位址 (HTTP / SOCKS5)';

  @override
  String get upstreamRetryConnect => '重試連線';

  @override
  String get upstreamRulesAllowLabel => '走上游的網域規則（留空 = 全部走上游）';

  @override
  String get upstreamRulesBypassLabel => '繞開上游直連的網域規則（每行一條）';

  @override
  String get upstreamRulesHintEmptyAll => '網域分流規則（留空表示全部走上游）';

  @override
  String get upstreamSaveConfigTip => '儲存設定';

  @override
  String get upstreamSaved => '已儲存上游代理設定';

  @override
  String get upstreamStateDegraded => '上游代理不可達（已降級直連）';

  @override
  String get upstreamStateDirect => '目前直連（未啟用上游代理）';

  @override
  String get upstreamStateFailed => '上游代理連線失敗（嚴格模式）';

  @override
  String get upstreamStateOk => '上游代理執行正常';

  @override
  String get upstreamTagGlobal => '全域';

  @override
  String get upstreamTagRules => '分流';

  @override
  String get upstreamTestBtn => '測試連通性';

  @override
  String upstreamTestFail(String err) {
    return '連線失敗：$err';
  }

  @override
  String upstreamTestOk(String latency) {
    return '連線正常$latency';
  }

  @override
  String get upstreamTitle => '上游代理與預設';

  @override
  String get upstreamUnreachable => '無法連線';

  @override
  String get wsActionDrop => '丟棄';

  @override
  String get wsActionForward => '放行';

  @override
  String wsBinaryFrameSize(String size) {
    return '[二進位幀 · $size]';
  }

  @override
  String wsBinaryFrameTapHex(String size) {
    return '[二進位幀 · $size] 點擊檢視 Hex';
  }

  @override
  String wsBinaryShort(String size) {
    return '[二進位 · $size]';
  }

  @override
  String get wsCloseDefault => 'CLOSE 連線關閉';

  @override
  String get wsCollapse => '收合';

  @override
  String get wsConnClosed => '連線已關閉';

  @override
  String get wsConnOpen => '連線活躍';

  @override
  String get wsCopiedMsg => '已複製訊息內容';

  @override
  String get wsDirDown => '下行 ↓';

  @override
  String get wsDirRecvLabel => '接收 ↓';

  @override
  String get wsDirRecvShort => '接收';

  @override
  String get wsDirSentLabel => '傳送 ↑';

  @override
  String get wsDirSentShort => '傳送';

  @override
  String get wsDirToClient => '下發用戶端 ↓';

  @override
  String get wsDirToServer => '發往伺服端 ↑';

  @override
  String get wsDirUp => '上行 ↑';

  @override
  String wsDroppedSuffix(int count) {
    return ' (已淘汰 $count)';
  }

  @override
  String get wsEmptyData => '<空資料>';

  @override
  String get wsEmptyMessage => '<空訊息>';

  @override
  String get wsEmptyPayload => '<空載荷>';

  @override
  String get wsEmptySub => '連線建立後收發的訊息將自動按增量即時展示在這裡。';

  @override
  String get wsEmptyTitle => '暫無 WebSocket 訊息幀';

  @override
  String get wsExpandFull => '展開全文';

  @override
  String get wsFilterDownOnly => '僅接收 ↓';

  @override
  String get wsFilterUpOnly => '僅傳送 ↑';

  @override
  String wsHexTruncated(int len) {
    return '…（共 $len B，僅預覽前 1KB）';
  }

  @override
  String get wsHideHeartbeat => '隱藏心跳 (PING/PONG)';

  @override
  String get wsHintBase64Frame => '輸入 Base64 二進位幀…';

  @override
  String get wsHintTextFrame => '輸入要傳送的文字/JSON 幀…';

  @override
  String wsHoldBannerTitle(int count) {
    return '掛起攔截中 ($count 幀)';
  }

  @override
  String get wsHoldExpired => '該掛起幀已逾時或已被處置';

  @override
  String get wsHoldOff => '已關閉 WS 幀攔截';

  @override
  String get wsHoldOn => '已開啟 WS 幀攔截';

  @override
  String get wsHoldToggle => '攔截掛起';

  @override
  String get wsInjected => '已注入傳送 WebSocket 幀';

  @override
  String get wsNoMatchSub => '可嘗試清空搜尋詞或取消心跳/方向篩選。';

  @override
  String get wsNoMatchTitle => '沒有比對目前篩選的訊息';

  @override
  String wsOpFailed(String err) {
    return '操作失敗：$err';
  }

  @override
  String get wsPanelTitle => 'WS 主動發幀 & 攔截';

  @override
  String wsPanelTitleActive(String pending) {
    return 'WS 主動發幀 & 攔截（攔截中$pending）';
  }

  @override
  String wsPendingSuffix(int count) {
    return ' · $count 幀掛起';
  }

  @override
  String get wsSearchHint => '搜尋 WebSocket 訊息內容…';

  @override
  String get wsSendBtn => '傳送';

  @override
  String wsSendFailed(String err) {
    return '傳送失敗：$err';
  }

  @override
  String wsSetFailed(String err) {
    return '設定失敗：$err';
  }

  @override
  String wsStatusSummary(String state, int total, String dropped) {
    return '$state · 共 $total 幀$dropped';
  }

  @override
  String get wsViewChat => '對話氣泡';

  @override
  String get wsViewList => '清單';

  @override
  String get wsZippedTag => ' · 已解壓';
}
