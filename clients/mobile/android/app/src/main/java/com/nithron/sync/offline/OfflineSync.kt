package com.nithron.sync.offline

import java.io.File
import java.io.FileInputStream
import java.security.MessageDigest
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/** One entry of a remote folder. */
data class RemoteEntry(val path: String, val isDir: Boolean, val size: Long)

/** What a sync pass needs from nOS (NosApi; a fake in tests). */
interface OfflineApi {
    /** SHA-256 of each path that exists on the share (missing paths are left out). */
    fun hashes(shareId: String, paths: List<String>): Map<String, String>
    /** The entries directly in a folder. */
    fun list(shareId: String, folder: String): List<RemoteEntry>
    /** Downloads a file into dest, reporting progress (0-100). */
    fun download(shareId: String, path: String, dest: File, progress: (Int) -> Unit)
    fun upload(shareId: String, path: String, src: File)
    /**
     * Tells nOS about a conflict this phone kept both versions of (the
     * phone's is at copy), so the user's devices and the web interface list
     * it and a choice there acts on the two files (pre-v1 #82).
     */
    fun reportConflict(shareId: String, path: String, copy: String)
}

/** What a pass did, for the notification and the activity list. */
data class PassResult(val downloaded: Int, val uploaded: Int, val conflicts: Int, val failed: Int, val removed: List<String>)

fun sha256(f: File): String {
    val md = MessageDigest.getInstance("SHA-256")
    FileInputStream(f).use { input ->
        val buf = ByteArray(64 * 1024)
        while (true) {
            val n = input.read(buf)
            if (n < 0) break
            md.update(buf, 0, n)
        }
    }
    return md.digest().joinToString("") { "%02x".format(it) }
}

/** "name (Conflict 2026-11-30 14-05-00).ext", as sync-core names it. */
fun conflictName(path: String, at: Date): String {
    val slash = path.lastIndexOf('/')
    val dir = if (slash >= 0) path.substring(0, slash + 1) else ""
    val name = path.substring(slash + 1)
    val dot = name.lastIndexOf('.').takeIf { it > 0 } ?: name.length
    val stamp = SimpleDateFormat("yyyy-MM-dd HH-mm-ss", Locale.ROOT).format(at)
    return "$dir${name.substring(0, dot)} (Conflict $stamp)${name.substring(dot)}"
}

/**
 * One pass over the pinned files: the decision for each (decide, shared with
 * sync-core) and what it calls for. Local copies are root/<share>/<path>.
 */
class OfflineSync(
    private val api: OfflineApi,
    private val store: OfflineStore,
    private val root: File,
    private val now: () -> Date = { Date() },
) {
    fun localFile(shareId: String, path: String) = File(File(root, shareId), path)

    fun run(): PassResult {
        expandFolders()
        var downloaded = 0
        var uploaded = 0
        var conflicts = 0
        var failed = 0
        val removed = mutableListOf<String>()
        for ((shareId, pins) in store.files().groupBy { it.shareId }) {
            val remote = try {
                api.hashes(shareId, pins.map { it.path })
            } catch (e: Exception) {
                pins.forEach { store.set(it.copy(state = PinState.FAILED, message = e.message ?: "nOS can't be reached")) }
                failed += pins.size
                continue
            }
            for (pin in pins) {
                try {
                    when (sync(pin, remote[pin.path] ?: "")) {
                        SyncAction.DOWNLOAD -> downloaded++
                        SyncAction.UPLOAD, SyncAction.KEEP_UPLOAD -> uploaded++
                        SyncAction.CONFLICT -> conflicts++
                        SyncAction.DELETE_HERE, SyncAction.FORGET -> removed += pin.path
                        else -> {}
                    }
                } catch (e: Exception) {
                    store.set(pin.copy(state = PinState.FAILED, progress = 0, message = e.message ?: e.javaClass.simpleName))
                    failed++
                }
            }
        }
        return PassResult(downloaded, uploaded, conflicts, failed, removed)
    }

    /** Pins every file under each pinned folder (new ones on the server too). */
    private fun expandFolders() {
        for (folder in store.folders()) {
            val todo = ArrayDeque(listOf(folder.path))
            while (todo.isNotEmpty()) {
                for (e in api.list(folder.shareId, todo.removeFirst())) {
                    if (e.isDir) todo.addLast(e.path) else store.pinFile(folder.shareId, e.path, folder.path)
                }
            }
        }
    }

    private fun sync(pin: PinnedFile, remoteHash: String): SyncAction {
        val local = localFile(pin.shareId, pin.path)
        val localHash = if (local.isFile) sha256(local) else ""
        // A pinned copy is only deleted here by unpinning: a missing one (the
        // app's storage was cleared) is downloaded again, not a local delete.
        val base = if (local.isFile) pin.syncedHash else ""
        val action = decide(Sides(base, pin.syncedHash, localHash, remoteHash))
        when (action) {
            // A conflict stays marked until the file changes again (the next
            // pass used to clear it before anyone saw it).
            SyncAction.NONE -> if (pin.state != PinState.CONFLICT) {
                store.set(pin.copy(state = PinState.DOWNLOADED, progress = 0, message = "", size = local.length()))
            }
            SyncAction.RECORD -> synced(pin, local, localHash)
            SyncAction.DOWNLOAD -> {
                download(pin, local)
            }
            SyncAction.UPLOAD, SyncAction.KEEP_UPLOAD -> {
                store.set(pin.copy(state = PinState.UPLOADING, progress = 0))
                api.upload(pin.shareId, pin.path, local)
                synced(pin, local, localHash)
            }
            SyncAction.CONFLICT -> {
                // Both changed: this phone's copy goes up beside it, the server's
                // keeps the name and comes down.
                val copy = conflictName(pin.path, now())
                api.upload(pin.shareId, copy, local)
                download(pin, local)
                // Both versions are on nOS either way; a report that fails
                // leaves the conflict marked on this phone only.
                runCatching { api.reportConflict(pin.shareId, pin.path, copy) }
                store.set(store.files().first { it.shareId == pin.shareId && it.path == pin.path }
                    .copy(state = PinState.CONFLICT, message = "Changed here and on the NAS. This phone's copy is on the NAS as ${copy.substringAfterLast('/')}."))
            }
            SyncAction.DELETE_HERE, SyncAction.FORGET -> {
                local.delete()
                store.remove(pin.shareId, pin.path)
            }
        }
        return action
    }

    private fun download(pin: PinnedFile, local: File) {
        store.set(pin.copy(state = PinState.DOWNLOADING, progress = 0, message = ""))
        local.parentFile?.mkdirs()
        val tmp = File(local.path + ".part")
        var last = -1
        api.download(pin.shareId, pin.path, tmp) { p ->
            if (p >= last + 5) {
                last = p
                store.set(pin.copy(state = PinState.DOWNLOADING, progress = p))
            }
        }
        if (!tmp.renameTo(local)) {
            tmp.delete()
            throw java.io.IOException("could not keep ${pin.path}")
        }
        synced(pin, local, sha256(local))
    }

    private fun synced(pin: PinnedFile, local: File, hash: String) =
        store.set(pin.copy(syncedHash = hash, size = local.length(), state = PinState.DOWNLOADED, progress = 0, message = ""))
}
