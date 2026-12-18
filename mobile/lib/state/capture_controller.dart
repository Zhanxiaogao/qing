import 'dart:async';
import 'dart:convert';
import 'package:flutter/foundation.dart';
import '../core/kernel_api.dart';
import '../core/native_bridge.dart';

class CaptureController extends ChangeNotifier {
  final KernelApi api = KernelApi();
  final KernelApi desktopApi = KernelApi(collabMode: true);

  CaptureStatus status = const CaptureStatus();
  CapturePrefs prefs = const CapturePrefs();
  bool initializing = true;
  bool pausedUi = false;
  bool overlayGranted = false;
  bool overlayRunning = false;
  bool batteryOptIgnored = true;
  bool batteryBackgroundRestricted = false;
  bool batteryOptDismissed = false;
  bool notificationGranted = true;
  bool captureBusy = false;
  Timer? _captureBusyGuard;
  Timer? _resumeRecheckTimer;
  String? initError;
  String? flowsError;

  /// 是否应视为后台保活已就绪：系统白名单已开启，或未受系统强制后台限制且用户已确认在 ROM 省电页放行。
  bool get batteryOptEffectivelyOk =>
      batteryOptIgnored || (!batteryBackgroundRestricted && batteryOptDismissed);

  bool get isCollabConnecting =>
      prefs.mode == 'collaborative' &&
      status.capturing &&
      status.collabState == 'connecting';

  // 协同模式断流检测与一键重连状态（以原生 QingVpnService 后台守护状态为权威真源）
  String collabAlertKind = ''; // '' | reconnecting | desktop_stopped | unreachable | token_invalid
  String collabAlertMessage = '';
  bool collabReconnecting = false;
  bool _collabChecking = false;
  Timer? _collabHealthTimer;

  bool get hasCollabAlert =>
      prefs.mode == 'collaborative' &&
      status.capturing &&
      collabAlertKind.isNotEmpty;

  bool get collabAlertNeedsRePair => collabAlertKind == 'token_invalid';

  // 细粒度 Notifier，避免高并发抓包流触发顶层 MaterialApp 与非相关 Tab 重建
  final ValueNotifier<int> pendingBpNotifier = ValueNotifier<int>(0);
  final ValueNotifier<int> flowsVersion = ValueNotifier<int>(0);
  final ValueNotifier<int> statusVersion = ValueNotifier<int>(0);
  final ValueNotifier<int> iconsVersion = ValueNotifier<int>(0);

  int get pendingBreakpointCount => pendingBpNotifier.value;
  set pendingBreakpointCount(int v) => pendingBpNotifier.value = v;

  /// 是否处于协同模式且目标为 Qing 桌面端（用于按需同步桌面端规则到本机）。
  bool get isCollabRulesActive =>
      prefs.mode == 'collaborative' &&
      (prefs.activeDesktop?.isQingDesktop ?? true) &&
      prefs.effectiveCollabControlAddr.isNotEmpty;

  /// 工具页与 4 大规则子页始终指向手机本机嵌入式内核（协同模式下已置灰禁用，只走桌面端设置）。
  KernelApi get rulesApi => api;

  // 通知栏/悬浮窗点击触发的外部深链路由回调
  void Function(String route)? onExternalRoute;

  final List<FlowItem> _flows = [];
  final Map<String, int> _flowIndex = {};
  final Map<String, String> appLabels = {};
  final Map<String, Uint8List?> _appIcons = {};
  final Set<String> _iconPending = {};

  // SSE 批量合批缓冲（最多 100ms 刷一次 UI，彻底消除高并发流量导致的卡顿）
  static const int _maxPausedBuffer = 2000;
  final List<FlowItem> _incomingBatch = [];
  final List<FlowItem> _pausedBuffer = [];
  bool _pausedOverflow = false;
  int _clearedSeq = 0;
  Timer? _batchFlushTimer;
  Timer? _iconFlushTimer;
  Timer? _searchDebounce;

  // 缓存筛选结果，避免每次 build 全量扫描 3000 条流量
  List<FlowItem>? _cachedFiltered;
  List<String>? _cachedPackages;

  // 列表筛选条件
  String searchQuery = '';
  String quickFilter = 'all'; // all | https | http | json | 2xx | err
  String appFilterPkg = ''; // 空表示不按单应用过滤

  StreamSubscription<CaptureStatus>? _statusSub;
  StreamSubscription<FlowItem>? _flowSub;
  Timer? _statsTimer;

  List<FlowItem> get allFlows => _flows;

  void _invalidateFlowCaches() {
    _cachedFiltered = null;
    _cachedPackages = null;
  }

  void _bumpFlows() {
    _invalidateFlowCaches();
    flowsVersion.value++;
  }

  void _bumpStatus() {
    statusVersion.value++;
    notifyListeners();
  }

  void _syncDesktopApiFromPrefs() {
    final ctrlAddr = prefs.effectiveCollabControlAddr;
    if (ctrlAddr.isNotEmpty) {
      desktopApi.updateAddr(ctrlAddr, token: prefs.collabToken);
    }
  }

