package dev.cnal.m0

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import android.util.Base64
import dev.cnal.mobile.CredentialSink
import dev.cnal.mobile.Mobile
import dev.cnal.mobile.SourceSink
import java.io.File
import java.security.KeyStore
import java.security.UnrecoverableKeyException
import java.time.ZoneId
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * Go 内核（AAR）的唯一装配点。Kotlin 壳只调这里，不直接碰 Mobile——
 * 注入顺序、凭据解密、面板页加载集中一处，避免服务/Activity 各拼一份。
 *
 * 生命周期：start() → stateJSON()/login()/... → stop()。
 * 凭据纪律：密码密文在 app 私有 SharedPreferences，密钥在 AndroidKeyStore
 * 不可导出；明文只在内存里交给 Go，任何文件/日志都不落密码。
 */
/** 凭据健康度（不含量：只计数与当前用户名）。 */
data class CredentialHealth(val saved: Int, val usable: Int, val current: String)

/** 一次性导入条目（PC 端导出用；只在内存里短存，不写文件）。 */
data class ImportAccount(val user: String, val pass: String, val server: String)

object CnalKernel {
    private const val PREFS = "cnal-credentials"
    private const val KEY_ALIAS = "cnal-aes-gcm"
    private const val KS = "AndroidKeyStore"
    private const val TRANSFORM = "AES/GCM/NoPadding"
    private const val KEY_ACCOUNTS = "accounts"
    private const val KEY_CURRENT = "current"

    @Volatile var panelUrl: String = ""
        private set
    @Volatile var lastError: String = ""
        private set

    /**
     * 写最小可用 config.ini（与 Go 侧 WriteStarterConfig 同形）。已存在时
     * 只更新 server 行，绝不覆盖用户手改的其它键。
     */
    fun saveServer(context: Context, server: String) {
        val s = server.trim()
        require(isValidServer(s)) { "门户地址必须是 http(s):// 开头" }
        val ini = File(context.filesDir, "config.ini")
        if (ini.exists()) {
            val lines = ini.readLines().map {
                if (it.trimStart().startsWith("server")) "server = $s" else it
            }
            ini.writeText(lines.joinToString("\n") + "\n")
            return
        }
        ini.writeText(
            "; M1 首跑生成（端点路径与登录页指纹是校事实，异校请核对 README）\n" +
                "[keeper]\n" +
                "server = $s\n" +
                // 端点唯一出处在 Go protocol 包（AAR 导出）；Kotlin 不再抄字面量，
                // 否则 Go 侧改默认时手机首配会悄悄写回旧端点。
                "login_path = ${Mobile.defaultLoginPath()}\n" +
                "login_page = /ac_portal/default/pc.html?tabs=pwd\n" +
                // 自动探测的指纹复核用。默认档 ac_portal/pwdLogin 在本校登录页
                // 判负（正文 JS 渲染，2026-11-11 实测），模板随参考校一并给出；
                // 异校对不上时改这一行即可，不影响登录链路。
                "login_page_marks = 上网认证系统\n" +
                "; campus_dns = 10.x.x.x   ; 已知校园 DNS 时填上（缺省会从 Wi-Fi DHCP 自动补）\n",
        )
    }

    /**
     * 保存账号密码（产品首屏/面板保存调用；密文落私有 prefs，明文不落盘）。
     * 多账号：同用户名替换密文并置顶，上限 5 条——面板 /accounts 切换到的
     * 账号，其密码必须在启动时可重新注入 Go。
     */
    fun saveCredentials(context: Context, user: String, pass: String) {
        require(user.isNotBlank() && pass.isNotBlank()) { "账号或密码为空" }
        val (entries, _) = loadEntries(context)
        val (iv, ct) = seal(pass)
        val next = AccountVault.upsert(entries, VaultEntry(user.trim(), iv, ct))
        // 凭据写入必须同步落盘：apply() 是异步的，写完立刻更新/杀进程可能丢
        // （2026-12-12 保存后 12:16 更新，凭据账本变空，真机实证）。凭据是
        // 低频写入，commit() 的阻塞成本可以忽略。
        val ok = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putString(KEY_ACCOUNTS, AccountVault.encode(next))
            .putString(KEY_CURRENT, user.trim())
            .remove("user").remove("iv").remove("ct") // 旧单槽已迁移
            .commit()
        if (!ok) throw IllegalStateException("凭据写入失败（磁盘不可写）")
    }

