package com.qing.proxy

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Build
import android.os.ParcelFileDescriptor
import android.util.Log
import java.net.HttpURLConnection
import java.net.Inet4Address
import java.net.InetAddress
import java.net.Proxy
import java.net.URL
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean

/**
 * 底层物理网络追踪器：
 * - 实时追踪全部非 VPN 物理网络（有线、Wi-Fi、蜂窝），按局域网优先级排序；
 * - 为 VpnService.setUnderlyingNetworks 提供准确底层网络，防止双网并发或漫游时流量漂移掉线；
 * - 为局域网控制请求与 Go 出站 socket 提供物理 Wi-Fi/有线网卡绑定，解决 Wi-Fi+5G 双开连不上桌面端；
 * - 实时提取物理网络真实 DNS，解决企业内网或切网后的域名解析中断。
 */
object NetworkMonitor {
    private const val TAG = "QingNetMonitor"

    data class Snapshot(
        val underlying: Array<Network>,
        val lanNetwork: Network?,
        val dnsServers: List<String>,
        val label: String,
    )

    private val started = AtomicBoolean(false)
    @Volatile
    private var appCtx: Context? = null
    @Volatile
    private var cm: ConnectivityManager? = null
    @Volatile
    private var listener: ((Snapshot) -> Unit)? = null
    @Volatile
    private var idleListener: ((Snapshot) -> Unit)? = null

    private val capsMap = ConcurrentHashMap<Network, NetworkCapabilities>()
    private val linkMap = ConcurrentHashMap<Network, LinkProperties>()

