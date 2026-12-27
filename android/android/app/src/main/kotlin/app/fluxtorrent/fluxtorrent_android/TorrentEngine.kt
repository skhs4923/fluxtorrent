package app.fluxtorrent.fluxtorrent_android

import android.content.Context
import android.os.Environment
import android.os.StatFs
import android.webkit.MimeTypeMap
import org.json.JSONArray
import org.json.JSONObject
import org.libtorrent4j.AlertListener
import org.libtorrent4j.AnnounceEntry
import org.libtorrent4j.Priority
import org.libtorrent4j.SessionHandle
import org.libtorrent4j.SessionManager
import org.libtorrent4j.SessionParams
import org.libtorrent4j.SettingsPack
import org.libtorrent4j.Sha1Hash
import org.libtorrent4j.TorrentFlags
import org.libtorrent4j.TorrentHandle
import org.libtorrent4j.TorrentInfo
import org.libtorrent4j.TorrentStatus
import org.libtorrent4j.alerts.Alert
import org.libtorrent4j.alerts.AlertType
import org.libtorrent4j.alerts.MetadataReceivedAlert
import org.libtorrent4j.alerts.SaveResumeDataAlert
import org.libtorrent4j.swig.settings_pack
import org.xmlpull.v1.XmlPullParser
import org.xmlpull.v1.XmlPullParserFactory
import java.io.ByteArrayInputStream
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import java.util.concurrent.Future
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.TimeUnit
import java.util.regex.Pattern

class TorrentEngine(private val context: Context) {
    companion object {
        const val ENGINE_VERSION = "1.3.1-android"
        const val LOCAL_PORT = 18080
        private const val DHT_BOOTSTRAP_NODES =
            "dht.libtorrent.org:25401,router.bittorrent.com:6881,router.utorrent.com:6881,dht.transmissionbt.com:6881,dht.aelitis.com:6881"
        private val DEFAULT_PUBLIC_TRACKERS = listOf(
            "udp://tracker.opentrackr.org:1337/announce",
            "udp://open.stealth.si:80/announce",
            "udp://tracker.torrent.eu.org:451/announce"
        )
    }

    private data class CachedSearchFeed(val fetchedAtMs: Long, val items: List<JSONObject>)

    data class Meta(
        var infoHash: String,
        var magnet: String = "",
        var category: String = "General",
        var tags: MutableList<String> = mutableListOf(),
        var sequential: Boolean = false,
        var paused: Boolean = false,
        var addedAt: Long = System.currentTimeMillis() / 1000L,
        var hasTorrentFile: Boolean = false,
        var note: String = ""
    )

    data class SpeedSample(val time: Long, val dl: Double, val ul: Double)

    private val stateDir = File(context.filesDir, "fluxtorrent_state").apply { mkdirs() }
    private val torrentsDir = File(stateDir, "torrents").apply { mkdirs() }
    private val metaFile = File(stateDir, "torrents_meta.json")
    private val settingsFile = File(stateDir, "settings.json")
    private val rssFile = File(stateDir, "rss.json")

