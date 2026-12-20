package com.qing.proxy

import android.app.Activity
import android.content.ContentValues
import android.content.Context
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.security.KeyChain
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import java.security.KeyStore
import java.security.MessageDigest
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.zip.ZipEntry
import java.util.zip.ZipInputStream
import java.util.zip.ZipOutputStream

/**
 * 安卓 CA 证书管理（独立 CA 与多桌面端 CA 彻底解耦 + 共存）：
 * - 严格按 SHA-256 指纹核验系统证书 / 用户证书 / Magisk·KernelSU·APatch 证书模块，杜绝文件名碰撞误判；
 * - 手机本机独立根 CA 与各台已配对桌面端根 CA 独立检测、支持在证书模块中免重启热追加共存；
 * - 仅将真正已过期或不属于本机与任何已保存桌面端的孤立 qing CA 判定为失效可清理证书。
 */
object CertManager {

    private const val MODULE_ASSET_NAME = "qing-cert-magisk-v1.0.0.zip"
    private const val MODULE_TARGET_VERSION = "v1.0.0"
    private const val MODULE_TARGET_VERSION_CODE = 10000
    private const val MODULE_HOTPATCH_MIN_VERSION_CODE = 10000
    private const val MODULE_DIR = "/data/adb/modules/qing-cert-magisk"
    private const val MODULE_CTL = "/data/adb/modules/qing-cert-magisk/bin/ctl.sh"
    private const val MODULE_LIB = "/data/adb/modules/qing-cert-magisk/bin/lib.sh"
    private const val MODULE_STORE_DIR = "/data/adb/cacerts-store/certs"
    private const val MODULE_PLACEHOLDER = "/data/adb/modules/qing-cert-magisk/bin/slot-placeholder.pem"
    private val CERT_FILE_REGEX = Regex("^[0-9a-fA-F]{8}\\.\\d{1,2}$")
    private val HASH8_REGEX = Regex("^[0-9a-fA-F]{8}$")

    data class FetchedCert(
        val pemBytes: ByteArray,
        val sha256: String, // 带冒号大写
        val sha256Compact: String, // 无冒号大写
        val hashFile: String, // 8 位小端 MD5 + .0
        val subjectCN: String,
    )

    fun inspectStatus(
        ctx: Context,
        caPath: String,
        caHashFile: String,
        caSource: String = "standalone",
        caDesktopName: String = "",
        caNotAfter: String = "",
        caExpired: Boolean = false,
        knownDesktops: List<QingPrefs.DesktopProfile> = emptyList(),
    ): Map<String, Any> {
        val caFile = File(caPath)
        val pemBytes = if (caFile.exists()) caFile.readBytes() else ByteArray(0)
        val curCert = parsePemCert(pemBytes)
        val sha256 = if (curCert != null) certSha256(curCert) else ""
        val sha256Compact = sha256.replace(":", "").uppercase(Locale.US)
        val effectiveHashFile = caHashFile.ifBlank {
            if (curCert != null) computeAndroidCertHash(curCert) else ""
        }

        val hasRoot = checkRootAvailable()
        val rootFramework = if (hasRoot) detectRootFramework() else ""

        // 建立已知有效指纹映射表（本机独立 CA + 所有已保存桌面端 CA）
        val knownOwners = HashMap<String, String>()
        if (sha256Compact.isNotEmpty()) {
            knownOwners[sha256Compact] = QingLocaleHelper.getString(ctx, R.string.cert_owner_local)
        }
        for (d in knownDesktops) {
            val dSha = d.caSha256.replace(":", "").uppercase(Locale.US)
            if (dSha.isNotEmpty() && !knownOwners.containsKey(dSha)) {
                knownOwners[dSha] = QingLocaleHelper.getString(ctx, R.string.cert_owner_desktop_fmt, d.displayName)
            }
        }

        // 1. 区分 AndroidCAStore 中的用户证书（user:）与系统证书（system:），避免把系统证书误算成用户级 CA
        val (userStoreShas, systemStoreShas) = loadAndroidCAStoreShas()
        val userInstalled = sha256Compact.isNotEmpty() && userStoreShas.contains(sha256Compact)

        // 2. 严格按 SHA-256 指纹检测本机独立 CA 是否已真实生效于系统信任库（兼容 Android 14+ APEX 槽位错位 .1/.2）
        val systemInstalled = checkSystemCertInstalled(effectiveHashFile, sha256Compact, hasRoot, systemStoreShas)

        // 3. 检测与桌面端一致的证书模块（/data/adb/modules/qing-cert-magisk + /data/adb/cacerts-store/certs）
        val modInfo = if (hasRoot) {
            inspectCertModule(sha256Compact, knownOwners)
        } else {
            ModuleInspectResult()
        }
        val moduleShaToFile = HashMap<String, String>()
        for (mc in modInfo.certs) {
            if (mc["expired"] == true) continue
            val sha = (mc["sha256"] as? String)?.uppercase(Locale.US).orEmpty()
            val fn = (mc["fileName"] as? String).orEmpty()
            if (sha.isNotEmpty() && fn.isNotEmpty() && !moduleShaToFile.containsKey(sha)) {
                moduleShaToFile[sha] = fn
            }
        }
        val moduleShaSet = moduleShaToFile.keys

        // 4. 检测每台已保存桌面端根 CA 的安装状态（仅在系统信任库真实命中时才算生效，避免模块未重启/挂载失败误报）
        val desktopCerts = knownDesktops.map { d ->
            val dSha = d.caSha256.replace(":", "").uppercase(Locale.US)
            val dHash = d.caHashFile.trim().ifBlank { moduleShaToFile[dSha].orEmpty() }
            val inMod = dSha.isNotEmpty() && moduleShaSet.contains(dSha)
            val sysOk = if (dSha.isNotEmpty()) {
                checkSystemCertInstalled(dHash, dSha, hasRoot, systemStoreShas)
            } else {
                false
            }
            val usrOk = dSha.isNotEmpty() && userStoreShas.contains(dSha)
            val modActiveForDesk = modInfo.installed && modInfo.state == "active" && inMod && sysOk
            val effOk = sysOk
            val effVia = when {
                modActiveForDesk -> "module"
                sysOk -> "system"
                usrOk -> "user"
                else -> "none"
            }
            mapOf(
                "desktopId" to d.id,
                "displayName" to d.displayName,
                "defaultName" to d.defaultName,
                "proxyAddr" to d.proxyAddr,
                "controlAddr" to d.effectiveControlAddr,
                "caSha256" to dSha,
                "caHashFile" to dHash,
                "inModule" to inMod,
                "systemInstalled" to sysOk,
                "userInstalled" to usrOk,
                "effectiveInstalled" to effOk,
                "effectiveVia" to effVia,
            )
        }

        // 5. 汇总真正已过期或无主的孤立 qing CA 证书（绝不误伤本机或已保存桌面端的有效证书）
        val staleCerts = ArrayList<Map<String, Any>>()
        val seenStale = HashSet<String>()
        for (mc in modInfo.certs) {
            if (mc["stale"] == true) {
                val fn = (mc["fileName"] as? String).orEmpty()
                if (fn.isNotEmpty() && seenStale.add("mod:$fn")) {
                    staleCerts.add(mc + mapOf("location" to "module"))
                }
            }
        }
        if (hasRoot) {
            val sysStale = scanStaleSystemQingCerts(sha256Compact, knownOwners)
            for (sc in sysStale) {
                val fn = (sc["fileName"] as? String).orEmpty()
                if (fn.isNotEmpty() && seenStale.add("sys:$fn")) {
                    staleCerts.add(sc)
                }
            }
        }

        // 若模块在磁盘为 active 且内含证书，但 ctl.sh status 或真实系统库均未检测到挂载生效，标注为 inactive_mount
        val effectiveModState = if (modInfo.installed && modInfo.state == "active" &&
            ((modInfo.ctlChecked && modInfo.inactiveCount > 0) ||
                (modInfo.currentCAInModule && !systemInstalled))
        ) {
            "inactive_mount"
        } else {
            modInfo.state
        }

        // 本机独立 CA 绝对可用判据：证书未过期且系统信任库 SHA-256 实测命中（模块仅写入目录未挂载不算生效）
        val curExpired = caExpired || (curCert != null && Date().after(curCert.notAfter))
        val effectiveInstalled = !curExpired && systemInstalled
        val effectiveVia = when {
            effectiveInstalled && modInfo.installed && effectiveModState == "active" && modInfo.currentCAInModule -> "module"
            effectiveInstalled -> "system"
            !curExpired && userInstalled -> "user"
            else -> "none"
        }

        return mapOf(
            "caExists" to caFile.exists(),
            "caPath" to caPath,
            "caHashFile" to effectiveHashFile,
            "sha256" to sha256,
            "caSource" to caSource,
            "caDesktopName" to caDesktopName,
            "caNotAfter" to caNotAfter,
            "caExpired" to curExpired,
            "userInstalled" to userInstalled,
            "systemInstalled" to systemInstalled,
            "effectiveInstalled" to effectiveInstalled,
            "effectiveVia" to effectiveVia,
            "hasRoot" to hasRoot,
            "rootFramework" to rootFramework,
            "moduleInstalled" to modInfo.installed,
            "moduleState" to effectiveModState,
            "moduleVersion" to modInfo.version,
            "moduleVersionCode" to modInfo.versionCode,
            "moduleTargetVersion" to MODULE_TARGET_VERSION,
            "moduleNeedsUpgrade" to (modInfo.installed && modInfo.versionCode < MODULE_HOTPATCH_MIN_VERSION_CODE),
            "currentCAInModule" to modInfo.currentCAInModule,
            "moduleCerts" to modInfo.certs,
            "desktopCerts" to desktopCerts,
            "staleCerts" to staleCerts,
            "sdkInt" to Build.VERSION.SDK_INT,
            "release" to (Build.VERSION.RELEASE ?: ""),
        )
    }

