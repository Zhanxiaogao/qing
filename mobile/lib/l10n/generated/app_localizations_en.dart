// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for English (`en`).
class AppLocalizationsEn extends AppLocalizations {
  AppLocalizationsEn([String locale = 'en']) : super(locale);

  @override
  String get commonAdd => 'Add';

  @override
  String get commonAll => 'All';

  @override
  String commonAllCount(int count) {
    return 'All ($count)';
  }

  @override
  String get commonApply => 'Apply';

  @override
  String get commonCancel => 'Cancel';

  @override
  String get commonClear => 'Clear';

  @override
  String get commonClearSearch => 'Clear search';

  @override
  String get commonClose => 'Close';

  @override
  String get commonConfirm => 'Confirm';

  @override
  String get commonCopied => 'Copied';

  @override
  String commonCopiedLabel(String label) {
    return 'Copied $label';
  }

  @override
  String get commonCopy => 'Copy';

  @override
  String get commonCopyFailed => 'Copy failed';

  @override
  String get commonDelete => 'Delete';

  @override
  String get commonDeselectAll => 'Deselect All';

  @override
  String get commonDesktopOnlyExport => 'Export is only supported on desktop';

  @override
  String get commonDisabled => 'Disabled';

  @override
  String get commonDone => 'Done';

  @override
  String get commonEdit => 'Edit';

  @override
  String get commonEnabled => 'Enabled';

  @override
  String get commonExportFailed => 'Export failed';

  @override
  String get commonFollowSystem => 'Follow System';

  @override
  String get commonImportFailed => 'Import failed';

  @override
  String commonImportFailedErr(String err) {
    return 'Import failed: $err';
  }

  @override
  String commonImportFailedHttp(int code) {
    return 'Import failed (HTTP $code)';
  }

  @override
  String get commonInvalidRespFormat => 'Invalid response format';

  @override
  String get commonManage => 'Manage';

  @override
  String commonNetworkErr(String err) {
    return 'Network error: $err';
  }

  @override
  String get commonNoContent => 'No content';

  @override
  String get commonNoResponse => 'No response';

  @override
  String get commonNotStarted => 'Not started';

  @override
  String get commonNothingToCopy => 'Nothing to copy';

  @override
  String get commonOff => 'Off';

  @override
  String get commonOn => 'On';

  @override
  String commonOpenFolderFailed(Object msg) {
    return 'Failed to open folder: $msg';
  }

  @override
  String commonParseFailedHttp(int code) {
    return 'Parse failed (HTTP $code)';
  }

  @override
  String get commonReady => 'Ready';

  @override
  String get commonRefresh => 'Refresh';

  @override
  String get commonReload => 'Reload';

  @override
  String commonReqFailedErr(String err) {
    return 'Request failed: $err';
  }

  @override
  String get commonRetry => 'Retry';

  @override
  String commonRootCount(int count) {
    return 'Root ($count)';
  }

  @override
  String get commonRunning => 'Running';

  @override
  String get commonSave => 'Save';

  @override
  String commonSaveFailed(Object msg) {
    return 'Save failed: $msg';
  }

  @override
  String commonSaveFailedHttp(int code) {
    return 'Save failed (HTTP $code)';
  }

  @override
  String get commonSaveFailedPlain => 'Save failed';

  @override
  String commonSavedTo(Object path) {
    return 'Saved to $path';
  }

  @override
  String get commonSelectAll => 'Select All';

  @override
  String commonSelectedCount(int count) {
    return '$count selected';
  }

  @override
  String get commonShowInFolder => 'Show in Folder';

  @override
  String get commonStopped => 'Stopped';

  @override
  String get commonUnknown => 'Unknown';

  @override
  String get commonUnnamed => 'Untitled';

  @override
  String commonUploadFailedHttp(int code) {
    return 'Upload failed (HTTP $code)';
  }

  @override
  String get errInvalidJson => 'Request body is not valid JSON';

  @override
  String errInvalidLocale(Object mode) {
    return 'Unsupported locale mode: $mode';
  }

  @override
  String get errInvalidPng => 'Invalid PNG data';

  @override
  String get errMethodNotAllowed => 'Method not allowed';

  @override
  String get localeSystem => 'Follow System';

  @override
  String get aboutAllDownloads => 'Release Assets (no exact ABI match)';

  @override
  String get aboutApplyRecheck => 'Apply & Retry';

  @override
  String get aboutAutoCheckSub =>
      'Checks silently at most every 24h; badge only, no popups';

  @override
  String get aboutAutoCheckTitle => 'Auto-check updates on launch';

  @override
  String get aboutBrowserDlBtn => 'Browser';

  @override
  String get aboutCannotOpenBrowser => 'Cannot open browser';

  @override
  String get aboutCheckFailedTitle => 'Update Check Failed';

  @override
  String get aboutCheckUpdates => 'Check for Updates';

  @override
  String get aboutCheckingBtn => 'Checking…';

  @override
  String get aboutCheckingRelease => 'Checking GitHub for latest release…';

  @override
  String get aboutChecksumTitle => 'Integrity Checksums';

  @override
  String get aboutCopiedEnv => 'Copied version & environment info';

  @override
  String get aboutCopiedEnvOpening => 'Copied env info; opening GitHub Issues';

  @override
  String aboutCopiedKv(String label, String val) {
    return 'Copied $label: $val';
  }

  @override
  String aboutCopiedLinkSuffix(String err) {
    return '$err. Link copied to clipboard.';
  }

  @override
  String get aboutCopyEnvOpenIssue => 'Copy Env Info & Open Issues';

  @override
  String get aboutCopyEnvOpenIssueSub =>
      'Copies version, device, ABI & core status then opens GitHub Issues';

  @override
  String get aboutCopyEnvShort => 'Copy Env';

  @override
  String get aboutCustomMirrorHint =>
      'Enter public HTTPS mirror prefix (ending with /)';

  @override
  String aboutDevBuildBadge(String ver) {
    return 'Dev build · Latest $ver';
  }

  @override
  String aboutDevBuildLatest(String ver) {
    return 'Dev build · Latest release $ver';
  }

  @override
  String aboutDlAttempt(int cur, int total, String src) {
    return 'Source $cur/$total · $src';
  }

  @override
  String get aboutDlCancelBtn => 'Cancel';

  @override
  String get aboutDlDoneVerified => 'SHA256 verified and ready to install';

  @override
  String aboutDlProgress(int pct, String done, String total, String speed) {
    return 'Downloading $pct% ($done / $total · $speed)';
  }

  @override
  String aboutDlProgressNosize(String done, String speed) {
    return 'Downloading $done ($speed)';
  }

  @override
  String get aboutDlReused => 'Reused verified APK from app cache';

  @override
  String get aboutDlStarting => 'Connecting to download source…';

  @override
  String get aboutDlVerifying => 'Verifying SHA256…';

  @override
  String get aboutDownloadBtn => 'Download';

  @override
  String get aboutEnvCardTitle => 'Version & Environment';

  @override
  String get aboutFeedbackItemSub => 'Report bugs or suggest features';

  @override
  String get aboutFeedbackSub =>
      'Attaching environment info helps diagnose issues faster';

  @override
  String get aboutFeedbackTitle => 'Feedback & Issues';

  @override
  String aboutFooterTagline(String ver) {
    return '$ver · For authorized debugging only';
  }

  @override
  String aboutFoundNewVer(String ver) {
    return 'New version $ver';
  }

  @override
  String get aboutGithubHome => 'GitHub Repository';

  @override
  String get aboutIgnoreVerBtn => 'Ignore Version';

  @override
  String get aboutIgnoredVerSub => 'Hidden from settings card & nav bar';

  @override
  String aboutIgnoredVerTitle(String ver) {
    return 'Ignored version $ver';
  }

  @override
  String get aboutInappDlBtn => 'Download & Install';

  @override
  String get aboutInstallNowBtn => 'Install Now';

  @override
  String aboutLastCheck(String time) {
    return 'Last checked: $time';
  }

  @override
  String get aboutLastCheckFailed => 'Last check failed · tap to retry';

  @override
  String get aboutLblCoreEngine => 'Core Engine';

  @override
  String get aboutLblDevice => 'Device';

  @override
  String get aboutLblLicense => 'License';

  @override
  String get aboutLblPackage => 'Package';

  @override
  String get aboutLblPlatform => 'Platform';

  @override
  String get aboutLblSignature => 'Signature';

  @override
  String get aboutLblVersion => 'Version';

  @override
  String get aboutLicCopiedAll => 'Copied license text';

  @override
  String get aboutLicCopyAll => 'Copy All';

  @override
  String get aboutLicFlutterSub => 'View full dependency license texts';

  @override
  String get aboutLicFlutterTitle => 'Flutter & Dart Dependencies';

  @override
  String get aboutLicMitSub => 'Read bundled LICENSE';

  @override
  String get aboutLicMitTitle => 'Project License (MIT License)';

  @override
  String get aboutLicReadFail => 'Failed to read license file';

  @override
  String get aboutLicRepoOnline => 'View Source Code Online';

  @override
  String get aboutLicThirdSub => 'Read bundled THIRD_PARTY_NOTICES.md';

  @override
  String get aboutLicThirdTitle => 'Third-Party Notices';

  @override
  String get aboutLicViewMd => 'Formatted';

  @override
  String get aboutLicViewRaw => 'Raw Text';

  @override
  String get aboutLicensesSub =>
      'MIT License, third-party notices & Flutter packages';

  @override
  String get aboutLicensesTitle => 'Open Source Licenses';

  @override
  String aboutNewVerFound(String ver, String time) {
    return 'Update available: $ver · $time';
  }

  @override
  String get aboutNoBrowserCopied =>
      'No browser available; link copied to clipboard.';

  @override
  String get aboutOpenCnReleases => 'CN Mirror Page';

  @override
  String get aboutOpenIssuesDirect => 'Open GitHub Issues Directly';

  @override
  String get aboutOpenIssuesDirectSub =>
      'Open bug report & feature request templates';

  @override
  String get aboutOpenOfficialBtn => 'Open Official Link';

  @override
  String get aboutOpenReleaseOne => 'Open Release Page';

  @override
  String get aboutOpenReleasesAll => 'Open Releases Page';

  @override
  String aboutOtherPlatforms(int count) {
    return 'Other Platforms ($count)';
  }

  @override
  String aboutPillAbi(String abi) {
    return 'ABI $abi';
  }

  @override
  String aboutPillCurrent(String tag) {
    return 'Current $tag';
  }

  @override
  String aboutPillLatest(String tag) {
    return 'Latest $tag';
  }

  @override
  String get aboutPillProxyDirect => 'Direct';

  @override
  String get aboutPillProxySystem => 'System Proxy';

  @override
  String get aboutPillProxyUpstream => 'Upstream Proxy';

  @override
  String aboutPillPublished(String date) {
    return 'Released $date';
  }

  @override
  String aboutPillSource(String src) {
    return 'Source $src';
  }

  @override
  String get aboutPrivDiscBody =>
      'Provided under the MIT License without warranty. Use only on devices, networks, and apps you own or have explicit permission to debug.';

  @override
  String get aboutPrivDiscTitle => 'License & Disclaimer';

  @override
  String get aboutPrivLocalBody =>
      'All packet capture, HTTPS decryption, rewrites, and history stay local on your device by default. In collab mode, traffic goes only to your paired desktop.';

  @override
  String get aboutPrivLocalTitle => 'Local Capture & Zero Upload';

  @override
  String get aboutPrivNoTelBody =>
      'No ad SDKs, analytics, crash telemetry, or tracking. All preferences and rules stay in app private storage.';

  @override
  String get aboutPrivNoTelTitle => 'No Telemetry or Ads';

  @override
  String get aboutPrivPermBody =>
      '• VPN: Local traffic capture & analysis.\n• Package Query: App filtering & source app display.\n• Camera: QR pairing with desktop only.\n• Overlay / Notifications: Status & quick breakpoint actions.';

  @override
  String get aboutPrivPermTitle => 'Permission Usage';

  @override
  String get aboutPrivSecSub => 'Vulnerability reporting & response process';

  @override
  String get aboutPrivSecTitle => 'Security Policy (SECURITY.md)';

  @override
  String get aboutPrivUpdBody =>
      'Only when auto-check is enabled or you tap Check for Updates does the app send a read-only GET request to api.github.com without any identifiers or capture data.';

  @override
  String get aboutPrivUpdTitle => 'Update Check Networking';

  @override
  String get aboutPrivacySub =>
      'Local-only processing, zero telemetry & disclaimer';

  @override
  String get aboutPrivacyTitle => 'Privacy & Compliance';

  @override
  String get aboutRateLimited => 'Rate Limited';

  @override
  String get aboutRecDownloads => 'Recommended (matches your device ABI)';

  @override
  String get aboutRecheck => 'Recheck';

  @override
  String get aboutRecommendedBadge => 'Recommended';

  @override
  String get aboutReleaseNotesTitle => 'Release Notes';

  @override
  String get aboutReleasesPage => 'Releases';

  @override
  String get aboutReleasesSub => 'All versions, checksums & downloads';

  @override
  String get aboutShaVerifiedBadge => 'SHA256 Verified';

  @override
  String get aboutSourceLabel => 'Update Source';

  @override
  String get aboutSrcAuto => 'Auto';

  @override
  String get aboutSrcCn => 'CN Mirror';

  @override
  String get aboutSrcCustom => 'Custom Mirror';

  @override
  String get aboutSrcGithub => 'GitHub Direct';

  @override
  String get aboutSrcNameCnb => 'CNB Mirror';

  @override
  String get aboutSrcNameCustom => 'Custom Mirror';

  @override
  String get aboutSrcNameGithub => 'GitHub Direct';

  @override
  String get aboutSrcNameGithubApi => 'GitHub API';

  @override
  String get aboutSrcNameGithubRaw => 'GitHub Raw';

  @override
  String get aboutSrcNameJsdelivrCdn => 'jsDelivr CDN';

  @override
  String get aboutSrcNameJsdelivrFastly => 'jsDelivr Fastly';

  @override
  String get aboutSrcNameMirror => 'Public Mirror';

  @override
  String get aboutSrcNamePages => 'GitHub Pages';

  @override
  String get aboutTitle => 'About';

  @override
  String get aboutUnsignedBadge => 'Unsigned';

  @override
  String get aboutUnsignedWarn =>
      'Note: Unsigned build cannot upgrade over a signed release directly.';

  @override
  String aboutUpToDate(String time) {
    return 'Up to date · $time';
  }

  @override
  String get aboutUpToDateTitle => 'You\'re up to date';

  @override
  String get aboutValDesktopCollab => 'Desktop Collab';

  @override
  String get aboutValLocalStandalone => 'Local Standalone';

  @override
  String get aboutViewCurNotes => 'View Current Release Notes';

  @override
  String aboutViewCurPkgs(int count) {
    return 'Re-download / View Packages ($count)';
  }

  @override
  String aboutViewNewVer(String ver) {
    return 'View $ver';
  }

  @override
  String get accentBlue => 'Blue';

  @override
  String get accentBrown => 'Brown';

  @override
  String get accentChocolate => 'Chocolate';

  @override
  String get accentCoral => 'Coral';

  @override
  String get accentDefaultYellow => 'Amber';

  @override
  String get accentForestGreen => 'Forest';

  @override
  String get accentGraphite => 'Graphite';

  @override
  String get accentGreen => 'Green';

  @override
  String get accentIndigo => 'Indigo';

  @override
  String get accentOlive => 'Olive';

  @override
  String get accentOrange => 'Orange';

  @override
  String get accentPink => 'Pink';

  @override
  String get accentPurple => 'Purple';

  @override
  String get accentRed => 'Red';

  @override
  String get accentTeal => 'Teal';

  @override
  String get accentYellow => 'Yellow';

  @override
  String get appTagline =>
      'Open-source cross-platform HTTP/HTTPS packet capture & debugging tool';

  @override
  String get appFilterAllModeHint =>
      'Currently capturing All Apps (Qing itself is auto-excluded to prevent loops).\nSwitch to Selected Only or Exclude Selected to filter apps.';

  @override
  String get appFilterClearSelection => 'Clear Selection';

  @override
  String get appFilterErrAllowlistEmpty =>
      'Select at least 1 app in Selected Only mode, or switch to All Apps.';

  @override
  String get appFilterModeAll => 'All Apps';

  @override
  String get appFilterModeBlacklist => 'Exclude Selected';

  @override
  String get appFilterModeWhitelist => 'Selected Only';

  @override
  String get appFilterReapplyFallback =>
      'VPN authorization incomplete or restart failed';

  @override
  String appFilterSaveErr(String err) {
    return 'Failed to save app filter policy: $err';
  }

  @override
  String get appFilterSavedOnly => 'App filter policy saved';

  @override
  String get appFilterSavedReapplied => 'Saved and re-applied to VPN';

  @override
  String appFilterSavedRestartFail(String err) {
    return 'Policy saved, but failed to restart VPN: $err';
  }

  @override
  String get appFilterSearchHint => 'Search app name or package…';

  @override
  String appFilterSelectedAppsCount(int count) {
    return '$count app(s) selected';
  }

  @override
  String get appFilterSystemApps => 'System Apps';

  @override
  String get appFilterTitle => 'App Capture Filter';

  @override
  String get appearanceAccentButton => 'Accent Button Preview';

  @override
  String get appearanceAccentCustom => 'Custom';

  @override
  String get appearanceAccentHint =>
      'Matches desktop default amber #FCB334. Changes sync with the floating overlay.';

  @override
  String get appearanceAccentTitle => 'Accent Color';

  @override
  String get appearanceCustomAccentError =>
      'Enter a valid HEX color (e.g. #1e88e5)';

  @override
  String get appearanceCustomAccentLabel => 'HEX Color';

  @override
  String get appearanceCustomAccentTitle => 'Custom Accent Color (HEX)';

  @override
  String get appearanceLanguage => 'Language';

  @override
  String get appearanceLanguageHint =>
      'Follow System matches your device locale (falling back to English if unsupported). Changes apply immediately.';

  @override
  String get appearancePreview => 'Live Preview';

  @override
  String get appearanceThemeDark => 'Dark';

  @override
  String get appearanceThemeLight => 'Light';

  @override
  String get appearanceThemeMode => 'Theme Mode';

  @override
  String get appearanceThemeSystemHint =>
      'Follow System automatically syncs with Android light/dark mode.';

  @override
  String get appearanceTitle => 'Appearance & Theme';

  @override
  String get breakpointAbortAllBtn => 'Abort All';

  @override
  String breakpointAbortAllMsg(int count) {
    return 'Abort all $count pending request(s)?';
  }

  @override
  String get breakpointAbortAllTitle => 'Abort All Pending';

  @override
  String get breakpointAbortReq => 'Abort Request';

  @override
  String get breakpointAbortShort => 'Abort';

  @override
  String breakpointAbortedCount(int count) {
    return 'Aborted $count pending hit(s)';
  }

  @override
  String get breakpointAbortedOne => 'Request aborted';

  @override
  String get breakpointAddField => 'Add Field';

  @override
  String get breakpointAddParam => 'Add Param';

  @override
  String get breakpointAddShort => 'Add';

  @override
  String get breakpointApplyReplace => 'Apply Replace';

  @override
  String get breakpointApplyResume => 'Apply & Resume';

  @override
  String breakpointBatchDeleteMsg(int count) {
    return 'Delete $count selected rule(s)? This cannot be undone.';
  }

  @override
  String get breakpointBatchDeleteTitle => 'Delete Breakpoints';

  @override
  String breakpointBodyFileReplaced(String name) {
    return 'Body replaced with \"$name\"; takes effect on Resume';
  }

  @override
  String breakpointBodyMeta(String kind, String size, String repl) {
    return 'Body: $kind · $size$repl';
  }

  @override
  String get breakpointBodyReplacedSuffix => ' · File replaced';

  @override
  String breakpointDefaultNamePrefix(String target) {
    return 'BP $target';
  }

  @override
  String get breakpointDeleteFolderTip => 'Delete folder (moves rules to root)';

  @override
  String breakpointDeleteMsg(String title) {
    return 'Delete breakpoint \"$title\"?';
  }

  @override
  String get breakpointDeleteRowTip => 'Delete row';

  @override
  String get breakpointDeleteTitle => 'Delete Breakpoint';

  @override
  String breakpointDeletedCount(int count) {
    return 'Deleted $count rule(s)';
  }

  @override
  String get breakpointDimAny => 'Default (URL)';

  @override
  String get breakpointDimHost => 'Host Only';

  @override
  String get breakpointDimRegex => 'Regex';

  @override
  String get breakpointDimUrl => 'Full URL';

  @override
  String breakpointEditFormJsonTitle(String name) {
    return 'Edit Form JSON \"$name\"';
  }

  @override
  String get breakpointEditJsonTip => 'Edit as JSON dialog';

  @override
  String breakpointEditPartTitle(int idx, String name) {
    return 'Edit Part #$idx$name';
  }

  @override
  String get breakpointEditResume => 'Edit & Resume';

  @override
  String get breakpointEditText => 'Edit Text';

  @override
  String get breakpointEditorEditTitle => 'Edit Breakpoint Rule';

  @override
  String get breakpointEditorNewTitle => 'New Breakpoint Rule';

  @override
  String get breakpointEmptyMasterOff => 'Breakpoints Disabled';

  @override
  String get breakpointEmptyNoPending => 'No Pending Breakpoints';

  @override
  String breakpointEmptyPendingSub(int sec) {
    return 'Default timeout: ${sec}s (adjustable in menu).\nBackground hits show notifications with Resume/Abort actions.';
  }

  @override
  String get breakpointEmptyResolvedHint =>
      'Recent handled or expired hits appear below.';

  @override
  String get breakpointEmptyRulesSub =>
      'Tap New Breakpoint below to add URL/host/regex or filter expressions.';

  @override
  String get breakpointEmptyRulesTitle => 'No Breakpoint Rules';

  @override
  String get breakpointEnableWildcard => 'Enable wildcards (* / ?)';

  @override
  String get breakpointErrBytesFail =>
      'Failed to load body bytes (hit may have timed out)';

  @override
  String breakpointErrFilterSyntax(String err) {
    return 'Invalid filter: $err';
  }

  @override
  String get breakpointErrInvalidJson => 'Body is not valid JSON';

  @override
  String get breakpointErrNeedFilter => 'Enter an advanced filter expression';

  @override
  String get breakpointErrNeedPhase => 'Select Request or Response phase';

  @override
  String get breakpointErrNeedUrlMatch => 'Enter a URL match pattern';

  @override
  String get breakpointErrPartBytes => 'Failed to load part bytes (timed out)';

  @override
  String get breakpointErrPartText => 'Failed to load part text (timed out)';

  @override
  String get breakpointErrPreviewFail =>
      'Failed to load body preview (hit may have timed out)';

  @override
  String get breakpointErrTextNotJson => 'Text is not valid JSON';

  @override
  String get breakpointExecTitleReq => 'Breakpoint Editor · Request';

  @override
  String get breakpointExecTitleResp => 'Breakpoint Editor · Response';

  @override
  String get breakpointExportBinary => 'Export Binary';

  @override
  String breakpointExportedCount(int count) {
    return 'Exported $count breakpoint rule(s)';
  }

  @override
  String breakpointExportedFile(String name) {
    return 'Exported $name';
  }

  @override
  String get breakpointExtended60s => 'Extended timeout by +60s';

  @override
  String get breakpointFallbackName => 'Breakpoint';

  @override
  String get breakpointFileFmtUnsupported => 'Unsupported file format';

  @override
  String get breakpointFilterEnterExpr => 'Enter a filter expression';

