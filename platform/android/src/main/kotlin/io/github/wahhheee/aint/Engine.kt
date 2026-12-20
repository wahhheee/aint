package io.github.wahhheee.aint

import android.content.Context
import android.os.Handler
import android.os.Looper
import android.system.Os
import android.system.OsConstants
import java.io.DataInputStream
import java.io.DataOutputStream
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.util.concurrent.CompletableFuture
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ExecutionException
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch
import org.json.JSONObject

internal data class Frame(val header: JSONObject, val data: ByteArray = EMPTY, val resource: InputStream? = null) {
    constructor(kind: String, page: Long, data: ByteArray = EMPTY) :
        this(JSONObject().put("kind", kind).put("page", page), data)
    companion object { val EMPTY = byteArrayOf() }
}

/** 应用进程内只有一条核心连接。Activity 重建只更换页面接收器，标准输入关闭时子进程回收数据库连接。 */
internal class Engine private constructor(private val process: Process, private val cache: File) {
    companion object {
        private var shared: Engine? = null
        private const val MAX_HEADER = 256 shl 10
        private const val MAX_DATA = 256 shl 20

        @Synchronized
        fun open(context: Context): Engine {
            shared?.takeIf { it.failure == null && it.process.isAlive }?.let { return it }
            val command = File(context.applicationInfo.nativeLibraryDir, "libaint.so")
            val dir = File(context.noBackupFilesDir, "aint-data")
            val pageSize = Os.sysconf(OsConstants._SC_PAGESIZE)
            val builder = ProcessBuilder(command.path, dir.path, pageSize.toString(),
                if (BuildConfig.DEMO) "demo" else "normal")
            builder.environment()["TMPDIR"] = context.cacheDir.path
            val engine = Engine(builder.start(), context.cacheDir)
            engine.start()
            shared = engine
            return engine
        }
    }

    private class Request(val output: OutputStream?) {
        val result = CompletableFuture<Frame>()
        var error: IOException? = null
    }

    private val main = Handler(Looper.getMainLooper())
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val messages = Channel<Frame>(128)
    private val input = DataInputStream(process.inputStream.buffered())
    private val output = DataOutputStream(process.outputStream.buffered())
    private val sequence = AtomicInteger()
    private val requests = ConcurrentHashMap<Int, Request>()
    @Volatile private var failure: IOException? = null
    // 仅在主线程持有当前页面。旧进程退出和旧页面回调不能关闭新页面。
    private var client: LocalView? = null

    private fun start() {
        // 不能让子进程的日志填满 stderr。只记录就绪前的简短原因，不转发调试数据给界面。
        val diagnostics = StringBuffer()
        val log = thread(isDaemon = true, name = "aint-log") {
            try {
                process.errorStream.bufferedReader().useLines { lines ->
                    for (line in lines) if (diagnostics.length < 2048) diagnostics.appendLine(line.take(512))
                }
            } catch (_: IOException) { }
        }
        try {
            val ready = read().header
            if (ready.optString("kind") != "ready" || ready.optString("value") != "4") {
                throw IOException("应用与核心的协议版本不同")
            }
        } catch (ex: Exception) {
            process.destroy()
            log.join(500)
            throw IOException(diagnostics.toString().trim().ifEmpty { "无法启动本机核心" }, ex)
        }
        scope.launch {
            try {
                for (frame in messages) write(frame)
            } catch (ex: IOException) { fail(ex) }
        }
        scope.launch {
            try {
                while (true) dispatch(read())
            } catch (ex: Exception) { fail(IOException("本机核心已退出，请重新打开应用", ex)) }
        }
    }

    private fun read(): Frame {
        val header = Integer.reverseBytes(input.readInt())
        val length = Integer.reverseBytes(input.readInt())
        if (header !in 1..MAX_HEADER || length !in 0..MAX_DATA) throw IOException("本机核心的消息长度无效")
        val meta = JSONObject(ByteArray(header).also { input.readFully(it) }.decodeToString())
        if (length > 2 shl 20 && meta.optString("kind") == "resource") {
            val stream = readAsset(length)
            if (stream == null) meta.put("status", 507)
            return Frame(meta, resource = stream)
        }
        return Frame(meta, ByteArray(length).also { input.readFully(it) })
    }