  List<FlowItem> get filteredFlows {
    final cached = _cachedFiltered;
    if (cached != null) return cached;
    final q = searchQuery.trim().toLowerCase();
    final res = _flows.where((f) {
      if (appFilterPkg.isNotEmpty && f.appPackage != appFilterPkg) {
        return false;
      }
      switch (quickFilter) {
        case 'https':
          if (!f.isHttps) return false;
        case 'http':
          if (f.isHttps) return false;
        case 'json':
          if (!f.respContentType.toLowerCase().contains('json')) return false;
        case '2xx':
          if (f.statusCode < 200 || f.statusCode >= 300) return false;
        case 'err':
          if (f.error.isEmpty && f.statusCode < 400) return false;
      }
      if (q.isNotEmpty) {
        final label = appLabels[f.appPackage]?.toLowerCase() ?? '';
        final hit = f.url.toLowerCase().contains(q) ||
            f.host.toLowerCase().contains(q) ||
            f.method.toLowerCase().contains(q) ||
            f.appPackage.toLowerCase().contains(q) ||
            label.contains(q) ||
            f.statusCode.toString().contains(q);
        if (!hit) return false;
      }
      return true;
    }).toList(growable: false);
    _cachedFiltered = res;
    return res;
  }

  List<String> get capturedPackages {
    final cached = _cachedPackages;
    if (cached != null) return cached;
    final set = <String>{};
    for (final f in _flows) {
      if (f.appPackage.isNotEmpty) set.add(f.appPackage);
    }
    final list = set.toList()..sort();
    _cachedPackages = list;
    return list;
  }

  Future<void> init() async {
    initError = null;
    try {
      prefs = await NativeBridge.getPrefs();
      _syncDesktopApiFromPrefs();
      status = await NativeBridge.ensureCoreStarted();
      _syncPermissionFlagsFromStatus(status);
      api.updateAddr(status.apiAddr);
      if (!status.coreRunning && status.apiAddr.isEmpty) {
        initError = '本地抓包内核未就绪，请点击重试';
      }
      await refreshOverlayStatus();
      await refreshBatteryOptimizationStatus();
      await refreshNotificationStatus();
    } catch (e) {
      initError = '初始化本地内核失败：$e';
    }

    initializing = false;
    _bumpStatus();

    _statusSub = NativeBridge.statusStream().listen((st) {
      final addrChanged = st.apiAddr.isNotEmpty && st.apiAddr != status.apiAddr;
      final collabEndpointChanged =
          (st.collabAddr.isNotEmpty && st.collabAddr != prefs.collabAddr) ||
              (st.collabApiAddr.isNotEmpty &&
                  st.collabApiAddr != prefs.collabApiAddr);
      status = st;
      overlayRunning = st.overlayRunning;
      _syncPermissionFlagsFromStatus(st);
      _clearCaptureBusy();
      _applyNativeCollabState(st);
      if (st.pendingBreakpoints >= 0 &&
          st.pendingBreakpoints != pendingBpNotifier.value) {
        pendingBpNotifier.value = st.pendingBreakpoints;
      }
      if (addrChanged) {
        api.updateAddr(st.apiAddr);
      }
      if (collabEndpointChanged) {
        // 原生自动寻回更新了桌面端 IP/端口时，立即同步 Flutter 侧 prefs 与规则 API 地址。
        unawaited(_refreshPrefsFromNative());
      }
      if (st.openRoute.isNotEmpty) {
        onExternalRoute?.call(st.openRoute);
      }
      _bumpStatus();
    });

    await refreshFlows();
    await refreshAppMeta();
    await refreshPendingBreakpoints();
    _startFlowStream();

    final route = await NativeBridge.consumePendingRoute();
    if (route.isNotEmpty) {
      onExternalRoute?.call(route);
    }

    // 轻量定时刷新连接统计 & 挂起断点数（仅单体模式下轮询；协同模式隐藏连接统计且断点交由桌面端，零后台轮询省电）
    _statsTimer = Timer.periodic(const Duration(seconds: 2), (_) async {
      if (prefs.mode == 'collaborative') {
        if (pendingBpNotifier.value != 0) {
          pendingBpNotifier.value = 0;
        }
        return;
      }
      try {
        var statusDirty = false;
        final next = await NativeBridge.getStatus();
        final permChanged = _syncPermissionFlagsFromStatus(next);
        if (next.activeConns != status.activeConns ||
            next.totalConns != status.totalConns ||
            next.capturing != status.capturing ||
            next.coreRunning != status.coreRunning ||
            next.tunRunning != status.tunRunning ||
            next.underlyingNetwork != status.underlyingNetwork ||
            next.overlayRunning != status.overlayRunning ||
            permChanged) {
          status = next;
          overlayRunning = next.overlayRunning;
          statusDirty = true;
        }
        final pending = await api.fetchPendingBreakpoints();
        if (pending.length != pendingBpNotifier.value) {
          pendingBpNotifier.value = pending.length;
        }
        if (statusDirty) {
          _bumpStatus();
        }
      } catch (_) {}
    });

    // 协同模式前台每 5 秒同步一次原生守护状态快照（真实探活与断线自动寻回由原生 QingVpnService 后台执行，不因切后台暂停）
    _collabHealthTimer = Timer.periodic(
      const Duration(seconds: 5),
      (_) => _syncNativeCollabSnapshot(),
    );
  }

  bool _syncPermissionFlagsFromStatus(CaptureStatus st) {
    final changed = batteryOptIgnored != st.batteryOptIgnored ||
        batteryBackgroundRestricted != st.batteryBackgroundRestricted ||
        batteryOptDismissed != st.batteryOptDismissed ||
        notificationGranted != st.notificationGranted;
    batteryOptIgnored = st.batteryOptIgnored;
    batteryBackgroundRestricted = st.batteryBackgroundRestricted;
    batteryOptDismissed = st.batteryOptDismissed;
    notificationGranted = st.notificationGranted;
    return changed;
  }

