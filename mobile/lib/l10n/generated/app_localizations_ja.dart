// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Japanese (`ja`).
class AppLocalizationsJa extends AppLocalizations {
  AppLocalizationsJa([String locale = 'ja']) : super(locale);

  @override
  String get commonAdd => '追加';

  @override
  String get commonAll => 'すべて';

  @override
  String commonAllCount(int count) {
    return 'すべて ($count)';
  }

  @override
  String get commonApply => '適用';

  @override
  String get commonCancel => 'キャンセル';

  @override
  String get commonClear => 'クリア';

  @override
  String get commonClearSearch => '検索をクリア';

  @override
  String get commonClose => '閉じる';

  @override
  String get commonConfirm => '確認';

  @override
  String get commonCopied => 'コピー済み';

  @override
  String commonCopiedLabel(String label) {
    return '$label をコピーしました';
  }

  @override
  String get commonCopy => 'コピー';

  @override
  String get commonCopyFailed => 'コピーに失敗しました';

  @override
  String get commonDelete => '削除';

  @override
  String get commonDeselectAll => '選択解除';

  @override
  String get commonDesktopOnlyExport => 'エクスポートはデスクトップ版のみ対応しています';

  @override
  String get commonDisabled => '無効';

  @override
  String get commonDone => '完了';

  @override
  String get commonEdit => '編集';

  @override
  String get commonEnabled => '有効';

  @override
  String get commonExportFailed => 'エクスポートに失敗しました';

  @override
  String get commonFollowSystem => 'システムに従う';

  @override
  String get commonImportFailed => 'インポートに失敗しました';

  @override
  String commonImportFailedErr(String err) {
    return 'インポートに失敗しました：$err';
  }

  @override
  String commonImportFailedHttp(int code) {
    return 'インポートに失敗しました (HTTP $code)';
  }

  @override
  String get commonInvalidRespFormat => '応答形式が無効です';

  @override
  String get commonManage => '管理';

  @override
  String commonNetworkErr(String err) {
    return 'ネットワークエラー：$err';
  }

  @override
  String get commonNoContent => '内容なし';

  @override
  String get commonNoResponse => '応答なし';

  @override
  String get commonNotStarted => '未起動';

  @override
  String get commonNothingToCopy => 'コピーできる内容がありません';

  @override
  String get commonOff => 'オフ';

  @override
  String get commonOn => 'オン';

  @override
  String commonOpenFolderFailed(Object msg) {
    return 'フォルダーを開けませんでした: $msg';
  }

  @override
  String commonParseFailedHttp(int code) {
    return '解析に失敗しました (HTTP $code)';
  }

  @override
  String get commonReady => '準備完了';

  @override
  String get commonRefresh => '更新';

  @override
  String get commonReload => '再読み込み';

  @override
  String commonReqFailedErr(String err) {
    return 'リクエスト失敗：$err';
  }

  @override
  String get commonRetry => '再試行';

  @override
  String commonRootCount(int count) {
    return 'ルート ($count)';
  }

  @override
  String get commonRunning => '実行中';

  @override
  String get commonSave => '保存';

  @override
  String commonSaveFailed(Object msg) {
    return '保存に失敗しました: $msg';
  }

  @override
  String commonSaveFailedHttp(int code) {
    return '保存に失敗しました (HTTP $code)';
  }

  @override
  String get commonSaveFailedPlain => '保存に失敗しました';

  @override
  String commonSavedTo(Object path) {
    return '$path に保存しました';
  }

  @override
  String get commonSelectAll => 'すべて選択';

  @override
  String commonSelectedCount(int count) {
    return '$count 件選択';
  }

  @override
  String get commonShowInFolder => 'フォルダーを開く';

  @override
  String get commonStopped => '停止';

  @override
  String get commonUnknown => '不明';

  @override
  String get commonUnnamed => '無題';

  @override
  String commonUploadFailedHttp(int code) {
    return 'アップロードに失敗しました (HTTP $code)';
  }

  @override
  String get errInvalidJson => 'リクエストボディが有効な JSON ではありません';

  @override
  String errInvalidLocale(Object mode) {
    return 'サポートされていない言語モードです: $mode';
  }

  @override
  String get errInvalidPng => '無効な PNG データです';

  @override
  String get errMethodNotAllowed => '許可されていないリクエストメソッドです';

  @override
  String get localeSystem => 'システムに従う';

  @override
  String get aboutAllDownloads => 'リリース配布物';

  @override
  String get aboutApplyRecheck => '適用して再試行';

  @override
  String get aboutAutoCheckSub => '24 時間毎に静かに確認（バッジ表示のみ）';

  @override
  String get aboutAutoCheckTitle => '起動時に自動で更新確認';

  @override
  String get aboutBrowserDlBtn => 'ブラウザ';

  @override
  String get aboutCannotOpenBrowser => 'ブラウザを開けません';

  @override
  String get aboutCheckFailedTitle => '更新確認失敗';

  @override
  String get aboutCheckUpdates => '更新を確認';

  @override
  String get aboutCheckingBtn => '確認中…';

  @override
  String get aboutCheckingRelease => 'GitHub の最新リリースを確認中…';

  @override
  String get aboutChecksumTitle => 'チェックサム';

  @override
  String get aboutCopiedEnv => '環境情報をコピーしました';

  @override
  String get aboutCopiedEnvOpening => '環境情報をコピーしました。GitHub を開きます';

  @override
  String aboutCopiedKv(String label, String val) {
    return '$labelをコピー：$val';
  }

  @override
  String aboutCopiedLinkSuffix(String err) {
    return '$err（リンクをコピーしました）';
  }

  @override
  String get aboutCopyEnvOpenIssue => '環境情報をコピーして Issue へ';

  @override
  String get aboutCopyEnvOpenIssueSub => 'バージョン・端末情報をコピーして GitHub Issues を開きます';

  @override
  String get aboutCopyEnvShort => '環境コピー';

  @override
  String get aboutCustomMirrorHint => '公開 HTTPS ミラープレフィックスを入力（末尾 /）';

  @override
  String aboutDevBuildBadge(String ver) {
    return '開発ビルド · 最新 $ver';
  }

  @override
  String aboutDevBuildLatest(String ver) {
    return '開発ビルド（最新正式版 $ver）';
  }

  @override
  String aboutDlAttempt(int cur, int total, String src) {
    return '経路 $cur/$total · $src';
  }

  @override
  String get aboutDlCancelBtn => 'キャンセル';

  @override
  String get aboutDlDoneVerified => 'SHA256 検証済み・インストール可能';

  @override
  String aboutDlProgress(int pct, String done, String total, String speed) {
    return 'ダウンロード中 $pct%（$done / $total · $speed）';
  }

  @override
  String aboutDlProgressNosize(String done, String speed) {
    return 'ダウンロード中 $done（$speed）';
  }

  @override
  String get aboutDlReused => 'キャッシュ内の検証済み APK を再利用しました';

  @override
  String get aboutDlStarting => 'ダウンロードソースに接続中…';

  @override
  String get aboutDlVerifying => 'SHA256 を検証中…';

  @override
  String get aboutDownloadBtn => 'ダウンロード';

  @override
  String get aboutEnvCardTitle => 'バージョンと環境情報';

  @override
  String get aboutFeedbackItemSub => 'バグ報告・機能提案（環境情報付き）';

  @override
  String get aboutFeedbackSub => '環境情報を添えると原因特定が早まります';

  @override
  String get aboutFeedbackTitle => 'フィードバック';

  @override
  String aboutFooterTagline(String ver) {
    return '$ver · 許可されたデバッグ用途限定';
  }

  @override
  String aboutFoundNewVer(String ver) {
    return '新バージョン $ver';
  }

  @override
  String get aboutGithubHome => 'GitHub リポジトリ';

  @override
  String get aboutIgnoreVerBtn => 'この版をスキップ';

  @override
  String get aboutIgnoredVerSub => '設定やナビバーの通知を非表示にします';

  @override
  String aboutIgnoredVerTitle(String ver) {
    return 'スキップ済み：$ver';
  }

  @override
  String get aboutInappDlBtn => 'ダウンロードしてインストール';

  @override
  String get aboutInstallNowBtn => '今すぐインストール';

  @override
  String aboutLastCheck(String time) {
    return '前回確認：$time';
  }

  @override
  String get aboutLastCheckFailed => '前回確認失敗 · タップして再確認';

  @override
  String get aboutLblCoreEngine => 'コアエンジン';

  @override
  String get aboutLblDevice => '端末モデル';

  @override
  String get aboutLblLicense => 'ライセンス';

  @override
  String get aboutLblPackage => 'パッケージ名';

  @override
  String get aboutLblPlatform => 'プラットフォーム';

  @override
  String get aboutLblSignature => '署名状態';

  @override
  String get aboutLblVersion => 'バージョン';

  @override
  String get aboutLicCopiedAll => 'ライセンス全文をコピーしました';

  @override
  String get aboutLicCopyAll => '全文コピー';

  @override
  String get aboutLicFlutterSub => '依存パッケージのライセンス一覧';

  @override
  String get aboutLicFlutterTitle => 'Flutter / Dart 依存関係';

  @override
  String get aboutLicMitSub => '内蔵 LICENSE を表示';

  @override
  String get aboutLicMitTitle => 'プロジェクトライセンス (MIT)';

  @override
  String get aboutLicReadFail => 'ライセンス読込失敗';

  @override
  String get aboutLicRepoOnline => 'ソースコードを見る';

  @override
  String get aboutLicThirdSub => '内蔵 THIRD_PARTY_NOTICES.md を表示';

  @override
  String get aboutLicThirdTitle => 'サードパーティ通知';

  @override
  String get aboutLicViewMd => '整形表示';

  @override
  String get aboutLicViewRaw => '原文表示';

  @override
  String get aboutLicensesSub => 'MIT・サードパーティ・Flutter 依存関係';

  @override
  String get aboutLicensesTitle => 'オープンソースライセンス';

  @override
  String aboutNewVerFound(String ver, String time) {
    return '新バージョン $ver · $time';
  }

  @override
  String get aboutNoBrowserCopied => 'ブラウザを起動できません。リンクをコピーしました';

  @override
  String get aboutOpenCnReleases => '中国ミラーページ';

  @override
  String get aboutOpenIssuesDirect => 'GitHub Issues を直接開く';

  @override
  String get aboutOpenIssuesDirectSub => 'テンプレート選択ページを開きます';

  @override
  String get aboutOpenOfficialBtn => '公式リンクを開く';

  @override
  String get aboutOpenReleaseOne => 'Release ページを開く';

  @override
  String get aboutOpenReleasesAll => 'Releases ページを開く';

  @override
  String aboutOtherPlatforms(int count) {
    return '他のプラットフォーム（$count 件）';
  }

  @override
  String aboutPillAbi(String abi) {
    return 'ABI $abi';
  }

  @override
  String aboutPillCurrent(String tag) {
    return '現在 $tag';
  }

  @override
  String aboutPillLatest(String tag) {
    return '最新 $tag';
  }

  @override
  String get aboutPillProxyDirect => '直接接続';

  @override
  String get aboutPillProxySystem => 'システムプロキシ';

  @override
  String get aboutPillProxyUpstream => 'アップストリームプロキシ';

  @override
  String aboutPillPublished(String date) {
    return '公開 $date';
  }

  @override
  String aboutPillSource(String src) {
    return '取得元 $src';
  }

  @override
  String get aboutPrivDiscBody =>
      'MIT License で無保証提供されます。所有または許可された環境でのみ使用してください。';

  @override
  String get aboutPrivDiscTitle => 'ライセンスと免責事項';

  @override
  String get aboutPrivLocalBody =>
      'キャプチャ・復号・履歴は端末内で完結し外部へ送信しません。連携時はペアリング先のみへ転送されます。';

  @override
  String get aboutPrivLocalTitle => 'ローカル処理とゼロアップロード';

  @override
  String get aboutPrivNoTelBody =>
      '広告 SDK・追跡・クラッシュ送信は一切含まれません。設定は端末内にのみ保存されます。';

  @override
  String get aboutPrivNoTelTitle => 'テレメトリ・広告なし';

  @override
  String get aboutPrivPermBody =>
      '• VPN：通信の取得と解析。\n• アプリ一覧：アプリ別フィルタと送信元表示。\n• カメラ：QR ペアリング時のみ。\n• オーバーレイ/通知：状態表示とブレークポイント操作。';

  @override
  String get aboutPrivPermTitle => '権限の用途';

  @override
  String get aboutPrivSecSub => '脆弱性報告と対応プロセス';

  @override
  String get aboutPrivSecTitle => 'セキュリティポリシー (SECURITY.md)';

  @override
  String get aboutPrivUpdBody =>
      '自動確認が有効または手動確認時のみ api.github.com へ匿名 GET を行います。いつでもオフにできます。';

  @override
  String get aboutPrivUpdTitle => '更新確認の通信について';

  @override
  String get aboutPrivacySub => 'ローカル処理・テレメトリなし・免責事項';

  @override
  String get aboutPrivacyTitle => 'プライバシーとコンプライアンス';

  @override
  String get aboutRateLimited => 'レート制限';

  @override
  String get aboutRecDownloads => '推奨（端末 ABI に一致）';

  @override
  String get aboutRecheck => '再確認';

  @override
  String get aboutRecommendedBadge => '推奨';

  @override
  String get aboutReleaseNotesTitle => 'リリースノート';

  @override
  String get aboutReleasesPage => 'Releases';

  @override
  String get aboutReleasesSub => '過去バージョン・ハッシュ・配布物';

  @override
  String get aboutShaVerifiedBadge => 'SHA256 検証済';

  @override
  String get aboutSourceLabel => '更新ソース';

  @override
  String get aboutSrcAuto => '自動';

  @override
  String get aboutSrcCn => '中国ミラー';

  @override
  String get aboutSrcCustom => 'カスタムミラー';

  @override
  String get aboutSrcGithub => 'GitHub 直接';

  @override
  String get aboutSrcNameCnb => 'CNB ミラー';

  @override
  String get aboutSrcNameCustom => 'カスタムミラー';

  @override
  String get aboutSrcNameGithub => 'GitHub 直接';

  @override
  String get aboutSrcNameGithubApi => 'GitHub API';

  @override
  String get aboutSrcNameGithubRaw => 'GitHub Raw';

  @override
  String get aboutSrcNameJsdelivrCdn => 'jsDelivr CDN';

  @override
  String get aboutSrcNameJsdelivrFastly => 'jsDelivr Fastly';

  @override
  String get aboutSrcNameMirror => '公開ミラー';

  @override
  String get aboutSrcNamePages => 'GitHub Pages';

  @override
  String get aboutTitle => 'このアプリについて';

  @override
  String get aboutUnsignedBadge => '未署名';

  @override
  String get aboutUnsignedWarn => '未署名ビルドは署名版へ上書きインストールできません';

  @override
  String aboutUpToDate(String time) {
    return '最新バージョンです · $time';
  }

  @override
  String get aboutUpToDateTitle => '最新バージョンです';

  @override
  String get aboutValDesktopCollab => 'デスクトップ連携';

  @override
  String get aboutValLocalStandalone => 'ローカル単体';

  @override
  String get aboutViewCurNotes => '現在のリリースノートを表示';

  @override
  String aboutViewCurPkgs(int count) {
    return '再ダウンロード / パッケージを表示（$count 件）';
  }

  @override
  String aboutViewNewVer(String ver) {
    return '$ver を表示';
  }

  @override
  String get accentBlue => 'ブルー';

  @override
  String get accentBrown => 'ブラウン';

  @override
  String get accentChocolate => 'チョコレート';

  @override
  String get accentCoral => 'コーラル';

  @override
  String get accentDefaultYellow => 'アンバー';

  @override
  String get accentForestGreen => 'フォレスト';

  @override
  String get accentGraphite => 'グラファイト';

  @override
  String get accentGreen => 'グリーン';

  @override
  String get accentIndigo => 'インディゴ';

  @override
  String get accentOlive => 'オリーブ';

  @override
  String get accentOrange => 'オレンジ';

  @override
  String get accentPink => 'ピンク';

  @override
  String get accentPurple => 'パープル';

  @override
  String get accentRed => 'レッド';

  @override
  String get accentTeal => 'ティール';

  @override
  String get accentYellow => 'イエロー';

  @override
  String get appTagline => 'オープンソースのクロスプラットフォーム HTTP/HTTPS キャプチャ＆デバッグツール';

  @override
  String get appFilterAllModeHint =>
      '現在すべてのアプリを対象にしています（Qing 自身は自動除外）。\n特定アプリのみ取得・除外する場合はモードを切り替えてください。';

  @override
  String get appFilterClearSelection => '選択クリア';

  @override
  String get appFilterErrAllowlistEmpty => '「選択のみ」では 1 つ以上選択するか「すべて」に切り替えてください';

  @override
  String get appFilterModeAll => 'すべて';

  @override
  String get appFilterModeBlacklist => '選択を除外';

  @override
  String get appFilterModeWhitelist => '選択のみ';

  @override
  String get appFilterReapplyFallback => 'VPN 許可未完了または再起動が反映されませんでした';

  @override
  String appFilterSaveErr(String err) {
    return 'アプリフィルタの保存に失敗しました：$err';
  }

  @override
  String get appFilterSavedOnly => 'アプリフィルタを保存しました';

  @override
  String get appFilterSavedReapplied => '保存して VPN に再適用しました';

  @override
  String appFilterSavedRestartFail(String err) {
    return '保存しましたが VPN 再起動に失敗しました：$err';
  }

  @override
  String get appFilterSearchHint => 'アプリ名またはパッケージ名で検索…';

  @override
  String appFilterSelectedAppsCount(int count) {
    return '$count アプリ選択中';
  }

  @override
  String get appFilterSystemApps => 'システムアプリ';

  @override
  String get appFilterTitle => 'アプリ別フィルタ';

  @override
  String get appearanceAccentButton => 'アクセントボタン例';

  @override
  String get appearanceAccentCustom => 'カスタム';

  @override
  String get appearanceAccentHint =>
      'デスクトップ版と同じアンバー #FCB334 が既定です。フローティング表示にも反映されます。';

  @override
  String get appearanceAccentTitle => 'アクセントカラー';

  @override
  String get appearanceCustomAccentError => '有効な HEX を入力してください（例 #1e88e5）';

  @override
  String get appearanceCustomAccentLabel => '16 進カラーコード';

  @override
  String get appearanceCustomAccentTitle => 'カスタムアクセント色 (HEX)';

  @override
  String get appearanceLanguage => '言語';

  @override
  String get appearanceLanguageHint =>
      '「システムに従う」は端末の言語に自動で合わせます（未対応言語は英語にフォールバック）。即座に反映されます。';

  @override
  String get appearancePreview => 'リアルタイムプレビュー';

  @override
  String get appearanceThemeDark => 'ダーク';

  @override
  String get appearanceThemeLight => 'ライト';

  @override
  String get appearanceThemeMode => 'テーマモード';

  @override
  String get appearanceThemeSystemHint =>
      '「システムに従う」は Android のライト／ダーク設定と自動同期します。';

  @override
  String get appearanceTitle => '外観とテーマ';

  @override
  String get breakpointAbortAllBtn => 'すべて中止';

  @override
  String breakpointAbortAllMsg(int count) {
    return '保留中の $count 件をすべて中止しますか？';
  }

  @override
  String get breakpointAbortAllTitle => '保留中をすべて中止';

  @override
  String get breakpointAbortReq => '中止';

  @override
  String get breakpointAbortShort => '中止';

  @override
  String breakpointAbortedCount(int count) {
    return '$count 件中止しました';
  }

  @override
  String get breakpointAbortedOne => 'リクエストを中止しました';

  @override
  String get breakpointAddField => '項目追加';

  @override
  String get breakpointAddParam => '追加';

  @override
  String get breakpointAddShort => '追加';

  @override
  String get breakpointApplyReplace => '置換を適用';

  @override
  String get breakpointApplyResume => '適用して続行';

  @override
  String breakpointBatchDeleteMsg(int count) {
    return '選択した $count 件を削除しますか？';
  }

  @override
  String get breakpointBatchDeleteTitle => '一括削除';

  @override
  String breakpointBodyFileReplaced(String name) {
    return '本文を「$name」に置換（続行で反映）';
  }

  @override
  String breakpointBodyMeta(String kind, String size, String repl) {
    return '本文：$kind · $size$repl';
  }

  @override
  String get breakpointBodyReplacedSuffix => ' · ファイル置換済';

  @override
  String breakpointDefaultNamePrefix(String target) {
    return 'BP $target';
  }

  @override
  String get breakpointDeleteFolderTip => 'フォルダ削除（規則はルートへ移動）';

  @override
  String breakpointDeleteMsg(String title) {
    return '「$title」を削除しますか？';
  }

  @override
  String get breakpointDeleteRowTip => '行を削除';

  @override
  String get breakpointDeleteTitle => '規則削除';

  @override
  String breakpointDeletedCount(int count) {
    return '$count 件削除しました';
  }

  @override
  String get breakpointDimAny => '既定(URL)';

  @override
  String get breakpointDimHost => 'ホストのみ';

  @override
  String get breakpointDimRegex => '正規表現';

  @override
  String get breakpointDimUrl => '完全 URL';

  @override
  String breakpointEditFormJsonTitle(String name) {
    return 'フォーム JSON「$name」編集';
  }

  @override
  String get breakpointEditJsonTip => 'JSON として編集';

  @override
  String breakpointEditPartTitle(int idx, String name) {
    return 'パート #$idx$name 編集';
  }

  @override
  String get breakpointEditResume => '編集して続行';

  @override
  String get breakpointEditText => '編集';

  @override
  String get breakpointEditorEditTitle => 'ブレークポイント編集';

  @override
  String get breakpointEditorNewTitle => 'ブレークポイント新規作成';

  @override
  String get breakpointEmptyMasterOff => 'ブレークポイント総スイッチオフ';

  @override
  String get breakpointEmptyNoPending => '保留中のブレークポイントなし';

  @override
  String breakpointEmptyPendingSub(int sec) {
    return '既定タイムアウト：$sec 秒。\nバックグラウンド時は通知から続行/中止できます';
  }

  @override
  String get breakpointEmptyResolvedHint => '最近の処理済み・期限切れ履歴を下に表示します';

  @override
  String get breakpointEmptyRulesSub => '右下の「新規作成」から URL/正規表現/フィルタ規則を追加できます';

  @override
  String get breakpointEmptyRulesTitle => 'ルールなし';

  @override
  String get breakpointEnableWildcard => 'ワイルドカード有効 (* / ?)';

  @override
  String get breakpointErrBytesFail => 'バイト取得失敗（タイムアウトの可能性）';

  @override
  String breakpointErrFilterSyntax(String err) {
    return 'フィルタ式エラー：$err';
  }

  @override
  String get breakpointErrInvalidJson => '有効な JSON ではありません';

  @override
  String get breakpointErrNeedFilter => 'フィルタ式を入力してください';

  @override
  String get breakpointErrNeedPhase => '要求または応答を選択してください';

  @override
  String get breakpointErrNeedUrlMatch => 'URL パターンを入力してください';

  @override
  String get breakpointErrPartBytes => 'パート取得失敗';

  @override
  String get breakpointErrPartText => 'パートテキスト取得失敗';

  @override
  String get breakpointErrPreviewFail => 'プレビュー取得失敗（タイムアウトの可能性）';

  @override
  String get breakpointErrTextNotJson => '有効な JSON ではありません';

  @override
  String get breakpointExecTitleReq => 'エディタ・リクエスト';

  @override
  String get breakpointExecTitleResp => 'エディタ・レスポンス';

  @override
  String get breakpointExportBinary => 'バイナリ出力';

  @override
  String breakpointExportedCount(int count) {
    return '$count 件出力しました';
  }

  @override
  String breakpointExportedFile(String name) {
    return '$name を出力しました';
  }

  @override
  String get breakpointExtended60s => '保留時間を +60 秒延長しました';

