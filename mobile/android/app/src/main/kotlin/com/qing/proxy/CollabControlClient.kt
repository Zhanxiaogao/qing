package com.qing.proxy

import android.content.Context
import android.os.Handler
import android.os.Looper
import android.widget.Toast
import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

/**
 * 移动端与桌面端协同控制通道的共享客户端：
 * - 所有局域网控制请求统一经由 NetworkMonitor.openLanAwareConnection 发出（优先走物理 Wi-Fi/有线网卡并强制 NO_PROXY），
 *   彻底解决手机 Wi-Fi + 蜂窝双开或系统代理干扰导致的无法连接桌面端；
 * - 桌面端 DHCP 换 IP 或多网卡选错时，自动通过局域网 UDP 发现 + 证书 SHA-256 指纹精准寻回新地址并无缝重连；
 * - 供主界面、状态栏磁贴、悬浮窗、通知栏一键重连与 VPN 后台守护共同复用。
 */
object CollabControlClient {
    private val exec = Executors.newSingleThreadExecutor()
    private val mainHandler = Handler(Looper.getMainLooper())
    private val waking = AtomicBoolean(false)

    data class WakeupResult(
        val ok: Boolean,
        val capturing: Boolean = false,
        val proxyPort: Int = 0,
        val uiPort: Int = 0,
        val instanceId: String = "",
        val statusCode: Int = 0,
        val needsRePair: Boolean = false,
        val rediscovered: Boolean = false,
        val newProxyAddr: String = "",
        val newControlAddr: String = "",
        val error: String = "",
    )

    data class RediscoveredDesktop(
        val proxyAddr: String,
        val controlAddr: String,
        val name: String,
        val capturing: Boolean,
        val caSha256: String,
        val caHashFile: String,
        val proxyPort: Int,
        val uiPort: Int,
    )

    fun replacePort(rawAddr: String, port: Int): String {
        var s = rawAddr.trim()
        if (s.isEmpty()) return ""
        val schemeIdx = s.indexOf("://")
        if (schemeIdx >= 0) s = s.substring(schemeIdx + 3)
        val slashIdx = s.indexOf('/')
        if (slashIdx >= 0) s = s.substring(0, slashIdx)
        val qIdx = s.indexOf('?')
        if (qIdx >= 0) s = s.substring(0, qIdx)
        if (s.isEmpty()) return ""
        val host = if (s.startsWith("[")) {
            val closeIdx = s.indexOf(']')
            if (closeIdx > 1) s.substring(1, closeIdx) else s.substring(1)
        } else {
            val firstColon = s.indexOf(':')
            val lastColon = s.lastIndexOf(':')
            if (firstColon != -1 && firstColon != lastColon) {
                s
            } else if (lastColon > 0) {
                s.substring(0, lastColon)
            } else {
                s
            }
        }.trim()
        if (host.isEmpty()) return ""
        return if (host.contains(':')) "[$host]:$port" else "$host:$port"
    }