  void _clearCaptureBusy() {
    _captureBusyGuard?.cancel();
    _captureBusyGuard = null;
    captureBusy = false;
  }

  void _armCaptureBusyGuard() {
    _captureBusyGuard?.cancel();
    _captureBusyGuard = Timer(const Duration(seconds: 6), () async {
      if (!captureBusy) return;
      captureBusy = false;
      try {
        final st = await NativeBridge.getStatus();
        status = st;
        overlayRunning = st.overlayRunning;
        _syncPermissionFlagsFromStatus(st);
        _applyNativeCollabState(st);
      } catch (_) {}
      _bumpStatus();
    });
  }

  Future<void> _refreshPrefsFromNative() async {
    try {
      prefs = await NativeBridge.getPrefs();
      _syncDesktopApiFromPrefs();
      _bumpStatus();
    } catch (_) {}
  }

  void _applyNativeCollabState(CaptureStatus st) {
    if (!st.capturing || prefs.mode != 'collaborative') {
      collabAlertKind = '';
      collabAlertMessage = '';
      return;
    }
    switch (st.collabState) {
      case 'reconnecting':
      case 'desktop_stopped':
      case 'unreachable':
      case 'token_invalid':
        collabAlertKind = st.collabState;
        collabAlertMessage = st.collabMessage;
      case 'connected':
      case 'connecting':
      case '':
        collabAlertKind = '';
        collabAlertMessage = '';
      default:
        break;
    }
  }

  void _clearCollabAlert({bool dismissNotif = false, bool notify = true}) {
    final changed = collabAlertKind.isNotEmpty || collabAlertMessage.isNotEmpty;
    collabAlertKind = '';
    collabAlertMessage = '';
    if (dismissNotif) {
      NativeBridge.clearCollabAlertNotification();
    }
    if (changed && notify) {
      _bumpStatus();
    }
  }

  void _setCollabAlert(
    String kind,
    String title,
    String message, {
    bool needsRePair = false,
  }) {
    final changed = collabAlertKind != kind || collabAlertMessage != message;
    collabAlertKind = kind;
    collabAlertMessage = message;
    NativeBridge.showCollabAlertNotification(
      title: title,
      message: message,
      needsRePair: needsRePair,
    );
    if (changed) {
      _bumpStatus();
    }
  }

  Future<void> _syncNativeCollabSnapshot({bool force = false}) async {
    if (_collabChecking ||
        captureBusy ||
        collabReconnecting ||
        (!force && (prefs.mode != 'collaborative' || !status.capturing))) {
      return;
    }
    _collabChecking = true;
    try {
      final st = await NativeBridge.getStatus();
      final endpointChanged =
          (st.collabAddr.isNotEmpty && st.collabAddr != prefs.collabAddr) ||
              (st.collabApiAddr.isNotEmpty &&
                  st.collabApiAddr != prefs.collabApiAddr);
      final permChanged = _syncPermissionFlagsFromStatus(st);
      final changed = st.capturing != status.capturing ||
          st.coreRunning != status.coreRunning ||
          st.tunRunning != status.tunRunning ||
          st.collabState != status.collabState ||
          st.collabMessage != status.collabMessage ||
          st.underlyingNetwork != status.underlyingNetwork ||
          st.collabConsecFailures != status.collabConsecFailures ||
          st.collabLastError != status.collabLastError ||
          st.collabAddr != status.collabAddr ||
          st.overlayRunning != status.overlayRunning ||
          permChanged;
      status = st;
      overlayRunning = st.overlayRunning;
      _applyNativeCollabState(st);
      if (endpointChanged) {
        prefs = await NativeBridge.getPrefs();
        _syncDesktopApiFromPrefs();
      }
      if (changed || endpointChanged) {
        _bumpStatus();
      }
    } catch (_) {
    } finally {
      _collabChecking = false;
    }
  }

  /// 一键重连并远程唤起桌面端抓包（自动同步桌面端最新代理端口并热重载 TUN 目标）。
  Future<String?> reconnectCollabDesktop() async {
    if (collabReconnecting) return null;
    if (prefs.activeDesktop != null && !prefs.activeDesktop!.isQingDesktop) {
      _clearCollabAlert(dismissNotif: true, notify: true);
      return null;
    }
    final ctrlAddr = prefs.effectiveCollabControlAddr;
    if (ctrlAddr.isEmpty) {
      return '请先在「协同」页添加桌面端地址';
    }
    final token = prefs.collabToken.trim();

    collabReconnecting = true;
    _bumpStatus();
    try {
      final res = await NativeBridge.requestDesktopStartCapture(
        controlAddr: ctrlAddr,
        token: token,
      );
      if (res['ok'] == true) {
        prefs = await NativeBridge.getPrefs();
        _syncDesktopApiFromPrefs();
        status = await NativeBridge.getStatus();
        _clearCollabAlert(dismissNotif: true, notify: false);
        return null;
      }
      final err = (res['error'] as String?)?.trim().isNotEmpty == true
          ? (res['error'] as String).trim()
          : '无法连接桌面端或开启桌面端抓包';
      _setCollabAlert('unreachable', 'Qing 协同重连失败', err);
      return err;
    } catch (e) {
      final err = '重连桌面端失败：$e';
      _setCollabAlert('unreachable', 'Qing 协同重连失败', err);
      return err;
    } finally {
      collabReconnecting = false;
      _bumpStatus();
    }
  }