  @override
  String get breakpointFallbackName => 'ブレークポイント';

  @override
  String get breakpointFileFmtUnsupported => '未対応のファイル形式';

  @override
  String get breakpointFilterEnterExpr => 'フィルタ式を入力してください';

  @override
  String get breakpointFilterExprHint =>
      '例：host == \"api.example.com\" && path contains \"/pay\"';

  @override
  String get breakpointFilterExprLabel => 'フィルタ式 (Filter)';

  @override
  String get breakpointFilterValidOk => '構文チェック OK';

  @override
  String get breakpointFirst64kText => '先頭 64KB';

  @override
  String get breakpointFmtEditJsonTip => 'JSON 整形編集';

  @override
  String get breakpointFoldersSub => '作成・一括切替・名前変更・並替・削除';

  @override
  String get breakpointFoldersTitle => 'フォルダ管理';

  @override
  String breakpointFormFieldsSec(int count) {
    return 'フォーム ($count) · JSON 整形編集対応';
  }

  @override
  String get breakpointFormKvMode => 'フォーム表示';

  @override
  String get breakpointGone => '期限切れ/続行済';

  @override
  String breakpointHeadersCountMode(String title, String mode) {
    return '$title ($mode)';
  }

  @override
  String breakpointHexTrunc(String shown, String total) {
    return '…（先頭 $shown / 計 $total）';
  }

  @override
  String get breakpointHideHex => 'Hex を隠す';

  @override
  String breakpointHitSeqFallback(int seq) {
    return 'ヒット #$seq';
  }

  @override
  String get breakpointImageDecodeHint => '画像をデコードできません。Hex または出力をご利用ください';

  @override
  String breakpointImagePreviewSize(String size) {
    return '画像プレビュー ($size)';
  }

  @override
  String get breakpointImportEmpty => 'インポート可能な有効なブレークポイント規則がありません';

  @override
  String breakpointImportInvalidJson(String err) {
    return 'ファイルが有効な JSON ではありません：$err';
  }

  @override
  String get breakpointImportNoList => 'ファイルにブレークポイント規則リストが見つかりません';

  @override
  String breakpointImportedCount(int count) {
    return '$count 件インポートしました';
  }

  @override
  String get breakpointInterceptReq => 'リクエストを捕捉';

  @override
  String get breakpointInterceptResp => 'レスポンスを捕捉';

  @override
  String get breakpointJsonFormat => 'JSON 整形';

  @override
  String get breakpointKeyHint => 'キー';

  @override
  String get breakpointLblReqUrl => 'リクエスト URL';

  @override
  String get breakpointLblStatusCode => 'ステータスコード';

  @override
  String get breakpointLblStatusPhrase => '理由フレーズ (例: OK)';

  @override
  String breakpointLoadErrEx(String err) {
    return '読込エラー：$err';
  }

  @override
  String get breakpointLoadErrLock => '読込失敗のため上書き防止でロックしました';

  @override
  String get breakpointLoadFailTitle => '読込失敗';

  @override
  String get breakpointMatchDimLabel => '一致種別';

  @override
  String get breakpointMenuExport => '出力 (.config)';

  @override
  String get breakpointMenuImport => '取込 (.config)';

  @override
  String breakpointMenuTimeoutSec(int sec) {
    return 'タイムアウト (${sec}s)';
  }

  @override
  String get breakpointModeAdvFilter => 'フィルタ式';

  @override
  String get breakpointModeStdUrl => '標準 URL';

  @override
  String get breakpointModeText => 'テキスト';

  @override
  String breakpointMoveToFolderTitle(int count) {
    return '$count 件をフォルダへ移動';
  }

  @override
  String breakpointMultipartMeta(int count, String size) {
    return 'Multipart ($count · $size)';
  }

  @override
  String get breakpointNoFolders => 'フォルダがありません';

  @override
  String get breakpointNoMatchRulesSub => '検索クリアかフォルダ切替をお試しください';

  @override
  String get breakpointNoMatchRulesTitle => '一致する規則なし';

  @override
  String get breakpointNoQueryParams => 'Query パラメータがありません';

  @override
  String breakpointNonInlineBody(String kind, String ct, String size) {
    return '非インライン本文（$kind$ct、$size）';
  }

  @override
  String breakpointPartFileReplaced(int idx, String name) {
    return 'パート #$idx を「$name」に置換';
  }

  @override
  String get breakpointPartUpdated => 'パート更新済み（続行で反映）';

  @override
  String get breakpointPhaseReq => '要求';

  @override
  String breakpointPhaseResp(int code) {
    return '応答 ($code)';
  }

  @override
  String get breakpointPickFileReplace => 'ファイル置換';

  @override
  String get breakpointPreviewImg => '画像表示';

  @override
  String get breakpointRawHeadersHint => '1 行に Key: Value';

  @override
  String get breakpointReadonly64kHint => '読取専用（先頭 64KB。続行しても原文保持）:';

  @override
  String breakpointRecentResolvedSec(int count) {
    return '処理済み / 期限切れ ($count)';
  }

  @override
  String get breakpointRenameTitle => 'ブレークポイント名変更';

  @override
  String get breakpointReplaceFile => 'ファイル置換';

  @override
  String get breakpointReplaceImagePreview => '置換画像プレビュー';

  @override
  String get breakpointReplaceWhole => '一括置換';

  @override
  String get breakpointReplaceWithLocal => 'ファイルで置換';

  @override
  String get breakpointReplacedTag => '置換済';

  @override
  String breakpointReplacedWithLocalFile(String suffix) {
    return 'ローカルファイルで置換済み$suffix';
  }

  @override
  String get breakpointResetDefault60 => '既定(60秒)';

  @override
  String get breakpointResumeAllBtn => 'すべて続行';

  @override
  String get breakpointResumeRaw => '続行';

  @override
  String breakpointResumedCount(int count) {
    return '$count 件続行しました';
  }

  @override
  String get breakpointResumedOne => 'そのまま続行しました';

  @override
  String get breakpointSaveBlocked => '未読込のため保存を禁止しました';

  @override
  String breakpointSaveErr(String err) {
    return '保存失敗：$err';
  }

  @override
  String get breakpointSaveRuleBtn => '保存';

  @override
  String get breakpointSearchHint => '名前・URL・式・フォルダで検索…';

  @override
  String breakpointSelectedCount(int count) {
    return '$count 件選択';
  }

  @override
  String get breakpointShowHex => 'Hex プレビュー';

  @override
  String get breakpointStateAborted => '中止済';

  @override
  String get breakpointStateResumed => '続行済';

  @override
  String get breakpointStateTimeout => '期限切れ';

  @override
  String get breakpointSwitchFormKv => 'フォームへ';

  @override
  String get breakpointSwitchKvTable => '表に戻る';

  @override
  String get breakpointSwitchRawText => 'テキスト';

  @override
  String get breakpointSynced => '同期済み';

  @override
  String get breakpointSyncing => '同期中…';

  @override
  String breakpointTabPending(int count) {
    return '保留中 ($count)';
  }

  @override
  String breakpointTabRules(int count) {
    return '規則 ($count)';
  }

  @override
  String get breakpointTabStatus => 'ステータス';

  @override
  String get breakpointTabUrlParams => 'URL/パラメータ';

  @override
  String get breakpointTapZoomImage => 'タップで全画面拡大';

  @override
  String get breakpointTimeoutDesc => '未処理のまま超過すると自動続行します（5〜600秒、0=既定60秒）';

  @override
  String get breakpointTimeoutResetOk => '既定 60 秒に戻しました';

  @override
  String get breakpointTimeoutSecLabel => 'タイムアウト秒';

  @override
  String breakpointTimeoutSetOk(int sec) {
    return 'タイムアウトを $sec 秒に設定しました';
  }

  @override
  String get breakpointTimeoutTitle => '既定タイムアウト';

  @override
  String get breakpointTitle => 'ブレークポイント';

  @override
  String breakpointToggledCount(String state, int count) {
    return '$count 件を$stateにしました';
  }

  @override
  String get breakpointUndo => '元に戻す';

  @override
  String get breakpointUrlHostMatch => 'URL / ホスト一致';

  @override
  String get breakpointValHint => '値';

  @override
  String get breakpointValidateExpr => '式を検証';

  @override
  String get breakpointValidating => '検証中…';

  @override
  String breakpointWaitingCount(int count) {
    return '計 $count 件待機中';
  }

  @override
  String get captureListAddManageDesktop => 'デスクトップを追加・管理';

  @override
  String get captureListAddNote => 'メモを追加';

  @override
  String get captureListAllMarkedRead => 'すべて既読にしました';

  @override
  String get captureListAllMethods => '全メソッド';

  @override
  String get captureListAppFilterTip => 'アプリ別フィルタ';

  @override
  String get captureListApplyFilterSort => '適用する';

  @override
  String captureListArchiveFail(String err) {
    return '保存失敗：$err';
  }

  @override
  String captureListArchivedCount(String count) {
    return '$count 件を履歴へ保存しました';
  }

  @override
  String get captureListBarDiff => '比較';

  @override
  String get captureListBarHighlight => '強調';

  @override
  String get captureListBarMarkRead => '既読';

  @override
  String get captureListBarSaveHistory => '保存';

  @override
  String captureListBatchDeleteMsg(int count) {
    return '選択した $count 件を削除しますか？元に戻せません';
  }

  @override
  String get captureListBatchDeleteTitle => 'フロー一括削除';

  @override
  String captureListBatchEditNoteTitle(int count) {
    return 'メモ一括編集 ($count 件)';
  }

  @override
  String captureListBatchHighlightSub(int count) {
    return '選択中の $count 件に適用されます';
  }

  @override
  String get captureListBatchHighlightTitle => 'ハイライト一括設定';

  @override
  String get captureListBatteryBannerNormal =>
      '画面オフ時の切断防止に「電池最適化を無視」を有効にしてください';

  @override
  String get captureListBatteryBannerRestricted =>
      'バックグラウンド制限中です。制限解除と電池最適化オフを推奨します';

  @override
  String captureListBpBannerPending(int count) {
    return 'ブレークポイント保留中（$count 件）';
  }

  @override
  String get captureListBtnStartCapture => 'キャプチャ開始';

  @override
  String get captureListBtnStopCapture => 'キャプチャ停止';

  @override
  String get captureListByAppLabel => 'アプリ';

  @override
  String get captureListCaCertMgmt => 'CA 証明書管理';

  @override
  String get captureListCaseSensitive => '大小文字を区別 Aa';

  @override
  String get captureListCertMgmtBtn => '証明書管理';

  @override
  String get captureListChipErr => 'エラー/4xx+';

  @override
  String get captureListChipHighlighted => '強調/メモ';

  @override
  String get captureListChipIntercepted => '捕捉済';

  @override
  String get captureListClearListFail => '一覧のクリアに失敗しました';

  @override
  String captureListClearListMsg(int count) {
    return '取得済みの $count 件をすべて消去しますか？';
  }

  @override
  String get captureListClearListTitle => 'トラフィック一覧をクリア';

  @override
  String get captureListClearSelHighlight => 'ハイライト解除';

  @override
  String get captureListCollabDesktopBtn => 'デスクトップ連携';

  @override
  String get captureListCollabDisconnected => '連携が切断されました';

  @override
  String get captureListCollabExplain =>
      '連携モードではアプリ名付きでデスクトップ版 qing へ転送され、開始時にデスクトップも自動で起動します。';

  @override
  String get captureListCollabForwardErr => '連携転送エラー（復旧待ち）';

  @override
  String get captureListCollabForwarding => 'デスクトップへ転送中';

  @override
  String get captureListCollabHealthy => '接続正常 · バックグラウンド保護中';

  @override
  String get captureListCollabNotConfigured => '連携/外部プロキシ未設定';

  @override
  String get captureListCollabReady => '連携モード準備完了';

  @override
  String get captureListCollabReconnecting => 'デスクトップへ自動再接続中…';

  @override
  String get captureListCollabRestored => 'デスクトップ連携を復旧しました';

  @override
  String get captureListCollabStopped => 'デスクトップキャプチャ停止';

  @override
  String get captureListCollabTokenInvalid => '再ペアリングが必要';

  @override
  String get captureListComboSub => '複数条件絞込と保存フィルタ同期';

  @override
  String get captureListComboTitle => 'フィルタと並び替え';

  @override
  String get captureListCopiedFullUrl => '完全な URL をコピーしました';

  @override
  String get captureListCopyFullUrl => '完全な URL をコピー';

  @override
  String get captureListDeepSearchHint => '例: token, userId, ^https://api\\.';

  @override
  String get captureListDeepSearchLabel => 'キーワード / 正規表現 / ワイルドカード';

  @override
  String get captureListDeepSearchSub => 'ヘッダー/本文の正規表現・除外検索に対応';

  @override
  String captureListDeepSearchSummary(
    String field,
    String neg,
    int count,
    String trunc,
  ) {
    return '全文検索：$field$neg · $count 件$trunc';
  }

  @override
  String get captureListDeepSearchTip => '全文検索（ヘッダー/本文/正規表現）';

  @override
  String get captureListDeepSearchTitle => 'コア全文検索';

  @override
  String get captureListDeepSearching => 'コア内で全文検索中…';

  @override
  String captureListDeletedFlowsCount(int count) {
    return '$count 件削除しました';
  }

  @override
  String get captureListDiffBaseSetTip => '基準に設定しました。他のフローを長押しして比較できます';

  @override
  String get captureListDiffMissing => '選択したフローは既に存在しません';

  @override
  String get captureListDiffWithBase => '基準と Diff';

  @override
  String get captureListEditNoteHint => 'メモを入力（空欄で削除）';

  @override
  String get captureListEditNoteTitle => 'フローメモ編集';

  @override
  String get captureListEditReplay => '編集して再送信';

  @override
  String get captureListEmptyIdleSub => '非 Root 単体・デスクトップ連携・タイル操作に対応';

  @override
  String get captureListEmptyIdleTitle => '右下の「キャプチャ開始」またはタイルで開始';

  @override
  String get captureListEmptyListeningSub =>
      'ブラウザやアプリで通信すると表示されます。\nHTTPS 復号には「証明書」でルート CA を導入してください';

  @override
  String get captureListEmptyListeningTitle => 'トラフィック待機中…';

  @override
  String get captureListEnterBatchMenu => '複数選択モードへ';

  @override
  String captureListErrCountBadge(int count) {
    return '$count エラー';
  }

  @override
  String captureListExportFailErr(String err) {
    return '出力失敗：$err';
  }

  @override
  String get captureListExportFlowFail => '.flow 出力失敗';

  @override
  String get captureListExportFlowSub => 'ハイライト・メモ・WS/SSE 保持';

  @override
  String captureListExportFlowTitleCount(int count) {
    return '.flow 出力（$count 件）';
  }

  @override
  String get captureListExportHarFail => 'HAR 出力失敗';

  @override
  String get captureListExportHarSub => '標準フォーマット';

  @override
  String captureListExportHarTitleCount(int count) {
    return 'HAR 1.2 出力（$count 件）';
  }

  @override
  String get captureListExportSingleMenu => 'HAR / .flow 出力';

  @override
  String captureListExportedFlowShared(int count) {
    return '$count 件を .flow で共有しました';
  }

  @override
  String captureListExportedHarShared(int count) {
    return '$count 件を HAR で共有しました';
  }

  @override
  String get captureListExtForwarding => '外部プロキシへ転送中';

  @override
  String get captureListExtHealthy => '外部プロキシ転送中（死活監視なし）';

  @override
  String get captureListExtProxyErr => '外部プロキシ転送エラー';

  @override
  String get captureListExtReady => '外部プロキシ準備完了';

  @override
  String get captureListFieldAll => '全フィールド';

  @override
  String get captureListFieldRemark => 'メモ';

  @override
  String get captureListFieldReqBody => '要求本文';

  @override
  String get captureListFieldReqHeader => '要求ヘッダー';

  @override
  String get captureListFieldRespBody => '応答本文';

  @override
  String get captureListFieldRespHeader => '応答ヘッダー';

  @override
  String get captureListFieldUrl => 'URL / パス';

  @override
  String get captureListFilterExprHint => '式：host:api method:POST status:>=400';

  @override
  String get captureListFilterSort => '絞込/並替';

  @override
  String captureListFilterSortCount(int count) {
    return '絞込/並替 ($count)';
  }

  @override
  String get captureListGenCodeMenu => 'コード生成 (cURL / Python / Go / JS)';

  @override
  String get captureListGoPairDesktop => 'デスクトップとペアリング';

  @override
  String get captureListGoRePairBtn => '再スキャンしてペアリング';

  @override
  String get captureListHighlightCleared => 'ハイライトを解除しました';

  @override
  String get captureListHighlightFail => 'ハイライト設定失敗';

  @override
  String captureListHighlightMarked(String label) {
    return '$label にマークしました';
  }

  @override
  String get captureListKernelStartErr => 'ローカルコア起動エラー';

  @override
  String captureListLastStartErr(String err) {
    return '前回起動エラー：$err';
  }

  @override
  String get captureListManageDesktopBtn => 'デスクトップ管理';

  @override
  String get captureListMarkRead => '既読にする';

  @override
  String captureListMarkedReadCount(int count) {
    return '$count 件を既読にしました';
  }

  @override
  String get captureListMatchContains => '含む';

  @override
  String get captureListMatchRegex => '正規表現 .*';

  @override
  String get captureListMatchWildcard => 'ワイルドカード * ?';

  @override
  String get captureListMenuAutoHighlight => '自動ハイライトルール';

  @override
  String get captureListMenuBatchSelect => '複数選択';

  @override
  String get captureListMenuClearList => '現在の一覧をクリア';

  @override
  String get captureListMenuComposer => 'REST コンポーザー';

  @override
  String get captureListMenuDomainTree => 'ドメインツリー表示へ';

  @override
  String get captureListMenuFlatList => 'フラット表示へ';

  @override
  String get captureListMenuHighlightTitle => 'ハイライト色';

  @override
  String get captureListMenuHistoryHar => '履歴と HAR';

  @override
  String get captureListMenuMarkAllRead => 'すべて既読にする';

  @override
  String get captureListMenuPauseUi => '更新を一時停止';

  @override
  String get captureListMenuResumeUi => '更新を再開';

  @override
  String get captureListMethodLabel => 'メソッド';

  @override
  String get captureListModeCollabFull => 'デスクトップ連携モード';

  @override
  String get captureListModeCollabSub => 'PC 版 qing へ転送（要ペアリング）';

  @override
  String captureListModeCollabTitle(String name) {
    return '連携 · $name';
  }

  @override
  String get captureListModeStandaloneFull => '単体キャプチャモード';

  @override
  String get captureListModeStandaloneSub => '端末ルート CA で復号しライブ表示・解析';

  @override
  String get captureListModeStandaloneTitle => '単体キャプチャ';

  @override
  String get captureListModeUnpaired => '未ペアリング';

  @override
  String get captureListNegateMatch => '一致を除外 !';

  @override
  String get captureListNewBreakpoint => 'ブレークポイント';

  @override
  String get captureListNewGateway => 'ゲートウェイ';

  @override
  String get captureListNewRewrite => 'リライト作成';

  @override
  String get captureListNewThrottle => 'スロットリング';

  @override
  String captureListNoMatchSub(int count) {
    return '$count 件取得済み。検索クリアかフィルタ解除をお試しください';
  }

  @override
  String get captureListNoMatchTitle => '一致するフローがありません';

  @override
  String get captureListNoSavedFilters => '保存済み条件はありません';

  @override
  String get captureListNoteCleared => 'メモをクリアしました';

  @override
  String get captureListNoteSaved => 'メモを保存しました';

  @override
  String get captureListOverlayCloseTip => 'オーバーレイを閉じる';

  @override
  String get captureListOverlayOpenTip => 'オーバーレイを開く';

  @override
  String get captureListOverlayPermFirst => 'オーバーレイ権限を許可してください';

  @override
  String captureListPairedDesktopsCount(int count) {
    return 'ペアリング済み ($count)';
  }

  @override
  String captureListPausedBannerBuffered(int count, String overflow) {
    return '一時停止中 · $count 件保留$overflow';
  }

  @override
  String get captureListPausedBannerIdle => '表示更新を一時停止中（裏で記録継続）';

  @override
  String get captureListPausedOverflow => '（上限到達）';

  @override
  String get captureListPickModeTitle => 'モードと連携先を選択';

  @override
  String get captureListQuickRuleHeader => 'ルールを素早く作成（URL/ホスト自動入力）';

  @override
  String get captureListReconnectWakeBtn => '再接続 / デスクトップ起動';

  @override
  String get captureListReconnectingShort => '再接続中…';

  @override
  String get captureListRefreshListErr => '一覧の更新失敗';

  @override
  String captureListReplayFail(String err) {
    return '再送信失敗：$err';
  }

  @override
  String get captureListReplayNow => '再送信';

  @override
  String captureListReplayOk(int code) {
    return '再送信成功 ($code)';
  }

  @override
  String get captureListRerefresh => '再更新';

  @override
  String get captureListReset => 'リセット';

  @override
  String get captureListResetAllFilters => 'すべてのフィルタを解除';

  @override
  String get captureListRestartKernel => 'コアを再起動';

  @override
  String get captureListResume => '再開';

  @override
  String get captureListRunDeepSearch => '今すぐ検索';

  @override
  String get captureListSavedFilterNameHint => '現在の検索条件を名前付きで保存';

  @override
  String get captureListSavedFilterNeedBoth => '名前と検索語の両方を入力してください';

  @override
  String get captureListSavedFiltersTitle => '保存済みフィルタ（/api/listui）';

  @override
  String get captureListSearchHint => 'URL・ホスト・状態・メモ・アプリ名で検索…';

  @override
  String get captureListSearchMatchMode => '一致方式';

  @override
  String get captureListSearchNegateTag => ' · 除外';

  @override
  String get captureListSearchScope => '検索範囲';

  @override
  String get captureListSearchTruncTag => '（打切）';

  @override
  String get captureListSecContentType => 'コンテンツ種別（複数）';

  @override
  String get captureListSecProtocol => 'プロトコル（複数）';

  @override
  String get captureListSecSort => '並び替え';

  @override
  String get captureListSecStatus => 'ステータス範囲（複数）';

  @override
  String captureListSelectedFlowsCount(int count) {
    return '$count 件選択';
  }

  @override
  String get captureListSetDiffBase => '比較基準に設定';

  @override
  String get captureListSingleDeleteMsg => 'このフローを削除しますか？元に戻せません';

  @override
  String get captureListSingleDeleteTitle => 'フロー削除';

  @override
  String get captureListSortDurDesc => '時間が長い順';

  @override
  String get captureListSortSizeDesc => 'サイズが大きい順';

  @override
  String get captureListSortStatusDesc => 'ステータス降順';

  @override
  String get captureListSortTimeAsc => '古い順';

  @override
  String get captureListSortTimeDesc => '新しい順';

  @override
  String get captureListStatusErr => 'エラー';

  @override
  String get captureListSwitchFilterExprTip => 'Filter 式モードへ';

  @override
  String get captureListSwitchManageDesktop => 'デスクトップ切替 / 管理';

  @override
  String get captureListSwitchNormalSearchTip => '通常検索へ戻る';

  @override
  String get captureListSwitchedFilterExpr =>
      'Filter 式モードに切替（host:/method:/status:/path:/type:/app:/-）';

  @override
  String get captureListSwitchedNormalSearch => '通常検索に戻しました';

  @override
  String get captureListTypeBinary => 'バイナリ/Proto';

  @override
  String get captureListTypeForm => 'フォーム';

  @override
  String get captureListTypeImage => '画像';

  @override
  String get captureListUnmarkRead => '未読に戻す';

  @override
  String get captureSettingsAntiCache => 'アンチキャッシュ (Anti-Cache)';

  @override
  String get captureSettingsAntiCacheSub => 'キャッシュヘッダーを自動除去し常に最新応答を取得';

