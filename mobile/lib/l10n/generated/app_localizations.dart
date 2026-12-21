import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:intl/intl.dart' as intl;

import 'app_localizations_en.dart';
import 'app_localizations_ja.dart';
import 'app_localizations_ko.dart';
import 'app_localizations_zh.dart';

// ignore_for_file: type=lint

/// Callers can lookup localized strings with an instance of AppLocalizations
/// returned by `AppLocalizations.of(context)`.
///
/// Applications need to include `AppLocalizations.delegate()` in their app's
/// `localizationDelegates` list, and the locales they support in the app's
/// `supportedLocales` list. For example:
///
/// ```dart
/// import 'generated/app_localizations.dart';
///
/// return MaterialApp(
///   localizationsDelegates: AppLocalizations.localizationsDelegates,
///   supportedLocales: AppLocalizations.supportedLocales,
///   home: MyApplicationHome(),
/// );
/// ```
///
/// ## Update pubspec.yaml
///
/// Please make sure to update your pubspec.yaml to include the following
/// packages:
///
/// ```yaml
/// dependencies:
///   # Internationalization support.
///   flutter_localizations:
///     sdk: flutter
///   intl: any # Use the pinned version from flutter_localizations
///
///   # Rest of dependencies
/// ```
///
/// ## iOS Applications
///
/// iOS applications define key application metadata, including supported
/// locales, in an Info.plist file that is built into the application bundle.
/// To configure the locales supported by your app, you’ll need to edit this
/// file.
///
/// First, open your project’s ios/Runner.xcworkspace Xcode workspace file.
/// Then, in the Project Navigator, open the Info.plist file under the Runner
/// project’s Runner folder.
///
/// Next, select the Information Property List item, select Add Item from the
/// Editor menu, then select Localizations from the pop-up menu.
///
/// Select and expand the newly-created Localizations item then, for each
/// locale your application supports, add a new item and select the locale
/// you wish to add from the pop-up menu in the Value field. This list should
/// be consistent with the languages listed in the AppLocalizations.supportedLocales
/// property.
abstract class AppLocalizations {
  AppLocalizations(String locale)
    : localeName = intl.Intl.canonicalizedLocale(locale.toString());

  final String localeName;

  static AppLocalizations? of(BuildContext context) {
    return Localizations.of<AppLocalizations>(context, AppLocalizations);
  }

  static const LocalizationsDelegate<AppLocalizations> delegate =
      _AppLocalizationsDelegate();

  /// A list of this localizations delegate along with the default localizations
  /// delegates.
  ///
  /// Returns a list of localizations delegates containing this delegate along with
  /// GlobalMaterialLocalizations.delegate, GlobalCupertinoLocalizations.delegate,
  /// and GlobalWidgetsLocalizations.delegate.
  ///
  /// Additional delegates can be added by appending to this list in
  /// MaterialApp. This list does not have to be used at all if a custom list
  /// of delegates is preferred or required.
  static const List<LocalizationsDelegate<dynamic>> localizationsDelegates =
      <LocalizationsDelegate<dynamic>>[
        delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
      ];

  /// A list of this localizations delegate's supported locales.
  static const List<Locale> supportedLocales = <Locale>[
    Locale('en'),
    Locale('ja'),
    Locale('ko'),
    Locale('zh'),
    Locale('zh', 'TW'),
  ];

  /// No description provided for @commonAdd.
  ///
  /// In zh, this message translates to:
  /// **'添加'**
  String get commonAdd;

  /// No description provided for @commonAll.
  ///
  /// In zh, this message translates to:
  /// **'全部'**
  String get commonAll;

  /// No description provided for @commonAllCount.
  ///
  /// In zh, this message translates to:
  /// **'全部 ({count})'**
  String commonAllCount(int count);

  /// No description provided for @commonApply.
  ///
  /// In zh, this message translates to:
  /// **'应用'**
  String get commonApply;

  /// No description provided for @commonCancel.
  ///
  /// In zh, this message translates to:
  /// **'取消'**
  String get commonCancel;

  /// No description provided for @commonClear.
  ///
  /// In zh, this message translates to:
  /// **'清除'**
  String get commonClear;

  /// No description provided for @commonClearSearch.
  ///
  /// In zh, this message translates to:
  /// **'清空搜索'**
  String get commonClearSearch;

  /// No description provided for @commonClose.
  ///
  /// In zh, this message translates to:
  /// **'关闭'**
  String get commonClose;

  /// No description provided for @commonConfirm.
  ///
  /// In zh, this message translates to:
  /// **'确认'**
  String get commonConfirm;

  /// No description provided for @commonCopied.
  ///
  /// In zh, this message translates to:
  /// **'已复制'**
  String get commonCopied;

  /// No description provided for @commonCopiedLabel.
  ///
  /// In zh, this message translates to:
  /// **'已复制 {label}'**
  String commonCopiedLabel(String label);

  /// No description provided for @commonCopy.
  ///
  /// In zh, this message translates to:
  /// **'复制'**
  String get commonCopy;

  /// No description provided for @commonCopyFailed.
  ///
  /// In zh, this message translates to:
  /// **'复制失败'**
  String get commonCopyFailed;

  /// No description provided for @commonDelete.
  ///
  /// In zh, this message translates to:
  /// **'删除'**
  String get commonDelete;

  /// No description provided for @commonDeselectAll.
  ///
  /// In zh, this message translates to:
  /// **'取消全选'**
  String get commonDeselectAll;

  /// No description provided for @commonDesktopOnlyExport.
  ///
  /// In zh, this message translates to:
  /// **'仅桌面版支持导出'**
  String get commonDesktopOnlyExport;

  /// No description provided for @commonDisabled.
  ///
  /// In zh, this message translates to:
  /// **'未开启'**
  String get commonDisabled;

  /// No description provided for @commonDone.
  ///
  /// In zh, this message translates to:
  /// **'完成'**
  String get commonDone;

  /// No description provided for @commonEdit.
  ///
  /// In zh, this message translates to:
  /// **'编辑'**
  String get commonEdit;

  /// No description provided for @commonEnabled.
  ///
  /// In zh, this message translates to:
  /// **'已开启'**
  String get commonEnabled;

  /// No description provided for @commonExportFailed.
  ///
  /// In zh, this message translates to:
  /// **'导出失败'**
  String get commonExportFailed;

  /// No description provided for @commonFollowSystem.
  ///
  /// In zh, this message translates to:
  /// **'跟随系统'**
  String get commonFollowSystem;

  /// No description provided for @commonImportFailed.
  ///
  /// In zh, this message translates to:
  /// **'导入失败'**
  String get commonImportFailed;

  /// No description provided for @commonImportFailedErr.
  ///
  /// In zh, this message translates to:
  /// **'导入失败：{err}'**
  String commonImportFailedErr(String err);

  /// No description provided for @commonImportFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'导入失败 (HTTP {code})'**
  String commonImportFailedHttp(int code);

  /// No description provided for @commonInvalidRespFormat.
  ///
  /// In zh, this message translates to:
  /// **'响应格式异常'**
  String get commonInvalidRespFormat;

  /// No description provided for @commonManage.
  ///
  /// In zh, this message translates to:
  /// **'管理'**
  String get commonManage;

  /// No description provided for @commonNetworkErr.
  ///
  /// In zh, this message translates to:
  /// **'网络异常：{err}'**
  String commonNetworkErr(String err);

  /// No description provided for @commonNoContent.
  ///
  /// In zh, this message translates to:
  /// **'无内容'**
  String get commonNoContent;

  /// No description provided for @commonNoResponse.
  ///
  /// In zh, this message translates to:
  /// **'无响应'**
  String get commonNoResponse;

  /// No description provided for @commonNotStarted.
  ///
  /// In zh, this message translates to:
  /// **'未启动'**
  String get commonNotStarted;

  /// No description provided for @commonNothingToCopy.
  ///
  /// In zh, this message translates to:
  /// **'没有可复制的内容'**
  String get commonNothingToCopy;

  /// No description provided for @commonOff.
  ///
  /// In zh, this message translates to:
  /// **'已关'**
  String get commonOff;

  /// No description provided for @commonOn.
  ///
  /// In zh, this message translates to:
  /// **'已开'**
  String get commonOn;

  /// No description provided for @commonOpenFolderFailed.
  ///
  /// In zh, this message translates to:
  /// **'打开文件夹失败：{msg}'**
  String commonOpenFolderFailed(Object msg);

  /// No description provided for @commonParseFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'解析失败 (HTTP {code})'**
  String commonParseFailedHttp(int code);

  /// No description provided for @commonReady.
  ///
  /// In zh, this message translates to:
  /// **'已就绪'**
  String get commonReady;

  /// No description provided for @commonRefresh.
  ///
  /// In zh, this message translates to:
  /// **'刷新'**
  String get commonRefresh;

  /// No description provided for @commonReload.
  ///
  /// In zh, this message translates to:
  /// **'重新加载'**
  String get commonReload;

  /// No description provided for @commonReqFailedErr.
  ///
  /// In zh, this message translates to:
  /// **'请求失败：{err}'**
  String commonReqFailedErr(String err);

  /// No description provided for @commonRetry.
  ///
  /// In zh, this message translates to:
  /// **'重试'**
  String get commonRetry;

  /// No description provided for @commonRootCount.
  ///
  /// In zh, this message translates to:
  /// **'根目录 ({count})'**
  String commonRootCount(int count);

  /// No description provided for @commonRunning.
  ///
  /// In zh, this message translates to:
  /// **'运行中'**
  String get commonRunning;

  /// No description provided for @commonSave.
  ///
  /// In zh, this message translates to:
  /// **'保存'**
  String get commonSave;

  /// No description provided for @commonSaveFailed.
  ///
  /// In zh, this message translates to:
  /// **'保存失败：{msg}'**
  String commonSaveFailed(Object msg);

  /// No description provided for @commonSaveFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'保存失败 (HTTP {code})'**
  String commonSaveFailedHttp(int code);

  /// No description provided for @commonSaveFailedPlain.
  ///
  /// In zh, this message translates to:
  /// **'保存失败'**
  String get commonSaveFailedPlain;

  /// No description provided for @commonSavedTo.
  ///
  /// In zh, this message translates to:
  /// **'已保存到 {path}'**
  String commonSavedTo(Object path);

  /// No description provided for @commonSelectAll.
  ///
  /// In zh, this message translates to:
  /// **'全选'**
  String get commonSelectAll;

  /// No description provided for @commonSelectedCount.
  ///
  /// In zh, this message translates to:
  /// **'已选 {count} 项'**
  String commonSelectedCount(int count);

  /// No description provided for @commonShowInFolder.
  ///
  /// In zh, this message translates to:
  /// **'打开文件夹'**
  String get commonShowInFolder;

  /// No description provided for @commonStopped.
  ///
  /// In zh, this message translates to:
  /// **'已停止'**
  String get commonStopped;

  /// No description provided for @commonUnknown.
  ///
  /// In zh, this message translates to:
  /// **'未知'**
  String get commonUnknown;

  /// No description provided for @commonUnnamed.
  ///
  /// In zh, this message translates to:
  /// **'未命名'**
  String get commonUnnamed;

  /// No description provided for @commonUploadFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'上传失败 (HTTP {code})'**
  String commonUploadFailedHttp(int code);

  /// No description provided for @errInvalidJson.
  ///
  /// In zh, this message translates to:
  /// **'请求体不是合法 JSON'**
  String get errInvalidJson;

  /// No description provided for @errInvalidLocale.
  ///
  /// In zh, this message translates to:
  /// **'不支持的语言模式：{mode}'**
  String errInvalidLocale(Object mode);

  /// No description provided for @errInvalidPng.
  ///
  /// In zh, this message translates to:
  /// **'PNG 数据无效'**
  String get errInvalidPng;

  /// No description provided for @errMethodNotAllowed.
  ///
  /// In zh, this message translates to:
  /// **'不支持的请求方法'**
  String get errMethodNotAllowed;

  /// No description provided for @localeSystem.
  ///
  /// In zh, this message translates to:
  /// **'跟随系统'**
  String get localeSystem;

  /// No description provided for @aboutAllDownloads.
  ///
  /// In zh, this message translates to:
  /// **'发行产物（未匹配到当前架构专属包）'**
  String get aboutAllDownloads;

  /// 保存自定义反代并重新检查按钮
  ///
  /// In zh, this message translates to:
  /// **'应用并重试'**
  String get aboutApplyRecheck;

  /// No description provided for @aboutAutoCheckSub.
  ///
  /// In zh, this message translates to:
  /// **'每 24 小时最多静默检查一次正式版，仅显示提示徽章不弹窗打扰'**
  String get aboutAutoCheckSub;

  /// No description provided for @aboutAutoCheckTitle.
  ///
  /// In zh, this message translates to:
  /// **'启动时自动检查更新'**
  String get aboutAutoCheckTitle;

  /// 通过浏览器下载按钮
  ///
  /// In zh, this message translates to:
  /// **'浏览器'**
  String get aboutBrowserDlBtn;

  /// No description provided for @aboutCannotOpenBrowser.
  ///
  /// In zh, this message translates to:
  /// **'无法打开浏览器'**
  String get aboutCannotOpenBrowser;

  /// No description provided for @aboutCheckFailedTitle.
  ///
  /// In zh, this message translates to:
  /// **'检查更新失败'**
  String get aboutCheckFailedTitle;

  /// No description provided for @aboutCheckUpdates.
  ///
  /// In zh, this message translates to:
  /// **'检查更新'**
  String get aboutCheckUpdates;

  /// No description provided for @aboutCheckingBtn.
  ///
  /// In zh, this message translates to:
  /// **'正在检查更新…'**
  String get aboutCheckingBtn;

  /// No description provided for @aboutCheckingRelease.
  ///
  /// In zh, this message translates to:
  /// **'正在查询 GitHub 最新正式版…'**
  String get aboutCheckingRelease;

  /// No description provided for @aboutChecksumTitle.
  ///
  /// In zh, this message translates to:
  /// **'完整性校验'**
  String get aboutChecksumTitle;

  /// No description provided for @aboutCopiedEnv.
  ///
  /// In zh, this message translates to:
  /// **'已复制版本与环境信息'**
  String get aboutCopiedEnv;

  /// No description provided for @aboutCopiedEnvOpening.
  ///
  /// In zh, this message translates to:
  /// **'已复制环境信息，正在打开 GitHub Issues'**
  String get aboutCopiedEnvOpening;

  /// No description provided for @aboutCopiedKv.
  ///
  /// In zh, this message translates to:
  /// **'已复制{label}：{val}'**
  String aboutCopiedKv(String label, String val);

  /// No description provided for @aboutCopiedLinkSuffix.
  ///
  /// In zh, this message translates to:
  /// **'{err}，已将链接复制到剪贴板'**
  String aboutCopiedLinkSuffix(String err);

  /// No description provided for @aboutCopyEnvOpenIssue.
  ///
  /// In zh, this message translates to:
  /// **'复制环境信息并前往反馈'**
  String get aboutCopyEnvOpenIssue;

  /// No description provided for @aboutCopyEnvOpenIssueSub.
  ///
  /// In zh, this message translates to:
  /// **'自动复制版本、机型、ABI 与内核状态后打开 GitHub Issues'**
  String get aboutCopyEnvOpenIssueSub;

  /// No description provided for @aboutCopyEnvShort.
  ///
  /// In zh, this message translates to:
  /// **'复制环境'**
  String get aboutCopyEnvShort;

  /// 自定义反代前缀输入框提示
  ///
  /// In zh, this message translates to:
  /// **'输入自定义镜像前缀（以 / 结尾）'**
  String get aboutCustomMirrorHint;

  /// No description provided for @aboutDevBuildBadge.
  ///
  /// In zh, this message translates to:
  /// **'当前为开发构建 · 最新正式版 {ver}'**
  String aboutDevBuildBadge(String ver);

  /// No description provided for @aboutDevBuildLatest.
  ///
  /// In zh, this message translates to:
  /// **'当前为开发构建，最新正式版 {ver}'**
  String aboutDevBuildLatest(String ver);

  /// 当前下载尝试线路
  ///
  /// In zh, this message translates to:
  /// **'线路 {cur}/{total} · {src}'**
  String aboutDlAttempt(int cur, int total, String src);

  /// 取消下载按钮
  ///
  /// In zh, this message translates to:
  /// **'取消下载'**
  String get aboutDlCancelBtn;

  /// 下载并校验完成
  ///
  /// In zh, this message translates to:
  /// **'SHA256 校验通过，可立即安装'**
  String get aboutDlDoneVerified;

  /// 带总大小的下载进度文案
  ///
  /// In zh, this message translates to:
  /// **'下载中 {pct}%（{done} / {total} · {speed}）'**
  String aboutDlProgress(int pct, String done, String total, String speed);

  /// 无总大小的下载进度文案
  ///
  /// In zh, this message translates to:
  /// **'下载中 {done}（{speed}）'**
  String aboutDlProgressNosize(String done, String speed);

  /// 复用缓存已校验 APK
  ///
  /// In zh, this message translates to:
  /// **'已复用本地缓存中校验通过的安装包'**
  String get aboutDlReused;

  /// 正在连接下载源提示
  ///
  /// In zh, this message translates to:
  /// **'正在连接下载源…'**
  String get aboutDlStarting;

  /// 正在校验 SHA256
  ///
  /// In zh, this message translates to:
  /// **'正在校验 SHA256…'**
  String get aboutDlVerifying;

  /// No description provided for @aboutDownloadBtn.
  ///
  /// In zh, this message translates to:
  /// **'下载'**
  String get aboutDownloadBtn;

  /// No description provided for @aboutEnvCardTitle.
  ///
  /// In zh, this message translates to:
  /// **'版本与环境信息'**
  String get aboutEnvCardTitle;

  /// No description provided for @aboutFeedbackItemSub.
  ///
  /// In zh, this message translates to:
  /// **'提交 Bug 报告或功能建议（支持附带环境信息）'**
  String get aboutFeedbackItemSub;

  /// No description provided for @aboutFeedbackSub.
  ///
  /// In zh, this message translates to:
  /// **'提 Issue 时附上环境信息可显著加快定位速度'**
  String get aboutFeedbackSub;

  /// No description provided for @aboutFeedbackTitle.
  ///
  /// In zh, this message translates to:
  /// **'问题反馈'**
  String get aboutFeedbackTitle;

  /// No description provided for @aboutFooterTagline.
  ///
  /// In zh, this message translates to:
  /// **'{ver} · 仅限合法授权调试使用'**
  String aboutFooterTagline(String ver);

  /// No description provided for @aboutFoundNewVer.
  ///
  /// In zh, this message translates to:
  /// **'发现新版本 {ver}'**
  String aboutFoundNewVer(String ver);

  /// No description provided for @aboutGithubHome.
  ///
  /// In zh, this message translates to:
  /// **'GitHub 项目主页'**
  String get aboutGithubHome;

  /// No description provided for @aboutIgnoreVerBtn.
  ///
  /// In zh, this message translates to:
  /// **'忽略此版本'**
  String get aboutIgnoreVerBtn;

  /// No description provided for @aboutIgnoredVerSub.
  ///
  /// In zh, this message translates to:
  /// **'不再在设置卡片与导航栏显示该版本提醒'**
  String get aboutIgnoredVerSub;

  /// No description provided for @aboutIgnoredVerTitle.
  ///
  /// In zh, this message translates to:
  /// **'已忽略版本 {ver}'**
  String aboutIgnoredVerTitle(String ver);

  /// 应用内下载并校验安装按钮
  ///
  /// In zh, this message translates to:
  /// **'下载安装'**
  String get aboutInappDlBtn;

  /// 校验通过后立即安装按钮
  ///
  /// In zh, this message translates to:
  /// **'立即安装'**
  String get aboutInstallNowBtn;

  /// No description provided for @aboutLastCheck.
  ///
  /// In zh, this message translates to:
  /// **'上次检查：{time}'**
  String aboutLastCheck(String time);

  /// No description provided for @aboutLastCheckFailed.
  ///
  /// In zh, this message translates to:
  /// **'上次检查失败 · 点击重新检查'**
  String get aboutLastCheckFailed;

  /// No description provided for @aboutLblCoreEngine.
  ///
  /// In zh, this message translates to:
  /// **'内核引擎'**
  String get aboutLblCoreEngine;

  /// No description provided for @aboutLblDevice.
  ///
  /// In zh, this message translates to:
  /// **'设备型号'**
  String get aboutLblDevice;

  /// No description provided for @aboutLblLicense.
  ///
  /// In zh, this message translates to:
  /// **'开源协议'**
  String get aboutLblLicense;

  /// No description provided for @aboutLblPackage.
  ///
  /// In zh, this message translates to:
  /// **'应用包名'**
  String get aboutLblPackage;

  /// No description provided for @aboutLblPlatform.
  ///
  /// In zh, this message translates to:
  /// **'运行平台'**
  String get aboutLblPlatform;

  /// No description provided for @aboutLblSignature.
  ///
  /// In zh, this message translates to:
  /// **'签名状态'**
  String get aboutLblSignature;

  /// No description provided for @aboutLblVersion.
  ///
  /// In zh, this message translates to:
  /// **'当前版本'**
  String get aboutLblVersion;

  /// No description provided for @aboutLicCopiedAll.
  ///
  /// In zh, this message translates to:
  /// **'已复制许可全文'**
  String get aboutLicCopiedAll;

  /// No description provided for @aboutLicCopyAll.
  ///
  /// In zh, this message translates to:
  /// **'复制全文'**
  String get aboutLicCopyAll;

  /// No description provided for @aboutLicFlutterSub.
  ///
  /// In zh, this message translates to:
  /// **'查看框架与社区依赖库的完整授权文本'**
  String get aboutLicFlutterSub;

  /// No description provided for @aboutLicFlutterTitle.
  ///
  /// In zh, this message translates to:
  /// **'Flutter 与 Dart 依赖许可'**
  String get aboutLicFlutterTitle;

  /// No description provided for @aboutLicMitSub.
  ///
  /// In zh, this message translates to:
  /// **'读取 APK 内置的 LICENSE 全文'**
  String get aboutLicMitSub;

  /// No description provided for @aboutLicMitTitle.
  ///
  /// In zh, this message translates to:
  /// **'项目开源协议（MIT License）'**
  String get aboutLicMitTitle;

  /// No description provided for @aboutLicReadFail.
  ///
  /// In zh, this message translates to:
  /// **'未能读取许可文件'**
  String get aboutLicReadFail;

  /// No description provided for @aboutLicRepoOnline.
  ///
  /// In zh, this message translates to:
  /// **'在线查看源代码仓库'**
  String get aboutLicRepoOnline;

  /// No description provided for @aboutLicThirdSub.
  ///
  /// In zh, this message translates to:
  /// **'读取 APK 内置的 THIRD_PARTY_NOTICES.md'**
  String get aboutLicThirdSub;

  /// No description provided for @aboutLicThirdTitle.
  ///
  /// In zh, this message translates to:
  /// **'第三方开源组件声明'**
  String get aboutLicThirdTitle;

  /// No description provided for @aboutLicViewMd.
  ///
  /// In zh, this message translates to:
  /// **'排版视图'**
  String get aboutLicViewMd;

  /// No description provided for @aboutLicViewRaw.
  ///
  /// In zh, this message translates to:
  /// **'查看原文'**
  String get aboutLicViewRaw;

  /// No description provided for @aboutLicensesSub.
  ///
  /// In zh, this message translates to:
  /// **'MIT 协议、第三方组件声明与 Flutter 依赖许可'**
  String get aboutLicensesSub;

  /// No description provided for @aboutLicensesTitle.
  ///
  /// In zh, this message translates to:
  /// **'开源许可'**
  String get aboutLicensesTitle;

  /// No description provided for @aboutNewVerFound.
  ///
  /// In zh, this message translates to:
  /// **'发现新版本 {ver} · {time}'**
  String aboutNewVerFound(String ver, String time);

  /// No description provided for @aboutNoBrowserCopied.
  ///
  /// In zh, this message translates to:
  /// **'无法调用系统浏览器，已将链接复制到剪贴板'**
  String get aboutNoBrowserCopied;

  /// 打开国内镜像发布页按钮
  ///
  /// In zh, this message translates to:
  /// **'国内镜像页'**
  String get aboutOpenCnReleases;

  /// No description provided for @aboutOpenIssuesDirect.
  ///
  /// In zh, this message translates to:
  /// **'直接打开 GitHub Issues'**
  String get aboutOpenIssuesDirect;

  /// No description provided for @aboutOpenIssuesDirectSub.
  ///
  /// In zh, this message translates to:
  /// **'前往问题与建议模板选择页'**
  String get aboutOpenIssuesDirectSub;

  /// 打开官方原链按钮
  ///
  /// In zh, this message translates to:
  /// **'打开官方原链'**
  String get aboutOpenOfficialBtn;

  /// No description provided for @aboutOpenReleaseOne.
  ///
  /// In zh, this message translates to:
  /// **'前往 Release 页面'**
  String get aboutOpenReleaseOne;

  /// No description provided for @aboutOpenReleasesAll.
  ///
  /// In zh, this message translates to:
  /// **'前往 Releases 页面'**
  String get aboutOpenReleasesAll;

  /// No description provided for @aboutOtherPlatforms.
  ///
  /// In zh, this message translates to:
  /// **'其他平台产物（{count} 项）'**
  String aboutOtherPlatforms(int count);

  /// No description provided for @aboutPillAbi.
  ///
  /// In zh, this message translates to:
  /// **'架构 {abi}'**
  String aboutPillAbi(String abi);

  /// No description provided for @aboutPillCurrent.
  ///
  /// In zh, this message translates to:
  /// **'当前 {tag}'**
  String aboutPillCurrent(String tag);

  /// No description provided for @aboutPillLatest.
  ///
  /// In zh, this message translates to:
  /// **'最新 {tag}'**
  String aboutPillLatest(String tag);

  /// 直连胶囊
  ///
  /// In zh, this message translates to:
  /// **'直连'**
  String get aboutPillProxyDirect;

  /// 通过系统代理胶囊
  ///
  /// In zh, this message translates to:
  /// **'系统代理'**
  String get aboutPillProxySystem;

  /// 通过二级代理胶囊
  ///
  /// In zh, this message translates to:
  /// **'二级代理'**
  String get aboutPillProxyUpstream;

  /// No description provided for @aboutPillPublished.
  ///
  /// In zh, this message translates to:
  /// **'发布 {date}'**
  String aboutPillPublished(String date);

  /// 命中更新源胶囊
  ///
  /// In zh, this message translates to:
  /// **'来源 {src}'**
  String aboutPillSource(String src);

  /// No description provided for @aboutPrivDiscBody.
  ///
  /// In zh, this message translates to:
  /// **'Qing 基于 MIT License 开源提供，不对软件的适用性或无缺陷作任何明示或默示担保。请仅在你拥有或获得明确授权的设备、网络与应用上进行调试测试，严禁用于任何违法违规用途。'**
  String get aboutPrivDiscBody;

  /// No description provided for @aboutPrivDiscTitle.
  ///
  /// In zh, this message translates to:
  /// **'开源许可与免责声明'**
  String get aboutPrivDiscTitle;

  /// No description provided for @aboutPrivLocalBody.
  ///
  /// In zh, this message translates to:
  /// **'本工具的所有流量捕获、HTTPS 解密、规则重写与会话历史默认均在你的设备本地处理与存储，不会向开发者或任何第三方服务器上传抓包内容。在协同模式下，流量仅发送至你主动配对的桌面端地址。'**
  String get aboutPrivLocalBody;

  /// No description provided for @aboutPrivLocalTitle.
  ///
  /// In zh, this message translates to:
  /// **'本地抓包与零上传'**
  String get aboutPrivLocalTitle;

  /// No description provided for @aboutPrivNoTelBody.
  ///
  /// In zh, this message translates to:
  /// **'应用不包含任何广告 SDK、行为埋点、崩溃遥测或设备画像上报逻辑。所有运行偏好（主题、强调色、过滤规则、配对信息等）均仅保存在本机应用私有目录中。'**
  String get aboutPrivNoTelBody;

  /// No description provided for @aboutPrivNoTelTitle.
  ///
  /// In zh, this message translates to:
  /// **'无遥测与广告'**
  String get aboutPrivNoTelTitle;

  /// No description provided for @aboutPrivPermBody.
  ///
  /// In zh, this message translates to:
  /// **'• VPN 权限：用于本机流量接管与分析；\n• 应用列表查询：仅用于「分应用抓包过滤」与展示请求来源应用；\n• 相机权限：仅在协同扫码配对桌面端时按需申请；\n• 悬浮窗 / 通知权限：仅用于抓包状态展示与断点快捷操作。'**
  String get aboutPrivPermBody;

  /// No description provided for @aboutPrivPermTitle.
  ///
  /// In zh, this message translates to:
  /// **'系统权限用途说明'**
  String get aboutPrivPermTitle;

  /// No description provided for @aboutPrivSecSub.
  ///
  /// In zh, this message translates to:
  /// **'了解漏洞报告与安全响应流程'**
  String get aboutPrivSecSub;

  /// No description provided for @aboutPrivSecTitle.
  ///
  /// In zh, this message translates to:
  /// **'查看项目安全策略（SECURITY.md）'**
  String get aboutPrivSecTitle;

  /// No description provided for @aboutPrivUpdBody.
  ///
  /// In zh, this message translates to:
  /// **'仅在启用「启动时自动检查更新」或你手动点击「检查更新」时，应用才会向 GitHub 官方接口（api.github.com）发起一次只读 GET 请求以获取最新正式版信息；不携带任何账号凭据、设备唯一标识或抓包数据。你可随时在「关于」页关闭自动检查。'**
  String get aboutPrivUpdBody;

  /// No description provided for @aboutPrivUpdTitle.
  ///
  /// In zh, this message translates to:
  /// **'检查更新联网说明'**
  String get aboutPrivUpdTitle;

  /// No description provided for @aboutPrivacySub.
  ///
  /// In zh, this message translates to:
  /// **'本地抓包数据说明、无遥测政策与免责声明'**
  String get aboutPrivacySub;

  /// No description provided for @aboutPrivacyTitle.
  ///
  /// In zh, this message translates to:
  /// **'隐私与合规说明'**
  String get aboutPrivacyTitle;

  /// No description provided for @aboutRateLimited.
  ///
  /// In zh, this message translates to:
  /// **'请求频率受限'**
  String get aboutRateLimited;

  /// No description provided for @aboutRecDownloads.
  ///
  /// In zh, this message translates to:
  /// **'推荐下载（已匹配当前设备架构）'**
  String get aboutRecDownloads;

  /// No description provided for @aboutRecheck.
  ///
  /// In zh, this message translates to:
  /// **'重新检查'**
  String get aboutRecheck;

  /// No description provided for @aboutRecommendedBadge.
  ///
  /// In zh, this message translates to:
  /// **'推荐'**
  String get aboutRecommendedBadge;

  /// No description provided for @aboutReleaseNotesTitle.
  ///
  /// In zh, this message translates to:
  /// **'更新说明'**
  String get aboutReleaseNotesTitle;

  /// No description provided for @aboutReleasesPage.
  ///
  /// In zh, this message translates to:
  /// **'Releases 发行页'**
  String get aboutReleasesPage;

  /// No description provided for @aboutReleasesSub.
  ///
  /// In zh, this message translates to:
  /// **'查看全部历史版本、校验和与多平台安装包'**
  String get aboutReleasesSub;

  /// SHA256 已校验徽标
  ///
  /// In zh, this message translates to:
  /// **'SHA256 已校验'**
  String get aboutShaVerifiedBadge;

  /// 移动端更新源标签
  ///
  /// In zh, this message translates to:
  /// **'更新源'**
  String get aboutSourceLabel;

  /// 更新源模式：自动
  ///
  /// In zh, this message translates to:
  /// **'自动'**
  String get aboutSrcAuto;

  /// 更新源模式：国内加速
  ///
  /// In zh, this message translates to:
  /// **'国内加速'**
  String get aboutSrcCn;

  /// 更新源模式：自定义反代
  ///
  /// In zh, this message translates to:
  /// **'自定义'**
  String get aboutSrcCustom;

  /// 更新源模式：GitHub 直连
  ///
  /// In zh, this message translates to:
  /// **'GitHub 直连'**
  String get aboutSrcGithub;

  /// 更新源名称：CNB 国内直链
  ///
  /// In zh, this message translates to:
  /// **'CNB 国内直链'**
  String get aboutSrcNameCnb;

  /// 更新源名称：自定义反代
  ///
  /// In zh, this message translates to:
  /// **'自定义镜像'**
  String get aboutSrcNameCustom;

  /// 更新源名称：GitHub 原链
  ///
  /// In zh, this message translates to:
  /// **'GitHub 原链'**
  String get aboutSrcNameGithub;

  /// 更新源名称：GitHub API
  ///
  /// In zh, this message translates to:
  /// **'GitHub API'**
  String get aboutSrcNameGithubApi;

  /// 更新源名称：GitHub Raw
  ///
  /// In zh, this message translates to:
  /// **'GitHub Raw'**
  String get aboutSrcNameGithubRaw;

  /// 更新源名称：jsDelivr CDN
  ///
  /// In zh, this message translates to:
  /// **'国内 CDN (jsDelivr)'**
  String get aboutSrcNameJsdelivrCdn;

  /// 更新源名称：Fastly CDN
  ///
  /// In zh, this message translates to:
  /// **'国内 CDN (Fastly)'**
  String get aboutSrcNameJsdelivrFastly;

  /// 更新源名称：公益加速镜像
  ///
  /// In zh, this message translates to:
  /// **'公益加速镜像'**
  String get aboutSrcNameMirror;

  /// 更新源名称：GitHub Pages
  ///
  /// In zh, this message translates to:
  /// **'GitHub Pages'**
  String get aboutSrcNamePages;

  /// No description provided for @aboutTitle.
  ///
  /// In zh, this message translates to:
  /// **'关于'**
  String get aboutTitle;

  /// No description provided for @aboutUnsignedBadge.
  ///
  /// In zh, this message translates to:
  /// **'未签名'**
  String get aboutUnsignedBadge;

  /// No description provided for @aboutUnsignedWarn.
  ///
  /// In zh, this message translates to:
  /// **'提示：当前产物标注为未签名（unsigned），无法直接覆盖安装正式签名版；安装前请核对签名来源。'**
  String get aboutUnsignedWarn;

  /// No description provided for @aboutUpToDate.
  ///
  /// In zh, this message translates to:
  /// **'已是最新版本 · {time}'**
  String aboutUpToDate(String time);

  /// No description provided for @aboutUpToDateTitle.
  ///
  /// In zh, this message translates to:
  /// **'当前已是最新版本'**
  String get aboutUpToDateTitle;

  /// No description provided for @aboutValDesktopCollab.
  ///
  /// In zh, this message translates to:
  /// **'桌面端协同'**
  String get aboutValDesktopCollab;

  /// No description provided for @aboutValLocalStandalone.
  ///
  /// In zh, this message translates to:
  /// **'本机单体'**
  String get aboutValLocalStandalone;

  /// 移动端已是最新版本时折叠展示当前版本更新说明的标题
  ///
  /// In zh, this message translates to:
  /// **'查看当前版本更新说明'**
  String get aboutViewCurNotes;

  /// 移动端已是最新版本时折叠展示安装包列表的标题
  ///
  /// In zh, this message translates to:
  /// **'重新下载 / 查看安装包（{count} 项）'**
  String aboutViewCurPkgs(int count);

  /// No description provided for @aboutViewNewVer.
  ///
  /// In zh, this message translates to:
  /// **'查看新版本 {ver}'**
  String aboutViewNewVer(String ver);

  /// No description provided for @accentBlue.
  ///
  /// In zh, this message translates to:
  /// **'蓝色'**
  String get accentBlue;

  /// No description provided for @accentBrown.
  ///
  /// In zh, this message translates to:
  /// **'棕色'**
  String get accentBrown;

  /// No description provided for @accentChocolate.
  ///
  /// In zh, this message translates to:
  /// **'巧克力'**
  String get accentChocolate;

  /// No description provided for @accentCoral.
  ///
  /// In zh, this message translates to:
  /// **'珊瑚色'**
  String get accentCoral;

  /// No description provided for @accentDefaultYellow.
  ///
  /// In zh, this message translates to:
  /// **'默认黄'**
  String get accentDefaultYellow;

  /// No description provided for @accentForestGreen.
  ///
  /// In zh, this message translates to:
  /// **'森绿色'**
  String get accentForestGreen;

  /// No description provided for @accentGraphite.
  ///
  /// In zh, this message translates to:
  /// **'石墨灰'**
  String get accentGraphite;

  /// No description provided for @accentGreen.
  ///
  /// In zh, this message translates to:
  /// **'绿色'**
  String get accentGreen;

  /// No description provided for @accentIndigo.
  ///
  /// In zh, this message translates to:
  /// **'靛青色'**
  String get accentIndigo;

  /// No description provided for @accentOlive.
  ///
  /// In zh, this message translates to:
  /// **'橄榄色'**
  String get accentOlive;

  /// No description provided for @accentOrange.
  ///
  /// In zh, this message translates to:
  /// **'橙色'**
  String get accentOrange;

  /// No description provided for @accentPink.
  ///
  /// In zh, this message translates to:
  /// **'粉色'**
  String get accentPink;

  /// No description provided for @accentPurple.
  ///
  /// In zh, this message translates to:
  /// **'紫色'**
  String get accentPurple;

  /// No description provided for @accentRed.
  ///
  /// In zh, this message translates to:
  /// **'红色'**
  String get accentRed;

  /// No description provided for @accentTeal.
  ///
  /// In zh, this message translates to:
  /// **'青色'**
  String get accentTeal;

  /// No description provided for @accentYellow.
  ///
  /// In zh, this message translates to:
  /// **'黄色'**
  String get accentYellow;

  /// No description provided for @appTagline.
  ///
  /// In zh, this message translates to:
  /// **'开源跨平台 HTTP/HTTPS 抓包与网络调试工具'**
  String get appTagline;

  /// No description provided for @appFilterAllModeHint.
  ///
  /// In zh, this message translates to:
  /// **'当前策略为「全部应用」（自动排除 Qing 自身，避免回环）。\n如需只抓单个测试 App 或排除聊天/系统应用，请切换为「仅抓选中」或「跳过选中」。'**
  String get appFilterAllModeHint;

  /// No description provided for @appFilterClearSelection.
  ///
  /// In zh, this message translates to:
  /// **'清空选择'**
  String get appFilterClearSelection;

  /// No description provided for @appFilterErrAllowlistEmpty.
  ///
  /// In zh, this message translates to:
  /// **'「仅抓选中」模式下请至少选择 1 个应用，或切换为「全部应用」'**
  String get appFilterErrAllowlistEmpty;

  /// No description provided for @appFilterModeAll.
  ///
  /// In zh, this message translates to:
  /// **'全部应用'**
  String get appFilterModeAll;

  /// No description provided for @appFilterModeBlacklist.
  ///
  /// In zh, this message translates to:
  /// **'跳过选中'**
  String get appFilterModeBlacklist;

  /// No description provided for @appFilterModeWhitelist.
  ///
  /// In zh, this message translates to:
  /// **'仅抓选中'**
  String get appFilterModeWhitelist;

  /// No description provided for @appFilterReapplyFallback.
  ///
  /// In zh, this message translates to:
  /// **'未完成 VPN 授权或重启未生效'**
  String get appFilterReapplyFallback;

  /// No description provided for @appFilterSaveErr.
  ///
  /// In zh, this message translates to:
  /// **'保存分应用策略失败：{err}'**
  String appFilterSaveErr(String err);

  /// No description provided for @appFilterSavedOnly.
  ///
  /// In zh, this message translates to:
  /// **'已保存分应用过滤策略'**
  String get appFilterSavedOnly;

  /// No description provided for @appFilterSavedReapplied.
  ///
  /// In zh, this message translates to:
  /// **'已保存分应用策略并重新应用到 VPN'**
  String get appFilterSavedReapplied;

  /// No description provided for @appFilterSavedRestartFail.
  ///
  /// In zh, this message translates to:
  /// **'分应用策略已保存，但重启 VPN 失败：{err}'**
  String appFilterSavedRestartFail(String err);

  /// No description provided for @appFilterSearchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索应用名称或包名…'**
  String get appFilterSearchHint;

  /// No description provided for @appFilterSelectedAppsCount.
  ///
  /// In zh, this message translates to:
  /// **'已选 {count} 个应用'**
  String appFilterSelectedAppsCount(int count);

  /// No description provided for @appFilterSystemApps.
  ///
  /// In zh, this message translates to:
  /// **'系统应用'**
  String get appFilterSystemApps;

  /// No description provided for @appFilterTitle.
  ///
  /// In zh, this message translates to:
  /// **'分应用抓包过滤'**
  String get appFilterTitle;

  /// No description provided for @appearanceAccentButton.
  ///
  /// In zh, this message translates to:
  /// **'强调色按钮效果'**
  String get appearanceAccentButton;

  /// No description provided for @appearanceAccentCustom.
  ///
  /// In zh, this message translates to:
  /// **'自定义'**
  String get appearanceAccentCustom;

  /// No description provided for @appearanceAccentHint.
  ///
  /// In zh, this message translates to:
  /// **'默认与桌面端一致为琥珀黄 #FCB334，切换后同步更新悬浮窗配色。'**
  String get appearanceAccentHint;

  /// No description provided for @appearanceAccentTitle.
  ///
  /// In zh, this message translates to:
  /// **'主题强调色'**
  String get appearanceAccentTitle;

  /// No description provided for @appearanceCustomAccentError.
  ///
  /// In zh, this message translates to:
  /// **'请输入合法 HEX（如 #1e88e5）'**
  String get appearanceCustomAccentError;

  /// No description provided for @appearanceCustomAccentLabel.
  ///
  /// In zh, this message translates to:
  /// **'十六进制颜色'**
  String get appearanceCustomAccentLabel;

  /// No description provided for @appearanceCustomAccentTitle.
  ///
  /// In zh, this message translates to:
  /// **'自定义强调色 (HEX)'**
  String get appearanceCustomAccentTitle;

  /// No description provided for @appearanceLanguage.
  ///
  /// In zh, this message translates to:
  /// **'界面语言'**
  String get appearanceLanguage;

  /// No description provided for @appearanceLanguageHint.
  ///
  /// In zh, this message translates to:
  /// **'选择「跟随系统」时将自动匹配系统语言（未支持语言回退为英文）；切换后立即生效。'**
  String get appearanceLanguageHint;

  /// No description provided for @appearancePreview.
  ///
  /// In zh, this message translates to:
  /// **'实时预览'**
  String get appearancePreview;

  /// No description provided for @appearanceThemeDark.
  ///
  /// In zh, this message translates to:
  /// **'深色'**
  String get appearanceThemeDark;

  /// No description provided for @appearanceThemeLight.
  ///
  /// In zh, this message translates to:
  /// **'浅色'**
  String get appearanceThemeLight;

  /// No description provided for @appearanceThemeMode.
  ///
  /// In zh, this message translates to:
  /// **'外观模式'**
  String get appearanceThemeMode;

  /// No description provided for @appearanceThemeSystemHint.
  ///
  /// In zh, this message translates to:
  /// **'选择「跟随系统」时将自动同步 Android 深浅色模式。'**
  String get appearanceThemeSystemHint;

  /// No description provided for @appearanceTitle.
  ///
  /// In zh, this message translates to:
  /// **'外观与主题'**
  String get appearanceTitle;

  /// No description provided for @breakpointAbortAllBtn.
  ///
  /// In zh, this message translates to:
  /// **'全部中止'**
  String get breakpointAbortAllBtn;

  /// No description provided for @breakpointAbortAllMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定中止当前全部 {count} 条挂起请求吗？'**
  String breakpointAbortAllMsg(int count);

  /// No description provided for @breakpointAbortAllTitle.
  ///
  /// In zh, this message translates to:
  /// **'全部中止挂起断点'**
  String get breakpointAbortAllTitle;

  /// No description provided for @breakpointAbortReq.
  ///
  /// In zh, this message translates to:
  /// **'中止请求'**
  String get breakpointAbortReq;

  /// No description provided for @breakpointAbortShort.
  ///
  /// In zh, this message translates to:
  /// **'中止'**
  String get breakpointAbortShort;

  /// No description provided for @breakpointAbortedCount.
  ///
  /// In zh, this message translates to:
  /// **'已中止 {count} 条挂起断点'**
  String breakpointAbortedCount(int count);

  /// No description provided for @breakpointAbortedOne.
  ///
  /// In zh, this message translates to:
  /// **'已中止该请求'**
  String get breakpointAbortedOne;

  /// No description provided for @breakpointAddField.
  ///
  /// In zh, this message translates to:
  /// **'新增字段'**
  String get breakpointAddField;

  /// No description provided for @breakpointAddParam.
  ///
  /// In zh, this message translates to:
  /// **'添加参数'**
  String get breakpointAddParam;

  /// No description provided for @breakpointAddShort.
  ///
  /// In zh, this message translates to:
  /// **'新增'**
  String get breakpointAddShort;

  /// No description provided for @breakpointApplyReplace.
  ///
  /// In zh, this message translates to:
  /// **'应用替换'**
  String get breakpointApplyReplace;

  /// No description provided for @breakpointApplyResume.
  ///
  /// In zh, this message translates to:
  /// **'应用修改并放行'**
  String get breakpointApplyResume;

  /// No description provided for @breakpointBatchDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除已选中的 {count} 条断点规则吗？此操作无法撤销。'**
  String breakpointBatchDeleteMsg(int count);

  /// No description provided for @breakpointBatchDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'批量删除断点规则'**
  String get breakpointBatchDeleteTitle;

  /// No description provided for @breakpointBodyFileReplaced.
  ///
  /// In zh, this message translates to:
  /// **'已将正文替换为文件「{name}」，点击放行后生效'**
  String breakpointBodyFileReplaced(String name);

  /// No description provided for @breakpointBodyMeta.
  ///
  /// In zh, this message translates to:
  /// **'正文：{kind} · {size}{repl}'**
  String breakpointBodyMeta(String kind, String size, String repl);

  /// No description provided for @breakpointBodyReplacedSuffix.
  ///
  /// In zh, this message translates to:
  /// **' · 已替换文件'**
  String get breakpointBodyReplacedSuffix;

  /// No description provided for @breakpointDefaultNamePrefix.
  ///
  /// In zh, this message translates to:
  /// **'断点 {target}'**
  String breakpointDefaultNamePrefix(String target);

  /// No description provided for @breakpointDeleteFolderTip.
  ///
  /// In zh, this message translates to:
  /// **'删除文件夹（规则移回根目录）'**
  String get breakpointDeleteFolderTip;

  /// No description provided for @breakpointDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除断点规则「{title}」吗？此操作无法撤销。'**
  String breakpointDeleteMsg(String title);

  /// No description provided for @breakpointDeleteRowTip.
  ///
  /// In zh, this message translates to:
  /// **'删除此行'**
  String get breakpointDeleteRowTip;

  /// No description provided for @breakpointDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除断点规则'**
  String get breakpointDeleteTitle;

  /// No description provided for @breakpointDeletedCount.
  ///
  /// In zh, this message translates to:
  /// **'已删除 {count} 条断点规则'**
  String breakpointDeletedCount(int count);

  /// No description provided for @breakpointDimAny.
  ///
  /// In zh, this message translates to:
  /// **'默认(URL)'**
  String get breakpointDimAny;

  /// No description provided for @breakpointDimHost.
  ///
  /// In zh, this message translates to:
  /// **'仅域名'**
  String get breakpointDimHost;

  /// No description provided for @breakpointDimRegex.
  ///
  /// In zh, this message translates to:
  /// **'正则表达式'**
  String get breakpointDimRegex;

  /// No description provided for @breakpointDimUrl.
  ///
  /// In zh, this message translates to:
  /// **'完整 URL'**
  String get breakpointDimUrl;

  /// No description provided for @breakpointEditFormJsonTitle.
  ///
  /// In zh, this message translates to:
  /// **'编辑表单 JSON「{name}」'**
  String breakpointEditFormJsonTitle(String name);

  /// No description provided for @breakpointEditJsonTip.
  ///
  /// In zh, this message translates to:
  /// **'作为 JSON 弹窗编辑'**
  String get breakpointEditJsonTip;

  /// No description provided for @breakpointEditPartTitle.
  ///
  /// In zh, this message translates to:
  /// **'编辑分段 #{idx}{name}'**
  String breakpointEditPartTitle(int idx, String name);

  /// No description provided for @breakpointEditResume.
  ///
  /// In zh, this message translates to:
  /// **'编辑并放行'**
  String get breakpointEditResume;

  /// No description provided for @breakpointEditText.
  ///
  /// In zh, this message translates to:
  /// **'编辑文本'**
  String get breakpointEditText;

  /// No description provided for @breakpointEditorEditTitle.
  ///
  /// In zh, this message translates to:
  /// **'编辑断点规则'**
  String get breakpointEditorEditTitle;

  /// No description provided for @breakpointEditorNewTitle.
  ///
  /// In zh, this message translates to:
  /// **'新建断点规则'**
  String get breakpointEditorNewTitle;

  /// No description provided for @breakpointEmptyMasterOff.
  ///
  /// In zh, this message translates to:
  /// **'断点总开关尚未开启'**
  String get breakpointEmptyMasterOff;

  /// No description provided for @breakpointEmptyNoPending.
  ///
  /// In zh, this message translates to:
  /// **'当前无挂起断点'**
  String get breakpointEmptyNoPending;

  /// No description provided for @breakpointEmptyPendingSub.
  ///
  /// In zh, this message translates to:
  /// **'当前默认挂起超时：{sec} 秒（右上角菜单可调）。\n后台命中断点时自动弹出高优通知并提供放行/中止操作。'**
  String breakpointEmptyPendingSub(int sec);

  /// No description provided for @breakpointEmptyResolvedHint.
  ///
  /// In zh, this message translates to:
  /// **'下方可查看最近已处置或已超时失效的断点记录。'**
  String get breakpointEmptyResolvedHint;

  /// No description provided for @breakpointEmptyRulesSub.
  ///
  /// In zh, this message translates to:
  /// **'点击右下角「新建断点」添加 URL/域名/正则或高级过滤表达式（支持请求、响应或双阶段拦截）。'**
  String get breakpointEmptyRulesSub;

  /// No description provided for @breakpointEmptyRulesTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无断点规则'**
  String get breakpointEmptyRulesTitle;

  /// No description provided for @breakpointEnableWildcard.
  ///
  /// In zh, this message translates to:
  /// **'启用通配符（* / ?）'**
  String get breakpointEnableWildcard;

  /// No description provided for @breakpointErrBytesFail.
  ///
  /// In zh, this message translates to:
  /// **'拉取正文字节失败（断点可能已超时）'**
  String get breakpointErrBytesFail;

  /// No description provided for @breakpointErrFilterSyntax.
  ///
  /// In zh, this message translates to:
  /// **'过滤表达式有误：{err}'**
  String breakpointErrFilterSyntax(String err);

  /// No description provided for @breakpointErrInvalidJson.
  ///
  /// In zh, this message translates to:
  /// **'当前正文不是合法 JSON'**
  String get breakpointErrInvalidJson;

  /// No description provided for @breakpointErrNeedFilter.
  ///
  /// In zh, this message translates to:
  /// **'请填写高级过滤表达式'**
  String get breakpointErrNeedFilter;

  /// No description provided for @breakpointErrNeedPhase.
  ///
  /// In zh, this message translates to:
  /// **'请至少勾选「请求」或「响应」其中一个阶段'**
  String get breakpointErrNeedPhase;

  /// No description provided for @breakpointErrNeedUrlMatch.
  ///
  /// In zh, this message translates to:
  /// **'请填写 URL 匹配表达式'**
  String get breakpointErrNeedUrlMatch;

  /// No description provided for @breakpointErrPartBytes.
  ///
  /// In zh, this message translates to:
  /// **'拉取分段字节失败（断点可能已超时）'**
  String get breakpointErrPartBytes;

  /// No description provided for @breakpointErrPartText.
  ///
  /// In zh, this message translates to:
  /// **'拉取分段文本失败（断点可能已超时）'**
  String get breakpointErrPartText;

  /// No description provided for @breakpointErrPreviewFail.
  ///
  /// In zh, this message translates to:
  /// **'拉取正文预览失败（断点可能已超时）'**
  String get breakpointErrPreviewFail;

  /// No description provided for @breakpointErrTextNotJson.
  ///
  /// In zh, this message translates to:
  /// **'当前文本不是合法 JSON'**
  String get breakpointErrTextNotJson;

  /// No description provided for @breakpointExecTitleReq.
  ///
  /// In zh, this message translates to:
  /// **'断点执行器 · 请求阶段'**
  String get breakpointExecTitleReq;

  /// No description provided for @breakpointExecTitleResp.
  ///
  /// In zh, this message translates to:
  /// **'断点执行器 · 响应阶段'**
  String get breakpointExecTitleResp;

  /// No description provided for @breakpointExportBinary.
  ///
  /// In zh, this message translates to:
  /// **'导出二进制'**
  String get breakpointExportBinary;

  /// No description provided for @breakpointExportedCount.
  ///
  /// In zh, this message translates to:
  /// **'已导出 {count} 条断点规则'**
  String breakpointExportedCount(int count);

  /// No description provided for @breakpointExportedFile.
  ///
  /// In zh, this message translates to:
  /// **'已导出 {name}'**
  String breakpointExportedFile(String name);

  /// No description provided for @breakpointExtended60s.
  ///
  /// In zh, this message translates to:
  /// **'已延长挂起时间 +60 秒'**
  String get breakpointExtended60s;

  /// No description provided for @breakpointFallbackName.
  ///
  /// In zh, this message translates to:
  /// **'断点'**
  String get breakpointFallbackName;

  /// No description provided for @breakpointFileFmtUnsupported.
  ///
  /// In zh, this message translates to:
  /// **'文件格式不支持'**
  String get breakpointFileFmtUnsupported;

  /// No description provided for @breakpointFilterEnterExpr.
  ///
  /// In zh, this message translates to:
  /// **'请输入过滤表达式'**
  String get breakpointFilterEnterExpr;

  /// No description provided for @breakpointFilterExprHint.
  ///
  /// In zh, this message translates to:
  /// **'例：host == \"api.example.com\" && path contains \"/pay\"'**
  String get breakpointFilterExprHint;

  /// No description provided for @breakpointFilterExprLabel.
  ///
  /// In zh, this message translates to:
  /// **'过滤表达式 (Filter)'**
  String get breakpointFilterExprLabel;

  /// No description provided for @breakpointFilterValidOk.
  ///
  /// In zh, this message translates to:
  /// **'表达式语法校验通过'**
  String get breakpointFilterValidOk;

  /// No description provided for @breakpointFirst64kText.
  ///
  /// In zh, this message translates to:
  /// **'前 64KB 文本'**
  String get breakpointFirst64kText;

  /// No description provided for @breakpointFmtEditJsonTip.
  ///
  /// In zh, this message translates to:
  /// **'格式化编辑 JSON'**
  String get breakpointFmtEditJsonTip;

  /// No description provided for @breakpointFoldersSub.
  ///
  /// In zh, this message translates to:
  /// **'支持新建、整组启停、重命名、排序与删除'**
  String get breakpointFoldersSub;

  /// No description provided for @breakpointFoldersTitle.
  ///
  /// In zh, this message translates to:
  /// **'断点文件夹管理'**
  String get breakpointFoldersTitle;

  /// No description provided for @breakpointFormFieldsSec.
  ///
  /// In zh, this message translates to:
  /// **'表单字段 ({count}) · 内嵌 JSON 支持弹窗格式化编辑'**
  String breakpointFormFieldsSec(int count);

  /// No description provided for @breakpointFormKvMode.
  ///
  /// In zh, this message translates to:
  /// **'表单键值态'**
  String get breakpointFormKvMode;

  /// No description provided for @breakpointGone.
  ///
  /// In zh, this message translates to:
  /// **'已超时或已放行'**
  String get breakpointGone;

  /// No description provided for @breakpointHeadersCountMode.
  ///
  /// In zh, this message translates to:
  /// **'{title} ({mode})'**
  String breakpointHeadersCountMode(String title, String mode);

  /// No description provided for @breakpointHexTrunc.
  ///
  /// In zh, this message translates to:
  /// **'…（仅展示前 {shown}，共 {total}）'**
  String breakpointHexTrunc(String shown, String total);

  /// No description provided for @breakpointHideHex.
  ///
  /// In zh, this message translates to:
  /// **'隐藏 Hex'**
  String get breakpointHideHex;

  /// No description provided for @breakpointHitSeqFallback.
  ///
  /// In zh, this message translates to:
  /// **'断点 #{seq}'**
  String breakpointHitSeqFallback(int seq);

  /// No description provided for @breakpointImageDecodeHint.
  ///
  /// In zh, this message translates to:
  /// **'无法解码图片，可尝试 Hex 预览或导出查看。'**
  String get breakpointImageDecodeHint;

  /// No description provided for @breakpointImagePreviewSize.
  ///
  /// In zh, this message translates to:
  /// **'图片预览 ({size})'**
  String breakpointImagePreviewSize(String size);

  /// No description provided for @breakpointImportEmpty.
  ///
  /// In zh, this message translates to:
  /// **'没有可导入的有效断点规则'**
  String get breakpointImportEmpty;

  /// No description provided for @breakpointImportInvalidJson.
  ///
  /// In zh, this message translates to:
  /// **'文件不是合法 JSON：{err}'**
  String breakpointImportInvalidJson(String err);

  /// No description provided for @breakpointImportNoList.
  ///
  /// In zh, this message translates to:
  /// **'文件中未找到断点规则列表'**
  String get breakpointImportNoList;

  /// No description provided for @breakpointImportedCount.
  ///
  /// In zh, this message translates to:
  /// **'已导入 {count} 条断点规则'**
  String breakpointImportedCount(int count);

  /// No description provided for @breakpointInterceptReq.
  ///
  /// In zh, this message translates to:
  /// **'拦截请求阶段 (Request)'**
  String get breakpointInterceptReq;

  /// No description provided for @breakpointInterceptResp.
  ///
  /// In zh, this message translates to:
  /// **'拦截响应阶段 (Response)'**
  String get breakpointInterceptResp;

  /// No description provided for @breakpointJsonFormat.
  ///
  /// In zh, this message translates to:
  /// **'JSON 格式化'**
  String get breakpointJsonFormat;

  /// No description provided for @breakpointKeyHint.
  ///
  /// In zh, this message translates to:
  /// **'字段名'**
  String get breakpointKeyHint;

  /// No description provided for @breakpointLblReqUrl.
  ///
  /// In zh, this message translates to:
  /// **'请求 URL'**
  String get breakpointLblReqUrl;

  /// No description provided for @breakpointLblStatusCode.
  ///
  /// In zh, this message translates to:
  /// **'状态码'**
  String get breakpointLblStatusCode;

  /// No description provided for @breakpointLblStatusPhrase.
  ///
  /// In zh, this message translates to:
  /// **'状态短语 (如 OK)'**
  String get breakpointLblStatusPhrase;

  /// No description provided for @breakpointLoadErrEx.
  ///
  /// In zh, this message translates to:
  /// **'读取断点配置异常：{err}'**
  String breakpointLoadErrEx(String err);

  /// No description provided for @breakpointLoadErrLock.
  ///
  /// In zh, this message translates to:
  /// **'无法从本地内核读取断点规则，已锁定写入以防覆盖原有规则。'**
  String get breakpointLoadErrLock;

  /// No description provided for @breakpointLoadFailTitle.
  ///
  /// In zh, this message translates to:
  /// **'加载断点配置失败'**
  String get breakpointLoadFailTitle;

  /// No description provided for @breakpointMatchDimLabel.
  ///
  /// In zh, this message translates to:
  /// **'匹配维度'**
  String get breakpointMatchDimLabel;

  /// No description provided for @breakpointMenuExport.
  ///
  /// In zh, this message translates to:
  /// **'导出断点 (.config)'**
  String get breakpointMenuExport;

  /// No description provided for @breakpointMenuImport.
  ///
  /// In zh, this message translates to:
  /// **'导入断点 (.config)'**
  String get breakpointMenuImport;

  /// No description provided for @breakpointMenuTimeoutSec.
  ///
  /// In zh, this message translates to:
  /// **'挂起超时 ({sec}s)'**
  String breakpointMenuTimeoutSec(int sec);

  /// No description provided for @breakpointModeAdvFilter.
  ///
  /// In zh, this message translates to:
  /// **'高级过滤表达式'**
  String get breakpointModeAdvFilter;

  /// No description provided for @breakpointModeStdUrl.
  ///
  /// In zh, this message translates to:
  /// **'标准 URL 匹配'**
  String get breakpointModeStdUrl;

  /// No description provided for @breakpointModeText.
  ///
  /// In zh, this message translates to:
  /// **'文本'**
  String get breakpointModeText;

  /// No description provided for @breakpointMoveToFolderTitle.
  ///
  /// In zh, this message translates to:
  /// **'移动 {count} 条规则到文件夹'**
  String breakpointMoveToFolderTitle(int count);

  /// No description provided for @breakpointMultipartMeta.
  ///
  /// In zh, this message translates to:
  /// **'Multipart 分段 ({count} · {size})'**
  String breakpointMultipartMeta(int count, String size);

  /// No description provided for @breakpointNoFolders.
  ///
  /// In zh, this message translates to:
  /// **'暂无断点文件夹。'**
  String get breakpointNoFolders;

  /// No description provided for @breakpointNoMatchRulesSub.
  ///
  /// In zh, this message translates to:
  /// **'可尝试清空搜索词或切换文件夹查看。'**
  String get breakpointNoMatchRulesSub;

  /// No description provided for @breakpointNoMatchRulesTitle.
  ///
  /// In zh, this message translates to:
  /// **'没有匹配的断点规则'**
  String get breakpointNoMatchRulesTitle;

  /// No description provided for @breakpointNoQueryParams.
  ///
  /// In zh, this message translates to:
  /// **'当前 URL 无 Query 参数，点右上角可添加。'**
  String get breakpointNoQueryParams;

  /// No description provided for @breakpointNonInlineBody.
  ///
  /// In zh, this message translates to:
  /// **'当前正文为非内联内容（{kind}{ct}，{size}）。'**
  String breakpointNonInlineBody(String kind, String ct, String size);

  /// No description provided for @breakpointPartFileReplaced.
  ///
  /// In zh, this message translates to:
  /// **'已将分段 #{idx} 替换为「{name}」'**
  String breakpointPartFileReplaced(int idx, String name);

  /// No description provided for @breakpointPartUpdated.
  ///
  /// In zh, this message translates to:
  /// **'已更新分段内容，点击放行后生效'**
  String get breakpointPartUpdated;

  /// No description provided for @breakpointPhaseReq.
  ///
  /// In zh, this message translates to:
  /// **'请求阶段'**
  String get breakpointPhaseReq;

  /// No description provided for @breakpointPhaseResp.
  ///
  /// In zh, this message translates to:
  /// **'响应 ({code})'**
  String breakpointPhaseResp(int code);

  /// No description provided for @breakpointPickFileReplace.
  ///
  /// In zh, this message translates to:
  /// **'选文件替换'**
  String get breakpointPickFileReplace;

  /// No description provided for @breakpointPreviewImg.
  ///
  /// In zh, this message translates to:
  /// **'预览图片'**
  String get breakpointPreviewImg;

  /// No description provided for @breakpointRawHeadersHint.
  ///
  /// In zh, this message translates to:
  /// **'每行格式 Key: Value'**
  String get breakpointRawHeadersHint;

  /// No description provided for @breakpointReadonly64kHint.
  ///
  /// In zh, this message translates to:
  /// **'只读预览（前 64KB，放行不会覆盖原报文）：'**
  String get breakpointReadonly64kHint;

  /// No description provided for @breakpointRecentResolvedSec.
  ///
  /// In zh, this message translates to:
  /// **'最近已处置 / 超时失效 ({count})'**
  String breakpointRecentResolvedSec(int count);

  /// No description provided for @breakpointRenameTitle.
  ///
  /// In zh, this message translates to:
  /// **'重命名断点规则'**
  String get breakpointRenameTitle;

  /// No description provided for @breakpointReplaceFile.
  ///
  /// In zh, this message translates to:
  /// **'替换文件'**
  String get breakpointReplaceFile;

  /// No description provided for @breakpointReplaceImagePreview.
  ///
  /// In zh, this message translates to:
  /// **'替换图片预览'**
  String get breakpointReplaceImagePreview;

  /// No description provided for @breakpointReplaceWhole.
  ///
  /// In zh, this message translates to:
  /// **'整包替换'**
  String get breakpointReplaceWhole;

  /// No description provided for @breakpointReplaceWithLocal.
  ///
  /// In zh, this message translates to:
  /// **'用本地文件替换'**
  String get breakpointReplaceWithLocal;

  /// No description provided for @breakpointReplacedTag.
  ///
  /// In zh, this message translates to:
  /// **'已替换'**
  String get breakpointReplacedTag;

  /// No description provided for @breakpointReplacedWithLocalFile.
  ///
  /// In zh, this message translates to:
  /// **'已用本地文件替换正文{suffix}'**
  String breakpointReplacedWithLocalFile(String suffix);

  /// No description provided for @breakpointResetDefault60.
  ///
  /// In zh, this message translates to:
  /// **'恢复默认(60s)'**
  String get breakpointResetDefault60;

  /// No description provided for @breakpointResumeAllBtn.
  ///
  /// In zh, this message translates to:
  /// **'全部放行'**
  String get breakpointResumeAllBtn;

  /// No description provided for @breakpointResumeRaw.
  ///
  /// In zh, this message translates to:
  /// **'原样放行'**
  String get breakpointResumeRaw;

  /// No description provided for @breakpointResumedCount.
  ///
  /// In zh, this message translates to:
  /// **'已原样放行 {count} 条挂起断点'**
  String breakpointResumedCount(int count);

  /// No description provided for @breakpointResumedOne.
  ///
  /// In zh, this message translates to:
  /// **'已原样放行'**
  String get breakpointResumedOne;

  /// No description provided for @breakpointSaveBlocked.
  ///
  /// In zh, this message translates to:
  /// **'断点配置尚未成功载入，已禁止写回以防覆盖旧规则'**
  String get breakpointSaveBlocked;

  /// No description provided for @breakpointSaveErr.
  ///
  /// In zh, this message translates to:
  /// **'保存断点配置失败：{err}'**
  String breakpointSaveErr(String err);

  /// No description provided for @breakpointSaveRuleBtn.
  ///
  /// In zh, this message translates to:
  /// **'保存断点规则'**
  String get breakpointSaveRuleBtn;

  /// No description provided for @breakpointSearchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索断点名称、URL、表达式或文件夹…'**
  String get breakpointSearchHint;

  /// No description provided for @breakpointSelectedCount.
  ///
  /// In zh, this message translates to:
  /// **'已选 {count} 条断点'**
  String breakpointSelectedCount(int count);

  /// No description provided for @breakpointShowHex.
  ///
  /// In zh, this message translates to:
  /// **'Hex 预览'**
  String get breakpointShowHex;

  /// No description provided for @breakpointStateAborted.
  ///
  /// In zh, this message translates to:
  /// **'已中止'**
  String get breakpointStateAborted;

  /// No description provided for @breakpointStateResumed.
  ///
  /// In zh, this message translates to:
  /// **'已放行'**
  String get breakpointStateResumed;

  /// No description provided for @breakpointStateTimeout.
  ///
  /// In zh, this message translates to:
  /// **'已失效'**
  String get breakpointStateTimeout;

  /// No description provided for @breakpointSwitchFormKv.
  ///
  /// In zh, this message translates to:
  /// **'切为表单键值'**
  String get breakpointSwitchFormKv;

  /// No description provided for @breakpointSwitchKvTable.
  ///
  /// In zh, this message translates to:
  /// **'切回键值表'**
  String get breakpointSwitchKvTable;

  /// No description provided for @breakpointSwitchRawText.
  ///
  /// In zh, this message translates to:
  /// **'原始文本'**
  String get breakpointSwitchRawText;

  /// No description provided for @breakpointSynced.
  ///
  /// In zh, this message translates to:
  /// **'草稿已同步'**
  String get breakpointSynced;

  /// No description provided for @breakpointSyncing.
  ///
  /// In zh, this message translates to:
  /// **'同步中…'**
  String get breakpointSyncing;

  /// No description provided for @breakpointTabPending.
  ///
  /// In zh, this message translates to:
  /// **'挂起队列 ({count})'**
  String breakpointTabPending(int count);

  /// No description provided for @breakpointTabRules.
  ///
  /// In zh, this message translates to:
  /// **'断点规则 ({count})'**
  String breakpointTabRules(int count);

  /// No description provided for @breakpointTabStatus.
  ///
  /// In zh, this message translates to:
  /// **'状态'**
  String get breakpointTabStatus;

  /// No description provided for @breakpointTabUrlParams.
  ///
  /// In zh, this message translates to:
  /// **'URL/参数'**
  String get breakpointTabUrlParams;

  /// No description provided for @breakpointTapZoomImage.
  ///
  /// In zh, this message translates to:
  /// **'轻触图片可全屏双指缩放预览'**
  String get breakpointTapZoomImage;

  /// No description provided for @breakpointTimeoutDesc.
  ///
  /// In zh, this message translates to:
  /// **'超过该时间未处置的断点将自动原样放行（范围 5~600 秒，填 0 恢复默认 60 秒）。'**
  String get breakpointTimeoutDesc;

  /// No description provided for @breakpointTimeoutResetOk.
  ///
  /// In zh, this message translates to:
  /// **'已恢复默认超时 60 秒'**
  String get breakpointTimeoutResetOk;

  /// No description provided for @breakpointTimeoutSecLabel.
  ///
  /// In zh, this message translates to:
  /// **'超时秒数'**
  String get breakpointTimeoutSecLabel;

  /// No description provided for @breakpointTimeoutSetOk.
  ///
  /// In zh, this message translates to:
  /// **'已设置断点超时为 {sec} 秒'**
  String breakpointTimeoutSetOk(int sec);

  /// No description provided for @breakpointTimeoutTitle.
  ///
  /// In zh, this message translates to:
  /// **'断点默认挂起超时'**
  String get breakpointTimeoutTitle;

  /// No description provided for @breakpointTitle.
  ///
  /// In zh, this message translates to:
  /// **'断点拦截'**
  String get breakpointTitle;

  /// No description provided for @breakpointToggledCount.
  ///
  /// In zh, this message translates to:
  /// **'已{state} {count} 条断点'**
  String breakpointToggledCount(String state, int count);

  /// No description provided for @breakpointUndo.
  ///
  /// In zh, this message translates to:
  /// **'撤销'**
  String get breakpointUndo;

  /// No description provided for @breakpointUrlHostMatch.
  ///
  /// In zh, this message translates to:
  /// **'URL / 域名匹配'**
  String get breakpointUrlHostMatch;

  /// No description provided for @breakpointValHint.
  ///
  /// In zh, this message translates to:
  /// **'字段值'**
  String get breakpointValHint;

  /// No description provided for @breakpointValidateExpr.
  ///
  /// In zh, this message translates to:
  /// **'校验表达式'**
  String get breakpointValidateExpr;

  /// No description provided for @breakpointValidating.
  ///
  /// In zh, this message translates to:
  /// **'校验中…'**
  String get breakpointValidating;

  /// No description provided for @breakpointWaitingCount.
  ///
  /// In zh, this message translates to:
  /// **'共 {count} 条等待处置'**
  String breakpointWaitingCount(int count);

  /// No description provided for @captureListAddManageDesktop.
  ///
  /// In zh, this message translates to:
  /// **'添加或管理桌面端'**
  String get captureListAddManageDesktop;

  /// No description provided for @captureListAddNote.
  ///
  /// In zh, this message translates to:
  /// **'添加备注'**
  String get captureListAddNote;

  /// No description provided for @captureListAllMarkedRead.
  ///
  /// In zh, this message translates to:
  /// **'当前列表已全部标为已阅'**
  String get captureListAllMarkedRead;

  /// No description provided for @captureListAllMethods.
  ///
  /// In zh, this message translates to:
  /// **'全部方法'**
  String get captureListAllMethods;

  /// No description provided for @captureListAppFilterTip.
  ///
  /// In zh, this message translates to:
  /// **'分应用抓包过滤'**
  String get captureListAppFilterTip;

  /// No description provided for @captureListApplyFilterSort.
  ///
  /// In zh, this message translates to:
  /// **'应用筛选与排序'**
  String get captureListApplyFilterSort;

  /// No description provided for @captureListArchiveFail.
  ///
  /// In zh, this message translates to:
  /// **'归档失败：{err}'**
  String captureListArchiveFail(String err);

  /// No description provided for @captureListArchivedCount.
  ///
  /// In zh, this message translates to:
  /// **'已归档 {count} 条会话到历史记录'**
  String captureListArchivedCount(String count);

  /// No description provided for @captureListBarDiff.
  ///
  /// In zh, this message translates to:
  /// **'对比'**
  String get captureListBarDiff;

  /// No description provided for @captureListBarHighlight.
  ///
  /// In zh, this message translates to:
  /// **'高亮'**
  String get captureListBarHighlight;

  /// No description provided for @captureListBarMarkRead.
  ///
  /// In zh, this message translates to:
  /// **'标已阅'**
  String get captureListBarMarkRead;

  /// No description provided for @captureListBarSaveHistory.
  ///
  /// In zh, this message translates to:
  /// **'存历史'**
  String get captureListBarSaveHistory;

  /// No description provided for @captureListBatchDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除已选中的 {count} 条抓包会话吗？此操作无法撤销。'**
  String captureListBatchDeleteMsg(int count);

  /// No description provided for @captureListBatchDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'批量删除会话'**
  String get captureListBatchDeleteTitle;

  /// No description provided for @captureListBatchEditNoteTitle.
  ///
  /// In zh, this message translates to:
  /// **'批量编辑备注 ({count} 条)'**
  String captureListBatchEditNoteTitle(int count);

  /// No description provided for @captureListBatchHighlightSub.
  ///
  /// In zh, this message translates to:
  /// **'将应用于已选中的 {count} 条会话'**
  String captureListBatchHighlightSub(int count);

  /// No description provided for @captureListBatchHighlightTitle.
  ///
  /// In zh, this message translates to:
  /// **'批量设置高亮'**
  String get captureListBatchHighlightTitle;

  /// No description provided for @captureListBatteryBannerNormal.
  ///
  /// In zh, this message translates to:
  /// **'建议开启「忽略电池优化」，防止切后台或息屏时 VPN 被系统省电断开'**
  String get captureListBatteryBannerNormal;

  /// No description provided for @captureListBatteryBannerRestricted.
  ///
  /// In zh, this message translates to:
  /// **'系统已限制后台运行，请解除后台限制并开启「忽略电池优化」'**
  String get captureListBatteryBannerRestricted;

  /// No description provided for @captureListBpBannerPending.
  ///
  /// In zh, this message translates to:
  /// **'断点挂起中（{count} 条），点击立即处理'**
  String captureListBpBannerPending(int count);

  /// No description provided for @captureListBtnStartCapture.
  ///
  /// In zh, this message translates to:
  /// **'开始抓包'**
  String get captureListBtnStartCapture;

  /// No description provided for @captureListBtnStopCapture.
  ///
  /// In zh, this message translates to:
  /// **'停止抓包'**
  String get captureListBtnStopCapture;

  /// No description provided for @captureListByAppLabel.
  ///
  /// In zh, this message translates to:
  /// **'按应用'**
  String get captureListByAppLabel;

  /// No description provided for @captureListCaCertMgmt.
  ///
  /// In zh, this message translates to:
  /// **'CA 证书管理'**
  String get captureListCaCertMgmt;

  /// No description provided for @captureListCaseSensitive.
  ///
  /// In zh, this message translates to:
  /// **'区分大小写 Aa'**
  String get captureListCaseSensitive;

  /// No description provided for @captureListCertMgmtBtn.
  ///
  /// In zh, this message translates to:
  /// **'证书管理'**
  String get captureListCertMgmtBtn;

  /// No description provided for @captureListChipErr.
  ///
  /// In zh, this message translates to:
  /// **'错误/4xx+'**
  String get captureListChipErr;

  /// No description provided for @captureListChipHighlighted.
  ///
  /// In zh, this message translates to:
  /// **'高亮/备注'**
  String get captureListChipHighlighted;

  /// No description provided for @captureListChipIntercepted.
  ///
  /// In zh, this message translates to:
  /// **'已拦截'**
  String get captureListChipIntercepted;

  /// No description provided for @captureListClearListFail.
  ///
  /// In zh, this message translates to:
  /// **'清空列表失败，请确认本地内核已就绪'**
  String get captureListClearListFail;

  /// No description provided for @captureListClearListMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定清空当前全部已捕获流量（共 {count} 条）吗？此操作无法撤销。'**
  String captureListClearListMsg(int count);

  /// No description provided for @captureListClearListTitle.
  ///
  /// In zh, this message translates to:
  /// **'清空当前流量列表'**
  String get captureListClearListTitle;

  /// No description provided for @captureListClearSelHighlight.
  ///
  /// In zh, this message translates to:
  /// **'清除所选高亮'**
  String get captureListClearSelHighlight;

  /// No description provided for @captureListCollabDesktopBtn.
  ///
  /// In zh, this message translates to:
  /// **'协同桌面端'**
  String get captureListCollabDesktopBtn;

  /// No description provided for @captureListCollabDisconnected.
  ///
  /// In zh, this message translates to:
  /// **'协同连接已断开'**
  String get captureListCollabDisconnected;

  /// No description provided for @captureListCollabExplain.
  ///
  /// In zh, this message translates to:
  /// **'协同模式下，手机流量经本地 TUN 携带真实应用包名直达桌面端 qing；即使电脑端当前未开抓包，点击「开始抓包」也会自动通知桌面端开启。'**
  String get captureListCollabExplain;

  /// No description provided for @captureListCollabForwardErr.
  ///
  /// In zh, this message translates to:
  /// **'协同转发异常（待恢复）'**
  String get captureListCollabForwardErr;

  /// No description provided for @captureListCollabForwarding.
  ///
  /// In zh, this message translates to:
  /// **'正在协同转发至桌面端'**
  String get captureListCollabForwarding;

  /// No description provided for @captureListCollabHealthy.
  ///
  /// In zh, this message translates to:
  /// **'桌面端连接正常 · 后台自动守护中'**
  String get captureListCollabHealthy;

  /// No description provided for @captureListCollabNotConfigured.
  ///
  /// In zh, this message translates to:
  /// **'尚未配置协同 / 外部代理地址'**
  String get captureListCollabNotConfigured;

  /// No description provided for @captureListCollabReady.
  ///
  /// In zh, this message translates to:
  /// **'协同模式就绪'**
  String get captureListCollabReady;

  /// No description provided for @captureListCollabReconnecting.
  ///
  /// In zh, this message translates to:
  /// **'正在自动重连桌面端…'**
  String get captureListCollabReconnecting;

  /// No description provided for @captureListCollabRestored.
  ///
  /// In zh, this message translates to:
  /// **'已恢复与桌面端协同抓包'**
  String get captureListCollabRestored;

  /// No description provided for @captureListCollabStopped.
  ///
  /// In zh, this message translates to:
  /// **'桌面端抓包已关闭'**
  String get captureListCollabStopped;

  /// No description provided for @captureListCollabTokenInvalid.
  ///
  /// In zh, this message translates to:
  /// **'协同连接需要更新'**
  String get captureListCollabTokenInvalid;

  /// No description provided for @captureListComboSub.
  ///
  /// In zh, this message translates to:
  /// **'支持多维组合过滤与同步桌面端保存筛选'**
  String get captureListComboSub;

  /// No description provided for @captureListComboTitle.
  ///
  /// In zh, this message translates to:
  /// **'组合筛选与排序'**
  String get captureListComboTitle;

  /// No description provided for @captureListCopiedFullUrl.
  ///
  /// In zh, this message translates to:
  /// **'已复制完整 URL'**
  String get captureListCopiedFullUrl;

  /// No description provided for @captureListCopyFullUrl.
  ///
  /// In zh, this message translates to:
  /// **'复制完整 URL'**
  String get captureListCopyFullUrl;

  /// No description provided for @captureListDeepSearchHint.
  ///
  /// In zh, this message translates to:
  /// **'例如 token、userId、^https://api\\.'**
  String get captureListDeepSearchHint;

  /// No description provided for @captureListDeepSearchLabel.
  ///
  /// In zh, this message translates to:
  /// **'搜索关键词 / 正则 / 通配符'**
  String get captureListDeepSearchLabel;

  /// No description provided for @captureListDeepSearchSub.
  ///
  /// In zh, this message translates to:
  /// **'支持深度检索请求/响应头与正文、正则与排除匹配'**
  String get captureListDeepSearchSub;

  /// No description provided for @captureListDeepSearchSummary.
  ///
  /// In zh, this message translates to:
  /// **'全文检索：{field}{neg} · 命中 {count} 条{trunc}'**
  String captureListDeepSearchSummary(
    String field,
    String neg,
    int count,
    String trunc,
  );

  /// No description provided for @captureListDeepSearchTip.
  ///
  /// In zh, this message translates to:
  /// **'内核全文搜索（头/体/正则）'**
  String get captureListDeepSearchTip;

  /// No description provided for @captureListDeepSearchTitle.
  ///
  /// In zh, this message translates to:
  /// **'内核全文搜索'**
  String get captureListDeepSearchTitle;

  /// No description provided for @captureListDeepSearching.
  ///
  /// In zh, this message translates to:
  /// **'正在内核深度检索…'**
  String get captureListDeepSearching;

  /// No description provided for @captureListDeletedFlowsCount.
  ///
  /// In zh, this message translates to:
  /// **'已删除 {count} 条会话'**
  String captureListDeletedFlowsCount(int count);

  /// No description provided for @captureListDiffBaseSetTip.
  ///
  /// In zh, this message translates to:
  /// **'已设为对比基准，长按另一条会话选择「与对比基准 Diff」'**
  String get captureListDiffBaseSetTip;

  /// No description provided for @captureListDiffMissing.
  ///
  /// In zh, this message translates to:
  /// **'所选会话已不存在，无法对比'**
  String get captureListDiffMissing;

  /// No description provided for @captureListDiffWithBase.
  ///
  /// In zh, this message translates to:
  /// **'与对比基准 Diff'**
  String get captureListDiffWithBase;

  /// No description provided for @captureListEditNoteHint.
  ///
  /// In zh, this message translates to:
  /// **'输入备注内容，留空可清除备注'**
  String get captureListEditNoteHint;

  /// No description provided for @captureListEditNoteTitle.
  ///
  /// In zh, this message translates to:
  /// **'编辑会话备注'**
  String get captureListEditNoteTitle;

  /// No description provided for @captureListEditReplay.
  ///
  /// In zh, this message translates to:
  /// **'编辑并重发 (Composer)'**
  String get captureListEditReplay;

  /// No description provided for @captureListEmptyIdleSub.
  ///
  /// In zh, this message translates to:
  /// **'支持免 Root 单体抓包、桌面端 qing 协同转发，以及状态栏快捷磁贴一键启停。'**
  String get captureListEmptyIdleSub;

  /// No description provided for @captureListEmptyIdleTitle.
  ///
  /// In zh, this message translates to:
  /// **'点击右下角「开始抓包」或下拉状态栏磁贴'**
  String get captureListEmptyIdleTitle;

  /// No description provided for @captureListEmptyListeningSub.
  ///
  /// In zh, this message translates to:
  /// **'打开任意浏览器或目标 App 发起请求即可实时显示。\n若 HTTPS 无法解密，请先在「证书」页安装根 CA。'**
  String get captureListEmptyListeningSub;

  /// No description provided for @captureListEmptyListeningTitle.
  ///
  /// In zh, this message translates to:
  /// **'正在监听流量，等待请求进入…'**
  String get captureListEmptyListeningTitle;

  /// No description provided for @captureListEnterBatchMenu.
  ///
  /// In zh, this message translates to:
  /// **'进入多选批量操作'**
  String get captureListEnterBatchMenu;

  /// No description provided for @captureListErrCountBadge.
  ///
  /// In zh, this message translates to:
  /// **'{count} 错'**
  String captureListErrCountBadge(int count);

  /// No description provided for @captureListExportFailErr.
  ///
  /// In zh, this message translates to:
  /// **'导出失败：{err}'**
  String captureListExportFailErr(String err);

  /// No description provided for @captureListExportFlowFail.
  ///
  /// In zh, this message translates to:
  /// **'导出 .flow 归档失败'**
  String get captureListExportFlowFail;

  /// No description provided for @captureListExportFlowSub.
  ///
  /// In zh, this message translates to:
  /// **'保留高亮、备注、WS/SSE 元数据'**
  String get captureListExportFlowSub;

  /// No description provided for @captureListExportFlowTitleCount.
  ///
  /// In zh, this message translates to:
  /// **'导出 .flow 归档（{count} 条）'**
  String captureListExportFlowTitleCount(int count);

  /// No description provided for @captureListExportHarFail.
  ///
  /// In zh, this message translates to:
  /// **'导出 HAR 失败'**
  String get captureListExportHarFail;

  /// No description provided for @captureListExportHarSub.
  ///
  /// In zh, this message translates to:
  /// **'通用标准格式'**
  String get captureListExportHarSub;

  /// No description provided for @captureListExportHarTitleCount.
  ///
  /// In zh, this message translates to:
  /// **'导出 HAR 1.2（{count} 条）'**
  String captureListExportHarTitleCount(int count);

  /// No description provided for @captureListExportSingleMenu.
  ///
  /// In zh, this message translates to:
  /// **'导出单条 HAR / .flow'**
  String get captureListExportSingleMenu;

  /// No description provided for @captureListExportedFlowShared.
  ///
  /// In zh, this message translates to:
  /// **'已导出 {count} 条 .flow 归档并拉起分享'**
  String captureListExportedFlowShared(int count);

  /// No description provided for @captureListExportedHarShared.
  ///
  /// In zh, this message translates to:
  /// **'已导出 {count} 条会话 HAR 并拉起分享'**
  String captureListExportedHarShared(int count);

  /// No description provided for @captureListExtForwarding.
  ///
  /// In zh, this message translates to:
  /// **'正在转发至外部代理'**
  String get captureListExtForwarding;

  /// No description provided for @captureListExtHealthy.
  ///
  /// In zh, this message translates to:
  /// **'外部代理转发运行中（不探测目标在线状态）'**
  String get captureListExtHealthy;

  /// No description provided for @captureListExtProxyErr.
  ///
  /// In zh, this message translates to:
  /// **'外部代理转发异常'**
  String get captureListExtProxyErr;

  /// No description provided for @captureListExtReady.
  ///
  /// In zh, this message translates to:
  /// **'外部代理就绪'**
  String get captureListExtReady;

  /// No description provided for @captureListFieldAll.
  ///
  /// In zh, this message translates to:
  /// **'全部字段'**
  String get captureListFieldAll;

  /// No description provided for @captureListFieldRemark.
  ///
  /// In zh, this message translates to:
  /// **'备注'**
  String get captureListFieldRemark;

  /// No description provided for @captureListFieldReqBody.
  ///
  /// In zh, this message translates to:
  /// **'请求体'**
  String get captureListFieldReqBody;

  /// No description provided for @captureListFieldReqHeader.
  ///
  /// In zh, this message translates to:
  /// **'请求头'**
  String get captureListFieldReqHeader;

  /// No description provided for @captureListFieldRespBody.
  ///
  /// In zh, this message translates to:
  /// **'响应体'**
  String get captureListFieldRespBody;

  /// No description provided for @captureListFieldRespHeader.
  ///
  /// In zh, this message translates to:
  /// **'响应头'**
  String get captureListFieldRespHeader;

  /// No description provided for @captureListFieldUrl.
  ///
  /// In zh, this message translates to:
  /// **'URL / 路径'**
  String get captureListFieldUrl;

  /// No description provided for @captureListFilterExprHint.
  ///
  /// In zh, this message translates to:
  /// **'表达式：host:api method:POST status:>=400'**
  String get captureListFilterExprHint;

  /// No description provided for @captureListFilterSort.
  ///
  /// In zh, this message translates to:
  /// **'筛选/排序'**
  String get captureListFilterSort;

  /// No description provided for @captureListFilterSortCount.
  ///
  /// In zh, this message translates to:
  /// **'筛选/排序 ({count})'**
  String captureListFilterSortCount(int count);

  /// No description provided for @captureListGenCodeMenu.
  ///
  /// In zh, this message translates to:
  /// **'生成多语言代码 (cURL / Python / Go / JS)'**
  String get captureListGenCodeMenu;

  /// No description provided for @captureListGoPairDesktop.
  ///
  /// In zh, this message translates to:
  /// **'前往配对桌面端'**
  String get captureListGoPairDesktop;

  /// No description provided for @captureListGoRePairBtn.
  ///
  /// In zh, this message translates to:
  /// **'前往重新扫码配对'**
  String get captureListGoRePairBtn;

  /// No description provided for @captureListHighlightCleared.
  ///
  /// In zh, this message translates to:
  /// **'已清除高亮'**
  String get captureListHighlightCleared;

  /// No description provided for @captureListHighlightFail.
  ///
  /// In zh, this message translates to:
  /// **'设置高亮失败'**
  String get captureListHighlightFail;

  /// No description provided for @captureListHighlightMarked.
  ///
  /// In zh, this message translates to:
  /// **'已标记为{label}'**
  String captureListHighlightMarked(String label);

  /// No description provided for @captureListKernelStartErr.
  ///
  /// In zh, this message translates to:
  /// **'本地内核启动异常'**
  String get captureListKernelStartErr;

  /// No description provided for @captureListLastStartErr.
  ///
  /// In zh, this message translates to:
  /// **'上次启动异常：{err}'**
  String captureListLastStartErr(String err);

  /// No description provided for @captureListManageDesktopBtn.
  ///
  /// In zh, this message translates to:
  /// **'管理桌面端'**
  String get captureListManageDesktopBtn;

  /// No description provided for @captureListMarkRead.
  ///
  /// In zh, this message translates to:
  /// **'标记为已阅'**
  String get captureListMarkRead;

  /// No description provided for @captureListMarkedReadCount.
  ///
  /// In zh, this message translates to:
  /// **'已将 {count} 条会话标为已阅'**
  String captureListMarkedReadCount(int count);

  /// No description provided for @captureListMatchContains.
  ///
  /// In zh, this message translates to:
  /// **'包含'**
  String get captureListMatchContains;

  /// No description provided for @captureListMatchRegex.
  ///
  /// In zh, this message translates to:
  /// **'正则 .*'**
  String get captureListMatchRegex;

  /// No description provided for @captureListMatchWildcard.
  ///
  /// In zh, this message translates to:
  /// **'通配 * ?'**
  String get captureListMatchWildcard;

  /// No description provided for @captureListMenuAutoHighlight.
  ///
  /// In zh, this message translates to:
  /// **'自动高亮规则'**
  String get captureListMenuAutoHighlight;

  /// No description provided for @captureListMenuBatchSelect.
  ///
  /// In zh, this message translates to:
  /// **'多选批量操作'**
  String get captureListMenuBatchSelect;

  /// No description provided for @captureListMenuClearList.
  ///
  /// In zh, this message translates to:
  /// **'清空当前列表'**
  String get captureListMenuClearList;

  /// No description provided for @captureListMenuComposer.
  ///
  /// In zh, this message translates to:
  /// **'REST 请求构造器'**
  String get captureListMenuComposer;

  /// No description provided for @captureListMenuDomainTree.
  ///
  /// In zh, this message translates to:
  /// **'切换为域名树视图'**
  String get captureListMenuDomainTree;

  /// No description provided for @captureListMenuFlatList.
  ///
  /// In zh, this message translates to:
  /// **'切换为平铺列表'**
  String get captureListMenuFlatList;

  /// No description provided for @captureListMenuHighlightTitle.
  ///
  /// In zh, this message translates to:
  /// **'高亮标记'**
  String get captureListMenuHighlightTitle;

  /// No description provided for @captureListMenuHistoryHar.
  ///
  /// In zh, this message translates to:
  /// **'历史记录与 HAR'**
  String get captureListMenuHistoryHar;

  /// No description provided for @captureListMenuMarkAllRead.
  ///
  /// In zh, this message translates to:
  /// **'当前列表全部标为已阅'**
  String get captureListMenuMarkAllRead;

  /// No description provided for @captureListMenuPauseUi.
  ///
  /// In zh, this message translates to:
  /// **'暂停列表刷新'**
  String get captureListMenuPauseUi;

  /// No description provided for @captureListMenuResumeUi.
  ///
  /// In zh, this message translates to:
  /// **'恢复列表刷新'**
  String get captureListMenuResumeUi;

  /// No description provided for @captureListMethodLabel.
  ///
  /// In zh, this message translates to:
  /// **'方法'**
  String get captureListMethodLabel;

  /// No description provided for @captureListModeCollabFull.
  ///
  /// In zh, this message translates to:
  /// **'协同桌面端模式'**
  String get captureListModeCollabFull;

  /// No description provided for @captureListModeCollabSub.
  ///
  /// In zh, this message translates to:
  /// **'连接电脑端 qing 抓包工具（需先配对）'**
  String get captureListModeCollabSub;

  /// No description provided for @captureListModeCollabTitle.
  ///
  /// In zh, this message translates to:
  /// **'协同 · {name}'**
  String captureListModeCollabTitle(String name);

  /// No description provided for @captureListModeStandaloneFull.
  ///
  /// In zh, this message translates to:
  /// **'单体抓包模式'**
  String get captureListModeStandaloneFull;

  /// No description provided for @captureListModeStandaloneSub.
  ///
  /// In zh, this message translates to:
  /// **'手机本机独立根 CA 解密，列表实时展示与分析'**
  String get captureListModeStandaloneSub;

  /// No description provided for @captureListModeStandaloneTitle.
  ///
  /// In zh, this message translates to:
  /// **'单体抓包'**
  String get captureListModeStandaloneTitle;

  /// No description provided for @captureListModeUnpaired.
  ///
  /// In zh, this message translates to:
  /// **'未配对'**
  String get captureListModeUnpaired;

  /// No description provided for @captureListNegateMatch.
  ///
  /// In zh, this message translates to:
  /// **'排除匹配 !'**
  String get captureListNegateMatch;

  /// No description provided for @captureListNewBreakpoint.
  ///
  /// In zh, this message translates to:
  /// **'新建断点'**
  String get captureListNewBreakpoint;

  /// No description provided for @captureListNewGateway.
  ///
  /// In zh, this message translates to:
  /// **'新建网关'**
  String get captureListNewGateway;

  /// No description provided for @captureListNewRewrite.
  ///
  /// In zh, this message translates to:
  /// **'新建重写'**
  String get captureListNewRewrite;

  /// No description provided for @captureListNewThrottle.
  ///
  /// In zh, this message translates to:
  /// **'新建限速'**
  String get captureListNewThrottle;

  /// No description provided for @captureListNoMatchSub.
  ///
  /// In zh, this message translates to:
  /// **'当前共捕获 {count} 条会话，可尝试清空搜索词或重置筛选条件。'**
  String captureListNoMatchSub(int count);

  /// No description provided for @captureListNoMatchTitle.
  ///
  /// In zh, this message translates to:
  /// **'没有匹配当前筛选条件的会话'**
  String get captureListNoMatchTitle;

  /// No description provided for @captureListNoSavedFilters.
  ///
  /// In zh, this message translates to:
  /// **'暂无已保存条件'**
  String get captureListNoSavedFilters;

  /// No description provided for @captureListNoteCleared.
  ///
  /// In zh, this message translates to:
  /// **'已清除备注'**
  String get captureListNoteCleared;

  /// No description provided for @captureListNoteSaved.
  ///
  /// In zh, this message translates to:
  /// **'已保存备注'**
  String get captureListNoteSaved;

  /// No description provided for @captureListOverlayCloseTip.
  ///
  /// In zh, this message translates to:
  /// **'关闭悬浮窗'**
  String get captureListOverlayCloseTip;

  /// No description provided for @captureListOverlayOpenTip.
  ///
  /// In zh, this message translates to:
  /// **'打开悬浮窗'**
  String get captureListOverlayOpenTip;

  /// No description provided for @captureListOverlayPermFirst.
  ///
  /// In zh, this message translates to:
  /// **'请先授予悬浮窗权限'**
  String get captureListOverlayPermFirst;

  /// No description provided for @captureListPairedDesktopsCount.
  ///
  /// In zh, this message translates to:
  /// **'已配对桌面端（{count}）'**
  String captureListPairedDesktopsCount(int count);

  /// No description provided for @captureListPausedBannerBuffered.
  ///
  /// In zh, this message translates to:
  /// **'已暂停刷新 · 已缓冲 {count} 条{overflow}'**
  String captureListPausedBannerBuffered(int count, String overflow);

  /// No description provided for @captureListPausedBannerIdle.
  ///
  /// In zh, this message translates to:
  /// **'列表实时刷新已暂停（新流量仍在后台记录）'**
  String get captureListPausedBannerIdle;

  /// No description provided for @captureListPausedOverflow.
  ///
  /// In zh, this message translates to:
  /// **'（已达上限）'**
  String get captureListPausedOverflow;

  /// No description provided for @captureListPickModeTitle.
  ///
  /// In zh, this message translates to:
  /// **'选择运行模式与协同桌面端'**
  String get captureListPickModeTitle;

  /// No description provided for @captureListQuickRuleHeader.
  ///
  /// In zh, this message translates to:
  /// **'快捷创建规则（自动预填 URL / 域名）'**
  String get captureListQuickRuleHeader;

  /// No description provided for @captureListReconnectWakeBtn.
  ///
  /// In zh, this message translates to:
  /// **'一键重连 / 唤起桌面'**
  String get captureListReconnectWakeBtn;

  /// No description provided for @captureListReconnectingShort.
  ///
  /// In zh, this message translates to:
  /// **'正在重连…'**
  String get captureListReconnectingShort;

  /// No description provided for @captureListRefreshListErr.
  ///
  /// In zh, this message translates to:
  /// **'流量列表刷新失败'**
  String get captureListRefreshListErr;

  /// No description provided for @captureListReplayFail.
  ///
  /// In zh, this message translates to:
  /// **'重发失败：{err}'**
  String captureListReplayFail(String err);

  /// No description provided for @captureListReplayNow.
  ///
  /// In zh, this message translates to:
  /// **'一键重发此请求'**
  String get captureListReplayNow;

  /// No description provided for @captureListReplayOk.
  ///
  /// In zh, this message translates to:
  /// **'重发成功 ({code})'**
  String captureListReplayOk(int code);

  /// No description provided for @captureListRerefresh.
  ///
  /// In zh, this message translates to:
  /// **'重新刷新'**
  String get captureListRerefresh;

  /// No description provided for @captureListReset.
  ///
  /// In zh, this message translates to:
  /// **'重置'**
  String get captureListReset;

  /// No description provided for @captureListResetAllFilters.
  ///
  /// In zh, this message translates to:
  /// **'重置全部筛选'**
  String get captureListResetAllFilters;

  /// No description provided for @captureListRestartKernel.
  ///
  /// In zh, this message translates to:
  /// **'重新启动内核'**
  String get captureListRestartKernel;

  /// No description provided for @captureListResume.
  ///
  /// In zh, this message translates to:
  /// **'恢复'**
  String get captureListResume;

  /// No description provided for @captureListRunDeepSearch.
  ///
  /// In zh, this message translates to:
  /// **'立即全文检索'**
  String get captureListRunDeepSearch;

  /// No description provided for @captureListSavedFilterNameHint.
  ///
  /// In zh, this message translates to:
  /// **'输入名称保存当前搜索词/表达式'**
  String get captureListSavedFilterNameHint;

  /// No description provided for @captureListSavedFilterNeedBoth.
  ///
  /// In zh, this message translates to:
  /// **'请先填写名称和顶部搜索关键词'**
  String get captureListSavedFilterNeedBoth;

  /// No description provided for @captureListSavedFiltersTitle.
  ///
  /// In zh, this message translates to:
  /// **'已保存筛选条件（/api/listui）'**
  String get captureListSavedFiltersTitle;

  /// No description provided for @captureListSearchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索 URL、域名、方法、状态码、备注或应用名…'**
  String get captureListSearchHint;

  /// No description provided for @captureListSearchMatchMode.
  ///
  /// In zh, this message translates to:
  /// **'匹配方式'**
  String get captureListSearchMatchMode;

  /// No description provided for @captureListSearchNegateTag.
  ///
  /// In zh, this message translates to:
  /// **' · 排除'**
  String get captureListSearchNegateTag;

  /// No description provided for @captureListSearchScope.
  ///
  /// In zh, this message translates to:
  /// **'搜索范围'**
  String get captureListSearchScope;

  /// No description provided for @captureListSearchTruncTag.
  ///
  /// In zh, this message translates to:
  /// **'（已截断）'**
  String get captureListSearchTruncTag;

  /// No description provided for @captureListSecContentType.
  ///
  /// In zh, this message translates to:
  /// **'内容类型（多选）'**
  String get captureListSecContentType;

  /// No description provided for @captureListSecProtocol.
  ///
  /// In zh, this message translates to:
  /// **'协议（多选）'**
  String get captureListSecProtocol;

  /// No description provided for @captureListSecSort.
  ///
  /// In zh, this message translates to:
  /// **'排序方式'**
  String get captureListSecSort;

  /// No description provided for @captureListSecStatus.
  ///
  /// In zh, this message translates to:
  /// **'状态码段（多选）'**
  String get captureListSecStatus;

  /// No description provided for @captureListSelectedFlowsCount.
  ///
  /// In zh, this message translates to:
  /// **'已选 {count} 条会话'**
  String captureListSelectedFlowsCount(int count);

  /// No description provided for @captureListSetDiffBase.
  ///
  /// In zh, this message translates to:
  /// **'设为对比基准'**
  String get captureListSetDiffBase;

  /// No description provided for @captureListSingleDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除该条抓包会话吗？此操作无法撤销。'**
  String get captureListSingleDeleteMsg;

  /// No description provided for @captureListSingleDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除此条会话'**
  String get captureListSingleDeleteTitle;

  /// No description provided for @captureListSortDurDesc.
  ///
  /// In zh, this message translates to:
  /// **'耗时降序'**
  String get captureListSortDurDesc;

  /// No description provided for @captureListSortSizeDesc.
  ///
  /// In zh, this message translates to:
  /// **'大小降序'**
  String get captureListSortSizeDesc;

  /// No description provided for @captureListSortStatusDesc.
  ///
  /// In zh, this message translates to:
  /// **'状态码降序'**
  String get captureListSortStatusDesc;

  /// No description provided for @captureListSortTimeAsc.
  ///
  /// In zh, this message translates to:
  /// **'时间正序'**
  String get captureListSortTimeAsc;

  /// No description provided for @captureListSortTimeDesc.
  ///
  /// In zh, this message translates to:
  /// **'时间倒序'**
  String get captureListSortTimeDesc;

  /// No description provided for @captureListStatusErr.
  ///
  /// In zh, this message translates to:
  /// **'异常/错误'**
  String get captureListStatusErr;

  /// No description provided for @captureListSwitchFilterExprTip.
  ///
  /// In zh, this message translates to:
  /// **'切换 Filter 表达式'**
  String get captureListSwitchFilterExprTip;

  /// No description provided for @captureListSwitchManageDesktop.
  ///
  /// In zh, this message translates to:
  /// **'切换 / 管理桌面端'**
  String get captureListSwitchManageDesktop;

  /// No description provided for @captureListSwitchNormalSearchTip.
  ///
  /// In zh, this message translates to:
  /// **'切换回普通搜索'**
  String get captureListSwitchNormalSearchTip;

  /// No description provided for @captureListSwitchedFilterExpr.
  ///
  /// In zh, this message translates to:
  /// **'已切至 Filter 表达式模式（支持 host:/method:/status:/path:/type:/app:/-取反）'**
  String get captureListSwitchedFilterExpr;

  /// No description provided for @captureListSwitchedNormalSearch.
  ///
  /// In zh, this message translates to:
  /// **'已切回普通关键词搜索'**
  String get captureListSwitchedNormalSearch;

  /// No description provided for @captureListTypeBinary.
  ///
  /// In zh, this message translates to:
  /// **'二进制/Proto'**
  String get captureListTypeBinary;

  /// No description provided for @captureListTypeForm.
  ///
  /// In zh, this message translates to:
  /// **'表单'**
  String get captureListTypeForm;

  /// No description provided for @captureListTypeImage.
  ///
  /// In zh, this message translates to:
  /// **'图片'**
  String get captureListTypeImage;

  /// No description provided for @captureListUnmarkRead.
  ///
  /// In zh, this message translates to:
  /// **'取消已阅标记'**
  String get captureListUnmarkRead;

  /// No description provided for @captureSettingsAntiCache.
  ///
  /// In zh, this message translates to:
  /// **'反缓存 (Anti-Cache)'**
  String get captureSettingsAntiCache;

  /// No description provided for @captureSettingsAntiCacheSub.
  ///
  /// In zh, this message translates to:
  /// **'自动移除请求缓存头，确保每次获取最新响应'**
  String get captureSettingsAntiCacheSub;

  /// No description provided for @captureSettingsAutoDecrypt.
  ///
  /// In zh, this message translates to:
  /// **'自动解密 HTTPS (MITM)'**
  String get captureSettingsAutoDecrypt;

  /// No description provided for @captureSettingsAutoDecryptOnSub.
  ///
  /// In zh, this message translates to:
  /// **'开启后按已安装根证书实时解密 HTTPS 请求与响应'**
  String get captureSettingsAutoDecryptOnSub;

  /// No description provided for @captureSettingsAutoRead.
  ///
  /// In zh, this message translates to:
  /// **'查看详情后自动标已阅'**
  String get captureSettingsAutoRead;

  /// No description provided for @captureSettingsAutoReadSub.
  ///
  /// In zh, this message translates to:
  /// **'打开任意流量详情页时自动将该会话标记为已阅'**
  String get captureSettingsAutoReadSub;

  /// No description provided for @captureSettingsAutoSaveHistory.
  ///
  /// In zh, this message translates to:
  /// **'自动保存历史记录'**
  String get captureSettingsAutoSaveHistory;

  /// No description provided for @captureSettingsAutoSaveHistorySub.
  ///
  /// In zh, this message translates to:
  /// **'单体抓包每 30 秒增量保存，停止时自动封存（无痕时不落盘）'**
  String get captureSettingsAutoSaveHistorySub;

  /// No description provided for @captureSettingsCoreNotReadyCollab.
  ///
  /// In zh, this message translates to:
  /// **'当前为协同模式，以下内核项仅作用于本机嵌入式内核，启动单体抓包后可实时调整。'**
  String get captureSettingsCoreNotReadyCollab;

  /// No description provided for @captureSettingsCoreNotReadyLocal.
  ///
  /// In zh, this message translates to:
  /// **'协议解析与会话项暂为只读，启动单体抓包后可实时生效。'**
  String get captureSettingsCoreNotReadyLocal;

  /// No description provided for @captureSettingsCoreNotReadyTitle.
  ///
  /// In zh, this message translates to:
  /// **'本地内核尚未启动'**
  String get captureSettingsCoreNotReadyTitle;

  /// No description provided for @captureSettingsDataDirTitle.
  ///
  /// In zh, this message translates to:
  /// **'数据存储目录'**
  String get captureSettingsDataDirTitle;

  /// No description provided for @captureSettingsDiskSummary.
  ///
  /// In zh, this message translates to:
  /// **'当前磁盘占用：{total}（正文 {bodies} · 历史 {history}）'**
  String captureSettingsDiskSummary(
    String total,
    String bodies,
    String history,
  );

  /// No description provided for @captureSettingsH2.
  ///
  /// In zh, this message translates to:
  /// **'启用 HTTP/2 协议支持'**
  String get captureSettingsH2;

  /// No description provided for @captureSettingsH2Sub.
  ///
  /// In zh, this message translates to:
  /// **'支持 H2 多路复用与 WebSocket over H2'**
  String get captureSettingsH2Sub;

  /// No description provided for @captureSettingsIncognito.
  ///
  /// In zh, this message translates to:
  /// **'无痕隐私模式'**
  String get captureSettingsIncognito;

  /// No description provided for @captureSettingsIncognitoSub.
  ///
  /// In zh, this message translates to:
  /// **'不落盘敏感历史与正文缓存'**
  String get captureSettingsIncognitoSub;

  /// No description provided for @captureSettingsLimit10k.
  ///
  /// In zh, this message translates to:
  /// **'1 万条'**
  String get captureSettingsLimit10k;

  /// No description provided for @captureSettingsLimit50k.
  ///
  /// In zh, this message translates to:
  /// **'5 万条'**
  String get captureSettingsLimit50k;

  /// No description provided for @captureSettingsLimit5k.
  ///
  /// In zh, this message translates to:
  /// **'5 千条'**
  String get captureSettingsLimit5k;

  /// No description provided for @captureSettingsLimitUnlimited.
  ///
  /// In zh, this message translates to:
  /// **'不限制'**
  String get captureSettingsLimitUnlimited;

  /// No description provided for @captureSettingsMaxFlows.
  ///
  /// In zh, this message translates to:
  /// **'内存最大保留会话条数'**
  String get captureSettingsMaxFlows;

  /// No description provided for @captureSettingsMaxFlowsSub.
  ///
  /// In zh, this message translates to:
  /// **'超过上限后自动滚动淘汰最早会话，降低高并发抓包时的内存占用。'**
  String get captureSettingsMaxFlowsSub;

  /// No description provided for @captureSettingsNeedCoreAdjust.
  ///
  /// In zh, this message translates to:
  /// **'需本地内核就绪后可调整'**
  String get captureSettingsNeedCoreAdjust;

  /// No description provided for @captureSettingsNeedCoreSub.
  ///
  /// In zh, this message translates to:
  /// **'需本地嵌入式内核就绪后生效'**
  String get captureSettingsNeedCoreSub;

  /// No description provided for @captureSettingsOpenHistory.
  ///
  /// In zh, this message translates to:
  /// **'打开历史记录管理'**
  String get captureSettingsOpenHistory;

  /// No description provided for @captureSettingsOpenHistorySub.
  ///
  /// In zh, this message translates to:
  /// **'查看归档批次、搜索、导入导出 HAR / .flow 与清理'**
  String get captureSettingsOpenHistorySub;

  /// No description provided for @captureSettingsRefreshTip.
  ///
  /// In zh, this message translates to:
  /// **'刷新内核配置'**
  String get captureSettingsRefreshTip;

  /// No description provided for @captureSettingsRetentionSub.
  ///
  /// In zh, this message translates to:
  /// **'当前：{label} · 星标批次豁免清理'**
  String captureSettingsRetentionSub(String label);

  /// No description provided for @captureSettingsRetentionTitle.
  ///
  /// In zh, this message translates to:
  /// **'历史自动保留时间'**
  String get captureSettingsRetentionTitle;

  /// No description provided for @captureSettingsSaveCfgFail.
  ///
  /// In zh, this message translates to:
  /// **'保存内核配置失败，请确认本地内核已就绪'**
  String get captureSettingsSaveCfgFail;

  /// No description provided for @captureSettingsSaveHttpsFail.
  ///
  /// In zh, this message translates to:
  /// **'保存 HTTPS 自动解密开关失败，请确认内核已就绪'**
  String get captureSettingsSaveHttpsFail;

  /// No description provided for @captureSettingsSecBasic.
  ///
  /// In zh, this message translates to:
  /// **'基础抓包与阅读'**
  String get captureSettingsSecBasic;

  /// No description provided for @captureSettingsSecCacheSticky.
  ///
  /// In zh, this message translates to:
  /// **'缓存与会话粘性'**
  String get captureSettingsSecCacheSticky;

  /// No description provided for @captureSettingsSecHistory.
  ///
  /// In zh, this message translates to:
  /// **'历史记录与存储'**
  String get captureSettingsSecHistory;

  /// No description provided for @captureSettingsSecMemory.
  ///
  /// In zh, this message translates to:
  /// **'内存与会话保留'**
  String get captureSettingsSecMemory;

  /// No description provided for @captureSettingsSecProto.
  ///
  /// In zh, this message translates to:
  /// **'协议与 TLS 传输'**
  String get captureSettingsSecProto;

  /// No description provided for @captureSettingsSkipVerify.
  ///
  /// In zh, this message translates to:
  /// **'忽略上游证书校验'**
  String get captureSettingsSkipVerify;

  /// No description provided for @captureSettingsSkipVerifySub.
  ///
  /// In zh, this message translates to:
  /// **'放行上游自签/测试证书并在详情告警'**
  String get captureSettingsSkipVerifySub;

  /// No description provided for @captureSettingsStickyAuth.
  ///
  /// In zh, this message translates to:
  /// **'记住并自动携带 Authorization'**
  String get captureSettingsStickyAuth;

  /// No description provided for @captureSettingsStickyClearBtn.
  ///
  /// In zh, this message translates to:
  /// **'清空记忆'**
  String get captureSettingsStickyClearBtn;

  /// No description provided for @captureSettingsStickyClearFail.
  ///
  /// In zh, this message translates to:
  /// **'清空失败'**
  String get captureSettingsStickyClearFail;

  /// No description provided for @captureSettingsStickyCleared.
  ///
  /// In zh, this message translates to:
  /// **'已清空 Sticky 记忆体'**
  String get captureSettingsStickyCleared;

  /// No description provided for @captureSettingsStickyCookie.
  ///
  /// In zh, this message translates to:
  /// **'记住并自动携带 Cookie'**
  String get captureSettingsStickyCookie;

  /// No description provided for @captureSettingsStickyEntrySub.
  ///
  /// In zh, this message translates to:
  /// **'查看记忆状态、配置生效域名或一键清空'**
  String get captureSettingsStickyEntrySub;

  /// No description provided for @captureSettingsStickyHosts.
  ///
  /// In zh, this message translates to:
  /// **'生效域名（逗号分隔，留空不限制）'**
  String get captureSettingsStickyHosts;

  /// No description provided for @captureSettingsStickySaved.
  ///
  /// In zh, this message translates to:
  /// **'已保存会话粘性设置'**
  String get captureSettingsStickySaved;

  /// No description provided for @captureSettingsStickySub.
  ///
  /// In zh, this message translates to:
  /// **'当前内存记忆：{cookies} 条 Cookie · {auths} 个授权域名'**
  String captureSettingsStickySub(int cookies, int auths);

  /// No description provided for @captureSettingsStickyTitle.
  ///
  /// In zh, this message translates to:
  /// **'Sticky Cookie / Auth（会话粘性）'**
  String get captureSettingsStickyTitle;

  /// No description provided for @captureSettingsStripAltSvc.
  ///
  /// In zh, this message translates to:
  /// **'剥离 Alt-Svc 抑制 HTTP/3 升级'**
  String get captureSettingsStripAltSvc;

  /// No description provided for @captureSettingsStripAltSvcSub.
  ///
  /// In zh, this message translates to:
  /// **'清除响应 Alt-Svc 头，避免客户端升级 QUIC 逃逸抓包'**
  String get captureSettingsStripAltSvcSub;

  /// No description provided for @captureSettingsTitle.
  ///
  /// In zh, this message translates to:
  /// **'抓包与协议'**
  String get captureSettingsTitle;

  /// No description provided for @captureSettingsTlsLegacy.
  ///
  /// In zh, this message translates to:
  /// **'兼容旧版 TLS 1.0 / 1.1'**
  String get captureSettingsTlsLegacy;

  /// No description provided for @captureSettingsTlsLegacySub.
  ///
  /// In zh, this message translates to:
  /// **'仅在调试老旧服务端握手失败时开启'**
  String get captureSettingsTlsLegacySub;

  /// No description provided for @certBadgeModule.
  ///
  /// In zh, this message translates to:
  /// **'模块生效'**
  String get certBadgeModule;

  /// No description provided for @certBadgeNotInstalled.
  ///
  /// In zh, this message translates to:
  /// **'未安装'**
  String get certBadgeNotInstalled;

  /// No description provided for @certBadgeSystem.
  ///
  /// In zh, this message translates to:
  /// **'系统生效'**
  String get certBadgeSystem;

  /// No description provided for @certBadgeUser.
  ///
  /// In zh, this message translates to:
  /// **'仅用户证'**
  String get certBadgeUser;

  /// No description provided for @certCleanAllStaleMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定一键删除全部 {count} 张过期或无主失效证书吗？'**
  String certCleanAllStaleMsg(int count);

  /// No description provided for @certCleanOrphanBtn.
  ///
  /// In zh, this message translates to:
  /// **'清理无主证书'**
  String get certCleanOrphanBtn;

  /// No description provided for @certCleanStaleDesc.
  ///
  /// In zh, this message translates to:
  /// **'即将清理以下 {count} 张过期或无主旧证（本机当前 CA、已配对桌面端 CA 及第三方证书将被保留）：'**
  String certCleanStaleDesc(int count);

  /// No description provided for @certCleanStaleShortTitle.
  ///
  /// In zh, this message translates to:
  /// **'清理失效证书'**
  String get certCleanStaleShortTitle;

  /// No description provided for @certCleanStaleTitle.
  ///
  /// In zh, this message translates to:
  /// **'清理过期与无主旧证'**
  String get certCleanStaleTitle;

  /// No description provided for @certConfirmClean.
  ///
  /// In zh, this message translates to:
  /// **'确认清理'**
  String get certConfirmClean;

  /// No description provided for @certCopiedSha256.
  ///
  /// In zh, this message translates to:
  /// **'已复制本机独立 CA SHA-256 指纹'**
  String get certCopiedSha256;

  /// No description provided for @certDeleteErr.
  ///
  /// In zh, this message translates to:
  /// **'删除证书失败：{err}'**
  String certDeleteErr(String err);

  /// No description provided for @certDeleteThisCert.
  ///
  /// In zh, this message translates to:
  /// **'删除此证书'**
  String get certDeleteThisCert;

  /// No description provided for @certDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除证书'**
  String get certDeleteTitle;

  /// No description provided for @certDeletedOne.
  ///
  /// In zh, this message translates to:
  /// **'已删除证书'**
  String get certDeletedOne;

  /// No description provided for @certDetailsSubHint.
  ///
  /// In zh, this message translates to:
  /// **'查看指纹或管理模块内全部证书'**
  String get certDetailsSubHint;

  /// No description provided for @certDetailsSubMeta.
  ///
  /// In zh, this message translates to:
  /// **'{file} · 有效期至 {date}'**
  String certDetailsSubMeta(String file, String date);

  /// No description provided for @certDetailsTitle.
  ///
  /// In zh, this message translates to:
  /// **'本机证书详情与模块内共存证书'**
  String get certDetailsTitle;

  /// No description provided for @certExpiredShort.
  ///
  /// In zh, this message translates to:
  /// **'已过期'**
  String get certExpiredShort;

  /// No description provided for @certExpiresTag.
  ///
  /// In zh, this message translates to:
  /// **'有效期至 {date} · {tag}'**
  String certExpiresTag(String date, String tag);

  /// No description provided for @certExportP12Btn.
  ///
  /// In zh, this message translates to:
  /// **'导出 P12 证书'**
  String get certExportP12Btn;

  /// No description provided for @certExportP12Ex.
  ///
  /// In zh, this message translates to:
  /// **'导出 P12 异常：{err}'**
  String certExportP12Ex(String err);

  /// No description provided for @certExportP12Fail.
  ///
  /// In zh, this message translates to:
  /// **'导出 P12 失败，请确认内核已就绪'**
  String get certExportP12Fail;

  /// No description provided for @certExportedDeskMsg.
  ///
  /// In zh, this message translates to:
  /// **'已导出「{name}」证书，请在系统弹窗完成安装'**
  String certExportedDeskMsg(String name);

  /// No description provided for @certExportedLocalMsg.
  ///
  /// In zh, this message translates to:
  /// **'已导出本机证书至 {path}，请在系统弹窗中完成安装'**
  String certExportedLocalMsg(String path);

  /// No description provided for @certExportedP12.
  ///
  /// In zh, this message translates to:
  /// **'已导出 qing-ca.p12 并拉起分享'**
  String get certExportedP12;

  /// No description provided for @certFlashModule.
  ///
  /// In zh, this message translates to:
  /// **'刷入模块'**
  String get certFlashModule;

  /// No description provided for @certForceDeleteBtn.
  ///
  /// In zh, this message translates to:
  /// **'强制删除'**
  String get certForceDeleteBtn;

  /// No description provided for @certForceDeleteShort.
  ///
  /// In zh, this message translates to:
  /// **'强制删除在用证书'**
  String get certForceDeleteShort;

  /// No description provided for @certForceDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'高危操作：强制删除在用根证书'**
  String get certForceDeleteTitle;

  /// No description provided for @certForceDeleteWarn.
  ///
  /// In zh, this message translates to:
  /// **'警告：「{cn}」({file}) 是正在使用的{role}。\n\n强制删除后，对应模式的 HTTPS 解密会立即失效，需要重新安装证书。确定强制删除吗？'**
  String certForceDeleteWarn(String cn, String file, String role);

  /// No description provided for @certHotAppendModule.
  ///
  /// In zh, this message translates to:
  /// **'热追加到模块(共存)'**
  String get certHotAppendModule;

  /// No description provided for @certInstallDeskFail.
  ///
  /// In zh, this message translates to:
  /// **'安装桌面端证书失败'**
  String get certInstallDeskFail;

  /// No description provided for @certInstallFailErr.
  ///
  /// In zh, this message translates to:
  /// **'安装失败：{err}'**
  String certInstallFailErr(String err);

  /// No description provided for @certInstalledDeskOk.
  ///
  /// In zh, this message translates to:
  /// **'「{name}」证书安装成功'**
  String certInstalledDeskOk(String name);

  /// No description provided for @certLocalAvailableTag.
  ///
  /// In zh, this message translates to:
  /// **'独立抓包可用'**
  String get certLocalAvailableTag;

  /// No description provided for @certLocalCaShort.
  ///
  /// In zh, this message translates to:
  /// **'本机独立证书'**
  String get certLocalCaShort;

  /// No description provided for @certLocalCardDesc.
  ///
  /// In zh, this message translates to:
  /// **'本机独立根 CA 专用于手机单体模式解密 HTTPS（已与桌面端证书彻底解耦）。若使用证书模块安装，可与多台桌面端根 CA 无缝共存。'**
  String get certLocalCardDesc;

  /// No description provided for @certLocalCardTitle.
  ///
  /// In zh, this message translates to:
  /// **'手机本机独立根 CA'**
  String get certLocalCardTitle;

  /// No description provided for @certLocalDecoupledNote.
  ///
  /// In zh, this message translates to:
  /// **'手机独立模式恒用本机专属根 CA，与下方桌面端协同证书彼此独立共存、互不覆盖。'**
  String get certLocalDecoupledNote;

  /// No description provided for @certLocalExpiredWarn.
  ///
  /// In zh, this message translates to:
  /// **'本机独立根 CA 已过期，HTTPS 解密不可用，请重新生成并安装证书。'**
  String get certLocalExpiredWarn;

  /// No description provided for @certLocalReady.
  ///
  /// In zh, this message translates to:
  /// **'本机独立证书已就绪'**
  String get certLocalReady;

  /// No description provided for @certManualRebootHint.
  ///
  /// In zh, this message translates to:
  /// **'请手动重启设备以激活证书模块'**
  String get certManualRebootHint;

  /// No description provided for @certModOpFail.
  ///
  /// In zh, this message translates to:
  /// **'证书模块操作失败'**
  String get certModOpFail;

  /// No description provided for @certModOpOk.
  ///
  /// In zh, this message translates to:
  /// **'证书模块操作成功'**
  String get certModOpOk;

  /// No description provided for @certModuleActiveVer.
  ///
  /// In zh, this message translates to:
  /// **'证书模块生效 ({ver})'**
  String certModuleActiveVer(String ver);

  /// No description provided for @certModuleCertsSec.
  ///
  /// In zh, this message translates to:
  /// **'模块内共存证书（{count}）'**
  String certModuleCertsSec(int count);

  /// No description provided for @certModuleNotMounted.
  ///
  /// In zh, this message translates to:
  /// **'检测到证书模块目录已存在，但当前系统信任库未挂载生效。请重启设备或点击下方按钮重新热应用。'**
  String get certModuleNotMounted;

  /// No description provided for @certModuleRebootHint.
  ///
  /// In zh, this message translates to:
  /// **'证书模块已刷入，重启设备后即可永久生效。'**
  String get certModuleRebootHint;

  /// No description provided for @certNoRootDetected.
  ///
  /// In zh, this message translates to:
  /// **'未检测到 Root'**
  String get certNoRootDetected;

  /// No description provided for @certNoStale.
  ///
  /// In zh, this message translates to:
  /// **'当前没有可清理的过期或无主旧证'**
  String get certNoStale;

  /// No description provided for @certNoSuHint.
  ///
  /// In zh, this message translates to:
  /// **'提示：未检测到 su 权限时请先在 Magisk/KernelSU/模拟器中授予 Root。'**
  String get certNoSuHint;

  /// No description provided for @certNormalDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除证书「{cn}」({file} · {role}) 吗？此操作将从模块与系统证书目录永久移除该文件。'**
  String certNormalDeleteMsg(String cn, String file, String role);

  /// No description provided for @certOneTapClean.
  ///
  /// In zh, this message translates to:
  /// **'一键清理'**
  String get certOneTapClean;

  /// No description provided for @certOpt1Desc.
  ///
  /// In zh, this message translates to:
  /// **'基于与桌面端一致的 qing-cert-magisk 证书模块，支持同时共存手机独立 CA 与多台桌面端根 CA；刷入重启一次后，后续增删证书全部免重启热生效。'**
  String get certOpt1Desc;

  /// No description provided for @certOpt1FlashBtn.
  ///
  /// In zh, this message translates to:
  /// **'一键刷入证书模块并内置本机 CA（{ver}）'**
  String certOpt1FlashBtn(String ver);

  /// No description provided for @certOpt1HotAddBtn.
  ///
  /// In zh, this message translates to:
  /// **'免重启热追加本机 CA 到模块（不影响桌面端证书）'**
  String get certOpt1HotAddBtn;

  /// No description provided for @certOpt1Title.
  ///
  /// In zh, this message translates to:
  /// **'方案一：证书模块（推荐 · 多证书共存）'**
  String get certOpt1Title;

  /// No description provided for @certOpt1UpgradeBtn.
  ///
  /// In zh, this message translates to:
  /// **'升级证书模块并追加本机 CA'**
  String get certOpt1UpgradeBtn;

  /// No description provided for @certOpt2BtnNoSu.
  ///
  /// In zh, this message translates to:
  /// **'尝试 Root 注入（当前未检测到 su）'**
  String get certOpt2BtnNoSu;

  /// No description provided for @certOpt2BtnReady.
  ///
  /// In zh, this message translates to:
  /// **'Root 一键注入本机系统证书'**
  String get certOpt2BtnReady;

  /// No description provided for @certOpt2Desc.
  ///
  /// In zh, this message translates to:
  /// **'直接向系统证书目录注入本机独立 CA（Android 14+ 自动采用 APEX tmpfs 叠加挂载，无需重启即可生效；适合模拟器快速抓包）。'**
  String get certOpt2Desc;

  /// No description provided for @certOpt2Title.
  ///
  /// In zh, this message translates to:
  /// **'方案二：Root 系统证书直装（免重启临时注入）'**
  String get certOpt2Title;

  /// No description provided for @certOpt3Btn.
  ///
  /// In zh, this message translates to:
  /// **'安装本机用户级证书 (.crt)'**
  String get certOpt3Btn;

  /// No description provided for @certOpt3Desc.
  ///
  /// In zh, this message translates to:
  /// **'适用于浏览器与配置了信任用户 CA 的调试版 App。导出本机独立证书至 Download 并拉起系统证书安装器。'**
  String get certOpt3Desc;

  /// No description provided for @certOpt3Title.
  ///
  /// In zh, this message translates to:
  /// **'方案三：免 Root 用户级证书'**
  String get certOpt3Title;

  /// No description provided for @certPairedDeskSec.
  ///
  /// In zh, this message translates to:
  /// **'已配对桌面端证书（多电脑共存）'**
  String get certPairedDeskSec;

  /// No description provided for @certPairedDeskSub.
  ///
  /// In zh, this message translates to:
  /// **'协同抓包时需信任对应电脑根 CA'**
  String get certPairedDeskSub;

  /// No description provided for @certPermanentTag.
  ///
  /// In zh, this message translates to:
  /// **'永久生效'**
  String get certPermanentTag;

  /// No description provided for @certRebootBtn.
  ///
  /// In zh, this message translates to:
  /// **'重启'**
  String get certRebootBtn;

  /// No description provided for @certRebootMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定立即重启设备以激活已刷入的系统证书模块吗？'**
  String get certRebootMsg;

  /// No description provided for @certRebootTitle.
  ///
  /// In zh, this message translates to:
  /// **'立即重启设备'**
  String get certRebootTitle;

  /// No description provided for @certRefreshStatusTip.
  ///
  /// In zh, this message translates to:
  /// **'重新检测证书状态'**
  String get certRefreshStatusTip;

  /// No description provided for @certRegenBtn.
  ///
  /// In zh, this message translates to:
  /// **'重新生成'**
  String get certRegenBtn;

  /// No description provided for @certRegenFail.
  ///
  /// In zh, this message translates to:
  /// **'重新生成失败：{err}'**
  String certRegenFail(String err);

  /// No description provided for @certRegenFullBtn.
  ///
  /// In zh, this message translates to:
  /// **'重新生成根 CA'**
  String get certRegenFullBtn;

  /// No description provided for @certRegenMsg.
  ///
  /// In zh, this message translates to:
  /// **'重新生成后，旧根 CA 会立即失效，您需要在系统/证书模块中重新安装新证书才能继续解密 HTTPS。确定继续吗？'**
  String get certRegenMsg;

  /// No description provided for @certRegenOk.
  ///
  /// In zh, this message translates to:
  /// **'已重新生成本机根 CA，请重新安装证书'**
  String get certRegenOk;

  /// No description provided for @certRegenTitle.
  ///
  /// In zh, this message translates to:
  /// **'重新生成本机根 CA'**
  String get certRegenTitle;

  /// No description provided for @certRoleExpired.
  ///
  /// In zh, this message translates to:
  /// **'已过期证书'**
  String get certRoleExpired;

  /// No description provided for @certRoleLocal.
  ///
  /// In zh, this message translates to:
  /// **'本机当前独立根证书'**
  String get certRoleLocal;

  /// No description provided for @certRolePairedDesk.
  ///
  /// In zh, this message translates to:
  /// **'已配对桌面端证书（{name}）'**
  String certRolePairedDesk(String name);

  /// No description provided for @certRoleStale.
  ///
  /// In zh, this message translates to:
  /// **'无主旧证'**
  String get certRoleStale;

  /// No description provided for @certRoleThirdParty.
  ///
  /// In zh, this message translates to:
  /// **'第三方证书'**
  String get certRoleThirdParty;

  /// No description provided for @certRootInstallFail.
  ///
  /// In zh, this message translates to:
  /// **'Root 安装失败'**
  String get certRootInstallFail;

  /// No description provided for @certRootSystemBtn.
  ///
  /// In zh, this message translates to:
  /// **'Root 系统直装'**
  String get certRootSystemBtn;

  /// No description provided for @certRowModuleHasLocal.
  ///
  /// In zh, this message translates to:
  /// **'证书模块（包含本机 CA）'**
  String get certRowModuleHasLocal;

  /// No description provided for @certRowSystemVerified.
  ///
  /// In zh, this message translates to:
  /// **'系统级 CA（SHA-256 核验）'**
  String get certRowSystemVerified;

  /// No description provided for @certRowUserCa.
  ///
  /// In zh, this message translates to:
  /// **'用户级 CA（部分 App 不可信）'**
  String get certRowUserCa;

  /// No description provided for @certSha256TapCopy.
  ///
  /// In zh, this message translates to:
  /// **'SHA-256（点击复制）：{sha}'**
  String certSha256TapCopy(String sha);

  /// No description provided for @certStaleBanner.
  ///
  /// In zh, this message translates to:
  /// **'发现 {count} 张过期或无主失效证书'**
  String certStaleBanner(int count);

  /// No description provided for @certStaleItemMeta.
  ///
  /// In zh, this message translates to:
  /// **'{cn} ({file}) · 至 {date} · {state}'**
  String certStaleItemMeta(String cn, String file, String date, String state);

  /// No description provided for @certStaleOrphanTag.
  ///
  /// In zh, this message translates to:
  /// **'无主/旧版遗留'**
  String get certStaleOrphanTag;

  /// No description provided for @certSysFileLabel.
  ///
  /// In zh, this message translates to:
  /// **'本机系统证书文件名：{file}'**
  String certSysFileLabel(String file);

  /// No description provided for @certSysInstallOk.
  ///
  /// In zh, this message translates to:
  /// **'系统级证书安装成功'**
  String get certSysInstallOk;

  /// No description provided for @certSystemActiveVerified.
  ///
  /// In zh, this message translates to:
  /// **'系统级证书生效（SHA-256 已核验）'**
  String get certSystemActiveVerified;

  /// No description provided for @certTitle.
  ///
  /// In zh, this message translates to:
  /// **'CA 证书管理'**
  String get certTitle;

  /// No description provided for @certUserCertBtn.
  ///
  /// In zh, this message translates to:
  /// **'用户证书'**
  String get certUserCertBtn;

  /// No description provided for @collabActiveTag.
  ///
  /// In zh, this message translates to:
  /// **'当前启用'**
  String get collabActiveTag;

  /// No description provided for @collabAddTargetDesc.
  ///
  /// In zh, this message translates to:
  /// **'无需配对令牌。直接输入 IP:端口（或扫码/局域网发现），自动识别 Qing 桌面端；若为其他支持 HTTP 代理的桌面抓包工具，将自动保存为通用 HTTP 代理。'**
  String get collabAddTargetDesc;

  /// No description provided for @collabAddTargetTitle.
  ///
  /// In zh, this message translates to:
  /// **'添加协同 / 外部代理'**
  String get collabAddTargetTitle;

  /// No description provided for @collabAddrHint.
  ///
  /// In zh, this message translates to:
  /// **'例如 192.168.1.100:8888 或 192.168.1.10:9000'**
  String get collabAddrHint;

  /// No description provided for @collabAddrLabel.
  ///
  /// In zh, this message translates to:
  /// **'代理地址 (IP:端口)'**
  String get collabAddrLabel;

  /// No description provided for @collabAppsSynced.
  ///
  /// In zh, this message translates to:
  /// **'已同步应用信息至桌面端（推送 {apps} 应用 / {icons} 图标）'**
  String collabAppsSynced(String apps, String icons);

  /// No description provided for @collabAppsUpToDate.
  ///
  /// In zh, this message translates to:
  /// **'桌面端应用与图标已是最新（共 {count} 项）'**
  String collabAppsUpToDate(String count);

  /// No description provided for @collabBroadcastingHint.
  ///
  /// In zh, this message translates to:
  /// **'正在局域网广播发现桌面端 qing…'**
  String get collabBroadcastingHint;

  /// No description provided for @collabCaActiveNote.
  ///
  /// In zh, this message translates to:
  /// **' · 该电脑根 CA 已在模块中生效'**
  String get collabCaActiveNote;

  /// No description provided for @collabCaAutoAddedNote.
  ///
  /// In zh, this message translates to:
  /// **' · 已自动热追加该电脑根 CA 至证书模块（免重启，与本机 CA 共存）'**
  String get collabCaAutoAddedNote;

  /// No description provided for @collabCaNeedInstallNote.
  ///
  /// In zh, this message translates to:
  /// **' · 请前往「证书」页安装该桌面端根 CA 以解密 HTTPS'**
  String get collabCaNeedInstallNote;

  /// No description provided for @collabConnectBtn.
  ///
  /// In zh, this message translates to:
  /// **'连接'**
  String get collabConnectBtn;

  /// No description provided for @collabConnectSaveBtn.
  ///
  /// In zh, this message translates to:
  /// **'连接并保存'**
  String get collabConnectSaveBtn;

  /// No description provided for @collabConnectedDeskMsg.
  ///
  /// In zh, this message translates to:
  /// **'已连接 Qing 桌面端：{name} · {hint}{cert}'**
  String collabConnectedDeskMsg(String name, String hint, String cert);

  /// No description provided for @collabCurrentActionsSec.
  ///
  /// In zh, this message translates to:
  /// **'当前协同操作'**
  String get collabCurrentActionsSec;

  /// No description provided for @collabCustomNameHint.
  ///
  /// In zh, this message translates to:
  /// **'例如：公司台式机 / 家里笔记本'**
  String get collabCustomNameHint;

  /// No description provided for @collabCustomNameLabel.
  ///
  /// In zh, this message translates to:
  /// **'自定义名称（留空则恢复默认名）'**
  String get collabCustomNameLabel;

  /// No description provided for @collabCustomNameTip.
  ///
  /// In zh, this message translates to:
  /// **'自定义名称'**
  String get collabCustomNameTip;

  /// No description provided for @collabCustomNameTitle.
  ///
  /// In zh, this message translates to:
  /// **'自定义桌面端名称'**
  String get collabCustomNameTitle;

  /// No description provided for @collabDefaultNameInfo.
  ///
  /// In zh, this message translates to:
  /// **'桌面端默认名称：{name}'**
  String collabDefaultNameInfo(String name);

  /// No description provided for @collabDeskCapturing.
  ///
  /// In zh, this message translates to:
  /// **'桌面端抓包监听运行中'**
  String get collabDeskCapturing;

  /// No description provided for @collabDeskStoppedHint.
  ///
  /// In zh, this message translates to:
  /// **'桌面端当前未开抓包（点击「开始抓包」将自动尝试开启）'**
  String get collabDeskStoppedHint;

  /// No description provided for @collabDiscStateIdle.
  ///
  /// In zh, this message translates to:
  /// **'已就绪(停抓中)'**
  String get collabDiscStateIdle;

  /// No description provided for @collabDiscStateRun.
  ///
  /// In zh, this message translates to:
  /// **'抓包运行中'**
  String get collabDiscStateRun;

  /// No description provided for @collabErrInvalidAddr.
  ///
  /// In zh, this message translates to:
  /// **'请输入有效的 IP:端口 或扫描二维码'**
  String get collabErrInvalidAddr;

  /// No description provided for @collabErrNeedPort.
  ///
  /// In zh, this message translates to:
  /// **'请输入完整代理地址（包含端口，例如 192.168.1.100:8888）'**
  String get collabErrNeedPort;

  /// No description provided for @collabLanDiscoveryTitle.
  ///
  /// In zh, this message translates to:
  /// **'局域网 / 宿主机自动发现'**
  String get collabLanDiscoveryTitle;

  /// No description provided for @collabNoLanFound.
  ///
  /// In zh, this message translates to:
  /// **'暂未自动发现桌面端。请确认电脑端 qing 已启动，或直接扫码/手动输入电脑 IP。'**
  String get collabNoLanFound;

  /// No description provided for @collabNoteNameHint.
  ///
  /// In zh, this message translates to:
  /// **'例如：开发机 / 测试机（留空自动识别或使用 IP:端口）'**
  String get collabNoteNameHint;

  /// No description provided for @collabNoteNameLabel.
  ///
  /// In zh, this message translates to:
  /// **'备注名称 (可选)'**
  String get collabNoteNameLabel;

  /// No description provided for @collabOrigName.
  ///
  /// In zh, this message translates to:
  /// **'原名: {name}'**
  String collabOrigName(String name);

  /// No description provided for @collabPushFail.
  ///
  /// In zh, this message translates to:
  /// **'推送失败：{err}'**
  String collabPushFail(String err);

  /// No description provided for @collabRefreshLanTip.
  ///
  /// In zh, this message translates to:
  /// **'刷新局域网发现'**
  String get collabRefreshLanTip;

  /// No description provided for @collabRemoveBtn.
  ///
  /// In zh, this message translates to:
  /// **'移除'**
  String get collabRemoveBtn;

  /// No description provided for @collabRemoveDesktopTip.
  ///
  /// In zh, this message translates to:
  /// **'移除桌面端'**
  String get collabRemoveDesktopTip;

  /// No description provided for @collabRemoveErr.
  ///
  /// In zh, this message translates to:
  /// **'移除失败：{err}'**
  String collabRemoveErr(String err);

  /// No description provided for @collabRemoveMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定移除「{name}」({addr}) 吗？'**
  String collabRemoveMsg(String name, String addr);

  /// No description provided for @collabRemoveTitle.
  ///
  /// In zh, this message translates to:
  /// **'移除已配对桌面端'**
  String get collabRemoveTitle;

  /// No description provided for @collabRemovedFail.
  ///
  /// In zh, this message translates to:
  /// **'移除「{name}」失败，请重试'**
  String collabRemovedFail(String name);

  /// No description provided for @collabRemovedOk.
  ///
  /// In zh, this message translates to:
  /// **'已移除「{name}」'**
  String collabRemovedOk(String name);

  /// No description provided for @collabRenameFail.
  ///
  /// In zh, this message translates to:
  /// **'修改名称失败'**
  String get collabRenameFail;

  /// No description provided for @collabRescan.
  ///
  /// In zh, this message translates to:
  /// **'重新扫描'**
  String get collabRescan;

  /// No description provided for @collabRestoreDefault.
  ///
  /// In zh, this message translates to:
  /// **'恢复默认'**
  String get collabRestoreDefault;

  /// No description provided for @collabRestoredDefaultName.
  ///
  /// In zh, this message translates to:
  /// **'已恢复默认名称'**
  String get collabRestoredDefaultName;

  /// No description provided for @collabResyncAppsSub.
  ///
  /// In zh, this message translates to:
  /// **'已开启自动按需增量同步与本地缓存；点击可强制全量刷新'**
  String get collabResyncAppsSub;

  /// No description provided for @collabResyncAppsTitle.
  ///
  /// In zh, this message translates to:
  /// **'重新同步应用与图标至「{name}」'**
  String collabResyncAppsTitle(String name);

  /// No description provided for @collabSavedExtMsg.
  ///
  /// In zh, this message translates to:
  /// **'已保存为通用外部代理：{name}（{addr}）· 可配合其他支持 HTTP 代理的桌面抓包工具使用，点击「开始抓包」即可转发流量'**
  String collabSavedExtMsg(String name, String addr);

  /// No description provided for @collabSavedExtToast.
  ///
  /// In zh, this message translates to:
  /// **'已保存并切换至外部代理「{name}」'**
  String collabSavedExtToast(String name);

  /// No description provided for @collabSavedSwitchToast.
  ///
  /// In zh, this message translates to:
  /// **'已保存并切换至「{name}」'**
  String collabSavedSwitchToast(String name);

  /// No description provided for @collabSavedTargetsCount.
  ///
  /// In zh, this message translates to:
  /// **'已保存目标（{count}）'**
  String collabSavedTargetsCount(int count);

  /// No description provided for @collabScanQrBtn.
  ///
  /// In zh, this message translates to:
  /// **'扫描桌面端二维码添加/连接'**
  String get collabScanQrBtn;

  /// No description provided for @collabSearching.
  ///
  /// In zh, this message translates to:
  /// **'搜索中…'**
  String get collabSearching;

  /// No description provided for @collabSwitchedCollab.
  ///
  /// In zh, this message translates to:
  /// **'已切换至协同模式'**
  String get collabSwitchedCollab;

  /// No description provided for @collabSwitchedStandalone.
  ///
  /// In zh, this message translates to:
  /// **'已切回单体抓包模式'**
  String get collabSwitchedStandalone;

  /// No description provided for @collabSwitchedTarget.
  ///
  /// In zh, this message translates to:
  /// **'已切换协同目标至「{name}」'**
  String collabSwitchedTarget(String name);

  /// No description provided for @collabTagExtProxy.
  ///
  /// In zh, this message translates to:
  /// **'外部代理'**
  String get collabTagExtProxy;

  /// No description provided for @collabTagQingDesktop.
  ///
  /// In zh, this message translates to:
  /// **'Qing 桌面端'**
  String get collabTagQingDesktop;

  /// No description provided for @collabTitle.
  ///
  /// In zh, this message translates to:
  /// **'协同桌面端 qing'**
  String get collabTitle;

  /// No description provided for @collabToggleCollabOff.
  ///
  /// In zh, this message translates to:
  /// **'切换为「协同模式」'**
  String get collabToggleCollabOff;

  /// No description provided for @collabToggleCollabOn.
  ///
  /// In zh, this message translates to:
  /// **'当前已设为「协同模式」（点击切回单体）'**
  String get collabToggleCollabOn;

  /// No description provided for @collabToggleCollabSub.
  ///
  /// In zh, this message translates to:
  /// **'协同模式下拦截与网络控制只走桌面端设置，切回单体自动使用手机本机规则'**
  String get collabToggleCollabSub;

  /// No description provided for @composerAddHeaders.
  ///
  /// In zh, this message translates to:
  /// **'添加请求头'**
  String get composerAddHeaders;

  /// No description provided for @composerAddMultipart.
  ///
  /// In zh, this message translates to:
  /// **'添加 Multipart 分片'**
  String get composerAddMultipart;

  /// No description provided for @composerApiKeyInHeader.
  ///
  /// In zh, this message translates to:
  /// **'放入 Header'**
  String get composerApiKeyInHeader;

  /// No description provided for @composerApiKeyInQuery.
  ///
  /// In zh, this message translates to:
  /// **'放入 Query'**
  String get composerApiKeyInQuery;

  /// No description provided for @composerApiKeyName.
  ///
  /// In zh, this message translates to:
  /// **'Key 名（如 X-API-Key）'**
  String get composerApiKeyName;

  /// No description provided for @composerApiKeyVal.
  ///
  /// In zh, this message translates to:
  /// **'Key 值'**
  String get composerApiKeyVal;

  /// No description provided for @composerAuthNone.
  ///
  /// In zh, this message translates to:
  /// **'无鉴权'**
  String get composerAuthNone;

  /// No description provided for @composerAuthTab.
  ///
  /// In zh, this message translates to:
  /// **'鉴权'**
  String get composerAuthTab;

  /// No description provided for @composerBatchDesc.
  ///
  /// In zh, this message translates to:
  /// **'连续发送当前请求 {count} 次，统计成功率与平均耗时。'**
  String composerBatchDesc(int count);

  /// No description provided for @composerBatchDone.
  ///
  /// In zh, this message translates to:
  /// **'批量发送完成：{ok}/{total} 成功 · 平均 {avg}ms'**
  String composerBatchDone(int ok, int total, int avg);

  /// No description provided for @composerBatchTimes.
  ///
  /// In zh, this message translates to:
  /// **'{count} 次'**
  String composerBatchTimes(int count);

  /// No description provided for @composerBatchTitle.
  ///
  /// In zh, this message translates to:
  /// **'批量发送请求'**
  String get composerBatchTitle;

  /// No description provided for @composerBearerHint.
  ///
  /// In zh, this message translates to:
  /// **'Token (supports token var)'**
  String get composerBearerHint;

  /// No description provided for @composerBodyInputHint.
  ///
  /// In zh, this message translates to:
  /// **'输入请求体内容…'**
  String get composerBodyInputHint;

  /// No description provided for @composerBodyTab.
  ///
  /// In zh, this message translates to:
  /// **'正文'**
  String get composerBodyTab;

  /// No description provided for @composerBuiltinDynVars.
  ///
  /// In zh, this message translates to:
  /// **'内置动态变量'**
  String get composerBuiltinDynVars;

  /// No description provided for @composerCancelled.
  ///
  /// In zh, this message translates to:
  /// **'已取消'**
  String get composerCancelled;

  /// No description provided for @composerClearCookiesMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定清空全部已保存的 REST Cookie 吗？'**
  String get composerClearCookiesMsg;

  /// No description provided for @composerClearCookiesTitle.
  ///
  /// In zh, this message translates to:
  /// **'清空 Cookie Jar'**
  String get composerClearCookiesTitle;

  /// No description provided for @composerClearHistory.
  ///
  /// In zh, this message translates to:
  /// **'清空历史'**
  String get composerClearHistory;

  /// No description provided for @composerColFallback.
  ///
  /// In zh, this message translates to:
  /// **'集合'**
  String get composerColFallback;

  /// No description provided for @composerColHistorySub.
  ///
  /// In zh, this message translates to:
  /// **'数据直连内核 /api/rest 持久化存储'**
  String get composerColHistorySub;

  /// No description provided for @composerColHistoryTitle.
  ///
  /// In zh, this message translates to:
  /// **'集合与历史'**
  String get composerColHistoryTitle;

  /// No description provided for @composerCookieJarSub.
  ///
  /// In zh, this message translates to:
  /// **'REST 引擎自动携带与更新的 Cookie'**
  String get composerCookieJarSub;

  /// No description provided for @composerCreateBtn.
  ///
  /// In zh, this message translates to:
  /// **'创建'**
  String get composerCreateBtn;

  /// No description provided for @composerCurrentEnv.
  ///
  /// In zh, this message translates to:
  /// **'当前环境：{name}'**
  String composerCurrentEnv(String name);

  /// No description provided for @composerDefaultColName.
  ///
  /// In zh, this message translates to:
  /// **'默认集合'**
  String get composerDefaultColName;

  /// No description provided for @composerEmptyRespBody.
  ///
  /// In zh, this message translates to:
  /// **'<空响应体>'**
  String get composerEmptyRespBody;

  /// No description provided for @composerEnvNameLabel.
  ///
  /// In zh, this message translates to:
  /// **'环境名（如 测试/生产）'**
  String get composerEnvNameLabel;

  /// No description provided for @composerEnvSub.
  ///
  /// In zh, this message translates to:
  /// **'点击切换当前激活环境'**
  String get composerEnvSub;

  /// No description provided for @composerEnvTip.
  ///
  /// In zh, this message translates to:
  /// **'环境变量'**
  String get composerEnvTip;

  /// No description provided for @composerEnvTitle.
  ///
  /// In zh, this message translates to:
  /// **'环境变量（var）'**
  String get composerEnvTitle;

  /// No description provided for @composerFavoriteFallback.
  ///
  /// In zh, this message translates to:
  /// **'收藏请求'**
  String get composerFavoriteFallback;

  /// No description provided for @composerFileTag.
  ///
  /// In zh, this message translates to:
  /// **'文件'**
  String get composerFileTag;

  /// No description provided for @composerHeadersTab.
  ///
  /// In zh, this message translates to:
  /// **'头({count})'**
  String composerHeadersTab(int count);

  /// No description provided for @composerImportColOk.
  ///
  /// In zh, this message translates to:
  /// **'导入集合成功'**
  String get composerImportColOk;

  /// No description provided for @composerImportColTip.
  ///
  /// In zh, this message translates to:
  /// **'导入 Postman / OpenAPI / Qing 集合'**
  String get composerImportColTip;

  /// No description provided for @composerImportCurlTitle.
  ///
  /// In zh, this message translates to:
  /// **'导入 cURL 命令'**
  String get composerImportCurlTitle;

  /// No description provided for @composerImportedCurl.
  ///
  /// In zh, this message translates to:
  /// **'已导入 cURL'**
  String get composerImportedCurl;

  /// No description provided for @composerInitVarKey.
  ///
  /// In zh, this message translates to:
  /// **'初始变量名'**
  String get composerInitVarKey;

  /// No description provided for @composerInitVarVal.
  ///
  /// In zh, this message translates to:
  /// **'初始变量值'**
  String get composerInitVarVal;

  /// No description provided for @composerJsonSyntaxErr.
  ///
  /// In zh, this message translates to:
  /// **'JSON 语法有误'**
  String get composerJsonSyntaxErr;

  /// No description provided for @composerLegacyMigrated.
  ///
  /// In zh, this message translates to:
  /// **'旧版迁移收藏'**
  String get composerLegacyMigrated;

  /// No description provided for @composerMenuBatchN.
  ///
  /// In zh, this message translates to:
  /// **'批量发送 N 次'**
  String get composerMenuBatchN;

  /// No description provided for @composerNeedUrl.
  ///
  /// In zh, this message translates to:
  /// **'请先输入请求 URL'**
  String get composerNeedUrl;

  /// No description provided for @composerNewEnvBtn.
  ///
  /// In zh, this message translates to:
  /// **'新建环境'**
  String get composerNewEnvBtn;

  /// No description provided for @composerNewEnvTitle.
  ///
  /// In zh, this message translates to:
  /// **'新建环境变量集合'**
  String get composerNewEnvTitle;

  /// No description provided for @composerNoBinPicked.
  ///
  /// In zh, this message translates to:
  /// **'未选择二进制文件'**
  String get composerNoBinPicked;

  /// No description provided for @composerNoBodySent.
  ///
  /// In zh, this message translates to:
  /// **'当前请求不发送 Body'**
  String get composerNoBodySent;

  /// No description provided for @composerNoColsSub.
  ///
  /// In zh, this message translates to:
  /// **'点击右上角书签图标保存当前请求，或导入 Postman/OpenAPI 文件。'**
  String get composerNoColsSub;

  /// No description provided for @composerNoColsTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无请求集合'**
  String get composerNoColsTitle;

  /// No description provided for @composerNoCookiesSub.
  ///
  /// In zh, this message translates to:
  /// **'发送带 Set-Cookie 响应的请求后会自动记录。'**
  String get composerNoCookiesSub;

  /// No description provided for @composerNoCookiesTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无 Cookie'**
  String get composerNoCookiesTitle;

  /// No description provided for @composerNoExtraAuth.
  ///
  /// In zh, this message translates to:
  /// **'当前未启用额外鉴权头'**
  String get composerNoExtraAuth;

  /// No description provided for @composerNoFilePicked.
  ///
  /// In zh, this message translates to:
  /// **'未选择文件'**
  String get composerNoFilePicked;

  /// No description provided for @composerNoHistSub.
  ///
  /// In zh, this message translates to:
  /// **'发送请求后会自动写入内核历史。'**
  String get composerNoHistSub;

  /// No description provided for @composerNoHistTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无发送历史'**
  String get composerNoHistTitle;

  /// No description provided for @composerNoSetCookie.
  ///
  /// In zh, this message translates to:
  /// **'无 Set-Cookie 响应头'**
  String get composerNoSetCookie;

  /// No description provided for @composerNone.
  ///
  /// In zh, this message translates to:
  /// **'无'**
  String get composerNone;

  /// No description provided for @composerParamsTab.
  ///
  /// In zh, this message translates to:
  /// **'参数({count})'**
  String composerParamsTab(int count);

  /// No description provided for @composerParseFill.
  ///
  /// In zh, this message translates to:
  /// **'解析填充'**
  String get composerParseFill;

  /// No description provided for @composerPassword.
  ///
  /// In zh, this message translates to:
  /// **'密码'**
  String get composerPassword;

  /// No description provided for @composerReqFailed.
  ///
  /// In zh, this message translates to:
  /// **'请求失败'**
  String get composerReqFailed;

  /// No description provided for @composerReqNameLabel.
  ///
  /// In zh, this message translates to:
  /// **'请求名称'**
  String get composerReqNameLabel;

  /// No description provided for @composerRespBodyTab.
  ///
  /// In zh, this message translates to:
  /// **'响应体'**
  String get composerRespBodyTab;

  /// No description provided for @composerRespHeadersTab.
  ///
  /// In zh, this message translates to:
  /// **'响应头({count})'**
  String composerRespHeadersTab(int count);

  /// No description provided for @composerSaveCurrentTip.
  ///
  /// In zh, this message translates to:
  /// **'保存当前请求'**
  String get composerSaveCurrentTip;

  /// No description provided for @composerSaveToColTitle.
  ///
  /// In zh, this message translates to:
  /// **'保存当前请求到集合'**
  String get composerSaveToColTitle;

  /// No description provided for @composerSavedToCol.
  ///
  /// In zh, this message translates to:
  /// **'已保存到集合「{name}」'**
  String composerSavedToCol(String name);

  /// No description provided for @composerStartSend.
  ///
  /// In zh, this message translates to:
  /// **'开始发送'**
  String get composerStartSend;

  /// No description provided for @composerTabCols.
  ///
  /// In zh, this message translates to:
  /// **'集合 ({count})'**
  String composerTabCols(int count);

  /// No description provided for @composerTabHist.
  ///
  /// In zh, this message translates to:
  /// **'历史 ({count})'**
  String composerTabHist(int count);

  /// No description provided for @composerTitle.
  ///
  /// In zh, this message translates to:
  /// **'REST 构造器'**
  String get composerTitle;

  /// No description provided for @composerUrlHint.
  ///
  /// In zh, this message translates to:
  /// **'https://api.example.com/v1 (supports var)'**
  String get composerUrlHint;

  /// No description provided for @composerUsername.
  ///
  /// In zh, this message translates to:
  /// **'用户名'**
  String get composerUsername;

  /// No description provided for @composerVarCount.
  ///
  /// In zh, this message translates to:
  /// **'{count} 个变量'**
  String composerVarCount(int count);

  /// No description provided for @controllerCollabNeedDesktop.
  ///
  /// In zh, this message translates to:
  /// **'请先在「协同」页添加桌面端地址'**
  String get controllerCollabNeedDesktop;

  /// No description provided for @controllerCollabNeedTarget.
  ///
  /// In zh, this message translates to:
  /// **'请先在「协同」页添加桌面端或自定义代理地址'**
  String get controllerCollabNeedTarget;

  /// No description provided for @controllerCollabReconnectFailed.
  ///
  /// In zh, this message translates to:
  /// **'重连桌面端失败：{err}'**
  String controllerCollabReconnectFailed(String err);

  /// No description provided for @controllerCollabReconnectTitle.
  ///
  /// In zh, this message translates to:
  /// **'Qing 协同重连失败'**
  String get controllerCollabReconnectTitle;

  /// No description provided for @controllerCollabUnreachable.
  ///
  /// In zh, this message translates to:
  /// **'无法连接桌面端或开启桌面端抓包'**
  String get controllerCollabUnreachable;

  /// No description provided for @controllerHistoryAutoSave.
  ///
  /// In zh, this message translates to:
  /// **'自动保存'**
  String get controllerHistoryAutoSave;

  /// No description provided for @controllerHistoryStopSave.
  ///
  /// In zh, this message translates to:
  /// **'停止抓包'**
  String get controllerHistoryStopSave;

  /// No description provided for @controllerKernelInitFailed.
  ///
  /// In zh, this message translates to:
  /// **'初始化本地内核失败：{err}'**
  String controllerKernelInitFailed(String err);

  /// No description provided for @controllerKernelNotReadyLater.
  ///
  /// In zh, this message translates to:
  /// **'本地抓包内核未就绪，请稍后重试'**
  String get controllerKernelNotReadyLater;

  /// No description provided for @controllerKernelNotReadyRetry.
  ///
  /// In zh, this message translates to:
  /// **'本地抓包内核未就绪，请点击重试'**
  String get controllerKernelNotReadyRetry;

  /// No description provided for @controllerRefreshFlowsFailed.
  ///
  /// In zh, this message translates to:
  /// **'刷新流量列表失败：{err}'**
  String controllerRefreshFlowsFailed(String err);

  /// No description provided for @controllerStartErr.
  ///
  /// In zh, this message translates to:
  /// **'启动抓包异常：{err}'**
  String controllerStartErr(String err);

  /// No description provided for @controllerStartFailed.
  ///
  /// In zh, this message translates to:
  /// **'启动抓包失败'**
  String get controllerStartFailed;

  /// No description provided for @controllerStopFailed.
  ///
  /// In zh, this message translates to:
  /// **'停止抓包失败：{err}'**
  String controllerStopFailed(String err);

  /// No description provided for @controllerSwitchDesktopFailed.
  ///
  /// In zh, this message translates to:
  /// **'切换桌面端失败'**
  String get controllerSwitchDesktopFailed;

  /// No description provided for @controllerSyncBpErr.
  ///
  /// In zh, this message translates to:
  /// **'同步断点失败：{err}'**
  String controllerSyncBpErr(String err);

  /// No description provided for @controllerSyncBpMerge.
  ///
  /// In zh, this message translates to:
  /// **'断点 +{count} 条'**
  String controllerSyncBpMerge(int count);

  /// No description provided for @controllerSyncBpReadErr.
  ///
  /// In zh, this message translates to:
  /// **'读取本机断点配置失败，已取消合并以免覆盖现有规则'**
  String get controllerSyncBpReadErr;

  /// No description provided for @controllerSyncBpReplace.
  ///
  /// In zh, this message translates to:
  /// **'断点 {count} 条(覆盖)'**
  String controllerSyncBpReplace(int count);

  /// No description provided for @controllerSyncDone.
  ///
  /// In zh, this message translates to:
  /// **'已同步至本机：{summary}'**
  String controllerSyncDone(String summary);

  /// No description provided for @controllerSyncEmpty.
  ///
  /// In zh, this message translates to:
  /// **'未选择需要同步的规则模块'**
  String get controllerSyncEmpty;

  /// No description provided for @controllerSyncFailed.
  ///
  /// In zh, this message translates to:
  /// **'同步失败：{err}'**
  String controllerSyncFailed(String err);

  /// No description provided for @controllerSyncFetchFailed.
  ///
  /// In zh, this message translates to:
  /// **'无法拉取桌面端规则，请检查网络连接'**
  String get controllerSyncFetchFailed;

  /// No description provided for @controllerSyncGwErr.
  ///
  /// In zh, this message translates to:
  /// **'同步网关失败：{err}'**
  String controllerSyncGwErr(String err);

  /// No description provided for @controllerSyncGwMerge.
  ///
  /// In zh, this message translates to:
  /// **'网关 +{count} 条'**
  String controllerSyncGwMerge(int count);

  /// No description provided for @controllerSyncGwReadErr.
  ///
  /// In zh, this message translates to:
  /// **'读取本机网关配置失败，已取消合并以免覆盖现有规则'**
  String get controllerSyncGwReadErr;

  /// No description provided for @controllerSyncGwReplace.
  ///
  /// In zh, this message translates to:
  /// **'网关 {count} 条(覆盖)'**
  String controllerSyncGwReplace(int count);

  /// No description provided for @controllerSyncHlDone.
  ///
  /// In zh, this message translates to:
  /// **'自动高亮'**
  String get controllerSyncHlDone;

  /// No description provided for @controllerSyncHlErr.
  ///
  /// In zh, this message translates to:
  /// **'同步自动高亮失败：{err}'**
  String controllerSyncHlErr(String err);

  /// No description provided for @controllerSyncNotCollab.
  ///
  /// In zh, this message translates to:
  /// **'当前未连接到桌面端协同模式'**
  String get controllerSyncNotCollab;

  /// No description provided for @controllerSyncRewriteErr.
  ///
  /// In zh, this message translates to:
  /// **'同步重写失败：{err}'**
  String controllerSyncRewriteErr(String err);

  /// No description provided for @controllerSyncRewriteFolderErr.
  ///
  /// In zh, this message translates to:
  /// **'保存本机重写文件夹配置失败'**
  String get controllerSyncRewriteFolderErr;

  /// No description provided for @controllerSyncRewriteMerge.
  ///
  /// In zh, this message translates to:
  /// **'重写 +{count} 条'**
  String controllerSyncRewriteMerge(int count);

  /// No description provided for @controllerSyncRewriteReadErr.
  ///
  /// In zh, this message translates to:
  /// **'读取本机重写规则失败，已取消合并以免覆盖现有规则'**
  String get controllerSyncRewriteReadErr;

  /// No description provided for @controllerSyncRewriteReplace.
  ///
  /// In zh, this message translates to:
  /// **'重写 {count} 条(覆盖)'**
  String controllerSyncRewriteReplace(int count);

  /// No description provided for @controllerSyncSslDone.
  ///
  /// In zh, this message translates to:
  /// **'SSL 代理策略'**
  String get controllerSyncSslDone;

  /// No description provided for @controllerSyncSslErr.
  ///
  /// In zh, this message translates to:
  /// **'同步 SSL 代理失败：{err}'**
  String controllerSyncSslErr(String err);

  /// No description provided for @controllerSyncThErr.
  ///
  /// In zh, this message translates to:
  /// **'同步限速失败：{err}'**
  String controllerSyncThErr(String err);

  /// No description provided for @controllerSyncThMerge.
  ///
  /// In zh, this message translates to:
  /// **'限速 +{count} 条'**
  String controllerSyncThMerge(int count);

  /// No description provided for @controllerSyncThReadErr.
  ///
  /// In zh, this message translates to:
  /// **'读取本机限速配置失败，已取消合并以免覆盖现有规则'**
  String get controllerSyncThReadErr;

  /// No description provided for @controllerSyncThReplace.
  ///
  /// In zh, this message translates to:
  /// **'限速 {count} 条(覆盖)'**
  String controllerSyncThReplace(int count);

  /// No description provided for @controllerUnknownApp.
  ///
  /// In zh, this message translates to:
  /// **'未知应用'**
  String get controllerUnknownApp;

  /// No description provided for @diagnosticsClipDiskLine.
  ///
  /// In zh, this message translates to:
  /// **'\n磁盘占用：{total}（正文 {bodies} · 历史 {history}）'**
  String diagnosticsClipDiskLine(String total, String bodies, String history);

  /// No description provided for @diagnosticsClipText.
  ///
  /// In zh, this message translates to:
  /// **'运行模式：{mode}\n内核运行：{core}\n本地 API：{api}\n本地代理：{proxy}\nTUN 状态：{tun}（活跃 {active} / 累计 {total}）\n底层网络：{net}\n悬浮窗：{overlay} · 挂起断点：{bp}{disk}'**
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
  );

  /// No description provided for @diagnosticsCopied.
  ///
  /// In zh, this message translates to:
  /// **'已复制内核诊断信息'**
  String get diagnosticsCopied;

  /// No description provided for @diagnosticsCopyFullBtn.
  ///
  /// In zh, this message translates to:
  /// **'复制完整诊断信息'**
  String get diagnosticsCopyFullBtn;

  /// No description provided for @diagnosticsCopyTip.
  ///
  /// In zh, this message translates to:
  /// **'复制诊断信息'**
  String get diagnosticsCopyTip;

  /// No description provided for @diagnosticsDiskBodies.
  ///
  /// In zh, this message translates to:
  /// **'正文缓存'**
  String get diagnosticsDiskBodies;

  /// No description provided for @diagnosticsDiskEmptyCoreOff.
  ///
  /// In zh, this message translates to:
  /// **'本地内核未启动，启动后可查看正文缓存与历史归档占用。'**
  String get diagnosticsDiskEmptyCoreOff;

  /// No description provided for @diagnosticsDiskEmptyCoreOn.
  ///
  /// In zh, this message translates to:
  /// **'暂未获取到磁盘占用统计，可点击右上角刷新重试。'**
  String get diagnosticsDiskEmptyCoreOn;

  /// No description provided for @diagnosticsDiskHistory.
  ///
  /// In zh, this message translates to:
  /// **'历史归档'**
  String get diagnosticsDiskHistory;

  /// No description provided for @diagnosticsDiskTotal.
  ///
  /// In zh, this message translates to:
  /// **'总磁盘占用'**
  String get diagnosticsDiskTotal;

  /// No description provided for @diagnosticsHeroReady.
  ///
  /// In zh, this message translates to:
  /// **'Qing 内核已就绪'**
  String get diagnosticsHeroReady;

  /// No description provided for @diagnosticsHeroStopped.
  ///
  /// In zh, this message translates to:
  /// **'Qing 内核未启动'**
  String get diagnosticsHeroStopped;

  /// No description provided for @diagnosticsHeroTunOff.
  ///
  /// In zh, this message translates to:
  /// **'TUN 当前未开启 · 累计处理 {count} 连接'**
  String diagnosticsHeroTunOff(int count);

  /// No description provided for @diagnosticsHeroTunOn.
  ///
  /// In zh, this message translates to:
  /// **'TUN 转发运行中 · 活跃 {count} 连接'**
  String diagnosticsHeroTunOn(int count);

  /// No description provided for @diagnosticsLblConns.
  ///
  /// In zh, this message translates to:
  /// **'连接统计'**
  String get diagnosticsLblConns;

  /// No description provided for @diagnosticsLblCore.
  ///
  /// In zh, this message translates to:
  /// **'内核状态'**
  String get diagnosticsLblCore;

  /// No description provided for @diagnosticsLblLocalApi.
  ///
  /// In zh, this message translates to:
  /// **'本地 API'**
  String get diagnosticsLblLocalApi;

  /// No description provided for @diagnosticsLblLocalProxy.
  ///
  /// In zh, this message translates to:
  /// **'本地代理'**
  String get diagnosticsLblLocalProxy;

  /// No description provided for @diagnosticsLblMode.
  ///
  /// In zh, this message translates to:
  /// **'运行模式'**
  String get diagnosticsLblMode;

  /// No description provided for @diagnosticsLblNet.
  ///
  /// In zh, this message translates to:
  /// **'底层网络'**
  String get diagnosticsLblNet;

  /// No description provided for @diagnosticsLblOverlay.
  ///
  /// In zh, this message translates to:
  /// **'系统悬浮窗'**
  String get diagnosticsLblOverlay;

  /// No description provided for @diagnosticsLblPendingBp.
  ///
  /// In zh, this message translates to:
  /// **'挂起断点'**
  String get diagnosticsLblPendingBp;

  /// No description provided for @diagnosticsLblTun.
  ///
  /// In zh, this message translates to:
  /// **'TUN 状态'**
  String get diagnosticsLblTun;

  /// No description provided for @diagnosticsModeCollabShort.
  ///
  /// In zh, this message translates to:
  /// **'协同'**
  String get diagnosticsModeCollabShort;

  /// No description provided for @diagnosticsModeLocalShort.
  ///
  /// In zh, this message translates to:
  /// **'单体'**
  String get diagnosticsModeLocalShort;

  /// No description provided for @diagnosticsRefreshTip.
  ///
  /// In zh, this message translates to:
  /// **'刷新状态'**
  String get diagnosticsRefreshTip;

  /// No description provided for @diagnosticsSecDisk.
  ///
  /// In zh, this message translates to:
  /// **'磁盘与缓存占用'**
  String get diagnosticsSecDisk;

  /// No description provided for @diagnosticsSecMetrics.
  ///
  /// In zh, this message translates to:
  /// **'运行指标明细'**
  String get diagnosticsSecMetrics;

  /// No description provided for @diagnosticsTitle.
  ///
  /// In zh, this message translates to:
  /// **'内核状态与诊断'**
  String get diagnosticsTitle;

  /// No description provided for @diagnosticsValCollab.
  ///
  /// In zh, this message translates to:
  /// **'协同模式'**
  String get diagnosticsValCollab;

  /// No description provided for @diagnosticsValCollabAddr.
  ///
  /// In zh, this message translates to:
  /// **'协同模式 ({addr})'**
  String diagnosticsValCollabAddr(String addr);

  /// No description provided for @diagnosticsValConns.
  ///
  /// In zh, this message translates to:
  /// **'活跃 {active} / 累计 {total}'**
  String diagnosticsValConns(int active, int total);

  /// No description provided for @diagnosticsValDetecting.
  ///
  /// In zh, this message translates to:
  /// **'检测中'**
  String get diagnosticsValDetecting;

  /// No description provided for @diagnosticsValLocal.
  ///
  /// In zh, this message translates to:
  /// **'本机单体模式'**
  String get diagnosticsValLocal;

  /// No description provided for @diagnosticsValOverlayOff.
  ///
  /// In zh, this message translates to:
  /// **'已关闭'**
  String get diagnosticsValOverlayOff;

  /// No description provided for @diagnosticsValOverlayOn.
  ///
  /// In zh, this message translates to:
  /// **'显示中'**
  String get diagnosticsValOverlayOn;

  /// No description provided for @diagnosticsValPendingBp.
  ///
  /// In zh, this message translates to:
  /// **'{count} 条'**
  String diagnosticsValPendingBp(int count);

  /// No description provided for @dnsEmptySub.
  ///
  /// In zh, this message translates to:
  /// **'仅支持标准 DNS 或 DoH 二进制查询/响应。'**
  String get dnsEmptySub;

  /// No description provided for @dnsEmptyTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无可解析的 DNS 报文'**
  String get dnsEmptyTitle;

  /// No description provided for @dnsSecDetail.
  ///
  /// In zh, this message translates to:
  /// **'DNS 解析详情'**
  String get dnsSecDetail;

  /// No description provided for @dnsSecRawJson.
  ///
  /// In zh, this message translates to:
  /// **'原始 JSON'**
  String get dnsSecRawJson;

  /// No description provided for @filterUnnamed.
  ///
  /// In zh, this message translates to:
  /// **'未命名筛选'**
  String get filterUnnamed;

  /// No description provided for @flowDetailAttrApp.
  ///
  /// In zh, this message translates to:
  /// **'应用'**
  String get flowDetailAttrApp;

  /// No description provided for @flowDetailAttrClientAddr.
  ///
  /// In zh, this message translates to:
  /// **'客户端地址'**
  String get flowDetailAttrClientAddr;

  /// No description provided for @flowDetailAttrConnStream.
  ///
  /// In zh, this message translates to:
  /// **'连接 / 流 ID'**
  String get flowDetailAttrConnStream;

  /// No description provided for @flowDetailAttrDuration.
  ///
  /// In zh, this message translates to:
  /// **'总耗时'**
  String get flowDetailAttrDuration;

  /// No description provided for @flowDetailAttrError.
  ///
  /// In zh, this message translates to:
  /// **'错误信息'**
  String get flowDetailAttrError;

  /// No description provided for @flowDetailAttrFailed.
  ///
  /// In zh, this message translates to:
  /// **'失败: {err}'**
  String flowDetailAttrFailed(String err);

  /// No description provided for @flowDetailAttrGateway.
  ///
  /// In zh, this message translates to:
  /// **'网关处置'**
  String get flowDetailAttrGateway;

  /// No description provided for @flowDetailAttrInProgress.
  ///
  /// In zh, this message translates to:
  /// **'进行中'**
  String get flowDetailAttrInProgress;

  /// No description provided for @flowDetailAttrMethod.
  ///
  /// In zh, this message translates to:
  /// **'请求方法'**
  String get flowDetailAttrMethod;

  /// No description provided for @flowDetailAttrProtocol.
  ///
  /// In zh, this message translates to:
  /// **'协议'**
  String get flowDetailAttrProtocol;

  /// No description provided for @flowDetailAttrReplayed.
  ///
  /// In zh, this message translates to:
  /// **'重发请求'**
  String get flowDetailAttrReplayed;

  /// No description provided for @flowDetailAttrReqSize.
  ///
  /// In zh, this message translates to:
  /// **'请求大小'**
  String get flowDetailAttrReqSize;

  /// No description provided for @flowDetailAttrReqType.
  ///
  /// In zh, this message translates to:
  /// **'请求类型'**
  String get flowDetailAttrReqType;

  /// No description provided for @flowDetailAttrRespSize.
  ///
  /// In zh, this message translates to:
  /// **'响应大小'**
  String get flowDetailAttrRespSize;

  /// No description provided for @flowDetailAttrRespType.
  ///
  /// In zh, this message translates to:
  /// **'响应类型'**
  String get flowDetailAttrRespType;

  /// No description provided for @flowDetailAttrServerAddr.
  ///
  /// In zh, this message translates to:
  /// **'服务器地址'**
  String get flowDetailAttrServerAddr;

  /// No description provided for @flowDetailAttrSizeBreakdown.
  ///
  /// In zh, this message translates to:
  /// **'{total} (头 {hdr} + 体 {body})'**
  String flowDetailAttrSizeBreakdown(String total, String hdr, String body);

  /// No description provided for @flowDetailAttrSource.
  ///
  /// In zh, this message translates to:
  /// **'来源标记'**
  String get flowDetailAttrSource;

  /// No description provided for @flowDetailAttrStatus.
  ///
  /// In zh, this message translates to:
  /// **'状态码'**
  String get flowDetailAttrStatus;

  /// No description provided for @flowDetailAttrTime.
  ///
  /// In zh, this message translates to:
  /// **'发起时间'**
  String get flowDetailAttrTime;

  /// No description provided for @flowDetailAttrTotalSize.
  ///
  /// In zh, this message translates to:
  /// **'传输总量'**
  String get flowDetailAttrTotalSize;

  /// No description provided for @flowDetailBinB64Invalid.
  ///
  /// In zh, this message translates to:
  /// **'二进制 Base64 数据无效或已截断，无法生成 Hex 视图'**
  String get flowDetailBinB64Invalid;

  /// No description provided for @flowDetailBinInvalidTextHint.
  ///
  /// In zh, this message translates to:
  /// **'二进制正文（Base64 数据无效或已截断，长度 {len}），无法按文本解码。'**
  String flowDetailBinInvalidTextHint(int len);

  /// No description provided for @flowDetailBinNoTextHint.
  ///
  /// In zh, this message translates to:
  /// **'二进制正文（共 {len} B），无纯文本表示。\n请切换至「Hex」{imgHint}视图查看，或点击右上角「复制」获取 Base64 原文。'**
  String flowDetailBinNoTextHint(int len, String imgHint);

  /// No description provided for @flowDetailBinaryBodyHint.
  ///
  /// In zh, this message translates to:
  /// **'<二进制正文 · {size} · Base64 长度 {len}，请切换至「{tab}」页签以 Hex 或图片方式查看>'**
  String flowDetailBinaryBodyHint(String size, int len, String tab);

  /// No description provided for @flowDetailBodyTruncatedHint.
  ///
  /// In zh, this message translates to:
  /// **'当前正文较大，已按轻量模式截断预览。'**
  String get flowDetailBodyTruncatedHint;

  /// No description provided for @flowDetailCopiedBase64.
  ///
  /// In zh, this message translates to:
  /// **'已复制 Base64 正文'**
  String get flowDetailCopiedBase64;

  /// No description provided for @flowDetailCopiedBody.
  ///
  /// In zh, this message translates to:
  /// **'已复制正文'**
  String get flowDetailCopiedBody;

  /// No description provided for @flowDetailCopiedCookie.
  ///
  /// In zh, this message translates to:
  /// **'已复制 Cookie'**
  String get flowDetailCopiedCookie;

  /// No description provided for @flowDetailCopiedCurl.
  ///
  /// In zh, this message translates to:
  /// **'已复制 cURL 命令'**
  String get flowDetailCopiedCurl;

  /// No description provided for @flowDetailCopiedFormField.
  ///
  /// In zh, this message translates to:
  /// **'已复制表单字段'**
  String get flowDetailCopiedFormField;

  /// No description provided for @flowDetailCopiedHex.
  ///
  /// In zh, this message translates to:
  /// **'已复制 Hex 正文'**
  String get flowDetailCopiedHex;

  /// No description provided for @flowDetailCopiedJson.
  ///
  /// In zh, this message translates to:
  /// **'已复制 JSON'**
  String get flowDetailCopiedJson;

  /// No description provided for @flowDetailCopiedRawReq.
  ///
  /// In zh, this message translates to:
  /// **'已复制原始请求'**
  String get flowDetailCopiedRawReq;

  /// No description provided for @flowDetailCopiedRawResp.
  ///
  /// In zh, this message translates to:
  /// **'已复制原始响应'**
  String get flowDetailCopiedRawResp;

  /// No description provided for @flowDetailDecodeErrEmpty.
  ///
  /// In zh, this message translates to:
  /// **'解码失败或无数据'**
  String get flowDetailDecodeErrEmpty;

  /// No description provided for @flowDetailDecodeResultTitle.
  ///
  /// In zh, this message translates to:
  /// **'{kind} 解码结果'**
  String flowDetailDecodeResultTitle(String kind);

  /// No description provided for @flowDetailDiffBaseSetTip.
  ///
  /// In zh, this message translates to:
  /// **'已设为对比基准，请在另一条会话选择「与基准对比」'**
  String get flowDetailDiffBaseSetTip;

  /// No description provided for @flowDetailEditReplayTip.
  ///
  /// In zh, this message translates to:
  /// **'编辑并重发'**
  String get flowDetailEditReplayTip;

  /// No description provided for @flowDetailEmbeddedJson.
  ///
  /// In zh, this message translates to:
  /// **'内嵌 JSON'**
  String get flowDetailEmbeddedJson;

  /// No description provided for @flowDetailEmbeddedJsonSub.
  ///
  /// In zh, this message translates to:
  /// **'内嵌 JSON 格式化预览'**
  String get flowDetailEmbeddedJsonSub;

  /// No description provided for @flowDetailExportFlowOnlyLive.
  ///
  /// In zh, this message translates to:
  /// **'导出 .flow 失败（仅支持实时库或历史批次会话）'**
  String get flowDetailExportFlowOnlyLive;

  /// No description provided for @flowDetailExportHarOnlyLive.
  ///
  /// In zh, this message translates to:
  /// **'导出 HAR 失败（仅支持导出实时库或历史批次中的会话）'**
  String get flowDetailExportHarOnlyLive;

  /// No description provided for @flowDetailExportedFlowShare.
  ///
  /// In zh, this message translates to:
  /// **'已导出 .flow 并调用系统分享'**
  String get flowDetailExportedFlowShare;

  /// No description provided for @flowDetailExportedHarShare.
  ///
  /// In zh, this message translates to:
  /// **'已导出 HAR 并调用系统分享'**
  String get flowDetailExportedHarShare;

  /// No description provided for @flowDetailFieldDefault.
  ///
  /// In zh, this message translates to:
  /// **'字段'**
  String get flowDetailFieldDefault;

  /// No description provided for @flowDetailFmtJsonTip.
  ///
  /// In zh, this message translates to:
  /// **'格式化查看 JSON'**
  String get flowDetailFmtJsonTip;

  /// No description provided for @flowDetailFormFieldTitle.
  ///
  /// In zh, this message translates to:
  /// **'表单字段「{name}」'**
  String flowDetailFormFieldTitle(String name);

  /// No description provided for @flowDetailHexTruncated.
  ///
  /// In zh, this message translates to:
  /// **'…（共 {len} 字节，仅展示前 4KB）'**
  String flowDetailHexTruncated(int len);

  /// No description provided for @flowDetailHighlightSub.
  ///
  /// In zh, this message translates to:
  /// **'高亮颜色将同步到列表与桌面端规则体系'**
  String get flowDetailHighlightSub;

  /// No description provided for @flowDetailHighlightTitle.
  ///
  /// In zh, this message translates to:
  /// **'设置会话高亮'**
  String get flowDetailHighlightTitle;

  /// No description provided for @flowDetailHitBreakpoint.
  ///
  /// In zh, this message translates to:
  /// **'断点'**
  String get flowDetailHitBreakpoint;

  /// No description provided for @flowDetailHitCount.
  ///
  /// In zh, this message translates to:
  /// **'命中 {count} 次'**
  String flowDetailHitCount(int count);

  /// No description provided for @flowDetailHitGate.
  ///
  /// In zh, this message translates to:
  /// **'网关'**
  String get flowDetailHitGate;

  /// No description provided for @flowDetailHitMapLocal.
  ///
  /// In zh, this message translates to:
  /// **'本地映射'**
  String get flowDetailHitMapLocal;

  /// No description provided for @flowDetailHitMirror.
  ///
  /// In zh, this message translates to:
  /// **'镜像'**
  String get flowDetailHitMirror;

  /// No description provided for @flowDetailHitRewrite.
  ///
  /// In zh, this message translates to:
  /// **'重写'**
  String get flowDetailHitRewrite;

  /// No description provided for @flowDetailHitScript.
  ///
  /// In zh, this message translates to:
  /// **'脚本'**
  String get flowDetailHitScript;

  /// No description provided for @flowDetailImageB64Invalid.
  ///
  /// In zh, this message translates to:
  /// **'图片 Base64 数据无效或已截断，无法解码展示'**
  String get flowDetailImageB64Invalid;

  /// No description provided for @flowDetailImageDecodeFail.
  ///
  /// In zh, this message translates to:
  /// **'图片解码失败'**
  String get flowDetailImageDecodeFail;

  /// No description provided for @flowDetailImageMetaHint.
  ///
  /// In zh, this message translates to:
  /// **'{ct}{size}（点击图片可放大缩放）'**
  String flowDetailImageMetaHint(String ct, String size);

  /// No description provided for @flowDetailImagePreview.
  ///
  /// In zh, this message translates to:
  /// **'图片预览'**
  String get flowDetailImagePreview;

  /// No description provided for @flowDetailJwtExpSub.
  ///
  /// In zh, this message translates to:
  /// **'{state} · 过期时间 {time}'**
  String flowDetailJwtExpSub(String state, String time);

  /// No description provided for @flowDetailJwtExpired.
  ///
  /// In zh, this message translates to:
  /// **'已过期'**
  String get flowDetailJwtExpired;

  /// No description provided for @flowDetailJwtNoExp.
  ///
  /// In zh, this message translates to:
  /// **'无 exp 过期字段'**
  String get flowDetailJwtNoExp;

  /// No description provided for @flowDetailJwtResultTitle.
  ///
  /// In zh, this message translates to:
  /// **'JWT 解码结果'**
  String get flowDetailJwtResultTitle;

  /// No description provided for @flowDetailJwtValid.
  ///
  /// In zh, this message translates to:
  /// **'有效'**
  String get flowDetailJwtValid;

  /// No description provided for @flowDetailLoadDetailErr.
  ///
  /// In zh, this message translates to:
  /// **'加载详情失败：{err}'**
  String flowDetailLoadDetailErr(String err);

  /// No description provided for @flowDetailLoadFullBody.
  ///
  /// In zh, this message translates to:
  /// **'加载完整正文'**
  String get flowDetailLoadFullBody;

  /// No description provided for @flowDetailLoadFullBodyFail.
  ///
  /// In zh, this message translates to:
  /// **'拉取完整解码正文失败（可能正文未落盘或已被清理）'**
  String get flowDetailLoadFullBodyFail;

  /// No description provided for @flowDetailMenuCodeGen21.
  ///
  /// In zh, this message translates to:
  /// **'生成代码（21 种语言）'**
  String get flowDetailMenuCodeGen21;

  /// No description provided for @flowDetailMenuCopyCurl.
  ///
  /// In zh, this message translates to:
  /// **'复制 cURL 命令'**
  String get flowDetailMenuCopyCurl;

  /// No description provided for @flowDetailMenuExportFlow.
  ///
  /// In zh, this message translates to:
  /// **'导出单条 .flow 归档'**
  String get flowDetailMenuExportFlow;

  /// No description provided for @flowDetailMenuExportHar.
  ///
  /// In zh, this message translates to:
  /// **'导出单条 HAR 分享'**
  String get flowDetailMenuExportHar;

  /// No description provided for @flowDetailMenuHighlight.
  ///
  /// In zh, this message translates to:
  /// **'高亮标色'**
  String get flowDetailMenuHighlight;

  /// No description provided for @flowDetailMenuJwt.
  ///
  /// In zh, this message translates to:
  /// **'检测并解码 JWT'**
  String get flowDetailMenuJwt;

  /// No description provided for @flowDetailMenuNewBp.
  ///
  /// In zh, this message translates to:
  /// **'以此创建断点规则'**
  String get flowDetailMenuNewBp;

  /// No description provided for @flowDetailMenuNewGw.
  ///
  /// In zh, this message translates to:
  /// **'以此创建网关规则'**
  String get flowDetailMenuNewGw;

  /// No description provided for @flowDetailMenuNewRw.
  ///
  /// In zh, this message translates to:
  /// **'以此创建重写规则'**
  String get flowDetailMenuNewRw;

  /// No description provided for @flowDetailMenuNewTh.
  ///
  /// In zh, this message translates to:
  /// **'以此创建限速规则'**
  String get flowDetailMenuNewTh;

  /// No description provided for @flowDetailModeAutoJson.
  ///
  /// In zh, this message translates to:
  /// **'自动/JSON'**
  String get flowDetailModeAutoJson;

  /// No description provided for @flowDetailModeJsonTree.
  ///
  /// In zh, this message translates to:
  /// **'JSON 树'**
  String get flowDetailModeJsonTree;

  /// No description provided for @flowDetailModeText.
  ///
  /// In zh, this message translates to:
  /// **'纯文本'**
  String get flowDetailModeText;

  /// No description provided for @flowDetailMsgPackErr.
  ///
  /// In zh, this message translates to:
  /// **'无法按 MessagePack 解码'**
  String get flowDetailMsgPackErr;

  /// No description provided for @flowDetailMultipartErr.
  ///
  /// In zh, this message translates to:
  /// **'无法解析 Multipart 分片内容'**
  String get flowDetailMultipartErr;

  /// No description provided for @flowDetailMultipartFile.
  ///
  /// In zh, this message translates to:
  /// **'文件: {name}'**
  String flowDetailMultipartFile(String name);

  /// No description provided for @flowDetailNoBody.
  ///
  /// In zh, this message translates to:
  /// **'无正文内容'**
  String get flowDetailNoBody;

  /// No description provided for @flowDetailNoJwtFound.
  ///
  /// In zh, this message translates to:
  /// **'当前会话头或正文中未检测到 JWT'**
  String get flowDetailNoJwtFound;

  /// No description provided for @flowDetailNone.
  ///
  /// In zh, this message translates to:
  /// **'无'**
  String get flowDetailNone;

  /// No description provided for @flowDetailNoteHint.
  ///
  /// In zh, this message translates to:
  /// **'输入备注，留空可清除'**
  String get flowDetailNoteHint;

  /// No description provided for @flowDetailNoteTitle.
  ///
  /// In zh, this message translates to:
  /// **'会话备注'**
  String get flowDetailNoteTitle;

  /// No description provided for @flowDetailOrImageView.
  ///
  /// In zh, this message translates to:
  /// **'或「图片」'**
  String get flowDetailOrImageView;

  /// No description provided for @flowDetailProtoCfgHint.
  ///
  /// In zh, this message translates to:
  /// **'JSON 格式的 /api/proto/config 配置'**
  String get flowDetailProtoCfgHint;

  /// No description provided for @flowDetailProtoCfgSaved.
  ///
  /// In zh, this message translates to:
  /// **'已保存 .proto Schema 配置'**
  String get flowDetailProtoCfgSaved;

  /// No description provided for @flowDetailProtoCfgTitle.
  ///
  /// In zh, this message translates to:
  /// **'管理 .proto Schema 配置'**
  String get flowDetailProtoCfgTitle;

  /// No description provided for @flowDetailQueryLabel.
  ///
  /// In zh, this message translates to:
  /// **'Query 参数'**
  String get flowDetailQueryLabel;

  /// No description provided for @flowDetailRawReqTitle.
  ///
  /// In zh, this message translates to:
  /// **'原始请求报文'**
  String get flowDetailRawReqTitle;

  /// No description provided for @flowDetailRawRespTitle.
  ///
  /// In zh, this message translates to:
  /// **'原始响应报文'**
  String get flowDetailRawRespTitle;

  /// No description provided for @flowDetailReplayOkDetail.
  ///
  /// In zh, this message translates to:
  /// **'重发成功：{code} · {ms}ms'**
  String flowDetailReplayOkDetail(int code, int ms);

  /// No description provided for @flowDetailReplayTip.
  ///
  /// In zh, this message translates to:
  /// **'一键重发'**
  String get flowDetailReplayTip;

  /// No description provided for @flowDetailSecAttrs.
  ///
  /// In zh, this message translates to:
  /// **'基础属性'**
  String get flowDetailSecAttrs;

  /// No description provided for @flowDetailSecEarlyHints.
  ///
  /// In zh, this message translates to:
  /// **'早期提示 Early Hints ({count})'**
  String flowDetailSecEarlyHints(int count);

  /// No description provided for @flowDetailSecForm.
  ///
  /// In zh, this message translates to:
  /// **'Form 表单解析 ({count})'**
  String flowDetailSecForm(int count);

  /// No description provided for @flowDetailSecHits.
  ///
  /// In zh, this message translates to:
  /// **'拦截器命中 ({count})'**
  String flowDetailSecHits(int count);

  /// No description provided for @flowDetailSecNotes.
  ///
  /// In zh, this message translates to:
  /// **'控制台提示 ({count})'**
  String flowDetailSecNotes(int count);

  /// No description provided for @flowDetailSecQuery.
  ///
  /// In zh, this message translates to:
  /// **'Query 参数 ({count})'**
  String flowDetailSecQuery(int count);

  /// No description provided for @flowDetailSecReqBody.
  ///
  /// In zh, this message translates to:
  /// **'请求体 ({size})'**
  String flowDetailSecReqBody(String size);

  /// No description provided for @flowDetailSecReqHeaders.
  ///
  /// In zh, this message translates to:
  /// **'请求头 ({count})'**
  String flowDetailSecReqHeaders(int count);

  /// No description provided for @flowDetailSecReqTrailers.
  ///
  /// In zh, this message translates to:
  /// **'请求尾部 Trailers ({count})'**
  String flowDetailSecReqTrailers(int count);

  /// No description provided for @flowDetailSecRespBody.
  ///
  /// In zh, this message translates to:
  /// **'响应体 ({size})'**
  String flowDetailSecRespBody(String size);

  /// No description provided for @flowDetailSecRespHeaders.
  ///
  /// In zh, this message translates to:
  /// **'响应头 ({count})'**
  String flowDetailSecRespHeaders(int count);

  /// No description provided for @flowDetailSecRespTrailers.
  ///
  /// In zh, this message translates to:
  /// **'响应尾部 Trailers ({count})'**
  String flowDetailSecRespTrailers(int count);

  /// No description provided for @flowDetailSecTiming.
  ///
  /// In zh, this message translates to:
  /// **'耗时分布'**
  String get flowDetailSecTiming;

  /// No description provided for @flowDetailSecTls.
  ///
  /// In zh, this message translates to:
  /// **'TLS 与服务端证书'**
  String get flowDetailSecTls;

  /// No description provided for @flowDetailStatDuration.
  ///
  /// In zh, this message translates to:
  /// **'耗时'**
  String get flowDetailStatDuration;

  /// No description provided for @flowDetailSummaryFallback.
  ///
  /// In zh, this message translates to:
  /// **'未找到完整详情，当前基于摘要展示'**
  String get flowDetailSummaryFallback;

  /// No description provided for @flowDetailTabOverview.
  ///
  /// In zh, this message translates to:
  /// **'总览'**
  String get flowDetailTabOverview;

  /// No description provided for @flowDetailTabRaw.
  ///
  /// In zh, this message translates to:
  /// **'原始'**
  String get flowDetailTabRaw;

  /// No description provided for @flowDetailTabRequest.
  ///
  /// In zh, this message translates to:
  /// **'请求'**
  String get flowDetailTabRequest;

  /// No description provided for @flowDetailTabResponse.
  ///
  /// In zh, this message translates to:
  /// **'响应'**
  String get flowDetailTabResponse;

  /// No description provided for @flowDetailTabSse.
  ///
  /// In zh, this message translates to:
  /// **'事件(SSE)'**
  String get flowDetailTabSse;

  /// No description provided for @flowDetailTabWs.
  ///
  /// In zh, this message translates to:
  /// **'消息(WS)'**
  String get flowDetailTabWs;

  /// No description provided for @flowDetailTimeRecv.
  ///
  /// In zh, this message translates to:
  /// **'接收响应 {ms}ms'**
  String flowDetailTimeRecv(int ms);

  /// No description provided for @flowDetailTimeSend.
  ///
  /// In zh, this message translates to:
  /// **'请求发送 {ms}ms'**
  String flowDetailTimeSend(int ms);

  /// No description provided for @flowDetailTimeWait.
  ///
  /// In zh, this message translates to:
  /// **'等待首包 {ms}ms'**
  String flowDetailTimeWait(int ms);

  /// No description provided for @flowDetailTlsCipher.
  ///
  /// In zh, this message translates to:
  /// **'加密套件'**
  String get flowDetailTlsCipher;

  /// No description provided for @flowDetailTlsCn.
  ///
  /// In zh, this message translates to:
  /// **'站点证书 CN'**
  String get flowDetailTlsCn;

  /// No description provided for @flowDetailTlsCopyLabel.
  ///
  /// In zh, this message translates to:
  /// **'TLS 信息'**
  String get flowDetailTlsCopyLabel;

  /// No description provided for @flowDetailTlsHandshakeErr.
  ///
  /// In zh, this message translates to:
  /// **'握手错误'**
  String get flowDetailTlsHandshakeErr;

  /// No description provided for @flowDetailTlsIssuer.
  ///
  /// In zh, this message translates to:
  /// **'颁发机构'**
  String get flowDetailTlsIssuer;

  /// No description provided for @flowDetailTlsNotAfter.
  ///
  /// In zh, this message translates to:
  /// **'有效期至'**
  String get flowDetailTlsNotAfter;

  /// No description provided for @flowDetailTlsVersion.
  ///
  /// In zh, this message translates to:
  /// **'TLS 版本'**
  String get flowDetailTlsVersion;

  /// No description provided for @flowDetailTlsWarning.
  ///
  /// In zh, this message translates to:
  /// **'证书提示'**
  String get flowDetailTlsWarning;

  /// No description provided for @flowDetailUnknownSize.
  ///
  /// In zh, this message translates to:
  /// **'未知大小'**
  String get flowDetailUnknownSize;

  /// No description provided for @flowDetailView.
  ///
  /// In zh, this message translates to:
  /// **'查看'**
  String get flowDetailView;

  /// No description provided for @flowDiffBinaryPlaceholder.
  ///
  /// In zh, this message translates to:
  /// **'[二进制内容 · 约 {size}]'**
  String flowDiffBinaryPlaceholder(String size);

  /// No description provided for @flowDiffDisableJsonFmt.
  ///
  /// In zh, this message translates to:
  /// **'关闭 JSON 格式化'**
  String get flowDiffDisableJsonFmt;

  /// No description provided for @flowDiffEnableJsonFmt.
  ///
  /// In zh, this message translates to:
  /// **'开启 JSON 格式化'**
  String get flowDiffEnableJsonFmt;

  /// No description provided for @flowDiffHeadOverview.
  ///
  /// In zh, this message translates to:
  /// **'URL / 方法 / 状态 / 耗时 / 大小'**
  String get flowDiffHeadOverview;

  /// No description provided for @flowDiffHeadReqBody.
  ///
  /// In zh, this message translates to:
  /// **'请求体对比'**
  String get flowDiffHeadReqBody;

  /// No description provided for @flowDiffHeadReqHeaders.
  ///
  /// In zh, this message translates to:
  /// **'请求头对比'**
  String get flowDiffHeadReqHeaders;

  /// No description provided for @flowDiffHeadRespBody.
  ///
  /// In zh, this message translates to:
  /// **'响应体对比'**
  String get flowDiffHeadRespBody;

  /// No description provided for @flowDiffHeadRespHeaders.
  ///
  /// In zh, this message translates to:
  /// **'响应头对比'**
  String get flowDiffHeadRespHeaders;

  /// No description provided for @flowDiffLoadErr.
  ///
  /// In zh, this message translates to:
  /// **'加载会话详情失败：{err}'**
  String flowDiffLoadErr(String err);

  /// No description provided for @flowDiffMissingFullBanner.
  ///
  /// In zh, this message translates to:
  /// **'{side}完整详情未找到，当前基于摘要展示。'**
  String flowDiffMissingFullBanner(String side);

  /// No description provided for @flowDiffOnlyChanges.
  ///
  /// In zh, this message translates to:
  /// **'仅看差异行'**
  String get flowDiffOnlyChanges;

  /// No description provided for @flowDiffShowAllLines.
  ///
  /// In zh, this message translates to:
  /// **'显示全部行'**
  String get flowDiffShowAllLines;

  /// No description provided for @flowDiffSideA.
  ///
  /// In zh, this message translates to:
  /// **'A 基准'**
  String get flowDiffSideA;

  /// No description provided for @flowDiffSideB.
  ///
  /// In zh, this message translates to:
  /// **'B 对比'**
  String get flowDiffSideB;

  /// No description provided for @flowDiffSideBoth.
  ///
  /// In zh, this message translates to:
  /// **'两侧'**
  String get flowDiffSideBoth;

  /// No description provided for @flowDiffSummaryOnlyPlaceholder.
  ///
  /// In zh, this message translates to:
  /// **'[摘要态未载入正文 · 请在详情页加载完整正文后对比]'**
  String get flowDiffSummaryOnlyPlaceholder;

  /// No description provided for @flowDiffSwapTip.
  ///
  /// In zh, this message translates to:
  /// **'交换 A/B'**
  String get flowDiffSwapTip;

  /// No description provided for @flowDiffTabOverview.
  ///
  /// In zh, this message translates to:
  /// **'总览'**
  String get flowDiffTabOverview;

  /// No description provided for @flowDiffTabReqBody.
  ///
  /// In zh, this message translates to:
  /// **'请求体'**
  String get flowDiffTabReqBody;

  /// No description provided for @flowDiffTabReqHeaders.
  ///
  /// In zh, this message translates to:
  /// **'请求头'**
  String get flowDiffTabReqHeaders;

  /// No description provided for @flowDiffTabRespBody.
  ///
  /// In zh, this message translates to:
  /// **'响应体'**
  String get flowDiffTabRespBody;

  /// No description provided for @flowDiffTabRespHeaders.
  ///
  /// In zh, this message translates to:
  /// **'响应头'**
  String get flowDiffTabRespHeaders;

  /// No description provided for @flowDiffTitle.
  ///
  /// In zh, this message translates to:
  /// **'会话对比 (Diff)'**
  String get flowDiffTitle;

  /// No description provided for @gatewayActAllow.
  ///
  /// In zh, this message translates to:
  /// **'仅允许'**
  String get gatewayActAllow;

  /// No description provided for @gatewayActBlockIn.
  ///
  /// In zh, this message translates to:
  /// **'屏蔽(入)'**
  String get gatewayActBlockIn;

  /// No description provided for @gatewayActBlockOut.
  ///
  /// In zh, this message translates to:
  /// **'屏蔽(出)'**
  String get gatewayActBlockOut;

  /// No description provided for @gatewayActBlockShort.
  ///
  /// In zh, this message translates to:
  /// **'屏蔽'**
  String get gatewayActBlockShort;

  /// No description provided for @gatewayActBypass.
  ///
  /// In zh, this message translates to:
  /// **'绕行(不抓包)'**
  String get gatewayActBypass;

  /// No description provided for @gatewayActSuspendIn.
  ///
  /// In zh, this message translates to:
  /// **'挂起(入)'**
  String get gatewayActSuspendIn;

  /// No description provided for @gatewayActSuspendOut.
  ///
  /// In zh, this message translates to:
  /// **'挂起(出)'**
  String get gatewayActSuspendOut;

  /// No description provided for @gatewayActionPolicyLabel.
  ///
  /// In zh, this message translates to:
  /// **'动作策略'**
  String get gatewayActionPolicyLabel;

  /// No description provided for @gatewayAddTarget.
  ///
  /// In zh, this message translates to:
  /// **'添加匹配项'**
  String get gatewayAddTarget;

  /// No description provided for @gatewayBarMove.
  ///
  /// In zh, this message translates to:
  /// **'移动'**
  String get gatewayBarMove;

  /// No description provided for @gatewayBatchDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除已选中的 {count} 条网关规则吗？此操作无法撤销。'**
  String gatewayBatchDeleteMsg(int count);

  /// No description provided for @gatewayBatchDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'批量删除网关规则'**
  String get gatewayBatchDeleteTitle;

  /// No description provided for @gatewayDefaultNamePrefix.
  ///
  /// In zh, this message translates to:
  /// **'网关 {host}'**
  String gatewayDefaultNamePrefix(String host);

  /// No description provided for @gatewayDeleteFolderTip.
  ///
  /// In zh, this message translates to:
  /// **'删除文件夹'**
  String get gatewayDeleteFolderTip;

  /// No description provided for @gatewayDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除网关规则「{title}」吗？此操作无法撤销。'**
  String gatewayDeleteMsg(String title);

  /// No description provided for @gatewayDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除网关规则'**
  String get gatewayDeleteTitle;

  /// No description provided for @gatewayDeletedCount.
  ///
  /// In zh, this message translates to:
  /// **'已删除 {count} 条网关规则'**
  String gatewayDeletedCount(int count);

  /// No description provided for @gatewayEditorEditTitle.
  ///
  /// In zh, this message translates to:
  /// **'编辑网关规则'**
  String get gatewayEditorEditTitle;

  /// No description provided for @gatewayEditorNewTitle.
  ///
  /// In zh, this message translates to:
  /// **'新建网关规则'**
  String get gatewayEditorNewTitle;

  /// No description provided for @gatewayEmptySub.
  ///
  /// In zh, this message translates to:
  /// **'支持 L4/L7 的「仅允许」「绕行」「屏蔽(出/入)」「挂起(出/入)」及域名、IP/CIDR、HTTP、WebSocket 匹配。\n优先级：仅允许 > 绕行 > 屏蔽 > 挂起。'**
  String get gatewayEmptySub;

  /// No description provided for @gatewayEmptyTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无网关规则'**
  String get gatewayEmptyTitle;

  /// No description provided for @gatewayErrNeedRule.
  ///
  /// In zh, this message translates to:
  /// **'请至少填写一条域名、IP/CIDR 或 URL 匹配项'**
  String get gatewayErrNeedRule;

  /// No description provided for @gatewayExportFail.
  ///
  /// In zh, this message translates to:
  /// **'导出网关规则失败'**
  String get gatewayExportFail;

  /// No description provided for @gatewayExportedShare.
  ///
  /// In zh, this message translates to:
  /// **'已导出网关规则并调用系统分享'**
  String get gatewayExportedShare;

  /// No description provided for @gatewayFallbackName.
  ///
  /// In zh, this message translates to:
  /// **'网关'**
  String get gatewayFallbackName;

  /// No description provided for @gatewayFolderEnabledRatio.
  ///
  /// In zh, this message translates to:
  /// **'{enabled} / {total} 条启用'**
  String gatewayFolderEnabledRatio(int enabled, int total);

  /// No description provided for @gatewayFolderLabel.
  ///
  /// In zh, this message translates to:
  /// **'文件夹'**
  String get gatewayFolderLabel;

  /// No description provided for @gatewayFoldersSub.
  ///
  /// In zh, this message translates to:
  /// **'支持新建、整组启停、排序、重命名与删除'**
  String get gatewayFoldersSub;

  /// No description provided for @gatewayFoldersTitle.
  ///
  /// In zh, this message translates to:
  /// **'网关文件夹管理'**
  String get gatewayFoldersTitle;

  /// No description provided for @gatewayImportedCount.
  ///
  /// In zh, this message translates to:
  /// **'已导入 {count} 条网关规则'**
  String gatewayImportedCount(String count);

  /// No description provided for @gatewayLayerL4.
  ///
  /// In zh, this message translates to:
  /// **'网络层 L4'**
  String get gatewayLayerL4;

  /// No description provided for @gatewayLayerL7.
  ///
  /// In zh, this message translates to:
  /// **'应用层 L7'**
  String get gatewayLayerL7;

  /// No description provided for @gatewayLayerLabel.
  ///
  /// In zh, this message translates to:
  /// **'作用层级'**
  String get gatewayLayerLabel;

  /// No description provided for @gatewayLoadErrEx.
  ///
  /// In zh, this message translates to:
  /// **'读取网关配置异常：{err}'**
  String gatewayLoadErrEx(String err);

  /// No description provided for @gatewayLoadErrLock.
  ///
  /// In zh, this message translates to:
  /// **'无法从本地内核读取网关配置，已锁定写入以防覆盖原有规则。'**
  String get gatewayLoadErrLock;

  /// No description provided for @gatewayLoadFailTitle.
  ///
  /// In zh, this message translates to:
  /// **'加载网关配置失败'**
  String get gatewayLoadFailTitle;

  /// No description provided for @gatewayMatchTypeLabel.
  ///
  /// In zh, this message translates to:
  /// **'匹配类型'**
  String get gatewayMatchTypeLabel;

  /// No description provided for @gatewayMenuBatchManage.
  ///
  /// In zh, this message translates to:
  /// **'多选批量管理'**
  String get gatewayMenuBatchManage;

  /// No description provided for @gatewayMenuDelete.
  ///
  /// In zh, this message translates to:
  /// **'删除规则'**
  String get gatewayMenuDelete;

  /// No description provided for @gatewayMenuEdit.
  ///
  /// In zh, this message translates to:
  /// **'编辑规则'**
  String get gatewayMenuEdit;

  /// No description provided for @gatewayMenuExport.
  ///
  /// In zh, this message translates to:
  /// **'导出网关配置'**
  String get gatewayMenuExport;

  /// No description provided for @gatewayMenuFolders.
  ///
  /// In zh, this message translates to:
  /// **'管理文件夹'**
  String get gatewayMenuFolders;

  /// No description provided for @gatewayMenuImport.
  ///
  /// In zh, this message translates to:
  /// **'导入网关配置'**
  String get gatewayMenuImport;

  /// No description provided for @gatewayMenuMoveDown.
  ///
  /// In zh, this message translates to:
  /// **'下移优先级'**
  String get gatewayMenuMoveDown;

  /// No description provided for @gatewayMenuMoveFolder.
  ///
  /// In zh, this message translates to:
  /// **'移动到文件夹'**
  String get gatewayMenuMoveFolder;

  /// No description provided for @gatewayMenuMoveUp.
  ///
  /// In zh, this message translates to:
  /// **'上移优先级'**
  String get gatewayMenuMoveUp;

  /// No description provided for @gatewayMenuSuspendSec.
  ///
  /// In zh, this message translates to:
  /// **'挂起超时 ({sec}s)'**
  String gatewayMenuSuspendSec(int sec);

  /// No description provided for @gatewayMoveToFolderTitle.
  ///
  /// In zh, this message translates to:
  /// **'移动 {count} 条网关规则到文件夹'**
  String gatewayMoveToFolderTitle(int count);

  /// No description provided for @gatewayMoveUpTip.
  ///
  /// In zh, this message translates to:
  /// **'上移'**
  String get gatewayMoveUpTip;

  /// No description provided for @gatewayMovedTo.
  ///
  /// In zh, this message translates to:
  /// **'已移动到「{dest}」'**
  String gatewayMovedTo(String dest);

  /// No description provided for @gatewayNewFolderLabel.
  ///
  /// In zh, this message translates to:
  /// **'新建文件夹名称'**
  String get gatewayNewFolderLabel;

  /// No description provided for @gatewayNoFolders.
  ///
  /// In zh, this message translates to:
  /// **'暂无网关文件夹。'**
  String get gatewayNoFolders;

  /// No description provided for @gatewayNoMatchSub.
  ///
  /// In zh, this message translates to:
  /// **'可尝试清空搜索词或切换文件夹。'**
  String get gatewayNoMatchSub;

  /// No description provided for @gatewayNoMatchTitle.
  ///
  /// In zh, this message translates to:
  /// **'没有匹配的网关规则'**
  String get gatewayNoMatchTitle;

  /// No description provided for @gatewayRenameFolderTitle.
  ///
  /// In zh, this message translates to:
  /// **'重命名文件夹'**
  String get gatewayRenameFolderTitle;

  /// No description provided for @gatewayRenameTitle.
  ///
  /// In zh, this message translates to:
  /// **'重命名网关规则'**
  String get gatewayRenameTitle;

  /// No description provided for @gatewayRootShort.
  ///
  /// In zh, this message translates to:
  /// **'根目录'**
  String get gatewayRootShort;

  /// No description provided for @gatewayRootUngrouped.
  ///
  /// In zh, this message translates to:
  /// **'根目录（未分组）'**
  String get gatewayRootUngrouped;

  /// No description provided for @gatewayRuleNameLabel.
  ///
  /// In zh, this message translates to:
  /// **'规则名称'**
  String get gatewayRuleNameLabel;

  /// No description provided for @gatewaySaveBlocked.
  ///
  /// In zh, this message translates to:
  /// **'网关配置尚未成功载入，已禁止写回以防覆盖旧规则'**
  String get gatewaySaveBlocked;

  /// No description provided for @gatewaySaveErr.
  ///
  /// In zh, this message translates to:
  /// **'保存网关配置失败：{err}'**
  String gatewaySaveErr(String err);

  /// No description provided for @gatewaySaveRuleBtn.
  ///
  /// In zh, this message translates to:
  /// **'保存网关规则'**
  String get gatewaySaveRuleBtn;

  /// No description provided for @gatewaySearchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索网关名称、域名/IP/URL、动作或文件夹…'**
  String get gatewaySearchHint;

  /// No description provided for @gatewaySelectedCount.
  ///
  /// In zh, this message translates to:
  /// **'已选 {count} 条网关'**
  String gatewaySelectedCount(int count);

  /// No description provided for @gatewayShowBlocked.
  ///
  /// In zh, this message translates to:
  /// **'在抓包列表中显示被屏蔽的流量'**
  String get gatewayShowBlocked;

  /// No description provided for @gatewayStateDisable.
  ///
  /// In zh, this message translates to:
  /// **'停用'**
  String get gatewayStateDisable;

  /// No description provided for @gatewayStateEnable.
  ///
  /// In zh, this message translates to:
  /// **'启用'**
  String get gatewayStateEnable;

  /// No description provided for @gatewaySuspendDesc.
  ///
  /// In zh, this message translates to:
  /// **'命中「挂起(出/入)」规则时，不中断连接并等待指定秒数以模拟网络超时（默认 60 秒）。'**
  String get gatewaySuspendDesc;

  /// No description provided for @gatewaySuspendSaved.
  ///
  /// In zh, this message translates to:
  /// **'已将网关挂起时长设为 {sec} 秒'**
  String gatewaySuspendSaved(int sec);

  /// No description provided for @gatewaySuspendSecLabel.
  ///
  /// In zh, this message translates to:
  /// **'挂起秒数'**
  String get gatewaySuspendSecLabel;

  /// No description provided for @gatewaySuspendTitle.
  ///
  /// In zh, this message translates to:
  /// **'网关挂起超时时长'**
  String get gatewaySuspendTitle;

  /// No description provided for @gatewayTargetsSec.
  ///
  /// In zh, this message translates to:
  /// **'匹配目标列表（{count} 项）'**
  String gatewayTargetsSec(int count);

  /// No description provided for @gatewayTitle.
  ///
  /// In zh, this message translates to:
  /// **'网关控制'**
  String get gatewayTitle;

  /// No description provided for @gatewayToggledCount.
  ///
  /// In zh, this message translates to:
  /// **'已{state} {count} 条网关规则'**
  String gatewayToggledCount(String state, int count);

  /// No description provided for @gatewayTypeDomain.
  ///
  /// In zh, this message translates to:
  /// **'域名'**
  String get gatewayTypeDomain;

  /// No description provided for @gatewayUnitSec.
  ///
  /// In zh, this message translates to:
  /// **'秒'**
  String get gatewayUnitSec;

  /// No description provided for @gatewayWildcardHint.
  ///
  /// In zh, this message translates to:
  /// **'通配符 * ?'**
  String get gatewayWildcardHint;

  /// No description provided for @highlightClearColor.
  ///
  /// In zh, this message translates to:
  /// **'清空{label}'**
  String highlightClearColor(String label);

  /// No description provided for @highlightColorBlue.
  ///
  /// In zh, this message translates to:
  /// **'蓝色'**
  String get highlightColorBlue;

  /// No description provided for @highlightColorCyan.
  ///
  /// In zh, this message translates to:
  /// **'青色'**
  String get highlightColorCyan;

  /// No description provided for @highlightColorGreen.
  ///
  /// In zh, this message translates to:
  /// **'绿色'**
  String get highlightColorGreen;

  /// No description provided for @highlightColorRed.
  ///
  /// In zh, this message translates to:
  /// **'红色'**
  String get highlightColorRed;

  /// No description provided for @highlightColorStrike.
  ///
  /// In zh, this message translates to:
  /// **'划线'**
  String get highlightColorStrike;

  /// No description provided for @highlightColorYellow.
  ///
  /// In zh, this message translates to:
  /// **'黄色'**
  String get highlightColorYellow;

  /// No description provided for @highlightDesc.
  ///
  /// In zh, this message translates to:
  /// **'按优先级顺序匹配（红 > 黄 > 绿 > 蓝 > 青 > 划线），命中即停。四类条件之间为「与」，同一类内多选为「或」。保存后自动回溯，不会覆盖手动高亮。'**
  String get highlightDesc;

  /// No description provided for @highlightLoadErrLock.
  ///
  /// In zh, this message translates to:
  /// **'读取自动高亮规则失败，已锁定保存以防覆盖旧配置。'**
  String get highlightLoadErrLock;

  /// No description provided for @highlightLoadFailSub.
  ///
  /// In zh, this message translates to:
  /// **'请确认本地抓包内核运行正常。'**
  String get highlightLoadFailSub;

  /// No description provided for @highlightLoadFailTitle.
  ///
  /// In zh, this message translates to:
  /// **'加载自动高亮失败'**
  String get highlightLoadFailTitle;

  /// No description provided for @highlightSaveApplyBtn.
  ///
  /// In zh, this message translates to:
  /// **'保存并应用'**
  String get highlightSaveApplyBtn;

  /// No description provided for @highlightSaveApplyTip.
  ///
  /// In zh, this message translates to:
  /// **'保存并回溯应用'**
  String get highlightSaveApplyTip;

  /// No description provided for @highlightSavedApplied.
  ///
  /// In zh, this message translates to:
  /// **'已保存自动高亮规则并回溯应用'**
  String get highlightSavedApplied;

  /// No description provided for @highlightSecContentType.
  ///
  /// In zh, this message translates to:
  /// **'响应类型 (Content-Type)'**
  String get highlightSecContentType;

  /// No description provided for @highlightSecInterceptor.
  ///
  /// In zh, this message translates to:
  /// **'命中拦截器 (Interceptor)'**
  String get highlightSecInterceptor;

  /// No description provided for @highlightSecMethod.
  ///
  /// In zh, this message translates to:
  /// **'请求方法 (Method)'**
  String get highlightSecMethod;

  /// No description provided for @highlightSecStatus.
  ///
  /// In zh, this message translates to:
  /// **'状态码 (Status)'**
  String get highlightSecStatus;

  /// No description provided for @highlightTitle.
  ///
  /// In zh, this message translates to:
  /// **'自动高亮规则'**
  String get highlightTitle;

  /// No description provided for @highlightTypeAudio.
  ///
  /// In zh, this message translates to:
  /// **'音频'**
  String get highlightTypeAudio;

  /// No description provided for @highlightTypeBinary.
  ///
  /// In zh, this message translates to:
  /// **'二进制'**
  String get highlightTypeBinary;

  /// No description provided for @highlightTypeFont.
  ///
  /// In zh, this message translates to:
  /// **'字体'**
  String get highlightTypeFont;

  /// No description provided for @highlightTypeForm.
  ///
  /// In zh, this message translates to:
  /// **'表单'**
  String get highlightTypeForm;

  /// No description provided for @highlightTypeImage.
  ///
  /// In zh, this message translates to:
  /// **'图片'**
  String get highlightTypeImage;

  /// No description provided for @highlightTypeText.
  ///
  /// In zh, this message translates to:
  /// **'纯文本'**
  String get highlightTypeText;

  /// No description provided for @highlightTypeVideo.
  ///
  /// In zh, this message translates to:
  /// **'视频'**
  String get highlightTypeVideo;

  /// No description provided for @historyActionCleanup.
  ///
  /// In zh, this message translates to:
  /// **'清理'**
  String get historyActionCleanup;

  /// No description provided for @historyActionExport.
  ///
  /// In zh, this message translates to:
  /// **'导出'**
  String get historyActionExport;

  /// No description provided for @historyActionImport.
  ///
  /// In zh, this message translates to:
  /// **'导入'**
  String get historyActionImport;

  /// No description provided for @historyActionSnapshot.
  ///
  /// In zh, this message translates to:
  /// **'保存快照'**
  String get historyActionSnapshot;

  /// No description provided for @historyAutoSaveSub.
  ///
  /// In zh, this message translates to:
  /// **'抓包每 30 秒增量保存 · 停止时封存'**
  String get historyAutoSaveSub;

  /// No description provided for @historyAutoSaveTitle.
  ///
  /// In zh, this message translates to:
  /// **'自动保存历史'**
  String get historyAutoSaveTitle;

  /// No description provided for @historyBatchDeleteBtn.
  ///
  /// In zh, this message translates to:
  /// **'批量删除'**
  String get historyBatchDeleteBtn;

  /// No description provided for @historyBatchDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定永久删除选中的 {count} 个历史批次吗？此操作无法撤销。'**
  String historyBatchDeleteMsg(int count);

  /// No description provided for @historyBatchDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'批量删除历史批次'**
  String get historyBatchDeleteTitle;

  /// No description provided for @historyBatchFallback.
  ///
  /// In zh, this message translates to:
  /// **'批次 {id}'**
  String historyBatchFallback(String id);

  /// No description provided for @historyBatchManageTip.
  ///
  /// In zh, this message translates to:
  /// **'批量管理'**
  String get historyBatchManageTip;

  /// No description provided for @historyBatchNameLabel.
  ///
  /// In zh, this message translates to:
  /// **'批次名称'**
  String get historyBatchNameLabel;

  /// No description provided for @historyChipErr.
  ///
  /// In zh, this message translates to:
  /// **'4xx/错'**
  String get historyChipErr;

  /// No description provided for @historyChipHl.
  ///
  /// In zh, this message translates to:
  /// **'高亮'**
  String get historyChipHl;

  /// No description provided for @historyCleanExpiredForever.
  ///
  /// In zh, this message translates to:
  /// **'当前为永久保留，不会自动过期'**
  String get historyCleanExpiredForever;

  /// No description provided for @historyCleanExpiredSub.
  ///
  /// In zh, this message translates to:
  /// **'清理超过 {label}的非星标批次'**
  String historyCleanExpiredSub(String label);

  /// No description provided for @historyCleanExpiredTitle.
  ///
  /// In zh, this message translates to:
  /// **'立即清理过期批次'**
  String get historyCleanExpiredTitle;

  /// No description provided for @historyCleanFail.
  ///
  /// In zh, this message translates to:
  /// **'清理失败'**
  String get historyCleanFail;

  /// No description provided for @historyCleanedCount.
  ///
  /// In zh, this message translates to:
  /// **'已清理 {n} 个过期批次'**
  String historyCleanedCount(int n);

  /// No description provided for @historyCleanupSub.
  ///
  /// In zh, this message translates to:
  /// **'当前共 {total} 个批次（星标 {star} 个）· 占用 {size}'**
  String historyCleanupSub(int total, int star, String size);

  /// No description provided for @historyCleanupTitle.
  ///
  /// In zh, this message translates to:
  /// **'清理与维护'**
  String get historyCleanupTitle;

  /// No description provided for @historyClearFail.
  ///
  /// In zh, this message translates to:
  /// **'清空失败：{err}'**
  String historyClearFail(String err);

  /// No description provided for @historyClearSub.
  ///
  /// In zh, this message translates to:
  /// **'默认保留星标批次（与桌面端一致），可按需切换为全部清空'**
  String get historyClearSub;

  /// No description provided for @historyClearedAll.
  ///
  /// In zh, this message translates to:
  /// **'已清空 {removed} 个历史批次'**
  String historyClearedAll(int removed);

  /// No description provided for @historyClearedKeepStar.
  ///
  /// In zh, this message translates to:
  /// **'已清理 {removed} 个批次（已保留 {star} 个星标）'**
  String historyClearedKeepStar(int removed, int star);

  /// No description provided for @historyCollabNotice.
  ///
  /// In zh, this message translates to:
  /// **'当前为协同模式 · 仅显示手机本机历史记录。'**
  String get historyCollabNotice;

  /// No description provided for @historyCoreStoppedNotice.
  ///
  /// In zh, this message translates to:
  /// **'本地内核尚未启动，启动抓包后即可查看、保存与管理历史记录。'**
  String get historyCoreStoppedNotice;

  /// No description provided for @historyCountItems.
  ///
  /// In zh, this message translates to:
  /// **'{count} 条'**
  String historyCountItems(int count);

  /// No description provided for @historyDeepSearchTip.
  ///
  /// In zh, this message translates to:
  /// **'内核深度全文搜索（含头/体）'**
  String get historyDeepSearchTip;

  /// No description provided for @historyDeleteBatchMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除历史批次「{title}」（共 {count} 条会话）吗？此操作无法撤销。'**
  String historyDeleteBatchMsg(String title, int count);

  /// No description provided for @historyDeleteBatchTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除历史批次'**
  String get historyDeleteBatchTitle;

  /// No description provided for @historyDeleteFail.
  ///
  /// In zh, this message translates to:
  /// **'删除失败'**
  String get historyDeleteFail;

  /// No description provided for @historyDeleteFlowMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定从当前历史批次中删除此条会话吗？'**
  String get historyDeleteFlowMsg;

  /// No description provided for @historyDeleteFlowTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除历史会话'**
  String get historyDeleteFlowTitle;

  /// No description provided for @historyDeleteFromBatch.
  ///
  /// In zh, this message translates to:
  /// **'从批次删除'**
  String get historyDeleteFromBatch;

  /// No description provided for @historyDeletedBatch.
  ///
  /// In zh, this message translates to:
  /// **'已删除历史批次'**
  String get historyDeletedBatch;

  /// No description provided for @historyDeletedCount.
  ///
  /// In zh, this message translates to:
  /// **'已删除 {count} 个历史批次'**
  String historyDeletedCount(int count);

  /// No description provided for @historyEditRemarkTitle.
  ///
  /// In zh, this message translates to:
  /// **'编辑备注'**
  String get historyEditRemarkTitle;

  /// No description provided for @historyEmptyBatchesSub.
  ///
  /// In zh, this message translates to:
  /// **'开启自动保存后每次抓包会自动归档，也可点击上方「保存快照」手动留档。'**
  String get historyEmptyBatchesSub;

  /// No description provided for @historyEmptyBatchesTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无历史批次'**
  String get historyEmptyBatchesTitle;

  /// No description provided for @historyExitSelectTip.
  ///
  /// In zh, this message translates to:
  /// **'退出多选'**
  String get historyExitSelectTip;

  /// No description provided for @historyExportArchiveTip.
  ///
  /// In zh, this message translates to:
  /// **'导出归档'**
  String get historyExportArchiveTip;

  /// No description provided for @historyExportBatchNamed.
  ///
  /// In zh, this message translates to:
  /// **'导出批次「{label}」'**
  String historyExportBatchNamed(String label);

  /// No description provided for @historyExportBatchTitle.
  ///
  /// In zh, this message translates to:
  /// **'导出历史批次'**
  String get historyExportBatchTitle;

  /// No description provided for @historyExportCurrentTip.
  ///
  /// In zh, this message translates to:
  /// **'导出当前抓包列表'**
  String get historyExportCurrentTip;

  /// No description provided for @historyExportFlowEmpty.
  ///
  /// In zh, this message translates to:
  /// **'导出 .flow 归档失败（列表为空或内核暂不可用）'**
  String get historyExportFlowEmpty;

  /// No description provided for @historyExportHarEmpty.
  ///
  /// In zh, this message translates to:
  /// **'导出 HAR 失败（列表为空或内核暂不可用）'**
  String get historyExportHarEmpty;

  /// No description provided for @historyExportShareFlow.
  ///
  /// In zh, this message translates to:
  /// **'导出并分享 .flow 归档'**
  String get historyExportShareFlow;

  /// No description provided for @historyExportShareFlowSub.
  ///
  /// In zh, this message translates to:
  /// **'保留高亮、备注、WS/SSE 等 Qing 完整元数据'**
  String get historyExportShareFlowSub;

  /// No description provided for @historyExportShareHar.
  ///
  /// In zh, this message translates to:
  /// **'导出并分享 HAR 1.2'**
  String get historyExportShareHar;

  /// No description provided for @historyExportShareHarSub.
  ///
  /// In zh, this message translates to:
  /// **'通用标准格式，兼容 Chrome DevTools / Charles'**
  String get historyExportShareHarSub;

  /// No description provided for @historyExportSheetSub.
  ///
  /// In zh, this message translates to:
  /// **'支持标准 HAR 1.2 与桌面端 Qing 完整 .flow 归档'**
  String get historyExportSheetSub;

  /// No description provided for @historyFilterFlowsHint.
  ///
  /// In zh, this message translates to:
  /// **'筛选 URL、域名、状态码或备注…'**
  String get historyFilterFlowsHint;

  /// No description provided for @historyFlowRemarkLabel.
  ///
  /// In zh, this message translates to:
  /// **'历史会话备注'**
  String get historyFlowRemarkLabel;

  /// No description provided for @historyFlowSavedTo.
  ///
  /// In zh, this message translates to:
  /// **'.flow 已保存至 {path}'**
  String historyFlowSavedTo(String path);

  /// No description provided for @historyFlowShared.
  ///
  /// In zh, this message translates to:
  /// **'.flow 归档已保存并拉起系统分享'**
  String get historyFlowShared;

  /// No description provided for @historyHarSavedTo.
  ///
  /// In zh, this message translates to:
  /// **'HAR 已保存至 {path}'**
  String historyHarSavedTo(String path);

  /// No description provided for @historyHarShared.
  ///
  /// In zh, this message translates to:
  /// **'HAR 已保存并拉起系统分享'**
  String get historyHarShared;

  /// No description provided for @historyImportedSub.
  ///
  /// In zh, this message translates to:
  /// **'共 {count} 条会话 · 点击筛选浏览'**
  String historyImportedSub(int count);

  /// No description provided for @historyImportedTitle.
  ///
  /// In zh, this message translates to:
  /// **'已导入：{name}'**
  String historyImportedTitle(String name);

  /// No description provided for @historyLoadMore.
  ///
  /// In zh, this message translates to:
  /// **'加载更多（已载 {loaded}/{total}）'**
  String historyLoadMore(int loaded, int total);

  /// No description provided for @historyLoading.
  ///
  /// In zh, this message translates to:
  /// **'加载中…'**
  String get historyLoading;

  /// No description provided for @historyMenuDeleteBatch.
  ///
  /// In zh, this message translates to:
  /// **'删除此批次'**
  String get historyMenuDeleteBatch;

  /// No description provided for @historyMenuExportBoth.
  ///
  /// In zh, this message translates to:
  /// **'导出 HAR / .flow'**
  String get historyMenuExportBoth;

  /// No description provided for @historyMenuRename.
  ///
  /// In zh, this message translates to:
  /// **'重命名'**
  String get historyMenuRename;

  /// No description provided for @historyMetricBatches.
  ///
  /// In zh, this message translates to:
  /// **'历史批次'**
  String get historyMetricBatches;

  /// No description provided for @historyMetricDisk.
  ///
  /// In zh, this message translates to:
  /// **'磁盘占用'**
  String get historyMetricDisk;

  /// No description provided for @historyMetricFlows.
  ///
  /// In zh, this message translates to:
  /// **'累计会话'**
  String get historyMetricFlows;

  /// No description provided for @historyNoFileSelected.
  ///
  /// In zh, this message translates to:
  /// **'未选择文件'**
  String get historyNoFileSelected;

  /// No description provided for @historyNoFinishedFlows.
  ///
  /// In zh, this message translates to:
  /// **'当前抓包列表没有已完成的会话可保存'**
  String get historyNoFinishedFlows;

  /// No description provided for @historyNoFlowMatchSub.
  ///
  /// In zh, this message translates to:
  /// **'请调整关键词或切换上方筛选标签。'**
  String get historyNoFlowMatchSub;

  /// No description provided for @historyNoFlowMatchTitle.
  ///
  /// In zh, this message translates to:
  /// **'没有符合条件的会话'**
  String get historyNoFlowMatchTitle;

  /// No description provided for @historyNoMatchBatchesSub.
  ///
  /// In zh, this message translates to:
  /// **'请尝试清空搜索关键词或取消「星标」筛选。'**
  String get historyNoMatchBatchesSub;

  /// No description provided for @historyNoMatchBatchesTitle.
  ///
  /// In zh, this message translates to:
  /// **'没有匹配的批次'**
  String get historyNoMatchBatchesTitle;

  /// No description provided for @historyParsedFile.
  ///
  /// In zh, this message translates to:
  /// **'已解析 {name}（共 {count} 条会话）'**
  String historyParsedFile(String name, int count);

  /// No description provided for @historyReadBatchFail.
  ///
  /// In zh, this message translates to:
  /// **'读取批次失败'**
  String get historyReadBatchFail;

  /// No description provided for @historyReadFileFail.
  ///
  /// In zh, this message translates to:
  /// **'读取文件失败：{err}'**
  String historyReadFileFail(String err);

  /// No description provided for @historyRefreshBatchesTip.
  ///
  /// In zh, this message translates to:
  /// **'刷新批次'**
  String get historyRefreshBatchesTip;

  /// No description provided for @historyRegrantStillNo.
  ///
  /// In zh, this message translates to:
  /// **'仍未授予「所有文件访问权限」'**
  String get historyRegrantStillNo;

  /// No description provided for @historyRegranted.
  ///
  /// In zh, this message translates to:
  /// **'已重新授予所有文件访问权限'**
  String get historyRegranted;

  /// No description provided for @historyRemarkPrefix.
  ///
  /// In zh, this message translates to:
  /// **'备注：{text}'**
  String historyRemarkPrefix(String text);

  /// No description provided for @historyRenameFail.
  ///
  /// In zh, this message translates to:
  /// **'重命名失败'**
  String get historyRenameFail;

  /// No description provided for @historyRenameTitle.
  ///
  /// In zh, this message translates to:
  /// **'重命名历史批次'**
  String get historyRenameTitle;

  /// No description provided for @historyRenamedTo.
  ///
  /// In zh, this message translates to:
  /// **'已重命名为「{name}」'**
  String historyRenamedTo(String name);

  /// No description provided for @historyRetentionTitle.
  ///
  /// In zh, this message translates to:
  /// **'保留时间'**
  String get historyRetentionTitle;

  /// No description provided for @historySaveFlowLocal.
  ///
  /// In zh, this message translates to:
  /// **'保存 .flow 到 Download/Qing'**
  String get historySaveFlowLocal;

  /// No description provided for @historySaveFlowLocalSub.
  ///
  /// In zh, this message translates to:
  /// **'与桌面端 Qing 无损互导'**
  String get historySaveFlowLocalSub;

  /// No description provided for @historySaveHarLocal.
  ///
  /// In zh, this message translates to:
  /// **'保存 HAR 到 Download/Qing'**
  String get historySaveHarLocal;

  /// No description provided for @historySaveHarLocalSub.
  ///
  /// In zh, this message translates to:
  /// **'直接落盘到本地下载目录'**
  String get historySaveHarLocalSub;

  /// No description provided for @historySaveShareFail.
  ///
  /// In zh, this message translates to:
  /// **'保存/分享失败：{err}'**
  String historySaveShareFail(String err);

  /// No description provided for @historySaveSnapshotFail.
  ///
  /// In zh, this message translates to:
  /// **'保存失败：{err}'**
  String historySaveSnapshotFail(String err);

  /// No description provided for @historySavedSnapshot.
  ///
  /// In zh, this message translates to:
  /// **'已保存 {count} 条会话到历史记录'**
  String historySavedSnapshot(String count);

  /// No description provided for @historySearchBatchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索批次名称、来源或 ID…'**
  String get historySearchBatchHint;

  /// No description provided for @historySearchEmptyWarn.
  ///
  /// In zh, this message translates to:
  /// **'请先输入搜索关键词'**
  String get historySearchEmptyWarn;

  /// No description provided for @historySearchFail.
  ///
  /// In zh, this message translates to:
  /// **'搜索失败：{err}'**
  String historySearchFail(String err);

  /// No description provided for @historySecLocalBatches.
  ///
  /// In zh, this message translates to:
  /// **'本地历史批次'**
  String get historySecLocalBatches;

  /// No description provided for @historyStarChip.
  ///
  /// In zh, this message translates to:
  /// **'星标'**
  String get historyStarChip;

  /// No description provided for @historyStarTip.
  ///
  /// In zh, this message translates to:
  /// **'标星置顶'**
  String get historyStarTip;

  /// No description provided for @historyStarUpdateFail.
  ///
  /// In zh, this message translates to:
  /// **'更新星标失败'**
  String get historyStarUpdateFail;

  /// No description provided for @historyStorageDirTap.
  ///
  /// In zh, this message translates to:
  /// **'点击查看或切换目录'**
  String get historyStorageDirTap;

  /// No description provided for @historyStorageDirTitle.
  ///
  /// In zh, this message translates to:
  /// **'存储目录 · {loc}'**
  String historyStorageDirTitle(String loc);

  /// No description provided for @historyStorageLostSub.
  ///
  /// In zh, this message translates to:
  /// **'当前自定义目录暂时无法读写，已保留原配置以免数据丢失。'**
  String get historyStorageLostSub;

  /// No description provided for @historyStorageLostTitle.
  ///
  /// In zh, this message translates to:
  /// **'存储目录访问权限已失效'**
  String get historyStorageLostTitle;

  /// No description provided for @historySwitchDefaultFail.
  ///
  /// In zh, this message translates to:
  /// **'切回默认目录失败'**
  String get historySwitchDefaultFail;

  /// No description provided for @historyTagAuto.
  ///
  /// In zh, this message translates to:
  /// **'自动'**
  String get historyTagAuto;

  /// No description provided for @historyTagCapture.
  ///
  /// In zh, this message translates to:
  /// **'抓包'**
  String get historyTagCapture;

  /// No description provided for @historyTagSnapshot.
  ///
  /// In zh, this message translates to:
  /// **'快照'**
  String get historyTagSnapshot;

  /// No description provided for @historyTitle.
  ///
  /// In zh, this message translates to:
  /// **'历史记录'**
  String get historyTitle;

  /// No description provided for @historyUnknownError.
  ///
  /// In zh, this message translates to:
  /// **'未知错误'**
  String get historyUnknownError;

  /// No description provided for @historyUnstarTip.
  ///
  /// In zh, this message translates to:
  /// **'取消星标'**
  String get historyUnstarTip;

  /// No description provided for @historyStorageBtnAlreadyCurrent.
  ///
  /// In zh, this message translates to:
  /// **'已是当前目录'**
  String get historyStorageBtnAlreadyCurrent;

  /// No description provided for @historyStorageBtnMigrateApply.
  ///
  /// In zh, this message translates to:
  /// **'迁移并应用'**
  String get historyStorageBtnMigrateApply;

  /// No description provided for @historyStorageBtnMigrating.
  ///
  /// In zh, this message translates to:
  /// **'正在校验与迁移…'**
  String get historyStorageBtnMigrating;

  /// No description provided for @historyStorageBtnOpeningPicker.
  ///
  /// In zh, this message translates to:
  /// **'正在打开系统选择器…'**
  String get historyStorageBtnOpeningPicker;

  /// No description provided for @historyStorageBtnPickFolder.
  ///
  /// In zh, this message translates to:
  /// **'选择文件夹'**
  String get historyStorageBtnPickFolder;

  /// No description provided for @historyStorageBtnSwitchNoMigrate.
  ///
  /// In zh, this message translates to:
  /// **'切回所选目录（不迁移）'**
  String get historyStorageBtnSwitchNoMigrate;

  /// No description provided for @historyStorageChangeFolder.
  ///
  /// In zh, this message translates to:
  /// **'更换文件夹'**
  String get historyStorageChangeFolder;

  /// No description provided for @historyStorageClearAllBtn.
  ///
  /// In zh, this message translates to:
  /// **'全部清空'**
  String get historyStorageClearAllBtn;

  /// No description provided for @historyStorageClearAllMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定永久清空全部 {total} 个历史批次吗？此操作无法撤销。'**
  String historyStorageClearAllMsg(int total);

  /// No description provided for @historyStorageClearKeepStarMsg.
  ///
  /// In zh, this message translates to:
  /// **'将永久删除 {del} 个非星标批次，保留 {star} 个星标批次。'**
  String historyStorageClearKeepStarMsg(int del, int star);

  /// No description provided for @historyStorageClearTitle.
  ///
  /// In zh, this message translates to:
  /// **'清空历史记录'**
  String get historyStorageClearTitle;

  /// No description provided for @historyStorageClearUnstarredBtn.
  ///
  /// In zh, this message translates to:
  /// **'清理非星标'**
  String get historyStorageClearUnstarredBtn;

  /// No description provided for @historyStorageConfirmSwitchBack.
  ///
  /// In zh, this message translates to:
  /// **'确认切回'**
  String get historyStorageConfirmSwitchBack;

  /// No description provided for @historyStorageCurrentBadge.
  ///
  /// In zh, this message translates to:
  /// **'当前'**
  String get historyStorageCurrentBadge;

  /// No description provided for @historyStorageCustomAppendedSub.
  ///
  /// In zh, this message translates to:
  /// **'已自动附加 Qing 子目录（原选：{raw}）'**
  String historyStorageCustomAppendedSub(String raw);

  /// No description provided for @historyStorageCustomDays.
  ///
  /// In zh, this message translates to:
  /// **'自定义天数'**
  String get historyStorageCustomDays;

  /// No description provided for @historyStorageCustomDaysHint.
  ///
  /// In zh, this message translates to:
  /// **'输入天数（0 = 永久保留）'**
  String get historyStorageCustomDaysHint;

  /// No description provided for @historyStorageCustomNote.
  ///
  /// In zh, this message translates to:
  /// **'非 Qing 目录将自动创建 Qing 子目录；需「所有文件访问权限」。'**
  String get historyStorageCustomNote;

  /// No description provided for @historyStorageCustomPickerSub.
  ///
  /// In zh, this message translates to:
  /// **'通过系统文件管理器选择本地文件夹'**
  String get historyStorageCustomPickerSub;

  /// No description provided for @historyStorageCustomTitle.
  ///
  /// In zh, this message translates to:
  /// **'自定义文件夹'**
  String get historyStorageCustomTitle;

  /// No description provided for @historyStorageDirAppInternalLabel.
  ///
  /// In zh, this message translates to:
  /// **'应用内部私有目录（默认）'**
  String get historyStorageDirAppInternalLabel;

  /// No description provided for @historyStorageDirCustom.
  ///
  /// In zh, this message translates to:
  /// **'自定义目录'**
  String get historyStorageDirCustom;

  /// No description provided for @historyStorageDirDefaultShort.
  ///
  /// In zh, this message translates to:
  /// **'默认目录'**
  String get historyStorageDirDefaultShort;

  /// No description provided for @historyStorageDirExternalApp.
  ///
  /// In zh, this message translates to:
  /// **'外部应用专属目录'**
  String get historyStorageDirExternalApp;

  /// No description provided for @historyStorageDirInternalDefault.
  ///
  /// In zh, this message translates to:
  /// **'内部私有目录（默认）'**
  String get historyStorageDirInternalDefault;

  /// No description provided for @historyStorageDirUnusable.
  ///
  /// In zh, this message translates to:
  /// **'无法使用所选文件夹'**
  String get historyStorageDirUnusable;

  /// No description provided for @historyStorageErrDaysRange.
  ///
  /// In zh, this message translates to:
  /// **'天数范围须在 0~3650 之间'**
  String get historyStorageErrDaysRange;

  /// No description provided for @historyStorageErrInvalidDays.
  ///
  /// In zh, this message translates to:
  /// **'请输入有效天数（0~3650）'**
  String get historyStorageErrInvalidDays;

  /// No description provided for @historyStorageExternalNote.
  ///
  /// In zh, this message translates to:
  /// **'无需权限，可通过 USB / ADB 访问导出。'**
  String get historyStorageExternalNote;

  /// No description provided for @historyStorageInternalNote.
  ///
  /// In zh, this message translates to:
  /// **'无需额外权限，稳定性最佳，卸载应用后自动清除。'**
  String get historyStorageInternalNote;

  /// No description provided for @historyStorageKeepDays.
  ///
  /// In zh, this message translates to:
  /// **'{days} 天'**
  String historyStorageKeepDays(int days);

  /// No description provided for @historyStorageKeepForever.
  ///
  /// In zh, this message translates to:
  /// **'永久保留'**
  String get historyStorageKeepForever;

  /// No description provided for @historyStorageKeepForeverShort.
  ///
  /// In zh, this message translates to:
  /// **'永久'**
  String get historyStorageKeepForeverShort;

  /// No description provided for @historyStorageKeepStarredOption.
  ///
  /// In zh, this message translates to:
  /// **'保留星标批次（推荐）'**
  String get historyStorageKeepStarredOption;

  /// No description provided for @historyStorageMigrateDesc.
  ///
  /// In zh, this message translates to:
  /// **'正文（bodies）与历史记录（history）将统一迁移到新目录：'**
  String get historyStorageMigrateDesc;

  /// No description provided for @historyStorageMigrateFail.
  ///
  /// In zh, this message translates to:
  /// **'迁移失败，请检查目录是否可写'**
  String get historyStorageMigrateFail;

  /// No description provided for @historyStorageMigrateTitle.
  ///
  /// In zh, this message translates to:
  /// **'迁移数据存储目录'**
  String get historyStorageMigrateTitle;

  /// No description provided for @historyStorageMigratedBackupKept.
  ///
  /// In zh, this message translates to:
  /// **'已迁移至新目录（旧目录已保留作备份）'**
  String get historyStorageMigratedBackupKept;

  /// No description provided for @historyStorageMigratedCleaned.
  ///
  /// In zh, this message translates to:
  /// **'已迁移至新目录并清理旧数据'**
  String get historyStorageMigratedCleaned;

  /// No description provided for @historyStorageMigratedPartialClean.
  ///
  /// In zh, this message translates to:
  /// **'已迁移至新目录（部分旧文件暂未清理）'**
  String get historyStorageMigratedPartialClean;

  /// No description provided for @historyStorageNewDir.
  ///
  /// In zh, this message translates to:
  /// **'新目录'**
  String get historyStorageNewDir;

  /// No description provided for @historyStorageNoAllFilesPick.
  ///
  /// In zh, this message translates to:
  /// **'未授予「所有文件访问权限」，无法选择共享存储目录'**
  String get historyStorageNoAllFilesPick;

  /// No description provided for @historyStorageOldDir.
  ///
  /// In zh, this message translates to:
  /// **'原目录'**
  String get historyStorageOldDir;

  /// No description provided for @historyStoragePendingMove.
  ///
  /// In zh, this message translates to:
  /// **'待搬运：{size}'**
  String historyStoragePendingMove(String size);

  /// No description provided for @historyStoragePermAllFilesBody.
  ///
  /// In zh, this message translates to:
  /// **'受 Android 分区存储限制，将历史记录与响应正文存放到 Documents / Download 等共享目录需要「所有文件访问权限」。\n\n授权后将自动打开系统文件夹选择器；如不需要共享目录，也可随时使用应用专属目录（零权限）。'**
  String get historyStoragePermAllFilesBody;

  /// No description provided for @historyStoragePermAllFilesTitle.
  ///
  /// In zh, this message translates to:
  /// **'需要「所有文件访问权限」'**
  String get historyStoragePermAllFilesTitle;

  /// No description provided for @historyStoragePermGoGrant.
  ///
  /// In zh, this message translates to:
  /// **'前往授权'**
  String get historyStoragePermGoGrant;

  /// No description provided for @historyStoragePermLostSub.
  ///
  /// In zh, this message translates to:
  /// **'原共享目录暂不可读写，配置已保留以免数据丢失。'**
  String get historyStoragePermLostSub;

  /// No description provided for @historyStoragePermLostTitle.
  ///
  /// In zh, this message translates to:
  /// **'「所有文件访问权限」已失效'**
  String get historyStoragePermLostTitle;

  /// No description provided for @historyStoragePermNotNow.
  ///
  /// In zh, this message translates to:
  /// **'暂不'**
  String get historyStoragePermNotNow;

  /// No description provided for @historyStorageQuickPresets.
  ///
  /// In zh, this message translates to:
  /// **'快捷预设'**
  String get historyStorageQuickPresets;

  /// No description provided for @historyStorageRegrantBtn.
  ///
  /// In zh, this message translates to:
  /// **'前往重新授权'**
  String get historyStorageRegrantBtn;

  /// No description provided for @historyStorageRemoveOldSub.
  ///
  /// In zh, this message translates to:
  /// **'默认关闭以保留备份；勾选仅清理旧 bodies / history，保留配置与证书。'**
  String get historyStorageRemoveOldSub;

  /// No description provided for @historyStorageRemoveOldToggle.
  ///
  /// In zh, this message translates to:
  /// **'迁移成功后删除旧目录'**
  String get historyStorageRemoveOldToggle;

  /// No description provided for @historyStorageRetentionNote.
  ///
  /// In zh, this message translates to:
  /// **'说明：默认保留 3 天；标星批次豁免到期自动清理，始终保留直到手动删除。'**
  String get historyStorageRetentionNote;

  /// No description provided for @historyStorageRetentionSet.
  ///
  /// In zh, this message translates to:
  /// **'保留时间已设为{label}'**
  String historyStorageRetentionSet(String label);

  /// No description provided for @historyStorageRetentionSetRemoved.
  ///
  /// In zh, this message translates to:
  /// **'保留时间已设为{label}，已清理 {removed} 个过期批次'**
  String historyStorageRetentionSetRemoved(String label, int removed);

  /// No description provided for @historyStorageRetentionSheetSub.
  ///
  /// In zh, this message translates to:
  /// **'当前：{label} · 修改后立即清理过期非星标批次'**
  String historyStorageRetentionSheetSub(String label);

  /// No description provided for @historyStorageRetentionSheetTitle.
  ///
  /// In zh, this message translates to:
  /// **'历史记录保留时间'**
  String get historyStorageRetentionSheetTitle;

  /// No description provided for @historyStorageSaveNeedCore.
  ///
  /// In zh, this message translates to:
  /// **'保存失败，请确认本地内核已就绪'**
  String get historyStorageSaveNeedCore;

  /// No description provided for @historyStorageSizeDetail.
  ///
  /// In zh, this message translates to:
  /// **'（正文 {bodies} · 历史 {history}）'**
  String historyStorageSizeDetail(String bodies, String history);

  /// No description provided for @historyStorageSizeUnknownOk.
  ///
  /// In zh, this message translates to:
  /// **'未知（不影响迁移）'**
  String get historyStorageSizeUnknownOk;

  /// No description provided for @historyStorageStartMigrate.
  ///
  /// In zh, this message translates to:
  /// **'开始迁移'**
  String get historyStorageStartMigrate;

  /// No description provided for @historyStorageStillNoAllFiles.
  ///
  /// In zh, this message translates to:
  /// **'仍未授予「所有文件访问权限」，当前共享目录暂不可读写'**
  String get historyStorageStillNoAllFiles;

  /// No description provided for @historyStorageStorageSubDefault.
  ///
  /// In zh, this message translates to:
  /// **'与桌面端对齐，正文与历史记录统一存放于同一根目录'**
  String get historyStorageStorageSubDefault;

  /// No description provided for @historyStorageStorageSubStats.
  ///
  /// In zh, this message translates to:
  /// **'当前占用 {size} · bodies 与 history 统一存放'**
  String historyStorageStorageSubStats(String size);

  /// No description provided for @historyStorageStorageTitle.
  ///
  /// In zh, this message translates to:
  /// **'数据存储目录'**
  String get historyStorageStorageTitle;

  /// No description provided for @historyStorageSwitchBackFail.
  ///
  /// In zh, this message translates to:
  /// **'切回目录失败，请稍后重试'**
  String get historyStorageSwitchBackFail;

  /// No description provided for @historyStorageSwitchDefaultBody.
  ///
  /// In zh, this message translates to:
  /// **'当前共享目录暂时无法读写，切换为「{target}」时将跳过旧文件迁移，原目录中的历史数据会保留不动（重新授权后仍可手动切回）。'**
  String historyStorageSwitchDefaultBody(String target);

  /// No description provided for @historyStorageSwitchDefaultBtn.
  ///
  /// In zh, this message translates to:
  /// **'切回默认目录'**
  String get historyStorageSwitchDefaultBtn;

  /// No description provided for @historyStorageSwitchDefaultTitle.
  ///
  /// In zh, this message translates to:
  /// **'切回默认目录？'**
  String get historyStorageSwitchDefaultTitle;

  /// No description provided for @historyStorageSwitchedBackMsg.
  ///
  /// In zh, this message translates to:
  /// **'已切回{label}（原目录数据已保留）'**
  String historyStorageSwitchedBackMsg(String label);

  /// No description provided for @historyStorageUnitDay.
  ///
  /// In zh, this message translates to:
  /// **'天'**
  String get historyStorageUnitDay;

  /// No description provided for @kernelApiActionFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'处理失败 (HTTP {code})'**
  String kernelApiActionFailedHttp(int code);

  /// No description provided for @kernelApiExtendFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'延长失败 (HTTP {code})'**
  String kernelApiExtendFailedHttp(int code);

  /// No description provided for @kernelApiInvalidExpr.
  ///
  /// In zh, this message translates to:
  /// **'表达式无效'**
  String get kernelApiInvalidExpr;

  /// No description provided for @kernelApiParseCurlErr.
  ///
  /// In zh, this message translates to:
  /// **'解析 cURL 异常：{err}'**
  String kernelApiParseCurlErr(String err);

  /// No description provided for @kernelApiParseCurlFailed.
  ///
  /// In zh, this message translates to:
  /// **'解析 cURL 失败'**
  String get kernelApiParseCurlFailed;

  /// No description provided for @kernelApiParseFlowFailed.
  ///
  /// In zh, this message translates to:
  /// **'解析 .flow 失败'**
  String get kernelApiParseFlowFailed;

  /// No description provided for @kernelApiPreviewFailedErr.
  ///
  /// In zh, this message translates to:
  /// **'试算失败：{err}'**
  String kernelApiPreviewFailedErr(String err);

  /// No description provided for @kernelApiPreviewFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'试算失败 (HTTP {code})'**
  String kernelApiPreviewFailedHttp(int code);

  /// No description provided for @kernelApiReplaceFileFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'替换文件失败 (HTTP {code})'**
  String kernelApiReplaceFileFailedHttp(int code);

  /// No description provided for @kernelApiSaveNoteFailed.
  ///
  /// In zh, this message translates to:
  /// **'保存备注失败'**
  String get kernelApiSaveNoteFailed;

  /// No description provided for @kernelApiSaveNoteFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'保存备注失败 (HTTP {code})'**
  String kernelApiSaveNoteFailedHttp(int code);

  /// No description provided for @kernelApiSaveTimeoutFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'保存超时失败 (HTTP {code})'**
  String kernelApiSaveTimeoutFailedHttp(int code);

  /// No description provided for @kernelApiSearchErr.
  ///
  /// In zh, this message translates to:
  /// **'搜索异常：{err}'**
  String kernelApiSearchErr(String err);

  /// No description provided for @kernelApiSearchFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'搜索失败 (HTTP {code})'**
  String kernelApiSearchFailedHttp(int code);

  /// No description provided for @kernelApiUndoReplaceFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'撤销替换失败 (HTTP {code})'**
  String kernelApiUndoReplaceFailedHttp(int code);

  /// No description provided for @kernelApiValidateFailedHttp.
  ///
  /// In zh, this message translates to:
  /// **'校验失败 (HTTP {code})'**
  String kernelApiValidateFailedHttp(int code);

  /// No description provided for @mcpAiChangesSec.
  ///
  /// In zh, this message translates to:
  /// **'AI 改过你的规则（{count}）'**
  String mcpAiChangesSec(int count);

  /// No description provided for @mcpAiIndepSec.
  ///
  /// In zh, this message translates to:
  /// **'AI 独立功能'**
  String get mcpAiIndepSec;

  /// No description provided for @mcpAiIndepSheetTitle.
  ///
  /// In zh, this message translates to:
  /// **'AI 独立规则与改动台账'**
  String get mcpAiIndepSheetTitle;

  /// No description provided for @mcpAiIsolationSub.
  ///
  /// In zh, this message translates to:
  /// **'勾选的功能由 AI 独立配置，仅对 AI 来源请求生效'**
  String get mcpAiIsolationSub;

  /// No description provided for @mcpAiIsolationTitle.
  ///
  /// In zh, this message translates to:
  /// **'启用 AI 独立规则隔离'**
  String get mcpAiIsolationTitle;

  /// No description provided for @mcpAiPortClosed.
  ///
  /// In zh, this message translates to:
  /// **'未开启（配置端口 {port}）'**
  String mcpAiPortClosed(int port);

  /// No description provided for @mcpAiPortEnable.
  ///
  /// In zh, this message translates to:
  /// **'启用独立调试端口'**
  String get mcpAiPortEnable;

  /// No description provided for @mcpAiPortEnableSub.
  ///
  /// In zh, this message translates to:
  /// **'经过该端口的请求会自动标记为 AI 来源'**
  String get mcpAiPortEnableSub;

  /// No description provided for @mcpAiPortFail.
  ///
  /// In zh, this message translates to:
  /// **'设置 AI 调试端口失败：{err}'**
  String mcpAiPortFail(String err);

  /// No description provided for @mcpAiPortListening.
  ///
  /// In zh, this message translates to:
  /// **'监听中：{addr}'**
  String mcpAiPortListening(String addr);

  /// No description provided for @mcpAiPortOff.
  ///
  /// In zh, this message translates to:
  /// **'AI 调试端口已关闭'**
  String get mcpAiPortOff;

  /// No description provided for @mcpAiPortOn.
  ///
  /// In zh, this message translates to:
  /// **'AI 调试端口已开启：{addr}'**
  String mcpAiPortOn(String addr);

  /// No description provided for @mcpAiPortTitle.
  ///
  /// In zh, this message translates to:
  /// **'AI 调试端口'**
  String get mcpAiPortTitle;

  /// No description provided for @mcpAliasLabel.
  ///
  /// In zh, this message translates to:
  /// **'别名'**
  String get mcpAliasLabel;

  /// No description provided for @mcpAllDevices.
  ///
  /// In zh, this message translates to:
  /// **'全设备'**
  String get mcpAllDevices;

  /// No description provided for @mcpAuditSec.
  ///
  /// In zh, this message translates to:
  /// **'调用台账（{count}）'**
  String mcpAuditSec(int count);

  /// No description provided for @mcpBatteryTip.
  ///
  /// In zh, this message translates to:
  /// **'建议开启「忽略电池优化」，避免切后台后局域网 MCP 断连'**
  String get mcpBatteryTip;

  /// No description provided for @mcpBearerOffSub.
  ///
  /// In zh, this message translates to:
  /// **'关闭后局域网/本机任何可访问端点的客户端均可直接调用'**
  String get mcpBearerOffSub;

  /// No description provided for @mcpBearerOnSub.
  ///
  /// In zh, this message translates to:
  /// **'请求须携带 Bearer 令牌鉴权'**
  String get mcpBearerOnSub;

  /// No description provided for @mcpBearerPlaceholder.
  ///
  /// In zh, this message translates to:
  /// **'Bearer 您的令牌'**
  String get mcpBearerPlaceholder;

  /// No description provided for @mcpBearerToggleFail.
  ///
  /// In zh, this message translates to:
  /// **'更新令牌开关失败'**
  String get mcpBearerToggleFail;

  /// No description provided for @mcpBearerToggleTitle.
  ///
  /// In zh, this message translates to:
  /// **'启用 Bearer 令牌校验'**
  String get mcpBearerToggleTitle;

  /// No description provided for @mcpChangePortBtn.
  ///
  /// In zh, this message translates to:
  /// **'修改端口'**
  String get mcpChangePortBtn;

  /// No description provided for @mcpClearAiMsg.
  ///
  /// In zh, this message translates to:
  /// **'将清空所有 AI 独立规则及还原记录，不可撤销。'**
  String get mcpClearAiMsg;

  /// No description provided for @mcpClearAiTitle.
  ///
  /// In zh, this message translates to:
  /// **'清空 AI 独立配置'**
  String get mcpClearAiTitle;

  /// No description provided for @mcpClientsRunning.
  ///
  /// In zh, this message translates to:
  /// **'{count} 个 MCP 实例正在运行'**
  String mcpClientsRunning(int count);

  /// No description provided for @mcpCollabHosted.
  ///
  /// In zh, this message translates to:
  /// **'当前为协同模式（数据由桌面端托管）'**
  String get mcpCollabHosted;

  /// No description provided for @mcpConfigBtn.
  ///
  /// In zh, this message translates to:
  /// **'配置'**
  String get mcpConfigBtn;

  /// No description provided for @mcpCopiedAdb.
  ///
  /// In zh, this message translates to:
  /// **'已复制 adb forward 命令'**
  String get mcpCopiedAdb;

  /// No description provided for @mcpCopiedDeskEp.
  ///
  /// In zh, this message translates to:
  /// **'已复制桌面端 MCP 端点 URL'**
  String get mcpCopiedDeskEp;

  /// No description provided for @mcpCopiedDeskJson.
  ///
  /// In zh, this message translates to:
  /// **'已复制桌面端 MCP JSON 配置'**
  String get mcpCopiedDeskJson;

  /// No description provided for @mcpCopiedEp.
  ///
  /// In zh, this message translates to:
  /// **'已复制端点 URL'**
  String get mcpCopiedEp;

  /// No description provided for @mcpCopiedJsonCfg.
  ///
  /// In zh, this message translates to:
  /// **'已复制客户端 JSON 配置'**
  String get mcpCopiedJsonCfg;

  /// No description provided for @mcpCopiedPlainToken.
  ///
  /// In zh, this message translates to:
  /// **'已复制令牌明文'**
  String get mcpCopiedPlainToken;

  /// No description provided for @mcpCopiedTokenNamed.
  ///
  /// In zh, this message translates to:
  /// **'已复制令牌 {name}'**
  String mcpCopiedTokenNamed(String name);

  /// No description provided for @mcpCopyAddrBtn.
  ///
  /// In zh, this message translates to:
  /// **'复制地址'**
  String get mcpCopyAddrBtn;

  /// No description provided for @mcpCopyJsonBtn.
  ///
  /// In zh, this message translates to:
  /// **'复制 JSON'**
  String get mcpCopyJsonBtn;

  /// No description provided for @mcpCopyJsonCfgBtn.
  ///
  /// In zh, this message translates to:
  /// **'复制 JSON 配置'**
  String get mcpCopyJsonCfgBtn;

  /// No description provided for @mcpCopyPlainTip.
  ///
  /// In zh, this message translates to:
  /// **'复制明文'**
  String get mcpCopyPlainTip;

  /// No description provided for @mcpCopyTokenBtn.
  ///
  /// In zh, this message translates to:
  /// **'复制令牌'**
  String get mcpCopyTokenBtn;

  /// No description provided for @mcpCopyUrlBtn.
  ///
  /// In zh, this message translates to:
  /// **'复制 URL'**
  String get mcpCopyUrlBtn;

  /// No description provided for @mcpDebugSession.
  ///
  /// In zh, this message translates to:
  /// **'调试会话 {id}'**
  String mcpDebugSession(String id);

  /// No description provided for @mcpDefaultPort9002.
  ///
  /// In zh, this message translates to:
  /// **'默认 9002'**
  String get mcpDefaultPort9002;

  /// No description provided for @mcpDeleteTokenMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除令牌「{name}」吗？使用该令牌的客户端将无法继续连接。'**
  String mcpDeleteTokenMsg(String name);

  /// No description provided for @mcpDeleteTokenTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除令牌'**
  String get mcpDeleteTokenTitle;

  /// No description provided for @mcpDeskMetaMissing.
  ///
  /// In zh, this message translates to:
  /// **'未获取到桌面端 MCP 元数据，请确认电脑端 Qing 已启动并处于同一局域网。下方仍可查看手机本地嵌入式 MCP 状态。'**
  String get mcpDeskMetaMissing;

  /// No description provided for @mcpDeskSummary.
  ///
  /// In zh, this message translates to:
  /// **'桌面端：{name} · {state} · {tools} 个工具 · {tok}'**
  String mcpDeskSummary(String name, String state, int tools, String tok);

  /// No description provided for @mcpDeviceMeta.
  ///
  /// In zh, this message translates to:
  /// **'{ip} · {rules} 条规则'**
  String mcpDeviceMeta(String ip, int rules);

  /// No description provided for @mcpDevicesTitle.
  ///
  /// In zh, this message translates to:
  /// **'设备管理'**
  String get mcpDevicesTitle;

  /// No description provided for @mcpEditAliasTitle.
  ///
  /// In zh, this message translates to:
  /// **'修改设备别名'**
  String get mcpEditAliasTitle;

  /// No description provided for @mcpEndBtn.
  ///
  /// In zh, this message translates to:
  /// **'结束'**
  String get mcpEndBtn;

  /// No description provided for @mcpIndepRulesChanges.
  ///
  /// In zh, this message translates to:
  /// **'独立规则 / 还原 ({count})'**
  String mcpIndepRulesChanges(int count);

  /// No description provided for @mcpIndepRulesSec.
  ///
  /// In zh, this message translates to:
  /// **'独立规则（{count}）'**
  String mcpIndepRulesSec(int count);

  /// No description provided for @mcpIndepRulesShort.
  ///
  /// In zh, this message translates to:
  /// **'独立规则 / 还原'**
  String get mcpIndepRulesShort;

  /// No description provided for @mcpLanListenOffSub.
  ///
  /// In zh, this message translates to:
  /// **'关闭时仅允许本机回环 / adb forward 访问'**
  String get mcpLanListenOffSub;

  /// No description provided for @mcpLanListenOnSub.
  ///
  /// In zh, this message translates to:
  /// **'独立端口 {port} 已开启（仅放行私有网段 /mcp）'**
  String mcpLanListenOnSub(int port);

  /// No description provided for @mcpLanListenTitle.
  ///
  /// In zh, this message translates to:
  /// **'局域网 MCP 监听'**
  String get mcpLanListenTitle;

  /// No description provided for @mcpLanOff.
  ///
  /// In zh, this message translates to:
  /// **'已关闭局域网 MCP'**
  String get mcpLanOff;

  /// No description provided for @mcpLanOnNeedToken.
  ///
  /// In zh, this message translates to:
  /// **'已开启局域网 MCP 并启用访问令牌校验，请先创建一条令牌'**
  String get mcpLanOnNeedToken;

  /// No description provided for @mcpLanOnPort.
  ///
  /// In zh, this message translates to:
  /// **'已开启局域网 MCP（端口 {port}）'**
  String mcpLanOnPort(int port);

  /// No description provided for @mcpLanPortDisplay.
  ///
  /// In zh, this message translates to:
  /// **'局域网端口：{port}'**
  String mcpLanPortDisplay(int port);

  /// No description provided for @mcpLoadFailTitle.
  ///
  /// In zh, this message translates to:
  /// **'加载 MCP 状态失败'**
  String get mcpLoadFailTitle;

  /// No description provided for @mcpManageDevicesCount.
  ///
  /// In zh, this message translates to:
  /// **'管理设备 ({count})'**
  String mcpManageDevicesCount(int count);

  /// No description provided for @mcpNewBtn.
  ///
  /// In zh, this message translates to:
  /// **'新建'**
  String get mcpNewBtn;

  /// No description provided for @mcpNewTokenTitle.
  ///
  /// In zh, this message translates to:
  /// **'新建 MCP 访问令牌'**
  String get mcpNewTokenTitle;

  /// No description provided for @mcpNoAudit.
  ///
  /// In zh, this message translates to:
  /// **'暂无调用记录'**
  String get mcpNoAudit;

  /// No description provided for @mcpNoChanges.
  ///
  /// In zh, this message translates to:
  /// **'暂无改动记录'**
  String get mcpNoChanges;

  /// No description provided for @mcpNoDevices.
  ///
  /// In zh, this message translates to:
  /// **'暂未识别到设备'**
  String get mcpNoDevices;

  /// No description provided for @mcpNoIndepRules.
  ///
  /// In zh, this message translates to:
  /// **'暂无 AI 独立规则'**
  String get mcpNoIndepRules;

  /// No description provided for @mcpNoTokensHint.
  ///
  /// In zh, this message translates to:
  /// **'暂无访问令牌。开启局域网 MCP 时建议至少创建一条。'**
  String get mcpNoTokensHint;

  /// No description provided for @mcpNoTools.
  ///
  /// In zh, this message translates to:
  /// **'（没有可用工具）'**
  String get mcpNoTools;

  /// No description provided for @mcpPortHintDefault.
  ///
  /// In zh, this message translates to:
  /// **'默认 19002（与本地管理端口隔离）'**
  String get mcpPortHintDefault;

  /// No description provided for @mcpPortLabel.
  ///
  /// In zh, this message translates to:
  /// **'监听端口 (1–65535)'**
  String get mcpPortLabel;

  /// No description provided for @mcpPortSavedLater.
  ///
  /// In zh, this message translates to:
  /// **'端口已保存为 {port}，开启局域网 MCP 后生效'**
  String mcpPortSavedLater(int port);

  /// No description provided for @mcpPortSwitched.
  ///
  /// In zh, this message translates to:
  /// **'已切换局域网 MCP 端口为 {port}'**
  String mcpPortSwitched(int port);

  /// No description provided for @mcpReadTokenFail.
  ///
  /// In zh, this message translates to:
  /// **'读取令牌失败'**
  String get mcpReadTokenFail;

  /// No description provided for @mcpReady.
  ///
  /// In zh, this message translates to:
  /// **'MCP 就绪'**
  String get mcpReady;

  /// No description provided for @mcpRestoreBtn.
  ///
  /// In zh, this message translates to:
  /// **'还原'**
  String get mcpRestoreBtn;

  /// No description provided for @mcpRestoreFail.
  ///
  /// In zh, this message translates to:
  /// **'还原失败：{err}'**
  String mcpRestoreFail(String err);

  /// No description provided for @mcpSegLan.
  ///
  /// In zh, this message translates to:
  /// **'局域网'**
  String get mcpSegLan;

  /// No description provided for @mcpSegLocal.
  ///
  /// In zh, this message translates to:
  /// **'本机'**
  String get mcpSegLocal;

  /// No description provided for @mcpServiceReadyIdle.
  ///
  /// In zh, this message translates to:
  /// **'MCP 服务就绪（暂无活跃实例）'**
  String get mcpServiceReadyIdle;

  /// No description provided for @mcpSetPortTitle.
  ///
  /// In zh, this message translates to:
  /// **'设置局域网 MCP 端口'**
  String get mcpSetPortTitle;

  /// No description provided for @mcpTitle.
  ///
  /// In zh, this message translates to:
  /// **'MCP 服务器'**
  String get mcpTitle;

  /// No description provided for @mcpToggleLanFail.
  ///
  /// In zh, this message translates to:
  /// **'切换局域网 MCP 失败'**
  String get mcpToggleLanFail;

  /// No description provided for @mcpTokenCopyNowHint.
  ///
  /// In zh, this message translates to:
  /// **'请立即复制保存（已使用 Android Keystore 加密存储）：'**
  String get mcpTokenCopyNowHint;

  /// No description provided for @mcpTokenCreatedTitle.
  ///
  /// In zh, this message translates to:
  /// **'令牌已创建'**
  String get mcpTokenCreatedTitle;

  /// No description provided for @mcpTokenMeta.
  ///
  /// In zh, this message translates to:
  /// **'{masked} · 调用 {count} 次{unused}'**
  String mcpTokenMeta(String masked, int count, String unused);

  /// No description provided for @mcpTokenNameHint.
  ///
  /// In zh, this message translates to:
  /// **'例如：Cursor / Claude Code / 办公室电脑'**
  String get mcpTokenNameHint;

  /// No description provided for @mcpTokenNameLabel.
  ///
  /// In zh, this message translates to:
  /// **'令牌名称'**
  String get mcpTokenNameLabel;

  /// No description provided for @mcpTokenNoUse.
  ///
  /// In zh, this message translates to:
  /// **' · 无访问记录'**
  String get mcpTokenNoUse;

  /// No description provided for @mcpTokenOff.
  ///
  /// In zh, this message translates to:
  /// **'未开启令牌'**
  String get mcpTokenOff;

  /// No description provided for @mcpTokenOn.
  ///
  /// In zh, this message translates to:
  /// **'已开启令牌'**
  String get mcpTokenOn;

  /// No description provided for @mcpTokensSecTitle.
  ///
  /// In zh, this message translates to:
  /// **'访问令牌（Keystore 加密存储）'**
  String get mcpTokensSecTitle;

  /// No description provided for @mcpToolsSec.
  ///
  /// In zh, this message translates to:
  /// **'可用工具（{count}）'**
  String mcpToolsSec(int count);

  /// No description provided for @mcpUnavailable.
  ///
  /// In zh, this message translates to:
  /// **'MCP 不可用'**
  String get mcpUnavailable;

  /// No description provided for @nativeAndroidDevice.
  ///
  /// In zh, this message translates to:
  /// **'Android 设备'**
  String get nativeAndroidDevice;

  /// No description provided for @nativeBuildDebug.
  ///
  /// In zh, this message translates to:
  /// **'调试构建'**
  String get nativeBuildDebug;

  /// No description provided for @nativeSigDebug.
  ///
  /// In zh, this message translates to:
  /// **'调试签名'**
  String get nativeSigDebug;

  /// No description provided for @nativeSigRelease.
  ///
  /// In zh, this message translates to:
  /// **'正式签名'**
  String get nativeSigRelease;

  /// No description provided for @nativeUnknownCert.
  ///
  /// In zh, this message translates to:
  /// **'未知证书'**
  String get nativeUnknownCert;

  /// No description provided for @navCapture.
  ///
  /// In zh, this message translates to:
  /// **'抓包'**
  String get navCapture;

  /// No description provided for @navCert.
  ///
  /// In zh, this message translates to:
  /// **'证书'**
  String get navCert;

  /// No description provided for @navCollab.
  ///
  /// In zh, this message translates to:
  /// **'协同'**
  String get navCollab;

  /// No description provided for @navSettings.
  ///
  /// In zh, this message translates to:
  /// **'设置'**
  String get navSettings;

  /// No description provided for @navTools.
  ///
  /// In zh, this message translates to:
  /// **'工具'**
  String get navTools;

  /// No description provided for @networkSettingsBlockQuic.
  ///
  /// In zh, this message translates to:
  /// **'屏蔽 QUIC (UDP 443)'**
  String get networkSettingsBlockQuic;

  /// No description provided for @networkSettingsBlockQuicSub.
  ///
  /// In zh, this message translates to:
  /// **'促使 App 回落至 TCP HTTPS/H2，大幅提升抓包完整率'**
  String get networkSettingsBlockQuicSub;

  /// No description provided for @networkSettingsCustomDnsHint.
  ///
  /// In zh, this message translates to:
  /// **'例如 223.5.5.5（留空跟随系统）'**
  String get networkSettingsCustomDnsHint;

  /// No description provided for @networkSettingsCustomDnsLabel.
  ///
  /// In zh, this message translates to:
  /// **'自定义 DNS 地址'**
  String get networkSettingsCustomDnsLabel;

  /// No description provided for @networkSettingsDnsAli.
  ///
  /// In zh, this message translates to:
  /// **'阿里 223.5.5.5'**
  String get networkSettingsDnsAli;

  /// No description provided for @networkSettingsDnsTencent.
  ///
  /// In zh, this message translates to:
  /// **'腾讯 119.29.29.29'**
  String get networkSettingsDnsTencent;

  /// No description provided for @networkSettingsErrInvalidDns.
  ///
  /// In zh, this message translates to:
  /// **'请输入合法的 IPv4 / IPv6 地址'**
  String get networkSettingsErrInvalidDns;

  /// No description provided for @networkSettingsErrInvalidDnsSnack.
  ///
  /// In zh, this message translates to:
  /// **'DNS 地址格式无效，请输入合法的 IPv4/IPv6 地址'**
  String get networkSettingsErrInvalidDnsSnack;

  /// No description provided for @networkSettingsHintFooter.
  ///
  /// In zh, this message translates to:
  /// **'提示：留空保存将恢复跟随当前网络默认 DNS；修改将在下次启动 VPN 抓包时生效。'**
  String get networkSettingsHintFooter;

  /// No description provided for @networkSettingsQuickSelectDns.
  ///
  /// In zh, this message translates to:
  /// **'快速选择常用 DNS'**
  String get networkSettingsQuickSelectDns;

  /// No description provided for @networkSettingsSavedCustomDns.
  ///
  /// In zh, this message translates to:
  /// **'已保存 DNS 配置：{dns}'**
  String networkSettingsSavedCustomDns(String dns);

  /// No description provided for @networkSettingsSavedSystemDns.
  ///
  /// In zh, this message translates to:
  /// **'已切换为跟随系统 DNS'**
  String get networkSettingsSavedSystemDns;

  /// No description provided for @networkSettingsSecQuic.
  ///
  /// In zh, this message translates to:
  /// **'QUIC 与传输控制'**
  String get networkSettingsSecQuic;

  /// No description provided for @networkSettingsSecUpstreamDns.
  ///
  /// In zh, this message translates to:
  /// **'上游 DNS 服务器'**
  String get networkSettingsSecUpstreamDns;

  /// No description provided for @networkSettingsTitle.
  ///
  /// In zh, this message translates to:
  /// **'网络与 DNS'**
  String get networkSettingsTitle;

  /// No description provided for @permissionsBatterySubManual.
  ///
  /// In zh, this message translates to:
  /// **'已手动确认系统省电放行（部分定制 ROM 不回写标准白名单）'**
  String get permissionsBatterySubManual;

  /// No description provided for @permissionsBatterySubMissing.
  ///
  /// In zh, this message translates to:
  /// **'未在系统 Doze 白名单中；若已在系统耗电管理设为无限制可点「已开启」'**
  String get permissionsBatterySubMissing;

  /// No description provided for @permissionsBatterySubRestricted.
  ///
  /// In zh, this message translates to:
  /// **'系统已限制后台运行，请解除后台限制并加入免优化白名单'**
  String get permissionsBatterySubRestricted;

  /// No description provided for @permissionsBatterySubWhitelist.
  ///
  /// In zh, this message translates to:
  /// **'已加入系统免优化白名单 · 息屏与切应用不易断连'**
  String get permissionsBatterySubWhitelist;

  /// No description provided for @permissionsBatteryTitle.
  ///
  /// In zh, this message translates to:
  /// **'后台防断连（忽略电池优化）'**
  String get permissionsBatteryTitle;

  /// No description provided for @permissionsConfirmed.
  ///
  /// In zh, this message translates to:
  /// **'已确认'**
  String get permissionsConfirmed;

  /// No description provided for @permissionsGoSettings.
  ///
  /// In zh, this message translates to:
  /// **'去设置'**
  String get permissionsGoSettings;

  /// No description provided for @permissionsNotifEnableBtn.
  ///
  /// In zh, this message translates to:
  /// **'去开启通知'**
  String get permissionsNotifEnableBtn;

  /// No description provided for @permissionsNotifSubOff.
  ///
  /// In zh, this message translates to:
  /// **'未授权通知，后台断点放行与协同断流提醒将被系统静默拦截'**
  String get permissionsNotifSubOff;

  /// No description provided for @permissionsNotifSubOn.
  ///
  /// In zh, this message translates to:
  /// **'抓包常驻提醒、断点快捷放行与断流告警正常'**
  String get permissionsNotifSubOn;

  /// No description provided for @permissionsNotifTitle.
  ///
  /// In zh, this message translates to:
  /// **'前台状态与断点通知权限'**
  String get permissionsNotifTitle;

  /// No description provided for @permissionsOverlayNeedGrant.
  ///
  /// In zh, this message translates to:
  /// **'请先在系统设置开启悬浮窗权限'**
  String get permissionsOverlayNeedGrant;

  /// No description provided for @permissionsOverlaySubGranted.
  ///
  /// In zh, this message translates to:
  /// **'已授权 · 按需开启'**
  String get permissionsOverlaySubGranted;

  /// No description provided for @permissionsOverlaySubNeed.
  ///
  /// In zh, this message translates to:
  /// **'按需申请「显示在其他应用上层」权限'**
  String get permissionsOverlaySubNeed;

  /// No description provided for @permissionsOverlaySubRunning.
  ///
  /// In zh, this message translates to:
  /// **'运行中 · 支持实时计数、展开预览与断点红点闪烁'**
  String get permissionsOverlaySubRunning;

  /// No description provided for @permissionsOverlayTitle.
  ///
  /// In zh, this message translates to:
  /// **'可拖拽抓包悬浮窗'**
  String get permissionsOverlayTitle;

  /// No description provided for @permissionsRestoreReminder.
  ///
  /// In zh, this message translates to:
  /// **'恢复提醒'**
  String get permissionsRestoreReminder;

  /// No description provided for @permissionsSecBg.
  ///
  /// In zh, this message translates to:
  /// **'后台保活与通知权限'**
  String get permissionsSecBg;

  /// No description provided for @permissionsSecShortcuts.
  ///
  /// In zh, this message translates to:
  /// **'快捷控制入口'**
  String get permissionsSecShortcuts;

  /// No description provided for @permissionsTileAddBtn.
  ///
  /// In zh, this message translates to:
  /// **'添加「Qing 抓包」到状态栏磁贴'**
  String get permissionsTileAddBtn;

  /// No description provided for @permissionsTileDesc.
  ///
  /// In zh, this message translates to:
  /// **'下拉手机通知栏即可一键开关抓包，副标题实时显示单体或协同状态，长按磁贴可快速进入 App。'**
  String get permissionsTileDesc;

  /// No description provided for @permissionsTileManualFallback.
  ///
  /// In zh, this message translates to:
  /// **'请下拉状态栏编辑并拖入「Qing 抓包」磁贴'**
  String get permissionsTileManualFallback;

  /// No description provided for @permissionsTileReqSent.
  ///
  /// In zh, this message translates to:
  /// **'已弹出系统添加确认（若未弹出可下拉状态栏手动编辑添加「Qing 抓包」）'**
  String get permissionsTileReqSent;

  /// No description provided for @permissionsTileTitle.
  ///
  /// In zh, this message translates to:
  /// **'状态栏快捷磁贴'**
  String get permissionsTileTitle;

  /// No description provided for @permissionsTitle.
  ///
  /// In zh, this message translates to:
  /// **'快捷方式与系统权限'**
  String get permissionsTitle;

  /// No description provided for @qrHint.
  ///
  /// In zh, this message translates to:
  /// **'请对准电脑端 qing「手机证书 / 二维码」弹窗，将自动解析 IP 与端口'**
  String get qrHint;

  /// No description provided for @qrTitle.
  ///
  /// In zh, this message translates to:
  /// **'扫描桌面端 qing 二维码'**
  String get qrTitle;

  /// No description provided for @rewriteActSetOverwrite.
  ///
  /// In zh, this message translates to:
  /// **'设置（覆盖/新增）'**
  String get rewriteActSetOverwrite;

  /// No description provided for @rewriteAddFormField.
  ///
  /// In zh, this message translates to:
  /// **'添加表单字段'**
  String get rewriteAddFormField;

  /// No description provided for @rewriteAddJsonField.
  ///
  /// In zh, this message translates to:
  /// **'添加 JSON 字段'**
  String get rewriteAddJsonField;

  /// No description provided for @rewriteAddRuleBtn.
  ///
  /// In zh, this message translates to:
  /// **'添加规则'**
  String get rewriteAddRuleBtn;

  /// No description provided for @rewriteAddScopeItem.
  ///
  /// In zh, this message translates to:
  /// **'添加{scope}项'**
  String rewriteAddScopeItem(String scope);

  /// No description provided for @rewriteAddSideHeader.
  ///
  /// In zh, this message translates to:
  /// **'添加{side}头'**
  String rewriteAddSideHeader(String side);

  /// No description provided for @rewriteAddTextReplace.
  ///
  /// In zh, this message translates to:
  /// **'添加文本/正则替换'**
  String get rewriteAddTextReplace;

  /// No description provided for @rewriteAllStatusCodes.
  ///
  /// In zh, this message translates to:
  /// **'全部状态码'**
  String get rewriteAllStatusCodes;

  /// No description provided for @rewriteAlreadyBottom.
  ///
  /// In zh, this message translates to:
  /// **'已在同分组最底部'**
  String get rewriteAlreadyBottom;

  /// No description provided for @rewriteAlreadyTop.
  ///
  /// In zh, this message translates to:
  /// **'已在同分组最顶部'**
  String get rewriteAlreadyTop;

  /// No description provided for @rewriteBatchDeleteMenu.
  ///
  /// In zh, this message translates to:
  /// **'批量删除'**
  String get rewriteBatchDeleteMenu;

  /// No description provided for @rewriteBatchDisable.
  ///
  /// In zh, this message translates to:
  /// **'批量停用'**
  String get rewriteBatchDisable;

  /// No description provided for @rewriteBatchEnable.
  ///
  /// In zh, this message translates to:
  /// **'批量启用'**
  String get rewriteBatchEnable;

  /// No description provided for @rewriteBatchExportMenu.
  ///
  /// In zh, this message translates to:
  /// **'导出选中 (.config)'**
  String get rewriteBatchExportMenu;

  /// No description provided for @rewriteBatchMoveMenu.
  ///
  /// In zh, this message translates to:
  /// **'移动到文件夹…'**
  String get rewriteBatchMoveMenu;

  /// No description provided for @rewriteBodyModeDyn.
  ///
  /// In zh, this message translates to:
  /// **'动态模板'**
  String get rewriteBodyModeDyn;

  /// No description provided for @rewriteBodyModeEmpty.
  ///
  /// In zh, this message translates to:
  /// **'空正文'**
  String get rewriteBodyModeEmpty;

  /// No description provided for @rewriteBodyModeFile.
  ///
  /// In zh, this message translates to:
  /// **'本地文件'**
  String get rewriteBodyModeFile;

  /// No description provided for @rewriteBodyModeText.
  ///
  /// In zh, this message translates to:
  /// **'文本'**
  String get rewriteBodyModeText;

  /// No description provided for @rewriteClipNoHeaders.
  ///
  /// In zh, this message translates to:
  /// **'剪贴板中未识别到有效 Header（支持 Name: Value 或 JSON）'**
  String get rewriteClipNoHeaders;

  /// No description provided for @rewriteCollabUploadTip.
  ///
  /// In zh, this message translates to:
  /// **'协同模式下会自动将手机选中的文件上传至桌面端配置目录并关联绝对路径。'**
  String get rewriteCollabUploadTip;

  /// No description provided for @rewriteCopiedHeaders.
  ///
  /// In zh, this message translates to:
  /// **'已复制 {count} 条头部'**
  String rewriteCopiedHeaders(int count);

  /// No description provided for @rewriteCreateMissingShort.
  ///
  /// In zh, this message translates to:
  /// **'字段不存在时自动新增'**
  String get rewriteCreateMissingShort;

  /// No description provided for @rewriteDefaultNamePrefix.
  ///
  /// In zh, this message translates to:
  /// **'重写 {target}'**
  String rewriteDefaultNamePrefix(String target);

  /// No description provided for @rewriteDeleteFolderEmpty.
  ///
  /// In zh, this message translates to:
  /// **'确定删除空文件夹「{name}」吗？'**
  String rewriteDeleteFolderEmpty(String name);

  /// No description provided for @rewriteDeleteFolderNonEmpty.
  ///
  /// In zh, this message translates to:
  /// **'确定删除文件夹「{name}」及其下的 {count} 条规则吗？删除后无法恢复。'**
  String rewriteDeleteFolderNonEmpty(String name, int count);

  /// No description provided for @rewriteDeleteFolderTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除文件夹'**
  String get rewriteDeleteFolderTitle;

  /// No description provided for @rewriteDeleteManyMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定永久删除选中的 {count} 条重写规则吗？此操作无法撤销。'**
  String rewriteDeleteManyMsg(int count);

  /// No description provided for @rewriteDeleteOneMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定永久删除重写规则「{name}」吗？此操作无法撤销。'**
  String rewriteDeleteOneMsg(String name);

  /// No description provided for @rewriteDeleteOpTip.
  ///
  /// In zh, this message translates to:
  /// **'删除此操作'**
  String get rewriteDeleteOpTip;

  /// No description provided for @rewriteDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除重写规则'**
  String get rewriteDeleteTitle;

  /// No description provided for @rewriteDeletedCount.
  ///
  /// In zh, this message translates to:
  /// **'已删除 {count} 条规则'**
  String rewriteDeletedCount(int count);

  /// No description provided for @rewriteDupRowTip.
  ///
  /// In zh, this message translates to:
  /// **'复制一行'**
  String get rewriteDupRowTip;

  /// No description provided for @rewriteDynReqTplLabel.
  ///
  /// In zh, this message translates to:
  /// **'动态请求 JSON 模板'**
  String get rewriteDynReqTplLabel;

  /// No description provided for @rewriteDynRespTplLabel.
  ///
  /// In zh, this message translates to:
  /// **'动态响应 JSON 模板'**
  String get rewriteDynRespTplLabel;

  /// No description provided for @rewriteDynSideReq.
  ///
  /// In zh, this message translates to:
  /// **'动态请求'**
  String get rewriteDynSideReq;

  /// No description provided for @rewriteDynSideResp.
  ///
  /// In zh, this message translates to:
  /// **'动态响应'**
  String get rewriteDynSideResp;

  /// No description provided for @rewriteDynTplHint.
  ///
  /// In zh, this message translates to:
  /// **'合法 JSON 模板；支持 | list 输出数组'**
  String get rewriteDynTplHint;

  /// No description provided for @rewriteDynVarsSupported.
  ///
  /// In zh, this message translates to:
  /// **'支持变量：req.data.*、req.json.*、req.form.*、req.query.*、req.headers.*、req.method、req.path、req.url、req.body'**
  String get rewriteDynVarsSupported;

  /// No description provided for @rewriteEditorEditTitle.
  ///
  /// In zh, this message translates to:
  /// **'编辑重写规则'**
  String get rewriteEditorEditTitle;

  /// No description provided for @rewriteEditorNameHint.
  ///
  /// In zh, this message translates to:
  /// **'例：Mock 用户信息接口'**
  String get rewriteEditorNameHint;

  /// No description provided for @rewriteEditorNewTitle.
  ///
  /// In zh, this message translates to:
  /// **'新建重写规则'**
  String get rewriteEditorNewTitle;

  /// No description provided for @rewriteEditorTypeLabel.
  ///
  /// In zh, this message translates to:
  /// **'重写类型'**
  String get rewriteEditorTypeLabel;

  /// No description provided for @rewriteEmptyBodyWarn.
  ///
  /// In zh, this message translates to:
  /// **'命中后将把{side}体替换为空内容（0 字节）。'**
  String rewriteEmptyBodyWarn(String side);

  /// No description provided for @rewriteEmptyHeadersWarn.
  ///
  /// In zh, this message translates to:
  /// **'当前列表为空，保存后将清空全部{side}头（Content-Length 自动重算）。'**
  String rewriteEmptyHeadersWarn(String side);

  /// No description provided for @rewriteEmptySub.
  ///
  /// In zh, this message translates to:
  /// **'暂无重写规则。\n支持「替换请求 / 替换响应 / 重定向 / 修改请求 / 修改响应」全部 5 种桌面端重写类型、变量助手、修改助手与 .config 导入导出。'**
  String get rewriteEmptySub;

  /// No description provided for @rewriteEnableModScope.
  ///
  /// In zh, this message translates to:
  /// **'启用修改{scope}'**
  String rewriteEnableModScope(String scope);

  /// No description provided for @rewriteEnableReplaceBody.
  ///
  /// In zh, this message translates to:
  /// **'启用替换{side}体'**
  String rewriteEnableReplaceBody(String side);

  /// No description provided for @rewriteEnableReplaceHeaders.
  ///
  /// In zh, this message translates to:
  /// **'启用替换{side}头（整体替换，留空即清空全部头）'**
  String rewriteEnableReplaceHeaders(String side);

  /// No description provided for @rewriteEnableReplaceLine.
  ///
  /// In zh, this message translates to:
  /// **'启用替换{side}行'**
  String rewriteEnableReplaceLine(String side);

  /// No description provided for @rewriteErrAddOneMod.
  ///
  /// In zh, this message translates to:
  /// **'请至少在已启用的页签中添加一条有效的修改规则'**
  String get rewriteErrAddOneMod;

  /// No description provided for @rewriteErrCheckMods.
  ///
  /// In zh, this message translates to:
  /// **'请检查修改操作项'**
  String get rewriteErrCheckMods;

  /// No description provided for @rewriteErrDynTplEmpty.
  ///
  /// In zh, this message translates to:
  /// **'{side}模板不能为空'**
  String rewriteErrDynTplEmpty(String side);

  /// No description provided for @rewriteErrDynTplJson.
  ///
  /// In zh, this message translates to:
  /// **'{side}模板不是合法 JSON（占位符 req.xxx 除外）'**
  String rewriteErrDynTplJson(String side);

  /// No description provided for @rewriteErrEnableOnePart.
  ///
  /// In zh, this message translates to:
  /// **'请至少启用一项：{side}行 / {side}头 / {side}体'**
  String rewriteErrEnableOnePart(String side);

  /// No description provided for @rewriteErrEnableOneReq.
  ///
  /// In zh, this message translates to:
  /// **'请至少启用一项：参数 / 请求头 / 请求体'**
  String get rewriteErrEnableOneReq;

  /// No description provided for @rewriteErrEnableOneResp.
  ///
  /// In zh, this message translates to:
  /// **'请至少启用一项：响应头 / 响应体'**
  String get rewriteErrEnableOneResp;

  /// No description provided for @rewriteErrEnterBodyFind.
  ///
  /// In zh, this message translates to:
  /// **'请填写正文替换的「查找」内容'**
  String get rewriteErrEnterBodyFind;

  /// No description provided for @rewriteErrEnterFormField.
  ///
  /// In zh, this message translates to:
  /// **'请填写表单字段名'**
  String get rewriteErrEnterFormField;

  /// No description provided for @rewriteErrEnterFormMatch.
  ///
  /// In zh, this message translates to:
  /// **'请填写表单字段「{key}」要替换的匹配文本'**
  String rewriteErrEnterFormMatch(String key);

  /// No description provided for @rewriteErrEnterInnerJsonPath.
  ///
  /// In zh, this message translates to:
  /// **'请填写表单字段「{field}」内的 JSON 路径'**
  String rewriteErrEnterInnerJsonPath(String field);

  /// No description provided for @rewriteErrEnterJsonPath.
  ///
  /// In zh, this message translates to:
  /// **'请填写 JSON 字段路径（如 data.user.isVip）'**
  String get rewriteErrEnterJsonPath;

  /// No description provided for @rewriteErrEnterMatch.
  ///
  /// In zh, this message translates to:
  /// **'请填写{side}「匹配」内容'**
  String rewriteErrEnterMatch(String side);

  /// No description provided for @rewriteErrEnterOuterFormField.
  ///
  /// In zh, this message translates to:
  /// **'请填写外层表单字段名（如 data / payload）'**
  String get rewriteErrEnterOuterFormField;

  /// No description provided for @rewriteErrEnterReplaceHeader.
  ///
  /// In zh, this message translates to:
  /// **'请填写要局部替换的头部名称'**
  String get rewriteErrEnterReplaceHeader;

  /// No description provided for @rewriteErrEnterScopeName.
  ///
  /// In zh, this message translates to:
  /// **'请填写{side}名称'**
  String rewriteErrEnterScopeName(String side);

  /// No description provided for @rewriteErrFormJsonNum.
  ///
  /// In zh, this message translates to:
  /// **'表单[{field}] JSON 路径「{key}」的数字值不合法'**
  String rewriteErrFormJsonNum(String field, String key);

  /// No description provided for @rewriteErrFormJsonSyntax.
  ///
  /// In zh, this message translates to:
  /// **'表单[{field}] JSON 路径「{key}」的 JSON 值语法有误'**
  String rewriteErrFormJsonSyntax(String field, String key);

  /// No description provided for @rewriteErrInvalidJsonFile.
  ///
  /// In zh, this message translates to:
  /// **'文件不是合法 JSON'**
  String get rewriteErrInvalidJsonFile;

  /// No description provided for @rewriteErrJsonPathNum.
  ///
  /// In zh, this message translates to:
  /// **'JSON 路径「{key}」的数字值不合法'**
  String rewriteErrJsonPathNum(String key);

  /// No description provided for @rewriteErrJsonPathSyntax.
  ///
  /// In zh, this message translates to:
  /// **'JSON 路径「{key}」的 JSON 值语法有误'**
  String rewriteErrJsonPathSyntax(String key);

  /// No description provided for @rewriteErrNeedFilePath.
  ///
  /// In zh, this message translates to:
  /// **'请选择或填写本地文件路径'**
  String get rewriteErrNeedFilePath;

  /// No description provided for @rewriteErrNeedFilterOrStd.
  ///
  /// In zh, this message translates to:
  /// **'请填写过滤表达式，或切回标准 URL 匹配'**
  String get rewriteErrNeedFilterOrStd;

  /// No description provided for @rewriteErrNeedRedirectTo.
  ///
  /// In zh, this message translates to:
  /// **'请填写重定向目标 URL（例如 https://new.example.com/*）'**
  String get rewriteErrNeedRedirectTo;

  /// No description provided for @rewriteErrNeedUrlRule.
  ///
  /// In zh, this message translates to:
  /// **'请填写 URL 匹配规则'**
  String get rewriteErrNeedUrlRule;

  /// No description provided for @rewriteErrNoRulesInFile.
  ///
  /// In zh, this message translates to:
  /// **'文件里没有重写规则'**
  String get rewriteErrNoRulesInFile;

  /// No description provided for @rewriteErrStatusRange.
  ///
  /// In zh, this message translates to:
  /// **'响应状态码需为 100~599 之间的整数'**
  String get rewriteErrStatusRange;

  /// No description provided for @rewriteExportedCountName.
  ///
  /// In zh, this message translates to:
  /// **'已导出 {count} 条重写规则（{name}）'**
  String rewriteExportedCountName(int count, String name);

  /// No description provided for @rewriteFallbackRuleName.
  ///
  /// In zh, this message translates to:
  /// **'规则'**
  String get rewriteFallbackRuleName;

  /// No description provided for @rewriteFileUploadFail.
  ///
  /// In zh, this message translates to:
  /// **'上传文件失败'**
  String get rewriteFileUploadFail;

  /// No description provided for @rewriteFileUploaded.
  ///
  /// In zh, this message translates to:
  /// **'文件已上传至内核并关联路径（{name} · {size} B）'**
  String rewriteFileUploaded(String name, String size);

  /// No description provided for @rewriteFilterHint.
  ///
  /// In zh, this message translates to:
  /// **'例：host == \"api.example.com\" && method == \"POST\"'**
  String get rewriteFilterHint;

  /// No description provided for @rewriteFilterSummary.
  ///
  /// In zh, this message translates to:
  /// **'过滤: {filter}'**
  String rewriteFilterSummary(String filter);

  /// No description provided for @rewriteFindRegexMultiline.
  ///
  /// In zh, this message translates to:
  /// **'查找内容 / 正则表达式（支持多行）'**
  String get rewriteFindRegexMultiline;

  /// No description provided for @rewriteFolderEmpty.
  ///
  /// In zh, this message translates to:
  /// **'该文件夹里暂无规则'**
  String get rewriteFolderEmpty;

  /// No description provided for @rewriteFolderExists.
  ///
  /// In zh, this message translates to:
  /// **'同名文件夹已存在'**
  String get rewriteFolderExists;

  /// No description provided for @rewriteFolderToggled.
  ///
  /// In zh, this message translates to:
  /// **'已{state}「{folder}」下的 {count} 条规则'**
  String rewriteFolderToggled(String state, String folder, int count);

  /// No description provided for @rewriteFoldersTitle.
  ///
  /// In zh, this message translates to:
  /// **'重写规则文件夹'**
  String get rewriteFoldersTitle;

  /// No description provided for @rewriteFormDelCond.
  ///
  /// In zh, this message translates to:
  /// **'条件值（留空 = 无条件删除该表单字段）'**
  String get rewriteFormDelCond;

  /// No description provided for @rewriteFormFieldUrlEnc.
  ///
  /// In zh, this message translates to:
  /// **'表单字段名（x-www-form-urlencoded）'**
  String get rewriteFormFieldUrlEnc;

  /// No description provided for @rewriteFormSetHint.
  ///
  /// In zh, this message translates to:
  /// **'目标表单值（自动保留其余字段原字节）'**
  String get rewriteFormSetHint;

  /// No description provided for @rewriteHeaderEx.
  ///
  /// In zh, this message translates to:
  /// **'头部名（如 Authorization）'**
  String get rewriteHeaderEx;

  /// No description provided for @rewriteHeaderName.
  ///
  /// In zh, this message translates to:
  /// **'Header 名称'**
  String get rewriteHeaderName;

  /// No description provided for @rewriteHeaderValue.
  ///
  /// In zh, this message translates to:
  /// **'Header 值'**
  String get rewriteHeaderValue;

  /// No description provided for @rewriteImportedCount.
  ///
  /// In zh, this message translates to:
  /// **'已导入 {count} 条重写规则'**
  String rewriteImportedCount(int count);

  /// No description provided for @rewriteJsonPathDelHint.
  ///
  /// In zh, this message translates to:
  /// **'要删除的 JSON 路径（如 data.debug 或 data.list[*].secret）'**
  String get rewriteJsonPathDelHint;

  /// No description provided for @rewriteJsonPathHintFull.
  ///
  /// In zh, this message translates to:
  /// **'JSON 路径（如 data.user.isVip 或 data.list[*].status）'**
  String get rewriteJsonPathHintFull;

  /// No description provided for @rewriteKeep.
  ///
  /// In zh, this message translates to:
  /// **'保持'**
  String get rewriteKeep;

  /// No description provided for @rewriteLegacyBody.
  ///
  /// In zh, this message translates to:
  /// **'正文 Body'**
  String get rewriteLegacyBody;

  /// No description provided for @rewriteLegacyFindOverwrite.
  ///
  /// In zh, this message translates to:
  /// **'查找文本（留空则整段覆盖正文）'**
  String get rewriteLegacyFindOverwrite;

  /// No description provided for @rewriteLegacyHeader.
  ///
  /// In zh, this message translates to:
  /// **'头部 Header'**
  String get rewriteLegacyHeader;

  /// No description provided for @rewriteLegacyRedirect.
  ///
  /// In zh, this message translates to:
  /// **'重定向 URL'**
  String get rewriteLegacyRedirect;

  /// No description provided for @rewriteLegacyRemoveHeader.
  ///
  /// In zh, this message translates to:
  /// **'删除头'**
  String get rewriteLegacyRemoveHeader;

  /// No description provided for @rewriteLegacyReplaceWith.
  ///
  /// In zh, this message translates to:
  /// **'替换为'**
  String get rewriteLegacyReplaceWith;

  /// No description provided for @rewriteLegacySetOverwrite.
  ///
  /// In zh, this message translates to:
  /// **'设置/覆盖'**
  String get rewriteLegacySetOverwrite;

  /// No description provided for @rewriteLegacySingleTarget.
  ///
  /// In zh, this message translates to:
  /// **'旧单目标'**
  String get rewriteLegacySingleTarget;

  /// No description provided for @rewriteLegacyStatus.
  ///
  /// In zh, this message translates to:
  /// **'状态码 Status'**
  String get rewriteLegacyStatus;

  /// No description provided for @rewriteLegacyTargetStatus.
  ///
  /// In zh, this message translates to:
  /// **'目标状态码'**
  String get rewriteLegacyTargetStatus;

  /// No description provided for @rewriteLegacyTargetUrl.
  ///
  /// In zh, this message translates to:
  /// **'目标 URL'**
  String get rewriteLegacyTargetUrl;

  /// No description provided for @rewriteLoadErrEx.
  ///
  /// In zh, this message translates to:
  /// **'读取重写规则异常：{err}'**
  String rewriteLoadErrEx(String err);

  /// No description provided for @rewriteLoadErrLock.
  ///
  /// In zh, this message translates to:
  /// **'无法从本地内核读取重写规则，已锁定写入以防覆盖已有规则。'**
  String get rewriteLoadErrLock;

  /// No description provided for @rewriteLoadFailTitle.
  ///
  /// In zh, this message translates to:
  /// **'加载重写规则失败'**
  String get rewriteLoadFailTitle;

  /// No description provided for @rewriteLocalFileLabel.
  ///
  /// In zh, this message translates to:
  /// **'本地文件路径（上传后自动填入）'**
  String get rewriteLocalFileLabel;

  /// No description provided for @rewriteMasterOff.
  ///
  /// In zh, this message translates to:
  /// **'重写已禁用'**
  String get rewriteMasterOff;

  /// No description provided for @rewriteMasterOffBanner.
  ///
  /// In zh, this message translates to:
  /// **'重写总开关已禁用，下方规则暂不生效（仍可编辑与启停）。'**
  String get rewriteMasterOffBanner;

  /// No description provided for @rewriteMasterOn.
  ///
  /// In zh, this message translates to:
  /// **'重写已启用'**
  String get rewriteMasterOn;

  /// No description provided for @rewriteMatchAdvBtn.
  ///
  /// In zh, this message translates to:
  /// **'高级表达式'**
  String get rewriteMatchAdvBtn;

  /// No description provided for @rewriteMatchCondLabel.
  ///
  /// In zh, this message translates to:
  /// **'匹配条件'**
  String get rewriteMatchCondLabel;

  /// No description provided for @rewriteMatchStdBtn.
  ///
  /// In zh, this message translates to:
  /// **'标准匹配'**
  String get rewriteMatchStdBtn;

  /// No description provided for @rewriteMatchTextRegex.
  ///
  /// In zh, this message translates to:
  /// **'匹配文本 / 正则'**
  String get rewriteMatchTextRegex;

  /// No description provided for @rewriteMenuBatchSelect.
  ///
  /// In zh, this message translates to:
  /// **'批量选择管理'**
  String get rewriteMenuBatchSelect;

  /// No description provided for @rewriteMenuExportAll.
  ///
  /// In zh, this message translates to:
  /// **'导出全部 (.config)'**
  String get rewriteMenuExportAll;

  /// No description provided for @rewriteMenuExportOne.
  ///
  /// In zh, this message translates to:
  /// **'导出此规则 (.config)'**
  String get rewriteMenuExportOne;

  /// No description provided for @rewriteMenuImport.
  ///
  /// In zh, this message translates to:
  /// **'导入规则 (.config)'**
  String get rewriteMenuImport;

  /// No description provided for @rewriteMenuReload.
  ///
  /// In zh, this message translates to:
  /// **'重新载入'**
  String get rewriteMenuReload;

  /// No description provided for @rewriteModBodyReplace.
  ///
  /// In zh, this message translates to:
  /// **'替换正文 {pat} -> {rep}{flags}'**
  String rewriteModBodyReplace(String pat, String rep, String flags);

  /// No description provided for @rewriteModFormJsonRemove.
  ///
  /// In zh, this message translates to:
  /// **'删除表单[{field}] JSON {key}'**
  String rewriteModFormJsonRemove(String field, String key);

  /// No description provided for @rewriteModFormJsonSet.
  ///
  /// In zh, this message translates to:
  /// **'表单[{field}] JSON {key} = {val}'**
  String rewriteModFormJsonSet(String field, String key, String val);

  /// No description provided for @rewriteModFormRemove.
  ///
  /// In zh, this message translates to:
  /// **'删除表单 {key}{suffix}'**
  String rewriteModFormRemove(String key, String suffix);

  /// No description provided for @rewriteModFormReplace.
  ///
  /// In zh, this message translates to:
  /// **'替换表单 {key}: {pat} -> {rep}{flags}'**
  String rewriteModFormReplace(
    String key,
    String pat,
    String rep,
    String flags,
  );

  /// No description provided for @rewriteModFormSet.
  ///
  /// In zh, this message translates to:
  /// **'表单 {key} = {val}'**
  String rewriteModFormSet(String key, String val);

  /// No description provided for @rewriteModHelperBtn.
  ///
  /// In zh, this message translates to:
  /// **'修改助手'**
  String get rewriteModHelperBtn;

  /// No description provided for @rewriteModJsonRemove.
  ///
  /// In zh, this message translates to:
  /// **'删除 JSON {key}'**
  String rewriteModJsonRemove(String key);

  /// No description provided for @rewriteModRemoveHeader.
  ///
  /// In zh, this message translates to:
  /// **'删除头部 {key}{suffix}'**
  String rewriteModRemoveHeader(String key, String suffix);

  /// No description provided for @rewriteModRemoveParam.
  ///
  /// In zh, this message translates to:
  /// **'删除参数 {key}{suffix}'**
  String rewriteModRemoveParam(String key, String suffix);

  /// No description provided for @rewriteModReplaceHeader.
  ///
  /// In zh, this message translates to:
  /// **'替换头部 {key}: {pat} -> {rep}{flags}'**
  String rewriteModReplaceHeader(
    String key,
    String pat,
    String rep,
    String flags,
  );

  /// No description provided for @rewriteModReplaceParam.
  ///
  /// In zh, this message translates to:
  /// **'替换参数 {prefix}{pat} -> {rep}{flags}'**
  String rewriteModReplaceParam(
    String prefix,
    String pat,
    String rep,
    String flags,
  );

  /// No description provided for @rewriteModScopeDisabledHint.
  ///
  /// In zh, this message translates to:
  /// **'此部位修改未启用，开启上方开关或点「修改助手」从抓包点选字段。'**
  String get rewriteModScopeDisabledHint;

  /// No description provided for @rewriteModSetHeader.
  ///
  /// In zh, this message translates to:
  /// **'设置头部 {key}: {val}'**
  String rewriteModSetHeader(String key, String val);

  /// No description provided for @rewriteModSetParam.
  ///
  /// In zh, this message translates to:
  /// **'设置参数 {key}={val}'**
  String rewriteModSetParam(String key, String val);

  /// No description provided for @rewriteMoveDownTip.
  ///
  /// In zh, this message translates to:
  /// **'下移'**
  String get rewriteMoveDownTip;

  /// No description provided for @rewriteMovedBackRoot.
  ///
  /// In zh, this message translates to:
  /// **'已移回根目录'**
  String get rewriteMovedBackRoot;

  /// No description provided for @rewriteNewMethod.
  ///
  /// In zh, this message translates to:
  /// **'新方法'**
  String get rewriteNewMethod;

  /// No description provided for @rewriteNewPath.
  ///
  /// In zh, this message translates to:
  /// **'新路径（可含查询串，留空保持）'**
  String get rewriteNewPath;

  /// No description provided for @rewriteNewRuleBtn.
  ///
  /// In zh, this message translates to:
  /// **'新建规则'**
  String get rewriteNewRuleBtn;

  /// No description provided for @rewriteNoFoldersHint.
  ///
  /// In zh, this message translates to:
  /// **'暂无文件夹，可在上方新建用于分组管理重写规则。'**
  String get rewriteNoFoldersHint;

  /// No description provided for @rewriteNoHeadersToCopy.
  ///
  /// In zh, this message translates to:
  /// **'当前没有可复制的头部'**
  String get rewriteNoHeadersToCopy;

  /// No description provided for @rewriteNoMatchQuery.
  ///
  /// In zh, this message translates to:
  /// **'没有匹配「{query}」的重写规则。'**
  String rewriteNoMatchQuery(String query);

  /// No description provided for @rewriteNoModItemsHint.
  ///
  /// In zh, this message translates to:
  /// **'暂无{scope}修改项，点击上方按钮添加。'**
  String rewriteNoModItemsHint(String scope);

  /// No description provided for @rewriteNotLoadedCancelled.
  ///
  /// In zh, this message translates to:
  /// **'重写配置尚未成功载入，已取消写回'**
  String get rewriteNotLoadedCancelled;

  /// No description provided for @rewriteNotLoadedRefresh.
  ///
  /// In zh, this message translates to:
  /// **'重写配置尚未成功载入，请先刷新后重试'**
  String get rewriteNotLoadedRefresh;

  /// No description provided for @rewriteNumHint.
  ///
  /// In zh, this message translates to:
  /// **'数字（如 100 或 9.9）'**
  String get rewriteNumHint;

  /// No description provided for @rewriteOuterFormHintFull.
  ///
  /// In zh, this message translates to:
  /// **'外层表单字段名（如 data / payload / devDetail）'**
  String get rewriteOuterFormHintFull;

  /// No description provided for @rewriteParamAllOpt.
  ///
  /// In zh, this message translates to:
  /// **'参数名（留空 = 替换整条查询串）'**
  String get rewriteParamAllOpt;

  /// No description provided for @rewriteParamEx.
  ///
  /// In zh, this message translates to:
  /// **'参数名（如 env）'**
  String get rewriteParamEx;

  /// No description provided for @rewritePartBody.
  ///
  /// In zh, this message translates to:
  /// **'{side}体'**
  String rewritePartBody(String side);

  /// No description provided for @rewritePartHeaders.
  ///
  /// In zh, this message translates to:
  /// **'{side}头'**
  String rewritePartHeaders(String side);

  /// No description provided for @rewritePartLine.
  ///
  /// In zh, this message translates to:
  /// **'{side}行'**
  String rewritePartLine(String side);

  /// No description provided for @rewritePaste.
  ///
  /// In zh, this message translates to:
  /// **'粘贴'**
  String get rewritePaste;

  /// No description provided for @rewritePastedHeaders.
  ///
  /// In zh, this message translates to:
  /// **'已粘贴 {count} 条头部'**
  String rewritePastedHeaders(int count);

  /// No description provided for @rewritePickFileBtn.
  ///
  /// In zh, this message translates to:
  /// **'选文件'**
  String get rewritePickFileBtn;

  /// No description provided for @rewritePickHttpStatus.
  ///
  /// In zh, this message translates to:
  /// **'选择 HTTP 状态码'**
  String get rewritePickHttpStatus;

  /// No description provided for @rewritePreserveHost.
  ///
  /// In zh, this message translates to:
  /// **'保留原始 Host 请求头 (preserveHost)'**
  String get rewritePreserveHost;

  /// No description provided for @rewriteRedirectExLabel.
  ///
  /// In zh, this message translates to:
  /// **'排除 URL（可选，支持 * 通配）'**
  String get rewriteRedirectExLabel;

  /// No description provided for @rewriteRedirectToLabel.
  ///
  /// In zh, this message translates to:
  /// **'重定向目标 URL（以 /* 结尾自动拼接子路径与参数）'**
  String get rewriteRedirectToLabel;

  /// No description provided for @rewriteRenameTitle.
  ///
  /// In zh, this message translates to:
  /// **'重命名规则'**
  String get rewriteRenameTitle;

  /// No description provided for @rewriteReplaceEmptyDel.
  ///
  /// In zh, this message translates to:
  /// **'替换为（留空=删除，正则支持 \$1 / \$0）'**
  String get rewriteReplaceEmptyDel;

  /// No description provided for @rewriteRespStatusRange.
  ///
  /// In zh, this message translates to:
  /// **'响应状态码 (100~599)'**
  String get rewriteRespStatusRange;

  /// No description provided for @rewriteRuleAdded.
  ///
  /// In zh, this message translates to:
  /// **'规则已添加'**
  String get rewriteRuleAdded;

  /// No description provided for @rewriteRuleSaved.
  ///
  /// In zh, this message translates to:
  /// **'规则已保存'**
  String get rewriteRuleSaved;

  /// No description provided for @rewriteSaveCfgFail.
  ///
  /// In zh, this message translates to:
  /// **'保存重写配置失败'**
  String get rewriteSaveCfgFail;

  /// No description provided for @rewriteSaveMasterFail.
  ///
  /// In zh, this message translates to:
  /// **'保存重写总开关失败'**
  String get rewriteSaveMasterFail;

  /// No description provided for @rewriteSaveRuleBtn.
  ///
  /// In zh, this message translates to:
  /// **'保存规则'**
  String get rewriteSaveRuleBtn;

  /// No description provided for @rewriteSaveRuleErr.
  ///
  /// In zh, this message translates to:
  /// **'保存重写规则失败：{err}'**
  String rewriteSaveRuleErr(String err);

  /// No description provided for @rewriteScopeHeader.
  ///
  /// In zh, this message translates to:
  /// **'头部'**
  String get rewriteScopeHeader;

  /// No description provided for @rewriteScopeQuery.
  ///
  /// In zh, this message translates to:
  /// **'参数'**
  String get rewriteScopeQuery;

  /// No description provided for @rewriteSearchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索规则名称 / URL / 过滤表达式 / 文件夹…'**
  String get rewriteSearchHint;

  /// No description provided for @rewriteSelectAllCurrent.
  ///
  /// In zh, this message translates to:
  /// **'全选当前列表'**
  String get rewriteSelectAllCurrent;

  /// No description provided for @rewriteSideBodyContentLabel.
  ///
  /// In zh, this message translates to:
  /// **'{side}体内容（留空 = 置空{side}体）'**
  String rewriteSideBodyContentLabel(String side);

  /// No description provided for @rewriteSideReq.
  ///
  /// In zh, this message translates to:
  /// **'请求'**
  String get rewriteSideReq;

  /// No description provided for @rewriteSideResp.
  ///
  /// In zh, this message translates to:
  /// **'响应'**
  String get rewriteSideResp;

  /// No description provided for @rewriteSumClearReqBody.
  ///
  /// In zh, this message translates to:
  /// **'置空请求体'**
  String get rewriteSumClearReqBody;

  /// No description provided for @rewriteSumClearRespBody.
  ///
  /// In zh, this message translates to:
  /// **'置空响应体'**
  String get rewriteSumClearRespBody;

  /// No description provided for @rewriteSumDynReqTpl.
  ///
  /// In zh, this message translates to:
  /// **'动态请求模板'**
  String get rewriteSumDynReqTpl;

  /// No description provided for @rewriteSumDynRespTpl.
  ///
  /// In zh, this message translates to:
  /// **'动态响应模板'**
  String get rewriteSumDynRespTpl;

  /// No description provided for @rewriteSumEmptyBody.
  ///
  /// In zh, this message translates to:
  /// **'空正文'**
  String get rewriteSumEmptyBody;

  /// No description provided for @rewriteSumEmptyRespBody.
  ///
  /// In zh, this message translates to:
  /// **'空响应体'**
  String get rewriteSumEmptyRespBody;

  /// No description provided for @rewriteSumExclude.
  ///
  /// In zh, this message translates to:
  /// **' (排除 {val})'**
  String rewriteSumExclude(String val);

  /// No description provided for @rewriteSumFileBody.
  ///
  /// In zh, this message translates to:
  /// **'文件正文'**
  String get rewriteSumFileBody;

  /// No description provided for @rewriteSumLegacyHeader.
  ///
  /// In zh, this message translates to:
  /// **'{side}头 {op} {name}{rest}'**
  String rewriteSumLegacyHeader(
    String side,
    String op,
    String name,
    String rest,
  );

  /// No description provided for @rewriteSumLegacyOverwriteBody.
  ///
  /// In zh, this message translates to:
  /// **'覆盖{side}体'**
  String rewriteSumLegacyOverwriteBody(String side);

  /// No description provided for @rewriteSumLegacyReplaceBody.
  ///
  /// In zh, this message translates to:
  /// **'替换{side}体 \"{match}\" → \"{rep}\"'**
  String rewriteSumLegacyReplaceBody(String side, String match, String rep);

  /// No description provided for @rewriteSumLegacyStatus.
  ///
  /// In zh, this message translates to:
  /// **'响应状态码 → {val}'**
  String rewriteSumLegacyStatus(String val);

  /// No description provided for @rewriteSumLegacyUrl.
  ///
  /// In zh, this message translates to:
  /// **'请求 URL → {val}'**
  String rewriteSumLegacyUrl(String val);

  /// No description provided for @rewriteSumLocalFile.
  ///
  /// In zh, this message translates to:
  /// **'本地文件'**
  String get rewriteSumLocalFile;

  /// No description provided for @rewriteSumModCount.
  ///
  /// In zh, this message translates to:
  /// **'{label} · {count} 项 · {preview}'**
  String rewriteSumModCount(String label, int count, String preview);

  /// No description provided for @rewriteSumModEmpty.
  ///
  /// In zh, this message translates to:
  /// **'{label} · 未启用有效操作'**
  String rewriteSumModEmpty(String label);

  /// No description provided for @rewriteSumNoEnabledParts.
  ///
  /// In zh, this message translates to:
  /// **'未启用项'**
  String get rewriteSumNoEnabledParts;

  /// No description provided for @rewriteSumPreserveHost.
  ///
  /// In zh, this message translates to:
  /// **' · 保留Host'**
  String get rewriteSumPreserveHost;

  /// No description provided for @rewriteSumRedirect.
  ///
  /// In zh, this message translates to:
  /// **'重定向 → {to}{ph}{ex}'**
  String rewriteSumRedirect(String to, String ph, String ex);

  /// No description provided for @rewriteSumReplaceReqWrap.
  ///
  /// In zh, this message translates to:
  /// **'替换请求({parts})'**
  String rewriteSumReplaceReqWrap(String parts);

  /// No description provided for @rewriteSumReplaceRespWrap.
  ///
  /// In zh, this message translates to:
  /// **'替换响应({parts})'**
  String rewriteSumReplaceRespWrap(String parts);

  /// No description provided for @rewriteSumReqBodyChars.
  ///
  /// In zh, this message translates to:
  /// **'请求体 {count} 字符'**
  String rewriteSumReqBodyChars(int count);

  /// No description provided for @rewriteSumReqHeadersClear.
  ///
  /// In zh, this message translates to:
  /// **'请求头 清空'**
  String get rewriteSumReqHeadersClear;

  /// No description provided for @rewriteSumReqHeadersCnt.
  ///
  /// In zh, this message translates to:
  /// **'请求头 {count} 条'**
  String rewriteSumReqHeadersCnt(int count);

  /// No description provided for @rewriteSumReqLine.
  ///
  /// In zh, this message translates to:
  /// **'请求行 {val}'**
  String rewriteSumReqLine(String val);

  /// No description provided for @rewriteSumRespBodyChars.
  ///
  /// In zh, this message translates to:
  /// **'响应体 {count} 字符'**
  String rewriteSumRespBodyChars(int count);

  /// No description provided for @rewriteSumRespHeadersClear.
  ///
  /// In zh, this message translates to:
  /// **'响应头 清空'**
  String get rewriteSumRespHeadersClear;

  /// No description provided for @rewriteSumRespHeadersCnt.
  ///
  /// In zh, this message translates to:
  /// **'响应头 {count} 条'**
  String rewriteSumRespHeadersCnt(int count);

  /// No description provided for @rewriteSumStatus.
  ///
  /// In zh, this message translates to:
  /// **'状态 {val}'**
  String rewriteSumStatus(String val);

  /// No description provided for @rewriteTargetFormReq.
  ///
  /// In zh, this message translates to:
  /// **'目标表单字段名（必填）'**
  String get rewriteTargetFormReq;

  /// No description provided for @rewriteTargetStrHint.
  ///
  /// In zh, this message translates to:
  /// **'目标字符串值'**
  String get rewriteTargetStrHint;

  /// No description provided for @rewriteTitle.
  ///
  /// In zh, this message translates to:
  /// **'重写规则'**
  String get rewriteTitle;

  /// No description provided for @rewriteToggledCount.
  ///
  /// In zh, this message translates to:
  /// **'已{state} {count} 条规则'**
  String rewriteToggledCount(String state, int count);

  /// No description provided for @rewriteTypeLegacyReq.
  ///
  /// In zh, this message translates to:
  /// **'请求(旧)'**
  String get rewriteTypeLegacyReq;

  /// No description provided for @rewriteTypeLegacyResp.
  ///
  /// In zh, this message translates to:
  /// **'响应(旧)'**
  String get rewriteTypeLegacyResp;

  /// No description provided for @rewriteTypeModifyReq.
  ///
  /// In zh, this message translates to:
  /// **'修改请求'**
  String get rewriteTypeModifyReq;

  /// No description provided for @rewriteTypeModifyResp.
  ///
  /// In zh, this message translates to:
  /// **'修改响应'**
  String get rewriteTypeModifyResp;

  /// No description provided for @rewriteTypeRedirect.
  ///
  /// In zh, this message translates to:
  /// **'重定向'**
  String get rewriteTypeRedirect;

  /// No description provided for @rewriteTypeReplaceReq.
  ///
  /// In zh, this message translates to:
  /// **'替换请求'**
  String get rewriteTypeReplaceReq;

  /// No description provided for @rewriteTypeReplaceResp.
  ///
  /// In zh, this message translates to:
  /// **'替换响应'**
  String get rewriteTypeReplaceResp;

  /// No description provided for @rewriteUrlMatchExpr.
  ///
  /// In zh, this message translates to:
  /// **'URL / 域名匹配表达式'**
  String get rewriteUrlMatchExpr;

  /// No description provided for @rewriteUrlQueryParams.
  ///
  /// In zh, this message translates to:
  /// **'URL 查询参数'**
  String get rewriteUrlQueryParams;

  /// No description provided for @rewriteValidJsonHint.
  ///
  /// In zh, this message translates to:
  /// **'合法 JSON（如 a: 1）'**
  String get rewriteValidJsonHint;

  /// No description provided for @rewriteVarHelperBtn.
  ///
  /// In zh, this message translates to:
  /// **'变量助手'**
  String get rewriteVarHelperBtn;

  /// No description provided for @rewriteWildcardHelp.
  ///
  /// In zh, this message translates to:
  /// **'启用通配符（* 任意字符，? 单字符）'**
  String get rewriteWildcardHelp;

  /// No description provided for @rewriteDynamicAssistAppendBodyBtn.
  ///
  /// In zh, this message translates to:
  /// **'追加到正文'**
  String get rewriteDynamicAssistAppendBodyBtn;

  /// No description provided for @rewriteDynamicAssistAppendedBody.
  ///
  /// In zh, this message translates to:
  /// **'已追加变量 {expr} 到正文'**
  String rewriteDynamicAssistAppendedBody(String expr);

  /// No description provided for @rewriteDynamicAssistAuto.
  ///
  /// In zh, this message translates to:
  /// **'自动'**
  String get rewriteDynamicAssistAuto;

  /// No description provided for @rewriteDynamicAssistFilterRecentHint.
  ///
  /// In zh, this message translates to:
  /// **'筛选最近抓包 URL / 方法…'**
  String get rewriteDynamicAssistFilterRecentHint;

  /// No description provided for @rewriteDynamicAssistLiveVal.
  ///
  /// In zh, this message translates to:
  /// **'实时取值：{val}'**
  String rewriteDynamicAssistLiveVal(String val);

  /// No description provided for @rewriteDynamicAssistLookupHint.
  ///
  /// In zh, this message translates to:
  /// **'输入请求中的单号、ID 或字段名…'**
  String get rewriteDynamicAssistLookupHint;

  /// No description provided for @rewriteDynamicAssistLookupLabel.
  ///
  /// In zh, this message translates to:
  /// **'按目标值 / 字段名反查变量'**
  String get rewriteDynamicAssistLookupLabel;

  /// No description provided for @rewriteDynamicAssistMatchContainsKey.
  ///
  /// In zh, this message translates to:
  /// **'字段包含'**
  String get rewriteDynamicAssistMatchContainsKey;

  /// No description provided for @rewriteDynamicAssistMatchContainsValue.
  ///
  /// In zh, this message translates to:
  /// **'值包含'**
  String get rewriteDynamicAssistMatchContainsValue;

  /// No description provided for @rewriteDynamicAssistMatchExactKey.
  ///
  /// In zh, this message translates to:
  /// **'字段名命中'**
  String get rewriteDynamicAssistMatchExactKey;

  /// No description provided for @rewriteDynamicAssistMatchExactValue.
  ///
  /// In zh, this message translates to:
  /// **'值精确命中'**
  String get rewriteDynamicAssistMatchExactValue;

  /// No description provided for @rewriteDynamicAssistMatchListItem.
  ///
  /// In zh, this message translates to:
  /// **'列表项命中'**
  String get rewriteDynamicAssistMatchListItem;

  /// No description provided for @rewriteDynamicAssistMatchRule.
  ///
  /// In zh, this message translates to:
  /// **'命中规则'**
  String get rewriteDynamicAssistMatchRule;

  /// No description provided for @rewriteDynamicAssistMatchesSec.
  ///
  /// In zh, this message translates to:
  /// **'反查命中（{count} 项，点击选中）'**
  String rewriteDynamicAssistMatchesSec(int count);

  /// No description provided for @rewriteDynamicAssistNeedTargetVal.
  ///
  /// In zh, this message translates to:
  /// **'请先在上方填写要替换的目标值，或选择带值的字段'**
  String get rewriteDynamicAssistNeedTargetVal;

  /// No description provided for @rewriteDynamicAssistNoRecentFlows.
  ///
  /// In zh, this message translates to:
  /// **'暂无最近抓包记录，可先发起一次请求或切换到「粘贴请求样本」。'**
  String get rewriteDynamicAssistNoRecentFlows;

  /// No description provided for @rewriteDynamicAssistOutputList.
  ///
  /// In zh, this message translates to:
  /// **'输出数组 | list'**
  String get rewriteDynamicAssistOutputList;

  /// No description provided for @rewriteDynamicAssistPasteLabel.
  ///
  /// In zh, this message translates to:
  /// **'粘贴原始请求（HTTP 报文 / JSON / Form / Query / Header）'**
  String get rewriteDynamicAssistPasteLabel;

  /// No description provided for @rewriteDynamicAssistPasteSample.
  ///
  /// In zh, this message translates to:
  /// **'粘贴请求样本'**
  String get rewriteDynamicAssistPasteSample;

  /// No description provided for @rewriteDynamicAssistPreviewFail.
  ///
  /// In zh, this message translates to:
  /// **'模板试算失败'**
  String get rewriteDynamicAssistPreviewFail;

  /// No description provided for @rewriteDynamicAssistPreviewOk.
  ///
  /// In zh, this message translates to:
  /// **'模板试算通过（同源内核渲染）'**
  String get rewriteDynamicAssistPreviewOk;

  /// No description provided for @rewriteDynamicAssistRecentCaptures.
  ///
  /// In zh, this message translates to:
  /// **'最近抓包'**
  String get rewriteDynamicAssistRecentCaptures;

  /// No description provided for @rewriteDynamicAssistRefreshFlowsTip.
  ///
  /// In zh, this message translates to:
  /// **'刷新抓包列表'**
  String get rewriteDynamicAssistRefreshFlowsTip;

  /// No description provided for @rewriteDynamicAssistRetryPreview.
  ///
  /// In zh, this message translates to:
  /// **'重新试算'**
  String get rewriteDynamicAssistRetryPreview;

  /// No description provided for @rewriteDynamicAssistSmartReplaceBtn.
  ///
  /// In zh, this message translates to:
  /// **'智能替换正文值'**
  String get rewriteDynamicAssistSmartReplaceBtn;

  /// No description provided for @rewriteDynamicAssistSmartReplaced.
  ///
  /// In zh, this message translates to:
  /// **'已智能替换正文中的 {count} 处内容'**
  String rewriteDynamicAssistSmartReplaced(int count);

  /// No description provided for @rewriteDynamicAssistSub.
  ///
  /// In zh, this message translates to:
  /// **'同源解析请求样本、反查变量路径并实时试算模板'**
  String get rewriteDynamicAssistSub;

  /// No description provided for @rewriteDynamicAssistTargetNotFound.
  ///
  /// In zh, this message translates to:
  /// **'正文中未找到匹配值「{target}」，可使用「追加到正文」或复制后手动粘贴'**
  String rewriteDynamicAssistTargetNotFound(String target);

  /// No description provided for @rewriteDynamicAssistTitleReq.
  ///
  /// In zh, this message translates to:
  /// **'动态请求 · 变量助手'**
  String get rewriteDynamicAssistTitleReq;

  /// No description provided for @rewriteDynamicAssistTitleResp.
  ///
  /// In zh, this message translates to:
  /// **'动态响应 · 变量助手'**
  String get rewriteDynamicAssistTitleResp;

  /// No description provided for @rewriteDynamicAssistVarsTreeSec.
  ///
  /// In zh, this message translates to:
  /// **'可用变量树（共 {count} 项，点击选用）'**
  String rewriteDynamicAssistVarsTreeSec(int count);

  /// No description provided for @rewriteModifyAssistActFormJsonRemove.
  ///
  /// In zh, this message translates to:
  /// **'表单内嵌 JSON 删除'**
  String get rewriteModifyAssistActFormJsonRemove;

  /// No description provided for @rewriteModifyAssistActFormJsonSet.
  ///
  /// In zh, this message translates to:
  /// **'表单内嵌 JSON 设置'**
  String get rewriteModifyAssistActFormJsonSet;

  /// No description provided for @rewriteModifyAssistActFormRemove.
  ///
  /// In zh, this message translates to:
  /// **'表单删除字段'**
  String get rewriteModifyAssistActFormRemove;

  /// No description provided for @rewriteModifyAssistActFormReplace.
  ///
  /// In zh, this message translates to:
  /// **'表单替换字段值'**
  String get rewriteModifyAssistActFormReplace;

  /// No description provided for @rewriteModifyAssistActFormSet.
  ///
  /// In zh, this message translates to:
  /// **'表单设置字段'**
  String get rewriteModifyAssistActFormSet;

  /// No description provided for @rewriteModifyAssistActJsonRemove.
  ///
  /// In zh, this message translates to:
  /// **'JSON 删除'**
  String get rewriteModifyAssistActJsonRemove;

  /// No description provided for @rewriteModifyAssistActJsonSet.
  ///
  /// In zh, this message translates to:
  /// **'JSON 设置值'**
  String get rewriteModifyAssistActJsonSet;

  /// No description provided for @rewriteModifyAssistActRemove.
  ///
  /// In zh, this message translates to:
  /// **'删除'**
  String get rewriteModifyAssistActRemove;

  /// No description provided for @rewriteModifyAssistActReplace.
  ///
  /// In zh, this message translates to:
  /// **'局部替换'**
  String get rewriteModifyAssistActReplace;

  /// No description provided for @rewriteModifyAssistActSet.
  ///
  /// In zh, this message translates to:
  /// **'设置'**
  String get rewriteModifyAssistActSet;

  /// No description provided for @rewriteModifyAssistActTextReplace.
  ///
  /// In zh, this message translates to:
  /// **'文本/正则替换'**
  String get rewriteModifyAssistActTextReplace;

  /// No description provided for @rewriteModifyAssistAddAndPreview.
  ///
  /// In zh, this message translates to:
  /// **'加入规则并试算'**
  String get rewriteModifyAssistAddAndPreview;

  /// No description provided for @rewriteModifyAssistAddedToRule.
  ///
  /// In zh, this message translates to:
  /// **'已添加到规则：{summary}'**
  String rewriteModifyAssistAddedToRule(String summary);

  /// No description provided for @rewriteModifyAssistAfterBody.
  ///
  /// In zh, this message translates to:
  /// **'修改后正文'**
  String get rewriteModifyAssistAfterBody;

  /// No description provided for @rewriteModifyAssistAfterFormFields.
  ///
  /// In zh, this message translates to:
  /// **'修改后表单字段 ({count})'**
  String rewriteModifyAssistAfterFormFields(int count);

  /// No description provided for @rewriteModifyAssistAfterHeaders.
  ///
  /// In zh, this message translates to:
  /// **'修改后头部'**
  String get rewriteModifyAssistAfterHeaders;

  /// No description provided for @rewriteModifyAssistApplyAllArray.
  ///
  /// In zh, this message translates to:
  /// **'应用到数组全部项 ({path})'**
  String rewriteModifyAssistApplyAllArray(String path);

  /// No description provided for @rewriteModifyAssistCreateMissing.
  ///
  /// In zh, this message translates to:
  /// **'字段不存在时自动新增 (createMissing)'**
  String get rewriteModifyAssistCreateMissing;

  /// No description provided for @rewriteModifyAssistEmptyBody.
  ///
  /// In zh, this message translates to:
  /// **'（正文为空）'**
  String get rewriteModifyAssistEmptyBody;

  /// No description provided for @rewriteModifyAssistEmptyFormFields.
  ///
  /// In zh, this message translates to:
  /// **'暂无匹配的表单字段'**
  String get rewriteModifyAssistEmptyFormFields;

  /// No description provided for @rewriteModifyAssistEmptyScopeItems.
  ///
  /// In zh, this message translates to:
  /// **'暂无可点选的{scope}项'**
  String rewriteModifyAssistEmptyScopeItems(String scope);

  /// No description provided for @rewriteModifyAssistExistingCount.
  ///
  /// In zh, this message translates to:
  /// **'当前规则已有 {count} 项'**
  String rewriteModifyAssistExistingCount(int count);

  /// No description provided for @rewriteModifyAssistFilterFieldHint.
  ///
  /// In zh, this message translates to:
  /// **'过滤字段名 / 路径 / 值…'**
  String get rewriteModifyAssistFilterFieldHint;

  /// No description provided for @rewriteModifyAssistLblAction.
  ///
  /// In zh, this message translates to:
  /// **'动作'**
  String get rewriteModifyAssistLblAction;

  /// No description provided for @rewriteModifyAssistLblFindRegex.
  ///
  /// In zh, this message translates to:
  /// **'查找内容 / 正则表达式'**
  String get rewriteModifyAssistLblFindRegex;

  /// No description provided for @rewriteModifyAssistLblFormField.
  ///
  /// In zh, this message translates to:
  /// **'表单字段名'**
  String get rewriteModifyAssistLblFormField;

  /// No description provided for @rewriteModifyAssistLblFormFieldReq.
  ///
  /// In zh, this message translates to:
  /// **'表单字段名（必填）'**
  String get rewriteModifyAssistLblFormFieldReq;

  /// No description provided for @rewriteModifyAssistLblFormJsonPath.
  ///
  /// In zh, this message translates to:
  /// **'表单内嵌 JSON 路径（如 user.isVip 或 list[*].flag）'**
  String get rewriteModifyAssistLblFormJsonPath;

  /// No description provided for @rewriteModifyAssistLblHeaderName.
  ///
  /// In zh, this message translates to:
  /// **'头部名'**
  String get rewriteModifyAssistLblHeaderName;

  /// No description provided for @rewriteModifyAssistLblHeaderReq.
  ///
  /// In zh, this message translates to:
  /// **'头部名（必填）'**
  String get rewriteModifyAssistLblHeaderReq;

  /// No description provided for @rewriteModifyAssistLblJsonPath.
  ///
  /// In zh, this message translates to:
  /// **'JSON 路径（如 data.user.isVip 或 data.list[*].status）'**
  String get rewriteModifyAssistLblJsonPath;

  /// No description provided for @rewriteModifyAssistLblNullFixed.
  ///
  /// In zh, this message translates to:
  /// **'固定为 null'**
  String get rewriteModifyAssistLblNullFixed;

  /// No description provided for @rewriteModifyAssistLblOuterForm.
  ///
  /// In zh, this message translates to:
  /// **'外层表单字段名（如 data / payload）'**
  String get rewriteModifyAssistLblOuterForm;

  /// No description provided for @rewriteModifyAssistLblParamName.
  ///
  /// In zh, this message translates to:
  /// **'参数名'**
  String get rewriteModifyAssistLblParamName;

  /// No description provided for @rewriteModifyAssistLblParamOpt.
  ///
  /// In zh, this message translates to:
  /// **'参数名（留空=整串）'**
  String get rewriteModifyAssistLblParamOpt;

  /// No description provided for @rewriteModifyAssistLblRemoveCond.
  ///
  /// In zh, this message translates to:
  /// **'条件值（留空 = 无条件删除）'**
  String get rewriteModifyAssistLblRemoveCond;

  /// No description provided for @rewriteModifyAssistLblReplaceWith.
  ///
  /// In zh, this message translates to:
  /// **'替换为（正则支持 \$1 / \$0）'**
  String get rewriteModifyAssistLblReplaceWith;

  /// No description provided for @rewriteModifyAssistLblScope.
  ///
  /// In zh, this message translates to:
  /// **'部位'**
  String get rewriteModifyAssistLblScope;

  /// No description provided for @rewriteModifyAssistLblSetValHint.
  ///
  /// In zh, this message translates to:
  /// **'目标值（存在即覆盖，不存在即新增）'**
  String get rewriteModifyAssistLblSetValHint;

  /// No description provided for @rewriteModifyAssistLblTargetVal.
  ///
  /// In zh, this message translates to:
  /// **'目标值'**
  String get rewriteModifyAssistLblTargetVal;

  /// No description provided for @rewriteModifyAssistLblValueType.
  ///
  /// In zh, this message translates to:
  /// **'值类型'**
  String get rewriteModifyAssistLblValueType;

  /// No description provided for @rewriteModifyAssistNeedFieldOrPath.
  ///
  /// In zh, this message translates to:
  /// **'请先选择或填写字段名 / JSON 路径'**
  String get rewriteModifyAssistNeedFieldOrPath;

  /// No description provided for @rewriteModifyAssistNeedOuterForm.
  ///
  /// In zh, this message translates to:
  /// **'请先填写外层表单字段名'**
  String get rewriteModifyAssistNeedOuterForm;

  /// No description provided for @rewriteModifyAssistNeedSearchText.
  ///
  /// In zh, this message translates to:
  /// **'请填写要查找的文本或正则'**
  String get rewriteModifyAssistNeedSearchText;

  /// No description provided for @rewriteModifyAssistNoRecentFlows.
  ///
  /// In zh, this message translates to:
  /// **'暂无最近抓包记录，可切换到「粘贴报文样本」直接粘贴 JSON/HTTP 报文。'**
  String get rewriteModifyAssistNoRecentFlows;

  /// No description provided for @rewriteModifyAssistPasteReqLabel.
  ///
  /// In zh, this message translates to:
  /// **'粘贴请求报文（HTTP / JSON / Query / Headers）'**
  String get rewriteModifyAssistPasteReqLabel;

  /// No description provided for @rewriteModifyAssistPasteRespLabel.
  ///
  /// In zh, this message translates to:
  /// **'粘贴响应报文（HTTP / JSON / Headers / 文本）'**
  String get rewriteModifyAssistPasteRespLabel;

  /// No description provided for @rewriteModifyAssistPreviewErrItem.
  ///
  /// In zh, this message translates to:
  /// **'{summary} — 错误：{err}'**
  String rewriteModifyAssistPreviewErrItem(String summary, String err);

  /// No description provided for @rewriteModifyAssistPreviewHit.
  ///
  /// In zh, this message translates to:
  /// **'同源试算命中（{count} 项生效）'**
  String rewriteModifyAssistPreviewHit(int count);

  /// No description provided for @rewriteModifyAssistPreviewNoChange.
  ///
  /// In zh, this message translates to:
  /// **'试算完成（当前样本无变化）'**
  String get rewriteModifyAssistPreviewNoChange;

  /// No description provided for @rewriteModifyAssistQueryChanges.
  ///
  /// In zh, this message translates to:
  /// **'Query 变更'**
  String get rewriteModifyAssistQueryChanges;

  /// No description provided for @rewriteModifyAssistQuickGenHeader.
  ///
  /// In zh, this message translates to:
  /// **'快捷生成修改项'**
  String get rewriteModifyAssistQuickGenHeader;

  /// No description provided for @rewriteModifyAssistRefreshPreview.
  ///
  /// In zh, this message translates to:
  /// **'刷新试算'**
  String get rewriteModifyAssistRefreshPreview;

  /// No description provided for @rewriteModifyAssistScopeParam.
  ///
  /// In zh, this message translates to:
  /// **'参数'**
  String get rewriteModifyAssistScopeParam;

  /// No description provided for @rewriteModifyAssistScopeReqBody.
  ///
  /// In zh, this message translates to:
  /// **'请求体'**
  String get rewriteModifyAssistScopeReqBody;

  /// No description provided for @rewriteModifyAssistScopeReqHeader.
  ///
  /// In zh, this message translates to:
  /// **'请求头'**
  String get rewriteModifyAssistScopeReqHeader;

  /// No description provided for @rewriteModifyAssistScopeRespBody.
  ///
  /// In zh, this message translates to:
  /// **'响应体'**
  String get rewriteModifyAssistScopeRespBody;

  /// No description provided for @rewriteModifyAssistScopeRespHeader.
  ///
  /// In zh, this message translates to:
  /// **'响应头'**
  String get rewriteModifyAssistScopeRespHeader;

  /// No description provided for @rewriteModifyAssistSub.
  ///
  /// In zh, this message translates to:
  /// **'点选抓包字段一键生成修改项，并用同源内核实时试算前后 Diff'**
  String get rewriteModifyAssistSub;

  /// No description provided for @rewriteModifyAssistTapToFill.
  ///
  /// In zh, this message translates to:
  /// **'点选字段填充上方'**
  String get rewriteModifyAssistTapToFill;

  /// No description provided for @rewriteModifyAssistTitleReq.
  ///
  /// In zh, this message translates to:
  /// **'修改请求 · 修改助手'**
  String get rewriteModifyAssistTitleReq;

  /// No description provided for @rewriteModifyAssistTitleResp.
  ///
  /// In zh, this message translates to:
  /// **'修改响应 · 修改助手'**
  String get rewriteModifyAssistTitleResp;

  /// No description provided for @rewriteModifyAssistTypeBool.
  ///
  /// In zh, this message translates to:
  /// **'布尔'**
  String get rewriteModifyAssistTypeBool;

  /// No description provided for @rewriteModifyAssistTypeNumber.
  ///
  /// In zh, this message translates to:
  /// **'数字'**
  String get rewriteModifyAssistTypeNumber;

  /// No description provided for @rewriteModifyAssistTypeString.
  ///
  /// In zh, this message translates to:
  /// **'字符串'**
  String get rewriteModifyAssistTypeString;

  /// No description provided for @settingsBannerAction.
  ///
  /// In zh, this message translates to:
  /// **'去配置'**
  String get settingsBannerAction;

  /// No description provided for @settingsBannerSub.
  ///
  /// In zh, this message translates to:
  /// **'建议开启以防息屏断连或漏收后台断点通知，点击立即前往配置'**
  String get settingsBannerSub;

  /// No description provided for @settingsItemAbout.
  ///
  /// In zh, this message translates to:
  /// **'关于 Qing 抓包工具'**
  String get settingsItemAbout;

  /// No description provided for @settingsItemAppFilter.
  ///
  /// In zh, this message translates to:
  /// **'分应用抓包过滤'**
  String get settingsItemAppFilter;

  /// No description provided for @settingsItemAppearance.
  ///
  /// In zh, this message translates to:
  /// **'外观与主题'**
  String get settingsItemAppearance;

  /// No description provided for @settingsItemCaptureProto.
  ///
  /// In zh, this message translates to:
  /// **'抓包与协议'**
  String get settingsItemCaptureProto;

  /// No description provided for @settingsItemDiag.
  ///
  /// In zh, this message translates to:
  /// **'内核状态与诊断'**
  String get settingsItemDiag;

  /// No description provided for @settingsItemHistoryStorage.
  ///
  /// In zh, this message translates to:
  /// **'历史记录与存储'**
  String get settingsItemHistoryStorage;

  /// No description provided for @settingsItemNetDns.
  ///
  /// In zh, this message translates to:
  /// **'网络与 DNS'**
  String get settingsItemNetDns;

  /// No description provided for @settingsItemShortcutsPerm.
  ///
  /// In zh, this message translates to:
  /// **'快捷方式与系统权限'**
  String get settingsItemShortcutsPerm;

  /// No description provided for @settingsItemUpstream.
  ///
  /// In zh, this message translates to:
  /// **'上游代理与预设'**
  String get settingsItemUpstream;

  /// No description provided for @settingsNewVersionBadge.
  ///
  /// In zh, this message translates to:
  /// **'新版本 {ver}'**
  String settingsNewVersionBadge(String ver);

  /// No description provided for @settingsPendingConfig.
  ///
  /// In zh, this message translates to:
  /// **'待配置'**
  String get settingsPendingConfig;

  /// No description provided for @settingsSecCaptureNet.
  ///
  /// In zh, this message translates to:
  /// **'抓包与网络'**
  String get settingsSecCaptureNet;

  /// No description provided for @settingsSecExpSys.
  ///
  /// In zh, this message translates to:
  /// **'体验与系统'**
  String get settingsSecExpSys;

  /// No description provided for @settingsSecStatusAbout.
  ///
  /// In zh, this message translates to:
  /// **'状态与关于'**
  String get settingsSecStatusAbout;

  /// No description provided for @settingsSubBlacklist.
  ///
  /// In zh, this message translates to:
  /// **'黑名单'**
  String get settingsSubBlacklist;

  /// No description provided for @settingsSubCoreNotStartedLocal.
  ///
  /// In zh, this message translates to:
  /// **'内核未启动 · 仅本地偏好可调'**
  String get settingsSubCoreNotStartedLocal;

  /// No description provided for @settingsSubCoreReadyProto.
  ///
  /// In zh, this message translates to:
  /// **'内核已就绪 · 点击配置 HTTPS 与协议选项'**
  String get settingsSubCoreReadyProto;

  /// No description provided for @settingsSubDiagDisk.
  ///
  /// In zh, this message translates to:
  /// **'已就绪 · 磁盘占用 {size}'**
  String settingsSubDiagDisk(String size);

  /// No description provided for @settingsSubDiagReady.
  ///
  /// In zh, this message translates to:
  /// **'已就绪 · 点击查看指标与复制诊断'**
  String get settingsSubDiagReady;

  /// No description provided for @settingsSubDiagStopped.
  ///
  /// In zh, this message translates to:
  /// **'未启动 · 查看运行状态与诊断信息'**
  String get settingsSubDiagStopped;

  /// No description provided for @settingsSubDiagTunActive.
  ///
  /// In zh, this message translates to:
  /// **'已就绪 · TUN 运行中（{count} 活跃）'**
  String settingsSubDiagTunActive(int count);

  /// No description provided for @settingsSubDnsSystem.
  ///
  /// In zh, this message translates to:
  /// **'DNS 跟随系统'**
  String get settingsSubDnsSystem;

  /// No description provided for @settingsSubFilterAll.
  ///
  /// In zh, this message translates to:
  /// **'当前：全部应用'**
  String get settingsSubFilterAll;

  /// No description provided for @settingsSubFilterCount.
  ///
  /// In zh, this message translates to:
  /// **'{mode}（{count} 个应用）'**
  String settingsSubFilterCount(String mode, int count);

  /// No description provided for @settingsSubHistoryDefault.
  ///
  /// In zh, this message translates to:
  /// **'保留策略 · 自定义目录 · 自动保存'**
  String get settingsSubHistoryDefault;

  /// No description provided for @settingsSubHistoryRetention.
  ///
  /// In zh, this message translates to:
  /// **'保留{label}{sizePart}'**
  String settingsSubHistoryRetention(String label, String sizePart);

  /// No description provided for @settingsSubHistorySize.
  ///
  /// In zh, this message translates to:
  /// **' · 占用 {size}'**
  String settingsSubHistorySize(String size);

  /// No description provided for @settingsSubHttpsOff.
  ///
  /// In zh, this message translates to:
  /// **'HTTPS 解密已关'**
  String get settingsSubHttpsOff;

  /// No description provided for @settingsSubHttpsOn.
  ///
  /// In zh, this message translates to:
  /// **'HTTPS 解密已开'**
  String get settingsSubHttpsOn;

  /// No description provided for @settingsSubIncognito.
  ///
  /// In zh, this message translates to:
  /// **'无痕'**
  String get settingsSubIncognito;

  /// No description provided for @settingsSubOverlayGranted.
  ///
  /// In zh, this message translates to:
  /// **'悬浮窗已授权'**
  String get settingsSubOverlayGranted;

  /// No description provided for @settingsSubOverlayOff.
  ///
  /// In zh, this message translates to:
  /// **'悬浮窗未开启'**
  String get settingsSubOverlayOff;

  /// No description provided for @settingsSubOverlayRunning.
  ///
  /// In zh, this message translates to:
  /// **'悬浮窗运行中'**
  String get settingsSubOverlayRunning;

  /// No description provided for @settingsSubPermBattery.
  ///
  /// In zh, this message translates to:
  /// **'后台防断连权限待配置'**
  String get settingsSubPermBattery;

  /// No description provided for @settingsSubPermBoth.
  ///
  /// In zh, this message translates to:
  /// **'后台防断连与通知权限待配置'**
  String get settingsSubPermBoth;

  /// No description provided for @settingsSubPermNotif.
  ///
  /// In zh, this message translates to:
  /// **'前台状态与断点通知未开启'**
  String get settingsSubPermNotif;

  /// No description provided for @settingsSubQuicAllow.
  ///
  /// In zh, this message translates to:
  /// **'QUIC 放行'**
  String get settingsSubQuicAllow;

  /// No description provided for @settingsSubQuicBlockOn.
  ///
  /// In zh, this message translates to:
  /// **'屏蔽 QUIC 已开'**
  String get settingsSubQuicBlockOn;

  /// No description provided for @settingsSubShortcutTile.
  ///
  /// In zh, this message translates to:
  /// **'快捷磁贴 · {overlay}'**
  String settingsSubShortcutTile(String overlay);

  /// No description provided for @settingsSubUpstreamDirect.
  ///
  /// In zh, this message translates to:
  /// **'当前直连 · 点击配置预设与分流'**
  String get settingsSubUpstreamDirect;

  /// No description provided for @settingsSubWhitelist.
  ///
  /// In zh, this message translates to:
  /// **'白名单'**
  String get settingsSubWhitelist;

  /// No description provided for @settingsTitle.
  ///
  /// In zh, this message translates to:
  /// **'设置'**
  String get settingsTitle;

  /// No description provided for @settingsVersionLabel.
  ///
  /// In zh, this message translates to:
  /// **'版本 {ver}'**
  String settingsVersionLabel(String ver);

  /// No description provided for @settingsVersionUpgradable.
  ///
  /// In zh, this message translates to:
  /// **'当前 {cur} · 可升级至 {next}'**
  String settingsVersionUpgradable(String cur, String next);

  /// No description provided for @sseCopiedAll.
  ///
  /// In zh, this message translates to:
  /// **'已复制全部 SSE 事件数据'**
  String get sseCopiedAll;

  /// No description provided for @sseCopiedEvent.
  ///
  /// In zh, this message translates to:
  /// **'已复制事件内容'**
  String get sseCopiedEvent;

  /// No description provided for @sseCopyAllBtn.
  ///
  /// In zh, this message translates to:
  /// **'复制全部'**
  String get sseCopyAllBtn;

  /// No description provided for @sseCopyEventTip.
  ///
  /// In zh, this message translates to:
  /// **'复制此事件'**
  String get sseCopyEventTip;

  /// No description provided for @sseEmptySub.
  ///
  /// In zh, this message translates to:
  /// **'服务端推送的 text/event-stream 事件将逐条解析展示。'**
  String get sseEmptySub;

  /// No description provided for @sseEmptyTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无 SSE 事件'**
  String get sseEmptyTitle;

  /// No description provided for @sseNoMatchTitle.
  ///
  /// In zh, this message translates to:
  /// **'没有匹配的 SSE 事件'**
  String get sseNoMatchTitle;

  /// No description provided for @sseSearchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索事件类型、ID 或 Data 内容…'**
  String get sseSearchHint;

  /// No description provided for @sseStateClosed.
  ///
  /// In zh, this message translates to:
  /// **'事件流已结束'**
  String get sseStateClosed;

  /// No description provided for @sseStateOpen.
  ///
  /// In zh, this message translates to:
  /// **'事件流接收中'**
  String get sseStateOpen;

  /// No description provided for @sseStatusSummary.
  ///
  /// In zh, this message translates to:
  /// **'{state} · 共 {total} 条事件'**
  String sseStatusSummary(String state, int total);

  /// No description provided for @sslProxyingAutoReject.
  ///
  /// In zh, this message translates to:
  /// **'TLS 拒认自动临时绕行'**
  String get sslProxyingAutoReject;

  /// No description provided for @sslProxyingAutoRejectSub.
  ///
  /// In zh, this message translates to:
  /// **'客户端因证书固定拒认 MITM 证书时自动绕过'**
  String get sslProxyingAutoRejectSub;

  /// No description provided for @sslProxyingBadgeExclude.
  ///
  /// In zh, this message translates to:
  /// **'排除绕行'**
  String get sslProxyingBadgeExclude;

  /// No description provided for @sslProxyingBadgeInclude.
  ///
  /// In zh, this message translates to:
  /// **'仅包含'**
  String get sslProxyingBadgeInclude;

  /// No description provided for @sslProxyingBypassClearFail.
  ///
  /// In zh, this message translates to:
  /// **'清空临时绕过表失败'**
  String get sslProxyingBypassClearFail;

  /// No description provided for @sslProxyingBypassCleared.
  ///
  /// In zh, this message translates to:
  /// **'已清空临时绕过表'**
  String get sslProxyingBypassCleared;

  /// No description provided for @sslProxyingBypassEmptySub.
  ///
  /// In zh, this message translates to:
  /// **'开启「TLS 拒认自动临时绕行」后，触发证书固定的域名会实时出现在这里。'**
  String get sslProxyingBypassEmptySub;

  /// No description provided for @sslProxyingBypassEmptyTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无自动绕过域名'**
  String get sslProxyingBypassEmptyTitle;

  /// No description provided for @sslProxyingBypassMeta.
  ///
  /// In zh, this message translates to:
  /// **'{reason} · 命中 {hits} 次 · 绕过 {bypasses} 次'**
  String sslProxyingBypassMeta(String reason, int hits, int bypasses);

  /// No description provided for @sslProxyingClearAllBypassBtn.
  ///
  /// In zh, this message translates to:
  /// **'清空全部临时绕过'**
  String get sslProxyingClearAllBypassBtn;

  /// No description provided for @sslProxyingClearBypassMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定清空全部 {count} 条临时绕过域名吗？'**
  String sslProxyingClearBypassMsg(int count);

  /// No description provided for @sslProxyingClearBypassTitle.
  ///
  /// In zh, this message translates to:
  /// **'清空临时绕过表'**
  String get sslProxyingClearBypassTitle;

  /// No description provided for @sslProxyingDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除策略「{name}」吗？'**
  String sslProxyingDeleteMsg(String name);

  /// No description provided for @sslProxyingDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除 SSL 策略'**
  String get sslProxyingDeleteTitle;

  /// No description provided for @sslProxyingDomainRules.
  ///
  /// In zh, this message translates to:
  /// **'域名规则（每行一条）'**
  String get sslProxyingDomainRules;

  /// No description provided for @sslProxyingEditPolicy.
  ///
  /// In zh, this message translates to:
  /// **'编辑 SSL 代理策略'**
  String get sslProxyingEditPolicy;

  /// No description provided for @sslProxyingErrNeedName.
  ///
  /// In zh, this message translates to:
  /// **'请填写策略名称'**
  String get sslProxyingErrNeedName;

  /// No description provided for @sslProxyingErrNeedRule.
  ///
  /// In zh, this message translates to:
  /// **'请至少填写一条域名规则'**
  String get sslProxyingErrNeedRule;

  /// No description provided for @sslProxyingInternalReadonly.
  ///
  /// In zh, this message translates to:
  /// **'内置只读策略'**
  String get sslProxyingInternalReadonly;

  /// No description provided for @sslProxyingLoadErrLock.
  ///
  /// In zh, this message translates to:
  /// **'无法读取 SSL 代理策略，已锁定写入以防覆盖旧配置。'**
  String get sslProxyingLoadErrLock;

  /// No description provided for @sslProxyingLoadFail.
  ///
  /// In zh, this message translates to:
  /// **'加载失败'**
  String get sslProxyingLoadFail;

  /// No description provided for @sslProxyingMenuPromote.
  ///
  /// In zh, this message translates to:
  /// **'转为永久排除规则'**
  String get sslProxyingMenuPromote;

  /// No description provided for @sslProxyingMenuRemoveBypass.
  ///
  /// In zh, this message translates to:
  /// **'移除（恢复解密）'**
  String get sslProxyingMenuRemoveBypass;

  /// No description provided for @sslProxyingModeExclude.
  ///
  /// In zh, this message translates to:
  /// **'排除（命中绕行）'**
  String get sslProxyingModeExclude;

  /// No description provided for @sslProxyingModeInclude.
  ///
  /// In zh, this message translates to:
  /// **'包含（仅命中解密）'**
  String get sslProxyingModeInclude;

  /// No description provided for @sslProxyingNewPolicy.
  ///
  /// In zh, this message translates to:
  /// **'新建 SSL 代理策略'**
  String get sslProxyingNewPolicy;

  /// No description provided for @sslProxyingNewPolicyBtn.
  ///
  /// In zh, this message translates to:
  /// **'新建策略'**
  String get sslProxyingNewPolicyBtn;

  /// No description provided for @sslProxyingPolicyName.
  ///
  /// In zh, this message translates to:
  /// **'策略名称'**
  String get sslProxyingPolicyName;

  /// No description provided for @sslProxyingPolicySub.
  ///
  /// In zh, this message translates to:
  /// **'支持通配符 *.example.com 与 IP'**
  String get sslProxyingPolicySub;

  /// No description provided for @sslProxyingPromoteWild.
  ///
  /// In zh, this message translates to:
  /// **'同父域多子域联动绕行 (*.parent)'**
  String get sslProxyingPromoteWild;

  /// No description provided for @sslProxyingPromoteWildSub.
  ///
  /// In zh, this message translates to:
  /// **'多子域同时被拒认时晋升父域通配绕行'**
  String get sslProxyingPromoteWildSub;

  /// No description provided for @sslProxyingPromotedOk.
  ///
  /// In zh, this message translates to:
  /// **'已晋升为永久排除规则'**
  String get sslProxyingPromotedOk;

  /// No description provided for @sslProxyingRulesPreview.
  ///
  /// In zh, this message translates to:
  /// **'{count} 条规则：{preview}'**
  String sslProxyingRulesPreview(int count, String preview);

  /// No description provided for @sslProxyingSaveErr.
  ///
  /// In zh, this message translates to:
  /// **'保存 SSL 策略失败：{err}'**
  String sslProxyingSaveErr(String err);

  /// No description provided for @sslProxyingSavePolicyBtn.
  ///
  /// In zh, this message translates to:
  /// **'保存策略'**
  String get sslProxyingSavePolicyBtn;

  /// No description provided for @sslProxyingSavedPolicyNamed.
  ///
  /// In zh, this message translates to:
  /// **'已保存 SSL 策略「{name}」'**
  String sslProxyingSavedPolicyNamed(String name);

  /// No description provided for @sslProxyingSecProfiles.
  ///
  /// In zh, this message translates to:
  /// **'域名策略配置 ({count})'**
  String sslProxyingSecProfiles(int count);

  /// No description provided for @sslProxyingSilentBypass.
  ///
  /// In zh, this message translates to:
  /// **'静默绕行（绕行流量不进列表）'**
  String get sslProxyingSilentBypass;

  /// No description provided for @sslProxyingSilentDrop.
  ///
  /// In zh, this message translates to:
  /// **'静默断连检测（疑似 Pinning）'**
  String get sslProxyingSilentDrop;

  /// No description provided for @sslProxyingSilentDropSub.
  ///
  /// In zh, this message translates to:
  /// **'短窗内多次握手后立即断连时触发临时绕行'**
  String get sslProxyingSilentDropSub;

  /// No description provided for @sslProxyingTabBypassCount.
  ///
  /// In zh, this message translates to:
  /// **'自动绕过 ({count})'**
  String sslProxyingTabBypassCount(int count);

  /// No description provided for @sslProxyingTabPolicy.
  ///
  /// In zh, this message translates to:
  /// **'代理策略'**
  String get sslProxyingTabPolicy;

  /// No description provided for @sslProxyingTitle.
  ///
  /// In zh, this message translates to:
  /// **'SSL 代理与自动绕过'**
  String get sslProxyingTitle;

  /// No description provided for @tcpEmptySub.
  ///
  /// In zh, this message translates to:
  /// **'未捕获到原始 TCP 数据分段。'**
  String get tcpEmptySub;

  /// No description provided for @tcpEmptyTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无 TCP 消息流'**
  String get tcpEmptyTitle;

  /// No description provided for @tcpNoSegSub.
  ///
  /// In zh, this message translates to:
  /// **'会话尚未传输数据。'**
  String get tcpNoSegSub;

  /// No description provided for @tcpNoSegTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无 TCP 分段消息'**
  String get tcpNoSegTitle;

  /// No description provided for @tcpSniffedProto.
  ///
  /// In zh, this message translates to:
  /// **'嗅探协议: {proto}'**
  String tcpSniffedProto(String proto);

  /// No description provided for @throttleActiveBadge.
  ///
  /// In zh, this message translates to:
  /// **'生效中'**
  String get throttleActiveBadge;

  /// No description provided for @throttleBatchDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除已选中的 {count} 条限速方案吗？此操作无法撤销。'**
  String throttleBatchDeleteMsg(int count);

  /// No description provided for @throttleBatchDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'批量删除限速方案'**
  String get throttleBatchDeleteTitle;

  /// No description provided for @throttleCopiedNamed.
  ///
  /// In zh, this message translates to:
  /// **'已复制副本「{name}」'**
  String throttleCopiedNamed(String name);

  /// No description provided for @throttleCopySuffix.
  ///
  /// In zh, this message translates to:
  /// **' 副本'**
  String get throttleCopySuffix;

  /// No description provided for @throttleDefaultNamePrefix.
  ///
  /// In zh, this message translates to:
  /// **'限速 {host}'**
  String throttleDefaultNamePrefix(String host);

  /// No description provided for @throttleDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除限速方案「{title}」吗？此操作无法撤销。'**
  String throttleDeleteMsg(String title);

  /// No description provided for @throttleDeleteSelected.
  ///
  /// In zh, this message translates to:
  /// **'删除所选'**
  String get throttleDeleteSelected;

  /// No description provided for @throttleDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除限速方案'**
  String get throttleDeleteTitle;

  /// No description provided for @throttleDeletedCount.
  ///
  /// In zh, this message translates to:
  /// **'已删除 {count} 条限速方案'**
  String throttleDeletedCount(int count);

  /// No description provided for @throttleDownBandLat.
  ///
  /// In zh, this message translates to:
  /// **'下行带宽与延迟'**
  String get throttleDownBandLat;

  /// No description provided for @throttleEditorEditTitle.
  ///
  /// In zh, this message translates to:
  /// **'编辑网速限制方案'**
  String get throttleEditorEditTitle;

  /// No description provided for @throttleEditorModeLabel.
  ///
  /// In zh, this message translates to:
  /// **'限速模式'**
  String get throttleEditorModeLabel;

  /// No description provided for @throttleEditorNameHint.
  ///
  /// In zh, this message translates to:
  /// **'例：弱网测试 / 支付接口最小耗时 2 秒'**
  String get throttleEditorNameHint;

  /// No description provided for @throttleEditorNewTitle.
  ///
  /// In zh, this message translates to:
  /// **'新建网速限制方案'**
  String get throttleEditorNewTitle;

  /// No description provided for @throttleEmptySub.
  ///
  /// In zh, this message translates to:
  /// **'可点上方内置弱网预设一键启用，或点右下角「新建限速」自定义带宽/丢包/延迟放行与最小耗时。'**
  String get throttleEmptySub;

  /// No description provided for @throttleEmptyTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无限速方案'**
  String get throttleEmptyTitle;

  /// No description provided for @throttleErrNeedBothHostPath.
  ///
  /// In zh, this message translates to:
  /// **'域名+路径组合模式请同时填写域名与路径'**
  String get throttleErrNeedBothHostPath;

  /// No description provided for @throttleErrNeedDelay.
  ///
  /// In zh, this message translates to:
  /// **'延迟放行模式请至少填写一个大于 0 的毫秒数'**
  String get throttleErrNeedDelay;

  /// No description provided for @throttleErrNeedHost.
  ///
  /// In zh, this message translates to:
  /// **'请填写域名匹配（支持 * 通配符，* 表示全部）'**
  String get throttleErrNeedHost;

  /// No description provided for @throttleErrNeedMinDur.
  ///
  /// In zh, this message translates to:
  /// **'最小耗时模式请填写大于 0 的毫秒数'**
  String get throttleErrNeedMinDur;

  /// No description provided for @throttleErrNeedPath.
  ///
  /// In zh, this message translates to:
  /// **'请填写路径匹配表达式（例：/api/*）'**
  String get throttleErrNeedPath;

  /// No description provided for @throttleExportFail.
  ///
  /// In zh, this message translates to:
  /// **'导出限速规则失败'**
  String get throttleExportFail;

  /// No description provided for @throttleExportedShare.
  ///
  /// In zh, this message translates to:
  /// **'已导出限速配置并调用系统分享'**
  String get throttleExportedShare;

  /// No description provided for @throttleGlobalPresetName.
  ///
  /// In zh, this message translates to:
  /// **'全局 · {name}'**
  String throttleGlobalPresetName(String name);

  /// No description provided for @throttleHostMatchLabel.
  ///
  /// In zh, this message translates to:
  /// **'域名匹配（支持 * ? 通配符，* 表示全部）'**
  String get throttleHostMatchLabel;

  /// No description provided for @throttleImportedCount.
  ///
  /// In zh, this message translates to:
  /// **'已导入 {count} 条限速方案'**
  String throttleImportedCount(String count);

  /// No description provided for @throttleLblLatMs.
  ///
  /// In zh, this message translates to:
  /// **'延迟 ms'**
  String get throttleLblLatMs;

  /// No description provided for @throttleLblLossPct.
  ///
  /// In zh, this message translates to:
  /// **'请求丢包率 (0~100%)'**
  String get throttleLblLossPct;

  /// No description provided for @throttleLblMaxFloorMs.
  ///
  /// In zh, this message translates to:
  /// **'最大下限 (ms)'**
  String get throttleLblMaxFloorMs;

  /// No description provided for @throttleLblMaxKbps.
  ///
  /// In zh, this message translates to:
  /// **'最大 kbps'**
  String get throttleLblMaxKbps;

  /// No description provided for @throttleLblMaxMs.
  ///
  /// In zh, this message translates to:
  /// **'最大 (ms)'**
  String get throttleLblMaxMs;

  /// No description provided for @throttleLblMinFloorMs.
  ///
  /// In zh, this message translates to:
  /// **'最小下限 (ms)'**
  String get throttleLblMinFloorMs;

  /// No description provided for @throttleLblMinKbps.
  ///
  /// In zh, this message translates to:
  /// **'最小 kbps'**
  String get throttleLblMinKbps;

  /// No description provided for @throttleLblMinMs.
  ///
  /// In zh, this message translates to:
  /// **'最小 (ms)'**
  String get throttleLblMinMs;

  /// No description provided for @throttleLoadErrEx.
  ///
  /// In zh, this message translates to:
  /// **'读取限速配置异常：{err}'**
  String throttleLoadErrEx(String err);

  /// No description provided for @throttleLoadErrLock.
  ///
  /// In zh, this message translates to:
  /// **'无法从本地内核读取限速配置，已锁定写入以防覆盖原有规则。'**
  String get throttleLoadErrLock;

  /// No description provided for @throttleLoadFailSub.
  ///
  /// In zh, this message translates to:
  /// **'请确认本地抓包内核运行正常后重试。'**
  String get throttleLoadFailSub;

  /// No description provided for @throttleLoadFailTitle.
  ///
  /// In zh, this message translates to:
  /// **'加载限速配置失败'**
  String get throttleLoadFailTitle;

  /// No description provided for @throttleLossSuffix.
  ///
  /// In zh, this message translates to:
  /// **' · 丢包 {pct}%'**
  String throttleLossSuffix(String pct);

  /// No description provided for @throttleMatchByHost.
  ///
  /// In zh, this message translates to:
  /// **'按域名'**
  String get throttleMatchByHost;

  /// No description provided for @throttleMatchByPath.
  ///
  /// In zh, this message translates to:
  /// **'按路径'**
  String get throttleMatchByPath;

  /// No description provided for @throttleMatchHostPath.
  ///
  /// In zh, this message translates to:
  /// **'域名 + 路径'**
  String get throttleMatchHostPath;

  /// No description provided for @throttleMenuBatchDelete.
  ///
  /// In zh, this message translates to:
  /// **'多选批量删除'**
  String get throttleMenuBatchDelete;

  /// No description provided for @throttleMenuDeleteProfile.
  ///
  /// In zh, this message translates to:
  /// **'删除方案'**
  String get throttleMenuDeleteProfile;

  /// No description provided for @throttleMenuDuplicate.
  ///
  /// In zh, this message translates to:
  /// **'复制副本'**
  String get throttleMenuDuplicate;

  /// No description provided for @throttleMenuEditProfile.
  ///
  /// In zh, this message translates to:
  /// **'编辑方案'**
  String get throttleMenuEditProfile;

  /// No description provided for @throttleMenuExport.
  ///
  /// In zh, this message translates to:
  /// **'导出限速配置'**
  String get throttleMenuExport;

  /// No description provided for @throttleMenuImport.
  ///
  /// In zh, this message translates to:
  /// **'导入限速配置'**
  String get throttleMenuImport;

  /// No description provided for @throttleMenuOfflineDrop.
  ///
  /// In zh, this message translates to:
  /// **'一键离线（立即断开）'**
  String get throttleMenuOfflineDrop;

  /// No description provided for @throttleMenuOfflineHang.
  ///
  /// In zh, this message translates to:
  /// **'一键离线（挂起无响应）'**
  String get throttleMenuOfflineHang;

  /// No description provided for @throttleMenuSetActive.
  ///
  /// In zh, this message translates to:
  /// **'设为生效并开启'**
  String get throttleMenuSetActive;

  /// No description provided for @throttleMenuSort.
  ///
  /// In zh, this message translates to:
  /// **'拖拽排序'**
  String get throttleMenuSort;

  /// No description provided for @throttleMinDurRange.
  ///
  /// In zh, this message translates to:
  /// **'请求最小总耗时区间 (ms)'**
  String get throttleMinDurRange;

  /// No description provided for @throttleModeCustomDesc.
  ///
  /// In zh, this message translates to:
  /// **'自定义带宽 / 延迟 / 丢包'**
  String get throttleModeCustomDesc;

  /// No description provided for @throttleModeDelayDesc.
  ///
  /// In zh, this message translates to:
  /// **'延迟放行（请求前/响应前额外等待）'**
  String get throttleModeDelayDesc;

  /// No description provided for @throttleModeMinDurDesc.
  ///
  /// In zh, this message translates to:
  /// **'最小耗时（不足下限时补齐等待）'**
  String get throttleModeMinDurDesc;

  /// No description provided for @throttleNoMatchSub.
  ///
  /// In zh, this message translates to:
  /// **'可尝试清空搜索词查看全部方案。'**
  String get throttleNoMatchSub;

  /// No description provided for @throttleNoMatchTitle.
  ///
  /// In zh, this message translates to:
  /// **'没有匹配的限速方案'**
  String get throttleNoMatchTitle;

  /// No description provided for @throttleOfflineDropName.
  ///
  /// In zh, this message translates to:
  /// **'离线（断开）'**
  String get throttleOfflineDropName;

  /// No description provided for @throttleOfflineHangName.
  ///
  /// In zh, this message translates to:
  /// **'离线（无响应）'**
  String get throttleOfflineHangName;

  /// No description provided for @throttlePathMatchLabel.
  ///
  /// In zh, this message translates to:
  /// **'路径匹配（不含查询串，例 /api/v1/*）'**
  String get throttlePathMatchLabel;

  /// No description provided for @throttlePathWildcard.
  ///
  /// In zh, this message translates to:
  /// **'路径启用通配符（* / ?）'**
  String get throttlePathWildcard;

  /// No description provided for @throttlePresetEnabled.
  ///
  /// In zh, this message translates to:
  /// **'已立即切换并启用「{name}」弱网预设'**
  String throttlePresetEnabled(String name);

  /// No description provided for @throttlePresetsSecTitle.
  ///
  /// In zh, this message translates to:
  /// **'内置弱网预设（点选立即全局生效）'**
  String get throttlePresetsSecTitle;

  /// No description provided for @throttleProfileNameLabel.
  ///
  /// In zh, this message translates to:
  /// **'方案名称'**
  String get throttleProfileNameLabel;

  /// No description provided for @throttleRenameTitle.
  ///
  /// In zh, this message translates to:
  /// **'重命名限速方案'**
  String get throttleRenameTitle;

  /// No description provided for @throttleReqDelayRange.
  ///
  /// In zh, this message translates to:
  /// **'请求前延迟区间 (ms)'**
  String get throttleReqDelayRange;

  /// No description provided for @throttleRespDelayRange.
  ///
  /// In zh, this message translates to:
  /// **'响应前延迟区间 (ms)'**
  String get throttleRespDelayRange;

  /// No description provided for @throttleSaveBlocked.
  ///
  /// In zh, this message translates to:
  /// **'限速配置尚未成功载入，已禁止写回以防覆盖旧规则'**
  String get throttleSaveBlocked;

  /// No description provided for @throttleSaveErr.
  ///
  /// In zh, this message translates to:
  /// **'保存限速配置失败：{err}'**
  String throttleSaveErr(String err);

  /// No description provided for @throttleSaveProfileBtn.
  ///
  /// In zh, this message translates to:
  /// **'保存限速方案'**
  String get throttleSaveProfileBtn;

  /// No description provided for @throttleScopeHost.
  ///
  /// In zh, this message translates to:
  /// **'域名：{host}'**
  String throttleScopeHost(String host);

  /// No description provided for @throttleScopeHostPath.
  ///
  /// In zh, this message translates to:
  /// **'域名：{host} · 路径：{path}'**
  String throttleScopeHostPath(String host, String path);

  /// No description provided for @throttleScopePath.
  ///
  /// In zh, this message translates to:
  /// **'路径：{path}'**
  String throttleScopePath(String path);

  /// No description provided for @throttleSearchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索限速方案名称、域名、路径或模式…'**
  String get throttleSearchHint;

  /// No description provided for @throttleSelectedCount.
  ///
  /// In zh, this message translates to:
  /// **'已选 {count} 条方案'**
  String throttleSelectedCount(int count);

  /// No description provided for @throttleSortTitle.
  ///
  /// In zh, this message translates to:
  /// **'拖拽调整限速方案顺序'**
  String get throttleSortTitle;

  /// No description provided for @throttleSumCustom.
  ///
  /// In zh, this message translates to:
  /// **'自定义 · 上 {up}({upLat}ms) / 下 {down}({downLat}ms){loss}'**
  String throttleSumCustom(
    String up,
    int upLat,
    String down,
    int downLat,
    String loss,
  );

  /// No description provided for @throttleSumDelay.
  ///
  /// In zh, this message translates to:
  /// **'延迟放行 · 请求 {req} / 响应 {resp}'**
  String throttleSumDelay(String req, String resp);

  /// No description provided for @throttleSumMinDur.
  ///
  /// In zh, this message translates to:
  /// **'最小耗时 · ≥ {val}'**
  String throttleSumMinDur(String val);

  /// No description provided for @throttleSumPreset.
  ///
  /// In zh, this message translates to:
  /// **'{name} · 下行 {down}kbps · 延迟 {lat}ms{loss}'**
  String throttleSumPreset(String name, int down, int lat, String loss);

  /// No description provided for @throttleTitle.
  ///
  /// In zh, this message translates to:
  /// **'网速限制 / 弱网模拟'**
  String get throttleTitle;

  /// No description provided for @throttleUnsupportedFmt.
  ///
  /// In zh, this message translates to:
  /// **'格式不支持'**
  String get throttleUnsupportedFmt;

  /// No description provided for @throttleUpBandLat.
  ///
  /// In zh, this message translates to:
  /// **'上行带宽与延迟'**
  String get throttleUpBandLat;

  /// No description provided for @timeDaysAgo.
  ///
  /// In zh, this message translates to:
  /// **'{n} 天前'**
  String timeDaysAgo(int n);

  /// No description provided for @timeHoursAgo.
  ///
  /// In zh, this message translates to:
  /// **'{n} 小时前'**
  String timeHoursAgo(int n);

  /// No description provided for @timeJustNow.
  ///
  /// In zh, this message translates to:
  /// **'刚刚'**
  String get timeJustNow;

  /// No description provided for @timeMinutesAgo.
  ///
  /// In zh, this message translates to:
  /// **'{n} 分钟前'**
  String timeMinutesAgo(int n);

  /// No description provided for @timeNeverChecked.
  ///
  /// In zh, this message translates to:
  /// **'尚未检查'**
  String get timeNeverChecked;

  /// No description provided for @toolsBpPendingBanner.
  ///
  /// In zh, this message translates to:
  /// **'有 {count} 条断点正在挂起等待处理'**
  String toolsBpPendingBanner(int count);

  /// No description provided for @toolsBpPendingBannerSub.
  ///
  /// In zh, this message translates to:
  /// **'点击立即进入断点执行器编辑、放行或中止'**
  String get toolsBpPendingBannerSub;

  /// No description provided for @toolsBpReadFail.
  ///
  /// In zh, this message translates to:
  /// **'读取断点配置失败，已取消开关修改（防止覆盖既有规则）'**
  String get toolsBpReadFail;

  /// No description provided for @toolsBpSaveToggleFail.
  ///
  /// In zh, this message translates to:
  /// **'保存断点开关失败：{err}'**
  String toolsBpSaveToggleFail(String err);

  /// No description provided for @toolsBpSubIdle.
  ///
  /// In zh, this message translates to:
  /// **'已配置 {count} 条 · 支持实时挂起编辑与放行/中止'**
  String toolsBpSubIdle(int count);

  /// No description provided for @toolsBpSubPending.
  ///
  /// In zh, this message translates to:
  /// **'挂起中 {pending} 条 · 共 {total} 条规则'**
  String toolsBpSubPending(int pending, int total);

  /// No description provided for @toolsCollabBannerAnon.
  ///
  /// In zh, this message translates to:
  /// **'协同模式 · 由桌面端统一控制'**
  String get toolsCollabBannerAnon;

  /// No description provided for @toolsCollabBannerDesc.
  ///
  /// In zh, this message translates to:
  /// **'协同模式下，重写、断点、网关、网速限制全部走桌面端设置，手机端对应项已置灰禁用。'**
  String get toolsCollabBannerDesc;

  /// No description provided for @toolsCollabBannerNamed.
  ///
  /// In zh, this message translates to:
  /// **'协同模式 · 由桌面端「{name}」控制'**
  String toolsCollabBannerNamed(String name);

  /// No description provided for @toolsComposerSub.
  ///
  /// In zh, this message translates to:
  /// **'手动构造或编辑请求，经内嵌代理发送并即时查看响应'**
  String get toolsComposerSub;

  /// No description provided for @toolsDesktopControlled.
  ///
  /// In zh, this message translates to:
  /// **'协同模式下由桌面端统一控制'**
  String get toolsDesktopControlled;

  /// No description provided for @toolsFetchRulesFail.
  ///
  /// In zh, this message translates to:
  /// **'无法连接桌面端拉取规则，请确认电脑端 qing 已启动'**
  String get toolsFetchRulesFail;

  /// No description provided for @toolsGwReadFail.
  ///
  /// In zh, this message translates to:
  /// **'读取网关配置失败，已取消开关修改（防止覆盖既有规则）'**
  String get toolsGwReadFail;

  /// No description provided for @toolsGwSaveToggleFail.
  ///
  /// In zh, this message translates to:
  /// **'保存网关开关失败：{err}'**
  String toolsGwSaveToggleFail(String err);

  /// No description provided for @toolsGwSub.
  ///
  /// In zh, this message translates to:
  /// **'已配置 {count} 条 · 域名/IP/HTTP 绕行、屏蔽或挂起超时'**
  String toolsGwSub(int count);

  /// No description provided for @toolsHistorySub.
  ///
  /// In zh, this message translates to:
  /// **'归档快照、星标管理、导出 HAR / .flow 或导入浏览'**
  String get toolsHistorySub;

  /// No description provided for @toolsHistoryTitle.
  ///
  /// In zh, this message translates to:
  /// **'历史记录与归档互通'**
  String get toolsHistoryTitle;

  /// No description provided for @toolsHlSub.
  ///
  /// In zh, this message translates to:
  /// **'按方法 / 状态码 / 类型 / 拦截器自动为会话上色或划线'**
  String get toolsHlSub;

  /// No description provided for @toolsManualSyncBtn.
  ///
  /// In zh, this message translates to:
  /// **'手动同步桌面端规则到本机'**
  String get toolsManualSyncBtn;

  /// No description provided for @toolsMcpLanOn.
  ///
  /// In zh, this message translates to:
  /// **'局域网已开'**
  String get toolsMcpLanOn;

  /// No description provided for @toolsMcpSubCollab.
  ///
  /// In zh, this message translates to:
  /// **'协同模式：查看桌面端 MCP 配置与本机端点状态'**
  String get toolsMcpSubCollab;

  /// No description provided for @toolsMcpSubLocal.
  ///
  /// In zh, this message translates to:
  /// **'暴露 18 个抓包/规则 MCP 工具，支持局域网、令牌与 AI 独立配置'**
  String get toolsMcpSubLocal;

  /// No description provided for @toolsMcpTitle.
  ///
  /// In zh, this message translates to:
  /// **'MCP 服务器'**
  String get toolsMcpTitle;

  /// No description provided for @toolsNeedPairSync.
  ///
  /// In zh, this message translates to:
  /// **'请先在「协同」页配对桌面端后再同步规则'**
  String get toolsNeedPairSync;

  /// No description provided for @toolsOverlaySubOff.
  ///
  /// In zh, this message translates to:
  /// **'按需开启，不启动时零占用'**
  String get toolsOverlaySubOff;

  /// No description provided for @toolsOverlaySubOn.
  ///
  /// In zh, this message translates to:
  /// **'已开启 · 支持拖拽、展开最近请求及断点红点闪烁提醒'**
  String get toolsOverlaySubOn;

  /// No description provided for @toolsOverlayTitle.
  ///
  /// In zh, this message translates to:
  /// **'系统悬浮窗'**
  String get toolsOverlayTitle;

  /// No description provided for @toolsRefreshTip.
  ///
  /// In zh, this message translates to:
  /// **'刷新规则状态'**
  String get toolsRefreshTip;

  /// No description provided for @toolsRwSub.
  ///
  /// In zh, this message translates to:
  /// **'已配置 {count} 条 · 实时改写请求/响应头、正文或重定向'**
  String toolsRwSub(int count);

  /// No description provided for @toolsRwToggleFail.
  ///
  /// In zh, this message translates to:
  /// **'保存重写总开关失败，请确认本地内核已就绪'**
  String get toolsRwToggleFail;

  /// No description provided for @toolsSecAi.
  ///
  /// In zh, this message translates to:
  /// **'AI 与自动化'**
  String get toolsSecAi;

  /// No description provided for @toolsSecDebug.
  ///
  /// In zh, this message translates to:
  /// **'调试工具'**
  String get toolsSecDebug;

  /// No description provided for @toolsSecInterceptCollab.
  ///
  /// In zh, this message translates to:
  /// **'拦截与网络控制（协同模式下已置灰，只走桌面端设置）'**
  String get toolsSecInterceptCollab;

  /// No description provided for @toolsSecInterceptLocal.
  ///
  /// In zh, this message translates to:
  /// **'拦截与网络控制（本机嵌入式内核生效）'**
  String get toolsSecInterceptLocal;

  /// No description provided for @toolsSslSub.
  ///
  /// In zh, this message translates to:
  /// **'域名包含/排除解密策略与 Pinning 拒认自动绕过表'**
  String get toolsSslSub;

  /// No description provided for @toolsSyncBpCount.
  ///
  /// In zh, this message translates to:
  /// **'断点拦截 ({count} 条)'**
  String toolsSyncBpCount(int count);

  /// No description provided for @toolsSyncDialogSub.
  ///
  /// In zh, this message translates to:
  /// **'勾选要保存到手机本地的规则模块，切回单体抓包模式后即可使用。'**
  String get toolsSyncDialogSub;

  /// No description provided for @toolsSyncDialogTitle.
  ///
  /// In zh, this message translates to:
  /// **'同步桌面端规则到本机'**
  String get toolsSyncDialogTitle;

  /// No description provided for @toolsSyncFail.
  ///
  /// In zh, this message translates to:
  /// **'同步失败'**
  String get toolsSyncFail;

  /// No description provided for @toolsSyncGwCount.
  ///
  /// In zh, this message translates to:
  /// **'网关控制 ({count} 条)'**
  String toolsSyncGwCount(int count);

  /// No description provided for @toolsSyncModeMerge.
  ///
  /// In zh, this message translates to:
  /// **'合并追加'**
  String get toolsSyncModeMerge;

  /// No description provided for @toolsSyncModeReplace.
  ///
  /// In zh, this message translates to:
  /// **'覆盖本机'**
  String get toolsSyncModeReplace;

  /// No description provided for @toolsSyncNowBtn.
  ///
  /// In zh, this message translates to:
  /// **'立即同步到本机'**
  String get toolsSyncNowBtn;

  /// No description provided for @toolsSyncOk.
  ///
  /// In zh, this message translates to:
  /// **'同步成功'**
  String get toolsSyncOk;

  /// No description provided for @toolsSyncRwCount.
  ///
  /// In zh, this message translates to:
  /// **'重写规则 ({count} 条)'**
  String toolsSyncRwCount(int count);

  /// No description provided for @toolsSyncThCount.
  ///
  /// In zh, this message translates to:
  /// **'网速限制 ({count} 条)'**
  String toolsSyncThCount(int count);

  /// No description provided for @toolsThReadFail.
  ///
  /// In zh, this message translates to:
  /// **'读取网速限制配置失败，已取消开关修改（防止覆盖既有规则）'**
  String get toolsThReadFail;

  /// No description provided for @toolsThSaveToggleFail.
  ///
  /// In zh, this message translates to:
  /// **'保存网速限制开关失败：{err}'**
  String toolsThSaveToggleFail(String err);

  /// No description provided for @toolsThSub.
  ///
  /// In zh, this message translates to:
  /// **'已配置 {count} 条 · 2G/3G/弱网/离线预设与接口延迟放行'**
  String toolsThSub(int count);

  /// No description provided for @toolsTitle.
  ///
  /// In zh, this message translates to:
  /// **'调试与拦截工具'**
  String get toolsTitle;

  /// No description provided for @uiKitCodeGenTitle.
  ///
  /// In zh, this message translates to:
  /// **'生成代码（{count} 种）'**
  String uiKitCodeGenTitle(int count);

  /// No description provided for @uiKitCollapseAll.
  ///
  /// In zh, this message translates to:
  /// **'折叠全部'**
  String get uiKitCollapseAll;

  /// No description provided for @uiKitCountItems.
  ///
  /// In zh, this message translates to:
  /// **'{count} 项'**
  String uiKitCountItems(int count);

  /// No description provided for @uiKitDiffNoChanges.
  ///
  /// In zh, this message translates to:
  /// **'两边内容完全一致，无差异'**
  String get uiKitDiffNoChanges;

  /// No description provided for @uiKitExpandAll.
  ///
  /// In zh, this message translates to:
  /// **'展开全部'**
  String get uiKitExpandAll;

  /// No description provided for @uiKitFindClose.
  ///
  /// In zh, this message translates to:
  /// **'收起查找'**
  String get uiKitFindClose;

  /// No description provided for @uiKitFindInContentHint.
  ///
  /// In zh, this message translates to:
  /// **'在当前内容中查找…'**
  String get uiKitFindInContentHint;

  /// No description provided for @uiKitFindNext.
  ///
  /// In zh, this message translates to:
  /// **'下一处'**
  String get uiKitFindNext;

  /// No description provided for @uiKitFindOpen.
  ///
  /// In zh, this message translates to:
  /// **'页内查找'**
  String get uiKitFindOpen;

  /// No description provided for @uiKitFindPrev.
  ///
  /// In zh, this message translates to:
  /// **'上一处'**
  String get uiKitFindPrev;

  /// No description provided for @uiKitFindZero.
  ///
  /// In zh, this message translates to:
  /// **'0 项'**
  String get uiKitFindZero;

  /// No description provided for @uiKitFormat.
  ///
  /// In zh, this message translates to:
  /// **'格式化'**
  String get uiKitFormat;

  /// No description provided for @uiKitJsonErr.
  ///
  /// In zh, this message translates to:
  /// **'JSON 格式错误：{err}'**
  String uiKitJsonErr(String err);

  /// No description provided for @uiKitJsonFixBeforeSave.
  ///
  /// In zh, this message translates to:
  /// **'保存前请修正 JSON 语法：{err}'**
  String uiKitJsonFixBeforeSave(String err);

  /// No description provided for @uiKitMinify.
  ///
  /// In zh, this message translates to:
  /// **'压缩为单行'**
  String get uiKitMinify;

  /// No description provided for @uiKitTextTruncated.
  ///
  /// In zh, this message translates to:
  /// **'…（内容过长，仅展示前 {kb}KB）'**
  String uiKitTextTruncated(String kb);

  /// No description provided for @uiKitWrapDisable.
  ///
  /// In zh, this message translates to:
  /// **'关闭自动换行'**
  String get uiKitWrapDisable;

  /// No description provided for @uiKitWrapEnable.
  ///
  /// In zh, this message translates to:
  /// **'开启自动换行'**
  String get uiKitWrapEnable;

  /// No description provided for @updateCheckFailed.
  ///
  /// In zh, this message translates to:
  /// **'检查更新失败，请稍后重试或直接前往 Releases 页面查看'**
  String get updateCheckFailed;

  /// No description provided for @updateCheckFailedErr.
  ///
  /// In zh, this message translates to:
  /// **'检查更新失败：{err}'**
  String updateCheckFailedErr(String err);

  /// No description provided for @updateInvalidResp.
  ///
  /// In zh, this message translates to:
  /// **'更新响应格式无效，请稍后重试'**
  String get updateInvalidResp;

  /// No description provided for @updateNoRelease.
  ///
  /// In zh, this message translates to:
  /// **'未找到可用的正式发行版，请前往 Releases 页面查看'**
  String get updateNoRelease;

  /// No description provided for @upstreamAddPreset.
  ///
  /// In zh, this message translates to:
  /// **'新增预设'**
  String get upstreamAddPreset;

  /// No description provided for @upstreamBypassLan.
  ///
  /// In zh, this message translates to:
  /// **'绕过局域网与回环地址'**
  String get upstreamBypassLan;

  /// No description provided for @upstreamDeleteMsg.
  ///
  /// In zh, this message translates to:
  /// **'确定删除上游预设「{name}」吗？'**
  String upstreamDeleteMsg(String name);

  /// No description provided for @upstreamDeleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除预设'**
  String get upstreamDeleteTitle;

  /// No description provided for @upstreamEditPreset.
  ///
  /// In zh, this message translates to:
  /// **'编辑上游预设'**
  String get upstreamEditPreset;

  /// No description provided for @upstreamEmptySub.
  ///
  /// In zh, this message translates to:
  /// **'可将常用代理服务器保存为预设，一键切换。'**
  String get upstreamEmptySub;

  /// No description provided for @upstreamEmptyTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无上游预设'**
  String get upstreamEmptyTitle;

  /// No description provided for @upstreamFallbackDirect.
  ///
  /// In zh, this message translates to:
  /// **'上游不可用时自动回退直连'**
  String get upstreamFallbackDirect;

  /// No description provided for @upstreamLatencySuffix.
  ///
  /// In zh, this message translates to:
  /// **'（延迟 {ms}ms）'**
  String upstreamLatencySuffix(int ms);

  /// No description provided for @upstreamModeAllow.
  ///
  /// In zh, this message translates to:
  /// **'仅命中走上游'**
  String get upstreamModeAllow;

  /// No description provided for @upstreamModeBypass.
  ///
  /// In zh, this message translates to:
  /// **'命中绕开上游'**
  String get upstreamModeBypass;

  /// No description provided for @upstreamNeedAddr.
  ///
  /// In zh, this message translates to:
  /// **'请先填写上游代理地址'**
  String get upstreamNeedAddr;

  /// No description provided for @upstreamNewPreset.
  ///
  /// In zh, this message translates to:
  /// **'新建上游预设'**
  String get upstreamNewPreset;

  /// No description provided for @upstreamPresetName.
  ///
  /// In zh, this message translates to:
  /// **'预设名称'**
  String get upstreamPresetName;

  /// No description provided for @upstreamPresetsSec.
  ///
  /// In zh, this message translates to:
  /// **'常用预设 ({count})'**
  String upstreamPresetsSec(int count);

  /// No description provided for @upstreamProxyAddr.
  ///
  /// In zh, this message translates to:
  /// **'代理地址'**
  String get upstreamProxyAddr;

  /// No description provided for @upstreamProxyAddrProto.
  ///
  /// In zh, this message translates to:
  /// **'上游代理地址 (HTTP / SOCKS5)'**
  String get upstreamProxyAddrProto;

  /// No description provided for @upstreamRetryConnect.
  ///
  /// In zh, this message translates to:
  /// **'重试连接'**
  String get upstreamRetryConnect;

  /// No description provided for @upstreamRulesAllowLabel.
  ///
  /// In zh, this message translates to:
  /// **'走上游的域名规则（留空 = 全部走上游）'**
  String get upstreamRulesAllowLabel;

  /// No description provided for @upstreamRulesBypassLabel.
  ///
  /// In zh, this message translates to:
  /// **'绕开上游直连的域名规则（每行一条）'**
  String get upstreamRulesBypassLabel;

  /// No description provided for @upstreamRulesHintEmptyAll.
  ///
  /// In zh, this message translates to:
  /// **'域名分流规则（留空表示全部走上游）'**
  String get upstreamRulesHintEmptyAll;

  /// No description provided for @upstreamSaveConfigTip.
  ///
  /// In zh, this message translates to:
  /// **'保存配置'**
  String get upstreamSaveConfigTip;

  /// No description provided for @upstreamSaved.
  ///
  /// In zh, this message translates to:
  /// **'已保存上游代理配置'**
  String get upstreamSaved;

  /// No description provided for @upstreamStateDegraded.
  ///
  /// In zh, this message translates to:
  /// **'上游代理不可达（已降级直连）'**
  String get upstreamStateDegraded;

  /// No description provided for @upstreamStateDirect.
  ///
  /// In zh, this message translates to:
  /// **'当前直连（未启用上游代理）'**
  String get upstreamStateDirect;

  /// No description provided for @upstreamStateFailed.
  ///
  /// In zh, this message translates to:
  /// **'上游代理连接失败（严格模式）'**
  String get upstreamStateFailed;

  /// No description provided for @upstreamStateOk.
  ///
  /// In zh, this message translates to:
  /// **'上游代理运行正常'**
  String get upstreamStateOk;

  /// No description provided for @upstreamTagGlobal.
  ///
  /// In zh, this message translates to:
  /// **'全局'**
  String get upstreamTagGlobal;

  /// No description provided for @upstreamTagRules.
  ///
  /// In zh, this message translates to:
  /// **'分流'**
  String get upstreamTagRules;

  /// No description provided for @upstreamTestBtn.
  ///
  /// In zh, this message translates to:
  /// **'测试连通性'**
  String get upstreamTestBtn;

  /// No description provided for @upstreamTestFail.
  ///
  /// In zh, this message translates to:
  /// **'连接失败：{err}'**
  String upstreamTestFail(String err);

  /// No description provided for @upstreamTestOk.
  ///
  /// In zh, this message translates to:
  /// **'连接正常{latency}'**
  String upstreamTestOk(String latency);

  /// No description provided for @upstreamTitle.
  ///
  /// In zh, this message translates to:
  /// **'上游代理与预设'**
  String get upstreamTitle;

  /// No description provided for @upstreamUnreachable.
  ///
  /// In zh, this message translates to:
  /// **'无法连接'**
  String get upstreamUnreachable;

  /// No description provided for @wsActionDrop.
  ///
  /// In zh, this message translates to:
  /// **'丢弃'**
  String get wsActionDrop;

  /// No description provided for @wsActionForward.
  ///
  /// In zh, this message translates to:
  /// **'放行'**
  String get wsActionForward;

  /// No description provided for @wsBinaryFrameSize.
  ///
  /// In zh, this message translates to:
  /// **'[二进制帧 · {size}]'**
  String wsBinaryFrameSize(String size);

  /// No description provided for @wsBinaryFrameTapHex.
  ///
  /// In zh, this message translates to:
  /// **'[二进制帧 · {size}] 点击查看 Hex'**
  String wsBinaryFrameTapHex(String size);

  /// No description provided for @wsBinaryShort.
  ///
  /// In zh, this message translates to:
  /// **'[二进制 · {size}]'**
  String wsBinaryShort(String size);

  /// No description provided for @wsCloseDefault.
  ///
  /// In zh, this message translates to:
  /// **'CLOSE 连接关闭'**
  String get wsCloseDefault;

  /// No description provided for @wsCollapse.
  ///
  /// In zh, this message translates to:
  /// **'收起'**
  String get wsCollapse;

  /// No description provided for @wsConnClosed.
  ///
  /// In zh, this message translates to:
  /// **'连接已关闭'**
  String get wsConnClosed;

  /// No description provided for @wsConnOpen.
  ///
  /// In zh, this message translates to:
  /// **'连接活跃'**
  String get wsConnOpen;

  /// No description provided for @wsCopiedMsg.
  ///
  /// In zh, this message translates to:
  /// **'已复制消息内容'**
  String get wsCopiedMsg;

  /// No description provided for @wsDirDown.
  ///
  /// In zh, this message translates to:
  /// **'下行 ↓'**
  String get wsDirDown;

  /// No description provided for @wsDirRecvLabel.
  ///
  /// In zh, this message translates to:
  /// **'接收 ↓'**
  String get wsDirRecvLabel;

  /// No description provided for @wsDirRecvShort.
  ///
  /// In zh, this message translates to:
  /// **'接收'**
  String get wsDirRecvShort;

  /// No description provided for @wsDirSentLabel.
  ///
  /// In zh, this message translates to:
  /// **'发送 ↑'**
  String get wsDirSentLabel;

  /// No description provided for @wsDirSentShort.
  ///
  /// In zh, this message translates to:
  /// **'发送'**
  String get wsDirSentShort;

  /// No description provided for @wsDirToClient.
  ///
  /// In zh, this message translates to:
  /// **'下发客户端 ↓'**
  String get wsDirToClient;

  /// No description provided for @wsDirToServer.
  ///
  /// In zh, this message translates to:
  /// **'发往服务端 ↑'**
  String get wsDirToServer;

  /// No description provided for @wsDirUp.
  ///
  /// In zh, this message translates to:
  /// **'上行 ↑'**
  String get wsDirUp;

  /// No description provided for @wsDroppedSuffix.
  ///
  /// In zh, this message translates to:
  /// **' (已淘汰 {count})'**
  String wsDroppedSuffix(int count);

  /// No description provided for @wsEmptyData.
  ///
  /// In zh, this message translates to:
  /// **'<空数据>'**
  String get wsEmptyData;

  /// No description provided for @wsEmptyMessage.
  ///
  /// In zh, this message translates to:
  /// **'<空消息>'**
  String get wsEmptyMessage;

  /// No description provided for @wsEmptyPayload.
  ///
  /// In zh, this message translates to:
  /// **'<空载荷>'**
  String get wsEmptyPayload;

  /// No description provided for @wsEmptySub.
  ///
  /// In zh, this message translates to:
  /// **'连接建立后收发的消息将自动按增量实时展示在这里。'**
  String get wsEmptySub;

  /// No description provided for @wsEmptyTitle.
  ///
  /// In zh, this message translates to:
  /// **'暂无 WebSocket 消息帧'**
  String get wsEmptyTitle;

  /// No description provided for @wsExpandFull.
  ///
  /// In zh, this message translates to:
  /// **'展开全文'**
  String get wsExpandFull;

  /// No description provided for @wsFilterDownOnly.
  ///
  /// In zh, this message translates to:
  /// **'仅接收 ↓'**
  String get wsFilterDownOnly;

  /// No description provided for @wsFilterUpOnly.
  ///
  /// In zh, this message translates to:
  /// **'仅发送 ↑'**
  String get wsFilterUpOnly;

  /// No description provided for @wsHexTruncated.
  ///
  /// In zh, this message translates to:
  /// **'…（共 {len} B，仅预览前 1KB）'**
  String wsHexTruncated(int len);

  /// No description provided for @wsHideHeartbeat.
  ///
  /// In zh, this message translates to:
  /// **'隐藏心跳 (PING/PONG)'**
  String get wsHideHeartbeat;

  /// No description provided for @wsHintBase64Frame.
  ///
  /// In zh, this message translates to:
  /// **'输入 Base64 二进制帧…'**
  String get wsHintBase64Frame;

  /// No description provided for @wsHintTextFrame.
  ///
  /// In zh, this message translates to:
  /// **'输入要发送的文本/JSON 帧…'**
  String get wsHintTextFrame;

  /// No description provided for @wsHoldBannerTitle.
  ///
  /// In zh, this message translates to:
  /// **'挂起拦截中 ({count} 帧)'**
  String wsHoldBannerTitle(int count);

  /// No description provided for @wsHoldExpired.
  ///
  /// In zh, this message translates to:
  /// **'该挂起帧已超时或已被处置'**
  String get wsHoldExpired;

  /// No description provided for @wsHoldOff.
  ///
  /// In zh, this message translates to:
  /// **'已关闭 WS 帧拦截'**
  String get wsHoldOff;

  /// No description provided for @wsHoldOn.
  ///
  /// In zh, this message translates to:
  /// **'已开启 WS 帧拦截'**
  String get wsHoldOn;

  /// No description provided for @wsHoldToggle.
  ///
  /// In zh, this message translates to:
  /// **'拦截挂起'**
  String get wsHoldToggle;

  /// No description provided for @wsInjected.
  ///
  /// In zh, this message translates to:
  /// **'已注入发送 WebSocket 帧'**
  String get wsInjected;

  /// No description provided for @wsNoMatchSub.
  ///
  /// In zh, this message translates to:
  /// **'可尝试清空搜索词或取消心跳/方向过滤。'**
  String get wsNoMatchSub;

  /// No description provided for @wsNoMatchTitle.
  ///
  /// In zh, this message translates to:
  /// **'没有匹配当前筛选的消息'**
  String get wsNoMatchTitle;

  /// No description provided for @wsOpFailed.
  ///
  /// In zh, this message translates to:
  /// **'操作失败：{err}'**
  String wsOpFailed(String err);

  /// No description provided for @wsPanelTitle.
  ///
  /// In zh, this message translates to:
  /// **'WS 主动发帧 & 拦截'**
  String get wsPanelTitle;

  /// No description provided for @wsPanelTitleActive.
  ///
  /// In zh, this message translates to:
  /// **'WS 主动发帧 & 拦截（拦截中{pending}）'**
  String wsPanelTitleActive(String pending);

  /// No description provided for @wsPendingSuffix.
  ///
  /// In zh, this message translates to:
  /// **' · {count} 帧挂起'**
  String wsPendingSuffix(int count);

  /// No description provided for @wsSearchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索 WebSocket 消息内容…'**
  String get wsSearchHint;

  /// No description provided for @wsSendBtn.
  ///
  /// In zh, this message translates to:
  /// **'发送'**
  String get wsSendBtn;

  /// No description provided for @wsSendFailed.
  ///
  /// In zh, this message translates to:
  /// **'发送失败：{err}'**
  String wsSendFailed(String err);

  /// No description provided for @wsSetFailed.
  ///
  /// In zh, this message translates to:
  /// **'设置失败：{err}'**
  String wsSetFailed(String err);

  /// No description provided for @wsStatusSummary.
  ///
  /// In zh, this message translates to:
  /// **'{state} · 共 {total} 帧{dropped}'**
  String wsStatusSummary(String state, int total, String dropped);

  /// No description provided for @wsViewChat.
  ///
  /// In zh, this message translates to:
  /// **'对话气泡'**
  String get wsViewChat;

  /// No description provided for @wsViewList.
  ///
  /// In zh, this message translates to:
  /// **'列表'**
  String get wsViewList;

  /// No description provided for @wsZippedTag.
  ///
  /// In zh, this message translates to:
  /// **' · 已解压'**
  String get wsZippedTag;
}

class _AppLocalizationsDelegate
    extends LocalizationsDelegate<AppLocalizations> {
  const _AppLocalizationsDelegate();

  @override
  Future<AppLocalizations> load(Locale locale) {
    return SynchronousFuture<AppLocalizations>(lookupAppLocalizations(locale));
  }

  @override
  bool isSupported(Locale locale) =>
      <String>['en', 'ja', 'ko', 'zh'].contains(locale.languageCode);

  @override
  bool shouldReload(_AppLocalizationsDelegate old) => false;
}

AppLocalizations lookupAppLocalizations(Locale locale) {
  // Lookup logic when language+country codes are specified.
  switch (locale.languageCode) {
    case 'zh':
      {
        switch (locale.countryCode) {
          case 'TW':
            return AppLocalizationsZhTw();
        }
        break;
      }
  }

  // Lookup logic when only language code is specified.
  switch (locale.languageCode) {
    case 'en':
      return AppLocalizationsEn();
    case 'ja':
      return AppLocalizationsJa();
    case 'ko':
      return AppLocalizationsKo();
    case 'zh':
      return AppLocalizationsZh();
  }

  throw FlutterError(
    'AppLocalizations.delegate failed to load unsupported locale "$locale". This is likely '
    'an issue with the localizations generation tool. Please file an issue '
    'on GitHub with a reproducible sample app and the gen-l10n configuration '
    'that was used.',
  );
}
