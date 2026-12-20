package com.qing.proxy

import android.app.PendingIntent
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService

/**
 * 安卓状态栏下拉快捷磁贴（Quick Settings Tile）：
 * - 一键按「上次模式（单体 / 协同）」无缝启停抓包；
 * - 副标题实时展示当前模式和协同目标地址；
 * - 首次未授权 VPN 时自动拉起透明授权桥接页（兼容 Android 14/15 PendingIntent 限制）；
 * - 长按磁贴自动进入 App 切换模式或配对桌面端（via QS_TILE_PREFERENCES）。
 */
class QingTileService : TileService() {

    companion object {
        fun requestRefresh(ctx: Context) {
            try {
                requestListeningState(
                    ctx.applicationContext,
                    ComponentName(ctx.applicationContext, QingTileService::class.java),
                )
            } catch (_: Exception) {
            }
        }
    }

    override fun onTileAdded() {
        super.onTileAdded()
        refreshTileVisual()
    }

    override fun onStartListening() {
        super.onStartListening()
        refreshTileVisual()
    }

    override fun onClick() {
        super.onClick()
        val runAction = Runnable {
            if (QingVpnService.running.get()) {
                QingVpnService.stopService(this)
                refreshTileVisual(forceRunning = false)
                return@Runnable
            }

            // 协同模式但尚未配置桌面地址时，打开主界面引导配对
            val mode = QingPrefs.getMode(this)
            val collabAddr = QingPrefs.getCollabAddr(this)
            if (mode == QingPrefs.MODE_COLLABORATIVE && collabAddr.isBlank()) {
                launchActivityFromTile(
                    Intent(this, MainActivity::class.java)
                        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
                        .putExtra("openTab", "collab")
                )
                return@Runnable
            }

            val prepareIntent = VpnService.prepare(this)
            if (prepareIntent == null) {
                // 已拥有 VPN 权限：协同模式下先远程唤起桌面端抓包，成功后再启动 VPN；失败则中止并提示原因
                CollabControlClient.startCaptureWithDesktopWakeup(this) { ok, _ ->
                    refreshTileVisual(forceRunning = ok)
                }
            } else {
                // 首次未授权：弹出透明桥接页完成授权并自动开启抓包
                launchActivityFromTile(
                    Intent(this, VpnPermissionActivity::class.java)
                        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                )
            }
        }

        if (isLocked) {
            unlockAndRun(runAction)
        } else {
            runAction.run()
        }
    }

    private fun launchActivityFromTile(intent: Intent) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            val pi = PendingIntent.getActivity(
                this,
                2001,
                intent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            startActivityAndCollapse(pi)
        } else {
            @Suppress("DEPRECATION")
            startActivityAndCollapse(intent)
        }
    }

    private fun refreshTileVisual(forceRunning: Boolean? = null) {
        val tile = qsTile ?: return
        val isActive = forceRunning ?: QingVpnService.running.get()
        if (forceRunning == null && !QingVpnService.running.get() && QingPrefs.isCapturing(this)) {
            QingPrefs.setCapturing(this, false)
        }
        val mode = QingPrefs.getMode(this)
        val displayName = QingPrefs.getActiveDesktopDisplayName(this)

        tile.state = if (isActive) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        tile.label = QingLocaleHelper.getString(this, R.string.tile_label)

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val fallbackDesktop = QingLocaleHelper.getString(this, R.string.tile_desktop_fallback)
            tile.subtitle = when {
                isActive && mode == QingPrefs.MODE_COLLABORATIVE ->
                    QingLocaleHelper.getString(this, R.string.tile_sub_collab_active, displayName.ifBlank { fallbackDesktop })
                isActive ->
                    QingLocaleHelper.getString(this, R.string.tile_sub_standalone_active)
                mode == QingPrefs.MODE_COLLABORATIVE ->
                    if (displayName.isNotBlank()) {
                        QingLocaleHelper.getString(this, R.string.tile_sub_collab_idle_named, displayName)
                    } else {
                        QingLocaleHelper.getString(this, R.string.tile_sub_collab_idle)
                    }
                else ->
                    QingLocaleHelper.getString(this, R.string.tile_sub_standalone_idle)
            }
        }
        tile.updateTile()
    }
}
