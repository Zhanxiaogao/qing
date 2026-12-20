package com.qing.proxy

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import android.graphics.Color
import android.graphics.PixelFormat
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.provider.Settings
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.WindowManager
import android.widget.LinearLayout
import android.widget.TextView
import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.math.abs

/**
 * Qing 可拖拽系统级悬浮窗服务（M2 + M3 断点红点脉冲联动）：
 * - 收起态：圆角深色半透明胶囊，展示运行状态点、会话计数、最新请求摘要、断点闪烁徽标与快速开关
 * - 展开态：展示最近 4 条抓取请求，支持一键启停抓包、直达断点执行器、打开主 App 或关闭悬浮窗
 */
class QingOverlayService : Service() {

    companion object {
        const val ACTION_SHOW = "com.qing.proxy.OVERLAY_SHOW"
        const val ACTION_HIDE = "com.qing.proxy.OVERLAY_HIDE"
        const val ACTION_UPDATE_ACCENT = "com.qing.proxy.OVERLAY_ACCENT"
        const val EXTRA_ACCENT_COLOR = "accent_color"

        val isRunning = AtomicBoolean(false)
        @Volatile
        private var currentAccentColor: Int = Color.parseColor("#FCB334")
        @Volatile
        private var latestBpCount: Int = 0
        @Volatile
        private var activeInstance: QingOverlayService? = null

        fun canDraw(ctx: Context): Boolean =
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                Settings.canDrawOverlays(ctx)
            } else {
                true
            }

        fun show(ctx: Context) {
            if (!canDraw(ctx)) return
            ctx.startService(Intent(ctx, QingOverlayService::class.java).setAction(ACTION_SHOW))
        }

        fun hide(ctx: Context) {
            ctx.startService(Intent(ctx, QingOverlayService::class.java).setAction(ACTION_HIDE))
        }

        fun updateAccent(ctx: Context, color: Int) {
            currentAccentColor = color
            if (isRunning.get()) {
                ctx.startService(
                    Intent(ctx, QingOverlayService::class.java)
                        .setAction(ACTION_UPDATE_ACCENT)
                        .putExtra(EXTRA_ACCENT_COLOR, color)
                )
            }
        }

        fun notifyBreakpointCount(count: Int) {
            latestBpCount = count
            activeInstance?.mainHandler?.post {
                activeInstance?.refreshBpVisual()
            }
        }