    private data class ModuleInspectResult(
        val installed: Boolean = false,
        val state: String = "not_installed",
        val version: String = "",
        val versionCode: Int = 0,
        val currentCAInModule: Boolean = false,
        val certs: List<Map<String, Any>> = emptyList(),
        val ctlChecked: Boolean = false,
        val inactiveCount: Int = 0,
        val inactiveNames: Set<String> = emptySet(),
    )

    /**
     * 严格按 SHA-256 指纹核验系统证书目录中是否已真实安装了指定 CA：
     * - 先查当前进程 AndroidCAStore 的 system: 信任库（零 Root 开销）；
     * - 再遍历 /system 与 /apex 目录下同主题哈希的全部槽位（<hash8>.*），兼容 Android 14+ .0 占位 / .1 真证错位；
     * - Android 14+ 有 Root 时同步校验全局 pid=1 命名空间下的 /apex/<hash8>.*。
     */
    private fun checkSystemCertInstalled(
        hashFileName: String,
        expectedSha256Compact: String,
        hasRoot: Boolean,
        androidSystemShas: Set<String> = emptySet(),
    ): Boolean {
        if (expectedSha256Compact.isBlank()) return false

        if (androidSystemShas.contains(expectedSha256Compact)) {
            return true
        }

        val hash8 = hashFileName.trim().substringBefore(".").lowercase(Locale.US)
        if (!HASH8_REGEX.matches(hash8)) return false

        fun dirHasMatchingSlot(dirPath: String): Boolean {
            val dir = File(dirPath)
            val files = dir.listFiles { _, name ->
                name.startsWith("$hash8.", ignoreCase = true) && CERT_FILE_REGEX.matches(name)
            }
            if (files != null && files.isNotEmpty()) {
                for (f in files) {
                    if (f.isFile && fileMatchesSha256(f, expectedSha256Compact)) {
                        return true
                    }
                }
                return false
            }
            // 部分精简沙箱目录不支持 listFiles，回退探测常见前 4 个槽位。
            for (slot in 0..3) {
                val cand = File(dirPath, "$hash8.$slot")
                if (cand.isFile && fileMatchesSha256(cand, expectedSha256Compact)) {
                    return true
                }
            }
            return false
        }

        // 1. 本地命名空间 /system 与 /apex 全槽位核验
        if (dirHasMatchingSlot("/system/etc/security/cacerts")) return true
        if (dirHasMatchingSlot("/apex/com.android.conscrypt/cacerts")) return true

        // 2. Android 14+ APEX：通过 Root 查全局 pid=1 命名空间的全部 <hash8>.* 槽位
        if (hasRoot && Build.VERSION.SDK_INT >= 34) {
            val script = """
                nsenter -t 1 -m -- /system/bin/sh -c '
                  for f in /apex/com.android.conscrypt/cacerts/$hash8.*; do
                    [ -f "${'$'}f" ] || continue
                    echo "___SLOT_BEGIN___"
                    cat "${'$'}f" 2>/dev/null || true
                    echo ""
                    echo "___SLOT_END___"
                  done
                ' 2>/dev/null
            """.trimIndent()
            val (rc, out) = runRootCommand(script)
            if (rc == 0 && out.isNotBlank()) {
                val buf = StringBuilder()
                var inBlock = false
                for (rawLine in out.lines()) {
                    val line = rawLine.trimEnd('\r')
                    if (line == "___SLOT_BEGIN___") {
                        buf.clear()
                        inBlock = true
                        continue
                    }
                    if (line == "___SLOT_END___") {
                        if (inBlock && buf.isNotEmpty()) {
                            val cert = parsePemCert(buf.toString().toByteArray())
                            if (cert != null && certSha256(cert).replace(":", "").equals(expectedSha256Compact, ignoreCase = true)) {
                                return true
                            }
                        }
                        buf.clear()
                        inBlock = false
                        continue
                    }
                    if (inBlock) buf.append(line).append('\n')
                }
            }
        }
        return false
    }