  /// 解析 "f-<N>" 形式的会话序号；非标准 ID 返回 0。
  static int parseFlowSeq(String id) {
    if (!id.startsWith('f-')) return 0;
    return int.tryParse(id.substring(2)) ?? 0;
  }

  bool _isClearedFlow(FlowItem f) {
    if (_clearedSeq <= 0) return false;
    final seq = parseFlowSeq(f.id);
    return seq > 0 && seq <= _clearedSeq;
  }

  void _startFlowStream() {
    _flowSub?.cancel();
    _flowSub = api.watchFlows(onReconnected: () {
      if (pausedUi) {
        _pausedOverflow = true;
      } else {
        syncFlowsSnapshot();
      }
    }).listen((f) {
      if (_isClearedFlow(f)) return;
      if (pausedUi) {
        if (_pausedBuffer.length < _maxPausedBuffer) {
          _pausedBuffer.add(f);
        } else {
          _pausedOverflow = true;
        }
        return;
      }
      _incomingBatch.add(f);
      _batchFlushTimer ??= Timer(
        const Duration(milliseconds: 100),
        _flushIncomingFlows,
      );
    });
  }

  void _flushIncomingFlows() {
    _batchFlushTimer = null;
    if (_incomingBatch.isEmpty) return;
    final batch = List<FlowItem>.from(_incomingBatch);
    _incomingBatch.clear();
    applyIncomingBatch(batch);
  }

  /// 将一批事件按 ID 去重合并后应用到列表（避免同批出现 start+finish 或插入偏移导致同 ID 重复行）。
  @visibleForTesting
  void applyIncomingBatch(List<FlowItem> batch) {
    if (batch.isEmpty) return;
    // 1) 同批内按 id 归并：保留每个 id 的最新事件，且按首次出现顺序保持时间序
    final mergedById = <String, FlowItem>{};
    final order = <String>[];
    for (final f in batch) {
      if (f.id.isEmpty || _isClearedFlow(f)) continue;
      if (!mergedById.containsKey(f.id)) {
        order.add(f.id);
      }
      mergedById[f.id] = f;
    }
    if (order.isEmpty) return;

    var needMeta = false;
    final toInsert = <FlowItem>[];
    for (final id in order) {
      final f = mergedById[id]!;
      if (f.appPackage.isNotEmpty && !appLabels.containsKey(f.appPackage)) {
        needMeta = true;
      }
      final idx = _flowIndex[id];
      if (idx != null && idx < _flows.length && _flows[idx].id == id) {
        _flows[idx] = f;
      } else {
        toInsert.add(f);
      }
    }

    var needIndexRebuild = false;
    if (toInsert.isNotEmpty) {
      // toInsert 为从旧到新，列表头部为最新，因此倒序一次性头插
      _flows.insertAll(0, toInsert.reversed);
      needIndexRebuild = true;
    }
    if (_flows.length > 3000) {
      _flows.removeRange(3000, _flows.length);
      needIndexRebuild = true;
    }
    if (needIndexRebuild) {
      _rebuildIndex();
    }
    _bumpFlows();
    if (needMeta) {
      refreshAppMeta();
    }
  }

  void _rebuildIndex() {
    _flowIndex.clear();
    for (var i = 0; i < _flows.length; i++) {
      _flowIndex[_flows[i].id] = i;
    }
  }

  /// 拉取内核快照并与本地列表按 ID 合并校准（不粗暴丢弃本地更早历史行）。
  Future<void> syncFlowsSnapshot() async {
    try {
      final list = await api.fetchFlows(limit: 500);
      applyIncomingBatch(list);
    } catch (_) {}
  }

  /// 内核初始化或拉取流量失败后的手动重试入口。
  Future<void> retryInit() async {
    initError = null;
    flowsError = null;
    initializing = true;
    _bumpStatus();
    try {
      prefs = await NativeBridge.getPrefs();
      _syncDesktopApiFromPrefs();
      status = await NativeBridge.ensureCoreStarted();
      api.updateAddr(status.apiAddr);
      if (!status.coreRunning && status.apiAddr.isEmpty) {
        initError = '本地抓包内核未就绪，请稍后重试';
      }
      _syncPermissionFlagsFromStatus(status);
      await refreshOverlayStatus();
      await refreshBatteryOptimizationStatus();
      await refreshNotificationStatus();
    } catch (e) {
      initError = '初始化本地内核失败：$e';
    } finally {
      initializing = false;
      _bumpStatus();
    }
    if (initError == null) {
      await refreshFlows();
      await refreshAppMeta();
      await refreshPendingBreakpoints();
      _startFlowStream();
    }
  }

  Future<void> refreshFlows() async {
    try {
      final list = await api.fetchFlows(limit: 500);
      flowsError = null;
      _batchFlushTimer?.cancel();
      _batchFlushTimer = null;
      _incomingBatch.clear();
      _flows
        ..clear()
        ..addAll(list.where((f) => !_isClearedFlow(f)).toList().reversed);
      _rebuildIndex();
      _bumpFlows();
    } catch (e) {
      flowsError = '刷新流量列表失败：$e';
      _bumpFlows();
    }
  }

