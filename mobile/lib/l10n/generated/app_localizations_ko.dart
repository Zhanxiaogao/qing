// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Korean (`ko`).
class AppLocalizationsKo extends AppLocalizations {
  AppLocalizationsKo([String locale = 'ko']) : super(locale);

  @override
  String get commonAdd => '추가';

  @override
  String get commonAll => '전체';

  @override
  String commonAllCount(int count) {
    return '전체 ($count)';
  }

  @override
  String get commonApply => '적용';

  @override
  String get commonCancel => '취소';

  @override
  String get commonClear => '지우기';

  @override
  String get commonClearSearch => '검색어 지우기';

  @override
  String get commonClose => '닫기';

  @override
  String get commonConfirm => '확인';

  @override
  String get commonCopied => '복사됨';

  @override
  String commonCopiedLabel(String label) {
    return '$label 복사됨';
  }

  @override
  String get commonCopy => '복사';

  @override
  String get commonCopyFailed => '복사 실패';

  @override
  String get commonDelete => '삭제';

  @override
  String get commonDeselectAll => '전체 해제';

  @override
  String get commonDesktopOnlyExport => '내보내기는 데스크톱 버전에서만 지원됩니다';

  @override
  String get commonDisabled => '비활성화됨';

  @override
  String get commonDone => '완료';

  @override
  String get commonEdit => '편집';

  @override
  String get commonEnabled => '활성화됨';

  @override
  String get commonExportFailed => '내보내기 실패';

  @override
  String get commonFollowSystem => '시스템 설정 따르기';

  @override
  String get commonImportFailed => '가져오기 실패';

  @override
  String commonImportFailedErr(String err) {
    return '가져오기 실패: $err';
  }

  @override
  String commonImportFailedHttp(int code) {
    return '가져오기 실패 (HTTP $code)';
  }

  @override
  String get commonInvalidRespFormat => '잘못된 응답 형식';

  @override
  String get commonManage => '관리';

  @override
  String commonNetworkErr(String err) {
    return '네트워크 오류: $err';
  }

  @override
  String get commonNoContent => '내용 없음';

  @override
  String get commonNoResponse => '응답 없음';

  @override
  String get commonNotStarted => '시작되지 않음';

  @override
  String get commonNothingToCopy => '복사할 내용이 없습니다';

  @override
  String get commonOff => '꺼짐';

  @override
  String get commonOn => '켜짐';

  @override
  String commonOpenFolderFailed(Object msg) {
    return '폴더를 열지 못했습니다: $msg';
  }

  @override
  String commonParseFailedHttp(int code) {
    return '구문 분석 실패 (HTTP $code)';
  }

  @override
  String get commonReady => '준비됨';

  @override
  String get commonRefresh => '새로고침';

  @override
  String get commonReload => '다시 로드';

  @override
  String commonReqFailedErr(String err) {
    return '요청 실패: $err';
  }

  @override
  String get commonRetry => '다시 시도';

  @override
  String commonRootCount(int count) {
    return '루트 ($count)';
  }

  @override
  String get commonRunning => '실행 중';

  @override
  String get commonSave => '저장';

  @override
  String commonSaveFailed(Object msg) {
    return '저장 실패: $msg';
  }

  @override
  String commonSaveFailedHttp(int code) {
    return '저장 실패 (HTTP $code)';
  }

  @override
  String get commonSaveFailedPlain => '저장 실패';

  @override
  String commonSavedTo(Object path) {
    return '$path에 저장되었습니다';
  }

  @override
  String get commonSelectAll => '전체 선택';

  @override
  String commonSelectedCount(int count) {
    return '$count개 선택됨';
  }

  @override
  String get commonShowInFolder => '폴더 열기';

  @override
  String get commonStopped => '중지됨';

  @override
  String get commonUnknown => '알 수 없음';

  @override
  String get commonUnnamed => '제목 없음';

  @override
  String commonUploadFailedHttp(int code) {
    return '업로드 실패 (HTTP $code)';
  }

  @override
  String get errInvalidJson => '요청 본문이 올바른 JSON이 아닙니다';

  @override
  String errInvalidLocale(Object mode) {
    return '지원하지 않는 언어 모드입니다: $mode';
  }

  @override
  String get errInvalidPng => '유효하지 않은 PNG 데이터입니다';

  @override
  String get errMethodNotAllowed => '허용되지 않는 요청 메서드입니다';

  @override
  String get localeSystem => '시스템 설정 따르기';

  @override
  String get aboutAllDownloads => '릴리스 파일';

  @override
  String get aboutApplyRecheck => '적용 및 재시도';

  @override
  String get aboutAutoCheckSub => '24시간마다 한 번 조용히 확인(배지만 표시)';

  @override
  String get aboutAutoCheckTitle => '시작 시 자동 업데이트 확인';

  @override
  String get aboutBrowserDlBtn => '브라우저';

  @override
  String get aboutCannotOpenBrowser => '브라우저를 열 수 없습니다';

  @override
  String get aboutCheckFailedTitle => '업데이트 확인 실패';

  @override
  String get aboutCheckUpdates => '업데이트 확인';

  @override
  String get aboutCheckingBtn => '확인 중…';

  @override
  String get aboutCheckingRelease => 'GitHub 최신 릴리스 확인 중…';

  @override
  String get aboutChecksumTitle => '무결성 체크섬';

  @override
  String get aboutCopiedEnv => '버전 및 환경 정보 복사됨';

  @override
  String get aboutCopiedEnvOpening => '환경 정보 복사됨. GitHub Issues를 엽니다';

  @override
  String aboutCopiedKv(String label, String val) {
    return '$label 복사됨: $val';
  }

  @override
  String aboutCopiedLinkSuffix(String err) {
    return '$err. 링크가 클립보드에 복사되었습니다';
  }

  @override
  String get aboutCopyEnvOpenIssue => '환경 정보 복사 후 이슈 열기';

  @override
  String get aboutCopyEnvOpenIssueSub =>
      '버전/기기/ABI/코어 상태 복사 후 GitHub Issues 열기';

  @override
  String get aboutCopyEnvShort => '환경 복사';

  @override
  String get aboutCustomMirrorHint => '공용 HTTPS 미러 접두사 입력(/로 끝남)';

  @override
  String aboutDevBuildBadge(String ver) {
    return '개발 빌드 · 최신 $ver';
  }

  @override
  String aboutDevBuildLatest(String ver) {
    return '개발 빌드 · 최신 릴리스 $ver';
  }

  @override
  String aboutDlAttempt(int cur, int total, String src) {
    return '경로 $cur/$total · $src';
  }

  @override
  String get aboutDlCancelBtn => '취소';

  @override
  String get aboutDlDoneVerified => 'SHA256 검증 완료 · 설치 준비됨';

  @override
  String aboutDlProgress(int pct, String done, String total, String speed) {
    return '다운로드 중 $pct% ($done / $total · $speed)';
  }

  @override
  String aboutDlProgressNosize(String done, String speed) {
    return '다운로드 중 $done ($speed)';
  }

  @override
  String get aboutDlReused => '앱 캐시의 검증된 APK를 재사용했습니다';

  @override
  String get aboutDlStarting => '다운로드 소스에 연결 중…';

  @override
  String get aboutDlVerifying => 'SHA256 검증 중…';

  @override
  String get aboutDownloadBtn => '다운로드';

  @override
  String get aboutEnvCardTitle => '버전 및 환경 정보';

  @override
  String get aboutFeedbackItemSub => '버그 신고 또는 기능 제안';

  @override
  String get aboutFeedbackSub => '환경 정보를 첨부하면 문제 해결이 빨라집니다';

  @override
  String get aboutFeedbackTitle => '문제 신고 및 피드백';

  @override
  String aboutFooterTagline(String ver) {
    return '$ver · 승인된 디버깅 용도 전용';
  }

  @override
  String aboutFoundNewVer(String ver) {
    return '새 버전 $ver';
  }

  @override
  String get aboutGithubHome => 'GitHub 저장소';

  @override
  String get aboutIgnoreVerBtn => '이 버전 무시';

  @override
  String get aboutIgnoredVerSub => '설정 카드 및 내비게이션 배지를 숨깁니다';

  @override
  String aboutIgnoredVerTitle(String ver) {
    return '무시된 버전 $ver';
  }

  @override
  String get aboutInappDlBtn => '다운로드 및 설치';

  @override
  String get aboutInstallNowBtn => '지금 설치';

  @override
  String aboutLastCheck(String time) {
    return '최근 확인: $time';
  }

  @override
  String get aboutLastCheckFailed => '이전 확인 실패 · 탭하여 재확인';

  @override
  String get aboutLblCoreEngine => '코어 엔진';

  @override
  String get aboutLblDevice => '기기 모델';

  @override
  String get aboutLblLicense => '오픈소스 라이선스';

  @override
  String get aboutLblPackage => '패키지명';

  @override
  String get aboutLblPlatform => '플랫폼';

  @override
  String get aboutLblSignature => '서명 상태';

  @override
  String get aboutLblVersion => '현재 버전';

  @override
  String get aboutLicCopiedAll => '라이선스 전문 복사됨';

  @override
  String get aboutLicCopyAll => '전체 복사';

  @override
  String get aboutLicFlutterSub => '의존성 패키지 전체 라이선스 보기';

  @override
  String get aboutLicFlutterTitle => 'Flutter 및 Dart 의존성 라이선스';

  @override
  String get aboutLicMitSub => '내장 LICENSE 보기';

  @override
  String get aboutLicMitTitle => '프로젝트 라이선스 (MIT)';

  @override
  String get aboutLicReadFail => '라이선스 파일 읽기 실패';

  @override
  String get aboutLicRepoOnline => '온라인 저장소 보기';

  @override
  String get aboutLicThirdSub => '내장 THIRD_PARTY_NOTICES.md 보기';

  @override
  String get aboutLicThirdTitle => '서드파티 오픈소스 고지';

  @override
  String get aboutLicViewMd => '서식 보기';

  @override
  String get aboutLicViewRaw => '원본 보기';

  @override
  String get aboutLicensesSub => 'MIT 라이선스 및 서드파티 고지';

  @override
  String get aboutLicensesTitle => '오픈소스 라이선스';

  @override
  String aboutNewVerFound(String ver, String time) {
    return '새 버전 $ver · $time';
  }

  @override
  String get aboutNoBrowserCopied => '브라우저를 열 수 없어 링크를 복사했습니다';

  @override
  String get aboutOpenCnReleases => '중국 미러 페이지';

  @override
  String get aboutOpenIssuesDirect => 'GitHub Issues 직접 열기';

  @override
  String get aboutOpenIssuesDirectSub => '버그 및 기능 제안 템플릿 열기';

  @override
  String get aboutOpenOfficialBtn => '공식 링크 열기';

  @override
  String get aboutOpenReleaseOne => 'Release 페이지 열기';

  @override
  String get aboutOpenReleasesAll => 'Releases 페이지 열기';

  @override
  String aboutOtherPlatforms(int count) {
    return '다른 플랫폼 ($count개)';
  }

  @override
  String aboutPillAbi(String abi) {
    return '아키텍처 $abi';
  }

  @override
  String aboutPillCurrent(String tag) {
    return '현재 $tag';
  }

  @override
  String aboutPillLatest(String tag) {
    return '최신 $tag';
  }

  @override
  String get aboutPillProxyDirect => '직접 연결';

  @override
  String get aboutPillProxySystem => '시스템 프록시';

  @override
  String get aboutPillProxyUpstream => '업스트림 프록시';

  @override
  String aboutPillPublished(String date) {
    return '배포 $date';
  }

  @override
  String aboutPillSource(String src) {
    return '소스 $src';
  }

  @override
  String get aboutPrivDiscBody =>
      'MIT 라이선스에 따라 보증 없이 제공됩니다. 소유하거나 승인된 기기 및 네트워크에서만 사용하세요.';

  @override
  String get aboutPrivDiscTitle => '라이선스 및 면책 조항';

  @override
  String get aboutPrivLocalBody =>
      '모든 캡처, 복호화 및 기록은 기본적으로 기기에만 저장되며 협업 모드에서는 페어링된 데스크톱으로만 전달됩니다.';

  @override
  String get aboutPrivLocalTitle => '로컬 캡처 및 업로드 없음';

  @override
  String get aboutPrivNoTelBody =>
      '광고 SDK, 분석, 충돌 수집 또는 추적 기능이 전혀 없습니다. 모든 설정은 기기 내부에만 저장됩니다.';

  @override
  String get aboutPrivNoTelTitle => '텔레메트리 및 광고 없음';

  @override
  String get aboutPrivPermBody =>
      '• VPN: 로컬 트래픽 캡처 및 분석.\n• 앱 목록: 앱별 필터 및 출처 표시.\n• 카메라: 데스크톱 QR 페어링 전용.\n• 오버레이/알림: 상태 표시 및 중단점 제어.';

  @override
  String get aboutPrivPermTitle => '시스템 권한 용도';

  @override
  String get aboutPrivSecSub => '취약점 제보 및 대응 절차';

  @override
  String get aboutPrivSecTitle => '보안 정책 보기 (SECURITY.md)';

  @override
  String get aboutPrivUpdBody =>
      '자동 확인이 켜져 있거나 수동 확인 시에만 api.github.com에 식별 정보 없이 읽기 전용 요청을 보냅니다.';

  @override
  String get aboutPrivUpdTitle => '업데이트 확인 네트워크 안내';

  @override
  String get aboutPrivacySub => '로컬 처리, 텔레메트리 없음 및 면책 조항';

  @override
  String get aboutPrivacyTitle => '개인정보 및 규정 준수';

  @override
  String get aboutRateLimited => '요청 한도 초과';

  @override
  String get aboutRecDownloads => '권장 다운로드(기기 아키텍처 일치)';

  @override
  String get aboutRecheck => '다시 확인';

  @override
  String get aboutRecommendedBadge => '권장';

  @override
  String get aboutReleaseNotesTitle => '릴리스 노트';

  @override
  String get aboutReleasesPage => 'Releases 페이지';

  @override
  String get aboutReleasesSub => '전체 버전, 체크섬 및 다운로드';

  @override
  String get aboutShaVerifiedBadge => 'SHA256 검증됨';

  @override
  String get aboutSourceLabel => '업데이트 소스';

  @override
  String get aboutSrcAuto => '자동';

  @override
  String get aboutSrcCn => '중국 미러';

  @override
  String get aboutSrcCustom => '사용자 지정 미러';

  @override
  String get aboutSrcGithub => 'GitHub 직접';

  @override
  String get aboutSrcNameCnb => 'CNB 미러';

  @override
  String get aboutSrcNameCustom => '사용자 지정 미러';

  @override
  String get aboutSrcNameGithub => 'GitHub 직접';

  @override
  String get aboutSrcNameGithubApi => 'GitHub API';

  @override
  String get aboutSrcNameGithubRaw => 'GitHub Raw';

  @override
  String get aboutSrcNameJsdelivrCdn => 'jsDelivr CDN';

  @override
  String get aboutSrcNameJsdelivrFastly => 'jsDelivr Fastly';

  @override
  String get aboutSrcNameMirror => '공개 미러';

  @override
  String get aboutSrcNamePages => 'GitHub Pages';

  @override
  String get aboutTitle => '정보';

  @override
  String get aboutUnsignedBadge => '미서명';

  @override
  String get aboutUnsignedWarn => '미서명 빌드는 정식 서명 버전 위에 덮어쓸 수 없습니다';

  @override
  String aboutUpToDate(String time) {
    return '최신 버전입니다 · $time';
  }

  @override
  String get aboutUpToDateTitle => '최신 버전입니다';

  @override
  String get aboutValDesktopCollab => '데스크톱 협업';

  @override
  String get aboutValLocalStandalone => '로컬 단독';

  @override
  String get aboutViewCurNotes => '현재 버전 릴리스 노트 보기';

  @override
  String aboutViewCurPkgs(int count) {
    return '다시 다운로드 / 패키지 보기 ($count개)';
  }

  @override
  String aboutViewNewVer(String ver) {
    return '$ver 보기';
  }

  @override
  String get accentBlue => '파랑';

  @override
  String get accentBrown => '갈색';

  @override
  String get accentChocolate => '초콜릿';

  @override
  String get accentCoral => '코랄';

  @override
  String get accentDefaultYellow => '앰버';

  @override
  String get accentForestGreen => '포레스트';

  @override
  String get accentGraphite => '그래파이트';

  @override
  String get accentGreen => '초록';

  @override
  String get accentIndigo => '인디고';

  @override
  String get accentOlive => '올리브';

  @override
  String get accentOrange => '주황';

  @override
  String get accentPink => '분홍';

  @override
  String get accentPurple => '보라';

  @override
  String get accentRed => '빨강';

  @override
  String get accentTeal => '청록';

  @override
  String get accentYellow => '노랑';

  @override
  String get appTagline => '오픈소스 크로스 플랫폼 HTTP/HTTPS 패킷 캡처 및 디버깅 도구';

  @override
  String get appFilterAllModeHint =>
      '현재 모든 앱을 캡처 중입니다(루프 방지를 위해 Qing 자체는 제외).\n특정 앱만 캡처하거나 제외하려면 모드를 전환하세요.';

  @override
  String get appFilterClearSelection => '선택 지우기';

  @override
  String get appFilterErrAllowlistEmpty =>
      '\'선택한 앱만\' 모드에서는 1개 이상 선택하거나 \'전체 앱\'으로 전환하세요';

  @override
  String get appFilterModeAll => '전체 앱';

  @override
  String get appFilterModeBlacklist => '선택 앱 제외';

  @override
  String get appFilterModeWhitelist => '선택한 앱만';

  @override
  String get appFilterReapplyFallback => 'VPN 권한 미완료 또는 재시작 미적용';

  @override
  String appFilterSaveErr(String err) {
    return '앱 필터 정책 저장 실패: $err';
  }

  @override
  String get appFilterSavedOnly => '앱 필터 정책 저장됨';

  @override
  String get appFilterSavedReapplied => '저장 및 VPN 재적용 완료';

  @override
  String appFilterSavedRestartFail(String err) {
    return '정책 저장됨, VPN 재시작 실패: $err';
  }

  @override
  String get appFilterSearchHint => '앱 이름 또는 패키지명 검색…';

  @override
  String appFilterSelectedAppsCount(int count) {
    return '$count개 앱 선택됨';
  }

  @override
  String get appFilterSystemApps => '시스템 앱';

  @override
  String get appFilterTitle => '앱별 캡처 필터';

  @override
  String get appearanceAccentButton => '강조 버튼 미리보기';

  @override
  String get appearanceAccentCustom => '사용자 지정';

  @override
  String get appearanceAccentHint =>
      '데스크톱 기본값인 앰버 #FCB334와 동일하며 플로팅 창 색상에도 즉시 반영됩니다.';

  @override
  String get appearanceAccentTitle => '강조 색상';

  @override
  String get appearanceCustomAccentError => '올바른 HEX 코드를 입력하세요 (예: #1e88e5)';

  @override
  String get appearanceCustomAccentLabel => 'HEX 색상 코드';

  @override
  String get appearanceCustomAccentTitle => '사용자 지정 강조 색상 (HEX)';

  @override
  String get appearanceLanguage => '언어';

  @override
  String get appearanceLanguageHint =>
      '\'시스템 설정 따르기\'는 기기 언어에 자동으로 맞춥니다(미지원 언어는 영어로 대체). 즉시 적용됩니다.';

  @override
  String get appearancePreview => '실시간 미리보기';

  @override
  String get appearanceThemeDark => '다크';

  @override
  String get appearanceThemeLight => '라이트';

  @override
  String get appearanceThemeMode => '테마 모드';

  @override
  String get appearanceThemeSystemHint =>
      '\'시스템 설정 따르기\'는 Android 라이트/다크 모드와 자동 동기화됩니다.';

  @override
  String get appearanceTitle => '모양 및 테마';

  @override
  String get breakpointAbortAllBtn => '모두 중단';

  @override
  String breakpointAbortAllMsg(int count) {
    return '대기 중인 $count개 요청을 모두 중단할까요?';
  }

  @override
  String get breakpointAbortAllTitle => '대기 중단점 모두 중단';

  @override
  String get breakpointAbortReq => '요청 중단';

  @override
  String get breakpointAbortShort => '중단';

  @override
  String breakpointAbortedCount(int count) {
    return '$count개 중단됨';
  }

  @override
  String get breakpointAbortedOne => '요청 중단됨';

  @override
  String get breakpointAddField => '필드 추가';

  @override
  String get breakpointAddParam => '파라미터 추가';

  @override
  String get breakpointAddShort => '추가';

  @override
  String get breakpointApplyReplace => '교체 적용';

  @override
  String get breakpointApplyResume => '적용 후 계속';

  @override
  String breakpointBatchDeleteMsg(int count) {
    return '선택한 $count개 규칙을 삭제할까요?';
  }

  @override
  String get breakpointBatchDeleteTitle => '일괄 삭제';

  @override
  String breakpointBodyFileReplaced(String name) {
    return '본문을 \"$name\"(으)로 교체함(계속 시 적용)';
  }

  @override
  String breakpointBodyMeta(String kind, String size, String repl) {
    return '본문: $kind · $size$repl';
  }

  @override
  String get breakpointBodyReplacedSuffix => ' · 파일 교체됨';

  @override
  String breakpointDefaultNamePrefix(String target) {
    return '중단점 $target';
  }

  @override
  String get breakpointDeleteFolderTip => '폴더 삭제(규칙을 루트로 이동)';

  @override
  String breakpointDeleteMsg(String title) {
    return '\"$title\"을 삭제할까요?';
  }

  @override
  String get breakpointDeleteRowTip => '행 삭제';

  @override
  String get breakpointDeleteTitle => '규칙 삭제';

  @override
  String breakpointDeletedCount(int count) {
    return '$count개 삭제됨';
  }

  @override
  String get breakpointDimAny => '기본(URL)';

  @override
  String get breakpointDimHost => '호스트만';

  @override
  String get breakpointDimRegex => '정규식';

  @override
  String get breakpointDimUrl => '전체 URL';

  @override
  String breakpointEditFormJsonTitle(String name) {
    return '폼 JSON \"$name\" 편집';
  }

  @override
  String get breakpointEditJsonTip => 'JSON으로 편집';

  @override
  String breakpointEditPartTitle(int idx, String name) {
    return '파트 #$idx$name 편집';
  }

  @override
  String get breakpointEditResume => '편집 후 계속';

  @override
  String get breakpointEditText => '텍스트 편집';

  @override
  String get breakpointEditorEditTitle => '중단점 규칙 편집';

  @override
  String get breakpointEditorNewTitle => '새 중단점 규칙';

  @override
  String get breakpointEmptyMasterOff => '중단점 마스터 스위치 꺼짐';

  @override
  String get breakpointEmptyNoPending => '대기 중인 중단점 없음';

  @override
  String breakpointEmptyPendingSub(int sec) {
    return '기본 타임아웃: $sec초(메뉴에서 변경 가능).\n백그라운드 일치 시 알림에서 계속/중단 가능';
  }

  @override
  String get breakpointEmptyResolvedHint => '최근 처리되거나 만료된 기록이 아래에 표시됩니다';

  @override
  String get breakpointEmptyRulesSub =>
      '아래 \'중단점 추가\'를 눌러 URL/정규식/필터 규칙을 추가하세요';

  @override
  String get breakpointEmptyRulesTitle => '중단점 규칙 없음';

  @override
  String get breakpointEnableWildcard => '와일드카드 사용(* / ?)';

  @override
  String get breakpointErrBytesFail => '바이트 로드 실패(타임아웃 가능)';

  @override
  String breakpointErrFilterSyntax(String err) {
    return '필터 오류: $err';
  }

  @override
  String get breakpointErrInvalidJson => '유효한 JSON이 아닙니다';

  @override
  String get breakpointErrNeedFilter => '고급 필터 표현식을 입력하세요';

  @override
  String get breakpointErrNeedPhase => '요청 또는 응답 중 하나 이상 선택하세요';

  @override
  String get breakpointErrNeedUrlMatch => 'URL 일치 패턴을 입력하세요';

  @override
  String get breakpointErrPartBytes => '파트 바이트 로드 실패';

  @override
  String get breakpointErrPartText => '파트 텍스트 로드 실패';

  @override
  String get breakpointErrPreviewFail => '미리보기 로드 실패(타임아웃 가능)';

  @override
  String get breakpointErrTextNotJson => '유효한 JSON이 아닙니다';

  @override
  String get breakpointExecTitleReq => '중단점 편집기 · 요청';

  @override
  String get breakpointExecTitleResp => '중단점 편집기 · 응답';

  @override
  String get breakpointExportBinary => '바이너리 내보내기';

  @override
  String breakpointExportedCount(int count) {
    return '중단점 규칙 $count개 내보냄';
  }

  @override
  String breakpointExportedFile(String name) {
    return '$name 내보내기 완료';
  }

  @override
  String get breakpointExtended60s => '대기 시간 +60초 연장됨';

  @override
  String get breakpointFallbackName => '중단점';

  @override
  String get breakpointFileFmtUnsupported => '지원되지 않는 파일 형식';

  @override
  String get breakpointFilterEnterExpr => '필터 표현식을 입력하세요';