    val downloadDir: File = run {
        // Use app-specific external Downloads dir so scoped storage works cleanly on Android 10–16 without extra prompts.
        val base = context.getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS)
            ?: File(context.filesDir, "downloads")
        File(base, "FluxTorrent").apply { mkdirs() }
    }

    private val session = SessionManager()
    private val metas = ConcurrentHashMap<String, Meta>()
    private val history = ArrayDeque<SpeedSample>(60)
    private val settingsLock = Any()
    private var settings = defaultSettings()
    private var rssFeeds = JSONArray()
    private var startedAt = System.currentTimeMillis() / 1000L
    private var scheduler: ScheduledExecutorService? = null
    private val ioExec = Executors.newCachedThreadPool()
    private val searchCache = ConcurrentHashMap<String, CachedSearchFeed>()

    @Volatile
    var isStarted = false
        private set

    private fun defaultSettings(): JSONObject = JSONObject().apply {
        put("dataDir", downloadDir.absolutePath)
        put("stateDir", stateDir.absolutePath)
        put("listenPort", 42069)
        put("downloadLimitBps", 0L)
        put("uploadLimitBps", 0L)
        put("altDownloadLimitBps", 512L * 1024L)
        put("altUploadLimitBps", 128L * 1024L)
        put("altSpeedEnabled", false)
        put("dhtEnabled", true)
        put("pexEnabled", true)
        put("utpEnabled", true)
        put("tcpEnabled", true)
        put("webSeedsEnabled", true)
        put("webTorrentEnabled", false)
        put("ipv6Enabled", true)
        put("encryptionMode", "prefer")
        put("seedEnabled", true)
        put("maxActiveDownloads", 5)
        put("maxActiveUploads", 5)
        put("maxRatio", 0.0)
        put("maxSeedMinutes", 0)
        put("maxConnsPerTorrent", 80)
        put("categories", JSONArray(listOf("General", "Linux & OS", "Datasets", "Media", "Backups", "Archives")))
        put("defaultTrackers", JSONArray())
        put("rssFeeds", JSONArray())
        put("searchIndexers", JSONArray())
        put("authEnabled", false)
        put("authUsername", "admin")
        put("scheduler", JSONObject().apply {
            put("enabled", false)
            put("days", JSONArray(listOf(1, 2, 3, 4, 5)))
            put("startMin", 540)
            put("endMin", 1080)
        })
    }

    @Synchronized
    fun start() {
        if (isStarted) return
        loadSettings()
        loadRss()
        loadMetas()

        session.addListener(object : AlertListener {
            override fun types(): IntArray = intArrayOf(
                AlertType.METADATA_RECEIVED.swig(),
                AlertType.SAVE_RESUME_DATA.swig()
            )

            override fun alert(alert: Alert<*>) {
                try {
                    when (alert) {
                        is MetadataReceivedAlert -> {
                            val h = alert.handle()
                            if (h.isValid) {
                                val hash = h.infoHash().toHex().lowercase()
                                val magnet = try { h.makeMagnetUri() } catch (_: Exception) { "" }
                                metas[hash]?.let { m ->
                                    if (magnet.isNotBlank()) m.magnet = magnet
                                    saveMetas()
                                }
                            }
                        }
                        is SaveResumeDataAlert -> {
                            // Resume data hook (future extension)
                        }
                    }
                } catch (_: Exception) {
                }
            }
        })

        session.start(SessionParams(buildSettingsPack()))
        applySettingsToSession()
        restoreTorrents()

        startedAt = System.currentTimeMillis() / 1000L
        scheduler = Executors.newSingleThreadScheduledExecutor().also { exec ->
            exec.scheduleAtFixedRate({ tick() }, 1, 1, TimeUnit.SECONDS)
        }
        isStarted = true
    }

    @Synchronized
    fun stop() {
        if (!isStarted) return
        scheduler?.shutdownNow()
        scheduler = null
        saveMetas()
        try {
            session.stop()
        } catch (_: Exception) {
        }
        isStarted = false
    }

    private fun tick() {
        try {
            val dl = session.downloadRate().toDouble()
            val ul = session.uploadRate().toDouble()
            val now = System.currentTimeMillis() / 1000L
            synchronized(history) {
                history.addLast(SpeedSample(now, dl, ul))
                while (history.size > 60) history.removeFirst()
            }
        } catch (_: Exception) {
        }
    }

    fun notificationSummary(): String {
        val handles = safeHandles()
        var active = 0
        for (h in handles) {
            val st = try { h.status() } catch (_: Exception) { continue }
            if (!isPaused(h) && st.state() == TorrentStatus.State.DOWNLOADING) active++
        }
        val dl = formatRate(session.downloadRate().toDouble())
        val ul = formatRate(session.uploadRate().toDouble())
        val dht = try { session.dhtNodes() } catch (_: Exception) { 0L }
        return if (handles.isEmpty()) "Ready · DHT $dht nodes"
        else "↓ $dl · ↑ $ul · $active active · DHT $dht"
    }

    private fun buildSettingsPack(): SettingsPack {
        val s = synchronized(settingsLock) { JSONObject(settings.toString()) }
        val sp = SettingsPack()
        val alt = s.optBoolean("altSpeedEnabled", false)
        val dlCap = if (alt) s.optLong("altDownloadLimitBps", 0) else s.optLong("downloadLimitBps", 0)
        val ulCap = if (alt) s.optLong("altUploadLimitBps", 0) else s.optLong("uploadLimitBps", 0)
        sp.downloadRateLimit(dlCap.coerceAtLeast(0).toInt())
        sp.uploadRateLimit(ulCap.coerceAtLeast(0).toInt())

        // High-speed peer & tracker discovery (major speedup on magnets & LTE/5G/Wi-Fi).
        val maxPerTorrent = s.optInt("maxConnsPerTorrent", 120).coerceAtLeast(40)
        sp.connectionsLimit((maxPerTorrent * 5).coerceIn(250, 1000))
        sp.setInteger(settings_pack.int_types.connection_speed.swigValue(), 100)
        sp.setInteger(settings_pack.int_types.active_downloads.swigValue(), s.optInt("maxActiveDownloads", 10).coerceAtLeast(5))
        sp.setInteger(settings_pack.int_types.active_seeds.swigValue(), s.optInt("maxActiveUploads", 10).coerceAtLeast(5))
        sp.setInteger(settings_pack.int_types.active_limit.swigValue(), 25)
        sp.setInteger(settings_pack.int_types.unchoke_slots_limit.swigValue(), 12)
        sp.setBoolean(settings_pack.bool_types.announce_to_all_trackers.swigValue(), true)
        sp.setBoolean(settings_pack.bool_types.announce_to_all_tiers.swigValue(), true)
        sp.setBoolean(settings_pack.bool_types.allow_multiple_connections_per_ip.swigValue(), true)
        sp.setBoolean(settings_pack.bool_types.rate_limit_ip_overhead.swigValue(), false)
        sp.setBoolean(settings_pack.bool_types.strict_end_game_mode.swigValue(), true)
        sp.setBoolean(settings_pack.bool_types.no_atime_storage.swigValue(), true)

        // Larger queues, socket buffers & async I/O threads for high-bandwidth links.
        sp.setInteger(settings_pack.int_types.max_out_request_queue.swigValue(), 2000)
        sp.setInteger(settings_pack.int_types.max_allowed_in_request_queue.swigValue(), 1000)
        sp.setInteger(settings_pack.int_types.request_queue_time.swigValue(), 5)
        sp.setInteger(settings_pack.int_types.recv_socket_buffer_size.swigValue(), 1024 * 1024)
        sp.setInteger(settings_pack.int_types.send_socket_buffer_size.swigValue(), 512 * 1024)
        sp.setInteger(settings_pack.int_types.max_peer_recv_buffer_size.swigValue(), 4 * 1024 * 1024)
        sp.setInteger(settings_pack.int_types.aio_threads.swigValue(), 8)
        sp.setInteger(settings_pack.int_types.max_queued_disk_bytes.swigValue(), 4 * 1024 * 1024)

        // Prefer TCP over uTP when mixed (reduces mobile carrier UDP shaping / CGNAT stalls).
        sp.setInteger(
            settings_pack.int_types.mixed_mode_algorithm.swigValue(),
            settings_pack.bandwidth_mixed_algo_t.prefer_tcp.swigValue()
        )

        // Protocol encryption / obfuscation to reduce ISP throttling.
        val encPolicy = when (s.optString("encryptionMode", "prefer")) {
            "require" -> settings_pack.enc_policy.pe_forced.swigValue()
            "disable" -> settings_pack.enc_policy.pe_disabled.swigValue()
            else -> settings_pack.enc_policy.pe_enabled.swigValue()
        }
        sp.setInteger(settings_pack.int_types.in_enc_policy.swigValue(), encPolicy)
        sp.setInteger(settings_pack.int_types.out_enc_policy.swigValue(), encPolicy)
        sp.setBoolean(settings_pack.bool_types.prefer_rc4.swigValue(), encPolicy != settings_pack.enc_policy.pe_disabled.swigValue())

        // DHT bootstrap routers & transport toggles.
        sp.setString(settings_pack.string_types.dht_bootstrap_nodes.swigValue(), DHT_BOOTSTRAP_NODES)
        sp.setBoolean(settings_pack.bool_types.enable_dht.swigValue(), s.optBoolean("dhtEnabled", true))
        sp.setBoolean(settings_pack.bool_types.enable_lsd.swigValue(), s.optBoolean("pexEnabled", true))
        sp.setBoolean(settings_pack.bool_types.enable_upnp.swigValue(), true)
        sp.setBoolean(settings_pack.bool_types.enable_natpmp.swigValue(), true)
        val utp = s.optBoolean("utpEnabled", true)
        val tcp = s.optBoolean("tcpEnabled", true)
        sp.setBoolean(settings_pack.bool_types.enable_outgoing_utp.swigValue(), utp)
        sp.setBoolean(settings_pack.bool_types.enable_incoming_utp.swigValue(), utp)
        sp.setBoolean(settings_pack.bool_types.enable_outgoing_tcp.swigValue(), tcp)
        sp.setBoolean(settings_pack.bool_types.enable_incoming_tcp.swigValue(), tcp)
        return sp
    }

    private fun applySettingsToSession() {
        if (!session.isRunning) return
        try {
            session.applySettings(buildSettingsPack())
        } catch (_: Exception) {
        }
    }

    private fun safeHandles(): List<TorrentHandle> = try {
        val vec = session.swig().get_torrents()
        val out = mutableListOf<TorrentHandle>()
        for (i in 0 until vec.size) {
            val h = TorrentHandle(vec.get(i))
            if (h.isValid) out.add(h)
        }
        out
    } catch (_: Exception) {
        emptyList()
    }

    private fun findHandle(hash: String): TorrentHandle? {
        return try {
            val h = session.find(Sha1Hash.parseHex(hash.trim().lowercase()))
            if (h != null && h.isValid) h else null
        } catch (_: Exception) {
            null
        }
    }

    private fun isPaused(h: TorrentHandle): Boolean {
        return try {
            h.flags.and_(TorrentFlags.PAUSED).non_zero()
        } catch (_: Exception) {
            false
        }
    }

    private fun isSequential(h: TorrentHandle): Boolean {
        return try {
            h.flags.and_(TorrentFlags.SEQUENTIAL_DOWNLOAD).non_zero()
        } catch (_: Exception) {
            false
        }
    }

    fun healthJson(): JSONObject = JSONObject().apply {
        put("ok", true)
        put("name", "FluxTorrent")
        put("version", ENGINE_VERSION)
        put("mode", "standalone")
        put("authEnabled", false)
        put("dataDir", downloadDir.absolutePath)
    }

    fun stateJson(): JSONObject {
        val handles = safeHandles()
        val arr = JSONArray()
        var dlCount = 0
        var seedCount = 0
        var pausedCount = 0
        var totalPeers = 0
        var totalDl = 0L
        var totalUl = 0L
        var sumDlRate = 0.0
        var sumUlRate = 0.0

        for (h in handles) {
            val sum = summaryJson(h)
            arr.put(sum)
            totalPeers += sum.optInt("peersActive", 0)
            totalDl += sum.optLong("downloaded", 0)
            totalUl += sum.optLong("uploaded", 0)
            sumDlRate += sum.optDouble("downloadRate", 0.0)
            sumUlRate += sum.optDouble("uploadRate", 0.0)
            when (sum.optString("state")) {
                "downloading", "metadata", "checking" -> dlCount++
                "seeding" -> seedCount++
                "paused" -> pausedCount++
            }
        }

        val histArr = JSONArray()
        synchronized(history) {
            for (pt in history) {
                histArr.put(JSONObject().apply {
                    put("time", pt.time)
                    put("downloadRate", pt.dl)
                    put("uploadRate", pt.ul)
                })
            }
        }

        val (freeBytes, totalBytes) = diskStats()
        val s = synchronized(settingsLock) { settings }
        val alt = s.optBoolean("altSpeedEnabled", false)
        val effDl = if (alt) s.optLong("altDownloadLimitBps", 0) else s.optLong("downloadLimitBps", 0)
        val effUl = if (alt) s.optLong("altUploadLimitBps", 0) else s.optLong("uploadLimitBps", 0)

        val stats = JSONObject().apply {
            put("downloadRate", sumDlRate)
            put("uploadRate", sumUlRate)
            put("totalDownloaded", totalDl)
            put("totalUploaded", totalUl)
            put("activeCount", dlCount + seedCount)
            put("downloadingCount", dlCount)
            put("seedingCount", seedCount)
            put("pausedCount", pausedCount)
            put("totalCount", handles.size)
            put("totalPeers", totalPeers)
            put("altSpeedEnabled", alt)
            put("schedulerActive", false)
            put("downloadLimitBps", effDl)
            put("uploadLimitBps", effUl)
            put("dhtEnabled", s.optBoolean("dhtEnabled", true))
            put("listenPort", s.optInt("listenPort", 42069))
            put("freeDiskBytes", freeBytes)
            put("totalDiskBytes", totalBytes)
            put("uptimeSeconds", (System.currentTimeMillis() / 1000L) - startedAt)
            put("engineVersion", ENGINE_VERSION)
            put("dataDir", downloadDir.absolutePath)
        }

        return JSONObject().apply {
            put("stats", stats)
            put("history", histArr)
            put("torrents", arr)
            put("rssFeeds", rssFeeds)
        }
    }

    private fun summaryJson(h: TorrentHandle): JSONObject {
        val hash = h.infoHash().toHex().lowercase()
        val st = h.status()
        val meta = metas[hash]
        val ti = try { h.torrentFile() } catch (_: Exception) { null }
        val paused = isPaused(h) || (meta?.paused == true)
        val seq = isSequential(h) || (meta?.sequential == true)
        val hasMeta = ti != null && ti.isValid
        val total = if (hasMeta) st.totalWanted().coerceAtLeast(ti.totalSize()) else 0L
        val done = if (hasMeta) st.totalWantedDone().coerceAtLeast(st.totalDone()) else 0L
        val missing = (total - done).coerceAtLeast(0L)
        val dlRate = st.downloadPayloadRate().toDouble()
        val ulRate = st.uploadPayloadRate().toDouble()
        val eta = if (!paused && missing > 0 && dlRate > 1.0) (missing / dlRate).toLong() else -1L
        val ratio = if (done > 0) st.allTimeUpload().toDouble() / done.toDouble() else 0.0
        val errCode = st.errorCode()
        val errMsg = if (errCode != null && errCode.isError) errCode.message ?: "error" else ""

        val stateStr = when {
            errMsg.isNotEmpty() -> "error"
            paused -> "paused"
            !hasMeta || st.state() == TorrentStatus.State.DOWNLOADING_METADATA -> "metadata"
            st.state() == TorrentStatus.State.CHECKING_FILES || st.state() == TorrentStatus.State.CHECKING_RESUME_DATA -> "checking"
            st.state() == TorrentStatus.State.SEEDING -> "seeding"
            st.state() == TorrentStatus.State.FINISHED -> if (synchronized(settingsLock) { settings.optBoolean("seedEnabled", true) }) "seeding" else "complete"
            else -> "downloading"
        }

        val name = st.name()?.takeIf { it.isNotBlank() }
            ?: ti?.name()?.takeIf { it.isNotBlank() }
            ?: hash.take(12)

        val numPieces = if (hasMeta) ti.numPieces() else 0
        val completePieces = try { st.pieces()?.count() ?: st.numPieces() } catch (_: Exception) { st.numPieces() }
        val tagsArr = JSONArray()
        meta?.tags?.forEach { tagsArr.put(it) }

        return JSONObject().apply {
            put("infoHash", hash)
            put("name", name)
            put("state", stateStr)
            put("progress", (st.progress() * 100.0).coerceIn(0.0, 100.0))
            put("totalSize", total)
            put("downloaded", done)
            put("uploaded", st.allTimeUpload())
            put("missing", missing)
            put("downloadRate", dlRate)
            put("uploadRate", ulRate)
            put("eta", eta)
            put("ratio", ratio)
            put("peersActive", st.numPeers())
            put("peersTotal", st.numPeers())
            put("seeders", st.numSeeds())
            put("halfOpen", 0)
            put("numPieces", numPieces)
            put("piecesComplete", completePieces)
            put("category", meta?.category ?: "General")
            put("tags", tagsArr)
            put("sequential", seq)
            put("forceStart", false)
            put("paused", paused)
            put("hasMetadata", hasMeta)
            put("addedAt", meta?.addedAt ?: (System.currentTimeMillis() / 1000L))
            put("completedAt", 0L)
            put("queuePos", 0)
            if (errMsg.isNotEmpty()) put("error", errMsg)
        }
    }

    fun detailJson(hash: String): JSONObject? {
        val h = findHandle(hash) ?: return null
        val obj = summaryJson(h)
        val ti = try { h.torrentFile() } catch (_: Exception) { null }
        val hasMeta = ti != null && ti.isValid
        val st = h.status(TorrentHandle.QUERY_PIECES)

        obj.put("pieceLength", if (hasMeta) ti.pieceLength().toLong() else 0L)
        obj.put("savePath", h.savePath() ?: downloadDir.absolutePath)
        obj.put("magnetUri", try { h.makeMagnetUri() } catch (_: Exception) { metas[hash.lowercase()]?.magnet ?: "" })
        obj.put("isPrivate", if (hasMeta) ti.isPrivate else false)
        obj.put("wastedRead", 0L)

        // Files
        val filesArr = JSONArray()
        if (hasMeta) {
            val fs = ti.files()
            val progressArr = try { h.fileProgress(TorrentHandle.PIECE_GRANULARITY) } catch (_: Exception) { LongArray(fs.numFiles()) }
            for (i in 0 until fs.numFiles()) {
                val relPath = fs.filePath(i) ?: fs.fileName(i) ?: "file_$i"
                val len = fs.fileSize(i)
                val comp = if (i < progressArr.size) progressArr[i] else 0L
                val prio = when (try { h.filePriority(i) } catch (_: Exception) { Priority.DEFAULT }) {
                    Priority.IGNORE -> "skip"
                    Priority.TOP_PRIORITY, Priority.SIX, Priority.FIVE -> "high"
                    else -> "normal"
                }
                val mime = guessMime(relPath)
                filesArr.put(JSONObject().apply {
                    put("index", i)
                    put("path", relPath)
                    put("length", len)
                    put("completed", comp)
                    put("progress", if (len > 0) (comp.toDouble() / len.toDouble() * 100.0).coerceIn(0.0, 100.0) else 0.0)
                    put("priority", prio)
                    put("streamable", mime.startsWith("video/") || mime.startsWith("audio/") || mime.startsWith("image/") || mime == "application/pdf")
                    put("mimeType", mime)
                })
            }
        }
        obj.put("files", filesArr)

        // Peers
        val peersArr = JSONArray()
        try {
            for (p in h.peerInfo()) {
                peersArr.put(JSONObject().apply {
                    put("addr", p.ip() ?: "")
                    put("network", p.client() ?: "peer")
                    put("discovery", sourceName(p.source().toInt()))
                    put("downloadRate", p.downSpeed().toDouble())
                    put("uploadRate", p.upSpeed().toDouble())
                    put("downloaded", p.totalDownload())
                    put("uploaded", p.totalUpload())
                    put("progress", (p.progress() * 100.0).coerceIn(0.0, 100.0))
                    put("pieces", 0)
                })
            }
        } catch (_: Exception) {
        }
        obj.put("peers", peersArr)

        // Trackers
        val trArr = JSONArray()
        try {
            for (tr in h.trackers()) {
                trArr.put(JSONObject().apply {
                    put("url", tr.url() ?: "")
                    put("tier", tr.tier())
                })
            }
        } catch (_: Exception) {
        }
        obj.put("trackers", trArr)

        // Piece map (<= 240 buckets)
        val pmArr = JSONArray()
        if (hasMeta) {
            val bits = st.pieces()
            val n = ti.numPieces()
            val buckets = n.coerceAtMost(240)
            if (n > 0 && bits != null) {
                for (b in 0 until buckets) {
                    val start = b * n / buckets
                    val end = ((b + 1) * n / buckets).coerceAtLeast(start + 1).coerceAtMost(n)
                    var comp = 0
                    for (idx in start until end) {
                        if (idx < bits.size() && bits.getBit(idx)) comp++
                    }
                    pmArr.put(when {
                        comp == (end - start) -> 2
                        comp > 0 -> 1
                        else -> 0
                    })
                }
            }
        }
        obj.put("pieceMap", pmArr)
        return obj
    }

    fun addFromJson(body: JSONObject): JSONObject {
        val magnet = body.optString("magnet", "").trim()
        val url = body.optString("url", "").trim()
        val category = body.optString("category", "General").ifBlank { "General" }
        val sequential = body.optBoolean("sequential", false)
        val start = body.optBoolean("start", true)
        val tags = mutableListOf<String>()
        body.optJSONArray("tags")?.let { arr ->
            for (i in 0 until arr.length()) {
                arr.optString(i).trim().takeIf { it.isNotEmpty() }?.let { tags.add(it) }
            }
        }

        if (url.isNotEmpty()) {
            try {
                val raw = httpGetLimited(url, 20 * 1024 * 1024)
                if (raw.isEmpty() || raw[0] != 'd'.code.toByte()) {
                    throw IllegalStateException("URL did not return a valid .torrent file")
                }
                return addTorrentBytes(raw, category, tags, sequential, start)
            } catch (e: Exception) {
                if (magnet.isEmpty()) throw e
            }
        }

        if (magnet.isNotEmpty()) {
            val mag = if (!magnet.lowercase().contains("&tr=") && !magnet.lowercase().contains("?tr=")) {
                magnet + DEFAULT_PUBLIC_TRACKERS.joinToString("") { "&tr=${URLEncoder.encode(it, "UTF-8")}" }
            } else magnet
            require(mag.lowercase().startsWith("magnet:?")) { "Invalid magnet URI" }
            var flags = TorrentFlags.AUTO_MANAGED
            if (sequential) flags = flags.or_(TorrentFlags.SEQUENTIAL_DOWNLOAD)
            if (!start) flags = flags.or_(TorrentFlags.PAUSED)
            session.download(mag, downloadDir, flags)
            val hash = extractBtih(mag)
            if (hash.isNotEmpty()) {
                val meta = Meta(infoHash = hash, magnet = mag, category = category, tags = tags, sequential = sequential, paused = !start)
                metas[hash] = meta
                saveMetas()
            }
            return JSONObject().put("ok", true).put("infoHash", hash)
        }

        throw IllegalArgumentException("Provide a magnet URI or .torrent URL")
    }

    fun addTorrentBytes(
        raw: ByteArray,
        category: String = "General",
        tags: MutableList<String> = mutableListOf(),
        sequential: Boolean = false,
        start: Boolean = true
    ): JSONObject {
        val ti = TorrentInfo.bdecode(raw)
        val hash = ti.infoHash().toHex().lowercase()
        File(torrentsDir, "$hash.torrent").writeBytes(raw)
        var flags = TorrentFlags.AUTO_MANAGED
        if (sequential) flags = flags.or_(TorrentFlags.SEQUENTIAL_DOWNLOAD)
        if (!start) flags = flags.or_(TorrentFlags.PAUSED)
        session.download(ti, downloadDir, null, null, emptyList(), flags)
        metas[hash] = Meta(
            infoHash = hash,
            category = category.ifBlank { "General" },
            tags = tags,
            sequential = sequential,
            paused = !start,
            hasTorrentFile = true
        )
        saveMetas()
        return JSONObject().put("ok", true).put("infoHash", hash).put("name", ti.name() ?: hash)
    }

    fun pause(hash: String): Boolean {
        val h = findHandle(hash) ?: return false
        h.unsetFlags(TorrentFlags.AUTO_MANAGED)
        h.pause()
        metas[hash.lowercase()]?.let { it.paused = true; saveMetas() }
        return true
    }

    fun resume(hash: String): Boolean {
        val h = findHandle(hash) ?: return false
        h.setFlags(TorrentFlags.AUTO_MANAGED)
        h.resume()
        metas[hash.lowercase()]?.let { it.paused = false; saveMetas() }
        return true
    }

    fun pauseAll() {
        for (h in safeHandles()) {
            h.unsetFlags(TorrentFlags.AUTO_MANAGED)
            h.pause()
            metas[h.infoHash().toHex().lowercase()]?.paused = true
        }
        saveMetas()
    }

    fun resumeAll() {
        for (h in safeHandles()) {
            h.setFlags(TorrentFlags.AUTO_MANAGED)
            h.resume()
            metas[h.infoHash().toHex().lowercase()]?.paused = false
        }
        saveMetas()
    }

    fun recheck(hash: String): Boolean {
        val h = findHandle(hash) ?: return false
        h.forceRecheck()
        return true
    }

    fun setSequential(hash: String, enabled: Boolean): Boolean {
        val h = findHandle(hash) ?: return false
        if (enabled) h.setFlags(TorrentFlags.SEQUENTIAL_DOWNLOAD)
        else h.unsetFlags(TorrentFlags.SEQUENTIAL_DOWNLOAD)
        metas[hash.lowercase()]?.let { it.sequential = enabled; saveMetas() }
        return true
    }

    fun setFilePriority(hash: String, index: Int, priority: String): Boolean {
        val h = findHandle(hash) ?: return false
        val p = when (priority.lowercase()) {
            "skip", "none" -> Priority.IGNORE
            "high" -> Priority.TOP_PRIORITY
            else -> Priority.DEFAULT
        }
        h.filePriority(index, p)
        return true
    }

    fun addTrackers(hash: String, trackers: List<String>): Boolean {
        val h = findHandle(hash) ?: return false
        for (tr in trackers) {
            val clean = tr.trim()
            if (clean.isNotEmpty()) h.addTracker(AnnounceEntry(clean))
        }
        h.forceReannounce(0, -1, TorrentHandle.IGNORE_MIN_INTERVAL)
        return true
    }

    fun remove(hash: String, deleteFiles: Boolean): Boolean {
        val h = findHandle(hash) ?: return false
        if (deleteFiles) session.remove(h, SessionHandle.DELETE_FILES)
        else session.remove(h)
        val key = hash.lowercase()
        metas.remove(key)
        File(torrentsDir, "$key.torrent").delete()
        saveMetas()
        return true
    }

    fun resolveFile(hash: String, index: Int): Pair<File, String>? {
        val h = findHandle(hash) ?: return null
        val ti = try { h.torrentFile() } catch (_: Exception) { null } ?: return null
        val fs = ti.files()
        if (index < 0 || index >= fs.numFiles()) return null
        val rel = fs.filePath(index) ?: return null
        val f = File(h.savePath() ?: downloadDir.absolutePath, rel)
        return if (f.exists() && f.isFile) Pair(f, guessMime(rel)) else null
    }

    fun getSettingsJson(): JSONObject = synchronized(settingsLock) { JSONObject(settings.toString()) }

    fun updateSettings(incoming: JSONObject): JSONObject {
        synchronized(settingsLock) {
            val it = incoming.keys()
            while (it.hasNext()) {
                val k = it.next()
                if (k == "dataDir" || k == "stateDir") continue
                settings.put(k, incoming.get(k))
            }
            settingsFile.writeText(settings.toString(2))
        }
        applySettingsToSession()
        return getSettingsJson()
    }

    fun setAltSpeed(enabled: Boolean) {
        synchronized(settingsLock) {
            settings.put("altSpeedEnabled", enabled)
            settingsFile.writeText(settings.toString(2))
        }
        applySettingsToSession()
    }

    fun listRss(): JSONArray = JSONArray(rssFeeds.toString())

    fun upsertRss(feed: JSONObject): JSONObject {
        val url = feed.optString("url").trim()
        require(url.isNotEmpty()) { "RSS URL is required" }
        val id = feed.optString("id").ifBlank { "rss-${System.currentTimeMillis()}" }
        feed.put("id", id)
        if (!feed.has("intervalMin")) feed.put("intervalMin", 15)
        if (!feed.has("category")) feed.put("category", "General")
        val next = JSONArray()
        var replaced = false
        for (i in 0 until rssFeeds.length()) {
            val cur = rssFeeds.getJSONObject(i)
            if (cur.optString("id") == id) {
                next.put(feed)
                replaced = true
            } else {
                next.put(cur)
            }
        }
        if (!replaced) next.put(feed)
        rssFeeds = next
        saveRss()
        return feed
    }

    fun deleteRss(id: String) {
        val next = JSONArray()
        for (i in 0 until rssFeeds.length()) {
            val cur = rssFeeds.getJSONObject(i)
            if (cur.optString("id") != id) next.put(cur)
        }
        rssFeeds = next
        saveRss()
    }

    fun checkRss(id: String, autoAdd: Boolean): JSONArray {
        var target: JSONObject? = null
        for (i in 0 until rssFeeds.length()) {
            val cur = rssFeeds.getJSONObject(i)
            if (cur.optString("id") == id) {
                target = cur
                break
            }
        }
        val feed = target ?: throw NoSuchElementException("RSS feed not found")
        val url = feed.optString("url")
        val inc = feed.optString("includeRegex", "").trim()
        val exc = feed.optString("excludeRegex", "").trim()
        val category = feed.optString("category", "General")

        val conn = URL(url).openConnection() as HttpURLConnection
        conn.connectTimeout = 15000
        conn.readTimeout = 20000
        conn.setRequestProperty("User-Agent", "FluxTorrent/$ENGINE_VERSION")
        val xmlBytes = conn.inputStream.use { it.readBytes() }
        val items = parseRssItems(xmlBytes)

        val out = JSONArray()
        val incPat = if (inc.isNotEmpty()) Pattern.compile(inc, Pattern.CASE_INSENSITIVE) else null
        val excPat = if (exc.isNotEmpty()) Pattern.compile(exc, Pattern.CASE_INSENSITIVE) else null
        for (item in items) {
            val title = item.optString("title")
            val link = item.optString("link")
            val matched = (incPat == null || incPat.matcher(title).find()) &&
                (excPat == null || !excPat.matcher(title).find())
            item.put("matched", matched)
            item.put("alreadySeen", false)
            if (autoAdd && matched && link.isNotEmpty()) {
                ioExec.execute {
                    try {
                        val req = JSONObject().put("category", category).put("start", true)
                        if (link.lowercase().startsWith("magnet:")) req.put("magnet", link)
                        else req.put("url", link)
                        addFromJson(req)
                    } catch (_: Exception) {
                    }
                }
            }
            out.put(item)
        }
        feed.put("lastCheck", System.currentTimeMillis() / 1000L)
        feed.remove("lastError")
        saveRss()
        return out
    }

    private fun parseRssItems(bytes: ByteArray): List<JSONObject> {
        val list = mutableListOf<JSONObject>()
        val factory = XmlPullParserFactory.newInstance()
        val parser = factory.newPullParser()
        parser.setInput(ByteArrayInputStream(bytes), "UTF-8")
        var inItem = false
        var title = ""
        var link = ""
        var guid = ""
        var event = parser.eventType
        while (event != XmlPullParser.END_DOCUMENT) {
            val tag = parser.name?.lowercase() ?: ""
            when (event) {
                XmlPullParser.START_TAG -> {
                    if (tag == "item" || tag == "entry") {
                        inItem = true; title = ""; link = ""; guid = ""
                    } else if (inItem && tag == "title") {
                        title = safeNextText(parser)
                    } else if (inItem && tag == "link") {
                        val href = parser.getAttributeValue(null, "href")
                        link = if (!href.isNullOrBlank()) href else safeNextText(parser)
                    } else if (inItem && tag == "enclosure") {
                        val encUrl = parser.getAttributeValue(null, "url")
                        if (!encUrl.isNullOrBlank()) link = encUrl
                    } else if (inItem && (tag == "guid" || tag == "id")) {
                        guid = safeNextText(parser)
                    }
                }
                XmlPullParser.END_TAG -> {
                    if ((tag == "item" || tag == "entry") && inItem) {
                        inItem = false
                        if (link.isNotBlank()) {
                            list.add(JSONObject().apply {
                                put("title", title.trim())
                                put("link", link.trim())
                                put("guid", guid.ifBlank { link }.trim())
                                put("size", 0L)
                                put("pubDate", "")
                            })
                        }
                    }
                }
            }
            event = parser.next()
        }
        return list
    }

    private fun safeNextText(p: XmlPullParser): String = try { p.nextText() ?: "" } catch (_: Exception) { "" }

    private fun buildMagnetUri(hash: String, title: String): String {
        val h = hash.trim().lowercase()
        if (h.length != 40) return ""
        val sb = StringBuilder("magnet:?xt=urn:btih:").append(h)
        if (title.isNotBlank()) {
            sb.append("&dn=").append(URLEncoder.encode(title.trim(), "UTF-8"))
        }
        for (tr in DEFAULT_PUBLIC_TRACKERS) {
            sb.append("&tr=").append(URLEncoder.encode(tr, "UTF-8"))
        }
        return sb.toString()
    }

    fun searchTorrents(query: String, source: String, category: String, limit: Int, page: Int = 1): JSONArray {
        val q = query.trim()
        val src = source.trim().lowercase().ifEmpty { "all" }
        val cat = category.trim().lowercase().ifEmpty { "all" }
        val lim = if (limit <= 0 || limit > 100) 50 else limit
        val pg = if (page <= 0) 1 else page

        val futures = mutableListOf<Pair<Int, Future<List<JSONObject>>>>()
        if (src == "all" || src == "archive") {
            futures.add(1 to ioExec.submit<List<JSONObject>> {
                try { searchInternetArchive(q, cat, lim, pg) } catch (_: Exception) { emptyList() }
            })
        }
        if (src == "all" || src == "academic") {
            futures.add(2 to ioExec.submit<List<JSONObject>> {
                try { searchAcademicTorrents(q, cat, pg) } catch (_: Exception) { emptyList() }
            })
        }
        if (src == "all" || src == "linuxtracker") {
            futures.add(3 to ioExec.submit<List<JSONObject>> {
                try { searchLinuxTracker(q, cat, pg) } catch (_: Exception) { emptyList() }
            })
        }
        if (src == "all" || src == "custom") {
            val indexers = synchronized(settingsLock) {
                settings.optJSONArray("searchIndexers")?.let { JSONArray(it.toString()) } ?: JSONArray()
            }
            for (i in 0 until indexers.length()) {
                val ix = indexers.optJSONObject(i) ?: continue
                if (!ix.optBoolean("enabled", true)) continue
                val ixUrl = ix.optString("url", "").trim()
                if (ixUrl.isEmpty()) continue
                futures.add((10 + i) to ioExec.submit<List<JSONObject>> {
                    try { searchCustomIndexer(ix, q, lim) } catch (_: Exception) { emptyList() }
                })
            }
        }

        val buckets = mutableListOf<Pair<Int, List<JSONObject>>>()
        for ((ord, f) in futures) {
            try {
                val items = f.get(15, TimeUnit.SECONDS)
                if (items.isNotEmpty()) buckets.add(ord to items)
            } catch (_: Exception) {
            }
        }
        buckets.sortBy { it.first }

        // Round-robin interleave so no single source buries the others when source=all.
        val seen = HashSet<String>()
        val out = JSONArray()
        val maxLen = buckets.maxOfOrNull { it.second.size } ?: 0
        outer@ for (round in 0 until maxLen) {
            for ((_, items) in buckets) {
                if (round >= items.size) continue
                val item = items[round]
                val tUrl = item.optString("torrentUrl", "")
                val mag = item.optString("magnetUri", "")
                if (tUrl.isEmpty() && mag.isEmpty()) continue
                val key = item.optString("infoHash", "").ifEmpty { tUrl.ifEmpty { mag } }.lowercase()
                if (!seen.add(key)) continue
                out.put(item)
                if (out.length() >= lim) break@outer
            }
        }
        return out
    }

    private fun searchInternetArchive(query: String, category: String, limit: Int, page: Int): List<JSONObject> {
        val rows = minOf(limit, 40)
        // Exclude access-restricted-item:true so Archive.org does not return HTTP 401 on download.
        val clauses = mutableListOf(
            "format:\"Archive BitTorrent\"",
            "NOT mediatype:collection",
            "NOT access-restricted-item:true"
        )
        if (query.isNotEmpty()) {
            val safe = query.replace("\"", " ")
            clauses.add("(title:($safe) OR identifier:($safe) OR subject:($safe))")
        }
        when (category) {
            "software", "iso", "linux" -> clauses.add("mediatype:software")
            "movies", "video" -> clauses.add("mediatype:movies")
            "audio", "music" -> clauses.add("mediatype:audio")
            "books", "texts" -> clauses.add("mediatype:texts")
            "datasets", "courses" -> clauses.add("mediatype:data")
        }
        val qEnc = URLEncoder.encode(clauses.joinToString(" AND "), "UTF-8")
        val apiUrl = "https://archive.org/advancedsearch.php?q=$qEnc" +
            "&fl%5B%5D=identifier&fl%5B%5D=title&fl%5B%5D=item_size&fl%5B%5D=mediatype&fl%5B%5D=downloads&fl%5B%5D=btih&fl%5B%5D=date" +
            "&sort%5B%5D=downloads+desc&rows=$rows&page=$page&output=json"
        val body = httpGetLimited(apiUrl, 4 * 1024 * 1024)
        val root = JSONObject(String(body, Charsets.UTF_8))
        val docs = root.optJSONObject("response")?.optJSONArray("docs") ?: return emptyList()

        val out = mutableListOf<JSONObject>()
        for (i in 0 until docs.length()) {
            val d = docs.optJSONObject(i) ?: continue
            val id = d.optString("identifier", "").trim()
            if (id.isEmpty()) continue
            val title = d.optString("title", "").trim().ifEmpty { id }
            val esc = URLEncoder.encode(id, "UTF-8").replace("+", "%20")
            val hash = d.optString("btih", "").trim().lowercase().let { if (it.length == 40) it else "" }
            val mag = buildMagnetUri(hash, title)
            out.add(JSONObject().apply {
                put("title", title)
                put("source", "Internet Archive")
                put("category", d.optString("mediatype", ""))
                put("size", d.optLong("item_size", 0L))
                put("downloads", d.optLong("downloads", 0L))
                put("seeders", 0)
                if (hash.isNotEmpty()) put("infoHash", hash)
                put("torrentUrl", "https://archive.org/download/$esc/${esc}_archive.torrent")
                if (mag.isNotEmpty()) put("magnetUri", mag)
                put("detailsUrl", "https://archive.org/details/$esc")
                put("date", d.optString("date", ""))
            })
        }
        return out
    }

    private fun searchAcademicTorrents(query: String, category: String, page: Int): List<JSONObject> {
        val items = cachedSearchFeed("academic", 30L * 60L * 1000L) {
            val data = httpGetLimited("https://academictorrents.com/database.xml", 12 * 1024 * 1024)
            parseAcademicXml(data)
        }
        return filterSearchItemsPage(items, query, category, 25, page)
    }

    private fun parseAcademicXml(bytes: ByteArray): List<JSONObject> {
        val out = mutableListOf<JSONObject>()
        val factory = XmlPullParserFactory.newInstance()
        val parser = factory.newPullParser()
        parser.setInput(ByteArrayInputStream(bytes), "UTF-8")
        var inItem = false
        var title = ""
        var category = ""
        var infoHash = ""
        var link = ""
        var size = 0L
        var pubDate = ""
        var event = parser.eventType
        while (event != XmlPullParser.END_DOCUMENT) {
            val tag = parser.name?.lowercase() ?: ""
            when (event) {
                XmlPullParser.START_TAG -> {
                    if (tag == "item") {
                        inItem = true
                        title = ""; category = ""; infoHash = ""; link = ""; size = 0L; pubDate = ""
                    } else if (inItem) {
                        when (tag) {
                            "title" -> title = safeNextText(parser).trim()
                            "category" -> category = safeNextText(parser).trim()
                            "infohash" -> infoHash = safeNextText(parser).trim().lowercase()
                            "link" -> link = safeNextText(parser).trim()
                            "size" -> size = safeNextText(parser).trim().toLongOrNull() ?: 0L
                            "pubdate" -> pubDate = safeNextText(parser).trim()
                        }
                    }
                }
                XmlPullParser.END_TAG -> {
                    if (tag == "item" && inItem) {
                        inItem = false
                        if (infoHash.length == 40 && title.isNotEmpty()) {
                            out.add(JSONObject().apply {
                                put("title", title)
                                put("source", "Academic Torrents")
                                put("category", category)
                                put("size", size)
                                put("downloads", 0L)
                                put("seeders", 0)
                                put("infoHash", infoHash)
                                put("torrentUrl", "https://academictorrents.com/download/$infoHash.torrent")
                                put("magnetUri", buildMagnetUri(infoHash, title))
                                put("detailsUrl", link)
                                put("date", pubDate)
                            })
                        }
                    }
                }
            }
            event = parser.next()
        }
        return out
    }

    private fun searchLinuxTracker(query: String, category: String, page: Int): List<JSONObject> {
        if (category != "all" && category != "software" && category != "iso" && category != "linux") {
            return emptyList()
        }
        val params = mutableListOf<String>()
        if (query.isNotEmpty()) params.add("q=${URLEncoder.encode(query, "UTF-8")}")
        if (page > 1) params.add("page=$page")
        val target = "https://linuxtracker.org/torrents/" + if (params.isNotEmpty()) "?${params.joinToString("&")}" else ""
        val html = String(httpGetLimited(target, 4 * 1024 * 1024), Charsets.UTF_8)

        val rowRegex = Regex("<tr[^>]*>(.*?)</tr>", setOf(RegexOption.IGNORE_CASE, RegexOption.DOT_MATCHES_ALL))
        val linkRegex = Regex("<a[^>]*class=\"torrent-name\"[^>]*href=\"/torrents/([a-fA-F0-9]{40})/\"[^>]*>(.*?)</a>", setOf(RegexOption.IGNORE_CASE, RegexOption.DOT_MATCHES_ALL))
        val catRegex = Regex("<span[^>]*class=\"category-badge\"[^>]*>(.*?)</span>", setOf(RegexOption.IGNORE_CASE, RegexOption.DOT_MATCHES_ALL))
        val strongRegex = Regex("<strong>\\s*(\\d+)\\s*</strong>", RegexOption.IGNORE_CASE)
        val tagRegex = Regex("<[^>]+>")

        val out = mutableListOf<JSONObject>()
        for (row in rowRegex.findAll(html)) {
            val cell = row.groupValues[1]
            val lm = linkRegex.find(cell) ?: continue
            val hash = lm.groupValues[1].lowercase()
            val title = unescapeHtml(lm.groupValues[2].replace(tagRegex, "")).trim()
            if (title.isEmpty()) continue
            val cat = catRegex.find(cell)?.groupValues?.get(1)?.replace(tagRegex, "")?.let { unescapeHtml(it).trim() }?.ifEmpty { "Linux ISO" } ?: "Linux ISO"
            val size = parseHumanSize(cell)
            val nums = strongRegex.findAll(cell).mapNotNull { it.groupValues[1].toIntOrNull() }.toList()
            val seeders = if (nums.isNotEmpty()) nums[0] else 0
            val downloads = if (nums.size >= 3) nums[2].toLong() else 0L
            out.add(JSONObject().apply {
                put("title", title)
                put("source", "LinuxTracker")
                put("category", cat)
                put("size", size)
                put("seeders", seeders)
                put("downloads", downloads)
                put("infoHash", hash)
                put("torrentUrl", "https://linuxtracker.org/torrents/$hash/download/")
                put("magnetUri", buildMagnetUri(hash, title))
                put("detailsUrl", "https://linuxtracker.org/torrents/$hash/")
            })
            if (out.size >= 25) break
        }
        return out
    }

    private fun searchCustomIndexer(ix: JSONObject, query: String, limit: Int): List<JSONObject> {
        val baseUrl = ix.optString("url", "").trim()
        if (baseUrl.isEmpty()) return emptyList()
        val type = ix.optString("type", "torznab").lowercase()
        val apiKey = ix.optString("apiKey", "").trim()
        val srcName = ix.optString("name", "").trim().ifEmpty { "Custom Indexer" }
        val reqUrl = if (type == "torznab") {
            val sep = if (baseUrl.contains("?")) "&" else "?"
            val sb = StringBuilder(baseUrl).append(sep).append("t=search&q=").append(URLEncoder.encode(query, "UTF-8"))
            if (apiKey.isNotEmpty()) sb.append("&apikey=").append(URLEncoder.encode(apiKey, "UTF-8"))
            sb.toString()
        } else baseUrl

        val bytes = httpGetLimited(reqUrl, 8 * 1024 * 1024)
        val out = mutableListOf<JSONObject>()
        val factory = XmlPullParserFactory.newInstance().apply { isNamespaceAware = true }
        val parser = factory.newPullParser()
        parser.setInput(ByteArrayInputStream(bytes), "UTF-8")

        var inItem = false
        var title = ""
        var link = ""
        var guid = ""
        var comments = ""
        var category = ""
        var pubDate = ""
        var size = 0L
        var seeders = 0
        var enclosureUrl = ""
        var magnet = ""
        var infoHash = ""

        var event = parser.eventType
        while (event != XmlPullParser.END_DOCUMENT) {
            val tag = parser.name?.lowercase() ?: ""
            when (event) {
                XmlPullParser.START_TAG -> {
                    if (tag == "item") {
                        inItem = true
                        title = ""; link = ""; guid = ""; comments = ""; category = ""; pubDate = ""
                        size = 0L; seeders = 0; enclosureUrl = ""; magnet = ""; infoHash = ""
                    } else if (inItem) {
                        when (tag) {
                            "title" -> title = safeNextText(parser).trim()
                            "link" -> link = safeNextText(parser).trim()
                            "guid" -> guid = safeNextText(parser).trim()
                            "comments" -> comments = safeNextText(parser).trim()
                            "category" -> category = safeNextText(parser).trim()
                            "pubdate" -> pubDate = safeNextText(parser).trim()
                            "size" -> size = safeNextText(parser).trim().toLongOrNull() ?: size
                            "enclosure" -> {
                                enclosureUrl = parser.getAttributeValue(null, "url")?.trim() ?: enclosureUrl
                                if (size == 0L) size = parser.getAttributeValue(null, "length")?.trim()?.toLongOrNull() ?: 0L
                            }
                            "attr" -> {
                                val name = parser.getAttributeValue(null, "name")?.lowercase() ?: ""
                                val value = parser.getAttributeValue(null, "value")?.trim() ?: ""
                                when (name) {
                                    "magneturl" -> if (magnet.isEmpty()) magnet = value
                                    "infohash" -> if (value.length == 40) infoHash = value.lowercase()
                                    "seeders" -> seeders = value.toIntOrNull() ?: seeders
                                    "size" -> if (size == 0L) size = value.toLongOrNull() ?: 0L
                                }
                            }
                        }
                    }
                }
                XmlPullParser.END_TAG -> {
                    if (tag == "item" && inItem) {
                        inItem = false
                        var tUrl = enclosureUrl.ifEmpty { link }
                        if (tUrl.lowercase().startsWith("magnet:")) {
                            if (magnet.isEmpty()) magnet = tUrl
                            tUrl = ""
                        }
                        if (infoHash.isEmpty() && guid.length == 40) infoHash = guid.lowercase()
                        if (magnet.isEmpty() && infoHash.isNotEmpty()) magnet = buildMagnetUri(infoHash, title)
                        if (title.isNotEmpty() && (tUrl.isNotEmpty() || magnet.isNotEmpty())) {
                            out.add(JSONObject().apply {
                                put("title", title)
                                put("source", srcName)
                                put("category", category)
                                put("size", size)
                                put("downloads", 0L)
                                put("seeders", seeders)
                                if (infoHash.isNotEmpty()) put("infoHash", infoHash)
                                if (tUrl.isNotEmpty()) put("torrentUrl", tUrl)
                                if (magnet.isNotEmpty()) put("magnetUri", magnet)
                                put("detailsUrl", comments)
                                put("date", pubDate)
                            })
                        }
                    }
                }
            }
            event = parser.next()
        }
        return if (type == "rss") filterSearchItemsPage(out, query, "all", limit, 1) else out.take(limit)
    }

    private fun unescapeHtml(s: String): String = s
        .replace("&amp;", "&")
        .replace("&lt;", "<")
        .replace("&gt;", ">")
        .replace("&quot;", "\"")
        .replace("&#39;", "'")
        .replace("&nbsp;", " ")

    private fun parseHumanSize(s: String): Long {
        val m = Regex("(\\d+(?:\\.\\d+)?)\\s*(B|KB|KiB|MB|MiB|GB|GiB|TB|TiB)", RegexOption.IGNORE_CASE).find(s) ?: return 0L
        val v = m.groupValues[1].toDoubleOrNull() ?: return 0L
        return when (m.groupValues[2].uppercase()) {
            "TB", "TIB" -> (v * 1024 * 1024 * 1024 * 1024).toLong()
            "GB", "GIB" -> (v * 1024 * 1024 * 1024).toLong()
            "MB", "MIB" -> (v * 1024 * 1024).toLong()
            "KB", "KIB" -> (v * 1024).toLong()
            else -> v.toLong()
        }
    }

    private fun cachedSearchFeed(key: String, ttlMs: Long, fetch: () -> List<JSONObject>): List<JSONObject> {
        val now = System.currentTimeMillis()
        val cached = searchCache[key]
        if (cached != null && (now - cached.fetchedAtMs) < ttlMs && cached.items.isNotEmpty()) {
            return cached.items
        }
        val fresh = fetch()
        if (fresh.isNotEmpty()) {
            searchCache[key] = CachedSearchFeed(now, fresh)
        }
        return fresh
    }

    private fun filterSearchItemsPage(items: List<JSONObject>, query: String, category: String, pageSize: Int, page: Int): List<JSONObject> {
        val terms = query.lowercase().split(Regex("\\s+")).filter { it.isNotEmpty() }
        val matches = mutableListOf<JSONObject>()
        for (item in items) {
            val hay = (item.optString("title", "") + " " + item.optString("category", "")).lowercase()
            if (!terms.all { hay.contains(it) }) continue
            if (category == "datasets" || category == "courses") {
                val cLow = item.optString("category", "").lowercase()
                if (!cLow.contains("data") && !cLow.contains("course") && !cLow.contains("paper")) continue
            }
            matches.add(item)
        }
        val start = (page - 1) * pageSize
        if (start >= matches.size) return emptyList()
        val end = minOf(start + pageSize, matches.size)
        return matches.subList(start, end)
    }

    private fun httpGetLimited(urlStr: String, maxBytes: Int): ByteArray {
        var current = urlStr
        for (hop in 0 until 6) {
            val conn = URL(current).openConnection() as HttpURLConnection
            conn.instanceFollowRedirects = false
            conn.connectTimeout = 12000
            conn.readTimeout = 18000
            conn.setRequestProperty("User-Agent", "FluxTorrent/$ENGINE_VERSION")
            try {
                val code = conn.responseCode
                if (code in listOf(301, 302, 303, 307, 308)) {
                    val loc = conn.getHeaderField("Location")
                        ?: throw IllegalStateException("Redirect missing Location from $current")
                    current = URL(URL(current), loc).toString()
                    continue
                }
                if (code >= 400) {
                    throw IllegalStateException("HTTP $code from $current")
                }
                return conn.inputStream.use { input ->
                    val buf = ByteArray(16 * 1024)
                    val baos = java.io.ByteArrayOutputStream()
                    var total = 0
                    while (total < maxBytes) {
                        val toRead = minOf(buf.size, maxBytes - total)
                        val n = input.read(buf, 0, toRead)
                        if (n <= 0) break
                        baos.write(buf, 0, n)
                        total += n
                    }
                    baos.toByteArray()
                }
            } finally {
                conn.disconnect()
            }
        }
        throw IllegalStateException("Too many redirects fetching $urlStr")
    }

    private fun restoreTorrents() {
        for ((hash, meta) in metas) {
            try {
                var flags = TorrentFlags.AUTO_MANAGED
                if (meta.sequential) flags = flags.or_(TorrentFlags.SEQUENTIAL_DOWNLOAD)
                if (meta.paused) flags = flags.or_(TorrentFlags.PAUSED)
                val tf = File(torrentsDir, "$hash.torrent")
                if (tf.exists() && tf.length() > 0) {
                    session.download(TorrentInfo(tf), downloadDir, null, null, emptyList(), flags)
                } else if (meta.magnet.isNotBlank()) {
                    session.download(meta.magnet, downloadDir, flags)
                }
            } catch (_: Exception) {
            }
        }
    }

    private fun loadMetas() {
        if (!metaFile.exists()) return
        try {
            val arr = JSONArray(metaFile.readText())
            for (i in 0 until arr.length()) {
                val o = arr.getJSONObject(i)
                val hash = o.optString("infoHash").lowercase()
                if (hash.isBlank()) continue
                val tags = mutableListOf<String>()
                o.optJSONArray("tags")?.let { ta ->
                    for (j in 0 until ta.length()) tags.add(ta.optString(j))
                }
                metas[hash] = Meta(
                    infoHash = hash,
                    magnet = o.optString("magnet", ""),
                    category = o.optString("category", "General"),
                    tags = tags,
                    sequential = o.optBoolean("sequential", false),
                    paused = o.optBoolean("paused", false),
                    addedAt = o.optLong("addedAt", System.currentTimeMillis() / 1000L),
                    hasTorrentFile = o.optBoolean("hasTorrentFile", false),
                    note = o.optString("note", "")
                )
            }
        } catch (_: Exception) {
        }
    }

    private fun saveMetas() {
        try {
            val arr = JSONArray()
            for (m in metas.values) {
                arr.put(JSONObject().apply {
                    put("infoHash", m.infoHash)
                    put("magnet", m.magnet)
                    put("category", m.category)
                    put("tags", JSONArray(m.tags))
                    put("sequential", m.sequential)
                    put("paused", m.paused)
                    put("addedAt", m.addedAt)
                    put("hasTorrentFile", m.hasTorrentFile)
                    put("note", m.note)
                })
            }
            metaFile.writeText(arr.toString(2))
        } catch (_: Exception) {
        }
    }

    private fun loadSettings() {
        if (!settingsFile.exists()) return
        try {
            val saved = JSONObject(settingsFile.readText())
            val it = saved.keys()
            while (it.hasNext()) {
                val k = it.next()
                settings.put(k, saved.get(k))
            }
            settings.put("dataDir", downloadDir.absolutePath)
            settings.put("stateDir", stateDir.absolutePath)
        } catch (_: Exception) {
        }
    }

    private fun loadRss() {
        if (!rssFile.exists()) return
        try {
            rssFeeds = JSONArray(rssFile.readText())
        } catch (_: Exception) {
        }
    }

    private fun saveRss() {
        try {
            rssFile.writeText(rssFeeds.toString(2))
        } catch (_: Exception) {
        }
    }

    private fun diskStats(): Pair<Long, Long> = try {
        val sf = StatFs(downloadDir.absolutePath)
        Pair(sf.availableBytes, sf.totalBytes)
    } catch (_: Exception) {
        Pair(0L, 0L)
    }

    private fun guessMime(path: String): String {
        val ext = path.substringAfterLast('.', "").lowercase()
        return MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext) ?: "application/octet-stream"
    }

    private fun sourceName(bits: Int): String = when {
        bits and 1 != 0 -> "tracker"
        bits and 2 != 0 -> "dht"
        bits and 4 != 0 -> "pex"
        bits and 8 != 0 -> "lsd"
        else -> "peer"
    }

    private fun extractBtih(magnet: String): String {
        val m = Pattern.compile("btih:([a-fA-F0-9]{40})", Pattern.CASE_INSENSITIVE).matcher(magnet)
        return if (m.find()) m.group(1)?.lowercase() ?: "" else ""
    }

    private fun formatRate(bps: Double): String = when {
        bps >= 1024 * 1024 -> String.format("%.1f MB/s", bps / (1024 * 1024))
        bps >= 1024 -> String.format("%.0f KB/s", bps / 1024)
        else -> String.format("%.0f B/s", bps)
    }
}
