package contact.yh.utautts

import android.content.Context
import android.content.res.AssetManager
import android.webkit.WebResourceResponse
import androidx.webkit.WebViewAssetLoader
import java.io.IOException

class AssetPathHandler(private val context: Context) : WebViewAssetLoader.PathHandler {
    override fun handle(path: String): WebResourceResponse? {
        val assetPath = path.trimStart('/')
        if (assetPath.isEmpty() || assetPath.split('/').any { it == ".." }) {
            return null
        }
        val stream = try {
            context.assets.open(assetPath, AssetManager.ACCESS_STREAMING)
        } catch (_: IOException) {
            return null
        }
        val mime = ExportNames.mimeType(assetPath)
        val encoding = if (isText(mime)) "utf-8" else null
        return WebResourceResponse(
            mime,
            encoding,
            200,
            "OK",
            mapOf("Cache-Control" to "no-cache"),
            stream,
        )
    }

    companion object {
        fun isText(mime: String): Boolean =
            mime.startsWith("text/") || mime == "application/javascript" || mime == "application/json" ||
                mime == "image/svg+xml"
    }
}