  @override
  String get breakpointFilterExprHint =>
      '예: host == \"api.example.com\" && path contains \"/pay\"';

  @override
  String get breakpointFilterExprLabel => '필터 표현식 (Filter)';

  @override
  String get breakpointFilterValidOk => '표현식 구문 검사 통과';

  @override
  String get breakpointFirst64kText => '처음 64KB 텍스트';

  @override
  String get breakpointFmtEditJsonTip => 'JSON 서식 편집';

  @override
  String get breakpointFoldersSub => '생성, 일괄 전환, 이름 변경, 정렬 및 삭제';

  @override
  String get breakpointFoldersTitle => '중단점 폴더 관리';

  @override
  String breakpointFormFieldsSec(int count) {
    return '폼 필드 ($count) · 내장 JSON 편집 지원';
  }

  @override
  String get breakpointFormKvMode => '폼 모드';

  @override
  String get breakpointGone => '만료 또는 진행됨';

  @override
  String breakpointHeadersCountMode(String title, String mode) {
    return '$title ($mode)';
  }

  @override
  String breakpointHexTrunc(String shown, String total) {
    return '… (처음 $shown / 총 $total)';
  }

  @override
  String get breakpointHideHex => 'Hex 숨기기';

  @override
  String breakpointHitSeqFallback(int seq) {
    return '중단점 #$seq';
  }

  @override
  String get breakpointImageDecodeHint => '이미지 디코딩 실패. Hex 미리보기 또는 내보내기를 시도하세요';

  @override
  String breakpointImagePreviewSize(String size) {
    return '이미지 미리보기 ($size)';
  }

  @override
  String get breakpointImportEmpty => '가져올 유효한 중단점 규칙이 없습니다';

  @override
  String breakpointImportInvalidJson(String err) {
    return '파일이 유효한 JSON이 아닙니다: $err';
  }

  @override
  String get breakpointImportNoList => '파일에서 중단점 규칙 목록을 찾을 수 없습니다';

  @override
  String breakpointImportedCount(int count) {
    return '중단점 규칙 $count개 가져옴';
  }

  @override
  String get breakpointInterceptReq => '요청 단계 가로채기';

  @override
  String get breakpointInterceptResp => '응답 단계 가로채기';

  @override
  String get breakpointJsonFormat => 'JSON 서식';

  @override
  String get breakpointKeyHint => '키';

  @override
  String get breakpointLblReqUrl => '요청 URL';

  @override
  String get breakpointLblStatusCode => '상태 코드';

  @override
  String get breakpointLblStatusPhrase => '상태 문구 (예: OK)';

  @override
  String breakpointLoadErrEx(String err) {
    return '로드 오류: $err';
  }

  @override
  String get breakpointLoadErrLock => '로드 실패로 덮어쓰기 방지를 위해 저장이 잠겼습니다';

  @override
  String get breakpointLoadFailTitle => '로드 실패';

  @override
  String get breakpointMatchDimLabel => '일치 기준';

  @override
  String get breakpointMenuExport => '내보내기 (.config)';

  @override
  String get breakpointMenuImport => '가져오기 (.config)';

  @override
  String breakpointMenuTimeoutSec(int sec) {
    return '타임아웃 (${sec}s)';
  }

  @override
  String get breakpointModeAdvFilter => '고급 필터 표현식';

  @override
  String get breakpointModeStdUrl => '표준 URL 일치';

  @override
  String get breakpointModeText => '텍스트';

  @override
  String breakpointMoveToFolderTitle(int count) {
    return '규칙 $count개를 폴더로 이동';
  }

  @override
  String breakpointMultipartMeta(int count, String size) {
    return 'Multipart ($count · $size)';
  }

  @override
  String get breakpointNoFolders => '폴더 없음';

  @override
  String get breakpointNoMatchRulesSub => '검색어를 지우거나 폴더를 바꿔보세요';

  @override
  String get breakpointNoMatchRulesTitle => '일치하는 규칙 없음';

  @override
  String get breakpointNoQueryParams => 'Query 파라미터가 없습니다';

  @override
  String breakpointNonInlineBody(String kind, String ct, String size) {
    return '비인라인 본문($kind$ct, $size)';
  }

  @override
  String breakpointPartFileReplaced(int idx, String name) {
    return '파트 #$idx를 \"$name\"(으)로 교체함';
  }

  @override
  String get breakpointPartUpdated => '파트 업데이트됨(계속 시 적용)';

  @override
  String get breakpointPhaseReq => '요청 단계';

  @override
  String breakpointPhaseResp(int code) {
    return '응답 ($code)';
  }

  @override
  String get breakpointPickFileReplace => '파일 교체';

  @override
  String get breakpointPreviewImg => '이미지 보기';

  @override
  String get breakpointRawHeadersHint => '한 줄에 Key: Value';

  @override
  String get breakpointReadonly64kHint => '읽기 전용(처음 64KB, 계속 시 원본 유지):';

  @override
  String breakpointRecentResolvedSec(int count) {
    return '최근 처리 / 만료 ($count)';
  }

  @override
  String get breakpointRenameTitle => '중단점 이름 변경';

  @override
  String get breakpointReplaceFile => '파일 교체';

  @override
  String get breakpointReplaceImagePreview => '교체 이미지 미리보기';

  @override
  String get breakpointReplaceWhole => '전체 교체';

  @override
  String get breakpointReplaceWithLocal => '로컬 파일로 교체';

  @override
  String get breakpointReplacedTag => '교체됨';

  @override
  String breakpointReplacedWithLocalFile(String suffix) {
    return '로컬 파일로 본문 교체됨$suffix';
  }

  @override
  String get breakpointResetDefault60 => '기본값(60초)';

  @override
  String get breakpointResumeAllBtn => '모두 계속';

  @override
  String get breakpointResumeRaw => '계속 진행';

  @override
  String breakpointResumedCount(int count) {
    return '$count개 계속 진행됨';
  }

  @override
  String get breakpointResumedOne => '계속 진행됨';

  @override
  String get breakpointSaveBlocked => '로드되지 않아 저장이 차단되었습니다';

  @override
  String breakpointSaveErr(String err) {
    return '저장 실패: $err';
  }

  @override
  String get breakpointSaveRuleBtn => '규칙 저장';

  @override
  String get breakpointSearchHint => '이름, URL, 표현식 또는 폴더 검색…';

  @override
  String breakpointSelectedCount(int count) {
    return '$count개 선택됨';
  }

  @override
  String get breakpointShowHex => 'Hex 미리보기';

  @override
  String get breakpointStateAborted => '중단됨';

  @override
  String get breakpointStateResumed => '진행됨';

  @override
  String get breakpointStateTimeout => '만료됨';

  @override
  String get breakpointSwitchFormKv => '폼으로 전환';

  @override
  String get breakpointSwitchKvTable => '표로 전환';

  @override
  String get breakpointSwitchRawText => '원본 텍스트';

  @override
  String get breakpointSynced => '임시저장 동기화됨';

  @override
  String get breakpointSyncing => '동기화 중…';

  @override
  String breakpointTabPending(int count) {
    return '대기열 ($count)';
  }

  @override
  String breakpointTabRules(int count) {
    return '규칙 ($count)';
  }

  @override
  String get breakpointTabStatus => '상태';

  @override
  String get breakpointTabUrlParams => 'URL/파라미터';

  @override
  String get breakpointTapZoomImage => '탭하여 전체 화면 확대';

  @override
  String get breakpointTimeoutDesc =>
      '미처리 시 지정 시간 후 자동 계속됩니다(5~600초, 0=기본 60초)';

  @override
  String get breakpointTimeoutResetOk => '기본 타임아웃 60초로 복원됨';

  @override
  String get breakpointTimeoutSecLabel => '타임아웃 초';

  @override
  String breakpointTimeoutSetOk(int sec) {
    return '타임아웃이 $sec초로 설정됨';
  }

  @override
  String get breakpointTimeoutTitle => '기본 중단점 타임아웃';

  @override
  String get breakpointTitle => '중단점';

  @override
  String breakpointToggledCount(String state, int count) {
    return '중단점 $count개 $state';
  }

  @override
  String get breakpointUndo => '취소';

  @override
  String get breakpointUrlHostMatch => 'URL / 호스트 일치';

  @override
  String get breakpointValHint => '값';

  @override
  String get breakpointValidateExpr => '표현식 검증';

  @override
  String get breakpointValidating => '검사 중…';

  @override
  String breakpointWaitingCount(int count) {
    return '총 $count개 대기 중';
  }

  @override
  String get captureListAddManageDesktop => '데스크톱 추가 또는 관리';

  @override
  String get captureListAddNote => '메모 추가';

  @override
  String get captureListAllMarkedRead => '모두 읽음 처리됨';

  @override
  String get captureListAllMethods => '모든 메서드';

  @override
  String get captureListAppFilterTip => '앱별 캡처 필터';

  @override
  String get captureListApplyFilterSort => '필터 및 정렬 적용';

  @override
  String captureListArchiveFail(String err) {
    return '보관 실패: $err';
  }

  @override
  String captureListArchivedCount(String count) {
    return '$count개 기록에 보관됨';
  }

  @override
  String get captureListBarDiff => '비교';

  @override
  String get captureListBarHighlight => '강조';

  @override
  String get captureListBarMarkRead => '읽음';

  @override
  String get captureListBarSaveHistory => '저장';

  @override
  String captureListBatchDeleteMsg(int count) {
    return '선택한 $count개 트래픽을 삭제할까요? 되돌릴 수 없습니다';
  }

  @override
  String get captureListBatchDeleteTitle => '트래픽 일괄 삭제';

  @override
  String captureListBatchEditNoteTitle(int count) {
    return '메모 일괄 편집($count개)';
  }

  @override
  String captureListBatchHighlightSub(int count) {
    return '선택한 $count개 트래픽에 적용됩니다';
  }

  @override
  String get captureListBatchHighlightTitle => '강조 일괄 설정';

  @override
  String get captureListBatteryBannerNormal =>
      '화면 꺼짐 시 VPN 끊김 방지를 위해 배터리 최적화 제외를 권장합니다';

  @override
  String get captureListBatteryBannerRestricted =>
      '시스템이 백그라운드를 제한 중입니다. 제한 해제 및 배터리 최적화 제외를 켜세요';

  @override
  String captureListBpBannerPending(int count) {
    return '중단점 대기 중($count개) — 탭하여 처리';
  }

  @override
  String get captureListBtnStartCapture => '캡처 시작';

  @override
  String get captureListBtnStopCapture => '캡처 중지';

  @override
  String get captureListByAppLabel => '앱별';

  @override
  String get captureListCaCertMgmt => 'CA 인증서 관리';

  @override
  String get captureListCaseSensitive => '대소문자 구분 Aa';

  @override
  String get captureListCertMgmtBtn => '인증서 관리';

  @override
  String get captureListChipErr => '오류/4xx+';

  @override
  String get captureListChipHighlighted => '강조/메모';

  @override
  String get captureListChipIntercepted => '가로챔';

  @override
  String get captureListClearListFail => '목록 비우기 실패. 로컬 코어를 확인하세요';

  @override
  String captureListClearListMsg(int count) {
    return '캡처된 $count개 트래픽을 모두 지울까요?';
  }

  @override
  String get captureListClearListTitle => '트래픽 목록 비우기';

  @override
  String get captureListClearSelHighlight => '강조 지우기';

  @override
  String get captureListCollabDesktopBtn => '데스크톱 협업';

  @override
  String get captureListCollabDisconnected => '협업 연결 끊김';

  @override
  String get captureListCollabExplain =>
      '협업 모드에서는 앱 패키지명과 함께 데스크톱 qing으로 전달되며 캡처 시작 시 데스크톱 캡처도 자동으로 켭니다.';

  @override
  String get captureListCollabForwardErr => '협업 전달 오류(복구 대기)';

  @override
  String get captureListCollabForwarding => '데스크톱으로 전달 중';

  @override
  String get captureListCollabHealthy => '데스크톱 연결 정상 · 자동 보호 중';

  @override
  String get captureListCollabNotConfigured => '협업/외부 프록시 주소 미설정';

  @override
  String get captureListCollabReady => '협업 모드 준비됨';

  @override
  String get captureListCollabReconnecting => '데스크톱 자동 재연결 중…';

  @override
  String get captureListCollabRestored => '데스크톱 협업 캡처 복구됨';

  @override
  String get captureListCollabStopped => '데스크톱 캡처 중지됨';

  @override
  String get captureListCollabTokenInvalid => '재페어링 필요';

  @override
  String get captureListComboSub => '다중 조건 필터 및 저장된 필터 동기화';

  @override
  String get captureListComboTitle => '필터 및 정렬';

  @override
  String get captureListCopiedFullUrl => '전체 URL 복사됨';

  @override
  String get captureListCopyFullUrl => '전체 URL 복사';

  @override
  String get captureListDeepSearchHint => '예: token, userId, ^https://api\\.';

  @override
  String get captureListDeepSearchLabel => '키워드 / 정규식 / 와일드카드';

  @override
  String get captureListDeepSearchSub => '헤더/본문, 정규식 및 제외 검색 지원';

  @override
  String captureListDeepSearchSummary(
    String field,
    String neg,
    int count,
    String trunc,
  ) {
    return '전체 검색: $field$neg · $count개$trunc';
  }

  @override
  String get captureListDeepSearchTip => '전체 검색(헤더/본문/정규식)';

  @override
  String get captureListDeepSearchTitle => '코어 전체 텍스트 검색';

  @override
  String get captureListDeepSearching => '코어에서 전체 검색 중…';

  @override
  String captureListDeletedFlowsCount(int count) {
    return '$count개 삭제됨';
  }

  @override
  String get captureListDiffBaseSetTip => '기준 설정됨. 다른 트래픽을 길게 눌러 비교하세요';

  @override
  String get captureListDiffMissing => '선택한 트래픽이 존재하지 않습니다';

  @override
  String get captureListDiffWithBase => '기준과 비교(Diff)';

  @override
  String get captureListEditNoteHint => '메모 입력(비우면 삭제)';

  @override
  String get captureListEditNoteTitle => '트래픽 메모 편집';

  @override
  String get captureListEditReplay => '편집 후 재전송';

  @override
  String get captureListEmptyIdleSub => '루트 불필요 단독 캡처, 데스크톱 협업 및 빠른 타일 지원';

  @override
  String get captureListEmptyIdleTitle => '아래 \'캡처 시작\' 또는 빠른 타일을 눌러 시작하세요';

  @override
  String get captureListEmptyListeningSub =>
      '브라우저나 앱에서 요청하면 실시간으로 표시됩니다.\nHTTPS 복호화는 인증서 탭에서 루트 CA를 설치하세요';

  @override
  String get captureListEmptyListeningTitle => '트래픽 수신 대기 중…';

  @override
  String get captureListEnterBatchMenu => '다중 선택 모드';

  @override
  String captureListErrCountBadge(int count) {
    return '$count 오류';
  }

  @override
  String captureListExportFailErr(String err) {
    return '내보내기 실패: $err';
  }

  @override
  String get captureListExportFlowFail => '.flow 내보내기 실패';

  @override
  String get captureListExportFlowSub => '강조, 메모, WS/SSE 메타데이터 보존';

  @override
  String captureListExportFlowTitleCount(int count) {
    return '.flow 내보내기($count개)';
  }

  @override
  String get captureListExportHarFail => 'HAR 내보내기 실패';

  @override
  String get captureListExportHarSub => '표준 형식';

  @override
  String captureListExportHarTitleCount(int count) {
    return 'HAR 1.2 내보내기($count개)';
  }

  @override
  String get captureListExportSingleMenu => 'HAR / .flow 내보내기';

  @override
  String captureListExportedFlowShared(int count) {
    return '$count개 .flow 내보내기 완료';
  }

  @override
  String captureListExportedHarShared(int count) {
    return '$count개 HAR 내보내기 완료';
  }

  @override
  String get captureListExtForwarding => '외부 프록시로 전달 중';

  @override
  String get captureListExtHealthy => '외부 프록시 전달 중(상태 확인 안 함)';

  @override
  String get captureListExtProxyErr => '외부 프록시 전달 오류';

  @override
  String get captureListExtReady => '외부 프록시 준비됨';

  @override
  String get captureListFieldAll => '모든 필드';

  @override
  String get captureListFieldRemark => '메모';

  @override
  String get captureListFieldReqBody => '요청 본문';

  @override
  String get captureListFieldReqHeader => '요청 헤더';

  @override
  String get captureListFieldRespBody => '응답 본문';

  @override
  String get captureListFieldRespHeader => '응답 헤더';

  @override
  String get captureListFieldUrl => 'URL / 경로';

  @override
  String get captureListFilterExprHint =>
      '필터: host:api method:POST status:>=400';

  @override
  String get captureListFilterSort => '필터/정렬';

  @override
  String captureListFilterSortCount(int count) {
    return '필터/정렬 ($count)';
  }

  @override
  String get captureListGenCodeMenu => '코드 생성(cURL / Python / Go / JS)';

  @override
  String get captureListGoPairDesktop => '데스크톱 페어링';

  @override
  String get captureListGoRePairBtn => '다시 스캔하여 페어링';

  @override
  String get captureListHighlightCleared => '강조 해제됨';

  @override
  String get captureListHighlightFail => '강조 설정 실패';

  @override
  String captureListHighlightMarked(String label) {
    return '$label(으)로 표시됨';
  }

  @override
  String get captureListKernelStartErr => '로컬 코어 시작 오류';

  @override
  String captureListLastStartErr(String err) {
    return '이전 시작 오류: $err';
  }

  @override
  String get captureListManageDesktopBtn => '데스크톱 관리';

  @override
  String get captureListMarkRead => '읽음으로 표시';

  @override
  String captureListMarkedReadCount(int count) {
    return '$count개 읽음 처리됨';
  }

  @override
  String get captureListMatchContains => '포함';

  @override
  String get captureListMatchRegex => '정규식 .*';

  @override
  String get captureListMatchWildcard => '와일드카드 * ?';

  @override
  String get captureListMenuAutoHighlight => '자동 강조 규칙';

  @override
  String get captureListMenuBatchSelect => '다중 선택';

  @override
  String get captureListMenuClearList => '현재 목록 비우기';

  @override
  String get captureListMenuComposer => 'REST 요청 작성기';

  @override
  String get captureListMenuDomainTree => '도메인 트리 보기';

  @override
  String get captureListMenuFlatList => '일반 목록으로 전환';

  @override
  String get captureListMenuHighlightTitle => '강조 색상';

  @override
  String get captureListMenuHistoryHar => '기록 및 HAR';

  @override
  String get captureListMenuMarkAllRead => '모두 읽음으로 표시';

  @override
  String get captureListMenuPauseUi => '목록 갱신 일시중지';

  @override
  String get captureListMenuResumeUi => '목록 갱신 재개';

  @override
  String get captureListMethodLabel => '메서드';

  @override
  String get captureListModeCollabFull => '데스크톱 협업 모드';

  @override
  String get captureListModeCollabSub => 'PC용 qing으로 전달(페어링 필요)';

  @override
  String captureListModeCollabTitle(String name) {
    return '협업 · $name';
  }

  @override
  String get captureListModeStandaloneFull => '단독 캡처 모드';

  @override
  String get captureListModeStandaloneSub => '기기 루트 CA로 복호화하여 실시간 분석';

  @override
  String get captureListModeStandaloneTitle => '단독 캡처';

  @override
  String get captureListModeUnpaired => '미연결';

  @override
  String get captureListNegateMatch => '일치 제외 !';

  @override
  String get captureListNewBreakpoint => '중단점 추가';

  @override
  String get captureListNewGateway => '게이트웨이 추가';

  @override
  String get captureListNewRewrite => '재작성 추가';

  @override
  String get captureListNewThrottle => '스로틀링 추가';

  @override
  String captureListNoMatchSub(int count) {
    return '$count개 수집됨. 검색어를 지우거나 필터를 초기화하세요';
  }

  @override
  String get captureListNoMatchTitle => '조건에 맞는 트래픽 없음';

  @override
  String get captureListNoSavedFilters => '저장된 조건 없음';

  @override
  String get captureListNoteCleared => '메모 삭제됨';

  @override
  String get captureListNoteSaved => '메모 저장됨';

  @override
  String get captureListOverlayCloseTip => '오버레이 닫기';

  @override
  String get captureListOverlayOpenTip => '오버레이 열기';

  @override
  String get captureListOverlayPermFirst => '먼저 오버레이 권한을 허용하세요';

  @override
  String captureListPairedDesktopsCount(int count) {
    return '페어링된 데스크톱 ($count)';
  }

  @override
  String captureListPausedBannerBuffered(int count, String overflow) {
    return '일시중지됨 · $count개 대기$overflow';
  }

  @override
  String get captureListPausedBannerIdle => '화면 갱신 일시중지됨(백그라운드 수집 중)';

  @override
  String get captureListPausedOverflow => '(한도 도달)';

  @override
  String get captureListPickModeTitle => '실행 모드 및 데스크톱 선택';

  @override
  String get captureListQuickRuleHeader => '빠른 규칙 생성(URL/호스트 자동 입력)';

  @override
  String get captureListReconnectWakeBtn => '재연결 / 데스크톱 깨우기';

  @override
  String get captureListReconnectingShort => '재연결 중…';

  @override
  String get captureListRefreshListErr => '목록 새로고침 실패';

  @override
  String captureListReplayFail(String err) {
    return '재전송 실패: $err';
  }

  @override
  String get captureListReplayNow => '요청 재전송';

  @override
  String captureListReplayOk(int code) {
    return '재전송 성공 ($code)';
  }

  @override
  String get captureListRerefresh => '다시 새로고침';

  @override
  String get captureListReset => '초기화';

  @override
  String get captureListResetAllFilters => '모든 필터 초기화';

  @override
  String get captureListRestartKernel => '코어 재시작';

  @override
  String get captureListResume => '재개';

  @override
  String get captureListRunDeepSearch => '지금 검색';

  @override
  String get captureListSavedFilterNameHint => '현재 검색/필터를 저장할 이름';

  @override
  String get captureListSavedFilterNeedBoth => '이름과 검색어를 모두 입력하세요';

  @override
  String get captureListSavedFiltersTitle => '저장된 필터(/api/listui)';

  @override
  String get captureListSearchHint => 'URL, 호스트, 메서드, 상태, 메모 또는 앱 검색…';

  @override
  String get captureListSearchMatchMode => '일치 방식';

  @override
  String get captureListSearchNegateTag => ' · 제외';

  @override
  String get captureListSearchScope => '검색 범위';

  @override
  String get captureListSearchTruncTag => '(잘림)';

  @override
  String get captureListSecContentType => '콘텐츠 유형(다중)';

  @override
  String get captureListSecProtocol => '프로토콜(다중)';

  @override
  String get captureListSecSort => '정렬 기준';

  @override
  String get captureListSecStatus => '상태 코드 범위(다중)';

  @override
  String captureListSelectedFlowsCount(int count) {
    return '$count개 선택됨';
  }

  @override
  String get captureListSetDiffBase => '비교 기준으로 설정';

  @override
  String get captureListSingleDeleteMsg => '이 트래픽을 삭제할까요? 되돌릴 수 없습니다';

  @override
  String get captureListSingleDeleteTitle => '트래픽 삭제';

  @override
  String get captureListSortDurDesc => '지연 긴 순';

  @override
  String get captureListSortSizeDesc => '크기 큰 순';

  @override
  String get captureListSortStatusDesc => '상태 코드 내림차순';

  @override
  String get captureListSortTimeAsc => '오래된순';

  @override
  String get captureListSortTimeDesc => '최신순';

  @override
  String get captureListStatusErr => '오류';

  @override
  String get captureListSwitchFilterExprTip => 'Filter 표현식으로 전환';

  @override
  String get captureListSwitchManageDesktop => '데스크톱 전환 / 관리';

  @override
  String get captureListSwitchNormalSearchTip => '일반 검색으로 전환';

  @override
  String get captureListSwitchedFilterExpr =>
      'Filter 표현식 모드 켜짐(host:/method:/status:/path:/type:/app:/- 지원)';

  @override
  String get captureListSwitchedNormalSearch => '일반 키워드 검색으로 전환됨';

  @override
  String get captureListTypeBinary => '바이너리/Proto';

  @override
  String get captureListTypeForm => '폼';

  @override
  String get captureListTypeImage => '이미지';

  @override
  String get captureListUnmarkRead => '읽지 않음으로 표시';

  @override
  String get captureSettingsAntiCache => '안티 캐시 (Anti-Cache)';

  @override
  String get captureSettingsAntiCacheSub => '요청 캐시 헤더를 제거하여 항상 최신 응답 수신';

  @override
  String get captureSettingsAutoDecrypt => 'HTTPS 자동 복호화 (MITM)';

  @override
  String get captureSettingsAutoDecryptOnSub => '설치된 루트 CA로 HTTPS를 실시간 복호화합니다';

  @override
  String get captureSettingsAutoRead => '상세 보기 시 자동 읽음 처리';

  @override
  String get captureSettingsAutoReadSub => '트래픽 상세 화면을 열면 자동으로 읽음 표시합니다';

  @override
  String get captureSettingsAutoSaveHistory => '기록 자동 저장';

