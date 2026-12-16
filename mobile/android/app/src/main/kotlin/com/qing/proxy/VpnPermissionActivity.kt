package com.qing.proxy

import android.app.Activity
import android.content.Intent
import android.net.VpnService
import android.os.Bundle

/**
 * 透明桥接页：当用户首次点击状态栏磁贴且系统尚未授予 VPN 权限时弹出，
 * 授权通过后立即启动 QingVpnService 并销毁自身，保持无打扰体验。
 */
class VpnPermissionActivity : Activity() {

    companion object {
        private const val REQ_VPN = 3001
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val prepareIntent = VpnService.prepare(this)
        if (prepareIntent == null) {
            CollabControlClient.startCaptureWithDesktopWakeup(this)
            finish()
        } else {
            @Suppress("DEPRECATION")
            startActivityForResult(prepareIntent, REQ_VPN)
        }
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode == REQ_VPN && resultCode == RESULT_OK) {
            CollabControlClient.startCaptureWithDesktopWakeup(this)
        }
        QingTileService.requestRefresh(this)
        finish()
    }
}
