package com.qing.proxy

import android.content.Context
import android.net.ConnectivityManager
import android.os.Build
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.net.HttpURLConnection
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Proxy
import java.net.URI
import java.net.URL
import java.security.MessageDigest
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong

/**
 * Android 端跨源更新检查与内置 APK 下载校验器：
 * - 出网优先级：Qing 二级代理 → 非自身回环的系统代理 → 直连；
 * - 元数据按代理感知 + 4s 短超时顺序探测（jsDelivr / CNB / Pages / GitHub Raw / GitHub API）；
 * - 安装包落盘至应用专属 cache/updates/，流式计算 SHA256，校验失败自动删包并切源重试；
 * - 缺少 SHA256 时严格拦截第三方镜像下载并引导官方原链。
 */
object UpdateManager {

    private const val REPO_OWNER = "qover12"
    private const val REPO_NAME = "qing"
    private const val META_BRANCH = "release-meta"
    private const val META_FILE = "latest.json"

    private const val SCHEME_HTTPS = "https://"
    private const val HOST_JSDELIVR_FASTLY = "fastly.jsdelivr.net"
    private const val HOST_JSDELIVR_CDN = "cdn.jsdelivr.net"
    private const val HOST_CNB = "cnb.cool"
    private const val HOST_PAGES = "$REPO_OWNER.github.io"
    private const val HOST_GITHUB_RAW = "raw.githubusercontent.com"
    private const val HOST_GITHUB_API = "api.github.com"
    private const val HOST_MIRROR_1 = "ghfast.top"
    private const val HOST_MIRROR_2 = "gh-proxy.com"
    private const val HOST_MIRROR_3 = "ghproxy.net"

    private const val PER_SOURCE_TIMEOUT_MS = 4_000
    private const val DOWNLOAD_CONNECT_TIMEOUT_MS = 10_000
    private const val DOWNLOAD_READ_TIMEOUT_MS = 15_000
    private const val UPDATE_CHECK_MAX_BYTES = 2 * 1024 * 1024
    private const val DOWNLOAD_MAX_BYTES = 256L * 1024 * 1024

    private val urlJsDelivrFastly =
        "$SCHEME_HTTPS$HOST_JSDELIVR_FASTLY/gh/$REPO_OWNER/$REPO_NAME@$META_BRANCH/$META_FILE"
    private val urlJsDelivrCdn =
        "$SCHEME_HTTPS$HOST_JSDELIVR_CDN/gh/$REPO_OWNER/$REPO_NAME@$META_BRANCH/$META_FILE"
    private val urlCnbMeta =
        "$SCHEME_HTTPS$HOST_CNB/$REPO_OWNER/$REPO_NAME/-/git/raw/$META_BRANCH/$META_FILE"
    private val urlPagesMeta =
        "$SCHEME_HTTPS$HOST_PAGES/$REPO_NAME/$META_FILE"
    private val urlGitHubRawMeta =
        "$SCHEME_HTTPS$HOST_GITHUB_RAW/$REPO_OWNER/$REPO_NAME/$META_BRANCH/$META_FILE"
    private val urlGitHubApiLatest =
        "$SCHEME_HTTPS$HOST_GITHUB_API/repos/$REPO_OWNER/$REPO_NAME/releases/latest"

    private val defaultMirrors = listOf(
        "$SCHEME_HTTPS$HOST_MIRROR_1/",
        "$SCHEME_HTTPS$HOST_MIRROR_2/",
        "$SCHEME_HTTPS$HOST_MIRROR_3/",
    )

    private val sha256Regex = Regex("^[0-9a-f]{64}$")

    private data class MetaSource(
        val id: String,
        val url: String,
        val isGitHubApi: Boolean = false,
    )

    private data class DownloadCandidate(
        val sourceId: String,
        val url: String,
    )

    private data class SafeProxyResolution(
        val proxy: Proxy,
        val mode: String, // upstream | system | direct
    )

    private val dlLock = Any()
    private val dlSeq = AtomicLong(0L)
    private var dlCancelFlag = AtomicBoolean(false)

    @Volatile
    private var dlStatus: Map<String, Any> = mapOf("ok" to true, "state" to "idle")

