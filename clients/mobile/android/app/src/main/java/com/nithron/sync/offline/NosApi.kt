package com.nithron.sync.offline

import java.io.File
import java.io.IOException
import java.net.URLDecoder
import java.net.URLEncoder
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okio.BufferedSink
import okio.source
import org.json.JSONArray
import org.json.JSONObject

/** The pairing ended: the server refused the refresh token. */
class PairingEndedException : IOException("This phone is no longer paired with nOS")

/** The parts of nOS's sync API and WebDAV the background sync uses. */
class NosApi(private val http: OkHttpClient, private val credentials: CredentialStore) : OfflineApi {
    private val json = "application/json".toMediaType()

    private fun creds() = credentials.load() ?: throw PairingEndedException()

    /** Sends with the device token; after a 401, refreshes (once, shared) and sends again. */
    private fun send(build: (String, String) -> Request): Response {
        val c = creds()
        val first = http.newCall(build(c.serverUrl, c.deviceToken)).execute()
        if (first.code != 401) return first
        first.close()
        val again = when (val r = credentials.refreshAfter(c.deviceToken, ::refreshTokens)) {
            is RefreshResult.Refreshed -> r.credentials
            RefreshResult.Ended -> {
                credentials.clear()
                throw PairingEndedException()
            }
        }
        return http.newCall(build(again.serverUrl, again.deviceToken)).execute()
    }

    /** New tokens from the refresh token; null when nOS refuses it. */
    fun refreshTokens(c: Credentials): Pair<String, String>? {
        val body = JSONObject().put("refresh_token", c.refreshToken).toString().toRequestBody(json)
        http.newCall(Request.Builder().url("${c.serverUrl}/api/v1/sync/devices/refresh").post(body).build()).execute().use { r ->
            if (r.code == 401) return null
            if (!r.isSuccessful) throw IOException("token refresh: HTTP ${r.code}")
            val o = JSONObject(r.body!!.string())
            return o.getString("device_token") to o.getString("refresh_token")
        }
    }

    private fun Request.Builder.auth(token: String) = header("Authorization", "Bearer $token")

    private fun expect(r: Response, what: String): Response {
        if (!r.isSuccessful) {
            r.close()
            throw IOException("$what: HTTP ${r.code}")
        }
        return r
    }

    override fun hashes(shareId: String, paths: List<String>): Map<String, String> {
        if (paths.isEmpty()) return emptyMap()
        val body = JSONObject().put("paths", JSONArray(paths)).toString()
        send { url, tok ->
            Request.Builder().url("$url/api/v1/sync/files/${seg(shareId)}/metadata").auth(tok).post(body.toRequestBody(json)).build()
        }.use { r ->
            val files = JSONObject(expect(r, "file hashes").body!!.string()).optJSONArray("files") ?: JSONArray()
            val out = mutableMapOf<String, String>()
            for (i in 0 until files.length()) {
                val f = files.getJSONObject(i)
                if (!f.optBoolean("is_dir")) out[f.getString("path").trimStart('/')] = f.optString("hash")
            }
            return out
        }
    }

    override fun list(shareId: String, folder: String): List<RemoteEntry> {
        send { url, tok ->
            Request.Builder().url(url + dav(shareId, folder, dir = true)).auth(tok).header("Depth", "1")
                .method("PROPFIND", "".toRequestBody("application/xml".toMediaType())).build()
        }.use { r -> return parsePropfind(expect(r, "list $folder").body!!.string(), shareId, folder) }
    }

    override fun download(shareId: String, path: String, dest: File, progress: (Int) -> Unit) {
        send { url, tok -> Request.Builder().url(url + dav(shareId, path)).auth(tok).build() }.use { r ->
            val body = expect(r, "download $path").body!!
            val total = body.contentLength()
            var done = 0L
            dest.outputStream().use { out ->
                body.byteStream().use { input ->
                    val buf = ByteArray(64 * 1024)
                    while (true) {
                        val n = input.read(buf)
                        if (n < 0) break
                        out.write(buf, 0, n)
                        done += n
                        if (total > 0) progress((done * 100 / total).toInt())
                    }
                }
            }
        }
    }