  @override
  String get captureSettingsAutoDecrypt => 'HTTPS 自動復号 (MITM)';

  @override
  String get captureSettingsAutoDecryptOnSub =>
      'インストール済みルート CA で HTTPS をリアルタイム復号';

  @override
  String get captureSettingsAutoRead => '詳細を開いたら既読にする';

  @override
  String get captureSettingsAutoReadSub => 'フロー詳細を開くたびに既読マークを付けます';

  @override
  String get captureSettingsAutoSaveHistory => '履歴を自動保存';

  @override
  String get captureSettingsAutoSaveHistorySub =>
      '単体キャプチャ中 30 秒毎に自動保存（シークレット時は無効）';

  @override
  String get captureSettingsCoreNotReadyCollab =>
      '連携モード中です。以下はローカル単体キャプチャ開始後に適用されます';

  @override
  String get captureSettingsCoreNotReadyLocal => 'プロトコル設定はローカルキャプチャ開始後に変更できます';

  @override
  String get captureSettingsCoreNotReadyTitle => 'ローカルコア未起動';

  @override
  String get captureSettingsDataDirTitle => 'データ保存ディレクトリ';

  @override
  String captureSettingsDiskSummary(
    String total,
    String bodies,
    String history,
  ) {
    return '現在のディスク使用量：$total（本文 $bodies · 履歴 $history）';
  }

  @override
  String get captureSettingsH2 => 'HTTP/2 を有効化';

  @override
  String get captureSettingsH2Sub => 'H2 多重化と WebSocket over H2 に対応';

  @override
  String get captureSettingsIncognito => 'シークレットモード';

  @override
  String get captureSettingsIncognitoSub => '機密履歴と本文キャッシュをディスク保存しません';

  @override
  String get captureSettingsLimit10k => '1万件';

  @override
  String get captureSettingsLimit50k => '5万件';

  @override
  String get captureSettingsLimit5k => '5千件';

  @override
  String get captureSettingsLimitUnlimited => '無制限';

  @override
  String get captureSettingsMaxFlows => 'メモリ内の最大保持件数';

  @override
  String get captureSettingsMaxFlowsSub => '上限を超えると古いフローから順に破棄してメモリを節約します';

  @override
  String get captureSettingsNeedCoreAdjust => 'ローカルコア起動後に調整可能';

  @override
  String get captureSettingsNeedCoreSub => 'ローカル内蔵コアの準備完了後に有効';

  @override
  String get captureSettingsOpenHistory => '履歴管理を開く';

  @override
  String get captureSettingsOpenHistorySub => 'アーカイブ閲覧・検索・HAR/.flow 入出力・整理';

  @override
  String get captureSettingsRefreshTip => 'コア設定を更新';

  @override
  String captureSettingsRetentionSub(String label) {
    return '現在：$label · スター付きは削除対象外';
  }

  @override
  String get captureSettingsRetentionTitle => '履歴の自動保持期間';

  @override
  String get captureSettingsSaveCfgFail => 'コア設定の保存に失敗しました。ローカルコアを確認してください';

  @override
  String get captureSettingsSaveHttpsFail =>
      'HTTPS 自動復号の保存に失敗しました。コア状態を確認してください';

  @override
  String get captureSettingsSecBasic => '基本キャプチャと閲覧';

  @override
  String get captureSettingsSecCacheSticky => 'キャッシュとスティッキー';

  @override
  String get captureSettingsSecHistory => '履歴とストレージ';

  @override
  String get captureSettingsSecMemory => 'メモリと保持上限';

  @override
  String get captureSettingsSecProto => 'プロトコルと TLS';

  @override
  String get captureSettingsSkipVerify => '上流証明書の検証を無視';

  @override
  String get captureSettingsSkipVerifySub => '自己署名・テスト用上流証明書を許可し詳細で警告表示';

  @override
  String get captureSettingsStickyAuth => 'Authorization を記憶して自動送信';

  @override
  String get captureSettingsStickyClearBtn => '記憶をクリア';

  @override
  String get captureSettingsStickyClearFail => 'クリアに失敗しました';

  @override
  String get captureSettingsStickyCleared => 'Sticky 記憶をクリアしました';

  @override
  String get captureSettingsStickyCookie => 'Cookie を記憶して自動送信';

  @override
  String get captureSettingsStickyEntrySub => '記憶状態の確認、対象ドメイン設定、一括クリア';

  @override
  String get captureSettingsStickyHosts => '対象ドメイン（カンマ区切り、空欄で制限なし）';

  @override
  String get captureSettingsStickySaved => 'スティッキー設定を保存しました';

  @override
  String captureSettingsStickySub(int cookies, int auths) {
    return 'メモリ記憶：$cookies 件の Cookie · $auths 件の認証ホスト';
  }

  @override
  String get captureSettingsStickyTitle => 'Sticky Cookie / Auth';

  @override
  String get captureSettingsStripAltSvc => 'Alt-Svc を除去して HTTP/3 を抑止';

  @override
  String get captureSettingsStripAltSvcSub => '応答の Alt-Svc を除去し QUIC 回避を防ぎます';

  @override
  String get captureSettingsTitle => 'キャプチャとプロトコル';

  @override
  String get captureSettingsTlsLegacy => '旧版 TLS 1.0 / 1.1 互換';

  @override
  String get captureSettingsTlsLegacySub => '古いサーバーとのハンドシェイク失敗時のみ有効化';

  @override
  String get certBadgeModule => 'モジュール';

  @override
  String get certBadgeNotInstalled => '未導入';

  @override
  String get certBadgeSystem => 'システム';

  @override
  String get certBadgeUser => 'ユーザー';

  @override
  String certCleanAllStaleMsg(int count) {
    return '古い証明書 $count 件をすべて削除しますか？';
  }

  @override
  String get certCleanOrphanBtn => '孤立証明書を整理';

  @override
  String certCleanStaleDesc(int count) {
    return '期限切れ・孤立証明書 $count 件を削除します（有効な CA は保護）:';
  }

  @override
  String get certCleanStaleShortTitle => '古い証明書を削除';

  @override
  String get certCleanStaleTitle => '古い証明書を整理';

  @override
  String get certConfirmClean => '整理する';

  @override
  String get certCopiedSha256 => 'SHA-256 指紋をコピーしました';

  @override
  String certDeleteErr(String err) {
    return '削除失敗：$err';
  }

  @override
  String get certDeleteThisCert => '証明書削除';

  @override
  String get certDeleteTitle => '証明書削除';

  @override
  String get certDeletedOne => '証明書を削除しました';

  @override
  String get certDetailsSubHint => '指紋確認やモジュール内証明書の管理';

  @override
  String certDetailsSubMeta(String file, String date) {
    return '$file · 有効期限 $date';
  }

  @override
  String get certDetailsTitle => 'ローカル詳細とモジュール内証明書';

  @override
  String get certExpiredShort => '期限切れ';

  @override
  String certExpiresTag(String date, String tag) {
    return '期限 $date · $tag';
  }

  @override
  String get certExportP12Btn => 'P12 を出力';

  @override
  String certExportP12Ex(String err) {
    return 'P12 出力エラー：$err';
  }

  @override
  String get certExportP12Fail => 'P12 出力失敗。コアを確認してください';

  @override
  String certExportedDeskMsg(String name) {
    return '「$name」の証明書を出力しました';
  }

  @override
  String certExportedLocalMsg(String path) {
    return 'ローカル証明書を $path に出力しました。ダイアログで完了してください';
  }

  @override
  String get certExportedP12 => 'qing-ca.p12 を共有しました';

  @override
  String get certFlashModule => 'モジュール適用';

  @override
  String get certForceDeleteBtn => '強制削除';

  @override
  String get certForceDeleteShort => '使用中証明書を強制削除';

  @override
  String get certForceDeleteTitle => '警告：使用中ルート CA の削除';

  @override
  String certForceDeleteWarn(String cn, String file, String role) {
    return '警告：「$cn」($file) は使用中の$roleです。\n\n強制削除すると HTTPS 復号が即座に停止します。';
  }

  @override
  String get certHotAppendModule => 'モジュール追加';

  @override
  String get certInstallDeskFail => 'デスクトップ証明書のインストール失敗';

  @override
  String certInstallFailErr(String err) {
    return 'インストール失敗：$err';
  }

  @override
  String certInstalledDeskOk(String name) {
    return '「$name」をインストールしました';
  }

  @override
  String get certLocalAvailableTag => '利用可能';

  @override
  String get certLocalCaShort => 'ローカル証明書';

  @override
  String get certLocalCardDesc => '単体モードの HTTPS 復号専用。モジュール導入で複数デスクトップ CA と共存可能';

  @override
  String get certLocalCardTitle => '端末ローカルルート CA';

  @override
  String get certLocalDecoupledNote => '単体モードは専用 CA を使用し、デスクトップ CA と共存します';

  @override
  String get certLocalExpiredWarn => 'ローカルルート CA が期限切れです。再生成してください';

  @override
  String get certLocalReady => 'ローカル証明書準備完了';

  @override
  String get certManualRebootHint => '手動で再起動してください';

  @override
  String get certModOpFail => 'モジュール操作失敗';

  @override
  String get certModOpOk => 'モジュール操作成功';

  @override
  String certModuleActiveVer(String ver) {
    return 'モジュール有効 ($ver)';
  }

  @override
  String certModuleCertsSec(int count) {
    return 'モジュール内証明書（$count）';
  }

  @override
  String get certModuleNotMounted => 'モジュールが存在しますが未マウントです。再起動または再適用してください';

  @override
  String get certModuleRebootHint => 'モジュール書込完了。再起動後に恒久反映されます';

  @override
  String get certNoRootDetected => 'Root 未検出';

  @override
  String get certNoStale => '整理対象の古い証明書はありません';

  @override
  String get certNoSuHint => 'su が見つからない場合は Root 権限を付与してください';

  @override
  String certNormalDeleteMsg(String cn, String file, String role) {
    return '「$cn」($file · $role) を完全に削除しますか？';
  }

  @override
  String get certOneTapClean => '一括整理';

  @override
  String get certOpt1Desc => 'qing-cert-magisk により複数 CA が共存。初回再起動後は即時反映されます。';

  @override
  String certOpt1FlashBtn(String ver) {
    return 'モジュールを適用（$ver）';
  }

  @override
  String get certOpt1HotAddBtn => '再起動なしでローカル CA を追加';

  @override
  String get certOpt1Title => '方法 1：証明書モジュール（推奨・共存）';

  @override
  String get certOpt1UpgradeBtn => 'モジュール更新と CA 追加';

  @override
  String get certOpt2BtnNoSu => 'Root 注入を試す（su 未検出）';

  @override
  String get certOpt2BtnReady => 'Root でシステム証明書を注入';

  @override
  String get certOpt2Desc => 'システム証明書領域へ直接注入（Android 14+ APEX 対応・再起動不要）';

  @override
  String get certOpt2Title => '方法 2：Root システム直接導入（一時）';

  @override
  String get certOpt3Btn => 'ユーザー証明書を導入 (.crt)';

  @override
  String get certOpt3Desc => 'ブラウザやデバッグアプリ向け。Download 出力後インストーラーを起動';

  @override
  String get certOpt3Title => '方法 3：非 Root ユーザー証明書';

  @override
  String get certPairedDeskSec => 'ペアリング済みデスクトップ CA';

  @override
  String get certPairedDeskSub => '連携 HTTPS 復号に必要です';

  @override
  String get certPermanentTag => '恒久有効';

  @override
  String get certRebootBtn => '再起動';

  @override
  String get certRebootMsg => '再起動して証明書モジュールを有効化しますか？';

  @override
  String get certRebootTitle => '今すぐ再起動';

  @override
  String get certRefreshStatusTip => '状態を再確認';

  @override
  String get certRegenBtn => '再生成';

  @override
  String certRegenFail(String err) {
    return '再生成失敗：$err';
  }

  @override
  String get certRegenFullBtn => 'ルート CA を再生成';

  @override
  String get certRegenMsg => '再生成すると旧 CA は失効します。HTTPS 復号には再インストールが必要です';

  @override
  String get certRegenOk => '再生成しました。再インストールしてください';

  @override
  String get certRegenTitle => 'ローカルルート CA 再生成';

  @override
  String get certRoleExpired => '期限切れ証明書';

  @override
  String get certRoleLocal => '現在のローカルルート CA';

  @override
  String certRolePairedDesk(String name) {
    return 'ペアリング済みデスクトップ CA（$name）';
  }

  @override
  String get certRoleStale => '孤立した古い証明書';

  @override
  String get certRoleThirdParty => 'サードパーティ証明書';

  @override
  String get certRootInstallFail => 'Root インストール失敗';

  @override
  String get certRootSystemBtn => 'Root 直接導入';

  @override
  String get certRowModuleHasLocal => '証明書モジュール（ローカル含む）';

  @override
  String get certRowSystemVerified => 'システム CA（SHA-256 検証）';

  @override
  String get certRowUserCa => 'ユーザー CA（一部アプリ非信頼）';

  @override
  String certSha256TapCopy(String sha) {
    return 'SHA-256（タップでコピー）：$sha';
  }

  @override
  String certStaleBanner(int count) {
    return '期限切れ・孤立証明書 $count 件を検出';
  }

  @override
  String certStaleItemMeta(String cn, String file, String date, String state) {
    return '$cn ($file) · 期限 $date · $state';
  }

  @override
  String get certStaleOrphanTag => '孤立/旧版';

  @override
  String certSysFileLabel(String file) {
    return 'システム証明書ファイル名：$file';
  }

  @override
  String get certSysInstallOk => 'システム証明書インストール完了';

  @override
  String get certSystemActiveVerified => 'システム証明書有効（SHA-256 確認済）';

  @override
  String get certTitle => 'CA 証明書管理';

  @override
  String get certUserCertBtn => 'ユーザー証明書';

  @override
  String get collabActiveTag => '使用中';

  @override
  String get collabAddTargetDesc =>
      'トークン不要。IP:ポートまたは QR で自動判別し、Qing 連携または汎用プロキシとして保存します。';

  @override
  String get collabAddTargetTitle => '連携・外部プロキシ追加';

  @override
  String get collabAddrHint => '例: 192.168.1.100:8888';

  @override
  String get collabAddrLabel => 'プロキシアドレス (IP:ポート)';

  @override
  String collabAppsSynced(String apps, String icons) {
    return '同期完了（$apps アプリ / $icons アイコン）';
  }

  @override
  String collabAppsUpToDate(String count) {
    return 'アプリ・アイコンは最新です（$count 件）';
  }

  @override
  String get collabBroadcastingHint => 'LAN 上の qing を検索中…';

  @override
  String get collabCaActiveNote => ' · ルート CA はモジュールで有効';

  @override
  String get collabCaAutoAddedNote => ' · ルート CA をモジュールへ自動追加（再起動不要）';

  @override
  String get collabCaNeedInstallNote =>
      ' · HTTPS 復号のため「証明書」タブでルート CA を導入してください';

  @override
  String get collabConnectBtn => '接続';

  @override
  String get collabConnectSaveBtn => '接続して保存';

  @override
  String collabConnectedDeskMsg(String name, String hint, String cert) {
    return '接続完了：$name · $hint$cert';
  }

  @override
  String get collabCurrentActionsSec => '現在の連携操作';

  @override
  String get collabCustomNameHint => '例: 会社 PC / 自宅ノート';

  @override
  String get collabCustomNameLabel => 'カスタム名（空欄で既定）';

  @override
  String get collabCustomNameTip => '名前変更';

  @override
  String get collabCustomNameTitle => '表示名を変更';

  @override
  String collabDefaultNameInfo(String name) {
    return '既定名：$name';
  }

  @override
  String get collabDeskCapturing => 'デスクトップキャプチャ実行中';

  @override
  String get collabDeskStoppedHint => 'デスクトップは停止中（開始時に自動起動を試みます）';

  @override
  String get collabDiscStateIdle => '待機中';

  @override
  String get collabDiscStateRun => '実行中';

  @override
  String get collabErrInvalidAddr => '有効な IP:ポートを入力するか QR をスキャンしてください';

  @override
  String get collabErrNeedPort => 'ポート含むアドレスを入力してください（例: 192.168.1.100:8888）';

  @override
  String get collabLanDiscoveryTitle => 'LAN 自動検索';

  @override
  String get collabNoLanFound => '見つかりません。PC 版起動確認または手動入力してください';

  @override
  String get collabNoteNameHint => '例: 開発機（空欄で自動）';

  @override
  String get collabNoteNameLabel => 'メモ名（任意）';

  @override
  String collabOrigName(String name) {
    return '元名: $name';
  }

  @override
  String collabPushFail(String err) {
    return '送信失敗：$err';
  }

  @override
  String get collabRefreshLanTip => 'LAN 検索を更新';

  @override
  String get collabRemoveBtn => '削除';

  @override
  String get collabRemoveDesktopTip => '削除';

  @override
  String collabRemoveErr(String err) {
    return '削除失敗：$err';
  }

  @override
  String collabRemoveMsg(String name, String addr) {
    return '「$name」($addr) を削除しますか？';
  }

  @override
  String get collabRemoveTitle => 'デスクトップを削除';

  @override
  String collabRemovedFail(String name) {
    return '「$name」の削除失敗';
  }

  @override
  String collabRemovedOk(String name) {
    return '「$name」を削除しました';
  }

  @override
  String get collabRenameFail => '名前変更に失敗しました';

  @override
  String get collabRescan => '再スキャン';

  @override
  String get collabRestoreDefault => '既定に戻す';

  @override
  String get collabRestoredDefaultName => '既定名に戻しました';

  @override
  String get collabResyncAppsSub => '自動増分同期有効。タップで全件更新';

  @override
  String collabResyncAppsTitle(String name) {
    return '「$name」へアプリ・アイコンを再同期';
  }

  @override
  String collabSavedExtMsg(String name, String addr) {
    return '外部プロキシとして保存しました：$name（$addr）。開始ボタンで転送できます';
  }

  @override
  String collabSavedExtToast(String name) {
    return '外部プロキシ「$name」へ切り替えました';
  }

  @override
  String collabSavedSwitchToast(String name) {
    return '「$name」へ切り替えました';
  }

  @override
  String collabSavedTargetsCount(int count) {
    return '保存済み ($count)';
  }

  @override
  String get collabScanQrBtn => 'QR コードをスキャン';

  @override
  String get collabSearching => '検索中…';

  @override
  String get collabSwitchedCollab => '連携モードに切替ました';

  @override
  String get collabSwitchedStandalone => '単体モードに切替ました';

  @override
  String collabSwitchedTarget(String name) {
    return '連携先を「$name」へ変更しました';
  }

  @override
  String get collabTagExtProxy => '外部プロキシ';

  @override
  String get collabTagQingDesktop => 'Qing デスクトップ';

  @override
  String get collabTitle => 'デスクトップ連携';

  @override
  String get collabToggleCollabOff => '連携モードへ切替';

  @override
  String get collabToggleCollabOn => '連携モード有効（タップで単体へ）';

  @override
  String get collabToggleCollabSub => '連携中はデスクトップ側の規則が適用されます';

  @override
  String get composerAddHeaders => 'ヘッダー追加';

  @override
  String get composerAddMultipart => 'Multipart 追加';

  @override
  String get composerApiKeyInHeader => 'Header に追加';

  @override
  String get composerApiKeyInQuery => 'Query に追加';

  @override
  String get composerApiKeyName => 'Key 名（例: X-API-Key）';

  @override
  String get composerApiKeyVal => 'Key 値';

  @override
  String get composerAuthNone => '認証なし';

  @override
  String get composerAuthTab => '認証';

  @override
  String composerBatchDesc(int count) {
    return '現在のリクエストを $count 回送信します';
  }

  @override
  String composerBatchDone(int ok, int total, int avg) {
    return '完了：$ok/$total 成功 · 平均 ${avg}ms';
  }

  @override
  String composerBatchTimes(int count) {
    return '$count 回';
  }

  @override
  String get composerBatchTitle => '一括送信';

  @override
  String get composerBearerHint => 'Token (supports token var)';

  @override
  String get composerBodyInputHint => 'リクエスト本文を入力…';

  @override
  String get composerBodyTab => '本文';

  @override
  String get composerBuiltinDynVars => '内蔵動的変数';

  @override
  String get composerCancelled => 'キャンセル済';

  @override
  String get composerClearCookiesMsg => '保存済み Cookie をすべて消去しますか？';

  @override
  String get composerClearCookiesTitle => 'Cookie Jar をクリア';

  @override
  String get composerClearHistory => '履歴クリア';

  @override
  String get composerColFallback => 'コレクション';

  @override
  String get composerColHistorySub => 'コア /api/rest に永続化';

  @override
  String get composerColHistoryTitle => 'コレクションと履歴';

  @override
  String get composerCookieJarSub => 'REST エンジンが自動管理する Cookie';

  @override
  String get composerCreateBtn => '作成';

  @override
  String composerCurrentEnv(String name) {
    return '環境：$name';
  }

  @override
  String get composerDefaultColName => '既定コレクション';

  @override
  String get composerEmptyRespBody => '<空の本文>';

  @override
  String get composerEnvNameLabel => '環境名（例: 検証/本番）';

  @override
  String get composerEnvSub => 'タップして切替';

  @override
  String get composerEnvTip => '環境変数';

  @override
  String get composerEnvTitle => '環境変数（var）';

  @override
  String get composerFavoriteFallback => '保存リクエスト';

  @override
  String get composerFileTag => 'ファイル';

  @override
  String composerHeadersTab(int count) {
    return 'ヘッダー($count)';
  }

  @override
  String get composerImportColOk => 'コレクション取込完了';

  @override
  String get composerImportColTip => 'Postman / OpenAPI / Qing を取込';

  @override
  String get composerImportCurlTitle => 'cURL を取込';

  @override
  String get composerImportedCurl => 'cURL を取り込みました';

  @override
  String get composerInitVarKey => '初期キー';

  @override
  String get composerInitVarVal => '初期値';

  @override
  String get composerJsonSyntaxErr => 'JSON 構文エラー';

  @override
  String get composerLegacyMigrated => '移行済みリクエスト';

  @override
  String get composerMenuBatchN => 'N 回一括送信';

  @override
  String get composerNeedUrl => 'リクエスト URL を入力してください';

  @override
  String get composerNewEnvBtn => '新規環境';

  @override
  String get composerNewEnvTitle => '環境を新規作成';

  @override
  String get composerNoBinPicked => 'バイナリ未選択';

  @override
  String get composerNoBodySent => '本文は送信されません';

  @override
  String get composerNoColsSub => '右上で保存またはインポートできます';

  @override
  String get composerNoColsTitle => 'コレクションなし';

  @override
  String get composerNoCookiesSub => 'Set-Cookie 応答で自動記録されます';

  @override
  String get composerNoCookiesTitle => 'Cookie なし';

  @override
  String get composerNoExtraAuth => '追加認証なし';

  @override
  String get composerNoFilePicked => 'ファイル未選択';

  @override
  String get composerNoHistSub => '送信後に自動で履歴へ記録されます';

  @override
  String get composerNoHistTitle => '送信履歴なし';

  @override
  String get composerNoSetCookie => 'Set-Cookie なし';

  @override
  String get composerNone => 'なし';

  @override
  String composerParamsTab(int count) {
    return '引数($count)';
  }

  @override
  String get composerParseFill => '解析して入力';

  @override
  String get composerPassword => 'パスワード';

  @override
  String get composerReqFailed => 'リクエスト失敗';

  @override
  String get composerReqNameLabel => 'リクエスト名';

  @override
  String get composerRespBodyTab => '本文';

  @override
  String composerRespHeadersTab(int count) {
    return 'ヘッダー($count)';
  }

  @override
  String get composerSaveCurrentTip => '現在のリクエストを保存';

  @override
  String get composerSaveToColTitle => 'コレクションに保存';