  Future<void> refreshAppMeta() async {
    try {
      final meta = await api.fetchAppMeta();
      if (meta.isNotEmpty) {
        appLabels.addAll(meta);
        _bumpFlows();
      }
    } catch (_) {}
  }

  Future<void> refreshOverlayStatus() async {
    try {
      final m = await NativeBridge.getOverlayStatus();
      final nextGranted = m['granted'] == true;
      final nextRunning = m['running'] == true;
      if (nextGranted != overlayGranted || nextRunning != overlayRunning) {
        overlayGranted = nextGranted;
        overlayRunning = nextRunning;
        _bumpStatus();
      }
    } catch (_) {}
  }

  Future<void> refreshBatteryOptimizationStatus() async {
    try {
      final m = await NativeBridge.getBatteryOptimizationStatus();
      final nextIgnoring = m['ignoring'] != false;
      final nextRestricted = m['backgroundRestricted'] == true;
      final nextDismissed = m['dismissed'] == true;
      if (nextIgnoring != batteryOptIgnored ||
          nextRestricted != batteryBackgroundRestricted ||
          nextDismissed != batteryOptDismissed) {
        batteryOptIgnored = nextIgnoring;
        batteryBackgroundRestricted = nextRestricted;
        batteryOptDismissed = nextDismissed;
        _bumpStatus();
      }
    } catch (_) {}
  }

  Future<void> setBatteryOptDismissed(bool dismissed) async {
    try {
      final m = await NativeBridge.setBatteryOptDismissed(dismissed);
      batteryOptDismissed = m['dismissed'] == true;
      if (m.containsKey('ignoring')) {
        batteryOptIgnored = m['ignoring'] != false;
      }
      if (m.containsKey('backgroundRestricted')) {
        batteryBackgroundRestricted = m['backgroundRestricted'] == true;
      }
      _bumpStatus();
    } catch (_) {}
  }

  Future<void> refreshNotificationStatus() async {
    try {
      final m = await NativeBridge.getNotificationStatus();
      final next = m['granted'] != false;
      if (next != notificationGranted) {
        notificationGranted = next;
        _bumpStatus();
      }
    } catch (_) {}
  }

  Future<bool> openNotificationSettings() async {
    final res = await NativeBridge.openNotificationSettings();
    await refreshNotificationStatus();
    return res['ok'] == true;
  }

  Future<bool> requestIgnoreBatteryOptimizations() async {
    final res = await NativeBridge.requestIgnoreBatteryOptimizations();
    await refreshBatteryOptimizationStatus();
    return res['ok'] == true;
  }

  Future<void> syncOnResume() async {
    await refreshBatteryOptimizationStatus();
    await refreshNotificationStatus();
    await refreshOverlayStatus();
    await _syncNativeCollabSnapshot(force: true);
    // 部分定制 ROM 在系统权限/电池优化页返回后异步写盘存在百毫秒延迟，补做一次轻量复检。
    _resumeRecheckTimer?.cancel();
    _resumeRecheckTimer = Timer(const Duration(milliseconds: 450), () {
      unawaited(refreshBatteryOptimizationStatus());
      unawaited(refreshNotificationStatus());
      unawaited(refreshOverlayStatus());
    });
  }

  Future<Map<String, dynamic>> setOverlayEnabled(bool enabled) async {
    final res = await NativeBridge.setOverlayEnabled(enabled);
    if (res['ok'] == true) {
      // startService 异步落盘期间直接采用原生预期值，避免抢跑 refreshOverlayStatus 导致开关瞬间弹回。
      overlayGranted = res['granted'] == true || overlayGranted;
      overlayRunning = res['running'] == true;
      _bumpStatus();
      Timer(const Duration(milliseconds: 350), () {
        unawaited(refreshOverlayStatus());
      });
    } else {
      await refreshOverlayStatus();
    }
    return res;
  }

  Future<void> refreshPendingBreakpoints() async {
    if (prefs.mode == 'collaborative') {
      if (pendingBpNotifier.value != 0) pendingBpNotifier.value = 0;
      return;
    }
    try {
      final list = await api.fetchPendingBreakpoints();
      pendingBpNotifier.value = list.length;
    } catch (_) {}
  }

  Uint8List? iconForPackage(String pkg) {
    if (pkg.isEmpty) return null;
    if (_appIcons.containsKey(pkg)) return _appIcons[pkg];
    if (_iconPending.add(pkg)) {
      NativeBridge.getAppIconBase64(pkg).then((b64) {
        _appIcons[pkg] = b64.isNotEmpty ? base64Decode(b64) : null;
        _iconPending.remove(pkg);
        // 合并 120ms 内的图标加载回调为一次刷新，避免逐个触发重绘
        _iconFlushTimer ??= Timer(const Duration(milliseconds: 120), () {
          _iconFlushTimer = null;
          iconsVersion.value++;
        });
      }).catchError((_) {
        _iconPending.remove(pkg);
      });
    }
    return null;
  }

  String labelForPackage(String pkg) {
    if (pkg.isEmpty) return '未知应用';
    return appLabels[pkg] ?? pkg;
  }

