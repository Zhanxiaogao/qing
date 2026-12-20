package com.qing.proxy

import android.Manifest
import android.app.Activity
import android.app.StatusBarManager
import android.content.ClipData
import android.content.ComponentName
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.drawable.Icon
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.os.Handler
import android.os.Looper
import android.os.PowerManager
import android.os.storage.StorageManager
import android.provider.DocumentsContract
import android.provider.MediaStore
import android.provider.OpenableColumns
import android.provider.Settings
import android.util.Base64
import androidx.core.content.FileProvider
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.EventChannel
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.net.HttpURLConnection
import java.net.InetSocketAddress
import java.net.Proxy
import java.net.URI
import java.net.URL
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

class MainActivity : FlutterActivity() {

    companion object {
        private const val METHOD_CHANNEL = "com.qing.proxy/native"
        private const val EVENT_CHANNEL = "com.qing.proxy/events"
        private const val REQ_VPN_CONSENT = 4001
        private const val REQ_POST_NOTIF = 4002
        private const val REQ_PICK_FILE = 4003
        private const val REQ_PICK_BINARY_FILE = 4004
        private const val REQ_BATTERY_OPT = 4005
        private const val REQ_NOTIF_SETTINGS = 4006
        private const val REQ_PICK_FOLDER = 4007
        private const val REQ_ALL_FILES_ACCESS = 4008
        private const val REQ_LEGACY_STORAGE = 4009

        const val EXTRA_OPEN_ROUTE = "open_route"
        private const val LATEST_RELEASE_API_URL = "https://api.github.com/repos/qover12/qing/releases/latest"
        private const val UPDATE_CHECK_TIMEOUT_MS = 10_000
        private const val UPDATE_CHECK_MAX_BYTES = 2 * 1024 * 1024
        private val ALLOWED_NOTICE_FILES = setOf("LICENSE", "THIRD_PARTY_NOTICES.md")
    }

    @Volatile
    private var cachedAppIconPngBase64: String? = null