  @override
  String composerSavedToCol(String name) {
    return '「$name」に保存しました';
  }

  @override
  String get composerStartSend => '送信開始';

  @override
  String composerTabCols(int count) {
    return 'コレクション ($count)';
  }

  @override
  String composerTabHist(int count) {
    return '履歴 ($count)';
  }

  @override
  String get composerTitle => 'REST コンポーザー';

  @override
  String get composerUrlHint => 'https://api.example.com/v1 (supports var)';

  @override
  String get composerUsername => 'ユーザー名';

  @override
  String composerVarCount(int count) {
    return '$count 変数';
  }

  @override
  String get controllerCollabNeedDesktop => '先に「連携」タブでデスクトップアドレスを追加してください';

  @override
  String get controllerCollabNeedTarget =>
      '先に「連携」タブでデスクトップまたはカスタムプロキシを追加してください';

  @override
  String controllerCollabReconnectFailed(String err) {
    return 'デスクトップ再接続に失敗しました：$err';
  }

  @override
  String get controllerCollabReconnectTitle => 'Qing 連携再接続失敗';

  @override
  String get controllerCollabUnreachable => 'デスクトップへの接続またはキャプチャ開始ができません';

  @override
  String get controllerHistoryAutoSave => '自動保存';

  @override
  String get controllerHistoryStopSave => 'キャプチャ停止';

  @override
  String controllerKernelInitFailed(String err) {
    return 'ローカルコアの初期化に失敗しました：$err';
  }

  @override
  String get controllerKernelNotReadyLater =>
      'ローカルキャプチャコアが未準備です。しばらくしてから再試行してください';

  @override
  String get controllerKernelNotReadyRetry => 'ローカルキャプチャコアが未準備です。再試行してください';

  @override
  String controllerRefreshFlowsFailed(String err) {
    return 'トラフィック一覧の更新に失敗しました：$err';
  }

  @override
  String controllerStartErr(String err) {
    return 'キャプチャ開始エラー：$err';
  }

  @override
  String get controllerStartFailed => 'キャプチャ開始に失敗しました';

  @override
  String controllerStopFailed(String err) {
    return 'キャプチャ停止に失敗しました：$err';
  }

  @override
  String get controllerSwitchDesktopFailed => 'デスクトップ切り替え失敗';

  @override
  String controllerSyncBpErr(String err) {
    return 'ブレークポイント同期失敗：$err';
  }

  @override
  String controllerSyncBpMerge(int count) {
    return 'ブレークポイント +$count 件';
  }

  @override
  String get controllerSyncBpReadErr => 'ローカルブレークポイント読込失敗のため中止しました';

  @override
  String controllerSyncBpReplace(int count) {
    return 'ブレークポイント $count 件(上書)';
  }

  @override
  String controllerSyncDone(String summary) {
    return '端末へ同期済み：$summary';
  }

  @override
  String get controllerSyncEmpty => '同期対象のモジュールが未選択です';

  @override
  String controllerSyncFailed(String err) {
    return '同期失敗：$err';
  }

  @override
  String get controllerSyncFetchFailed => 'デスクトップ規則の取得に失敗しました。接続を確認してください';

  @override
  String controllerSyncGwErr(String err) {
    return 'ゲートウェイ同期失敗：$err';
  }

  @override
  String controllerSyncGwMerge(int count) {
    return 'ゲートウェイ +$count 件';
  }

  @override
  String get controllerSyncGwReadErr => 'ローカルゲートウェイ読込失敗のため中止しました';

  @override
  String controllerSyncGwReplace(int count) {
    return 'ゲートウェイ $count 件(上書)';
  }

  @override
  String get controllerSyncHlDone => '自動ハイライト';

  @override
  String controllerSyncHlErr(String err) {
    return '自動ハイライト同期失敗：$err';
  }

  @override
  String get controllerSyncNotCollab => '現在デスクトップ連携モードに未接続です';

  @override
  String controllerSyncRewriteErr(String err) {
    return 'リライト同期失敗：$err';
  }

  @override
  String get controllerSyncRewriteFolderErr => 'ローカルリライトフォルダ設定の保存に失敗しました';

  @override
  String controllerSyncRewriteMerge(int count) {
    return 'リライト +$count 件';
  }

  @override
  String get controllerSyncRewriteReadErr => 'ローカルリライト規則の読込失敗のため上書き防止で中止しました';

  @override
  String controllerSyncRewriteReplace(int count) {
    return 'リライト $count 件(上書)';
  }

  @override
  String get controllerSyncSslDone => 'SSL プロキシ設定';

  @override
  String controllerSyncSslErr(String err) {
    return 'SSL プロキシ同期失敗：$err';
  }

  @override
  String controllerSyncThErr(String err) {
    return 'スロットリング同期失敗：$err';
  }

  @override
  String controllerSyncThMerge(int count) {
    return 'スロットリング +$count 件';
  }

  @override
  String get controllerSyncThReadErr => 'ローカルスロットリング読込失敗のため中止しました';

  @override
  String controllerSyncThReplace(int count) {
    return 'スロットリング $count 件(上書)';
  }

  @override
  String get controllerUnknownApp => '不明なアプリ';

  @override
  String diagnosticsClipDiskLine(String total, String bodies, String history) {
    return '\nディスク: $total（本文 $bodies · 履歴 $history）';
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
    return 'モード：$mode\nコア：$core\nローカル API：$api\nローカルプロキシ：$proxy\nTUN：$tun（アクティブ $active / 累計 $total）\nネットワーク：$net\nオーバーレイ：$overlay · 保留 BP：$bp$disk';
  }

  @override
  String get diagnosticsCopied => 'コア診断情報をコピーしました';

  @override
  String get diagnosticsCopyFullBtn => '診断情報をすべてコピー';

  @override
  String get diagnosticsCopyTip => '診断情報をコピー';

  @override
  String get diagnosticsDiskBodies => '本文キャッシュ';

  @override
  String get diagnosticsDiskEmptyCoreOff => 'コア起動後に本文キャッシュと履歴容量を確認できます';

  @override
  String get diagnosticsDiskEmptyCoreOn => 'ディスク統計を取得できません。右上から更新してください';

  @override
  String get diagnosticsDiskHistory => '履歴アーカイブ';

  @override
  String get diagnosticsDiskTotal => '合計ディスク使用量';

  @override
  String get diagnosticsHeroReady => 'Qing コア準備完了';

  @override
  String get diagnosticsHeroStopped => 'Qing コア未起動';

  @override
  String diagnosticsHeroTunOff(int count) {
    return 'TUN 停止中 · 累計 $count 接続';
  }

  @override
  String diagnosticsHeroTunOn(int count) {
    return 'TUN 動作中 · $count アクティブ';
  }

  @override
  String get diagnosticsLblConns => '接続統計';

  @override
  String get diagnosticsLblCore => 'コア状態';

  @override
  String get diagnosticsLblLocalApi => 'ローカル API';

  @override
  String get diagnosticsLblLocalProxy => 'ローカルプロキシ';

  @override
  String get diagnosticsLblMode => '動作モード';

  @override
  String get diagnosticsLblNet => '下層ネットワーク';

  @override
  String get diagnosticsLblOverlay => 'オーバーレイ';

  @override
  String get diagnosticsLblPendingBp => '保留ブレークポイント';

  @override
  String get diagnosticsLblTun => 'TUN 状態';

  @override
  String get diagnosticsModeCollabShort => '連携';

  @override
  String get diagnosticsModeLocalShort => '単体';

  @override
  String get diagnosticsRefreshTip => '状態を更新';

  @override
  String get diagnosticsSecDisk => 'ディスクとキャッシュ';

  @override
  String get diagnosticsSecMetrics => '実行指標';

  @override
  String get diagnosticsTitle => 'コア状態と診断';

  @override
  String get diagnosticsValCollab => '連携モード';

  @override
  String diagnosticsValCollabAddr(String addr) {
    return '連携モード ($addr)';
  }

  @override
  String diagnosticsValConns(int active, int total) {
    return 'アクティブ $active / 累計 $total';
  }

  @override
  String get diagnosticsValDetecting => '検出中';

  @override
  String get diagnosticsValLocal => 'ローカル単体モード';

  @override
  String get diagnosticsValOverlayOff => 'オフ';

  @override
  String get diagnosticsValOverlayOn => '表示中';

  @override
  String diagnosticsValPendingBp(int count) {
    return '$count 件';
  }

  @override
  String get dnsEmptySub => '標準 DNS または DoH バイナリのみ対応';

  @override
  String get dnsEmptyTitle => '解析可能な DNS パケットがありません';

  @override
  String get dnsSecDetail => 'DNS 詳細';

  @override
  String get dnsSecRawJson => '生 JSON';

  @override
  String get filterUnnamed => '無題フィルタ';

  @override
  String get flowDetailAttrApp => 'アプリ';

  @override
  String get flowDetailAttrClientAddr => 'クライアントアドレス';

  @override
  String get flowDetailAttrConnStream => '接続 / ストリーム ID';

  @override
  String get flowDetailAttrDuration => '所要時間';

  @override
  String get flowDetailAttrError => 'エラー';

  @override
  String flowDetailAttrFailed(String err) {
    return '失敗: $err';
  }

  @override
  String get flowDetailAttrGateway => 'ゲートウェイ処理';

  @override
  String get flowDetailAttrInProgress => '進行中';

  @override
  String get flowDetailAttrMethod => 'メソッド';

  @override
  String get flowDetailAttrProtocol => 'プロトコル';

  @override
  String get flowDetailAttrReplayed => '再送信';

  @override
  String get flowDetailAttrReqSize => '要求サイズ';

  @override
  String get flowDetailAttrReqType => '要求種別';

  @override
  String get flowDetailAttrRespSize => '応答サイズ';

  @override
  String get flowDetailAttrRespType => '応答種別';

  @override
  String get flowDetailAttrServerAddr => 'サーバーアドレス';

  @override
  String flowDetailAttrSizeBreakdown(String total, String hdr, String body) {
    return '$total (ヘッダー $hdr + 本文 $body)';
  }

  @override
  String get flowDetailAttrSource => '種別';

  @override
  String get flowDetailAttrStatus => 'ステータス';

  @override
  String get flowDetailAttrTime => '開始時刻';

  @override
  String get flowDetailAttrTotalSize => '合計サイズ';

  @override
  String get flowDetailBinB64Invalid => 'バイナリ Base64 が無効または切れています';

  @override
  String flowDetailBinInvalidTextHint(int len) {
    return 'バイナリ本文（無効な Base64、長さ $len）';
  }

  @override
  String flowDetailBinNoTextHint(int len, String imgHint) {
    return 'バイナリ本文（$len B）。Hex$imgHint またはコピーで確認できます。';
  }

  @override
  String flowDetailBinaryBodyHint(String size, int len, String tab) {
    return '<バイナリ本文 · $size · Base64 長 $len。「$tab」タブで Hex/画像表示>';
  }

  @override
  String get flowDetailBodyTruncatedHint => '本文が大きいため一部のみ表示しています';

  @override
  String get flowDetailCopiedBase64 => 'Base64 本文をコピーしました';

  @override
  String get flowDetailCopiedBody => '本文をコピーしました';

  @override
  String get flowDetailCopiedCookie => 'Cookie をコピーしました';

  @override
  String get flowDetailCopiedCurl => 'cURL をコピーしました';

  @override
  String get flowDetailCopiedFormField => 'フォーム項目をコピーしました';

  @override
  String get flowDetailCopiedHex => 'Hex 本文をコピーしました';

  @override
  String get flowDetailCopiedJson => 'JSON をコピーしました';

  @override
  String get flowDetailCopiedRawReq => '生リクエストをコピーしました';

  @override
  String get flowDetailCopiedRawResp => '生レスポンスをコピーしました';

  @override
  String get flowDetailDecodeErrEmpty => 'デコード失敗またはデータなし';

  @override
  String flowDetailDecodeResultTitle(String kind) {
    return '$kind デコード結果';
  }

  @override
  String get flowDetailDiffBaseSetTip => '基準に設定しました。別のフローで比較できます';

  @override
  String get flowDetailEditReplayTip => '編集して再送信';

  @override
  String get flowDetailEmbeddedJson => '埋め込み JSON';

  @override
  String get flowDetailEmbeddedJsonSub => '埋め込み JSON プレビュー';

  @override
  String get flowDetailExportFlowOnlyLive => '.flow 出力はライブまたは履歴バッチのみ対応';

  @override
  String get flowDetailExportHarOnlyLive => 'HAR 出力はライブまたは履歴バッチのみ対応';

  @override
  String get flowDetailExportedFlowShare => '.flow を共有しました';

  @override
  String get flowDetailExportedHarShare => 'HAR を共有しました';

  @override
  String get flowDetailFieldDefault => '項目';

  @override
  String get flowDetailFmtJsonTip => 'JSON を整形表示';

  @override
  String flowDetailFormFieldTitle(String name) {
    return 'フォーム項目「$name」';
  }

  @override
  String flowDetailHexTruncated(int len) {
    return '…（全 $len バイト、先頭 4KB のみ）';
  }

  @override
  String get flowDetailHighlightSub => '一覧やデスクトップ規則と同期されます';

  @override
  String get flowDetailHighlightTitle => 'ハイライト設定';

  @override
  String get flowDetailHitBreakpoint => 'ブレークポイント';

  @override
  String flowDetailHitCount(int count) {
    return '$count 回';
  }

  @override
  String get flowDetailHitGate => 'ゲートウェイ';

  @override
  String get flowDetailHitMapLocal => 'ローカルマップ';

  @override
  String get flowDetailHitMirror => 'ミラー';

  @override
  String get flowDetailHitRewrite => 'リライト';

  @override
  String get flowDetailHitScript => 'スクリプト';

  @override
  String get flowDetailImageB64Invalid => '画像 Base64 が無効または切れています';

  @override
  String get flowDetailImageDecodeFail => '画像デコード失敗';

  @override
  String flowDetailImageMetaHint(String ct, String size) {
    return '$ct$size（タップで拡大）';
  }

  @override
  String get flowDetailImagePreview => '画像プレビュー';

  @override
  String flowDetailJwtExpSub(String state, String time) {
    return '$state · 有効期限 $time';
  }

  @override
  String get flowDetailJwtExpired => '期限切れ';

  @override
  String get flowDetailJwtNoExp => 'exp フィールドなし';

  @override
  String get flowDetailJwtResultTitle => 'JWT デコード結果';

  @override
  String get flowDetailJwtValid => '有効';

  @override
  String flowDetailLoadDetailErr(String err) {
    return '詳細の読み込み失敗：$err';
  }

  @override
  String get flowDetailLoadFullBody => '全文を読み込む';

  @override
  String get flowDetailLoadFullBodyFail => '完全な本文の取得に失敗しました';

  @override
  String get flowDetailMenuCodeGen21 => 'コード生成（21 言語）';

  @override
  String get flowDetailMenuCopyCurl => 'cURL をコピー';

  @override
  String get flowDetailMenuExportFlow => '.flow を出力';

  @override
  String get flowDetailMenuExportHar => 'HAR を出力';

  @override
  String get flowDetailMenuHighlight => 'ハイライト';

  @override
  String get flowDetailMenuJwt => 'JWT を解析';

  @override
  String get flowDetailMenuNewBp => 'ブレークポイント作成';

  @override
  String get flowDetailMenuNewGw => 'ゲートウェイ作成';

  @override
  String get flowDetailMenuNewRw => 'リライトルール作成';

  @override
  String get flowDetailMenuNewTh => 'スロットリング作成';

  @override
  String get flowDetailModeAutoJson => '自動/JSON';

  @override
  String get flowDetailModeJsonTree => 'JSON ツリー';

  @override
  String get flowDetailModeText => 'テキスト';

  @override
  String get flowDetailMsgPackErr => 'MessagePack としてデコード不可';

  @override
  String get flowDetailMultipartErr => 'Multipart を解析できません';

  @override
  String flowDetailMultipartFile(String name) {
    return 'ファイル: $name';
  }

  @override
  String get flowDetailNoBody => '本文なし';

  @override
  String get flowDetailNoJwtFound => 'JWT が検出されませんでした';

  @override
  String get flowDetailNone => 'なし';

  @override
  String get flowDetailNoteHint => 'メモを入力（空欄で削除）';

  @override
  String get flowDetailNoteTitle => 'フローメモ';

  @override
  String get flowDetailOrImageView => 'または画像';

  @override
  String get flowDetailProtoCfgHint => '/api/proto/config の JSON 設定';

  @override
  String get flowDetailProtoCfgSaved => '.proto 設定を保存しました';

  @override
  String get flowDetailProtoCfgTitle => '.proto スキーマ設定';

  @override
  String get flowDetailQueryLabel => 'Query パラメータ';

  @override
  String get flowDetailRawReqTitle => '生リクエスト';

  @override
  String get flowDetailRawRespTitle => '生レスポンス';

  @override
  String flowDetailReplayOkDetail(int code, int ms) {
    return '再送信成功：$code · ${ms}ms';
  }

  @override
  String get flowDetailReplayTip => '再送信';

  @override
  String get flowDetailSecAttrs => '基本属性';

  @override
  String flowDetailSecEarlyHints(int count) {
    return 'Early Hints ($count)';
  }

  @override
  String flowDetailSecForm(int count) {
    return 'フォーム ($count)';
  }

  @override
  String flowDetailSecHits(int count) {
    return 'ヒット規則 ($count)';
  }

  @override
  String flowDetailSecNotes(int count) {
    return 'コンソール通知 ($count)';
  }

  @override
  String flowDetailSecQuery(int count) {
    return 'Query パラメータ ($count)';
  }

  @override
  String flowDetailSecReqBody(String size) {
    return '要求本文 ($size)';
  }

  @override
  String flowDetailSecReqHeaders(int count) {
    return '要求ヘッダー ($count)';
  }

  @override
  String flowDetailSecReqTrailers(int count) {
    return '要求 Trailers ($count)';
  }

  @override
  String flowDetailSecRespBody(String size) {
    return '応答本文 ($size)';
  }

  @override
  String flowDetailSecRespHeaders(int count) {
    return '応答ヘッダー ($count)';
  }

  @override
  String flowDetailSecRespTrailers(int count) {
    return '応答 Trailers ($count)';
  }

  @override
  String get flowDetailSecTiming => 'タイミング';

  @override
  String get flowDetailSecTls => 'TLS と証明書';

  @override
  String get flowDetailStatDuration => '時間';

  @override
  String get flowDetailSummaryFallback => '完全な詳細がないため概要を表示中';

  @override
  String get flowDetailTabOverview => '概要';

  @override
  String get flowDetailTabRaw => '生データ';

  @override
  String get flowDetailTabRequest => 'リクエスト';

  @override
  String get flowDetailTabResponse => 'レスポンス';

  @override
  String get flowDetailTabSse => 'SSE';

  @override
  String get flowDetailTabWs => 'WS';

  @override
  String flowDetailTimeRecv(int ms) {
    return '受信 ${ms}ms';
  }

  @override
  String flowDetailTimeSend(int ms) {
    return '送信 ${ms}ms';
  }

  @override
  String flowDetailTimeWait(int ms) {
    return '待機 ${ms}ms';
  }

  @override
  String get flowDetailTlsCipher => '暗号スイート';

  @override
  String get flowDetailTlsCn => 'サーバー CN';

  @override
  String get flowDetailTlsCopyLabel => 'TLS 情報';

  @override
  String get flowDetailTlsHandshakeErr => 'ハンドシェイク失敗';

  @override
  String get flowDetailTlsIssuer => '発行者';

  @override
  String get flowDetailTlsNotAfter => '有効期限';

  @override
  String get flowDetailTlsVersion => 'TLS バージョン';

  @override
  String get flowDetailTlsWarning => '証明書警告';

  @override
  String get flowDetailUnknownSize => 'サイズ不明';

  @override
  String get flowDetailView => '表示';

  @override
  String flowDiffBinaryPlaceholder(String size) {
    return '[バイナリ · 約 $size]';
  }

  @override
  String get flowDiffDisableJsonFmt => 'JSON 整形をオフ';

  @override
  String get flowDiffEnableJsonFmt => 'JSON 整形をオン';

  @override
  String get flowDiffHeadOverview => 'URL / メソッド / 状態 / 時間 / サイズ';

  @override
  String get flowDiffHeadReqBody => 'リクエスト本文比較';

  @override
  String get flowDiffHeadReqHeaders => 'リクエストヘッダー比較';

  @override
  String get flowDiffHeadRespBody => 'レスポンス本文比較';

  @override
  String get flowDiffHeadRespHeaders => 'レスポンスヘッダー比較';

  @override
  String flowDiffLoadErr(String err) {
    return 'フロー詳細の読み込み失敗：$err';
  }

  @override
  String flowDiffMissingFullBanner(String side) {
    return '$sideの完全な詳細が見つからないため概要を表示しています。';
  }

  @override
  String get flowDiffOnlyChanges => '差分のみ';

  @override
  String get flowDiffShowAllLines => '全行表示';

  @override
  String get flowDiffSideA => 'A 基準';

  @override
  String get flowDiffSideB => 'B 比較';

  @override
  String get flowDiffSideBoth => '両方';

  @override
  String get flowDiffSummaryOnlyPlaceholder =>
      '[サマリーのため本文未読込 · 詳細画面で本文を読み込んでください]';

  @override
  String get flowDiffSwapTip => 'A/B を入替';

  @override
  String get flowDiffTabOverview => '概要';

  @override
  String get flowDiffTabReqBody => '要求本文';

  @override
  String get flowDiffTabReqHeaders => '要求ヘッダー';

  @override
  String get flowDiffTabRespBody => '応答本文';

  @override
  String get flowDiffTabRespHeaders => '応答ヘッダー';

  @override
  String get flowDiffTitle => 'フロー比較 (Diff)';

  @override
  String get gatewayActAllow => '許可のみ';

  @override
  String get gatewayActBlockIn => '遮断(入)';

  @override
  String get gatewayActBlockOut => '遮断(出)';

  @override
  String get gatewayActBlockShort => '遮断';

  @override
  String get gatewayActBypass => 'バイパス';

  @override
  String get gatewayActSuspendIn => '保留(入)';

  @override
  String get gatewayActSuspendOut => '保留(出)';

  @override
  String get gatewayActionPolicyLabel => 'アクション';

  @override
  String get gatewayAddTarget => '対象を追加';

  @override
  String get gatewayBarMove => '移動';

  @override
  String gatewayBatchDeleteMsg(int count) {
    return '選択した $count 件を削除しますか？';
  }

  @override
  String get gatewayBatchDeleteTitle => '一括削除';

  @override
  String gatewayDefaultNamePrefix(String host) {
    return 'ゲートウェイ $host';
  }

  @override
  String get gatewayDeleteFolderTip => 'フォルダ削除';

  @override
  String gatewayDeleteMsg(String title) {
    return '「$title」を削除しますか？';
  }

  @override
  String get gatewayDeleteTitle => '規則削除';

  @override
  String gatewayDeletedCount(int count) {
    return '$count 件削除しました';
  }

  @override
  String get gatewayEditorEditTitle => 'ゲートウェイ編集';

  @override
  String get gatewayEditorNewTitle => 'ゲートウェイ新規作成';

  @override
  String get gatewayEmptySub =>
      'L4/L7 の許可・バイパス・遮断・保留に対応。\n優先順：許可 > バイパス > 遮断 > 保留';

  @override
  String get gatewayEmptyTitle => 'ルールがありません';

  @override
  String get gatewayErrNeedRule => 'ドメイン・IP/CIDR・URL を 1 件以上入力してください';

  @override
  String get gatewayExportFail => '出力失敗';

  @override
  String get gatewayExportedShare => '規則を共有しました';

  @override
  String get gatewayFallbackName => 'ゲートウェイ';

  @override
  String gatewayFolderEnabledRatio(int enabled, int total) {
    return '$enabled / $total 有効';
  }