    /**
     * 纯函数，便于 JVM 单测：只接受 http(s) 门户基址。
     * 这里**不**拒绝私网/环回 host——门户地址是用户显式配置的校事实，
     * 校园门户本身就常在 10.x 内网段；程序自动构造/发现的 URL（L1 锚点）
     * 才由 Go 侧 AnchorPolicy 做公网校验，两条路径不混。
     */
    fun isValidServer(s: String): Boolean =
        s.startsWith("http://") || s.startsWith("https://")

    /** 读回当前账号明文（只在内存里，调用方随即交给 Go）。没有凭据返回 null。 */
    fun credentials(context: Context): Pair<String, String>? {
        val (entries, current) = loadEntries(context)
        val e = AccountVault.pick(entries, current) ?: return null
        return e.user to open(e)
    }

    /**
     * 全部账号明文，按「当前账号最后」的顺序返回：启动时逐条注入 Go 的
     * 内存凭据库（memoryCredentials），面板 /accounts 切换才有密码可用。
     * 单条解密失败跳过——不因一个坏条目让守护起不来。
     */
    fun allCredentials(context: Context): List<Pair<String, String>> {
        val (entries, current) = loadEntries(context)
        return AccountVault.injectionOrder(entries, current).mapNotNull { e ->
            runCatching { e.user to open(e) }.getOrNull()
        }
    }

    /**
     * 凭据健康度（首屏状态行/启动错误共用）：saved=账本条目数，usable=能成功
     * 解密的条目数，current=当前账号。只做计数，不返回密码/密文。
     * 典型故障：账本在但 Keystore 密钥失效 → saved>0、usable=0；不能报成
     * 「未配置账号密码」（2026-12-13 真机更新后实证）。
     */
    fun credentialHealth(context: Context): CredentialHealth {
        val (entries, current) = loadEntries(context)
        val usable = entries.count { runCatching { open(it) }.isSuccess }
        return CredentialHealth(
            saved = entries.size,
            usable = usable,
            current = AccountVault.pick(entries, current)?.user.orEmpty(),
        )
    }

    /**
     * 一次性导入 PC 端账号（迁移用）：逐条加密后合并进账本，只提交一次；
     * 可选写入门户 server。调用方负责导入文件的删除（明文不长期驻留）。
     * 返回导入条数；currentUser 为空时取第一条。
     */
    fun importAccounts(context: Context, accounts: List<ImportAccount>, currentUser: String): Int {
        require(accounts.isNotEmpty()) { "导入列表为空" }
        for (a in accounts) {
            require(a.user.isNotBlank() && a.pass.isNotBlank()) { "导入条目账号或密码为空" }
            if (a.server.isNotBlank()) require(isValidServer(a.server)) { "门户地址必须是 http(s):// 开头" }
        }
        var entries = loadEntries(context).first
        for (a in accounts) {
            val (iv, ct) = seal(a.pass)
            entries = AccountVault.upsert(entries, VaultEntry(a.user.trim(), iv, ct))
        }
        val current = currentUser.trim().ifBlank { accounts.first().user.trim() }
        val ok = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putString(KEY_ACCOUNTS, AccountVault.encode(entries))
            .putString(KEY_CURRENT, current)
            .remove("user").remove("iv").remove("ct")
            .commit()
        if (!ok) throw IllegalStateException("导入凭据写入失败（磁盘不可写）")
        val server = accounts.firstOrNull { it.user.trim() == current && it.server.isNotBlank() }?.server
            ?: accounts.firstOrNull { it.server.isNotBlank() }?.server
        if (!server.isNullOrBlank()) saveServer(context, server)
        return accounts.size
    }

