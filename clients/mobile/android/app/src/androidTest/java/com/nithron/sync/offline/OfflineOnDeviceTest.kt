package com.nithron.sync.offline

import android.Manifest
import android.content.ContentValues
import android.content.Context
import android.os.Build
import android.provider.MediaStore
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.rule.GrantPermissionRule
import androidx.work.ListenableWorker
import androidx.work.Worker
import androidx.work.testing.TestWorkerBuilder
import java.security.MessageDigest
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.json.JSONArray
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/**
 * F-4's "done when", on an emulator: pinned files and camera upload, through
 * the real workers, the Keystore-sealed pairing and MediaStore, against a
 * fake nOS (sync metadata API and WebDAV).
 */
@RunWith(AndroidJUnit4::class)
class OfflineOnDeviceTest {
    @get:Rule
    val media: GrantPermissionRule = if (Build.VERSION.SDK_INT >= 33) {
        GrantPermissionRule.grant(Manifest.permission.READ_MEDIA_IMAGES, Manifest.permission.READ_MEDIA_VIDEO)
    } else {
        GrantPermissionRule.grant(Manifest.permission.READ_EXTERNAL_STORAGE)
    }

    private val ctx: Context = ApplicationProvider.getApplicationContext()
    private val server = MockWebServer()
    /** The share "s" on the fake nOS: path -> content. */
    private val files = ConcurrentHashMap<String, ByteArray>()
    private val puts = mutableListOf<String>()

    private fun sha(b: ByteArray) = MessageDigest.getInstance("SHA-256").digest(b).joinToString("") { "%02x".format(it) }