    fun getUpdateConfig(ctx: Context): Map<String, Any> = mapOf(
        "ok" to true,
        "source" to QingPrefs.getUpdateSource(ctx),
        "customMirror" to QingPrefs.getUpdateCustomMirror(ctx),
    )

    fun setUpdateConfig(ctx: Context, rawSource: String, rawCustomMirror: String): Map<String, Any> {
        val source = when (rawSource.trim().lowercase()) {
            "", "auto" -> "auto"
            "cn" -> "cn"
            "github" -> "github"
            "custom" -> "custom"
            else -> return mapOf(
                "ok" to false,
                "error" to QingLocaleHelper.getString(ctx, R.string.main_err_upd_invalid_mirror),
            )
        }
        val normMirror = normalizeCustomMirror(rawCustomMirror)
        if (rawCustomMirror.trim().isNotEmpty() && normMirror == null) {
            return mapOf(
                "ok" to false,
                "error" to QingLocaleHelper.getString(ctx, R.string.main_err_upd_invalid_mirror),
            )
        }
        if (source == "custom" && normMirror.isNullOrEmpty()) {
            return mapOf(
                "ok" to false,
                "error" to QingLocaleHelper.getString(ctx, R.string.main_err_upd_invalid_mirror),
            )
        }
        QingPrefs.setUpdateSource(ctx, source)
        QingPrefs.setUpdateCustomMirror(ctx, normMirror.orEmpty())
        return mapOf(
            "ok" to true,
            "source" to source,
            "customMirror" to normMirror.orEmpty(),
        )
    }

