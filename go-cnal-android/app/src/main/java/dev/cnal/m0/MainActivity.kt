package dev.cnal.m0

import android.app.Activity
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.Gravity
import android.util.TypedValue
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import androidx.core.content.ContextCompat
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import java.io.File
import org.json.JSONObject

/**
 * 产品首屏：状态摘要 + 「启动 M1 守护」/「打开面板」/「开发者选项」。
 *
 * 路由规则（LaunchRoute，纯逻辑单测已过）：
 *  - autostart extra → 无人值守测量，不显示 UI，直接起服务并退出；
 *  - 守护在跑且面板 URL 已就绪 → 直达面板（WebView /panel？token=…）；
 *  - 其余（未启动/启动失败/进程刚重启）→ 留在落地页等状态填充。
 *
 * M0 测量仪表已搬进 DeveloperActivity（设置→开发者选项），不占用首屏。
 */
class MainActivity : Activity() {
    private val ui = Handler(Looper.getMainLooper())
    private lateinit var status: TextView
    private lateinit var server: EditText
    private lateinit var credentialStatus: TextView

    // 配置包导入请求码（onActivityResult 老式回调；本 app 无其它 startActivityForResult）。
    private companion object {
        const val REQ_IMPORT_BUNDLE = 1001
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        // A1 无人值守起表入口：adb am start -e autostart 1（服务 exported=false，
        // shell 起不了，只能借 Activity 自己起）。只在带该 extra 时自动起，
        // 不显示 UI，直接退出；正常手点「启动 M1 守护」路径零变化。
        if (intent?.getBooleanExtra("autostart", false) == true) {
            ContextCompat.startForegroundService(
                this, Intent(this, KeeperService::class.java).setAction(KeeperService.ACTION_START))
            finish()
            return
        }

        when (LaunchRoute.decide(
            autostart = false,
            kernelRunning = M0State.running,
            panelUrl = CnalKernel.panelUrl,
        )) {
            LaunchRoute.Screen.PANEL -> openPanel()
            LaunchRoute.Screen.HOME -> {
                setContentView(buildUi())
                askNotificationPermission()
            }
        }
    }