    private val callback = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) {
            refreshNetworkMeta(network)
            dispatchSnapshot()
        }

        override fun onCapabilitiesChanged(network: Network, networkCapabilities: NetworkCapabilities) {
            if (!networkCapabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)) {
                capsMap.remove(network)
                linkMap.remove(network)
            } else {
                capsMap[network] = networkCapabilities
            }
            dispatchSnapshot()
        }

        override fun onLinkPropertiesChanged(network: Network, linkProperties: LinkProperties) {
            linkMap[network] = linkProperties
            dispatchSnapshot()
        }

        override fun onLost(network: Network) {
            capsMap.remove(network)
            linkMap.remove(network)
            dispatchSnapshot()
        }
    }

    fun start(ctx: Context) {
        appCtx = ctx.applicationContext
        val manager = ctx.applicationContext.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        cm = manager
        if (!started.compareAndSet(false, true)) {
            seedFromCurrentNetworks(manager)
            return
        }
        seedFromCurrentNetworks(manager)
        try {
            // 显式监听所有非 VPN 物理网络（包含暂未连通公网但可访问局域网桌面端的纯内网 Wi-Fi）。
            val req = NetworkRequest.Builder()
                .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
                .build()
            manager.registerNetworkCallback(req, callback)
        } catch (e: Exception) {
            started.set(false)
            Log.w(TAG, "registerNetworkCallback failed: ${e.message}")
        }
    }

    fun setListener(cb: ((Snapshot) -> Unit)?) {
        listener = cb
    }

    /** 供停抓态 UI 实时接收物理网卡变化，避免设置页底层网络停留在旧值或「检测中」。 */
    fun setIdleListener(cb: ((Snapshot) -> Unit)?) {
        idleListener = cb
    }

    private fun seedFromCurrentNetworks(manager: ConnectivityManager) {
        try {
            @Suppress("DEPRECATION")
            val all = manager.allNetworks
            for (n in all) {
                refreshNetworkMeta(n)
            }
        } catch (_: Exception) {
        }
    }

    private fun refreshNetworkMeta(network: Network) {
        val manager = cm ?: return
        try {
            val caps = manager.getNetworkCapabilities(network)
            if (caps != null && caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)) {
                capsMap[network] = caps
                manager.getLinkProperties(network)?.let { linkMap[network] = it }
            } else {
                capsMap.remove(network)
                linkMap.remove(network)
            }
        } catch (_: Exception) {
        }
    }

    private fun networkScore(caps: NetworkCapabilities): Int {
        var score = 0
        when {
            caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> score += 400
            caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> score += 300
            caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> score += 100
            else -> score += 50
        }
        if (caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)) score += 30
        if (caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)) score += 20
        return score
    }

    fun orderedUnderlyingNetworks(): Array<Network>? {
        val list = orderedPhysicalEntries()
        if (list.isEmpty()) return null
        return list.map { it.first }.toTypedArray()
    }

    fun bestLanNetwork(): Network? {
        val list = orderedPhysicalEntries()
        for ((net, caps) in list) {
            if (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) ||
                caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
            ) {
                return net
            }
        }
        return null
    }

    fun hasLanTransport(): Boolean = bestLanNetwork() != null

    fun activeNetworkLabel(ctx: Context? = appCtx): String {
        val list = orderedPhysicalEntries()
        if (list.isEmpty()) return if (ctx != null) QingLocaleHelper.getString(ctx, R.string.net_unavailable) else "No Network"
        var hasWifi = false
        var hasEth = false
        var hasCell = false
        for ((_, caps) in list) {
            if (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) hasEth = true
            if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) hasWifi = true
            if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) hasCell = true
        }
        return when {
            hasEth && hasWifi -> if (ctx != null) QingLocaleHelper.getString(ctx, R.string.net_eth_wifi) else "Ethernet + Wi-Fi"
            hasEth -> if (ctx != null) QingLocaleHelper.getString(ctx, R.string.net_ethernet) else "Ethernet"
            hasWifi && hasCell -> if (ctx != null) QingLocaleHelper.getString(ctx, R.string.net_wifi_lan_pref) else "Wi-Fi (LAN preferred)"
            hasWifi -> "Wi-Fi"
            hasCell -> if (ctx != null) QingLocaleHelper.getString(ctx, R.string.net_mobile) else "Mobile Data"
            else -> if (ctx != null) QingLocaleHelper.getString(ctx, R.string.net_connected) else "Connected"
        }
    }

    fun activeDnsServers(userDns: String = ""): List<String> {
        val out = LinkedHashSet<String>()
        val entries = orderedPhysicalEntries()
        // 优先收录物理网卡下发的 IPv4 DNS，保障公司内网域名及本地网关解析畅通。
        for ((net, _) in entries) {
            val lp = linkMap[net] ?: continue
            for (addr in lp.dnsServers) {
                if (addr is Inet4Address) {
                    val host = addr.hostAddress?.trim().orEmpty()
                    if (isUsableDnsHost(host)) out.add(host)
                }
            }
        }
        val trimmedUser = userDns.trim()
        if (trimmedUser.isNotEmpty() && isUsableDnsHost(trimmedUser)) {
            out.add(trimmedUser)
        }
        out.add("223.5.5.5")
        out.add("119.29.29.29")
        return out.toList()
    }

    private fun isUsableDnsHost(host: String): Boolean {
        if (host.isEmpty()) return false
        if (host.startsWith("127.") || host == "::1" || host.startsWith("10.215.0.")) return false
        return try {
            val ip = InetAddress.getByName(host)
            !ip.isLoopbackAddress && !ip.isAnyLocalAddress
        } catch (_: Exception) {
            false
        }
    }

    fun snapshot(userDns: String = ""): Snapshot {
        val ordered = orderedPhysicalEntries().map { it.first }.toTypedArray()
        return Snapshot(
            underlying = ordered,
            lanNetwork = bestLanNetwork(),
            dnsServers = activeDnsServers(userDns),
            label = activeNetworkLabel(),
        )
    }

    private fun orderedPhysicalEntries(): List<Pair<Network, NetworkCapabilities>> {
        val manager = cm
        if (capsMap.isEmpty()) {
            manager?.let { seedFromCurrentNetworks(it) }
        } else if (manager != null) {
            // 部分定制系统偶发漏发 onLost 回调，按当前 ConnectivityManager 复核并剔除已失效网络句柄。
            val iter = capsMap.entries.iterator()
            while (iter.hasNext()) {
                val entry = iter.next()
                val live = try {
                    manager.getNetworkCapabilities(entry.key)
                } catch (_: Exception) {
                    null
                }
                if (live == null || !live.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)) {
                    iter.remove()
                    linkMap.remove(entry.key)
                } else {
                    entry.setValue(live)
                }
            }
            if (capsMap.isEmpty()) {
                seedFromCurrentNetworks(manager)
            }
        }
        return capsMap.entries
            .filter { it.value.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN) }
            .filter { it.value.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_RESTRICTED) }
            .filter {
                Build.VERSION.SDK_INT < Build.VERSION_CODES.P ||
                    it.value.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_SUSPENDED)
            }
            .filter {
                it.value.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) ||
                    it.value.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) ||
                    it.value.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            }
            .map { it.key to it.value }
            .sortedByDescending { networkScore(it.second) }
    }

    private fun dispatchSnapshot() {
        val cb = listener
        val idleCb = idleListener
        if (cb == null && idleCb == null) return
        try {
            val snap = snapshot()
            cb?.invoke(snap)
            if (cb == null) {
                idleCb?.invoke(snap)
            }
        } catch (e: Exception) {
            Log.w(TAG, "dispatchSnapshot failed: ${e.message}")
        }
    }

    /**
     * 将原生 socket fd 绑定到当前活跃的物理 Wi-Fi / 有线网络：
     * 使用 ParcelFileDescriptor.fromFd(fd) 获取共享底层 struct sock 的 dup fd 并调用公开 SDK
     * Network.bindSocket，修改内核 sk_mark 后立即释放 dup fd，兼容 Android 8~16 且零反射。
     */
    fun bindFdToLanNetwork(fd: Int): Boolean {
        if (fd < 0) return false
        val lanNet = bestLanNetwork() ?: return false
        var dupPfd: ParcelFileDescriptor? = null
        return try {
            dupPfd = ParcelFileDescriptor.fromFd(fd)
            lanNet.bindSocket(dupPfd.fileDescriptor)
            true
        } catch (_: Exception) {
            false
        } finally {
            try {
                dupPfd?.close()
            } catch (_: Exception) {
            }
        }
    }

    fun isLanHost(rawHost: String): Boolean {
        val host = rawHost.trim().trim('[', ']')
        if (host.isEmpty()) return false
        return try {
            val addr = InetAddress.getByName(host)
            if (addr.isLoopbackAddress || addr.isSiteLocalAddress || addr.isLinkLocalAddress) {
                return true
            }
            if (addr is Inet4Address) {
                val b = addr.address
                val b0 = b[0].toInt() and 0xFF
                val b1 = b[1].toInt() and 0xFF
                // 100.64.0.0/10（CGNAT / 企业内网组网网段）
                if (b0 == 100 && b1 in 64..127) return true
            }
            false
        } catch (_: Exception) {
            false
        }
    }

    private fun isBindSocketError(t: Throwable?): Boolean {
        var cur: Throwable? = t
        var depth = 0
        while (cur != null && depth < 6) {
            val msg = cur.message.orEmpty()
            if (msg.contains("Binding socket", ignoreCase = true) ||
                msg.contains("EPERM", ignoreCase = true) ||
                msg.contains("Operation not permitted", ignoreCase = true) ||
                msg.contains("ENONET", ignoreCase = true) ||
                msg.contains("ENETUNREACH", ignoreCase = true)
            ) {
                return true
            }
            cur = cur.cause
            depth++
        }
        return false
    }

    /**
     * 执行局域网优先的 HTTP 请求，并在真正建连（connect/outputStream/responseCode）阶段
     * 触发物理网卡绑定失败（如 Binding socket to network xxx failed: EPERM）时自动回退默认网络重试。
     */
    fun <T> executeLanAwareHttp(
        url: URL,
        connectTimeoutMs: Int = 5000,
        readTimeoutMs: Int = 6000,
        block: (HttpURLConnection) -> T,
    ): T {
        val host = url.host.orEmpty()
        val preferLan = isLanHost(host) && !host.equals("127.0.0.1") && !host.equals("localhost", ignoreCase = true)
        if (preferLan) {
            val lanNet = bestLanNetwork()
            if (lanNet != null) {
                var lanConn: HttpURLConnection? = null
                try {
                    lanConn = (lanNet.openConnection(url, Proxy.NO_PROXY) as HttpURLConnection).apply {
                        connectTimeout = connectTimeoutMs
                        readTimeout = readTimeoutMs
                    }
                    return block(lanConn)
                } catch (e: Exception) {
                    if (!isBindSocketError(e)) {
                        throw e
                    }
                    Log.w(TAG, "LAN bindSocket failed, fallback to default network: ${e.message}")
                } finally {
                    try {
                        lanConn?.disconnect()
                    } catch (_: Exception) {
                    }
                }
            }
        }
        val fallbackConn = (url.openConnection(Proxy.NO_PROXY) as HttpURLConnection).apply {
            connectTimeout = connectTimeoutMs
            readTimeout = readTimeoutMs
        }
        return try {
            block(fallbackConn)
        } finally {
            try {
                fallbackConn.disconnect()
            } catch (_: Exception) {
            }
        }
    }

    /**
     * 局域网优先的 HTTP 连接打开器：
     * 目标是私有/局域网地址且存在 Wi-Fi/有线物理网络时优先绑定该物理网卡发起连接，
     * 避免手机 Wi-Fi + 蜂窝双开时因系统路由切换导致连不上桌面端；若失败自动回退默认网络。
     */
    fun openLanAwareConnection(
        url: URL,
        connectTimeoutMs: Int = 5000,
        readTimeoutMs: Int = 6000,
    ): HttpURLConnection {
        val host = url.host.orEmpty()
        val preferLan = isLanHost(host) && !host.equals("127.0.0.1") && !host.equals("localhost", ignoreCase = true)
        if (preferLan) {
            val lanNet = bestLanNetwork()
            if (lanNet != null) {
                try {
                    return (lanNet.openConnection(url, Proxy.NO_PROXY) as HttpURLConnection).apply {
                        connectTimeout = connectTimeoutMs
                        readTimeout = readTimeoutMs
                    }
                } catch (_: Exception) {
                }
            }
        }
        return (url.openConnection(Proxy.NO_PROXY) as HttpURLConnection).apply {
            connectTimeout = connectTimeoutMs
            readTimeout = readTimeoutMs
        }
    }
}
