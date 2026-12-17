package contact.yh.utautts

import android.annotation.SuppressLint
import android.app.Activity
import android.app.AlertDialog
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.util.Log
import android.view.ViewGroup
import android.webkit.ConsoleMessage
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.webkit.WebViewAssetLoader
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature

class MainActivity : ComponentActivity() {
    private lateinit var root: FrameLayout
    private lateinit var webView: WebView
    private val host by lazy { AndroidHost(this) }
    private var fileChooserCallback: ValueCallback<Array<Uri>>? = null
    private var bridgeInjected = false

    private val assetLoader: WebViewAssetLoader by lazy {
        WebViewAssetLoader.Builder()
            .setDomain(APP_HOST)
            .addPathHandler("/assets/", AssetPathHandler(this))
            .build()
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        window.statusBarColor = Color.TRANSPARENT
        window.navigationBarColor = Color.TRANSPARENT
        WindowCompat.getInsetsController(window, window.decorView).apply {
            isAppearanceLightStatusBars = true
            isAppearanceLightNavigationBars = true
        }

        val versionName = try {
            packageManager.getPackageInfo(packageName, 0).versionName
        } catch (_: Exception) {
            "unknown"
        }
        Log.i(TAG, "Starting UtauTTS $versionName on Android ${Build.VERSION.RELEASE} (SDK ${Build.VERSION.SDK_INT})")
        WebView.getCurrentWebViewPackage()?.let { pkg ->
            Log.i(TAG, "WebView package ${pkg.packageName} ${pkg.versionName}")
        }

        root = FrameLayout(this)
        webView = WebView(this)
        root.addView(webView, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        setContentView(root)
        applySystemBarTheme(false)

        ViewCompat.setOnApplyWindowInsetsListener(root) { view, insets ->
            val bars = insets.getInsets(
                WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout(),
            )
            val ime = insets.getInsets(WindowInsetsCompat.Type.ime())
            view.setPadding(bars.left, bars.top, bars.right, maxOf(bars.bottom, ime.bottom))
            WindowInsetsCompat.CONSUMED
        }

        webView.setBackgroundColor(0xFFF6F6F6.toInt())
        if ((applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE) != 0) {
            WebView.setWebContentsDebuggingEnabled(true)
        }

        webView.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            mediaPlaybackRequiresUserGesture = false
            javaScriptCanOpenWindowsAutomatically = false
            setSupportMultipleWindows(false)
            allowFileAccess = false
            allowContentAccess = true
            setSupportZoom(false)
            builtInZoomControls = false
            displayZoomControls = false
            textZoom = 100
            loadsImagesAutomatically = true
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                forceDark = WebSettings.FORCE_DARK_OFF
            }
        }

        webView.addJavascriptInterface(host, "AndroidHost")
        webView.webViewClient = createWebViewClient()
        webView.webChromeClient = createChromeClient()

