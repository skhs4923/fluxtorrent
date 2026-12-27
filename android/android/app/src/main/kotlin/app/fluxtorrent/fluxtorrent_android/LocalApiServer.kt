package app.fluxtorrent.fluxtorrent_android

import org.json.JSONArray
import org.json.JSONObject
import java.io.BufferedInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.OutputStream
import java.io.RandomAccessFile
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.URLDecoder
import java.util.concurrent.Executors

/**
 * Lightweight localhost-only HTTP/1.1 API server exposing the embedded libtorrent4j engine
 * on 127.0.0.1:18080 using the exact same JSON REST contract as the Go engine (including Range streaming).
 */
class LocalApiServer(
    private val engine: TorrentEngine,
    private val port: Int = TorrentEngine.LOCAL_PORT
) {
    private var serverSocket: ServerSocket? = null
    private val pool = Executors.newCachedThreadPool()

    @Volatile
    private var running = false

    fun start() {
        if (running) return
        running = true
        pool.execute {
            try {
                val ss = ServerSocket(port, 32, InetAddress.getByName("127.0.0.1"))
                serverSocket = ss
                while (running) {
                    val client = try { ss.accept() } catch (_: Exception) { break }
                    pool.execute { handle(client) }
                }
            } catch (_: Exception) {
            }
        }
    }

    fun stop() {
        running = false
        try { serverSocket?.close() } catch (_: Exception) {}
        serverSocket = null
    }

    private fun handle(socket: Socket) {
        socket.use { sock ->
            try {
                sock.soTimeout = 20000
                val input = BufferedInputStream(sock.getInputStream())
                val out = sock.getOutputStream()

                val requestLine = readLine(input) ?: return
                val parts = requestLine.split(" ")
                if (parts.size < 2) return
                val method = parts[0].uppercase()
                val rawTarget = parts[1]
                val qIdx = rawTarget.indexOf('?')
                val path = if (qIdx >= 0) rawTarget.substring(0, qIdx) else rawTarget
                val query = if (qIdx >= 0) parseQuery(rawTarget.substring(qIdx + 1)) else emptyMap()

                val headers = mutableMapOf<String, String>()
                while (true) {
                    val line = readLine(input) ?: break
                    if (line.isEmpty()) break
                    val colon = line.indexOf(':')
                    if (colon > 0) {
                        headers[line.substring(0, colon).trim().lowercase()] = line.substring(colon + 1).trim()
                    }
                }

                if (method == "OPTIONS") {
                    writeResponse(out, 204, "No Content", "text/plain", ByteArray(0))
                    return
                }

                val contentLen = headers["content-length"]?.toIntOrNull() ?: 0
                val bodyBytes = if (contentLen in 1..(20 * 1024 * 1024)) readExact(input, contentLen) else ByteArray(0)

                route(method, path, query, headers, bodyBytes, out)
            } catch (e: Exception) {
                try {
                    writeJson(sock.getOutputStream(), 500, JSONObject().put("error", e.message ?: "server error"))
                } catch (_: Exception) {
                }
            }
        }
    }

    private fun route(
        method: String,
        path: String,
        query: Map<String, String>,
        headers: Map<String, String>,
        body: ByteArray,
        out: OutputStream
    ) {
        try {
            when {
                method == "GET" && path == "/api/health" -> writeJson(out, 200, engine.healthJson())
                method == "GET" && path == "/api/state" -> writeJson(out, 200, engine.stateJson())
                method == "GET" && path == "/api/torrents" -> writeJsonArray(out, 200, engine.stateJson().getJSONArray("torrents"))
                method == "POST" && path == "/api/torrents" -> {
                    val obj = JSONObject(String(body, Charsets.UTF_8).ifBlank { "{}" })
                    writeJson(out, 201, engine.addFromJson(obj))
                }
                method == "POST" && path == "/api/torrents/upload" -> {
                    val ct = headers["content-type"] ?: ""
                    val boundary = Regex("boundary=([^;\\s]+)").find(ct)?.groupValues?.get(1)?.trim('"')
                    val fileBytes = if (boundary != null) extractMultipartFile(body, boundary) else body
                    if (fileBytes == null || fileBytes.isEmpty()) {
                        writeJson(out, 400, JSONObject().put("error", "Missing .torrent file bytes"))
                    } else {
                        writeJson(out, 201, engine.addTorrentBytes(fileBytes))
                    }
                }
                method == "POST" && path == "/api/torrents/pause-all" -> {
                    engine.pauseAll(); writeJson(out, 200, JSONObject().put("ok", true))
                }
                method == "POST" && path == "/api/torrents/resume-all" -> {
                    engine.resumeAll(); writeJson(out, 200, JSONObject().put("ok", true))
                }
                method == "GET" && path == "/api/settings" -> writeJson(out, 200, engine.getSettingsJson())
                method == "PUT" && path == "/api/settings" -> {
                    val obj = JSONObject(String(body, Charsets.UTF_8).ifBlank { "{}" })
                    writeJson(out, 200, engine.updateSettings(obj))
                }
                method == "POST" && path == "/api/settings/alt-speed" -> {
                    val obj = JSONObject(String(body, Charsets.UTF_8).ifBlank { "{}" })
                    val en = obj.optBoolean("enabled", false)
                    engine.setAltSpeed(en)
                    writeJson(out, 200, JSONObject().put("enabled", en))
                }
                method == "GET" && path == "/api/search" -> {
                    val q = query["q"] ?: ""
                    val src = query["source"] ?: "all"
                    val cat = query["category"] ?: "all"
                    val lim = query["limit"]?.toIntOrNull() ?: 50
                    val page = query["page"]?.toIntOrNull() ?: 1
                    writeJsonArray(out, 200, engine.searchTorrents(q, src, cat, lim, page))
                }
                method == "GET" && path == "/api/rss" -> writeJsonArray(out, 200, engine.listRss())
                method == "POST" && path == "/api/rss" -> {
                    val obj = JSONObject(String(body, Charsets.UTF_8).ifBlank { "{}" })
                    writeJson(out, 201, engine.upsertRss(obj))
                }
                path.startsWith("/api/rss/") -> {
                    val segs = path.removePrefix("/api/rss/").split("/")
                    val id = segs[0]
                    if (method == "DELETE" && segs.size == 1) {
                        engine.deleteRss(id); writeJson(out, 200, JSONObject().put("ok", true))
                    } else if (method == "POST" && segs.size == 2 && segs[1] == "check") {
                        val autoAdd = query["autoAdd"] == "true"
                        writeJsonArray(out, 200, engine.checkRss(id, autoAdd))
                    } else {
                        writeJson(out, 404, JSONObject().put("error", "Not found"))
                    }
                }
                path.startsWith("/api/torrents/") -> {
                    val segs = path.removePrefix("/api/torrents/").split("/")
                    val hash = segs[0]
                    when {
                        segs.size == 1 && method == "GET" -> {
                            val d = engine.detailJson(hash)
                            if (d == null) writeJson(out, 404, JSONObject().put("error", "Torrent not found"))
                            else writeJson(out, 200, d)
                        }
                        segs.size == 1 && method == "DELETE" -> {
                            val del = query["deleteFiles"] == "true"
                            if (engine.remove(hash, del)) writeJson(out, 200, JSONObject().put("ok", true))
                            else writeJson(out, 404, JSONObject().put("error", "Torrent not found"))
                        }
                        segs.size == 2 && method == "POST" && segs[1] == "pause" -> {
                            if (engine.pause(hash)) writeJson(out, 200, JSONObject().put("ok", true))
                            else writeJson(out, 404, JSONObject().put("error", "Not found"))
                        }
                        segs.size == 2 && method == "POST" && segs[1] == "resume" -> {
                            if (engine.resume(hash)) writeJson(out, 200, JSONObject().put("ok", true))
                            else writeJson(out, 404, JSONObject().put("error", "Not found"))
                        }
                        segs.size == 2 && method == "POST" && segs[1] == "recheck" -> {
                            if (engine.recheck(hash)) writeJson(out, 200, JSONObject().put("ok", true))
                            else writeJson(out, 404, JSONObject().put("error", "Not found"))
                        }
                        segs.size == 2 && method == "POST" && segs[1] == "sequential" -> {
                            val obj = JSONObject(String(body, Charsets.UTF_8).ifBlank { "{}" })
                            if (engine.setSequential(hash, obj.optBoolean("enabled", false))) {
                                writeJson(out, 200, JSONObject().put("ok", true))
                            } else writeJson(out, 404, JSONObject().put("error", "Not found"))
                        }
                        segs.size == 2 && method == "POST" && segs[1] == "trackers" -> {
                            val obj = JSONObject(String(body, Charsets.UTF_8).ifBlank { "{}" })
                            val arr = obj.optJSONArray("trackers") ?: JSONArray()
                            val list = (0 until arr.length()).mapNotNull { arr.optString(it).takeIf(String::isNotBlank) }
                            if (engine.addTrackers(hash, list)) writeJson(out, 200, JSONObject().put("ok", true))
                            else writeJson(out, 404, JSONObject().put("error", "Not found"))
                        }
                        segs.size == 4 && segs[1] == "files" && segs[3] == "priority" && method == "PUT" -> {
                            val idx = segs[2].toIntOrNull() ?: -1
                            val obj = JSONObject(String(body, Charsets.UTF_8).ifBlank { "{}" })
                            if (engine.setFilePriority(hash, idx, obj.optString("priority", "normal"))) {
                                writeJson(out, 200, JSONObject().put("ok", true))
                            } else writeJson(out, 404, JSONObject().put("error", "Not found"))
                        }
                        segs.size == 4 && segs[1] == "files" && segs[3] == "stream" && method == "GET" -> {
                            val idx = segs[2].toIntOrNull() ?: -1
                            val resolved = engine.resolveFile(hash, idx)
                            if (resolved == null) writeJson(out, 404, JSONObject().put("error", "File not available on disk yet"))
                            else serveRangeFile(out, resolved.first, resolved.second, headers["range"])
                        }
                        else -> writeJson(out, 404, JSONObject().put("error", "Not found"))
                    }
                }
                else -> writeJson(out, 404, JSONObject().put("error", "Not found"))
            }
        } catch (e: Exception) {
            writeJson(out, 400, JSONObject().put("error", e.message ?: "Bad request"))
        }
    }

    private fun serveRangeFile(out: OutputStream, file: File, mime: String, rangeHeader: String?) {
        val len = file.length()
        var start = 0L
        var end = (len - 1).coerceAtLeast(0L)
        var partial = false

        if (!rangeHeader.isNullOrBlank() && rangeHeader.startsWith("bytes=")) {
            val spec = rangeHeader.removePrefix("bytes=").substringBefore(",").trim()
            val dash = spec.indexOf('-')
            if (dash >= 0) {
                val s = spec.substring(0, dash).toLongOrNull()
                val e = spec.substring(dash + 1).toLongOrNull()
                if (s != null) start = s.coerceIn(0L, (len - 1).coerceAtLeast(0L))
                if (e != null) end = e.coerceIn(start, (len - 1).coerceAtLeast(0L))
                partial = true
            }
        }

        val count = if (len == 0L) 0L else (end - start + 1)
        val status = if (partial) "206 Partial Content" else "200 OK"
        val hdr = buildString {
            append("HTTP/1.1 $status\r\n")
            append("Content-Type: $mime\r\n")
            append("Accept-Ranges: bytes\r\n")
            append("Content-Length: $count\r\n")
            if (partial) append("Content-Range: bytes $start-$end/$len\r\n")
            append("Access-Control-Allow-Origin: *\r\n")
            append("Connection: close\r\n\r\n")
        }
        out.write(hdr.toByteArray(Charsets.US_ASCII))
        RandomAccessFile(file, "r").use { raf ->
            raf.seek(start)
            val buf = ByteArray(64 * 1024)
            var left = count
            while (left > 0) {
                val read = raf.read(buf, 0, minOf(buf.size.toLong(), left).toInt())
                if (read <= 0) break
                out.write(buf, 0, read)
                left -= read
            }
        }
        out.flush()
    }

    private fun extractMultipartFile(body: ByteArray, boundary: String): ByteArray? {
        val marker = "--$boundary".toByteArray(Charsets.US_ASCII)
        val rawStr = String(body, Charsets.ISO_8859_1)
        val fileIdx = rawStr.indexOf("name=\"file\"")
        if (fileIdx < 0) return null
        val headerEnd = rawStr.indexOf("\r\n\r\n", fileIdx)
        if (headerEnd < 0) return null
        val dataStart = headerEnd + 4
        val nextBoundary = indexOfBytes(body, marker, dataStart)
        val dataEnd = if (nextBoundary > dataStart + 2) nextBoundary - 2 else body.size
        return body.copyOfRange(dataStart, dataEnd)
    }

    private fun indexOfBytes(haystack: ByteArray, needle: ByteArray, from: Int): Int {
        outer@ for (i in from..(haystack.size - needle.size)) {
            for (j in needle.indices) {
                if (haystack[i + j] != needle[j]) continue@outer
            }
            return i
        }
        return -1
    }

    private fun writeJson(out: OutputStream, code: Int, obj: JSONObject) {
        val bytes = obj.toString().toByteArray(Charsets.UTF_8)
        writeResponse(out, code, statusText(code), "application/json", bytes)
    }

    private fun writeJsonArray(out: OutputStream, code: Int, arr: JSONArray) {
        val bytes = arr.toString().toByteArray(Charsets.UTF_8)
        writeResponse(out, code, statusText(code), "application/json", bytes)
    }

    private fun writeResponse(out: OutputStream, code: Int, text: String, contentType: String, body: ByteArray) {
        val hdr = buildString {
            append("HTTP/1.1 $code $text\r\n")
            append("Content-Type: $contentType\r\n")
            append("Content-Length: ${body.size}\r\n")
            append("Access-Control-Allow-Origin: *\r\n")
            append("Access-Control-Allow-Methods: GET, POST, PUT, PATCH, DELETE, OPTIONS\r\n")
            append("Access-Control-Allow-Headers: Content-Type, Authorization, X-API-Key\r\n")
            append("Connection: close\r\n\r\n")
        }
        out.write(hdr.toByteArray(Charsets.US_ASCII))
        if (body.isNotEmpty()) out.write(body)
        out.flush()
    }

    private fun statusText(code: Int): String = when (code) {
        200 -> "OK"
        201 -> "Created"
        204 -> "No Content"
        400 -> "Bad Request"
        404 -> "Not Found"
        else -> "Error"
    }

    private fun parseQuery(qs: String): Map<String, String> = qs.split("&").mapNotNull { kv ->
        val idx = kv.indexOf('=')
        if (idx <= 0) null
        else URLDecoder.decode(kv.substring(0, idx), "UTF-8") to URLDecoder.decode(kv.substring(idx + 1), "UTF-8")
    }.toMap()

    private fun readLine(input: BufferedInputStream): String? {
        val baos = ByteArrayOutputStream()
        while (true) {
            val b = input.read()
            if (b == -1) return if (baos.size() == 0) null else String(baos.toByteArray(), Charsets.ISO_8859_1)
            if (b == '\n'.code) break
            if (b != '\r'.code) baos.write(b)
        }
        return String(baos.toByteArray(), Charsets.ISO_8859_1)
    }

    private fun readExact(input: BufferedInputStream, len: Int): ByteArray {
        val out = ByteArray(len)
        var off = 0
        while (off < len) {
            val r = input.read(out, off, len - off)
            if (r <= 0) break
            off += r
        }
        return if (off == len) out else out.copyOf(off)
    }
}
