package com.nithron.sync.offline

import java.io.File
import java.nio.file.Files
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Not encryption: the Keystore isn't there in unit tests; this checks the store. */
private object Xor : Sealer {
    override fun seal(plain: ByteArray) = plain.map { (it.toInt() xor 0x5a).toByte() }.toByteArray()
    override fun open(sealed: ByteArray) = seal(sealed)
}

class CredentialStoreTest {
    private val file = File(Files.createTempDirectory("cred").toFile(), "pairing.bin")
    private val store = CredentialStore(file, Xor)
    private val paired = Credentials("https://nos.local", "nos_dt_1", "rt_1", "ab:cd")

    @Test
    fun `saves, loads and clears the pairing, sealed`() {
        assertNull(store.load())
        store.save(paired)
        assertEquals(paired, CredentialStore(file, Xor).load())
        assertFalse(String(file.readBytes()).contains("nos_dt_1"))
        store.clear()
        assertNull(store.load())
    }

    @Test
    fun `one refresh for callers that used the same token`() {
        store.save(paired)
        var calls = 0
        val refresh = { _: Credentials -> calls++; "nos_dt_2" to "rt_2" }
        val first = store.refreshAfter("nos_dt_1", refresh)
        val second = store.refreshAfter("nos_dt_1", refresh) // the other side, with the old token
        assertEquals(1, calls)
        assertEquals("nos_dt_2", (first as RefreshResult.Refreshed).credentials.deviceToken)
        assertEquals("rt_2", (second as RefreshResult.Refreshed).credentials.refreshToken)
    }

    @Test
    fun `a refused refresh ends the pairing`() {
        store.save(paired)
        assertTrue(store.refreshAfter("nos_dt_1") { null } is RefreshResult.Ended)
    }
}