  @override
  String get captureSettingsAutoSaveHistorySub =>
      '단독 캡처 시 30초마다 저장 및 중지 시 보관(시크릿 시 비활성)';

  @override
  String get captureSettingsCoreNotReadyCollab =>
      '협업 모드입니다. 아래 항목은 로컬 단독 캡처 시작 후 적용됩니다';

  @override
  String get captureSettingsCoreNotReadyLocal =>
      '프로토콜 및 세션 옵션은 로컬 캡처 시작 후 변경할 수 있습니다';

  @override
  String get captureSettingsCoreNotReadyTitle => '로컬 코어 미시작';

  @override
  String get captureSettingsDataDirTitle => '데이터 저장 디렉터리';

  @override
  String captureSettingsDiskSummary(
    String total,
    String bodies,
    String history,
  ) {
    return '현재 디스크 사용량: $total(본문 $bodies · 기록 $history)';
  }

  @override
  String get captureSettingsH2 => 'HTTP/2 지원 활성화';

  @override
  String get captureSettingsH2Sub => 'H2 다중화 및 WebSocket over H2 지원';

  @override
  String get captureSettingsIncognito => '시크릿 모드';

  @override
  String get captureSettingsIncognitoSub => '민감한 기록 및 본문 캐시를 디스크에 저장하지 않습니다';

  @override
  String get captureSettingsLimit10k => '1만 개';

  @override
  String get captureSettingsLimit50k => '5만 개';

  @override
  String get captureSettingsLimit5k => '5천 개';

  @override
  String get captureSettingsLimitUnlimited => '무제한';

  @override
  String get captureSettingsMaxFlows => '메모리 최대 보관 세션 수';

  @override
  String get captureSettingsMaxFlowsSub => '상한 초과 시 오래된 세션부터 제거해 메모리 사용을 줄입니다';

  @override
  String get captureSettingsNeedCoreAdjust => '로컬 코어 준비 후 조정 가능';

  @override
  String get captureSettingsNeedCoreSub => '로컬 내장 코어 준비 후 적용';

  @override
  String get captureSettingsOpenHistory => '기록 관리 열기';

  @override
  String get captureSettingsOpenHistorySub =>
      '아카이브 보기, 검색, HAR/.flow 가져오기/내보내기 및 정리';

  @override
  String get captureSettingsRefreshTip => '코어 설정 새로고침';

  @override
  String captureSettingsRetentionSub(String label) {
    return '현재: $label · 별표 항목 제외';
  }

  @override
  String get captureSettingsRetentionTitle => '기록 자동 보관 기간';

  @override
  String get captureSettingsSaveCfgFail => '코어 설정 저장 실패. 로컬 코어 상태를 확인하세요';

  @override
  String get captureSettingsSaveHttpsFail => 'HTTPS 자동 복호화 저장 실패. 코어 상태를 확인하세요';

  @override
  String get captureSettingsSecBasic => '기본 캡처 및 읽기';

  @override
  String get captureSettingsSecCacheSticky => '캐시 및 세션 유지';

  @override
  String get captureSettingsSecHistory => '기록 및 저장소';

  @override
  String get captureSettingsSecMemory => '메모리 및 세션 제한';

  @override
  String get captureSettingsSecProto => '프로토콜 및 TLS';

  @override
  String get captureSettingsSkipVerify => '업스트림 인증서 검증 무시';

  @override
  String get captureSettingsSkipVerifySub => '자체 서명/테스트 업스트림 인증서를 허용하고 상세에서 경고';

  @override
  String get captureSettingsStickyAuth => 'Authorization 기억 및 자동 전송';

  @override
  String get captureSettingsStickyClearBtn => '저장소 비우기';

  @override
  String get captureSettingsStickyClearFail => '비우기 실패';

  @override
  String get captureSettingsStickyCleared => 'Sticky 저장소 비움';

  @override
  String get captureSettingsStickyCookie => 'Cookie 기억 및 자동 전송';

  @override
  String get captureSettingsStickyEntrySub => '저장 상태 확인, 대상 도메인 설정 또는 비우기';

  @override
  String get captureSettingsStickyHosts => '대상 도메인(쉼표 구분, 비우면 전체)';

  @override
  String get captureSettingsStickySaved => '세션 유지 설정 저장됨';

  @override
  String captureSettingsStickySub(int cookies, int auths) {
    return '메모리 저장: Cookie $cookies개 · 인증 도메인 $auths개';
  }

  @override
  String get captureSettingsStickyTitle => 'Sticky Cookie / Auth(세션 유지)';

  @override
  String get captureSettingsStripAltSvc => 'Alt-Svc 제거(HTTP/3 업그레이드 억제)';

  @override
  String get captureSettingsStripAltSvcSub =>
      '응답 Alt-Svc 헤더를 제거해 QUIC 우회를 방지합니다';

  @override
  String get captureSettingsTitle => '캡처 및 프로토콜';

  @override
  String get captureSettingsTlsLegacy => '구형 TLS 1.0 / 1.1 호환';

  @override
  String get captureSettingsTlsLegacySub => '구형 서버 핸드셰이크 실패 디버깅 시에만 켜세요';

  @override
  String get certBadgeModule => '모듈 적용';

  @override
  String get certBadgeNotInstalled => '미설치';

  @override
  String get certBadgeSystem => '시스템 적용';

  @override
  String get certBadgeUser => '사용자만';

  @override
  String certCleanAllStaleMsg(int count) {
    return '만료/고아 인증서 $count개를 모두 삭제할까요?';
  }

  @override
  String get certCleanOrphanBtn => '고아 인증서 정리';

  @override
  String certCleanStaleDesc(int count) {
    return '만료/고아 인증서 $count개를 정리합니다(사용 중인 CA는 유지):';
  }

  @override
  String get certCleanStaleShortTitle => '만료 인증서 정리';

  @override
  String get certCleanStaleTitle => '만료/고아 인증서 정리';

  @override
  String get certConfirmClean => '정리 확인';

  @override
  String get certCopiedSha256 => 'SHA-256 지문 복사됨';

  @override
  String certDeleteErr(String err) {
    return '삭제 실패: $err';
  }

  @override
  String get certDeleteThisCert => '인증서 삭제';

  @override
  String get certDeleteTitle => '인증서 삭제';

  @override
  String get certDeletedOne => '인증서 삭제됨';

  @override
  String get certDetailsSubHint => '지문 확인 및 모듈 인증서 관리';

  @override
  String certDetailsSubMeta(String file, String date) {
    return '$file · 만료 $date';
  }

  @override
  String get certDetailsTitle => '로컬 인증서 상세 및 공존 목록';

  @override
  String get certExpiredShort => '만료됨';

  @override
  String certExpiresTag(String date, String tag) {
    return '만료 $date · $tag';
  }

  @override
  String get certExportP12Btn => 'P12 내보내기';

  @override
  String certExportP12Ex(String err) {
    return 'P12 내보내기 오류: $err';
  }

  @override
  String get certExportP12Fail => 'P12 내보내기 실패. 코어 상태를 확인하세요';

  @override
  String certExportedDeskMsg(String name) {
    return '\"$name\" 인증서 내보냄. 시스템 창에서 설치하세요';
  }

  @override
  String certExportedLocalMsg(String path) {
    return '로컬 인증서를 $path에 내보냈습니다. 시스템 창에서 설치하세요';
  }

  @override
  String get certExportedP12 => 'qing-ca.p12 내보내기 및 공유 열림';

  @override
  String get certFlashModule => '모듈 플래싱';

  @override
  String get certForceDeleteBtn => '강제 삭제';

  @override
  String get certForceDeleteShort => '활성 인증서 강제 삭제';

  @override
  String get certForceDeleteTitle => '위험: 활성 루트 CA 강제 삭제';

  @override
  String certForceDeleteWarn(String cn, String file, String role) {
    return '경고: \"$cn\"($file)는 사용 중인 $role입니다.\n\n강제 삭제 시 HTTPS 복호화가 즉시 중단됩니다. 계속할까요?';
  }

  @override
  String get certHotAppendModule => '모듈에 추가';

  @override
  String get certInstallDeskFail => '데스크톱 인증서 설치 실패';

  @override
  String certInstallFailErr(String err) {
    return '설치 실패: $err';
  }

  @override
  String certInstalledDeskOk(String name) {
    return '\"$name\" 인증서 설치 완료';
  }

  @override
  String get certLocalAvailableTag => '단독 사용 가능';

  @override
  String get certLocalCaShort => '로컬 인증서';

  @override
  String get certLocalCardDesc =>
      '단독 모드 HTTPS 복호화 전용입니다. 모듈 사용 시 여러 데스크톱 CA와 공존합니다';

  @override
  String get certLocalCardTitle => '기기 로컬 루트 CA';

  @override
  String get certLocalDecoupledNote =>
      '단독 모드는 기기 전용 루트 CA를 사용하며 데스크톱 CA와 공존합니다';

  @override
  String get certLocalExpiredWarn => '로컬 루트 CA가 만료되었습니다. 다시 생성하고 설치하세요';

  @override
  String get certLocalReady => '로컬 독립 인증서 준비됨';

  @override
  String get certManualRebootHint => '수동으로 재부팅해 주세요';

  @override
  String get certModOpFail => '인증서 모듈 작업 실패';

  @override
  String get certModOpOk => '인증서 모듈 작업 성공';

  @override
  String certModuleActiveVer(String ver) {
    return '모듈 적용됨 ($ver)';
  }

  @override
  String certModuleCertsSec(int count) {
    return '모듈 내 공존 인증서 ($count)';
  }

  @override
  String get certModuleNotMounted => '모듈이 있지만 마운트되지 않았습니다. 재부팅하거나 다시 적용하세요';

  @override
  String get certModuleRebootHint => '모듈 플래싱 완료. 재부팅 후 영구 적용됩니다';

  @override
  String get certNoRootDetected => '루트 미감지';

  @override
  String get certNoStale => '정리할 만료/고아 인증서가 없습니다';

  @override
  String get certNoSuHint => 'su 미감지 시 Magisk/KernelSU/에뮬레이터에서 루트 권한을 허용하세요';

  @override
  String certNormalDeleteMsg(String cn, String file, String role) {
    return '\"$cn\"($file · $role)를 영구 삭제할까요?';
  }

  @override
  String get certOneTapClean => '모두 정리';

  @override
  String get certOpt1Desc =>
      'qing-cert-magisk 모듈로 여러 CA가 공존하며 1회 재부팅 후 즉시 반영됩니다.';

  @override
  String certOpt1FlashBtn(String ver) {
    return '모듈 플래싱 및 로컬 CA 내장($ver)';
  }

  @override
  String get certOpt1HotAddBtn => '재부팅 없이 로컬 CA 모듈에 추가';

  @override
  String get certOpt1Title => '방법 1: 인증서 모듈(권장 · 공존)';

  @override
  String get certOpt1UpgradeBtn => '모듈 업그레이드 및 로컬 CA 추가';

  @override
  String get certOpt2BtnNoSu => '루트 주입 시도(su 미감지)';

  @override
  String get certOpt2BtnReady => '루트로 시스템 인증서 주입';

  @override
  String get certOpt2Desc => '시스템 저장소에 직접 주입(Android 14+ APEX 지원, 재부팅 불필요)';

  @override
  String get certOpt2Title => '방법 2: 루트 시스템 직접 설치(임시)';

  @override
  String get certOpt3Btn => '사용자 인증서 설치 (.crt)';

  @override
  String get certOpt3Desc => '브라우저 및 사용자 CA를 신뢰하는 디버그 앱용. 설치기를 실행합니다';

  @override
  String get certOpt3Title => '방법 3: 루트 불필요 사용자 인증서';

  @override
  String get certPairedDeskSec => '페어링된 데스크톱 CA(공존)';

  @override
  String get certPairedDeskSub => '협업 HTTPS 복호화에 필요';

  @override
  String get certPermanentTag => '영구 적용';

  @override
  String get certRebootBtn => '재부팅';

  @override
  String get certRebootMsg => '인증서 모듈 활성화를 위해 지금 재부팅할까요?';

  @override
  String get certRebootTitle => '지금 재부팅';

  @override
  String get certRefreshStatusTip => '인증서 상태 다시 확인';

  @override
  String get certRegenBtn => '재생성';

  @override
  String certRegenFail(String err) {
    return '재생성 실패: $err';
  }

  @override
  String get certRegenFullBtn => '루트 CA 재생성';

  @override
  String get certRegenMsg => '재생성 시 기존 CA가 즉시 만료되며 HTTPS 복호화를 위해 재설치해야 합니다';

  @override
  String get certRegenOk => '재생성됨. 인증서를 다시 설치하세요';

  @override
  String get certRegenTitle => '로컬 루트 CA 재생성';

  @override
  String get certRoleExpired => '만료된 인증서';

  @override
  String get certRoleLocal => '현재 로컬 루트 CA';

  @override
  String certRolePairedDesk(String name) {
    return '페어링된 데스크톱 CA($name)';
  }

  @override
  String get certRoleStale => '고아 인증서';

  @override
  String get certRoleThirdParty => '타사 인증서';

  @override
  String get certRootInstallFail => '루트 설치 실패';

  @override
  String get certRootSystemBtn => '루트 시스템 설치';

  @override
  String get certRowModuleHasLocal => '인증서 모듈(로컬 CA 포함)';

  @override
  String get certRowSystemVerified => '시스템 CA(SHA-256 확인)';

  @override
  String get certRowUserCa => '사용자 CA(일부 앱 미신뢰)';

  @override
  String certSha256TapCopy(String sha) {
    return 'SHA-256(탭하여 복사): $sha';
  }

  @override
  String certStaleBanner(int count) {
    return '만료/고아 인증서 $count개 발견';
  }

  @override
  String certStaleItemMeta(String cn, String file, String date, String state) {
    return '$cn ($file) · 만료 $date · $state';
  }

  @override
  String get certStaleOrphanTag => '고아/구형';

  @override
  String certSysFileLabel(String file) {
    return '시스템 인증서 파일명: $file';
  }

  @override
  String get certSysInstallOk => '시스템 인증서 설치 완료';

  @override
  String get certSystemActiveVerified => '시스템 CA 적용됨(SHA-256 확인됨)';

  @override
  String get certTitle => 'CA 인증서 관리';

  @override
  String get certUserCertBtn => '사용자 인증서';

  @override
  String get collabActiveTag => '활성';

  @override
  String get collabAddTargetDesc =>
      '토큰 불필요. IP:포트 또는 QR로 Qing 데스크톱을 자동 인식하거나 일반 HTTP 프록시로 저장합니다.';

  @override
  String get collabAddTargetTitle => '협업 / 외부 프록시 추가';

  @override
  String get collabAddrHint => '예: 192.168.1.100:8888';

  @override
  String get collabAddrLabel => '프록시 주소 (IP:포트)';

  @override
  String collabAppsSynced(String apps, String icons) {
    return '동기화됨(앱 $apps개 / 아이콘 $icons개)';
  }

  @override
  String collabAppsUpToDate(String count) {
    return '앱 및 아이콘이 최신 상태입니다($count개)';
  }

  @override
  String get collabBroadcastingHint => 'LAN에서 데스크톱 qing 검색 중…';

  @override
  String get collabCaActiveNote => ' · 루트 CA가 이미 모듈에 적용됨';

  @override
  String get collabCaAutoAddedNote => ' · 루트 CA를 모듈에 자동 추가함(재부팅 불필요)';

  @override
  String get collabCaNeedInstallNote => ' · HTTPS 복호화를 위해 인증서 탭에서 루트 CA를 설치하세요';

  @override
  String get collabConnectBtn => '연결';

  @override
  String get collabConnectSaveBtn => '연결 및 저장';

  @override
  String collabConnectedDeskMsg(String name, String hint, String cert) {
    return 'Qing 데스크톱 연결됨: $name · $hint$cert';
  }

  @override
  String get collabCurrentActionsSec => '현재 협업 작업';

  @override
  String get collabCustomNameHint => '예: 회사 PC / 집 노트북';

  @override
  String get collabCustomNameLabel => '사용자 지정 이름(비우면 기본값)';

  @override
  String get collabCustomNameTip => '이름 변경';

  @override
  String get collabCustomNameTitle => '데스크톱 이름 지정';

  @override
  String collabDefaultNameInfo(String name) {
    return '기본 이름: $name';
  }

  @override
  String get collabDeskCapturing => '데스크톱 캡처 실행 중';

  @override
  String get collabDeskStoppedHint => '데스크톱 캡처 중지됨(캡처 시작 시 자동 실행 시도)';

  @override
  String get collabDiscStateIdle => '대기 중';

  @override
  String get collabDiscStateRun => '캡처 중';

  @override
  String get collabErrInvalidAddr => '유효한 IP:포트를 입력하거나 QR 코드를 스캔하세요';

  @override
  String get collabErrNeedPort => '포트를 포함한 전체 주소를 입력하세요(예: 192.168.1.100:8888)';

  @override
  String get collabLanDiscoveryTitle => 'LAN 자동 검색';

  @override
  String get collabNoLanFound => '검색된 데스크톱이 없습니다. PC qing 실행 확인 또는 직접 입력하세요';

  @override
  String get collabNoteNameHint => '예: 개발 PC(비우면 자동)';

  @override
  String get collabNoteNameLabel => '별칭(선택)';

  @override
  String collabOrigName(String name) {
    return '원래 이름: $name';
  }

  @override
  String collabPushFail(String err) {
    return '전송 실패: $err';
  }

  @override
  String get collabRefreshLanTip => 'LAN 검색 새로고침';

  @override
  String get collabRemoveBtn => '제거';

  @override
  String get collabRemoveDesktopTip => '제거';

  @override
  String collabRemoveErr(String err) {
    return '제거 실패: $err';
  }

  @override
  String collabRemoveMsg(String name, String addr) {
    return '\"$name\"($addr)을 제거할까요?';
  }

  @override
  String get collabRemoveTitle => '데스크톱 제거';

  @override
  String collabRemovedFail(String name) {
    return '\"$name\" 제거 실패';
  }

  @override
  String collabRemovedOk(String name) {
    return '\"$name\" 제거됨';
  }

  @override
  String get collabRenameFail => '이름 변경 실패';

  @override
  String get collabRescan => '다시 스캔';

  @override
  String get collabRestoreDefault => '기본값 복원';

  @override
  String get collabRestoredDefaultName => '기본 이름 복원됨';

  @override
  String get collabResyncAppsSub => '자동 증분 동기화 켜짐. 탭하여 전체 새로고침';

  @override
  String collabResyncAppsTitle(String name) {
    return '\"$name\"에 앱 및 아이콘 다시 동기화';
  }

  @override
  String collabSavedExtMsg(String name, String addr) {
    return '외부 프록시로 저장됨: $name($addr). 캡처 시작을 눌러 트래픽을 전달하세요';
  }

  @override
  String collabSavedExtToast(String name) {
    return '외부 프록시 \"$name\"(으)로 전환됨';
  }

  @override
  String collabSavedSwitchToast(String name) {
    return '\"$name\"(으)로 전환됨';
  }

  @override
  String collabSavedTargetsCount(int count) {
    return '저장된 대상 ($count)';
  }

  @override
  String get collabScanQrBtn => '데스크톱 QR 코드 스캔';

  @override
  String get collabSearching => '검색 중…';

  @override
  String get collabSwitchedCollab => '협업 모드로 전환됨';

  @override
  String get collabSwitchedStandalone => '단독 캡처 모드로 전환됨';

  @override
  String collabSwitchedTarget(String name) {
    return '협업 대상을 \"$name\"(으)로 전환함';
  }

  @override
  String get collabTagExtProxy => '외부 프록시';

  @override
  String get collabTagQingDesktop => 'Qing 데스크톱';

  @override
  String get collabTitle => '데스크톱 협업';

  @override
  String get collabToggleCollabOff => '협업 모드로 전환';

  @override
  String get collabToggleCollabOn => '협업 모드 사용 중(탭하여 단독 전환)';

  @override
  String get collabToggleCollabSub => '협업 모드에서는 데스크톱 규칙이 적용됩니다';

  @override
  String get composerAddHeaders => '헤더 추가';

  @override
  String get composerAddMultipart => 'Multipart 파트 추가';

  @override
  String get composerApiKeyInHeader => 'Header에 포함';

  @override
  String get composerApiKeyInQuery => 'Query에 포함';

  @override
  String get composerApiKeyName => 'Key 이름(예: X-API-Key)';

  @override
  String get composerApiKeyVal => 'Key 값';

  @override
  String get composerAuthNone => '인증 없음';

  @override
  String get composerAuthTab => '인증';

  @override
  String composerBatchDesc(int count) {
    return '현재 요청을 $count회 연속 전송합니다';
  }

  @override
  String composerBatchDone(int ok, int total, int avg) {
    return '완료: $ok/$total 성공 · 평균 ${avg}ms';
  }

  @override
  String composerBatchTimes(int count) {
    return '$count회';
  }

  @override
  String get composerBatchTitle => '일괄 전송';

  @override
  String get composerBearerHint => 'Token (supports token var)';

  @override
  String get composerBodyInputHint => '요청 본문 입력…';

  @override
  String get composerBodyTab => '본문';

  @override
  String get composerBuiltinDynVars => '내장 동적 변수';

  @override
  String get composerCancelled => '취소됨';

  @override
  String get composerClearCookiesMsg => '저장된 모든 REST Cookie를 지울까요?';

  @override
  String get composerClearCookiesTitle => 'Cookie Jar 비우기';

  @override
  String get composerClearHistory => '기록 비우기';

  @override
  String get composerColFallback => '컬렉션';

  @override
  String get composerColHistorySub => '코어 /api/rest에 영구 저장';

  @override
  String get composerColHistoryTitle => '컬렉션 및 기록';

  @override
  String get composerCookieJarSub => 'REST 엔진이 자동 관리하는 Cookie';

  @override
  String get composerCreateBtn => '생성';

  @override
  String composerCurrentEnv(String name) {
    return '환경: $name';
  }

  @override
  String get composerDefaultColName => '기본 컬렉션';

  @override
  String get composerEmptyRespBody => '<빈 응답 본문>';

  @override
  String get composerEnvNameLabel => '환경 이름(예: 테스트/운영)';

  @override
  String get composerEnvSub => '탭하여 활성 환경 전환';

  @override
  String get composerEnvTip => '환경 변수';

  @override
  String get composerEnvTitle => '환경 변수 (var)';

  @override
  String get composerFavoriteFallback => '저장된 요청';

  @override
  String get composerFileTag => '파일';

  @override
  String composerHeadersTab(int count) {
    return '헤더($count)';
  }

  @override
  String get composerImportColOk => '컬렉션 가져오기 완료';

  @override
  String get composerImportColTip => 'Postman / OpenAPI / Qing 가져오기';

  @override
  String get composerImportCurlTitle => 'cURL 가져오기';

  @override
  String get composerImportedCurl => 'cURL 가져옴';

  @override
  String get composerInitVarKey => '초기 변수명';

  @override
  String get composerInitVarVal => '초기 변수값';

  @override
  String get composerJsonSyntaxErr => 'JSON 구문 오류';

  @override
  String get composerLegacyMigrated => '이전된 요청';

  @override
  String get composerMenuBatchN => 'N회 일괄 전송';

  @override
  String get composerNeedUrl => '먼저 요청 URL을 입력하세요';

  @override
  String get composerNewEnvBtn => '새 환경';

  @override
  String get composerNewEnvTitle => '새 환경 변수';

  @override
  String get composerNoBinPicked => '바이너리 파일 미선택';

  @override
  String get composerNoBodySent => '본문을 전송하지 않습니다';

  @override
  String get composerNoColsSub => '오른쪽 위에서 저장하거나 가져올 수 있습니다';

  @override
  String get composerNoColsTitle => '컬렉션 없음';

  @override
  String get composerNoCookiesSub => 'Set-Cookie 응답 시 자동 기록됩니다';

  @override
  String get composerNoCookiesTitle => 'Cookie 없음';

  @override
  String get composerNoExtraAuth => '추가 인증 헤더 없음';

  @override
  String get composerNoFilePicked => '선택된 파일 없음';

  @override
  String get composerNoHistSub => '요청 전송 시 자동으로 기록됩니다';

  @override
  String get composerNoHistTitle => '전송 기록 없음';

  @override
  String get composerNoSetCookie => 'Set-Cookie 헤더 없음';

  @override
  String get composerNone => '없음';

  @override
  String composerParamsTab(int count) {
    return '파라미터($count)';
  }

  @override
  String get composerParseFill => '분석 및 채우기';

  @override
  String get composerPassword => '비밀번호';

  @override
  String get composerReqFailed => '요청 실패';

  @override
  String get composerReqNameLabel => '요청 이름';

  @override
  String get composerRespBodyTab => '응답 본문';

  @override
  String composerRespHeadersTab(int count) {
    return '헤더($count)';
  }

  @override
  String get composerSaveCurrentTip => '현재 요청 저장';

  @override
  String get composerSaveToColTitle => '컬렉션에 저장';

  @override
  String composerSavedToCol(String name) {
    return '\"$name\"에 저장됨';
  }

  @override
  String get composerStartSend => '전송 시작';

  @override
  String composerTabCols(int count) {
    return '컬렉션 ($count)';
  }

  @override
  String composerTabHist(int count) {
    return '기록 ($count)';
  }