    private fun fileMatchesSha256(file: File, expectedSha256Compact: String): Boolean {
        return try {
            val cert = parsePemCert(file.readBytes()) ?: return false
            certSha256(cert).replace(":", "").equals(expectedSha256Compact, ignoreCase = true)
        } catch (_: Exception) {
            false
        }
    }

    private fun detectRootFramework(): String {
        val out = runRootCommand(
            """
            if command -v magisk >/dev/null 2>&1 || [ -d /data/adb/magisk ]; then echo "magisk"
            elif command -v ksud >/dev/null 2>&1 || [ -x /data/adb/ksud ] || [ -d /data/adb/ksu ]; then echo "ksu"
            elif command -v apd >/dev/null 2>&1 || [ -x /data/adb/apd ] || [ -d /data/adb/ap ]; then echo "apatch"
            else echo "root"; fi
            """.trimIndent()
        ).second.trim()
        return out.ifEmpty { "root" }
    }

    private fun inspectCertModule(
        currentSha256Compact: String,
        knownOwners: Map<String, String>,
    ): ModuleInspectResult {
        val script = """
            MOD="$MODULE_DIR"
            STORE="$MODULE_STORE_DIR"
            if [ -d "${'$'}MOD" ]; then
              echo "MOD_PRESENT=1"
              if [ -f "${'$'}MOD/remove" ]; then echo "MOD_STATE=pending_remove"
              elif [ -f "${'$'}MOD/disable" ]; then echo "MOD_STATE=disabled"
              elif [ -f "${'$'}MOD/update" ]; then echo "MOD_STATE=pending_reboot"
              else
                echo "MOD_STATE=active"
                if [ -x "$MODULE_CTL" ]; then
                  sh "$MODULE_CTL" status 2>/dev/null | while IFS= read -r l; do
                    echo "CTL_${'$'}l"
                  done
                fi
              fi
              if [ -f "${'$'}MOD/module.prop" ]; then
                grep -E '^(version|versionCode)=' "${'$'}MOD/module.prop" 2>/dev/null || true
              fi
            else
              echo "MOD_PRESENT=0"
              echo "MOD_STATE=not_installed"
            fi
            if [ -d "${'$'}STORE" ]; then
              for f in "${'$'}STORE"/*; do
                [ -f "${'$'}f" ] || continue
                bn=${'$'}(basename "${'$'}f")
                echo "___CERT_BEGIN___:${'$'}bn"
                cat "${'$'}f" 2>/dev/null || true
                echo ""
                echo "___CERT_END___"
              done
            fi
        """.trimIndent()

        val (code, out) = runRootCommand(script)
        if (code != 0 && out.isBlank()) return ModuleInspectResult()

        var installed = false
        var state = "not_installed"
        var ver = ""
        var verCode = 0
        var ctlChecked = false
        var inactiveCount = 0
        val inactiveNames = HashSet<String>()
        var curName = ""
        val pemBuf = StringBuilder()
        var currentInMod = false
        val certs = ArrayList<Map<String, Any>>()

        for (rawLine in out.lines()) {
            val line = rawLine.trimEnd('\r')
            if (line.startsWith("___CERT_BEGIN___:")) {
                curName = line.removePrefix("___CERT_BEGIN___:").trim()
                pemBuf.clear()
                continue
            }
            if (line == "___CERT_END___") {
                if (curName.isNotEmpty()) {
                    val item = parseCertMeta(curName, pemBuf.toString().toByteArray(), currentSha256Compact, knownOwners)
                    if (item != null) {
                        if (item["isCurrentCA"] == true && item["expired"] != true) currentInMod = true
                        certs.add(item)
                    }
                }
                curName = ""
                pemBuf.clear()
                continue
            }
            if (curName.isNotEmpty()) {
                pemBuf.append(line).append('\n')
                continue
            }
            val t = line.trim()
            when {
                t == "MOD_PRESENT=1" -> installed = true
                t.startsWith("MOD_STATE=") -> state = t.removePrefix("MOD_STATE=")
                t.startsWith("version=") -> ver = t.removePrefix("version=")
                t.startsWith("versionCode=") -> verCode = t.removePrefix("versionCode=").toIntOrNull() ?: 0
                t.startsWith("CTL_inactive=") -> {
                    ctlChecked = true
                    inactiveCount = t.removePrefix("CTL_inactive=").trim().toIntOrNull() ?: 0
                }
                t.startsWith("CTL_inactive_names=") -> {
                    ctlChecked = true
                    val rawNames = t.removePrefix("CTL_inactive_names=").trim()
                    if (rawNames.isNotEmpty()) {
                        rawNames.split(Regex("\\s+")).filter { it.isNotEmpty() }.forEach { inactiveNames.add(it) }
                    }
                }
            }
        }
        certs.sortWith(
            compareByDescending<Map<String, Any>> { it["isCurrentCA"] == true }
                .thenByDescending { it["isKnownDesktopCA"] == true }
                .thenByDescending { it["stale"] == true }
                .thenBy { (it["fileName"] as? String).orEmpty() }
        )
        return ModuleInspectResult(installed, state, ver, verCode, currentInMod, certs, ctlChecked, inactiveCount, inactiveNames)
    }

