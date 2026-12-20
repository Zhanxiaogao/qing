package com.qing.proxy

import android.content.Context
import android.os.Build
import android.util.Log
import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.util.Collections
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit

/**
 * 全局应用名称与图标增量同步引擎（低功耗 · 高稳定 · 一次操作全局生效）：
 * 1. 先查目标端 POST /qing/appinfo/missing 仅同步缺失包名（两端已持久化时 0 字节零传输）；
 * 2. 分批原子推送（每批 ≤35 个应用 / ≤420KB，单条同时携带 label+64x64 图标，绝不超 8MB 且消除先 404 竞态）；
 * 3. 流量捕获时通过 onPackageObserved O(1) 判定，遇到未收录的新包名或系统服务包时 350ms 防抖自动单条补推；
 * 4. 失败自动退避冷却避免后台空转耗电，支持手动强制全量刷新。
 */
object AppSyncManager {
    private const val TAG = "AppSyncManager"
    private const val BATCH_MAX_ITEMS = 35
    private const val BATCH_MAX_BYTES = 420 * 1024
    private const val FAIL_COOLDOWN_MS = 3_000L
    private const val MAX_INITIAL_RETRIES = 24
    private const val RETRY_BASE_MS = 1_500L
    private const val RETRY_MAX_MS = 10_000L

    private val syncExec = Executors.newSingleThreadExecutor { r ->
        Thread(r, "qing-app-sync").apply { isDaemon = true }
    }
    private val demandSched = Executors.newSingleThreadScheduledExecutor { r ->
        Thread(r, "qing-app-demand").apply { isDaemon = true }
    }

    // targetAddr -> 已确认同步到该目标端的包名集合
    private val syncedByTarget = ConcurrentHashMap<String, MutableSet<String>>()
    // targetAddr -> 桌面端最近一次返回的进程实例 ID（用于感知桌面重启并失效旧同步集）
    private val targetInstanceIds = ConcurrentHashMap<String, String>()
    // targetAddr -> 本轮抓包是否已完成至少一次成功的初始差异同步
    private val syncedInitialTargets = ConcurrentHashMap.newKeySet<String>()
    // targetAddr -> 正在排队的按需补推包名
    private val pendingByTarget = ConcurrentHashMap<String, MutableSet<String>>()
    // targetAddr|pkg -> 最近一次推送失败时间戳（冷却防空转）
    private val failedCooldown = ConcurrentHashMap<String, Long>()
    // targetAddr -> 正在进行的同步防重标记
    private val inFlightTargets = ConcurrentHashMap.newKeySet<String>()
    private val scheduledTasks = ConcurrentHashMap<String, ScheduledFuture<*>>()
    private val retryTasks = ConcurrentHashMap<String, ScheduledFuture<*>>()

    fun cancelRetries() {
        val it = retryTasks.entries.iterator()
        while (it.hasNext()) {
            val e = it.next()
            e.value.cancel(false)
            it.remove()
        }
        syncedInitialTargets.clear()
    }

    fun invalidateTarget(targetAddr: String) {
        val key = normalizeAddr(targetAddr)
        if (key.isEmpty()) {
            syncedByTarget.clear()
            targetInstanceIds.clear()
            syncedInitialTargets.clear()
            failedCooldown.clear()
            cancelRetries()
        } else {
            syncedByTarget.remove(key)
            targetInstanceIds.remove(key)
            syncedInitialTargets.remove(key)
            failedCooldown.keys.removeIf { it.startsWith("$key|") }
            retryTasks.remove(key)?.cancel(false)
        }
    }

    fun syncTargetAsync(
        ctx: Context,
        targetAddr: String,
        delayMs: Long = 0L,
        forceFull: Boolean = false,
    ) {
        scheduleSyncAttempt(ctx.applicationContext, targetAddr, delayMs, forceFull, attempt = 0)
    }