  @override
  String get composerTitle => 'REST 작성기';

  @override
  String get composerUrlHint => 'https://api.example.com/v1 (supports var)';

  @override
  String get composerUsername => '사용자 이름';

  @override
  String composerVarCount(int count) {
    return '변수 $count개';
  }

  @override
  String get controllerCollabNeedDesktop => '먼저 협업 탭에서 데스크톱 주소를 추가하세요';

  @override
  String get controllerCollabNeedTarget =>
      '먼저 협업 탭에서 데스크톱 또는 사용자 지정 프록시 주소를 추가하세요';

  @override
  String controllerCollabReconnectFailed(String err) {
    return '데스크톱 재연결 실패: $err';
  }

  @override
  String get controllerCollabReconnectTitle => 'Qing 협업 재연결 실패';

  @override
  String get controllerCollabUnreachable => '데스크톱 연결 또는 데스크톱 캡처 시작 실패';

  @override
  String get controllerHistoryAutoSave => '자동 저장';

  @override
  String get controllerHistoryStopSave => '캡처 중지';

  @override
  String controllerKernelInitFailed(String err) {
    return '로컬 코어 초기화 실패: $err';
  }

  @override
  String get controllerKernelNotReadyLater =>
      '로컬 캡처 코어가 준비되지 않았습니다. 잠시 후 다시 시도하세요';

  @override
  String get controllerKernelNotReadyRetry => '로컬 캡처 코어가 준비되지 않았습니다. 다시 시도하세요';

  @override
  String controllerRefreshFlowsFailed(String err) {
    return '트래픽 목록 새로고침 실패: $err';
  }

  @override
  String controllerStartErr(String err) {
    return '캡처 시작 오류: $err';
  }

  @override
  String get controllerStartFailed => '캡처 시작 실패';

  @override
  String controllerStopFailed(String err) {
    return '캡처 중지 실패: $err';
  }

  @override
  String get controllerSwitchDesktopFailed => '데스크톱 전환 실패';

  @override
  String controllerSyncBpErr(String err) {
    return '중단점 동기화 실패: $err';
  }

  @override
  String controllerSyncBpMerge(int count) {
    return '중단점 +$count개';
  }

  @override
  String get controllerSyncBpReadErr => '로컬 중단점 읽기 실패로 덮어쓰기 방지를 위해 병합을 취소했습니다';

  @override
  String controllerSyncBpReplace(int count) {
    return '중단점 $count개(덮어쓰기)';
  }

  @override
  String controllerSyncDone(String summary) {
    return '기기에 동기화됨: $summary';
  }

  @override
  String get controllerSyncEmpty => '동기화할 규칙 모듈이 선택되지 않았습니다';

  @override
  String controllerSyncFailed(String err) {
    return '동기화 실패: $err';
  }

  @override
  String get controllerSyncFetchFailed => '데스크톱 규칙을 가져올 수 없습니다. 네트워크를 확인하세요';

  @override
  String controllerSyncGwErr(String err) {
    return '게이트웨이 동기화 실패: $err';
  }

  @override
  String controllerSyncGwMerge(int count) {
    return '게이트웨이 +$count개';
  }

  @override
  String get controllerSyncGwReadErr =>
      '로컬 게이트웨이 읽기 실패로 덮어쓰기 방지를 위해 병합을 취소했습니다';

  @override
  String controllerSyncGwReplace(int count) {
    return '게이트웨이 $count개(덮어쓰기)';
  }

  @override
  String get controllerSyncHlDone => '자동 강조';

  @override
  String controllerSyncHlErr(String err) {
    return '자동 강조 동기화 실패: $err';
  }

  @override
  String get controllerSyncNotCollab => '현재 데스크톱 협업 모드에 연결되어 있지 않습니다';

  @override
  String controllerSyncRewriteErr(String err) {
    return '재작성 동기화 실패: $err';
  }

  @override
  String get controllerSyncRewriteFolderErr => '로컬 재작성 폴더 설정 저장 실패';

  @override
  String controllerSyncRewriteMerge(int count) {
    return '재작성 +$count개';
  }

  @override
  String get controllerSyncRewriteReadErr =>
      '로컬 재작성 규칙 읽기 실패로 덮어쓰기 방지를 위해 병합을 취소했습니다';

  @override
  String controllerSyncRewriteReplace(int count) {
    return '재작성 $count개(덮어쓰기)';
  }

  @override
  String get controllerSyncSslDone => 'SSL 프록시 정책';

  @override
  String controllerSyncSslErr(String err) {
    return 'SSL 프록시 동기화 실패: $err';
  }

  @override
  String controllerSyncThErr(String err) {
    return '스로틀링 동기화 실패: $err';
  }

  @override
  String controllerSyncThMerge(int count) {
    return '스로틀링 +$count개';
  }

  @override
  String get controllerSyncThReadErr => '로컬 스로틀링 읽기 실패로 덮어쓰기 방지를 위해 병합을 취소했습니다';

  @override
  String controllerSyncThReplace(int count) {
    return '스로틀링 $count개(덮어쓰기)';
  }

  @override
  String get controllerUnknownApp => '알 수 없는 앱';

  @override
  String diagnosticsClipDiskLine(String total, String bodies, String history) {
    return '\n디스크: $total(본문 $bodies · 기록 $history)';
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
    return '모드: $mode\n코어: $core\n로컬 API: $api\n로컬 프록시: $proxy\nTUN: $tun(활성 $active / 누적 $total)\n네트워크: $net\n오버레이: $overlay · 대기 중단점: $bp$disk';
  }

  @override
  String get diagnosticsCopied => '코어 진단 정보 복사됨';

  @override
  String get diagnosticsCopyFullBtn => '전체 진단 정보 복사';

  @override
  String get diagnosticsCopyTip => '진단 정보 복사';

  @override
  String get diagnosticsDiskBodies => '본문 캐시';

  @override
  String get diagnosticsDiskEmptyCoreOff => '코어 시작 후 본문 캐시 및 기록 용량을 볼 수 있습니다';

  @override
  String get diagnosticsDiskEmptyCoreOn => '디스크 사용량을 가져오지 못했습니다. 새로고침하세요';

  @override
  String get diagnosticsDiskHistory => '기록 아카이브';

  @override
  String get diagnosticsDiskTotal => '전체 디스크 사용량';

  @override
  String get diagnosticsHeroReady => 'Qing 코어 준비됨';

  @override
  String get diagnosticsHeroStopped => 'Qing 코어 중지됨';

  @override
  String diagnosticsHeroTunOff(int count) {
    return 'TUN 비활성 · 누적 $count 연결';
  }

  @override
  String diagnosticsHeroTunOn(int count) {
    return 'TUN 실행 중 · $count 활성';
  }

  @override
  String get diagnosticsLblConns => '연결 통계';

  @override
  String get diagnosticsLblCore => '코어 상태';

  @override
  String get diagnosticsLblLocalApi => '로컬 API';

  @override
  String get diagnosticsLblLocalProxy => '로컬 프록시';

  @override
  String get diagnosticsLblMode => '실행 모드';

  @override
  String get diagnosticsLblNet => '하위 네트워크';

  @override
  String get diagnosticsLblOverlay => '오버레이';

  @override
  String get diagnosticsLblPendingBp => '대기 중단점';

  @override
  String get diagnosticsLblTun => 'TUN 상태';

  @override
  String get diagnosticsModeCollabShort => '협업';

  @override
  String get diagnosticsModeLocalShort => '단독';

  @override
  String get diagnosticsRefreshTip => '상태 새로고침';

  @override
  String get diagnosticsSecDisk => '디스크 및 캐시 사용량';

  @override
  String get diagnosticsSecMetrics => '실행 지표';

  @override
  String get diagnosticsTitle => '코어 상태 및 진단';

  @override
  String get diagnosticsValCollab => '협업 모드';

  @override
  String diagnosticsValCollabAddr(String addr) {
    return '협업 모드 ($addr)';
  }

  @override
  String diagnosticsValConns(int active, int total) {
    return '활성 $active / 누적 $total';
  }

  @override
  String get diagnosticsValDetecting => '감지 중';

  @override
  String get diagnosticsValLocal => '로컬 단독 모드';

  @override
  String get diagnosticsValOverlayOff => '꺼짐';

  @override
  String get diagnosticsValOverlayOn => '표시 중';

  @override
  String diagnosticsValPendingBp(int count) {
    return '$count개';
  }

  @override
  String get dnsEmptySub => '표준 DNS 또는 DoH 바이너리만 지원합니다';

  @override
  String get dnsEmptyTitle => '분석할 DNS 패킷이 없습니다';

  @override
  String get dnsSecDetail => 'DNS 상세 정보';

  @override
  String get dnsSecRawJson => '원본 JSON';

  @override
  String get filterUnnamed => '제목 없는 필터';

  @override
  String get flowDetailAttrApp => '앱';

  @override
  String get flowDetailAttrClientAddr => '클라이언트 주소';

  @override
  String get flowDetailAttrConnStream => '연결 / 스트림 ID';

  @override
  String get flowDetailAttrDuration => '총 소요 시간';

  @override
  String get flowDetailAttrError => '오류 정보';

  @override
  String flowDetailAttrFailed(String err) {
    return '실패: $err';
  }

  @override
  String get flowDetailAttrGateway => '게이트웨이 처리';

  @override
  String get flowDetailAttrInProgress => '진행 중';

  @override
  String get flowDetailAttrMethod => '요청 메서드';

  @override
  String get flowDetailAttrProtocol => '프로토콜';

  @override
  String get flowDetailAttrReplayed => '재전송 요청';

  @override
  String get flowDetailAttrReqSize => '요청 크기';

  @override
  String get flowDetailAttrReqType => '요청 유형';

  @override
  String get flowDetailAttrRespSize => '응답 크기';

  @override
  String get flowDetailAttrRespType => '응답 유형';

  @override
  String get flowDetailAttrServerAddr => '서버 주소';

  @override
  String flowDetailAttrSizeBreakdown(String total, String hdr, String body) {
    return '$total (헤더 $hdr + 본문 $body)';
  }

  @override
  String get flowDetailAttrSource => '출처';

  @override
  String get flowDetailAttrStatus => '상태 코드';

  @override
  String get flowDetailAttrTime => '시작 시간';

  @override
  String get flowDetailAttrTotalSize => '전체 크기';

  @override
  String get flowDetailBinB64Invalid => '바이너리 Base64가 유효하지 않거나 잘렸습니다';

  @override
  String flowDetailBinInvalidTextHint(int len) {
    return '바이너리 본문(잘못되었거나 잘린 Base64, 길이 $len)';
  }

  @override
  String flowDetailBinNoTextHint(int len, String imgHint) {
    return '바이너리 본문($len B). Hex$imgHint 탭 또는 복사로 Base64를 확인하세요.';
  }

  @override
  String flowDetailBinaryBodyHint(String size, int len, String tab) {
    return '<바이너리 본문 · $size · Base64 길이 $len. $tab 탭에서 Hex/이미지로 보세요>';
  }

  @override
  String get flowDetailBodyTruncatedHint => '본문이 커서 일부만 미리보기로 표시됩니다';

  @override
  String get flowDetailCopiedBase64 => 'Base64 본문 복사됨';

  @override
  String get flowDetailCopiedBody => '본문 복사됨';

  @override
  String get flowDetailCopiedCookie => 'Cookie 복사됨';

  @override
  String get flowDetailCopiedCurl => 'cURL 명령 복사됨';

  @override
  String get flowDetailCopiedFormField => '폼 필드 복사됨';

  @override
  String get flowDetailCopiedHex => 'Hex 본문 복사됨';

  @override
  String get flowDetailCopiedJson => 'JSON 복사됨';

  @override
  String get flowDetailCopiedRawReq => '원본 요청 복사됨';

  @override
  String get flowDetailCopiedRawResp => '원본 응답 복사됨';

  @override
  String get flowDetailDecodeErrEmpty => '디코딩 실패 또는 데이터 없음';

  @override
  String flowDetailDecodeResultTitle(String kind) {
    return '$kind 디코딩 결과';
  }

  @override
  String get flowDetailDiffBaseSetTip => '기준 설정됨. 다른 트래픽에서 비교를 선택하세요';

  @override
  String get flowDetailEditReplayTip => '편집 후 재전송';

  @override
  String get flowDetailEmbeddedJson => '내장 JSON';

  @override
  String get flowDetailEmbeddedJsonSub => '내장 JSON 미리보기';

  @override
  String get flowDetailExportFlowOnlyLive => '.flow 내보내기는 실시간 또는 기록 배치만 지원합니다';

  @override
  String get flowDetailExportHarOnlyLive => 'HAR 내보내기는 실시간 또는 기록 배치만 지원합니다';

  @override
  String get flowDetailExportedFlowShare => '.flow 내보내기 및 공유 열림';

  @override
  String get flowDetailExportedHarShare => 'HAR 내보내기 및 공유 열림';

  @override
  String get flowDetailFieldDefault => '필드';

  @override
  String get flowDetailFmtJsonTip => 'JSON 서식 보기';

  @override
  String flowDetailFormFieldTitle(String name) {
    return '폼 필드 \"$name\"';
  }

  @override
  String flowDetailHexTruncated(int len) {
    return '… (총 $len바이트, 처음 4KB만 표시)';
  }

  @override
  String get flowDetailHighlightSub => '목록 및 데스크톱 규칙과 동기화됩니다';

  @override
  String get flowDetailHighlightTitle => '강조 색상 설정';

  @override
  String get flowDetailHitBreakpoint => '중단점';

  @override
  String flowDetailHitCount(int count) {
    return '$count회';
  }

  @override
  String get flowDetailHitGate => '게이트웨이';

  @override
  String get flowDetailHitMapLocal => '로컬 매핑';

  @override
  String get flowDetailHitMirror => '미러';

  @override
  String get flowDetailHitRewrite => '재작성';

  @override
  String get flowDetailHitScript => '스크립트';

  @override
  String get flowDetailImageB64Invalid => '이미지 Base64가 유효하지 않거나 잘렸습니다';

  @override
  String get flowDetailImageDecodeFail => '이미지 디코딩 실패';

  @override
  String flowDetailImageMetaHint(String ct, String size) {
    return '$ct$size (탭하여 확대)';
  }

  @override
  String get flowDetailImagePreview => '이미지 미리보기';

  @override
  String flowDetailJwtExpSub(String state, String time) {
    return '$state · 만료 $time';
  }

  @override
  String get flowDetailJwtExpired => '만료됨';

  @override
  String get flowDetailJwtNoExp => 'exp 필드 없음';

  @override
  String get flowDetailJwtResultTitle => 'JWT 디코딩 결과';

  @override
  String get flowDetailJwtValid => '유효';

  @override
  String flowDetailLoadDetailErr(String err) {
    return '상세 정보 로드 실패: $err';
  }

  @override
  String get flowDetailLoadFullBody => '전체 본문 로드';

  @override
  String get flowDetailLoadFullBodyFail => '전체 본문을 가져오지 못했습니다';

  @override
  String get flowDetailMenuCodeGen21 => '코드 생성(21개 언어)';

  @override
  String get flowDetailMenuCopyCurl => 'cURL 복사';

  @override
  String get flowDetailMenuExportFlow => '.flow 내보내기';

  @override
  String get flowDetailMenuExportHar => 'HAR 내보내기';

  @override
  String get flowDetailMenuHighlight => '강조 표시';

  @override
  String get flowDetailMenuJwt => 'JWT 감지 및 디코딩';

  @override
  String get flowDetailMenuNewBp => '중단점 규칙 만들기';

  @override
  String get flowDetailMenuNewGw => '게이트웨이 규칙 만들기';

  @override
  String get flowDetailMenuNewRw => '재작성 규칙 만들기';

  @override
  String get flowDetailMenuNewTh => '스로틀링 규칙 만들기';

  @override
  String get flowDetailModeAutoJson => '자동/JSON';

  @override
  String get flowDetailModeJsonTree => 'JSON 트리';

  @override
  String get flowDetailModeText => '일반 텍스트';

  @override
  String get flowDetailMsgPackErr => 'MessagePack 디코딩 실패';

  @override
  String get flowDetailMultipartErr => 'Multipart 파트 분석 실패';

  @override
  String flowDetailMultipartFile(String name) {
    return '파일: $name';
  }

  @override
  String get flowDetailNoBody => '본문 없음';

  @override
  String get flowDetailNoJwtFound => '헤더나 본문에서 JWT를 찾지 못했습니다';

  @override
  String get flowDetailNone => '없음';

  @override
  String get flowDetailNoteHint => '메모 입력(비우면 삭제)';

  @override
  String get flowDetailNoteTitle => '트래픽 메모';

  @override
  String get flowDetailOrImageView => ' 또는 이미지';

  @override
  String get flowDetailProtoCfgHint => 'JSON 형식 /api/proto/config 설정';

  @override
  String get flowDetailProtoCfgSaved => '.proto 스키마 설정 저장됨';

  @override
  String get flowDetailProtoCfgTitle => '.proto 스키마 설정 관리';

  @override
  String get flowDetailQueryLabel => 'Query 파라미터';

  @override
  String get flowDetailRawReqTitle => '원본 요청';

  @override
  String get flowDetailRawRespTitle => '원본 응답';

  @override
  String flowDetailReplayOkDetail(int code, int ms) {
    return '재전송 성공: $code · ${ms}ms';
  }

  @override
  String get flowDetailReplayTip => '재전송';

  @override
  String get flowDetailSecAttrs => '기본 속성';

  @override
  String flowDetailSecEarlyHints(int count) {
    return 'Early Hints ($count)';
  }

  @override
  String flowDetailSecForm(int count) {
    return 'Form 데이터 ($count)';
  }

  @override
  String flowDetailSecHits(int count) {
    return '인터셉터 일치 ($count)';
  }

  @override
  String flowDetailSecNotes(int count) {
    return '콘솔 알림 ($count)';
  }

  @override
  String flowDetailSecQuery(int count) {
    return 'Query 파라미터 ($count)';
  }

  @override
  String flowDetailSecReqBody(String size) {
    return '요청 본문 ($size)';
  }

  @override
  String flowDetailSecReqHeaders(int count) {
    return '요청 헤더 ($count)';
  }

  @override
  String flowDetailSecReqTrailers(int count) {
    return '요청 Trailers ($count)';
  }

  @override
  String flowDetailSecRespBody(String size) {
    return '응답 본문 ($size)';
  }

  @override
  String flowDetailSecRespHeaders(int count) {
    return '응답 헤더 ($count)';
  }

  @override
  String flowDetailSecRespTrailers(int count) {
    return '응답 Trailers ($count)';
  }

  @override
  String get flowDetailSecTiming => '시간 분포';

  @override
  String get flowDetailSecTls => 'TLS 및 서버 인증서';

  @override
  String get flowDetailStatDuration => '시간';

  @override
  String get flowDetailSummaryFallback => '전체 상세 정보가 없어 요약을 표시합니다';

  @override
  String get flowDetailTabOverview => '요약';

  @override
  String get flowDetailTabRaw => '원본';

  @override
  String get flowDetailTabRequest => '요청';

  @override
  String get flowDetailTabResponse => '응답';

  @override
  String get flowDetailTabSse => '이벤트(SSE)';

  @override
  String get flowDetailTabWs => '메시지(WS)';

  @override
  String flowDetailTimeRecv(int ms) {
    return '응답 수신 ${ms}ms';
  }

  @override
  String flowDetailTimeSend(int ms) {
    return '요청 전송 ${ms}ms';
  }

  @override
  String flowDetailTimeWait(int ms) {
    return '대기 ${ms}ms';
  }

  @override
  String get flowDetailTlsCipher => '암호화 제품군';

  @override
  String get flowDetailTlsCn => '서버 인증서 CN';

  @override
  String get flowDetailTlsCopyLabel => 'TLS 정보';

  @override
  String get flowDetailTlsHandshakeErr => '핸드셰이크 오류';

  @override
  String get flowDetailTlsIssuer => '발급자';

  @override
  String get flowDetailTlsNotAfter => '만료일';

  @override
  String get flowDetailTlsVersion => 'TLS 버전';

  @override
  String get flowDetailTlsWarning => '인증서 경고';

  @override
  String get flowDetailUnknownSize => '알 수 없는 크기';

  @override
  String get flowDetailView => '보기';

  @override
  String flowDiffBinaryPlaceholder(String size) {
    return '[바이너리 콘텐츠 · 약 $size]';
  }

  @override
  String get flowDiffDisableJsonFmt => 'JSON 서식 끄기';

  @override
  String get flowDiffEnableJsonFmt => 'JSON 서식 켜기';

  @override
  String get flowDiffHeadOverview => 'URL / 메서드 / 상태 / 시간 / 크기';

  @override
  String get flowDiffHeadReqBody => '요청 본문 비교';

  @override
  String get flowDiffHeadReqHeaders => '요청 헤더 비교';

  @override
  String get flowDiffHeadRespBody => '응답 본문 비교';

  @override
  String get flowDiffHeadRespHeaders => '응답 헤더 비교';

  @override
  String flowDiffLoadErr(String err) {
    return '트래픽 상세 로드 실패: $err';
  }

  @override
  String flowDiffMissingFullBanner(String side) {
    return '$side의 전체 상세 정보가 없어 요약을 표시합니다.';
  }

  @override
  String get flowDiffOnlyChanges => '변경된 줄만';

  @override
  String get flowDiffShowAllLines => '전체 줄 표시';

  @override
  String get flowDiffSideA => 'A 기준';

  @override
  String get flowDiffSideB => 'B 비교';

  @override
  String get flowDiffSideBoth => '양쪽';

  @override
  String get flowDiffSummaryOnlyPlaceholder =>
      '[요약 상태라 본문 미로드 · 상세 화면에서 전체 본문을 로드하세요]';

  @override
  String get flowDiffSwapTip => 'A/B 바꾸기';

  @override
  String get flowDiffTabOverview => '요약';

  @override
  String get flowDiffTabReqBody => '요청 본문';

  @override
  String get flowDiffTabReqHeaders => '요청 헤더';

  @override
  String get flowDiffTabRespBody => '응답 본문';

  @override
  String get flowDiffTabRespHeaders => '응답 헤더';

  @override
  String get flowDiffTitle => '트래픽 비교 (Diff)';

  @override
  String get gatewayActAllow => '허용만';

  @override
  String get gatewayActBlockIn => '차단(수신)';

  @override
  String get gatewayActBlockOut => '차단(송신)';

  @override
  String get gatewayActBlockShort => '차단';

  @override
  String get gatewayActBypass => '우회(캡처 안 함)';

  @override
  String get gatewayActSuspendIn => '일시중지(수신)';

  @override
  String get gatewayActSuspendOut => '일시중지(송신)';

  @override
  String get gatewayActionPolicyLabel => '동작 정책';

  @override
  String get gatewayAddTarget => '대상 추가';

  @override
  String get gatewayBarMove => '이동';

  @override
  String gatewayBatchDeleteMsg(int count) {
    return '선택한 $count개 규칙을 삭제할까요?';
  }

  @override
  String get gatewayBatchDeleteTitle => '일괄 삭제';

  @override
  String gatewayDefaultNamePrefix(String host) {
    return '게이트웨이 $host';
  }

  @override
  String get gatewayDeleteFolderTip => '폴더 삭제';

  @override
  String gatewayDeleteMsg(String title) {
    return '\"$title\"을 삭제할까요?';
  }

  @override
  String get gatewayDeleteTitle => '규칙 삭제';

  @override
  String gatewayDeletedCount(int count) {
    return '$count개 삭제됨';
  }

  @override
  String get gatewayEditorEditTitle => '게이트웨이 규칙 편집';

  @override
  String get gatewayEditorNewTitle => '새 게이트웨이 규칙';

  @override
  String get gatewayEmptySub =>
      'L4/L7 허용, 우회, 차단, 일시중지 및 도메인/IP/HTTP/WS 지원.\n우선순위: 허용 > 우회 > 차단 > 일시중지';

  @override
  String get gatewayEmptyTitle => '게이트웨이 규칙 없음';

  @override
  String get gatewayErrNeedRule => '도메인, IP/CIDR 또는 URL 항목을 하나 이상 입력하세요';

  @override
  String get gatewayExportFail => '내보내기 실패';

  @override
  String get gatewayExportedShare => '규칙 내보내기 및 공유 열림';

  @override
  String get gatewayFallbackName => '게이트웨이';

  @override
  String gatewayFolderEnabledRatio(int enabled, int total) {
    return '$enabled / $total 활성';
  }

  @override
  String get gatewayFolderLabel => '폴더';

  @override
  String get gatewayFoldersSub => '생성, 일괄 전환, 정렬, 이름 변경 및 삭제';

  @override
  String get gatewayFoldersTitle => '폴더 관리';

  @override
  String gatewayImportedCount(String count) {
    return '게이트웨이 규칙 $count개 가져옴';
  }

  @override
  String get gatewayLayerL4 => '네트워크 L4';

  @override
  String get gatewayLayerL7 => '앱 L7';

  @override
  String get gatewayLayerLabel => '계층';

  @override
  String gatewayLoadErrEx(String err) {
    return '로드 오류: $err';
  }

  @override
  String get gatewayLoadErrLock => '게이트웨이 로드 실패로 저장이 잠겼습니다';