    fun requestDesktopStartCapture(controlAddr: String, token: String = "", ctx: Context? = null): WakeupResult {
        val clean = controlAddr.trim()
            .removePrefix("http://")
            .removePrefix("https://")
            .substringBefore("/")
            .substringBefore("?")
            .trim()
        if (clean.isEmpty()) {
            return WakeupResult(
                ok = false,
                error = if (ctx != null) QingLocaleHelper.getString(ctx, R.string.collab_err_empty_ctrl)
                else "Desktop control address is empty. Configure it in the Collab tab first.",
            )
        }
        val cleanToken = token.trim()
        return try {
            val url = URL("http://$clean/qing/collab/start-capture")
            val (code, body) = NetworkMonitor.executeLanAwareHttp(
                url,
                connectTimeoutMs = 4500,
                readTimeoutMs = 6000,
            ) { conn ->
                conn.requestMethod = "POST"
                conn.doOutput = true
                conn.setRequestProperty("Content-Type", "application/json")
                if (cleanToken.isNotEmpty()) {
                    conn.setRequestProperty("X-Qing-Collab-Token", cleanToken)
                }
                conn.outputStream.use { it.write("{}".toByteArray(Charsets.UTF_8)) }
                val c = conn.responseCode
                val b = (if (c in 200..299) conn.inputStream else conn.errorStream)
                    ?.bufferedReader(Charsets.UTF_8)?.use { it.readText() } ?: ""
                c to b
            }
            if (code in 200..299) {
                val j = try {
                    JSONObject(body)
                } catch (_: Exception) {
                    JSONObject()
                }
                WakeupResult(
                    ok = j.optBoolean("ok", true),
                    capturing = j.optBoolean("capturing", true),
                    proxyPort = j.optInt("proxyPort", 0),
                    uiPort = j.optInt("uiPort", 0),
                    instanceId = j.optString("instanceId", ""),
                    statusCode = code,
                    error = j.optString("error", ""),
                )
            } else {
                val serverErr = extractServerError(body)
                when (code) {
                    401 -> WakeupResult(
                        ok = false,
                        statusCode = 401,
                        needsRePair = true,
                        error = serverErr.ifEmpty {
                            if (ctx != null) QingLocaleHelper.getString(ctx, R.string.collab_err_token_expired_401)
                            else "Desktop pairing token expired or version mismatch (HTTP 401). Re-pair in the Collab tab."
                        },
                    )
                    403 -> WakeupResult(
                        ok = false,
                        statusCode = 403,
                        error = if (serverErr.isNotEmpty()) {
                            if (ctx != null) QingLocaleHelper.getString(ctx, R.string.collab_err_forbidden_detail, serverErr)
                            else "Desktop denied access (HTTP 403): $serverErr"
                        } else {
                            if (ctx != null) QingLocaleHelper.getString(ctx, R.string.collab_err_forbidden_lan)
                            else "Desktop denied access (HTTP 403). Make sure both devices are on the same LAN."
                        },
                    )
                    else -> WakeupResult(
                        ok = false,
                        statusCode = code,
                        error = if (serverErr.isNotEmpty()) {
                            if (ctx != null) QingLocaleHelper.getString(ctx, R.string.collab_err_remote_start_detail, code, serverErr)
                            else "Failed to start desktop capture remotely (HTTP $code): $serverErr"
                        } else {
                            if (ctx != null) QingLocaleHelper.getString(ctx, R.string.collab_err_remote_start_http, code)
                            else "Failed to start desktop capture remotely: HTTP $code"
                        },
                    )
                }
            }
        } catch (e: Exception) {
            val hint = e.message ?: if (ctx != null) QingLocaleHelper.getString(ctx, R.string.collab_err_check_lan_hint)
                else "Ensure desktop qing is running on the same LAN"
            WakeupResult(
                ok = false,
                error = if (ctx != null) QingLocaleHelper.getString(ctx, R.string.collab_err_unreachable_fmt, clean, hint)
                else "Cannot reach desktop ($clean): $hint",
            )
        }
    }

