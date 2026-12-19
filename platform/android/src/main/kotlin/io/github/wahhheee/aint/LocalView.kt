package io.github.wahhheee.aint

import android.graphics.Bitmap
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebMessage
import android.webkit.WebMessagePort
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.core.net.toUri
import androidx.lifecycle.LifecycleCoroutineScope
import java.io.ByteArrayInputStream
import java.util.concurrent.atomic.AtomicLong
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

internal const val ORIGIN = "https://aint.invalid"
private val nextId = AtomicLong()

/** 消息端口仅交给固定来源的顶层文档。离开页面时关闭旧端口，热重建不复用上一页的订阅。 */
internal class LocalView(
    private val scope: LifecycleCoroutineScope,
    private val onAction: (JSONObject) -> Unit,
    private val onGone: () -> Unit,
) : WebViewClient() {
    var id = 0L
        private set
    private var port: WebMessagePort? = null

    override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
        // 内部页面使用 History API，禁止作品内容把文档导航到任意 URL。
        return !request.isForMainFrame || !Engine.isPage(request.url.toString().toByteArray())
    }

    override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse {
        val url = request.url.toString()
        if (!url.startsWith("$ORIGIN/") || request.method != "GET" ||
            (request.isForMainFrame && !Engine.isPage(url.toByteArray()))) {
            return WebResourceResponse("text/plain", "utf-8", 403, "Forbidden", emptyMap(), null)
        }
        val bytes = Engine.resource(url.toByteArray())
        val end = bytes.indexOf(10)
        val header = JSONObject(bytes.decodeToString(0, end))
        val status = header.getInt("status")
        val mime = header.getString("type").substringBefore(';').ifEmpty { "application/octet-stream" }
        val headers = mutableMapOf(
            "Cache-Control" to header.getString("cache").ifEmpty { "no-store" },
            "X-Content-Type-Options" to "nosniff",
        )
        header.getString("csp").takeIf { it.isNotEmpty() }?.let { headers["Content-Security-Policy"] = it }
        val data = ByteArrayInputStream(bytes, end + 1, bytes.size - end - 1)
        return WebResourceResponse(mime, "utf-8", status, if (status == 200) "OK" else "Error", headers, data)
    }

    override fun onPageStarted(view: WebView, url: String, favicon: Bitmap?) { disconnect() }

    override fun onPageFinished(view: WebView, url: String) {
        if (port != null || view.url != url || !Engine.isPage(url.toByteArray())) return
        val ports = view.createWebMessageChannel()
        val token = nextId.incrementAndGet()
        id = token
        Engine.attach(token)
        port = ports[0]
        ports[0].setWebMessageCallback(object : WebMessagePort.WebMessageCallback() {
            override fun onMessage(channel: WebMessagePort, message: WebMessage) {
                if (token != id) return
                val text = message.data ?: return
                when (text.firstOrNull()) {
                    '!' -> Engine.post(token, text.substring(1).toByteArray())
                    '@' -> runCatching { JSONObject(text.substring(1)) }.getOrNull()?.let(onAction)
                }
            }
        })
        view.postWebMessage(WebMessage("aint:connect", arrayOf(ports[1])), ORIGIN.toUri())
        scope.launch(Dispatchers.IO) {
            while (true) {
                val data = Engine.next(token)
                if (data.isEmpty()) break
                val frame = WebMessage(data.decodeToString())
                withContext(Dispatchers.Main) { if (token == id) port?.postMessage(frame) }
            }
        }
    }

    fun reply(id: Int, body: String = "", error: Boolean = false) {
        val data = JSONObject().put("id", id).put("op", if (error) "error" else "response").put("body", body)
        port?.postMessage(WebMessage(data.toString()))
    }

    fun back(): Boolean {
        val target = port ?: return false
        target.postMessage(WebMessage("""{"op":"command","body":"back"}"""))
        return true
    }

    fun disconnect() {
        if (id != 0L) Engine.detach(id)
        id = 0
        port?.close()
        port = null
    }

    override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
        disconnect()
        onGone()
        return true
    }
}
