package app.fluxtorrent.fluxtorrent_android

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import java.io.File
import java.util.concurrent.Executors

class MainActivity : FlutterActivity() {
    private val channelName = "app.fluxtorrent/intents"
    private var channel: MethodChannel? = null
    private var pendingPayload: Map<String, Any>? = null
    private val bgExec = Executors.newSingleThreadExecutor()
    private var lastDownloadedApk: File? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            if (checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 42)
            }
        }
        try {
            TorrentService.start(this)
        } catch (_: Throwable) {
        }
    }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        channel = MethodChannel(flutterEngine.dartExecutor.binaryMessenger, channelName)
        channel?.setMethodCallHandler { call, result ->
            when (call.method) {
                "getInitialIntent" -> {
                    result.success(pendingPayload)
                    pendingPayload = null
                }
                "ensureEngineStarted" -> {
                    try {
                        TorrentService.start(this)
                    } catch (_: Throwable) {
                    }
                    result.success(
                        mapOf(
                            "url" to "http://127.0.0.1:${TorrentEngine.LOCAL_PORT}",
                            "running" to (TorrentService.engineInstance?.isStarted == true),
                            "downloadDir" to (TorrentService.engineInstance?.downloadDir?.absolutePath ?: ""),
                            "lastError" to (TorrentService.lastError ?: "")
                        )
                    )
                }
                "getAppVersion" -> {
                    result.success(AppUpdater.currentVersionName(this))
                }
                "checkForUpdate" -> {
                    val token = call.argument<String>("token")
                    bgExec.execute {
                        val info = AppUpdater.checkLatestRelease(this, token)
                        runOnUiThread { result.success(info) }
                    }
                }
                "downloadAndInstallUpdate" -> {
                    val url = call.argument<String>("url") ?: ""
                    val fileName = call.argument<String>("fileName") ?: "FluxTorrent-update.apk"
                    val token = call.argument<String>("token")
                    if (url.isBlank()) {
                        result.error("INVALID_URL", "Download URL is empty", null)
                        return@setMethodCallHandler
                    }
                    bgExec.execute {
                        try {
                            val apk = AppUpdater.downloadApk(
                                this,
                                url,
                                fileName,
                                token
                            ) { progress, downloaded, total ->
                                runOnUiThread {
                                    channel?.invokeMethod(
                                        "onUpdateProgress",
                                        mapOf(
                                            "progress" to progress,
                                            "downloaded" to downloaded,
                                            "total" to total
                                        )
                                    )
                                }
                            }
                            lastDownloadedApk = apk
                            runOnUiThread {
                                val status = try {
                                    AppUpdater.launchInstaller(this, apk)
                                } catch (e: Exception) {
                                    "error:${e.message}"
                                }
                                result.success(
                                    mapOf(
                                        "ok" to true,
                                        "path" to apk.absolutePath,
                                        "installStatus" to status
                                    )
                                )
                            }
                        } catch (e: Exception) {
                            runOnUiThread {
                                result.error("DOWNLOAD_FAILED", e.message ?: "Download failed", null)
                            }
                        }
                    }
                }
                "installDownloadedApk" -> {
                    val path = call.argument<String>("path")
                    val apk = if (!path.isNullOrBlank()) File(path) else lastDownloadedApk
                    if (apk == null || !apk.exists()) {
                        result.error("NO_APK", "No downloaded APK found", null)
                    } else {
                        try {
                            result.success(AppUpdater.launchInstaller(this, apk))
                        } catch (e: Exception) {
                            result.error("INSTALL_ERROR", e.message, null)
                        }
                    }
                }
                "openUrl" -> {
                    val url = call.argument<String>("url") ?: ""
                    if (url.startsWith("http://") || url.startsWith("https://")) {
                        try {
                            startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
                            result.success(true)
                        } catch (e: Exception) {
                            result.error("OPEN_ERROR", e.message, null)
                        }
                    } else {
                        result.error("INVALID_URL", "Invalid URL", null)
                    }
                }
                else -> result.notImplemented()
            }
        }
        handleIntent(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleIntent(intent)
    }

    private fun handleIntent(intent: Intent?) {
        if (intent?.action != Intent.ACTION_VIEW) return
        val uri: Uri = intent.data ?: return
        val payload: Map<String, Any> = when (uri.scheme?.lowercase()) {
            "magnet" -> mapOf("type" to "magnet", "value" to uri.toString())
            "content", "file" -> {
                val bytes = try {
                    contentResolver.openInputStream(uri)?.use { it.readBytes() }
                } catch (_: Exception) {
                    null
                }
                if (bytes != null && bytes.isNotEmpty()) {
                    mapOf("type" to "torrent", "bytes" to bytes, "name" to (uri.lastPathSegment ?: "upload.torrent"))
                } else {
                    return
                }
            }
            else -> return
        }

        if (channel != null) {
            channel?.invokeMethod("onIntent", payload)
        } else {
            pendingPayload = payload
        }
    }
}