  @override
  String get breakpointFilterExprHint =>
      'e.g. host == \"api.example.com\" && path contains \"/pay\"';

  @override
  String get breakpointFilterExprLabel => 'Filter Expression';

  @override
  String get breakpointFilterValidOk => 'Expression syntax is valid';

  @override
  String get breakpointFirst64kText => 'First 64KB text';

  @override
  String get breakpointFmtEditJsonTip => 'Format & edit JSON';

  @override
  String get breakpointFoldersSub => 'Create, toggle, rename, reorder & delete';

  @override
  String get breakpointFoldersTitle => 'Manage Breakpoint Folders';

  @override
  String breakpointFormFieldsSec(int count) {
    return 'Form Fields ($count) · Tap JSON icon to format';
  }

  @override
  String get breakpointFormKvMode => 'Form Mode';

  @override
  String get breakpointGone => 'Expired or resumed';

  @override
  String breakpointHeadersCountMode(String title, String mode) {
    return '$title ($mode)';
  }

  @override
  String breakpointHexTrunc(String shown, String total) {
    return '… (showing first $shown of $total)';
  }

  @override
  String get breakpointHideHex => 'Hide Hex';

  @override
  String breakpointHitSeqFallback(int seq) {
    return 'Hit #$seq';
  }

  @override
  String get breakpointImageDecodeHint =>
      'Cannot decode image. Try Hex preview or export.';

  @override
  String breakpointImagePreviewSize(String size) {
    return 'Image Preview ($size)';
  }

  @override
  String get breakpointImportEmpty => 'No valid breakpoint rules to import';

  @override
  String breakpointImportInvalidJson(String err) {
    return 'File is not valid JSON: $err';
  }

  @override
  String get breakpointImportNoList => 'No breakpoint rules list found in file';

  @override
  String breakpointImportedCount(int count) {
    return 'Imported $count breakpoint rule(s)';
  }

  @override
  String get breakpointInterceptReq => 'Intercept Request';

  @override
  String get breakpointInterceptResp => 'Intercept Response';

  @override
  String get breakpointJsonFormat => 'Format JSON';

  @override
  String get breakpointKeyHint => 'Key';

  @override
  String get breakpointLblReqUrl => 'Request URL';

  @override
  String get breakpointLblStatusCode => 'Status Code';

  @override
  String get breakpointLblStatusPhrase => 'Reason Phrase (e.g. OK)';

  @override
  String breakpointLoadErrEx(String err) {
    return 'Error loading breakpoints: $err';
  }

  @override
  String get breakpointLoadErrLock =>
      'Failed to load breakpoints; write locked.';

  @override
  String get breakpointLoadFailTitle => 'Failed to Load Breakpoints';

  @override
  String get breakpointMatchDimLabel => 'Match Type';

  @override
  String get breakpointMenuExport => 'Export (.config)';

  @override
  String get breakpointMenuImport => 'Import (.config)';

  @override
  String breakpointMenuTimeoutSec(int sec) {
    return 'Timeout (${sec}s)';
  }

  @override
  String get breakpointModeAdvFilter => 'Filter Expression';

  @override
  String get breakpointModeStdUrl => 'Standard URL';

  @override
  String get breakpointModeText => 'Text';

  @override
  String breakpointMoveToFolderTitle(int count) {
    return 'Move $count rule(s) to folder';
  }

  @override
  String breakpointMultipartMeta(int count, String size) {
    return 'Multipart ($count · $size)';
  }

  @override
  String get breakpointNoFolders => 'No folders yet.';

  @override
  String get breakpointNoMatchRulesSub => 'Clear search or switch folder.';

  @override
  String get breakpointNoMatchRulesTitle => 'No Matching Rules';

  @override
  String get breakpointNoQueryParams =>
      'No query params yet. Tap Add Param above.';

  @override
  String breakpointNonInlineBody(String kind, String ct, String size) {
    return 'Non-inline body ($kind$ct, $size).';
  }

  @override
  String breakpointPartFileReplaced(int idx, String name) {
    return 'Replaced part #$idx with \"$name\"';
  }

  @override
  String get breakpointPartUpdated => 'Part updated; takes effect on Resume';

  @override
  String get breakpointPhaseReq => 'Request';

  @override
  String breakpointPhaseResp(int code) {
    return 'Response ($code)';
  }

  @override
  String get breakpointPickFileReplace => 'Pick File';

  @override
  String get breakpointPreviewImg => 'Preview';

  @override
  String get breakpointRawHeadersHint => 'One per line: Key: Value';

  @override
  String get breakpointReadonly64kHint =>
      'Read-only preview (first 64KB; Resume keeps original):';

  @override
  String breakpointRecentResolvedSec(int count) {
    return 'Recent Handled / Expired ($count)';
  }

  @override
  String get breakpointRenameTitle => 'Rename Breakpoint';

  @override
  String get breakpointReplaceFile => 'Replace';

  @override
  String get breakpointReplaceImagePreview => 'Replacement Image Preview';

  @override
  String get breakpointReplaceWhole => 'Replace All';

  @override
  String get breakpointReplaceWithLocal => 'Replace with File';

  @override
  String get breakpointReplacedTag => 'Replaced';

  @override
  String breakpointReplacedWithLocalFile(String suffix) {
    return 'Body replaced with local file$suffix';
  }

  @override
  String get breakpointResetDefault60 => 'Default (60s)';

  @override
  String get breakpointResumeAllBtn => 'Resume All';

  @override
  String get breakpointResumeRaw => 'Resume';

  @override
  String breakpointResumedCount(int count) {
    return 'Resumed $count pending hit(s)';
  }

  @override
  String get breakpointResumedOne => 'Resumed';

  @override
  String get breakpointSaveBlocked =>
      'Breakpoint config not loaded; write blocked.';

  @override
  String breakpointSaveErr(String err) {
    return 'Failed to save breakpoints: $err';
  }

  @override
  String get breakpointSaveRuleBtn => 'Save Rule';

  @override
  String get breakpointSearchHint => 'Search name, URL, filter or folder…';

  @override
  String breakpointSelectedCount(int count) {
    return '$count selected';
  }

  @override
  String get breakpointShowHex => 'Hex Preview';

  @override
  String get breakpointStateAborted => 'Aborted';

  @override
  String get breakpointStateResumed => 'Resumed';

  @override
  String get breakpointStateTimeout => 'Expired';

  @override
  String get breakpointSwitchFormKv => 'Form View';

  @override
  String get breakpointSwitchKvTable => 'Table View';

  @override
  String get breakpointSwitchRawText => 'Raw Text';

  @override
  String get breakpointSynced => 'Draft synced';

  @override
  String get breakpointSyncing => 'Syncing…';

  @override
  String breakpointTabPending(int count) {
    return 'Pending ($count)';
  }

  @override
  String breakpointTabRules(int count) {
    return 'Rules ($count)';
  }

  @override
  String get breakpointTabStatus => 'Status';

  @override
  String get breakpointTabUrlParams => 'URL/Params';

  @override
  String get breakpointTapZoomImage => 'Tap image to pinch-zoom full screen';

  @override
  String get breakpointTimeoutDesc =>
      'Auto-resumes unhandled hits after this duration (5–600s, 0 = default 60s).';

  @override
  String get breakpointTimeoutResetOk => 'Reset timeout to 60s';

  @override
  String get breakpointTimeoutSecLabel => 'Timeout (s)';

  @override
  String breakpointTimeoutSetOk(int sec) {
    return 'Breakpoint timeout set to ${sec}s';
  }

  @override
  String get breakpointTimeoutTitle => 'Default Breakpoint Timeout';

  @override
  String get breakpointTitle => 'Breakpoints';

  @override
  String breakpointToggledCount(String state, int count) {
    return '$state $count breakpoint(s)';
  }

  @override
  String get breakpointUndo => 'Undo';

  @override
  String get breakpointUrlHostMatch => 'URL / Host Pattern';

  @override
  String get breakpointValHint => 'Value';

  @override
  String get breakpointValidateExpr => 'Validate';

  @override
  String get breakpointValidating => 'Checking…';

  @override
  String breakpointWaitingCount(int count) {
    return '$count waiting';
  }

  @override
  String get captureListAddManageDesktop => 'Add or Manage Desktops';

  @override
  String get captureListAddNote => 'Add Note';

  @override
  String get captureListAllMarkedRead => 'All flows marked as read';

  @override
  String get captureListAllMethods => 'All Methods';

  @override
  String get captureListAppFilterTip => 'App capture filter';

  @override
  String get captureListApplyFilterSort => 'Apply Filter & Sort';

  @override
  String captureListArchiveFail(String err) {
    return 'Archive failed: $err';
  }

  @override
  String captureListArchivedCount(String count) {
    return 'Archived $count flow(s) to History';
  }

  @override
  String get captureListBarDiff => 'Diff';

  @override
  String get captureListBarHighlight => 'Color';

  @override
  String get captureListBarMarkRead => 'Read';

  @override
  String get captureListBarSaveHistory => 'Save';

  @override
  String captureListBatchDeleteMsg(int count) {
    return 'Delete $count selected flow(s)? This cannot be undone.';
  }

  @override
  String get captureListBatchDeleteTitle => 'Delete Flows';

  @override
  String captureListBatchEditNoteTitle(int count) {
    return 'Edit Notes ($count)';
  }

  @override
  String captureListBatchHighlightSub(int count) {
    return 'Applies to $count selected flow(s)';
  }

  @override
  String get captureListBatchHighlightTitle => 'Set Highlight';

  @override
  String get captureListBatteryBannerNormal =>
      'Recommended: Ignore battery optimization to keep VPN alive in background.';

  @override
  String get captureListBatteryBannerRestricted =>
      'Background restricted by system. Disable restriction and ignore battery optimization.';

  @override
  String captureListBpBannerPending(int count) {
    return '$count breakpoint(s) pending — tap to handle';
  }

  @override
  String get captureListBtnStartCapture => 'Start Capture';

  @override
  String get captureListBtnStopCapture => 'Stop Capture';

  @override
  String get captureListByAppLabel => 'App';

  @override
  String get captureListCaCertMgmt => 'CA Certificates';

  @override
  String get captureListCaseSensitive => 'Case sensitive Aa';

  @override
  String get captureListCertMgmtBtn => 'Certificates';

  @override
  String get captureListChipErr => 'Err/4xx+';

  @override
  String get captureListChipHighlighted => 'Star/Note';

  @override
  String get captureListChipIntercepted => 'Intercepted';

  @override
  String get captureListClearListFail =>
      'Failed to clear list. Check local core.';

  @override
  String captureListClearListMsg(int count) {
    return 'Clear all $count captured flow(s)? This cannot be undone.';
  }

  @override
  String get captureListClearListTitle => 'Clear Traffic List';

  @override
  String get captureListClearSelHighlight => 'Clear Highlight';

  @override
  String get captureListCollabDesktopBtn => 'Desktop Collab';

  @override
  String get captureListCollabDisconnected => 'Collab disconnected';

  @override
  String get captureListCollabExplain =>
      'In collab mode, traffic carries app package names via local TUN directly to desktop qing, and starting capture wakes desktop capture automatically.';

  @override
  String get captureListCollabForwardErr => 'Collab forwarding error';

  @override
  String get captureListCollabForwarding => 'Forwarding to desktop';

  @override
  String get captureListCollabHealthy => 'Desktop connected · auto-guarded';

  @override
  String get captureListCollabNotConfigured => 'Collab / proxy address not set';

  @override
  String get captureListCollabReady => 'Collab ready';

  @override
  String get captureListCollabReconnecting => 'Reconnecting to desktop…';

  @override
  String get captureListCollabRestored => 'Desktop collab capture restored';

  @override
  String get captureListCollabStopped => 'Desktop capture stopped';

  @override
  String get captureListCollabTokenInvalid => 'Re-pairing required';

  @override
  String get captureListComboSub =>
      'Multi-criteria filters & synced saved filters';

  @override
  String get captureListComboTitle => 'Filter & Sort';

  @override
  String get captureListCopiedFullUrl => 'Copied full URL';

  @override
  String get captureListCopyFullUrl => 'Copy Full URL';

  @override
  String get captureListDeepSearchHint => 'e.g. token, userId, ^https://api\\.';

  @override
  String get captureListDeepSearchLabel => 'Keyword / Regex / Wildcard';

  @override
  String get captureListDeepSearchSub =>
      'Search headers & bodies with regex and negation';

  @override
  String captureListDeepSearchSummary(
    String field,
    String neg,
    int count,
    String trunc,
  ) {
    return 'Full-text: $field$neg · $count hit(s)$trunc';
  }

  @override
  String get captureListDeepSearchTip => 'Deep search (headers/body/regex)';

  @override
  String get captureListDeepSearchTitle => 'Full-Text Search';

  @override
  String get captureListDeepSearching => 'Searching in core…';

  @override
  String captureListDeletedFlowsCount(int count) {
    return 'Deleted $count flow(s)';
  }

  @override
  String get captureListDiffBaseSetTip =>
      'Baseline set. Long-press another flow to diff.';

  @override
  String get captureListDiffMissing => 'Selected flow no longer exists';

  @override
  String get captureListDiffWithBase => 'Diff with Baseline';

  @override
  String get captureListEditNoteHint => 'Enter note (leave empty to clear)';

  @override
  String get captureListEditNoteTitle => 'Edit Flow Note';

  @override
  String get captureListEditReplay => 'Edit & Replay (Composer)';

  @override
  String get captureListEmptyIdleSub =>
      'No-root standalone capture, desktop collab forwarding, and Quick Tile control.';

  @override
  String get captureListEmptyIdleTitle =>
      'Tap Start Capture below or use the Quick Tile';

  @override
  String get captureListEmptyListeningSub =>
      'Open any app or browser to see traffic live.\nInstall the root CA in the Cert tab for HTTPS.';

  @override
  String get captureListEmptyListeningTitle => 'Listening for traffic…';

  @override
  String get captureListEnterBatchMenu => 'Multi-select Batch Actions';

  @override
  String captureListErrCountBadge(int count) {
    return '$count err';
  }

  @override
  String captureListExportFailErr(String err) {
    return 'Export failed: $err';
  }

  @override
  String get captureListExportFlowFail => 'Failed to export .flow';

  @override
  String get captureListExportFlowSub =>
      'Preserves highlights, notes & WS/SSE metadata';

  @override
  String captureListExportFlowTitleCount(int count) {
    return 'Export .flow ($count)';
  }

  @override
  String get captureListExportHarFail => 'Failed to export HAR';

  @override
  String get captureListExportHarSub => 'Standard format';

  @override
  String captureListExportHarTitleCount(int count) {
    return 'Export HAR 1.2 ($count)';
  }

  @override
  String get captureListExportSingleMenu => 'Export HAR / .flow';

  @override
  String captureListExportedFlowShared(int count) {
    return 'Exported $count flow(s) as .flow';
  }

  @override
  String captureListExportedHarShared(int count) {
    return 'Exported $count flow(s) as HAR';
  }

  @override
  String get captureListExtForwarding => 'Forwarding to external proxy';

  @override
  String get captureListExtHealthy =>
      'External proxy forwarding (no health probe)';

  @override
  String get captureListExtProxyErr => 'External proxy error';

  @override
  String get captureListExtReady => 'External proxy ready';

  @override
  String get captureListFieldAll => 'All fields';

  @override
  String get captureListFieldRemark => 'Note';

  @override
  String get captureListFieldReqBody => 'Request Body';

  @override
  String get captureListFieldReqHeader => 'Request Headers';

  @override
  String get captureListFieldRespBody => 'Response Body';

  @override
  String get captureListFieldRespHeader => 'Response Headers';

  @override
  String get captureListFieldUrl => 'URL / Path';

  @override
  String get captureListFilterExprHint =>
      'Filter: host:api method:POST status:>=400';

  @override
  String get captureListFilterSort => 'Filter/Sort';

  @override
  String captureListFilterSortCount(int count) {
    return 'Filter/Sort ($count)';
  }

  @override
  String get captureListGenCodeMenu =>
      'Generate Code (cURL / Python / Go / JS)';

  @override
  String get captureListGoPairDesktop => 'Pair a Desktop';

  @override
  String get captureListGoRePairBtn => 'Scan to Re-pair';

  @override
  String get captureListHighlightCleared => 'Highlight cleared';

  @override
  String get captureListHighlightFail => 'Failed to set highlight';

  @override
  String captureListHighlightMarked(String label) {
    return 'Marked as $label';
  }

  @override
  String get captureListKernelStartErr => 'Local Core Error';

  @override
  String captureListLastStartErr(String err) {
    return 'Last start error: $err';
  }

  @override
  String get captureListManageDesktopBtn => 'Manage Desktops';

  @override
  String get captureListMarkRead => 'Mark as Read';

  @override
  String captureListMarkedReadCount(int count) {
    return 'Marked $count flow(s) as read';
  }

  @override
  String get captureListMatchContains => 'Contains';

  @override
  String get captureListMatchRegex => 'Regex .*';

  @override
  String get captureListMatchWildcard => 'Wildcard * ?';

  @override
  String get captureListMenuAutoHighlight => 'Auto-Highlight Rules';

  @override
  String get captureListMenuBatchSelect => 'Batch Select';

  @override
  String get captureListMenuClearList => 'Clear Current List';

  @override
  String get captureListMenuComposer => 'REST Composer';

  @override
  String get captureListMenuDomainTree => 'Switch to Domain Tree';

  @override
  String get captureListMenuFlatList => 'Switch to Flat List';

  @override
  String get captureListMenuHighlightTitle => 'Highlight Color';

  @override
  String get captureListMenuHistoryHar => 'History & HAR';

  @override
  String get captureListMenuMarkAllRead => 'Mark All as Read';

  @override
  String get captureListMenuPauseUi => 'Pause Updates';

  @override
  String get captureListMenuResumeUi => 'Resume Updates';

  @override
  String get captureListMethodLabel => 'Method';

  @override
  String get captureListModeCollabFull => 'Desktop Collab Mode';

  @override
  String get captureListModeCollabSub =>
      'Forward traffic to desktop qing (pairing required)';

  @override
  String captureListModeCollabTitle(String name) {
    return 'Collab · $name';
  }

  @override
  String get captureListModeStandaloneFull => 'Standalone Mode';

  @override
  String get captureListModeStandaloneSub =>
      'Decrypt locally with device root CA & inspect on phone';

  @override
  String get captureListModeStandaloneTitle => 'Standalone';

  @override
  String get captureListModeUnpaired => 'Unpaired';

  @override
  String get captureListNegateMatch => 'Negate match !';

  @override
  String get captureListNewBreakpoint => 'New Breakpoint';

  @override
  String get captureListNewGateway => 'New Gateway';

  @override
  String get captureListNewRewrite => 'New Rewrite';

  @override
  String get captureListNewThrottle => 'New Throttle';

  @override
  String captureListNoMatchSub(int count) {
    return '$count captured flow(s). Try clearing search or resetting filters.';
  }

  @override
  String get captureListNoMatchTitle => 'No Matching Flows';

  @override
  String get captureListNoSavedFilters => 'No saved filters';

  @override
  String get captureListNoteCleared => 'Note cleared';

  @override
  String get captureListNoteSaved => 'Note saved';

  @override
  String get captureListOverlayCloseTip => 'Close overlay';

  @override
  String get captureListOverlayOpenTip => 'Open overlay';

  @override
  String get captureListOverlayPermFirst => 'Grant overlay permission first';

  @override
  String captureListPairedDesktopsCount(int count) {
    return 'Paired Desktops ($count)';
  }

  @override
  String captureListPausedBannerBuffered(int count, String overflow) {
    return 'Paused · $count buffered$overflow';
  }

  @override
  String get captureListPausedBannerIdle =>
      'Live updates paused (still capturing in background)';

  @override
  String get captureListPausedOverflow => ' (limit reached)';

  @override
  String get captureListPickModeTitle => 'Select Mode & Desktop';

  @override
  String get captureListQuickRuleHeader =>
      'Quick Create Rule (prefilled URL / host)';

  @override
  String get captureListReconnectWakeBtn => 'Reconnect / Wake Desktop';

  @override
  String get captureListReconnectingShort => 'Reconnecting…';

  @override
  String get captureListRefreshListErr => 'Failed to Refresh Flows';

  @override
  String captureListReplayFail(String err) {
    return 'Replay failed: $err';
  }

  @override
  String get captureListReplayNow => 'Replay Request';

  @override
  String captureListReplayOk(int code) {
    return 'Replayed ($code)';
  }

  @override
  String get captureListRerefresh => 'Refresh Again';

  @override
  String get captureListReset => 'Reset';

  @override
  String get captureListResetAllFilters => 'Reset All Filters';

  @override
  String get captureListRestartKernel => 'Restart Core';

  @override
  String get captureListResume => 'Resume';

  @override
  String get captureListRunDeepSearch => 'Search Now';

  @override
  String get captureListSavedFilterNameHint =>
      'Name to save current search/filter';

  @override
  String get captureListSavedFilterNeedBoth =>
      'Enter both a name and a search query first';

  @override
  String get captureListSavedFiltersTitle => 'Saved Filters (/api/listui)';

  @override
  String get captureListSearchHint =>
      'Search URL, host, method, status, note or app…';

  @override
  String get captureListSearchMatchMode => 'Match Mode';

  @override
  String get captureListSearchNegateTag => ' · negate';

  @override
  String get captureListSearchScope => 'Scope';

  @override
  String get captureListSearchTruncTag => ' (truncated)';

  @override
  String get captureListSecContentType => 'Content Type (Multi)';

  @override
  String get captureListSecProtocol => 'Protocol (Multi)';

  @override
  String get captureListSecSort => 'Sort By';

  @override
  String get captureListSecStatus => 'Status Range (Multi)';

  @override
  String captureListSelectedFlowsCount(int count) {
    return '$count selected';
  }

  @override
  String get captureListSetDiffBase => 'Set as Diff Baseline';

  @override
  String get captureListSingleDeleteMsg =>
      'Delete this flow? This cannot be undone.';

  @override
  String get captureListSingleDeleteTitle => 'Delete Flow';

  @override
  String get captureListSortDurDesc => 'Slowest First';

  @override
  String get captureListSortSizeDesc => 'Largest First';

  @override
  String get captureListSortStatusDesc => 'Status Desc';

  @override
  String get captureListSortTimeAsc => 'Oldest First';

  @override
  String get captureListSortTimeDesc => 'Newest First';

  @override
  String get captureListStatusErr => 'Error';

  @override
  String get captureListSwitchFilterExprTip => 'Switch to Filter expression';

  @override
  String get captureListSwitchManageDesktop => 'Switch / Manage Desktops';

  @override
  String get captureListSwitchNormalSearchTip => 'Switch to normal search';

  @override
  String get captureListSwitchedFilterExpr =>
      'Filter mode on (supports host:/method:/status:/path:/type:/app:/-negate)';

  @override
  String get captureListSwitchedNormalSearch => 'Switched to keyword search';

  @override
  String get captureListTypeBinary => 'Binary/Proto';

  @override
  String get captureListTypeForm => 'Form';

  @override
  String get captureListTypeImage => 'Image';

  @override
  String get captureListUnmarkRead => 'Mark as Unread';

  @override
  String get captureSettingsAntiCache => 'Anti-Cache';

  @override
  String get captureSettingsAntiCacheSub =>
      'Removes request cache headers to always fetch fresh responses';

  @override
  String get captureSettingsAutoDecrypt => 'Auto-decrypt HTTPS (MITM)';

  @override
  String get captureSettingsAutoDecryptOnSub =>
      'Decrypt HTTPS traffic in real time using installed root CA';

  @override
  String get captureSettingsAutoRead => 'Auto-mark read on open';

