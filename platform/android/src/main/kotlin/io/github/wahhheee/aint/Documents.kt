package io.github.wahhheee.aint

import android.content.ActivityNotFoundException
import android.content.ContentResolver
import android.net.Uri
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.lifecycle.lifecycleScope
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

internal fun backupName(encrypted: Boolean = false): String {
    val now = LocalDateTime.now().format(DateTimeFormatter.ofPattern("yyyyMMdd-HHmmss"))
    return "AINT-$now.aint." + if (encrypted) "age" else "zip"
}

// 只在打开外部提供方的流时转换异常。部分网盘以运行时异常报告不支持的模式或已失效的文档。
private inline fun <T : Any> openDocumentStream(open: () -> T?): T {
    return try {
        open() ?: throw IOException()
    } catch (failure: RuntimeException) {
        throw IOException(null, failure)
    }
}

internal fun ContentResolver.readDocument(uri: Uri): InputStream = openDocumentStream { openInputStream(uri) }

// 仅用于 CreateDocument 刚创建的新文件。按系统默认的 w 模式写入，兼容只提供单向管道的服务。
internal fun ContentResolver.writeNewDocument(uri: Uri): OutputStream = openDocumentStream { openOutputStream(uri) }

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
    private val encrypted = activity.registerForActivityResult(ActivityResultContracts.CreateDocument("application/octet-stream")) {
        selected(it)
    }
    private val open = activity.registerForActivityResult(ActivityResultContracts.OpenDocument()) { selected(it) }
    private val tree = activity.registerForActivityResult(ActivityResultContracts.OpenDocumentTree()) { selected(it) }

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
                "backupEncrypted" -> encrypted.launch(backupName(encrypted = true))
                "download" -> {
                    val name = request.value.substringBefore('/').takeIf { it.matches(Regex("[A-Za-z0-9._-]{1,120}")) }
                    create.launch((name ?: "AINT") + ".zip")
                }
                // 一些云盘把二次扩展名识别成通用二进制流，格式由引擎检查。
                "preview" -> open.launch(arrayOf("*/*"))
                "previewFolder" -> tree.launch(null)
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
                        request.action == "previewFolder" -> engine.request(header.put("action", "preview")) { out ->
                            LegacyTree(resolver, uri).write(out)
                        }
                        request.action == "preview" -> resolver.readDocument(uri).use { input ->
                            engine.request(header) { out -> input.copyTo(out, 128 shl 10) }
                        }
                        else -> resolver.writeNewDocument(uri).use {
                            engine.request(header, destination = it)
                        }
                    }
                }.header
                if (request.action == "restore") {
                    // 切换资料库会主动断开浏览器。确认失败时以核心中的实际监听状态为准。
                    runCatching { WebService.execute(activity.applicationContext, engine, "webStatus") }
                }
                if (response.has("error")) finish(request, response.getString("error"), true)
                else finish(request, response.optString("value"))
            } catch (_: IOException) {
                val error = if (request.action == "previewFolder") R.string.no_legacy_folder else R.string.no_document
                finish(request, activity.getString(error), true)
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
