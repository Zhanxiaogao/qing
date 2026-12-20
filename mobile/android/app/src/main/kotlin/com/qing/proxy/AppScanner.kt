package com.qing.proxy

import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.drawable.BitmapDrawable
import android.graphics.drawable.Drawable
import android.util.Base64
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.security.MessageDigest
import java.util.concurrent.ConcurrentHashMap

/**
 * 枚举本机已安装 Android 应用并提供「内存 + 磁盘」双层持久化 64x64 PNG 图标缓存：
 * - 按 PackageInfo.lastUpdateTime 校验缓存有效性，未升级的应用零重复解码/压缩，大幅降低功耗；
 * - 覆盖全部第三方应用、已更新的系统应用、所有带桌面入口的厂商预装应用及常见网络系统包；
 * - 同步支持任意单个包名的即时解析，配合 AppSyncManager 实现流量命中按需增量补推。
 */
object AppScanner {
    const val DEFAULT_SYNC_ICON_PX = 64

    data class AppRecord(
        val pkg: String,
        val label: String,
        val lastUpdateTime: Long,
        val isSystem: Boolean,
        val hasLauncher: Boolean,
    )

    private val iconMemCache = ConcurrentHashMap<String, String>()
    private val indexLock = Any()
    @Volatile
    private var diskIndexLoaded = false
    private val diskIndex = HashMap<String, Long>() // cacheKey -> lastUpdateTime

    private val NETWORK_SYS_KEYWORDS = arrayOf(
        "browser", "chrome", "webview", "vending", "gms", "gsf",
        "market", "store", "download", "media", "settings", "systemui",
        "miui", "xiaomi", "xmsf", "push", "huawei", "oppo", "vivo", "samsung",
    )

    fun listInstalledApps(ctx: Context, includeSystem: Boolean): List<Map<String, Any>> {
        val pm = ctx.packageManager
        val selfPkg = ctx.packageName
        val apps = pm.getInstalledApplications(PackageManager.GET_META_DATA)
        val result = ArrayList<Map<String, Any>>(apps.size)
        for (ai in apps) {
            if (ai.packageName == selfPkg) continue
            val isSys = (ai.flags and ApplicationInfo.FLAG_SYSTEM) != 0
            if (!includeSystem && isSys) continue
            val label = safeLabel(pm, ai)
            result.add(
                mapOf(
                    "pkg" to ai.packageName,
                    "label" to label,
                    "isSystem" to isSys,
                    "uid" to ai.uid,
                )
            )
        }
        result.sortWith(
            compareBy<Map<String, Any>> { it["isSystem"] as Boolean }
                .thenBy { (it["label"] as String).lowercase() }
        )
        return result
    }

    /**
     * 枚举所有需要纳入全局同步候选集的应用：
     * 包括全部用户应用、更新过的系统应用、全部有桌面入口的预装应用，以及常见联网系统组件。
     */
    fun collectSyncCandidates(ctx: Context): List<AppRecord> {
        val pm = ctx.packageManager
        val selfPkg = ctx.packageName
        val launcherPkgs = queryLauncherPackages(pm)
        val pkgs = try {
            pm.getInstalledPackages(0)
        } catch (_: Exception) {
            emptyList()
        }
        val out = ArrayList<AppRecord>(pkgs.size)
        for (pi in pkgs) {
            val pkg = pi.packageName ?: continue
            if (pkg == selfPkg) continue
            val ai = pi.applicationInfo ?: continue
            val isSys = (ai.flags and ApplicationInfo.FLAG_SYSTEM) != 0
            val isUpdatedSys = (ai.flags and ApplicationInfo.FLAG_UPDATED_SYSTEM_APP) != 0
            val hasLauncher = launcherPkgs.contains(pkg)
            if (!isSys || isUpdatedSys || hasLauncher || isCommonNetworkSystemPkg(pkg)) {
                out.add(
                    AppRecord(
                        pkg = pkg,
                        label = safeLabel(pm, ai),
                        lastUpdateTime = pi.lastUpdateTime,
                        isSystem = isSys,
                        hasLauncher = hasLauncher,
                    )
                )
            }
        }
        return out
    }

