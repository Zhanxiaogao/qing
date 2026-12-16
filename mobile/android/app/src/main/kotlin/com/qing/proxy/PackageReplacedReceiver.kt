package com.qing.proxy

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/**
 * 监听应用覆盖升级与设备重启完成广播：
 * 进程被升级终止或重启后，清理持久化中可能残留的旧抓包状态并主动请求刷新快捷磁贴。
 */
class PackageReplacedReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent?) {
        val action = intent?.action ?: return
        if (action == Intent.ACTION_MY_PACKAGE_REPLACED || action == Intent.ACTION_BOOT_COMPLETED) {
            if (!QingVpnService.running.get()) {
                QingPrefs.setCapturing(context, false)
            }
            QingTileService.requestRefresh(context)
        }
    }
}