  @override
  String get gatewayLoadFailTitle => '로드 실패';

  @override
  String get gatewayMatchTypeLabel => '일치 유형';

  @override
  String get gatewayMenuBatchManage => '다중 관리';

  @override
  String get gatewayMenuDelete => '삭제';

  @override
  String get gatewayMenuEdit => '편집';

  @override
  String get gatewayMenuExport => '설정 내보내기';

  @override
  String get gatewayMenuFolders => '폴더 관리';

  @override
  String get gatewayMenuImport => '설정 가져오기';

  @override
  String get gatewayMenuMoveDown => '우선순위 내리기';

  @override
  String get gatewayMenuMoveFolder => '폴더 이동';

  @override
  String get gatewayMenuMoveUp => '우선순위 올리기';

  @override
  String gatewayMenuSuspendSec(int sec) {
    return '타임아웃 (${sec}s)';
  }

  @override
  String gatewayMoveToFolderTitle(int count) {
    return '규칙 $count개를 폴더로 이동';
  }

  @override
  String get gatewayMoveUpTip => '위로 이동';

  @override
  String gatewayMovedTo(String dest) {
    return '\"$dest\"(으)로 이동됨';
  }

  @override
  String get gatewayNewFolderLabel => '새 폴더 이름';

  @override
  String get gatewayNoFolders => '폴더 없음';

  @override
  String get gatewayNoMatchSub => '검색어를 지우거나 폴더를 바꿔보세요';

  @override
  String get gatewayNoMatchTitle => '일치하는 규칙 없음';

  @override
  String get gatewayRenameFolderTitle => '폴더 이름 변경';

  @override
  String get gatewayRenameTitle => '규칙 이름 변경';

  @override
  String get gatewayRootShort => '루트';

  @override
  String get gatewayRootUngrouped => '루트(미분류)';

  @override
  String get gatewayRuleNameLabel => '규칙 이름';

  @override
  String get gatewaySaveBlocked => '로드되지 않아 저장이 차단되었습니다';

  @override
  String gatewaySaveErr(String err) {
    return '저장 실패: $err';
  }

  @override
  String get gatewaySaveRuleBtn => '규칙 저장';

  @override
  String get gatewaySearchHint => '이름, 도메인/IP/URL, 동작 또는 폴더 검색…';

  @override
  String gatewaySelectedCount(int count) {
    return '$count개 선택됨';
  }

  @override
  String get gatewayShowBlocked => '캡처 목록에 차단된 트래픽 표시';

  @override
  String get gatewayStateDisable => '비활성화';

  @override
  String get gatewayStateEnable => '활성화';

  @override
  String get gatewaySuspendDesc =>
      '일치 시 연결을 유지하고 지정 초만큼 대기해 타임아웃을 시뮬레이션합니다(기본 60초)';

  @override
  String gatewaySuspendSaved(int sec) {
    return '일시중지 시간을 $sec초로 설정했습니다';
  }

  @override
  String get gatewaySuspendSecLabel => '초';

  @override
  String get gatewaySuspendTitle => '일시중지 타임아웃';

  @override
  String gatewayTargetsSec(int count) {
    return '일치 대상 목록 ($count개)';
  }

  @override
  String get gatewayTitle => '게이트웨이';

  @override
  String gatewayToggledCount(String state, int count) {
    return '규칙 $count개 $state';
  }

  @override
  String get gatewayTypeDomain => '도메인';

  @override
  String get gatewayUnitSec => '초';

  @override
  String get gatewayWildcardHint => '와일드카드 * ?';

  @override
  String highlightClearColor(String label) {
    return '$label 비우기';
  }

  @override
  String get highlightColorBlue => '파랑';

  @override
  String get highlightColorCyan => '청록';

  @override
  String get highlightColorGreen => '초록';

  @override
  String get highlightColorRed => '빨강';

  @override
  String get highlightColorStrike => '취소선';

  @override
  String get highlightColorYellow => '노랑';

  @override
  String get highlightDesc =>
      '우선순위(빨강 > 노랑 > 초록 > 파랑 > 청록 > 취소선)대로 매칭됩니다. 그룹 간 AND, 그룹 내 OR. 수동 강조는 유지됩니다.';

  @override
  String get highlightLoadErrLock => '규칙 로드 실패로 덮어쓰기 방지를 위해 저장이 잠겼습니다';

  @override
  String get highlightLoadFailSub => '로컬 캡처 코어가 정상인지 확인하세요';

  @override
  String get highlightLoadFailTitle => '자동 강조 로드 실패';

  @override
  String get highlightSaveApplyBtn => '저장 및 적용';

  @override
  String get highlightSaveApplyTip => '저장 및 소급 적용';

  @override
  String get highlightSavedApplied => '자동 강조 규칙 저장 및 적용됨';

  @override
  String get highlightSecContentType => '응답 유형 (Content-Type)';

  @override
  String get highlightSecInterceptor => '인터셉터 일치';

  @override
  String get highlightSecMethod => '요청 메서드 (Method)';

  @override
  String get highlightSecStatus => '상태 코드 (Status)';

  @override
  String get highlightTitle => '자동 강조 규칙';

  @override
  String get highlightTypeAudio => '오디오';

  @override
  String get highlightTypeBinary => '바이너리';

  @override
  String get highlightTypeFont => '글꼴';

  @override
  String get highlightTypeForm => '폼';

  @override
  String get highlightTypeImage => '이미지';

  @override
  String get highlightTypeText => '텍스트';

  @override
  String get highlightTypeVideo => '비디오';

  @override
  String get historyActionCleanup => '정리';

  @override
  String get historyActionExport => '내보내기';

  @override
  String get historyActionImport => '가져오기';

  @override
  String get historyActionSnapshot => '스냅샷';

  @override
  String get historyAutoSaveSub => '30초마다 저장 · 중지 시 보관';

  @override
  String get historyAutoSaveTitle => '기록 자동 저장';

  @override
  String get historyBatchDeleteBtn => '일괄 삭제';

  @override
  String historyBatchDeleteMsg(int count) {
    return '선택한 $count개 배치를 삭제할까요? 되돌릴 수 없습니다';
  }

  @override
  String get historyBatchDeleteTitle => '선택한 배치 삭제';

  @override
  String historyBatchFallback(String id) {
    return '배치 $id';
  }

  @override
  String get historyBatchManageTip => '일괄 관리';

  @override
  String get historyBatchNameLabel => '배치 이름';

  @override
  String get historyChipErr => '4xx/오류';

  @override
  String get historyChipHl => '강조';

  @override
  String get historyCleanExpiredForever => '영구 보관 중으로 자동 만료 없음';

  @override
  String historyCleanExpiredSub(String label) {
    return '$label 초과 일반 항목 정리';
  }

  @override
  String get historyCleanExpiredTitle => '만료된 항목 지금 정리';

  @override
  String get historyCleanFail => '정리 실패';

  @override
  String historyCleanedCount(int n) {
    return '만료된 $n개 정리됨';
  }

  @override
  String historyCleanupSub(int total, int star, String size) {
    return '총 $total개(별표 $star개) · $size';
  }

  @override
  String get historyCleanupTitle => '정리 및 유지보수';

  @override
  String historyClearFail(String err) {
    return '비우기 실패: $err';
  }

  @override
  String get historyClearSub => '기본적으로 별표 항목 유지(데스크톱과 동일)';

  @override
  String historyClearedAll(int removed) {
    return '기록 $removed개 비움';
  }

  @override
  String historyClearedKeepStar(int removed, int star) {
    return '$removed개 삭제(별표 $star개 유지)';
  }

  @override
  String get historyCollabNotice => '협업 모드 · 기기 로컬 기록만 표시됩니다';

  @override
  String get historyCoreStoppedNotice => '로컬 코어 미시작. 캡처 시작 후 기록을 관리할 수 있습니다';

  @override
  String historyCountItems(int count) {
    return '$count개';
  }

  @override
  String get historyDeepSearchTip => '전체 텍스트 검색(헤더/본문 포함)';

  @override
  String historyDeleteBatchMsg(String title, int count) {
    return '\"$title\"($count개)을 삭제할까요? 되돌릴 수 없습니다';
  }

  @override
  String get historyDeleteBatchTitle => '배치 삭제';

  @override
  String get historyDeleteFail => '삭제 실패';

  @override
  String get historyDeleteFlowMsg => '현재 배치에서 이 트래픽을 삭제할까요?';

  @override
  String get historyDeleteFlowTitle => '트래픽 삭제';

  @override
  String get historyDeleteFromBatch => '배치에서 삭제';

  @override
  String get historyDeletedBatch => '배치 삭제됨';

  @override
  String historyDeletedCount(int count) {
    return '$count개 삭제됨';
  }

  @override
  String get historyEditRemarkTitle => '메모 편집';

  @override
  String get historyEmptyBatchesSub => '자동 저장을 켜거나 위 스냅샷으로 저장할 수 있습니다';

  @override
  String get historyEmptyBatchesTitle => '기록 배치가 없습니다';

  @override
  String get historyExitSelectTip => '선택 종료';

  @override
  String get historyExportArchiveTip => '아카이브 내보내기';

  @override
  String historyExportBatchNamed(String label) {
    return '\"$label\" 내보내기';
  }

  @override
  String get historyExportBatchTitle => '배치 내보내기';

  @override
  String get historyExportCurrentTip => '현재 캡처 목록 내보내기';

  @override
  String get historyExportFlowEmpty => '.flow 내보내기 실패(목록 비어 있음 또는 코어 오류)';

  @override
  String get historyExportHarEmpty => 'HAR 내보내기 실패(목록 비어 있음 또는 코어 오류)';

  @override
  String get historyExportShareFlow => '.flow 아카이브 내보내기 및 공유';

  @override
  String get historyExportShareFlowSub => '강조, 메모, WS/SSE 등 전체 메타데이터 보존';

  @override
  String get historyExportShareHar => 'HAR 1.2 내보내기 및 공유';

  @override
  String get historyExportShareHarSub => 'Chrome DevTools / Charles 호환 표준 형식';

  @override
  String get historyExportSheetSub => '표준 HAR 1.2 및 Qing .flow 아카이브 지원';

  @override
  String get historyFilterFlowsHint => 'URL, 호스트, 상태 또는 메모 필터…';

  @override
  String get historyFlowRemarkLabel => '트래픽 메모';

  @override
  String historyFlowSavedTo(String path) {
    return '.flow 저장됨: $path';
  }

  @override
  String get historyFlowShared => '.flow 저장 및 공유 창 열림';

  @override
  String historyHarSavedTo(String path) {
    return 'HAR 저장됨: $path';
  }

  @override
  String get historyHarShared => 'HAR 저장 및 공유 창 열림';

  @override
  String historyImportedSub(int count) {
    return '$count개 · 탭하여 보기';
  }

  @override
  String historyImportedTitle(String name) {
    return '가져옴: $name';
  }

  @override
  String historyLoadMore(int loaded, int total) {
    return '더 보기 ($loaded/$total)';
  }

  @override
  String get historyLoading => '불러오는 중…';

  @override
  String get historyMenuDeleteBatch => '이 배치 삭제';

  @override
  String get historyMenuExportBoth => 'HAR / .flow 내보내기';

  @override
  String get historyMenuRename => '이름 변경';

  @override
  String get historyMetricBatches => '배치 수';

  @override
  String get historyMetricDisk => '디스크 사용량';

  @override
  String get historyMetricFlows => '누적 트래픽';

  @override
  String get historyNoFileSelected => '선택된 파일 없음';

  @override
  String get historyNoFinishedFlows => '저장할 완료된 트래픽이 없습니다';

  @override
  String get historyNoFlowMatchSub => '키워드나 위 필터 탭을 조정해 보세요';

  @override
  String get historyNoFlowMatchTitle => '조건에 맞는 트래픽 없음';

  @override
  String get historyNoMatchBatchesSub => '검색어를 지우거나 별표 필터를 해제해 보세요';

  @override
  String get historyNoMatchBatchesTitle => '일치하는 배치가 없습니다';

  @override
  String historyParsedFile(String name, int count) {
    return '$name 분석 완료($count개)';
  }

  @override
  String get historyReadBatchFail => '배치 로드 실패';

  @override
  String historyReadFileFail(String err) {
    return '파일 읽기 실패: $err';
  }

  @override
  String get historyRefreshBatchesTip => '배치 새로고침';

  @override
  String get historyRegrantStillNo => '권한이 아직 허용되지 않았습니다';

  @override
  String get historyRegranted => '모든 파일 액세스 권한 다시 허용됨';

  @override
  String historyRemarkPrefix(String text) {
    return '메모: $text';
  }

  @override
  String get historyRenameFail => '이름 변경 실패';

  @override
  String get historyRenameTitle => '배치 이름 변경';

  @override
  String historyRenamedTo(String name) {
    return '\"$name\"(으)로 변경됨';
  }

  @override
  String get historyRetentionTitle => '보관 기간';

  @override
  String get historySaveFlowLocal => '.flow를 Download/Qing에 저장';

  @override
  String get historySaveFlowLocalSub => '데스크톱 Qing과 무손실 호환';

  @override
  String get historySaveHarLocal => 'HAR을 Download/Qing에 저장';

  @override
  String get historySaveHarLocalSub => '로컬 다운로드 폴더에 직접 저장';

  @override
  String historySaveShareFail(String err) {
    return '저장/공유 실패: $err';
  }

  @override
  String historySaveSnapshotFail(String err) {
    return '저장 실패: $err';
  }

  @override
  String historySavedSnapshot(String count) {
    return '트래픽 $count개를 기록에 저장했습니다';
  }

  @override
  String get historySearchBatchHint => '이름, 출처 또는 ID 검색…';

  @override
  String get historySearchEmptyWarn => '먼저 검색 키워드를 입력하세요';

  @override
  String historySearchFail(String err) {
    return '검색 실패: $err';
  }

  @override
  String get historySecLocalBatches => '로컬 기록 배치';

  @override
  String get historyStarChip => '별표';

  @override
  String get historyStarTip => '별표 고정';

  @override
  String get historyStarUpdateFail => '별표 업데이트 실패';

  @override
  String get historyStorageDirTap => '탭하여 확인 또는 변경';

  @override
  String historyStorageDirTitle(String loc) {
    return '저장소 · $loc';
  }

  @override
  String get historyStorageLostSub => '사용자 폴더에 접근할 수 없습니다. 설정은 유지됩니다';

  @override
  String get historyStorageLostTitle => '저장소 접근 권한 만료됨';

  @override
  String get historySwitchDefaultFail => '기본 디렉터리 전환 실패';

  @override
  String get historyTagAuto => '자동';

  @override
  String get historyTagCapture => '캡처';

  @override
  String get historyTagSnapshot => '스냅샷';

  @override
  String get historyTitle => '기록';

  @override
  String get historyUnknownError => '알 수 없는 오류';

  @override
  String get historyUnstarTip => '별표 해제';

  @override
  String get historyStorageBtnAlreadyCurrent => '현재 디렉터리임';

  @override
  String get historyStorageBtnMigrateApply => '이동 및 적용';

  @override
  String get historyStorageBtnMigrating => '검증 및 이동 중…';

  @override
  String get historyStorageBtnOpeningPicker => '선택기 여는 중…';

  @override
  String get historyStorageBtnPickFolder => '폴더 선택';

  @override
  String get historyStorageBtnSwitchNoMigrate => '전환(이동 안 함)';

  @override
  String get historyStorageChangeFolder => '폴더 변경';

  @override
  String get historyStorageClearAllBtn => '모두 삭제';

  @override
  String historyStorageClearAllMsg(int total) {
    return '전체 $total개의 기록을 영구 삭제할까요? 되돌릴 수 없습니다';
  }

  @override
  String historyStorageClearKeepStarMsg(int del, int star) {
    return '일반 $del개를 영구 삭제하고 별표 $star개를 유지합니다';
  }

  @override
  String get historyStorageClearTitle => '기록 비우기';

  @override
  String get historyStorageClearUnstarredBtn => '일반 항목 삭제';

  @override
  String get historyStorageConfirmSwitchBack => '전환 확인';

  @override
  String get historyStorageCurrentBadge => '현재';

  @override
  String historyStorageCustomAppendedSub(String raw) {
    return 'Qing 하위 폴더 자동 추가됨(선택: $raw)';
  }

  @override
  String get historyStorageCustomDays => '사용자 지정 일수';

  @override
  String get historyStorageCustomDaysHint => '일수 입력(0 = 영구 보관)';

  @override
  String get historyStorageCustomNote => 'Qing 하위 폴더가 자동 생성됩니다(권한 필요)';

  @override
  String get historyStorageCustomPickerSub => '시스템 파일 관리자에서 로컬 폴더 선택';

  @override
  String get historyStorageCustomTitle => '사용자 지정 폴더';

  @override
  String get historyStorageDirAppInternalLabel => '앱 내부 전용 저장소(기본)';

  @override
  String get historyStorageDirCustom => '사용자 지정 디렉터리';

  @override
  String get historyStorageDirDefaultShort => '기본 디렉터리';

  @override
  String get historyStorageDirExternalApp => '외부 앱 전용 디렉터리';

  @override
  String get historyStorageDirInternalDefault => '내부 전용 디렉터리(기본)';

  @override
  String get historyStorageDirUnusable => '선택한 폴더를 사용할 수 없습니다';

  @override
  String get historyStorageErrDaysRange => '일수는 0~3650 사이여야 합니다';

  @override
  String get historyStorageErrInvalidDays => '유효한 일수(0~3650)를 입력하세요';

  @override
  String get historyStorageExternalNote => '권한 불필요, USB/ADB로 접근 가능';

  @override
  String get historyStorageInternalNote => '추가 권한 불필요, 안정적이며 앱 삭제 시 함께 제거됨';

  @override
  String historyStorageKeepDays(int days) {
    return '$days일';
  }

  @override
  String get historyStorageKeepForever => '영구 보관';

  @override
  String get historyStorageKeepForeverShort => '영구';

  @override
  String get historyStorageKeepStarredOption => '별표 항목 유지(권장)';

  @override
  String get historyStorageMigrateDesc =>
      '본문(bodies)과 기록(history)을 새 디렉터리로 이동합니다:';

  @override
  String get historyStorageMigrateFail => '이동 실패. 디렉터리 쓰기 권한을 확인하세요';

  @override
  String get historyStorageMigrateTitle => '데이터 저장 디렉터리 이동';

  @override
  String get historyStorageMigratedBackupKept => '이동 완료(기존 디렉터리 백업 유지)';

  @override
  String get historyStorageMigratedCleaned => '이동 완료 및 이전 데이터 정리됨';

  @override
  String get historyStorageMigratedPartialClean => '이동 완료(일부 이전 파일 미삭제)';

  @override
  String get historyStorageNewDir => '새 디렉터리';

  @override
  String get historyStorageNoAllFilesPick => '공유 폴더를 선택하려면 권한이 필요합니다';

  @override
  String get historyStorageOldDir => '기존 디렉터리';

  @override
  String historyStoragePendingMove(String size) {
    return '이동 크기: $size';
  }

  @override
  String get historyStoragePermAllFilesBody =>
      'Android 저장소 정책상 공유 폴더에 기록과 본문을 저장하려면 \'모든 파일 액세스 권한\'이 필요합니다.\n\n허용 후 폴더 선택기가 열립니다. 앱 전용 폴더는 권한이 필요 없습니다.';

  @override
  String get historyStoragePermAllFilesTitle => '\'모든 파일 액세스 권한\' 필요';

  @override
  String get historyStoragePermGoGrant => '권한 허용';

  @override
  String get historyStoragePermLostSub =>
      '기존 공유 폴더에 접근할 수 없습니다. 데이터 보호를 위해 설정은 유지됨';

  @override
  String get historyStoragePermLostTitle => '\'모든 파일 액세스 권한\' 만료됨';

  @override
  String get historyStoragePermNotNow => '나중에';

  @override
  String get historyStorageQuickPresets => '빠른 프리셋';

  @override
  String get historyStorageRegrantBtn => '다시 허용';

  @override
  String get historyStorageRemoveOldSub =>
      '기본 꺼짐. 이전 bodies/history만 삭제하며 설정과 인증서는 유지됩니다';

  @override
  String get historyStorageRemoveOldToggle => '이동 성공 후 기존 디렉터리 삭제';

  @override
  String get historyStorageRetentionNote => '기본값은 3일입니다. 별표 항목은 자동 정리에서 제외됩니다.';

  @override
  String historyStorageRetentionSet(String label) {
    return '보관 기간이 $label(으)로 설정되었습니다';
  }

  @override
  String historyStorageRetentionSetRemoved(String label, int removed) {
    return '보관 기간을 $label(으)로 설정하고 만료된 $removed개를 정리했습니다';
  }

  @override
  String historyStorageRetentionSheetSub(String label) {
    return '현재: $label · 변경 시 만료된 일반 항목을 즉시 정리합니다';
  }

  @override
  String get historyStorageRetentionSheetTitle => '기록 보관 기간';

  @override
  String get historyStorageSaveNeedCore => '저장 실패. 로컬 코어 상태를 확인하세요';

  @override
  String historyStorageSizeDetail(String bodies, String history) {
    return '(본문 $bodies · 기록 $history)';
  }

  @override
  String get historyStorageSizeUnknownOk => '알 수 없음(마이그레이션 가능)';

  @override
  String get historyStorageStartMigrate => '이동 시작';

  @override
  String get historyStorageStillNoAllFiles =>
      '권한이 아직 허용되지 않아 공유 폴더에 접근할 수 없습니다';

  @override
  String get historyStorageStorageSubDefault =>
      '데스크톱과 동일하게 본문과 기록을 한 폴더에 저장합니다';

  @override
  String historyStorageStorageSubStats(String size) {
    return '사용량 $size · bodies 및 history 통합 저장';
  }

  @override
  String get historyStorageStorageTitle => '데이터 저장 디렉터리';

  @override
  String get historyStorageSwitchBackFail => '폴더 전환 실패. 잠시 후 다시 시도하세요';

  @override
  String historyStorageSwitchDefaultBody(String target) {
    return '공유 폴더에 접근할 수 없습니다. \"$target\"(으)로 전환하면 이전 데이터는 그대로 유지됩니다.';
  }

  @override
  String get historyStorageSwitchDefaultBtn => '기본으로 전환';

  @override
  String get historyStorageSwitchDefaultTitle => '기본 디렉터리로 전환할까요?';

  @override
  String historyStorageSwitchedBackMsg(String label) {
    return '$label(으)로 전환됨(기존 데이터 유지)';
  }

  @override
  String get historyStorageUnitDay => '일';

  @override
  String kernelApiActionFailedHttp(int code) {
    return '처리 실패 (HTTP $code)';
  }

  @override
  String kernelApiExtendFailedHttp(int code) {
    return '연장 실패 (HTTP $code)';
  }

  @override
  String get kernelApiInvalidExpr => '잘못된 표현식';

  @override
  String kernelApiParseCurlErr(String err) {
    return 'cURL 분석 오류: $err';
  }

  @override
  String get kernelApiParseCurlFailed => 'cURL 분석 실패';

  @override
  String get kernelApiParseFlowFailed => '.flow 파일 분석 실패';

  @override
  String kernelApiPreviewFailedErr(String err) {
    return '미리보기 실패: $err';
  }

  @override
  String kernelApiPreviewFailedHttp(int code) {
    return '미리보기 실패 (HTTP $code)';
  }

  @override
  String kernelApiReplaceFileFailedHttp(int code) {
    return '파일 교체 실패 (HTTP $code)';
  }

  @override
  String get kernelApiSaveNoteFailed => '메모 저장 실패';

  @override
  String kernelApiSaveNoteFailedHttp(int code) {
    return '메모 저장 실패 (HTTP $code)';
  }

  @override
  String kernelApiSaveTimeoutFailedHttp(int code) {
    return '타임아웃 저장 실패 (HTTP $code)';
  }

  @override
  String kernelApiSearchErr(String err) {
    return '검색 오류: $err';
  }

  @override
  String kernelApiSearchFailedHttp(int code) {
    return '검색 실패 (HTTP $code)';
  }

  @override
  String kernelApiUndoReplaceFailedHttp(int code) {
    return '교체 취소 실패 (HTTP $code)';
  }

  @override
  String kernelApiValidateFailedHttp(int code) {
    return '검증 실패 (HTTP $code)';
  }

  @override
  String mcpAiChangesSec(int count) {
    return 'AI가 수정한 규칙 ($count)';
  }

  @override
  String get mcpAiIndepSec => 'AI 독립 기능';

  @override
  String get mcpAiIndepSheetTitle => 'AI 독립 규칙 및 변경 기록';

  @override
  String get mcpAiIsolationSub => '선택 기능은 AI 출처 요청에만 적용됩니다';

  @override
  String get mcpAiIsolationTitle => 'AI 독립 규칙 격리 사용';

  @override
  String mcpAiPortClosed(int port) {
    return '꺼짐(포트 $port)';
  }

  @override
  String get mcpAiPortEnable => '전용 디버깅 포트 활성화';

  @override
  String get mcpAiPortEnableSub => '이 포트를 거치는 요청은 AI 출처로 자동 표시됩니다';

  @override
  String mcpAiPortFail(String err) {
    return 'AI 포트 설정 실패: $err';
  }

