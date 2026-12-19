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

/** 本机访问不申请附近设备权限。拒绝通知不影响系统的前台服务管理入口。 */
internal class WebSharing(private val activity: ComponentActivity, private val view: () -> LocalView?) {
    private data class Command(val page: Long, val id: Int, val action: String, val value: String, val lan: Boolean)
    private var pending: Command? = null
    private val permission = activity.registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) {
        val cmd = pending ?: return@registerForActivityResult
        pending = null
        if (needsLanPermission(cmd)) {
            view()?.takeIf { it.id == cmd.page }?.reply(cmd.id, activity.getString(R.string.web_lan_denied), true)
        } else run(cmd)
    }

    private fun needsLanPermission(cmd: Command) = cmd.lan && Build.VERSION.SDK_INT >= 37 &&
        activity.checkSelfPermission(Manifest.permission.ACCESS_LOCAL_NETWORK) != PackageManager.PERMISSION_GRANTED

    fun handle(message: JSONObject) {
        val client = view() ?: return
        val action = message.optString("action")
        val value = message.optString("value")
        val lan = action == "startWeb" && runCatching { JSONObject(value).optBoolean("lan") }.getOrDefault(false)
        val cmd = Command(client.id, message.optInt("id"), action, value, lan)
        if (action != "startWeb") return run(cmd)
        if (pending != null) return client.reply(cmd.id, activity.getString(R.string.web_busy), true)
        val required = mutableListOf<String>()
        if (Build.VERSION.SDK_INT >= 37 && needsLanPermission(cmd)) required.add(Manifest.permission.ACCESS_LOCAL_NETWORK)
        val prefs = activity.getSharedPreferences("window", Context.MODE_PRIVATE)
        if (Build.VERSION.SDK_INT >= 33 && !prefs.getBoolean("askedAboutNotifications", false) &&
            activity.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            required.add(Manifest.permission.POST_NOTIFICATIONS)
            prefs.edit { putBoolean("askedAboutNotifications", true) }
        }
        if (required.isEmpty()) return run(cmd)
        pending = cmd
        permission.launch(required.toTypedArray())
    }

    private fun run(cmd: Command) {
        val client = view()?.takeIf { it.id == cmd.page } ?: return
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