    override fun upload(shareId: String, path: String, src: File) = put(shareId, path, src.length()) { sink ->
        src.source().use { sink.writeAll(it) }
    }

    override fun reportConflict(shareId: String, path: String, copy: String) {
        val body = JSONObject().put("share_id", shareId).put("path", path).put("copy_path", copy).toString()
        send { url, tok ->
            Request.Builder().url("$url/api/v1/sync/conflicts").auth(tok).post(body.toRequestBody(json)).build()
        }.use { r -> expect(r, "report the conflict on $path").close() }
    }

    /** PUTs a body of size bytes; makes the missing folders first if nOS says so (409). */
    fun put(shareId: String, path: String, size: Long, write: (BufferedSink) -> Unit) {
        fun body() = object : RequestBody() {
            override fun contentType() = "application/octet-stream".toMediaType()
            override fun contentLength() = size
            override fun writeTo(sink: BufferedSink) = write(sink)
        }
        val req = { url: String, tok: String -> Request.Builder().url(url + dav(shareId, path)).auth(tok).put(body()).build() }
        val first = send(req)
        if (first.code == 409) {
            first.close()
            mkdirs(shareId, path.substringBeforeLast('/', ""))
            expect(send(req), "upload $path").close()
        } else {
            expect(first, "upload $path").close()
        }
    }

    /** Whether a file of this size is already at path (camera upload skips it). */
    fun exists(shareId: String, path: String, size: Long): Boolean =
        send { url, tok -> Request.Builder().url(url + dav(shareId, path)).auth(tok).head().build() }.use { r ->
            r.isSuccessful && (r.header("Content-Length")?.toLongOrNull() ?: -1) == size
        }

    private fun mkdirs(shareId: String, folder: String) {
        var at = ""
        for (part in folder.split('/').filter { it.isNotEmpty() }) {
            at = if (at == "") part else "$at/$part"
            send { url, tok ->
                Request.Builder().url(url + dav(shareId, at, dir = true)).auth(tok).method("MKCOL", null).build()
            }.use { r ->
                // 405: it exists already.
                if (!r.isSuccessful && r.code != 405) throw IOException("make folder $at: HTTP ${r.code}")
            }
        }
    }

    companion object {
        fun seg(s: String): String = URLEncoder.encode(s, "UTF-8").replace("+", "%20")

        /** /dav/{share}/{path} with each segment encoded (as the app's davPath). */
        fun dav(shareId: String, path: String, dir: Boolean = false): String {
            val tail = path.split('/').filter { it.isNotEmpty() }.joinToString("/") { seg(it) }
            val slash = if (dir && tail.isNotEmpty()) "/" else ""
            return "/dav/${seg(shareId)}/$tail$slash"
        }

        private val response = Regex("""<(?:\w+:)?response\b[\s\S]*?</(?:\w+:)?response>""")
        private val href = Regex("""<(?:\w+:)?href>([^<]*)</(?:\w+:)?href>""")
        private val length = Regex("""<(?:\w+:)?getcontentlength>(\d+)<""")
        private val collection = Regex("""<(?:\w+:)?collection\b""")

        /** The entries of a PROPFIND (Depth 1) answer, without the folder itself. */
        fun parsePropfind(xml: String, shareId: String, folder: String): List<RemoteEntry> {
            val base = "/dav/$shareId/"
            val self = folder.trim('/')
            return response.findAll(xml).mapNotNull { m ->
                val raw = href.find(m.value)?.groupValues?.get(1) ?: return@mapNotNull null
                val p = URLDecoder.decode(raw.substringAfter("://").let { if (raw.contains("://")) "/" + it.substringAfter('/') else raw }.replace("+", "%2B"), "UTF-8")
                if (!p.startsWith(base) && p.trimEnd('/') != base.trimEnd('/')) return@mapNotNull null
                val rel = p.removePrefix(base).trim('/')
                if (rel == self) return@mapNotNull null
                RemoteEntry(rel, collection.containsMatchIn(m.value), length.find(m.value)?.groupValues?.get(1)?.toLong() ?: 0)
            }.toList()
        }
    }
}