  @override
  String get captureSettingsAutoReadSub =>
      'Automatically mark a flow as read when viewing its details';

  @override
  String get captureSettingsAutoSaveHistory => 'Auto-save history';

  @override
  String get captureSettingsAutoSaveHistorySub =>
      'Saves every 30s during capture and seals on stop (off in Incognito)';

  @override
  String get captureSettingsCoreNotReadyCollab =>
      'In collab mode, these apply only to the local core once standalone capture starts.';

  @override
  String get captureSettingsCoreNotReadyLocal =>
      'Protocol and session options are read-only until local capture starts.';

  @override
  String get captureSettingsCoreNotReadyTitle => 'Local Core Not Started';

  @override
  String get captureSettingsDataDirTitle => 'Data Directory';

  @override
  String captureSettingsDiskSummary(
    String total,
    String bodies,
    String history,
  ) {
    return 'Disk usage: $total (Bodies $bodies · History $history)';
  }

  @override
  String get captureSettingsH2 => 'Enable HTTP/2';

  @override
  String get captureSettingsH2Sub =>
      'Supports H2 multiplexing and WebSocket over H2';

  @override
  String get captureSettingsIncognito => 'Incognito Mode';

  @override
  String get captureSettingsIncognitoSub =>
      'Do not persist sensitive history or body cache to disk';

  @override
  String get captureSettingsLimit10k => '10K';

  @override
  String get captureSettingsLimit50k => '50K';

  @override
  String get captureSettingsLimit5k => '5K';

  @override
  String get captureSettingsLimitUnlimited => 'Unlimited';

  @override
  String get captureSettingsMaxFlows => 'Max Flows in Memory';

  @override
  String get captureSettingsMaxFlowsSub =>
      'Oldest flows are evicted above this limit to reduce memory usage.';

  @override
  String get captureSettingsNeedCoreAdjust =>
      'Available once local core is ready';

  @override
  String get captureSettingsNeedCoreSub => 'Requires local embedded core';

  @override
  String get captureSettingsOpenHistory => 'Open History Manager';

  @override
  String get captureSettingsOpenHistorySub =>
      'Browse batches, search, import/export HAR & .flow, and clean up';

  @override
  String get captureSettingsRefreshTip => 'Refresh core config';

  @override
  String captureSettingsRetentionSub(String label) {
    return 'Current: $label · starred batches excluded';
  }

  @override
  String get captureSettingsRetentionTitle => 'History Retention';

  @override
  String get captureSettingsSaveCfgFail =>
      'Failed to save core config. Ensure local core is ready.';

  @override
  String get captureSettingsSaveHttpsFail =>
      'Failed to save HTTPS decryption toggle. Ensure core is ready.';

  @override
  String get captureSettingsSecBasic => 'Basic Capture & Reading';

  @override
  String get captureSettingsSecCacheSticky => 'Cache & Sticky Sessions';

  @override
  String get captureSettingsSecHistory => 'History & Storage';

  @override
  String get captureSettingsSecMemory => 'Memory & Session Limit';

  @override
  String get captureSettingsSecProto => 'Protocols & TLS';

  @override
  String get captureSettingsSkipVerify => 'Ignore upstream cert errors';

  @override
  String get captureSettingsSkipVerifySub =>
      'Allow self-signed/test upstream certs and warn in details';

  @override
  String get captureSettingsStickyAuth => 'Remember & attach Authorization';

  @override
  String get captureSettingsStickyClearBtn => 'Clear Store';

  @override
  String get captureSettingsStickyClearFail => 'Failed to clear';

  @override
  String get captureSettingsStickyCleared => 'Sticky store cleared';

  @override
  String get captureSettingsStickyCookie => 'Remember & attach Cookies';

  @override
  String get captureSettingsStickyEntrySub =>
      'Inspect stored entries, configure target hosts, or clear';

  @override
  String get captureSettingsStickyHosts =>
      'Target hosts (comma-separated, empty for all)';

  @override
  String get captureSettingsStickySaved => 'Sticky settings saved';

  @override
  String captureSettingsStickySub(int cookies, int auths) {
    return 'In memory: $cookies Cookie(s) · $auths Auth host(s)';
  }

  @override
  String get captureSettingsStickyTitle => 'Sticky Cookie / Auth';

  @override
  String get captureSettingsStripAltSvc => 'Strip Alt-Svc (Suppress HTTP/3)';

  @override
  String get captureSettingsStripAltSvcSub =>
      'Removes Alt-Svc header to prevent QUIC upgrades bypassing capture';

  @override
  String get captureSettingsTitle => 'Capture & Protocols';

  @override
  String get captureSettingsTlsLegacy => 'Legacy TLS 1.0 / 1.1';

  @override
  String get captureSettingsTlsLegacySub =>
      'Enable only when debugging handshake failures on old servers';

  @override
  String get certBadgeModule => 'Module';

  @override
  String get certBadgeNotInstalled => 'Not Installed';

  @override
  String get certBadgeSystem => 'System';

  @override
  String get certBadgeUser => 'User Only';

  @override
  String certCleanAllStaleMsg(int count) {
    return 'Delete all $count expired or orphaned certificate(s)?';
  }

  @override
  String get certCleanOrphanBtn => 'Clean Orphaned';

  @override
  String certCleanStaleDesc(int count) {
    return 'Removing $count expired/orphaned cert(s). Active local, paired desktop & third-party CAs are kept:';
  }

  @override
  String get certCleanStaleShortTitle => 'Clean Stale CAs';

  @override
  String get certCleanStaleTitle => 'Clean Stale Certificates';

  @override
  String get certConfirmClean => 'Clean';

  @override
  String get certCopiedSha256 => 'Copied local CA SHA-256 fingerprint';

  @override
  String certDeleteErr(String err) {
    return 'Delete failed: $err';
  }

  @override
  String get certDeleteThisCert => 'Delete cert';

  @override
  String get certDeleteTitle => 'Delete Certificate';

  @override
  String get certDeletedOne => 'Certificate deleted';

  @override
  String get certDetailsSubHint => 'View fingerprint or manage module certs';

  @override
  String certDetailsSubMeta(String file, String date) {
    return '$file · Expires $date';
  }

  @override
  String get certDetailsTitle => 'Local CA Details & Module Certs';

  @override
  String get certExpiredShort => 'Expired';

  @override
  String certExpiresTag(String date, String tag) {
    return 'Exp $date · $tag';
  }

  @override
  String get certExportP12Btn => 'Export P12';

  @override
  String certExportP12Ex(String err) {
    return 'P12 export error: $err';
  }

  @override
  String get certExportP12Fail => 'Failed to export P12. Ensure core is ready.';

  @override
  String certExportedDeskMsg(String name) {
    return 'Exported \"$name\" CA. Finish installing in the system prompt.';
  }

  @override
  String certExportedLocalMsg(String path) {
    return 'Exported local CA to $path. Finish installing in the system prompt.';
  }

  @override
  String get certExportedP12 => 'Exported qing-ca.p12 & opened share';

  @override
  String get certFlashModule => 'Flash Module';

  @override
  String get certForceDeleteBtn => 'Force Delete';

  @override
  String get certForceDeleteShort => 'Force delete active CA';

  @override
  String get certForceDeleteTitle => 'Danger: Delete Active Root CA';

  @override
  String certForceDeleteWarn(String cn, String file, String role) {
    return 'Warning: \"$cn\" ($file) is an active $role.\n\nForce deleting breaks HTTPS decryption until reinstalled. Continue?';
  }

  @override
  String get certHotAppendModule => 'Add to Module';

  @override
  String get certInstallDeskFail => 'Failed to install desktop CA';

  @override
  String certInstallFailErr(String err) {
    return 'Install failed: $err';
  }

  @override
  String certInstalledDeskOk(String name) {
    return '\"$name\" CA installed';
  }

  @override
  String get certLocalAvailableTag => 'Ready';

  @override
  String get certLocalCaShort => 'Local CA';

  @override
  String get certLocalCardDesc =>
      'Used solely for standalone HTTPS decryption. With the CA module, it coexists with multiple desktop CAs.';

  @override
  String get certLocalCardTitle => 'Device Standalone Root CA';

  @override
  String get certLocalDecoupledNote =>
      'Standalone mode always uses its own root CA, coexisting independently with desktop CAs.';

  @override
  String get certLocalExpiredWarn =>
      'Local root CA expired. Regenerate and reinstall it for HTTPS.';

  @override
  String get certLocalReady => 'Local Root CA Ready';

  @override
  String get certManualRebootHint =>
      'Please reboot manually to activate the module';

  @override
  String get certModOpFail => 'CA module operation failed';

  @override
  String get certModOpOk => 'CA module updated';

  @override
  String certModuleActiveVer(String ver) {
    return 'CA Module Active ($ver)';
  }

  @override
  String certModuleCertsSec(int count) {
    return 'Module Certificates ($count)';
  }

  @override
  String get certModuleNotMounted =>
      'CA module exists but isn\'t mounted. Reboot or re-apply below.';

  @override
  String get certModuleRebootHint =>
      'CA module flashed. Reboot to take permanent effect.';

  @override
  String get certNoRootDetected => 'No Root detected';

  @override
  String get certNoStale => 'No expired or orphaned certificates';

  @override
  String get certNoSuHint =>
      'Tip: Grant Root in Magisk/KernelSU/emulator if su is not detected.';

  @override
  String certNormalDeleteMsg(String cn, String file, String role) {
    return 'Delete \"$cn\" ($file · $role) permanently from module and system stores?';
  }

  @override
  String get certOneTapClean => 'Clean All';

  @override
  String get certOpt1Desc =>
      'Uses the qing-cert-magisk module to coexist local and desktop CAs. After one reboot, updates apply instantly.';

  @override
  String certOpt1FlashBtn(String ver) {
    return 'Flash CA Module with Local CA ($ver)';
  }

  @override
  String get certOpt1HotAddBtn => 'Hot-add Local CA to Module (no reboot)';

  @override
  String get certOpt1Title => 'Option 1: CA Module (Recommended · Coexist)';

  @override
  String get certOpt1UpgradeBtn => 'Upgrade Module & Add Local CA';

  @override
  String get certOpt2BtnNoSu => 'Try Root Inject (su not detected)';

  @override
  String get certOpt2BtnReady => 'Inject Local System CA via Root';

  @override
  String get certOpt2Desc =>
      'Injects local CA directly into system store (APEX tmpfs on Android 14+, no reboot; ideal for emulators).';

  @override
  String get certOpt2Title => 'Option 2: Root Direct System Install (Temp)';

  @override
  String get certOpt3Btn => 'Install User CA (.crt)';

  @override
  String get certOpt3Desc =>
      'Works with browsers and debug apps trusting user CAs. Exports to Downloads and opens installer.';

  @override
  String get certOpt3Title => 'Option 3: Non-Root User CA';

  @override
  String get certPairedDeskSec => 'Paired Desktop CAs (Coexist)';

  @override
  String get certPairedDeskSub => 'Trust desktop root CA for collab HTTPS';

  @override
  String get certPermanentTag => 'Permanent';

  @override
  String get certRebootBtn => 'Reboot';

  @override
  String get certRebootMsg => 'Reboot now to activate the CA module?';

  @override
  String get certRebootTitle => 'Reboot Now';

  @override
  String get certRefreshStatusTip => 'Re-check certificate status';

  @override
  String get certRegenBtn => 'Regenerate';

  @override
  String certRegenFail(String err) {
    return 'Regenerate failed: $err';
  }

  @override
  String get certRegenFullBtn => 'Regenerate Root CA';

  @override
  String get certRegenMsg =>
      'Regenerating invalidates the old root CA immediately. You must reinstall it for HTTPS decryption.';

  @override
  String get certRegenOk => 'Regenerated local root CA. Please reinstall.';

  @override
  String get certRegenTitle => 'Regenerate Local Root CA';

  @override
  String get certRoleExpired => 'expired certificate';

  @override
  String get certRoleLocal => 'current local root CA';

  @override
  String certRolePairedDesk(String name) {
    return 'paired desktop CA ($name)';
  }

  @override
  String get certRoleStale => 'orphaned CA';

  @override
  String get certRoleThirdParty => 'third-party CA';

  @override
  String get certRootInstallFail => 'Root install failed';

  @override
  String get certRootSystemBtn => 'Root System';

  @override
  String get certRowModuleHasLocal => 'CA Module (includes local CA)';

  @override
  String get certRowSystemVerified => 'System CA (SHA-256 verified)';

  @override
  String get certRowUserCa => 'User CA (untrusted by some apps)';

  @override
  String certSha256TapCopy(String sha) {
    return 'SHA-256 (tap to copy): $sha';
  }

  @override
  String certStaleBanner(int count) {
    return '$count expired/orphaned certificate(s) found';
  }

  @override
  String certStaleItemMeta(String cn, String file, String date, String state) {
    return '$cn ($file) · Exp $date · $state';
  }

  @override
  String get certStaleOrphanTag => 'Orphaned/legacy';

  @override
  String certSysFileLabel(String file) {
    return 'System cert filename: $file';
  }

  @override
  String get certSysInstallOk => 'System CA installed';

  @override
  String get certSystemActiveVerified => 'System CA Active (SHA-256 verified)';

  @override
  String get certTitle => 'CA Certificates';

  @override
  String get certUserCertBtn => 'User CA';

  @override
  String get collabActiveTag => 'Active';

  @override
  String get collabAddTargetDesc =>
      'No pairing token needed. Enter IP:port (or scan QR / LAN) to detect Qing desktop or save as a generic HTTP proxy.';

  @override
  String get collabAddTargetTitle => 'Add Collab / External Proxy';

  @override
  String get collabAddrHint => 'e.g. 192.168.1.100:8888';

  @override
  String get collabAddrLabel => 'Proxy Address (IP:Port)';

  @override
  String collabAppsSynced(String apps, String icons) {
    return 'Synced to desktop ($apps apps / $icons icons)';
  }

  @override
  String collabAppsUpToDate(String count) {
    return 'Apps & icons up to date ($count)';
  }

  @override
  String get collabBroadcastingHint => 'Broadcasting on LAN for desktop qing…';

  @override
  String get collabCaActiveNote => ' · Root CA already active in module';

  @override
  String get collabCaAutoAddedNote =>
      ' · Auto-added root CA to module (no reboot)';

  @override
  String get collabCaNeedInstallNote =>
      ' · Install this desktop root CA in Cert tab for HTTPS';

  @override
  String get collabConnectBtn => 'Connect';

  @override
  String get collabConnectSaveBtn => 'Connect & Save';

  @override
  String collabConnectedDeskMsg(String name, String hint, String cert) {
    return 'Connected to Qing desktop: $name · $hint$cert';
  }

  @override
  String get collabCurrentActionsSec => 'Active Collab Actions';

  @override
  String get collabCustomNameHint => 'e.g. Office PC / Home Laptop';

  @override
  String get collabCustomNameLabel => 'Custom name (empty = default)';

  @override
  String get collabCustomNameTip => 'Rename';

  @override
  String get collabCustomNameTitle => 'Custom Desktop Name';

  @override
  String collabDefaultNameInfo(String name) {
    return 'Default name: $name';
  }

  @override
  String get collabDeskCapturing => 'Desktop capture running';

  @override
  String get collabDeskStoppedHint =>
      'Desktop capture stopped (auto-starts when you capture)';

  @override
  String get collabDiscStateIdle => 'Ready (idle)';

  @override
  String get collabDiscStateRun => 'Capturing';

  @override
  String get collabErrInvalidAddr => 'Enter a valid IP:port or scan a QR code';

  @override
  String get collabErrNeedPort =>
      'Enter full proxy address with port (e.g. 192.168.1.100:8888)';

  @override
  String get collabLanDiscoveryTitle => 'LAN Auto-Discovery';

  @override
  String get collabNoLanFound =>
      'No desktops discovered. Ensure qing is running on PC or enter IP manually.';

  @override
  String get collabNoteNameHint => 'e.g. Dev PC (auto-detected if empty)';

  @override
  String get collabNoteNameLabel => 'Label (Optional)';

  @override
  String collabOrigName(String name) {
    return 'Original: $name';
  }

  @override
  String collabPushFail(String err) {
    return 'Push failed: $err';
  }

  @override
  String get collabRefreshLanTip => 'Refresh LAN discovery';

  @override
  String get collabRemoveBtn => 'Remove';

  @override
  String get collabRemoveDesktopTip => 'Remove desktop';

  @override
  String collabRemoveErr(String err) {
    return 'Remove failed: $err';
  }

  @override
  String collabRemoveMsg(String name, String addr) {
    return 'Remove \"$name\" ($addr)?';
  }

  @override
  String get collabRemoveTitle => 'Remove Desktop';

  @override
  String collabRemovedFail(String name) {
    return 'Failed to remove \"$name\"';
  }

  @override
  String collabRemovedOk(String name) {
    return 'Removed \"$name\"';
  }

  @override
  String get collabRenameFail => 'Failed to rename';

  @override
  String get collabRescan => 'Rescan';

  @override
  String get collabRestoreDefault => 'Default';

  @override
  String get collabRestoredDefaultName => 'Restored default name';

  @override
  String get collabResyncAppsSub =>
      'Auto incremental sync enabled; tap to force full sync';

  @override
  String collabResyncAppsTitle(String name) {
    return 'Re-sync apps & icons to \"$name\"';
  }

  @override
  String collabSavedExtMsg(String name, String addr) {
    return 'Saved as external proxy: $name ($addr). Works with any HTTP proxy tool; tap Start Capture to forward.';
  }

  @override
  String collabSavedExtToast(String name) {
    return 'Switched to external proxy \"$name\"';
  }

  @override
  String collabSavedSwitchToast(String name) {
    return 'Saved & switched to \"$name\"';
  }

  @override
  String collabSavedTargetsCount(int count) {
    return 'Saved Targets ($count)';
  }

  @override
  String get collabScanQrBtn => 'Scan Desktop QR Code';

  @override
  String get collabSearching => 'Scanning…';

  @override
  String get collabSwitchedCollab => 'Switched to Collab Mode';

  @override
  String get collabSwitchedStandalone => 'Switched to Standalone Mode';

  @override
  String collabSwitchedTarget(String name) {
    return 'Switched target to \"$name\"';
  }

  @override
  String get collabTagExtProxy => 'External Proxy';

  @override
  String get collabTagQingDesktop => 'Qing Desktop';

  @override
  String get collabTitle => 'Desktop Collab';

  @override
  String get collabToggleCollabOff => 'Switch to Collab Mode';

  @override
  String get collabToggleCollabOn => 'Collab mode active (tap for standalone)';

  @override
  String get collabToggleCollabSub =>
      'Rules & network controls use desktop settings in collab mode';

  @override
  String get composerAddHeaders => 'Add Header';

  @override
  String get composerAddMultipart => 'Add Multipart Part';

  @override
  String get composerApiKeyInHeader => 'In Header';

  @override
  String get composerApiKeyInQuery => 'In Query';

  @override
  String get composerApiKeyName => 'Key Name (e.g. X-API-Key)';

  @override
  String get composerApiKeyVal => 'Key Value';

  @override
  String get composerAuthNone => 'No Auth';

  @override
  String get composerAuthTab => 'Auth';

  @override
  String composerBatchDesc(int count) {
    return 'Send this request $count times and summarize latency.';
  }

  @override
  String composerBatchDone(int ok, int total, int avg) {
    return 'Batch done: $ok/$total ok · avg ${avg}ms';
  }

  @override
  String composerBatchTimes(int count) {
    return '${count}x';
  }

  @override
  String get composerBatchTitle => 'Batch Send';

  @override
  String get composerBearerHint => 'Token (supports token var)';

  @override
  String get composerBodyInputHint => 'Enter request body…';

  @override
  String get composerBodyTab => 'Body';

  @override
  String get composerBuiltinDynVars => 'Built-in Dynamic Vars';

  @override
  String get composerCancelled => 'Cancelled';

  @override
  String get composerClearCookiesMsg => 'Clear all saved REST cookies?';

  @override
  String get composerClearCookiesTitle => 'Clear Cookie Jar';

  @override
  String get composerClearHistory => 'Clear History';

  @override
  String get composerColFallback => 'Collection';

  @override
  String get composerColHistorySub => 'Persisted in core /api/rest';

  @override
  String get composerColHistoryTitle => 'Collections & History';

  @override
  String get composerCookieJarSub =>
      'Cookies managed automatically by REST engine';

  @override
  String get composerCreateBtn => 'Create';

  @override
  String composerCurrentEnv(String name) {
    return 'Env: $name';
  }

  @override
  String get composerDefaultColName => 'Default Collection';

  @override
  String get composerEmptyRespBody => '<empty body>';

  @override
  String get composerEnvNameLabel => 'Name (e.g. Staging / Prod)';

  @override
  String get composerEnvSub => 'Tap to switch active environment';

  @override
  String get composerEnvTip => 'Environments';

  @override
  String get composerEnvTitle => 'Environments (var)';

  @override
  String get composerFavoriteFallback => 'Saved Request';

  @override
  String get composerFileTag => 'File';

  @override
  String composerHeadersTab(int count) {
    return 'Headers($count)';
  }

  @override
  String get composerImportColOk => 'Collection imported';

  @override
  String get composerImportColTip =>
      'Import Postman / OpenAPI / Qing collection';

  @override
  String get composerImportCurlTitle => 'Import cURL';

  @override
  String get composerImportedCurl => 'cURL imported';

  @override
  String get composerInitVarKey => 'Initial Key';

  @override
  String get composerInitVarVal => 'Initial Value';

  @override
  String get composerJsonSyntaxErr => 'Invalid JSON syntax';

  @override
  String get composerLegacyMigrated => 'Migrated Request';

  @override
  String get composerMenuBatchN => 'Batch Send N Times';

  @override
  String get composerNeedUrl => 'Enter a request URL first';

  @override
  String get composerNewEnvBtn => 'New Env';

  @override
  String get composerNewEnvTitle => 'New Environment';

  @override
  String get composerNoBinPicked => 'No binary file selected';

  @override
  String get composerNoBodySent => 'This request sends no body';

  @override
  String get composerNoColsSub =>
      'Tap bookmark to save or import Postman/OpenAPI.';

  @override
  String get composerNoColsTitle => 'No Collections';

  @override
  String get composerNoCookiesSub =>
      'Set-Cookie responses are recorded automatically.';

  @override
  String get composerNoCookiesTitle => 'No Cookies';

  @override
  String get composerNoExtraAuth => 'No extra auth header';

  @override
  String get composerNoFilePicked => 'No file selected';

  @override
  String get composerNoHistSub => 'Sent requests are recorded automatically.';

  @override
  String get composerNoHistTitle => 'No Send History';

  @override
  String get composerNoSetCookie => 'No Set-Cookie headers';

  @override
  String get composerNone => 'None';

  @override
  String composerParamsTab(int count) {
    return 'Params($count)';
  }

  @override
  String get composerParseFill => 'Parse & Fill';

  @override
  String get composerPassword => 'Password';

  @override
  String get composerReqFailed => 'Request failed';

  @override
  String get composerReqNameLabel => 'Request Name';

  @override
  String get composerRespBodyTab => 'Body';

  @override
  String composerRespHeadersTab(int count) {
    return 'Headers($count)';
  }

  @override
  String get composerSaveCurrentTip => 'Save current request';

  @override
  String get composerSaveToColTitle => 'Save to Collection';

  @override
  String composerSavedToCol(String name) {
    return 'Saved to \"$name\"';
  }

  @override
  String get composerStartSend => 'Start';

  @override
  String composerTabCols(int count) {
    return 'Collections ($count)';
  }

