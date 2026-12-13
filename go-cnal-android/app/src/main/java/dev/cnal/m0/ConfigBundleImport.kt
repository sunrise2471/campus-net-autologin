package dev.cnal.m0

import android.app.Activity
import android.content.Intent
import android.net.Uri
import android.widget.Button
import android.widget.Toast

/**
 * 配置包导入（schema v1，PC `cnal export` 产出）：SAF 文件选择器选中
 * cnal-config.json 后读全文交给 Go 校验+落盘，凭据经 CredentialSink 落
 * Keystore。拆出本文件只为过 20KB 提交钩子（与导入凭据同属「从 PC 搬
 * 数据」一族，放一起）。
 *
 * 回调式 API：MainActivity 提供 onActivityResult 委托与成功/失败后的
 * 界面刷新，让 Activity 保持纯壳。
 */
object ConfigBundleImport {
    const val REQ = 1001

    fun launch(activity: Activity) {
        val intent = Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
            addCategory(Intent.CATEGORY_OPENABLE)
            type = "application/json"
        }
        activity.startActivityForResult(
            Intent.createChooser(intent, "选择配置包（cnal-config.json）"), REQ)
    }

    /** Activity.onActivityResult 委托入口；返回 true 表示本请求码已消费。 */
    fun onActivityResult(
        activity: MainActivity,
        requestCode: Int, resultCode: Int, data: Intent?,
        onSuccess: (summary: String) -> Unit,
    ): Boolean {
        if (requestCode != REQ || resultCode != Activity.RESULT_OK || data?.data == null) return false
        val uri: Uri = data.data!!
        Toast.makeText(activity, "导入中…", Toast.LENGTH_SHORT).show()
        Thread({
            val result = runCatching {
                val text = activity.contentResolver.openInputStream(uri)!!.use {
                    it.readBytes().toString(Charsets.UTF_8)
                }
                CnalKernel.importBundle(activity, text)
            }
            activity.ui.post {
                result.onSuccess { summary ->
                    onSuccess(summary)
                    Toast.makeText(activity, "导入完成：$summary", Toast.LENGTH_LONG).show()
                }.onFailure { e ->
                    Toast.makeText(activity, "导入失败：${e.message}", Toast.LENGTH_LONG).show()
                }
            }
        }, "import-bundle").start()
        return true
    }
}
