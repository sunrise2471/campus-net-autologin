package dev.cnal.m0

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import java.security.UnrecoverableKeyException
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * 凭据密封/解封（AES-GCM，密钥在 AndroidKeyStore）。从 CnalKernel 拆出只为
 * 过 20KB 提交钩子；常量（KEY_ALIAS/KS/TRANSFORM）仍留在 CnalKernel（同一
 * 对象内 private 常量跨文件不可见——这里用 CnalKernel 的 internal 镜像）。
 *
 * 密钥被系统失效（锁屏变更/密钥损坏）时删除重建，保证用户重新保存能成功。
 */
internal object CredentialCrypto {
    private const val KEY_ALIAS = "cnal-aes-gcm"
    private const val KS = "AndroidKeyStore"
    private const val TRANSFORM = "AES/GCM/NoPadding"

    /** AES-GCM 加密，返回 (iv, ct) 的 Base64。 */
    fun seal(pass: String): Pair<String, String> {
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

    /** 解密一条账本条目。密钥失效抛异常——上层按 credentialHealth 如实报错。 */
    fun open(e: VaultEntry): String {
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
}
