package io.github.wahhheee.aint

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.os.Build
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.edit
import androidx.lifecycle.lifecycleScope
import java.io.IOException
import java.net.Inet4Address
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

/** 连接局域网模型与对外共享都可能需要附近设备权限。只有启动 Web 服务时才询问通知权限。 */
internal class NetworkAccess(private val activity: ComponentActivity, private val view: () -> LocalView?) {
    private data class Command(val page: Long, val id: Int, val action: String, val value: String, val lan: Boolean)
    private var pending: Command? = null
    private val permission = activity.registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) {
        val cmd = pending ?: return@registerForActivityResult
        pending = null
        if (cmd.lan && localNetwork() == "denied") {
            val message = if (cmd.action == "localNetwork") R.string.local_network_denied else R.string.web_lan_denied
            view()?.takeIf { it.id == cmd.page }?.reply(cmd.id, activity.getString(message), true)
        } else run(cmd)
    }

    private fun localNetwork() = when {
        Build.VERSION.SDK_INT < 37 -> "implicit"
        activity.checkSelfPermission(Manifest.permission.ACCESS_LOCAL_NETWORK) == PackageManager.PERMISSION_GRANTED -> "granted"
        else -> "denied"
    }

    fun handle(message: JSONObject) {
        val client = view() ?: return
        val action = message.optString("action")
        val value = message.optString("value")
        val start = action == "startWeb"
        val lan = if (start) runCatching { JSONObject(value).optBoolean("lan") }.getOrDefault(false)
            else action == "localNetwork" && value == "request"
        val cmd = Command(client.id, message.optInt("id"), action, value, lan)
        if (!start && !lan) return run(cmd)
        if (pending != null) return client.reply(cmd.id, activity.getString(R.string.web_busy), true)
        val required = mutableListOf<String>()
        if (lan && Build.VERSION.SDK_INT >= 37 && localNetwork() == "denied")
            required.add(Manifest.permission.ACCESS_LOCAL_NETWORK)
        val prefs = activity.getSharedPreferences("window", Context.MODE_PRIVATE)
        if (start && Build.VERSION.SDK_INT >= 33 && !prefs.getBoolean("askedAboutNotifications", false) &&
            activity.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            required.add(Manifest.permission.POST_NOTIFICATIONS)
            prefs.edit { putBoolean("askedAboutNotifications", true) }
        }
        if (required.isEmpty()) return run(cmd)
        pending = cmd
        try {
            permission.launch(required.toTypedArray())
        } catch (_: RuntimeException) {
            pending = null
            client.reply(cmd.id, activity.getString(R.string.permission_unavailable), true)
        }
    }

    private fun run(cmd: Command) {
        val client = view()?.takeIf { it.id == cmd.page } ?: return
        if (cmd.action == "localNetwork") return client.reply(cmd.id, localNetwork())
        activity.lifecycleScope.launch {
            try {
                val status = WebService.execute(activity.applicationContext, client.engine, cmd.action, cmd.value)
                if (status.optBoolean("lan")) withContext(Dispatchers.IO) { addAddresses(status) }
                if (client.id == cmd.page) client.reply(cmd.id, status.toString())
            } catch (e: IOException) {
                if (client.id == cmd.page) client.reply(cmd.id, e.message ?: activity.getString(R.string.web_blocked), true)
            } catch (_: RuntimeException) {
                if (client.id == cmd.page) client.reply(cmd.id, activity.getString(R.string.web_blocked), true)
            }
        }
    }

    private fun addAddresses(status: JSONObject) {
        val cm = activity.getSystemService(ConnectivityManager::class.java)
        val addresses = runCatching { cm.getLinkProperties(cm.activeNetwork)?.linkAddresses }.getOrNull() ?: return
        for (link in addresses) {
            val ip = link.address
            if (ip is Inet4Address && ip.isSiteLocalAddress) {
                status.getJSONArray("urls").put("http://${ip.hostAddress}:${status.getInt("port")}")
            }
        }
    }
}
