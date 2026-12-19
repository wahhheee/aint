package io.github.wahhheee.aint

import android.app.AlertDialog
import android.content.ActivityNotFoundException
import android.net.Uri
import android.os.Bundle
import android.text.InputType
import android.widget.EditText
import android.widget.FrameLayout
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
    private var pending: String? = null
    private val save = registerForActivityResult(ActivityResultContracts.CreateDocument("application/zip")) { uri ->
        val permit = pending
        pending = null
        when {
            uri == null -> finish()
            uri.scheme != "content" -> failure(getString(R.string.no_document))
            permit == null -> prompt(uri) // 文件选择期间系统回收了进程，重新确认。
            else -> export(uri, permit)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState?.getBoolean("choosing") != true) prompt()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        outState.putBoolean("choosing", pending != null)
        super.onSaveInstanceState(outState)
    }

    private fun prompt(destination: Uri? = null) {
        val input = EditText(this).apply {
            setHint(R.string.backup_password)
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_PASSWORD
            isSaveEnabled = false
            setSingleLine()
        }
        val margin = (resources.displayMetrics.density * 20).toInt()
        val fields = FrameLayout(this).apply {
            setPadding(margin, margin / 2, margin, 0)
            addView(input)
        }
        val label = if (destination == null) R.string.select_destination else R.string.backup_title
        AlertDialog.Builder(this).setIcon(R.drawable.ic_export)
            .setTitle(R.string.backup_title).setMessage(R.string.backup_intro)
            .setView(fields)
            .setPositiveButton(label) { _, _ ->
                val password = input.text.toString()
                input.text.clear()
                authorize(password, destination)
            }
            .setNegativeButton(R.string.cancel) { _, _ -> finish() }
            .setOnCancelListener { finish() }.show()
    }

    private fun authorize(password: String, destination: Uri?) {
        val progress = AlertDialog.Builder(this).setMessage(R.string.backup_checking).setCancelable(false).show()
        lifecycleScope.launch {
            val result = try {
                withContext(Dispatchers.IO) {
                    val header = JSONObject().put("kind", "document").put("action", "prepareRescue").put("value", password)
                    Engine.open(applicationContext).request(header).header
                }
            } catch (ex: IOException) {
                JSONObject().put("error", ex.message ?: getString(R.string.engine_unavailable))
            } finally { progress.dismiss() }
            val permit = result.optString("value")
            when {
                permit.isEmpty() -> failure(result.optString("error", getString(R.string.backup_failed)), destination)
                destination == null -> choose(permit)
                else -> export(destination, permit)
            }
        }
    }

    private fun choose(permit: String) {
        pending = permit
        try {
            save.launch(backupName())
        } catch (_: ActivityNotFoundException) {
            pending = null
            failure(getString(R.string.no_picker))
        } catch (_: SecurityException) {
            pending = null
            failure(getString(R.string.no_document))
        }
    }

    private fun export(uri: Uri, permit: String) {
        val progress = AlertDialog.Builder(this).setMessage(R.string.backup_wait).setCancelable(false).show()
        lifecycleScope.launch {
            val error = try {
                withContext(Dispatchers.IO) {
                    val core = Engine.open(applicationContext)
                    val header = JSONObject().put("kind", "document").put("action", "rescue").put("value", permit)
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

    private fun failure(message: String, destination: Uri? = null) {
        AlertDialog.Builder(this).setTitle(R.string.backup_failed).setMessage(message)
            .setPositiveButton(R.string.retry) { _, _ -> prompt(destination) }
            .setNegativeButton(R.string.cancel) { _, _ -> finish() }
            .setOnCancelListener { finish() }.show()
    }
}