    /** 当前账号（面板/首屏回填）：ini 的 username 优先，退回账本的 current。 */
    fun savedUser(context: Context): String {
        val ini = File(context.filesDir, "config.ini")
        if (ini.exists()) {
            ini.readLines()
                .firstOrNull { it.trimStart().startsWith("username") }
                ?.substringAfter("=")?.trim()
                ?.takeIf { it.isNotEmpty() }
                ?.let { return it }
        }
        val (entries, current) = loadEntries(context)
        return AccountVault.pick(entries, current)?.user.orEmpty()
    }

    /** 读账本：新格式优先；没有则从旧单槽（user/iv/ct）迁移一条。 */
    private fun loadEntries(context: Context): Pair<List<VaultEntry>, String> {
        val p = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        p.getString(KEY_ACCOUNTS, null)?.let { raw ->
            return AccountVault.decode(raw) to (p.getString(KEY_CURRENT, "") ?: "")
        }
        val legacy = AccountVault.migrateLegacy(
            p.getString("user", null), p.getString("iv", null), p.getString("ct", null))
        return legacy to (p.getString("user", "") ?: "")
    }

    /** AES-GCM 加密，返回 (iv, ct) 的 Base64。密钥在 AndroidKeyStore，不可导出。
     *  密钥被系统失效（锁屏变更/密钥损坏）时删除重建，保证用户重新保存能成功。 */
    private fun seal(pass: String): Pair<String, String> {
        return try {
            sealWith(key(), pass)
        } catch (e: KeyPermanentlyInvalidatedException) {
            resetKey()
            sealWith(key(), pass)
        } catch (e: UnrecoverableKeyException) {
            resetKey()
            sealWith(key(), pass)
        }
    }

    private fun sealWith(k: SecretKey, pass: String): Pair<String, String> {
        val c = Cipher.getInstance(TRANSFORM)
        c.init(Cipher.ENCRYPT_MODE, k)
        val ct = c.doFinal(pass.toByteArray(Charsets.UTF_8))
        return Base64.encodeToString(c.iv, Base64.NO_WRAP) to
            Base64.encodeToString(ct, Base64.NO_WRAP)
    }

    private fun resetKey() {
        runCatching { KeyStore.getInstance(KS).apply { load(null) }.deleteEntry(KEY_ALIAS) }
    }

