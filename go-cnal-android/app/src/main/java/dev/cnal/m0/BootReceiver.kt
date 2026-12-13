package dev.cnal.m0

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import androidx.core.content.ContextCompat

/**
 * 开机自启（BOOT_COMPLETED）：重启后无需手动打开 app 就恢复守护。
 *
 * 两道闸，避免骚扰与空转：
 *  1. 没保存凭据 → 静默返回（新装用户重启不该收到通知）；
 *  2. goAsync + 后台线程查凭据（SharedPreferences + Keystore 解密不能在
 *     主线程做），判定后才 startForegroundService。
 *
 * Android 12+ 从 BOOT_COMPLETED 启动前台服务是官方允许的场景（不在
 * FGS 启动限制的豁免名单外，android-plan §4.1 已核对 specialUse 不在
 * 6h/24h 超时名单）；服务里凭据不可用会按既有错误链如实报错，不静默。
 */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED) return
        val app = context.applicationContext ?: return
        val result = goAsync()
        // Keystore 解密可能上百毫秒，放后台线程；10s 内必须 finish()（系统上限）。
        Thread {
            try {
                val health = CnalKernel.credentialHealth(app)
                if (health.usable > 0) {
                    ContextCompat.startForegroundService(
                        app,
                        Intent(app, KeeperService::class.java)
                            .setAction(KeeperService.ACTION_START_M1))
                }
            } finally {
                result.finish()
            }
        }.start()
    }
}