  @override
  String mcpAiPortListening(String addr) {
    return '수신 중: $addr';
  }

  @override
  String get mcpAiPortOff => 'AI 포트 꺼짐';

  @override
  String mcpAiPortOn(String addr) {
    return 'AI 포트 켜짐: $addr';
  }

  @override
  String get mcpAiPortTitle => 'AI 디버깅 포트';

  @override
  String get mcpAliasLabel => '별칭';

  @override
  String get mcpAllDevices => '모든 기기';

  @override
  String mcpAuditSec(int count) {
    return '호출 기록 ($count)';
  }

  @override
  String get mcpBatteryTip => '연결 끊김 방지를 위해 배터리 최적화 제외를 권장합니다';

  @override
  String get mcpBearerOffSub => '접근 가능한 모든 클라이언트가 호출할 수 있습니다';

  @override
  String get mcpBearerOnSub => '요청에 Bearer 토큰이 필요합니다';

  @override
  String get mcpBearerPlaceholder => 'Bearer 토큰';

  @override
  String get mcpBearerToggleFail => '토큰 스위치 변경 실패';

  @override
  String get mcpBearerToggleTitle => 'Bearer 토큰 인증 사용';

  @override
  String get mcpChangePortBtn => '포트 변경';

  @override
  String get mcpClearAiMsg => '모든 AI 독립 규칙 및 기록을 비웁니다';

  @override
  String get mcpClearAiTitle => 'AI 독립 설정 비우기';

  @override
  String mcpClientsRunning(int count) {
    return 'MCP 인스턴스 $count개 실행 중';
  }

  @override
  String get mcpCollabHosted => '협업 모드(데스크톱 관리)';

  @override
  String get mcpConfigBtn => '설정';

  @override
  String get mcpCopiedAdb => 'adb forward 명령 복사됨';

  @override
  String get mcpCopiedDeskEp => '데스크톱 MCP 엔드포인트 복사됨';

  @override
  String get mcpCopiedDeskJson => '데스크톱 MCP JSON 복사됨';

  @override
  String get mcpCopiedEp => '엔드포인트 URL 복사됨';

  @override
  String get mcpCopiedJsonCfg => '클라이언트 JSON 복사됨';

  @override
  String get mcpCopiedPlainToken => '토큰 복사됨';

  @override
  String mcpCopiedTokenNamed(String name) {
    return '토큰 $name 복사됨';
  }

  @override
  String get mcpCopyAddrBtn => '주소 복사';

  @override
  String get mcpCopyJsonBtn => 'JSON 복사';

  @override
  String get mcpCopyJsonCfgBtn => 'JSON 설정 복사';

  @override
  String get mcpCopyPlainTip => '원본 복사';

  @override
  String get mcpCopyTokenBtn => '토큰 복사';

  @override
  String get mcpCopyUrlBtn => 'URL 복사';

  @override
  String mcpDebugSession(String id) {
    return '디버그 세션 $id';
  }

  @override
  String get mcpDefaultPort9002 => '기본 9002';

  @override
  String mcpDeleteTokenMsg(String name) {
    return '토큰 \"$name\"을 삭제할까요?';
  }

  @override
  String get mcpDeleteTokenTitle => '토큰 삭제';

  @override
  String get mcpDeskMetaMissing =>
      '데스크톱 MCP 정보를 가져올 수 없습니다. 아래에서 로컬 MCP 상태를 확인할 수 있습니다';

  @override
  String mcpDeskSummary(String name, String state, int tools, String tok) {
    return '데스크톱: $name · $state · 도구 $tools개 · $tok';
  }

  @override
  String mcpDeviceMeta(String ip, int rules) {
    return '$ip · 규칙 $rules개';
  }

  @override
  String get mcpDevicesTitle => '기기 관리';

  @override
  String get mcpEditAliasTitle => '기기 별칭 수정';

  @override
  String get mcpEndBtn => '종료';

  @override
  String mcpIndepRulesChanges(int count) {
    return '독립 규칙 / 복원 ($count)';
  }

  @override
  String mcpIndepRulesSec(int count) {
    return '독립 규칙 ($count)';
  }

  @override
  String get mcpIndepRulesShort => '독립 규칙 / 복원';

  @override
  String get mcpLanListenOffSub => '꺼짐 시 로컬 / adb forward만 허용';

  @override
  String mcpLanListenOnSub(int port) {
    return '포트 $port 켜짐(사설 LAN /mcp 전용)';
  }

  @override
  String get mcpLanListenTitle => 'LAN MCP 수신';

  @override
  String get mcpLanOff => 'LAN MCP 꺼짐';

  @override
  String get mcpLanOnNeedToken => 'LAN MCP 켜짐(토큰 인증). 먼저 토큰을 생성하세요';

  @override
  String mcpLanOnPort(int port) {
    return 'LAN MCP 켜짐(포트 $port)';
  }

  @override
  String mcpLanPortDisplay(int port) {
    return 'LAN 포트: $port';
  }

  @override
  String get mcpLoadFailTitle => 'MCP 상태 로드 실패';

  @override
  String mcpManageDevicesCount(int count) {
    return '기기 관리 ($count)';
  }

  @override
  String get mcpNewBtn => '새로 만들기';

  @override
  String get mcpNewTokenTitle => '새 MCP 액세스 토큰';

  @override
  String get mcpNoAudit => '호출 기록 없음';

  @override
  String get mcpNoChanges => '변경 기록 없음';

  @override
  String get mcpNoDevices => '감지된 기기 없음';

  @override
  String get mcpNoIndepRules => 'AI 독립 규칙 없음';

  @override
  String get mcpNoTokensHint => '토큰 없음. LAN MCP 사용 시 생성을 권장합니다';

  @override
  String get mcpNoTools => '(사용 가능 도구 없음)';

  @override
  String get mcpPortHintDefault => '기본 19002(로컬 관리 포트와 분리)';

  @override
  String get mcpPortLabel => '수신 포트 (1–65535)';

  @override
  String mcpPortSavedLater(int port) {
    return '포트 $port 저장됨(활성화 시 적용)';
  }

  @override
  String mcpPortSwitched(int port) {
    return 'LAN MCP 포트가 $port(으)로 변경됨';
  }

  @override
  String get mcpReadTokenFail => '토큰 읽기 실패';

  @override
  String get mcpReady => '준비됨';

  @override
  String get mcpRestoreBtn => '복원';

  @override
  String mcpRestoreFail(String err) {
    return '복원 실패: $err';
  }

  @override
  String get mcpSegLan => 'LAN';

  @override
  String get mcpSegLocal => '로컬';

  @override
  String get mcpServiceReadyIdle => 'MCP 준비됨(활성 연결 없음)';

  @override
  String get mcpSetPortTitle => 'LAN MCP 포트 설정';

  @override
  String get mcpTitle => 'MCP 서버';

  @override
  String get mcpToggleLanFail => 'LAN MCP 전환 실패';

  @override
  String get mcpTokenCopyNowHint => '지금 복사해 저장하세요(Keystore 암호화 저장):';

  @override
  String get mcpTokenCreatedTitle => '토큰 생성됨';

  @override
  String mcpTokenMeta(String masked, int count, String unused) {
    return '$masked · 호출 $count회$unused';
  }

  @override
  String get mcpTokenNameHint => '예: Cursor / Claude Code / 사무실 PC';

  @override
  String get mcpTokenNameLabel => '토큰 이름';

  @override
  String get mcpTokenNoUse => ' · 사용 기록 없음';

  @override
  String get mcpTokenOff => '토큰 꺼짐';

  @override
  String get mcpTokenOn => '토큰 켜짐';

  @override
  String get mcpTokensSecTitle => '액세스 토큰 (Keystore)';

  @override
  String mcpToolsSec(int count) {
    return '사용 가능 도구 ($count)';
  }

  @override
  String get mcpUnavailable => '사용 불가';

  @override
  String get nativeAndroidDevice => 'Android 기기';

  @override
  String get nativeBuildDebug => '디버그 빌드';

  @override
  String get nativeSigDebug => '디버그 서명';

  @override
  String get nativeSigRelease => '릴리스 서명';

  @override
  String get nativeUnknownCert => '알 수 없는 인증서';

  @override
  String get navCapture => '캡처';

  @override
  String get navCert => '인증서';

  @override
  String get navCollab => '협업';

  @override
  String get navSettings => '설정';

  @override
  String get navTools => '도구';

  @override
  String get networkSettingsBlockQuic => 'QUIC 차단 (UDP 443)';

  @override
  String get networkSettingsBlockQuicSub =>
      '앱을 TCP HTTPS/H2로 전환시켜 캡처 완전성을 높입니다';

  @override
  String get networkSettingsCustomDnsHint => '예: 223.5.5.5 (비우면 시스템)';

  @override
  String get networkSettingsCustomDnsLabel => '사용자 지정 DNS 주소';

  @override
  String get networkSettingsDnsAli => 'AliDNS 223.5.5.5';

  @override
  String get networkSettingsDnsTencent => 'DNSPod 119.29.29.29';

  @override
  String get networkSettingsErrInvalidDns => '유효한 IPv4 / IPv6 주소를 입력하세요';

  @override
  String get networkSettingsErrInvalidDnsSnack =>
      '잘못된 DNS 형식입니다. 유효한 IPv4/IPv6 주소를 입력하세요';

  @override
  String get networkSettingsHintFooter =>
      '팁: 비우고 저장하면 기본 DNS로 돌아갑니다. 다음 VPN 시작 시 적용됩니다.';

  @override
  String get networkSettingsQuickSelectDns => '자주 사용하는 DNS';

  @override
  String networkSettingsSavedCustomDns(String dns) {
    return 'DNS 설정 저장됨: $dns';
  }

  @override
  String get networkSettingsSavedSystemDns => '시스템 DNS로 전환했습니다';

  @override
  String get networkSettingsSecQuic => 'QUIC 및 전송 제어';

  @override
  String get networkSettingsSecUpstreamDns => '업스트림 DNS 서버';

  @override
  String get networkSettingsTitle => '네트워크 및 DNS';

  @override
  String get permissionsBatterySubManual =>
      '수동 확인됨(일부 ROM은 표준 화이트리스트에 반영되지 않음)';

  @override
  String get permissionsBatterySubMissing =>
      'Doze 예외 미등록. 기기 설정에서 무제한이면 \'활성화됨\'을 누르세요';

  @override
  String get permissionsBatterySubRestricted =>
      '시스템에서 백그라운드를 제한 중입니다. 제한을 해제하세요';

  @override
  String get permissionsBatterySubWhitelist => '배터리 최적화 제외됨 · 백그라운드 연결 유지';

  @override
  String get permissionsBatteryTitle => '배터리 최적화 무시';

  @override
  String get permissionsConfirmed => '확인됨';

  @override
  String get permissionsGoSettings => '설정으로';

  @override
  String get permissionsNotifEnableBtn => '알림 켜기';

  @override
  String get permissionsNotifSubOff => '알림 미허용으로 중단점 및 연결 끊김 알림이 차단됩니다';

  @override
  String get permissionsNotifSubOn => '상시 알림, 중단점 빠른 작업 및 연결 끊김 알림 정상';

  @override
  String get permissionsNotifTitle => '상태 및 중단점 알림';

  @override
  String get permissionsOverlayNeedGrant => '먼저 시스템 설정에서 오버레이 권한을 켜세요';

  @override
  String get permissionsOverlaySubGranted => '허용됨 · 필요 시 켜기';

  @override
  String get permissionsOverlaySubNeed => '켤 때 \'다른 앱 위에 표시\' 권한을 요청합니다';

  @override
  String get permissionsOverlaySubRunning => '실행 중 · 실시간 카운트, 미리보기 및 중단점 알림';

  @override
  String get permissionsOverlayTitle => '플로팅 캡처 오버레이';

  @override
  String get permissionsRestoreReminder => '알림 복원';

  @override
  String get permissionsSecBg => '백그라운드 및 알림';

  @override
  String get permissionsSecShortcuts => '빠른 제어';

  @override
  String get permissionsTileAddBtn => '빠른 설정 타일 추가';

  @override
  String get permissionsTileDesc => '알림창에서 원탭으로 캡처를 켜고 끌 수 있습니다. 길게 눌러 앱을 엽니다.';

  @override
  String get permissionsTileManualFallback => '빠른 설정 편집에서 Qing 캡처 타일을 추가하세요';

  @override
  String get permissionsTileReqSent => '시스템 추가 창이 표시되었습니다(안 보이면 수동으로 추가하세요)';

  @override
  String get permissionsTileTitle => '빠른 설정 타일';

  @override
  String get permissionsTitle => '바로가기 및 시스템 권한';

  @override
  String get qrHint => 'PC qing의 \'모바일 인증서 / QR\' 창을 비추면 IP와 포트가 자동 입력됩니다';

  @override
  String get qrTitle => '데스크톱 QR 코드 스캔';

  @override
  String get rewriteActSetOverwrite => '설정(추가/덮어쓰기)';

  @override
  String get rewriteAddFormField => '폼 필드 추가';

  @override
  String get rewriteAddJsonField => 'JSON 필드 추가';

  @override
  String get rewriteAddRuleBtn => '규칙 추가';

  @override
  String rewriteAddScopeItem(String scope) {
    return '$scope 항목 추가';
  }

  @override
  String rewriteAddSideHeader(String side) {
    return '$side 헤더 추가';
  }

  @override
  String get rewriteAddTextReplace => '텍스트/정규식 치환 추가';

  @override
  String get rewriteAllStatusCodes => '모든 코드';

  @override
  String get rewriteAlreadyBottom => '이미 맨 아래입니다';

  @override
  String get rewriteAlreadyTop => '이미 맨 위입니다';

  @override
  String get rewriteBatchDeleteMenu => '일괄 삭제';

  @override
  String get rewriteBatchDisable => '일괄 비활성화';

  @override
  String get rewriteBatchEnable => '일괄 활성화';

  @override
  String get rewriteBatchExportMenu => '선택 내보내기 (.config)';

  @override
  String get rewriteBatchMoveMenu => '폴더로 이동…';

  @override
  String get rewriteBodyModeDyn => '동적 템플릿';

  @override
  String get rewriteBodyModeEmpty => '빈 본문';

  @override
  String get rewriteBodyModeFile => '로컬 파일';

  @override
  String get rewriteBodyModeText => '텍스트';

  @override
  String get rewriteClipNoHeaders => '클립보드에서 유효한 헤더를 찾지 못했습니다';

  @override
  String get rewriteCollabUploadTip => '협업 모드에서는 선택한 파일이 데스크톱으로 자동 업로드됩니다';

  @override
  String rewriteCopiedHeaders(int count) {
    return '헤더 $count개 복사됨';
  }

  @override
  String get rewriteCreateMissingShort => '없으면 자동 추가';

  @override
  String rewriteDefaultNamePrefix(String target) {
    return '재작성 $target';
  }

  @override
  String rewriteDeleteFolderEmpty(String name) {
    return '빈 폴더 \"$name\"을 삭제할까요?';
  }

  @override
  String rewriteDeleteFolderNonEmpty(String name, int count) {
    return '폴더 \"$name\" 및 하위 규칙 $count개를 삭제할까요?';
  }

  @override
  String get rewriteDeleteFolderTitle => '폴더 삭제';

  @override
  String rewriteDeleteManyMsg(int count) {
    return '선택한 $count개 규칙을 영구 삭제할까요?';
  }

  @override
  String rewriteDeleteOneMsg(String name) {
    return '\"$name\"을 영구 삭제할까요?';
  }

  @override
  String get rewriteDeleteOpTip => '작업 삭제';

  @override
  String get rewriteDeleteTitle => '재작성 규칙 삭제';

  @override
  String rewriteDeletedCount(int count) {
    return '규칙 $count개 삭제됨';
  }

  @override
  String get rewriteDupRowTip => '행 복제';

  @override
  String get rewriteDynReqTplLabel => '동적 요청 JSON 템플릿';

  @override
  String get rewriteDynRespTplLabel => '동적 응답 JSON 템플릿';

  @override
  String get rewriteDynSideReq => '동적 요청';

  @override
  String get rewriteDynSideResp => '동적 응답';

  @override
  String get rewriteDynTplHint => '유효한 JSON 템플릿(| list 지원)';

  @override
  String get rewriteDynVarsSupported =>
      '지원 변수: req.data.*, req.json.*, req.form.*, req.query.*, req.headers.*, req.method, req.path, req.url, req.body';

  @override
  String get rewriteEditorEditTitle => '재작성 규칙 편집';

  @override
  String get rewriteEditorNameHint => '예: 사용자 정보 API 모킹';

  @override
  String get rewriteEditorNewTitle => '새 재작성 규칙';

  @override
  String get rewriteEditorTypeLabel => '재작성 유형';

  @override
  String rewriteEmptyBodyWarn(String side) {
    return '일치 시 $side 본문을 빈 내용(0바이트)으로 교체합니다';
  }

  @override
  String rewriteEmptyHeadersWarn(String side) {
    return '비우고 저장하면 모든 $side 헤더가 삭제됩니다';
  }

  @override
  String get rewriteEmptySub =>
      '재작성 규칙이 없습니다.\n교체/리다이렉트/수정 5종 및 .config 가져오기/내보내기 지원';

  @override
  String rewriteEnableModScope(String scope) {
    return '$scope 수정 활성화';
  }

  @override
  String rewriteEnableReplaceBody(String side) {
    return '$side 본문 교체 활성화';
  }

  @override
  String rewriteEnableReplaceHeaders(String side) {
    return '$side 헤더 교체(비우면 전체 삭제)';
  }

  @override
  String rewriteEnableReplaceLine(String side) {
    return '$side 줄 교체 활성화';
  }

  @override
  String get rewriteErrAddOneMod => '활성화된 탭에 유효한 수정 규칙을 하나 이상 추가하세요';

  @override
  String get rewriteErrCheckMods => '수정 작업 항목을 확인하세요';

  @override
  String rewriteErrDynTplEmpty(String side) {
    return '$side 템플릿은 비워 둘 수 없습니다';
  }

  @override
  String rewriteErrDynTplJson(String side) {
    return '$side 템플릿이 유효한 JSON이 아닙니다(req.xxx 같은 플레이스홀더 제외)';
  }

  @override
  String rewriteErrEnableOnePart(String side) {
    return '$side 줄/$side 헤더/$side 본문 중 하나 이상 켜세요';
  }

  @override
  String get rewriteErrEnableOneReq => '쿼리 / 요청 헤더 / 요청 본문 중 하나 이상을 활성화하세요';

  @override
  String get rewriteErrEnableOneResp => '응답 헤더 / 응답 본문 중 하나 이상을 활성화하세요';

  @override
  String get rewriteErrEnterBodyFind => '본문 치환의 \'찾기\' 내용을 입력하세요';

  @override
  String get rewriteErrEnterFormField => '폼 필드 이름을 입력하세요';

  @override
  String rewriteErrEnterFormMatch(String key) {
    return '폼 필드 \"$key\"의 치환 대상 텍스트를 입력하세요';
  }

  @override
  String rewriteErrEnterInnerJsonPath(String field) {
    return '폼 필드 \"$field\" 내 JSON 경로를 입력하세요';
  }

  @override
  String get rewriteErrEnterJsonPath => 'JSON 경로를 입력하세요(예: data.user.isVip)';

  @override
  String rewriteErrEnterMatch(String side) {
    return '$side \'일치\' 내용을 입력하세요';
  }

  @override
  String get rewriteErrEnterOuterFormField =>
      '외부 폼 필드 이름을 입력하세요(예: data / payload)';

  @override
  String get rewriteErrEnterReplaceHeader => '부분 치환할 헤더 이름을 입력하세요';

  @override
  String rewriteErrEnterScopeName(String side) {
    return '$side 이름을 입력하세요';
  }

  @override
  String rewriteErrFormJsonNum(String field, String key) {
    return '폼[$field] JSON 경로 \"$key\"의 숫자 값이 유효하지 않습니다';
  }

  @override
  String rewriteErrFormJsonSyntax(String field, String key) {
    return '폼[$field] JSON 경로 \"$key\"의 JSON 구문이 올바르지 않습니다';
  }

  @override
  String get rewriteErrInvalidJsonFile => '파일이 유효한 JSON이 아닙니다';

  @override
  String rewriteErrJsonPathNum(String key) {
    return 'JSON 경로 \"$key\"의 숫자 값이 유효하지 않습니다';
  }

  @override
  String rewriteErrJsonPathSyntax(String key) {
    return 'JSON 경로 \"$key\"의 JSON 구문이 올바르지 않습니다';
  }

  @override
  String get rewriteErrNeedFilePath => '로컬 파일 경로를 선택하거나 입력하세요';

  @override
  String get rewriteErrNeedFilterOrStd => '필터 표현식을 입력하거나 표준 URL로 전환하세요';

  @override
  String get rewriteErrNeedRedirectTo => '리다이렉트 대상 URL을 입력하세요';

  @override
  String get rewriteErrNeedUrlRule => 'URL 일치 규칙을 입력하세요';

  @override
  String get rewriteErrNoRulesInFile => '파일에 재작성 규칙이 없습니다';

  @override
  String get rewriteErrStatusRange => '상태 코드는 100~599 사이의 정수여야 합니다';

  @override
  String rewriteExportedCountName(int count, String name) {
    return '규칙 $count개 내보냄($name)';
  }

  @override
  String get rewriteFallbackRuleName => '규칙';

  @override
  String get rewriteFileUploadFail => '파일 업로드 실패';

  @override
  String rewriteFileUploaded(String name, String size) {
    return '코어 업로드 완료($name · $size B)';
  }

  @override
  String get rewriteFilterHint =>
      '예: host == \"api.example.com\" && method == \"POST\"';

  @override
  String rewriteFilterSummary(String filter) {
    return '필터: $filter';
  }

  @override
  String get rewriteFindRegexMultiline => '찾기 / 정규식(여러 줄 지원)';

  @override
  String get rewriteFolderEmpty => '이 폴더에 규칙이 없습니다';

  @override
  String get rewriteFolderExists => '같은 이름의 폴더가 있습니다';

  @override
  String rewriteFolderToggled(String state, String folder, int count) {
    return '\"$folder\"의 규칙 $count개 $state';
  }

  @override
  String get rewriteFoldersTitle => '재작성 폴더';

  @override
  String get rewriteFormDelCond => '조건 값(비우면 무조건 삭제)';

  @override
  String get rewriteFormFieldUrlEnc => '폼 필드명(x-www-form-urlencoded)';

  @override
  String get rewriteFormSetHint => '대상 값(다른 필드 원본 유지)';

  @override
  String get rewriteHeaderEx => '헤더명(예: Authorization)';

  @override
  String get rewriteHeaderName => '헤더 이름';

  @override
  String get rewriteHeaderValue => '헤더 값';

  @override
  String rewriteImportedCount(int count) {
    return '규칙 $count개 가져옴';
  }

  @override
  String get rewriteJsonPathDelHint => '삭제할 JSON 경로';

  @override
  String get rewriteJsonPathHintFull => 'JSON 경로(예: data.user.isVip)';

  @override
  String get rewriteKeep => '유지';

  @override
  String get rewriteLegacyBody => '본문 Body';

  @override
  String get rewriteLegacyFindOverwrite => '찾기(비우면 전체 덮어쓰기)';

  @override
  String get rewriteLegacyHeader => '헤더 Header';

  @override
  String get rewriteLegacyRedirect => '리다이렉트 URL';

  @override
  String get rewriteLegacyRemoveHeader => '헤더 삭제';

  @override
  String get rewriteLegacyReplaceWith => '치환 내용';

  @override
  String get rewriteLegacySetOverwrite => '설정/덮어쓰기';

  @override
  String get rewriteLegacySingleTarget => '구형 단일';

  @override
  String get rewriteLegacyStatus => '상태 코드 Status';

  @override
  String get rewriteLegacyTargetStatus => '대상 상태 코드';

  @override
  String get rewriteLegacyTargetUrl => '대상 URL';

  @override
  String rewriteLoadErrEx(String err) {
    return '로드 오류: $err';
  }

  @override
  String get rewriteLoadErrLock => '로드 실패로 덮어쓰기 방지를 위해 저장이 잠겼습니다';

  @override
  String get rewriteLoadFailTitle => '로드 실패';

  @override
  String get rewriteLocalFileLabel => '로컬 파일 경로(업로드 후 자동 입력)';

  @override
  String get rewriteMasterOff => '재작성 꺼짐';

  @override
  String get rewriteMasterOffBanner => '마스터 스위치가 꺼져 있어 아래 규칙이 적용되지 않습니다';

  @override
  String get rewriteMasterOn => '재작성 켜짐';

  @override
  String get rewriteMatchAdvBtn => '고급 표현식';

  @override
  String get rewriteMatchCondLabel => '일치 조건';

  @override
  String get rewriteMatchStdBtn => '표준 일치';

  @override
  String get rewriteMatchTextRegex => '일치 텍스트 / 정규식';

  @override
  String get rewriteMenuBatchSelect => '일괄 선택 관리';

  @override
  String get rewriteMenuExportAll => '전체 내보내기 (.config)';

  @override
  String get rewriteMenuExportOne => '이 규칙 내보내기 (.config)';