        installDocumentBridge()
        webView.loadUrl("https://$APP_HOST/assets/site/index.html?mobile=1")
    }

    private fun installDocumentBridge() {
        val script = assets.open("host-bridge.js").bufferedReader(Charsets.UTF_8).use { it.readText() }
        if (WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) {
            WebViewCompat.addDocumentStartJavaScript(webView, script, setOf("https://$APP_HOST"))
            bridgeInjected = true
        }
    }

    private fun injectBridgeFallback() {
        if (bridgeInjected) return
        val script = assets.open("host-bridge.js").bufferedReader(Charsets.UTF_8).use { it.readText() }
        webView.evaluateJavascript(script, null)
        bridgeInjected = true
    }

    private fun createWebViewClient(): WebViewClient = object : WebViewClient() {
        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
            return assetLoader.shouldInterceptRequest(request.url)
        }

        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            val url = request.url
            if (url.host == APP_HOST) return false
            if (url.scheme == "http" || url.scheme == "https") {
                openExternalUrl(url.toString())
            }
            return true
        }

        override fun onPageStarted(view: WebView, url: String, favicon: android.graphics.Bitmap?) {
            Log.i(TAG, "page started: $url")
            injectBridgeFallback()
        }

        override fun onPageFinished(view: WebView, url: String) {
            Log.i(TAG, "page finished: $url")
            injectBridgeFallback()
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            if (request.isForMainFrame) {
                Log.e(TAG, "main frame error ${error.errorCode} ${error.description} for ${request.url}")
            } else {
                Log.w(TAG, "resource error ${error.errorCode} ${error.description} for ${request.url}")
            }
        }

        override fun onReceivedHttpError(view: WebView, request: WebResourceRequest, errorResponse: WebResourceResponse) {
            Log.w(TAG, "HTTP ${errorResponse.statusCode} for ${request.url}")
        }

        override fun onRenderProcessGone(view: WebView, detail: android.webkit.RenderProcessGoneDetail): Boolean {
            Log.e(TAG, "WebView renderer gone (crash=${detail.didCrash()}); recreating activity")
            recreate()
            return true
        }
    }

    private fun createChromeClient(): WebChromeClient = object : WebChromeClient() {
        override fun onConsoleMessage(message: ConsoleMessage): Boolean {
            val text = "${message.message()} (${message.sourceId()}:${message.lineNumber()})"
            when (message.messageLevel()) {
                ConsoleMessage.MessageLevel.ERROR -> Log.e(TAG + "Web", text)
                ConsoleMessage.MessageLevel.WARNING -> Log.w(TAG + "Web", text)
                else -> Log.i(TAG + "Web", text)
            }
            return true
        }

        override fun onShowFileChooser(
            webView: WebView,
            filePathCallback: ValueCallback<Array<Uri>>,
            fileChooserParams: FileChooserParams,
        ): Boolean {
            fileChooserCallback?.onReceiveValue(null)
            fileChooserCallback = filePathCallback
            Log.i(TAG, "file chooser requested mode=${fileChooserParams.mode}")
            val multiple = fileChooserParams.mode == FileChooserParams.MODE_OPEN_MULTIPLE
            val intent = Intent(Intent.ACTION_GET_CONTENT).apply {
                addCategory(Intent.CATEGORY_OPENABLE)
                type = "*/*"
                if (multiple) putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true)
            }
            return try {
                startActivityForResult(Intent.createChooser(intent, getString(R.string.choose_file)), REQUEST_FILE_CHOOSER)
                true
            } catch (error: ActivityNotFoundException) {
                fileChooserCallback = null
                filePathCallback.onReceiveValue(null)
                Log.e(TAG, "no file chooser available", error)
                false
            }
        }
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode != REQUEST_FILE_CHOOSER) return
        val callback = fileChooserCallback ?: return
        fileChooserCallback = null
        val result = if (resultCode == Activity.RESULT_OK) {
            WebChromeClient.FileChooserParams.parseResult(resultCode, data)
        } else {
            null
        }
        Log.i(TAG, "file chooser result: ${result?.size ?: 0} file(s)")
        callback.onReceiveValue(result)
    }

    override fun onPause() {
        webView.evaluateJavascript("window.utauttsMediaPause && window.utauttsMediaPause()", null)
        webView.onPause()
        super.onPause()
    }

    override fun onResume() {
        super.onResume()
        webView.onResume()
    }

    override fun onDestroy() {
        fileChooserCallback?.onReceiveValue(null)
        fileChooserCallback = null
        webView.removeJavascriptInterface("AndroidHost")
        webView.destroy()
        super.onDestroy()
    }

    fun applySystemBarTheme(dark: Boolean) {
        val background = if (dark) 0xFF202020.toInt() else 0xFFF6F6F6.toInt()
        window.decorView.setBackgroundColor(background)
        root.setBackgroundColor(background)
        webView.setBackgroundColor(background)
        WindowCompat.getInsetsController(window, window.decorView).apply {
            isAppearanceLightStatusBars = !dark
            isAppearanceLightNavigationBars = !dark
        }
    }

    fun openExternalUrl(rawUrl: String) {
        val uri = Uri.parse(rawUrl)
        if (uri.scheme != "http" && uri.scheme != "https") return
        try {
            startActivity(Intent(Intent.ACTION_VIEW, uri))
        } catch (error: ActivityNotFoundException) {
            Log.w(TAG, "no browser for $rawUrl", error)
            Toast.makeText(this, R.string.no_app_for_action, Toast.LENGTH_SHORT).show()
        }
    }

    fun showSavedDialog(name: String, location: String, uri: Uri, mime: String) {
        AlertDialog.Builder(this)
            .setTitle(R.string.save_done_title)
            .setMessage(location)
            .setPositiveButton(R.string.action_share) { _, _ -> shareSavedFile(name, uri, mime) }
            .setNegativeButton(R.string.action_close, null)
            .show()
    }

    fun showSaveErrorDialog(message: String) {
        AlertDialog.Builder(this)
            .setTitle(R.string.save_failed_title)
            .setMessage(getString(R.string.save_failed_message, message))
            .setPositiveButton(R.string.action_close, null)
            .show()
    }

    private fun shareSavedFile(name: String, uri: Uri, mime: String) {
        try {
            val send = AndroidHost.shareIntent(contentResolver, uri, mime, name, getString(R.string.share_chooser_title))
            startActivity(send)
        } catch (error: ActivityNotFoundException) {
            Log.w(TAG, "no share target", error)
            Toast.makeText(this, R.string.no_app_for_action, Toast.LENGTH_SHORT).show()
        }
    }

    companion object {
        private const val TAG = "UtauTTS"
        private const val APP_HOST = "appassets.androidplatform.net"
        private const val REQUEST_FILE_CHOOSER = 4101
    }
}
