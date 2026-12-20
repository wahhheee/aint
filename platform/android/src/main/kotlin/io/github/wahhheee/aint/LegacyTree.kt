package io.github.wahhheee.aint

import android.content.ContentResolver
import android.net.Uri
import android.provider.DocumentsContract
import android.provider.DocumentsContract.Document
import java.io.IOException
import java.io.OutputStream
import java.util.zip.Deflater
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream

/** 只使用用户本次授予的树 URI。按目录查询，避免每个附件都跨进程单独获取名称和类型。 */
internal class LegacyTree(private val resolver: ContentResolver, private val tree: Uri) {
    private data class Entry(val id: String, val name: String, val directory: Boolean, val size: Long?)
    private val columns = arrayOf(
        Document.COLUMN_DOCUMENT_ID, Document.COLUMN_DISPLAY_NAME, Document.COLUMN_MIME_TYPE, Document.COLUMN_SIZE,
    )
    private val seen = mutableSetOf<String>()
    private val buffer = ByteArray(128 shl 10)
    private var remaining = 8L shl 30
    private var count = 0

    fun write(out: OutputStream) {
        try {
            val root = DocumentsContract.getTreeDocumentId(tree)
            // 不在共享存储创建压缩包。跳过访问密钥、日志、缓存和历史备份，空的稿件目录也要保留。
            ZipOutputStream(out).use { zip ->
                zip.setLevel(Deflater.BEST_SPEED)
                visit(zip, root, "", 0)
            }
        } catch (ex: RuntimeException) {
            // 部分文档提供方以运行时异常报告权限失效、树中断或不支持的查询。
            throw IOException(null, ex)
        }
    }

    private fun children(id: String, root: Boolean): List<Entry> {
        val uri = DocumentsContract.buildChildDocumentsUriUsingTree(tree, id)
        val entries = mutableListOf<Entry>()
        val cursor = resolver.query(uri, columns, null, null, null) ?: throw IOException()
        cursor.use {
            if (it.extras.getBoolean(DocumentsContract.EXTRA_LOADING) ||
                it.extras.getString(DocumentsContract.EXTRA_ERROR) != null
            ) throw IOException()
            while (it.moveToNext()) {
                val name = it.getString(1) ?: throw IOException()
                if (root && name != "aint.db" && name != "aint.db-wal" && name != "blobs" && name != "drafts") continue
                if (++count > 200_000 || name.isEmpty() || name == "." || name == ".." ||
                    name.any { c -> c == '/' || c == '\\' || c == ':' || c == '\u0000' }
                ) throw IOException()
                val dir = it.getString(2) == Document.MIME_TYPE_DIR
                if (root && dir != (name == "blobs" || name == "drafts")) throw IOException()
                entries.add(Entry(it.getString(0), name, dir, if (it.isNull(3)) null else it.getLong(3)))
            }
        }
        return entries
    }

    private fun visit(zip: ZipOutputStream, id: String, prefix: String, depth: Int) {
        if (depth > 18 || !seen.add(id)) throw IOException()
        val entries = children(id, depth == 0)
        if (depth == 0 && entries.none { it.name == "aint.db" }) throw IOException()
        for (entry in entries) {
            val name = prefix + entry.name
            if (entry.directory) {
                zip.putNextEntry(ZipEntry("$name/"))
                zip.closeEntry()
                visit(zip, entry.id, "$name/", depth + 1)
                continue
            }
            val uri = DocumentsContract.buildDocumentUriUsingTree(tree, entry.id)
            zip.putNextEntry(ZipEntry(name))
            resolver.readDocument(uri).use { input ->
                var total = 0L
                while (true) {
                    val n = input.read(buffer)
                    if (n < 0) break
                    remaining -= n
                    if (remaining < 0) throw IOException()
                    zip.write(buffer, 0, n)
                    total += n
                }
                if (entry.size != null && entry.size >= 0 && total != entry.size) throw IOException()
            }
            zip.closeEntry()
        }
    }
}
