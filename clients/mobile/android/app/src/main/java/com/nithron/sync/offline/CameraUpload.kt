package com.nithron.sync.offline

import android.content.ContentResolver
import android.content.ContentUris
import android.content.Context
import android.net.Uri
import android.provider.MediaStore
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import okio.source

/** Camera upload settings and progress, in the app's preferences. */
data class CameraSettings(
    val enabled: Boolean = false,
    val shareId: String = "",
    val folder: String = "Camera",
    val wifiOnly: Boolean = true,
    /** MediaStore DATE_ADDED (seconds) of the newest item uploaded or skipped. */
    val seenUpTo: Long = 0,
    val uploaded: Int = 0,
    val lastUploadAt: Long = 0,
    val message: String = "",
) {
    companion object {
        private const val PREFS = "nos-camera-upload"

        fun load(ctx: Context): CameraSettings {
            val p = ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            return CameraSettings(
                p.getBoolean("enabled", false), p.getString("shareId", "") ?: "", p.getString("folder", "Camera") ?: "Camera",
                p.getBoolean("wifiOnly", true), p.getLong("seenUpTo", 0), p.getInt("uploaded", 0), p.getLong("lastUploadAt", 0),
                p.getString("message", "") ?: "",
            )
        }

        fun save(ctx: Context, s: CameraSettings) {
            ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
                .putBoolean("enabled", s.enabled).putString("shareId", s.shareId).putString("folder", s.folder)
                .putBoolean("wifiOnly", s.wifiOnly).putLong("seenUpTo", s.seenUpTo).putInt("uploaded", s.uploaded)
                .putLong("lastUploadAt", s.lastUploadAt).putString("message", s.message).apply()
        }

        fun clear(ctx: Context) = ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().clear().apply()
    }
}

/** A photo or video on the phone. */
data class MediaItem(val uri: Uri, val name: String, val size: Long, val addedSec: Long, val takenMs: Long)

/** Where an item goes on the share: <folder>/YYYY/MM/<name> (the month it was taken). */
fun cameraPath(folder: String, item: MediaItem): String {
    val at = if (item.takenMs > 0) item.takenMs else item.addedSec * 1000
    val ym = SimpleDateFormat("yyyy/MM", Locale.ROOT).apply { timeZone = TimeZone.getDefault() }.format(Date(at))
    val f = folder.trim('/')
    return if (f.isEmpty()) "$ym/${item.name}" else "$f/$ym/${item.name}"
}

/** New photos and videos since seenUpTo, oldest first. */
fun newMedia(resolver: ContentResolver, seenUpTo: Long): List<MediaItem> {
    val out = mutableListOf<MediaItem>()
    for (collection in listOf(
        MediaStore.Images.Media.EXTERNAL_CONTENT_URI,
        MediaStore.Video.Media.EXTERNAL_CONTENT_URI,
    )) {
        val cols = arrayOf(
            MediaStore.MediaColumns._ID, MediaStore.MediaColumns.DISPLAY_NAME, MediaStore.MediaColumns.SIZE,
            MediaStore.MediaColumns.DATE_ADDED, MediaStore.MediaColumns.DATE_TAKEN,
        )
        resolver.query(collection, cols, "${MediaStore.MediaColumns.DATE_ADDED} > ?", arrayOf(seenUpTo.toString()), "${MediaStore.MediaColumns.DATE_ADDED} ASC")?.use { c ->
            while (c.moveToNext()) {
                val name = c.getString(1) ?: continue
                out += MediaItem(ContentUris.withAppendedId(collection, c.getLong(0)), name, c.getLong(2), c.getLong(3), c.getLong(4))
            }
        }
    }
    return out.sortedBy { it.addedSec }
}

/** The length of item's file as it is now; MediaStore's SIZE if unknown. */
fun fileSize(resolver: ContentResolver, item: MediaItem): Long =
    resolver.openFileDescriptor(item.uri, "r")?.use { it.statSize }?.takeIf { it >= 0 } ?: item.size

/**
 * Uploads what's new; never deletes from the phone. Returns the new settings
 * (seenUpTo moves past each item once it is on the NAS, so a failed run
 * picks up where it stopped).
 */
fun uploadNewMedia(ctx: Context, api: NosApi, s: CameraSettings): CameraSettings {
    var state = s
    for (item in newMedia(ctx.contentResolver, s.seenUpTo)) {
        val path = cameraPath(s.folder, item)
        // The file's own length, not MediaStore's SIZE, which can lag behind
        // a photo just written: the upload declared the stale size and
        // failed (found 132).
        val size = fileSize(ctx.contentResolver, item)
        if (!api.exists(s.shareId, path, size)) {
            api.put(s.shareId, path, size) { sink ->
                (ctx.contentResolver.openInputStream(item.uri) ?: throw java.io.IOException("can't read ${item.name}")).source().use { sink.writeAll(it) }
            }
            state = state.copy(uploaded = state.uploaded + 1, lastUploadAt = System.currentTimeMillis())
        }
        state = state.copy(seenUpTo = item.addedSec, message = "")
        CameraSettings.save(ctx, state)
    }
    return state
}