  @override
  String get gatewayFolderLabel => 'フォルダ';

  @override
  String get gatewayFoldersSub => '作成・一括切替・並替・名前変更・削除';

  @override
  String get gatewayFoldersTitle => 'フォルダ管理';

  @override
  String gatewayImportedCount(String count) {
    return '$count 件インポートしました';
  }

  @override
  String get gatewayLayerL4 => 'ネットワーク L4';

  @override
  String get gatewayLayerL7 => 'アプリ L7';

  @override
  String get gatewayLayerLabel => 'レイヤー';

  @override
  String gatewayLoadErrEx(String err) {
    return '読込エラー：$err';
  }

  @override
  String get gatewayLoadErrLock => 'ゲートウェイ読込失敗のためロックしました';

  @override
  String get gatewayLoadFailTitle => '読込失敗';

  @override
  String get gatewayMatchTypeLabel => '一致種別';

  @override
  String get gatewayMenuBatchManage => '一括管理';

  @override
  String get gatewayMenuDelete => '削除';

  @override
  String get gatewayMenuEdit => '編集';

  @override
  String get gatewayMenuExport => '設定を出力';

  @override
  String get gatewayMenuFolders => 'フォルダ管理';

  @override
  String get gatewayMenuImport => '設定を取込';

  @override
  String get gatewayMenuMoveDown => '優先度を下げる';

  @override
  String get gatewayMenuMoveFolder => 'フォルダ移動';

  @override
  String get gatewayMenuMoveUp => '優先度を上げる';

  @override
  String gatewayMenuSuspendSec(int sec) {
    return '保留タイムアウト (${sec}s)';
  }

  @override
  String gatewayMoveToFolderTitle(int count) {
    return '$count 件をフォルダへ移動';
  }

  @override
  String get gatewayMoveUpTip => '上へ移動';

  @override
  String gatewayMovedTo(String dest) {
    return '「$dest」へ移動しました';
  }

  @override
  String get gatewayNewFolderLabel => '新規フォルダ名';

  @override
  String get gatewayNoFolders => 'フォルダがありません';

  @override
  String get gatewayNoMatchSub => '検索クリアかフォルダ切替をお試しください';

  @override
  String get gatewayNoMatchTitle => '一致する規則なし';

  @override
  String get gatewayRenameFolderTitle => 'フォルダ名変更';

  @override
  String get gatewayRenameTitle => '規則名を変更';

  @override
  String get gatewayRootShort => 'ルート';

  @override
  String get gatewayRootUngrouped => 'ルート（未分類）';

  @override
  String get gatewayRuleNameLabel => '規則名';

  @override
  String get gatewaySaveBlocked => '未読込のため保存を禁止しました';

  @override
  String gatewaySaveErr(String err) {
    return '保存失敗：$err';
  }

  @override
  String get gatewaySaveRuleBtn => '保存';

  @override
  String get gatewaySearchHint => '名前・ドメイン・操作・フォルダで検索…';

  @override
  String gatewaySelectedCount(int count) {
    return '$count 件選択';
  }

  @override
  String get gatewayShowBlocked => '遮断された通信を一覧に表示';

  @override
  String get gatewayStateDisable => '無効';

  @override
  String get gatewayStateEnable => '有効';

  @override
  String get gatewaySuspendDesc => '保留一致時に指定秒数待機してタイムアウトを再現します（既定 60 秒）';

  @override
  String gatewaySuspendSaved(int sec) {
    return '保留時間を $sec 秒に設定しました';
  }

  @override
  String get gatewaySuspendSecLabel => '秒数';

  @override
  String get gatewaySuspendTitle => '保留タイムアウト';

  @override
  String gatewayTargetsSec(int count) {
    return '対象リスト（$count 件）';
  }

  @override
  String get gatewayTitle => 'ゲートウェイ';

  @override
  String gatewayToggledCount(String state, int count) {
    return '$count 件を$stateにしました';
  }

  @override
  String get gatewayTypeDomain => 'ドメイン';

  @override
  String get gatewayUnitSec => '秒';

  @override
  String get gatewayWildcardHint => 'ワイルドカード * ?';

  @override
  String highlightClearColor(String label) {
    return '$labelをクリア';
  }

  @override
  String get highlightColorBlue => '青';

  @override
  String get highlightColorCyan => 'シアン';

  @override
  String get highlightColorGreen => '緑';

  @override
  String get highlightColorRed => '赤';

  @override
  String get highlightColorStrike => '取消線';

  @override
  String get highlightColorYellow => '黄';

  @override
  String get highlightDesc =>
      '優先順（赤 > 黄 > 緑 > 青 > ティール > 取消線）で一致即停止。カテゴリ間は AND、同一内は OR。手動マークは保持されます。';

  @override
  String get highlightLoadErrLock => 'ルール読込失敗のため上書き防止で保存をロックしました';

  @override
  String get highlightLoadFailSub => 'ローカルコアの動作を確認してください';

  @override
  String get highlightLoadFailTitle => 'ハイライト読込失敗';

  @override
  String get highlightSaveApplyBtn => '保存して適用';

  @override
  String get highlightSaveApplyTip => '保存して遡及適用';

  @override
  String get highlightSavedApplied => 'ルールを保存し適用しました';

  @override
  String get highlightSecContentType => '応答種別 (Content-Type)';

  @override
  String get highlightSecInterceptor => 'インターセプター';

  @override
  String get highlightSecMethod => 'メソッド (Method)';

  @override
  String get highlightSecStatus => 'ステータス (Status)';

  @override
  String get highlightTitle => '自動ハイライトルール';

  @override
  String get highlightTypeAudio => '音声';

  @override
  String get highlightTypeBinary => 'バイナリ';

  @override
  String get highlightTypeFont => 'フォント';

  @override
  String get highlightTypeForm => 'フォーム';

  @override
  String get highlightTypeImage => '画像';

  @override
  String get highlightTypeText => 'テキスト';

  @override
  String get highlightTypeVideo => '動画';

  @override
  String get historyActionCleanup => '整理';

  @override
  String get historyActionExport => '出力';

  @override
  String get historyActionImport => '取込';

  @override
  String get historyActionSnapshot => 'スナップショット';

  @override
  String get historyAutoSaveSub => '30 秒毎に自動保存 · 停止時に確定';

  @override
  String get historyAutoSaveTitle => '履歴の自動保存';

  @override
  String get historyBatchDeleteBtn => '一括削除';

  @override
  String historyBatchDeleteMsg(int count) {
    return '選択した $count 件を削除しますか？元に戻せません';
  }

  @override
  String get historyBatchDeleteTitle => '選択バッチを削除';

  @override
  String historyBatchFallback(String id) {
    return 'バッチ $id';
  }

  @override
  String get historyBatchManageTip => '一括管理';

  @override
  String get historyBatchNameLabel => 'バッチ名';

  @override
  String get historyChipErr => '4xx/エラー';

  @override
  String get historyChipHl => '強調';

  @override
  String get historyCleanExpiredForever => '無期限設定のため自動期限切れなし';

  @override
  String historyCleanExpiredSub(String label) {
    return '$labelを超えたスターなしを削除';
  }

  @override
  String get historyCleanExpiredTitle => '期限切れを今すぐ整理';

  @override
  String get historyCleanFail => '整理に失敗しました';

  @override
  String historyCleanedCount(int n) {
    return '期限切れ $n 件を削除しました';
  }

  @override
  String historyCleanupSub(int total, int star, String size) {
    return '$total 件（スター $star）· $size';
  }

  @override
  String get historyCleanupTitle => '整理とメンテナンス';

  @override
  String historyClearFail(String err) {
    return 'クリア失敗：$err';
  }

  @override
  String get historyClearSub => '既定でスター付きを保持（デスクトップ共通）';

  @override
  String historyClearedAll(int removed) {
    return '$removed 件の履歴をクリアしました';
  }

  @override
  String historyClearedKeepStar(int removed, int star) {
    return '$removed 件削除（スター $star 件保持）';
  }

  @override
  String get historyCollabNotice => '連携モード中 · 端末内履歴のみ表示しています';

  @override
  String get historyCoreStoppedNotice => 'コア未起動。キャプチャ開始後に履歴を管理できます';

  @override
  String historyCountItems(int count) {
    return '$count 件';
  }

  @override
  String get historyDeepSearchTip => '全文検索（ヘッダー/本文含む）';

  @override
  String historyDeleteBatchMsg(String title, int count) {
    return '「$title」（$count 件）を削除しますか？元に戻せません';
  }

  @override
  String get historyDeleteBatchTitle => 'バッチを削除';

  @override
  String get historyDeleteFail => '削除失敗';

  @override
  String get historyDeleteFlowMsg => 'このフローをバッチから削除しますか？';

  @override
  String get historyDeleteFlowTitle => 'フローを削除';

  @override
  String get historyDeleteFromBatch => 'バッチから削除';

  @override
  String get historyDeletedBatch => 'バッチを削除しました';

  @override
  String historyDeletedCount(int count) {
    return '$count 件削除しました';
  }

  @override
  String get historyEditRemarkTitle => 'メモを編集';

  @override
  String get historyEmptyBatchesSub => '自動保存か上のスナップショットで記録を保存できます';

  @override
  String get historyEmptyBatchesTitle => '履歴バッチがありません';

  @override
  String get historyExitSelectTip => '選択終了';

  @override
  String get historyExportArchiveTip => 'アーカイブ出力';

  @override
  String historyExportBatchNamed(String label) {
    return '「$label」を出力';
  }

  @override
  String get historyExportBatchTitle => 'バッチを出力';

  @override
  String get historyExportCurrentTip => '現在のリストを出力';

  @override
  String get historyExportFlowEmpty => '.flow 出力失敗（空またはコア未準備）';

  @override
  String get historyExportHarEmpty => 'HAR 出力失敗（空またはコア未準備）';

  @override
  String get historyExportShareFlow => '.flow を出力・共有';

  @override
  String get historyExportShareFlowSub => 'ハイライト・メモ・WS/SSE 等の全情報を保持';

  @override
  String get historyExportShareHar => 'HAR 1.2 を出力・共有';

  @override
  String get historyExportShareHarSub => 'Chrome DevTools / Charles 互換';

  @override
  String get historyExportSheetSub => '標準 HAR 1.2 と Qing .flow 形式に対応';

  @override
  String get historyFilterFlowsHint => 'URL・ホスト・状態・メモで絞込…';

  @override
  String get historyFlowRemarkLabel => 'フローメモ';

  @override
  String historyFlowSavedTo(String path) {
    return '.flow を $path に保存しました';
  }

  @override
  String get historyFlowShared => '.flow を保存して共有を開きました';

  @override
  String historyHarSavedTo(String path) {
    return 'HAR を $path に保存しました';
  }

  @override
  String get historyHarShared => 'HAR を保存して共有を開きました';

  @override
  String historyImportedSub(int count) {
    return '$count 件 · タップして閲覧';
  }

  @override
  String historyImportedTitle(String name) {
    return '取込済：$name';
  }

  @override
  String historyLoadMore(int loaded, int total) {
    return 'さらに読み込む（$loaded/$total）';
  }

  @override
  String get historyLoading => '読込中…';

  @override
  String get historyMenuDeleteBatch => 'このバッチを削除';

  @override
  String get historyMenuExportBoth => 'HAR / .flow 出力';

  @override
  String get historyMenuRename => '名前変更';

  @override
  String get historyMetricBatches => 'バッチ数';

  @override
  String get historyMetricDisk => '使用容量';

  @override
  String get historyMetricFlows => '累計フロー';

  @override
  String get historyNoFileSelected => 'ファイル未選択';

  @override
  String get historyNoFinishedFlows => '保存できる完了済みフローがありません';

  @override
  String get historyNoFlowMatchSub => 'キーワードや上のフィルタを変更してください';

  @override
  String get historyNoFlowMatchTitle => '一致するフローがありません';

  @override
  String get historyNoMatchBatchesSub => '検索語をクリアするかスター絞込を解除してください';

  @override
  String get historyNoMatchBatchesTitle => '一致するバッチがありません';

  @override
  String historyParsedFile(String name, int count) {
    return '$name を解析（$count 件）';
  }

  @override
  String get historyReadBatchFail => 'バッチ読込失敗';

  @override
  String historyReadFileFail(String err) {
    return 'ファイル読込失敗：$err';
  }

  @override
  String get historyRefreshBatchesTip => 'バッチ更新';

  @override
  String get historyRegrantStillNo => 'アクセス権限がまだ未許可です';

  @override
  String get historyRegranted => 'アクセス権限を再許可しました';

  @override
  String historyRemarkPrefix(String text) {
    return 'メモ：$text';
  }

  @override
  String get historyRenameFail => '名前変更失敗';

  @override
  String get historyRenameTitle => 'バッチ名を変更';

  @override
  String historyRenamedTo(String name) {
    return '「$name」に変更しました';
  }

  @override
  String get historyRetentionTitle => '保持期間';

  @override
  String get historySaveFlowLocal => '.flow を Download/Qing に保存';

  @override
  String get historySaveFlowLocalSub => 'デスクトップ版 Qing とロスレス互換';

  @override
  String get historySaveHarLocal => 'HAR を Download/Qing に保存';

  @override
  String get historySaveHarLocalSub => 'ダウンロードフォルダに直接保存';

  @override
  String historySaveShareFail(String err) {
    return '保存/共有失敗：$err';
  }

  @override
  String historySaveSnapshotFail(String err) {
    return '保存失敗：$err';
  }

  @override
  String historySavedSnapshot(String count) {
    return '$count 件のフローを履歴に保存しました';
  }

  @override
  String get historySearchBatchHint => '名前・種別・ID で検索…';

  @override
  String get historySearchEmptyWarn => '検索キーワードを入力してください';

  @override
  String historySearchFail(String err) {
    return '検索失敗：$err';
  }

  @override
  String get historySecLocalBatches => 'ローカル履歴バッチ';

  @override
  String get historyStarChip => 'スター';

  @override
  String get historyStarTip => 'スター固定';

  @override
  String get historyStarUpdateFail => 'スター更新失敗';

  @override
  String get historyStorageDirTap => 'タップして表示・変更';

  @override
  String historyStorageDirTitle(String loc) {
    return '保存先 · $loc';
  }

  @override
  String get historyStorageLostSub => 'カスタムフォルダにアクセスできません。設定は保持済';

  @override
  String get historyStorageLostTitle => '保存先へのアクセス権が失効';

  @override
  String get historySwitchDefaultFail => '既定フォルダへの切替に失敗しました';

  @override
  String get historyTagAuto => '自動';

  @override
  String get historyTagCapture => '停止時';

  @override
  String get historyTagSnapshot => '手動';

  @override
  String get historyTitle => '履歴';

  @override
  String get historyUnknownError => '不明なエラー';

  @override
  String get historyUnstarTip => 'スター解除';

  @override
  String get historyStorageBtnAlreadyCurrent => '現在のフォルダ';

  @override
  String get historyStorageBtnMigrateApply => '移行して適用';

  @override
  String get historyStorageBtnMigrating => '検証・移行中…';

  @override
  String get historyStorageBtnOpeningPicker => '選択画面を開いています…';

  @override
  String get historyStorageBtnPickFolder => 'フォルダを選択';

  @override
  String get historyStorageBtnSwitchNoMigrate => '切替（移行なし）';

  @override
  String get historyStorageChangeFolder => 'フォルダ変更';

  @override
  String get historyStorageClearAllBtn => 'すべて削除';

  @override
  String historyStorageClearAllMsg(int total) {
    return '全 $total 件の履歴を完全に削除しますか？元に戻せません';
  }

  @override
  String historyStorageClearKeepStarMsg(int del, int star) {
    return 'スターなし $del 件を削除し、スター付き $star 件を保持します';
  }

  @override
  String get historyStorageClearTitle => '履歴をクリア';

  @override
  String get historyStorageClearUnstarredBtn => 'スターなし削除';

  @override
  String get historyStorageConfirmSwitchBack => '戻す';

  @override
  String get historyStorageCurrentBadge => '現在';

  @override
  String historyStorageCustomAppendedSub(String raw) {
    return 'Qing サブフォルダを自動追加（元: $raw）';
  }

  @override
  String get historyStorageCustomDays => 'カスタム日数';

  @override
  String get historyStorageCustomDaysHint => '日数を入力（0 = 無期限）';

  @override
  String get historyStorageCustomNote => 'Qing サブフォルダを自動作成します（権限必須）';

  @override
  String get historyStorageCustomPickerSub => 'システムファイラーでローカルフォルダを選択';

  @override
  String get historyStorageCustomTitle => 'カスタムフォルダ';

  @override
  String get historyStorageDirAppInternalLabel => 'アプリ内部ストレージ（既定）';

  @override
  String get historyStorageDirCustom => 'カスタムフォルダ';

  @override
  String get historyStorageDirDefaultShort => '既定フォルダ';

  @override
  String get historyStorageDirExternalApp => '外部アプリ専用フォルダ';

  @override
  String get historyStorageDirInternalDefault => '内部プライベート（既定）';

  @override
  String get historyStorageDirUnusable => '選択されたフォルダを使用できません';

  @override
  String get historyStorageErrDaysRange => '日数は 0〜3650 の範囲で指定してください';

  @override
  String get historyStorageErrInvalidDays => '有効な日数（0〜3650）を入力してください';

  @override
  String get historyStorageExternalNote => '権限不要。USB / ADB 経由でアクセス可能';

  @override
  String get historyStorageInternalNote => '権限不要で最も安定。アンインストール時に削除されます';

  @override
  String historyStorageKeepDays(int days) {
    return '$days 日';
  }

  @override
  String get historyStorageKeepForever => '無期限';

  @override
  String get historyStorageKeepForeverShort => '無期限';

  @override
  String get historyStorageKeepStarredOption => 'スター付きを保持（推奨）';

  @override
  String get historyStorageMigrateDesc =>
      '本文 (bodies) と履歴 (history) を新しいフォルダへ移動します：';

  @override
  String get historyStorageMigrateFail => '移行失敗。書き込み権限を確認してください';

  @override
  String get historyStorageMigrateTitle => 'データ保存先を移行';

  @override
  String get historyStorageMigratedBackupKept => '移行済み（旧フォルダはバックアップとして保持）';

  @override
  String get historyStorageMigratedCleaned => '移行して旧データを削除しました';

  @override
  String get historyStorageMigratedPartialClean => '移行済み（一部旧ファイルは未削除）';

  @override
  String get historyStorageNewDir => '移行先';

  @override
  String get historyStorageNoAllFilesPick => '共有フォルダの選択には権限が必要です';

  @override
  String get historyStorageOldDir => '移行元';

  @override
  String historyStoragePendingMove(String size) {
    return '移行サイズ：$size';
  }

  @override
  String get historyStoragePermAllFilesBody =>
      'Android のストレージ制限により、共有フォルダへの保存には権限が必要です。\n\n許可後にフォルダ選択画面が開きます。アプリ専用領域なら権限不要です。';

  @override
  String get historyStoragePermAllFilesTitle => '「すべてのファイルへのアクセス」が必要';

  @override
  String get historyStoragePermGoGrant => '許可へ';

  @override
  String get historyStoragePermLostSub => '元の共有フォルダにアクセスできません。設定は保持されています';

  @override
  String get historyStoragePermLostTitle => 'ファイルアクセス権限が失効';

  @override
  String get historyStoragePermNotNow => '後で';

  @override
  String get historyStorageQuickPresets => 'プリセット';

  @override
  String get historyStorageRegrantBtn => '再許可へ';

  @override
  String get historyStorageRemoveOldSub =>
      '既定はオフ。旧 bodies/history のみ削除し設定や証明書は残します';

  @override
  String get historyStorageRemoveOldToggle => '移行成功後に旧フォルダを削除';

  @override
  String get historyStorageRetentionNote => '既定は 3 日間。スター付きは自動削除されません。';

  @override
  String historyStorageRetentionSet(String label) {
    return '保持期間を $label に設定しました';
  }

  @override
  String historyStorageRetentionSetRemoved(String label, int removed) {
    return '保持期間を $label に設定し、期限切れ $removed 件を削除しました';
  }

  @override
  String historyStorageRetentionSheetSub(String label) {
    return '現在：$label · 変更後すぐに期限切れを整理します';
  }

  @override
  String get historyStorageRetentionSheetTitle => '履歴保持期間';

  @override
  String get historyStorageSaveNeedCore => '保存失敗。ローカルコアの状態を確認してください';

  @override
  String historyStorageSizeDetail(String bodies, String history) {
    return '（本文 $bodies · 履歴 $history）';
  }

  @override
  String get historyStorageSizeUnknownOk => '不明（移行に影響なし）';

  @override
  String get historyStorageStartMigrate => '移行を開始';

  @override
  String get historyStorageStillNoAllFiles => '権限がまだ未許可のため共有フォルダにアクセスできません';

  @override
  String get historyStorageStorageSubDefault => 'デスクトップと同じ構成で同一ルートに保存します';

  @override
  String historyStorageStorageSubStats(String size) {
    return '使用量 $size · bodies と history を一括保存';
  }

  @override
  String get historyStorageStorageTitle => 'データ保存先';

  @override
  String get historyStorageSwitchBackFail => 'フォルダの切り替えに失敗しました';

  @override
  String historyStorageSwitchDefaultBody(String target) {
    return '共有フォルダにアクセスできません。「$target」へ切替時、既存データは元の場所に残ります。';
  }

  @override
  String get historyStorageSwitchDefaultBtn => '既定に戻す';

  @override
  String get historyStorageSwitchDefaultTitle => '既定フォルダに戻しますか？';

  @override
  String historyStorageSwitchedBackMsg(String label) {
    return '$label に戻しました（元データは保持）';
  }

  @override
  String get historyStorageUnitDay => '日';

  @override
  String kernelApiActionFailedHttp(int code) {
    return '処理失敗 (HTTP $code)';
  }

  @override
  String kernelApiExtendFailedHttp(int code) {
    return '延長失敗 (HTTP $code)';
  }

  @override
  String get kernelApiInvalidExpr => '式が無効です';

  @override
  String kernelApiParseCurlErr(String err) {
    return 'cURL 解析エラー：$err';
  }

  @override
  String get kernelApiParseCurlFailed => 'cURL の解析に失敗しました';

  @override
  String get kernelApiParseFlowFailed => '.flow の解析に失敗しました';

  @override
  String kernelApiPreviewFailedErr(String err) {
    return 'プレビュー失敗：$err';
  }

  @override
  String kernelApiPreviewFailedHttp(int code) {
    return 'プレビュー失敗 (HTTP $code)';
  }

  @override
  String kernelApiReplaceFileFailedHttp(int code) {
    return 'ファイル置換失敗 (HTTP $code)';
  }

  @override
  String get kernelApiSaveNoteFailed => 'メモの保存に失敗しました';

  @override
  String kernelApiSaveNoteFailedHttp(int code) {
    return 'メモ保存失敗 (HTTP $code)';
  }

  @override
  String kernelApiSaveTimeoutFailedHttp(int code) {
    return 'タイムアウト保存失敗 (HTTP $code)';
  }

  @override
  String kernelApiSearchErr(String err) {
    return '検索エラー：$err';
  }

  @override
  String kernelApiSearchFailedHttp(int code) {
    return '検索失敗 (HTTP $code)';
  }

  @override
  String kernelApiUndoReplaceFailedHttp(int code) {
    return '置換取り消し失敗 (HTTP $code)';
  }

  @override
  String kernelApiValidateFailedHttp(int code) {
    return '検証失敗 (HTTP $code)';
  }

  @override
  String mcpAiChangesSec(int count) {
    return 'AI による変更（$count）';
  }

  @override
  String get mcpAiIndepSec => 'AI 独立機能';

  @override
  String get mcpAiIndepSheetTitle => 'AI 独立規則と変更履歴';

  @override
  String get mcpAiIsolationSub => '選択機能は AI 由来リクエストのみに適用';

