package com.qing.proxy

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/**
 * 处理协同断流告警通知栏上的快捷操作按钮（一键重连 / 唤起桌面端），
 * 使用户切后台或锁屏下拉通知栏即可直接恢复协同抓包，无需切回主界面。
 */
class CollabActionReceiver : BroadcastReceiver() {
    companion object {
        const val ACTION_RECONNECT = "com.qing.proxy.COLLAB_RECONNECT"
    }

    override fun onReceive(context: Context, intent: Intent?) {
        if (intent?.action != ACTION_RECONNECT) return
        val appCtx = context.applicationContext
        if (QingVpnService.running.get()) {
            QingVpnService.triggerCollabReconnect(appCtx)
        } else {
            CollabControlClient.startCaptureWithDesktopWakeup(appCtx)
        }
    }
}