    private fun open(e: VaultEntry): String {
        val c = Cipher.getInstance(TRANSFORM)
        c.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, Base64.decode(e.iv, Base64.NO_WRAP)))
        return String(c.doFinal(Base64.decode(e.ct, Base64.NO_WRAP)), Charsets.UTF_8)
    }

    private fun key(): SecretKey {
        val ks = KeyStore.getInstance(KS).apply { load(null) }
        val existing = ks.getKey(KEY_ALIAS, null) as? SecretKey
        if (existing != null) return existing
        val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KS)
        gen.init(
            KeyGenParameterSpec.Builder(
                KEY_ALIAS,
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
            )
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                // 守护要无人值守：不要求用户生物认证/锁屏解锁。
                .build()
        )
        return gen.generateKey()
    }

    /**
     * 装配内核并起 tick 循环。返回面板 URL（http://127.0.0.1:<port>/panel?token=…），
     * 失败抛出带原因的异常（不静默吞掉——M0 的教训是"没绑网"和"明文被拦"
     * 在日志里一模一样）。
     */
    fun start(context: Context, bound: NetBinder.Bound): String {
        val dir = context.filesDir.absolutePath
        Mobile.setDataDir(dir)
        // 免费时段判定要本地时钟：gomobile 进程无 TZ，Go time.Now 挂 UTC
        //（2026-11-11 首跑实证：UTC 下午被判进 23:30-06:30 → 不自动登录）。
        Mobile.setTZOffsetMin(TzOffset.minutesOf(ZoneId.systemDefault()).toLong())
        Mobile.setPanelPage(readPanelPage(context))
        // 面板里保存/修改的账号必须回到 Keystore，否则只活在 Go 内存，
        // 重启后 /accounts 切换会因「凭据库无此账号」被拒。
        Mobile.setCredentialSink(object : CredentialSink {
            override fun save(user: String, pass: String) {
                saveCredentials(context.applicationContext, user, pass)
            }
        })
        // 全量注入（当前账号最后）：Go 的内存凭据库是 /accounts 切换的唯一
        // 密码来源；只注入当前账号会让历史账号切换全部失败。
        val health = credentialHealth(context)
        if (health.saved == 0) {
            throw IllegalStateException("未配置账号密码：请先在设置里保存")
        }
        if (health.usable == 0) {
            throw IllegalStateException("账号密码已保存但无法解密（Keystore 密钥可能已失效）：请重新输入密码保存")
        }
        val all = allCredentials(context)
        if (all.isEmpty()) {
            throw IllegalStateException("凭据库无可用账号：请重新保存账号密码")
        }
        for ((u, p) in all) Mobile.setCredentials(u, p)
        injectSources(bound)
        val ini = File(dir, "config.ini")
        if (!ini.exists()) {
            throw IllegalStateException("缺少 config.ini：请把门户配置放进 app 私有目录")
        }
        // 校园 DNS 自动补全（2026-11-19 真机摩擦）：新装机的 config.ini 里
        // campus_dns 只是注释占位，用户得从 PC 抄；没填时物理栈解析失败、
        // 门户路径回退系统栈并在面板亮红字。DHCP 早就把 DNS 下发了——就在
        // 已绑定 Wi-Fi 的 LinkProperties 里。已有生效值不覆盖（面板可手改）。
        val campusDns = CampusDns.pick(bound.dns)
        if (campusDns.isNotEmpty()) {
            val lines = ini.readLines()
            val fixed = CampusDns.ensure(lines, campusDns)
            if (fixed != lines) ini.writeText(fixed.joinToString("\n") + "\n")
        }
        val url = Mobile.start(ini.absolutePath)
        panelUrl = url
        lastError = ""
        return url
    }

    /**
     * 首跑门户探测（首屏「自动探测门户」）：先注入已绑定 Wi-Fi 的物理源
     * （Go 侧钉源，物理栈纪律），再调无凭据 GET 探测（302 劫持页自报门户
     * + 登录页指纹复核）。返回门户基址，失败抛带诊断的异常。会触网、耗时
     * 数秒——调用方必须在后台线程。
     */
    fun detectPortal(context: Context, bound: NetBinder.Bound): String {
        injectSources(bound)
        val ini = File(context.filesDir, "config.ini")
        return Mobile.detectPortal(if (ini.exists()) ini.absolutePath else "")
    }

    /**
     * 只注入物理源、不起内核（A4 绑网核对用：核对比启动守护轻得多，
     * 也不要求已配凭据）。v4 必须剥 /prefix；v6 从全列表挑 GUA——第一个
     * v6 常是 fe80 链路本地，只看 bound.v6 会漏掉真 GUA（2026-11-12 实证）。
     */
    fun injectSources(bound: NetBinder.Bound) {
        val v4 = PhysicalSource.ip(bound.v4)
        val v6 = pickV6Source(bound)
        Mobile.setPhysicalSources(v4, v6)
    }

    /**
     * 换网后重新注入并真正重绑（2026-11-24 源失效自愈）。
     * injectSources 只写 Go 全局值，注入 v4 是启动快照——四个绑源客户端仍绑旧 IP；
     * 必须再调 rebindSources 才让内核换绑。换 WiFi / 路由器重启后由 NetworkCallback
     * 或 SourceStale 回调触发，无需重启守护。
     */
    fun reinjectSources(bound: NetBinder.Bound) {
        injectSources(bound)
        Mobile.rebindSources()
    }

    /**
     * 安装 SourceStale 消费者：Go 侧绑源失效时回调，重新绑 Wi-Fi 取新 LinkProperties
     * 并重注入。回调在 Go 线程上，必须切到后台线程执行 bind（含 bindProcessToNetwork）。
     * 一次 bind 直接用到底——不绕 KeeperService 的节流（否则真实 SourceStale 可能被
     * NetworkCallback 刚触发的 5s 节流吞掉，trouble-maker 重要项）。
     */
    fun installSourceStaleSink(context: Context) {
        Mobile.setSourceSink(object : SourceSink {
            override fun sourceStale() {
                // Go 回调线程上不能直接做网络绑定；投递到后台单线程池。
                sourceStaleExecutor.execute {
                    val bound = runCatching { NetBinder(context).bind() }.getOrNull()
                        ?: return@execute
                    runCatching { reinjectSources(bound) }
                }
            }
        })
    }

    private val sourceStaleExecutor: java.util.concurrent.ExecutorService =
        java.util.concurrent.Executors.newSingleThreadExecutor { r ->
            Thread(r, "source-stale").also { it.isDaemon = true }
        }

    /** 注入用 v6 源：全列表挑 GUA，剥 /prefix；无 GUA 返回空串 = 只 v4。 */
    internal fun pickV6Source(bound: NetBinder.Bound): String =
        PhysicalSource.v6(bound.v6All)?.let { PhysicalSource.ip(it) } ?: ""

    /** 读 config.ini 里已保存的门户地址（界面回填；读不到返回空串）。 */
    fun savedServer(context: Context): String {
        val ini = File(context.filesDir, "config.ini")
        if (!ini.exists()) return ""
        return ini.readLines()
            .firstOrNull { it.trimStart().startsWith("server") }
            ?.substringAfter("=")?.trim()
            .orEmpty()
    }

    fun stop() {
        // 先摘掉 SourceStale sink：它持有 Service context，不清理则 Go 全局永久
        // 引用已销毁的 Activity/Service，停止后到达的回调会对着死 context bind。
        Mobile.setSourceSink(null)
        Mobile.stop()
        panelUrl = ""
    }

    /** VPN 暂停/恢复自动登录（A4 降级解）。只改内核内存开关，不写 ini。 */
    fun setAutoReconnect(on: Boolean) = Mobile.setAutoReconnect(on)

    fun state(): String = Mobile.stateJSON()
    fun login() = Mobile.login()
    fun logs(): String = Mobile.logsJSON()

    /** 内核版本（与面板「内核 X」同出处，报障时一眼确认手机跑的是哪一版）。 */
    fun kernelVersion(): String = Mobile.kernelVersion()

    /**
     * 导入 PC 导出的配置包（schema v1，含明文密码）：Go 侧全量校验后写 ini、
     * 存凭据，凭据经已注入的 CredentialSink 落 Keystore。调用方负责删导入文件。
     */
    fun importBundle(context: Context, jsonText: String): String =
        Mobile.importBundle(File(context.filesDir, "config.ini").absolutePath, jsonText)

    /**
     * A4 绑网核对（只读、无凭据）：用注入的物理源向门户问「你看到我的地址是什么」。
     * Go native socket + LocalAddr 绑源——与 M1 登录同一条路。
     * insecure = 配置里的 ssl_verify 取反（安卓系统信任库不含校园 CA，见 config 说明）。
     */
    fun egress(loginUrl: String, insecure: Boolean): String = Mobile.egressCheck(loginUrl, insecure)

    /** 读 config.ini 的 ssl_verify（缺省 true = 正常校验，与 Go 侧默认一致）。 */
    fun sslVerify(context: Context): Boolean {
        val ini = File(context.filesDir, "config.ini")
        if (!ini.exists()) return true
        val v = ini.readLines()
            .firstOrNull { it.trimStart().startsWith("ssl_verify") }
            ?.substringAfter("=")?.trim()?.lowercase()
        return v != "false" && v != "0" && v != "no"
    }

    /** 面板页由 go-cnal 侧唯一出处 panelPage() 生成，作为 assets 打进 APK。 */
    private fun readPanelPage(context: Context): String =
        context.assets.open("panel.html").use { it.bufferedReader().readText() }
}
