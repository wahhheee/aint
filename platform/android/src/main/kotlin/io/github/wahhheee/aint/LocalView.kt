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
import java.util.concurrent.atomic.AtomicLong
import org.json.JSONObject

internal const val ORIGIN = "https://aint.invalid"
private val nextId = AtomicLong()
private val pagePath = Regex("""^/(studio|settings|(?:settings|edit|works|play)/[^/]+)?$""")

internal fun isPage(raw: String): Boolean {
    if (!raw.startsWith("$ORIGIN/")) return false
    val uri = raw.toUri()
    return uri.authority == "aint.invalid" && pagePath.matches(uri.path ?: "")
}

/** 消息端口仅交给固定来源的顶层文档。离开页面时关闭旧端口，热重建不复用上一页的订阅。 */
internal class LocalView(
    val engine: Engine,
    private val onAction: (JSONObject) -> Unit,
    private val onDisconnected: () -> Unit,
    private val onGone: () -> Unit,
) : WebViewClient() {
    var id = 0L
        private set
    private var port: WebMessagePort? = null

    override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
        // 内部页面使用 History API，禁止作品内容把文档导航到任意 URL。
        return !request.isForMainFrame || !isPage(request.url.toString())
    }

    override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse {
        val url = request.url.toString()
        if (!url.startsWith("$ORIGIN/") || request.method != "GET" ||
            (request.isForMainFrame && !isPage(url))) {
            return WebResourceResponse("text/plain", "utf-8", 403, "Forbidden", emptyMap(), null)
        }
        return try {
            val frame = engine.request(JSONObject().put("kind", "resource").put("value", url))
            val status = frame.header.getInt("status")
            val headers = frame.header.optString("value").lineSequence().filter { it.contains(": ") }
                .associate { it.substringBefore(": ") to it.substringAfter(": ") }
            val mime = headers["Content-Type"]?.substringBefore(';') ?: "application/octet-stream"
            WebResourceResponse(mime, "utf-8", status, if (status == 200) "OK" else "Error",
                headers, frame.resource ?: frame.data.inputStream())
        } catch (_: Exception) {
            WebResourceResponse("text/plain", "utf-8", 503, "Unavailable", emptyMap(), null)
        }
    }

    override fun onPageStarted(view: WebView, url: String, favicon: Bitmap?) { disconnect() }

    override fun onPageFinished(view: WebView, url: String) {
        if (port != null || view.url != url || !isPage(url)) return
        val ports = view.createWebMessageChannel()
        val token = nextId.incrementAndGet()
        id = token
        engine.attach(this)
        port = ports[0]
        ports[0].setWebMessageCallback(object : WebMessagePort.WebMessageCallback() {
            override fun onMessage(channel: WebMessagePort, message: WebMessage) {
                if (token != id) return
                val text = message.data ?: return
                when (text.firstOrNull()) {
                    '!' -> engine.post(Frame("message", token, text.substring(1).toByteArray()))
                    '@' -> runCatching { JSONObject(text.substring(1)) }.getOrNull()?.let(onAction)
                }
            }
        })
        view.postWebMessage(WebMessage("aint:connect", arrayOf(ports[1])), ORIGIN.toUri())
    }

    fun deliver(data: String) { port?.postMessage(WebMessage(data)) }

    fun disconnected() { onDisconnected() }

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
        if (id != 0L) engine.detach(this)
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
