package app.fluxtorrent.fluxtorrent_android

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.util.Log
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.TimeUnit

class TorrentService : Service() {
    companion object {
        private const val TAG = "FluxTorrentService"
        const val CHANNEL_ID = "fluxtorrent_engine"
        const val NOTIF_ID = 1001
        const val ACTION_START = "app.fluxtorrent.action.START"
        const val ACTION_STOP = "app.fluxtorrent.action.STOP"

        @Volatile
        var engineInstance: TorrentEngine? = null
            private set

        @Volatile
        var serverInstance: LocalApiServer? = null
            private set

        @Volatile
        var lastError: String? = null
            private set

        fun start(context: Context) {
            val intent = Intent(context, TorrentService::class.java).apply { action = ACTION_START }
            try {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    context.startForegroundService(intent)
                } else {
                    context.startService(intent)
                }
            } catch (t: Throwable) {
                Log.w(TAG, "startForegroundService failed, trying startService", t)
                try {
                    context.startService(intent)
                } catch (t2: Throwable) {
                    lastError = "${t2.javaClass.simpleName}: ${t2.message}"
                    Log.e(TAG, "startService failed", t2)
                }
            }
        }
    }

    private var notifTimer: ScheduledExecutorService? = null
    private var wakeLock: PowerManager.WakeLock? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        try {
            createChannel()
            val notif = buildNotification("Starting on-device BitTorrent engine…")
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                startForeground(NOTIF_ID, notif, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
            } else {
                startForeground(NOTIF_ID, notif)
            }
        } catch (t: Throwable) {
            lastError = "${t.javaClass.simpleName}: ${t.message}"
            Log.e(TAG, "startForeground failed", t)
        }

        // Construct and start native libtorrent4j engine + local API server strictly off the main thread.
        // Catch Throwable (not just Exception) so native Errors never crash the Activity.
        Executors.newSingleThreadExecutor().execute {
            try {
                val eng = engineInstance ?: TorrentEngine(applicationContext).also { engineInstance = it }
                val srv = serverInstance ?: LocalApiServer(eng, TorrentEngine.LOCAL_PORT).also { serverInstance = it }
                eng.start()
                srv.start()
                lastError = null
            } catch (t: Throwable) {
                lastError = "${t.javaClass.simpleName}: ${t.message}"
                Log.e(TAG, "Engine startup failed", t)
            }
        }

        try {
            val pm = getSystemService(Context.POWER_SERVICE) as? PowerManager
            wakeLock = pm?.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "FluxTorrent::EngineLock")?.apply {
                setReferenceCounted(false)
                acquire(60 * 60 * 1000L)
            }
        } catch (t: Throwable) {
            Log.w(TAG, "WakeLock failed", t)
        }

        notifTimer = Executors.newSingleThreadScheduledExecutor().also { exec ->
            exec.scheduleAtFixedRate({
                try {
                    val eng = engineInstance
                    val text = when {
                        lastError != null -> "Engine error: $lastError"
                        eng != null && eng.isStarted -> eng.notificationSummary()
                        else -> "Starting on-device BitTorrent engine…"
                    }
                    val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
                    nm.notify(NOTIF_ID, buildNotification(text))
                } catch (_: Throwable) {
                }
            }, 3, 3, TimeUnit.SECONDS)
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            stopSelf()
            return START_NOT_STICKY
        }
        return START_STICKY
    }

    override fun onDestroy() {
        notifTimer?.shutdownNow()
        notifTimer = null
        try { serverInstance?.stop() } catch (_: Throwable) {}
        try { engineInstance?.stop() } catch (_: Throwable) {}
        serverInstance = null
        engineInstance = null
        try {
            if (wakeLock?.isHeld == true) wakeLock?.release()
        } catch (_: Throwable) {
        }
        super.onDestroy()
    }

    private fun createChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val ch = NotificationChannel(
                CHANNEL_ID,
                "FluxTorrent Engine",
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = "Keeps on-device torrent downloads active in the background"
                setShowBadge(false)
            }
            val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
            nm.createNotificationChannel(ch)
        }
    }

    private fun buildNotification(text: String): Notification {
        val openIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val pi = PendingIntent.getActivity(
            this,
            0,
            openIntent,
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        val stopIntent = Intent(this, TorrentService::class.java).apply { action = ACTION_STOP }
        val stopPi = PendingIntent.getService(
            this,
            1,
            stopIntent,
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Notification.Builder(this, CHANNEL_ID)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(this)
        }
        return builder
            .setContentTitle("FluxTorrent")
            .setContentText(text)
            .setSmallIcon(android.R.drawable.stat_sys_download)
            .setOngoing(true)
            .setContentIntent(pi)
            .addAction(android.R.drawable.ic_menu_close_clear_cancel, "Stop", stopPi)
            .build()
    }
}
