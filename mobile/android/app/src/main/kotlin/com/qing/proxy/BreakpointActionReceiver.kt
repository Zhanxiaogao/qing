package com.qing.proxy

import android.app.NotificationManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.util.Log
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder
import java.util.concurrent.Executors

/**
 * 接收后台高优断点通知上的「放行」「中止」按钮动作，直接回调嵌入式 Go 内核 /api/breakpoints/resolve。
 */
class BreakpointActionReceiver : BroadcastReceiver() {

    companion object {
        private const val TAG = "BreakpointActionRcv"
        const val ACTION_RESUME = "com.qing.proxy.BP_ACTION_RESUME"
        const val ACTION_ABORT = "com.qing.proxy.BP_ACTION_ABORT"
        const val EXTRA_BP_ID = "bp_id"
        const val EXTRA_NOTIF_ID = "notif_id"

        private val exec = Executors.newSingleThreadExecutor()
    }

    override fun onReceive(context: Context, intent: Intent) {
        val bpId = intent.getStringExtra(EXTRA_BP_ID) ?: return
        val notifId = intent.getIntExtra(EXTRA_NOTIF_ID, 0)
        val resolveAction = when (intent.action) {
            ACTION_ABORT -> "abort"
            ACTION_RESUME -> "resume"
            else -> return
        }

        val pendingResult = goAsync()
        exec.execute {
            try {
                val snap = QingVpnService.buildStateSnapshot(context.applicationContext)
                val apiAddr = (snap["apiAddr"] as? String).orEmpty().ifEmpty { "127.0.0.1:19001" }
                val encId = URLEncoder.encode(bpId, "UTF-8")
                val conn = (URL("http://$apiAddr/api/breakpoints/resolve?id=$encId").openConnection(java.net.Proxy.NO_PROXY) as HttpURLConnection).apply {
                    requestMethod = "POST"
                    connectTimeout = 3000
                    readTimeout = 3000
                    doOutput = true
                    setRequestProperty("Content-Type", "application/json; charset=utf-8")
                }
                try {
                    val body = """{"action":"$resolveAction","noEdits":true}""".toByteArray(Charsets.UTF_8)
                    conn.outputStream.use { it.write(body) }
                    val code = conn.responseCode
                    Log.i(TAG, "Resolved breakpoint $bpId ($resolveAction) => HTTP $code")
                } finally {
                    conn.disconnect()
                }
                if (notifId != 0) {
                    val nm = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
                    nm.cancel(notifId)
                }
                QingVpnService.onBreakpointResolvedExternally(context.applicationContext, bpId)
            } catch (e: Exception) {
                Log.w(TAG, "Failed to resolve breakpoint $bpId: ${e.message}")
            } finally {
                pendingResult.finish()
            }
        }
    }
}
