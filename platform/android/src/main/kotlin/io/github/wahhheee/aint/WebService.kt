package io.github.wahhheee.aint

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import androidx.core.app.NotificationCompat
import java.io.IOException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONObject

/** 先取得前台服务，再打开端口。系统终止或移除任务时不重启、不恢复上次的监听。 */
class WebService : Service() {
    companion object {
        private const val CHANNEL = "web"
        private const val NOTIFICATION = 41
        private const val STOP = "stopWeb"
        private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
        private val commands = Mutex()

        // 生命周期和归属关系只在主线程读写。阻塞的核心请求在 IO 线程串行执行。
        private var pending: CompletableDeferred<WebService?>? = null
        private var active: WebService? = null

        private suspend fun acquire(context: Context): WebService {
            val ready = CompletableDeferred<WebService?>()
            pending = ready
            try {
                context.startForegroundService(Intent(context, WebService::class.java))
                return withTimeoutOrNull(5_000) { ready.await() }
                    ?: throw IOException(context.getString(R.string.web_blocked))
            } catch (e: RuntimeException) {
                throw IOException(context.getString(R.string.web_blocked), e)
            } finally {
                pending = null
            }
        }

        private suspend fun request(core: Engine, action: String, value: String = ""): JSONObject =
            withContext(Dispatchers.IO) {
                val header = JSONObject().put("kind", "web").put("action", action).put("value", value)
                val result = core.request(header).header
                if (result.has("error")) throw IOException(result.getString("error"))
                JSONObject(result.getString("value"))
            }

        // 切换 Activity 或渲染器时仍要完成开关操作，不能留下没有通知的监听器。
        internal suspend fun execute(context: Context, core: Engine, action: String, value: String = ""): JSONObject =
            withContext(NonCancellable + Dispatchers.Main.immediate) {
                commands.withLock {
                    if (action != "startWeb") {
                        val status = request(core, action, value)
                        if (!status.getBoolean("running")) detached(core)
                        return@withLock status
                    }
                    if (active != null) throw IOException(context.getString(R.string.web_busy))
                    val service = acquire(context)
                    service.engine = core
                    active = service
                    var started = false
                    try {
                        val status = request(core, action, value)
                        if (active !== service) throw IOException(context.getString(R.string.web_blocked))
                        service.foreground(status)
                        started = true
                        status
                    } finally {
                        if (!started) {
                            runCatching { request(core, STOP) }
                            detached(core)
                        }
                    }
                }
            }

        internal fun detached(core: Engine) {
            val owner = active?.takeIf { it.engine === core } ?: return
            active = null
            owner.stopSelf()
        }
    }

    private var engine: Engine? = null

    private fun foreground(status: JSONObject?) {
        val channel = NotificationChannel(CHANNEL, getString(R.string.web_notification_channel),
            NotificationManager.IMPORTANCE_LOW)
        getSystemService(NotificationManager::class.java).createNotificationChannel(channel)
        val open = PendingIntent.getActivity(this, 0,
            Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        val stop = PendingIntent.getService(this, 0,
            Intent(this, WebService::class.java).setAction(STOP), PendingIntent.FLAG_IMMUTABLE)
        val line = if (status == null) getString(R.string.web_starting)
            else getString(if (status.getBoolean("lan")) R.string.web_lan else R.string.web_local, status.getInt("port"))
        val notification = NotificationCompat.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_web)
            .setContentTitle(getString(R.string.web_active))
            .setContentText(line)
            .setContentIntent(open)
            .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
            .setOngoing(true).setOnlyAlertOnce(true)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
            .addAction(0, getString(R.string.web_stop), stop)
            .build()
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(NOTIFICATION, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        } else {
            startForeground(NOTIFICATION, notification)
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val ready = pending
        if (intent?.action == STOP || ready == null) {
            stopSelf()
            return START_NOT_STICKY
        }
        try {
            foreground(null)
            ready.complete(this)
        } catch (_: RuntimeException) {
            ready.complete(null)
            stopSelf()
        }
        return START_NOT_STICKY
    }

    override fun onBind(intent: Intent?) = null

    override fun onDestroy() {
        val core = engine
        if (active === this && core != null) {
            active = null
            scope.launch {
                commands.withLock {
                    if (active == null) runCatching { request(core, STOP) }
                }
            }
        }
        super.onDestroy()
    }
}