    fun normalizeCustomMirror(raw: String): String? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return ""
        val withSlash = if (trimmed.endsWith("/")) trimmed else "$trimmed/"
        return if (isSafePublicHttpsUrl(withSlash)) withSlash else null
    }

    fun isSafePublicHttpsUrl(raw: String): Boolean {
        val uri = try {
            URI(raw.trim())
        } catch (_: Exception) {
            return false
        }
        if (!"https".equals(uri.scheme, ignoreCase = true)) return false
        if (!uri.userInfo.isNullOrEmpty()) return false
        val host = uri.host?.trim()?.lowercase()?.removePrefix("[")?.removeSuffix("]").orEmpty()
        if (host.isEmpty()) return false
        if (host == "localhost" || host.endsWith(".localhost") || host.endsWith(".local")) {
            return false
        }
        val isIpLiteral = host.all { it in '0'..'9' || it == '.' } || host.contains(':')
        if (isIpLiteral) {
            val addr = try {
                InetAddress.getByName(host)
            } catch (_: Exception) {
                return false
            }
            if (addr.isLoopbackAddress || addr.isAnyLocalAddress || addr.isLinkLocalAddress || addr.isSiteLocalAddress || addr.isMulticastAddress) {
                return false
            }
        }
        return true
    }

    private fun normalizeSha256(raw: String?): String {
        val s = raw.orEmpty().trim().lowercase()
        return if (sha256Regex.matches(s)) s else ""
    }

    private fun selfProxyPorts(): Set<Int> {
        val ports = HashSet<Int>(4)
        ports.add(19000)
        ports.add(19001)
        val cached = QingVpnService.cachedLocalProxyAddr.trim()
        val idx = cached.lastIndexOf(':')
        if (idx > 0) {
            cached.substring(idx + 1).toIntOrNull()?.let { if (it > 0) ports.add(it) }
        }
        return ports
    }

    private fun isLoopbackOrSelfHost(host: String): Boolean {
        val low = host.trim().lowercase().removePrefix("[").removeSuffix("]")
        return low == "127.0.0.1" || low == "localhost" || low.endsWith(".localhost") || low == "::1" || low == "0.0.0.0"
    }

    private fun parseProxyCandidate(raw: String, allowExternalLoopback: Boolean): Proxy? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty() || trimmed.equals("none", ignoreCase = true) || trimmed.equals("direct", ignoreCase = true)) {
            return null
        }
        val normalized = if (trimmed.contains("://")) trimmed else "http://$trimmed"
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
            if (isLoopbackOrSelfHost(host)) {
                if (!allowExternalLoopback || selfProxyPorts().contains(port)) {
                    return null
                }
            }
            Proxy(proxyType, InetSocketAddress(host, port))
        } catch (_: Exception) {
            null
        }
    }

    private fun resolveSafeSystemProxy(ctx: Context): Proxy? {
        val ports = selfProxyPorts()
        try {
            val cm = ctx.applicationContext.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
            val info = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) cm?.defaultProxy else null
            val host = info?.host?.trim().orEmpty()
            val port = info?.port ?: -1
            if (host.isNotEmpty() && port in 1..65535) {
                if (!(isLoopbackOrSelfHost(host) && ports.contains(port))) {
                    return Proxy(Proxy.Type.HTTP, InetSocketAddress(host, port))
                }
            }
        } catch (_: Exception) {
        }
        for ((hKey, pKey) in listOf("https.proxyHost" to "https.proxyPort", "http.proxyHost" to "http.proxyPort")) {
            val host = System.getProperty(hKey)?.trim().orEmpty()
            val port = System.getProperty(pKey)?.trim()?.toIntOrNull() ?: -1
            if (host.isNotEmpty() && port in 1..65535) {
                if (!(isLoopbackOrSelfHost(host) && ports.contains(port))) {
                    return Proxy(Proxy.Type.HTTP, InetSocketAddress(host, port))
                }
            }
        }
        return null
    }

    private fun resolveSafeProxy(ctx: Context): SafeProxyResolution {
        val upstreamRaw = QingPrefs.getUpstreamProxy(ctx)
        parseProxyCandidate(upstreamRaw, allowExternalLoopback = true)?.let {
            return SafeProxyResolution(it, "upstream")
        }
        resolveSafeSystemProxy(ctx)?.let {
            return SafeProxyResolution(it, "system")
        }
        return SafeProxyResolution(Proxy.NO_PROXY, "direct")
    }

    private fun buildMetaSources(sourceMode: String, customMirror: String, proxyMode: String): List<MetaSource> {
        val fastly = MetaSource("jsdelivr_fastly", urlJsDelivrFastly)
        val cdn = MetaSource("jsdelivr_cdn", urlJsDelivrCdn)
        val cnb = MetaSource("cnb", urlCnbMeta)
        val pages = MetaSource("pages", urlPagesMeta)
        val ghRaw = MetaSource("github_raw", urlGitHubRawMeta)
        val ghApi = MetaSource("github_api", urlGitHubApiLatest, isGitHubApi = true)

        return when (sourceMode) {
            "github" -> listOf(ghRaw, ghApi)
            "cn" -> listOf(fastly, cdn, cnb, pages, ghRaw, ghApi)
            "custom" -> {
                val list = ArrayList<MetaSource>(7)
                val norm = normalizeCustomMirror(customMirror)
                if (!norm.isNullOrEmpty()) {
                    list.add(MetaSource("custom", norm + urlGitHubRawMeta))
                }
                list.addAll(listOf(fastly, cdn, cnb, pages, ghRaw, ghApi))
                list
            }
            else -> {
                if (proxyMode == "upstream" || proxyMode == "system") {
                    listOf(ghRaw, ghApi, fastly, cdn, cnb, pages)
                } else {
                    listOf(fastly, cdn, cnb, pages, ghRaw, ghApi)
                }
            }
        }
    }

    fun checkLatestRelease(
        ctx: Context,
        currentVersion: String,
        overrideSource: String? = null,
        overrideCustomMirror: String? = null,
    ): Map<String, Any> {
        val appCtx = ctx.applicationContext
        val sourceMode = when (overrideSource?.trim()?.lowercase()) {
            "auto", "cn", "github", "custom" -> overrideSource.trim().lowercase()
            else -> QingPrefs.getUpdateSource(appCtx)
        }
        val customMirror = if (overrideCustomMirror != null) {
            normalizeCustomMirror(overrideCustomMirror).orEmpty()
        } else {
            QingPrefs.getUpdateCustomMirror(appCtx)
        }

        val proxyRes = resolveSafeProxy(appCtx)
        val sources = buildMetaSources(sourceMode, customMirror, proxyRes.mode)
        var lastError = ""
        var sawRateLimit = false

        for (src in sources) {
            var conn: HttpURLConnection? = null
            try {
                conn = (URL(src.url).openConnection(proxyRes.proxy) as HttpURLConnection).apply {
                    requestMethod = "GET"
                    connectTimeout = PER_SOURCE_TIMEOUT_MS
                    readTimeout = PER_SOURCE_TIMEOUT_MS
                    instanceFollowRedirects = true
                    useCaches = false
                    setRequestProperty("User-Agent", "qing-android/$currentVersion")
                    if (src.isGitHubApi) {
                        setRequestProperty("Accept", "application/vnd.github+json")
                        setRequestProperty("X-GitHub-Api-Version", "2022-11-28")
                    } else {
                        setRequestProperty("Accept", "application/json")
                    }
                }
                val code = conn.responseCode
                if (code == HttpURLConnection.HTTP_FORBIDDEN || code == 429) {
                    sawRateLimit = true
                    lastError = QingLocaleHelper.getString(appCtx, R.string.main_err_github_rate_limit)
                    continue
                }
                if (code != HttpURLConnection.HTTP_OK) {
                    lastError = "HTTP $code"
                    continue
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
                            throw IllegalStateException(
                                QingLocaleHelper.getString(appCtx, R.string.main_err_github_too_large),
                            )
                        }
                        out.write(buf, 0, n)
                    }
                    out.toByteArray()
                }
                val obj = JSONObject(String(bytes, Charsets.UTF_8))
                val normalizedPayload = normalizeReleasePayload(obj)
                if (normalizedPayload == null) {
                    lastError = QingLocaleHelper.getString(appCtx, R.string.main_err_github_no_release)
                    continue
                }
                return mapOf(
                    "ok" to true,
                    "statusCode" to code,
                    "usedUpstreamProxy" to (proxyRes.mode == "upstream"),
                    "proxyMode" to proxyRes.mode,
                    "sourceMode" to sourceMode,
                    "customMirror" to customMirror,
                    "hitSource" to src.id,
                    "payload" to normalizedPayload,
                )
            } catch (e: Exception) {
                lastError = e.message?.takeIf { it.isNotBlank() } ?: e.javaClass.simpleName
            } finally {
                conn?.disconnect()
            }
        }

        val errMsg = if (sawRateLimit) {
            QingLocaleHelper.getString(appCtx, R.string.main_err_github_rate_limit)
        } else {
            QingLocaleHelper.getString(
                appCtx,
                R.string.main_err_upd_all_sources,
                lastError.ifBlank { "network error" },
            )
        }
        return mapOf(
            "ok" to false,
            "rateLimited" to sawRateLimit,
            "proxyMode" to proxyRes.mode,
            "sourceMode" to sourceMode,
            "customMirror" to customMirror,
            "error" to errMsg,
        )
    }

    private fun normalizeReleasePayload(obj: JSONObject): Map<String, Any>? {
        val schemaVer = obj.optInt("schemaVersion", 0)
        if (schemaVer >= 1 && obj.optString("tag", "").trim().isNotEmpty()) {
            val tag = obj.optString("tag", "").trim()
            val mirrors = ArrayList<String>()
            val rawMirrors = obj.optJSONArray("mirrors")
            if (rawMirrors != null) {
                for (i in 0 until rawMirrors.length()) {
                    val m = normalizeCustomMirror(rawMirrors.optString(i, ""))
                    if (!m.isNullOrEmpty() && !mirrors.contains(m)) {
                        mirrors.add(m)
                    }
                }
            }
            if (mirrors.isEmpty()) mirrors.addAll(defaultMirrors)

            val assets = ArrayList<Map<String, Any>>()
            val rawAssets = obj.optJSONArray("assets")
            if (rawAssets != null) {
                for (i in 0 until rawAssets.length()) {
                    val item = rawAssets.optJSONObject(i) ?: continue
                    val name = item.optString("name", "").trim()
                    val ghUrl = item.optString("githubUrl", "").trim()
                    if (name.isEmpty() || ghUrl.isEmpty()) continue
                    val cnList = ArrayList<String>()
                    val rawCn = item.optJSONArray("cnUrls")
                    if (rawCn != null) {
                        for (j in 0 until rawCn.length()) {
                            val u = rawCn.optString(j, "").trim()
                            if (isSafePublicHttpsUrl(u)) cnList.add(u)
                        }
                    }
                    assets.add(
                        mapOf(
                            "name" to name,
                            "size" to item.optLong("size", 0L),
                            "sha256" to normalizeSha256(item.optString("sha256", "")),
                            "browser_download_url" to ghUrl,
                            "githubUrl" to ghUrl,
                            "cnUrls" to cnList,
                        ),
                    )
                }
            }
            return mapOf(
                "schemaVersion" to schemaVer,
                "tag_name" to tag,
                "name" to obj.optString("name", "qing $tag").trim(),
                "published_at" to obj.optString("publishedAt", "").trim(),
                "body" to obj.optString("notes", "").trim(),
                "html_url" to obj.optString("htmlUrl", "").trim(),
                "releasesUrl" to obj.optString("releasesUrl", "").trim(),
                "cnReleasesUrl" to obj.optString("cnReleasesUrl", "").trim(),
                "mirrors" to mirrors,
                "draft" to false,
                "prerelease" to tag.contains('-'),
                "assets" to assets,
            )
        }

        val tag = obj.optString("tag_name", "").trim()
        if (tag.isEmpty() || obj.optBoolean("draft", false) || obj.optBoolean("prerelease", false)) {
            return null
        }
        val assets = ArrayList<Map<String, Any>>()
        val rawAssets = obj.optJSONArray("assets")
        if (rawAssets != null) {
            for (i in 0 until rawAssets.length()) {
                val item = rawAssets.optJSONObject(i) ?: continue
                val name = item.optString("name", "").trim()
                val dl = item.optString("browser_download_url", "").trim()
                if (name.isEmpty() || dl.isEmpty()) continue
                assets.add(
                    mapOf(
                        "name" to name,
                        "size" to item.optLong("size", 0L),
                        "sha256" to "",
                        "browser_download_url" to dl,
                        "githubUrl" to dl,
                        "cnUrls" to emptyList<String>(),
                    ),
                )
            }
        }
        return mapOf(
            "schemaVersion" to 0,
            "tag_name" to tag,
            "name" to obj.optString("name", "qing $tag").trim(),
            "published_at" to obj.optString("published_at", "").trim(),
            "body" to obj.optString("body", "").trim(),
            "html_url" to obj.optString("html_url", "").trim(),
            "cnReleasesUrl" to "",
            "mirrors" to defaultMirrors,
            "draft" to false,
            "prerelease" to false,
            "assets" to assets,
        )
    }

    fun updatesDir(ctx: Context): File {
        val dir = File(ctx.applicationContext.cacheDir, "updates")
        if (!dir.exists()) dir.mkdirs()
        return dir
    }

    /** 清理应用专属缓存目录中的历史安装包与未完成 .part 文件（可保留正在复用/安装的目标文件）。 */
    fun cleanupOldUpdates(ctx: Context, keepFileName: String? = null) {
        try {
            val dir = File(ctx.applicationContext.cacheDir, "updates")
            if (!dir.isDirectory) return
            dir.listFiles()?.forEach { f ->
                if (keepFileName != null && f.name == keepFileName) return@forEach
                try {
                    f.delete()
                } catch (_: Exception) {
                }
            }
        } catch (_: Exception) {
        }
    }

    fun getDownloadStatus(): Map<String, Any> = dlStatus

    fun markDownloadPending(fileName: String, expectedSize: Long, githubUrl: String = ""): Map<String, Any> {
        val safeName = sanitizeFileName(fileName)
        val pending = mapOf(
            "ok" to true,
            "state" to "starting",
            "assetName" to safeName,
            "bytesDone" to 0L,
            "bytesTotal" to expectedSize,
            "speedBps" to 0L,
            "attempt" to 1,
            "totalAttempts" to 0,
            "currentSource" to "",
            "verified" to false,
            "reused" to false,
            "officialUrl" to githubUrl,
        )
        synchronized(dlLock) {
            dlStatus = pending
        }
        return pending
    }

    fun cancelDownload(ctx: Context): Map<String, Any> {
        synchronized(dlLock) {
            dlCancelFlag.set(true)
            val curState = (dlStatus["state"] as? String).orEmpty()
            if (curState == "starting" || curState == "downloading" || curState == "verifying") {
                dlStatus = dlStatus.toMutableMap().apply {
                    put("ok", true)
                    put("state", "cancelled")
                    put("error", QingLocaleHelper.getString(ctx.applicationContext, R.string.main_err_upd_dl_cancelled))
                }
            }
        }
        return dlStatus
    }

    private fun sanitizeFileName(raw: String): String {
        val base = raw.trim().substringAfterLast('/').substringAfterLast('\\')
        if (base.isEmpty() || base == "." || base == ".." || base.any { it in ":*?\"<>|" }) {
            return ""
        }
        return base
    }

    private fun buildDownloadCandidates(
        githubUrl: String,
        cnUrls: List<String>,
        mirrors: List<String>,
        sourceMode: String,
        customMirror: String,
        proxyMode: String,
    ): List<DownloadCandidate> {
        val out = ArrayList<DownloadCandidate>()
        val seen = HashSet<String>()
        fun add(srcId: String, rawUrl: String) {
            val u = rawUrl.trim()
            if (u.isEmpty() || !isSafePublicHttpsUrl(u) || !seen.add(u)) return
            out.add(DownloadCandidate(srcId, u))
        }
        fun addCn() {
            cnUrls.forEach { add("cnb", it) }
        }
        fun addCustom() {
            val norm = normalizeCustomMirror(customMirror)
            if (!norm.isNullOrEmpty() && githubUrl.isNotEmpty()) {
                add("custom", norm + githubUrl)
            }
        }
        fun addMirrors() {
            val ms = if (mirrors.isNotEmpty()) mirrors else defaultMirrors
            ms.forEach { m ->
                val norm = normalizeCustomMirror(m)
                if (!norm.isNullOrEmpty() && githubUrl.isNotEmpty()) {
                    add("mirror", norm + githubUrl)
                }
            }
        }
        fun addGitHub() {
            add("github", githubUrl)
        }

        when (sourceMode) {
            "github" -> addGitHub()
            "custom" -> {
                addCustom(); addCn(); addMirrors(); addGitHub()
            }
            "cn" -> {
                addCn(); addCustom(); addMirrors(); addGitHub()
            }
            else -> {
                if (proxyMode == "upstream" || proxyMode == "system") {
                    addGitHub(); addCn(); addMirrors()
                } else {
                    addCn(); addCustom(); addMirrors(); addGitHub()
                }
            }
        }
        return out
    }

    private fun computeFileSha256(file: File): String? {
        if (!file.isFile) return null
        return try {
            val md = MessageDigest.getInstance("SHA-256")
            FileInputStream(file).use { fis ->
                val buf = ByteArray(32 * 1024)
                while (true) {
                    val n = fis.read(buf)
                    if (n < 0) break
                    md.update(buf, 0, n)
                }
            }
            md.digest().joinToString("") { "%02x".format(it) }
        } catch (_: Exception) {
            null
        }
    }

    private fun fetchSha256FromChecksumUrl(
        proxy: Proxy,
        checksumUrl: String,
        mirrors: List<String>,
        sourceMode: String,
        customMirror: String,
        proxyMode: String,
        targetName: String,
    ): String {
        if (checksumUrl.isBlank()) return ""
        val cands = buildDownloadCandidates(checksumUrl, emptyList(), mirrors, sourceMode, customMirror, proxyMode)
        for (c in cands) {
            var conn: HttpURLConnection? = null
            try {
                conn = (URL(c.url).openConnection(proxy) as HttpURLConnection).apply {
                    requestMethod = "GET"
                    connectTimeout = PER_SOURCE_TIMEOUT_MS
                    readTimeout = PER_SOURCE_TIMEOUT_MS
                    instanceFollowRedirects = true
                    useCaches = false
                    setRequestProperty("User-Agent", "qing-android")
                }
                if (conn.responseCode != HttpURLConnection.HTTP_OK) continue
                val text = conn.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
                for (line in text.lineSequence()) {
                    val parts = line.trim().split(Regex("\\s+"))
                    if (parts.size < 2) continue
                    val digest = normalizeSha256(parts[0])
                    if (digest.isEmpty()) continue
                    val fname = parts.last().removePrefix("*").substringAfterLast('/')
                    if (fname == targetName) return digest
                }
            } catch (_: Exception) {
            } finally {
                conn?.disconnect()
            }
        }
        return ""
    }

    /**
     * 在后台线程执行 APK 下载 + SHA256 强制校验，并通过 [onProgress] 回传状态快照。
     */
    fun downloadApk(
        ctx: Context,
        fileName: String,
        githubUrl: String,
        cnUrls: List<String>,
        mirrors: List<String>,
        rawExpectedSha256: String,
        checksumUrl: String,
        expectedSize: Long,
        sourceMode: String,
        customMirror: String,
        onProgress: (Map<String, Any>) -> Unit,
    ): Map<String, Any> {
        val appCtx = ctx.applicationContext
        val safeName = sanitizeFileName(fileName)
        if (safeName.isEmpty() || !isSafePublicHttpsUrl(githubUrl)) {
            val err = mapOf(
                "ok" to false,
                "state" to "error",
                "error" to QingLocaleHelper.getString(appCtx, R.string.main_err_invalid_url),
            )
            dlStatus = err
            onProgress(err)
            return err
        }

        val seq = dlSeq.incrementAndGet()
        val cancelFlag = AtomicBoolean(false)
        synchronized(dlLock) {
            dlCancelFlag.set(true)
            dlCancelFlag = cancelFlag
        }

        val proxyRes = resolveSafeProxy(appCtx)
        var expectedSha = normalizeSha256(rawExpectedSha256)
        if (expectedSha.isEmpty() && checksumUrl.isNotBlank()) {
            expectedSha = fetchSha256FromChecksumUrl(
                proxyRes.proxy,
                checksumUrl,
                mirrors,
                sourceMode,
                customMirror,
                proxyRes.mode,
                safeName,
            )
        }
        if (expectedSha.isEmpty()) {
            val err = mapOf(
                "ok" to false,
                "state" to "error",
                "assetName" to safeName,
                "missingSha" to true,
                "officialUrl" to githubUrl,
                "error" to QingLocaleHelper.getString(appCtx, R.string.main_err_upd_missing_sha),
            )
            dlStatus = err
            onProgress(err)
            return err
        }

        val dir = updatesDir(appCtx)
        val finalFile = File(dir, safeName)
        val partFile = File(dir, "$safeName.part")

        val existingSha = computeFileSha256(finalFile)
        if (existingSha != null && existingSha == expectedSha) {
            cleanupOldUpdates(appCtx, keepFileName = safeName)
            val reused = mapOf(
                "ok" to true,
                "state" to "done",
                "assetName" to safeName,
                "filePath" to finalFile.absolutePath,
                "bytesDone" to finalFile.length(),
                "bytesTotal" to finalFile.length(),
                "sha256" to expectedSha,
                "verified" to true,
                "reused" to true,
                "officialUrl" to githubUrl,
            )
            dlStatus = reused
            onProgress(reused)
            return reused
        }

        cleanupOldUpdates(appCtx)

        val candidates = buildDownloadCandidates(githubUrl, cnUrls, mirrors, sourceMode, customMirror, proxyRes.mode)
        if (candidates.isEmpty()) {
            val err = mapOf(
                "ok" to false,
                "state" to "error",
                "assetName" to safeName,
                "officialUrl" to githubUrl,
                "error" to QingLocaleHelper.getString(appCtx, R.string.main_err_upd_dl_all_failed, "no sources"),
            )
            dlStatus = err
            onProgress(err)
            return err
        }

        var lastErr = ""
        for ((idx, cand) in candidates.withIndex()) {
            if (cancelFlag.get() || dlSeq.get() != seq) {
                partFile.delete()
                val cancelled = mapOf(
                    "ok" to true,
                    "state" to "cancelled",
                    "assetName" to safeName,
                    "error" to QingLocaleHelper.getString(appCtx, R.string.main_err_upd_dl_cancelled),
                )
                dlStatus = cancelled
                onProgress(cancelled)
                return cancelled
            }

            fun emit(state: String, done: Long, total: Long, speedBps: Long = 0L, verified: Boolean = false) {
                if (dlSeq.get() != seq) return
                val st = mapOf(
                    "ok" to true,
                    "state" to state,
                    "assetName" to safeName,
                    "bytesDone" to done,
                    "bytesTotal" to total,
                    "speedBps" to speedBps,
                    "attempt" to (idx + 1),
                    "totalAttempts" to candidates.size,
                    "currentSource" to cand.sourceId,
                    "sha256" to expectedSha,
                    "verified" to verified,
                    "reused" to false,
                    "officialUrl" to githubUrl,
                )
                dlStatus = st
                onProgress(st)
            }

            emit("starting", 0L, expectedSize)

            var conn: HttpURLConnection? = null
            try {
                conn = (URL(cand.url).openConnection(proxyRes.proxy) as HttpURLConnection).apply {
                    requestMethod = "GET"
                    connectTimeout = DOWNLOAD_CONNECT_TIMEOUT_MS
                    readTimeout = DOWNLOAD_READ_TIMEOUT_MS
                    instanceFollowRedirects = true
                    useCaches = false
                    setRequestProperty("User-Agent", "qing-android")
                }
                val code = conn.responseCode
                if (code != HttpURLConnection.HTTP_OK) {
                    lastErr = "HTTP $code"
                    continue
                }
                val contentLen = conn.contentLengthLong.let { if (it > 0L) it else expectedSize }
                if (contentLen > DOWNLOAD_MAX_BYTES) {
                    lastErr = "file too large"
                    continue
                }

                partFile.delete()
                val md = MessageDigest.getInstance("SHA-256")
                var written = 0L
                val startMs = System.currentTimeMillis()
                var lastEmitMs = 0L

                conn.inputStream.use { input ->
                    FileOutputStream(partFile).use { fos ->
                        val buf = ByteArray(32 * 1024)
                        while (true) {
                            if (cancelFlag.get() || dlSeq.get() != seq) {
                                throw InterruptedException("cancelled")
                            }
                            val n = input.read(buf)
                            if (n < 0) break
                            written += n
                            if (written > DOWNLOAD_MAX_BYTES) {
                                throw IllegalStateException("file too large")
                            }
                            fos.write(buf, 0, n)
                            md.update(buf, 0, n)
                            val now = System.currentTimeMillis()
                            if (now - lastEmitMs >= 150L) {
                                lastEmitMs = now
                                val elapsedSec = (now - startMs) / 1000.0
                                val speed = if (elapsedSec > 0.05) (written / elapsedSec).toLong() else 0L
                                emit("downloading", written, contentLen, speedBps = speed)
                            }
                        }
                        fos.fd.sync()
                    }
                }

                emit("verifying", written, if (contentLen > 0L) contentLen else written)
                val actualSha = md.digest().joinToString("") { "%02x".format(it) }
                if (actualSha != expectedSha) {
                    partFile.delete()
                    lastErr = QingLocaleHelper.getString(appCtx, R.string.main_err_upd_sha_mismatch)
                    continue
                }

                if (finalFile.exists()) finalFile.delete()
                if (!partFile.renameTo(finalFile)) {
                    partFile.copyTo(finalFile, overwrite = true)
                    partFile.delete()
                }

                val done = mapOf(
                    "ok" to true,
                    "state" to "done",
                    "assetName" to safeName,
                    "filePath" to finalFile.absolutePath,
                    "bytesDone" to written,
                    "bytesTotal" to if (contentLen > 0L) contentLen else written,
                    "attempt" to (idx + 1),
                    "totalAttempts" to candidates.size,
                    "currentSource" to cand.sourceId,
                    "sha256" to expectedSha,
                    "verified" to true,
                    "reused" to false,
                    "officialUrl" to githubUrl,
                )
                dlStatus = done
                onProgress(done)
                return done
            } catch (_: InterruptedException) {
                partFile.delete()
                val cancelled = mapOf(
                    "ok" to true,
                    "state" to "cancelled",
                    "assetName" to safeName,
                    "error" to QingLocaleHelper.getString(appCtx, R.string.main_err_upd_dl_cancelled),
                )
                dlStatus = cancelled
                onProgress(cancelled)
                return cancelled
            } catch (e: Exception) {
                partFile.delete()
                lastErr = e.message?.takeIf { it.isNotBlank() } ?: e.javaClass.simpleName
            } finally {
                conn?.disconnect()
            }
        }

        partFile.delete()
        val fail = mapOf(
            "ok" to false,
            "state" to "error",
            "assetName" to safeName,
            "officialUrl" to githubUrl,
            "error" to QingLocaleHelper.getString(
                appCtx,
                R.string.main_err_upd_dl_all_failed,
                lastErr.ifBlank { "network error" },
            ),
        )
        dlStatus = fail
        onProgress(fail)
        return fail
    }
}
