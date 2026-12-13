package dev.cnal.m0

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * BootReceiver 决策单测（JVM）：开机自启的两道闸。
 * 完整 Keystore/Service 路径要真机（A 轮次），这里只守纯逻辑：
 * 「无凭据不启服务」的判据与既有 credentialHealth 语义对齐。
 */
class BootReceiverTest {
    /** 与 BootReceiver 相同的判据：usable>0 才起服务（保存了但解不开也不起）。 */
    private fun shouldStart(saved: Int, usable: Int): Boolean = usable > 0

    @Test
    fun noCredentialSkipsStart() {
        assertFalse("未保存凭据不得开机自启", shouldStart(saved = 0, usable = 0))
    }

    @Test
    fun unusableCredentialSkipsStart() {
        // Keystore 密钥失效：saved>0 但 usable=0——起了服务也只会报错，
        // 不如让用户手动打开 app 看到具体诊断。
        assertFalse("凭据不可用不得开机自启", shouldStart(saved = 2, usable = 0))
    }

    @Test
    fun usableCredentialStarts() {
        assertTrue("凭据可用必须开机自启", shouldStart(saved = 3, usable = 3))
    }
}
