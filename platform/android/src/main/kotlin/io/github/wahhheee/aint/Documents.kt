package io.github.wahhheee.aint

import android.content.ActivityNotFoundException
import android.net.Uri
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.lifecycle.lifecycleScope
import java.io.IOException
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

internal fun backupName(): String {
    val now = LocalDateTime.now().format(DateTimeFormatter.ofPattern("yyyyMMdd-HHmmss"))
    return "AINT-$now.aint.zip"
}

/** 文档只在本次操作中打开，核心不接收文件路径。页面重建后不把旧选择交给新页面。 */
internal class Documents(
    private val activity: ComponentActivity,
    private val view: () -> LocalView?,
) {
    private data class Request(val page: Long, val id: Int, val action: String, val value: String)
    private var pending: Request? = null
    private val create = activity.registerForActivityResult(ActivityResultContracts.CreateDocument("application/zip")) {
        selected(it)
    }
    private val open = activity.registerForActivityResult(ActivityResultContracts.OpenDocument()) { selected(it) }

    fun handle(message: JSONObject) {
        val client = view() ?: return
        val request = Request(client.id, message.optInt("id"), message.optString("action"), message.optString("value"))
        if (request.id <= 0) return
        if (pending != null) {
            client.reply(request.id, activity.getString(R.string.file_busy), true)
            return
        }
        pending = request
        try {
            when (request.action) {
                "backup" -> create.launch(backupName())
                "download" -> {
                    val name = request.value.substringBefore('/').takeIf { it.matches(Regex("[A-Za-z0-9._-]{1,120}")) }
                    create.launch((name ?: "AINT") + ".zip")
                }
                // 一些云盘把二次扩展名识别成通用二进制流，格式由引擎检查。
                "preview" -> open.launch(arrayOf("*/*"))
                else -> run(request, null)
            }
        } catch (_: ActivityNotFoundException) {
            finish(request, activity.getString(R.string.no_picker), true)
        } catch (_: SecurityException) {
            finish(request, activity.getString(R.string.no_document), true)
        }
    }

    private fun selected(uri: Uri?) {
        val request = pending ?: return
        when {
            request.page != view()?.id || uri == null -> finish(request, "")
            uri.scheme != "content" -> finish(request, activity.getString(R.string.no_document), true)
            else -> run(request, uri)
        }
    }

    private fun run(request: Request, uri: Uri?) {
        val engine = view()?.takeIf { it.id == request.page }?.engine ?: return
        activity.lifecycleScope.launch {
            try {
                val response = withContext(Dispatchers.IO) {
                    val header = JSONObject().put("kind", "document").put("page", request.page)
                        .put("action", request.action).put("value", request.value)
                    val resolver = activity.contentResolver
                    when {
                        uri == null -> engine.request(header)
                        request.action == "preview" -> (resolver.openInputStream(uri) ?: throw IOException()).use {
                            engine.request(header, source = it)
                        }
                        else -> (resolver.openOutputStream(uri, "wt") ?: throw IOException()).use {
                            engine.request(header, destination = it)
                        }
                    }
                }.header
                if (response.has("error")) finish(request, response.getString("error"), true)
                else finish(request, response.optString("value"))
            } catch (_: IOException) {
                finish(request, activity.getString(R.string.no_document), true)
            } catch (_: SecurityException) {
                finish(request, activity.getString(R.string.no_document), true)
            }
        }
    }

    private fun finish(request: Request, body: String, error: Boolean = false) {
        pending = null
        view()?.takeIf { it.id == request.page }?.reply(request.id, body, error)
    }
}