    /**
     * 通过局域网 UDP 发现自动寻回已配对的同一台桌面端（应对电脑切 Wi-Fi / DHCP 换 IP / 休眠唤醒换地址）：
     * 1. 优先按 caSha256 证书指纹精确匹配（向下兼容旧版桌面端：发现回包缺指纹时自动补一次 /qing/ping 取指纹）；
     * 2. 若本地尚未记录指纹但局域网仅发现唯一同名主机，返回候选供后续 token 鉴权验证。
     */
    fun tryRediscoverActiveDesktop(
        ctx: Context,
        expectedSha256: String,
        expectedName: String,
        currentControlAddr: String,
        timeoutMs: Int = 1200,
    ): RediscoveredDesktop? {
        val normWantSha = expectedSha256.trim().replace(":", "").uppercase()
        val normWantName = expectedName.trim()
        return try {
            QingVpnService.ensureCoreStarted(ctx.applicationContext)
            val raw = QingCoreJni.nativeDiscoverDesktops(timeoutMs)
            val root = JSONObject(raw)
            val arr = root.optJSONArray("desktops") ?: JSONArray()
            if (arr.length() == 0) return null

            var nameOnlyCandidate: RediscoveredDesktop? = null
            var nameOnlyCount = 0

            for (i in 0 until arr.length()) {
                val item = arr.optJSONObject(i) ?: continue
                val host = item.optString("host", "").trim()
                if (host.isEmpty()) continue
                var pPort = item.optInt("proxyPort", 9000).let { if (it > 0) it else 9000 }
                var uPort = item.optInt("uiPort", 9001).let { if (it > 0) it else 9001 }
                var name = item.optString("name", "").trim()
                var capturing = item.optBoolean("capturing", false)
                var sha = item.optString("caSha256", "").trim().replace(":", "").uppercase()
                var hashFile = item.optString("caHashFile", "").trim()

                // 兼容未在 UDP 回包里携带指纹的老版桌面端：补一次轻量 ping 获取指纹。
                if (sha.isEmpty() && normWantSha.isNotEmpty()) {
                    try {
                        val pingRaw = QingCoreJni.nativePingDesktop("$host:$uPort")
                        val pj = JSONObject(pingRaw)
                        if (pj.optBoolean("ok", false)) {
                            val info = pj.optJSONObject("info")
                            if (info != null) {
                                sha = info.optString("caSha256", "").trim().replace(":", "").uppercase()
                                hashFile = info.optString("caHashFile", hashFile).trim()
                                name = info.optString("name", name).trim()
                                capturing = info.optBoolean("capturing", capturing)
                                val pp = info.optInt("proxyPort", 0)
                                val up = info.optInt("uiPort", 0)
                                if (pp > 0) pPort = pp
                                if (up > 0) uPort = up
                            }
                        }
                    } catch (_: Exception) {
                    }
                }

                val candidate = RediscoveredDesktop(
                    proxyAddr = "$host:$pPort",
                    controlAddr = "$host:$uPort",
                    name = name.ifEmpty { host },
                    capturing = capturing,
                    caSha256 = sha,
                    caHashFile = hashFile,
                    proxyPort = pPort,
                    uiPort = uPort,
                )

                if (normWantSha.isNotEmpty() && sha.isNotEmpty() && sha.equals(normWantSha, ignoreCase = true)) {
                    return candidate
                }
                if (normWantSha.isEmpty() && normWantName.isNotEmpty() && name.equals(normWantName, ignoreCase = true)) {
                    nameOnlyCandidate = candidate
                    nameOnlyCount++
                }
            }

            // 仅在唯一匹配且地址确实发生变化时回退同名候选（最终仍须通过配对 token 校验才生效）。
            if (nameOnlyCount == 1 && nameOnlyCandidate != null &&
                !nameOnlyCandidate.controlAddr.equals(currentControlAddr.trim(), ignoreCase = true)
            ) {
                return nameOnlyCandidate
            }
            null
        } catch (_: Exception) {
            null
        }
    }

    /**
     * 带自动寻回的桌面端唤起：
     * 先按既有控制地址直连；若网络层不可达（statusCode == 0），自动在局域网寻回换了 IP 的同台桌面端，
     * 写回新地址并立即完成二次唤起，彻底消除电脑换 IP 后点「开始抓包」反复报错的问题。
     */
    fun requestDesktopStartCaptureWithRediscover(
        ctx: Context,
        controlAddr: String,
        token: String,
    ): WakeupResult {
        val appCtx = ctx.applicationContext
        NetworkMonitor.start(appCtx)
        val first = requestDesktopStartCapture(controlAddr, token, ctx)
        if (first.ok || first.statusCode != 0) {
            if (first.ok && first.proxyPort > 0) {
                QingPrefs.updateActiveDesktopProxyPort(appCtx, first.proxyPort)
            }
            return first
        }

        val active = QingPrefs.getActiveDesktop(appCtx)
        val found = tryRediscoverActiveDesktop(
            ctx = appCtx,
            expectedSha256 = active?.caSha256.orEmpty(),
            expectedName = active?.defaultName.orEmpty(),
            currentControlAddr = controlAddr,
        ) ?: return first

        val retry = requestDesktopStartCapture(found.controlAddr, token, ctx)
        if (!retry.ok) {
            return if (retry.statusCode != 0) retry else first
        }
        val finalProxyPort = if (retry.proxyPort > 0) retry.proxyPort else found.proxyPort
        val finalProxyAddr = replacePort(found.controlAddr, finalProxyPort)
        QingPrefs.updateActiveDesktopEndpoints(
            ctx = appCtx,
            proxyAddr = finalProxyAddr,
            controlAddr = found.controlAddr,
            defaultName = found.name,
            caSha256 = found.caSha256,
            caHashFile = found.caHashFile,
        )
        return retry.copy(
            proxyPort = finalProxyPort,
            uiPort = if (retry.uiPort > 0) retry.uiPort else found.uiPort,
            rediscovered = true,
            newProxyAddr = finalProxyAddr,
            newControlAddr = found.controlAddr,
        )
    }