  @override
  String get mcpAiIsolationTitle => 'AI 独立ルール分離を有効化';

  @override
  String mcpAiPortClosed(int port) {
    return 'オフ（ポート $port）';
  }

  @override
  String get mcpAiPortEnable => '専用ポートを有効化';

  @override
  String get mcpAiPortEnableSub => 'このポート経由の通信は AI 由来として識別されます';

  @override
  String mcpAiPortFail(String err) {
    return '設定失敗：$err';
  }

  @override
  String mcpAiPortListening(String addr) {
    return '待受中：$addr';
  }

  @override
  String get mcpAiPortOff => 'AI ポート無効';

  @override
  String mcpAiPortOn(String addr) {
    return 'AI ポート有効：$addr';
  }

  @override
  String get mcpAiPortTitle => 'AI デバッグポート';

  @override
  String get mcpAliasLabel => '別名';

  @override
  String get mcpAllDevices => '全端末';

  @override
  String mcpAuditSec(int count) {
    return '呼出ログ（$count）';
  }

  @override
  String get mcpBatteryTip => '切断防止のため電池最適化を無効にしてください';

  @override
  String get mcpBearerOffSub => '到達可能なクライアントは認証なしで呼べます';

  @override
  String get mcpBearerOnSub => 'Bearer トークン認証が必要です';

  @override
  String get mcpBearerPlaceholder => 'Bearer トークン';

  @override
  String get mcpBearerToggleFail => 'トークン設定の更新失敗';

  @override
  String get mcpBearerToggleTitle => 'Bearer トークン必須';

  @override
  String get mcpChangePortBtn => 'ポート変更';

  @override
  String get mcpClearAiMsg => 'すべての AI 規則と履歴を消去します';

  @override
  String get mcpClearAiTitle => 'AI 設定クリア';

  @override
  String mcpClientsRunning(int count) {
    return '$count クライアント接続中';
  }

  @override
  String get mcpCollabHosted => '連携モード（デスクトップ管理）';

  @override
  String get mcpConfigBtn => '設定';

  @override
  String get mcpCopiedAdb => 'adb コマンドをコピーしました';

  @override
  String get mcpCopiedDeskEp => 'エンドポイント URL をコピーしました';

  @override
  String get mcpCopiedDeskJson => 'JSON 設定をコピーしました';

  @override
  String get mcpCopiedEp => 'URL をコピーしました';

  @override
  String get mcpCopiedJsonCfg => 'JSON 設定をコピーしました';

  @override
  String get mcpCopiedPlainToken => 'トークンをコピーしました';

  @override
  String mcpCopiedTokenNamed(String name) {
    return 'トークン $name をコピー';
  }

  @override
  String get mcpCopyAddrBtn => 'URL コピー';

  @override
  String get mcpCopyJsonBtn => 'JSON コピー';

  @override
  String get mcpCopyJsonCfgBtn => 'JSON 設定コピー';

  @override
  String get mcpCopyPlainTip => 'コピー';

  @override
  String get mcpCopyTokenBtn => 'トークンをコピー';

  @override
  String get mcpCopyUrlBtn => 'URL コピー';

  @override
  String mcpDebugSession(String id) {
    return 'デバッグセッション $id';
  }

  @override
  String get mcpDefaultPort9002 => '既定 9002';

  @override
  String mcpDeleteTokenMsg(String name) {
    return 'トークン「$name」を削除しますか？';
  }

  @override
  String get mcpDeleteTokenTitle => 'トークン削除';

  @override
  String get mcpDeskMetaMissing =>
      'デスクトップ MCP 情報を取得できません。同一 LAN で起動しているか確認してください';

  @override
  String mcpDeskSummary(String name, String state, int tools, String tok) {
    return 'デスクトップ：$name · $state · $tools ツール · $tok';
  }

  @override
  String mcpDeviceMeta(String ip, int rules) {
    return '$ip · $rules 件';
  }

  @override
  String get mcpDevicesTitle => '端末管理';

  @override
  String get mcpEditAliasTitle => '端末名を変更';

  @override
  String get mcpEndBtn => '終了';

  @override
  String mcpIndepRulesChanges(int count) {
    return '独立規則 / 復元 ($count)';
  }

  @override
  String mcpIndepRulesSec(int count) {
    return '独立規則（$count）';
  }

  @override
  String get mcpIndepRulesShort => '独立規則 / 復元';

  @override
  String get mcpLanListenOffSub => 'オフ時はローカル / adb forward のみ許可';

  @override
  String mcpLanListenOnSub(int port) {
    return 'ポート $port 公開中（プライベート網 /mcp）';
  }

  @override
  String get mcpLanListenTitle => 'LAN MCP 待受';

  @override
  String get mcpLanOff => 'LAN MCP 無効';

  @override
  String get mcpLanOnNeedToken => 'LAN MCP を有効化しました。先にトークンを作成してください';

  @override
  String mcpLanOnPort(int port) {
    return 'LAN MCP 有効（ポート $port）';
  }

  @override
  String mcpLanPortDisplay(int port) {
    return 'LAN ポート：$port';
  }

  @override
  String get mcpLoadFailTitle => 'MCP 状態読込失敗';

  @override
  String mcpManageDevicesCount(int count) {
    return '端末管理 ($count)';
  }

  @override
  String get mcpNewBtn => '新規';

  @override
  String get mcpNewTokenTitle => 'MCP トークン作成';

  @override
  String get mcpNoAudit => '呼出履歴なし';

  @override
  String get mcpNoChanges => '変更履歴なし';

  @override
  String get mcpNoDevices => '端末が見つかりません';

  @override
  String get mcpNoIndepRules => 'AI 規則なし';

  @override
  String get mcpNoTokensHint => 'トークンなし。LAN 公開時は作成を推奨します';

  @override
  String get mcpNoTools => '（ツールなし）';

  @override
  String get mcpPortHintDefault => '既定 19002（ローカル API と分離）';

  @override
  String get mcpPortLabel => '待受ポート (1–65535)';

  @override
  String mcpPortSavedLater(int port) {
    return 'ポート $port を保存しました';
  }

  @override
  String mcpPortSwitched(int port) {
    return 'ポートを $port に切り替えました';
  }

  @override
  String get mcpReadTokenFail => 'トークン読込失敗';

  @override
  String get mcpReady => '準備完了';

  @override
  String get mcpRestoreBtn => '復元';

  @override
  String mcpRestoreFail(String err) {
    return '復元失敗：$err';
  }

  @override
  String get mcpSegLan => 'LAN';

  @override
  String get mcpSegLocal => 'ローカル';

  @override
  String get mcpServiceReadyIdle => 'MCP 準備完了（接続なし）';

  @override
  String get mcpSetPortTitle => 'LAN MCP ポート設定';

  @override
  String get mcpTitle => 'MCP サーバー';

  @override
  String get mcpToggleLanFail => 'LAN MCP 切替失敗';

  @override
  String get mcpTokenCopyNowHint => '今すぐコピーして保存してください（Keystore 暗号化済）:';

  @override
  String get mcpTokenCreatedTitle => 'トークン作成完了';

  @override
  String mcpTokenMeta(String masked, int count, String unused) {
    return '$masked · 呼出 $count 回$unused';
  }

  @override
  String get mcpTokenNameHint => '例: Cursor / Claude Code';

  @override
  String get mcpTokenNameLabel => 'トークン名';

  @override
  String get mcpTokenNoUse => ' · 未使用';

  @override
  String get mcpTokenOff => 'トークン無';

  @override
  String get mcpTokenOn => 'トークン有';

  @override
  String get mcpTokensSecTitle => 'アクセストークン（Keystore）';

  @override
  String mcpToolsSec(int count) {
    return '利用可能ツール（$count）';
  }

  @override
  String get mcpUnavailable => '利用不可';

  @override
  String get nativeAndroidDevice => 'Android 端末';

  @override
  String get nativeBuildDebug => 'デバッグビルド';

  @override
  String get nativeSigDebug => 'デバッグ署名';

  @override
  String get nativeSigRelease => 'リリース署名';

  @override
  String get nativeUnknownCert => '不明な証明書';

  @override
  String get navCapture => 'キャプチャ';

  @override
  String get navCert => '証明書';

  @override
  String get navCollab => '連携';

  @override
  String get navSettings => '設定';

  @override
  String get navTools => 'ツール';

  @override
  String get networkSettingsBlockQuic => 'QUIC をブロック (UDP 443)';

  @override
  String get networkSettingsBlockQuicSub =>
      'アプリを TCP HTTPS/H2 にフォールバックさせ捕捉率を向上します';

  @override
  String get networkSettingsCustomDnsHint => '例: 223.5.5.5（空欄でシステム）';

  @override
  String get networkSettingsCustomDnsLabel => 'カスタム DNS アドレス';

  @override
  String get networkSettingsDnsAli => 'AliDNS 223.5.5.5';

  @override
  String get networkSettingsDnsTencent => 'DNSPod 119.29.29.29';

  @override
  String get networkSettingsErrInvalidDns => '有効な IPv4 / IPv6 アドレスを入力してください';

  @override
  String get networkSettingsErrInvalidDnsSnack =>
      'DNS 形式が無効です。有効な IPv4/IPv6 を入力してください';

  @override
  String get networkSettingsHintFooter =>
      'ヒント：空欄保存でデフォルト DNS に戻ります。次回 VPN 起動時に反映されます。';

  @override
  String get networkSettingsQuickSelectDns => 'よく使う DNS';

  @override
  String networkSettingsSavedCustomDns(String dns) {
    return 'DNS 設定を保存しました：$dns';
  }

  @override
  String get networkSettingsSavedSystemDns => 'システム DNS に切り替えました';

  @override
  String get networkSettingsSecQuic => 'QUIC と転送制御';

  @override
  String get networkSettingsSecUpstreamDns => '上流 DNS サーバー';

  @override
  String get networkSettingsTitle => 'ネットワークと DNS';

  @override
  String get permissionsBatterySubManual => '手動確認済み（一部 ROM は標準状態に反映されません）';

  @override
  String get permissionsBatterySubMissing =>
      'Doze 除外未登録。端末側で制限なし設定済みなら「有効」をタップ';

  @override
  String get permissionsBatterySubRestricted =>
      'バックグラウンド制限中です。制限を解除して除外に追加してください';

  @override
  String get permissionsBatterySubWhitelist => '電池最適化の対象外 · バックグラウンドで安定動作';

  @override
  String get permissionsBatteryTitle => '電池最適化を無視';

  @override
  String get permissionsConfirmed => '確認済み';

  @override
  String get permissionsGoSettings => '設定を開く';

  @override
  String get permissionsNotifEnableBtn => '通知を許可';

  @override
  String get permissionsNotifSubOff => '通知未許可のためブレークポイントや切断通知が抑制されます';

  @override
  String get permissionsNotifSubOn => '常駐通知・ブレークポイント操作・切断通知が有効です';

  @override
  String get permissionsNotifTitle => '状態とブレークポイント通知';

  @override
  String get permissionsOverlayNeedGrant => '先にシステム設定でオーバーレイ権限を有効にしてください';

  @override
  String get permissionsOverlaySubGranted => '許可済み · 必要に応じてオン';

  @override
  String get permissionsOverlaySubNeed => 'オン時に「他のアプリの上に表示」権限を要求します';

  @override
  String get permissionsOverlaySubRunning => '動作中 · 件数表示、展開プレビュー、ブレークポイント通知';

  @override
  String get permissionsOverlayTitle => 'フローティングウィンドウ';

  @override
  String get permissionsRestoreReminder => '通知を復元';

  @override
  String get permissionsSecBg => 'バックグラウンドと通知';

  @override
  String get permissionsSecShortcuts => 'クイックコントロール';

  @override
  String get permissionsTileAddBtn => 'クイック設定タイルに追加';

  @override
  String get permissionsTileDesc => '通知バーからワンタップで開閉できます。長押しでアプリを開きます。';

  @override
  String get permissionsTileManualFallback =>
      'クイック設定を編集して「Qing キャプチャ」を追加してください';

  @override
  String get permissionsTileReqSent => '追加ダイアログを表示しました（出ない場合は手動で追加してください）';

  @override
  String get permissionsTileTitle => 'クイック設定タイル';

  @override
  String get permissionsTitle => 'ショートカットと権限';

  @override
  String get qrHint => 'PC 版 qing の「証明書 / QR」ダイアログをスキャンしてください';

  @override
  String get qrTitle => 'デスクトップ QR コードをスキャン';

  @override
  String get rewriteActSetOverwrite => '設定（追加/上書）';

  @override
  String get rewriteAddFormField => 'フォーム追加';

  @override
  String get rewriteAddJsonField => 'JSON 追加';

  @override
  String get rewriteAddRuleBtn => '追加';

  @override
  String rewriteAddScopeItem(String scope) {
    return '$scopeを追加';
  }

  @override
  String rewriteAddSideHeader(String side) {
    return '$sideヘッダー追加';
  }

  @override
  String get rewriteAddTextReplace => 'テキスト置換追加';

  @override
  String get rewriteAllStatusCodes => '全コード';

  @override
  String get rewriteAlreadyBottom => '既に末尾です';

  @override
  String get rewriteAlreadyTop => '既に先頭です';

  @override
  String get rewriteBatchDeleteMenu => '一括削除';

  @override
  String get rewriteBatchDisable => '一括無効化';

  @override
  String get rewriteBatchEnable => '一括有効化';

  @override
  String get rewriteBatchExportMenu => '選択を出力 (.config)';

  @override
  String get rewriteBatchMoveMenu => 'フォルダ移動…';

  @override
  String get rewriteBodyModeDyn => '動的';

  @override
  String get rewriteBodyModeEmpty => '空';

  @override
  String get rewriteBodyModeFile => 'ファイル';

  @override
  String get rewriteBodyModeText => 'テキスト';

  @override
  String get rewriteClipNoHeaders => '有効なヘッダーが見つかりません';

  @override
  String get rewriteCollabUploadTip => '連携モード時はデスクトップへ自動アップロードされます';

  @override
  String rewriteCopiedHeaders(int count) {
    return '$count 件コピーしました';
  }

  @override
  String get rewriteCreateMissingShort => '存在しない場合に追加';

  @override
  String rewriteDefaultNamePrefix(String target) {
    return 'リライト $target';
  }

  @override
  String rewriteDeleteFolderEmpty(String name) {
    return '空フォルダ「$name」を削除しますか？';
  }

  @override
  String rewriteDeleteFolderNonEmpty(String name, int count) {
    return '「$name」と中の $count 件を削除しますか？';
  }

  @override
  String get rewriteDeleteFolderTitle => 'フォルダ削除';

  @override
  String rewriteDeleteManyMsg(int count) {
    return '選択した $count 件を完全に削除しますか？';
  }

  @override
  String rewriteDeleteOneMsg(String name) {
    return '「$name」を完全に削除しますか？';
  }

  @override
  String get rewriteDeleteOpTip => '操作を削除';

  @override
  String get rewriteDeleteTitle => 'リライト削除';

  @override
  String rewriteDeletedCount(int count) {
    return '$count 件削除しました';
  }

  @override
  String get rewriteDupRowTip => '行を複製';

  @override
  String get rewriteDynReqTplLabel => '動的リクエスト JSON';

  @override
  String get rewriteDynRespTplLabel => '動的レスポンス JSON';

  @override
  String get rewriteDynSideReq => '動的リクエスト';

  @override
  String get rewriteDynSideResp => '動的レスポンス';

  @override
  String get rewriteDynTplHint => '有効な JSON テンプレート（| list 対応）';

  @override
  String get rewriteDynVarsSupported =>
      '対応変数：req.data.*、req.json.*、req.form.*、req.query.*、req.headers.*、req.method、req.path、req.url、req.body';

  @override
  String get rewriteEditorEditTitle => 'リライト編集';

  @override
  String get rewriteEditorNameHint => '例: ユーザー情報モック';

  @override
  String get rewriteEditorNewTitle => 'リライト新規作成';

  @override
  String get rewriteEditorTypeLabel => '種別';

  @override
  String rewriteEmptyBodyWarn(String side) {
    return '一致時は$side本文を空（0 バイト）にします';
  }

  @override
  String rewriteEmptyHeadersWarn(String side) {
    return '空のまま保存すると全$sideヘッダーを削除します';
  }

  @override
  String get rewriteEmptySub => 'リライトルールがありません。\n5 種類の置換/転送/編集と .config 入出力に対応';

  @override
  String rewriteEnableModScope(String scope) {
    return '$scopeの変更を有効化';
  }

  @override
  String rewriteEnableReplaceBody(String side) {
    return '$side本文の置換を有効化';
  }

  @override
  String rewriteEnableReplaceHeaders(String side) {
    return '$sideヘッダー置換（空で全削除）';
  }

  @override
  String rewriteEnableReplaceLine(String side) {
    return '$side行の置換を有効化';
  }

  @override
  String get rewriteErrAddOneMod => '有効なタブに 1 つ以上の有効な変更ルールを追加してください';

  @override
  String get rewriteErrCheckMods => '変更操作項目を確認してください';

  @override
  String rewriteErrDynTplEmpty(String side) {
    return '$sideテンプレートを入力してください';
  }

  @override
  String rewriteErrDynTplJson(String side) {
    return '$sideテンプレートが有効な JSON ではありません（req.xxx 等のプレースホルダ除く）';
  }

  @override
  String rewriteErrEnableOnePart(String side) {
    return '$side行・$sideヘッダー・$side本文のいずれかを有効化';
  }

  @override
  String get rewriteErrEnableOneReq =>
      'クエリ / リクエストヘッダー / 本文のいずれか 1 つ以上を有効にしてください';

  @override
  String get rewriteErrEnableOneResp => 'レスポンスヘッダー / 本文のいずれか 1 つ以上を有効にしてください';

  @override
  String get rewriteErrEnterBodyFind => '本文置換の「検索」内容を入力してください';

  @override
  String get rewriteErrEnterFormField => 'フォームフィールド名を入力してください';

  @override
  String rewriteErrEnterFormMatch(String key) {
    return 'フォーム項目「$key」の置換対象を入力してください';
  }

  @override
  String rewriteErrEnterInnerJsonPath(String field) {
    return 'フォーム項目「$field」内の JSON パスを入力してください';
  }

  @override
  String get rewriteErrEnterJsonPath => 'JSON パスを入力してください（例: data.user.isVip）';

  @override
  String rewriteErrEnterMatch(String side) {
    return '$sideの「一致」内容を入力してください';
  }

  @override
  String get rewriteErrEnterOuterFormField =>
      '外側のフォームフィールド名を入力してください（例: data / payload）';

  @override
  String get rewriteErrEnterReplaceHeader => '部分置換するヘッダー名を入力してください';

  @override
  String rewriteErrEnterScopeName(String side) {
    return '$side名を入力してください';
  }

  @override
  String rewriteErrFormJsonNum(String field, String key) {
    return 'フォーム[$field] JSON パス「$key」の数値が無効です';
  }

  @override
  String rewriteErrFormJsonSyntax(String field, String key) {
    return 'フォーム[$field] JSON パス「$key」の構文が無効です';
  }

  @override
  String get rewriteErrInvalidJsonFile => 'ファイルが有効な JSON ではありません';

  @override
  String rewriteErrJsonPathNum(String key) {
    return 'JSON パス「$key」の数値が無効です';
  }

  @override
  String rewriteErrJsonPathSyntax(String key) {
    return 'JSON パス「$key」の JSON 構文が無効です';
  }

  @override
  String get rewriteErrNeedFilePath => 'ファイルパスを指定してください';

  @override
  String get rewriteErrNeedFilterOrStd => 'フィルタ式を入力するか標準 URL にしてください';

  @override
  String get rewriteErrNeedRedirectTo => 'リダイレクト先 URL を入力してください';

  @override
  String get rewriteErrNeedUrlRule => 'URL パターンを入力してください';

  @override
  String get rewriteErrNoRulesInFile => 'ファイルにリライトルールがありません';

  @override
  String get rewriteErrStatusRange => 'ステータスは 100〜599 の整数にしてください';

  @override
  String rewriteExportedCountName(int count, String name) {
    return '$count 件出力（$name）';
  }

  @override
  String get rewriteFallbackRuleName => '規則';

  @override
  String get rewriteFileUploadFail => 'アップロード失敗';

  @override
  String rewriteFileUploaded(String name, String size) {
    return 'コアへアップロード済（$name · $size B）';
  }

  @override
  String get rewriteFilterHint =>
      '例：host == \"api.example.com\" && method == \"POST\"';

  @override
  String rewriteFilterSummary(String filter) {
    return 'フィルタ: $filter';
  }

  @override
  String get rewriteFindRegexMultiline => '検索 / 正規表現（複数行）';

  @override
  String get rewriteFolderEmpty => 'このフォルダは空です';

  @override
  String get rewriteFolderExists => '同名のフォルダが既にあります';

  @override
  String rewriteFolderToggled(String state, String folder, int count) {
    return '「$folder」内の $count 件を$state';
  }

  @override
  String get rewriteFoldersTitle => 'リライトフォルダ';

  @override
  String get rewriteFormDelCond => '条件値（空＝無条件削除）';

  @override
  String get rewriteFormFieldUrlEnc => 'フォーム項目名（urlencoded）';

  @override
  String get rewriteFormSetHint => '値（他項目のバイト列を保持）';

  @override
  String get rewriteHeaderEx => 'ヘッダー名（例: Authorization）';

  @override
  String get rewriteHeaderName => 'ヘッダー名';

  @override
  String get rewriteHeaderValue => 'ヘッダー値';

  @override
  String rewriteImportedCount(int count) {
    return '$count 件取込';
  }

  @override
  String get rewriteJsonPathDelHint => '削除する JSON パス';

  @override
  String get rewriteJsonPathHintFull => 'JSON パス（例: data.user.isVip）';

  @override
  String get rewriteKeep => '維持';

  @override
  String get rewriteLegacyBody => '本文 Body';

  @override
  String get rewriteLegacyFindOverwrite => '検索（空＝全文上書き）';

  @override
  String get rewriteLegacyHeader => 'ヘッダー Header';

  @override
  String get rewriteLegacyRedirect => 'リダイレクト URL';

  @override
  String get rewriteLegacyRemoveHeader => 'ヘッダー削除';

  @override
  String get rewriteLegacyReplaceWith => '置換後';

  @override
  String get rewriteLegacySetOverwrite => '設定/上書';

  @override
  String get rewriteLegacySingleTarget => '旧形式';

  @override
  String get rewriteLegacyStatus => 'ステータス Status';

  @override
  String get rewriteLegacyTargetStatus => 'ステータスコード';

  @override
  String get rewriteLegacyTargetUrl => '対象 URL';

  @override
  String rewriteLoadErrEx(String err) {
    return '読込エラー：$err';
  }

  @override
  String get rewriteLoadErrLock => '読込失敗のため上書き防止でロックしました';

  @override
  String get rewriteLoadFailTitle => '読込失敗';

  @override
  String get rewriteLocalFileLabel => 'ローカルファイルパス（自動入力）';

  @override
  String get rewriteMasterOff => 'リライト無効';

  @override
  String get rewriteMasterOffBanner => '総スイッチオフ中（編集・切替は可能）';

  @override
  String get rewriteMasterOn => 'リライト有効';

  @override
  String get rewriteMatchAdvBtn => 'フィルタ式';

  @override
  String get rewriteMatchCondLabel => '一致条件';

  @override
  String get rewriteMatchStdBtn => '標準';

  @override
  String get rewriteMatchTextRegex => '一致テキスト / 正規表現';

  @override
  String get rewriteMenuBatchSelect => '一括管理';

  @override
  String get rewriteMenuExportAll => '全出力 (.config)';

  @override
  String get rewriteMenuExportOne => 'この規則を出力 (.config)';

  @override
  String get rewriteMenuImport => '取込 (.config)';

  @override
  String get rewriteMenuReload => '再読込';