  @override
  String get rewriteMenuImport => '가져오기 (.config)';

  @override
  String get rewriteMenuReload => '다시 로드';

  @override
  String rewriteModBodyReplace(String pat, String rep, String flags) {
    return '본문 치환 $pat -> $rep$flags';
  }

  @override
  String rewriteModFormJsonRemove(String field, String key) {
    return '폼[$field] JSON $key 삭제';
  }

  @override
  String rewriteModFormJsonSet(String field, String key, String val) {
    return '폼[$field] JSON $key = $val';
  }

  @override
  String rewriteModFormRemove(String key, String suffix) {
    return '폼 삭제 $key$suffix';
  }

  @override
  String rewriteModFormReplace(
    String key,
    String pat,
    String rep,
    String flags,
  ) {
    return '폼 치환 $key: $pat -> $rep$flags';
  }

  @override
  String rewriteModFormSet(String key, String val) {
    return '폼 $key = $val';
  }

  @override
  String get rewriteModHelperBtn => '수정 도우미';

  @override
  String rewriteModJsonRemove(String key) {
    return 'JSON 삭제 $key';
  }

  @override
  String rewriteModRemoveHeader(String key, String suffix) {
    return '헤더 삭제 $key$suffix';
  }

  @override
  String rewriteModRemoveParam(String key, String suffix) {
    return '쿼리 삭제 $key$suffix';
  }

  @override
  String rewriteModReplaceHeader(
    String key,
    String pat,
    String rep,
    String flags,
  ) {
    return '헤더 치환 $key: $pat -> $rep$flags';
  }

  @override
  String rewriteModReplaceParam(
    String prefix,
    String pat,
    String rep,
    String flags,
  ) {
    return '쿼리 치환 $prefix$pat -> $rep$flags';
  }

  @override
  String get rewriteModScopeDisabledHint => '비활성 상태입니다. 스위치를 켜거나 수정 도우미를 사용하세요';

  @override
  String rewriteModSetHeader(String key, String val) {
    return '헤더 설정 $key: $val';
  }

  @override
  String rewriteModSetParam(String key, String val) {
    return '쿼리 설정 $key=$val';
  }

  @override
  String get rewriteMoveDownTip => '아래로 이동';

  @override
  String get rewriteMovedBackRoot => '루트로 이동됨';

  @override
  String get rewriteNewMethod => '새 메서드';

  @override
  String get rewriteNewPath => '새 경로(비우면 유지)';

  @override
  String get rewriteNewRuleBtn => '새 규칙';

  @override
  String get rewriteNoFoldersHint => '폴더가 없습니다. 위에서 새로 만들 수 있습니다';

  @override
  String get rewriteNoHeadersToCopy => '복사할 헤더가 없습니다';

  @override
  String rewriteNoMatchQuery(String query) {
    return '\"$query\"와 일치하는 규칙이 없습니다';
  }

  @override
  String rewriteNoModItemsHint(String scope) {
    return '$scope 수정 항목이 없습니다';
  }

  @override
  String get rewriteNotLoadedCancelled => '미로드 상태로 저장 취소됨';

  @override
  String get rewriteNotLoadedRefresh => '설정이 로드되지 않았습니다. 새로고침 후 다시 시도하세요';

  @override
  String get rewriteNumHint => '숫자(예: 100 또는 9.9)';

  @override
  String get rewriteOuterFormHintFull => '외부 폼 필드명(예: data / payload)';

  @override
  String get rewriteParamAllOpt => '파라미터명(비우면 전체)';

  @override
  String get rewriteParamEx => '파라미터명(예: env)';

  @override
  String rewritePartBody(String side) {
    return '$side 본문';
  }

  @override
  String rewritePartHeaders(String side) {
    return '$side 헤더';
  }

  @override
  String rewritePartLine(String side) {
    return '$side 줄';
  }

  @override
  String get rewritePaste => '붙여넣기';

  @override
  String rewritePastedHeaders(int count) {
    return '헤더 $count개 붙여넣음';
  }

  @override
  String get rewritePickFileBtn => '파일 선택';

  @override
  String get rewritePickHttpStatus => 'HTTP 상태 코드 선택';

  @override
  String get rewritePreserveHost => '원본 Host 헤더 유지 (preserveHost)';

  @override
  String get rewriteRedirectExLabel => '제외 URL(선택, * 지원)';

  @override
  String get rewriteRedirectToLabel => '리다이렉트 대상 URL(/*로 끝내면 하위 경로 연결)';

  @override
  String get rewriteRenameTitle => '규칙 이름 변경';

  @override
  String get rewriteReplaceEmptyDel => '치환 내용(비우면 삭제, \$1/\$0)';

  @override
  String get rewriteRespStatusRange => '상태 코드 (100~599)';

  @override
  String get rewriteRuleAdded => '규칙 추가됨';

  @override
  String get rewriteRuleSaved => '규칙 저장됨';

  @override
  String get rewriteSaveCfgFail => '설정 저장 실패';

  @override
  String get rewriteSaveMasterFail => '마스터 스위치 저장 실패';

  @override
  String get rewriteSaveRuleBtn => '규칙 저장';

  @override
  String rewriteSaveRuleErr(String err) {
    return '규칙 저장 실패: $err';
  }

  @override
  String get rewriteScopeHeader => '헤더';

  @override
  String get rewriteScopeQuery => '파라미터';

  @override
  String get rewriteSearchHint => '이름, URL, 필터 또는 폴더 검색…';

  @override
  String get rewriteSelectAllCurrent => '전체 선택';

  @override
  String rewriteSideBodyContentLabel(String side) {
    return '$side 본문(비우면 $side 지우기)';
  }

  @override
  String get rewriteSideReq => '요청';

  @override
  String get rewriteSideResp => '응답';

  @override
  String get rewriteSumClearReqBody => '요청 본문 비우기';

  @override
  String get rewriteSumClearRespBody => '응답 본문 비우기';

  @override
  String get rewriteSumDynReqTpl => '동적 요청 템플릿';

  @override
  String get rewriteSumDynRespTpl => '동적 응답 템플릿';

  @override
  String get rewriteSumEmptyBody => '빈 본문';

  @override
  String get rewriteSumEmptyRespBody => '빈 응답 본문';

  @override
  String rewriteSumExclude(String val) {
    return ' (제외 $val)';
  }

  @override
  String get rewriteSumFileBody => '파일 본문';

  @override
  String rewriteSumLegacyHeader(
    String side,
    String op,
    String name,
    String rest,
  ) {
    return '$side 헤더 $op $name$rest';
  }

  @override
  String rewriteSumLegacyOverwriteBody(String side) {
    return '$side 본문 덮어쓰기';
  }

  @override
  String rewriteSumLegacyReplaceBody(String side, String match, String rep) {
    return '$side 본문 치환 \"$match\" → \"$rep\"';
  }

  @override
  String rewriteSumLegacyStatus(String val) {
    return '상태 코드 → $val';
  }

  @override
  String rewriteSumLegacyUrl(String val) {
    return '요청 URL → $val';
  }

  @override
  String get rewriteSumLocalFile => '로컬 파일';

  @override
  String rewriteSumModCount(String label, int count, String preview) {
    return '$label · $count개 · $preview';
  }

  @override
  String rewriteSumModEmpty(String label) {
    return '$label · 활성 작업 없음';
  }

  @override
  String get rewriteSumNoEnabledParts => '활성 항목 없음';

  @override
  String get rewriteSumPreserveHost => ' · Host 유지';

  @override
  String rewriteSumRedirect(String to, String ph, String ex) {
    return '리다이렉트 → $to$ph$ex';
  }

  @override
  String rewriteSumReplaceReqWrap(String parts) {
    return '요청 교체($parts)';
  }

  @override
  String rewriteSumReplaceRespWrap(String parts) {
    return '응답 교체($parts)';
  }

  @override
  String rewriteSumReqBodyChars(int count) {
    return '요청 본문 $count자';
  }

  @override
  String get rewriteSumReqHeadersClear => '요청 헤더 비우기';

  @override
  String rewriteSumReqHeadersCnt(int count) {
    return '요청 헤더 $count개';
  }

  @override
  String rewriteSumReqLine(String val) {
    return '요청 줄 $val';
  }

  @override
  String rewriteSumRespBodyChars(int count) {
    return '응답 본문 $count자';
  }

  @override
  String get rewriteSumRespHeadersClear => '응답 헤더 비우기';

  @override
  String rewriteSumRespHeadersCnt(int count) {
    return '응답 헤더 $count개';
  }

  @override
  String rewriteSumStatus(String val) {
    return '상태 $val';
  }

  @override
  String get rewriteTargetFormReq => '대상 폼 필드명(필수)';

  @override
  String get rewriteTargetStrHint => '대상 문자열';

  @override
  String get rewriteTitle => '재작성 규칙';

  @override
  String rewriteToggledCount(String state, int count) {
    return '규칙 $count개 $state';
  }

  @override
  String get rewriteTypeLegacyReq => '요청(구)';

  @override
  String get rewriteTypeLegacyResp => '응답(구)';

  @override
  String get rewriteTypeModifyReq => '요청 수정';

  @override
  String get rewriteTypeModifyResp => '응답 수정';

  @override
  String get rewriteTypeRedirect => '리다이렉트';

  @override
  String get rewriteTypeReplaceReq => '요청 교체';

  @override
  String get rewriteTypeReplaceResp => '응답 교체';

  @override
  String get rewriteUrlMatchExpr => 'URL / 호스트 패턴';

  @override
  String get rewriteUrlQueryParams => 'URL 쿼리 파라미터';

  @override
  String get rewriteValidJsonHint => '유효한 JSON(예: a: 1)';

  @override
  String get rewriteVarHelperBtn => '변수 도우미';

  @override
  String get rewriteWildcardHelp => '와일드카드 사용(* 전체, ? 한 문자)';

  @override
  String get rewriteDynamicAssistAppendBodyBtn => '본문에 추가';

  @override
  String rewriteDynamicAssistAppendedBody(String expr) {
    return '본문에 $expr 추가됨';
  }

  @override
  String get rewriteDynamicAssistAuto => '자동';

  @override
  String get rewriteDynamicAssistFilterRecentHint => '최근 URL / 메서드 필터…';

  @override
  String rewriteDynamicAssistLiveVal(String val) {
    return '실시간 값: $val';
  }

  @override
  String get rewriteDynamicAssistLookupHint => 'ID, 값 또는 필드명 입력…';

  @override
  String get rewriteDynamicAssistLookupLabel => '값 / 필드명으로 변수 역조회';

  @override
  String get rewriteDynamicAssistMatchContainsKey => '키 포함';

  @override
  String get rewriteDynamicAssistMatchContainsValue => '값 포함';

  @override
  String get rewriteDynamicAssistMatchExactKey => '키 이름 일치';

  @override
  String get rewriteDynamicAssistMatchExactValue => '값 정확히 일치';

  @override
  String get rewriteDynamicAssistMatchListItem => '목록 항목 일치';

  @override
  String get rewriteDynamicAssistMatchRule => '일치';

  @override
  String rewriteDynamicAssistMatchesSec(int count) {
    return '일치 결과 ($count개, 탭하여 선택)';
  }

  @override
  String get rewriteDynamicAssistNeedTargetVal =>
      '위에서 대상 값을 입력하거나 값이 있는 필드를 선택하세요';

  @override
  String get rewriteDynamicAssistNoRecentFlows =>
      '최근 트래픽이 없습니다. 요청을 보내거나 샘플 붙여넣기로 전환하세요';

  @override
  String get rewriteDynamicAssistOutputList => '배열 출력 | list';

  @override
  String get rewriteDynamicAssistPasteLabel =>
      '원본 요청 붙여넣기(HTTP / JSON / Form / Query / Header)';

  @override
  String get rewriteDynamicAssistPasteSample => '샘플 붙여넣기';

  @override
  String get rewriteDynamicAssistPreviewFail => '템플릿 미리보기 실패';

  @override
  String get rewriteDynamicAssistPreviewOk => '미리보기 성공(코어 렌더링)';

  @override
  String get rewriteDynamicAssistRecentCaptures => '최근 트래픽';

  @override
  String get rewriteDynamicAssistRefreshFlowsTip => '목록 새로고침';

  @override
  String get rewriteDynamicAssistRetryPreview => '다시 계산';

  @override
  String get rewriteDynamicAssistSmartReplaceBtn => '스마트 치환';

  @override
  String rewriteDynamicAssistSmartReplaced(int count) {
    return '본문 내 $count곳 스마트 치환됨';
  }

  @override
  String get rewriteDynamicAssistSub => '요청 샘플 분석, 변수 역조회 및 실시간 미리보기';

  @override
  String rewriteDynamicAssistTargetNotFound(String target) {
    return '본문에서 \"$target\"을 찾지 못했습니다. 추가 또는 복사를 사용하세요';
  }

  @override
  String get rewriteDynamicAssistTitleReq => '동적 요청 · 변수 도우미';

  @override
  String get rewriteDynamicAssistTitleResp => '동적 응답 · 변수 도우미';

  @override
  String rewriteDynamicAssistVarsTreeSec(int count) {
    return '변수 트리(총 $count개)';
  }

  @override
  String get rewriteModifyAssistActFormJsonRemove => '폼 내장 JSON 삭제';

  @override
  String get rewriteModifyAssistActFormJsonSet => '폼 내장 JSON 설정';

  @override
  String get rewriteModifyAssistActFormRemove => '폼 필드 삭제';

  @override
  String get rewriteModifyAssistActFormReplace => '폼 값 치환';

  @override
  String get rewriteModifyAssistActFormSet => '폼 필드 설정';

  @override
  String get rewriteModifyAssistActJsonRemove => 'JSON 삭제';

  @override
  String get rewriteModifyAssistActJsonSet => 'JSON 값 설정';

  @override
  String get rewriteModifyAssistActRemove => '삭제';

  @override
  String get rewriteModifyAssistActReplace => '부분 치환';

  @override
  String get rewriteModifyAssistActSet => '설정';

  @override
  String get rewriteModifyAssistActTextReplace => '텍스트/정규식 치환';

  @override
  String get rewriteModifyAssistAddAndPreview => '추가 및 미리보기';

  @override
  String rewriteModifyAssistAddedToRule(String summary) {
    return '규칙에 추가됨: $summary';
  }

  @override
  String get rewriteModifyAssistAfterBody => '변경 후 본문';

  @override
  String rewriteModifyAssistAfterFormFields(int count) {
    return '변경 후 폼 필드 ($count)';
  }

  @override
  String get rewriteModifyAssistAfterHeaders => '변경 후 헤더';

  @override
  String rewriteModifyAssistApplyAllArray(String path) {
    return '배열 전체 항목에 적용 ($path)';
  }

  @override
  String get rewriteModifyAssistCreateMissing => '없으면 자동 추가 (createMissing)';

  @override
  String get rewriteModifyAssistEmptyBody => '(빈 본문)';

  @override
  String get rewriteModifyAssistEmptyFormFields => '일치하는 폼 필드 없음';

  @override
  String rewriteModifyAssistEmptyScopeItems(String scope) {
    return '선택할 $scope 항목 없음';
  }

  @override
  String rewriteModifyAssistExistingCount(int count) {
    return '현재 규칙 $count개';
  }

  @override
  String get rewriteModifyAssistFilterFieldHint => '이름 / 경로 / 값 필터…';

  @override
  String get rewriteModifyAssistLblAction => '동작';

  @override
  String get rewriteModifyAssistLblFindRegex => '찾을 내용 / 정규식';

  @override
  String get rewriteModifyAssistLblFormField => '폼 필드명';

  @override
  String get rewriteModifyAssistLblFormFieldReq => '폼 필드명(필수)';

  @override
  String get rewriteModifyAssistLblFormJsonPath =>
      '폼 내장 JSON 경로(예: user.isVip)';

  @override
  String get rewriteModifyAssistLblHeaderName => '헤더명';

  @override
  String get rewriteModifyAssistLblHeaderReq => '헤더명(필수)';

  @override
  String get rewriteModifyAssistLblJsonPath => 'JSON 경로(예: data.user.isVip)';

  @override
  String get rewriteModifyAssistLblNullFixed => 'null 고정';

  @override
  String get rewriteModifyAssistLblOuterForm => '외부 폼 필드명(예: data / payload)';

  @override
  String get rewriteModifyAssistLblParamName => '파라미터명';

  @override
  String get rewriteModifyAssistLblParamOpt => '파라미터명(비우면 전체)';

  @override
  String get rewriteModifyAssistLblRemoveCond => '조건 값(비우면 무조건 삭제)';

  @override
  String get rewriteModifyAssistLblReplaceWith => '치환 내용(정규식 \$1/\$0 지원)';

  @override
  String get rewriteModifyAssistLblScope => '대상';

  @override
  String get rewriteModifyAssistLblSetValHint => '대상 값(덮어쓰기 또는 추가)';

  @override
  String get rewriteModifyAssistLblTargetVal => '대상 값';

  @override
  String get rewriteModifyAssistLblValueType => '값 유형';

  @override
  String get rewriteModifyAssistNeedFieldOrPath =>
      '먼저 필드명 / JSON 경로를 선택하거나 입력하세요';

  @override
  String get rewriteModifyAssistNeedOuterForm => '먼저 외부 폼 필드 이름을 입력하세요';

  @override
  String get rewriteModifyAssistNeedSearchText => '찾을 텍스트 또는 정규식을 입력하세요';

  @override
  String get rewriteModifyAssistNoRecentFlows => '최근 트래픽이 없습니다. 샘플 붙여넣기로 전환하세요';

  @override
  String get rewriteModifyAssistPasteReqLabel =>
      '요청 붙여넣기(HTTP / JSON / Query / Headers)';

  @override
  String get rewriteModifyAssistPasteRespLabel =>
      '응답 붙여넣기(HTTP / JSON / Headers / 텍스트)';

  @override
  String rewriteModifyAssistPreviewErrItem(String summary, String err) {
    return '$summary — 오류: $err';
  }

  @override
  String rewriteModifyAssistPreviewHit(int count) {
    return '미리보기 일치($count개 적용)';
  }

  @override
  String get rewriteModifyAssistPreviewNoChange => '미리보기 완료(변경 없음)';

  @override
  String get rewriteModifyAssistQueryChanges => 'Query 변경';

  @override
  String get rewriteModifyAssistQuickGenHeader => '빠른 수정 항목 생성';

  @override
  String get rewriteModifyAssistRefreshPreview => '미리보기 새로고침';

  @override
  String get rewriteModifyAssistScopeParam => '쿼리';

  @override
  String get rewriteModifyAssistScopeReqBody => '요청 본문';

  @override
  String get rewriteModifyAssistScopeReqHeader => '요청 헤더';

  @override
  String get rewriteModifyAssistScopeRespBody => '응답 본문';

  @override
  String get rewriteModifyAssistScopeRespHeader => '응답 헤더';

  @override
  String get rewriteModifyAssistSub => '필드를 탭하여 수정 항목 생성 및 실시간 Diff 미리보기';

  @override
  String get rewriteModifyAssistTapToFill => '필드를 탭하여 위에 채우기';

  @override
  String get rewriteModifyAssistTitleReq => '요청 수정 · 도우미';

  @override
  String get rewriteModifyAssistTitleResp => '응답 수정 · 도우미';

  @override
  String get rewriteModifyAssistTypeBool => '불리언';

  @override
  String get rewriteModifyAssistTypeNumber => '숫자';

  @override
  String get rewriteModifyAssistTypeString => '문자열';

  @override
  String get settingsBannerAction => '설정하기';

  @override
  String get settingsBannerSub => '화면 꺼짐 연결 끊김 및 중단점 알림 누락 방지를 위해 설정을 권장합니다';

  @override
  String get settingsItemAbout => 'Qing 정보';

  @override
  String get settingsItemAppFilter => '앱별 캡처 필터';

  @override
  String get settingsItemAppearance => '외관 및 테마';

  @override
  String get settingsItemCaptureProto => '캡처 및 프로토콜';

  @override
  String get settingsItemDiag => '코어 상태 및 진단';

  @override
  String get settingsItemHistoryStorage => '기록 및 저장소';

  @override
  String get settingsItemNetDns => '네트워크 및 DNS';

  @override
  String get settingsItemShortcutsPerm => '바로가기 및 시스템 권한';

  @override
  String get settingsItemUpstream => '업스트림 프록시 및 프리셋';

  @override
  String settingsNewVersionBadge(String ver) {
    return '새 버전 $ver';
  }

  @override
  String get settingsPendingConfig => '설정 필요';

  @override
  String get settingsSecCaptureNet => '캡처 및 네트워크';

  @override
  String get settingsSecExpSys => '환경 및 시스템';

  @override
  String get settingsSecStatusAbout => '상태 및 정보';

  @override
  String get settingsSubBlacklist => '차단 목록';

  @override
  String get settingsSubCoreNotStartedLocal => '코어 중지됨 · 로컬 설정만 가능';

  @override
  String get settingsSubCoreReadyProto => '코어 준비됨 · HTTPS 및 프로토콜 설정';

  @override
  String settingsSubDiagDisk(String size) {
    return '준비됨 · 디스크 $size';
  }

  @override
  String get settingsSubDiagReady => '준비됨 · 지표 확인 및 진단 복사';

  @override
  String get settingsSubDiagStopped => '중지됨 · 상태 및 진단 보기';

  @override
  String settingsSubDiagTunActive(int count) {
    return '준비됨 · TUN 실행 중($count 활성)';
  }

  @override
  String get settingsSubDnsSystem => 'DNS: 시스템';

  @override
  String get settingsSubFilterAll => '현재: 모든 앱';

  @override
  String settingsSubFilterCount(String mode, int count) {
    return '$mode($count개 앱)';
  }

  @override
  String get settingsSubHistoryDefault => '보관 정책 · 사용자 폴더 · 자동 저장';

  @override
  String settingsSubHistoryRetention(String label, String sizePart) {
    return '보관 $label$sizePart';
  }

  @override
  String settingsSubHistorySize(String size) {
    return ' · 사용량 $size';
  }

  @override
  String get settingsSubHttpsOff => 'HTTPS 복호화 꺼짐';

  @override
  String get settingsSubHttpsOn => 'HTTPS 복호화 켜짐';

  @override
  String get settingsSubIncognito => '시크릿';

  @override
  String get settingsSubOverlayGranted => '오버레이 허용됨';

  @override
  String get settingsSubOverlayOff => '오버레이 꺼짐';

  @override
  String get settingsSubOverlayRunning => '오버레이 실행 중';

  @override
  String get settingsSubPermBattery => '배터리 최적화 예외 설정 필요';

  @override
  String get settingsSubPermBoth => '백그라운드 및 알림 권한 설정 필요';

  @override
  String get settingsSubPermNotif => '포그라운드 및 중단점 알림 꺼짐';

  @override
  String get settingsSubQuicAllow => 'QUIC 허용';

  @override
  String get settingsSubQuicBlockOn => 'QUIC 차단 켜짐';

  @override
  String settingsSubShortcutTile(String overlay) {
    return '빠른 타일 · $overlay';
  }

  @override
  String get settingsSubUpstreamDirect => '직접 연결 · 프리셋 및 라우팅 설정';

  @override
  String get settingsSubWhitelist => '허용 목록';

  @override
  String get settingsTitle => '설정';

  @override
  String settingsVersionLabel(String ver) {
    return '버전 $ver';
  }

  @override
  String settingsVersionUpgradable(String cur, String next) {
    return '현재 $cur · $next(으)로 업데이트 가능';
  }

  @override
  String get sseCopiedAll => '모든 SSE 이벤트 복사됨';

  @override
  String get sseCopiedEvent => '이벤트 내용 복사됨';

  @override
  String get sseCopyAllBtn => '모두 복사';

  @override
  String get sseCopyEventTip => '이벤트 복사';

  @override
  String get sseEmptySub => '서버의 text/event-stream 이벤트가 여기에 표시됩니다';

  @override
  String get sseEmptyTitle => 'SSE 이벤트가 없습니다';

  @override
  String get sseNoMatchTitle => '일치하는 SSE 이벤트가 없습니다';

  @override
  String get sseSearchHint => '이벤트 유형, ID 또는 데이터 검색…';

  @override
  String get sseStateClosed => '스트림 종료됨';

  @override
  String get sseStateOpen => '스트림 수신 중';

  @override
  String sseStatusSummary(String state, int total) {
    return '$state · 총 $total개 이벤트';
  }

  @override
  String get sslProxyingAutoReject => 'TLS 거부 시 자동 임시 우회';

  @override
  String get sslProxyingAutoRejectSub => '인증서 피닝으로 MITM 거부 시 자동 우회';

  @override
  String get sslProxyingBadgeExclude => '제외';

  @override
  String get sslProxyingBadgeInclude => '포함';

  @override
  String get sslProxyingBypassClearFail => '우회 목록 비우기 실패';

  @override
  String get sslProxyingBypassCleared => '임시 우회 목록 비움';

  @override
  String get sslProxyingBypassEmptySub => '자동 우회 활성화 시 피닝 감지 도메인이 표시됩니다';

  @override
  String get sslProxyingBypassEmptyTitle => '자동 우회 도메인 없음';

  @override
  String sslProxyingBypassMeta(String reason, int hits, int bypasses) {
    return '$reason · 일치 $hits · 우회 $bypasses';
  }