  @override
  String composerTabHist(int count) {
    return 'History ($count)';
  }

  @override
  String get composerTitle => 'REST Composer';

  @override
  String get composerUrlHint => 'https://api.example.com/v1 (supports var)';

  @override
  String get composerUsername => 'Username';

  @override
  String composerVarCount(int count) {
    return '$count var(s)';
  }

  @override
  String get controllerCollabNeedDesktop =>
      'Add a desktop address in the Collab tab first';

  @override
  String get controllerCollabNeedTarget =>
      'Add a desktop or custom proxy address in the Collab tab first';

  @override
  String controllerCollabReconnectFailed(String err) {
    return 'Failed to reconnect to desktop: $err';
  }

  @override
  String get controllerCollabReconnectTitle => 'Qing Collab Reconnect Failed';

  @override
  String get controllerCollabUnreachable =>
      'Cannot connect to desktop or start desktop capture';

  @override
  String get controllerHistoryAutoSave => 'Auto-save';

  @override
  String get controllerHistoryStopSave => 'Stop capture';

  @override
  String controllerKernelInitFailed(String err) {
    return 'Failed to initialize local core: $err';
  }

  @override
  String get controllerKernelNotReadyLater =>
      'Local capture core not ready. Please try again later.';

  @override
  String get controllerKernelNotReadyRetry =>
      'Local capture core not ready. Tap to retry.';

  @override
  String controllerRefreshFlowsFailed(String err) {
    return 'Failed to refresh traffic list: $err';
  }

  @override
  String controllerStartErr(String err) {
    return 'Error starting capture: $err';
  }

  @override
  String get controllerStartFailed => 'Failed to start capture';

  @override
  String controllerStopFailed(String err) {
    return 'Failed to stop capture: $err';
  }

  @override
  String get controllerSwitchDesktopFailed => 'Failed to switch desktop';

  @override
  String controllerSyncBpErr(String err) {
    return 'Failed to sync breakpoints: $err';
  }

  @override
  String controllerSyncBpMerge(int count) {
    return 'Breakpoint +$count';
  }

  @override
  String get controllerSyncBpReadErr =>
      'Failed to read local breakpoints; merge cancelled to avoid overwriting.';

  @override
  String controllerSyncBpReplace(int count) {
    return 'Breakpoint $count (replace)';
  }

  @override
  String controllerSyncDone(String summary) {
    return 'Synced to device: $summary';
  }

  @override
  String get controllerSyncEmpty => 'No rule modules selected to sync';

  @override
  String controllerSyncFailed(String err) {
    return 'Sync failed: $err';
  }

  @override
  String get controllerSyncFetchFailed =>
      'Unable to fetch desktop rules. Check your network.';

  @override
  String controllerSyncGwErr(String err) {
    return 'Failed to sync gateway rules: $err';
  }

  @override
  String controllerSyncGwMerge(int count) {
    return 'Gateway +$count';
  }

  @override
  String get controllerSyncGwReadErr =>
      'Failed to read local gateway rules; merge cancelled to avoid overwriting.';

  @override
  String controllerSyncGwReplace(int count) {
    return 'Gateway $count (replace)';
  }

  @override
  String get controllerSyncHlDone => 'Auto-Highlight';

  @override
  String controllerSyncHlErr(String err) {
    return 'Failed to sync auto-highlight: $err';
  }

  @override
  String get controllerSyncNotCollab => 'Not connected to desktop collab mode';

  @override
  String controllerSyncRewriteErr(String err) {
    return 'Failed to sync rewrite rules: $err';
  }

  @override
  String get controllerSyncRewriteFolderErr =>
      'Failed to save local rewrite folder config';

  @override
  String controllerSyncRewriteMerge(int count) {
    return 'Rewrite +$count';
  }

  @override
  String get controllerSyncRewriteReadErr =>
      'Failed to read local rewrite rules; merge cancelled to avoid overwriting.';

  @override
  String controllerSyncRewriteReplace(int count) {
    return 'Rewrite $count (replace)';
  }

  @override
  String get controllerSyncSslDone => 'SSL Proxying';

  @override
  String controllerSyncSslErr(String err) {
    return 'Failed to sync SSL proxying: $err';
  }

  @override
  String controllerSyncThErr(String err) {
    return 'Failed to sync throttle profiles: $err';
  }

  @override
  String controllerSyncThMerge(int count) {
    return 'Throttle +$count';
  }

  @override
  String get controllerSyncThReadErr =>
      'Failed to read local throttle config; merge cancelled to avoid overwriting.';

  @override
  String controllerSyncThReplace(int count) {
    return 'Throttle $count (replace)';
  }

  @override
  String get controllerUnknownApp => 'Unknown App';

  @override
  String diagnosticsClipDiskLine(String total, String bodies, String history) {
    return '\nDisk: $total (Bodies $bodies · History $history)';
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
    return 'Mode: $mode\nCore: $core\nLocal API: $api\nLocal Proxy: $proxy\nTUN: $tun (Active $active / Total $total)\nNetwork: $net\nOverlay: $overlay · Breakpoints: $bp$disk';
  }

  @override
  String get diagnosticsCopied => 'Copied core diagnostics';

  @override
  String get diagnosticsCopyFullBtn => 'Copy Full Diagnostics';

  @override
  String get diagnosticsCopyTip => 'Copy diagnostics';

  @override
  String get diagnosticsDiskBodies => 'Body Cache';

  @override
  String get diagnosticsDiskEmptyCoreOff =>
      'Local core stopped. Start it to view body cache and history usage.';

  @override
  String get diagnosticsDiskEmptyCoreOn =>
      'Disk usage unavailable. Tap refresh to retry.';

  @override
  String get diagnosticsDiskHistory => 'History Archive';

  @override
  String get diagnosticsDiskTotal => 'Total Disk Usage';

  @override
  String get diagnosticsHeroReady => 'Qing Core Ready';

  @override
  String get diagnosticsHeroStopped => 'Qing Core Stopped';

  @override
  String diagnosticsHeroTunOff(int count) {
    return 'TUN inactive · $count total';
  }

  @override
  String diagnosticsHeroTunOn(int count) {
    return 'TUN running · $count active';
  }

  @override
  String get diagnosticsLblConns => 'Connections';

  @override
  String get diagnosticsLblCore => 'Core Status';

  @override
  String get diagnosticsLblLocalApi => 'Local API';

  @override
  String get diagnosticsLblLocalProxy => 'Local Proxy';

  @override
  String get diagnosticsLblMode => 'Mode';

  @override
  String get diagnosticsLblNet => 'Underlying Network';

  @override
  String get diagnosticsLblOverlay => 'Overlay';

  @override
  String get diagnosticsLblPendingBp => 'Pending Breakpoints';

  @override
  String get diagnosticsLblTun => 'TUN Status';

  @override
  String get diagnosticsModeCollabShort => 'Collab';

  @override
  String get diagnosticsModeLocalShort => 'Local';

  @override
  String get diagnosticsRefreshTip => 'Refresh status';

  @override
  String get diagnosticsSecDisk => 'Disk & Cache Usage';

  @override
  String get diagnosticsSecMetrics => 'Runtime Metrics';

  @override
  String get diagnosticsTitle => 'Core Status & Diagnostics';

  @override
  String get diagnosticsValCollab => 'Collab Mode';

  @override
  String diagnosticsValCollabAddr(String addr) {
    return 'Collab ($addr)';
  }

  @override
  String diagnosticsValConns(int active, int total) {
    return 'Active $active / Total $total';
  }

  @override
  String get diagnosticsValDetecting => 'Detecting';

  @override
  String get diagnosticsValLocal => 'Local Standalone';

  @override
  String get diagnosticsValOverlayOff => 'Closed';

  @override
  String get diagnosticsValOverlayOn => 'Visible';

  @override
  String diagnosticsValPendingBp(int count) {
    return '$count';
  }

  @override
  String get dnsEmptySub =>
      'Only standard DNS or DoH binary queries/responses are supported.';

  @override
  String get dnsEmptyTitle => 'No DNS payload parsed';

  @override
  String get dnsSecDetail => 'DNS Details';

  @override
  String get dnsSecRawJson => 'Raw JSON';

  @override
  String get filterUnnamed => 'Untitled Filter';

  @override
  String get flowDetailAttrApp => 'App';

  @override
  String get flowDetailAttrClientAddr => 'Client Addr';

  @override
  String get flowDetailAttrConnStream => 'Conn / Stream ID';

  @override
  String get flowDetailAttrDuration => 'Duration';

  @override
  String get flowDetailAttrError => 'Error';

  @override
  String flowDetailAttrFailed(String err) {
    return 'Failed: $err';
  }

  @override
  String get flowDetailAttrGateway => 'Gateway Action';

  @override
  String get flowDetailAttrInProgress => 'In progress';

  @override
  String get flowDetailAttrMethod => 'Method';

  @override
  String get flowDetailAttrProtocol => 'Protocol';

  @override
  String get flowDetailAttrReplayed => 'Replayed';

  @override
  String get flowDetailAttrReqSize => 'Request Size';

  @override
  String get flowDetailAttrReqType => 'Req Content-Type';

  @override
  String get flowDetailAttrRespSize => 'Response Size';

  @override
  String get flowDetailAttrRespType => 'Resp Content-Type';

  @override
  String get flowDetailAttrServerAddr => 'Server Addr';

  @override
  String flowDetailAttrSizeBreakdown(String total, String hdr, String body) {
    return '$total (Hdr $hdr + Body $body)';
  }

  @override
  String get flowDetailAttrSource => 'Source';

  @override
  String get flowDetailAttrStatus => 'Status';

  @override
  String get flowDetailAttrTime => 'Start Time';

  @override
  String get flowDetailAttrTotalSize => 'Total Size';

  @override
  String get flowDetailBinB64Invalid => 'Binary Base64 invalid or truncated';

  @override
  String flowDetailBinInvalidTextHint(int len) {
    return 'Binary body (invalid/truncated Base64, len $len).';
  }

  @override
  String flowDetailBinNoTextHint(int len, String imgHint) {
    return 'Binary body ($len B). Switch to Hex$imgHint or tap Copy for Base64.';
  }

  @override
  String flowDetailBinaryBodyHint(String size, int len, String tab) {
    return '<Binary body · $size · Base64 length $len. Switch to $tab tab for Hex or Image view>';
  }

  @override
  String get flowDetailBodyTruncatedHint =>
      'Large body truncated in lightweight preview.';

  @override
  String get flowDetailCopiedBase64 => 'Copied Base64 body';

  @override
  String get flowDetailCopiedBody => 'Copied body';

  @override
  String get flowDetailCopiedCookie => 'Copied Cookie';

  @override
  String get flowDetailCopiedCurl => 'Copied cURL command';

  @override
  String get flowDetailCopiedFormField => 'Copied form field';

  @override
  String get flowDetailCopiedHex => 'Copied Hex body';

  @override
  String get flowDetailCopiedJson => 'Copied JSON';

  @override
  String get flowDetailCopiedRawReq => 'Copied raw request';

  @override
  String get flowDetailCopiedRawResp => 'Copied raw response';

  @override
  String get flowDetailDecodeErrEmpty => 'Decode failed or empty data';

  @override
  String flowDetailDecodeResultTitle(String kind) {
    return '$kind Decoded';
  }

  @override
  String get flowDetailDiffBaseSetTip =>
      'Baseline set. Choose Diff with Baseline on another flow.';

  @override
  String get flowDetailEditReplayTip => 'Edit & Replay';

  @override
  String get flowDetailEmbeddedJson => 'Embedded JSON';

  @override
  String get flowDetailEmbeddedJsonSub => 'Formatted embedded JSON preview';

  @override
  String get flowDetailExportFlowOnlyLive =>
      '.flow export requires a live or history-batch flow';

  @override
  String get flowDetailExportHarOnlyLive =>
      'HAR export requires a live or history-batch flow';

  @override
  String get flowDetailExportedFlowShare =>
      'Exported .flow & opened share sheet';

  @override
  String get flowDetailExportedHarShare => 'Exported HAR & opened share sheet';

  @override
  String get flowDetailFieldDefault => 'field';

  @override
  String get flowDetailFmtJsonTip => 'Pretty-print JSON';

  @override
  String flowDetailFormFieldTitle(String name) {
    return 'Form field \"$name\"';
  }

  @override
  String flowDetailHexTruncated(int len) {
    return '… ($len bytes total, showing first 4KB)';
  }

  @override
  String get flowDetailHighlightSub => 'Syncs with list view and desktop rules';

  @override
  String get flowDetailHighlightTitle => 'Set Flow Highlight';

  @override
  String get flowDetailHitBreakpoint => 'Breakpoint';

  @override
  String flowDetailHitCount(int count) {
    return '$count hit(s)';
  }

  @override
  String get flowDetailHitGate => 'Gateway';

  @override
  String get flowDetailHitMapLocal => 'Map Local';

  @override
  String get flowDetailHitMirror => 'Mirror';

  @override
  String get flowDetailHitRewrite => 'Rewrite';

  @override
  String get flowDetailHitScript => 'Script';

  @override
  String get flowDetailImageB64Invalid => 'Image Base64 invalid or truncated';

  @override
  String get flowDetailImageDecodeFail => 'Failed to decode image';

  @override
  String flowDetailImageMetaHint(String ct, String size) {
    return '$ct$size (tap to zoom)';
  }

  @override
  String get flowDetailImagePreview => 'Image Preview';

  @override
  String flowDetailJwtExpSub(String state, String time) {
    return '$state · Expires $time';
  }

  @override
  String get flowDetailJwtExpired => 'Expired';

  @override
  String get flowDetailJwtNoExp => 'No exp claim';

  @override
  String get flowDetailJwtResultTitle => 'Decoded JWT';

  @override
  String get flowDetailJwtValid => 'Valid';

  @override
  String flowDetailLoadDetailErr(String err) {
    return 'Failed to load details: $err';
  }

  @override
  String get flowDetailLoadFullBody => 'Load Full Body';

  @override
  String get flowDetailLoadFullBodyFail =>
      'Failed to load full body (may not be cached or cleaned)';

  @override
  String get flowDetailMenuCodeGen21 => 'Generate Code (21 langs)';

  @override
  String get flowDetailMenuCopyCurl => 'Copy cURL';

  @override
  String get flowDetailMenuExportFlow => 'Export .flow';

  @override
  String get flowDetailMenuExportHar => 'Export HAR';

  @override
  String get flowDetailMenuHighlight => 'Highlight';

  @override
  String get flowDetailMenuJwt => 'Inspect JWT';

  @override
  String get flowDetailMenuNewBp => 'Create Breakpoint Rule';

  @override
  String get flowDetailMenuNewGw => 'Create Gateway Rule';

  @override
  String get flowDetailMenuNewRw => 'Create Rewrite Rule';

  @override
  String get flowDetailMenuNewTh => 'Create Throttle Rule';

  @override
  String get flowDetailModeAutoJson => 'Auto/JSON';

  @override
  String get flowDetailModeJsonTree => 'JSON Tree';

  @override
  String get flowDetailModeText => 'Plain Text';

  @override
  String get flowDetailMsgPackErr => 'Failed to decode as MessagePack';

  @override
  String get flowDetailMultipartErr => 'Unable to parse Multipart parts';

  @override
  String flowDetailMultipartFile(String name) {
    return 'File: $name';
  }

  @override
  String get flowDetailNoBody => 'No body content';

  @override
  String get flowDetailNoJwtFound => 'No JWT detected in headers or body';

  @override
  String get flowDetailNone => 'None';

  @override
  String get flowDetailNoteHint => 'Enter note (empty to clear)';

  @override
  String get flowDetailNoteTitle => 'Flow Note';

  @override
  String get flowDetailOrImageView => ' or Image';

  @override
  String get flowDetailProtoCfgHint => 'JSON for /api/proto/config';

  @override
  String get flowDetailProtoCfgSaved => 'Saved .proto schema config';

  @override
  String get flowDetailProtoCfgTitle => 'Manage .proto Schema Config';

  @override
  String get flowDetailQueryLabel => 'Query Params';

  @override
  String get flowDetailRawReqTitle => 'Raw Request';

  @override
  String get flowDetailRawRespTitle => 'Raw Response';

  @override
  String flowDetailReplayOkDetail(int code, int ms) {
    return 'Replayed: $code · ${ms}ms';
  }

  @override
  String get flowDetailReplayTip => 'Replay';

  @override
  String get flowDetailSecAttrs => 'Attributes';

  @override
  String flowDetailSecEarlyHints(int count) {
    return 'Early Hints ($count)';
  }

  @override
  String flowDetailSecForm(int count) {
    return 'Form Data ($count)';
  }

  @override
  String flowDetailSecHits(int count) {
    return 'Interceptor Hits ($count)';
  }

  @override
  String flowDetailSecNotes(int count) {
    return 'Notes ($count)';
  }

  @override
  String flowDetailSecQuery(int count) {
    return 'Query Params ($count)';
  }

  @override
  String flowDetailSecReqBody(String size) {
    return 'Request Body ($size)';
  }

  @override
  String flowDetailSecReqHeaders(int count) {
    return 'Request Headers ($count)';
  }

  @override
  String flowDetailSecReqTrailers(int count) {
    return 'Request Trailers ($count)';
  }

  @override
  String flowDetailSecRespBody(String size) {
    return 'Response Body ($size)';
  }

  @override
  String flowDetailSecRespHeaders(int count) {
    return 'Response Headers ($count)';
  }

  @override
  String flowDetailSecRespTrailers(int count) {
    return 'Response Trailers ($count)';
  }

  @override
  String get flowDetailSecTiming => 'Timing';

  @override
  String get flowDetailSecTls => 'TLS & Server Cert';

  @override
  String get flowDetailStatDuration => 'Time';

  @override
  String get flowDetailSummaryFallback =>
      'Full details not found; showing summary';

  @override
  String get flowDetailTabOverview => 'Overview';

  @override
  String get flowDetailTabRaw => 'Raw';

  @override
  String get flowDetailTabRequest => 'Request';

  @override
  String get flowDetailTabResponse => 'Response';

  @override
  String get flowDetailTabSse => 'SSE';

  @override
  String get flowDetailTabWs => 'WS';

  @override
  String flowDetailTimeRecv(int ms) {
    return 'Recv ${ms}ms';
  }

  @override
  String flowDetailTimeSend(int ms) {
    return 'Send ${ms}ms';
  }

  @override
  String flowDetailTimeWait(int ms) {
    return 'Wait ${ms}ms';
  }

  @override
  String get flowDetailTlsCipher => 'Cipher Suite';

  @override
  String get flowDetailTlsCn => 'Server Cert CN';

  @override
  String get flowDetailTlsCopyLabel => 'TLS info';

  @override
  String get flowDetailTlsHandshakeErr => 'Handshake Error';

  @override
  String get flowDetailTlsIssuer => 'Issuer';

  @override
  String get flowDetailTlsNotAfter => 'Expires';

  @override
  String get flowDetailTlsVersion => 'TLS Version';

  @override
  String get flowDetailTlsWarning => 'Cert Warning';

  @override
  String get flowDetailUnknownSize => 'unknown size';

  @override
  String get flowDetailView => 'View';

  @override
  String flowDiffBinaryPlaceholder(String size) {
    return '[Binary content · ~$size]';
  }

  @override
  String get flowDiffDisableJsonFmt => 'Disable JSON format';

  @override
  String get flowDiffEnableJsonFmt => 'Enable JSON format';

  @override
  String get flowDiffHeadOverview => 'URL / Method / Status / Time / Size';

  @override
  String get flowDiffHeadReqBody => 'Request Body Diff';

  @override
  String get flowDiffHeadReqHeaders => 'Request Headers Diff';

  @override
  String get flowDiffHeadRespBody => 'Response Body Diff';

  @override
  String get flowDiffHeadRespHeaders => 'Response Headers Diff';

  @override
  String flowDiffLoadErr(String err) {
    return 'Failed to load flow details: $err';
  }

  @override
  String flowDiffMissingFullBanner(String side) {
    return 'Full details missing for $side; showing summary.';
  }

  @override
  String get flowDiffOnlyChanges => 'Changes only';

  @override
  String get flowDiffShowAllLines => 'Show all lines';

  @override
  String get flowDiffSideA => 'Side A';

  @override
  String get flowDiffSideB => 'Side B';

  @override
  String get flowDiffSideBoth => 'Both sides';

  @override
  String get flowDiffSummaryOnlyPlaceholder =>
      '[Body not loaded in summary · open detail view to load full body]';

  @override
  String get flowDiffSwapTip => 'Swap A/B';

  @override
  String get flowDiffTabOverview => 'Overview';

  @override
  String get flowDiffTabReqBody => 'Req Body';

  @override
  String get flowDiffTabReqHeaders => 'Req Headers';

  @override
  String get flowDiffTabRespBody => 'Resp Body';

  @override
  String get flowDiffTabRespHeaders => 'Resp Headers';

  @override
  String get flowDiffTitle => 'Flow Diff';

  @override
  String get gatewayActAllow => 'Allow Only';

  @override
  String get gatewayActBlockIn => 'Block (In)';

  @override
  String get gatewayActBlockOut => 'Block (Out)';

  @override
  String get gatewayActBlockShort => 'Block';

  @override
  String get gatewayActBypass => 'Bypass';

  @override
  String get gatewayActSuspendIn => 'Suspend (In)';

  @override
  String get gatewayActSuspendOut => 'Suspend (Out)';

  @override
  String get gatewayActionPolicyLabel => 'Action';

  @override
  String get gatewayAddTarget => 'Add Target';

  @override
  String get gatewayBarMove => 'Move';

  @override
  String gatewayBatchDeleteMsg(int count) {
    return 'Delete $count selected rule(s)? This cannot be undone.';
  }

  @override
  String get gatewayBatchDeleteTitle => 'Delete Gateway Rules';

  @override
  String gatewayDefaultNamePrefix(String host) {
    return 'Gateway $host';
  }

  @override
  String get gatewayDeleteFolderTip => 'Delete folder';

  @override
  String gatewayDeleteMsg(String title) {
    return 'Delete rule \"$title\"? This cannot be undone.';
  }

  @override
  String get gatewayDeleteTitle => 'Delete Rule';

  @override
  String gatewayDeletedCount(int count) {
    return 'Deleted $count rule(s)';
  }

  @override
  String get gatewayEditorEditTitle => 'Edit Gateway Rule';

  @override
  String get gatewayEditorNewTitle => 'New Gateway Rule';

  @override
  String get gatewayEmptySub =>
      'Supports L4/L7 Allow, Bypass, Block, and Suspend for domain, IP/CIDR, HTTP & WS.\nPriority: Allow > Bypass > Block > Suspend.';

  @override
  String get gatewayEmptyTitle => 'No Gateway Rules';

  @override
  String get gatewayErrNeedRule =>
      'Add at least one domain, IP/CIDR or URL rule';

  @override
  String get gatewayExportFail => 'Failed to export gateway rules';

  @override
  String get gatewayExportedShare => 'Exported gateway rules & opened share';

  @override
  String get gatewayFallbackName => 'Gateway';

  @override
  String gatewayFolderEnabledRatio(int enabled, int total) {
    return '$enabled / $total enabled';
  }

  @override
  String get gatewayFolderLabel => 'Folder';

  @override
  String get gatewayFoldersSub => 'Create, toggle, reorder, rename & delete';

  @override
  String get gatewayFoldersTitle => 'Manage Folders';

  @override
  String gatewayImportedCount(String count) {
    return 'Imported $count gateway rule(s)';
  }

  @override
  String get gatewayLayerL4 => 'Net L4';

  @override
  String get gatewayLayerL7 => 'App L7';

