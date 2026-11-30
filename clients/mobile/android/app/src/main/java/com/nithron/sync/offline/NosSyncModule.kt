package com.nithron.sync.offline

import android.content.Intent
import android.webkit.MimeTypeMap
import androidx.core.content.FileProvider
import com.facebook.react.ReactPackage
import com.facebook.react.bridge.Arguments
import com.facebook.react.bridge.NativeModule
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import com.facebook.react.bridge.ReactContextBaseJavaModule
import com.facebook.react.bridge.ReactMethod
import com.facebook.react.bridge.ReadableMap
import com.facebook.react.bridge.WritableMap
import com.facebook.react.uimanager.ViewManager
import java.util.concurrent.Executors

/**
 * The app's side of offline sync (src/native/sync.ts): the one stored
 * pairing, the pins, camera upload and "Sync now". The sync itself runs in
 * WorkManager jobs (OfflineWork.kt), with the app open or not.
 */
class NosSyncModule(private val ctx: ReactApplicationContext) : ReactContextBaseJavaModule(ctx) {
    private val io = Executors.newSingleThreadExecutor()

    override fun getName() = "NosSync"

    private fun later(promise: Promise, fn: () -> Any?) = io.execute {
        try {
            promise.resolve(fn())
        } catch (e: Exception) {
            promise.reject("nos_sync", e.message ?: e.javaClass.simpleName, e)
        }
    }

    private fun Credentials.toMap(): WritableMap = Arguments.createMap().apply {
        putString("serverUrl", serverUrl)
        putString("deviceToken", deviceToken)
        putString("refreshToken", refreshToken)
        putString("serverKey", serverKey)
    }

    private fun ReadableMap.str(k: String) = if (hasKey(k) && !isNull(k)) getString(k) else null

    @ReactMethod
    fun loadCredentials(promise: Promise) = later(promise) { Offline.credentials(ctx).load()?.toMap() }

    @ReactMethod
    fun saveCredentials(c: ReadableMap, promise: Promise) = later(promise) {
        Offline.credentials(ctx).save(Credentials(c.str("serverUrl")!!, c.str("deviceToken")!!, c.str("refreshToken"), c.str("serverKey")))
        Offline.schedule(ctx)
        null
    }

    /** Unpairing: the pairing, the pins, the copies and camera upload go. */
    @ReactMethod
    fun clearCredentials(promise: Promise) = later(promise) {
        Offline.forget(ctx)
        Offline.credentials(ctx).clear()
        null
    }

    /** New tokens unless sentWith is already out of date; null when the pairing is over. */
    @ReactMethod
    fun refreshAfter(sentWith: String, promise: Promise) = later(promise) {
        try {
            when (val r = Offline.credentials(ctx).refreshAfter(sentWith) { Offline.api(ctx).refreshTokens(it) }) {
                is RefreshResult.Refreshed -> r.credentials.toMap()
                RefreshResult.Ended -> null
            }
        } catch (e: PairingEndedException) {
            null
        }
    }

    @ReactMethod
    fun pinFile(shareId: String, path: String, promise: Promise) = later(promise) {
        Offline.store(ctx).pinFile(shareId, path)
        Offline.syncNow(ctx)
        null
    }

    @ReactMethod
    fun pinFolder(shareId: String, path: String, promise: Promise) = later(promise) {
        Offline.store(ctx).pinFolder(shareId, path)
        Offline.syncNow(ctx)
        null
    }

    /** Removes the copies from this phone only; the files stay on the NAS. */
    @ReactMethod
    fun unpin(shareId: String, path: String, promise: Promise) = later(promise) {
        val sync = Offline.sync(ctx)
        for (f in Offline.store(ctx).unpin(shareId, path)) sync.localFile(f.shareId, f.path).delete()
        null
    }

    @ReactMethod
    fun listPins(promise: Promise) = later(promise) {
        val store = Offline.store(ctx)
        Arguments.createMap().apply {
            putArray("files", Arguments.createArray().apply {
                for (f in store.files()) pushMap(Arguments.createMap().apply {
                    putString("shareId", f.shareId)
                    putString("path", f.path)
                    putString("folder", f.folder)
                    putDouble("size", f.size.toDouble())
                    putString("state", f.state.name.lowercase())
                    putInt("progress", f.progress)
                    putString("message", f.message)
                })
            })
            putArray("folders", Arguments.createArray().apply {
                for (d in store.folders()) pushMap(Arguments.createMap().apply {
                    putString("shareId", d.shareId)
                    putString("path", d.path)
                })
            })
        }
    }

    @ReactMethod
    fun syncNow(promise: Promise) = later(promise) { Offline.syncNow(ctx); null }

    @ReactMethod
    fun getCameraUpload(promise: Promise) = later(promise) {
        val s = CameraSettings.load(ctx)
        Arguments.createMap().apply {
            putBoolean("enabled", s.enabled)
            putString("shareId", s.shareId)
            putString("folder", s.folder)
            putBoolean("wifiOnly", s.wifiOnly)
            putInt("uploaded", s.uploaded)
            putDouble("lastUploadAt", s.lastUploadAt.toDouble())
            putString("message", s.message)
            putBoolean("canReadMedia", Offline.canReadMedia(ctx))
            putString("permission", Offline.mediaPermission())
        }
    }

    @ReactMethod
    fun setCameraUpload(c: ReadableMap, promise: Promise) = later(promise) {
        val old = CameraSettings.load(ctx)
        val next = old.copy(
            enabled = c.hasKey("enabled") && c.getBoolean("enabled"),
            shareId = c.str("shareId") ?: old.shareId,
            folder = c.str("folder") ?: old.folder,
            wifiOnly = !c.hasKey("wifiOnly") || c.getBoolean("wifiOnly"),
            // Turned on now: what is already on the phone stays, only new ones go.
            seenUpTo = if (!old.enabled && c.hasKey("enabled") && c.getBoolean("enabled") && old.seenUpTo == 0L) System.currentTimeMillis() / 1000 else old.seenUpTo,
        )
        CameraSettings.save(ctx, next)
        Offline.schedule(ctx)
        null
    }

    /** Opens a pinned copy in another app, which may change it (the change is uploaded). */
    @ReactMethod
    fun openFile(shareId: String, path: String, promise: Promise) = later(promise) {
        val file = Offline.sync(ctx).localFile(shareId, path)
        if (!file.isFile) throw java.io.FileNotFoundException("Not on this phone yet")
        val uri = FileProvider.getUriForFile(ctx, "${ctx.packageName}.offline", file)
        val type = MimeTypeMap.getSingleton().getMimeTypeFromExtension(file.extension.lowercase()) ?: "*/*"
        val view = Intent(Intent.ACTION_VIEW).setDataAndType(uri, type)
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
        ctx.startActivity(Intent.createChooser(view, null).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        null
    }
}

class NosSyncPackage : ReactPackage {
    override fun createNativeModules(reactContext: ReactApplicationContext): List<NativeModule> = listOf(NosSyncModule(reactContext))
    override fun createViewManagers(reactContext: ReactApplicationContext): List<ViewManager<*, *>> = emptyList()
}