    /**
     * 扫描系统证书目录中已过期或无主的旧版 qing Root CA（跳过本机和已保存桌面端的有效证书）。
     */
    private fun scanStaleSystemQingCerts(
        currentSha256Compact: String,
        knownOwners: Map<String, String>,
    ): List<Map<String, Any>> {
        val dir = if (Build.VERSION.SDK_INT >= 34) "/apex/com.android.conscrypt/cacerts" else "/system/etc/security/cacerts"
        val script = """
            D="$dir"
            PH="$MODULE_PLACEHOLDER"
            if [ -d "${'$'}D" ]; then
              for f in "${'$'}D"/*.[0-9] "${'$'}D"/*.[0-9][0-9]; do
                [ -f "${'$'}f" ] || continue
                if [ -f "${'$'}PH" ] && cmp -s "${'$'}f" "${'$'}PH" 2>/dev/null; then
                  continue
                fi
                if grep -qiE 'qing|Qing' "${'$'}f" 2>/dev/null; then
                  bn=${'$'}(basename "${'$'}f")
                  echo "___CERT_BEGIN___:${'$'}bn"
                  cat "${'$'}f" 2>/dev/null || true
                  echo ""
                  echo "___CERT_END___"
                fi
              done
            fi
        """.trimIndent()
        val (_, out) = runRootCommand(script)
        if (out.isBlank()) return emptyList()

        val result = ArrayList<Map<String, Any>>()
        var curName = ""
        val pemBuf = StringBuilder()
        for (rawLine in out.lines()) {
            val line = rawLine.trimEnd('\r')
            if (line.startsWith("___CERT_BEGIN___:")) {
                curName = line.removePrefix("___CERT_BEGIN___:").trim()
                pemBuf.clear()
                continue
            }
            if (line == "___CERT_END___") {
                if (curName.isNotEmpty()) {
                    val item = parseCertMeta(curName, pemBuf.toString().toByteArray(), currentSha256Compact, knownOwners)
                    if (item != null && item["stale"] == true) {
                        result.add(item + mapOf("location" to "system"))
                    }
                }
                curName = ""
                pemBuf.clear()
                continue
            }
            if (curName.isNotEmpty()) {
                pemBuf.append(line).append('\n')
            }
        }
        return result
    }

    private fun parseCertMeta(
        fileName: String,
        pemBytes: ByteArray,
        currentSha256Compact: String,
        knownOwners: Map<String, String>,
    ): Map<String, Any>? {
        val cert = parsePemCert(pemBytes) ?: return null
        val sha = certSha256(cert).replace(":", "").uppercase(Locale.US)
        val cn = extractCN(cert.subjectX500Principal.name)
        val fmt = SimpleDateFormat("yyyy-MM-dd", Locale.US)
        val notAfter = fmt.format(cert.notAfter)
        val expired = Date().after(cert.notAfter)
        val isCurrent = currentSha256Compact.isNotEmpty() && sha.equals(currentSha256Compact, ignoreCase = true)
        val ownerLabel = knownOwners[sha].orEmpty()
        val isKnownDesktop = !isCurrent && ownerLabel.isNotEmpty()
        val isQing = cn.contains("qing", ignoreCase = true) || cert.subjectX500Principal.name.contains("O=qing", ignoreCase = true)
        val stale = expired || (isQing && !isCurrent && !isKnownDesktop)
        return mapOf(
            "fileName" to fileName,
            "subjectCN" to cn.ifEmpty { "Unknown certificate" },
            "ownerLabel" to ownerLabel,
            "notAfter" to notAfter,
            "sha256" to sha,
            "isCurrentCA" to isCurrent,
            "isKnownDesktopCA" to isKnownDesktop,
            "isQingCA" to isQing,
            "expired" to expired,
            "stale" to stale,
        )
    }

    private fun extractCN(dn: String): String {
        val m = Regex("(?:^|,\\s*)CN=([^,]+)").find(dn)
        return m?.groupValues?.getOrNull(1)?.trim() ?: dn.take(48)
    }