  @override
  String get gatewayLayerLabel => 'Layer';

  @override
  String gatewayLoadErrEx(String err) {
    return 'Error loading gateway config: $err';
  }

  @override
  String get gatewayLoadErrLock =>
      'Failed to load gateway config; write locked.';

  @override
  String get gatewayLoadFailTitle => 'Failed to Load Config';

  @override
  String get gatewayMatchTypeLabel => 'Match Type';

  @override
  String get gatewayMenuBatchManage => 'Batch Manage';

  @override
  String get gatewayMenuDelete => 'Delete Rule';

  @override
  String get gatewayMenuEdit => 'Edit Rule';

  @override
  String get gatewayMenuExport => 'Export Config';

  @override
  String get gatewayMenuFolders => 'Manage Folders';

  @override
  String get gatewayMenuImport => 'Import Config';

  @override
  String get gatewayMenuMoveDown => 'Move Down';

  @override
  String get gatewayMenuMoveFolder => 'Move to Folder';

  @override
  String get gatewayMenuMoveUp => 'Move Up';

  @override
  String gatewayMenuSuspendSec(int sec) {
    return 'Suspend Timeout (${sec}s)';
  }

  @override
  String gatewayMoveToFolderTitle(int count) {
    return 'Move $count rule(s) to folder';
  }

  @override
  String get gatewayMoveUpTip => 'Move up';

  @override
  String gatewayMovedTo(String dest) {
    return 'Moved to \"$dest\"';
  }

  @override
  String get gatewayNewFolderLabel => 'New folder name';

  @override
  String get gatewayNoFolders => 'No folders yet.';

  @override
  String get gatewayNoMatchSub => 'Clear search or switch folders.';

  @override
  String get gatewayNoMatchTitle => 'No Matching Rules';

  @override
  String get gatewayRenameFolderTitle => 'Rename Folder';

  @override
  String get gatewayRenameTitle => 'Rename Rule';

  @override
  String get gatewayRootShort => 'Root';

  @override
  String get gatewayRootUngrouped => 'Root (Ungrouped)';

  @override
  String get gatewayRuleNameLabel => 'Rule Name';

  @override
  String get gatewaySaveBlocked => 'Gateway config not loaded; write blocked.';

  @override
  String gatewaySaveErr(String err) {
    return 'Failed to save gateway config: $err';
  }

  @override
  String get gatewaySaveRuleBtn => 'Save Rule';

  @override
  String get gatewaySearchHint => 'Search name, host/IP/URL, action or folder…';

  @override
  String gatewaySelectedCount(int count) {
    return '$count selected';
  }

  @override
  String get gatewayShowBlocked => 'Show blocked traffic in capture list';

  @override
  String get gatewayStateDisable => 'Disabled';

  @override
  String get gatewayStateEnable => 'Enabled';

  @override
  String get gatewaySuspendDesc =>
      'Holds matching connections for N seconds to simulate timeouts (default 60s).';

  @override
  String gatewaySuspendSaved(int sec) {
    return 'Suspend timeout set to ${sec}s';
  }

  @override
  String get gatewaySuspendSecLabel => 'Seconds';

  @override
  String get gatewaySuspendTitle => 'Suspend Timeout';

  @override
  String gatewayTargetsSec(int count) {
    return 'Match Targets ($count)';
  }

  @override
  String get gatewayTitle => 'Gateway';

  @override
  String gatewayToggledCount(String state, int count) {
    return '$state $count rule(s)';
  }

  @override
  String get gatewayTypeDomain => 'Domain';

  @override
  String get gatewayUnitSec => 's';

  @override
  String get gatewayWildcardHint => 'Wildcard * ?';

  @override
  String highlightClearColor(String label) {
    return 'Clear $label';
  }

  @override
  String get highlightColorBlue => 'Blue';

  @override
  String get highlightColorCyan => 'Cyan';

  @override
  String get highlightColorGreen => 'Green';

  @override
  String get highlightColorRed => 'Red';

  @override
  String get highlightColorStrike => 'Strikethrough';

  @override
  String get highlightColorYellow => 'Yellow';

  @override
  String get highlightDesc =>
      'Matched in priority order (Red > Yellow > Green > Blue > Teal > Strike), first match wins. AND across categories, OR within a category. Manual highlights are preserved.';

  @override
  String get highlightLoadErrLock =>
      'Failed to load rules. Save locked to prevent overwriting.';

  @override
  String get highlightLoadFailSub =>
      'Ensure the local capture core is running.';

  @override
  String get highlightLoadFailTitle => 'Failed to Load Highlight Rules';

  @override
  String get highlightSaveApplyBtn => 'Save & Apply';

  @override
  String get highlightSaveApplyTip => 'Save & apply retroactively';

  @override
  String get highlightSavedApplied => 'Auto-highlight rules saved & applied';

  @override
  String get highlightSecContentType => 'Content-Type';

  @override
  String get highlightSecInterceptor => 'Interceptor Hit';

  @override
  String get highlightSecMethod => 'Method';

  @override
  String get highlightSecStatus => 'Status Code';

  @override
  String get highlightTitle => 'Auto-Highlight Rules';

  @override
  String get highlightTypeAudio => 'Audio';

  @override
  String get highlightTypeBinary => 'Binary';

  @override
  String get highlightTypeFont => 'Font';

  @override
  String get highlightTypeForm => 'Form';

  @override
  String get highlightTypeImage => 'Image';

  @override
  String get highlightTypeText => 'Text';

  @override
  String get highlightTypeVideo => 'Video';

  @override
  String get historyActionCleanup => 'Clean';

  @override
  String get historyActionExport => 'Export';

  @override
  String get historyActionImport => 'Import';

  @override
  String get historyActionSnapshot => 'Snapshot';

  @override
  String get historyAutoSaveSub => 'Saves every 30s · seals on stop';

  @override
  String get historyAutoSaveTitle => 'Auto-save History';

  @override
  String get historyBatchDeleteBtn => 'Delete Selected';

  @override
  String historyBatchDeleteMsg(int count) {
    return 'Delete $count selected batch(es)? This cannot be undone.';
  }

  @override
  String get historyBatchDeleteTitle => 'Delete Selected Batches';

  @override
  String historyBatchFallback(String id) {
    return 'Batch $id';
  }

  @override
  String get historyBatchManageTip => 'Batch manage';

  @override
  String get historyBatchNameLabel => 'Batch Name';

  @override
  String get historyChipErr => '4xx/Err';

  @override
  String get historyChipHl => 'Highlight';

  @override
  String get historyCleanExpiredForever =>
      'Retention is Forever; nothing expires automatically';

  @override
  String historyCleanExpiredSub(String label) {
    return 'Remove unstarred batches older than $label';
  }

  @override
  String get historyCleanExpiredTitle => 'Clean Expired Batches Now';

  @override
  String get historyCleanFail => 'Cleanup failed';

  @override
  String historyCleanedCount(int n) {
    return 'Cleaned $n expired batch(es)';
  }

  @override
  String historyCleanupSub(int total, int star, String size) {
    return '$total batch(es) ($star starred) · $size';
  }

  @override
  String get historyCleanupTitle => 'Cleanup & Maintenance';

  @override
  String historyClearFail(String err) {
    return 'Clear failed: $err';
  }

  @override
  String get historyClearSub =>
      'Keeps starred batches by default (same as desktop)';

  @override
  String historyClearedAll(int removed) {
    return 'Cleared $removed history batch(es)';
  }

  @override
  String historyClearedKeepStar(int removed, int star) {
    return 'Deleted $removed batch(es) ($star starred kept)';
  }

  @override
  String get historyCollabNotice =>
      'Collab mode · showing local device history only.';

  @override
  String get historyCoreStoppedNotice =>
      'Local core stopped. Start capture to view and manage history.';

  @override
  String historyCountItems(int count) {
    return '$count';
  }

  @override
  String get historyDeepSearchTip => 'Deep full-text search (headers/body)';

  @override
  String historyDeleteBatchMsg(String title, int count) {
    return 'Delete batch \"$title\" ($count flows)? This cannot be undone.';
  }

  @override
  String get historyDeleteBatchTitle => 'Delete Batch';

  @override
  String get historyDeleteFail => 'Delete failed';

  @override
  String get historyDeleteFlowMsg => 'Remove this flow from the current batch?';

  @override
  String get historyDeleteFlowTitle => 'Delete Flow';

  @override
  String get historyDeleteFromBatch => 'Remove from batch';

  @override
  String get historyDeletedBatch => 'Batch deleted';

  @override
  String historyDeletedCount(int count) {
    return 'Deleted $count batch(es)';
  }

  @override
  String get historyEditRemarkTitle => 'Edit Note';

  @override
  String get historyEmptyBatchesSub =>
      'Enable auto-save or tap Snapshot to archive flows.';

  @override
  String get historyEmptyBatchesTitle => 'No history batches yet';

  @override
  String get historyExitSelectTip => 'Exit selection';

  @override
  String get historyExportArchiveTip => 'Export archive';

  @override
  String historyExportBatchNamed(String label) {
    return 'Export \"$label\"';
  }

  @override
  String get historyExportBatchTitle => 'Export Batch';

  @override
  String get historyExportCurrentTip => 'Export current capture list';

  @override
  String get historyExportFlowEmpty =>
      '.flow export failed (empty list or core unavailable)';

  @override
  String get historyExportHarEmpty =>
      'HAR export failed (empty list or core unavailable)';

  @override
  String get historyExportShareFlow => 'Export & Share .flow Archive';

  @override
  String get historyExportShareFlowSub =>
      'Preserves highlights, notes, WS/SSE & full metadata';

  @override
  String get historyExportShareHar => 'Export & Share HAR 1.2';

  @override
  String get historyExportShareHarSub =>
      'Standard format compatible with Chrome DevTools / Charles';

  @override
  String get historyExportSheetSub =>
      'Supports HAR 1.2 and full Qing .flow archives';

  @override
  String get historyFilterFlowsHint => 'Filter URL, host, status or note…';

  @override
  String get historyFlowRemarkLabel => 'Flow Note';

  @override
  String historyFlowSavedTo(String path) {
    return '.flow saved to $path';
  }

  @override
  String get historyFlowShared => '.flow archive saved & opened share sheet';

  @override
  String historyHarSavedTo(String path) {
    return 'HAR saved to $path';
  }

  @override
  String get historyHarShared => 'HAR saved & opened share sheet';

  @override
  String historyImportedSub(int count) {
    return '$count flow(s) · tap to browse';
  }

  @override
  String historyImportedTitle(String name) {
    return 'Imported: $name';
  }

  @override
  String historyLoadMore(int loaded, int total) {
    return 'Load more ($loaded/$total)';
  }

  @override
  String get historyLoading => 'Loading…';

  @override
  String get historyMenuDeleteBatch => 'Delete batch';

  @override
  String get historyMenuExportBoth => 'Export HAR / .flow';

  @override
  String get historyMenuRename => 'Rename';

  @override
  String get historyMetricBatches => 'Batches';

  @override
  String get historyMetricDisk => 'Disk Usage';

  @override
  String get historyMetricFlows => 'Total Flows';

  @override
  String get historyNoFileSelected => 'No file selected';

  @override
  String get historyNoFinishedFlows => 'No completed flows available to save';

  @override
  String get historyNoFlowMatchSub =>
      'Adjust keywords or switch filter chips above.';

  @override
  String get historyNoFlowMatchTitle => 'No matching flows';

  @override
  String get historyNoMatchBatchesSub =>
      'Try clearing search or turning off Starred filter.';

  @override
  String get historyNoMatchBatchesTitle => 'No matching batches';

  @override
  String historyParsedFile(String name, int count) {
    return 'Parsed $name ($count flow(s))';
  }

  @override
  String get historyReadBatchFail => 'Failed to load batch';

  @override
  String historyReadFileFail(String err) {
    return 'Failed to read file: $err';
  }

  @override
  String get historyRefreshBatchesTip => 'Refresh batches';

  @override
  String get historyRegrantStillNo => 'All Files Access still not granted';

  @override
  String get historyRegranted => 'All Files Access re-granted';

  @override
  String historyRemarkPrefix(String text) {
    return 'Note: $text';
  }

  @override
  String get historyRenameFail => 'Rename failed';

  @override
  String get historyRenameTitle => 'Rename Batch';

  @override
  String historyRenamedTo(String name) {
    return 'Renamed to \"$name\"';
  }

  @override
  String get historyRetentionTitle => 'Retention';

  @override
  String get historySaveFlowLocal => 'Save .flow to Download/Qing';

  @override
  String get historySaveFlowLocalSub => 'Lossless exchange with desktop Qing';

  @override
  String get historySaveHarLocal => 'Save HAR to Download/Qing';

  @override
  String get historySaveHarLocalSub =>
      'Save directly to local Downloads folder';

  @override
  String historySaveShareFail(String err) {
    return 'Save/share failed: $err';
  }

  @override
  String historySaveSnapshotFail(String err) {
    return 'Save failed: $err';
  }

  @override
  String historySavedSnapshot(String count) {
    return 'Saved $count flow(s) to history';
  }

  @override
  String get historySearchBatchHint => 'Search name, source or ID…';

  @override
  String get historySearchEmptyWarn => 'Enter a search keyword first';

  @override
  String historySearchFail(String err) {
    return 'Search failed: $err';
  }

  @override
  String get historySecLocalBatches => 'Local Batches';

  @override
  String get historyStarChip => 'Starred';

  @override
  String get historyStarTip => 'Star & pin';

  @override
  String get historyStarUpdateFail => 'Failed to update star';

  @override
  String get historyStorageDirTap => 'Tap to view or change folder';

  @override
  String historyStorageDirTitle(String loc) {
    return 'Storage · $loc';
  }

  @override
  String get historyStorageLostSub =>
      'Custom folder is inaccessible; config preserved.';

  @override
  String get historyStorageLostTitle => 'Storage Access Revoked';

  @override
  String get historySwitchDefaultFail => 'Failed to switch to default folder';

  @override
  String get historyTagAuto => 'Auto';

  @override
  String get historyTagCapture => 'Capture';

  @override
  String get historyTagSnapshot => 'Snapshot';

  @override
  String get historyTitle => 'History';

  @override
  String get historyUnknownError => 'Unknown error';

  @override
  String get historyUnstarTip => 'Unstar';

  @override
  String get historyStorageBtnAlreadyCurrent => 'Already Current';

  @override
  String get historyStorageBtnMigrateApply => 'Migrate & Apply';

  @override
  String get historyStorageBtnMigrating => 'Verifying & migrating…';

  @override
  String get historyStorageBtnOpeningPicker => 'Opening picker…';

  @override
  String get historyStorageBtnPickFolder => 'Choose Folder';

  @override
  String get historyStorageBtnSwitchNoMigrate => 'Switch (no migration)';

  @override
  String get historyStorageChangeFolder => 'Change Folder';

  @override
  String get historyStorageClearAllBtn => 'Delete All';

  @override
  String historyStorageClearAllMsg(int total) {
    return 'Permanently delete all $total history batch(es)? This cannot be undone.';
  }

  @override
  String historyStorageClearKeepStarMsg(int del, int star) {
    return 'Permanently delete $del unstarred batch(es) and keep $star starred.';
  }

  @override
  String get historyStorageClearTitle => 'Clear History';

  @override
  String get historyStorageClearUnstarredBtn => 'Delete Unstarred';

  @override
  String get historyStorageConfirmSwitchBack => 'Switch Back';

  @override
  String get historyStorageCurrentBadge => 'Current';

  @override
  String historyStorageCustomAppendedSub(String raw) {
    return 'Auto-appended Qing subfolder (picked: $raw)';
  }

  @override
  String get historyStorageCustomDays => 'Custom Days';

  @override
  String get historyStorageCustomDaysHint => 'Days (0 = forever)';

  @override
  String get historyStorageCustomNote =>
      'Creates a Qing subfolder automatically; requires All Files Access.';

  @override
  String get historyStorageCustomPickerSub =>
      'Pick a local folder via system file manager';

  @override
  String get historyStorageCustomTitle => 'Custom Folder';

  @override
  String get historyStorageDirAppInternalLabel =>
      'App Internal Storage (Default)';

  @override
  String get historyStorageDirCustom => 'Custom Folder';

  @override
  String get historyStorageDirDefaultShort => 'Default Folder';

  @override
  String get historyStorageDirExternalApp => 'External App Storage';

  @override
  String get historyStorageDirInternalDefault => 'Internal Private (Default)';

  @override
  String get historyStorageDirUnusable => 'Cannot use the selected folder';

  @override
  String get historyStorageErrDaysRange => 'Days must be between 0 and 3650';

  @override
  String get historyStorageErrInvalidDays => 'Enter valid days (0–3650)';

  @override
  String get historyStorageExternalNote =>
      'No permission needed; accessible via USB / ADB.';

  @override
  String get historyStorageInternalNote =>
      'No extra permission, most reliable; cleared on uninstall.';

  @override
  String historyStorageKeepDays(int days) {
    return '$days day(s)';
  }

  @override
  String get historyStorageKeepForever => 'Forever';

  @override
  String get historyStorageKeepForeverShort => 'Forever';

  @override
  String get historyStorageKeepStarredOption =>
      'Keep starred batches (recommended)';

  @override
  String get historyStorageMigrateDesc =>
      'Bodies and history will be moved to the new folder:';

  @override
  String get historyStorageMigrateFail =>
      'Migration failed. Check folder write permissions.';

  @override
  String get historyStorageMigrateTitle => 'Migrate Data Directory';

  @override
  String get historyStorageMigratedBackupKept =>
      'Migrated (old folder kept as backup)';

  @override
  String get historyStorageMigratedCleaned => 'Migrated and cleaned old data';

  @override
  String get historyStorageMigratedPartialClean =>
      'Migrated (some old files could not be removed)';

  @override
  String get historyStorageNewDir => 'Destination';

  @override
  String get historyStorageNoAllFilesPick =>
      'All Files Access required to pick a shared folder.';

  @override
  String get historyStorageOldDir => 'Current';

  @override
  String historyStoragePendingMove(String size) {
    return 'To move: $size';
  }

  @override
  String get historyStoragePermAllFilesBody =>
      'Due to Android scoped storage, saving history and bodies to shared folders requires All Files Access.\n\nThe folder picker opens after granting. App-specific storage needs no permission.';

  @override
  String get historyStoragePermAllFilesTitle => 'All Files Access Required';

  @override
  String get historyStoragePermGoGrant => 'Grant Access';

  @override
  String get historyStoragePermLostSub =>
      'Shared folder is inaccessible; config kept to avoid data loss.';

  @override
  String get historyStoragePermLostTitle => 'All Files Access Revoked';

  @override
  String get historyStoragePermNotNow => 'Not Now';

  @override
  String get historyStorageQuickPresets => 'Presets';

  @override
  String get historyStorageRegrantBtn => 'Re-grant';

  @override
  String get historyStorageRemoveOldSub =>
      'Off by default for backup. Only old bodies/history are removed; config & certs stay.';

  @override
  String get historyStorageRemoveOldToggle =>
      'Delete old folder after migration';

  @override
  String get historyStorageRetentionNote =>
      'Default is 3 days. Starred batches are exempt from auto-cleanup.';

  @override
  String historyStorageRetentionSet(String label) {
    return 'Retention set to $label';
  }

  @override
  String historyStorageRetentionSetRemoved(String label, int removed) {
    return 'Retention set to $label; cleaned $removed expired batch(es)';
  }

  @override
  String historyStorageRetentionSheetSub(String label) {
    return 'Current: $label · expired unstarred batches are cleaned immediately';
  }

  @override
  String get historyStorageRetentionSheetTitle => 'History Retention';

  @override
  String get historyStorageSaveNeedCore =>
      'Save failed. Ensure local core is ready.';

  @override
  String historyStorageSizeDetail(String bodies, String history) {
    return '(Bodies $bodies · History $history)';
  }

  @override
  String get historyStorageSizeUnknownOk => 'Unknown (safe to migrate)';

  @override
  String get historyStorageStartMigrate => 'Start Migration';

  @override
  String get historyStorageStillNoAllFiles =>
      'All Files Access still not granted; shared folder remains inaccessible.';

  @override
  String get historyStorageStorageSubDefault =>
      'Matches desktop layout: bodies and history under one root';

  @override
  String historyStorageStorageSubStats(String size) {
    return 'Using $size · stores bodies & history together';
  }

  @override
  String get historyStorageStorageTitle => 'Data Directory';

  @override
  String get historyStorageSwitchBackFail =>
      'Failed to switch folder. Please retry later.';

  @override
  String historyStorageSwitchDefaultBody(String target) {
    return 'The shared folder is inaccessible. Switching to \"$target\" skips migration; existing data stays intact.';
  }

  @override
  String get historyStorageSwitchDefaultBtn => 'Use Default';

  @override
  String get historyStorageSwitchDefaultTitle => 'Switch to Default Folder?';

  @override
  String historyStorageSwitchedBackMsg(String label) {
    return 'Switched back to $label (old data kept)';
  }

  @override
  String get historyStorageUnitDay => 'days';

  @override
  String kernelApiActionFailedHttp(int code) {
    return 'Action failed (HTTP $code)';
  }

  @override
  String kernelApiExtendFailedHttp(int code) {
    return 'Extend failed (HTTP $code)';
  }

  @override
  String get kernelApiInvalidExpr => 'Invalid expression';

  @override
  String kernelApiParseCurlErr(String err) {
    return 'Error parsing cURL: $err';
  }

  @override
  String get kernelApiParseCurlFailed => 'Failed to parse cURL';

  @override
  String get kernelApiParseFlowFailed => 'Failed to parse .flow file';

  @override
  String kernelApiPreviewFailedErr(String err) {
    return 'Preview failed: $err';
  }

  @override
  String kernelApiPreviewFailedHttp(int code) {
    return 'Preview failed (HTTP $code)';
  }

  @override
  String kernelApiReplaceFileFailedHttp(int code) {
    return 'Replace file failed (HTTP $code)';
  }

  @override
  String get kernelApiSaveNoteFailed => 'Failed to save note';

  @override
  String kernelApiSaveNoteFailedHttp(int code) {
    return 'Failed to save note (HTTP $code)';
  }

  @override
  String kernelApiSaveTimeoutFailedHttp(int code) {
    return 'Save timeout failed (HTTP $code)';
  }

  @override
  String kernelApiSearchErr(String err) {
    return 'Search error: $err';
  }

  @override
  String kernelApiSearchFailedHttp(int code) {
    return 'Search failed (HTTP $code)';
  }

  @override
  String kernelApiUndoReplaceFailedHttp(int code) {
    return 'Undo replace failed (HTTP $code)';
  }

  @override
  String kernelApiValidateFailedHttp(int code) {
    return 'Validation failed (HTTP $code)';
  }

  @override
  String mcpAiChangesSec(int count) {
    return 'AI Changes ($count)';
  }

  @override
  String get mcpAiIndepSec => 'AI Isolation';

  @override
  String get mcpAiIndepSheetTitle => 'AI Rules & Change Log';

  @override
  String get mcpAiIsolationSub =>
      'Checked features apply only to AI-origin requests';

  @override
  String get mcpAiIsolationTitle => 'Enable AI Rule Isolation';

  @override
  String mcpAiPortClosed(int port) {
    return 'Off (port $port)';
  }

  @override
  String get mcpAiPortEnable => 'Enable Dedicated Port';

  @override
  String get mcpAiPortEnableSub =>
      'Requests via this port are tagged as AI origin';

  @override
  String mcpAiPortFail(String err) {
    return 'Failed to set AI port: $err';
  }

  @override
  String mcpAiPortListening(String addr) {
    return 'Listening: $addr';
  }

