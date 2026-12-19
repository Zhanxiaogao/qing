package com.qing.proxy

/**
 * Go 侧通过 JNI 回调给 Kotlin 的能力接口（由 QingVpnService 及空闲网络桥接实现）。
 */
interface QingVpnCallbacks {
    fun queryPackage(proto: Int, srcIp: String, srcPort: Int, dstIp: String, dstPort: Int): String
    fun protectFd(fd: Int): Boolean
    fun protectLanFd(fd: Int): Boolean
    fun encryptSecret(plain: String): String
    fun decryptSecret(cipher: String): String
    fun controlCapture(action: String): String
}

/**
 * libqingcore.so 的 JNI 入口，方法签名与 src/core/cmd/androidlib/jni_bridge.c 严格 1:1 对应。
 */
object QingCoreJni {
    init {
        System.loadLibrary("qingcore")
    }

    external fun nativeRegisterCallbacks(cb: QingVpnCallbacks?)
    external fun nativeClearCallbacks()
    external fun nativeStartCore(dataDir: String, proxyPort: Int, apiPort: Int): String
    external fun nativeStopCore(): String
    external fun nativeStartTun(
        tunFd: Int,
        mtu: Int,
        mode: String,
        collabAddr: String,
        blockQuic: Boolean,
        dnsServer: String,
    ): String
    external fun nativeStopTun(): String
    external fun nativeUpdateMode(mode: String, collabAddr: String): String
    external fun nativeUpdateNetwork(dnsServersCsv: String): String
    external fun nativeGetStatus(): String
    external fun nativeDiscoverDesktops(timeoutMs: Int): String
    external fun nativePingDesktop(addr: String): String
    external fun nativePushAppInfo(addr: String, deviceName: String, appsJson: String): String
    external fun nativeSetUpstreamProxy(upstreamUrl: String): String
    external fun nativeInstallCollabSubCA(
        rootPem: String,
        subCertPem: String,
        subKeyPem: String,
        desktopName: String,
    ): String
    external fun nativeClearCollabSubCA(regenerate: Boolean): String
    external fun nativeSetMCPLan(enabled: Boolean, port: Int, autoEnableToken: Boolean): String
    external fun nativeGetMCPLanStatus(): String
}
