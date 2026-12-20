package io.github.wahhheee.aint

import android.annotation.SuppressLint
import android.app.ActivityManager
import android.app.AlertDialog
import android.app.ApplicationExitInfo
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.res.Configuration
import android.graphics.Color
import android.net.Uri
import android.os.Bundle
import android.os.SystemClock
import android.view.Gravity
import android.view.ViewGroup
import android.view.WindowInsets
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebSettings
import android.webkit.WebView
import android.widget.FrameLayout
import android.widget.ProgressBar
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.addCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.edit
import androidx.core.view.WindowCompat
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

class MainActivity : ComponentActivity() {
    private lateinit var frame: FrameLayout
    private lateinit var progress: ProgressBar
    private var web: WebView? = null
    private var client: LocalView? = null
    private val documents = Documents(this) { client }
    private val network = NetworkAccess(this) { client }
    private val updates = Updates(this) { client }
    private var chooser: ValueCallback<Array<Uri>>? = null
    private val preferences by lazy { getSharedPreferences("window", MODE_PRIVATE) }
    private var renderExit = 0L
    private val loadingTimeout = Runnable { showFailure(getString(R.string.webview_timeout)) }

    private val picker = registerForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris ->
        val valid = uris.filter { it.scheme == "content" }
        chooser?.onReceiveValue(if (valid.isEmpty()) null else valid.toTypedArray())
        chooser = null
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        frame = FrameLayout(this)
        progress = ProgressBar(this)
        frame.setOnApplyWindowInsetsListener { v, insets ->
            val safeArea = WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout() or WindowInsets.Type.ime()
            val padding = insets.getInsets(safeArea)
            v.setPadding(padding.left, padding.top, padding.right, padding.bottom)
            WindowInsets.CONSUMED
        }
        setContentView(frame)
        applyTheme(preferences.getBoolean("dark", resources.configuration.uiMode and
            Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES))
        onBackPressedDispatcher.addCallback(this) {
            if (client?.back() != true) moveTaskToBack(true)
        }
        lifecycleScope.launch {
            val previous = withContext(Dispatchers.IO) {
                runCatching {
                    getSystemService(ActivityManager::class.java)
                        .getHistoricalProcessExitReasons(packageName, 0, 5)
                        .firstOrNull { it.processName == packageName }
                }.getOrNull()
            }
            if (previous?.reason == ApplicationExitInfo.REASON_CRASH_NATIVE &&
                previous.timestamp > preferences.getLong("lastCrash", 0)) {
                preferences.edit { putLong("lastCrash", previous.timestamp) }
                AlertDialog.Builder(this@MainActivity).setTitle(R.string.crash_title)
                    .setMessage(R.string.crash_hint)
                    .setPositiveButton(R.string.continue_open) { _, _ -> start() }
                    .setNegativeButton(R.string.backup_title) { _, _ -> backup() }
                    .setOnCancelListener { finish() }.show()
            } else start()
        }
    }

    private fun backup() {
        startActivity(Intent(this, BackupActivity::class.java))
        finish()
    }

    private fun applyTheme(dark: Boolean) {
        val bars = WindowCompat.getInsetsController(window, frame)
        bars.isAppearanceLightStatusBars = !dark
        bars.isAppearanceLightNavigationBars = !dark
        val paper = if (dark) Color.BLACK else Color.rgb(250, 250, 248)
        frame.setBackgroundColor(paper)
        web?.setBackgroundColor(paper)
    }

    private fun start() {
        frame.removeAllViews()
        frame.addView(progress, FrameLayout.LayoutParams(
            ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.CENTER))
        lifecycleScope.launch {
            try {
                val engine = withContext(Dispatchers.IO) { Engine.open(applicationContext) }
                openView(engine)
            } catch (failure: Exception) {
                showFailure(failure.message ?: getString(R.string.webview_timeout))
            }
        }
    }

    private fun showFailure(reason: String) {
        if (isFinishing || isDestroyed) return
        disposeView()
        AlertDialog.Builder(this).setTitle(R.string.startup_failure)
            .setMessage(reason).setCancelable(false)
            .setPositiveButton(R.string.retry) { _, _ -> start() }
            .setNeutralButton(R.string.backup_title) { _, _ -> backup() }
            .setNegativeButton(R.string.exit) { _, _ -> finish() }.show()
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun openView(engine: Engine) {
        val view = try { WebView(this) } catch (_: RuntimeException) {
            showFailure(getString(R.string.webview_unavailable))
            return
        }
        web = view
        // 旧系统镜像可能仍自带早期 WebView。定制内核没有版本号时以实际加载结果为准。
        val chromium = view.chromiumVersion()?.substringBefore('.')?.toIntOrNull()
        if (chromium != null && chromium < 111) {
            showFailure(getString(R.string.webview_obsolete, chromium))
            return
        }
        view.background = frame.background?.constantState?.newDrawable()
        if (BuildConfig.DEBUG) WebView.setWebContentsDebuggingEnabled(true)
        view.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            allowFileAccess = false
            allowContentAccess = false
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            setSupportZoom(false)
        }
        view.isVerticalScrollBarEnabled = false
        view.overScrollMode = WebView.OVER_SCROLL_NEVER
        val local = LocalView(engine, ::action, { showFailure(getString(R.string.engine_unavailable)) }) {
            disposeView()
            val now = SystemClock.elapsedRealtime()
            val repeated = renderExit != 0L && now - renderExit < 30_000
            renderExit = now
            frame.post {
                if (!isFinishing && !isDestroyed) {
                    if (repeated) showFailure(getString(R.string.webview_timeout))
                    else {
                        Toast.makeText(this, R.string.render_recovery, Toast.LENGTH_SHORT).show()
                        start()
                    }
                }
            }
        }
        client = local
        view.webViewClient = local
        view.webChromeClient = object : WebChromeClient() {
            override fun onShowFileChooser(view: WebView, callback: ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
                chooser?.onReceiveValue(null)
                chooser = callback
                val images = params.acceptTypes.any { it.startsWith("image/") }
                try {
                    picker.launch(arrayOf(if (images) "image/*" else "*/*"))
                } catch (_: ActivityNotFoundException) {
                    chooser = null
                    callback.onReceiveValue(null)
                    Toast.makeText(this@MainActivity, R.string.no_picker, Toast.LENGTH_LONG).show()
                } catch (_: SecurityException) {
                    chooser = null
                    callback.onReceiveValue(null)
                    Toast.makeText(this@MainActivity, R.string.no_document, Toast.LENGTH_LONG).show()
                }
                return true
            }
        }
        frame.addView(view, 0)
        // 仅恢复用户正在写或读的内容。设置页和确认操作不跨进程恢复。
        val route = preferences.getString("route", "")?.takeIf {
            it == "/studio" || it.startsWith("/play/") || it.startsWith("/works/") || it.startsWith("/edit/")
        }.orEmpty()
        frame.postDelayed(loadingTimeout, 30_000)
        view.loadUrl(APP + route)
    }

    private fun WebView.chromiumVersion() =
        Regex("""Chrome/(\d+(?:\.\d+)*)""").find(settings.userAgentString)?.groupValues?.get(1)

    private fun webViewInfo(): String {
        // 在 WebView 创建后查询当前进程加载的提供方。部分定制系统只能读到 Chromium 版本。
        val provider = runCatching { WebView.getCurrentWebViewPackage() }.getOrNull()
        val version = provider?.versionName?.takeIf { it.isNotBlank() }
            ?: web?.chromiumVersion()?.let { "Chromium $it" }
        return listOfNotNull(provider?.packageName, version).joinToString(" ")
    }

    private fun action(message: JSONObject) {
        val value = message.optString("value")
        when (message.optString("action")) {
            "theme" -> {
                val night = value == "dark"
                applyTheme(night)
                preferences.edit { putBoolean("dark", night) }
            }
            "minimize" -> moveTaskToBack(true)
            "webViewInfo" -> client?.reply(message.optInt("id"), webViewInfo())
            "saveRoute" -> preferences.edit { putString("route", value) }
            "ready" -> {
                frame.removeCallbacks(loadingTimeout)
                frame.removeView(progress)
                web?.requestFocus()
            }
            "preview", "previewFolder", "backup", "backupEncrypted", "unlock", "download",
            "restore", "discard", "rollback" -> documents.handle(message)
            "localNetwork", "webStatus", "startWeb", "stopWeb" -> network.handle(message)
            "updateAuto", "updateStatus", "updateCheck", "updateDownload", "updateCancel", "updateInstall", "updatePreference" ->
                updates.handle(message)
        }
    }

    override fun onStart() {
        super.onStart()
        client?.let { it.engine.post(Frame("foreground", it.id)) }
    }

    override fun onResume() {
        super.onResume()
        web?.onResume()
    }

    override fun onPause() {
        web?.onPause()
        super.onPause()
    }

    override fun onStop() {
        if (!isChangingConfigurations) client?.let { it.engine.post(Frame("background", it.id)) }
        super.onStop()
    }

    private fun disposeView() {
        frame.removeCallbacks(loadingTimeout)
        chooser?.onReceiveValue(null)
        chooser = null
        client?.disconnect()
        client = null
        web?.let {
            frame.removeView(it)
            it.destroy()
        }
        web = null
    }

    override fun onDestroy() {
        disposeView()
        super.onDestroy()
    }
}