    /**
     * 与桌面端一致的证书模块操作：
     * - action="install": 打包内置 qing-cert-magisk-v1.0.0.zip 并刷入；
     * - action="add": 调用 ctl.sh put 免重启热追加证书（与模块中其他证书共存，不覆盖）；
     * - action="overwrite": 清理旧失效证书并覆盖为当前 CA（若模块需升级则同步升级模块包）；
     * - action="delete_certs": 删除指定证书文件名（支持模块 + 系统目录）。
     */
    fun performModuleAction(
        ctx: Context,
        pemBytes: ByteArray,
        hashFileName: String,
        action: String,
        deleteNames: List<String> = emptyList(),
        forceReinstall: Boolean = false,
        knownOwners: Map<String, String> = emptyMap(),
    ): Map<String, Any> {
        if (!checkRootAvailable()) {
            return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_no_root))
        }
        val act = action.lowercase(Locale.US).ifEmpty { "install" }
        val cleanNames = deleteNames.filter { CERT_FILE_REGEX.matches(it) }

        if (act == "delete_certs") {
            return deleteStaleCerts(ctx, cleanNames)
        }

        val curCert = parsePemCert(pemBytes)
        val finalHashFile = hashFileName.ifBlank {
            if (curCert != null) computeAndroidCertHash(curCert) else ""
        }
        if (finalHashFile.isBlank() || !CERT_FILE_REGEX.matches(finalHashFile) || pemBytes.isEmpty()) {
            return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_invalid_ca))
        }
        val hash8 = finalHashFile.substringBefore(".")
        val framework = detectRootFramework()
        val curSha = if (curCert != null) certSha256(curCert).replace(":", "").uppercase(Locale.US) else ""
        val modInfo = inspectCertModule(curSha, knownOwners)

        fun putTargetCA(): Pair<Boolean, String> {
            ensureModuleScriptsCompatible(ctx, modInfo.versionCode)
            val tmp = File(ctx.cacheDir, "qing-mod-ca-$hash8.pem")
            tmp.writeBytes(pemBytes)
            val cmd = """
                if [ -x "$MODULE_CTL" ]; then
                  sh "$MODULE_CTL" put "$hash8" "${tmp.absolutePath}"
                else
                  mkdir -p "$MODULE_STORE_DIR" && cp -f "${tmp.absolutePath}" "$MODULE_STORE_DIR/$finalHashFile" && chmod 644 "$MODULE_STORE_DIR/$finalHashFile"
                fi
            """.trimIndent()
            val (rc, out) = runRootCommand(cmd)
            return Pair(rc == 0, out.trim())
        }

        when (act) {
            "install" -> {
                val zipBytes = buildCertModuleZip(ctx, pemBytes, finalHashFile)
                    ?: return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_pack_module))
                return flashModuleZip(ctx, zipBytes, framework, finalHashFile)
            }
            "add" -> {
                if (!modInfo.installed) {
                    val zipBytes = buildCertModuleZip(ctx, pemBytes, finalHashFile)
                        ?: return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_pack_module))
                    return flashModuleZip(ctx, zipBytes, framework, finalHashFile)
                }
                if (cleanNames.isNotEmpty()) {
                    deleteStaleCerts(ctx, cleanNames)
                }
                val (ok, out) = putTargetCA()
                return if (ok) {
                    mapOf("ok" to true, "needsReboot" to false, "message" to QingLocaleHelper.getString(ctx, R.string.cert_msg_module_hot_added, finalHashFile))
                } else {
                    mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_module_write, out))
                }
            }
            "clean_stale" -> {
                if (!modInfo.installed) {
                    return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_module_not_installed))
                }
                val staleOnly = modInfo.certs
                    .filter {
                        (it["stale"] == true || it["expired"] == true) &&
                            it["isCurrentCA"] != true &&
                            it["isKnownDesktopCA"] != true
                    }
                    .mapNotNull { it["fileName"] as? String }
                if (staleOnly.isEmpty()) {
                    return mapOf("ok" to true, "needsReboot" to false, "removed" to 0, "message" to QingLocaleHelper.getString(ctx, R.string.cert_msg_module_no_stale))
                }
                return deleteStaleCerts(ctx, staleOnly, force = true)
            }
            "overwrite" -> {
                val staleOnly = modInfo.certs
                    .filter {
                        (it["stale"] == true || it["expired"] == true) &&
                            it["isCurrentCA"] != true &&
                            it["isKnownDesktopCA"] != true
                    }
                    .mapNotNull { it["fileName"] as? String }
                if (!modInfo.installed || forceReinstall || modInfo.versionCode < MODULE_HOTPATCH_MIN_VERSION_CODE) {
                    if (staleOnly.isNotEmpty()) deleteStaleCerts(ctx, staleOnly, force = true)
                    val zipBytes = buildCertModuleZip(ctx, pemBytes, finalHashFile)
                        ?: return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_pack_module))
                    return flashModuleZip(ctx, zipBytes, framework, finalHashFile)
                }
                if (staleOnly.isNotEmpty()) deleteStaleCerts(ctx, staleOnly, force = true)
                val (ok, out) = putTargetCA()
                return if (ok) {
                    mapOf("ok" to true, "needsReboot" to false, "message" to QingLocaleHelper.getString(ctx, R.string.cert_msg_module_cleaned))
                } else {
                    mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_module_write, out))
                }
            }
            else -> return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_unsupported_module_action, act))
        }
    }

    /**
     * 在线热修补已安装模块的 bin/lib.sh、bin/ctl.sh（修复 Android mksh 下 exec 9> + flock 报 Bad file descriptor）。
     * 免重刷、免重启，修补完成后紧接着执行 ctl.sh put/rm 即可立即热生效。
     */
    private fun ensureModuleScriptsCompatible(ctx: Context, installedVersionCode: Int = 0) {
        val (checkRc, _) = runRootCommand("""[ -f "$MODULE_LIB" ] && grep -qE 'exec 9>|flock -n' "$MODULE_LIB" """)
        if (checkRc != 0) return

        val filesToExtract = mutableMapOf(
            "bin/lib.sh" to Pair("$MODULE_DIR/bin/lib.sh", "644"),
            "bin/ctl.sh" to Pair("$MODULE_DIR/bin/ctl.sh", "755"),
            "post-fs-data.sh" to Pair("$MODULE_DIR/post-fs-data.sh", "755"),
        )
        if (installedVersionCode >= MODULE_HOTPATCH_MIN_VERSION_CODE) {
            filesToExtract["module.prop"] = Pair("$MODULE_DIR/module.prop", "644")
        }

        val extracted = HashMap<String, File>()
        try {
            ctx.assets.open(MODULE_ASSET_NAME).use { assetIn ->
                ZipInputStream(assetIn).use { zin ->
                    var entry = zin.nextEntry
                    while (entry != null) {
                        if (!entry.isDirectory && filesToExtract.containsKey(entry.name)) {
                            val safe = entry.name.replace("/", "_")
                            val tmp = File(ctx.cacheDir, "qing-hotpatch-$safe")
                            tmp.writeBytes(zin.readBytes())
                            extracted[entry.name] = tmp
                        }
                        zin.closeEntry()
                        entry = zin.nextEntry
                    }
                }
            }
            if (extracted.isEmpty()) return

            val sb = StringBuilder()
            sb.append("rm -f /data/adb/cacerts-store/state/.lock 2>/dev/null || true\n")
            for ((entryName, meta) in filesToExtract) {
                val tmp = extracted[entryName] ?: continue
                val (destPath, mode) = meta
                sb.append("""cp -f "${tmp.absolutePath}" "$destPath" && chmod $mode "$destPath" && """)
            }
            sb.append("true")
            runRootCommand(sb.toString())
        } catch (_: Exception) {
        } finally {
            for (f in extracted.values) {
                try {
                    f.delete()
                } catch (_: Exception) {
                }
            }
        }
    }

    /**
     * 配对桌面端后：若证书模块已激活且具备 Root，自动免重启热追加桌面端根 CA（与本机及其他桌面端 CA 共存）。
     */
    fun autoAppendCertToActiveModule(ctx: Context, cert: FetchedCert): Map<String, Any> {
        if (!checkRootAvailable()) {
            return mapOf("ok" to true, "autoInstalled" to false, "needsManualInstall" to true, "reason" to "no_root")
        }
        val modInfo = inspectCertModule(cert.sha256Compact, emptyMap())
        if (!modInfo.installed || modInfo.state != "active") {
            return mapOf("ok" to true, "autoInstalled" to false, "needsManualInstall" to true, "reason" to "module_not_active")
        }
        val alreadyIn = modInfo.certs.any {
            it["expired"] != true && (it["sha256"] as? String).equals(cert.sha256Compact, ignoreCase = true)
        }
        if (alreadyIn) {
            return mapOf(
                "ok" to true,
                "autoInstalled" to true,
                "alreadyInstalled" to true,
                "message" to QingLocaleHelper.getString(ctx, R.string.cert_msg_desktop_ca_exists, cert.hashFile),
            )
        }
        val res = performModuleAction(ctx, cert.pemBytes, cert.hashFile, action = "add")
        return if (res["ok"] == true) {
            mapOf(
                "ok" to true,
                "autoInstalled" to true,
                "alreadyInstalled" to false,
                "message" to QingLocaleHelper.getString(ctx, R.string.cert_msg_desktop_ca_appended),
            )
        } else {
            mapOf(
                "ok" to true,
                "autoInstalled" to false,
                "needsManualInstall" to true,
                "error" to ((res["error"] as? String) ?: QingLocaleHelper.getString(ctx, R.string.cert_err_auto_write_module)),
            )
        }
    }

    fun deleteStaleCerts(
        ctx: Context,
        fileNames: List<String>,
        force: Boolean = false,
        currentPemBytes: ByteArray = ByteArray(0),
        knownOwners: Map<String, String> = emptyMap(),
    ): Map<String, Any> {
        if (!checkRootAvailable()) {
            return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_root_delete))
        }
        val valid = fileNames.filter { CERT_FILE_REGEX.matches(it) }.distinct()
        if (valid.isEmpty()) {
            return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_no_valid_selected))
        }
        // 非显式强制确认时，拦截对本机当前 CA 与已配对桌面端有效 CA 的误删
        if (!force && (currentPemBytes.isNotEmpty() || knownOwners.isNotEmpty())) {
            val curCert = if (currentPemBytes.isNotEmpty()) parsePemCert(currentPemBytes) else null
            val curSha = if (curCert != null) certSha256(curCert).replace(":", "").uppercase(Locale.US) else ""
            val modInfo = inspectCertModule(curSha, knownOwners)
            val protectedByName = HashMap<String, String>()
            for (c in modInfo.certs) {
                val fn = (c["fileName"] as? String).orEmpty()
                if (fn.isEmpty() || c["expired"] == true) continue
                if (c["isCurrentCA"] == true) {
                    protectedByName[fn] = QingLocaleHelper.getString(ctx, R.string.cert_owner_local_current)
                } else if (c["isKnownDesktopCA"] == true) {
                    val label = (c["ownerLabel"] as? String).orEmpty().ifEmpty { QingLocaleHelper.getString(ctx, R.string.cert_owner_desktop_paired) }
                    protectedByName[fn] = label
                }
            }
            val blocked = valid.filter { protectedByName.containsKey(it) }
            if (blocked.isNotEmpty()) {
                val desc = blocked.joinToString("、") { "$it（${protectedByName[it]}）" }
                return mapOf(
                    "ok" to false,
                    "blockedProtected" to true,
                    "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_protected_delete, desc),
                )
            }
        }
        ensureModuleScriptsCompatible(ctx, 0)
        var removed = 0
        val errors = ArrayList<String>()
        for (name in valid) {
            val cmd = """
                DEL=0
                if [ -f "$MODULE_STORE_DIR/$name" ]; then
                  if [ -x "$MODULE_CTL" ]; then sh "$MODULE_CTL" rm "$name" && DEL=1; else rm -f "$MODULE_STORE_DIR/$name" && DEL=1; fi
                fi
                if [ -f "/apex/com.android.conscrypt/cacerts/$name" ]; then
                  for pid in 1 $(pidof zygote zygote64 system_server 2>/dev/null) ${'$'}${'$'}; do
                    [ -e "/proc/${'$'}pid/ns/mnt" ] || continue
                    nsenter -t "${'$'}pid" -m -- rm -f "/apex/com.android.conscrypt/cacerts/$name" 2>/dev/null && DEL=1 || true
                  done
                fi
                if [ -f "/system/etc/security/cacerts/$name" ]; then
                  mount -o rw,remount /system 2>/dev/null || mount -o rw,remount / 2>/dev/null || true
                  rm -f "/system/etc/security/cacerts/$name" 2>/dev/null && DEL=1 || true
                fi
                [ "${'$'}DEL" = "1" ] && echo "REMOVED" || exit 1
            """.trimIndent()
            val (rc, out) = runRootCommand(cmd)
            if (rc == 0 || out.contains("REMOVED")) {
                removed++
            } else {
                errors.add("$name: ${out.trim()}")
            }
        }
        return if (removed > 0) {
            mapOf("ok" to true, "removed" to removed, "message" to QingLocaleHelper.getString(ctx, R.string.cert_msg_deleted_count, removed))
        } else {
            mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_delete_failed, errors.joinToString("; ")))
        }
    }

    private fun buildCertModuleZip(ctx: Context, pemBytes: ByteArray, certFileName: String): ByteArray? {
        return try {
            val out = ByteArrayOutputStream()
            ctx.assets.open(MODULE_ASSET_NAME).use { assetIn ->
                ZipInputStream(assetIn).use { zin ->
                    ZipOutputStream(out).use { zout ->
                        var hasBuiltinDir = false
                        var entry = zin.nextEntry
                        while (entry != null) {
                            val name = entry.name
                            if (name.startsWith("builtin-certs/")) {
                                if (name == "builtin-certs/") {
                                    hasBuiltinDir = true
                                } else {
                                    zin.closeEntry()
                                    entry = zin.nextEntry
                                    continue
                                }
                            }
                            zout.putNextEntry(ZipEntry(name))
                            if (!entry.isDirectory) {
                                zin.copyTo(zout)
                            }
                            zout.closeEntry()
                            zin.closeEntry()
                            entry = zin.nextEntry
                        }
                        if (!hasBuiltinDir) {
                            zout.putNextEntry(ZipEntry("builtin-certs/"))
                            zout.closeEntry()
                        }
                        zout.putNextEntry(ZipEntry("builtin-certs/$certFileName"))
                        zout.write(pemBytes)
                        zout.closeEntry()
                    }
                }
            }
            out.toByteArray()
        } catch (_: Exception) {
            null
        }
    }

    private fun flashModuleZip(
        ctx: Context,
        zipBytes: ByteArray,
        framework: String,
        certFileName: String,
    ): Map<String, Any> {
        val tmpZip = File(ctx.cacheDir, "qing-cert-module.zip")
        tmpZip.writeBytes(zipBytes)
        val p = tmpZip.absolutePath
        val cmd = when (framework) {
            "magisk" -> """if command -v magisk >/dev/null 2>&1; then magisk --install-module "$p"; elif command -v ksud >/dev/null 2>&1; then ksud module install "$p"; elif command -v apd >/dev/null 2>&1; then apd module install "$p"; else echo "__NO_CLI__"; exit 127; fi"""
            "ksu" -> """if command -v ksud >/dev/null 2>&1; then ksud module install "$p"; elif [ -x /data/adb/ksud ]; then /data/adb/ksud module install "$p"; elif command -v magisk >/dev/null 2>&1; then magisk --install-module "$p"; else echo "__NO_CLI__"; exit 127; fi"""
            "apatch" -> """if command -v apd >/dev/null 2>&1; then apd module install "$p"; elif [ -x /data/adb/apd ]; then /data/adb/apd module install "$p"; elif command -v magisk >/dev/null 2>&1; then magisk --install-module "$p"; else echo "__NO_CLI__"; exit 127; fi"""
            else -> """if command -v magisk >/dev/null 2>&1; then magisk --install-module "$p"; elif command -v ksud >/dev/null 2>&1; then ksud module install "$p"; elif [ -x /data/adb/ksud ]; then /data/adb/ksud module install "$p"; elif command -v apd >/dev/null 2>&1; then apd module install "$p"; elif [ -x /data/adb/apd ]; then /data/adb/apd module install "$p"; else echo "__NO_CLI__"; exit 127; fi"""
        }
        val (rc, out) = runRootCommand(cmd)
        if (rc == 0) {
            return mapOf(
                "ok" to true,
                "needsReboot" to true,
                "message" to QingLocaleHelper.getString(ctx, R.string.cert_msg_module_flashed, MODULE_TARGET_VERSION, certFileName),
                "detail" to out.trim(),
            )
        }
        if (out.contains("__NO_CLI__")) {
            val saved = saveToDownloads(ctx, zipBytes, "qing-cert-module.zip", "application/zip")
            return mapOf(
                "ok" to true,
                "manualFallback" to true,
                "needsReboot" to true,
                "savedPath" to saved,
                "message" to QingLocaleHelper.getString(ctx, R.string.cert_msg_module_saved_manual, saved),
            )
        }
        return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_module_flash, rc, out.trim()))
    }

    fun rebootDevice(): Map<String, Any> {
        val (rc, out) = runRootCommand("reboot")
        return if (rc == 0) mapOf("ok" to true) else mapOf("ok" to false, "error" to out.trim())
    }

    private fun runRootCommand(script: String): Pair<Int, String> {
        return try {
            val p = ProcessBuilder("su", "-c", script).redirectErrorStream(true).start()
            val out = p.inputStream.bufferedReader().readText()
            val code = p.waitFor()
            Pair(code, out)
        } catch (e: Exception) {
            Pair(-1, e.message ?: "su failed")
        }
    }

    private fun parsePemCert(pemBytes: ByteArray): X509Certificate? {
        if (pemBytes.isEmpty()) return null
        return try {
            val cf = CertificateFactory.getInstance("X.509")
            cf.generateCertificate(ByteArrayInputStream(pemBytes)) as X509Certificate
        } catch (_: Exception) {
            null
        }
    }

    private fun certSha256(cert: X509Certificate): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(cert.encoded)
        return digest.joinToString(":") { "%02X".format(it) }
    }

    /**
     * 计算 Android 系统证书文件名（等同 OpenSSL `-subject_hash_old` = MD5(DER Subject) 前 4 字节小端序）。
     */
    fun computeAndroidCertHash(cert: X509Certificate): String {
        val md5 = MessageDigest.getInstance("MD5").digest(cert.subjectX500Principal.encoded)
        val b0 = md5[0].toLong() and 0xFFL
        val b1 = (md5[1].toLong() and 0xFFL) shl 8
        val b2 = (md5[2].toLong() and 0xFFL) shl 16
        val b3 = (md5[3].toLong() and 0xFFL) shl 24
        val hash = b0 or b1 or b2 or b3
        return "%08x.0".format(Locale.US, hash)
    }

    private fun loadAndroidCAStoreShas(): Pair<Set<String>, Set<String>> {
        val userOut = HashSet<String>()
        val systemOut = HashSet<String>()
        try {
            val ks = KeyStore.getInstance("AndroidCAStore")
            ks.load(null)
            val aliases = ks.aliases()
            while (aliases.hasMoreElements()) {
                val alias = aliases.nextElement()
                val cert = ks.getCertificate(alias) as? X509Certificate ?: continue
                val sha = certSha256(cert).replace(":", "").uppercase(Locale.US)
                if (alias.startsWith("user:", ignoreCase = true)) {
                    userOut.add(sha)
                } else if (alias.startsWith("system:", ignoreCase = true)) {
                    systemOut.add(sha)
                }
            }
        } catch (_: Exception) {
        }
        return Pair(userOut, systemOut)
    }

    fun checkRootAvailable(): Boolean {
        val (code, out) = runRootCommand("id")
        return code == 0 && out.contains("uid=0")
    }

    /**
     * 导出用户证书（同步存一份到 Downloads，并拉起系统 KeyChain 安装界面）。
     */
    fun installUserCert(
        activity: Activity,
        pemBytes: ByteArray,
        fileName: String = "qing-ca.crt",
        displayName: String = "Qing Root CA",
    ): Map<String, Any> {
        val savedPath = saveToDownloads(activity, pemBytes, fileName)
        return try {
            val intent = KeyChain.createInstallIntent()
            intent.putExtra(KeyChain.EXTRA_CERTIFICATE, pemBytes)
            intent.putExtra(KeyChain.EXTRA_NAME, displayName)
            activity.startActivity(intent)
            mapOf("ok" to true, "savedPath" to savedPath, "launchedInstaller" to true)
        } catch (e: Exception) {
            mapOf("ok" to (savedPath.isNotEmpty()), "savedPath" to savedPath, "error" to (e.message ?: QingLocaleHelper.getString(activity, R.string.cert_err_launch_installer)))
        }
    }

    fun saveToDownloads(
        ctx: Context,
        bytes: ByteArray,
        fileName: String,
        mimeType: String = "application/x-x509-ca-cert",
    ): String {
        return try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                val values = ContentValues().apply {
                    put(MediaStore.Downloads.DISPLAY_NAME, fileName)
                    put(MediaStore.Downloads.MIME_TYPE, mimeType)
                    put(MediaStore.Downloads.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS)
                }
                val uri = ctx.contentResolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
                if (uri != null) {
                    ctx.contentResolver.openOutputStream(uri)?.use { it.write(bytes) }
                    return "Download/$fileName"
                }
            }
            @Suppress("DEPRECATION")
            val dir = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS)
            dir.mkdirs()
            val f = File(dir, fileName)
            f.writeBytes(bytes)
            f.absolutePath
        } catch (_: Exception) {
            val fallback = File(ctx.getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS), fileName)
            fallback.writeBytes(bytes)
            fallback.absolutePath
        }
    }

    /**
     * Root 环境下直装系统级证书（Android 14+ APEX tmpfs 叠加挂载，Android 13- 直写 /system）。
     */
    fun installSystemCertRoot(ctx: Context, pemBytes: ByteArray, hashFileName: String): Map<String, Any> {
        val cert = parsePemCert(pemBytes)
        val finalHash = hashFileName.ifBlank { if (cert != null) computeAndroidCertHash(cert) else "" }
        if (finalHash.isBlank() || !CERT_FILE_REGEX.matches(finalHash)) {
            return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_invalid_hash_name))
        }
        if (!checkRootAvailable()) {
            return mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_no_root_hint))
        }
        val tmp = File(ctx.cacheDir, finalHash)
        tmp.writeBytes(pemBytes)

        val script = if (Build.VERSION.SDK_INT >= 34) {
            """
            set -e
            APEX_DIR="/apex/com.android.conscrypt/cacerts"
            STAGE_DIR="$(mktemp -d /data/local/tmp/qing-cacerts.XXXXXX)"
            chmod 0700 "${'$'}STAGE_DIR"
            trap 'rm -rf "${'$'}STAGE_DIR"' EXIT

            nsenter -t 1 -m -- /system/bin/sh -c "cp ${'$'}APEX_DIR/* ${'$'}STAGE_DIR/" 2>/dev/null || true
            if [ -z "$(ls -A "${'$'}STAGE_DIR" 2>/dev/null)" ]; then
                for p in 1 $(pidof zygote zygote64 system_server 2>/dev/null); do
                    nsenter -t "${'$'}p" -m -- umount "${'$'}APEX_DIR" 2>/dev/null || true
                done
                nsenter -t 1 -m -- /system/bin/sh -c "cp ${'$'}APEX_DIR/* ${'$'}STAGE_DIR/"
            fi

            cp "${tmp.absolutePath}" "${'$'}STAGE_DIR/$finalHash"
            chmod 644 "${'$'}STAGE_DIR"/*

            inject_pid() {
                local pid="${'$'}1"
                [ -z "${'$'}pid" ] && return 0
                [ ! -e "/proc/${'$'}pid/ns/mnt" ] && return 0
                nsenter -t "${'$'}pid" -m -- /system/bin/sh -c "
                    if ! grep -q ' ${'$'}APEX_DIR tmpfs' /proc/mounts 2>/dev/null; then
                        mount -t tmpfs tmpfs ${'$'}APEX_DIR || exit 0
                    fi
                    cp ${'$'}STAGE_DIR/* ${'$'}APEX_DIR/
                    chown root:root ${'$'}APEX_DIR/* 2>/dev/null || true
                    chmod 644 ${'$'}APEX_DIR/* 2>/dev/null || true
                    chcon -R u:object_r:system_file:s0 ${'$'}APEX_DIR 2>/dev/null || true
                " 2>/dev/null || true
            }

            for pid in 1 $(pidof zygote zygote64 system_server 2>/dev/null) ${'$'}${'$'}; do
                inject_pid "${'$'}pid"
            done

            rm -rf "${'$'}STAGE_DIR"
            nsenter -t 1 -m -- test -f "${'$'}APEX_DIR/$finalHash"
            echo "OK_APEX_GLOBAL"
            """.trimIndent()
        } else {
            """
            set -e
            mount -o rw,remount /system 2>/dev/null || mount -o rw,remount / 2>/dev/null || true
            cp "${tmp.absolutePath}" "/system/etc/security/cacerts/$finalHash"
            chmod 644 "/system/etc/security/cacerts/$finalHash"
            chown root:root "/system/etc/security/cacerts/$finalHash"
            chcon u:object_r:system_file:s0 "/system/etc/security/cacerts/$finalHash" 2>/dev/null || true
            echo "OK_LEGACY"
            """.trimIndent()
        }

        val (code, out) = runRootCommand(script)
        return if (code == 0) {
            mapOf("ok" to true, "message" to QingLocaleHelper.getString(ctx, R.string.cert_msg_system_installed, finalHash), "detail" to out.trim())
        } else {
            mapOf("ok" to false, "error" to QingLocaleHelper.getString(ctx, R.string.cert_err_root_install, code, out.trim()))
        }
    }

    /**
     * 协同模式：从桌面端常驻管理端口拉取桌面端根 CA 证书并本地计算 SHA-256 与 Android 哈希文件名。
     */
    fun fetchDesktopCertBundle(controlAddr: String): FetchedCert {
        val clean = controlAddr.trim().removePrefix("http://").removePrefix("https://").substringBefore("/")
        val url = URL("http://$clean/api/cert/download?format=pem")
        val pem = NetworkMonitor.executeLanAwareHttp(url, connectTimeoutMs = 5000, readTimeoutMs = 5000) { conn ->
            conn.requestMethod = "GET"
            if (conn.responseCode !in 200..299) {
                throw IllegalStateException("Failed to download desktop CA: HTTP ${conn.responseCode}")
            }
            conn.inputStream.readBytes()
        }
        val cert = parsePemCert(pem) ?: throw IllegalStateException("Desktop returned an invalid PEM certificate")
        val sha = certSha256(cert)
        val shaCompact = sha.replace(":", "").uppercase(Locale.US)
        val hashFile = computeAndroidCertHash(cert)
        val cn = extractCN(cert.subjectX500Principal.name)
        return FetchedCert(
            pemBytes = pem,
            sha256 = sha,
            sha256Compact = shaCompact,
            hashFile = hashFile,
            subjectCN = cn,
        )
    }

    fun fetchDesktopCert(collabAddr: String): ByteArray =
        fetchDesktopCertBundle(collabAddr).pemBytes
}
