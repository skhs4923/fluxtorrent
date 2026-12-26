package app.fluxtorrent.fluxtorrent_android

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.content.FileProvider
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.net.HttpURLConnection
import java.net.URL

/**
 * Checks GitHub Releases for `skhs4923/fluxtorrent`, downloads the APK asset into cache/updates/,
 * handles Android's install-unknown-apps permission, and launches the native package installer.
 */
object AppUpdater {
    private const val REPO = "skhs4923/fluxtorrent"
    private const val LATEST_API = "https://api.github.com/repos/$REPO/releases/latest"
    const val RELEASES_URL = "https://github.com/$REPO/releases"

    fun currentVersionName(context: Context): String = try {
        val info = context.packageManager.getPackageInfo(context.packageName, 0)
        info.versionName ?: "1.0.0"
    } catch (_: Exception) {
        "1.0.0"
    }

    fun checkLatestRelease(context: Context, githubToken: String?): Map<String, Any> {
        val current = currentVersionName(context)
        return try {
            val conn = (URL(LATEST_API).openConnection() as HttpURLConnection).apply {
                requestMethod = "GET"
                connectTimeout = 15000
                readTimeout = 20000
                instanceFollowRedirects = true
                setRequestProperty("Accept", "application/vnd.github+json")
                setRequestProperty("User-Agent", "FluxTorrent/$current (Android)")
                if (!githubToken.isNullOrBlank()) {
                    setRequestProperty("Authorization", "Bearer ${githubToken.trim()}")
                }
            }
            val code = conn.responseCode
            if (code == 404) {
                return mapOf(
                    "ok" to false,
                    "currentVersion" to current,
                    "isUpdateAvailable" to false,
                    "releaseUrl" to RELEASES_URL,
                    "status" to "Repo is private or has no published release yet. Make repo public or add a GitHub token."
                )
            }
            if (code >= 400) {
                return mapOf(
                    "ok" to false,
                    "currentVersion" to current,
                    "isUpdateAvailable" to false,
                    "releaseUrl" to RELEASES_URL,
                    "status" to "GitHub returned HTTP $code"
                )
            }
            val raw = conn.inputStream.bufferedReader().use { it.readText() }
            val json = JSONObject(raw)
            val tag = json.optString("tag_name").trim().ifBlank { current }
            val name = json.optString("name").trim().ifBlank { tag }
            val htmlUrl = json.optString("html_url").trim().ifBlank { RELEASES_URL }
            val notes = json.optString("body").trim().take(600)

            var apkUrl = ""
            var apkApiUrl = ""
            var apkName = ""
            var apkSize = 0L

            val assets = json.optJSONArray("assets")
            if (assets != null) {
                for (i in 0 until assets.length()) {
                    val a = assets.getJSONObject(i)
                    val n = a.optString("name")
                    if (n.lowercase().endsWith(".apk")) {
                        apkName = n
                        apkUrl = a.optString("browser_download_url")
                        apkApiUrl = a.optString("url")
                        apkSize = a.optLong("size", 0L)
                        break
                    }
                }
            }

            // Fallback to raw link if release used a downloads-<tag> branch asset
            if (apkUrl.isBlank()) {
                val rawMatch = Regex("https://github\\.com/$REPO/(?:blob|raw)/[^)\\s]+\\.apk").find(notes)
                if (rawMatch != null) {
                    apkUrl = rawMatch.value.replace("/blob/", "/raw/")
                    apkName = apkUrl.substringAfterLast('/')
                }
            }

            val newer = isNewerVersion(tag, current)
            mapOf(
                "ok" to true,
                "currentVersion" to current,
                "latestTag" to tag,
                "releaseName" to name,
                "releaseNotes" to notes,
                "releaseUrl" to htmlUrl,
                "apkUrl" to (if (!githubToken.isNullOrBlank() && apkApiUrl.isNotBlank()) apkApiUrl else apkUrl),
                "apkBrowserUrl" to apkUrl,
                "apkName" to apkName.ifBlank { "FluxTorrent-$tag.apk" },
                "apkSize" to apkSize,
                "isUpdateAvailable" to (newer && apkUrl.isNotBlank()),
                "hasApk" to apkUrl.isNotBlank(),
                "status" to when {
                    newer && apkUrl.isNotBlank() -> "Update $tag available!"
                    newer -> "Update $tag available on GitHub (open release page)."
                    else -> "You're up to date (v$current)."
                }
            )
        } catch (e: Exception) {
            mapOf(
                "ok" to false,
                "currentVersion" to current,
                "isUpdateAvailable" to false,
                "releaseUrl" to RELEASES_URL,
                "status" to "Check failed: ${e.message ?: e.javaClass.simpleName}"
            )
        }
    }