  @override
  String get sslProxyingClearAllBypassBtn => '모두 지우기';

  @override
  String sslProxyingClearBypassMsg(int count) {
    return '임시 우회 $count개를 모두 지울까요?';
  }

  @override
  String get sslProxyingClearBypassTitle => '임시 우회 목록 비우기';

  @override
  String sslProxyingDeleteMsg(String name) {
    return '정책 \"$name\"을 삭제할까요?';
  }

  @override
  String get sslProxyingDeleteTitle => 'SSL 정책 삭제';

  @override
  String get sslProxyingDomainRules => '도메인 규칙(한 줄에 하나)';

  @override
  String get sslProxyingEditPolicy => 'SSL 프록시 정책 편집';

  @override
  String get sslProxyingErrNeedName => '정책 이름을 입력하세요';

  @override
  String get sslProxyingErrNeedRule => '도메인 규칙을 하나 이상 입력하세요';

  @override
  String get sslProxyingInternalReadonly => '내장 읽기 전용';

  @override
  String get sslProxyingLoadErrLock => 'SSL 정책 로드 실패로 덮어쓰기 방지를 위해 저장이 잠겼습니다';

  @override
  String get sslProxyingLoadFail => '로드 실패';

  @override
  String get sslProxyingMenuPromote => '영구 제외 규칙으로 전환';

  @override
  String get sslProxyingMenuRemoveBypass => '제거(복호화 복원)';

  @override
  String get sslProxyingModeExclude => '제외(우회)';

  @override
  String get sslProxyingModeInclude => '포함(일치 항목만 복호화)';

  @override
  String get sslProxyingNewPolicy => '새 SSL 프록시 정책';

  @override
  String get sslProxyingNewPolicyBtn => '새 정책';

  @override
  String get sslProxyingPolicyName => '정책 이름';

  @override
  String get sslProxyingPolicySub => '와일드카드 *.example.com 및 IP 지원';

  @override
  String get sslProxyingPromoteWild => '상위 도메인 연동 우회 (*.parent)';

  @override
  String get sslProxyingPromoteWildSub => '다수 서브도메인 실패 시 상위 와일드카드 승격';

  @override
  String get sslProxyingPromotedOk => '영구 제외 규칙으로 승격됨';

  @override
  String sslProxyingRulesPreview(int count, String preview) {
    return '규칙 $count개: $preview';
  }

  @override
  String sslProxyingSaveErr(String err) {
    return 'SSL 정책 저장 실패: $err';
  }

  @override
  String get sslProxyingSavePolicyBtn => '정책 저장';

  @override
  String sslProxyingSavedPolicyNamed(String name) {
    return 'SSL 정책 \"$name\" 저장됨';
  }

  @override
  String sslProxyingSecProfiles(int count) {
    return '도메인 정책 ($count)';
  }

  @override
  String get sslProxyingSilentBypass => '무음 우회(목록에 표시 안 함)';

  @override
  String get sslProxyingSilentDrop => '무음 끊김 감지(피닝 의심)';

  @override
  String get sslProxyingSilentDropSub => '핸드셰이크 직후 반복 종료 시 임시 우회';

  @override
  String sslProxyingTabBypassCount(int count) {
    return '자동 우회 ($count)';
  }

  @override
  String get sslProxyingTabPolicy => '정책';

  @override
  String get sslProxyingTitle => 'SSL 프록시 및 자동 우회';

  @override
  String get tcpEmptySub => '캡처된 원본 TCP 세그먼트가 없습니다';

  @override
  String get tcpEmptyTitle => 'TCP 메시지 스트림 없음';

  @override
  String get tcpNoSegSub => '아직 전송된 데이터가 없습니다';

  @override
  String get tcpNoSegTitle => 'TCP 세그먼트 없음';

  @override
  String tcpSniffedProto(String proto) {
    return '감지 프로토콜: $proto';
  }

  @override
  String get throttleActiveBadge => '적용 중';

  @override
  String throttleBatchDeleteMsg(int count) {
    return '선택한 $count개 프로필을 삭제할까요?';
  }

  @override
  String get throttleBatchDeleteTitle => '일괄 삭제';

  @override
  String throttleCopiedNamed(String name) {
    return '\"$name\" 복사됨';
  }

  @override
  String get throttleCopySuffix => ' 사본';

  @override
  String throttleDefaultNamePrefix(String host) {
    return '제한 $host';
  }

  @override
  String throttleDeleteMsg(String title) {
    return '\"$title\"을 삭제할까요?';
  }

  @override
  String get throttleDeleteSelected => '선택 삭제';

  @override
  String get throttleDeleteTitle => '프로필 삭제';

  @override
  String throttleDeletedCount(int count) {
    return '$count개 삭제됨';
  }

  @override
  String get throttleDownBandLat => '다운로드 대역폭 및 지연';

  @override
  String get throttleEditorEditTitle => '스로틀링 프로필 편집';

  @override
  String get throttleEditorModeLabel => '모드';

  @override
  String get throttleEditorNameHint => '예: 저속 네트워크 / 결제 최소 2초';

  @override
  String get throttleEditorNewTitle => '새 스로틀링 프로필';

  @override
  String get throttleEmptySub => '위 프리셋 또는 아래 버튼으로 대역폭/지연/손실을 설정하세요';

  @override
  String get throttleEmptyTitle => '스로틀링 프로필 없음';

  @override
  String get throttleErrNeedBothHostPath => '호스트와 경로를 모두 입력하세요';

  @override
  String get throttleErrNeedDelay => '0보다 큰 지연 ms를 하나 이상 입력하세요';

  @override
  String get throttleErrNeedHost => '호스트를 입력하세요(* 지원)';

  @override
  String get throttleErrNeedMinDur => '0보다 큰 최소 시간 ms를 입력하세요';

  @override
  String get throttleErrNeedPath => '경로 패턴을 입력하세요(예: /api/*)';

  @override
  String get throttleExportFail => '내보내기 실패';

  @override
  String get throttleExportedShare => '설정 내보내기 및 공유 열림';

  @override
  String throttleGlobalPresetName(String name) {
    return '전체 · $name';
  }

  @override
  String get throttleHostMatchLabel => '호스트(* ? 와일드카드, * 전체)';

  @override
  String throttleImportedCount(String count) {
    return '스로틀링 프로필 $count개 가져옴';
  }

  @override
  String get throttleLblLatMs => '지연 ms';

  @override
  String get throttleLblLossPct => '패킷 손실률 (0~100%)';

  @override
  String get throttleLblMaxFloorMs => '최대 하한 (ms)';

  @override
  String get throttleLblMaxKbps => '최대 kbps';

  @override
  String get throttleLblMaxMs => '최대 (ms)';

  @override
  String get throttleLblMinFloorMs => '최소 하한 (ms)';

  @override
  String get throttleLblMinKbps => '최소 kbps';

  @override
  String get throttleLblMinMs => '최소 (ms)';

  @override
  String throttleLoadErrEx(String err) {
    return '설정 로드 오류: $err';
  }

  @override
  String get throttleLoadErrLock => '설정 로드 실패로 덮어쓰기 방지를 위해 저장이 잠겼습니다';

  @override
  String get throttleLoadFailSub => '로컬 코어 상태를 확인하고 다시 시도하세요';

  @override
  String get throttleLoadFailTitle => '설정 로드 실패';

  @override
  String throttleLossSuffix(String pct) {
    return ' · 손실 $pct%';
  }

  @override
  String get throttleMatchByHost => '호스트별';

  @override
  String get throttleMatchByPath => '경로별';

  @override
  String get throttleMatchHostPath => '호스트 + 경로';

  @override
  String get throttleMenuBatchDelete => '다중 삭제';

  @override
  String get throttleMenuDeleteProfile => '삭제';

  @override
  String get throttleMenuDuplicate => '복제';

  @override
  String get throttleMenuEditProfile => '편집';

  @override
  String get throttleMenuExport => '설정 내보내기';

  @override
  String get throttleMenuImport => '설정 가져오기';

  @override
  String get throttleMenuOfflineDrop => '원클릭 오프라인(즉시 끊기)';

  @override
  String get throttleMenuOfflineHang => '원클릭 오프라인(응답 대기)';

  @override
  String get throttleMenuSetActive => '활성화';

  @override
  String get throttleMenuSort => '드래그 정렬';

  @override
  String get throttleMinDurRange => '최소 총 시간 범위 (ms)';

  @override
  String get throttleModeCustomDesc => '사용자 지정 대역폭 / 지연 / 손실';

  @override
  String get throttleModeDelayDesc => '지연(요청/응답 전 추가 대기)';

  @override
  String get throttleModeMinDurDesc => '최소 시간(하한까지 대기)';

  @override
  String get throttleNoMatchSub => '검색어를 지워 전체를 보세요';

  @override
  String get throttleNoMatchTitle => '일치하는 프로필 없음';

  @override
  String get throttleOfflineDropName => '오프라인(연결 끊기)';

  @override
  String get throttleOfflineHangName => '오프라인(무응답)';

  @override
  String get throttlePathMatchLabel => '경로(쿼리 제외, 예 /api/v1/*)';

  @override
  String get throttlePathWildcard => '경로 와일드카드 사용(* / ?)';

  @override
  String throttlePresetEnabled(String name) {
    return '\"$name\" 프리셋 활성화됨';
  }

  @override
  String get throttlePresetsSecTitle => '내장 프리셋(탭하여 즉시 적용)';

  @override
  String get throttleProfileNameLabel => '프로필 이름';

  @override
  String get throttleRenameTitle => '프로필 이름 변경';

  @override
  String get throttleReqDelayRange => '요청 전 지연 범위 (ms)';

  @override
  String get throttleRespDelayRange => '응답 전 지연 범위 (ms)';

  @override
  String get throttleSaveBlocked => '설정이 로드되지 않아 저장이 차단되었습니다';

  @override
  String throttleSaveErr(String err) {
    return '설정 저장 실패: $err';
  }

  @override
  String get throttleSaveProfileBtn => '프로필 저장';

  @override
  String throttleScopeHost(String host) {
    return '호스트: $host';
  }

  @override
  String throttleScopeHostPath(String host, String path) {
    return '호스트: $host · 경로: $path';
  }

  @override
  String throttleScopePath(String path) {
    return '경로: $path';
  }

  @override
  String get throttleSearchHint => '이름, 호스트, 경로 또는 모드 검색…';

  @override
  String throttleSelectedCount(int count) {
    return '$count개 선택됨';
  }

  @override
  String get throttleSortTitle => '순서 조정';

  @override
  String throttleSumCustom(
    String up,
    int upLat,
    String down,
    int downLat,
    String loss,
  ) {
    return '사용자 지정 · 업 $up(${upLat}ms) / 다운 $down(${downLat}ms)$loss';
  }

  @override
  String throttleSumDelay(String req, String resp) {
    return '지연 · 요청 $req / 응답 $resp';
  }

  @override
  String throttleSumMinDur(String val) {
    return '최소 시간 · ≥ $val';
  }

  @override
  String throttleSumPreset(String name, int down, int lat, String loss) {
    return '$name · 다운 ${down}kbps · 지연 ${lat}ms$loss';
  }

  @override
  String get throttleTitle => '네트워크 제한 / 스로틀링';

  @override
  String get throttleUnsupportedFmt => '지원되지 않는 형식';

  @override
  String get throttleUpBandLat => '업로드 대역폭 및 지연';

  @override
  String timeDaysAgo(int n) {
    return '$n일 전';
  }

  @override
  String timeHoursAgo(int n) {
    return '$n시간 전';
  }

  @override
  String get timeJustNow => '방금 전';

  @override
  String timeMinutesAgo(int n) {
    return '$n분 전';
  }

  @override
  String get timeNeverChecked => '아직 확인 안 함';

  @override
  String toolsBpPendingBanner(int count) {
    return '중단점 $count개 처리 대기 중';
  }

  @override
  String get toolsBpPendingBannerSub => '탭하여 편집, 계속 또는 중단';

  @override
  String get toolsBpReadFail => '로드 실패로 전환 취소됨';

  @override
  String toolsBpSaveToggleFail(String err) {
    return '스위치 저장 실패: $err';
  }

  @override
  String toolsBpSubIdle(int count) {
    return '$count개 · 실시간 편집 및 계속/중단';
  }

  @override
  String toolsBpSubPending(int pending, int total) {
    return '대기 $pending개 · 총 $total개';
  }

  @override
  String get toolsCollabBannerAnon => '협업 모드 · 데스크톱 제어 중';

  @override
  String get toolsCollabBannerDesc => '협업 모드에서는 모든 규칙이 데스크톱 설정을 따릅니다';

  @override
  String toolsCollabBannerNamed(String name) {
    return '협업 모드 · \"$name\" 제어 중';
  }

  @override
  String get toolsComposerSub => '요청을 직접 작성해 로컬 프록시로 전송';

  @override
  String get toolsDesktopControlled => '협업 모드에서 데스크톱 제어';

  @override
  String get toolsFetchRulesFail => '데스크톱에서 규칙을 가져올 수 없습니다';

  @override
  String get toolsGwReadFail => '로드 실패로 전환 취소됨';

  @override
  String toolsGwSaveToggleFail(String err) {
    return '스위치 저장 실패: $err';
  }

  @override
  String toolsGwSub(int count) {
    return '$count개 · 우회, 차단 또는 일시중지';
  }

  @override
  String get toolsHistorySub => '스냅샷, 별표, HAR/.flow 가져오기/내보내기';

  @override
  String get toolsHistoryTitle => '기록 및 아카이브';

  @override
  String get toolsHlSub => '메서드/상태/유형별 자동 강조';

  @override
  String get toolsManualSyncBtn => '데스크톱 규칙 수동 동기화';

  @override
  String get toolsMcpLanOn => 'LAN 켜짐';

  @override
  String get toolsMcpSubCollab => '협업: 데스크톱 MCP 설정 및 상태 확인';

  @override
  String get toolsMcpSubLocal => '18개 MCP 도구 제공(LAN/토큰 지원)';

  @override
  String get toolsMcpTitle => 'MCP 서버';

  @override
  String get toolsNeedPairSync => '먼저 협업 탭에서 데스크톱을 페어링하세요';

  @override
  String get toolsOverlaySubOff => '꺼짐 · 미사용 시 자원 점유 없음';

  @override
  String get toolsOverlaySubOn => '켜짐 · 드래그, 최근 요청 및 중단점 알림';

  @override
  String get toolsOverlayTitle => '플로팅 오버레이';

  @override
  String get toolsRefreshTip => '규칙 상태 새로고침';

  @override
  String toolsRwSub(int count) {
    return '$count개 · 헤더/본문 재작성 및 리다이렉트';
  }

  @override
  String get toolsRwToggleFail => '마스터 스위치 저장 실패';

  @override
  String get toolsSecAi => 'AI 및 자동화';

  @override
  String get toolsSecDebug => '디버깅 도구';

  @override
  String get toolsSecInterceptCollab => '가로채기 및 제어(협업 시 데스크톱 제어)';

  @override
  String get toolsSecInterceptLocal => '가로채기 및 제어(로컬 코어)';

  @override
  String get toolsSslSub => '복호화 정책 및 피닝 자동 우회';

  @override
  String toolsSyncBpCount(int count) {
    return '중단점 ($count)';
  }

  @override
  String get toolsSyncDialogSub => '단독 모드에서 사용할 모듈을 선택하세요';

  @override
  String get toolsSyncDialogTitle => '데스크톱 규칙을 기기로 동기화';

  @override
  String get toolsSyncFail => '동기화 실패';

  @override
  String toolsSyncGwCount(int count) {
    return '게이트웨이 ($count)';
  }

  @override
  String get toolsSyncModeMerge => '병합 추가';

  @override
  String get toolsSyncModeReplace => '덮어쓰기';

  @override
  String get toolsSyncNowBtn => '지금 동기화';

  @override
  String get toolsSyncOk => '동기화 성공';

  @override
  String toolsSyncRwCount(int count) {
    return '재작성 ($count)';
  }

  @override
  String toolsSyncThCount(int count) {
    return '스로틀링 ($count)';
  }

  @override
  String get toolsThReadFail => '로드 실패로 전환 취소됨';

  @override
  String toolsThSaveToggleFail(String err) {
    return '스위치 저장 실패: $err';
  }

  @override
  String toolsThSub(int count) {
    return '$count개 · 2G/3G/오프라인 및 지연';
  }

  @override
  String get toolsTitle => '디버깅 및 가로채기 도구';

  @override
  String uiKitCodeGenTitle(int count) {
    return '코드 생성($count종)';
  }

  @override
  String get uiKitCollapseAll => '모두 접기';

  @override
  String uiKitCountItems(int count) {
    return '$count개';
  }

  @override
  String get uiKitDiffNoChanges => '양쪽 내용이 완전히 동일합니다';

  @override
  String get uiKitExpandAll => '모두 펼치기';

  @override
  String get uiKitFindClose => '검색 닫기';

  @override
  String get uiKitFindInContentHint => '내용에서 찾기…';

  @override
  String get uiKitFindNext => '다음 항목';

  @override
  String get uiKitFindOpen => '페이지 내 찾기';

  @override
  String get uiKitFindPrev => '이전 항목';

  @override
  String get uiKitFindZero => '0개';

  @override
  String get uiKitFormat => '서식 지정';

  @override
  String uiKitJsonErr(String err) {
    return 'JSON 형식 오류: $err';
  }

  @override
  String uiKitJsonFixBeforeSave(String err) {
    return '저장 전에 JSON 구문을 수정하세요: $err';
  }

  @override
  String get uiKitMinify => '한 줄로 축소';

  @override
  String uiKitTextTruncated(String kb) {
    return '… (내용이 길어 처음 ${kb}KB만 표시)';
  }

  @override
  String get uiKitWrapDisable => '자동 줄 바꿈 끄기';

  @override
  String get uiKitWrapEnable => '자동 줄 바꿈 켜기';

  @override
  String get updateCheckFailed =>
      '업데이트 확인 실패. 잠시 후 다시 시도하거나 Releases 페이지를 확인하세요';

  @override
  String updateCheckFailedErr(String err) {
    return '업데이트 확인 실패: $err';
  }

  @override
  String get updateInvalidResp => '잘못된 업데이트 응답 형식입니다. 잠시 후 다시 시도하세요';

  @override
  String get updateNoRelease => '사용 가능한 공식 릴리스가 없습니다. Releases 페이지를 확인하세요';

  @override
  String get upstreamAddPreset => '프리셋 추가';

  @override
  String get upstreamBypassLan => 'LAN 및 루프백 우회';

  @override
  String upstreamDeleteMsg(String name) {
    return '프리셋 \"$name\"을 삭제할까요?';
  }

  @override
  String get upstreamDeleteTitle => '프리셋 삭제';

  @override
  String get upstreamEditPreset => '업스트림 프리셋 편집';

  @override
  String get upstreamEmptySub => '자주 쓰는 프록시를 프리셋으로 저장해 빠르게 전환하세요';

  @override
  String get upstreamEmptyTitle => '프리셋 없음';

  @override
  String get upstreamFallbackDirect => '불가 시 자동 직접 연결 전환';

  @override
  String upstreamLatencySuffix(int ms) {
    return ' (지연 ${ms}ms)';
  }

  @override
  String get upstreamModeAllow => '일치 항목만 프록시';

  @override
  String get upstreamModeBypass => '일치 항목 직접 연결';

  @override
  String get upstreamNeedAddr => '먼저 업스트림 프록시 주소를 입력하세요';

  @override
  String get upstreamNewPreset => '새 업스트림 프리셋';

  @override
  String get upstreamPresetName => '프리셋 이름';

  @override
  String upstreamPresetsSec(int count) {
    return '프리셋 ($count)';
  }

  @override
  String get upstreamProxyAddr => '프록시 주소';

  @override
  String get upstreamProxyAddrProto => '업스트림 주소 (HTTP / SOCKS5)';

  @override
  String get upstreamRetryConnect => '다시 연결';

  @override
  String get upstreamRulesAllowLabel => '프록시 경유 도메인(비우면 전체)';

  @override
  String get upstreamRulesBypassLabel => '직접 연결 도메인(한 줄에 하나)';

  @override
  String get upstreamRulesHintEmptyAll => '도메인 규칙(비우면 전체 프록시)';

  @override
  String get upstreamSaveConfigTip => '설정 저장';

  @override
  String get upstreamSaved => '업스트림 프록시 설정 저장됨';

  @override
  String get upstreamStateDegraded => '연결 불가(직접 연결로 전환됨)';

  @override
  String get upstreamStateDirect => '직접 연결(비활성)';

  @override
  String get upstreamStateFailed => '연결 실패(엄격 모드)';

  @override
  String get upstreamStateOk => '업스트림 프록시 정상';

  @override
  String get upstreamTagGlobal => '전체';

  @override
  String get upstreamTagRules => '분할';

  @override
  String get upstreamTestBtn => '연결 테스트';

  @override
  String upstreamTestFail(String err) {
    return '연결 실패: $err';
  }

  @override
  String upstreamTestOk(String latency) {
    return '연결 정상$latency';
  }

  @override
  String get upstreamTitle => '업스트림 프록시 및 프리셋';

  @override
  String get upstreamUnreachable => '연결 불가';

  @override
  String get wsActionDrop => '버리기';

  @override
  String get wsActionForward => '전달';

  @override
  String wsBinaryFrameSize(String size) {
    return '[바이너리 · $size]';
  }

  @override
  String wsBinaryFrameTapHex(String size) {
    return '[바이너리 · $size] 탭하여 Hex 보기';
  }

  @override
  String wsBinaryShort(String size) {
    return '[바이너리 · $size]';
  }

  @override
  String get wsCloseDefault => 'CLOSE 연결 종료';

  @override
  String get wsCollapse => '접기';

  @override
  String get wsConnClosed => '닫힘';

  @override
  String get wsConnOpen => '연결됨';

  @override
  String get wsCopiedMsg => '메시지 내용 복사됨';

  @override
  String get wsDirDown => '수신 ↓';

  @override
  String get wsDirRecvLabel => '수신 ↓';

  @override
  String get wsDirRecvShort => '수신';

  @override
  String get wsDirSentLabel => '전송 ↑';

  @override
  String get wsDirSentShort => '송신';

  @override
  String get wsDirToClient => '클라이언트로 ↓';

  @override
  String get wsDirToServer => '서버로 ↑';

  @override
  String get wsDirUp => '송신 ↑';

  @override
  String wsDroppedSuffix(int count) {
    return ' (제거됨 $count)';
  }

  @override
  String get wsEmptyData => '<빈 데이터>';

  @override
  String get wsEmptyMessage => '<빈 메시지>';

  @override
  String get wsEmptyPayload => '<빈 페이로드>';

  @override
  String get wsEmptySub => '연결 후 송수신되는 메시지가 실시간으로 여기에 표시됩니다';

  @override
  String get wsEmptyTitle => 'WebSocket 프레임이 없습니다';

  @override
  String get wsExpandFull => '전체 보기';

  @override
  String get wsFilterDownOnly => '수신만 ↓';

  @override
  String get wsFilterUpOnly => '송신만 ↑';

  @override
  String wsHexTruncated(int len) {
    return '… (총 $len B, 처음 1KB만 미리보기)';
  }

  @override
  String get wsHideHeartbeat => '하트비트 숨기기 (PING/PONG)';

  @override
  String get wsHintBase64Frame => 'Base64 바이너리 프레임 입력…';

  @override
  String get wsHintTextFrame => '전송할 텍스트/JSON 프레임 입력…';

  @override
  String wsHoldBannerTitle(int count) {
    return '가로채기 보류 중($count개)';
  }

  @override
  String get wsHoldExpired => '보류 프레임이 만료되었거나 이미 처리되었습니다';

  @override
  String get wsHoldOff => 'WS 프레임 가로채기 꺼짐';

  @override
  String get wsHoldOn => 'WS 프레임 가로채기 켜짐';

  @override
  String get wsHoldToggle => '가로채기';

  @override
  String get wsInjected => 'WebSocket 프레임 전송됨';

  @override
  String get wsNoMatchSub => '검색어를 지우거나 필터를 해제해 보세요';

  @override
  String get wsNoMatchTitle => '일치하는 메시지가 없습니다';

  @override
  String wsOpFailed(String err) {
    return '작업 실패: $err';
  }

  @override
  String get wsPanelTitle => 'WS 전송 및 가로채기';

  @override
  String wsPanelTitleActive(String pending) {
    return 'WS 전송 및 가로채기(활성$pending)';
  }

  @override
  String wsPendingSuffix(int count) {
    return ' · $count개 보류';
  }

  @override
  String get wsSearchHint => 'WebSocket 메시지 검색…';

  @override
  String get wsSendBtn => '전송';

  @override
  String wsSendFailed(String err) {
    return '전송 실패: $err';
  }

  @override
  String wsSetFailed(String err) {
    return '설정 실패: $err';
  }

  @override
  String wsStatusSummary(String state, int total, String dropped) {
    return '$state · 총 $total프레임$dropped';
  }

  @override
  String get wsViewChat => '대화';

  @override
  String get wsViewList => '목록';

  @override
  String get wsZippedTag => ' · 압축 해제됨';
}
