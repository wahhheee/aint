package io.github.wahhheee.aint

import android.app.AlertDialog
import android.content.ActivityNotFoundException
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.lifecycle.lifecycleScope
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

/** 即使系统 WebView 不可用也能迁出数据。不读取启动 Intent 中的参数或文件地址。 */
class BackupActivity : ComponentActivity() {
    private var choosing = false
    private val save = registerForActivityResult(ActivityResultContracts.CreateDocument("application/zip")) { uri ->
        choosing = false
        when {
            uri == null -> finish()
            uri.scheme != "content" -> failure(getString(R.string.no_document))
            else -> export(uri)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        choosing = savedInstanceState?.getBoolean("choosing") == true
        if (!choosing) prompt()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        outState.putBoolean("choosing", choosing)
        super.onSaveInstanceState(outState)
    }

    private fun prompt() {
        AlertDialog.Builder(this).setIcon(R.drawable.ic_export)
            .setTitle(R.string.backup_title).setMessage(R.string.backup_intro)
            .setPositiveButton(R.string.select_destination) { _, _ -> choose() }
            .setNegativeButton(R.string.cancel) { _, _ -> finish() }
            .setOnCancelListener { finish() }.show()
    }

    private fun choose() {
        try {
            choosing = true
            save.launch(backupName())
        } catch (_: ActivityNotFoundException) {
            choosing = false
            failure(getString(R.string.no_picker))
        } catch (_: SecurityException) {
            choosing = false
            failure(getString(R.string.no_document))
        }
    }

    private fun export(uri: Uri) {
        val progress = AlertDialog.Builder(this).setMessage(R.string.backup_wait).setCancelable(false).show()
        lifecycleScope.launch {
            val error = try {
                withContext(Dispatchers.IO) {
                    val core = Engine.open(applicationContext)
                    val header = JSONObject().put("kind", "document").put("action", "backup")
                    contentResolver.writeNewDocument(uri).use { dest ->
                        core.request(header, destination = dest).header.optString("error")
                    }
                }
            } catch (ex: IOException) {
                ex.message ?: getString(R.string.no_document)
            } catch (_: SecurityException) {
                getString(R.string.no_document)
            }
            progress.dismiss()
            // 失败的目标可能只有部分内容，或提供方已撤销授权。重试时重新选位置。
            if (error.isNotEmpty()) failure(error)
            else AlertDialog.Builder(this@BackupActivity).setMessage(R.string.backup_success)
                .setPositiveButton(R.string.confirm) { _, _ -> finish() }
                .setOnCancelListener { finish() }.show()
        }
    }

    private fun failure(message: String) {
        AlertDialog.Builder(this).setTitle(R.string.backup_failed).setMessage(message)
            .setPositiveButton(R.string.retry) { _, _ -> prompt() }
            .setNegativeButton(R.string.cancel) { _, _ -> finish() }
            .setOnCancelListener { finish() }.show()
    }
}