    private fun scheduleSyncAttempt(
        appCtx: Context,
        targetAddr: String,
        delayMs: Long,
        forceFull: Boolean,
        attempt: Int,
    ) {
        val resolved = resolveTargetAddr(appCtx, targetAddr)
        if (resolved.isEmpty()) return
        if (!forceFull && attempt == 0) {
            retryTasks.remove(resolved)?.cancel(false)
            syncedInitialTargets.remove(resolved)
        }
        if (!forceFull && !inFlightTargets.add(resolved)) return

        val task = Runnable {
            var ok = false
            try {
                val res = syncTarget(appCtx, resolved, forceFull = forceFull)
                ok = res["ok"] == true
                if (ok) {
                    syncedInitialTargets.add(resolved)
                    retryTasks.remove(resolved)?.cancel(false)
                    failedCooldown.keys.removeIf { it.startsWith("$resolved|") }
                }
            } catch (e: Exception) {
                Log.w(TAG, "syncTargetAsync($resolved) failed: ${e.message}")
            } finally {
                inFlightTargets.remove(resolved)
            }
            // 先开手机抓包再开电脑抓包时，首次同步会因桌面端尚未就绪而失败；
            // 只要 VPN 仍在运行就按指数退避自动重连补齐，桌面就绪后秒级恢复图标。
            if (!ok && !forceFull && QingVpnService.running.get() && attempt < MAX_INITIAL_RETRIES) {
                val shift = attempt.coerceAtMost(4)
                val nextDelay = (RETRY_BASE_MS shl shift).coerceAtMost(RETRY_MAX_MS)
                val nextTask = demandSched.schedule({
                    retryTasks.remove(resolved)
                    if (QingVpnService.running.get()) {
                        scheduleSyncAttempt(appCtx, resolved, 0L, forceFull = false, attempt = attempt + 1)
                    }
                }, nextDelay, TimeUnit.MILLISECONDS)
                retryTasks.put(resolved, nextTask)?.cancel(false)
            }
        }
        if (delayMs > 0L) {
            val f = demandSched.schedule({ syncExec.execute(task) }, delayMs, TimeUnit.MILLISECONDS)
            if (!forceFull) retryTasks.put(resolved, f)?.cancel(false)
        } else {
            syncExec.execute(task)
        }
    }

    /**
     * 同步执行增量（或强制全量）推送，返回供 UI 提示的统计结果。
     */
    fun syncTarget(
        ctx: Context,
        targetAddr: String,
        forceFull: Boolean = false,
    ): Map<String, Any> {
        val appCtx = ctx.applicationContext
        val addr = resolveTargetAddr(appCtx, targetAddr)
        if (addr.isEmpty()) {
            return mapOf("ok" to false, "error" to QingLocaleHelper.getString(appCtx, R.string.sync_err_empty_target))
        }

        val candidates = AppScanner.collectSyncCandidates(appCtx)
        if (candidates.isEmpty()) {
            return mapOf("ok" to true, "count" to 0, "pushed" to 0, "icons" to 0)
        }

        val syncedSet = syncedByTarget.computeIfAbsent(addr) {
            Collections.newSetFromMap(ConcurrentHashMap())
        }
        if (forceFull) {
            syncedSet.clear()
            failedCooldown.keys.removeIf { it.startsWith("$addr|") }
        }

        val toPush: List<AppScanner.AppRecord> = if (forceFull) {
            candidates
        } else {
            val diff = queryMissingOnTarget(addr, candidates.map { it.pkg })
            when {
                diff.supported && diff.ok -> {
                    handleServerInstance(addr, diff.instanceId)
                    val missingSet = diff.missing.toHashSet()
                    for (c in candidates) {
                        if (!missingSet.contains(c.pkg)) {
                            syncedSet.add(c.pkg)
                        }
                    }
                    candidates.filter { missingSet.contains(it.pkg) }
                }
                !diff.supported -> {
                    // 兼容老版桌面端（无 /qing/appinfo/missing）：仅推本地未记录为已同步的项
                    candidates.filter { !syncedSet.contains(it.pkg) }
                }
                else -> {
                    return mapOf("ok" to false, "error" to (diff.error.ifEmpty { QingLocaleHelper.getString(appCtx, R.string.sync_err_unreachable, addr) }))
                }
            }
        }

        if (toPush.isEmpty()) {
            return mapOf(
                "ok" to true,
                "count" to candidates.size,
                "pushed" to 0,
                "icons" to candidates.size,
                "alreadySynced" to true,
            )
        }

        return pushRecordsChunked(appCtx, addr, toPush, forceRefreshIcons = forceFull)
    }