    /**
     * 按需解析单个任意包名（含未在预扫描列表里的后台系统服务或刚安装的新应用）。
     */
    fun resolveSingleApp(ctx: Context, pkg: String): AppRecord? {
        val clean = pkg.trim()
        if (clean.isEmpty()) return null
        val pm = ctx.packageManager
        return try {
            val pi = pm.getPackageInfo(clean, 0)
            val ai = pi.applicationInfo
            val isSys = ai != null && (ai.flags and ApplicationInfo.FLAG_SYSTEM) != 0
            val label = when {
                clean == "android" -> QingLocaleHelper.getString(ctx, R.string.app_android_system)
                ai != null -> safeLabel(pm, ai)
                else -> clean
            }
            AppRecord(
                pkg = clean,
                label = label,
                lastUpdateTime = pi.lastUpdateTime,
                isSystem = isSys,
                hasLauncher = pm.getLaunchIntentForPackage(clean) != null,
            )
        } catch (_: Exception) {
            val fallbackLabel = if (clean == "android") QingLocaleHelper.getString(ctx, R.string.app_android_system) else clean
            AppRecord(
                pkg = clean,
                label = fallbackLabel,
                lastUpdateTime = 0L,
                isSystem = true,
                hasLauncher = false,
            )
        }
    }

    fun getAppIconBase64(ctx: Context, pkg: String, sizePx: Int = DEFAULT_SYNC_ICON_PX): String {
        val lastUpd = try {
            ctx.packageManager.getPackageInfo(pkg, 0).lastUpdateTime
        } catch (_: Exception) {
            0L
        }
        return getCachedIconBase64(ctx, pkg, lastUpd, sizePx, forceRefresh = false)
    }

    /**
     * 获取带磁盘持久化缓存的应用图标 Base64 PNG：
     * 命中内存或磁盘且 lastUpdateTime 未变时零位图绘制、零 PNG 编码。
     */
    fun getCachedIconBase64(
        ctx: Context,
        pkg: String,
        lastUpdateTime: Long,
        sizePx: Int = DEFAULT_SYNC_ICON_PX,
        forceRefresh: Boolean = false,
    ): String {
        val cacheKey = "$pkg@$sizePx"
        if (!forceRefresh) {
            iconMemCache[cacheKey]?.let { return it }
            readIconFromDisk(ctx, cacheKey, lastUpdateTime)?.let { b64 ->
                iconMemCache[cacheKey] = b64
                return b64
            }
        }
        val b64 = try {
            val drawable = ctx.packageManager.getApplicationIcon(pkg)
            drawableToBase64Png(drawable, sizePx)
        } catch (_: Exception) {
            ""
        }
        if (b64.isNotEmpty()) {
            iconMemCache[cacheKey] = b64
            writeIconToDisk(ctx, cacheKey, lastUpdateTime, b64)
        }
        return b64
    }

    /**
     * 兼容旧调用：生成指定尺寸的全量 JSON 数组。
     */
    fun buildAppInfoJson(ctx: Context, withIcons: Boolean): String {
        val records = collectSyncCandidates(ctx)
        val arr = JSONArray()
        for (r in records) {
            val obj = JSONObject()
            obj.put("pkg", r.pkg)
            obj.put("label", r.label)
            if (withIcons) {
                val icon = getCachedIconBase64(ctx, r.pkg, r.lastUpdateTime, DEFAULT_SYNC_ICON_PX)
                if (icon.isNotEmpty()) {
                    obj.put("icon", icon)
                }
            }
            arr.put(obj)
        }
        return arr.toString()
    }

