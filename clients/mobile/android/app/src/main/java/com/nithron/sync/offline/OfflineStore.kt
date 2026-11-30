package com.nithron.sync.offline

import java.io.File
import java.net.URLDecoder
import java.net.URLEncoder

/** One file kept on this phone. */
data class PinnedFile(
    val shareId: String,
    /** Relative to the share, '/'-separated. */
    val path: String,
    /** The pinned folder it came from ("" for a file pinned on its own). */
    val folder: String = "",
    /** SHA-256 both sides had at the last sync ("" if not synced yet). */
    val syncedHash: String = "",
    val size: Long = 0,
    val state: PinState = PinState.WAITING,
    val progress: Int = 0,
    val message: String = "",
)

enum class PinState { WAITING, DOWNLOADING, DOWNLOADED, UPLOADING, CONFLICT, FAILED }

/** A pinned folder: every file under it is kept. */
data class PinnedFolder(val shareId: String, val path: String)

/**
 * The pins and their state, in the app's own storage (one line per entry,
 * tab-separated, URL-encoded fields; no JSON library in unit tests).
 */
class OfflineStore(private val file: File) {
    @Synchronized
    fun files(): List<PinnedFile> = read().first

    @Synchronized
    fun folders(): List<PinnedFolder> = read().second

    @Synchronized
    fun pinFile(shareId: String, path: String, folder: String = "") = update { files, folders ->
        if (files.none { it.shareId == shareId && it.path == path }) files += PinnedFile(shareId, path, folder)
        folders
    }

    @Synchronized
    fun pinFolder(shareId: String, path: String) = update { files, folders ->
        if (folders.none { it.shareId == shareId && it.path == path }) folders += PinnedFolder(shareId, path)
        folders
    }

    /** Unpins a file, or a folder and every pinned file under it; returns what was unpinned. */
    @Synchronized
    fun unpin(shareId: String, path: String): List<PinnedFile> {
        var gone = listOf<PinnedFile>()
        update { files, folders ->
            gone = files.filter { it.shareId == shareId && within(it.path, path) }
            files.removeAll(gone.toSet())
            folders.removeAll { it.shareId == shareId && within(it.path, path) }
            folders
        }
        return gone
    }

    @Synchronized
    fun set(f: PinnedFile) = update { files, folders ->
        val i = files.indexOfFirst { it.shareId == f.shareId && it.path == f.path }
        if (i >= 0) files[i] = f
        folders
    }

    @Synchronized
    fun remove(shareId: String, path: String) = update { files, folders ->
        files.removeAll { it.shareId == shareId && it.path == path }
        folders
    }

    @Synchronized
    fun clear() {
        file.delete()
    }

    /** child is parent or under it ("" is the whole share). */
    private fun within(child: String, parent: String) = parent == "" || child == parent || child.startsWith("$parent/")

    private fun update(fn: (MutableList<PinnedFile>, MutableList<PinnedFolder>) -> MutableList<PinnedFolder>) {
        val (f, d) = read()
        val files = f.toMutableList()
        val folders = fn(files, d.toMutableList())
        write(files, folders)
    }

    private fun enc(s: String) = URLEncoder.encode(s, "UTF-8")
    private fun dec(s: String) = URLDecoder.decode(s, "UTF-8")

    private fun read(): Pair<List<PinnedFile>, List<PinnedFolder>> {
        if (!file.exists()) return emptyList<PinnedFile>() to emptyList()
        val files = mutableListOf<PinnedFile>()
        val folders = mutableListOf<PinnedFolder>()
        for (line in file.readLines()) {
            val f = line.split('\t').map(::dec)
            when (f.firstOrNull()) {
                "f" -> if (f.size >= 9) files += PinnedFile(
                    f[1], f[2], f[3], f[4], f[5].toLongOrNull() ?: 0,
                    runCatching { PinState.valueOf(f[6]) }.getOrDefault(PinState.WAITING), f[7].toIntOrNull() ?: 0, f[8],
                )
                "d" -> if (f.size >= 3) folders += PinnedFolder(f[1], f[2])
            }
        }
        return files to folders
    }

    private fun write(files: List<PinnedFile>, folders: List<PinnedFolder>) {
        val lines = folders.map { listOf("d", it.shareId, it.path) } +
            files.map { listOf("f", it.shareId, it.path, it.folder, it.syncedHash, it.size.toString(), it.state.name, it.progress.toString(), it.message) }
        file.parentFile?.mkdirs()
        val tmp = File(file.path + ".tmp")
        tmp.writeText(lines.joinToString("\n") { l -> l.joinToString("\t") { enc(it) } })
        if (!tmp.renameTo(file)) throw java.io.IOException("could not save the pins")
    }
}