  /// 一键启停抓包：
  /// - 立即乐观更新 UI 过渡态，消除点击迟滞；
  /// - 协同模式下自动检测并通知桌面端开启抓包（支持桌面端停抓时直接配对后一键起抓）；
  /// - 实际 VPN/TUN 启停已完全异步化在后台线程执行。
  Future<String?> toggleCapture() async {
    if (captureBusy) return null;

    if (status.capturing) {
      final prevCapturing = status.capturing;
      captureBusy = true;
      status = status.copyWith(capturing: false);
      _bumpStatus();
      try {
        await NativeBridge.stopCapture();
        _clearCollabAlert(dismissNotif: true, notify: false);
        return null;
      } catch (e) {
        status = status.copyWith(capturing: prevCapturing);
        try {
          status = await NativeBridge.getStatus();
        } catch (_) {}
        return '停止抓包失败：$e';
      } finally {
        captureBusy = false;
        _bumpStatus();
      }
    }

    if (prefs.mode == 'collaborative' && prefs.collabAddr.trim().isEmpty) {
      return '请先在「协同」页添加桌面端或自定义代理地址';
    }

    captureBusy = true;
    _bumpStatus();
    try {
      // 协同模式：仅当目标为 Qing 桌面端时软尝试远程唤起桌面端抓包；
      // 若唤起失败不阻塞启动 VPN，直接按已配置的代理 IP:端口 转发。
      final isQingTarget = prefs.activeDesktop?.isQingDesktop ?? true;
      if (prefs.mode == 'collaborative' && isQingTarget) {
        final ctrlAddr = prefs.effectiveCollabControlAddr;
        if (ctrlAddr.isNotEmpty) {
          try {
            final startDesk = await NativeBridge.requestDesktopStartCapture(
              controlAddr: ctrlAddr,
              token: prefs.collabToken.trim(),
            );
            if (startDesk['ok'] == true) {
              prefs = await NativeBridge.getPrefs();
              _syncDesktopApiFromPrefs();
              _clearCollabAlert(dismissNotif: true, notify: false);
            }
          } catch (_) {}
        }
      }

      status = status.copyWith(capturing: true);
      _bumpStatus();

      final res = await NativeBridge.startCapture();
      if (res['ok'] != true) {
        status = status.copyWith(capturing: false);
        _clearCaptureBusy();
        _bumpStatus();
        return (res['error'] as String?) ?? '启动抓包失败';
      }
      _armCaptureBusyGuard();
      return null;
    } catch (e) {
      status = status.copyWith(capturing: false);
      _clearCaptureBusy();
      _bumpStatus();
      return '启动抓包异常：$e';
    }
  }

  Future<void> updatePrefs(Map<String, dynamic> patch) async {
    prefs = await NativeBridge.savePrefs(patch);
    _syncDesktopApiFromPrefs();
    _clearCollabAlert(dismissNotif: true, notify: false);
    status = await NativeBridge.getStatus();
    _bumpStatus();
  }

  Future<DesktopProfile?> upsertDesktop({
    required String proxyAddr,
    String controlAddr = '',
    String token = '',
    required String defaultName,
    String? customName,
    String caSha256 = '',
    String caHashFile = '',
    String? id,
    bool setActive = true,
    bool switchMode = true,
    String kind = 'qing',
  }) async {
    final res = await NativeBridge.upsertDesktop(
      proxyAddr: proxyAddr,
      controlAddr: controlAddr,
      token: token,
      defaultName: defaultName,
      customName: customName,
      caSha256: caSha256,
      caHashFile: caHashFile,
      id: id,
      setActive: setActive,
      switchMode: switchMode,
      kind: kind,
    );
    if (res['prefs'] is Map) {
      prefs = CapturePrefs.fromMap(res['prefs'] as Map);
    } else {
      prefs = await NativeBridge.getPrefs();
    }
    _syncDesktopApiFromPrefs();
    status = await NativeBridge.getStatus();
    _bumpStatus();
    if (res['desktop'] is Map) {
      return DesktopProfile.fromMap(res['desktop'] as Map);
    }
    return null;
  }

  Future<String?> selectDesktop(String id, {bool switchMode = true}) async {
    final res = await NativeBridge.selectDesktop(id, switchMode: switchMode);
    if (res['ok'] != true) {
      return (res['error'] as String?) ?? '切换桌面端失败';
    }
    if (res['prefs'] is Map) {
      prefs = CapturePrefs.fromMap(res['prefs'] as Map);
    } else {
      prefs = await NativeBridge.getPrefs();
    }
    _syncDesktopApiFromPrefs();
    _clearCollabAlert(dismissNotif: true, notify: false);
    // 切换目标桌面端时刷新设备名与证书指纹（不从 /qing/ping 获取令牌，沿用已扫码保存的 token）
    final ctrlAddr = prefs.effectiveCollabControlAddr;
    if (ctrlAddr.isNotEmpty) {
      try {
        final ping = await NativeBridge.pingDesktop(ctrlAddr);
        if (ping['ok'] == true && ping['info'] is Map) {
          final info = ping['info'] as Map;
          final freshName = (info['name'] as String?) ?? '';
          final freshSha = (info['caSha256'] as String?) ?? '';
          final freshHash = (info['caHashFile'] as String?) ?? '';
          final active = prefs.activeDesktop;
          if (active != null && (freshName.isNotEmpty || freshSha.isNotEmpty)) {
            await upsertDesktop(
              id: active.id,
              proxyAddr: active.proxyAddr,
              controlAddr: active.effectiveControlAddr,
              token: active.token,
              defaultName: freshName.isNotEmpty ? freshName : active.defaultName,
              caSha256: freshSha.isNotEmpty ? freshSha : active.caSha256,
              caHashFile: freshHash.isNotEmpty ? freshHash : active.caHashFile,
              setActive: true,
              switchMode: switchMode,
            );
          }
        }
      } catch (_) {}
      if (status.capturing &&
          prefs.mode == 'collaborative' &&
          (prefs.activeDesktop?.isQingDesktop ?? true) &&
          prefs.effectiveCollabControlAddr.isNotEmpty) {
        try {
          await NativeBridge.requestDesktopStartCapture(
            controlAddr: prefs.effectiveCollabControlAddr,
            token: prefs.collabToken,
          );
        } catch (_) {}
      }
    }
    status = await NativeBridge.getStatus();
    _bumpStatus();
    return null;
  }