  @override
  String rewriteModBodyReplace(String pat, String rep, String flags) {
    return '本文置換 $pat -> $rep$flags';
  }

  @override
  String rewriteModFormJsonRemove(String field, String key) {
    return 'フォーム[$field] JSON $key 削除';
  }

  @override
  String rewriteModFormJsonSet(String field, String key, String val) {
    return 'フォーム[$field] JSON $key = $val';
  }

  @override
  String rewriteModFormRemove(String key, String suffix) {
    return 'フォーム削除 $key$suffix';
  }

  @override
  String rewriteModFormReplace(
    String key,
    String pat,
    String rep,
    String flags,
  ) {
    return 'フォーム置換 $key: $pat -> $rep$flags';
  }

  @override
  String rewriteModFormSet(String key, String val) {
    return 'フォーム $key = $val';
  }

  @override
  String get rewriteModHelperBtn => '編集ヘルパー';

  @override
  String rewriteModJsonRemove(String key) {
    return 'JSON 削除 $key';
  }

  @override
  String rewriteModRemoveHeader(String key, String suffix) {
    return 'ヘッダー削除 $key$suffix';
  }

  @override
  String rewriteModRemoveParam(String key, String suffix) {
    return 'クエリ削除 $key$suffix';
  }

  @override
  String rewriteModReplaceHeader(
    String key,
    String pat,
    String rep,
    String flags,
  ) {
    return 'ヘッダー置換 $key: $pat -> $rep$flags';
  }

  @override
  String rewriteModReplaceParam(
    String prefix,
    String pat,
    String rep,
    String flags,
  ) {
    return 'クエリ置換 $prefix$pat -> $rep$flags';
  }

  @override
  String get rewriteModScopeDisabledHint => '無効です。スイッチをオンにするかヘルパーをご利用ください';

  @override
  String rewriteModSetHeader(String key, String val) {
    return 'ヘッダー設定 $key: $val';
  }

  @override
  String rewriteModSetParam(String key, String val) {
    return 'クエリ設定 $key=$val';
  }

  @override
  String get rewriteMoveDownTip => '下へ移動';

  @override
  String get rewriteMovedBackRoot => 'ルートへ移動しました';

  @override
  String get rewriteNewMethod => '新メソッド';

  @override
  String get rewriteNewPath => '新パス（空欄で維持）';

  @override
  String get rewriteNewRuleBtn => '新規ルール';

  @override
  String get rewriteNoFoldersHint => 'フォルダがありません。上で作成して整理できます';

  @override
  String get rewriteNoHeadersToCopy => 'コピー対象のヘッダーなし';

  @override
  String rewriteNoMatchQuery(String query) {
    return '「$query」に一致する規則がありません';
  }

  @override
  String rewriteNoModItemsHint(String scope) {
    return '$scopeの変更項目はありません';
  }

  @override
  String get rewriteNotLoadedCancelled => '未読込のため保存を中止しました';

  @override
  String get rewriteNotLoadedRefresh => '未読込です。更新してから再試行してください';

  @override
  String get rewriteNumHint => '数値（例: 100 / 9.9）';

  @override
  String get rewriteOuterFormHintFull => '外側フォーム項目名（例: data / payload）';

  @override
  String get rewriteParamAllOpt => 'パラメータ名（空＝全体）';

  @override
  String get rewriteParamEx => 'パラメータ名（例: env）';

  @override
  String rewritePartBody(String side) {
    return '$side本文';
  }

  @override
  String rewritePartHeaders(String side) {
    return '$sideヘッダー';
  }

  @override
  String rewritePartLine(String side) {
    return '$side行';
  }

  @override
  String get rewritePaste => '貼付';

  @override
  String rewritePastedHeaders(int count) {
    return '$count 件貼付しました';
  }

  @override
  String get rewritePickFileBtn => '選択';

  @override
  String get rewritePickHttpStatus => 'HTTP ステータス選択';

  @override
  String get rewritePreserveHost => '元の Host ヘッダーを保持 (preserveHost)';

  @override
  String get rewriteRedirectExLabel => '除外 URL（任意、* 対応）';

  @override
  String get rewriteRedirectToLabel => 'リダイレクト先 URL（/* でサブパス結合）';

  @override
  String get rewriteRenameTitle => '規則名変更';

  @override
  String get rewriteReplaceEmptyDel => '置換後（空＝削除、\$1/\$0 可）';

  @override
  String get rewriteRespStatusRange => 'ステータス (100〜599)';

  @override
  String get rewriteRuleAdded => '規則を追加しました';

  @override
  String get rewriteRuleSaved => '規則を保存しました';

  @override
  String get rewriteSaveCfgFail => '設定保存失敗';

  @override
  String get rewriteSaveMasterFail => '総スイッチ保存失敗';

  @override
  String get rewriteSaveRuleBtn => '保存';

  @override
  String rewriteSaveRuleErr(String err) {
    return '保存失敗：$err';
  }

  @override
  String get rewriteScopeHeader => 'ヘッダー';

  @override
  String get rewriteScopeQuery => 'パラメータ';

  @override
  String get rewriteSearchHint => '名前・URL・式・フォルダで検索…';

  @override
  String get rewriteSelectAllCurrent => 'すべて選択';

  @override
  String rewriteSideBodyContentLabel(String side) {
    return '$side本文（空欄で$sideクリア）';
  }

  @override
  String get rewriteSideReq => 'リクエスト';

  @override
  String get rewriteSideResp => 'レスポンス';

  @override
  String get rewriteSumClearReqBody => 'リクエスト本文を空にする';

  @override
  String get rewriteSumClearRespBody => 'レスポンス本文を空にする';

  @override
  String get rewriteSumDynReqTpl => '動的リクエストテンプレート';

  @override
  String get rewriteSumDynRespTpl => '動的レスポンステンプレート';

  @override
  String get rewriteSumEmptyBody => '空の本文';

  @override
  String get rewriteSumEmptyRespBody => '空のレスポンス本文';

  @override
  String rewriteSumExclude(String val) {
    return ' (除外 $val)';
  }

  @override
  String get rewriteSumFileBody => 'ファイル本文';

  @override
  String rewriteSumLegacyHeader(
    String side,
    String op,
    String name,
    String rest,
  ) {
    return '$sideヘッダー $op $name$rest';
  }

  @override
  String rewriteSumLegacyOverwriteBody(String side) {
    return '$side本文を上書き';
  }

  @override
  String rewriteSumLegacyReplaceBody(String side, String match, String rep) {
    return '$side本文置換 \"$match\" → \"$rep\"';
  }

  @override
  String rewriteSumLegacyStatus(String val) {
    return 'ステータスコード → $val';
  }

  @override
  String rewriteSumLegacyUrl(String val) {
    return 'リクエスト URL → $val';
  }

  @override
  String get rewriteSumLocalFile => 'ローカルファイル';

  @override
  String rewriteSumModCount(String label, int count, String preview) {
    return '$label · $count 件 · $preview';
  }

  @override
  String rewriteSumModEmpty(String label) {
    return '$label · 有効な操作なし';
  }

  @override
  String get rewriteSumNoEnabledParts => '有効項目なし';

  @override
  String get rewriteSumPreserveHost => ' · Host 保持';

  @override
  String rewriteSumRedirect(String to, String ph, String ex) {
    return 'リダイレクト → $to$ph$ex';
  }

  @override
  String rewriteSumReplaceReqWrap(String parts) {
    return 'リクエスト置換($parts)';
  }

  @override
  String rewriteSumReplaceRespWrap(String parts) {
    return 'レスポンス置換($parts)';
  }

  @override
  String rewriteSumReqBodyChars(int count) {
    return 'リクエスト本文 $count 文字';
  }

  @override
  String get rewriteSumReqHeadersClear => 'リクエストヘッダー消去';

  @override
  String rewriteSumReqHeadersCnt(int count) {
    return 'リクエストヘッダー $count 件';
  }

  @override
  String rewriteSumReqLine(String val) {
    return 'リクエスト行 $val';
  }

  @override
  String rewriteSumRespBodyChars(int count) {
    return 'レスポンス本文 $count 文字';
  }

  @override
  String get rewriteSumRespHeadersClear => 'レスポンスヘッダー消去';

  @override
  String rewriteSumRespHeadersCnt(int count) {
    return 'レスポンスヘッダー $count 件';
  }

  @override
  String rewriteSumStatus(String val) {
    return 'ステータス $val';
  }

  @override
  String get rewriteTargetFormReq => '対象フォーム項目名（必須）';

  @override
  String get rewriteTargetStrHint => '文字列値';

  @override
  String get rewriteTitle => 'リライトルール';

  @override
  String rewriteToggledCount(String state, int count) {
    return '$count 件を$stateにしました';
  }

  @override
  String get rewriteTypeLegacyReq => 'リクエスト(旧)';

  @override
  String get rewriteTypeLegacyResp => 'レスポンス(旧)';

  @override
  String get rewriteTypeModifyReq => 'リクエスト編集';

  @override
  String get rewriteTypeModifyResp => 'レスポンス編集';

  @override
  String get rewriteTypeRedirect => 'リダイレクト';

  @override
  String get rewriteTypeReplaceReq => 'リクエスト置換';

  @override
  String get rewriteTypeReplaceResp => 'レスポンス置換';

  @override
  String get rewriteUrlMatchExpr => 'URL / ホスト一致式';

  @override
  String get rewriteUrlQueryParams => 'Query パラメータ';

  @override
  String get rewriteValidJsonHint => '有効な JSON（例: a: 1）';

  @override
  String get rewriteVarHelperBtn => '変数ヘルパー';

  @override
  String get rewriteWildcardHelp => 'ワイルドカード有効 (* 任意, ? 1文字)';

  @override
  String get rewriteDynamicAssistAppendBodyBtn => '本文に追加';

  @override
  String rewriteDynamicAssistAppendedBody(String expr) {
    return '$expr を本文に追加しました';
  }

  @override
  String get rewriteDynamicAssistAuto => '自動';

  @override
  String get rewriteDynamicAssistFilterRecentHint => 'URL / メソッドで絞込…';

  @override
  String rewriteDynamicAssistLiveVal(String val) {
    return 'リアルタイム値：$val';
  }

  @override
  String get rewriteDynamicAssistLookupHint => 'ID・値・キー名を入力…';

  @override
  String get rewriteDynamicAssistLookupLabel => '値・キー名で変数を逆引き';

  @override
  String get rewriteDynamicAssistMatchContainsKey => 'キーを含む';

  @override
  String get rewriteDynamicAssistMatchContainsValue => '値を含む';

  @override
  String get rewriteDynamicAssistMatchExactKey => 'キー完全一致';

  @override
  String get rewriteDynamicAssistMatchExactValue => '値完全一致';

  @override
  String get rewriteDynamicAssistMatchListItem => 'リスト項目';

  @override
  String get rewriteDynamicAssistMatchRule => '一致';

  @override
  String rewriteDynamicAssistMatchesSec(int count) {
    return '一致項目（$count 件、タップで選択）';
  }

  @override
  String get rewriteDynamicAssistNeedTargetVal => '置換対象の値を入力するか値付き項目を選んでください';

  @override
  String get rewriteDynamicAssistNoRecentFlows =>
      '最近のフローがありません。通信するかサンプル貼付をお試しください';

  @override
  String get rewriteDynamicAssistOutputList => '配列出力 | list';

  @override
  String get rewriteDynamicAssistPasteLabel =>
      '生リクエストを貼付（HTTP / JSON / Form / Query / Header）';

  @override
  String get rewriteDynamicAssistPasteSample => 'サンプル貼付';

  @override
  String get rewriteDynamicAssistPreviewFail => 'テンプレート試算失敗';

  @override
  String get rewriteDynamicAssistPreviewOk => '試算成功（コアレンダリング）';

  @override
  String get rewriteDynamicAssistRecentCaptures => '最近のフロー';

  @override
  String get rewriteDynamicAssistRefreshFlowsTip => '一覧を更新';

  @override
  String get rewriteDynamicAssistRetryPreview => '再試算';

  @override
  String get rewriteDynamicAssistSmartReplaceBtn => '本文値を置換';

  @override
  String rewriteDynamicAssistSmartReplaced(int count) {
    return '本文内の $count 箇所を置換しました';
  }

  @override
  String get rewriteDynamicAssistSub => 'サンプル解析・変数逆引き・リアルタイム試算';

  @override
  String rewriteDynamicAssistTargetNotFound(String target) {
    return '本文に「$target」が見つかりません。追加かコピーをご利用ください';
  }

  @override
  String get rewriteDynamicAssistTitleReq => '動的リクエスト・変数ヘルパー';

  @override
  String get rewriteDynamicAssistTitleResp => '動的レスポンス・変数ヘルパー';

  @override
  String rewriteDynamicAssistVarsTreeSec(int count) {
    return '変数ツリー（全 $count 件）';
  }

  @override
  String get rewriteModifyAssistActFormJsonRemove => 'フォーム内 JSON 削除';

  @override
  String get rewriteModifyAssistActFormJsonSet => 'フォーム内 JSON 設定';

  @override
  String get rewriteModifyAssistActFormRemove => 'フォーム削除';

  @override
  String get rewriteModifyAssistActFormReplace => 'フォーム値置換';

  @override
  String get rewriteModifyAssistActFormSet => 'フォーム設定';

  @override
  String get rewriteModifyAssistActJsonRemove => 'JSON 削除';

  @override
  String get rewriteModifyAssistActJsonSet => 'JSON 値設定';

  @override
  String get rewriteModifyAssistActRemove => '削除';

  @override
  String get rewriteModifyAssistActReplace => '部分置換';

  @override
  String get rewriteModifyAssistActSet => '設定';

  @override
  String get rewriteModifyAssistActTextReplace => 'テキスト/正規表現置換';

  @override
  String get rewriteModifyAssistAddAndPreview => '追加して試算';

  @override
  String rewriteModifyAssistAddedToRule(String summary) {
    return '規則に追加しました：$summary';
  }

  @override
  String get rewriteModifyAssistAfterBody => '変更後本文';

  @override
  String rewriteModifyAssistAfterFormFields(int count) {
    return '変更後フォーム ($count)';
  }

  @override
  String get rewriteModifyAssistAfterHeaders => '変更後ヘッダー';

  @override
  String rewriteModifyAssistApplyAllArray(String path) {
    return '配列の全要素に適用 ($path)';
  }

  @override
  String get rewriteModifyAssistCreateMissing => '存在しない場合に追加 (createMissing)';

  @override
  String get rewriteModifyAssistEmptyBody => '（本文なし）';

  @override
  String get rewriteModifyAssistEmptyFormFields => '一致するフォーム項目なし';

  @override
  String rewriteModifyAssistEmptyScopeItems(String scope) {
    return '選択できる$scopeがありません';
  }

  @override
  String rewriteModifyAssistExistingCount(int count) {
    return '現在 $count 件';
  }

  @override
  String get rewriteModifyAssistFilterFieldHint => '名前・パス・値で絞込…';

  @override
  String get rewriteModifyAssistLblAction => '操作';

  @override
  String get rewriteModifyAssistLblFindRegex => '検索 / 正規表現';

  @override
  String get rewriteModifyAssistLblFormField => 'フォーム項目名';

  @override
  String get rewriteModifyAssistLblFormFieldReq => 'フォーム項目名（必須）';

  @override
  String get rewriteModifyAssistLblFormJsonPath =>
      'フォーム内 JSON パス（例: user.isVip）';

  @override
  String get rewriteModifyAssistLblHeaderName => 'ヘッダー名';

  @override
  String get rewriteModifyAssistLblHeaderReq => 'ヘッダー名（必須）';

  @override
  String get rewriteModifyAssistLblJsonPath => 'JSON パス（例: data.user.isVip）';

  @override
  String get rewriteModifyAssistLblNullFixed => 'null 固定';

  @override
  String get rewriteModifyAssistLblOuterForm => '外側フォーム項目名（例: data / payload）';

  @override
  String get rewriteModifyAssistLblParamName => 'パラメータ名';

  @override
  String get rewriteModifyAssistLblParamOpt => 'パラメータ名（空欄=全体）';

  @override
  String get rewriteModifyAssistLblRemoveCond => '条件値（空欄＝無条件削除）';

  @override
  String get rewriteModifyAssistLblReplaceWith => '置換後（\$1 / \$0 可）';

  @override
  String get rewriteModifyAssistLblScope => '対象';

  @override
  String get rewriteModifyAssistLblSetValHint => '値（上書きまたは追加）';

  @override
  String get rewriteModifyAssistLblTargetVal => '値';

  @override
  String get rewriteModifyAssistLblValueType => '型';

  @override
  String get rewriteModifyAssistNeedFieldOrPath => '項目名または JSON パスを入力してください';

  @override
  String get rewriteModifyAssistNeedOuterForm => '外側のフォーム項目名を入力してください';

  @override
  String get rewriteModifyAssistNeedSearchText => '検索するテキストまたは正規表現を入力してください';

  @override
  String get rewriteModifyAssistNoRecentFlows => '最近のフローがありません。サンプル貼付をご利用ください';

  @override
  String get rewriteModifyAssistPasteReqLabel =>
      'リクエスト貼付（HTTP / JSON / Query / Headers）';

  @override
  String get rewriteModifyAssistPasteRespLabel =>
      'レスポンス貼付（HTTP / JSON / Headers / Text）';

  @override
  String rewriteModifyAssistPreviewErrItem(String summary, String err) {
    return '$summary — エラー：$err';
  }

  @override
  String rewriteModifyAssistPreviewHit(int count) {
    return '試算ヒット（$count 件適用）';
  }

  @override
  String get rewriteModifyAssistPreviewNoChange => '試算完了（変化なし）';

  @override
  String get rewriteModifyAssistQueryChanges => 'Query 変更';

  @override
  String get rewriteModifyAssistQuickGenHeader => '変更項目を素早く生成';

  @override
  String get rewriteModifyAssistRefreshPreview => '試算更新';

  @override
  String get rewriteModifyAssistScopeParam => 'クエリ';

  @override
  String get rewriteModifyAssistScopeReqBody => '要求本文';

  @override
  String get rewriteModifyAssistScopeReqHeader => '要求ヘッダー';

  @override
  String get rewriteModifyAssistScopeRespBody => '応答本文';

  @override
  String get rewriteModifyAssistScopeRespHeader => '応答ヘッダー';

  @override
  String get rewriteModifyAssistSub => '項目をタップして変更生成・リアルタイム Diff 試算';

  @override
  String get rewriteModifyAssistTapToFill => 'タップして上に自動入力';

  @override
  String get rewriteModifyAssistTitleReq => 'リクエスト編集・ヘルパー';

  @override
  String get rewriteModifyAssistTitleResp => 'レスポンス編集・ヘルパー';

  @override
  String get rewriteModifyAssistTypeBool => '真偽値';

  @override
  String get rewriteModifyAssistTypeNumber => '数値';

  @override
  String get rewriteModifyAssistTypeString => '文字列';

  @override
  String get settingsBannerAction => '設定へ';

  @override
  String get settingsBannerSub => '画面オフ切断やバックグラウンド通知漏れ防止のため有効化を推奨します';

  @override
  String get settingsItemAbout => 'Qing について';

  @override
  String get settingsItemAppFilter => 'アプリ別フィルタ';

  @override
  String get settingsItemAppearance => '外観とテーマ';

  @override
  String get settingsItemCaptureProto => 'キャプチャとプロトコル';

  @override
  String get settingsItemDiag => 'コア状態と診断';

  @override
  String get settingsItemHistoryStorage => '履歴とストレージ';

  @override
  String get settingsItemNetDns => 'ネットワークと DNS';

  @override
  String get settingsItemShortcutsPerm => 'ショートカットと権限';

  @override
  String get settingsItemUpstream => '上流プロキシとプリセット';

  @override
  String settingsNewVersionBadge(String ver) {
    return '新バージョン $ver';
  }

  @override
  String get settingsPendingConfig => '要設定';

  @override
  String get settingsSecCaptureNet => 'キャプチャとネットワーク';

  @override
  String get settingsSecExpSys => '表示とシステム';

  @override
  String get settingsSecStatusAbout => 'ステータスと情報';

  @override
  String get settingsSubBlacklist => '除外リスト';

  @override
  String get settingsSubCoreNotStartedLocal => 'コア未起動 · ローカル設定のみ可';

  @override
  String get settingsSubCoreReadyProto => 'コア準備完了 · HTTPS とプロトコルを設定';

  @override
  String settingsSubDiagDisk(String size) {
    return '準備完了 · ディスク $size';
  }

  @override
  String get settingsSubDiagReady => '準備完了 · 指標表示と診断コピー';

  @override
  String get settingsSubDiagStopped => '未起動 · 状態と診断を表示';

  @override
  String settingsSubDiagTunActive(int count) {
    return '準備完了 · TUN 実行中（$count 接続）';
  }

  @override
  String get settingsSubDnsSystem => 'DNS: システム';

  @override
  String get settingsSubFilterAll => '現在：すべてのアプリ';

  @override
  String settingsSubFilterCount(String mode, int count) {
    return '$mode（$count アプリ）';
  }

  @override
  String get settingsSubHistoryDefault => '保持期間 · 保存先 · 自動保存';

  @override
  String settingsSubHistoryRetention(String label, String sizePart) {
    return '保持 $label$sizePart';
  }

  @override
  String settingsSubHistorySize(String size) {
    return ' · 使用量 $size';
  }

  @override
  String get settingsSubHttpsOff => 'HTTPS 復号オフ';

  @override
  String get settingsSubHttpsOn => 'HTTPS 復号オン';

  @override
  String get settingsSubIncognito => 'シークレット';

  @override
  String get settingsSubOverlayGranted => 'オーバーレイ許可済';

  @override
  String get settingsSubOverlayOff => 'オーバーレイ無効';

  @override
  String get settingsSubOverlayRunning => 'オーバーレイ動作中';

  @override
  String get settingsSubPermBattery => '電池最適化の除外設定が必要';

  @override
  String get settingsSubPermBoth => 'バックグラウンド・通知権限の設定が必要';

  @override
  String get settingsSubPermNotif => '通知権限がオフになっています';

  @override
  String get settingsSubQuicAllow => 'QUIC 許可';

  @override
  String get settingsSubQuicBlockOn => 'QUIC ブロックオン';

  @override
  String settingsSubShortcutTile(String overlay) {
    return 'クイックタイル · $overlay';
  }

  @override
  String get settingsSubUpstreamDirect => '直接接続 · プリセットとルールを設定';

  @override
  String get settingsSubWhitelist => '許可リスト';

  @override
  String get settingsTitle => '設定';

  @override
  String settingsVersionLabel(String ver) {
    return 'バージョン $ver';
  }

  @override
  String settingsVersionUpgradable(String cur, String next) {
    return '現在 $cur · $next に更新可';
  }

  @override
  String get sseCopiedAll => '全 SSE イベントをコピーしました';

  @override
  String get sseCopiedEvent => 'イベントをコピーしました';

  @override
  String get sseCopyAllBtn => 'すべてコピー';

  @override
  String get sseCopyEventTip => 'イベントをコピー';

  @override
  String get sseEmptySub => 'text/event-stream イベントが順次解析表示されます';

  @override
  String get sseEmptyTitle => 'SSE イベントがありません';

  @override
  String get sseNoMatchTitle => '一致する SSE イベントがありません';

  @override
  String get sseSearchHint => 'イベント種別・ID・内容を検索…';

  @override
  String get sseStateClosed => '終了';

  @override
  String get sseStateOpen => '受信中';

  @override
  String sseStatusSummary(String state, int total) {
    return '$state · 計 $total イベント';
  }

  @override
  String get sslProxyingAutoReject => 'TLS 拒否時に自動バイパス';

  @override
  String get sslProxyingAutoRejectSub => '証明書ピンニング拒否時に自動で迂回します';

  @override
  String get sslProxyingBadgeExclude => '除外';

  @override
  String get sslProxyingBadgeInclude => '含む';