    private fun queryLauncherPackages(pm: PackageManager): Set<String> {
        val set = HashSet<String>()
        try {
            val intent = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER)
            val resolved = pm.queryIntentActivities(intent, 0)
            for (ri in resolved) {
                val p = ri.activityInfo?.packageName
                if (!p.isNullOrEmpty()) set.add(p)
            }
        } catch (_: Exception) {
        }
        return set
    }

    private fun isCommonNetworkSystemPkg(pkg: String): Boolean {
        if (pkg == "android") return true
        val lower = pkg.lowercase()
        for (kw in NETWORK_SYS_KEYWORDS) {
            if (lower.contains(kw)) return true
        }
        return false
    }

    private fun safeLabel(pm: PackageManager, ai: ApplicationInfo): String {
        return try {
            pm.getApplicationLabel(ai).toString().trim().ifBlank { ai.packageName }
        } catch (_: Exception) {
            ai.packageName
        }
    }

    private fun cacheDir(ctx: Context): File =
        File(ctx.applicationContext.filesDir, "qing_app_icon_cache").apply { mkdirs() }

    private fun indexFile(ctx: Context): File = File(cacheDir(ctx), "index.json")

    private fun iconFile(ctx: Context, cacheKey: String): File {
        val digest = MessageDigest.getInstance("SHA-256").digest(cacheKey.toByteArray(Charsets.UTF_8))
        val hex = digest.take(16).joinToString("") { "%02x".format(it) }
        return File(cacheDir(ctx), "$hex.png")
    }

    private fun ensureDiskIndexLoaded(ctx: Context) {
        if (diskIndexLoaded) return
        synchronized(indexLock) {
            if (diskIndexLoaded) return
            try {
                val f = indexFile(ctx)
                if (f.exists() && f.length() > 0) {
                    val obj = JSONObject(f.readText(Charsets.UTF_8))
                    val keys = obj.keys()
                    while (keys.hasNext()) {
                        val k = keys.next()
                        diskIndex[k] = obj.optLong(k, -1L)
                    }
                }
            } catch (_: Exception) {
            }
            diskIndexLoaded = true
        }
    }

    private fun saveDiskIndexLocked(ctx: Context) {
        try {
            val obj = JSONObject()
            for ((k, v) in diskIndex) {
                obj.put(k, v)
            }
            val target = indexFile(ctx)
            val tmp = File(target.parentFile, "index.json.tmp")
            tmp.writeText(obj.toString(), Charsets.UTF_8)
            if (!tmp.renameTo(target)) {
                target.writeText(obj.toString(), Charsets.UTF_8)
                tmp.delete()
            }
        } catch (_: Exception) {
        }
    }

    private fun readIconFromDisk(ctx: Context, cacheKey: String, lastUpdateTime: Long): String? {
        ensureDiskIndexLoaded(ctx)
        val cachedVer = synchronized(indexLock) { diskIndex[cacheKey] } ?: return null
        if (lastUpdateTime > 0L && cachedVer != lastUpdateTime) return null
        val f = iconFile(ctx, cacheKey)
        if (!f.exists() || f.length() <= 8L) return null
        return try {
            Base64.encodeToString(f.readBytes(), Base64.NO_WRAP)
        } catch (_: Exception) {
            null
        }
    }

    private fun writeIconToDisk(ctx: Context, cacheKey: String, lastUpdateTime: Long, b64: String) {
        ensureDiskIndexLoaded(ctx)
        try {
            val bytes = Base64.decode(b64, Base64.DEFAULT)
            if (bytes.size <= 8) return
            val target = iconFile(ctx, cacheKey)
            val tmp = File(target.parentFile, "${target.name}.tmp")
            tmp.writeBytes(bytes)
            if (!tmp.renameTo(target)) {
                target.writeBytes(bytes)
                tmp.delete()
            }
            synchronized(indexLock) {
                diskIndex[cacheKey] = lastUpdateTime
                saveDiskIndexLocked(ctx)
            }
        } catch (_: Exception) {
        }
    }

    private fun drawableToBase64Png(drawable: Drawable, sizePx: Int): String {
        var createdBmp: Bitmap? = null
        val bmp = if (drawable is BitmapDrawable && drawable.bitmap != null && !drawable.bitmap.isRecycled) {
            val src = drawable.bitmap
            if (src.width == sizePx && src.height == sizePx) {
                src
            } else {
                Bitmap.createScaledBitmap(src, sizePx, sizePx, true).also { createdBmp = it }
            }
        } else {
            Bitmap.createBitmap(sizePx, sizePx, Bitmap.Config.ARGB_8888).also { bitmap ->
                createdBmp = bitmap
                val canvas = Canvas(bitmap)
                drawable.setBounds(0, 0, canvas.width, canvas.height)
                drawable.draw(canvas)
            }
        }
        return try {
            val out = ByteArrayOutputStream(4096)
            bmp.compress(Bitmap.CompressFormat.PNG, 90, out)
            Base64.encodeToString(out.toByteArray(), Base64.NO_WRAP)
        } finally {
            if (createdBmp != null && createdBmp !== (drawable as? BitmapDrawable)?.bitmap) {
                createdBmp?.recycle()
            }
        }
    }
}
