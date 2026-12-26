package app.fluxtorrent.fluxtorrent_android

import android.content.Intent
import android.net.Uri
import android.os.Bundle
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

class MainActivity : FlutterActivity() {
    private val channelName = "app.fluxtorrent/intents"
    private var channel: MethodChannel? = null
    private var pendingPayload: Map<String, Any>? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        channel = MethodChannel(flutterEngine.dartExecutor.binaryMessenger, channelName)
        channel?.setMethodCallHandler { call, result ->
            if (call.method == "getInitialIntent") {
                result.success(pendingPayload)
                pendingPayload = null
            } else {
                result.notImplemented()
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