    /**
     * 抓包热路径回调（由 QingVpnService.queryPackage 调用）：
     * - 绝大多数情况下仅做 O(1) 内存集合查询即返回，零分配、零锁竞争、零功耗；
     * - 遇到目标端尚未收录的新包名（含冷门系统服务或新装 App）时，350ms 防抖合批补推。
     */
    fun onPackageObserved(ctx: Context, pkg: String) {
        if (pkg.isEmpty()) return
        val appCtx = ctx.applicationContext
        val addr = resolveActiveTargetAddr(appCtx)
        if (addr.isEmpty()) return

        val syncedSet = syncedByTarget[addr]
        if (syncedSet != null && syncedSet.contains(pkg)) return

        val failKey = "$addr|$pkg"
        val lastFail = failedCooldown[failKey]
        if (lastFail != null && System.currentTimeMillis() - lastFail < FAIL_COOLDOWN_MS) {
            return
        }

        val pending = pendingByTarget.computeIfAbsent(addr) {
            Collections.newSetFromMap(ConcurrentHashMap())
        }
        if (!pending.add(pkg)) return

        scheduledTasks.compute(addr) { _, existing ->
            if (existing != null && !existing.isDone) {
                existing
            } else {
                demandSched.schedule({
                    scheduledTasks.remove(addr)
                    syncExec.execute { flushDemandForTarget(appCtx, addr) }
                }, 350L, TimeUnit.MILLISECONDS)
            }
        }
    }

    private fun flushDemandForTarget(ctx: Context, addr: String) {
        val pending = pendingByTarget[addr] ?: return
        val pkgs = ArrayList<String>()
        val iter = pending.iterator()
        while (iter.hasNext()) {
            val p = iter.next()
            iter.remove()
            val synced = syncedByTarget[addr]
            if (synced == null || !synced.contains(p)) {
                pkgs.add(p)
            }
        }
        if (pkgs.isEmpty()) return

        val targetPkgs = if (pkgs.size >= 4) {
            val diff = queryMissingOnTarget(addr, pkgs)
            if (diff.supported && diff.ok) {
                handleServerInstance(addr, diff.instanceId)
                val syncedSet = syncedByTarget.computeIfAbsent(addr) {
                    Collections.newSetFromMap(ConcurrentHashMap())
                }
                val miss = diff.missing.toHashSet()
                for (p in pkgs) {
                    if (!miss.contains(p)) syncedSet.add(p)
                }
                pkgs.filter { miss.contains(it) }
            } else if (!diff.supported) {
                pkgs
            } else {
                val now = System.currentTimeMillis()
                for (p in pkgs) failedCooldown["$addr|$p"] = now
                return
            }
        } else {
            pkgs
        }
        if (targetPkgs.isEmpty()) {
            if (!syncedInitialTargets.contains(addr)) {
                syncTargetAsync(ctx, addr, delayMs = 200L)
            }
            return
        }

        val records = targetPkgs.mapNotNull { AppScanner.resolveSingleApp(ctx, it) }
        if (records.isEmpty()) return

        val res = pushRecordsChunked(ctx, addr, records, forceRefreshIcons = false)
        if (res["ok"] != true) {
            val now = System.currentTimeMillis()
            for (r in records) failedCooldown["$addr|${r.pkg}"] = now
        } else {
            // 桌面端刚恢复可达且此前初始同步未完成：立刻触发一次全量差异补齐，消除遗漏图标
            if (!syncedInitialTargets.contains(addr)) {
                syncTargetAsync(ctx, addr, delayMs = 200L)
            }
        }
    }

