package com.nithron.sync.offline

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.security.KeyStore
import java.util.Properties
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** The pairing: which nOS, and this device's tokens. */
data class Credentials(
    val serverUrl: String,
    val deviceToken: String,
    val refreshToken: String?,
    val serverKey: String?,
)

/** Encrypts the credentials file; the key never leaves the platform's store. */
interface Sealer {
    fun seal(plain: ByteArray): ByteArray
    fun open(sealed: ByteArray): ByteArray
}

/** AES-256-GCM with a key in the Android Keystore (IV first, 12 bytes). */
class KeystoreSealer(private val alias: String = "nos-credentials") : Sealer {
    private fun key(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(alias, null) as? SecretKey)?.let { return it }
        val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        gen.init(
            KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        return gen.generateKey()
    }

    override fun seal(plain: ByteArray): ByteArray {
        val c = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, key()) }
        return c.iv + c.doFinal(plain)
    }

    override fun open(sealed: ByteArray): ByteArray {
        val c = Cipher.getInstance("AES/GCM/NoPadding")
        c.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, sealed, 0, 12))
        return c.doFinal(sealed, 12, sealed.size - 12)
    }
}

/**
 * The one copy of the pairing, used by the app and the background sync (so a
 * token refresh, which rotates both tokens, is never lost by the other side).
 */
class CredentialStore(private val file: File, private val sealer: Sealer) {
    @Synchronized
    fun load(): Credentials? {
        if (!file.exists()) return null
        val p = Properties()
        p.load(ByteArrayInputStream(sealer.open(file.readBytes())))
        val url = p.getProperty("serverUrl") ?: return null
        val token = p.getProperty("deviceToken") ?: return null
        return Credentials(url, token, p.getProperty("refreshToken"), p.getProperty("serverKey"))
    }

    @Synchronized
    fun save(c: Credentials) {
        val p = Properties()
        p.setProperty("serverUrl", c.serverUrl)
        p.setProperty("deviceToken", c.deviceToken)
        c.refreshToken?.let { p.setProperty("refreshToken", it) }
        c.serverKey?.let { p.setProperty("serverKey", it) }
        val out = ByteArrayOutputStream()
        p.store(out, null)
        file.parentFile?.mkdirs()
        val tmp = File(file.path + ".tmp")
        tmp.writeBytes(sealer.seal(out.toByteArray()))
        if (!tmp.renameTo(file)) throw java.io.IOException("could not save the pairing")
    }

    @Synchronized
    fun clear() {
        file.delete()
    }

    /**
     * Gets new tokens unless they changed since sentWith was used (another
     * caller refreshed already). refresh returns the new pair, or null when
     * the server refused the refresh token (the pairing is over).
     */
    @Synchronized
    fun refreshAfter(sentWith: String, refresh: (Credentials) -> Pair<String, String>?): RefreshResult {
        val current = load() ?: return RefreshResult.Ended
        if (current.deviceToken != sentWith) return RefreshResult.Refreshed(current)
        if (current.refreshToken == null) return RefreshResult.Ended
        val tokens = refresh(current) ?: return RefreshResult.Ended
        val next = current.copy(deviceToken = tokens.first, refreshToken = tokens.second)
        save(next)
        return RefreshResult.Refreshed(next)
    }
}

sealed class RefreshResult {
    data class Refreshed(val credentials: Credentials) : RefreshResult()
    object Ended : RefreshResult()
}
