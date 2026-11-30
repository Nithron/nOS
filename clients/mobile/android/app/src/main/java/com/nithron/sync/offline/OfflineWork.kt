package com.nithron.sync.offline

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.work.Constraints
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import com.nithron.sync.pinning.NosOkHttpClientFactory
import com.nithron.sync.pinning.PinStore
import java.io.File
import java.util.concurrent.TimeUnit

/** The app's offline parts, one per process. */
object Offline {
    @Volatile private var creds: CredentialStore? = null
    @Volatile private var pins: OfflineStore? = null

    fun credentials(ctx: Context): CredentialStore = creds ?: synchronized(this) {
        creds ?: CredentialStore(File(ctx.noBackupFilesDir, "pairing.bin"), KeystoreSealer()).also { creds = it }
    }

    fun store(ctx: Context): OfflineStore = pins ?: synchronized(this) {
        pins ?: OfflineStore(File(ctx.noBackupFilesDir, "pins.tsv")).also { pins = it }
    }

    /** Local copies; in files/, which the app's file provider shares. */
    fun root(ctx: Context) = File(ctx.filesDir, "offline")

    fun api(ctx: Context) = NosApi(NosOkHttpClientFactory(ctx, PinStore.get(ctx)).createNewNetworkModuleClient(), credentials(ctx))

    fun sync(ctx: Context) = OfflineSync(api(ctx), store(ctx), root(ctx))

    private const val PINS = "nos-pinned-files"
    private const val PINS_NOW = "nos-pinned-files-now"
    private const val CAMERA = "nos-camera-upload"
    private const val CAMERA_NOW = "nos-camera-upload-now"

    /** Every 15 minutes (Android's shortest), on any network; camera upload as set. */
    fun schedule(ctx: Context) {
        val wm = WorkManager.getInstance(ctx)
        val online = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
        wm.enqueueUniquePeriodicWork(
            PINS, ExistingPeriodicWorkPolicy.KEEP,
            PeriodicWorkRequestBuilder<PinnedFilesWorker>(15, TimeUnit.MINUTES).setConstraints(online).build(),
        )
        val camera = CameraSettings.load(ctx)
        if (camera.enabled) {
            wm.enqueueUniquePeriodicWork(
                CAMERA, ExistingPeriodicWorkPolicy.UPDATE,
                PeriodicWorkRequestBuilder<CameraUploadWorker>(15, TimeUnit.MINUTES).setConstraints(cameraConstraints(camera)).build(),
            )
        } else {
            wm.cancelUniqueWork(CAMERA)
        }
    }

    fun cameraConstraints(s: CameraSettings): Constraints = Constraints.Builder()
        .setRequiredNetworkType(if (s.wifiOnly) NetworkType.UNMETERED else NetworkType.CONNECTED).build()

    /** "Sync now": the pins at once, and camera upload when it is on. */
    fun syncNow(ctx: Context) {
        val wm = WorkManager.getInstance(ctx)
        wm.enqueueUniqueWork(PINS_NOW, ExistingWorkPolicy.KEEP, OneTimeWorkRequestBuilder<PinnedFilesWorker>().build())
        val camera = CameraSettings.load(ctx)
        if (camera.enabled) {
            wm.enqueueUniqueWork(
                CAMERA_NOW, ExistingWorkPolicy.KEEP,
                OneTimeWorkRequestBuilder<CameraUploadWorker>().setConstraints(cameraConstraints(camera)).build(),
            )
        }
    }

    /** Unpairing: no work, no copies, no settings left. */
    fun forget(ctx: Context) {
        val wm = WorkManager.getInstance(ctx)
        listOf(PINS, PINS_NOW, CAMERA, CAMERA_NOW).forEach(wm::cancelUniqueWork)
        store(ctx).clear()
        root(ctx).deleteRecursively()
        CameraSettings.clear(ctx)
    }

    fun mediaPermission(): String =
        if (Build.VERSION.SDK_INT >= 33) Manifest.permission.READ_MEDIA_IMAGES else Manifest.permission.READ_EXTERNAL_STORAGE

    fun canReadMedia(ctx: Context): Boolean {
        val needed = if (Build.VERSION.SDK_INT >= 33) {
            listOf(Manifest.permission.READ_MEDIA_IMAGES, Manifest.permission.READ_MEDIA_VIDEO)
        } else {
            listOf(Manifest.permission.READ_EXTERNAL_STORAGE)
        }
        return needed.all { ctx.checkSelfPermission(it) == PackageManager.PERMISSION_GRANTED }
    }
}

/** One pass over the pinned files. */
class PinnedFilesWorker(ctx: Context, params: WorkerParameters) : Worker(ctx, params) {
    override fun doWork(): Result {
        if (Offline.credentials(applicationContext).load() == null) return Result.success()
        return try {
            Offline.sync(applicationContext).run()
            Result.success()
        } catch (e: PairingEndedException) {
            Offline.forget(applicationContext)
            Result.failure()
        } catch (e: Exception) {
            Result.retry()
        }
    }
}

/** Uploads new photos and videos. */
class CameraUploadWorker(ctx: Context, params: WorkerParameters) : Worker(ctx, params) {
    override fun doWork(): Result {
        val ctx = applicationContext
        val s = CameraSettings.load(ctx)
        if (!s.enabled || s.shareId.isEmpty() || Offline.credentials(ctx).load() == null) return Result.success()
        if (!Offline.canReadMedia(ctx)) {
            CameraSettings.save(ctx, s.copy(message = "NithronSync may not read photos. Allow it in the phone's settings."))
            return Result.success()
        }
        return try {
            uploadNewMedia(ctx, Offline.api(ctx), s)
            Result.success()
        } catch (e: PairingEndedException) {
            Offline.forget(ctx)
            Result.failure()
        } catch (e: Exception) {
            CameraSettings.save(ctx, CameraSettings.load(ctx).copy(message = e.message ?: "The upload stopped"))
            Result.retry()
        }
    }
}