    // 多张大图并发加载时不能让每个 WebResourceResponse 都占用几十 MB 的 Java 堆。
    // 两个文件描述符打开后立即移除文件名，由 WebView 关闭读端时释放空间。
    private fun readAsset(length: Int): InputStream? {
        var remaining = length
        var source: InputStream? = null
        try {
            val file = File.createTempFile("asset-", ".tmp", cache)
            try {
                file.outputStream().use { sink ->
                    source = file.inputStream()
                    if (!file.delete()) throw IOException("无法创建临时素材")
                    val buffer = ByteArray(128 shl 10)
                    while (remaining > 0) {
                        val count = input.read(buffer, 0, minOf(remaining, buffer.size))
                        if (count < 0) throw IOException("素材传输中断")
                        remaining -= count
                        sink.write(buffer, 0, count)
                    }
                }
            } finally { if (file.exists()) file.delete() }
            return source
        } catch (_: IOException) {
            source?.close()
            // 存储空间不足时丢弃剩余数据，下一帧仍能正常读取。
            val buffer = ByteArray(32 shl 10)
            while (remaining > 0) {
                val count = minOf(remaining, buffer.size)
                input.readFully(buffer, 0, count)
                remaining -= count
            }
            return null
        }
    }

    // 文件读写和资源请求在工作线程直接发送。UI 消息由独立队列串行发送，双方只在写入一帧时互斥。
    private fun write(frame: Frame) {
        val header = frame.header.toString().toByteArray()
        if (header.size > MAX_HEADER || frame.data.size > MAX_DATA) throw IOException("本机请求过大")
        synchronized(output) {
            output.writeInt(Integer.reverseBytes(header.size))
            output.writeInt(Integer.reverseBytes(frame.data.size))
            output.write(header)
            output.write(frame.data)
            output.flush()
        }
    }

    private fun dispatch(frame: Frame) {
        val kind = frame.header.getString("kind")
        if (kind == "message") {
            val page = frame.header.optLong("page")
            val text = frame.data.decodeToString()
            main.post { client?.takeIf { it.id == page }?.deliver(text) }
            return
        }
        val request = requests[frame.header.getInt("id")]
        if (request == null) {
            frame.resource?.close()
            return
        }
        when (kind) {
            "data" -> if (request.error == null) {
                try {
                    val stream = request.output ?: throw IOException("未选择导出位置")
                    stream.write(frame.data)
                } catch (ex: IOException) {
                    // 供应商写入失败也须读完文件的尾帧，保持其他请求能继续通信。
                    request.error = ex
                }
            }
            "resource", "document", "web", "update" -> {
                val error = request.error
                if (error != null) request.result.completeExceptionally(error)
                else if (!request.result.complete(frame)) frame.resource?.close()
            }
            else -> throw IOException("不支持的响应类型")
        }
    }

    private fun fail(ex: IOException) {
        synchronized(this) {
            if (failure != null) return
            failure = ex
        }
        requests.values.forEach { it.result.completeExceptionally(ex) }
        messages.close()
        scope.cancel()
        main.post {
            WebService.detached(this)
            client?.disconnected()
        }
        process.destroy()
    }

    fun attach(view: LocalView) {
        client = view
        if (failure != null) main.post { if (client === view) view.disconnected() }
        else post(Frame("attach", view.id))
    }

    fun detach(view: LocalView) {
        if (client !== view) return
        client = null
        post(Frame("detach", view.id))
    }

    fun post(frame: Frame) {
        if (!messages.trySend(frame).isSuccess && failure == null) {
            scope.launch { fail(IOException("核心消息队列已满")) }
        }
    }

    fun request(
        header: JSONObject,
        destination: OutputStream? = null,
        source: ((OutputStream) -> Unit)? = null,
    ): Frame {
        val id = sequence.incrementAndGet()
        val request = Request(destination)
        requests[id] = request
        try {
            failure?.let { throw it }
            write(Frame(header.put("id", id)))
            if (source != null) upload(id, source, request)
            return request.result.get()
        } catch (ex: ExecutionException) {
            throw IOException("本机请求中断", ex.cause)
        } finally {
            requests.remove(id)
        }
    }

    private class UploadStopped : IOException()

    // 普通文件和系统目录的 ZIP 流共用传输通道。核心提前拒绝时停止读取文档，仍发送尾帧。
    private fun upload(id: Int, source: (OutputStream) -> Unit, request: Request) {
        val part = JSONObject().put("kind", "data").put("id", id)
        val end = JSONObject().put("kind", "end").put("id", id)
        val sink = object : OutputStream() {
            override fun write(b: Int) = write(byteArrayOf(b.toByte()), 0, 1)
            override fun write(bytes: ByteArray, off: Int, len: Int) {
                if (request.result.isDone) throw UploadStopped()
                val body = if (off == 0 && len == bytes.size) bytes else bytes.copyOfRange(off, off + len)
                this@Engine.write(Frame(part, body))
            }
        }.buffered(128 shl 10)
        try {
            source(sink)
            sink.close()
        } catch (_: UploadStopped) {
            // 真正的错误由核心响应返回。
        } catch (ex: Exception) {
            end.put("error", "canceled")
            throw ex
        } finally { write(Frame(end)) }
    }
}
