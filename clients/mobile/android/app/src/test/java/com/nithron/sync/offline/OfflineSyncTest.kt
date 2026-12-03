package com.nithron.sync.offline

import java.io.File
import java.nio.file.Files
import java.util.Date
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/** A share on a fake nOS: path -> content. */
class FakeNos : OfflineApi {
    val files = mutableMapOf<String, String>()
    val uploads = mutableListOf<String>()
    val reports = mutableListOf<Triple<String, String, String>>()
    var down = false

    private fun hash(s: String): String {
        val f = Files.createTempFile("h", "").toFile()
        f.writeText(s)
        return sha256(f).also { f.delete() }
    }

    override fun hashes(shareId: String, paths: List<String>): Map<String, String> {
        if (down) throw java.io.IOException("nOS can't be reached")
        return paths.filter { it in files }.associateWith { hash(files.getValue(it)) }
    }

    override fun list(shareId: String, folder: String): List<RemoteEntry> {
        val prefix = if (folder == "") "" else "$folder/"
        val children = files.keys.filter { it.startsWith(prefix) }.map { it.removePrefix(prefix) }
        val dirs = children.filter { '/' in it }.map { prefix + it.substringBefore('/') }.distinct()
        val plain = children.filter { '/' !in it }.map { prefix + it }
        return dirs.map { RemoteEntry(it, true, 0) } + plain.map { RemoteEntry(it, false, files.getValue(it).length.toLong()) }
    }

    override fun download(shareId: String, path: String, dest: File, progress: (Int) -> Unit) {
        dest.writeText(files[path] ?: throw java.io.FileNotFoundException(path))
        progress(100)
    }

    override fun upload(shareId: String, path: String, src: File) {
        files[path] = src.readText()
        uploads += path
    }

    override fun reportConflict(shareId: String, path: String, copy: String) {
        reports += Triple(shareId, path, copy)
    }
}

class OfflineSyncTest {
    private lateinit var dir: File
    private lateinit var nos: FakeNos
    private lateinit var store: OfflineStore
    private lateinit var sync: OfflineSync

    @Before
    fun setUp() {
        dir = Files.createTempDirectory("offline").toFile()
        nos = FakeNos()
        store = OfflineStore(File(dir, "pins.tsv"))
        sync = OfflineSync(nos, store, File(dir, "files"), now = { Date(0) })
    }

    private fun local(path: String) = sync.localFile("s", path)
    private fun pin(path: String) = store.files().firstOrNull { it.path == path }

    @Test
    fun `a pinned file is downloaded, then follows the server`() {
        nos.files["doc.txt"] = "v1"
        store.pinFile("s", "doc.txt")
        assertEquals(1, sync.run().downloaded)
        assertEquals("v1", local("doc.txt").readText())
        assertEquals(PinState.DOWNLOADED, pin("doc.txt")!!.state)

        assertEquals(0, sync.run().downloaded) // nothing new
        nos.files["doc.txt"] = "v2"
        assertEquals(1, sync.run().downloaded)
        assertEquals("v2", local("doc.txt").readText())
    }

    @Test
    fun `a pinned file changed here is uploaded`() {
        nos.files["doc.txt"] = "v1"
        store.pinFile("s", "doc.txt")
        sync.run()
        local("doc.txt").writeText("mine")
        assertEquals(1, sync.run().uploaded)
        assertEquals("mine", nos.files["doc.txt"])
        assertEquals(0, sync.run().uploaded)
    }

    @Test
    fun `both changed, the phone's copy goes up beside it, the server's keeps the name`() {
        nos.files["notes/a.md"] = "v1"
        store.pinFile("s", "notes/a.md")
        sync.run()
        local("notes/a.md").writeText("phone")
        nos.files["notes/a.md"] = "nas"
        assertEquals(1, sync.run().conflicts)
        assertEquals("nas", local("notes/a.md").readText())
        val copy = nos.uploads.single()
        assertTrue(copy, copy.startsWith("notes/a (Conflict ") && copy.endsWith(").md"))
        assertEquals("phone", nos.files[copy])
        assertEquals(listOf(Triple("s", "notes/a.md", copy)), nos.reports) // nOS lists it (pre-v1 #82)
        assertEquals(PinState.CONFLICT, pin("notes/a.md")!!.state)
        sync.run() // nothing new: still marked
        assertEquals(PinState.CONFLICT, pin("notes/a.md")!!.state)
        nos.files["notes/a.md"] = "nas, again"
        sync.run() // changed again: the mark goes
        assertEquals(PinState.DOWNLOADED, pin("notes/a.md")!!.state)
    }

    @Test
    fun `deleted on the NAS, an unchanged copy goes, a changed one is uploaded again`() {
        nos.files["a.txt"] = "a"
        nos.files["b.txt"] = "b"
        store.pinFile("s", "a.txt")
        store.pinFile("s", "b.txt")
        sync.run()
        local("b.txt").writeText("b, edited")
        nos.files.clear()
        val r = sync.run()
        assertEquals(listOf("a.txt"), r.removed)
        assertFalse(local("a.txt").exists())
        assertNull(pin("a.txt"))
        assertEquals("b, edited", nos.files["b.txt"])
    }

    @Test
    fun `a pinned folder keeps every file under it, new ones too`() {
        nos.files["photos/1.jpg"] = "1"
        nos.files["photos/2024/2.jpg"] = "2"
        nos.files["other.txt"] = "x"
        store.pinFolder("s", "photos")
        assertEquals(2, sync.run().downloaded)
        nos.files["photos/3.jpg"] = "3"
        assertEquals(1, sync.run().downloaded)
        assertTrue(local("photos/2024/2.jpg").exists())
        assertFalse(local("other.txt").exists())

        val gone = store.unpin("s", "photos")
        assertEquals(3, gone.size)
        assertTrue(store.files().isEmpty() && store.folders().isEmpty())
    }

    @Test
    fun `a whole share can be pinned and unpinned`() {
        nos.files["a.txt"] = "a"
        nos.files["d/b.txt"] = "b"
        store.pinFolder("s", "")
        assertEquals(2, sync.run().downloaded)
        assertEquals(2, store.unpin("s", "").size)
        assertTrue(store.files().isEmpty() && store.folders().isEmpty())
    }

    @Test
    fun `a copy missing here is downloaded again, not taken for a delete`() {
        nos.files["doc.txt"] = "v1"
        store.pinFile("s", "doc.txt")
        sync.run()
        local("doc.txt").delete()
        assertEquals(1, sync.run().downloaded)
        assertEquals("v1", nos.files["doc.txt"])
    }

    @Test
    fun `nOS out of reach marks the pins failed and keeps the copies`() {
        nos.files["doc.txt"] = "v1"
        store.pinFile("s", "doc.txt")
        sync.run()
        nos.down = true
        assertEquals(1, sync.run().failed)
        assertEquals(PinState.FAILED, pin("doc.txt")!!.state)
        assertTrue(local("doc.txt").exists())
    }

    @Test
    fun `the store keeps odd names`() {
        store.pinFile("s", "a\tb/c%20d é.txt")
        assertEquals("a\tb/c%20d é.txt", OfflineStore(File(dir, "pins.tsv")).files().single().path)
    }
}