    private fun handleServerInstance(addr: String, instanceId: String) {
        if (instanceId.isEmpty()) return
        val prev = targetInstanceIds.put(addr, instanceId)
        if (prev != null && prev != instanceId) {
            syncedByTarget.remove(addr)
            failedCooldown.keys.removeIf { it.startsWith("$addr|") }
        }
    }

    private fun pushRecordsChunked(
        ctx: Context,
        addr: String,
        records: List<AppScanner.AppRecord>,
        forceRefreshIcons: Boolean,
    ): Map<String, Any> {
        val device = "${Build.MANUFACTURER} ${Build.MODEL}".trim()
        val syncedSet = syncedByTarget.computeIfAbsent(addr) {
            Collections.newSetFromMap(ConcurrentHashMap())
        }

        var totalPushed = 0
        var totalIcons = 0
        var serverTotal = 0
        var lastError = ""

        var batchArr = JSONArray()
        var batchPkgs = ArrayList<String>(BATCH_MAX_ITEMS)
        var batchIcons = 0
        var batchBytes = 128

        fun flushBatch(): Boolean {
            if (batchArr.length() == 0) return true
            val payload = JSONObject().apply {
                put("version", 1)
                put("device", device)
                put("generatedAt", System.currentTimeMillis())
                put("apps", batchArr)
            }.toString()

            val postRes = postAppInfoWithRetry(addr, payload)
            if (postRes.ok) {
                totalPushed += batchPkgs.size
                totalIcons += batchIcons
                if (postRes.totalCount > 0) serverTotal = postRes.totalCount
                for (p in batchPkgs) {
                    syncedSet.add(p)
                    failedCooldown.remove("$addr|$p")
                }
                batchArr = JSONArray()
                batchPkgs = ArrayList(BATCH_MAX_ITEMS)
                batchIcons = 0
                batchBytes = 128
                return true
            } else {
                lastError = postRes.error
                return false
            }
        }

        for (rec in records) {
            val icon = AppScanner.getCachedIconBase64(
                ctx = ctx,
                pkg = rec.pkg,
                lastUpdateTime = rec.lastUpdateTime,
                sizePx = AppScanner.DEFAULT_SYNC_ICON_PX,
                forceRefresh = forceRefreshIcons,
            )
            val itemBytes = rec.pkg.length + rec.label.length + icon.length + 48
            if (batchArr.length() >= BATCH_MAX_ITEMS || (batchArr.length() > 0 && batchBytes + itemBytes > BATCH_MAX_BYTES)) {
                if (!flushBatch()) {
                    return mapOf(
                        "ok" to false,
                        "error" to lastError.ifEmpty { QingLocaleHelper.getString(ctx, R.string.sync_err_push_failed) },
                        "pushed" to totalPushed,
                        "icons" to totalIcons,
                    )
                }
            }
            val obj = JSONObject().apply {
                put("pkg", rec.pkg)
                put("label", rec.label)
                if (icon.isNotEmpty()) put("icon", icon)
            }
            batchArr.put(obj)
            batchPkgs.add(rec.pkg)
            if (icon.isNotEmpty()) batchIcons++
            batchBytes += itemBytes
        }

        if (!flushBatch()) {
            return mapOf(
                "ok" to false,
                "error" to lastError.ifEmpty { QingLocaleHelper.getString(ctx, R.string.sync_err_push_failed) },
                "pushed" to totalPushed,
                "icons" to totalIcons,
            )
        }

        return mapOf(
            "ok" to true,
            "count" to (if (serverTotal > 0) serverTotal else totalPushed),
            "pushed" to totalPushed,
            "icons" to totalIcons,
        )
    }

    private data class MissingDiffResult(
        val ok: Boolean,
        val supported: Boolean,
        val missing: List<String> = emptyList(),
        val error: String = "",
        val instanceId: String = "",
    )