    fun downloadApk(
        context: Context,
        urlStr: String,
        fileName: String,
        githubToken: String?,
        onProgress: (progress: Int, downloaded: Long, total: Long) -> Unit
    ): File {
        val dir = File(context.cacheDir, "updates").apply { mkdirs() }
        // Remove old cached APKs to save phone storage
        dir.listFiles()?.forEach { f ->
            if (f.name.endsWith(".apk")) f.delete()
        }
        val safeName = fileName.replace(Regex("[^a-zA-Z0-9._-]"), "_").let {
            if (it.endsWith(".apk")) it else "$it.apk"
        }
        val target = File(dir, safeName)

        var currentUrl = urlStr
        var redirects = 0
        var conn: HttpURLConnection
        while (true) {
            conn = (URL(currentUrl).openConnection() as HttpURLConnection).apply {
                requestMethod = "GET"
                connectTimeout = 20000
                readTimeout = 60000
                instanceFollowRedirects = false
                setRequestProperty("User-Agent", "FluxTorrent/${currentVersionName(context)} (Android)")
                if (currentUrl.contains("api.github.com")) {
                    setRequestProperty("Accept", "application/octet-stream")
                    if (!githubToken.isNullOrBlank()) {
                        setRequestProperty("Authorization", "Bearer ${githubToken.trim()}")
                    }
                } else if (currentUrl.contains("github.com") && !githubToken.isNullOrBlank()) {
                    setRequestProperty("Authorization", "Bearer ${githubToken.trim()}")
                }
            }
            val code = conn.responseCode
            if (code in 301..308 && redirects < 6) {
                val loc = conn.getHeaderField("Location") ?: break
                conn.disconnect()
                currentUrl = loc
                redirects++
                continue
            }
            if (code >= 400) {
                val err = "HTTP $code downloading APK"
                conn.disconnect()
                throw IllegalStateException(err)
            }
            break
        }

        val total = conn.contentLengthLong
        var downloaded = 0L
        var lastPct = -1
        conn.inputStream.use { input ->
            FileOutputStream(target).use { out ->
                val buf = ByteArray(32 * 1024)
                while (true) {
                    val r = input.read(buf)
                    if (r <= 0) break
                    out.write(buf, 0, r)
                    downloaded += r
                    if (total > 0) {
                        val pct = ((downloaded * 100L) / total).toInt().coerceIn(0, 100)
                        if (pct != lastPct) {
                            lastPct = pct
                            onProgress(pct, downloaded, total)
                        }
                    } else {
                        onProgress(-1, downloaded, -1L)
                    }
                }
                out.flush()
            }
        }
        conn.disconnect()

        if (!target.exists() || target.length() < 100 * 1024) {
            target.delete()
            throw IllegalStateException("Downloaded file is too small or invalid (not a valid APK).")
        }
        onProgress(100, downloaded, downloaded)
        return target
    }

    fun launchInstaller(activity: Activity, apkFile: File): String {
        if (!apkFile.exists()) return "error:APK file not found"
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
            !activity.packageManager.canRequestPackageInstalls()
        ) {
            val permIntent = Intent(
                Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                Uri.parse("package:${activity.packageName}")
            ).apply {
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            activity.startActivity(permIntent)
            return "permission_required"
        }
        val uri = FileProvider.getUriForFile(
            activity,
            "${activity.packageName}.fileprovider",
            apkFile
        )
        val installIntent = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, "application/vnd.android.package-archive")
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        activity.startActivity(installIntent)
        return "launched"
    }

    private fun isNewerVersion(remoteTag: String, current: String): Boolean {
        val rParts = parseVersion(remoteTag)
        val cParts = parseVersion(current)
        val maxLen = maxOf(rParts.size, cParts.size)
        for (i in 0 until maxLen) {
            val r = rParts.getOrElse(i) { 0 }
            val c = cParts.getOrElse(i) { 0 }
            if (r != c) return r > c
        }
        return false
    }

    private fun parseVersion(raw: String): List<Int> {
        val clean = raw.trim().removePrefix("v").removePrefix("V").substringBefore("-").substringBefore("+")
        return clean.split(".").map { it.filter(Char::isDigit).toIntOrNull() ?: 0 }
    }
}