  Future<bool> renameDesktop(String id, String customName) async {
    final res = await NativeBridge.renameDesktop(id, customName);
    if (res['prefs'] is Map) {
      prefs = CapturePrefs.fromMap(res['prefs'] as Map);
    } else {
      prefs = await NativeBridge.getPrefs();
    }
    status = await NativeBridge.getStatus();
    _bumpStatus();
    return res['ok'] == true;
  }

  Future<bool> deleteDesktop(String id) async {
    final res = await NativeBridge.deleteDesktop(id);
    if (res['prefs'] is Map) {
      prefs = CapturePrefs.fromMap(res['prefs'] as Map);
    } else {
      prefs = await NativeBridge.getPrefs();
    }
    _syncDesktopApiFromPrefs();
    status = await NativeBridge.getStatus();
    _bumpStatus();
    return res['ok'] == true;
  }

  /// 将桌面端协同规则手动同步到手机本机内核（支持合并追加或覆盖本机）。
  Future<Map<String, dynamic>> syncDesktopRulesToLocal({
    required bool syncRewrite,
    required bool syncBreakpoint,
    required bool syncGateway,
    required bool syncThrottle,
    required bool overwrite,
  }) async {
    if (!isCollabRulesActive) {
      return {'ok': false, 'error': '当前未连接到桌面端协同模式'};
    }
    try {
      final bundle = await desktopApi.fetchCollabRulesBundle();
      if (bundle == null) {
        return {'ok': false, 'error': '无法拉取桌面端规则，请检查网络连接'};
      }
      final summary = <String>[];

      if (syncRewrite) {
        if (overwrite) {
          await api.saveRewriteConfig(
            enabled: bundle.rewriteEnabled,
            folders: bundle.rewriteFolders,
          );
          final err = await api.saveRewriteRules(bundle.rewriteRules);
          if (err != null) return {'ok': false, 'error': '同步重写失败：$err'};
          summary.add('重写 ${bundle.rewriteRules.length} 条(覆盖)');
        } else {
          final localCfg = await api.fetchRewriteConfigOrNull();
          final local = await api.fetchRewriteRulesOrNull();
          if (localCfg == null || local == null) {
            return {'ok': false, 'error': '读取本机重写规则失败，已取消合并以免覆盖现有规则'};
          }
          final mergedFolders =
              {...localCfg.folders, ...bundle.rewriteFolders}.toList();
          final cfgOk = await api.saveRewriteConfig(folders: mergedFolders);
          if (!cfgOk) {
            return {'ok': false, 'error': '保存本机重写文件夹配置失败'};
          }
          final merged = List<RewriteRule>.from(local);
          final existingKeys = local
              .map((e) => e.id.isNotEmpty ? e.id : '${e.name}|${e.urlPattern}')
              .toSet();
          var added = 0;
          for (final r in bundle.rewriteRules) {
            final k = r.id.isNotEmpty ? r.id : '${r.name}|${r.urlPattern}';
            if (existingKeys.add(k)) {
              merged.add(r);
              added++;
            }
          }
          final err = await api.saveRewriteRules(merged);
          if (err != null) return {'ok': false, 'error': '同步重写失败：$err'};
          summary.add('重写 +$added 条');
        }
      }

      if (syncBreakpoint) {
        if (bundle.breakpointTimeoutSec > 0) {
          await api.saveBreakpointTimeout(bundle.breakpointTimeoutSec);
        }
        if (overwrite) {
          final err = await api.saveBreakpoints(bundle.breakpoints);
          if (err != null) return {'ok': false, 'error': '同步断点失败：$err'};
          summary.add('断点 ${bundle.breakpoints.items.length} 条(覆盖)');
        } else {
          final local = await api.fetchBreakpointsOrNull();
          if (local == null) {
            return {'ok': false, 'error': '读取本机断点配置失败，已取消合并以免覆盖现有规则'};
          }
          final existing = local.items
              .map((e) => e.id.isNotEmpty ? e.id : '${e.name}|${e.urlPattern}')
              .toSet();
          final mergedItems = List<BreakpointRule>.from(local.items);
          var added = 0;
          for (final item in bundle.breakpoints.items) {
            final k =
                item.id.isNotEmpty ? item.id : '${item.name}|${item.urlPattern}';
            if (existing.add(k)) {
              mergedItems.add(item);
              added++;
            }
          }
          final folders = {...local.folders, ...bundle.breakpoints.folders}.toList();
          final err = await api.saveBreakpoints(
            BreakpointStoreData(
              enabled: local.enabled || bundle.breakpoints.enabled,
              folders: folders,
              items: mergedItems,
            ),
          );
          if (err != null) return {'ok': false, 'error': '同步断点失败：$err'};
          summary.add('断点 +$added 条');
        }
      }

      if (syncGateway) {
        if (overwrite) {
          final err = await api.saveGateway(bundle.gateway);
          if (err != null) return {'ok': false, 'error': '同步网关失败：$err'};
          summary.add('网关 ${bundle.gateway.gateways.length} 条(覆盖)');
        } else {
          final local = await api.fetchGatewayOrNull();
          if (local == null) {
            return {'ok': false, 'error': '读取本机网关配置失败，已取消合并以免覆盖现有规则'};
          }
          final existing = local.gateways
              .map((e) => e.id.isNotEmpty ? e.id : '${e.name}|${e.action}')
              .toSet();
          final merged = List<GatewayEntryItem>.from(local.gateways);
          var added = 0;
          for (final g in bundle.gateway.gateways) {
            final k = g.id.isNotEmpty ? g.id : '${g.name}|${g.action}';
            if (existing.add(k)) {
              merged.add(g);
              added++;
            }
          }
          final folders = {...local.folders, ...bundle.gateway.folders}.toList();
          final err = await api.saveGateway(
            GatewayConfigData(
              enabled: local.enabled || bundle.gateway.enabled,
              folders: folders,
              gateways: merged,
              suspendSec: local.suspendSec,
            ),
          );
          if (err != null) return {'ok': false, 'error': '同步网关失败：$err'};
          summary.add('网关 +$added 条');
        }
      }

      if (syncThrottle) {
        if (overwrite) {
          final err = await api.saveThrottle(bundle.throttle);
          if (err != null) return {'ok': false, 'error': '同步限速失败：$err'};
          summary.add('限速 ${bundle.throttle.profiles.length} 条(覆盖)');
        } else {
          final local = await api.fetchThrottleOrNull();
          if (local == null) {
            return {'ok': false, 'error': '读取本机限速配置失败，已取消合并以免覆盖现有规则'};
          }
          final existing = local.profiles
              .map((e) => e.id.isNotEmpty ? e.id : '${e.name}|${e.host}')
              .toSet();
          final merged = List<ThrottleProfileItem>.from(local.profiles);
          var added = 0;
          for (final p in bundle.throttle.profiles) {
            final k = p.id.isNotEmpty ? p.id : '${p.name}|${p.host}';
            if (existing.add(k)) {
              merged.add(p);
              added++;
            }
          }
          final err = await api.saveThrottle(
            ThrottleConfigData(
              enabled: local.enabled || bundle.throttle.enabled,
              profiles: merged,
              index: local.index,
              deviceScope: local.deviceScope,
              deviceIds: List<String>.from(local.deviceIds),
            ),
          );
          if (err != null) return {'ok': false, 'error': '同步限速失败：$err'};
          summary.add('限速 +$added 条');
        }
      }

      return {
        'ok': true,
        'message': summary.isEmpty
            ? '未选择需要同步的规则模块'
            : '已同步至本机：${summary.join(" · ")}',
      };
    } catch (e) {
      return {'ok': false, 'error': '同步失败：$e'};
    }
  }