    private val mainHandler = Handler(Looper.getMainLooper())
    private val bgExec = Executors.newCachedThreadPool()
    private var eventSink: EventChannel.EventSink? = null
    private var pendingStartResult: MethodChannel.Result? = null
    private var pendingPickFileResult: MethodChannel.Result? = null
    private var pendingPickBinaryResult: MethodChannel.Result? = null
    private var pendingPickFolderResult: MethodChannel.Result? = null
    private var pendingAllFilesResult: MethodChannel.Result? = null
    private var pendingLegacyStorageResult: MethodChannel.Result? = null
    @Volatile
    private var pendingRoute: String = ""

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        NetworkMonitor.start(applicationContext)
        if (!QingVpnService.running.get()) {
            QingPrefs.setCapturing(applicationContext, false)
        }
        QingTileService.requestRefresh(applicationContext)
        captureRouteFromIntent(intent)
        requestNotificationPermissionIfNeeded()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        captureRouteFromIntent(intent)
    }

    override fun onResume() {
        super.onResume()
        pushStateSnapshotAsync()
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        if (QingPrefs.getAppLocale(applicationContext) == "system") {
            QingTileService.requestRefresh(applicationContext)
            QingOverlayService.refreshLocale(applicationContext)
            QingVpnService.refreshLocale(applicationContext)
            pushStateSnapshotAsync()
        }
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) {
            // 系统权限/电池优化对话框关闭时不一定完整触发 onResume，且部分 ROM 异步落盘有百毫秒延迟。
            pushStateSnapshotAsync()
            mainHandler.postDelayed({ pushStateSnapshotAsync() }, 400L)
        }
    }

    private fun pushStateSnapshotAsync() {
        if (eventSink == null) return
        bgExec.execute {
            val snap = QingVpnService.buildStateSnapshot(applicationContext)
            mainHandler.post { eventSink?.success(snap) }
        }
    }

    private fun captureRouteFromIntent(intent: Intent?) {
        val r = intent?.getStringExtra(EXTRA_OPEN_ROUTE).orEmpty()
        if (r.isNotEmpty()) {
            pendingRoute = r
            bgExec.execute {
                val snap = QingVpnService.buildStateSnapshot(applicationContext, r)
                mainHandler.post { eventSink?.success(snap) }
            }
        }
    }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)

        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, METHOD_CHANNEL)
            .setMethodCallHandler { call, result ->
                handleMethod(call, result)
            }

        EventChannel(flutterEngine.dartExecutor.binaryMessenger, EVENT_CHANNEL)
            .setStreamHandler(object : EventChannel.StreamHandler {
                override fun onListen(arguments: Any?, events: EventChannel.EventSink?) {
                    eventSink = events
                    QingVpnService.setStateListener { snapshot ->
                        mainHandler.post {
                            eventSink?.success(snapshot)
                        }
                    }
                    NetworkMonitor.setIdleListener {
                        pushStateSnapshotAsync()
                    }
                    bgExec.execute {
                        val snap = QingVpnService.buildStateSnapshot(applicationContext)
                        mainHandler.post { eventSink?.success(snap) }
                    }
                }

                override fun onCancel(arguments: Any?) {
                    eventSink = null
                    QingVpnService.setStateListener(null)
                    NetworkMonitor.setIdleListener(null)
                }
            })
    }

    private fun handleMethod(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "ensureCoreStarted" -> bgExec.execute {
                try {
                    QingVpnService.ensureCoreStarted(applicationContext)
                    val snap = QingVpnService.buildStateSnapshot(applicationContext)
                    mainHandler.post { result.success(snap) }
                } catch (e: Exception) {
                    mainHandler.post { result.error("CORE_ERR", e.message, null) }
                }
            }

            "getStatus" -> bgExec.execute {
                val snap = QingVpnService.buildStateSnapshot(applicationContext)
                mainHandler.post { result.success(snap) }
            }

            "getPrefs" -> {
                result.success(QingPrefs.toMap(applicationContext))
            }

            "setMcpLan" -> bgExec.execute {
                val args = call.arguments as? Map<*, *> ?: emptyMap<String, Any>()
                val enabled = args["enabled"] as? Boolean ?: false
                val port = (args["port"] as? Number)?.toInt() ?: QingPrefs.getMcpLanPort(applicationContext)
                val autoToken = (args["autoEnableToken"] as? Boolean) ?: true
                try {
                    QingVpnService.ensureCoreStarted(applicationContext)
                    val raw = QingCoreJni.nativeSetMCPLan(enabled, port, autoToken)
                    val obj = try { org.json.JSONObject(raw) } catch (_: Exception) { org.json.JSONObject() }
                    if (obj.optBoolean("ok", false)) {
                        QingPrefs.setMcpLanEnabled(applicationContext, enabled)
                        QingPrefs.setMcpLanPort(applicationContext, port)
                    }
                    val snap = QingVpnService.buildStateSnapshot(applicationContext)
                    mainHandler.post {
                        result.success(mapOf("raw" to raw, "status" to snap))
                    }
                } catch (e: Exception) {
                    mainHandler.post { result.error("MCP_LAN_ERR", e.message, null) }
                }
            }

            "savePrefs" -> {
                val args = call.arguments as? Map<*, *> ?: emptyMap<String, Any>()
                (args["mode"] as? String)?.let { QingPrefs.setMode(this, it) }
                (args["collabAddr"] as? String)?.let { QingPrefs.setCollabAddr(this, it) }
                (args["collabApiAddr"] as? String)?.let { QingPrefs.setCollabApiAddr(this, it) }
                (args["collabToken"] as? String)?.let { QingPrefs.setCollabToken(this, it) }
                (args["collabName"] as? String)?.let { QingPrefs.setCollabName(this, it) }
                (args["filterMode"] as? String)?.let { QingPrefs.setFilterMode(this, it) }
                (args["filterPackages"] as? List<*>)?.let { list ->
                    QingPrefs.setFilterPackages(this, list.filterIsInstance<String>())
                }
                (args["blockQuic"] as? Boolean)?.let { QingPrefs.setBlockQuic(this, it) }
                (args["dnsServer"] as? String)?.let { QingPrefs.setDnsServer(this, it) }
                (args["mcpLanEnabled"] as? Boolean)?.let { QingPrefs.setMcpLanEnabled(this, it) }
                (args["mcpLanPort"] as? Number)?.let { QingPrefs.setMcpLanPort(this, it.toInt()) }
                (args["upstreamProxy"] as? String)?.let { u ->
                    QingPrefs.setUpstreamProxy(this, u)
                    bgExec.execute {
                        try {
                            QingCoreJni.nativeSetUpstreamProxy(u)
                        } catch (_: Exception) {
                        }
                    }
                }
                if (QingVpnService.running.get()) {
                    QingVpnService.reloadMode(this)
                } else {
                    QingVpnService.refreshRuntimeTargetCache(this)
                    QingTileService.requestRefresh(this)
                }
                result.success(QingPrefs.toMap(applicationContext))
            }

            "upsertDesktop" -> {
                val args = call.arguments as? Map<*, *> ?: emptyMap<String, Any>()
                val proxyAddr = (args["proxyAddr"] as? String).orEmpty()
                val controlAddr = (args["controlAddr"] as? String).orEmpty()
                val token = (args["token"] as? String).orEmpty()
                val defaultName = (args["defaultName"] as? String).orEmpty()
                val customName = args["customName"] as? String
                val caSha256 = (args["caSha256"] as? String).orEmpty()
                val caHashFile = (args["caHashFile"] as? String).orEmpty()
                val id = args["id"] as? String
                val setActive = (args["setActive"] as? Boolean) ?: true
                val switchMode = (args["switchMode"] as? Boolean) ?: true
                val kind = (args["kind"] as? String) ?: QingPrefs.KIND_QING

                val saved = QingPrefs.upsertDesktop(
                    ctx = this,
                    proxyAddr = proxyAddr,
                    controlAddr = controlAddr,
                    token = token,
                    defaultName = defaultName,
                    caSha256 = caSha256,
                    caHashFile = caHashFile,
                    customName = customName,
                    id = id,
                    setActive = setActive,
                    kind = kind,
                )
                if (switchMode) {
                    QingPrefs.setMode(this, QingPrefs.MODE_COLLABORATIVE)
                }
                if (QingVpnService.running.get()) {
                    QingVpnService.reloadMode(this)
                } else {
                    QingVpnService.refreshRuntimeTargetCache(this)
                    QingTileService.requestRefresh(this)
                    QingVpnService.notifyStateChanged(this)
                }
                result.success(
                    mapOf(
                        "ok" to true,
                        "desktop" to saved.toMap(),
                        "prefs" to QingPrefs.toMap(applicationContext),
                    )
                )
            }

            "selectDesktop" -> {
                val id = call.argument<String>("id").orEmpty()
                val switchMode = call.argument<Boolean>("switchMode") ?: true
                val selected = QingPrefs.selectDesktop(this, id)
                if (selected == null) {
                    result.success(mapOf("ok" to false, "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_desktop_not_found)))
                } else {
                    if (switchMode) {
                        QingPrefs.setMode(this, QingPrefs.MODE_COLLABORATIVE)
                    }
                    if (QingVpnService.running.get()) {
                        QingVpnService.reloadMode(this)
                    } else {
                        QingVpnService.refreshRuntimeTargetCache(this)
                        QingTileService.requestRefresh(this)
                        QingVpnService.notifyStateChanged(this)
                    }
                    result.success(
                        mapOf(
                            "ok" to true,
                            "desktop" to selected.toMap(),
                            "prefs" to QingPrefs.toMap(applicationContext),
                        )
                    )
                }
            }

            "renameDesktop" -> {
                val id = call.argument<String>("id").orEmpty()
                val customName = call.argument<String>("customName").orEmpty()
                val updated = QingPrefs.renameDesktop(this, id, customName)
                if (updated == null) {
                    result.success(mapOf("ok" to false, "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_desktop_not_found)))
                } else {
                    QingTileService.requestRefresh(this)
                    QingVpnService.notifyStateChanged(this)
                    result.success(
                        mapOf(
                            "ok" to true,
                            "desktop" to updated.toMap(),
                            "prefs" to QingPrefs.toMap(applicationContext),
                        )
                    )
                }
            }

            "deleteDesktop" -> {
                val id = call.argument<String>("id").orEmpty()
                val ok = QingPrefs.deleteDesktop(this, id)
                if (QingVpnService.running.get()) {
                    QingVpnService.reloadMode(this)
                } else {
                    QingVpnService.refreshRuntimeTargetCache(this)
                    QingTileService.requestRefresh(this)
                    QingVpnService.notifyStateChanged(this)
                }
                result.success(
                    mapOf(
                        "ok" to ok,
                        "prefs" to QingPrefs.toMap(applicationContext),
                    )
                )
            }

            "startCapture" -> {
                val prepare = VpnService.prepare(this)
                if (prepare == null) {
                    QingVpnService.startService(this)
                    result.success(mapOf("ok" to true, "started" to true))
                } else {
                    pendingStartResult = result
                    @Suppress("DEPRECATION")
                    startActivityForResult(prepare, REQ_VPN_CONSENT)
                }
            }

            "stopCapture" -> {
                QingVpnService.stopService(this)
                result.success(mapOf("ok" to true, "started" to false))
            }

            "listInstalledApps" -> {
                val includeSystem = call.argument<Boolean>("includeSystem") ?: false
                bgExec.execute {
                    val apps = AppScanner.listInstalledApps(applicationContext, includeSystem)
                    mainHandler.post { result.success(apps) }
                }
            }

            "getAppIcon" -> {
                val pkg = call.argument<String>("pkg") ?: ""
                bgExec.execute {
                    val b64 = if (pkg.isNotEmpty()) AppScanner.getAppIconBase64(applicationContext, pkg, 96) else ""
                    mainHandler.post { result.success(b64) }
                }
            }

            "discoverDesktops" -> {
                val timeoutMs = call.argument<Int>("timeoutMs") ?: 1200
                bgExec.execute {
                    try {
                        QingVpnService.ensureCoreStarted(applicationContext)
                        val raw = QingCoreJni.nativeDiscoverDesktops(timeoutMs)
                        mainHandler.post { result.success(raw) }
                    } catch (e: Exception) {
                        mainHandler.post { result.error("DISCOVER_ERR", e.message, null) }
                    }
                }
            }

            "pingDesktop" -> {
                val addr = call.argument<String>("addr") ?: ""
                bgExec.execute {
                    try {
                        QingVpnService.ensureCoreStarted(applicationContext)
                        val raw = QingCoreJni.nativePingDesktop(addr)
                        mainHandler.post { result.success(raw) }
                    } catch (e: Exception) {
                        mainHandler.post { result.error("PING_ERR", e.message, null) }
                    }
                }
            }

            "syncAppInfo" -> {
                val addr = call.argument<String>("addr") ?: ""
                val force = call.argument<Boolean>("force") ?: false
                bgExec.execute {
                    try {
                        val res = AppSyncManager.syncTarget(applicationContext, addr, forceFull = force)
                        mainHandler.post { result.success(org.json.JSONObject(res).toString()) }
                    } catch (e: Exception) {
                        mainHandler.post { result.error("SYNC_ERR", e.message, null) }
                    }
                }
            }

            "getCertStatus" -> bgExec.execute {
                try {
                    QingVpnService.ensureCoreStarted(applicationContext)
                    val snap = QingVpnService.buildStateSnapshot(applicationContext)
                    val caPath = snap["caPath"] as? String ?: ""
                    val caHash = snap["caHash"] as? String ?: ""
                    val caSource = snap["caSource"] as? String ?: "standalone"
                    val caDesktopName = snap["caDesktopName"] as? String ?: ""
                    val caNotAfter = snap["caNotAfter"] as? String ?: ""
                    val caExpired = snap["caExpired"] as? Boolean ?: false
                    val desktops = QingPrefs.getDesktops(applicationContext)
                    val info = CertManager.inspectStatus(
                        applicationContext,
                        caPath,
                        caHash,
                        caSource,
                        caDesktopName,
                        caNotAfter,
                        caExpired,
                        desktops,
                    )
                    mainHandler.post { result.success(info) }
                } catch (e: Exception) {
                    mainHandler.post { result.error("CERT_ERR", e.message, null) }
                }
            }

            "installDesktopCert" -> {
                val desktopId = call.argument<String>("desktopId").orEmpty()
                val controlAddr = call.argument<String>("controlAddr").orEmpty()
                val desktopName = call.argument<String>("desktopName").orEmpty()
                val method = call.argument<String>("method") ?: "auto_module" // auto_module | module | system | user
                bgExec.execute {
                    try {
                        val targetAddr = controlAddr.ifBlank {
                            QingPrefs.getDesktops(applicationContext)
                                .firstOrNull { it.id == desktopId }
                                ?.effectiveControlAddr
                                .orEmpty()
                        }
                        if (targetAddr.isBlank()) {
                            mainHandler.post { result.success(mapOf("ok" to false, "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_empty_ctrl_addr))) }
                            return@execute
                        }
                        val fetched = CertManager.fetchDesktopCertBundle(targetAddr)
                        QingPrefs.updateDesktopCertMeta(
                            applicationContext,
                            desktopId.ifBlank { targetAddr },
                            fetched.sha256Compact,
                            fetched.hashFile,
                        )
                        val res: Map<String, Any> = when (method) {
                            "auto_module" -> CertManager.autoAppendCertToActiveModule(applicationContext, fetched)
                            "module" -> CertManager.performModuleAction(
                                applicationContext,
                                fetched.pemBytes,
                                fetched.hashFile,
                                action = "add",
                            )
                            "system" -> CertManager.installSystemCertRoot(
                                applicationContext,
                                fetched.pemBytes,
                                fetched.hashFile,
                            )
                            "user" -> {
                                val safeName = desktopName.ifBlank { "desktop" }.replace(Regex("[^a-zA-Z0-9._-]"), "_")
                                var outMap: Map<String, Any> = mapOf("ok" to false, "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_user_cert_timeout))
                                val latch = java.util.concurrent.CountDownLatch(1)
                                mainHandler.post {
                                    try {
                                        outMap = CertManager.installUserCert(
                                            this@MainActivity,
                                            fetched.pemBytes,
                                            "qing-$safeName-ca.crt",
                                            "Qing CA (${desktopName.ifBlank { targetAddr }})",
                                        )
                                    } catch (e: Exception) {
                                        outMap = mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_sys_cert_launch)))
                                    } finally {
                                        latch.countDown()
                                    }
                                }
                                latch.await(10, TimeUnit.SECONDS)
                                outMap
                            }
                            else -> mapOf("ok" to false, "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_unsupported_install, method))
                        }
                        mainHandler.post {
                            result.success(
                                res + mapOf(
                                    "caSha256" to fetched.sha256Compact,
                                    "caHashFile" to fetched.hashFile,
                                )
                            )
                        }
                    } catch (e: Exception) {
                        mainHandler.post {
                            result.success(mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_fetch_install_cert))))
                        }
                    }
                }
            }

            "pairDesktopCert" -> {
                val controlAddr = call.argument<String>("controlAddr") ?: ""
                val token = call.argument<String>("token") ?: ""
                val desktopName = call.argument<String>("desktopName") ?: ""
                bgExec.execute {
                    try {
                        QingVpnService.ensureCoreStarted(applicationContext)
                        val clean = controlAddr.trim().removePrefix("http://").removePrefix("https://").substringBefore("/")
                        val url = java.net.URL("http://$clean/qing/collab/pair-cert")
                        val reqBody = org.json.JSONObject().apply {
                            put("deviceId", QingPrefs.getDeviceId(applicationContext))
                            put("deviceName", "${Build.MANUFACTURER} ${Build.MODEL}".trim())
                        }.toString()
                        val (code, body) = NetworkMonitor.executeLanAwareHttp(
                            url,
                            connectTimeoutMs = 6000,
                            readTimeoutMs = 8000,
                        ) { conn ->
                            conn.requestMethod = "POST"
                            conn.doOutput = true
                            conn.setRequestProperty("Content-Type", "application/json")
                            if (token.isNotEmpty()) conn.setRequestProperty("X-Qing-Collab-Token", token)
                            conn.outputStream.use { it.write(reqBody.toByteArray(Charsets.UTF_8)) }
                            val c = conn.responseCode
                            val b = (if (c in 200..299) conn.inputStream else conn.errorStream)
                                ?.bufferedReader(Charsets.UTF_8)?.use { it.readText() } ?: ""
                            c to b
                        }
                        if (code !in 200..299) {
                            mainHandler.post { result.success(mapOf("ok" to false, "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_issue_subca_http, code, body))) }
                            return@execute
                        }
                        val j = org.json.JSONObject(body)
                        if (!j.optBoolean("ok", false)) {
                            mainHandler.post { result.success(mapOf("ok" to false, "error" to j.optString("error", QingLocaleHelper.getString(applicationContext, R.string.main_err_issue_subca)))) }
                            return@execute
                        }
                        val dName = j.optString("desktopName", desktopName).ifEmpty { desktopName }
                        val installRaw = QingCoreJni.nativeInstallCollabSubCA(
                            j.optString("rootPem", ""),
                            j.optString("subCertPem", ""),
                            j.optString("subKeyPem", ""),
                            dName,
                        )
                        val ij = org.json.JSONObject(installRaw)
                        val ok = ij.optBoolean("ok", false)
                        QingVpnService.notifyStateChanged(applicationContext)
                        mainHandler.post {
                            result.success(
                                mapOf(
                                    "ok" to ok,
                                    "rootUpgraded" to j.optBoolean("rootUpgraded", false),
                                    "rootHashFile" to j.optString("rootHashFile", ""),
                                    "desktopName" to dName,
                                    "error" to ij.optString("error", ""),
                                )
                            )
                        }
                    } catch (e: Exception) {
                        mainHandler.post { result.success(mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_sync_subca)))) }
                    }
                }
            }

            "clearCollabCert" -> {
                val regenerate = call.argument<Boolean>("regenerate") ?: true
                bgExec.execute {
                    try {
                        QingVpnService.ensureCoreStarted(applicationContext)
                        val raw = QingCoreJni.nativeClearCollabSubCA(regenerate)
                        val j = org.json.JSONObject(raw)
                        QingVpnService.notifyStateChanged(applicationContext)
                        mainHandler.post {
                            result.success(mapOf("ok" to j.optBoolean("ok", false), "error" to j.optString("error", "")))
                        }
                    } catch (e: Exception) {
                        mainHandler.post { result.success(mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_switch_local_ca)))) }
                    }
                }
            }

            "requestDesktopStartCapture" -> {
                val controlAddr = call.argument<String>("controlAddr") ?: ""
                val token = call.argument<String>("token") ?: ""
                bgExec.execute {
                    val res = CollabControlClient.requestDesktopStartCaptureWithRediscover(
                        applicationContext,
                        controlAddr,
                        token,
                    )
                    val updatedProxyAddr = res.newProxyAddr.ifBlank { QingPrefs.getCollabAddr(applicationContext) }
                    val updatedControlAddr = res.newControlAddr.ifBlank { QingPrefs.getCollabApiAddr(applicationContext) }
                    if (res.ok) {
                        QingVpnService.clearCollabHealthState(applicationContext, dismissNotif = true)
                        if (QingVpnService.running.get()) {
                            QingVpnService.reloadMode(applicationContext)
                        } else {
                            QingVpnService.refreshRuntimeTargetCache(applicationContext)
                            QingVpnService.notifyStateChanged(applicationContext)
                        }
                    }
                    mainHandler.post {
                        result.success(
                            mapOf(
                                "ok" to res.ok,
                                "capturing" to res.capturing,
                                "proxyPort" to res.proxyPort,
                                "proxyAddr" to updatedProxyAddr,
                                "controlAddr" to updatedControlAddr,
                                "rediscovered" to res.rediscovered,
                                "statusCode" to res.statusCode,
                                "needsRePair" to res.needsRePair,
                                "error" to res.error,
                            )
                        )
                    }
                }
            }

            "getBatteryOptimizationStatus" -> {
                val ignoring = isIgnoringBatteryOptimizations()
                val restricted = QingVpnService.isBackgroundRestricted(applicationContext)
                val dismissed = QingPrefs.isBatteryOptDismissed(applicationContext)
                result.success(
                    mapOf(
                        "ignoring" to ignoring,
                        "backgroundRestricted" to restricted,
                        "dismissed" to dismissed,
                        "effectiveIgnored" to (ignoring || (!restricted && dismissed)),
                        "underlyingNetwork" to NetworkMonitor.activeNetworkLabel(),
                    )
                )
            }

            "requestIgnoreBatteryOptimizations" -> {
                val ok = openBatteryOptimizationSettings()
                result.success(
                    mapOf(
                        "ok" to ok,
                        "ignoring" to isIgnoringBatteryOptimizations(),
                        "backgroundRestricted" to QingVpnService.isBackgroundRestricted(applicationContext),
                        "dismissed" to QingPrefs.isBatteryOptDismissed(applicationContext),
                    )
                )
            }

            "setBatteryOptDismissed" -> {
                val dismissed = call.argument<Boolean>("dismissed") ?: true
                QingPrefs.setBatteryOptDismissed(applicationContext, dismissed)
                pushStateSnapshotAsync()
                result.success(
                    mapOf(
                        "ok" to true,
                        "dismissed" to dismissed,
                        "ignoring" to isIgnoringBatteryOptimizations(),
                        "backgroundRestricted" to QingVpnService.isBackgroundRestricted(applicationContext),
                    )
                )
            }

            "getNotificationStatus" -> {
                result.success(
                    mapOf(
                        "granted" to QingVpnService.areNotificationsEnabled(applicationContext),
                    )
                )
            }

            "openNotificationSettings" -> {
                val ok = openAppNotificationSettings()
                result.success(
                    mapOf(
                        "ok" to ok,
                        "granted" to QingVpnService.areNotificationsEnabled(applicationContext),
                    )
                )
            }

            "showCollabAlertNotification" -> {
                val title = call.argument<String>("title") ?: QingLocaleHelper.getString(applicationContext, R.string.vpn_title_collab_error)
                val message = call.argument<String>("message") ?: ""
                val needsRePair = call.argument<Boolean>("needsRePair") ?: false
                if (message.isNotBlank()) {
                    QingVpnService.showCollabAlertNotification(applicationContext, title, message, needsRePair)
                }
                result.success(mapOf("ok" to true))
            }

            "clearCollabAlertNotification" -> {
                QingVpnService.clearCollabAlertNotification(applicationContext)
                result.success(mapOf("ok" to true))
            }

            "certModuleAction" -> {
                val action = call.argument<String>("action") ?: "install"
                val deleteNames = (call.argument<List<*>>("deleteNames") ?: emptyList<Any>()).filterIsInstance<String>()
                val forceReinstall = call.argument<Boolean>("forceReinstall") ?: false
                bgExec.execute {
                    try {
                        QingVpnService.ensureCoreStarted(applicationContext)
                        val snap = QingVpnService.buildStateSnapshot(applicationContext)
                        val caPath = snap["caPath"] as? String ?: ""
                        val caHash = snap["caHash"] as? String ?: ""
                        val pem = if (caPath.isNotEmpty() && File(caPath).exists()) File(caPath).readBytes() else ByteArray(0)
                        val knownOwners = HashMap<String, String>()
                        for (d in QingPrefs.getDesktops(applicationContext)) {
                            val dSha = d.caSha256.replace(":", "").uppercase()
                            if (dSha.isNotEmpty()) knownOwners[dSha] = QingLocaleHelper.getString(applicationContext, R.string.cert_owner_desktop_fmt, d.displayName)
                        }
                        val res = CertManager.performModuleAction(
                            applicationContext,
                            pem,
                            caHash,
                            action,
                            deleteNames,
                            forceReinstall,
                            knownOwners,
                        )
                        mainHandler.post { result.success(res) }
                    } catch (e: Exception) {
                        mainHandler.post { result.success(mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_module_op)))) }
                    }
                }
            }

            "deleteStaleCerts" -> {
                val fileNames = (call.argument<List<*>>("fileNames") ?: emptyList<Any>()).filterIsInstance<String>()
                val force = call.argument<Boolean>("force") ?: false
                bgExec.execute {
                    val snap = QingVpnService.buildStateSnapshot(applicationContext)
                    val caPath = snap["caPath"] as? String ?: ""
                    val pem = if (caPath.isNotEmpty() && File(caPath).exists()) File(caPath).readBytes() else ByteArray(0)
                    val knownOwners = HashMap<String, String>()
                    for (d in QingPrefs.getDesktops(applicationContext)) {
                        val dSha = d.caSha256.replace(":", "").uppercase()
                        if (dSha.isNotEmpty()) knownOwners[dSha] = QingLocaleHelper.getString(applicationContext, R.string.cert_owner_desktop_fmt, d.displayName)
                    }
                    val res = CertManager.deleteStaleCerts(
                        applicationContext,
                        fileNames,
                        force = force,
                        currentPemBytes = pem,
                        knownOwners = knownOwners,
                    )
                    mainHandler.post { result.success(res) }
                }
            }

            "rebootDevice" -> bgExec.execute {
                val res = CertManager.rebootDevice()
                mainHandler.post { result.success(res) }
            }

            "installUserCert" -> {
                val collabAddr = call.argument<String>("collabAddr") ?: ""
                bgExec.execute {
                    try {
                        val pem = if (collabAddr.isNotBlank()) {
                            CertManager.fetchDesktopCert(collabAddr)
                        } else {
                            QingVpnService.ensureCoreStarted(applicationContext)
                            val snap = QingVpnService.buildStateSnapshot(applicationContext)
                            val caPath = snap["caPath"] as? String ?: ""
                            File(caPath).readBytes()
                        }
                        val fileName = if (collabAddr.isNotBlank()) "qing-desktop-ca.crt" else "qing-mobile-ca.crt"
                        mainHandler.post {
                            val res = CertManager.installUserCert(this@MainActivity, pem, fileName)
                            result.success(res)
                        }
                    } catch (e: Exception) {
                        mainHandler.post { result.success(mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_export_cert)))) }
                    }
                }
            }

            "installSystemCertRoot" -> {
                val collabAddr = call.argument<String>("collabAddr") ?: ""
                bgExec.execute {
                    try {
                        QingVpnService.ensureCoreStarted(applicationContext)
                        val snap = QingVpnService.buildStateSnapshot(applicationContext)
                        val (pem, hashFile) = if (collabAddr.isNotBlank()) {
                            val clean = collabAddr.trim().removePrefix("http://").removePrefix("https://").substringBefore("/")
                            NetworkMonitor.executeLanAwareHttp(
                                java.net.URL("http://$clean/api/cert/system"),
                                connectTimeoutMs = 5000,
                                readTimeoutMs = 5000,
                            ) { conn ->
                                var fname = "qing-desktop.0"
                                val cd = conn.getHeaderField("Content-Disposition") ?: ""
                                val m = Regex("filename=\"?([0-9a-fA-F]{8}\\.\\d+)\"?").find(cd)
                                if (m != null) fname = m.groupValues[1]
                                val sysBytes = conn.inputStream.readBytes()
                                Pair(sysBytes, fname)
                            }
                        } else {
                            val caPath = snap["caPath"] as? String ?: ""
                            val caHash = snap["caHash"] as? String ?: ""
                            Pair(File(caPath).readBytes(), caHash)
                        }
                        val res = CertManager.installSystemCertRoot(applicationContext, pem, hashFile)
                        mainHandler.post { result.success(res) }
                    } catch (e: Exception) {
                        mainHandler.post { result.success(mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_root_install_generic)))) }
                    }
                }
            }

            "requestAddTile" -> {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    val sbm = getSystemService(StatusBarManager::class.java)
                    if (sbm == null) {
                        result.success(mapOf("ok" to false, "supported" to false, "message" to QingLocaleHelper.getString(applicationContext, R.string.main_tile_unsupported)))
                    } else {
                        sbm.requestAddTileService(
                            ComponentName(this, QingTileService::class.java),
                            QingLocaleHelper.getString(applicationContext, R.string.tile_label),
                            Icon.createWithResource(this, R.drawable.ic_qs_qing),
                            mainExecutor,
                        ) { status ->
                            result.success(mapOf("ok" to true, "status" to status, "supported" to true))
                        }
                    }
                } else {
                    result.success(mapOf("ok" to true, "supported" to false, "message" to QingLocaleHelper.getString(applicationContext, R.string.main_tile_manual_hint)))
                }
            }

            // ---- M2：悬浮窗（按需授权） ----

            "getOverlayStatus" -> {
                result.success(
                    mapOf(
                        "granted" to QingOverlayService.canDraw(this),
                        "running" to QingOverlayService.isRunning.get(),
                    )
                )
            }

            "setOverlayEnabled" -> {
                val enabled = call.argument<Boolean>("enabled") ?: false
                if (!enabled) {
                    QingOverlayService.hide(this)
                    result.success(mapOf("ok" to true, "running" to false, "granted" to QingOverlayService.canDraw(this)))
                } else if (!QingOverlayService.canDraw(this)) {
                    openOverlayPermissionPage()
                    result.success(
                        mapOf(
                            "ok" to false,
                            "needsPermission" to true,
                            "granted" to false,
                            "running" to false,
                            "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_overlay_perm),
                        )
                    )
                } else {
                    QingOverlayService.show(this)
                    result.success(mapOf("ok" to true, "running" to true, "granted" to true))
                }
            }

            "openOverlayPermissionSettings" -> {
                openOverlayPermissionPage()
                result.success(mapOf("ok" to true))
            }

            "updateOverlayAccent" -> {
                val col = call.argument<Number>("color")?.toInt()
                if (col != null) {
                    QingOverlayService.updateAccent(this, col)
                }
                result.success(null)
            }

            "setAppLocale" -> {
                val mode = call.argument<String>("mode") ?: "system"
                QingPrefs.setAppLocale(applicationContext, mode)
                QingTileService.requestRefresh(applicationContext)
                QingOverlayService.refreshLocale(applicationContext)
                QingVpnService.refreshLocale(applicationContext)
                result.success(null)
            }

            "getAppLocale" -> {
                result.success(QingPrefs.getAppLocale(applicationContext))
            }

            // ---- M2：HAR / 文本文件导出与分享 ----

            "exportAndShareFile" -> {
                val fileName = (call.argument<String>("fileName") ?: "qing_export.har")
                    .replace(Regex("[\\\\/:*?\"<>|]"), "_")
                val content = call.argument<String>("content") ?: ""
                val base64Content = call.argument<String>("base64")
                val mimeType = call.argument<String>("mimeType")
                    ?: if (!base64Content.isNullOrEmpty()) "application/octet-stream" else "application/json"
                val share = call.argument<Boolean>("share") ?: true

                bgExec.execute {
                    try {
                        val bytes = if (!base64Content.isNullOrEmpty()) {
                            Base64.decode(base64Content, Base64.DEFAULT)
                        } else {
                            content.toByteArray(Charsets.UTF_8)
                        }
                        val exportDir = File(cacheDir, "exports").apply { mkdirs() }
                        val cacheFile = File(exportDir, fileName)
                        cacheFile.writeBytes(bytes)

                        // 同时保存一份到 Downloads/Qing/，方便用户直接在文件管理器里取用
                        val savedPath = saveBytesToDownloads(fileName, bytes, mimeType)

                        mainHandler.post {
                            if (share) {
                                val uri = FileProvider.getUriForFile(
                                    this@MainActivity,
                                    "$packageName.fileprovider",
                                    cacheFile,
                                )
                                val sendIntent = Intent(Intent.ACTION_SEND).apply {
                                    type = mimeType
                                    putExtra(Intent.EXTRA_STREAM, uri)
                                    putExtra(Intent.EXTRA_SUBJECT, fileName)
                                    clipData = ClipData.newRawUri("", uri)
                                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                                }
                                startActivity(Intent.createChooser(sendIntent, QingLocaleHelper.getString(applicationContext, R.string.main_share_file, fileName)))
                            }
                            if (!share && savedPath.isEmpty()) {
                                result.success(
                                    mapOf(
                                        "ok" to false,
                                        "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_write_downloads_cached, cacheFile.absolutePath),
                                        "path" to cacheFile.absolutePath,
                                    )
                                )
                            } else {
                                result.success(
                                    mapOf(
                                        "ok" to true,
                                        "path" to (savedPath.ifEmpty { cacheFile.absolutePath }),
                                    )
                                )
                            }
                        }
                    } catch (e: Exception) {
                        mainHandler.post {
                            result.success(mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_export_failed))))
                        }
                    }
                }
            }

            "pickTextFile" -> {
                pendingPickFileResult = result
                val intent = Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
                    addCategory(Intent.CATEGORY_OPENABLE)
                    type = "*/*"
                }
                @Suppress("DEPRECATION")
                startActivityForResult(intent, REQ_PICK_FILE)
            }

            "pickBinaryFile" -> {
                pendingPickBinaryResult = result
                val intent = Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
                    addCategory(Intent.CATEGORY_OPENABLE)
                    type = "*/*"
                }
                @Suppress("DEPRECATION")
                startActivityForResult(intent, REQ_PICK_BINARY_FILE)
            }

            "consumePendingRoute" -> {
                val r = pendingRoute
                pendingRoute = ""
                result.success(r)
            }

            "getAppInfo" -> bgExec.execute {
                val info = buildAppInfoMap()
                mainHandler.post { result.success(info) }
            }

            "getStoragePaths" -> {
                val internalDir = File(filesDir, "qing_core").absolutePath
                val extBase = getExternalFilesDir(null)
                val externalDir = if (extBase != null) File(extBase, "qing_storage").absolutePath else ""
                result.success(
                    mapOf(
                        "internalDir" to internalDir,
                        "externalDir" to externalDir,
                    ),
                )
            }

            "hasAllFilesAccess" -> {
                result.success(
                    mapOf(
                        "granted" to hasAllFilesAccess(),
                        "sdkInt" to Build.VERSION.SDK_INT,
                    ),
                )
            }

            "requestAllFilesAccess" -> {
                if (hasAllFilesAccess()) {
                    result.success(mapOf("granted" to true, "requested" to false))
                } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    pendingAllFilesResult?.success(mapOf("granted" to false, "cancelled" to true))
                    pendingAllFilesResult = result
                    val launched = try {
                        val intent = Intent(
                            Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION,
                            Uri.parse("package:$packageName"),
                        )
                        @Suppress("DEPRECATION")
                        startActivityForResult(intent, REQ_ALL_FILES_ACCESS)
                        true
                    } catch (_: Exception) {
                        try {
                            @Suppress("DEPRECATION")
                            startActivityForResult(
                                Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION),
                                REQ_ALL_FILES_ACCESS,
                            )
                            true
                        } catch (_: Exception) {
                            false
                        }
                    }
                    if (!launched) {
                        pendingAllFilesResult = null
                        result.success(
                            mapOf(
                                "granted" to false,
                                "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_open_all_files),
                            ),
                        )
                    }
                } else {
                    pendingLegacyStorageResult?.success(mapOf("granted" to false, "cancelled" to true))
                    pendingLegacyStorageResult = result
                    requestPermissions(
                        arrayOf(
                            Manifest.permission.READ_EXTERNAL_STORAGE,
                            Manifest.permission.WRITE_EXTERNAL_STORAGE,
                        ),
                        REQ_LEGACY_STORAGE,
                    )
                }
            }

            "pickStorageFolder" -> {
                pendingPickFolderResult?.success(mapOf("ok" to false, "cancelled" to true))
                pendingPickFolderResult = result
                try {
                    val intent = Intent(Intent.ACTION_OPEN_DOCUMENT_TREE).apply {
                        addFlags(
                            Intent.FLAG_GRANT_READ_URI_PERMISSION or
                                Intent.FLAG_GRANT_WRITE_URI_PERMISSION,
                        )
                        putExtra("android.content.extra.SHOW_ADVANCED", true)
                    }
                    @Suppress("DEPRECATION")
                    startActivityForResult(intent, REQ_PICK_FOLDER)
                } catch (_: Exception) {
                    pendingPickFolderResult = null
                    result.success(
                        mapOf(
                            "ok" to false,
                            "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_no_dir_picker),
                        ),
                    )
                }
            }

            "readNoticeAsset" -> bgExec.execute {
                val fileName = call.argument<String>("fileName").orEmpty().trim()
                val res = readNoticeAssetSafe(fileName)
                mainHandler.post { result.success(res) }
            }

            "openExternalUrl" -> {
                val rawUrl = call.argument<String>("url").orEmpty().trim()
                result.success(openExternalHttpUrl(rawUrl))
            }

            "checkLatestRelease" -> bgExec.execute {
                val curVer = call.argument<String>("currentVersion").orEmpty().trim().ifEmpty { "dev" }
                val res = fetchLatestRelease(curVer)
                mainHandler.post { result.success(res) }
            }

            else -> result.notImplemented()
        }
    }

    private fun openOverlayPermissionPage() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
            val intent = Intent(
                Settings.ACTION_MANAGE_OVERLAY_PERMISSION,
                Uri.parse("package:$packageName"),
            )
            startActivity(intent)
        }
    }

    private fun isIgnoringBatteryOptimizations(): Boolean =
        QingVpnService.isIgnoringBatteryOptimizations(applicationContext)

    private fun openBatteryOptimizationSettings(): Boolean {
        return try {
            val intent = Intent(
                Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
                Uri.parse("package:$packageName"),
            )
            @Suppress("DEPRECATION")
            startActivityForResult(intent, REQ_BATTERY_OPT)
            true
        } catch (_: Exception) {
            try {
                @Suppress("DEPRECATION")
                startActivityForResult(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS), REQ_BATTERY_OPT)
                true
            } catch (_: Exception) {
                false
            }
        }
    }

    private fun openAppNotificationSettings(): Boolean {
        return try {
            val intent = Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).apply {
                putExtra(Settings.EXTRA_APP_PACKAGE, packageName)
            }
            @Suppress("DEPRECATION")
            startActivityForResult(intent, REQ_NOTIF_SETTINGS)
            true
        } catch (_: Exception) {
            try {
                val intent = Intent(
                    Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
                    Uri.parse("package:$packageName"),
                )
                @Suppress("DEPRECATION")
                startActivityForResult(intent, REQ_NOTIF_SETTINGS)
                true
            } catch (_: Exception) {
                false
            }
        }
    }

    private fun saveBytesToDownloads(fileName: String, bytes: ByteArray, mimeType: String): String {
        return try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                val values = ContentValues().apply {
                    put(MediaStore.Downloads.DISPLAY_NAME, fileName)
                    put(MediaStore.Downloads.MIME_TYPE, mimeType)
                    put(MediaStore.Downloads.RELATIVE_PATH, "${Environment.DIRECTORY_DOWNLOADS}/Qing")
                }
                val uri = contentResolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
                if (uri != null) {
                    contentResolver.openOutputStream(uri)?.use { os ->
                        os.write(bytes)
                    }
                    "Download/Qing/$fileName"
                } else {
                    ""
                }
            } else {
                @Suppress("DEPRECATION")
                val dir = File(
                    Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS),
                    "Qing",
                ).apply { mkdirs() }
                val out = File(dir, fileName)
                out.writeBytes(bytes)
                out.absolutePath
            }
        } catch (_: Exception) {
            ""
        }
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        when (requestCode) {
            REQ_VPN_CONSENT -> {
                val cb = pendingStartResult
                pendingStartResult = null
                if (resultCode == Activity.RESULT_OK) {
                    QingVpnService.startService(this)
                    cb?.success(mapOf("ok" to true, "started" to true))
                } else {
                    cb?.success(mapOf("ok" to false, "started" to false, "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_vpn_cancelled)))
                }
            }
            REQ_PICK_FILE -> {
                val cb = pendingPickFileResult
                pendingPickFileResult = null
                if (resultCode != Activity.RESULT_OK || data?.data == null) {
                    cb?.success(mapOf("ok" to false, "cancelled" to true))
                    return
                }
                val uri = data.data!!
                bgExec.execute {
                    try {
                        var displayName = "imported.har"
                        contentResolver.query(uri, null, null, null, null)?.use { cursor ->
                            val idx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                            if (idx >= 0 && cursor.moveToFirst()) {
                                displayName = cursor.getString(idx) ?: displayName
                            }
                        }
                        val maxTextBytes = 16 * 1024 * 1024
                        val bytes = contentResolver.openInputStream(uri)?.use { stream ->
                            val buf = ByteArray(8192)
                            val out = ByteArrayOutputStream()
                            var total = 0
                            while (true) {
                                val n = stream.read(buf)
                                if (n < 0) break
                                total += n
                                if (total > maxTextBytes) {
                                    throw IllegalStateException(QingLocaleHelper.getString(applicationContext, R.string.main_err_file_too_large))
                                }
                                out.write(buf, 0, n)
                            }
                            out.toByteArray()
                        } ?: ByteArray(0)
                        val content = String(bytes, Charsets.UTF_8)
                        mainHandler.post {
                            cb?.success(mapOf("ok" to true, "name" to displayName, "content" to content))
                        }
                    } catch (e: Exception) {
                        mainHandler.post {
                            cb?.success(mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_read_file))))
                        }
                    }
                }
            }
            REQ_BATTERY_OPT, REQ_NOTIF_SETTINGS -> {
                pushStateSnapshotAsync()
                mainHandler.postDelayed({ pushStateSnapshotAsync() }, 400L)
            }
            REQ_ALL_FILES_ACCESS -> {
                val cb = pendingAllFilesResult
                pendingAllFilesResult = null
                // 部分 ROM 即便用户已打开授权开关也返回 RESULT_CANCELED，以系统 API 实测为准。
                cb?.success(mapOf("granted" to hasAllFilesAccess(), "requested" to true))
            }
            REQ_PICK_FOLDER -> {
                val cb = pendingPickFolderResult
                pendingPickFolderResult = null
                if (resultCode != Activity.RESULT_OK || data?.data == null) {
                    cb?.success(mapOf("ok" to false, "cancelled" to true))
                    return
                }
                val uri = data.data!!
                val pickedPath = resolveDocumentTreeToPath(uri)
                if (pickedPath == null) {
                    cb?.success(
                        mapOf(
                            "ok" to false,
                            "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_local_dir_only),
                        ),
                    )
                    return
                }
                val pickedFile = File(pickedPath)
                val appendedQing = !pickedFile.name.equals("Qing", ignoreCase = true)
                val resolvedPath = if (appendedQing) {
                    File(pickedFile, "Qing").absolutePath
                } else {
                    pickedFile.absolutePath
                }
                cb?.success(
                    mapOf(
                        "ok" to true,
                        "pickedPath" to pickedFile.absolutePath,
                        "resolvedPath" to resolvedPath,
                        "appendedQing" to appendedQing,
                    ),
                )
            }
            REQ_PICK_BINARY_FILE -> {
                val cb = pendingPickBinaryResult
                pendingPickBinaryResult = null
                if (resultCode != Activity.RESULT_OK || data?.data == null) {
                    cb?.success(mapOf("ok" to false, "cancelled" to true))
                    return
                }
                val uri = data.data!!
                bgExec.execute {
                    try {
                        var displayName = "body.bin"
                        contentResolver.query(uri, null, null, null, null)?.use { cursor ->
                            val idx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                            if (idx >= 0 && cursor.moveToFirst()) {
                                displayName = cursor.getString(idx) ?: displayName
                            }
                        }
                        val maxBinBytes = 16 * 1024 * 1024
                        var reportedSize = -1L
                        contentResolver.query(uri, null, null, null, null)?.use { cursor ->
                            val idx = cursor.getColumnIndex(OpenableColumns.SIZE)
                            if (idx >= 0 && cursor.moveToFirst() && !cursor.isNull(idx)) {
                                reportedSize = cursor.getLong(idx)
                            }
                        }
                        if (reportedSize > maxBinBytes) {
                            mainHandler.post {
                                cb?.success(mapOf("ok" to false, "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_file_too_large)))
                            }
                            return@execute
                        }
                        val mimeType = contentResolver.getType(uri) ?: "application/octet-stream"
                        val bytes = contentResolver.openInputStream(uri)?.use { stream ->
                            val buf = ByteArray(8192)
                            val out = ByteArrayOutputStream()
                            var total = 0
                            while (true) {
                                val n = stream.read(buf)
                                if (n < 0) break
                                total += n
                                if (total > maxBinBytes) {
                                    throw IllegalStateException(QingLocaleHelper.getString(applicationContext, R.string.main_err_file_too_large))
                                }
                                out.write(buf, 0, n)
                            }
                            out.toByteArray()
                        } ?: ByteArray(0)
                        val b64 = Base64.encodeToString(bytes, Base64.NO_WRAP)
                        mainHandler.post {
                            cb?.success(
                                mapOf(
                                    "ok" to true,
                                    "name" to displayName,
                                    "mimeType" to mimeType,
                                    "size" to bytes.size,
                                    "base64" to b64,
                                )
                            )
                        }
                    } catch (e: Exception) {
                        mainHandler.post {
                            cb?.success(mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_read_file))))
                        }
                    }
                }
            }
        }
    }

    private fun buildAppInfoMap(): Map<String, Any> {
        val pm = packageManager
        val pkgName = packageName
        var versionName = "1.0.0"
        var versionCode = 1L
        var signingKind = "unknown"
        try {
            val pkgInfo = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                pm.getPackageInfo(
                    pkgName,
                    PackageManager.PackageInfoFlags.of(PackageManager.GET_SIGNING_CERTIFICATES.toLong()),
                )
            } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                @Suppress("DEPRECATION")
                pm.getPackageInfo(pkgName, PackageManager.GET_SIGNING_CERTIFICATES)
            } else {
                @Suppress("DEPRECATION")
                pm.getPackageInfo(pkgName, PackageManager.GET_SIGNATURES)
            }
            versionName = pkgInfo.versionName?.takeIf { it.isNotBlank() } ?: versionName
            versionCode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                pkgInfo.longVersionCode
            } else {
                @Suppress("DEPRECATION")
                pkgInfo.versionCode.toLong()
            }
            val sigBytes = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                val si = pkgInfo.signingInfo
                when {
                    si == null -> null
                    si.hasMultipleSigners() -> si.apkContentsSigners.firstOrNull()?.toByteArray()
                    else -> si.signingCertificateHistory.firstOrNull()?.toByteArray()
                }
            } else {
                @Suppress("DEPRECATION")
                pkgInfo.signatures?.firstOrNull()?.toByteArray()
            }
            if (sigBytes != null && sigBytes.isNotEmpty()) {
                val cf = CertificateFactory.getInstance("X.509")
                val cert = cf.generateCertificate(ByteArrayInputStream(sigBytes)) as? X509Certificate
                val dn = cert?.subjectX500Principal?.name.orEmpty()
                signingKind = if (dn.contains("CN=Android Debug", ignoreCase = true)) {
                    "debug"
                } else {
                    "release"
                }
            }
        } catch (_: Exception) {
        }

        val abis = Build.SUPPORTED_ABIS?.filter { it.isNotBlank() } ?: emptyList()
        val isDebuggable = (applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE) != 0

        return mapOf(
            "versionName" to versionName,
            "versionCode" to versionCode,
            "packageName" to pkgName,
            "supportedAbis" to abis,
            "primaryAbi" to (abis.firstOrNull() ?: ""),
            "androidRelease" to (Build.VERSION.RELEASE ?: ""),
            "sdkInt" to Build.VERSION.SDK_INT,
            "manufacturer" to (Build.MANUFACTURER ?: ""),
            "brand" to (Build.BRAND ?: ""),
            "model" to (Build.MODEL ?: ""),
            "isDebuggable" to isDebuggable,
            "signingKind" to signingKind,
            "appIconPng" to loadOwnAppIconBase64(),
        )
    }

    private fun loadOwnAppIconBase64(): String {
        cachedAppIconPngBase64?.let { return it }
        return try {
            val drawable = packageManager.getApplicationIcon(applicationInfo)
            val size = 192
            val bmp = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
            val canvas = Canvas(bmp)
            drawable.setBounds(0, 0, size, size)
            drawable.draw(canvas)
            val out = ByteArrayOutputStream()
            bmp.compress(Bitmap.CompressFormat.PNG, 100, out)
            bmp.recycle()
            Base64.encodeToString(out.toByteArray(), Base64.NO_WRAP).also {
                cachedAppIconPngBase64 = it
            }
        } catch (_: Exception) {
            ""
        }
    }

    private fun readNoticeAssetSafe(fileName: String): Map<String, Any> {
        if (fileName !in ALLOWED_NOTICE_FILES) {
            return mapOf("ok" to false, "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_unsupported_license))
        }
        return try {
            val text = assets.open("notices/$fileName").bufferedReader(Charsets.UTF_8).use {
                it.readText()
            }
            mapOf("ok" to true, "fileName" to fileName, "content" to text)
        } catch (e: Exception) {
            mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_read_license)))
        }
    }

    private fun openExternalHttpUrl(rawUrl: String): Map<String, Any> {
        val uri = try {
            URI(rawUrl)
        } catch (_: Exception) {
            return mapOf("ok" to false, "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_invalid_url))
        }
        val scheme = uri.scheme?.lowercase().orEmpty()
        if (scheme != "https" && scheme != "http") {
            return mapOf("ok" to false, "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_http_url_only))
        }
        return try {
            val intent = Intent(Intent.ACTION_VIEW, Uri.parse(rawUrl)).apply {
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            startActivity(intent)
            mapOf("ok" to true)
        } catch (e: Exception) {
            mapOf("ok" to false, "error" to (e.message ?: QingLocaleHelper.getString(applicationContext, R.string.main_err_no_browser)))
        }
    }

    private fun resolveSafeUpstreamProxy(): Proxy? {
        val raw = QingPrefs.getUpstreamProxy(applicationContext).trim()
        if (raw.isEmpty() || raw.equals("none", ignoreCase = true) || raw.equals("direct", ignoreCase = true)) {
            return null
        }
        val normalized = if (raw.contains("://")) raw else "http://$raw"
        return try {
            val uri = URI(normalized)
            val host = uri.host?.trim().orEmpty()
            if (host.isEmpty()) return null
            val scheme = uri.scheme?.lowercase().orEmpty()
            val proxyType = when (scheme) {
                "http", "https" -> Proxy.Type.HTTP
                "socks", "socks5", "socks5h" -> Proxy.Type.SOCKS
                else -> return null
            }
            val port = if (uri.port > 0) {
                uri.port
            } else {
                when (proxyType) {
                    Proxy.Type.SOCKS -> 1080
                    else -> if (scheme == "https") 443 else 80
                }
            }
            // 防止指向本机自身监听端口造成死锁回环
            val lowHost = host.lowercase()
            if (lowHost == "127.0.0.1" || lowHost == "localhost" || lowHost == "::1" || lowHost == "0.0.0.0") {
                return null
            }
            Proxy(proxyType, InetSocketAddress(host, port))
        } catch (_: Exception) {
            null
        }
    }

    private fun fetchLatestRelease(currentVersion: String): Map<String, Any> {
        var conn: HttpURLConnection? = null
        return try {
            val url = URL(LATEST_RELEASE_API_URL)
            val proxy = resolveSafeUpstreamProxy() ?: Proxy.NO_PROXY
            conn = (url.openConnection(proxy) as HttpURLConnection).apply {
                requestMethod = "GET"
                connectTimeout = UPDATE_CHECK_TIMEOUT_MS
                readTimeout = UPDATE_CHECK_TIMEOUT_MS
                instanceFollowRedirects = true
                useCaches = false
                setRequestProperty("Accept", "application/vnd.github+json")
                setRequestProperty("User-Agent", "qing-android/$currentVersion")
                setRequestProperty("X-GitHub-Api-Version", "2022-11-28")
            }
            val code = conn.responseCode
            if (code == HttpURLConnection.HTTP_FORBIDDEN || code == 429) {
                return mapOf(
                    "ok" to false,
                    "statusCode" to code,
                    "rateLimited" to true,
                    "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_github_rate_limit),
                )
            }
            if (code == HttpURLConnection.HTTP_NOT_FOUND) {
                return mapOf(
                    "ok" to false,
                    "statusCode" to code,
                    "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_github_no_release),
                )
            }
            if (code != HttpURLConnection.HTTP_OK) {
                return mapOf(
                    "ok" to false,
                    "statusCode" to code,
                    "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_github_http, code),
                )
            }
            val bytes = conn.inputStream.use { input ->
                val out = ByteArrayOutputStream()
                val buf = ByteArray(8192)
                var total = 0
                while (true) {
                    val n = input.read(buf)
                    if (n < 0) break
                    total += n
                    if (total > UPDATE_CHECK_MAX_BYTES) {
                        return mapOf(
                            "ok" to false,
                            "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_github_too_large),
                        )
                    }
                    out.write(buf, 0, n)
                }
                out.toByteArray()
            }
            val obj = JSONObject(String(bytes, Charsets.UTF_8))
            mapOf(
                "ok" to true,
                "statusCode" to code,
                "usedUpstreamProxy" to (proxy != Proxy.NO_PROXY),
                "payload" to jsonToPlatformValue(obj),
            )
        } catch (e: Exception) {
            val detail = e.message?.takeIf { it.isNotBlank() } ?: e.javaClass.simpleName
            mapOf(
                "ok" to false,
                "error" to QingLocaleHelper.getString(applicationContext, R.string.main_err_github_connect, detail),
            )
        } finally {
            conn?.disconnect()
        }
    }

    private fun jsonToPlatformValue(v: Any?): Any {
        return when (v) {
            null, JSONObject.NULL -> ""
            is JSONObject -> {
                val map = HashMap<String, Any>()
                val keys = v.keys()
                while (keys.hasNext()) {
                    val k = keys.next()
                    val item = v.opt(k)
                    if (item != null && item !== JSONObject.NULL) {
                        map[k] = jsonToPlatformValue(item)
                    }
                }
                map
            }
            is JSONArray -> {
                val list = ArrayList<Any>(v.length())
                for (i in 0 until v.length()) {
                    val item = v.opt(i)
                    if (item != null && item !== JSONObject.NULL) {
                        list.add(jsonToPlatformValue(item))
                    }
                }
                list
            }
            is Boolean, is Int, is Long, is Double, is String -> v
            is Number -> v.toDouble()
            else -> v.toString()
        }
    }

    private fun hasAllFilesAccess(): Boolean {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            Environment.isExternalStorageManager()
        } else {
            checkSelfPermission(Manifest.permission.WRITE_EXTERNAL_STORAGE) ==
                PackageManager.PERMISSION_GRANTED
        }
    }

    private fun resolveDocumentTreeToPath(uri: Uri): String? {
        if (uri.authority != "com.android.externalstorage.documents") {
            return null
        }
        val docId = try {
            DocumentsContract.getTreeDocumentId(uri)
        } catch (_: Exception) {
            return null
        }
        val sep = docId.indexOf(':')
        if (sep <= 0) return null
        val volumeId = docId.substring(0, sep)
        val rawRel = docId.substring(sep + 1).replace('\\', '/').trim('/')
        val safeSegments = rawRel.split('/').filter { it.isNotEmpty() && it != "." }
        if (safeSegments.any { it == ".." }) return null

        val baseDir: File? = when {
            volumeId.equals("primary", ignoreCase = true) -> {
                @Suppress("DEPRECATION")
                Environment.getExternalStorageDirectory()
            }
            volumeId.equals("home", ignoreCase = true) -> {
                @Suppress("DEPRECATION")
                File(Environment.getExternalStorageDirectory(), "Documents")
            }
            else -> {
                val sm = getSystemService(Context.STORAGE_SERVICE) as? StorageManager
                var matched: File? = null
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R && sm != null) {
                    for (vol in sm.storageVolumes) {
                        if (vol.uuid?.equals(volumeId, ignoreCase = true) == true) {
                            matched = vol.directory
                            break
                        }
                    }
                }
                matched ?: File("/storage/$volumeId").takeIf { it.exists() && it.isDirectory }
            }
        }
        if (baseDir == null) return null
        var target = baseDir
        for (seg in safeSegments) {
            target = File(target, seg)
        }
        return target.absolutePath
    }

    override fun onRequestPermissionsResult(
        requestCode: Int,
        permissions: Array<out String>,
        grantResults: IntArray,
    ) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode == REQ_LEGACY_STORAGE) {
            val cb = pendingLegacyStorageResult
            pendingLegacyStorageResult = null
            cb?.success(mapOf("granted" to hasAllFilesAccess(), "requested" to true))
        }
    }

    private fun requestNotificationPermissionIfNeeded() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            if (checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), REQ_POST_NOTIF)
            }
        }
    }
}
