package io.github.wahhheee.aint

import android.content.Context
import java.io.File

/** 引擎只保留应用私有路径。重建 Activity 时沿用运行中的数据库连接。 */
internal object Engine {
    init { System.loadLibrary("aint") }

    @Synchronized
    fun open(context: Context) {
        val failure = start(
            File(context.noBackupFilesDir, "aint-data").path.toByteArray(),
            File(context.applicationInfo.nativeLibraryDir, "libaintworker.so").path.toByteArray(),
            context.cacheDir.path.toByteArray(),
            BuildConfig.DEMO,
        )
        check(failure.isEmpty()) { failure.decodeToString() }
    }

    private external fun start(root: ByteArray, worker: ByteArray, tmp: ByteArray, demo: Boolean): ByteArray
    external fun isPage(url: ByteArray): Boolean
    external fun resource(url: ByteArray): ByteArray
    external fun attach(id: Long)
    external fun detach(id: Long)
    external fun post(id: Long, data: ByteArray)
    external fun next(id: Long): ByteArray
    external fun document(id: Long, action: ByteArray, value: ByteArray, fd: Int): ByteArray
    external fun background()
}