    private fun queryMissingOnTarget(addr: String, pkgs: List<String>): MissingDiffResult {
        return try {
            val reqBody = JSONObject().apply {
                val arr = JSONArray()
                for (p in pkgs) arr.put(p)
                put("pkgs", arr)
            }.toString()
            val (code, respText) = NetworkMonitor.executeLanAwareHttp(
                URL("http://$addr/qing/appinfo/missing"),
                connectTimeoutMs = 3500,
                readTimeoutMs = 4500,
            ) { conn ->
                conn.requestMethod = "POST"
                conn.doOutput = true
                conn.setRequestProperty("Content-Type", "application/json")
                conn.outputStream.use { it.write(reqBody.toByteArray(Charsets.UTF_8)) }
                val c = conn.responseCode
                val t = (if (c in 200..299) conn.inputStream else conn.errorStream)
                    ?.bufferedReader(Charsets.UTF_8)?.use { it.readText() } ?: ""
                c to t
            }

            if (code == 404 || code == 405) {
                return MissingDiffResult(ok = false, supported = false)
            }
            if (code !in 200..299) {
                return MissingDiffResult(ok = false, supported = true, error = "HTTP $code $respText")
            }
            val j = JSONObject(respText)
            val arr = j.optJSONArray("missing")
            val out = ArrayList<String>(arr?.length() ?: 0)
            if (arr != null) {
                for (i in 0 until arr.length()) {
                    val s = arr.optString(i, "").trim()
                    if (s.isNotEmpty()) out.add(s)
                }
            }
            val instId = j.optString("instanceId", "").trim()
            MissingDiffResult(ok = true, supported = true, missing = out, instanceId = instId)
        } catch (e: Exception) {
            MissingDiffResult(ok = false, supported = true, error = e.message ?: "Connection failed")
        }
    }

    private data class PostResult(
        val ok: Boolean,
        val totalCount: Int = 0,
        val error: String = "",
    )

    private fun postAppInfoWithRetry(addr: String, body: String): PostResult {
        var lastErr = ""
        for (attempt in 0..1) {
            try {
                val (code, respText) = NetworkMonitor.executeLanAwareHttp(
                    URL("http://$addr/qing/appinfo"),
                    connectTimeoutMs = 4000,
                    readTimeoutMs = 8000,
                ) { conn ->
                    conn.requestMethod = "POST"
                    conn.doOutput = true
                    conn.setRequestProperty("Content-Type", "application/json")
                    conn.outputStream.use { it.write(body.toByteArray(Charsets.UTF_8)) }
                    val c = conn.responseCode
                    val t = (if (c in 200..299) conn.inputStream else conn.errorStream)
                        ?.bufferedReader(Charsets.UTF_8)?.use { it.readText() } ?: ""
                    c to t
                }
                if (code in 200..299) {
                    val j = try {
                        JSONObject(respText)
                    } catch (_: Exception) {
                        JSONObject()
                    }
                    return PostResult(ok = true, totalCount = j.optInt("count", 0))
                }
                lastErr = "HTTP $code: ${respText.take(160)}"
                if (code in 400..499) break // 客户端错误无需重试
            } catch (e: Exception) {
                lastErr = e.message ?: "Network error"
            }
            if (attempt == 0) {
                try {
                    Thread.sleep(250L)
                } catch (_: InterruptedException) {
                    break
                }
            }
        }
        return PostResult(ok = false, error = lastErr)
    }

    private fun resolveTargetAddr(ctx: Context, targetAddr: String): String {
        val clean = normalizeAddr(targetAddr)
        if (clean.isNotEmpty()) return clean
        return normalizeAddr(QingVpnService.cachedLocalProxyAddr)
    }

    private fun resolveActiveTargetAddr(ctx: Context): String {
        if (QingVpnService.cachedActiveMode == QingPrefs.MODE_COLLABORATIVE) {
            val clean = normalizeAddr(QingVpnService.cachedCollabApiAddr)
            if (clean.isNotEmpty()) return clean
        }
        return normalizeAddr(QingVpnService.cachedLocalProxyAddr)
    }

    private fun normalizeAddr(raw: String): String {
        var s = raw.trim()
        s = s.removePrefix("http://").removePrefix("https://")
        val slash = s.indexOf('/')
        if (slash >= 0) s = s.substring(0, slash)
        val q = s.indexOf('?')
        if (q >= 0) s = s.substring(0, q)
        return s.trim()
    }
}
