package com.qing.proxy

import android.app.ActivityManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.content.res.Configuration
import android.net.ConnectivityManager
import android.net.IpPrefix
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.os.PowerManager
import android.system.OsConstants
import android.util.Log
import org.json.JSONObject
import java.io.File
import java.net.HttpURLConnection
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.URL
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong

/**
 * Qing 核心抓包 VPN 前台服务：
 * - 单体模式：TUN 流量交由同进程 libqingcore.so (gVisor netstack -> qing Go MITM 内核)
 * - 协同模式：TUN 流量携带 X-Qing-App-Package 直达桌面端 qing 代理，并推送本机应用名/图标表
 * - 物理网络守护：实时监听物理网卡切换并更新 setUnderlyingNetworks 与上游 DNS，双网并发下局域网优先走 Wi-Fi
 * - 原生协同自愈守护：独立于 Flutter UI 后台运行，自动处理端口变化、监听网卡修正、DHCP 换 IP 自动寻回与断网恢复重连
 */
class QingVpnService : VpnService(), QingVpnCallbacks {

    companion object {
        private const val TAG = "QingVpnService"
        private const val CHANNEL_ID = "qing_capture_channel"
        private const val BP_CHANNEL_ID = "qing_breakpoint_alert_channel"
        private const val COLLAB_ALERT_CHANNEL_ID = "qing_collab_alert_channel"
        private const val NOTIF_ID = 10086
        private const val COLLAB_ALERT_NOTIF_ID = 10087
        private const val BP_NOTIF_BASE = 20000

        const val ACTION_START = "com.qing.proxy.ACTION_START"
        const val ACTION_STOP = "com.qing.proxy.ACTION_STOP"
        const val ACTION_RELOAD_MODE = "com.qing.proxy.ACTION_RELOAD_MODE"
        const val ACTION_RECONNECT_COLLAB = "com.qing.proxy.ACTION_RECONNECT_COLLAB"

        private val coreLock = Any()
        @Volatile
        private var coreStarted = false
        @Volatile
        var lastStatusJson: String = "{}"
            private set

        val running = AtomicBoolean(false)
        // 操作代际序号：每次 START/STOP/REVOKE/DESTROY 递增，防止早先排队的异步启动把已停止状态写反
        private val lifecycleGen = AtomicLong(0L)
        @Volatile
        var lastError: String = ""
            private set

        // 原生协同健康状态真源（即使 Flutter UI 退后台被挂起也持续更新并推送通知）
        @Volatile
        var collabState: String = "" // "" | connected | reconnecting | desktop_stopped | unreachable | token_invalid
            private set
        @Volatile
        var collabMessage: String = ""
            private set
        @Volatile
        var collabNeedsRePair: Boolean = false
            private set

        val pendingBpCount = AtomicInteger(0)
        private val notifiedBpMap = ConcurrentHashMap<String, Int>()
        private val bpNotifSeq = AtomicInteger(1)

        @Volatile
        private var stateListener: ((Map<String, Any>) -> Unit)? = null
        @Volatile
        private var activeServiceInstance: QingVpnService? = null

        @Volatile
        private var appContextRef: Context? = null

        // VPN 未启动时也常驻注册的轻回调：让扫码配对/局域网发现/Ping 同样享有 Wi-Fi 物理网卡优先绑定，
        // 同时让 Keystore 加解密与 MCP capture_control 在内核常驻期间始终可用。
        private val lanOnlyCallbacks = object : QingVpnCallbacks {
            override fun queryPackage(proto: Int, srcIp: String, srcPort: Int, dstIp: String, dstPort: Int): String = ""
            override fun protectFd(fd: Int): Boolean = false
            override fun protectLanFd(fd: Int): Boolean = NetworkMonitor.bindFdToLanNetwork(fd)
            override fun encryptSecret(plain: String): String = safeEncryptSecret(plain)
            override fun decryptSecret(cipher: String): String = safeDecryptSecret(cipher)
            override fun controlCapture(action: String): String = handleRemoteCaptureControl(appContextRef, action)
        }

        private fun safeEncryptSecret(plain: String): String = try {
            QingKeystoreCipher.encrypt(plain)
        } catch (e: Exception) {
            "err:${e.message ?: "encrypt failed"}"
        }

        private fun safeDecryptSecret(cipher: String): String = try {
            QingKeystoreCipher.decrypt(cipher)
        } catch (e: Exception) {
            "err:${e.message ?: "decrypt failed"}"
        }

        private fun handleRemoteCaptureControl(ctx: Context?, action: String): String {
            val c = ctx?.applicationContext
                ?: return "err:Android context not ready. Please toggle capture manually in the app."
            return when (action.trim().lowercase()) {
                "status" -> {
                    if (running.get()) {
                        QingLocaleHelper.getString(c, R.string.vpn_ctl_status_running)
                    } else {
                        QingLocaleHelper.getString(c, R.string.vpn_ctl_status_paused)
                    }
                }
                "pause" -> {
                    if (!running.get()) {
                        QingLocaleHelper.getString(c, R.string.vpn_ctl_already_paused)
                    } else {
                        stopService(c)
                        QingLocaleHelper.getString(c, R.string.vpn_ctl_pause_requested)
                    }
                }
                "start" -> {
                    if (running.get()) {
                        QingLocaleHelper.getString(c, R.string.vpn_ctl_already_running)
                    } else {
                        val prep = try {
                            VpnService.prepare(c)
                        } catch (e: Exception) {
                            return QingLocaleHelper.getString(c, R.string.vpn_ctl_check_perm_err, e.message ?: "")
                        }
                        if (prep != null) {
                            return QingLocaleHelper.getString(c, R.string.vpn_ctl_no_perm)
                        }
                        try {
                            startService(c)
                            QingLocaleHelper.getString(c, R.string.vpn_ctl_start_requested)
                        } catch (e: Exception) {
                            QingLocaleHelper.getString(c, R.string.vpn_ctl_start_bg_err, e.message ?: "")
                        }
                    }
                }
                else -> QingLocaleHelper.getString(c, R.string.vpn_ctl_unknown_action, action)
            }
        }

        // 专用单线程串行执行 VPN/TUN 启停，杜绝主线程卡顿与并发销毁竞态
        private val vpnExec = Executors.newSingleThreadExecutor { r ->
            Thread(r, "qing-vpn-exec").apply { isDaemon = true }
        }

        @Volatile
        var cachedLocalProxyAddr: String = "127.0.0.1:19000"
            private set
        @Volatile
        var cachedActiveMode: String = QingPrefs.MODE_STANDALONE
            private set
        @Volatile
        var cachedCollabApiAddr: String = ""
            private set

        fun refreshRuntimeTargetCache(ctx: Context) {
            cachedActiveMode = QingPrefs.getMode(ctx)
            cachedCollabApiAddr = QingPrefs.getCollabApiAddr(ctx).ifEmpty { QingPrefs.getCollabAddr(ctx) }
        }

        fun ensureNotificationChannels(ctx: Context) {
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
            try {
                val appCtx = ctx.applicationContext
                val nm = appCtx.getSystemService(NotificationManager::class.java) ?: return
                val ch = NotificationChannel(
                    CHANNEL_ID,
                    QingLocaleHelper.getString(appCtx, R.string.vpn_channel_name),
                    NotificationManager.IMPORTANCE_LOW,
                ).apply {
                    description = QingLocaleHelper.getString(appCtx, R.string.vpn_channel_desc)
                    setShowBadge(false)
                }
                nm.createNotificationChannel(ch)

                val bpCh = NotificationChannel(
                    BP_CHANNEL_ID,
                    QingLocaleHelper.getString(appCtx, R.string.vpn_bp_channel_name),
                    NotificationManager.IMPORTANCE_HIGH,
                ).apply {
                    description = QingLocaleHelper.getString(appCtx, R.string.vpn_bp_channel_desc)
                    enableVibration(true)
                }
                nm.createNotificationChannel(bpCh)

                val collabCh = NotificationChannel(
                    COLLAB_ALERT_CHANNEL_ID,
                    QingLocaleHelper.getString(appCtx, R.string.vpn_collab_channel_name),
                    NotificationManager.IMPORTANCE_HIGH,
                ).apply {
                    description = QingLocaleHelper.getString(appCtx, R.string.vpn_collab_channel_desc)
                    enableVibration(true)
                }
                nm.createNotificationChannel(collabCh)
            } catch (_: Exception) {
            }
        }

        fun refreshLocale(ctx: Context) {
            val appCtx = ctx.applicationContext
            ensureNotificationChannels(appCtx)
            try {
                val inst = activeServiceInstance
                if (inst != null && running.get()) {
                    inst.updateForegroundNotification()
                }
            } catch (_: Exception) {
            }
            vpnExec.execute {
                try {
                    notifyStateChanged(appCtx)
                } catch (_: Exception) {
                }
            }
        }

        fun setStateListener(listener: ((Map<String, Any>) -> Unit)?) {
            stateListener = listener
        }

        fun isIgnoringBatteryOptimizations(ctx: Context): Boolean {
            return try {
                val pm = ctx.applicationContext.getSystemService(PowerManager::class.java)
                pm?.isIgnoringBatteryOptimizations(ctx.packageName) == true
            } catch (_: Exception) {
                true
            }
        }

        fun isBackgroundRestricted(ctx: Context): Boolean {
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.P) return false
            return try {
                val am = ctx.applicationContext.getSystemService(ActivityManager::class.java)
                am?.isBackgroundRestricted == true
            } catch (_: Exception) {
                false
            }
        }