    @Before
    fun setUp() {
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                if (request.getHeader("Authorization") != "Bearer nos_dt_test") return MockResponse().setResponseCode(401)
                val path = request.path!!.substringBefore('?')
                return when {
                    request.method == "POST" && path == "/api/v1/sync/files/s/metadata" -> {
                        val wanted = JSONObject(request.body.readUtf8()).getJSONArray("paths")
                        val out = JSONArray()
                        for (i in 0 until wanted.length()) {
                            val p = wanted.getString(i)
                            files[p]?.let { out.put(JSONObject().put("path", p).put("hash", sha(it)).put("is_dir", false)) }
                        }
                        MockResponse().setBody(JSONObject().put("files", out).toString())
                    }
                    path.startsWith("/dav/s/") -> {
                        val rel = java.net.URLDecoder.decode(path.removePrefix("/dav/s/"), "UTF-8")
                        when (request.method) {
                            "GET" -> files[rel]?.let { MockResponse().setBody(okio.Buffer().write(it)) } ?: MockResponse().setResponseCode(404)
                            "HEAD" -> if (files.containsKey(rel)) MockResponse().setHeader("Content-Length", files[rel]!!.size) else MockResponse().setResponseCode(404)
                            "PUT" -> {
                                files[rel] = request.body.readByteArray()
                                synchronized(puts) { puts += rel }
                                MockResponse().setResponseCode(201)
                            }
                            "MKCOL" -> MockResponse().setResponseCode(201)
                            "PROPFIND" -> MockResponse().setResponseCode(207).setBody(propfind(rel.trimEnd('/')))
                            else -> MockResponse().setResponseCode(405)
                        }
                    }
                    else -> MockResponse().setResponseCode(404)
                }
            }
        }
        server.start()
        Offline.forget(ctx)
        Offline.credentials(ctx).save(Credentials(server.url("/").toString().trimEnd('/'), "nos_dt_test", "nos_rt_test", null))
    }

    /** A Depth 1 listing of folder, as nosd's WebDAV answers. */
    private fun propfind(folder: String): String {
        val prefix = if (folder.isEmpty()) "" else "$folder/"
        val children = files.keys.filter { it.startsWith(prefix) }.map { it.removePrefix(prefix) }
        val dirs = children.filter { '/' in it }.map { it.substringBefore('/') }.distinct()
        val plain = children.filter { '/' !in it }
        fun entry(href: String, dir: Boolean, size: Int) =
            "<D:response><D:href>/dav/s/$href</D:href><D:propstat><D:prop>" +
                (if (dir) "<D:resourcetype><D:collection/></D:resourcetype>" else "<D:resourcetype/><D:getcontentlength>$size</D:getcontentlength>") +
                "</D:prop></D:propstat></D:response>"
        return "<?xml version=\"1.0\"?><D:multistatus xmlns:D=\"DAV:\">" + entry(prefix, true, 0) +
            dirs.joinToString("") { entry("$prefix$it/", true, 0) } +
            plain.joinToString("") { entry(prefix + it, false, files.getValue(prefix + it).size) } + "</D:multistatus>"
    }

    @After
    fun tearDown() {
        Offline.forget(ctx)
        Offline.credentials(ctx).clear()
        server.shutdown()
    }

    private inline fun <reified W : Worker> work(): ListenableWorker.Result =
        TestWorkerBuilder.from(ctx, W::class.java, Executors.newSingleThreadExecutor()).build().doWork()

    @Test
    fun pinnedFilesFollowBothSides() {
        files["docs/report.txt"] = "v1".toByteArray()
        files["docs/2026/plan.md"] = "plan".toByteArray()
        files["other.txt"] = "not pinned".toByteArray()
        Offline.store(ctx).pinFolder("s", "docs")

        assertEquals(ListenableWorker.Result.success(), work<PinnedFilesWorker>())
        val local = Offline.sync(ctx).localFile("s", "docs/report.txt")
        assertEquals("v1", local.readText())
        assertEquals("plan", Offline.sync(ctx).localFile("s", "docs/2026/plan.md").readText())
        assertTrue(!Offline.sync(ctx).localFile("s", "other.txt").exists())
        assertTrue(Offline.store(ctx).files().all { it.state == PinState.DOWNLOADED })

        files["docs/report.txt"] = "v2 from the NAS".toByteArray()
        work<PinnedFilesWorker>()
        assertEquals("v2 from the NAS", local.readText())

        local.writeText("v3 from the phone")
        work<PinnedFilesWorker>()
        assertEquals("v3 from the phone", String(files.getValue("docs/report.txt")))
    }

    @Test
    fun cameraUploadSendsNewPhotosByMonth() {
        val before = System.currentTimeMillis() / 1000 - 1
        CameraSettings.save(ctx, CameraSettings(enabled = true, shareId = "s", folder = "Camera", wifiOnly = false, seenUpTo = before))
        val name = "nos-test-${System.nanoTime()}.jpg"
        val values = ContentValues().apply {
            put(MediaStore.MediaColumns.DISPLAY_NAME, name)
            put(MediaStore.MediaColumns.MIME_TYPE, "image/jpeg")
        }
        val uri = ctx.contentResolver.insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, values)!!
        val photo = ByteArray(2048) { (it % 251).toByte() }
        ctx.contentResolver.openOutputStream(uri)!!.use { it.write(photo) }
        try {
            // The worker keeps why it stopped; show it if it asks to retry.
            val result = work<CameraUploadWorker>()
            assertEquals("worker said: ${CameraSettings.load(ctx).message}", ListenableWorker.Result.success(), result)
            val sent = synchronized(puts) { puts.toList() }
            assertTrue("uploads: $sent", sent.any { it.startsWith("Camera/") && it.endsWith("/$name") && Regex("""Camera/\d{4}/\d{2}/""").containsMatchIn(it) })
            assertTrue(photo.contentEquals(files.getValue(sent.first { it.endsWith(name) })))
            assertEquals(1, CameraSettings.load(ctx).uploaded)

            // Already on the NAS: not sent again.
            work<CameraUploadWorker>()
            assertEquals(sent.size, synchronized(puts) { puts.size })
        } finally {
            ctx.contentResolver.delete(uri, null, null)
        }
    }
}