    private fun askNotificationPermission() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return
        val p = android.Manifest.permission.POST_NOTIFICATIONS
        if (checkSelfPermission(p) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(arrayOf(p), 1)
        }
    }

    private fun openPanel() {
        val url = CnalKernel.panelUrl
        if (url.isEmpty()) {
            Toast.makeText(this, "面板尚未就绪，先点「启动 M1 守护」", Toast.LENGTH_SHORT).show()
            setContentView(buildUi())
        } else {
            startActivity(Intent(this, PanelActivity::class.java)
                .putExtra(PanelActivity.EXTRA_URL, url))
        }
    }

    private fun buildUi(): ScrollView {
        val pad = dp(24)
        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(pad, pad, pad, pad)
        }

        root.addView(TextView(this).apply {
            text = getString(R.string.app_name)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 24f)
        })
        root.addView(TextView(this).apply {
            text = "校园网自动登录守护（M1）"
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
            setPadding(0, dp(4), 0, dp(12))
        })
        // 适用范围常驻首屏（公开发布门禁）：用户第一眼就知道只适配参考校。
        root.addView(TextView(this).apply {
            text = SupportNotice.text(portalConfigured = CnalKernel.savedServer(this@MainActivity).isNotEmpty())
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            setTextColor(0xFF8B919B.toInt()) // 次要文字，不抢状态卡
            setPadding(0, 0, 0, dp(20))
        })

        status = TextView(this).apply {
            text = "点「刷新」读取守护状态"
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
            setPadding(0, dp(12), 0, dp(12))
        }
        root.addView(status)

        root.addView(row(
            Button(this).apply {
                text = "刷新状态"
                setOnClickListener { refreshStatus() }
            },
            Button(this).apply {
                text = "启动 M1 守护"
                setOnClickListener {
                    val h = CnalKernel.credentialHealth(this@MainActivity)
                    if (h.usable == 0) {
                        val why = if (h.saved == 0) "请先填写并保存账号密码"
                        else "账号密码已保存但无法解密，请重新输入密码保存"
                        Toast.makeText(this@MainActivity, why, Toast.LENGTH_LONG).show()
                        renderCredentialStatus()
                        return@setOnClickListener
                    }
                    ContextCompat.startForegroundService(
                        this@MainActivity,
                        Intent(this@MainActivity, KeeperService::class.java)
                            .setAction(KeeperService.ACTION_START_M1))
                    refreshStatus()
                }
            },
        ))
        root.addView(row(
            Button(this).apply {
                text = "打开面板"
                setOnClickListener { openPanel() }
            },
            Button(this).apply {
                text = "开发者选项（M0 测量）"
                setOnClickListener {
                    startActivity(Intent(this@MainActivity, DeveloperActivity::class.java))
                }
            },
        ))

        root.addView(TextView(this).apply {
            text = "门户与账号（首次保存后不再修改，凭据落 Android Keystore，明文不落盘）"
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            setPadding(0, dp(16), 0, dp(4))
        })

        // 免手填（2026-11-19）：未认证时门户会 302 劫持到登录页自报地址，
        // 与 PC 首配向导同一条探测链，只是搬到首屏一键。
        root.addView(row(
            Button(this).apply {
                text = "自动探测门户（免手填）"
                setOnClickListener { detectPortal(this) }
            },
            Button(this).apply {
                text = "从 PC 导入凭据"
                setOnClickListener { importFromPc(this) }
            },
        ))
        // 配置包导入（schema v1，PC `cnal export` 产出）：系统文件选择器选
        // cnal-config.json，一次搬齐配置+账号+密码。与「从 PC 导入凭据」并存：
        // 旧格式（accounts-only）继续走原路径，零迁移成本。
        root.addView(Button(this).apply {
            text = "导入配置包（PC cnal export 导出）"
            setOnClickListener { importConfigBundle(this) }
        })

        credentialStatus = TextView(this).apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            setPadding(0, 0, 0, dp(4))
        }
        root.addView(credentialStatus)

        server = EditText(this).apply {
            hint = "门户地址（如 https://a.stu.edu.cn）"
            inputType = android.text.InputType.TYPE_TEXT_VARIATION_URI
            setText(CnalKernel.savedServer(this@MainActivity))
        }
        val user = EditText(this).apply {
            hint = "账号"
            setText(CnalKernel.savedUser(this@MainActivity))
        }
        val pass = EditText(this).apply {
            hint = "密码（已保存可留空）"
            inputType = android.text.InputType.TYPE_CLASS_TEXT or
                android.text.InputType.TYPE_TEXT_VARIATION_PASSWORD
        }
        root.addView(server)
        root.addView(user)
        root.addView(pass)
        root.addView(row(
            Button(this).apply {
                text = "保存配置/凭据"
                setOnClickListener {
                    val u = user.text.toString().trim()
                    val pw = pass.text.toString()
                    val health = CnalKernel.credentialHealth(this@MainActivity)
                    // 密码留空且账号未变 = 只改门户，沿用已保存凭据（与 PC 面板
                    // 「留空=不修改」同语义）；否则必须成对填写。
                    val needCred = pw.isNotEmpty() || health.usable == 0 ||
                        (u.isNotEmpty() && u != health.current)
                    val msg = runCatching {
                        CnalKernel.saveServer(this@MainActivity, server.text.toString())
                        if (needCred) {
                            require(u.isNotEmpty() && pw.isNotEmpty()) { "账号和密码要成对填写" }
                            CnalKernel.saveCredentials(this@MainActivity, u, pw)
                            // 写完立刻回读：commit 失败/Keystore 异常不得只报「已保存」。
                            require(CnalKernel.credentialHealth(this@MainActivity).usable > 0) {
                                "凭据写入后无法读回，请重试"
                            }
                            pass.setText("")
                        }
                        renderCredentialStatus()
                        if (needCred) "配置与凭据已保存" else "配置已保存（凭据沿用已保存的账号）"
                    }.getOrElse { "保存失败：${it.message}" }
                    Toast.makeText(this@MainActivity, msg, Toast.LENGTH_SHORT).show()
                }
            },
        ))
        renderCredentialStatus()

        // Android 15 edge-to-edge（targetSdk 35）：内容从屏幕顶画起，主题自带的
        // 窗口标题条会整段压住首屏文字（真机取证 2026-11-19：标题/副标题被盖、
        // 说明首行削半截）。NoActionBar + 根视图补系统栏内边距（同 PanelActivity）。
        // D1 键盘遮挡（验收 2026-11-22）：edge-to-edge 下 adjustResize 属性无效
        // （targetSdk 35 强制 edge-to-edge）——等效机制是 ime() 内边距 + 显式
        // 焦点滚动：键盘可见时把内容区压到键盘上方，再把焦点字段滚到可视区
        // （内置 requestChildFocus 滚动在 padding 变化后不精确，真机取证：
        // 密码框仍被挡半截）。
        return ScrollView(this).apply {
            addView(root)
            ViewCompat.setOnApplyWindowInsetsListener(this) { v, insets ->
                val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars())
                val ime = insets.getInsets(WindowInsetsCompat.Type.ime())
                v.setPadding(bars.left, bars.top, bars.right, maxOf(bars.bottom, ime.bottom))
                if (ime.bottom > 0) v.post {
                    val f = v.findFocus() ?: return@post
                    // 焦点字段的内容坐标 = paddingTop + f.bottom（root 顶对齐
                    // padding；f.bottom 相对 root，真机取证：漏掉 paddingTop 时
                    // 密码框 bottom 仍差约一截在键盘下）。
                    val contentBottom = v.paddingTop + f.bottom
                    val visible = v.height - v.paddingBottom
                    smoothScrollTo(0, maxOf(0, contentBottom - visible + dp(8)))
                }
                insets
            }
        }
    }

    /** 首屏凭据状态：区分「没保存」与「保存了但解不开」，不再让用户猜。 */
    private fun renderCredentialStatus() {
        if (!::credentialStatus.isInitialized) return
        val h = CnalKernel.credentialHealth(this)
        val (text, color) = when {
            h.saved == 0 -> "凭据：未保存（填写账号和密码后保存）" to 0xFF8B919B.toInt()
            h.usable == 0 -> "凭据：已保存但无法解密（请重新输入密码保存）" to 0xFFD1913F.toInt()
            else -> ("凭据：已保存（${h.saved} 个账号" +
                (if (h.current.isNotEmpty()) "，当前 ${h.current}" else "") + "）") to 0xFF4F9D63.toInt()
        }
        credentialStatus.text = text
        credentialStatus.setTextColor(color)
    }

    /**
     * 配置包导入：SAF 文件选择器（老式 onActivityResult，壳是纯 Activity 不引
     * androidx.activity）。选中后后台线程读全文交给 Go 校验+落盘，凭据经
     * CredentialSink 落 Keystore；成功后刷新状态行并回填门户地址。
     */
    private fun importConfigBundle(b: Button) {
        val intent = Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
            addCategory(Intent.CATEGORY_OPENABLE)
            type = "application/json"
        }
        startActivityForResult(
            Intent.createChooser(intent, "选择配置包（cnal-config.json）"), REQ_IMPORT_BUNDLE)
    }

    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode != REQ_IMPORT_BUNDLE || resultCode != RESULT_OK || data?.data == null) return
        val uri = data.data!!
        Toast.makeText(this, "导入中…", Toast.LENGTH_SHORT).show()
        Thread({
            val result = runCatching {
                val text = contentResolver.openInputStream(uri)!!.use {
                    it.readBytes().toString(Charsets.UTF_8)
                }
                CnalKernel.importBundle(this, text)
            }
            ui.post {
                result.onSuccess { summary ->
                    renderCredentialStatus()
                    server.setText(CnalKernel.savedServer(this))
                    Toast.makeText(this, "导入完成：$summary", Toast.LENGTH_LONG).show()
                }.onFailure { e ->
                    Toast.makeText(this, "导入失败：${e.message}", Toast.LENGTH_LONG).show()
                }
            }
        }, "import-bundle").start()
    }


    /**
     * 一次性导入 PC 导出的账号：读 app 外部目录 import-credentials.json
     * （adb push 或文件管理器放入），导入成功后立即删除明文文件。
     * 格式：{"current":"user","accounts":[{"user":"...","pass":"...","server":"..."}]}
     */
    private fun importFromPc(b: Button) {
        if (!b.isEnabled) return
        val f = File(getExternalFilesDir(null), "import-credentials.json")
        if (!f.isFile) {
            Toast.makeText(this,
                "未找到导入文件：把 import-credentials.json 放到 ${f.parent}",
                Toast.LENGTH_LONG).show()
            return
        }
        b.isEnabled = false
        b.text = "导入中…"
        Thread({
            val result = runCatching {
                val root = JSONObject(f.readText(Charsets.UTF_8))
                val arr = root.getJSONArray("accounts")
                val list = (0 until arr.length()).map { i ->
                    val o = arr.getJSONObject(i)
                    ImportAccount(
                        user = o.getString("user"),
                        pass = o.getString("pass"),
                        server = o.optString("server"),
                    )
                }
                CnalKernel.importAccounts(this, list, root.optString("current"))
            }
            ui.post {
                b.isEnabled = true
                b.text = "从 PC 导入凭据"
                result.onSuccess { n ->
                    f.delete()
                    renderCredentialStatus()
                    Toast.makeText(this, "已导入 $n 个账号", Toast.LENGTH_LONG).show()
                }.onFailure { e ->
                    Toast.makeText(this, "导入失败：${e.message}", Toast.LENGTH_LONG).show()
                }
            }
        }, "import-pc").start()
    }

    /**
     * 自动探测门户：绑 Wi-Fi → 注入物理源 → Go 无凭据 GET 探测（302 劫持页
     * 自报地址 + 登录页指纹复核）→ 回填并保存。后台线程执行（探测会触网、
     * 最坏数秒）；按钮在途锁定防重入。
     */
    private fun detectPortal(b: Button) {
        if (!b.isEnabled) return
        b.isEnabled = false
        val label = b.text
        b.text = "探测中…"
        Thread({
            val result = runCatching {
                val bound = NetBinder(this).bind()
                CnalKernel.detectPortal(this, bound)
            }
            ui.post {
                b.isEnabled = true
                b.text = label
                result
                    .onSuccess { url ->
                        server.setText(url)
                        val msg = runCatching {
                            CnalKernel.saveServer(this, url)
                            "已探测并保存门户：$url"
                        }.getOrElse { "已探测：$url（保存失败：${it.message}）" }
                        Toast.makeText(this, msg, Toast.LENGTH_LONG).show()
                    }
                    .onFailure { e ->
                        // 不加「探测失败：」前缀：已认证场景不是失败（DetectHint
                        // 的每条文案都自足），未知诊断透传时原始 message 也自足。
                        Toast.makeText(this, DetectHint.hint(e.message ?: ""),
                            Toast.LENGTH_LONG).show()
                    }
            }
        }, "detect-portal").start()
    }

    /**
     * D2 状态行自动刷新（验收记录 2026-11-22）：onResume 立即一拍 + 每 5s
     * 自循环，onPause 停。内核未起时 state() 返回「启动中｜守护未启动」，
     * 起来后自动翻成真状态——不再要手点「刷新状态」。
     */
    private val pollTask = object : Runnable {
        override fun run() {
            if (!::status.isInitialized) return // PANEL 直跳分支没有 status
            refreshStatus()
            ui.postDelayed(this, 5000)
        }
    }

    override fun onResume() {
        super.onResume()
        ui.post(pollTask) // 立即一拍，之后每 5s
    }

    override fun onPause() {
        super.onPause()
        ui.removeCallbacks(pollTask)
    }

    private fun refreshStatus() {
        val snap = CnalKernel.state()
        val label = runCatching { org.json.JSONObject(snap).optString("label") }
            .getOrDefault("读取失败")
        val detail = runCatching { org.json.JSONObject(snap).optString("detail") }
            .getOrDefault("")
        // 内核版本随状态行显示（与面板「内核 X」同出处）：报障时一眼确认
        // 手机跑的是哪一版，不用翻安装记录。取不到（旧 AAR）就省略。
        val kv = runCatching { CnalKernel.kernelVersion() }.getOrNull().orEmpty()
        status.text = if (kv.isEmpty()) "$label｜$detail" else "$label｜$detail（内核 $kv）"
    }

    private fun row(vararg buttons: Button): LinearLayout = LinearLayout(this).apply {
        orientation = LinearLayout.HORIZONTAL
        // 按钮高度自适应：定高 48dp 会裁掉换行按钮的第二行（真机实证），行高下限 48dp
        gravity = Gravity.CENTER_VERTICAL
        minimumHeight = dp(48)
        buttons.forEach { addView(it, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)) }
    }

    private fun dp(v: Int): Int =
        (v * resources.displayMetrics.density).toInt()
}