        fun areNotificationsEnabled(ctx: Context): Boolean {
            return try {
                val nm = ctx.applicationContext.getSystemService(NotificationManager::class.java)
                nm?.areNotificationsEnabled() != false
            } catch (_: Exception) {
                true
            }
        }

        fun ensureCoreStarted(ctx: Context): String {
            val appCtx = ctx.applicationContext
            appContextRef = appCtx
            NetworkMonitor.start(appCtx)
            synchronized(coreLock) {
                // 必须在 nativeStartCore（会读取 ai.json 解密 ks: 令牌）之前注册回调
                if (!running.get() && activeServiceInstance == null) {
                    try {
                        QingCoreJni.nativeRegisterCallbacks(lanOnlyCallbacks)
                    } catch (_: Exception) {
                    }
                }
                val dataDir = File(appCtx.filesDir, "qing_core").apply { mkdirs() }.absolutePath
                val res = QingCoreJni.nativeStartCore(dataDir, 19000, 19001)
                lastStatusJson = res
                coreStarted = try {
                    val obj = JSONObject(res)
                    val pAddr = obj.optString("proxyAddr", "").trim()
                    if (pAddr.isNotEmpty()) cachedLocalProxyAddr = pAddr
                    obj.optBoolean("ok", false)
                } catch (_: Exception) {
                    false
                }
                refreshRuntimeTargetCache(appCtx)
                val upstream = QingPrefs.getUpstreamProxy(appCtx)
                if (coreStarted && upstream.isNotEmpty()) {
                    QingCoreJni.nativeSetUpstreamProxy(upstream)
                }
                if (coreStarted && QingPrefs.isMcpLanEnabled(appCtx)) {
                    try {
                        QingCoreJni.nativeSetMCPLan(true, QingPrefs.getMcpLanPort(appCtx), false)
                    } catch (_: Exception) {
                    }
                }
                return res
            }
        }