  @override
  String get mcpAiPortOff => 'AI debug port off';

  @override
  String mcpAiPortOn(String addr) {
    return 'AI debug port on: $addr';
  }

  @override
  String get mcpAiPortTitle => 'AI Debug Port';

  @override
  String get mcpAliasLabel => 'Alias';

  @override
  String get mcpAllDevices => 'All devices';

  @override
  String mcpAuditSec(int count) {
    return 'Audit Log ($count)';
  }

  @override
  String get mcpBatteryTip =>
      'Ignore battery optimization to prevent LAN MCP disconnects';

  @override
  String get mcpBearerOffSub =>
      'Anyone able to reach the endpoint can call MCP';

  @override
  String get mcpBearerOnSub => 'Requests must include Bearer token';

  @override
  String get mcpBearerPlaceholder => 'Bearer YOUR_TOKEN';

  @override
  String get mcpBearerToggleFail => 'Failed to update token auth';

  @override
  String get mcpBearerToggleTitle => 'Require Bearer Token';

  @override
  String get mcpChangePortBtn => 'Change Port';

  @override
  String get mcpClearAiMsg =>
      'Clears all AI rules and history. Cannot be undone.';

  @override
  String get mcpClearAiTitle => 'Clear AI Config';

  @override
  String mcpClientsRunning(int count) {
    return '$count MCP client(s) active';
  }

  @override
  String get mcpCollabHosted => 'Collab mode (hosted by desktop)';

  @override
  String get mcpConfigBtn => 'Configure';

  @override
  String get mcpCopiedAdb => 'Copied adb forward command';

  @override
  String get mcpCopiedDeskEp => 'Copied desktop MCP endpoint URL';

  @override
  String get mcpCopiedDeskJson => 'Copied desktop MCP JSON config';

  @override
  String get mcpCopiedEp => 'Copied endpoint URL';

  @override
  String get mcpCopiedJsonCfg => 'Copied client JSON config';

  @override
  String get mcpCopiedPlainToken => 'Copied token';

  @override
  String mcpCopiedTokenNamed(String name) {
    return 'Copied token $name';
  }

  @override
  String get mcpCopyAddrBtn => 'Copy URL';

  @override
  String get mcpCopyJsonBtn => 'Copy JSON';

  @override
  String get mcpCopyJsonCfgBtn => 'Copy JSON Config';

  @override
  String get mcpCopyPlainTip => 'Copy token';

  @override
  String get mcpCopyTokenBtn => 'Copy Token';

  @override
  String get mcpCopyUrlBtn => 'Copy URL';

  @override
  String mcpDebugSession(String id) {
    return 'Debug Session $id';
  }

  @override
  String get mcpDefaultPort9002 => 'Default 9002';

  @override
  String mcpDeleteTokenMsg(String name) {
    return 'Delete token \"$name\"? Clients using it will lose access.';
  }

  @override
  String get mcpDeleteTokenTitle => 'Delete Token';

  @override
  String get mcpDeskMetaMissing =>
      'Desktop MCP metadata unavailable. Ensure desktop Qing is running on the same LAN. Local MCP status is shown below.';

  @override
  String mcpDeskSummary(String name, String state, int tools, String tok) {
    return 'Desktop: $name · $state · $tools tools · $tok';
  }

  @override
  String mcpDeviceMeta(String ip, int rules) {
    return '$ip · $rules rule(s)';
  }

  @override
  String get mcpDevicesTitle => 'Device Management';

  @override
  String get mcpEditAliasTitle => 'Edit Device Alias';

  @override
  String get mcpEndBtn => 'End';

  @override
  String mcpIndepRulesChanges(int count) {
    return 'Rules / Undo ($count)';
  }

  @override
  String mcpIndepRulesSec(int count) {
    return 'AI Rules ($count)';
  }

  @override
  String get mcpIndepRulesShort => 'Rules / Undo';

  @override
  String get mcpLanListenOffSub => 'Local loopback / adb forward only when off';

  @override
  String mcpLanListenOnSub(int port) {
    return 'Port $port open (private LAN /mcp only)';
  }

  @override
  String get mcpLanListenTitle => 'LAN MCP Listener';

  @override
  String get mcpLanOff => 'LAN MCP disabled';

  @override
  String get mcpLanOnNeedToken =>
      'LAN MCP enabled with token auth. Create a token first.';

  @override
  String mcpLanOnPort(int port) {
    return 'LAN MCP enabled (port $port)';
  }

  @override
  String mcpLanPortDisplay(int port) {
    return 'LAN Port: $port';
  }

  @override
  String get mcpLoadFailTitle => 'Failed to Load MCP Status';

  @override
  String mcpManageDevicesCount(int count) {
    return 'Devices ($count)';
  }

  @override
  String get mcpNewBtn => 'New';

  @override
  String get mcpNewTokenTitle => 'New MCP Access Token';

  @override
  String get mcpNoAudit => 'No calls yet';

  @override
  String get mcpNoChanges => 'No changes recorded';

  @override
  String get mcpNoDevices => 'No devices detected';

  @override
  String get mcpNoIndepRules => 'No AI rules';

  @override
  String get mcpNoTokensHint => 'No tokens yet. Create one when using LAN MCP.';

  @override
  String get mcpNoTools => '(No tools available)';

  @override
  String get mcpPortHintDefault => 'Default 19002 (isolated from local API)';

  @override
  String get mcpPortLabel => 'Listen Port (1–65535)';

  @override
  String mcpPortSavedLater(int port) {
    return 'Port saved as $port. Applies when LAN MCP is enabled.';
  }

  @override
  String mcpPortSwitched(int port) {
    return 'LAN MCP port switched to $port';
  }

  @override
  String get mcpReadTokenFail => 'Failed to read token';

  @override
  String get mcpReady => 'Ready';

  @override
  String get mcpRestoreBtn => 'Restore';

  @override
  String mcpRestoreFail(String err) {
    return 'Restore failed: $err';
  }

  @override
  String get mcpSegLan => 'LAN';

  @override
  String get mcpSegLocal => 'Local';

  @override
  String get mcpServiceReadyIdle => 'MCP ready (no active clients)';

  @override
  String get mcpSetPortTitle => 'Set LAN MCP Port';

  @override
  String get mcpTitle => 'MCP Server';

  @override
  String get mcpToggleLanFail => 'Failed to toggle LAN MCP';

  @override
  String get mcpTokenCopyNowHint =>
      'Copy and save it now (encrypted in Android Keystore):';

  @override
  String get mcpTokenCreatedTitle => 'Token Created';

  @override
  String mcpTokenMeta(String masked, int count, String unused) {
    return '$masked · $count call(s)$unused';
  }

  @override
  String get mcpTokenNameHint => 'e.g. Cursor / Claude Code / Office PC';

  @override
  String get mcpTokenNameLabel => 'Token Name';

  @override
  String get mcpTokenNoUse => ' · never used';

  @override
  String get mcpTokenOff => 'Token off';

  @override
  String get mcpTokenOn => 'Token on';

  @override
  String get mcpTokensSecTitle => 'Access Tokens (Keystore)';

  @override
  String mcpToolsSec(int count) {
    return 'Available Tools ($count)';
  }

  @override
  String get mcpUnavailable => 'Unavailable';

  @override
  String get nativeAndroidDevice => 'Android Device';

  @override
  String get nativeBuildDebug => 'Debug build';

  @override
  String get nativeSigDebug => 'Debug signed';

  @override
  String get nativeSigRelease => 'Release signed';

  @override
  String get nativeUnknownCert => 'Unknown certificate';

  @override
  String get navCapture => 'Capture';

  @override
  String get navCert => 'Cert';

  @override
  String get navCollab => 'Collab';

  @override
  String get navSettings => 'Settings';

  @override
  String get navTools => 'Tools';

  @override
  String get networkSettingsBlockQuic => 'Block QUIC (UDP 443)';

  @override
  String get networkSettingsBlockQuicSub =>
      'Forces apps to fall back to TCP HTTPS/H2 for complete capture';

  @override
  String get networkSettingsCustomDnsHint =>
      'e.g. 223.5.5.5 (empty for system)';

  @override
  String get networkSettingsCustomDnsLabel => 'Custom DNS Address';

  @override
  String get networkSettingsDnsAli => 'AliDNS 223.5.5.5';

  @override
  String get networkSettingsDnsTencent => 'DNSPod 119.29.29.29';

  @override
  String get networkSettingsErrInvalidDns =>
      'Enter a valid IPv4 / IPv6 address';

  @override
  String get networkSettingsErrInvalidDnsSnack =>
      'Invalid DNS format. Enter a valid IPv4/IPv6 address.';

  @override
  String get networkSettingsHintFooter =>
      'Tip: Save empty to use network default DNS; changes apply on next VPN start.';

  @override
  String get networkSettingsQuickSelectDns => 'Quick DNS Presets';

  @override
  String networkSettingsSavedCustomDns(String dns) {
    return 'Saved DNS: $dns';
  }

  @override
  String get networkSettingsSavedSystemDns => 'Switched to system DNS';

  @override
  String get networkSettingsSecQuic => 'QUIC & Transport';

  @override
  String get networkSettingsSecUpstreamDns => 'Upstream DNS Server';

  @override
  String get networkSettingsTitle => 'Network & DNS';

  @override
  String get permissionsBatterySubManual =>
      'Manually confirmed exemption (some ROMs don\'t report standard whitelist)';

  @override
  String get permissionsBatterySubMissing =>
      'Not in Doze whitelist. If already unrestricted in ROM settings, tap Enabled.';

  @override
  String get permissionsBatterySubRestricted =>
      'Background restricted by system. Please remove restriction and whitelist.';

  @override
  String get permissionsBatterySubWhitelist =>
      'Whitelisted from battery optimization · stable in background';

  @override
  String get permissionsBatteryTitle => 'Ignore Battery Optimization';

  @override
  String get permissionsConfirmed => 'Confirmed';

  @override
  String get permissionsGoSettings => 'Settings';

  @override
  String get permissionsNotifEnableBtn => 'Enable Notifications';

  @override
  String get permissionsNotifSubOff =>
      'Notifications disabled; background breakpoint & disconnect alerts blocked';

  @override
  String get permissionsNotifSubOn =>
      'Ongoing status, quick breakpoint actions & disconnect alerts active';

  @override
  String get permissionsNotifTitle => 'Status & Breakpoint Notifications';

  @override
  String get permissionsOverlayNeedGrant =>
      'Enable Display over other apps in system settings first';

  @override
  String get permissionsOverlaySubGranted => 'Permitted · toggle as needed';

  @override
  String get permissionsOverlaySubNeed =>
      'Requests \'Display over other apps\' permission when enabled';

  @override
  String get permissionsOverlaySubRunning =>
      'Running · live counter, expandable preview & breakpoint alert';

  @override
  String get permissionsOverlayTitle => 'Floating Capture Overlay';

  @override
  String get permissionsRestoreReminder => 'Restore Alert';

  @override
  String get permissionsSecBg => 'Background & Notifications';

  @override
  String get permissionsSecShortcuts => 'Quick Controls';

  @override
  String get permissionsTileAddBtn => 'Add Qing Capture Tile';

  @override
  String get permissionsTileDesc =>
      'Toggle capture from Quick Settings. Subtitle shows standalone/collab status; long-press to open app.';

  @override
  String get permissionsTileManualFallback =>
      'Pull down Quick Settings, tap Edit, and drag Qing Capture tile in';

  @override
  String get permissionsTileReqSent =>
      'System prompt shown (or pull down Quick Settings to add Qing Capture manually)';

  @override
  String get permissionsTileTitle => 'Quick Settings Tile';

  @override
  String get permissionsTitle => 'Shortcuts & Permissions';

  @override
  String get qrHint =>
      'Point at desktop qing\'s Mobile Cert / QR dialog to auto-parse IP and port';

  @override
  String get qrTitle => 'Scan Desktop QR Code';

  @override
  String get rewriteActSetOverwrite => 'Set (add/overwrite)';

  @override
  String get rewriteAddFormField => 'Add Form Field';

  @override
  String get rewriteAddJsonField => 'Add JSON Field';

  @override
  String get rewriteAddRuleBtn => 'Add Rule';

  @override
  String rewriteAddScopeItem(String scope) {
    return 'Add $scope';
  }

  @override
  String rewriteAddSideHeader(String side) {
    return 'Add $side Header';
  }

  @override
  String get rewriteAddTextReplace => 'Add Text/Regex Replace';

  @override
  String get rewriteAllStatusCodes => 'All Codes';

  @override
  String get rewriteAlreadyBottom => 'Already at bottom';

  @override
  String get rewriteAlreadyTop => 'Already at top';

  @override
  String get rewriteBatchDeleteMenu => 'Delete Selected';

  @override
  String get rewriteBatchDisable => 'Disable All';

  @override
  String get rewriteBatchEnable => 'Enable All';

  @override
  String get rewriteBatchExportMenu => 'Export selected (.config)';

  @override
  String get rewriteBatchMoveMenu => 'Move to folder…';

  @override
  String get rewriteBodyModeDyn => 'Dynamic';

  @override
  String get rewriteBodyModeEmpty => 'Empty';

  @override
  String get rewriteBodyModeFile => 'File';

  @override
  String get rewriteBodyModeText => 'Text';

  @override
  String get rewriteClipNoHeaders => 'No valid headers found in clipboard';

  @override
  String get rewriteCollabUploadTip =>
      'In collab mode, selected files upload to desktop automatically.';

  @override
  String rewriteCopiedHeaders(int count) {
    return 'Copied $count header(s)';
  }

  @override
  String get rewriteCreateMissingShort => 'Create if missing';

  @override
  String rewriteDefaultNamePrefix(String target) {
    return 'Rewrite $target';
  }

  @override
  String rewriteDeleteFolderEmpty(String name) {
    return 'Delete empty folder \"$name\"?';
  }

  @override
  String rewriteDeleteFolderNonEmpty(String name, int count) {
    return 'Delete folder \"$name\" and its $count rule(s)?';
  }

  @override
  String get rewriteDeleteFolderTitle => 'Delete Folder';

  @override
  String rewriteDeleteManyMsg(int count) {
    return 'Delete $count selected rule(s)? This cannot be undone.';
  }

  @override
  String rewriteDeleteOneMsg(String name) {
    return 'Delete rewrite rule \"$name\"? This cannot be undone.';
  }

  @override
  String get rewriteDeleteOpTip => 'Delete action';

  @override
  String get rewriteDeleteTitle => 'Delete Rewrite Rule';

  @override
  String rewriteDeletedCount(int count) {
    return 'Deleted $count rule(s)';
  }

  @override
  String get rewriteDupRowTip => 'Duplicate row';

  @override
  String get rewriteDynReqTplLabel => 'Dynamic Request JSON Template';

  @override
  String get rewriteDynRespTplLabel => 'Dynamic Response JSON Template';

  @override
  String get rewriteDynSideReq => 'Dynamic request';

  @override
  String get rewriteDynSideResp => 'Dynamic response';

  @override
  String get rewriteDynTplHint => 'Valid JSON template; supports | list';

  @override
  String get rewriteDynVarsSupported =>
      'Supports: req.data.*, req.json.*, req.form.*, req.query.*, req.headers.*, req.method, req.path, req.url, req.body';

  @override
  String get rewriteEditorEditTitle => 'Edit Rewrite Rule';

  @override
  String get rewriteEditorNameHint => 'e.g. Mock User Profile API';

  @override
  String get rewriteEditorNewTitle => 'New Rewrite Rule';

  @override
  String get rewriteEditorTypeLabel => 'Rewrite Type';

  @override
  String rewriteEmptyBodyWarn(String side) {
    return 'Replaces $side body with empty content (0 bytes).';
  }

  @override
  String rewriteEmptyHeadersWarn(String side) {
    return 'Empty list clears all $side headers (Content-Length recalculated).';
  }

  @override
  String get rewriteEmptySub =>
      'No rewrite rules yet.\nSupports Replace/Redirect/Modify, variable & modify helpers, and .config import/export.';

  @override
  String rewriteEnableModScope(String scope) {
    return 'Modify $scope';
  }

  @override
  String rewriteEnableReplaceBody(String side) {
    return 'Replace $side Body';
  }

  @override
  String rewriteEnableReplaceHeaders(String side) {
    return 'Replace $side Headers (empty clears all)';
  }

  @override
  String rewriteEnableReplaceLine(String side) {
    return 'Replace $side Line';
  }

  @override
  String get rewriteErrAddOneMod =>
      'Add at least one valid modification rule in an enabled tab';

  @override
  String get rewriteErrCheckMods => 'Please check your modification actions';

  @override
  String rewriteErrDynTplEmpty(String side) {
    return '$side template cannot be empty';
  }

  @override
  String rewriteErrDynTplJson(String side) {
    return '$side template is not valid JSON (excluding placeholders like req.xxx)';
  }

  @override
  String rewriteErrEnableOnePart(String side) {
    return 'Enable at least one: $side line / $side header / $side body';
  }

  @override
  String get rewriteErrEnableOneReq =>
      'Enable at least one: Query / Request Headers / Request Body';

  @override
  String get rewriteErrEnableOneResp =>
      'Enable at least one: Response Headers / Response Body';

  @override
  String get rewriteErrEnterBodyFind =>
      'Enter the Find text for body replacement';

  @override
  String get rewriteErrEnterFormField => 'Enter form field name';

  @override
  String rewriteErrEnterFormMatch(String key) {
    return 'Enter match text for form field \"$key\"';
  }

  @override
  String rewriteErrEnterInnerJsonPath(String field) {
    return 'Enter JSON path inside form field \"$field\"';
  }

  @override
  String get rewriteErrEnterJsonPath =>
      'Enter a JSON path (e.g. data.user.isVip)';

  @override
  String rewriteErrEnterMatch(String side) {
    return 'Enter the match pattern for $side';
  }

  @override
  String get rewriteErrEnterOuterFormField =>
      'Enter outer form field name (e.g. data / payload)';

  @override
  String get rewriteErrEnterReplaceHeader =>
      'Enter the header name to replace partially';

  @override
  String rewriteErrEnterScopeName(String side) {
    return 'Please enter $side name';
  }

  @override
  String rewriteErrFormJsonNum(String field, String key) {
    return 'Invalid number for form[$field] JSON path \"$key\"';
  }

  @override
  String rewriteErrFormJsonSyntax(String field, String key) {
    return 'Invalid JSON syntax for form[$field] path \"$key\"';
  }

  @override
  String get rewriteErrInvalidJsonFile => 'File is not valid JSON';

  @override
  String rewriteErrJsonPathNum(String key) {
    return 'Invalid number value for JSON path \"$key\"';
  }

  @override
  String rewriteErrJsonPathSyntax(String key) {
    return 'Invalid JSON value syntax for path \"$key\"';
  }

  @override
  String get rewriteErrNeedFilePath => 'Pick or enter a local file path';

  @override
  String get rewriteErrNeedFilterOrStd =>
      'Enter a filter expression or switch to Standard URL';

  @override
  String get rewriteErrNeedRedirectTo =>
      'Enter redirect target URL (e.g. https://new.example.com/*)';

  @override
  String get rewriteErrNeedUrlRule => 'Enter a URL match pattern';

  @override
  String get rewriteErrNoRulesInFile => 'No rewrite rules found in file';

  @override
  String get rewriteErrStatusRange => 'Status code must be between 100 and 599';

  @override
  String rewriteExportedCountName(int count, String name) {
    return 'Exported $count rule(s) ($name)';
  }

  @override
  String get rewriteFallbackRuleName => 'Rule';

  @override
  String get rewriteFileUploadFail => 'Failed to upload file';

  @override
  String rewriteFileUploaded(String name, String size) {
    return 'Uploaded to core ($name · $size B)';
  }

  @override
  String get rewriteFilterHint =>
      'e.g. host == \"api.example.com\" && method == \"POST\"';

  @override
  String rewriteFilterSummary(String filter) {
    return 'Filter: $filter';
  }

  @override
  String get rewriteFindRegexMultiline => 'Find / Regex (multiline)';

  @override
  String get rewriteFolderEmpty => 'No rules in this folder';

  @override
  String get rewriteFolderExists => 'Folder already exists';

  @override
  String rewriteFolderToggled(String state, String folder, int count) {
    return '$state $count rule(s) in \"$folder\"';
  }

  @override
  String get rewriteFoldersTitle => 'Rewrite Folders';

  @override
  String get rewriteFormDelCond => 'Match value (empty = remove always)';

  @override
  String get rewriteFormFieldUrlEnc => 'Form field (x-www-form-urlencoded)';

  @override
  String get rewriteFormSetHint => 'Target value (preserves other fields)';

  @override
  String get rewriteHeaderEx => 'Header name (e.g. Authorization)';

  @override
  String get rewriteHeaderName => 'Header Name';

  @override
  String get rewriteHeaderValue => 'Header Value';

  @override
  String rewriteImportedCount(int count) {
    return 'Imported $count rule(s)';
  }

  @override
  String get rewriteJsonPathDelHint => 'JSON path to remove';

  @override
  String get rewriteJsonPathHintFull => 'JSON path (e.g. data.user.isVip)';

  @override
  String get rewriteKeep => 'Keep';

  @override
  String get rewriteLegacyBody => 'Body';

  @override
  String get rewriteLegacyFindOverwrite => 'Find text (empty = overwrite body)';

  @override
  String get rewriteLegacyHeader => 'Header';

  @override
  String get rewriteLegacyRedirect => 'Redirect URL';

  @override
  String get rewriteLegacyRemoveHeader => 'Remove Header';

  @override
  String get rewriteLegacyReplaceWith => 'Replace with';

  @override
  String get rewriteLegacySetOverwrite => 'Set / Overwrite';

  @override
  String get rewriteLegacySingleTarget => 'Legacy';

  @override
  String get rewriteLegacyStatus => 'Status';

  @override
  String get rewriteLegacyTargetStatus => 'Target Status Code';

  @override
  String get rewriteLegacyTargetUrl => 'Target URL';

  @override
  String rewriteLoadErrEx(String err) {
    return 'Error loading rewrite rules: $err';
  }

  @override
  String get rewriteLoadErrLock =>
      'Failed to load rewrite rules; write locked.';

  @override
  String get rewriteLoadFailTitle => 'Failed to Load Rules';

  @override
  String get rewriteLocalFileLabel =>
      'Local file path (auto-filled after upload)';

  @override
  String get rewriteMasterOff => 'Rewrite disabled';

  @override
  String get rewriteMasterOffBanner =>
      'Rewrite master switch is off; rules below are paused.';

  @override
  String get rewriteMasterOn => 'Rewrite enabled';

  @override
  String get rewriteMatchAdvBtn => 'Expression';

  @override
  String get rewriteMatchCondLabel => 'Match Condition';

  @override
  String get rewriteMatchStdBtn => 'Standard';

  @override
  String get rewriteMatchTextRegex => 'Match text / regex';

  @override
  String get rewriteMenuBatchSelect => 'Batch Manage';

  @override
  String get rewriteMenuExportAll => 'Export all (.config)';

  @override
  String get rewriteMenuExportOne => 'Export rule (.config)';

  @override
  String get rewriteMenuImport => 'Import (.config)';

  @override
  String get rewriteMenuReload => 'Reload';

  @override
  String rewriteModBodyReplace(String pat, String rep, String flags) {
    return 'Replace body $pat -> $rep$flags';
  }

  @override
  String rewriteModFormJsonRemove(String field, String key) {
    return 'Remove form[$field] JSON $key';
  }

  @override
  String rewriteModFormJsonSet(String field, String key, String val) {
    return 'Form[$field] JSON $key = $val';
  }