  @override
  String get sslProxyingBypassClearFail => 'クリアに失敗しました';

  @override
  String get sslProxyingBypassCleared => 'バイパス一覧をクリアしました';

  @override
  String get sslProxyingBypassEmptySub => '自動バイパス有効時、ピンニング対象がここに表示されます';

  @override
  String get sslProxyingBypassEmptyTitle => '自動バイパスなし';

  @override
  String sslProxyingBypassMeta(String reason, int hits, int bypasses) {
    return '$reason · 一致 $hits · バイパス $bypasses';
  }

  @override
  String get sslProxyingClearAllBypassBtn => 'すべてクリア';

  @override
  String sslProxyingClearBypassMsg(int count) {
    return '一時バイパス $count 件をすべて消去しますか？';
  }

  @override
  String get sslProxyingClearBypassTitle => 'バイパス一覧をクリア';

  @override
  String sslProxyingDeleteMsg(String name) {
    return 'ポリシー「$name」を削除しますか？';
  }

  @override
  String get sslProxyingDeleteTitle => 'SSL ポリシー削除';

  @override
  String get sslProxyingDomainRules => 'ドメイン規則（1 行 1 件）';

  @override
  String get sslProxyingEditPolicy => 'SSL ポリシー編集';

  @override
  String get sslProxyingErrNeedName => 'ポリシー名を入力してください';

  @override
  String get sslProxyingErrNeedRule => 'ドメイン規則を 1 件以上入力してください';

  @override
  String get sslProxyingInternalReadonly => '内蔵（読取専用）';

  @override
  String get sslProxyingLoadErrLock => 'SSL ポリシー読込失敗のため保存をロックしました';

  @override
  String get sslProxyingLoadFail => '読込失敗';

  @override
  String get sslProxyingMenuPromote => '恒久除外ルールにする';

  @override
  String get sslProxyingMenuRemoveBypass => '解除（復号を再開）';

  @override
  String get sslProxyingModeExclude => '除外（バイパス）';

  @override
  String get sslProxyingModeInclude => '含む（一致のみ復号）';

  @override
  String get sslProxyingNewPolicy => 'SSL ポリシー作成';

  @override
  String get sslProxyingNewPolicyBtn => '新規ポリシー';

  @override
  String get sslProxyingPolicyName => 'ポリシー名';

  @override
  String get sslProxyingPolicySub => 'ワイルドカード *.example.com・IP 対応';

  @override
  String get sslProxyingPromoteWild => '親ドメイン一括バイパス (*.parent)';

  @override
  String get sslProxyingPromoteWildSub => '複数サブドメイン拒否時に親ドメインへ昇格';

  @override
  String get sslProxyingPromotedOk => '恒久除外ルールに昇格しました';

  @override
  String sslProxyingRulesPreview(int count, String preview) {
    return '$count 件：$preview';
  }

  @override
  String sslProxyingSaveErr(String err) {
    return 'SSL ポリシー保存失敗：$err';
  }

  @override
  String get sslProxyingSavePolicyBtn => 'ポリシーを保存';

  @override
  String sslProxyingSavedPolicyNamed(String name) {
    return 'SSL ポリシー「$name」を保存しました';
  }

  @override
  String sslProxyingSecProfiles(int count) {
    return 'プロファイル ($count)';
  }

  @override
  String get sslProxyingSilentBypass => 'サイレントバイパス（一覧非表示）';

  @override
  String get sslProxyingSilentDrop => '無言切断検知（Pinning 疑い）';

  @override
  String get sslProxyingSilentDropSub => '短時間のハンドシェイク直後切断で自動迂回';

  @override
  String sslProxyingTabBypassCount(int count) {
    return '自動バイパス ($count)';
  }

  @override
  String get sslProxyingTabPolicy => 'ポリシー';

  @override
  String get sslProxyingTitle => 'SSL プロキシと自動バイパス';

  @override
  String get tcpEmptySub => '生の TCP セグメントは未取得です';

  @override
  String get tcpEmptyTitle => 'TCP ストリームがありません';

  @override
  String get tcpNoSegSub => 'まだデータが転送されていません';

  @override
  String get tcpNoSegTitle => 'TCP セグメントなし';

  @override
  String tcpSniffedProto(String proto) {
    return '検出プロトコル: $proto';
  }

  @override
  String get throttleActiveBadge => '適用中';

  @override
  String throttleBatchDeleteMsg(int count) {
    return '選択した $count 件を削除しますか？';
  }

  @override
  String get throttleBatchDeleteTitle => '一括削除';

  @override
  String throttleCopiedNamed(String name) {
    return '「$name」を複製しました';
  }

  @override
  String get throttleCopySuffix => ' コピー';

  @override
  String throttleDefaultNamePrefix(String host) {
    return '制限 $host';
  }

  @override
  String throttleDeleteMsg(String title) {
    return '「$title」を削除しますか？';
  }

  @override
  String get throttleDeleteSelected => '選択を削除';

  @override
  String get throttleDeleteTitle => 'プロファイル削除';

  @override
  String throttleDeletedCount(int count) {
    return '$count 件削除しました';
  }

  @override
  String get throttleDownBandLat => '下り帯域と遅延';

  @override
  String get throttleEditorEditTitle => 'スロットリング編集';

  @override
  String get throttleEditorModeLabel => 'モード';

  @override
  String get throttleEditorNameHint => '例: 低速回線 / 決済 2 秒待機';

  @override
  String get throttleEditorNewTitle => 'スロットリング新規作成';

  @override
  String get throttleEmptySub => '上のプリセットまたは右下のボタンから作成できます';

  @override
  String get throttleEmptyTitle => 'プロファイルなし';

  @override
  String get throttleErrNeedBothHostPath => 'ホストとパスの両方を入力してください';

  @override
  String get throttleErrNeedDelay => '0 より大きい遅延 ms を入力してください';

  @override
  String get throttleErrNeedHost => 'ホストを入力してください（* で全て）';

  @override
  String get throttleErrNeedMinDur => '0 より大きい最小時間を入力してください';

  @override
  String get throttleErrNeedPath => 'パス式を入力してください（例: /api/*）';

  @override
  String get throttleExportFail => '出力に失敗しました';

  @override
  String get throttleExportedShare => '設定を共有しました';

  @override
  String throttleGlobalPresetName(String name) {
    return '全体 · $name';
  }

  @override
  String get throttleHostMatchLabel => 'ホスト（* ? 可、* で全て）';

  @override
  String throttleImportedCount(String count) {
    return '$count 件インポートしました';
  }

  @override
  String get throttleLblLatMs => '遅延 ms';

  @override
  String get throttleLblLossPct => 'パケットロス率 (0〜100%)';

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
    return '読込エラー：$err';
  }

  @override
  String get throttleLoadErrLock => '設定読込失敗のため上書き防止でロックしました';

  @override
  String get throttleLoadFailSub => 'コア状態を確認して再試行してください';

  @override
  String get throttleLoadFailTitle => '読込失敗';

  @override
  String throttleLossSuffix(String pct) {
    return ' · パケットロス $pct%';
  }

  @override
  String get throttleMatchByHost => 'ホスト';

  @override
  String get throttleMatchByPath => 'パス';

  @override
  String get throttleMatchHostPath => 'ホスト + パス';

  @override
  String get throttleMenuBatchDelete => '一括削除';

  @override
  String get throttleMenuDeleteProfile => '削除';

  @override
  String get throttleMenuDuplicate => '複製';

  @override
  String get throttleMenuEditProfile => '編集';

  @override
  String get throttleMenuExport => '設定を出力';

  @override
  String get throttleMenuImport => '設定を取込';

  @override
  String get throttleMenuOfflineDrop => 'オフライン（即時切断）';

  @override
  String get throttleMenuOfflineHang => 'オフライン（無応答）';

  @override
  String get throttleMenuSetActive => '有効にする';

  @override
  String get throttleMenuSort => '並び替え';

  @override
  String get throttleMinDurRange => '最小合計時間 (ms)';

  @override
  String get throttleModeCustomDesc => 'カスタム帯域 / 遅延 / ロス';

  @override
  String get throttleModeDelayDesc => '遅延（送受信前に待機）';

  @override
  String get throttleModeMinDurDesc => '最小所要時間（下限まで待機）';

  @override
  String get throttleNoMatchSub => '検索語をクリアしてください';

  @override
  String get throttleNoMatchTitle => '一致するプロファイルなし';

  @override
  String get throttleOfflineDropName => 'オフライン（切断）';

  @override
  String get throttleOfflineHangName => 'オフライン（無応答）';

  @override
  String get throttlePathMatchLabel => 'パス（クエリ除く、例 /api/v1/*）';

  @override
  String get throttlePathWildcard => 'パスのワイルドカードを有効化';

  @override
  String throttlePresetEnabled(String name) {
    return 'プリセット「$name」を有効化しました';
  }

  @override
  String get throttlePresetsSecTitle => '内蔵プリセット（タップで即適用）';

  @override
  String get throttleProfileNameLabel => 'プロファイル名';

  @override
  String get throttleRenameTitle => 'プロファイル名変更';

  @override
  String get throttleReqDelayRange => '要求前遅延 (ms)';

  @override
  String get throttleRespDelayRange => '応答前遅延 (ms)';

  @override
  String get throttleSaveBlocked => '未読込のため保存を禁止しました';

  @override
  String throttleSaveErr(String err) {
    return '保存失敗：$err';
  }

  @override
  String get throttleSaveProfileBtn => '保存';

  @override
  String throttleScopeHost(String host) {
    return 'ホスト：$host';
  }

  @override
  String throttleScopeHostPath(String host, String path) {
    return 'ホスト：$host · パス：$path';
  }

  @override
  String throttleScopePath(String path) {
    return 'パス：$path';
  }

  @override
  String get throttleSearchHint => '名前・ホスト・パス・モードで検索…';

  @override
  String throttleSelectedCount(int count) {
    return '$count 件選択';
  }

  @override
  String get throttleSortTitle => '並び替え';

  @override
  String throttleSumCustom(
    String up,
    int upLat,
    String down,
    int downLat,
    String loss,
  ) {
    return 'カスタム · 上 $up(${upLat}ms) / 下 $down(${downLat}ms)$loss';
  }

  @override
  String throttleSumDelay(String req, String resp) {
    return '遅延 · 要求 $req / 応答 $resp';
  }

  @override
  String throttleSumMinDur(String val) {
    return '最小時間 · ≥ $val';
  }

  @override
  String throttleSumPreset(String name, int down, int lat, String loss) {
    return '$name · 下り ${down}kbps · 遅延 ${lat}ms$loss';
  }

  @override
  String get throttleTitle => 'スロットリング';

  @override
  String get throttleUnsupportedFmt => '未対応フォーマット';

  @override
  String get throttleUpBandLat => '上り帯域と遅延';

  @override
  String timeDaysAgo(int n) {
    return '$n 日前';
  }

  @override
  String timeHoursAgo(int n) {
    return '$n 時間前';
  }

  @override
  String get timeJustNow => 'たった今';

  @override
  String timeMinutesAgo(int n) {
    return '$n 分前';
  }

  @override
  String get timeNeverChecked => '未確認';

  @override
  String toolsBpPendingBanner(int count) {
    return '$count 件のブレークポイントが待機中';
  }

  @override
  String get toolsBpPendingBannerSub => 'タップして編集・続行・中止';

  @override
  String get toolsBpReadFail => '読込失敗のため切替を中止しました';

  @override
  String toolsBpSaveToggleFail(String err) {
    return '保存失敗：$err';
  }

  @override
  String toolsBpSubIdle(int count) {
    return '$count 件 · 停止編集と続行/中止';
  }

  @override
  String toolsBpSubPending(int pending, int total) {
    return '保留 $pending 件 · 全 $total 件';
  }

  @override
  String get toolsCollabBannerAnon => '連携中 · デスクトップ制御';

  @override
  String get toolsCollabBannerDesc => '連携中はリライト・ブレークポイント・制限はデスクトップ設定を使用します';

  @override
  String toolsCollabBannerNamed(String name) {
    return '連携中 · 「$name」が制御';
  }

  @override
  String get toolsComposerSub => 'リクエストを作成しローカルプロキシ経由で送信';

  @override
  String get toolsDesktopControlled => '連携中はデスクトップで制御';

  @override
  String get toolsFetchRulesFail => 'デスクトップから規則を取得できません';

  @override
  String get toolsGwReadFail => '読込失敗のため切替を中止しました';

  @override
  String toolsGwSaveToggleFail(String err) {
    return '保存失敗：$err';
  }

  @override
  String toolsGwSub(int count) {
    return '$count 件 · バイパス・遮断・保留';
  }

  @override
  String get toolsHistorySub => 'スナップショット・スター・HAR/.flow 入出力';

  @override
  String get toolsHistoryTitle => '履歴とアーカイブ';

  @override
  String get toolsHlSub => 'メソッド・状態・種別で自動色分け';

  @override
  String get toolsManualSyncBtn => 'デスクトップ規則を同期';

  @override
  String get toolsMcpLanOn => 'LAN 公開中';

  @override
  String get toolsMcpSubCollab => '連携中：デスクトップ MCP 設定と状態確認';

  @override
  String get toolsMcpSubLocal => '18 個の MCP ツールを公開（LAN・トークン対応）';

  @override
  String get toolsMcpTitle => 'MCP サーバー';

  @override
  String get toolsNeedPairSync => '先に「連携」タブでペアリングしてください';

  @override
  String get toolsOverlaySubOff => '無効時はリソース消費ゼロ';

  @override
  String get toolsOverlaySubOn => '有効 · 件数表示・プレビュー・通知ドット';

  @override
  String get toolsOverlayTitle => 'フローティング表示';

  @override
  String get toolsRefreshTip => '状態を更新';

  @override
  String toolsRwSub(int count) {
    return '$count 件 · ヘッダー/本文の書換・転送';
  }

  @override
  String get toolsRwToggleFail => '総スイッチの保存失敗';

  @override
  String get toolsSecAi => 'AI と自動化';

  @override
  String get toolsSecDebug => 'デバッグツール';

  @override
  String get toolsSecInterceptCollab => '制御機能（連携中はデスクトップ側）';

  @override
  String get toolsSecInterceptLocal => '制御機能（ローカルコア）';

  @override
  String get toolsSslSub => '復号ポリシーと Pinning 自動バイパス';

  @override
  String toolsSyncBpCount(int count) {
    return 'ブレークポイント ($count)';
  }

  @override
  String get toolsSyncDialogSub => '単体モードで使うモジュールを選択してください';

  @override
  String get toolsSyncDialogTitle => 'デスクトップ規則を端末へ同期';

  @override
  String get toolsSyncFail => '同期失敗';

  @override
  String toolsSyncGwCount(int count) {
    return 'ゲートウェイ ($count)';
  }

  @override
  String get toolsSyncModeMerge => 'マージ';

  @override
  String get toolsSyncModeReplace => '上書き';

  @override
  String get toolsSyncNowBtn => '今すぐ同期';

  @override
  String get toolsSyncOk => '同期完了';

  @override
  String toolsSyncRwCount(int count) {
    return 'リライト ($count)';
  }

  @override
  String toolsSyncThCount(int count) {
    return 'スロットリング ($count)';
  }

  @override
  String get toolsThReadFail => '読込失敗のため切替を中止しました';

  @override
  String toolsThSaveToggleFail(String err) {
    return '保存失敗：$err';
  }

  @override
  String toolsThSub(int count) {
    return '$count 件 · 2G/3G/オフライン・遅延';
  }

  @override
  String get toolsTitle => 'デバッグとインターセプト';

  @override
  String uiKitCodeGenTitle(int count) {
    return 'コード生成（$count 種）';
  }

  @override
  String get uiKitCollapseAll => 'すべて折りたたむ';

  @override
  String uiKitCountItems(int count) {
    return '$count 件';
  }

  @override
  String get uiKitDiffNoChanges => '両方の内容は完全に一致しています';

  @override
  String get uiKitExpandAll => 'すべて展開';

  @override
  String get uiKitFindClose => '検索を閉じる';

  @override
  String get uiKitFindInContentHint => '内容内を検索…';

  @override
  String get uiKitFindNext => '次の一致';

  @override
  String get uiKitFindOpen => 'ページ内検索';

  @override
  String get uiKitFindPrev => '前の一致';

  @override
  String get uiKitFindZero => '0 件';

  @override
  String get uiKitFormat => '整形';

  @override
  String uiKitJsonErr(String err) {
    return 'JSON 形式エラー：$err';
  }

  @override
  String uiKitJsonFixBeforeSave(String err) {
    return '保存前に JSON 構文を修正してください：$err';
  }

  @override
  String get uiKitMinify => '1 行に圧縮';

  @override
  String uiKitTextTruncated(String kb) {
    return '…（内容が長すぎるため先頭 ${kb}KB のみ表示）';
  }

  @override
  String get uiKitWrapDisable => '折り返しをオフ';

  @override
  String get uiKitWrapEnable => '折り返しをオン';

  @override
  String get updateCheckFailed =>
      '更新の確認に失敗しました。しばらくしてから再試行するか Releases を開いてください';

  @override
  String updateCheckFailedErr(String err) {
    return '更新確認に失敗しました：$err';
  }

  @override
  String get updateInvalidResp => '更新応答の形式が無効です。しばらくしてから再試行してください';

  @override
  String get updateNoRelease => '利用可能な正式リリースが見つかりません。Releases を確認してください';

  @override
  String get upstreamAddPreset => 'プリセット追加';

  @override
  String get upstreamBypassLan => 'LAN・ループバックをバイパス';

  @override
  String upstreamDeleteMsg(String name) {
    return 'プリセット「$name」を削除しますか？';
  }

  @override
  String get upstreamDeleteTitle => 'プリセット削除';

  @override
  String get upstreamEditPreset => '上流プリセット編集';

  @override
  String get upstreamEmptySub => 'よく使うプロキシを保存して素早く切替できます';

  @override
  String get upstreamEmptyTitle => 'プリセットがありません';

  @override
  String get upstreamFallbackDirect => '接続不可時に直接接続へフォールバック';

  @override
  String upstreamLatencySuffix(int ms) {
    return '（遅延 ${ms}ms）';
  }

  @override
  String get upstreamModeAllow => '一致のみ上流経由';

  @override
  String get upstreamModeBypass => '一致は直接接続';

  @override
  String get upstreamNeedAddr => '上流プロキシアドレスを入力してください';

  @override
  String get upstreamNewPreset => '上流プリセット作成';

  @override
  String get upstreamPresetName => 'プリセット名';

  @override
  String upstreamPresetsSec(int count) {
    return 'プリセット ($count)';
  }

  @override
  String get upstreamProxyAddr => 'プロキシアドレス';

  @override
  String get upstreamProxyAddrProto => '上流アドレス (HTTP / SOCKS5)';

  @override
  String get upstreamRetryConnect => '再接続';

  @override
  String get upstreamRulesAllowLabel => '上流経由ドメイン（空欄＝全て）';

  @override
  String get upstreamRulesBypassLabel => '直接接続ドメイン（1 行 1 件）';

  @override
  String get upstreamRulesHintEmptyAll => 'ドメイン規則（空欄で全て経由）';

  @override
  String get upstreamSaveConfigTip => '設定を保存';

  @override
  String get upstreamSaved => '上流プロキシ設定を保存しました';

  @override
  String get upstreamStateDegraded => '接続不可（直接接続へフォールバック）';

  @override
  String get upstreamStateDirect => '直接接続（無効）';

  @override
  String get upstreamStateFailed => '接続失敗（厳格モード）';

  @override
  String get upstreamStateOk => '上流プロキシ正常';

  @override
  String get upstreamTagGlobal => '全体';

  @override
  String get upstreamTagRules => 'ルール';

  @override
  String get upstreamTestBtn => '接続テスト';

  @override
  String upstreamTestFail(String err) {
    return '接続失敗：$err';
  }

  @override
  String upstreamTestOk(String latency) {
    return '接続正常$latency';
  }

  @override
  String get upstreamTitle => '上流プロキシとプリセット';

  @override
  String get upstreamUnreachable => '接続不可';

  @override
  String get wsActionDrop => '破棄';

  @override
  String get wsActionForward => '続行';

  @override
  String wsBinaryFrameSize(String size) {
    return '[バイナリ · $size]';
  }

  @override
  String wsBinaryFrameTapHex(String size) {
    return '[バイナリ · $size] タップで Hex 表示';
  }

  @override
  String wsBinaryShort(String size) {
    return '[バイナリ · $size]';
  }

  @override
  String get wsCloseDefault => 'CLOSE 接続終了';

  @override
  String get wsCollapse => '折りたたむ';

  @override
  String get wsConnClosed => '切断済';

  @override
  String get wsConnOpen => '接続中';

  @override
  String get wsCopiedMsg => 'メッセージをコピーしました';

  @override
  String get wsDirDown => '受信 ↓';

  @override
  String get wsDirRecvLabel => '受信 ↓';

  @override
  String get wsDirRecvShort => '受信';

  @override
  String get wsDirSentLabel => '送信 ↑';

  @override
  String get wsDirSentShort => '送信';

  @override
  String get wsDirToClient => 'クライアントへ ↓';

  @override
  String get wsDirToServer => 'サーバーへ ↑';

  @override
  String get wsDirUp => '送信 ↑';

  @override
  String wsDroppedSuffix(int count) {
    return ' (破棄 $count)';
  }

  @override
  String get wsEmptyData => '<空データ>';

  @override
  String get wsEmptyMessage => '<空メッセージ>';

  @override
  String get wsEmptyPayload => '<空データ>';

  @override
  String get wsEmptySub => '接続確立後に送受信されたメッセージがここに表示されます';

  @override
  String get wsEmptyTitle => 'WebSocket フレームがありません';

  @override
  String get wsExpandFull => '全文表示';

  @override
  String get wsFilterDownOnly => '受信のみ ↓';

  @override
  String get wsFilterUpOnly => '送信のみ ↑';

  @override
  String wsHexTruncated(int len) {
    return '…（全 $len B、先頭 1KB のみ）';
  }

  @override
  String get wsHideHeartbeat => 'ハートビートを隠す (PING/PONG)';

  @override
  String get wsHintBase64Frame => 'Base64 バイナリを入力…';

  @override
  String get wsHintTextFrame => '送信するテキスト/JSON を入力…';

  @override
  String wsHoldBannerTitle(int count) {
    return '保留中 ($count 件)';
  }

  @override
  String get wsHoldExpired => '保留フレームは期限切れまたは処理済みです';

  @override
  String get wsHoldOff => 'WS フレーム捕捉を無効化しました';

  @override
  String get wsHoldOn => 'WS フレーム捕捉を有効化しました';

  @override
  String get wsHoldToggle => '捕捉保留';

  @override
  String get wsInjected => 'WebSocket フレームを送信しました';

  @override
  String get wsNoMatchSub => '検索語をクリアするかフィルタを解除してください';

  @override
  String get wsNoMatchTitle => '一致するメッセージがありません';

  @override
  String wsOpFailed(String err) {
    return '操作失敗：$err';
  }

  @override
  String get wsPanelTitle => 'WS 送信＆捕捉';

  @override
  String wsPanelTitleActive(String pending) {
    return 'WS 送信＆捕捉（捕捉中$pending）';
  }

  @override
  String wsPendingSuffix(int count) {
    return ' · $count 件保留';
  }

  @override
  String get wsSearchHint => 'WebSocket メッセージを検索…';

  @override
  String get wsSendBtn => '送信';

  @override
  String wsSendFailed(String err) {
    return '送信失敗：$err';
  }

  @override
  String wsSetFailed(String err) {
    return '設定失敗：$err';
  }

  @override
  String wsStatusSummary(String state, int total, String dropped) {
    return '$state · 計 $total フレーム$dropped';
  }

  @override
  String get wsViewChat => 'チャット';

  @override
  String get wsViewList => 'リスト';

  @override
  String get wsZippedTag => ' · 展開済';
}