        fun startService(ctx: Context) {
            val intent = Intent(ctx, QingVpnService::class.java).setAction(ACTION_START)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                ctx.startForegroundService(intent)
            } else {
                ctx.startService(intent)
            }
        }

        fun stopService(ctx: Context) {
            val intent = Intent(ctx, QingVpnService::class.java).setAction(ACTION_STOP)
            ctx.startService(intent)
        }

        fun reloadMode(ctx: Context) {
            if (!running.get()) return
            val intent = Intent(ctx, QingVpnService::class.java).setAction(ACTION_RELOAD_MODE)
            ctx.startService(intent)
        }

        fun triggerCollabReconnect(ctx: Context) {
            if (!running.get()) {
                CollabControlClient.startCaptureWithDesktopWakeup(ctx)
                return
            }
            val intent = Intent(ctx, QingVpnService::class.java).setAction(ACTION_RECONNECT_COLLAB)
            ctx.startService(intent)
        }

        fun clearCollabHealthState(ctx: Context, dismissNotif: Boolean = true) {
            collabState = ""
            collabMessage = ""
            collabNeedsRePair = false
            if (dismissNotif) {
                clearCollabAlertNotification(ctx)
            }
        }

        fun notifyStateChanged(ctx: Context, openRoute: String = "") {
            val map = buildStateSnapshot(ctx, openRoute)
            QingTileService.requestRefresh(ctx)
            stateListener?.invoke(map)
        }

        fun onBreakpointResolvedExternally(ctx: Context, bpId: String) {
            notifiedBpMap.remove(bpId)
            val left = (pendingBpCount.get() - 1).coerceAtLeast(0)
            pendingBpCount.set(left)
            QingOverlayService.notifyBreakpointCount(left)
            notifyStateChanged(ctx)
        }

        fun showCollabAlertNotification(
            ctx: Context,
            title: String,
            message: String,
            needsRePair: Boolean = false,
        ) {
            try {
                val appCtx = ctx.applicationContext
                val nm = appCtx.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    val ch = NotificationChannel(
                        COLLAB_ALERT_CHANNEL_ID,
                        QingLocaleHelper.getString(ctx, R.string.vpn_collab_channel_name),
                        NotificationManager.IMPORTANCE_HIGH,
                    ).apply {
                        description = QingLocaleHelper.getString(ctx, R.string.vpn_collab_channel_desc)
                        enableVibration(true)
                    }
                    nm.createNotificationChannel(ch)
                }
                val openIntent = Intent(appCtx, MainActivity::class.java)
                    .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_NEW_TASK)
                    .apply {
                        if (needsRePair) {
                            putExtra("openTab", "collab")
                        }
                    }
                val openPi = PendingIntent.getActivity(
                    appCtx,
                    COLLAB_ALERT_NOTIF_ID,
                    openIntent,
                    PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
                )
                val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    Notification.Builder(appCtx, COLLAB_ALERT_CHANNEL_ID)
                } else {
                    @Suppress("DEPRECATION")
                    Notification.Builder(appCtx).setPriority(Notification.PRIORITY_HIGH)
                }
                builder
                    .setSmallIcon(R.drawable.ic_qs_qing)
                    .setContentTitle(title.ifBlank { QingLocaleHelper.getString(ctx, R.string.vpn_title_collab_error) })
                    .setContentText(message)
                    .setStyle(Notification.BigTextStyle().bigText(message))
                    .setAutoCancel(true)
                    .setContentIntent(openPi)
                if (!needsRePair) {
                    val reconnIntent = Intent(appCtx, CollabActionReceiver::class.java)
                        .setAction(CollabActionReceiver.ACTION_RECONNECT)
                    val reconnPi = PendingIntent.getBroadcast(
                        appCtx,
                        COLLAB_ALERT_NOTIF_ID + 1,
                        reconnIntent,
                        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
                    )
                    builder.addAction(
                        Notification.Action.Builder(null, QingLocaleHelper.getString(ctx, R.string.vpn_collab_action_reconnect), reconnPi).build()
                    )
                }
                nm.notify(COLLAB_ALERT_NOTIF_ID, builder.build())
            } catch (e: Exception) {
                Log.w(TAG, "showCollabAlertNotification failed: ${e.message}")
            }
        }

        fun clearCollabAlertNotification(ctx: Context) {
            try {
                val nm = ctx.applicationContext.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
                nm.cancel(COLLAB_ALERT_NOTIF_ID)
            } catch (_: Exception) {
            }
        }

        fun buildStateSnapshot(ctx: Context, openRoute: String = ""): Map<String, Any> {
            val statusStr = try {
                QingCoreJni.nativeGetStatus()
            } catch (_: Exception) {
                lastStatusJson
            }
            val j = try {
                JSONObject(statusStr)
            } catch (_: Exception) {
                JSONObject()
            }
            val batteryIgnored = isIgnoringBatteryOptimizations(ctx)
            val batteryRestricted = isBackgroundRestricted(ctx)
            val batteryDismissed = QingPrefs.isBatteryOptDismissed(ctx)
            val notifGranted = areNotificationsEnabled(ctx)
            return mapOf(
                "capturing" to running.get(),
                "coreRunning" to j.optBoolean("coreRunning", coreStarted),
                "tunRunning" to j.optBoolean("tunRunning", running.get()),
                "mode" to QingPrefs.getMode(ctx),
                "collabAddr" to QingPrefs.getCollabAddr(ctx),
                "collabApiAddr" to QingPrefs.getCollabApiAddr(ctx),
                "collabName" to QingPrefs.getActiveDesktopDisplayName(ctx),
                "activeDesktopId" to QingPrefs.getActiveDesktopId(ctx),
                "apiAddr" to j.optString("apiAddr", "127.0.0.1:19001"),
                "proxyAddr" to j.optString("proxyAddr", "127.0.0.1:19000"),
                "mcpLanEnabled" to j.optBoolean("mcpLanEnabled", QingPrefs.isMcpLanEnabled(ctx)),
                "mcpLanPort" to j.optInt("mcpLanPort", QingPrefs.getMcpLanPort(ctx)),
                "caPath" to j.optString("caPath", ""),
                "caHash" to j.optString("caHash", ""),
                "caSource" to j.optString("caSource", "standalone"),
                "caDesktopName" to j.optString("caDesktopName", ""),
                "caSha256" to j.optString("caSha256", ""),
                "caNotAfter" to j.optString("caNotAfter", ""),
                "caExpired" to j.optBoolean("caExpired", false),
                "activeConns" to j.optLong("activeConns", 0L),
                "totalConns" to j.optLong("totalConns", 0L),
                "collabFailures" to j.optLong("collabFailures", 0L),
                "collabConsecFailures" to j.optLong("collabConsecFailures", 0L),
                "collabLastError" to j.optString("collabLastError", ""),
                "collabState" to collabState,
                "collabMessage" to collabMessage,
                "collabNeedsRePair" to collabNeedsRePair,
                "underlyingNetwork" to NetworkMonitor.activeNetworkLabel(),
                "overlayRunning" to QingOverlayService.isRunning.get(),
                "pendingBreakpoints" to pendingBpCount.get(),
                "batteryOptIgnored" to batteryIgnored,
                "batteryBackgroundRestricted" to batteryRestricted,
                "batteryOptDismissed" to batteryDismissed,
                "notificationGranted" to notifGranted,
                "lastError" to lastError,
                "openRoute" to openRoute,
            )
        }
    }

    private var vpnInterface: ParcelFileDescriptor? = null
    private val uidPkgCache = ConcurrentHashMap<Int, String>()
    private lateinit var connectivityManager: ConnectivityManager

    private val bpScheduler: ScheduledExecutorService = Executors.newSingleThreadScheduledExecutor { r ->
        Thread(r, "qing-bp-watch").apply { isDaemon = true }
    }
    private var bpPollTask: ScheduledFuture<*>? = null

    // 原生协同健康守护器：后台独立运行，不随 Flutter UI 挂起
    private val collabScheduler: ScheduledExecutorService = Executors.newSingleThreadScheduledExecutor { r ->
        Thread(r, "qing-collab-guard").apply { isDaemon = true }
    }
    private var collabGuardTask: ScheduledFuture<*>? = null
    private val collabCheckBusy = AtomicBoolean(false)
    @Volatile
    private var collabFailStreak = 0
    @Volatile
    private var lastDesktopInstanceId = ""
    @Volatile
    private var lastDesktopCapturingSeen = false
    @Volatile
    private var lastNotifKey = ""

    override fun onCreate() {
        super.onCreate()
        connectivityManager = getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        NetworkMonitor.start(applicationContext)
        createNotificationChannels()
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        if (QingPrefs.getAppLocale(this) == "system") {
            refreshLocale(this)
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                // 递增代际，使尚未执行完毕的旧 START 立即失效；主线程 0ms 阻塞
                val stopGen = lifecycleGen.incrementAndGet()
                running.set(false)
                QingPrefs.setCapturing(this, false)
                AppSyncManager.cancelRetries()
                stopBreakpointWatcher()
                stopCollabSupervisor()
                clearCollabHealthState(this, dismissNotif = true)
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
                    stopForeground(STOP_FOREGROUND_REMOVE)
                } else {
                    @Suppress("DEPRECATION")
                    stopForeground(true)
                }
                notifyStateChanged(this)
                vpnExec.execute {
                    teardownTunOnly()
                    if (lifecycleGen.get() == stopGen) {
                        running.set(false)
                        QingPrefs.setCapturing(this, false)
                        notifyStateChanged(this)
                        stopSelf()
                    }
                }
                return START_NOT_STICKY
            }
            ACTION_RELOAD_MODE -> {
                refreshRuntimeTargetCache(this)
                val mode = cachedActiveMode
                val collabAddr = QingPrefs.getCollabAddr(this)
                val collabApiAddr = cachedCollabApiAddr
                collabFailStreak = 0
                lastDesktopInstanceId = ""
                lastDesktopCapturingSeen = false
                if (mode != QingPrefs.MODE_COLLABORATIVE) {
                    stopCollabSupervisor()
                    clearCollabHealthState(this, dismissNotif = true)
                }
                updateForegroundNotification()
                vpnExec.execute {
                    QingCoreJni.nativeUpdateMode(mode, collabAddr)
                    notifyStateChanged(this)
                    if (mode == QingPrefs.MODE_COLLABORATIVE && collabApiAddr.isNotEmpty()) {
                        startCollabSupervisor(initialDelayMs = 200L, allowAutoWakeup = true)
                        AppSyncManager.syncTargetAsync(applicationContext, collabApiAddr, delayMs = 250L)
                    } else {
                        AppSyncManager.syncTargetAsync(applicationContext, "", delayMs = 250L)
                    }
                }
                return START_STICKY
            }
            ACTION_RECONNECT_COLLAB -> {
                if (running.get() && QingPrefs.getMode(this) == QingPrefs.MODE_COLLABORATIVE) {
                    collabScheduler.execute {
                        performCollabCheck(forceWakeup = true, allowRediscover = true)
                    }
                }
                return START_STICKY
            }
            else -> {
                val startGen = lifecycleGen.incrementAndGet()
                lastError = ""
                collabFailStreak = 0
                lastDesktopInstanceId = ""
                lastDesktopCapturingSeen = false
                lastNotifKey = ""
                clearCollabAlertNotification(this)
                // Android O+ 要求在主线程迅速调用 startForeground，随后所有重操作转入 vpnExec
                startForegroundSafe(buildNotification())
                val isStickyRestart = (intent == null)
                vpnExec.execute { startCaptureInternal(startGen, isStickyRestart) }
                return START_STICKY
            }
        }
    }

    override fun onTaskRemoved(rootIntent: Intent?) {
        // 保持前台 VPN 服务在最近任务卡片被划掉后继续运行，不中断后台抓包。
        if (running.get()) {
            updateForegroundNotification()
        }
        super.onTaskRemoved(rootIntent)
    }

    override fun onRevoke() {
        Log.w(TAG, "VPN permission revoked by system")
        val revokeGen = lifecycleGen.incrementAndGet()
        running.set(false)
        QingPrefs.setCapturing(this, false)
        QingTileService.requestRefresh(this)
        AppSyncManager.cancelRetries()
        stopBreakpointWatcher()
        stopCollabSupervisor()
        clearCollabHealthState(this, dismissNotif = true)
        notifyStateChanged(this)
        vpnExec.execute {
            teardownTunOnly()
            if (lifecycleGen.get() == revokeGen) {
                running.set(false)
                QingPrefs.setCapturing(this, false)
                notifyStateChanged(this)
                stopSelf()
            }
        }
        super.onRevoke()
    }

    override fun onDestroy() {
        lifecycleGen.incrementAndGet()
        running.set(false)
        QingPrefs.setCapturing(this, false)
        QingTileService.requestRefresh(this)
        AppSyncManager.cancelRetries()
        stopBreakpointWatcher()
        stopCollabSupervisor()
        NetworkMonitor.setListener(null)
        vpnExec.execute { teardownTunOnly() }
        bpScheduler.shutdownNow()
        collabScheduler.shutdownNow()
        super.onDestroy()
    }

    private fun abortStartWithError(gen: Long, msg: String) {
        Log.w(TAG, "Abort VPN start: $msg")
        if (lifecycleGen.get() != gen) return
        lastError = msg
        running.set(false)
        QingPrefs.setCapturing(this, false)
        stopCollabSupervisor()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
            stopForeground(STOP_FOREGROUND_REMOVE)
        } else {
            @Suppress("DEPRECATION")
            stopForeground(true)
        }
        notifyStateChanged(this)
        stopSelf()
    }

    private fun startCaptureInternal(gen: Long, isStickyRestart: Boolean) {
        if (lifecycleGen.get() != gen) return
        NetworkMonitor.start(applicationContext)

        // 1. 先确保 Go 内核已就绪（冷启动磁贴或系统重建时非常关键）
        ensureCoreStarted(this)
        if (lifecycleGen.get() != gen) return

        // 2. 若已在运行，先关闭旧 TUN 再重建（支持更改分应用过滤后重连）
        teardownTunOnly()
        if (lifecycleGen.get() != gen) return

        refreshRuntimeTargetCache(this)
        val mode = cachedActiveMode
        var collabAddr = QingPrefs.getCollabAddr(this)
        var collabApiAddr = cachedCollabApiAddr

        // 系统重建（START_STICKY）时仅针对 Qing 桌面端软尝试校准监听与端口
        val activeDesk = QingPrefs.getActiveDesktop(this)
        if (isStickyRestart && mode == QingPrefs.MODE_COLLABORATIVE && (activeDesk == null || activeDesk.isQingDesktop)) {
            val token = QingPrefs.getCollabToken(this)
            val ctrl = collabApiAddr.ifBlank { CollabControlClient.replacePort(collabAddr, 9001) }
            if (ctrl.isNotBlank()) {
                val res = CollabControlClient.requestDesktopStartCaptureWithRediscover(this, ctrl, token)
                if (res.ok) {
                    refreshRuntimeTargetCache(this)
                    collabAddr = QingPrefs.getCollabAddr(this)
                    collabApiAddr = cachedCollabApiAddr
                }
            }
        }

        val userDns = QingPrefs.getDnsServer(this)
        val dnsList = NetworkMonitor.activeDnsServers(userDns)
        val dnsCsv = dnsList.joinToString(",")
        val blockQuic = QingPrefs.isBlockQuic(this)

        val builder = Builder()
            .setSession("Qing Capture")
            .setMtu(1500)
            .addAddress("10.215.0.1", 30)
            .addRoute("0.0.0.0", 0)
            .allowBypass()

        // Android 13+ 支持显式排除广播/组播/回环/链路本地路由，减少无效包进 TUN 并保护 UDP 19099 局域网发现。
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val excludes = listOf(
                "127.0.0.0" to 8,
                "169.254.0.0" to 16,
                "224.0.0.0" to 4,
                "255.255.255.255" to 32,
            )
            for ((netStr, prefix) in excludes) {
                try {
                    builder.excludeRoute(IpPrefix(InetAddress.getByName(netStr), prefix))
                } catch (_: Exception) {
                }
            }
        }

        // 将当前物理网络 DNS 与用户设定 DNS 一并注入 VPN，保证公司内网域名与公网域名均可正常解析。
        var dnsAdded = 0
        for (d in dnsList) {
            try {
                builder.addDnsServer(d)
                dnsAdded++
                if (dnsAdded >= 3) break
            } catch (_: Exception) {
            }
        }
        if (dnsAdded == 0) {
            builder.addDnsServer("223.5.5.5")
        }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            builder.setMetered(false)
        }

        // 3. 分应用过滤：始终排除自身，杜绝回环
        val filterMode = QingPrefs.getFilterMode(this)
        val filterPkgs = QingPrefs.getFilterPackages(this)
        when (filterMode) {
            QingPrefs.FILTER_WHITELIST -> {
                if (filterPkgs.isEmpty()) {
                    abortStartWithError(gen, QingLocaleHelper.getString(this, R.string.vpn_err_allowlist_empty))
                    return
                }
                var added = 0
                for (pkg in filterPkgs) {
                    if (pkg == packageName) continue
                    try {
                        builder.addAllowedApplication(pkg)
                        added++
                    } catch (_: Exception) {
                    }
                }
                if (added == 0) {
                    // Android VpnService 未调用 addAllowedApplication 时会默认抓取全部应用，
                    // 绝不可在此静默回落，必须中止启动并提示用户重新选择。
                    abortStartWithError(gen, QingLocaleHelper.getString(this, R.string.vpn_err_allowlist_unavailable))
                    return
                }
            }
            QingPrefs.FILTER_BLACKLIST -> {
                try {
                    builder.addDisallowedApplication(packageName)
                } catch (_: Exception) {
                }
                for (pkg in filterPkgs) {
                    if (pkg == packageName) continue
                    try {
                        builder.addDisallowedApplication(pkg)
                    } catch (_: Exception) {
                    }
                }
            }
            else -> {
                try {
                    builder.addDisallowedApplication(packageName)
                } catch (_: Exception) {
                }
            }
        }

        val pfd = try {
            builder.establish()
        } catch (e: Exception) {
            Log.e(TAG, "VpnService.Builder.establish() failed", e)
            null
        }

        if (pfd == null) {
            abortStartWithError(gen, QingLocaleHelper.getString(this, R.string.vpn_err_establish_failed))
            return
        }
        if (lifecycleGen.get() != gen) {
            try {
                pfd.close()
            } catch (_: Exception) {
            }
            return
        }

        vpnInterface = pfd
        activeServiceInstance = this

        // 立即绑定活跃物理底层网络（Wi-Fi / 有线优先于蜂窝），防止系统把 VPN 路由漂移到蜂窝或悬空。
        applyUnderlyingNetworks(NetworkMonitor.orderedUnderlyingNetworks())
        NetworkMonitor.setListener { snap ->
            if (!running.get()) return@setListener
            onPhysicalNetworkChanged(snap)
        }

        QingCoreJni.nativeRegisterCallbacks(this)

        val res = QingCoreJni.nativeStartTun(
            pfd.fd,
            1500,
            mode,
            collabAddr,
            blockQuic,
            dnsCsv,
        )
        Log.i(TAG, "nativeStartTun => $res")

        val ok = try {
            JSONObject(res).optBoolean("ok", false)
        } catch (_: Exception) {
            false
        }

        if (!ok || lifecycleGen.get() != gen) {
            teardownTunOnly()
            if (lifecycleGen.get() == gen) {
                abortStartWithError(gen, QingLocaleHelper.getString(this, R.string.vpn_err_tun_failed))
            }
            return
        }

        running.set(true)
        QingPrefs.setCapturing(this, true)
        if (mode == QingPrefs.MODE_COLLABORATIVE) {
            // Qing 桌面端在首次探活完成前先置为 connecting，避免启动瞬间未连通却误显绿灯「桌面端连接正常」。
            val isQingDesktop = activeDesk == null || activeDesk.isQingDesktop
            collabState = if (isQingDesktop) "connecting" else "connected"
            collabMessage = if (isQingDesktop) QingLocaleHelper.getString(this, R.string.vpn_msg_verifying_desktop) else ""
            collabNeedsRePair = false
        } else {
            clearCollabHealthState(this, dismissNotif = true)
        }
        updateForegroundNotification()
        notifyStateChanged(this)
        startBreakpointWatcher()

        if (mode == QingPrefs.MODE_COLLABORATIVE) {
            startCollabSupervisor(initialDelayMs = 300L, allowAutoWakeup = false)
        } else {
            stopCollabSupervisor()
        }

        // 4. 轻量差异同步：仅补齐目标端缺失的应用名与 64x64 图标（双端已有持久缓存时 0 字节传输）
        if (mode == QingPrefs.MODE_COLLABORATIVE && collabApiAddr.isNotEmpty()) {
            AppSyncManager.syncTargetAsync(applicationContext, collabApiAddr, delayMs = 400L)
        } else {
            AppSyncManager.syncTargetAsync(applicationContext, "", delayMs = 400L)
        }
    }

    private fun applyUnderlyingNetworks(nets: Array<android.net.Network>?) {
        try {
            if (nets != null && nets.isNotEmpty()) {
                setUnderlyingNetworks(nets)
            } else {
                setUnderlyingNetworks(null)
            }
        } catch (e: Exception) {
            Log.w(TAG, "setUnderlyingNetworks failed: ${e.message}")
        }
    }

    private fun onPhysicalNetworkChanged(snap: NetworkMonitor.Snapshot) {
        applyUnderlyingNetworks(snap.underlying)
        val userDns = QingPrefs.getDnsServer(applicationContext)
        val dnsCsv = NetworkMonitor.activeDnsServers(userDns).joinToString(",")
        try {
            QingCoreJni.nativeUpdateNetwork(dnsCsv)
        } catch (_: Exception) {
        }
        if (QingPrefs.getMode(applicationContext) == QingPrefs.MODE_COLLABORATIVE && running.get()) {
            // Wi-Fi 恢复或切网时立刻触发一次协同探活与自动寻回，无需等待下一个定时周期。
            collabScheduler.schedule({
                if (running.get() && QingPrefs.getMode(applicationContext) == QingPrefs.MODE_COLLABORATIVE) {
                    performCollabCheck(forceWakeup = false, allowRediscover = true)
                }
            }, 350L, TimeUnit.MILLISECONDS)
        }
        notifyStateChanged(applicationContext)
    }

    private fun teardownTunOnly() {
        NetworkMonitor.setListener(null)
        val oldPfd = vpnInterface
        vpnInterface = null
        if (activeServiceInstance === this) {
            activeServiceInstance = null
        }
        try {
            QingCoreJni.nativeStopTun()
        } catch (_: Exception) {
        }
        try {
            // 停抓后切回轻回调而非置空，确保停抓态的扫码/发现/测连仍享受物理 Wi-Fi 绑定。
            QingCoreJni.nativeRegisterCallbacks(lanOnlyCallbacks)
        } catch (_: Exception) {
        }
        try {
            oldPfd?.close()
        } catch (_: Exception) {
        }
    }

    // ---- 原生后台协同健康守护（自动校正端口、自动修复监听网卡、换 IP 自动寻回） ----

    private fun startCollabSupervisor(initialDelayMs: Long, allowAutoWakeup: Boolean) {
        stopCollabSupervisor()
        scheduleNextCollabTick(initialDelayMs, allowAutoWakeup)
    }

    private fun stopCollabSupervisor() {
        collabGuardTask?.cancel(false)
        collabGuardTask = null
    }

    private fun scheduleNextCollabTick(delayMs: Long, allowAutoWakeup: Boolean = false) {
        if (!running.get() || QingPrefs.getMode(applicationContext) != QingPrefs.MODE_COLLABORATIVE) {
            return
        }
        collabGuardTask?.cancel(false)
        collabGuardTask = collabScheduler.schedule({
            val nextDelay = performCollabCheck(forceWakeup = allowAutoWakeup, allowRediscover = true)
            if (running.get() && QingPrefs.getMode(applicationContext) == QingPrefs.MODE_COLLABORATIVE) {
                scheduleNextCollabTick(nextDelay, allowAutoWakeup = false)
            }
        }, delayMs, TimeUnit.MILLISECONDS)
    }

    /**
     * 执行一轮协同链路巡检与自愈，返回下一轮巡检间隔（毫秒）：
     * - 正常态每 8s 轻检一次（极低功耗）；
     * - 异常或重连中按 3s -> 6s -> 10s 退避自检，一旦恢复立即清除告警。
     */
    private fun performCollabCheck(forceWakeup: Boolean, allowRediscover: Boolean): Long {
        if (!running.get() || QingPrefs.getMode(applicationContext) != QingPrefs.MODE_COLLABORATIVE) {
            return 8_000L
        }
        if (!collabCheckBusy.compareAndSet(false, true)) {
            return 3_000L
        }
        try {
            val ctx = applicationContext
            val statusJson = try {
                JSONObject(QingCoreJni.nativeGetStatus())
            } catch (_: Exception) {
                JSONObject()
            }
            val consecFailures = statusJson.optLong("collabConsecFailures", 0L)
            val tunLastErr = statusJson.optString("collabLastError", "").trim()

            val active = QingPrefs.getActiveDesktop(ctx)
            val proxyAddr = QingPrefs.getCollabAddr(ctx).trim()
            if (active != null && !active.isQingDesktop) {
                if (consecFailures >= 3) {
                    val detail = if (tunLastErr.isNotEmpty()) "（$tunLastErr）" else ""
                    updateCollabAlert(
                        state = "unreachable",
                        title = QingLocaleHelper.getString(ctx, R.string.vpn_alert_ext_proxy_title),
                        message = QingLocaleHelper.getString(ctx, R.string.vpn_alert_ext_proxy_msg, proxyAddr, consecFailures, detail),
                        needsRePair = false,
                        postNotif = true,
                    )
                    return 6_000L
                }
                markCollabHealthy(ctx)
                return 10_000L
            }

            val ctrlAddr = QingPrefs.getCollabApiAddr(ctx).trim()
                .ifBlank { CollabControlClient.replacePort(proxyAddr, 9001) }
            val token = QingPrefs.getCollabToken(ctx).trim()

            if (ctrlAddr.isEmpty()) {
                updateCollabAlert(
                    state = "unreachable",
                    title = QingLocaleHelper.getString(ctx, R.string.vpn_alert_no_target_title),
                    message = QingLocaleHelper.getString(ctx, R.string.vpn_alert_no_target_msg),
                    needsRePair = false,
                    postNotif = true,
                )
                return 10_000L
            }

            if (forceWakeup) {
                val wake = CollabControlClient.requestDesktopStartCaptureWithRediscover(ctx, ctrlAddr, token)
                if (wake.ok) {
                    applyRecoveredDesktopTarget(
                        ctx = ctx,
                        newProxyAddr = wake.newProxyAddr.ifBlank {
                            if (wake.proxyPort > 0) {
                                CollabControlClient.replacePort(
                                    wake.newControlAddr.ifBlank { ctrlAddr },
                                    wake.proxyPort,
                                )
                            } else {
                                QingPrefs.getCollabAddr(ctx)
                            }
                        },
                        newControlAddr = wake.newControlAddr.ifBlank { ctrlAddr },
                        instanceId = wake.instanceId,
                    )
                    return 8_000L
                }
                if (wake.needsRePair || wake.statusCode == 401) {
                    updateCollabAlert(
                        state = "token_invalid",
                        title = QingLocaleHelper.getString(ctx, R.string.vpn_alert_reauth_title),
                        message = wake.error.ifEmpty { QingLocaleHelper.getString(ctx, R.string.vpn_alert_reauth_msg) },
                        needsRePair = true,
                        postNotif = true,
                    )
                    return 10_000L
                }
            }

            // 1. 探测当前已记录的桌面端控制地址
            val pingObj = try {
                JSONObject(QingCoreJni.nativePingDesktop(ctrlAddr))
            } catch (_: Exception) {
                JSONObject()
            }

            if (pingObj.optBoolean("ok", false)) {
                collabFailStreak = 0
                val info = pingObj.optJSONObject("info") ?: JSONObject()
                val deskCapturing = info.optBoolean("capturing", false)
                val deskProxyPort = info.optInt("proxyPort", 0)
                val deskInstanceId = info.optString("instanceId", "").trim()
                val deskName = info.optString("name", "").trim()
                val deskSha = info.optString("caSha256", "").trim()
                val deskHashFile = info.optString("caHashFile", "").trim()

                if (deskProxyPort > 0) {
                    val expectedProxy = CollabControlClient.replacePort(ctrlAddr, deskProxyPort)
                    if (expectedProxy.isNotEmpty() && expectedProxy != QingPrefs.getCollabAddr(ctx)) {
                        QingPrefs.updateActiveDesktopEndpoints(
                            ctx = ctx,
                            proxyAddr = expectedProxy,
                            controlAddr = ctrlAddr,
                            defaultName = deskName,
                            caSha256 = deskSha,
                            caHashFile = deskHashFile,
                        )
                        refreshRuntimeTargetCache(ctx)
                        QingCoreJni.nativeUpdateMode(QingPrefs.MODE_COLLABORATIVE, expectedProxy)
                        updateForegroundNotification()
                    }
                }

                // 若桌面端在线但未抓包：区分「桌面端刚重启」vs「用户在电脑上手动关了抓包」
                if (!deskCapturing) {
                    val desktopRestarted = lastDesktopInstanceId.isNotEmpty() &&
                        deskInstanceId.isNotEmpty() &&
                        lastDesktopInstanceId != deskInstanceId
                    if (desktopRestarted || !lastDesktopCapturingSeen) {
                        val wake = CollabControlClient.requestDesktopStartCapture(ctrlAddr, token)
                        if (wake.ok) {
                            val nextProxy = if (wake.proxyPort > 0) {
                                CollabControlClient.replacePort(ctrlAddr, wake.proxyPort)
                            } else {
                                QingPrefs.getCollabAddr(ctx)
                            }
                            applyRecoveredDesktopTarget(ctx, nextProxy, ctrlAddr, wake.instanceId.ifEmpty { deskInstanceId })
                            return 8_000L
                        }
                        if (wake.needsRePair || wake.statusCode == 401) {
                            updateCollabAlert(
                                state = "token_invalid",
                                title = QingLocaleHelper.getString(ctx, R.string.vpn_alert_reauth_title),
                                message = wake.error.ifEmpty { QingLocaleHelper.getString(ctx, R.string.vpn_alert_reauth_desktop_msg) },
                                needsRePair = true,
                                postNotif = true,
                            )
                            return 10_000L
                        }
                    }
                    if (deskInstanceId.isNotEmpty()) {
                        lastDesktopInstanceId = deskInstanceId
                    }
                    lastDesktopCapturingSeen = false
                    updateCollabAlert(
                        state = "desktop_stopped",
                        title = QingLocaleHelper.getString(ctx, R.string.vpn_alert_desktop_stopped_title),
                        message = QingLocaleHelper.getString(ctx, R.string.vpn_alert_desktop_stopped_msg),
                        needsRePair = false,
                        postNotif = true,
                    )
                    return 6_000L
                }

                // 桌面端处于抓包中，但代理数据口连续转发失败 >= 3 次：多为桌面监听绑在了回环或旧网卡，自动发一次 start-capture 修正为全网卡！
                if (consecFailures >= 3) {
                    val repair = CollabControlClient.requestDesktopStartCapture(ctrlAddr, token)
                    if (repair.ok) {
                        val nextProxy = if (repair.proxyPort > 0) {
                            CollabControlClient.replacePort(ctrlAddr, repair.proxyPort)
                        } else {
                            QingPrefs.getCollabAddr(ctx)
                        }
                        applyRecoveredDesktopTarget(ctx, nextProxy, ctrlAddr, repair.instanceId.ifEmpty { deskInstanceId })
                        return 5_000L
                    }
                    if (repair.needsRePair || repair.statusCode == 401) {
                        updateCollabAlert(
                            state = "token_invalid",
                            title = QingLocaleHelper.getString(ctx, R.string.vpn_alert_reauth_title),
                            message = repair.error.ifEmpty { QingLocaleHelper.getString(ctx, R.string.vpn_alert_reauth_desktop_msg) },
                            needsRePair = true,
                            postNotif = true,
                        )
                        return 10_000L
                    }
                    val detail = if (tunLastErr.isNotEmpty()) "（$tunLastErr）" else ""
                    updateCollabAlert(
                        state = "unreachable",
                        title = QingLocaleHelper.getString(ctx, R.string.vpn_alert_forward_err_title),
                        message = QingLocaleHelper.getString(ctx, R.string.vpn_alert_forward_err_msg, consecFailures, detail),
                        needsRePair = false,
                        postNotif = true,
                    )
                    return 5_000L
                }

                if (deskInstanceId.isNotEmpty()) {
                    lastDesktopInstanceId = deskInstanceId
                }
                lastDesktopCapturingSeen = true
                markCollabHealthy(ctx)
                return 8_000L
            }

            // 2. 旧控制地址 ping 失败：判断是否无局域网或桌面端换了 IP
            collabFailStreak++
            if (!NetworkMonitor.hasLanTransport()) {
                updateCollabAlert(
                    state = "reconnecting",
                    title = QingLocaleHelper.getString(ctx, R.string.vpn_alert_wait_lan_title),
                    message = QingLocaleHelper.getString(ctx, R.string.vpn_alert_wait_lan_msg),
                    needsRePair = false,
                    postNotif = collabFailStreak >= 2,
                )
                return 6_000L
            }

            if (allowRediscover && (collabFailStreak == 1 || collabFailStreak % 2 == 1)) {
                val found = CollabControlClient.tryRediscoverActiveDesktop(
                    ctx = ctx,
                    expectedSha256 = active?.caSha256.orEmpty(),
                    expectedName = active?.defaultName.orEmpty(),
                    currentControlAddr = ctrlAddr,
                    timeoutMs = 1200,
                )
                if (found != null) {
                    var targetProxy = found.proxyAddr
                    var instId = ""
                    if (!found.capturing) {
                        val wake = CollabControlClient.requestDesktopStartCapture(found.controlAddr, token)
                        if (wake.ok) {
                            if (wake.proxyPort > 0) {
                                targetProxy = CollabControlClient.replacePort(found.controlAddr, wake.proxyPort)
                            }
                            instId = wake.instanceId
                        }
                    }
                    QingPrefs.updateActiveDesktopEndpoints(
                        ctx = ctx,
                        proxyAddr = targetProxy,
                        controlAddr = found.controlAddr,
                        defaultName = found.name,
                        caSha256 = found.caSha256,
                        caHashFile = found.caHashFile,
                    )
                    applyRecoveredDesktopTarget(ctx, targetProxy, found.controlAddr, instId)
                    return 8_000L
                }
            }

            val pingErr = pingObj.optString("error", "").trim()
            val detail = tunLastErr.ifEmpty {
                pingErr.ifEmpty { QingLocaleHelper.getString(ctx, R.string.collab_err_check_lan_hint) }
            }
            if (collabFailStreak >= 2 || consecFailures >= 2) {
                updateCollabAlert(
                    state = "unreachable",
                    title = QingLocaleHelper.getString(ctx, R.string.vpn_alert_disconnected_title),
                    message = QingLocaleHelper.getString(ctx, R.string.vpn_alert_disconnected_msg, ctrlAddr, detail),
                    needsRePair = false,
                    postNotif = true,
                )
            } else {
                collabState = "reconnecting"
                collabMessage = QingLocaleHelper.getString(ctx, R.string.vpn_msg_reconnecting_flap)
                collabNeedsRePair = false
                notifyStateChanged(ctx)
            }
            return when {
                collabFailStreak <= 2 -> 3_000L
                collabFailStreak <= 5 -> 6_000L
                else -> 10_000L
            }
        } catch (e: Exception) {
            Log.w(TAG, "performCollabCheck error: ${e.message}")
            return 5_000L
        } finally {
            collabCheckBusy.set(false)
        }
    }

    private fun applyRecoveredDesktopTarget(
        ctx: Context,
        newProxyAddr: String,
        newControlAddr: String,
        instanceId: String,
    ) {
        refreshRuntimeTargetCache(ctx)
        val effectiveProxy = newProxyAddr.ifBlank { QingPrefs.getCollabAddr(ctx) }
        if (effectiveProxy.isNotEmpty()) {
            QingCoreJni.nativeUpdateMode(QingPrefs.MODE_COLLABORATIVE, effectiveProxy)
        }
        if (instanceId.isNotEmpty()) {
            lastDesktopInstanceId = instanceId
        }
        lastDesktopCapturingSeen = true
        collabFailStreak = 0
        markCollabHealthy(ctx)
        updateForegroundNotification()
        if (newControlAddr.isNotBlank()) {
            AppSyncManager.syncTargetAsync(ctx, newControlAddr, delayMs = 300L)
        }
    }

    private fun markCollabHealthy(ctx: Context) {
        val changed = collabState != "connected" || collabMessage.isNotEmpty() || collabNeedsRePair
        collabState = "connected"
        collabMessage = ""
        collabNeedsRePair = false
        if (lastNotifKey.isNotEmpty()) {
            lastNotifKey = ""
            clearCollabAlertNotification(ctx)
        }
        if (changed) {
            updateForegroundNotification()
            notifyStateChanged(ctx)
        }
    }

    private fun updateCollabAlert(
        state: String,
        title: String,
        message: String,
        needsRePair: Boolean,
        postNotif: Boolean,
    ) {
        val ctx = applicationContext
        val changed = collabState != state || collabMessage != message || collabNeedsRePair != needsRePair
        collabState = state
        collabMessage = message
        collabNeedsRePair = needsRePair
        if (postNotif) {
            val key = "$state|$message"
            if (lastNotifKey != key) {
                lastNotifKey = key
                showCollabAlertNotification(ctx, title, message, needsRePair)
            }
        }
        if (changed) {
            updateForegroundNotification()
            notifyStateChanged(ctx)
        }
    }

    // ---- M3：后台断点监控 + 高优可操作通知 + 悬浮窗联动 ----

    private fun startBreakpointWatcher() {
        stopBreakpointWatcher()
        bpPollTask = bpScheduler.scheduleWithFixedDelay({
            if (!running.get()) return@scheduleWithFixedDelay
            if (QingPrefs.getMode(this) == QingPrefs.MODE_COLLABORATIVE) return@scheduleWithFixedDelay
            pollPendingBreakpoints()
        }, 1200, 1200, TimeUnit.MILLISECONDS)
    }

    private fun stopBreakpointWatcher() {
        bpPollTask?.cancel(false)
        bpPollTask = null
        clearAllBreakpointNotifications()
    }

    private fun pollPendingBreakpoints() {
        try {
            val snap = buildStateSnapshot(applicationContext)
            val apiAddr = (snap["apiAddr"] as? String).orEmpty().ifEmpty { "127.0.0.1:19001" }
            val conn = (URL("http://$apiAddr/api/breakpoints/pending").openConnection(java.net.Proxy.NO_PROXY) as HttpURLConnection).apply {
                connectTimeout = 1000
                readTimeout = 1000
            }
            val txt = try {
                if (conn.responseCode != 200) return
                conn.inputStream.bufferedReader().readText()
            } finally {
                conn.disconnect()
            }
            val j = JSONObject(txt)
            val arr = j.optJSONArray("pending")
            val activeIds = HashSet<String>()
            val count = arr?.length() ?: 0

            val prevCount = pendingBpCount.getAndSet(count)
            QingOverlayService.notifyBreakpointCount(count)

            if (arr != null) {
                for (i in 0 until arr.length()) {
                    val item = arr.optJSONObject(i) ?: continue
                    val id = item.optString("id", "")
                    if (id.isEmpty()) continue
                    activeIds.add(id)
                    if (!notifiedBpMap.containsKey(id)) {
                        val nid = BP_NOTIF_BASE + (bpNotifSeq.incrementAndGet() % 500)
                        notifiedBpMap[id] = nid
                        postBreakpointNotification(
                            notifId = nid,
                            bpId = id,
                            phase = item.optString("phase", "request"),
                            method = item.optString("method", "HTTP"),
                            url = item.optString("url", ""),
                            ruleName = item.optString("ruleName", ""),
                        )
                    }
                }
            }

            // 撤掉已放行/超时的断点通知
            val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
            val iter = notifiedBpMap.entries.iterator()
            while (iter.hasNext()) {
                val e = iter.next()
                if (!activeIds.contains(e.key)) {
                    nm.cancel(e.value)
                    iter.remove()
                }
            }

            if (prevCount != count) {
                notifyStateChanged(this)
            }
        } catch (_: Exception) {
        }
    }

    private fun postBreakpointNotification(
        notifId: Int,
        bpId: String,
        phase: String,
        method: String,
        url: String,
        ruleName: String,
    ) {
        val phaseLabel = QingLocaleHelper.getString(this, if (phase == "response") R.string.vpn_bp_phase_resp else R.string.vpn_bp_phase_req)
        val title = QingLocaleHelper.getString(this, R.string.vpn_bp_title_fmt, phaseLabel, if (ruleName.isNotEmpty()) " ($ruleName)" else "")
        val content = "$method $url"

        val openIntent = Intent(this, MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_NEW_TASK)
            .putExtra(MainActivity.EXTRA_OPEN_ROUTE, "breakpoint")
        val openPi = PendingIntent.getActivity(
            this, notifId, openIntent, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val resumeIntent = Intent(this, BreakpointActionReceiver::class.java).apply {
            action = BreakpointActionReceiver.ACTION_RESUME
            putExtra(BreakpointActionReceiver.EXTRA_BP_ID, bpId)
            putExtra(BreakpointActionReceiver.EXTRA_NOTIF_ID, notifId)
        }
        val resumePi = PendingIntent.getBroadcast(
            this, notifId * 2 + 1, resumeIntent, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val abortIntent = Intent(this, BreakpointActionReceiver::class.java).apply {
            action = BreakpointActionReceiver.ACTION_ABORT
            putExtra(BreakpointActionReceiver.EXTRA_BP_ID, bpId)
            putExtra(BreakpointActionReceiver.EXTRA_NOTIF_ID, notifId)
        }
        val abortPi = PendingIntent.getBroadcast(
            this, notifId * 2 + 2, abortIntent, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Notification.Builder(this, BP_CHANNEL_ID)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(this).setPriority(Notification.PRIORITY_HIGH)
        }

        val notif = builder
            .setSmallIcon(R.drawable.ic_qs_qing)
            .setContentTitle(title)
            .setContentText(content)
            .setStyle(Notification.BigTextStyle().bigText(QingLocaleHelper.getString(this, R.string.vpn_bp_big_text, content)))
            .setAutoCancel(true)
            .setContentIntent(openPi)
            .addAction(Notification.Action.Builder(null, QingLocaleHelper.getString(this, R.string.vpn_bp_action_resume), resumePi).build())
            .addAction(Notification.Action.Builder(null, QingLocaleHelper.getString(this, R.string.vpn_bp_action_abort), abortPi).build())
            .build()

        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        nm.notify(notifId, notif)
    }

    private fun clearAllBreakpointNotifications() {
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        for (nid in notifiedBpMap.values) {
            nm.cancel(nid)
        }
        notifiedBpMap.clear()
        pendingBpCount.set(0)
        QingOverlayService.notifyBreakpointCount(0)
    }

    // ---- QingVpnCallbacks (JNI 回调) ----

    override fun protectFd(fd: Int): Boolean {
        return try {
            protect(fd)
        } catch (_: Exception) {
            false
        }
    }

    override fun protectLanFd(fd: Int): Boolean {
        // 先调用 VpnService.protect 豁免 VPN 路由，再将内核 socket 绑定到物理 Wi-Fi/有线网卡，
        // 避免手机双网并发（Wi-Fi + 蜂窝）时局域网桌面端连接被路由至蜂窝接口导致超时断开。
        val protected = protectFd(fd)
        val bound = NetworkMonitor.bindFdToLanNetwork(fd)
        return protected || bound
    }

    override fun encryptSecret(plain: String): String = safeEncryptSecret(plain)

    override fun decryptSecret(cipher: String): String = safeDecryptSecret(cipher)

    override fun controlCapture(action: String): String = handleRemoteCaptureControl(applicationContext, action)

    override fun queryPackage(proto: Int, srcIp: String, srcPort: Int, dstIp: String, dstPort: Int): String {
        return try {
            val uid = resolveUid(proto, srcIp, srcPort, dstIp, dstPort)
            if (uid <= 0) return ""
            val pkg = uidPkgCache[uid] ?: resolvePackageForUid(uid).also { resolved ->
                if (resolved.isNotEmpty()) {
                    uidPkgCache[uid] = resolved
                }
            }
            if (pkg.isNotEmpty()) {
                // O(1) 热路径检查：若该包名尚未同步到当前活跃目标端，自动 350ms 防抖单条补推
                AppSyncManager.onPackageObserved(applicationContext, pkg)
            }
            pkg
        } catch (_: Exception) {
            ""
        }
    }

    private fun resolvePackageForUid(uid: Int): String {
        if (uid == 1000) return "android"
        val pkgs = packageManager.getPackagesForUid(uid) ?: return ""
        if (pkgs.isEmpty()) return ""
        if (pkgs.size == 1) return pkgs[0]
        // 共享 UID 多包场景优先选有桌面入口的主应用，否则选首个非空包名
        for (p in pkgs) {
            try {
                if (packageManager.getLaunchIntentForPackage(p) != null) return p
            } catch (_: Exception) {
            }
        }
        return pkgs[0]
    }

    private fun resolveUid(proto: Int, srcIp: String, srcPort: Int, dstIp: String, dstPort: Int): Int {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            return try {
                val osProto = if (proto == 17) OsConstants.IPPROTO_UDP else OsConstants.IPPROTO_TCP
                val local = InetSocketAddress(InetAddress.getByName(srcIp), srcPort)
                val remote = InetSocketAddress(InetAddress.getByName(dstIp), dstPort)
                connectivityManager.getConnectionOwnerUid(osProto, local, remote)
            } catch (_: Exception) {
                -1
            }
        }
        return lookupUidFromProcNet(proto, srcPort)
    }

    private fun lookupUidFromProcNet(proto: Int, localPort: Int): Int {
        val portHex = "%04X".format(localPort)
        val files = if (proto == 17) {
            listOf("/proc/net/udp", "/proc/net/udp6")
        } else {
            listOf("/proc/net/tcp", "/proc/net/tcp6")
        }
        for (path in files) {
            try {
                val lines = File(path).readLines()
                for (i in 1 until lines.size) {
                    val cols = lines[i].trim().split(Regex("\\s+"))
                    if (cols.size < 8) continue
                    val localAddr = cols[1]
                    if (localAddr.endsWith(":$portHex", ignoreCase = true)) {
                        return cols[7].toIntOrNull() ?: -1
                    }
                }
            } catch (_: Exception) {
            }
        }
        return -1
    }

    // ---- 前台通知 & 断点高优通道 ----

    private fun createNotificationChannels() {
        ensureNotificationChannels(this)
    }

    private fun buildNotification(): Notification {
        val mode = QingPrefs.getMode(this)
        val displayName = QingPrefs.getActiveDesktopDisplayName(this)
        val collabAddr = QingPrefs.getCollabAddr(this)
        val netLabel = NetworkMonitor.activeNetworkLabel()
        val title = if (mode == QingPrefs.MODE_COLLABORATIVE) {
            when (collabState) {
                "connecting" -> QingLocaleHelper.getString(this, R.string.vpn_title_connecting)
                "reconnecting" -> QingLocaleHelper.getString(this, R.string.vpn_title_reconnecting)
                "desktop_stopped" -> QingLocaleHelper.getString(this, R.string.vpn_title_desktop_stopped)
                "unreachable", "token_invalid" -> QingLocaleHelper.getString(this, R.string.vpn_title_collab_error)
                else -> QingLocaleHelper.getString(this, R.string.vpn_title_collab_running)
            }
        } else {
            QingLocaleHelper.getString(this, R.string.vpn_title_standalone_running)
        }
        val text = if (mode == QingPrefs.MODE_COLLABORATIVE) {
            val targetLabel = if (displayName.isNotBlank() && displayName != collabAddr) {
                "$displayName ($collabAddr)"
            } else {
                collabAddr
            }
            QingLocaleHelper.getString(this, R.string.vpn_text_collab, netLabel, targetLabel)
        } else {
            QingLocaleHelper.getString(this, R.string.vpn_text_standalone, netLabel)
        }

        val openIntent = Intent(this, MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_NEW_TASK)
        val openPi = PendingIntent.getActivity(
            this, 0, openIntent, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val stopIntent = Intent(this, QingVpnService::class.java).setAction(ACTION_STOP)
        val stopPi = PendingIntent.getService(
            this, 1, stopIntent, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Notification.Builder(this, CHANNEL_ID)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(this)
        }

        builder
            .setSmallIcon(R.drawable.ic_qs_qing)
            .setContentTitle(title)
            .setContentText(text)
            .setOngoing(true)
            .setContentIntent(openPi)
            .addAction(
                Notification.Action.Builder(
                    null,
                    QingLocaleHelper.getString(this, R.string.vpn_action_stop),
                    stopPi,
                ).build()
            )
        if (mode == QingPrefs.MODE_COLLABORATIVE &&
            collabState != "connected" &&
            collabState != "connecting" &&
            collabState.isNotEmpty()
        ) {
            val reconnIntent = Intent(this, CollabActionReceiver::class.java)
                .setAction(CollabActionReceiver.ACTION_RECONNECT)
            val reconnPi = PendingIntent.getBroadcast(
                this, 2, reconnIntent, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            )
            builder.addAction(
                Notification.Action.Builder(
                    null,
                    QingLocaleHelper.getString(this, R.string.vpn_action_reconnect),
                    reconnPi,
                ).build()
            )
        }
        return builder.build()
    }

    private fun updateForegroundNotification() {
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        nm.notify(NOTIF_ID, buildNotification())
    }

    private fun startForegroundSafe(notif: Notification) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(NOTIF_ID, notif, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        } else {
            startForeground(NOTIF_ID, notif)
        }
    }
}