  @override
  String rewriteModFormRemove(String key, String suffix) {
    return 'Remove form $key$suffix';
  }

  @override
  String rewriteModFormReplace(
    String key,
    String pat,
    String rep,
    String flags,
  ) {
    return 'Replace form $key: $pat -> $rep$flags';
  }

  @override
  String rewriteModFormSet(String key, String val) {
    return 'Form $key = $val';
  }

  @override
  String get rewriteModHelperBtn => 'Modify Helper';

  @override
  String rewriteModJsonRemove(String key) {
    return 'Remove JSON $key';
  }

  @override
  String rewriteModRemoveHeader(String key, String suffix) {
    return 'Remove header $key$suffix';
  }

  @override
  String rewriteModRemoveParam(String key, String suffix) {
    return 'Remove query $key$suffix';
  }

  @override
  String rewriteModReplaceHeader(
    String key,
    String pat,
    String rep,
    String flags,
  ) {
    return 'Replace header $key: $pat -> $rep$flags';
  }

  @override
  String rewriteModReplaceParam(
    String prefix,
    String pat,
    String rep,
    String flags,
  ) {
    return 'Replace query $prefix$pat -> $rep$flags';
  }

  @override
  String get rewriteModScopeDisabledHint =>
      'Disabled. Toggle above or use Modify Helper to pick fields.';

  @override
  String rewriteModSetHeader(String key, String val) {
    return 'Set header $key: $val';
  }

  @override
  String rewriteModSetParam(String key, String val) {
    return 'Set query $key=$val';
  }

  @override
  String get rewriteMoveDownTip => 'Move down';

  @override
  String get rewriteMovedBackRoot => 'Moved to root';

  @override
  String get rewriteNewMethod => 'New Method';

  @override
  String get rewriteNewPath => 'New path (optional query, empty = keep)';

  @override
  String get rewriteNewRuleBtn => 'New Rule';

  @override
  String get rewriteNoFoldersHint =>
      'No folders yet. Create one above to organize rules.';

  @override
  String get rewriteNoHeadersToCopy => 'No headers to copy';

  @override
  String rewriteNoMatchQuery(String query) {
    return 'No rewrite rules matching \"$query\".';
  }

  @override
  String rewriteNoModItemsHint(String scope) {
    return 'No $scope modifications yet.';
  }

  @override
  String get rewriteNotLoadedCancelled =>
      'Rewrite config not loaded; write cancelled.';

  @override
  String get rewriteNotLoadedRefresh =>
      'Rewrite config not loaded. Refresh and retry.';

  @override
  String get rewriteNumHint => 'Number (e.g. 100 or 9.9)';

  @override
  String get rewriteOuterFormHintFull =>
      'Outer form field (e.g. data / payload)';

  @override
  String get rewriteParamAllOpt => 'Param name (empty = whole query)';

  @override
  String get rewriteParamEx => 'Param name (e.g. env)';

  @override
  String rewritePartBody(String side) {
    return '$side Body';
  }

  @override
  String rewritePartHeaders(String side) {
    return '$side Headers';
  }

  @override
  String rewritePartLine(String side) {
    return '$side Line';
  }

  @override
  String get rewritePaste => 'Paste';

  @override
  String rewritePastedHeaders(int count) {
    return 'Pasted $count header(s)';
  }

  @override
  String get rewritePickFileBtn => 'Pick File';

  @override
  String get rewritePickHttpStatus => 'Select HTTP Status Code';

  @override
  String get rewritePreserveHost =>
      'Preserve original Host header (preserveHost)';

  @override
  String get rewriteRedirectExLabel => 'Exclude URL (optional, supports *)';

  @override
  String get rewriteRedirectToLabel =>
      'Redirect target URL (/* appends subpath & query)';

  @override
  String get rewriteRenameTitle => 'Rename Rule';

  @override
  String get rewriteReplaceEmptyDel => 'Replace with (empty=delete, \$1/\$0)';

  @override
  String get rewriteRespStatusRange => 'Status Code (100–599)';

  @override
  String get rewriteRuleAdded => 'Rule added';

  @override
  String get rewriteRuleSaved => 'Rule saved';

  @override
  String get rewriteSaveCfgFail => 'Failed to save rewrite config';

  @override
  String get rewriteSaveMasterFail => 'Failed to save rewrite toggle';

  @override
  String get rewriteSaveRuleBtn => 'Save Rule';

  @override
  String rewriteSaveRuleErr(String err) {
    return 'Failed to save rule: $err';
  }

  @override
  String get rewriteScopeHeader => 'header';

  @override
  String get rewriteScopeQuery => 'query parameter';

  @override
  String get rewriteSearchHint => 'Search name, URL, filter or folder…';

  @override
  String get rewriteSelectAllCurrent => 'Select all';

  @override
  String rewriteSideBodyContentLabel(String side) {
    return '$side body (empty = clear $side body)';
  }

  @override
  String get rewriteSideReq => 'Request';

  @override
  String get rewriteSideResp => 'Response';

  @override
  String get rewriteSumClearReqBody => 'Clear request body';

  @override
  String get rewriteSumClearRespBody => 'Clear response body';

  @override
  String get rewriteSumDynReqTpl => 'Dynamic request template';

  @override
  String get rewriteSumDynRespTpl => 'Dynamic response template';

  @override
  String get rewriteSumEmptyBody => 'Empty body';

  @override
  String get rewriteSumEmptyRespBody => 'Empty response body';

  @override
  String rewriteSumExclude(String val) {
    return ' (exclude $val)';
  }

  @override
  String get rewriteSumFileBody => 'File body';

  @override
  String rewriteSumLegacyHeader(
    String side,
    String op,
    String name,
    String rest,
  ) {
    return '$side header $op $name$rest';
  }

  @override
  String rewriteSumLegacyOverwriteBody(String side) {
    return 'Overwrite $side body';
  }

  @override
  String rewriteSumLegacyReplaceBody(String side, String match, String rep) {
    return 'Replace $side body \"$match\" → \"$rep\"';
  }

  @override
  String rewriteSumLegacyStatus(String val) {
    return 'Status code → $val';
  }

  @override
  String rewriteSumLegacyUrl(String val) {
    return 'Request URL → $val';
  }

  @override
  String get rewriteSumLocalFile => 'Local file';

  @override
  String rewriteSumModCount(String label, int count, String preview) {
    return '$label · $count action(s) · $preview';
  }

  @override
  String rewriteSumModEmpty(String label) {
    return '$label · no active actions';
  }

  @override
  String get rewriteSumNoEnabledParts => 'no enabled parts';

  @override
  String get rewriteSumPreserveHost => ' · Preserve Host';

  @override
  String rewriteSumRedirect(String to, String ph, String ex) {
    return 'Redirect → $to$ph$ex';
  }

  @override
  String rewriteSumReplaceReqWrap(String parts) {
    return 'Replace Request ($parts)';
  }

  @override
  String rewriteSumReplaceRespWrap(String parts) {
    return 'Replace Response ($parts)';
  }

  @override
  String rewriteSumReqBodyChars(int count) {
    return 'Request body ($count chars)';
  }

  @override
  String get rewriteSumReqHeadersClear => 'Clear request headers';

  @override
  String rewriteSumReqHeadersCnt(int count) {
    return '$count request header(s)';
  }

  @override
  String rewriteSumReqLine(String val) {
    return 'Request line $val';
  }

  @override
  String rewriteSumRespBodyChars(int count) {
    return 'Response body ($count chars)';
  }

  @override
  String get rewriteSumRespHeadersClear => 'Clear response headers';

  @override
  String rewriteSumRespHeadersCnt(int count) {
    return '$count response header(s)';
  }

  @override
  String rewriteSumStatus(String val) {
    return 'Status $val';
  }

  @override
  String get rewriteTargetFormReq => 'Target form field (required)';

  @override
  String get rewriteTargetStrHint => 'Target string';

  @override
  String get rewriteTitle => 'Rewrite Rules';

  @override
  String rewriteToggledCount(String state, int count) {
    return '$state $count rule(s)';
  }

  @override
  String get rewriteTypeLegacyReq => 'Request (legacy)';

  @override
  String get rewriteTypeLegacyResp => 'Response (legacy)';

  @override
  String get rewriteTypeModifyReq => 'Modify Request';

  @override
  String get rewriteTypeModifyResp => 'Modify Response';

  @override
  String get rewriteTypeRedirect => 'Redirect';

  @override
  String get rewriteTypeReplaceReq => 'Replace Request';

  @override
  String get rewriteTypeReplaceResp => 'Replace Response';

  @override
  String get rewriteUrlMatchExpr => 'URL / Host Pattern';

  @override
  String get rewriteUrlQueryParams => 'Query Params';

  @override
  String get rewriteValidJsonHint => 'Valid JSON (e.g. a: 1)';

  @override
  String get rewriteVarHelperBtn => 'Variable Helper';

  @override
  String get rewriteWildcardHelp => 'Enable wildcards (* any, ? single char)';

  @override
  String get rewriteDynamicAssistAppendBodyBtn => 'Append to Body';

  @override
  String rewriteDynamicAssistAppendedBody(String expr) {
    return 'Appended $expr to body';
  }

  @override
  String get rewriteDynamicAssistAuto => 'Auto';

  @override
  String get rewriteDynamicAssistFilterRecentHint =>
      'Filter recent URL / method…';

  @override
  String rewriteDynamicAssistLiveVal(String val) {
    return 'Live value: $val';
  }

  @override
  String get rewriteDynamicAssistLookupHint => 'Enter an ID, value or key…';

  @override
  String get rewriteDynamicAssistLookupLabel =>
      'Reverse-lookup by value or key';

  @override
  String get rewriteDynamicAssistMatchContainsKey => 'Contains key';

  @override
  String get rewriteDynamicAssistMatchContainsValue => 'Contains value';

  @override
  String get rewriteDynamicAssistMatchExactKey => 'Exact key';

  @override
  String get rewriteDynamicAssistMatchExactValue => 'Exact value';

  @override
  String get rewriteDynamicAssistMatchListItem => 'List item';

  @override
  String get rewriteDynamicAssistMatchRule => 'Match';

  @override
  String rewriteDynamicAssistMatchesSec(int count) {
    return 'Matches ($count, tap to pick)';
  }

  @override
  String get rewriteDynamicAssistNeedTargetVal =>
      'Enter a target value above or pick a field with a value';

  @override
  String get rewriteDynamicAssistNoRecentFlows =>
      'No recent flows. Make a request or switch to Paste Sample.';

  @override
  String get rewriteDynamicAssistOutputList => 'Output list | list';

  @override
  String get rewriteDynamicAssistPasteLabel =>
      'Paste raw request (HTTP / JSON / Form / Query / Header)';

  @override
  String get rewriteDynamicAssistPasteSample => 'Paste Sample';

  @override
  String get rewriteDynamicAssistPreviewFail => 'Template preview failed';

  @override
  String get rewriteDynamicAssistPreviewOk =>
      'Preview succeeded (core rendered)';

  @override
  String get rewriteDynamicAssistRecentCaptures => 'Recent Flows';

  @override
  String get rewriteDynamicAssistRefreshFlowsTip => 'Refresh flows';

  @override
  String get rewriteDynamicAssistRetryPreview => 'Re-preview';

  @override
  String get rewriteDynamicAssistSmartReplaceBtn => 'Smart Replace';

  @override
  String rewriteDynamicAssistSmartReplaced(int count) {
    return 'Smart-replaced $count occurrence(s)';
  }

  @override
  String get rewriteDynamicAssistSub =>
      'Parse sample request, reverse-lookup paths & preview live';

  @override
  String rewriteDynamicAssistTargetNotFound(String target) {
    return 'Value \"$target\" not found in body. Use Append or Copy instead.';
  }

  @override
  String get rewriteDynamicAssistTitleReq =>
      'Dynamic Request · Variable Helper';

  @override
  String get rewriteDynamicAssistTitleResp =>
      'Dynamic Response · Variable Helper';

  @override
  String rewriteDynamicAssistVarsTreeSec(int count) {
    return 'Variable Tree ($count total)';
  }

  @override
  String get rewriteModifyAssistActFormJsonRemove => 'Form JSON Remove';

  @override
  String get rewriteModifyAssistActFormJsonSet => 'Form JSON Set';

  @override
  String get rewriteModifyAssistActFormRemove => 'Form Remove';

  @override
  String get rewriteModifyAssistActFormReplace => 'Form Replace';

  @override
  String get rewriteModifyAssistActFormSet => 'Form Set';

  @override
  String get rewriteModifyAssistActJsonRemove => 'JSON Remove';

  @override
  String get rewriteModifyAssistActJsonSet => 'JSON Set';

  @override
  String get rewriteModifyAssistActRemove => 'Remove';

  @override
  String get rewriteModifyAssistActReplace => 'Replace';

  @override
  String get rewriteModifyAssistActSet => 'Set';

  @override
  String get rewriteModifyAssistActTextReplace => 'Text / Regex Replace';

  @override
  String get rewriteModifyAssistAddAndPreview => 'Add & Preview';

  @override
  String rewriteModifyAssistAddedToRule(String summary) {
    return 'Added to rule: $summary';
  }

  @override
  String get rewriteModifyAssistAfterBody => 'Result Body';

  @override
  String rewriteModifyAssistAfterFormFields(int count) {
    return 'Result Form Fields ($count)';
  }

  @override
  String get rewriteModifyAssistAfterHeaders => 'Result Headers';

  @override
  String rewriteModifyAssistApplyAllArray(String path) {
    return 'Apply to all array items ($path)';
  }

  @override
  String get rewriteModifyAssistCreateMissing =>
      'Create if missing (createMissing)';

  @override
  String get rewriteModifyAssistEmptyBody => '(Empty body)';

  @override
  String get rewriteModifyAssistEmptyFormFields => 'No matching form fields';

  @override
  String rewriteModifyAssistEmptyScopeItems(String scope) {
    return 'No $scope items available';
  }

  @override
  String rewriteModifyAssistExistingCount(int count) {
    return '$count action(s) in rule';
  }

  @override
  String get rewriteModifyAssistFilterFieldHint =>
      'Filter name / path / value…';

  @override
  String get rewriteModifyAssistLblAction => 'Action';

  @override
  String get rewriteModifyAssistLblFindRegex => 'Find / Regex';

  @override
  String get rewriteModifyAssistLblFormField => 'Form field';

  @override
  String get rewriteModifyAssistLblFormFieldReq => 'Form field (required)';

  @override
  String get rewriteModifyAssistLblFormJsonPath =>
      'Form JSON path (e.g. user.isVip)';

  @override
  String get rewriteModifyAssistLblHeaderName => 'Header name';

  @override
  String get rewriteModifyAssistLblHeaderReq => 'Header name (required)';

  @override
  String get rewriteModifyAssistLblJsonPath =>
      'JSON path (e.g. data.user.isVip)';

  @override
  String get rewriteModifyAssistLblNullFixed => 'Fixed null';

  @override
  String get rewriteModifyAssistLblOuterForm =>
      'Outer form field (e.g. data / payload)';

  @override
  String get rewriteModifyAssistLblParamName => 'Param name';

  @override
  String get rewriteModifyAssistLblParamOpt => 'Param name (empty = whole)';

  @override
  String get rewriteModifyAssistLblRemoveCond =>
      'Match value (empty = remove all)';

  @override
  String get rewriteModifyAssistLblReplaceWith =>
      'Replace with (\$1 / \$0 for regex)';

  @override
  String get rewriteModifyAssistLblScope => 'Target';

  @override
  String get rewriteModifyAssistLblSetValHint => 'Value (overwrites or adds)';

  @override
  String get rewriteModifyAssistLblTargetVal => 'Value';

  @override
  String get rewriteModifyAssistLblValueType => 'Type';

  @override
  String get rewriteModifyAssistNeedFieldOrPath =>
      'Select or enter a field name / JSON path first';

  @override
  String get rewriteModifyAssistNeedOuterForm =>
      'Enter the outer form field name first';

  @override
  String get rewriteModifyAssistNeedSearchText => 'Enter text or regex to find';

  @override
  String get rewriteModifyAssistNoRecentFlows =>
      'No recent flows. Switch to Paste Sample to paste JSON/HTTP.';

  @override
  String get rewriteModifyAssistPasteReqLabel =>
      'Paste request (HTTP / JSON / Query / Headers)';

  @override
  String get rewriteModifyAssistPasteRespLabel =>
      'Paste response (HTTP / JSON / Headers / Text)';

  @override
  String rewriteModifyAssistPreviewErrItem(String summary, String err) {
    return '$summary — Error: $err';
  }

  @override
  String rewriteModifyAssistPreviewHit(int count) {
    return 'Preview matched ($count applied)';
  }

  @override
  String get rewriteModifyAssistPreviewNoChange =>
      'Preview done (no change on sample)';

  @override
  String get rewriteModifyAssistQueryChanges => 'Query Changes';

  @override
  String get rewriteModifyAssistQuickGenHeader => 'Quick Generate Action';

  @override
  String get rewriteModifyAssistRefreshPreview => 'Refresh Preview';

  @override
  String get rewriteModifyAssistScopeParam => 'Query';

  @override
  String get rewriteModifyAssistScopeReqBody => 'Req Body';

  @override
  String get rewriteModifyAssistScopeReqHeader => 'Req Header';

  @override
  String get rewriteModifyAssistScopeRespBody => 'Resp Body';

  @override
  String get rewriteModifyAssistScopeRespHeader => 'Resp Header';

  @override
  String get rewriteModifyAssistSub =>
      'Tap fields to generate actions & preview live Diff';

  @override
  String get rewriteModifyAssistTapToFill => 'Tap field to fill above';

  @override
  String get rewriteModifyAssistTitleReq => 'Modify Request · Helper';

  @override
  String get rewriteModifyAssistTitleResp => 'Modify Response · Helper';

  @override
  String get rewriteModifyAssistTypeBool => 'Boolean';

  @override
  String get rewriteModifyAssistTypeNumber => 'Number';

  @override
  String get rewriteModifyAssistTypeString => 'String';

  @override
  String get settingsBannerAction => 'Configure';

  @override
  String get settingsBannerSub =>
      'Recommended to avoid disconnects on lock or missed breakpoint alerts.';

  @override
  String get settingsItemAbout => 'About Qing';

  @override
  String get settingsItemAppFilter => 'App Capture Filter';

  @override
  String get settingsItemAppearance => 'Appearance & Theme';

  @override
  String get settingsItemCaptureProto => 'Capture & Protocols';

  @override
  String get settingsItemDiag => 'Core Status & Diagnostics';

  @override
  String get settingsItemHistoryStorage => 'History & Storage';

  @override
  String get settingsItemNetDns => 'Network & DNS';

  @override
  String get settingsItemShortcutsPerm => 'Shortcuts & Permissions';

  @override
  String get settingsItemUpstream => 'Upstream Proxy & Presets';

  @override
  String settingsNewVersionBadge(String ver) {
    return 'New $ver';
  }

  @override
  String get settingsPendingConfig => 'Setup Needed';

  @override
  String get settingsSecCaptureNet => 'Capture & Network';

  @override
  String get settingsSecExpSys => 'Experience & System';

  @override
  String get settingsSecStatusAbout => 'Status & About';

  @override
  String get settingsSubBlacklist => 'Blocklist';

  @override
  String get settingsSubCoreNotStartedLocal =>
      'Core stopped · local prefs only';

  @override
  String get settingsSubCoreReadyProto =>
      'Core ready · tap to configure HTTPS & protocols';

  @override
  String settingsSubDiagDisk(String size) {
    return 'Ready · disk $size';
  }

  @override
  String get settingsSubDiagReady => 'Ready · view metrics & copy diagnostics';

  @override
  String get settingsSubDiagStopped => 'Stopped · view status & diagnostics';

  @override
  String settingsSubDiagTunActive(int count) {
    return 'Ready · TUN active ($count conn)';
  }

  @override
  String get settingsSubDnsSystem => 'DNS: System';

  @override
  String get settingsSubFilterAll => 'Current: All apps';

  @override
  String settingsSubFilterCount(String mode, int count) {
    return '$mode ($count apps)';
  }

  @override
  String get settingsSubHistoryDefault =>
      'Retention · custom folder · auto-save';

  @override
  String settingsSubHistoryRetention(String label, String sizePart) {
    return 'Keep $label$sizePart';
  }

  @override
  String settingsSubHistorySize(String size) {
    return ' · $size';
  }

  @override
  String get settingsSubHttpsOff => 'HTTPS decryption off';

  @override
  String get settingsSubHttpsOn => 'HTTPS decryption on';

  @override
  String get settingsSubIncognito => 'Incognito';

  @override
  String get settingsSubOverlayGranted => 'Overlay permitted';

  @override
  String get settingsSubOverlayOff => 'Overlay disabled';

  @override
  String get settingsSubOverlayRunning => 'Overlay running';

  @override
  String get settingsSubPermBattery => 'Battery optimization exemption needed';

  @override
  String get settingsSubPermBoth =>
      'Background & notification permissions needed';

  @override
  String get settingsSubPermNotif =>
      'Foreground & breakpoint notifications off';

  @override
  String get settingsSubQuicAllow => 'QUIC allowed';

  @override
  String get settingsSubQuicBlockOn => 'Block QUIC on';

  @override
  String settingsSubShortcutTile(String overlay) {
    return 'Quick Tile · $overlay';
  }

  @override
  String get settingsSubUpstreamDirect =>
      'Direct · tap to configure presets & routing';

  @override
  String get settingsSubWhitelist => 'Allowlist';

  @override
  String get settingsTitle => 'Settings';

  @override
  String settingsVersionLabel(String ver) {
    return 'Version $ver';
  }

  @override
  String settingsVersionUpgradable(String cur, String next) {
    return 'Current $cur · Update to $next';
  }

  @override
  String get sseCopiedAll => 'Copied all SSE events';

  @override
  String get sseCopiedEvent => 'Copied event';

  @override
  String get sseCopyAllBtn => 'Copy All';

  @override
  String get sseCopyEventTip => 'Copy event';

  @override
  String get sseEmptySub => 'Server-sent text/event-stream events appear here.';

  @override
  String get sseEmptyTitle => 'No SSE events yet';

  @override
  String get sseNoMatchTitle => 'No matching SSE events';

  @override
  String get sseSearchHint => 'Search event type, ID or data…';

  @override
  String get sseStateClosed => 'Stream closed';

  @override
  String get sseStateOpen => 'Stream open';

  @override
  String sseStatusSummary(String state, int total) {
    return '$state · $total event(s)';
  }

  @override
  String get sslProxyingAutoReject => 'Auto-bypass on TLS rejection';

  @override
  String get sslProxyingAutoRejectSub =>
      'Bypass automatically when pinning rejects MITM cert';

  @override
  String get sslProxyingBadgeExclude => 'Bypass';

  @override
  String get sslProxyingBadgeInclude => 'Include';

  @override
  String get sslProxyingBypassClearFail => 'Failed to clear bypass list';

  @override
  String get sslProxyingBypassCleared => 'Auto-bypass list cleared';

  @override
  String get sslProxyingBypassEmptySub =>
      'Hosts triggering pinning will appear here when auto-bypass is enabled.';

  @override
  String get sslProxyingBypassEmptyTitle => 'No Auto-Bypassed Hosts';

  @override
  String sslProxyingBypassMeta(String reason, int hits, int bypasses) {
    return '$reason · $hits hit(s) · $bypasses bypass(es)';
  }

  @override
  String get sslProxyingClearAllBypassBtn => 'Clear All Bypasses';

  @override
  String sslProxyingClearBypassMsg(int count) {
    return 'Clear all $count temporary bypass entry(ies)?';
  }

