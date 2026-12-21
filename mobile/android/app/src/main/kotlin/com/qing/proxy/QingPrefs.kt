package com.qing.proxy

import android.content.Context
import android.content.SharedPreferences
import org.json.JSONArray
import org.json.JSONObject
import java.util.UUID

/**
 * 供 Flutter UI、QingVpnService、QingTileService 共享的持久化配置真源。
 * 支持多桌面端配置管理、自定义别名以及老版本单桌面端配置的自动无感迁移。
 */
object QingPrefs {
    private const val PREF_NAME = "qing_proxy_prefs"
    private const val KEY_MODE = "mode" // standalone | collaborative
    private const val KEY_COLLAB_ADDR = "collab_addr"
    private const val KEY_COLLAB_API_ADDR = "collab_api_addr"
    private const val KEY_COLLAB_TOKEN = "collab_token"
    private const val KEY_COLLAB_NAME = "collab_name"
    private const val KEY_COLLAB_DESKTOPS = "collab_desktops"
    private const val KEY_ACTIVE_DESKTOP_ID = "active_desktop_id"
    private const val KEY_DEVICE_ID = "device_id"
    private const val KEY_FILTER_MODE = "filter_mode" // all | whitelist | blacklist
    private const val KEY_FILTER_PACKAGES = "filter_packages"
    private const val KEY_BLOCK_QUIC = "block_quic"
    private const val KEY_DNS_SERVER = "dns_server"
    private const val KEY_UPSTREAM_PROXY = "upstream_proxy"
    private const val KEY_CAPTURING = "capturing"
    private const val KEY_BATTERY_OPT_DISMISSED = "battery_opt_dismissed"
    private const val KEY_MCP_LAN_ENABLED = "mcp_lan_enabled"
    private const val KEY_MCP_LAN_PORT = "mcp_lan_port"
    private const val KEY_APP_LOCALE = "app_locale"
    private const val KEY_UPDATE_SOURCE = "update_source"
    private const val KEY_UPDATE_CUSTOM_MIRROR = "update_custom_mirror"

    const val MODE_STANDALONE = "standalone"
    const val MODE_COLLABORATIVE = "collaborative"

    const val KIND_QING = "qing"
    const val KIND_GENERIC = "generic"

    const val FILTER_ALL = "all"
    const val FILTER_WHITELIST = "whitelist"
    const val FILTER_BLACKLIST = "blacklist"

    data class DesktopProfile(
        val id: String,
        val proxyAddr: String,
        val controlAddr: String,
        val token: String,
        val defaultName: String,
        val customName: String = "",
        val caSha256: String = "",
        val caHashFile: String = "",
        val lastUsedAt: Long = 0L,
        val kind: String = KIND_QING,
    ) {
        val isQingDesktop: Boolean
            get() = kind != KIND_GENERIC

        val displayName: String
            get() = customName.trim().ifEmpty {
                defaultName.trim().ifEmpty { proxyAddr.trim() }
            }

        val effectiveControlAddr: String
            get() {
                if (!isQingDesktop) return ""
                val c = controlAddr.trim()
                if (c.isNotEmpty()) return c
                val p = proxyAddr.trim()
                if (p.isEmpty()) return ""
                return CollabControlClient.replacePort(p, 9001)
            }

        fun toMap(): Map<String, Any> = mapOf(
            "id" to id,
            "proxyAddr" to proxyAddr,
            "controlAddr" to controlAddr,
            "token" to token,
            "defaultName" to defaultName,
            "customName" to customName,
            "displayName" to displayName,
            "caSha256" to caSha256,
            "caHashFile" to caHashFile,
            "lastUsedAt" to lastUsedAt,
            "kind" to kind,
        )

        fun toJson(): JSONObject = JSONObject().apply {
            put("id", id)
            put("proxyAddr", proxyAddr)
            put("controlAddr", controlAddr)
            put("token", token)
            put("defaultName", defaultName)
            put("customName", customName)
            put("caSha256", caSha256)
            put("caHashFile", caHashFile)
            put("lastUsedAt", lastUsedAt)
            put("kind", kind)
        }

        companion object {
            fun fromJson(j: JSONObject): DesktopProfile {
                val proxy = j.optString("proxyAddr", "").trim()
                val ctrl = j.optString("controlAddr", "").trim()
                val sha = j.optString("caSha256", "").trim().replace(":", "").uppercase()
                val rawKind = j.optString("kind", "").trim()
                val resolvedKind = when (rawKind) {
                    KIND_GENERIC -> KIND_GENERIC
                    KIND_QING -> KIND_QING
                    else -> if (sha.isNotEmpty() || ctrl.isNotEmpty()) KIND_QING else KIND_GENERIC
                }
                return DesktopProfile(
                    id = j.optString("id", "").ifEmpty { newId() },
                    proxyAddr = proxy,
                    controlAddr = if (resolvedKind == KIND_GENERIC) "" else ctrl,
                    token = j.optString("token", "").trim(),
                    defaultName = j.optString("defaultName", "").trim(),
                    customName = j.optString("customName", "").trim(),
                    caSha256 = sha,
                    caHashFile = j.optString("caHashFile", "").trim(),
                    lastUsedAt = j.optLong("lastUsedAt", 0L),
                    kind = resolvedKind,
                )
            }

            fun newId(): String = "desk-${UUID.randomUUID().toString().replace("-", "").take(10)}"
        }
    }