    /**
     * 供状态栏磁贴、悬浮窗与 VPN 授权回调复用：
     * - 单体模式或通用外部代理直接启动 VPN；
     * - Qing 协同模式先软尝试远程唤起桌面端抓包（含自动寻回新 IP 与同步监听端口），
     *   即使唤起失败也不阻塞启动 VPN，直接按已配置代理端口转发。
     */
    fun startCaptureWithDesktopWakeup(
        ctx: Context,
        onComplete: ((ok: Boolean, error: String?) -> Unit)? = null,
    ) {
        val appCtx = ctx.applicationContext
        NetworkMonitor.start(appCtx)
        if (QingPrefs.getMode(appCtx) != QingPrefs.MODE_COLLABORATIVE) {
            QingVpnService.startService(appCtx)
            onComplete?.invoke(true, null)
            return
        }

        val proxyAddr = QingPrefs.getCollabAddr(appCtx).trim()
        if (proxyAddr.isBlank()) {
            val msg = QingLocaleHelper.getString(appCtx, R.string.collab_err_unconfigured_addr)
            notifyFailure(appCtx, QingLocaleHelper.getString(appCtx, R.string.collab_title_start_failed), msg, needsRePair = false)
            onComplete?.invoke(false, msg)
            return
        }

        val active = QingPrefs.getActiveDesktop(appCtx)
        if (active != null && !active.isQingDesktop) {
            QingVpnService.clearCollabAlertNotification(appCtx)
            QingVpnService.startService(appCtx)
            onComplete?.invoke(true, null)
            return
        }

        val ctrlAddr = QingPrefs.getCollabApiAddr(appCtx)
            .ifBlank { replacePort(proxyAddr, 9001) }
        val token = QingPrefs.getCollabToken(appCtx)
        if (ctrlAddr.isBlank()) {
            QingVpnService.startService(appCtx)
            onComplete?.invoke(true, null)
            return
        }

        if (!waking.compareAndSet(false, true)) {
            return
        }
        exec.execute {
            try {
                val res = requestDesktopStartCaptureWithRediscover(appCtx, ctrlAddr, token)
                if (res.ok) {
                    QingVpnService.clearCollabAlertNotification(appCtx)
                }
                QingVpnService.startService(appCtx)
                mainHandler.post { onComplete?.invoke(true, null) }
            } finally {
                waking.set(false)
            }
        }
    }

    private fun extractServerError(body: String): String {
        val trimmed = body.trim()
        if (trimmed.isEmpty()) return ""
        return try {
            val j = JSONObject(trimmed)
            j.optString("error", "").trim().ifEmpty { trimmed.take(160) }
        } catch (_: Exception) {
            trimmed.take(160)
        }
    }

    private fun notifyFailure(ctx: Context, title: String, msg: String, needsRePair: Boolean) {
        QingVpnService.showCollabAlertNotification(ctx, title, msg, needsRePair)
        mainHandler.post {
            try {
                Toast.makeText(ctx, msg, Toast.LENGTH_LONG).show()
            } catch (_: Exception) {
            }
        }
    }
}