        fun refreshLocale(ctx: Context) {
            if (!isRunning.get()) return
            activeInstance?.mainHandler?.post {
                activeInstance?.refreshLocaleTexts()
                activeInstance?.fetchSnapshotAsync()
            }
        }
    }

    private lateinit var wm: WindowManager
    private lateinit var layoutParams: WindowManager.LayoutParams
    private var rootView: LinearLayout? = null
    private var pillRow: LinearLayout? = null
    private var statusDot: View? = null
    private var countText: TextView? = null
    private var bpBadge: TextView? = null
    private var toggleBtn: TextView? = null
    private var expandPanel: LinearLayout? = null
    private var recentListBox: LinearLayout? = null
    private var summaryText: TextView? = null
    private var openChip: TextView? = null
    private var bpChip: TextView? = null
    private var closeChip: TextView? = null

    private var expanded = false
    private var bpPulseOn = false

    private val mainHandler = Handler(Looper.getMainLooper())
    private val ioExec = Executors.newSingleThreadExecutor()

    private val pollTask = object : Runnable {
        override fun run() {
            if (!isRunning.get()) return
            fetchSnapshotAsync()
            mainHandler.postDelayed(this, 1200)
        }
    }

    private val bpPulseTask = object : Runnable {
        override fun run() {
            if (!isRunning.get()) return
            if (latestBpCount > 0) {
                bpPulseOn = !bpPulseOn
                refreshBpVisual()
            }
            mainHandler.postDelayed(this, 520)
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        wm = getSystemService(Context.WINDOW_SERVICE) as WindowManager
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        if (isRunning.get() && QingPrefs.getAppLocale(this) == "system") {
            refreshLocaleTexts()
            fetchSnapshotAsync()
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_HIDE -> {
                removeOverlay()
                stopSelf()
                return START_NOT_STICKY
            }
            ACTION_UPDATE_ACCENT -> {
                currentAccentColor = intent.getIntExtra(EXTRA_ACCENT_COLOR, currentAccentColor)
                refreshVisualState(QingVpnService.running.get(), null, emptyList())
                return START_STICKY
            }
            else -> {
                if (!canDraw(this)) {
                    stopSelf()
                    return START_NOT_STICKY
                }
                showOverlay()
                return START_STICKY
            }
        }
    }

    override fun onDestroy() {
        removeOverlay()
        ioExec.shutdownNow()
        super.onDestroy()
    }

    private fun dp(v: Float): Int =
        TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, resources.displayMetrics).toInt()

    private fun showOverlay() {
        if (rootView != null) {
            refreshVisualState(QingVpnService.running.get(), null, emptyList())
            return
        }

        val type = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY
        } else {
            @Suppress("DEPRECATION")
            WindowManager.LayoutParams.TYPE_PHONE
        }

        layoutParams = WindowManager.LayoutParams(
            WindowManager.LayoutParams.WRAP_CONTENT,
            WindowManager.LayoutParams.WRAP_CONTENT,
            type,
            WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,
            PixelFormat.TRANSLUCENT,
        ).apply {
            gravity = Gravity.TOP or Gravity.START
            x = dp(12f)
            y = dp(110f)
        }

        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            background = GradientDrawable().apply {
                setColor(Color.parseColor("#E61A1D24"))
                cornerRadius = dp(18f).toFloat()
                setStroke(dp(1f), Color.parseColor("#38FFFFFF"))
            }
            elevation = dp(8f).toFloat()
            setPadding(dp(10f), dp(7f), dp(10f), dp(7f))
        }

        val pill = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }

        val dot = View(this).apply {
            layoutParams = LinearLayout.LayoutParams(dp(9f), dp(9f)).apply {
                marginEnd = dp(7f)
            }
        }

        val bp = TextView(this).apply {
            textSize = 11f
            setTypeface(typeface, Typeface.BOLD)
            setTextColor(Color.WHITE)
            setPadding(dp(6f), dp(2f), dp(6f), dp(2f))
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply {
                marginEnd = dp(6f)
            }
            setOnClickListener { openMainApp("breakpoint") }
        }

        val count = TextView(this).apply {
            text = "Qing · 0"
            textSize = 12.5f
            setTypeface(typeface, Typeface.BOLD)
            setTextColor(Color.WHITE)
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply {
                marginEnd = dp(8f)
            }
        }

        val toggle = TextView(this).apply {
            text = if (QingVpnService.running.get()) {
                QingLocaleHelper.getString(this@QingOverlayService, R.string.overlay_action_stop)
            } else {
                QingLocaleHelper.getString(this@QingOverlayService, R.string.overlay_action_capture)
            }
            textSize = 11f
            setTypeface(typeface, Typeface.BOLD)
            setPadding(dp(8f), dp(3f), dp(8f), dp(3f))
            setOnClickListener { toggleCaptureFromOverlay() }
        }

        pill.addView(dot)
        pill.addView(bp)
        pill.addView(count)
        pill.addView(toggle)
        root.addView(pill)

        // 展开面板（默认隐藏，点击胶囊展开）
        val panel = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            visibility = View.GONE
            setPadding(0, dp(8f), 0, dp(2f))
        }

        val summary = TextView(this).apply {
            text = QingLocaleHelper.getString(this@QingOverlayService, R.string.overlay_waiting_traffic)
            textSize = 11f
            setTextColor(Color.parseColor("#B8C0CC"))
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        panel.addView(summary)

        val recentBox = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(0, dp(6f), 0, dp(6f))
        }
        panel.addView(recentBox)

        val actions = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }

        fun makeActionChip(label: String, bgHex: String, fgColor: Int, onClick: () -> Unit): TextView {
            return TextView(this).apply {
                text = label
                textSize = 11f
                setTypeface(typeface, Typeface.BOLD)
                setTextColor(fgColor)
                setPadding(dp(9f), dp(4f), dp(9f), dp(4f))
                background = GradientDrawable().apply {
                    setColor(Color.parseColor(bgHex))
                    cornerRadius = dp(10f).toFloat()
                }
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply {
                    marginEnd = dp(6f)
                }
                setOnClickListener { onClick() }
            }
        }

        val oChip = makeActionChip(
            QingLocaleHelper.getString(this, R.string.overlay_action_open_app),
            "#33FFFFFF",
            Color.WHITE,
        ) { openMainApp("") }
        val bChip = makeActionChip(
            QingLocaleHelper.getString(this, R.string.overlay_action_breakpoint),
            "#33EF4444",
            Color.parseColor("#FCA5A5"),
        ) { openMainApp("breakpoint") }
        val cChip = makeActionChip(
            QingLocaleHelper.getString(this, R.string.overlay_action_close),
            "#26FFFFFF",
            Color.parseColor("#CBD5E1"),
        ) {
            removeOverlay()
            stopSelf()
        }
        openChip = oChip
        bpChip = bChip
        closeChip = cChip
        actions.addView(oChip)
        actions.addView(bChip)
        actions.addView(cChip)
        panel.addView(actions)
        root.addView(panel)

        // 支持拖拽与点击展开/收起
        var downRawX = 0f
        var downRawY = 0f
        var startX = 0
        var startY = 0
        var moved = false

        pill.setOnTouchListener { _, event ->
            when (event.action) {
                MotionEvent.ACTION_DOWN -> {
                    downRawX = event.rawX
                    downRawY = event.rawY
                    startX = layoutParams.x
                    startY = layoutParams.y
                    moved = false
                    true
                }
                MotionEvent.ACTION_MOVE -> {
                    val dx = (event.rawX - downRawX).toInt()
                    val dy = (event.rawY - downRawY).toInt()
                    if (abs(dx) > dp(4f) || abs(dy) > dp(4f)) {
                        moved = true
                    }
                    layoutParams.x = startX + dx
                    layoutParams.y = startY + dy
                    try {
                        wm.updateViewLayout(root, layoutParams)
                    } catch (_: Exception) {
                    }
                    true
                }
                MotionEvent.ACTION_UP -> {
                    if (!moved) {
                        expanded = !expanded
                        expandPanel?.visibility = if (expanded) View.VISIBLE else View.GONE
                    }
                    true
                }
                else -> false
            }
        }

        rootView = root
        pillRow = pill
        statusDot = dot
        countText = count
        bpBadge = bp
        toggleBtn = toggle
        expandPanel = panel
        recentListBox = recentBox
        summaryText = summary

        try {
            wm.addView(root, layoutParams)
            isRunning.set(true)
            activeInstance = this
            QingVpnService.notifyStateChanged(this)
            refreshVisualState(QingVpnService.running.get(), null, emptyList())
            mainHandler.removeCallbacks(pollTask)
            mainHandler.removeCallbacks(bpPulseTask)
            mainHandler.post(pollTask)
            mainHandler.postDelayed(bpPulseTask, 500)
        } catch (_: Exception) {
            rootView = null
            isRunning.set(false)
            QingVpnService.notifyStateChanged(this)
            stopSelf()
        }
    }

    private fun removeOverlay() {
        mainHandler.removeCallbacks(pollTask)
        mainHandler.removeCallbacks(bpPulseTask)
        rootView?.let { v ->
            try {
                wm.removeView(v)
            } catch (_: Exception) {
            }
        }
        rootView = null
        activeInstance = null
        if (isRunning.getAndSet(false)) {
            QingVpnService.notifyStateChanged(this)
        }
    }

    private fun toggleCaptureFromOverlay() {
        if (QingVpnService.running.get()) {
            QingVpnService.stopService(this)
            return
        }
        val prepare = VpnService.prepare(this)
        if (prepare == null) {
            CollabControlClient.startCaptureWithDesktopWakeup(this)
        } else {
            val intent = Intent(this, VpnPermissionActivity::class.java)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            startActivity(intent)
        }
    }

    private fun openMainApp(route: String) {
        val intent = Intent(this, MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        if (route.isNotEmpty()) {
            intent.putExtra(MainActivity.EXTRA_OPEN_ROUTE, route)
        }
        startActivity(intent)
    }

    private fun fetchSnapshotAsync() {
        ioExec.execute {
            val capturing = QingVpnService.running.get()
            val isCollab = QingPrefs.getMode(applicationContext) == QingPrefs.MODE_COLLABORATIVE
            var totalFlows = 0
            val recent = mutableListOf<String>()
            var bpCount = if (isCollab) 0 else latestBpCount
            var collabState = ""

            try {
                val snap = QingVpnService.buildStateSnapshot(applicationContext)
                collabState = (snap["collabState"] as? String).orEmpty()
                if (isCollab) {
                    // 协同模式流量直达桌面端，本机内核无流量记录，改用 TUN 实际转发连接总数展示。
                    totalFlows = ((snap["totalConns"] as? Number)?.toInt() ?: 0)
                    bpCount = 0
                } else {
                    val apiAddr = (snap["apiAddr"] as? String).orEmpty().ifEmpty { "127.0.0.1:19001" }

                    // 从 /api/stats 获取真实会话总数，避免 /api/flows?limit=N 截断导致计数封顶。
                    val cStats = (URL("http://$apiAddr/api/stats?by=status&top=1").openConnection(java.net.Proxy.NO_PROXY) as HttpURLConnection).apply {
                        connectTimeout = 900
                        readTimeout = 900
                    }
                    try {
                        if (cStats.responseCode == 200) {
                            val j = JSONObject(cStats.inputStream.bufferedReader().readText())
                            totalFlows = j.optInt("totalFlows", 0)
                        }
                    } finally {
                        cStats.disconnect()
                    }

                    // 仅拉取最近 4 条用于展开态预览，减少序列化与传输开销。
                    val c1 = (URL("http://$apiAddr/api/flows?limit=4").openConnection(java.net.Proxy.NO_PROXY) as HttpURLConnection).apply {
                        connectTimeout = 900
                        readTimeout = 900
                    }
                    try {
                        if (c1.responseCode == 200) {
                            val txt = c1.inputStream.bufferedReader().readText()
                            val arr: JSONArray? = if (txt.trimStart().startsWith("[")) {
                                JSONArray(txt)
                            } else {
                                JSONObject(txt).optJSONArray("flows")
                            }
                            if (arr != null) {
                                if (totalFlows < arr.length()) {
                                    totalFlows = arr.length()
                                }
                                for (i in (arr.length() - 1) downTo 0) {
                                    val f = arr.optJSONObject(i) ?: continue
                                    val m = f.optString("method", "REQ")
                                    val sc = f.optInt("statusCode", 0)
                                    val host = f.optString("host", "")
                                    val path = f.optString("path", "/")
                                    val scTxt = if (sc > 0) sc.toString() else "…"
                                    recent.add("$m $scTxt $host$path")
                                }
                            }
                        }
                    } finally {
                        c1.disconnect()
                    }

                    // 拉取挂起断点数
                    val c2 = (URL("http://$apiAddr/api/breakpoints/pending?lite=1").openConnection(java.net.Proxy.NO_PROXY) as HttpURLConnection).apply {
                        connectTimeout = 900
                        readTimeout = 900
                    }
                    try {
                        if (c2.responseCode == 200) {
                            val j = JSONObject(c2.inputStream.bufferedReader().readText())
                            bpCount = j.optInt("count", 0)
                        }
                    } finally {
                        c2.disconnect()
                    }
                }
            } catch (_: Exception) {
            }

            latestBpCount = bpCount
            mainHandler.post {
                refreshVisualState(capturing, totalFlows, recent, collabState)
            }
        }
    }

    private fun refreshLocaleTexts() {
        openChip?.text = QingLocaleHelper.getString(this, R.string.overlay_action_open_app)
        bpChip?.text = QingLocaleHelper.getString(this, R.string.overlay_action_breakpoint)
        closeChip?.text = QingLocaleHelper.getString(this, R.string.overlay_action_close)
    }

    private fun refreshVisualState(
        capturing: Boolean,
        flowCount: Int?,
        recent: List<String>,
        collabState: String = "",
    ) {
        val isCollab = QingPrefs.getMode(this) == QingPrefs.MODE_COLLABORATIVE
        val dotColor = when {
            !capturing -> Color.parseColor("#94A3B8")
            isCollab && (collabState == "unreachable" || collabState == "token_invalid") -> Color.parseColor("#EF4444")
            isCollab && (collabState == "desktop_stopped" || collabState == "reconnecting" || collabState == "connecting") -> Color.parseColor("#F59E0B")
            else -> Color.parseColor("#22C55E")
        }
        statusDot?.background = GradientDrawable().apply {
            shape = GradientDrawable.OVAL
            setColor(dotColor)
        }

        val modeLabel = if (isCollab) QingLocaleHelper.getString(this, R.string.overlay_mode_collab) else "Qing"
        if (flowCount != null) {
            countText?.text = "$modeLabel · $flowCount"
        }

        val accent = currentAccentColor
        val darkInk = isLightColor(accent)
        toggleBtn?.apply {
            text = if (capturing) {
                QingLocaleHelper.getString(this@QingOverlayService, R.string.overlay_action_stop)
            } else {
                QingLocaleHelper.getString(this@QingOverlayService, R.string.overlay_action_start)
            }
            setTextColor(if (capturing) Color.WHITE else if (darkInk) Color.parseColor("#111318") else Color.WHITE)
            background = GradientDrawable().apply {
                setColor(if (capturing) Color.parseColor("#E0383E") else accent)
                cornerRadius = dp(10f).toFloat()
            }
        }

        summaryText?.text = if (capturing) {
            if (isCollab) {
                val addr = QingPrefs.getCollabAddr(this)
                when (collabState) {
                    "connecting" -> QingLocaleHelper.getString(this, R.string.overlay_summary_connecting, addr)
                    "reconnecting" -> QingLocaleHelper.getString(this, R.string.overlay_summary_reconnecting, addr)
                    "desktop_stopped" -> QingLocaleHelper.getString(this, R.string.overlay_summary_desktop_stopped)
                    "unreachable", "token_invalid" -> QingLocaleHelper.getString(this, R.string.overlay_summary_collab_error)
                    else -> QingLocaleHelper.getString(this, R.string.overlay_summary_collab_forwarding, addr)
                }
            } else {
                QingLocaleHelper.getString(this, R.string.overlay_summary_local_running)
            }
        } else {
            QingLocaleHelper.getString(this, R.string.overlay_summary_idle)
        }

        if (expanded) {
            recentListBox?.let { box ->
                box.removeAllViews()
                if (isCollab) {
                    box.addView(TextView(this).apply {
                        text = QingLocaleHelper.getString(this@QingOverlayService, R.string.overlay_recent_collab_hint)
                        textSize = 11f
                        setTextColor(Color.parseColor("#7D8590"))
                    })
                } else if (recent.isEmpty()) {
                    box.addView(TextView(this).apply {
                        text = QingLocaleHelper.getString(this@QingOverlayService, R.string.overlay_recent_empty)
                        textSize = 11f
                        setTextColor(Color.parseColor("#7D8590"))
                    })
                } else {
                    for (line in recent) {
                        box.addView(TextView(this).apply {
                            text = line
                            textSize = 11f
                            setTextColor(Color.parseColor("#E6EDF3"))
                            maxLines = 1
                            ellipsize = TextUtils.TruncateAt.END
                            maxWidth = dp(220f)
                            setPadding(0, dp(2f), 0, dp(2f))
                        })
                    }
                }
            }
        }

        refreshBpVisual()
    }

    private fun refreshBpVisual() {
        val badge = bpBadge ?: return
        val c = latestBpCount
        if (c <= 0) {
            badge.visibility = View.GONE
            return
        }
        badge.visibility = View.VISIBLE
        badge.text = "BP $c"
        badge.background = GradientDrawable().apply {
            setColor(if (bpPulseOn) Color.parseColor("#EF4444") else Color.parseColor("#F59E0B"))
            cornerRadius = dp(9f).toFloat()
        }
    }

    private fun isLightColor(color: Int): Boolean {
        val r = Color.red(color) / 255.0
        val g = Color.green(color) / 255.0
        val b = Color.blue(color) / 255.0
        return (0.299 * r + 0.587 * g + 0.114 * b) > 0.62
    }
}