    private fun sp(ctx: Context): SharedPreferences =
        ctx.applicationContext.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)

    fun getMode(ctx: Context): String =
        sp(ctx).getString(KEY_MODE, MODE_STANDALONE) ?: MODE_STANDALONE

    fun setMode(ctx: Context, mode: String) {
        val m = if (mode == MODE_COLLABORATIVE) MODE_COLLABORATIVE else MODE_STANDALONE
        sp(ctx).edit().putString(KEY_MODE, m).apply()
    }

    fun getCollabAddr(ctx: Context): String =
        sp(ctx).getString(KEY_COLLAB_ADDR, "") ?: ""

    fun setCollabAddr(ctx: Context, addr: String) {
        sp(ctx).edit().putString(KEY_COLLAB_ADDR, addr.trim()).apply()
    }

    fun getCollabApiAddr(ctx: Context): String {
        val active = getActiveDesktop(ctx)
        if (active != null && !active.isQingDesktop) return ""
        return sp(ctx).getString(KEY_COLLAB_API_ADDR, "") ?: ""
    }

    fun setCollabApiAddr(ctx: Context, addr: String) {
        sp(ctx).edit().putString(KEY_COLLAB_API_ADDR, addr.trim()).apply()
    }

    fun getCollabToken(ctx: Context): String =
        sp(ctx).getString(KEY_COLLAB_TOKEN, "") ?: ""

    fun setCollabToken(ctx: Context, token: String) {
        sp(ctx).edit().putString(KEY_COLLAB_TOKEN, token.trim()).apply()
    }

    fun getDeviceId(ctx: Context): String {
        val prefs = sp(ctx)
        var id = prefs.getString(KEY_DEVICE_ID, "") ?: ""
        if (id.isEmpty()) {
            id = UUID.randomUUID().toString().replace("-", "").take(12)
            prefs.edit().putString(KEY_DEVICE_ID, id).apply()
        }
        return id
    }

    fun getCollabName(ctx: Context): String =
        sp(ctx).getString(KEY_COLLAB_NAME, "") ?: ""

    fun setCollabName(ctx: Context, name: String) {
        sp(ctx).edit().putString(KEY_COLLAB_NAME, name.trim()).apply()
    }

    // ---- 多桌面端管理 ----

    fun getDesktops(ctx: Context): List<DesktopProfile> {
        val prefs = sp(ctx)
        val raw = prefs.getString(KEY_COLLAB_DESKTOPS, "") ?: ""
        val list = ArrayList<DesktopProfile>()
        if (raw.isNotEmpty()) {
            try {
                val arr = JSONArray(raw)
                for (i in 0 until arr.length()) {
                    val obj = arr.optJSONObject(i) ?: continue
                    val p = DesktopProfile.fromJson(obj)
                    if (p.proxyAddr.isNotEmpty()) {
                        list.add(p)
                    }
                }
            } catch (_: Exception) {
            }
        }
        // 老版本单桌面端配置自动无感迁移
        if (list.isEmpty()) {
            val legacyAddr = getCollabAddr(ctx).trim()
            if (legacyAddr.isNotEmpty()) {
                val migrated = DesktopProfile(
                    id = DesktopProfile.newId(),
                    proxyAddr = legacyAddr,
                    controlAddr = getCollabApiAddr(ctx).trim(),
                    token = getCollabToken(ctx).trim(),
                    defaultName = getCollabName(ctx).trim().ifEmpty { legacyAddr },
                    lastUsedAt = System.currentTimeMillis(),
                )
                list.add(migrated)
                saveDesktopsInternal(prefs, list, migrated.id)
            }
        }
        return list
    }

    fun getActiveDesktopId(ctx: Context): String {
        val desktops = getDesktops(ctx)
        if (desktops.isEmpty()) return ""
        val cur = sp(ctx).getString(KEY_ACTIVE_DESKTOP_ID, "") ?: ""
        if (cur.isNotEmpty() && desktops.any { it.id == cur }) {
            return cur
        }
        return desktops.first().id
    }

    fun getActiveDesktop(ctx: Context): DesktopProfile? {
        val desktops = getDesktops(ctx)
        if (desktops.isEmpty()) return null
        val activeId = getActiveDesktopId(ctx)
        return desktops.firstOrNull { it.id == activeId } ?: desktops.first()
    }

    /**
     * 获取当前协同目标展示名称：优先自定义别名 > 桌面端自有名称 > 旧字段名称 > IP:端口。
     */
    fun getActiveDesktopDisplayName(ctx: Context): String {
        val active = getActiveDesktop(ctx)
        if (active != null) return active.displayName
        return getCollabName(ctx).trim().ifEmpty { getCollabAddr(ctx).trim() }
    }

    private fun saveDesktopsInternal(
        prefs: SharedPreferences,
        list: List<DesktopProfile>,
        activeId: String,
    ) {
        val arr = JSONArray()
        for (d in list) {
            arr.put(d.toJson())
        }
        val active = list.firstOrNull { it.id == activeId } ?: list.firstOrNull()
        val ed = prefs.edit()
            .putString(KEY_COLLAB_DESKTOPS, arr.toString())
            .putString(KEY_ACTIVE_DESKTOP_ID, active?.id ?: "")
        if (active != null) {
            ed.putString(KEY_COLLAB_ADDR, active.proxyAddr)
                .putString(KEY_COLLAB_API_ADDR, active.effectiveControlAddr)
                .putString(KEY_COLLAB_TOKEN, active.token)
                .putString(KEY_COLLAB_NAME, active.displayName)
        } else {
            ed.putString(KEY_COLLAB_ADDR, "")
                .putString(KEY_COLLAB_API_ADDR, "")
                .putString(KEY_COLLAB_TOKEN, "")
                .putString(KEY_COLLAB_NAME, "")
        }
        ed.apply()
    }

    /**
     * 新增或更新一台桌面端：优先按 caSha256 去重（同一台电脑换 IP 仍保留自定义别名），
     * 其次按 id 或 proxyAddr 匹配。
     */
    fun upsertDesktop(
        ctx: Context,
        proxyAddr: String,
        controlAddr: String,
        token: String,
        defaultName: String,
        caSha256: String = "",
        caHashFile: String = "",
        customName: String? = null,
        id: String? = null,
        setActive: Boolean = true,
        kind: String = KIND_QING,
    ): DesktopProfile {
        val prefs = sp(ctx)
        val list = getDesktops(ctx).toMutableList()
        val normKind = if (kind == KIND_GENERIC) KIND_GENERIC else KIND_QING
        val normSha = if (normKind == KIND_GENERIC) "" else caSha256.trim().replace(":", "").uppercase()
        val normProxy = proxyAddr.trim()
        val normCtrl = if (normKind == KIND_GENERIC) "" else controlAddr.trim()
        val normDefault = defaultName.trim().ifEmpty { normProxy }

        val matchIdx = list.indexOfFirst { d ->
            (normKind == KIND_QING && normSha.isNotEmpty() && d.caSha256.isNotEmpty() && d.caSha256.equals(normSha, ignoreCase = true)) ||
                (!id.isNullOrBlank() && d.id == id) ||
                (normProxy.isNotEmpty() && d.proxyAddr.equals(normProxy, ignoreCase = true))
        }

        val now = System.currentTimeMillis()
        val saved = if (matchIdx >= 0) {
            val old = list[matchIdx]
            val updated = old.copy(
                proxyAddr = normProxy.ifEmpty { old.proxyAddr },
                controlAddr = if (normKind == KIND_GENERIC) "" else normCtrl.ifEmpty { old.controlAddr },
                token = token.trim().ifEmpty { old.token },
                defaultName = normDefault.ifEmpty { old.defaultName },
                customName = customName?.trim() ?: old.customName,
                caSha256 = if (normKind == KIND_GENERIC) "" else normSha.ifEmpty { old.caSha256 },
                caHashFile = if (normKind == KIND_GENERIC) "" else caHashFile.trim().ifEmpty { old.caHashFile },
                lastUsedAt = now,
                kind = normKind,
            )
            list[matchIdx] = updated
            updated
        } else {
            val created = DesktopProfile(
                id = if (!id.isNullOrBlank()) id else DesktopProfile.newId(),
                proxyAddr = normProxy,
                controlAddr = normCtrl,
                token = token.trim(),
                defaultName = normDefault,
                customName = customName?.trim() ?: "",
                caSha256 = normSha,
                caHashFile = if (normKind == KIND_GENERIC) "" else caHashFile.trim(),
                lastUsedAt = now,
                kind = normKind,
            )
            list.add(0, created)
            created
        }

        val nextActiveId = if (setActive) saved.id else getActiveDesktopId(ctx).ifEmpty { saved.id }
        saveDesktopsInternal(prefs, list, nextActiveId)
        return saved
    }

    fun selectDesktop(ctx: Context, id: String): DesktopProfile? {
        val prefs = sp(ctx)
        val list = getDesktops(ctx).toMutableList()
        val idx = list.indexOfFirst { it.id == id }
        if (idx < 0) return null
        val updated = list[idx].copy(lastUsedAt = System.currentTimeMillis())
        list[idx] = updated
        saveDesktopsInternal(prefs, list, updated.id)
        return updated
    }

    fun renameDesktop(ctx: Context, id: String, customName: String): DesktopProfile? {
        val prefs = sp(ctx)
        val list = getDesktops(ctx).toMutableList()
        val idx = list.indexOfFirst { it.id == id }
        if (idx < 0) return null
        val updated = list[idx].copy(customName = customName.trim())
        list[idx] = updated
        val activeId = getActiveDesktopId(ctx)
        saveDesktopsInternal(prefs, list, activeId)
        return updated
    }

    fun updateDesktopCertMeta(
        ctx: Context,
        idOrControlAddr: String,
        caSha256: String,
        caHashFile: String,
    ) {
        val prefs = sp(ctx)
        val list = getDesktops(ctx).toMutableList()
        val normSha = caSha256.trim().replace(":", "").uppercase()
        val idx = list.indexOfFirst {
            it.id == idOrControlAddr ||
                it.effectiveControlAddr.equals(idOrControlAddr.trim(), ignoreCase = true) ||
                it.proxyAddr.equals(idOrControlAddr.trim(), ignoreCase = true)
        }
        if (idx < 0) return
        list[idx] = list[idx].copy(
            caSha256 = normSha.ifEmpty { list[idx].caSha256 },
            caHashFile = caHashFile.trim().ifEmpty { list[idx].caHashFile },
        )
        saveDesktopsInternal(prefs, list, getActiveDesktopId(ctx))
    }

    /**
     * 远程唤起桌面端抓包返回了新的代理监听端口时，同步修正当前活跃桌面端的 proxyAddr 端口，
     * 避免手机 TUN 仍向旧端口拨号导致「抓包开着但无法抓取请求」。
     */
    fun updateActiveDesktopProxyPort(ctx: Context, proxyPort: Int): DesktopProfile? {
        if (proxyPort <= 0) return null
        val prefs = sp(ctx)
        val list = getDesktops(ctx).toMutableList()
        val activeId = getActiveDesktopId(ctx)
        val idx = list.indexOfFirst { it.id == activeId }.let { if (it >= 0) it else if (list.isNotEmpty()) 0 else -1 }
        if (idx < 0) {
            val curAddr = getCollabAddr(ctx)
            if (curAddr.isBlank()) return null
            val nextAddr = CollabControlClient.replacePort(curAddr, proxyPort)
            if (nextAddr.isNotBlank() && nextAddr != curAddr) {
                setCollabAddr(ctx, nextAddr)
            }
            return null
        }
        val cur = list[idx]
        val base = cur.proxyAddr.ifBlank { cur.effectiveControlAddr }
        val nextProxy = CollabControlClient.replacePort(base, proxyPort)
        if (nextProxy.isBlank() || nextProxy == cur.proxyAddr) {
            return null
        }
        val updated = cur.copy(proxyAddr = nextProxy)
        list[idx] = updated
        saveDesktopsInternal(prefs, list, updated.id)
        return updated
    }

    /**
     * 当桌面端 DHCP 换 IP、切 Wi-Fi 或改端口后经局域网自动寻回匹配到同一台设备时，
     * 原子更新其代理地址与控制地址，保留用户自定义别名与既有配对授权码。
     */
    fun updateActiveDesktopEndpoints(
        ctx: Context,
        proxyAddr: String,
        controlAddr: String,
        defaultName: String = "",
        caSha256: String = "",
        caHashFile: String = "",
    ): DesktopProfile? {
        val normProxy = proxyAddr.trim()
        val normCtrl = controlAddr.trim()
        if (normProxy.isEmpty() && normCtrl.isEmpty()) return null
        val prefs = sp(ctx)
        val list = getDesktops(ctx).toMutableList()
        val activeId = getActiveDesktopId(ctx)
        val idx = list.indexOfFirst { it.id == activeId }.let { if (it >= 0) it else if (list.isNotEmpty()) 0 else -1 }
        if (idx < 0) {
            if (normProxy.isNotEmpty()) setCollabAddr(ctx, normProxy)
            if (normCtrl.isNotEmpty()) setCollabApiAddr(ctx, normCtrl)
            return null
        }
        val cur = list[idx]
        val normSha = caSha256.trim().replace(":", "").uppercase()
        val updated = cur.copy(
            proxyAddr = normProxy.ifEmpty { cur.proxyAddr },
            controlAddr = normCtrl.ifEmpty { cur.controlAddr },
            defaultName = defaultName.trim().ifEmpty { cur.defaultName },
            caSha256 = normSha.ifEmpty { cur.caSha256 },
            caHashFile = caHashFile.trim().ifEmpty { cur.caHashFile },
            lastUsedAt = System.currentTimeMillis(),
        )
        list[idx] = updated
        saveDesktopsInternal(prefs, list, updated.id)
        return updated
    }

    fun deleteDesktop(ctx: Context, id: String): Boolean {
        val prefs = sp(ctx)
        val list = getDesktops(ctx).toMutableList()
        val removed = list.removeAll { it.id == id }
        if (!removed) return false
        val prevActive = prefs.getString(KEY_ACTIVE_DESKTOP_ID, "") ?: ""
        val nextActive = if (prevActive == id) (list.firstOrNull()?.id ?: "") else prevActive
        saveDesktopsInternal(prefs, list, nextActive)
        if (list.isEmpty() && getMode(ctx) == MODE_COLLABORATIVE) {
            setMode(ctx, MODE_STANDALONE)
        }
        return true
    }

    fun getFilterMode(ctx: Context): String =
        sp(ctx).getString(KEY_FILTER_MODE, FILTER_ALL) ?: FILTER_ALL

    fun setFilterMode(ctx: Context, mode: String) {
        val m = when (mode) {
            FILTER_WHITELIST, FILTER_BLACKLIST -> mode
            else -> FILTER_ALL
        }
        sp(ctx).edit().putString(KEY_FILTER_MODE, m).apply()
    }

    fun getFilterPackages(ctx: Context): Set<String> =
        sp(ctx).getStringSet(KEY_FILTER_PACKAGES, emptySet())?.toSet() ?: emptySet()

    fun setFilterPackages(ctx: Context, pkgs: Collection<String>) {
        sp(ctx).edit().putStringSet(KEY_FILTER_PACKAGES, pkgs.toSet()).apply()
    }

    fun isBlockQuic(ctx: Context): Boolean =
        sp(ctx).getBoolean(KEY_BLOCK_QUIC, true)

    fun setBlockQuic(ctx: Context, enabled: Boolean) {
        sp(ctx).edit().putBoolean(KEY_BLOCK_QUIC, enabled).apply()
    }

    fun getDnsServer(ctx: Context): String =
        sp(ctx).getString(KEY_DNS_SERVER, "223.5.5.5") ?: "223.5.5.5"

    fun setDnsServer(ctx: Context, dns: String) {
        val v = dns.trim().ifEmpty { "223.5.5.5" }
        sp(ctx).edit().putString(KEY_DNS_SERVER, v).apply()
    }

    fun getUpstreamProxy(ctx: Context): String =
        sp(ctx).getString(KEY_UPSTREAM_PROXY, "") ?: ""

    fun setUpstreamProxy(ctx: Context, url: String) {
        sp(ctx).edit().putString(KEY_UPSTREAM_PROXY, url.trim()).apply()
    }

    fun isCapturing(ctx: Context): Boolean =
        sp(ctx).getBoolean(KEY_CAPTURING, false)

    fun setCapturing(ctx: Context, running: Boolean) {
        sp(ctx).edit().putBoolean(KEY_CAPTURING, running).apply()
    }

    fun isBatteryOptDismissed(ctx: Context): Boolean =
        sp(ctx).getBoolean(KEY_BATTERY_OPT_DISMISSED, false)

    fun setBatteryOptDismissed(ctx: Context, dismissed: Boolean) {
        sp(ctx).edit().putBoolean(KEY_BATTERY_OPT_DISMISSED, dismissed).apply()
    }

    fun isMcpLanEnabled(ctx: Context): Boolean =
        sp(ctx).getBoolean(KEY_MCP_LAN_ENABLED, false)

    fun setMcpLanEnabled(ctx: Context, enabled: Boolean) {
        sp(ctx).edit().putBoolean(KEY_MCP_LAN_ENABLED, enabled).apply()
    }

    fun getMcpLanPort(ctx: Context): Int {
        val p = sp(ctx).getInt(KEY_MCP_LAN_PORT, 19002)
        return if (p in 1..65535) p else 19002
    }

    fun setMcpLanPort(ctx: Context, port: Int) {
        val p = if (port in 1..65535) port else 19002
        sp(ctx).edit().putInt(KEY_MCP_LAN_PORT, p).apply()
    }

    fun getAppLocale(ctx: Context): String =
        sp(ctx).getString(KEY_APP_LOCALE, "system") ?: "system"

    fun setAppLocale(ctx: Context, mode: String) {
        sp(ctx).edit().putString(KEY_APP_LOCALE, QingLocaleHelper.normalizeMode(mode)).apply()
    }

    fun getUpdateSource(ctx: Context): String {
        val raw = sp(ctx).getString(KEY_UPDATE_SOURCE, "auto")?.trim()?.lowercase().orEmpty()
        return when (raw) {
            "auto", "cn", "github", "custom" -> raw
            else -> "auto"
        }
    }

    fun setUpdateSource(ctx: Context, source: String) {
        val norm = when (source.trim().lowercase()) {
            "cn", "github", "custom" -> source.trim().lowercase()
            else -> "auto"
        }
        sp(ctx).edit().putString(KEY_UPDATE_SOURCE, norm).apply()
    }

    fun getUpdateCustomMirror(ctx: Context): String =
        sp(ctx).getString(KEY_UPDATE_CUSTOM_MIRROR, "")?.trim().orEmpty()

    fun setUpdateCustomMirror(ctx: Context, prefix: String) {
        sp(ctx).edit().putString(KEY_UPDATE_CUSTOM_MIRROR, prefix.trim()).apply()
    }

    fun toMap(ctx: Context): Map<String, Any> {
        val desktops = getDesktops(ctx)
        val activeId = getActiveDesktopId(ctx)
        val displayName = getActiveDesktopDisplayName(ctx)
        return mapOf(
            "mode" to getMode(ctx),
            "collabAddr" to getCollabAddr(ctx),
            "collabApiAddr" to getCollabApiAddr(ctx),
            "collabToken" to getCollabToken(ctx),
            "collabName" to displayName,
            "activeDesktopId" to activeId,
            "desktops" to desktops.map { it.toMap() },
            "deviceId" to getDeviceId(ctx),
            "filterMode" to getFilterMode(ctx),
            "filterPackages" to getFilterPackages(ctx).sorted(),
            "blockQuic" to isBlockQuic(ctx),
            "dnsServer" to getDnsServer(ctx),
            "upstreamProxy" to getUpstreamProxy(ctx),
            "capturing" to isCapturing(ctx),
            "batteryOptDismissed" to isBatteryOptDismissed(ctx),
            "mcpLanEnabled" to isMcpLanEnabled(ctx),
            "mcpLanPort" to getMcpLanPort(ctx),
        )
    }
}