  @override
  String get sslProxyingClearBypassTitle => 'Clear Auto-Bypass List';

  @override
  String sslProxyingDeleteMsg(String name) {
    return 'Delete policy \"$name\"?';
  }

  @override
  String get sslProxyingDeleteTitle => 'Delete SSL Policy';

  @override
  String get sslProxyingDomainRules => 'Domain Rules (one per line)';

  @override
  String get sslProxyingEditPolicy => 'Edit SSL Policy';

  @override
  String get sslProxyingErrNeedName => 'Enter a policy name';

  @override
  String get sslProxyingErrNeedRule => 'Enter at least one domain rule';

  @override
  String get sslProxyingInternalReadonly => 'Built-in read-only';

  @override
  String get sslProxyingLoadErrLock =>
      'Failed to load SSL policy; write locked to prevent overwriting.';

  @override
  String get sslProxyingLoadFail => 'Load Failed';

  @override
  String get sslProxyingMenuPromote => 'Make Permanent Exclude';

  @override
  String get sslProxyingMenuRemoveBypass => 'Remove (Resume Decrypt)';

  @override
  String get sslProxyingModeExclude => 'Exclude (Bypass)';

  @override
  String get sslProxyingModeInclude => 'Include (Decrypt only)';

  @override
  String get sslProxyingNewPolicy => 'New SSL Policy';

  @override
  String get sslProxyingNewPolicyBtn => 'New Policy';

  @override
  String get sslProxyingPolicyName => 'Policy Name';

  @override
  String get sslProxyingPolicySub => 'Supports wildcards *.example.com and IPs';

  @override
  String get sslProxyingPromoteWild => 'Promote parent wildcard (*.parent)';

  @override
  String get sslProxyingPromoteWildSub =>
      'Promote to *.parent when multiple subdomains fail';

  @override
  String get sslProxyingPromotedOk => 'Promoted to permanent exclude rule';

  @override
  String sslProxyingRulesPreview(int count, String preview) {
    return '$count rule(s): $preview';
  }

  @override
  String sslProxyingSaveErr(String err) {
    return 'Failed to save SSL policy: $err';
  }

  @override
  String get sslProxyingSavePolicyBtn => 'Save Policy';

  @override
  String sslProxyingSavedPolicyNamed(String name) {
    return 'Saved SSL policy \"$name\"';
  }

  @override
  String sslProxyingSecProfiles(int count) {
    return 'Profiles ($count)';
  }

  @override
  String get sslProxyingSilentBypass => 'Silent bypass (hide from list)';

  @override
  String get sslProxyingSilentDrop => 'Silent drop detection (Pinning)';

  @override
  String get sslProxyingSilentDropSub =>
      'Bypass after repeated immediate disconnects post-handshake';

  @override
  String sslProxyingTabBypassCount(int count) {
    return 'Auto-Bypass ($count)';
  }

  @override
  String get sslProxyingTabPolicy => 'Policies';

  @override
  String get sslProxyingTitle => 'SSL Proxying & Auto-Bypass';

  @override
  String get tcpEmptySub => 'No raw TCP segments captured.';

  @override
  String get tcpEmptyTitle => 'No TCP stream data';

  @override
  String get tcpNoSegSub => 'No data transferred in this session.';

  @override
  String get tcpNoSegTitle => 'No TCP segments';

  @override
  String tcpSniffedProto(String proto) {
    return 'Protocol: $proto';
  }

  @override
  String get throttleActiveBadge => 'Active';

  @override
  String throttleBatchDeleteMsg(int count) {
    return 'Delete $count selected profile(s)? This cannot be undone.';
  }

  @override
  String get throttleBatchDeleteTitle => 'Delete Profiles';

  @override
  String throttleCopiedNamed(String name) {
    return 'Duplicated \"$name\"';
  }

  @override
  String get throttleCopySuffix => ' Copy';

  @override
  String throttleDefaultNamePrefix(String host) {
    return 'Throttle $host';
  }

  @override
  String throttleDeleteMsg(String title) {
    return 'Delete profile \"$title\"? This cannot be undone.';
  }

  @override
  String get throttleDeleteSelected => 'Delete Selected';

  @override
  String get throttleDeleteTitle => 'Delete Profile';

  @override
  String throttleDeletedCount(int count) {
    return 'Deleted $count profile(s)';
  }

  @override
  String get throttleDownBandLat => 'Download bandwidth & latency';

  @override
  String get throttleEditorEditTitle => 'Edit Throttle Profile';

  @override
  String get throttleEditorModeLabel => 'Mode';

  @override
  String get throttleEditorNameHint => 'e.g. Slow 3G / Payment min 2s';

  @override
  String get throttleEditorNewTitle => 'New Throttle Profile';

  @override
  String get throttleEmptySub =>
      'Tap a preset above or New Throttle below to customize bandwidth, loss, delay, or min duration.';

  @override
  String get throttleEmptyTitle => 'No Throttle Profiles';

  @override
  String get throttleErrNeedBothHostPath => 'Enter both host and path';

  @override
  String get throttleErrNeedDelay => 'Enter at least one delay > 0 ms';

  @override
  String get throttleErrNeedHost => 'Enter host match (supports *, * for all)';

  @override
  String get throttleErrNeedMinDur => 'Enter min duration > 0 ms';

  @override
  String get throttleErrNeedPath => 'Enter a path pattern (e.g. /api/*)';

  @override
  String get throttleExportFail => 'Failed to export throttle rules';

  @override
  String get throttleExportedShare => 'Exported throttle config & opened share';

  @override
  String throttleGlobalPresetName(String name) {
    return 'Global · $name';
  }

  @override
  String get throttleHostMatchLabel => 'Host pattern (* ? wildcard, * for all)';

  @override
  String throttleImportedCount(String count) {
    return 'Imported $count throttle profile(s)';
  }

  @override
  String get throttleLblLatMs => 'Latency ms';

  @override
  String get throttleLblLossPct => 'Packet loss (0–100%)';

  @override
  String get throttleLblMaxFloorMs => 'Max floor (ms)';

  @override
  String get throttleLblMaxKbps => 'Max kbps';

  @override
  String get throttleLblMaxMs => 'Max (ms)';

  @override
  String get throttleLblMinFloorMs => 'Min floor (ms)';

  @override
  String get throttleLblMinKbps => 'Min kbps';

  @override
  String get throttleLblMinMs => 'Min (ms)';

  @override
  String throttleLoadErrEx(String err) {
    return 'Error loading throttle config: $err';
  }

  @override
  String get throttleLoadErrLock =>
      'Failed to load throttle config; write locked to prevent overwriting.';

  @override
  String get throttleLoadFailSub => 'Ensure local core is running and retry.';

  @override
  String get throttleLoadFailTitle => 'Failed to Load Config';

  @override
  String throttleLossSuffix(String pct) {
    return ' · Loss $pct%';
  }

  @override
  String get throttleMatchByHost => 'By Host';

  @override
  String get throttleMatchByPath => 'By Path';

  @override
  String get throttleMatchHostPath => 'Host + Path';

  @override
  String get throttleMenuBatchDelete => 'Batch Delete';

  @override
  String get throttleMenuDeleteProfile => 'Delete Profile';

  @override
  String get throttleMenuDuplicate => 'Duplicate';

  @override
  String get throttleMenuEditProfile => 'Edit Profile';

  @override
  String get throttleMenuExport => 'Export Config';

  @override
  String get throttleMenuImport => 'Import Config';

  @override
  String get throttleMenuOfflineDrop => 'Offline (Drop immediately)';

  @override
  String get throttleMenuOfflineHang => 'Offline (Hang)';

  @override
  String get throttleMenuSetActive => 'Set Active & Enable';

  @override
  String get throttleMenuSort => 'Reorder';

  @override
  String get throttleMinDurRange => 'Min total duration range (ms)';

  @override
  String get throttleModeCustomDesc => 'Custom bandwidth / latency / loss';

  @override
  String get throttleModeDelayDesc => 'Delay (extra wait before req/resp)';

  @override
  String get throttleModeMinDurDesc => 'Min Duration (pad wait to floor)';

  @override
  String get throttleNoMatchSub => 'Clear search to view all profiles.';

  @override
  String get throttleNoMatchTitle => 'No Matching Profiles';

  @override
  String get throttleOfflineDropName => 'Offline (Drop)';

  @override
  String get throttleOfflineHangName => 'Offline (Hang)';

  @override
  String get throttlePathMatchLabel =>
      'Path pattern (no query, e.g. /api/v1/*)';

  @override
  String get throttlePathWildcard => 'Enable path wildcards (* / ?)';

  @override
  String throttlePresetEnabled(String name) {
    return 'Enabled preset \"$name\"';
  }

  @override
  String get throttlePresetsSecTitle =>
      'Built-in Presets (tap to apply globally)';

  @override
  String get throttleProfileNameLabel => 'Profile Name';

  @override
  String get throttleRenameTitle => 'Rename Profile';

  @override
  String get throttleReqDelayRange => 'Request delay range (ms)';

  @override
  String get throttleRespDelayRange => 'Response delay range (ms)';

  @override
  String get throttleSaveBlocked =>
      'Throttle config not loaded; write blocked.';

  @override
  String throttleSaveErr(String err) {
    return 'Failed to save throttle config: $err';
  }

  @override
  String get throttleSaveProfileBtn => 'Save Profile';

  @override
  String throttleScopeHost(String host) {
    return 'Host: $host';
  }

  @override
  String throttleScopeHostPath(String host, String path) {
    return 'Host: $host · Path: $path';
  }

  @override
  String throttleScopePath(String path) {
    return 'Path: $path';
  }

  @override
  String get throttleSearchHint => 'Search name, host, path or mode…';

  @override
  String throttleSelectedCount(int count) {
    return '$count selected';
  }

  @override
  String get throttleSortTitle => 'Reorder Throttle Profiles';

  @override
  String throttleSumCustom(
    String up,
    int upLat,
    String down,
    int downLat,
    String loss,
  ) {
    return 'Custom · Up $up(${upLat}ms) / Down $down(${downLat}ms)$loss';
  }

  @override
  String throttleSumDelay(String req, String resp) {
    return 'Delay · Req $req / Resp $resp';
  }

  @override
  String throttleSumMinDur(String val) {
    return 'Min Duration · ≥ $val';
  }

  @override
  String throttleSumPreset(String name, int down, int lat, String loss) {
    return '$name · Down ${down}kbps · ${lat}ms$loss';
  }

  @override
  String get throttleTitle => 'Network Throttle';

  @override
  String get throttleUnsupportedFmt => 'Unsupported format';

  @override
  String get throttleUpBandLat => 'Upload bandwidth & latency';

  @override
  String timeDaysAgo(int n) {
    return '${n}d ago';
  }

  @override
  String timeHoursAgo(int n) {
    return '${n}h ago';
  }

  @override
  String get timeJustNow => 'Just now';

  @override
  String timeMinutesAgo(int n) {
    return '${n}m ago';
  }

  @override
  String get timeNeverChecked => 'Not checked yet';

  @override
  String toolsBpPendingBanner(int count) {
    return '$count pending breakpoint(s) waiting';
  }

  @override
  String get toolsBpPendingBannerSub => 'Tap to edit, resume or abort';

  @override
  String get toolsBpReadFail => 'Failed to read breakpoints; toggle cancelled';

  @override
  String toolsBpSaveToggleFail(String err) {
    return 'Failed to save breakpoint toggle: $err';
  }

  @override
  String toolsBpSubIdle(int count) {
    return '$count rule(s) · intercept, edit, resume or abort';
  }

  @override
  String toolsBpSubPending(int pending, int total) {
    return '$pending pending · $total rule(s)';
  }

  @override
  String get toolsCollabBannerAnon => 'Collab · Controlled by desktop';

  @override
  String get toolsCollabBannerDesc =>
      'Rewrite, breakpoints, gateway & throttle follow desktop settings while in collab mode.';

  @override
  String toolsCollabBannerNamed(String name) {
    return 'Collab · Controlled by \"$name\"';
  }

  @override
  String get toolsComposerSub =>
      'Build & send custom requests through local proxy';

  @override
  String get toolsDesktopControlled => 'Controlled by desktop in collab mode';

  @override
  String get toolsFetchRulesFail =>
      'Cannot fetch rules from desktop. Ensure qing is running.';

  @override
  String get toolsGwReadFail =>
      'Failed to read gateway config; toggle cancelled';

  @override
  String toolsGwSaveToggleFail(String err) {
    return 'Failed to save gateway toggle: $err';
  }

  @override
  String toolsGwSub(int count) {
    return '$count rule(s) · bypass, block or suspend';
  }

  @override
  String get toolsHistorySub => 'Snapshots, stars, HAR / .flow import & export';

  @override
  String get toolsHistoryTitle => 'History & Archives';

  @override
  String get toolsHlSub =>
      'Auto-color or strike flows by method, status, type or hit';

  @override
  String get toolsManualSyncBtn => 'Sync Desktop Rules Locally';

  @override
  String get toolsMcpLanOn => 'LAN On';

  @override
  String get toolsMcpSubCollab =>
      'Collab: view desktop MCP config & local status';

  @override
  String get toolsMcpSubLocal =>
      '18 capture & rule MCP tools with LAN & token auth';

  @override
  String get toolsMcpTitle => 'MCP Server';

  @override
  String get toolsNeedPairSync =>
      'Pair a desktop in Collab tab before syncing rules';

  @override
  String get toolsOverlaySubOff => 'Off · zero overhead when disabled';

  @override
  String get toolsOverlaySubOn =>
      'On · draggable counter, preview & breakpoint dot';

  @override
  String get toolsOverlayTitle => 'Floating Overlay';

  @override
  String get toolsRefreshTip => 'Refresh rules';

  @override
  String toolsRwSub(int count) {
    return '$count rule(s) · rewrite headers, body or redirect';
  }

  @override
  String get toolsRwToggleFail => 'Failed to save rewrite toggle';

  @override
  String get toolsSecAi => 'AI & Automation';

  @override
  String get toolsSecDebug => 'Debug Tools';

  @override
  String get toolsSecInterceptCollab =>
      'Interception & Network (Desktop-controlled in Collab)';

  @override
  String get toolsSecInterceptLocal => 'Interception & Network (Local Core)';

  @override
  String get toolsSslSub =>
      'Domain include/exclude policies & pinning auto-bypass';

  @override
  String toolsSyncBpCount(int count) {
    return 'Breakpoints ($count)';
  }

  @override
  String get toolsSyncDialogSub =>
      'Select modules to save locally for standalone mode.';

  @override
  String get toolsSyncDialogTitle => 'Sync Desktop Rules to Device';

  @override
  String get toolsSyncFail => 'Sync failed';

  @override
  String toolsSyncGwCount(int count) {
    return 'Gateway ($count)';
  }

  @override
  String get toolsSyncModeMerge => 'Merge';

  @override
  String get toolsSyncModeReplace => 'Replace';

  @override
  String get toolsSyncNowBtn => 'Sync Now';

  @override
  String get toolsSyncOk => 'Sync complete';

  @override
  String toolsSyncRwCount(int count) {
    return 'Rewrite ($count)';
  }

  @override
  String toolsSyncThCount(int count) {
    return 'Throttle ($count)';
  }

  @override
  String get toolsThReadFail =>
      'Failed to read throttle config; toggle cancelled';

  @override
  String toolsThSaveToggleFail(String err) {
    return 'Failed to save throttle toggle: $err';
  }

  @override
  String toolsThSub(int count) {
    return '$count profile(s) · 2G/3G/offline & custom delay';
  }

  @override
  String get toolsTitle => 'Debugging & Interception Tools';

  @override
  String uiKitCodeGenTitle(int count) {
    return 'Generate Code ($count)';
  }

  @override
  String get uiKitCollapseAll => 'Collapse all';

  @override
  String uiKitCountItems(int count) {
    return '$count items';
  }

  @override
  String get uiKitDiffNoChanges => 'Both sides are identical';

  @override
  String get uiKitExpandAll => 'Expand all';

  @override
  String get uiKitFindClose => 'Close search';

  @override
  String get uiKitFindInContentHint => 'Find in content…';

  @override
  String get uiKitFindNext => 'Next match';

  @override
  String get uiKitFindOpen => 'Find in page';

  @override
  String get uiKitFindPrev => 'Previous match';

  @override
  String get uiKitFindZero => '0 items';

  @override
  String get uiKitFormat => 'Format';

  @override
  String uiKitJsonErr(String err) {
    return 'Invalid JSON: $err';
  }

  @override
  String uiKitJsonFixBeforeSave(String err) {
    return 'Fix JSON syntax before saving: $err';
  }

  @override
  String get uiKitMinify => 'Minify';

  @override
  String uiKitTextTruncated(String kb) {
    return '… (Content truncated, showing first ${kb}KB)';
  }

  @override
  String get uiKitWrapDisable => 'Disable word wrap';

  @override
  String get uiKitWrapEnable => 'Enable word wrap';

  @override
  String get updateCheckFailed =>
      'Failed to check for updates. Retry later or visit the Releases page.';

  @override
  String updateCheckFailedErr(String err) {
    return 'Update check failed: $err';
  }

  @override
  String get updateInvalidResp =>
      'Invalid update response format. Please try again later.';

  @override
  String get updateNoRelease =>
      'No official release found. Please visit the Releases page.';

  @override
  String get upstreamAddPreset => 'Add Preset';

  @override
  String get upstreamBypassLan => 'Bypass LAN & loopback';

  @override
  String upstreamDeleteMsg(String name) {
    return 'Delete preset \"$name\"?';
  }

  @override
  String get upstreamDeleteTitle => 'Delete Preset';

  @override
  String get upstreamEditPreset => 'Edit Upstream Preset';

  @override
  String get upstreamEmptySub =>
      'Save frequent proxies as presets for quick switching.';

  @override
  String get upstreamEmptyTitle => 'No Presets Yet';

  @override
  String get upstreamFallbackDirect => 'Fallback to direct when unavailable';

  @override
  String upstreamLatencySuffix(int ms) {
    return ' (${ms}ms)';
  }

  @override
  String get upstreamModeAllow => 'Only matched via upstream';

  @override
  String get upstreamModeBypass => 'Bypass matched hosts';

  @override
  String get upstreamNeedAddr => 'Enter an upstream proxy address first';

  @override
  String get upstreamNewPreset => 'New Upstream Preset';

  @override
  String get upstreamPresetName => 'Preset Name';

  @override
  String upstreamPresetsSec(int count) {
    return 'Presets ($count)';
  }

  @override
  String get upstreamProxyAddr => 'Proxy Address';

  @override
  String get upstreamProxyAddrProto => 'Upstream Address (HTTP / SOCKS5)';

  @override
  String get upstreamRetryConnect => 'Retry';

  @override
  String get upstreamRulesAllowLabel => 'Domains via upstream (empty = all)';

  @override
  String get upstreamRulesBypassLabel => 'Direct bypass domains (one per line)';

  @override
  String get upstreamRulesHintEmptyAll =>
      'Domain rules (empty = all via upstream)';

  @override
  String get upstreamSaveConfigTip => 'Save config';

  @override
  String get upstreamSaved => 'Upstream proxy config saved';

  @override
  String get upstreamStateDegraded => 'Upstream unreachable (direct fallback)';

  @override
  String get upstreamStateDirect => 'Direct connection (disabled)';

  @override
  String get upstreamStateFailed => 'Upstream failed (strict mode)';

  @override
  String get upstreamStateOk => 'Upstream proxy healthy';

  @override
  String get upstreamTagGlobal => 'Global';

  @override
  String get upstreamTagRules => 'Rules';

  @override
  String get upstreamTestBtn => 'Test Connection';

  @override
  String upstreamTestFail(String err) {
    return 'Connection failed: $err';
  }

  @override
  String upstreamTestOk(String latency) {
    return 'Connected$latency';
  }

  @override
  String get upstreamTitle => 'Upstream Proxy & Presets';

  @override
  String get upstreamUnreachable => 'Unreachable';

  @override
  String get wsActionDrop => 'Drop';

  @override
  String get wsActionForward => 'Forward';

  @override
  String wsBinaryFrameSize(String size) {
    return '[Binary · $size]';
  }

  @override
  String wsBinaryFrameTapHex(String size) {
    return '[Binary · $size] Tap for Hex';
  }

  @override
  String wsBinaryShort(String size) {
    return '[Binary · $size]';
  }

  @override
  String get wsCloseDefault => 'CLOSE Connection closed';

  @override
  String get wsCollapse => 'Collapse';

  @override
  String get wsConnClosed => 'Closed';

  @override
  String get wsConnOpen => 'Open';

  @override
  String get wsCopiedMsg => 'Copied message payload';

  @override
  String get wsDirDown => 'Down ↓';

  @override
  String get wsDirRecvLabel => 'Recv ↓';

  @override
  String get wsDirRecvShort => 'Recv';

  @override
  String get wsDirSentLabel => 'Sent ↑';

  @override
  String get wsDirSentShort => 'Sent';

  @override
  String get wsDirToClient => 'To Client ↓';

  @override
  String get wsDirToServer => 'To Server ↑';

  @override
  String get wsDirUp => 'Up ↑';

  @override
  String wsDroppedSuffix(int count) {
    return ' (dropped $count)';
  }

  @override
  String get wsEmptyData => '<empty data>';

  @override
  String get wsEmptyMessage => '<empty message>';

  @override
  String get wsEmptyPayload => '<empty payload>';

  @override
  String get wsEmptySub =>
      'Frames will appear here in real time once connected.';

  @override
  String get wsEmptyTitle => 'No WebSocket frames yet';

  @override
  String get wsExpandFull => 'Expand';

  @override
  String get wsFilterDownOnly => 'Received only ↓';

  @override
  String get wsFilterUpOnly => 'Sent only ↑';

  @override
  String wsHexTruncated(int len) {
    return '… ($len B total, previewing first 1KB)';
  }

  @override
  String get wsHideHeartbeat => 'Hide heartbeat (PING/PONG)';

  @override
  String get wsHintBase64Frame => 'Enter Base64 binary frame…';

  @override
  String get wsHintTextFrame => 'Enter text/JSON frame to send…';

  @override
  String wsHoldBannerTitle(int count) {
    return 'Intercepted ($count held)';
  }

  @override
  String get wsHoldExpired => 'Held frame expired or already handled';

  @override
  String get wsHoldOff => 'WS frame interception disabled';

  @override
  String get wsHoldOn => 'WS frame interception enabled';

  @override
  String get wsHoldToggle => 'Intercept';

  @override
  String get wsInjected => 'WebSocket frame sent';

  @override
  String get wsNoMatchSub =>
      'Try clearing search or disabling heartbeat/direction filters.';

  @override
  String get wsNoMatchTitle => 'No matching messages';

  @override
  String wsOpFailed(String err) {
    return 'Operation failed: $err';
  }

  @override
  String get wsPanelTitle => 'WS Inject & Intercept';

  @override
  String wsPanelTitleActive(String pending) {
    return 'WS Inject & Intercept (Active$pending)';
  }

  @override
  String wsPendingSuffix(int count) {
    return ' · $count held';
  }

  @override
  String get wsSearchHint => 'Search WebSocket messages…';

  @override
  String get wsSendBtn => 'Send';

  @override
  String wsSendFailed(String err) {
    return 'Send failed: $err';
  }

  @override
  String wsSetFailed(String err) {
    return 'Failed to update: $err';
  }

  @override
  String wsStatusSummary(String state, int total, String dropped) {
    return '$state · $total frame(s)$dropped';
  }

  @override
  String get wsViewChat => 'Chat';

  @override
  String get wsViewList => 'List';

  @override
  String get wsZippedTag => ' · Decompressed';
}
