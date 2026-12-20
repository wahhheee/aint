package io.github.wahhheee.aint

import android.content.Intent
import android.content.pm.PackageManager
import android.provider.Settings
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.FileProvider
import androidx.core.net.toUri
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import java.io.File
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

class UpdateProvider : FileProvider()

/** 仅由当前本机文档发起。授权界面返回后再次校验，不能沿用切后台前的文件或页面。 */
internal class Updates(private val activity: ComponentActivity, private val view: () -> LocalView?) {
    private data class Command(val page: Long, val id: Int, val action: String, val version: String)
    private var pending: Command? = null
    private val settings = activity.registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        val cmd = pending ?: return@registerForActivityResult
        pending = null
        run(cmd, afterSettings = true)
    }

    fun handle(message: JSONObject) {
        val client = view() ?: return
        run(Command(client.id, message.optInt("id"), message.optString("action"), message.optString("value")))
    }

    private fun run(cmd: Command, afterSettings: Boolean = false) {
        val client = view()?.takeIf { it.id == cmd.page } ?: return
        activity.lifecycleScope.launch {
            try {
                val install = cmd.action == "updateInstall"
                val result = withContext(Dispatchers.IO) {
                    val header = JSONObject().put("kind", "update").put("action", cmd.action).put("value", cmd.version)
                    val reply = client.engine.request(header).header
                    reply.optString("error").takeIf { it.isNotEmpty() }?.let { throw IOException(it) }
                    val value = reply.getString("value")
                    if (install) validate(JSONObject(value), cmd.version)
                    value
                }
                if (client.id != cmd.page) return@launch
                if (!install) return@launch client.reply(cmd.id, result)
                if (pending != null || !activity.lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED)) {
                    throw IOException(activity.getString(R.string.update_again))
                }
                if (!activity.packageManager.canRequestPackageInstalls()) {
                    if (afterSettings) throw IOException(activity.getString(R.string.update_permission))
                    val packageUri = "package:${activity.packageName}".toUri()
                    settings.launch(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, packageUri))
                    pending = cmd
                    return@launch
                }

                val uri = FileProvider.getUriForFile(activity, "${activity.packageName}.update", apk())
                activity.startActivity(Intent(Intent.ACTION_VIEW).apply {
                    setDataAndType(uri, "application/vnd.android.package-archive")
                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                })
                client.reply(cmd.id)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                val message = (e as? IOException)?.message ?: activity.getString(R.string.update_failed)
                if (client.id == cmd.page) client.reply(cmd.id, message, true)
            }
        }
    }

    private fun apk() = File(activity.cacheDir, "updates/aint-android.apk")

    @Suppress("DEPRECATION")
    private fun validate(result: JSONObject, expected: String) {
        val pm = activity.packageManager
        val current = pm.getPackageInfo(activity.packageName, PackageManager.GET_SIGNING_CERTIFICATES)
        val file = apk()
        val next = pm.getPackageArchiveInfo(file.path, PackageManager.GET_SIGNING_CERTIFICATES)
        val signers = current.signingInfo?.apkContentsSigners?.toSet()
        if (next == null || result.getString("path") != file.path || next.packageName != current.packageName ||
            next.longVersionCode <= current.longVersionCode || result.getString("version") != expected ||
            next.versionName?.removePrefix("v") != expected.removePrefix("v") || signers.isNullOrEmpty() ||
            next.signingInfo?.apkContentsSigners?.toSet() != signers) {
            throw IOException(activity.getString(R.string.update_incompatible))
        }
    }
}