  Future<bool> clearFlows() async {
    final clearedSeq = await api.clearFlows();
    if (clearedSeq == null) {
      return false;
    }
    if (clearedSeq > _clearedSeq) {
      _clearedSeq = clearedSeq;
    }
    _batchFlushTimer?.cancel();
    _batchFlushTimer = null;
    _incomingBatch.clear();
    _pausedBuffer.clear();
    _pausedOverflow = false;
    _flows.clear();
    _flowIndex.clear();
    _bumpFlows();
    return true;
  }

  void setSearchQuery(String v) {
    _searchDebounce?.cancel();
    if (v.isEmpty) {
      searchQuery = '';
      _bumpFlows();
      return;
    }
    _searchDebounce = Timer(const Duration(milliseconds: 140), () {
      if (searchQuery != v) {
        searchQuery = v;
        _bumpFlows();
      }
    });
  }

  void setQuickFilter(String v) {
    if (quickFilter == v) return;
    quickFilter = v;
    _bumpFlows();
  }

  void setAppFilterPkg(String pkg) {
    if (appFilterPkg == pkg) return;
    appFilterPkg = pkg;
    _bumpFlows();
  }

  void togglePauseUi() {
    pausedUi = !pausedUi;
    _bumpStatus();
    if (!pausedUi) {
      final overflow = _pausedOverflow;
      _pausedOverflow = false;
      final pending = List<FlowItem>.from(_pausedBuffer);
      _pausedBuffer.clear();
      if (pending.isNotEmpty) {
        applyIncomingBatch(pending);
      }
      if (overflow) {
        syncFlowsSnapshot();
      }
    }
  }

  @override
  void dispose() {
    _statusSub?.cancel();
    _flowSub?.cancel();
    _statsTimer?.cancel();
    _collabHealthTimer?.cancel();
    _captureBusyGuard?.cancel();
    _resumeRecheckTimer?.cancel();
    _batchFlushTimer?.cancel();
    _iconFlushTimer?.cancel();
    _searchDebounce?.cancel();
    pendingBpNotifier.dispose();
    flowsVersion.dispose();
    statusVersion.dispose();
    iconsVersion.dispose();
    super.dispose();
  }
}
