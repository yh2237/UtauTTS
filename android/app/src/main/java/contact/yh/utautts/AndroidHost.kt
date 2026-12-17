package contact.yh.utautts

import android.content.ClipData
import android.content.ContentResolver
import android.content.ContentValues
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.util.Base64
import android.util.Log
import android.webkit.JavascriptInterface
import android.widget.Toast
import androidx.core.content.FileProvider
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.io.OutputStream
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap

class AndroidHost(private val activity: MainActivity) {
    private class PendingSave(val file: File, val stream: OutputStream, val name: String)

    private val pending = ConcurrentHashMap<String, PendingSave>()

    private data class SavedFile(val name: String, val uri: Uri, val mime: String, val location: String)

    @JavascriptInterface
    fun beginSave(rawName: String): String {
        val name = ExportNames.sanitize(rawName)
        val dir = File(activity.cacheDir, "pending-save")
        if (!dir.exists() && !dir.mkdirs()) {
            throw IOException("cannot create pending directory")
        }
        val token = UUID.randomUUID().toString()
        val file = File(dir, token)
        val stream = FileOutputStream(file)
        pending[token] = PendingSave(file, stream, name)
        return token
    }

    @JavascriptInterface
    fun writeSaveChunk(token: String, base64Chunk: String) {
        val entry = pending[token] ?: throw IOException("unknown save token")
        val bytes = Base64.decode(base64Chunk, Base64.DEFAULT)
        synchronized(entry) {
            entry.stream.write(bytes)
        }
    }

    @JavascriptInterface
    fun finishSave(token: String) {
        val entry = pending.remove(token) ?: throw IOException("unknown save token")
        try {
            entry.stream.close()
            val saved = publish(entry)
            runOnUiThread {
                Toast.makeText(activity, activity.getString(R.string.save_done_title) + ": " + saved.name, Toast.LENGTH_SHORT).show()
                activity.showSavedDialog(saved.name, saved.location, saved.uri, saved.mime)
            }
        } catch (error: Exception) {
            Log.e(TAG, "save failed", error)
            runOnUiThread {
                activity.showSaveErrorDialog(error.message ?: error.javaClass.simpleName)
            }
        } finally {
            entry.file.delete()
        }
    }

    @JavascriptInterface
    fun abortSave(token: String) {
        val entry = pending.remove(token) ?: return
        try {
            entry.stream.close()
        } catch (_: IOException) {
        }
        entry.file.delete()
    }

    @JavascriptInterface
    fun openExternal(url: String) {
        runOnUiThread { activity.openExternalUrl(url) }
    }

    @JavascriptInterface
    fun setDarkMode(dark: Boolean) {
        runOnUiThread { activity.applySystemBarTheme(dark) }
    }

    @JavascriptInterface
    fun log(message: String) {
        Log.i(TAG + "JS", message)
    }

    private fun publish(entry: PendingSave): SavedFile {
        val mime = ExportNames.mimeType(entry.name)
        val saved = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            try {
                publishToDownloads(entry, mime)
            } catch (error: Exception) {
                Log.w(TAG, "MediaStore save failed; using app storage", error)
                publishToAppStorage(entry, mime)
            }
        } else {
            publishToAppStorage(entry, mime)
        }
        entry.file.delete()
        return saved
    }

    private fun publishToDownloads(entry: PendingSave, mime: String): SavedFile {
        val resolver = activity.contentResolver
        val relativeDir = Environment.DIRECTORY_DOWNLOADS + "/" + EXPORT_FOLDER + "/"
        val displayName = uniqueMediaStoreName(relativeDir, entry.name)
        val values = ContentValues().apply {
            put(MediaStore.MediaColumns.DISPLAY_NAME, displayName)
            put(MediaStore.MediaColumns.MIME_TYPE, mime)
            put(MediaStore.MediaColumns.RELATIVE_PATH, relativeDir)
            put(MediaStore.MediaColumns.IS_PENDING, 1)
        }
        val collection = MediaStore.Downloads.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY)
        val uri = resolver.insert(collection, values) ?: throw IOException("MediaStore insert failed")
        try {
            val output = resolver.openOutputStream(uri) ?: throw IOException("MediaStore output failed")
            output.use { out -> entry.file.inputStream().use { input -> input.copyTo(out) } }
            values.clear()
            values.put(MediaStore.MediaColumns.IS_PENDING, 0)
            resolver.update(uri, values, null, null)
        } catch (error: Exception) {
            try {
                resolver.delete(uri, null, null)
            } catch (_: Exception) {
            }
            throw error
        }
        val location = Environment.DIRECTORY_DOWNLOADS + "/" + EXPORT_FOLDER + "/" + displayName
        Log.i(TAG, "saved via MediaStore: $uri ($location)")
        return SavedFile(displayName, uri, mime, location)
    }

    private fun uniqueMediaStoreName(relativeDir: String, wanted: String): String {
        val resolver = activity.contentResolver
        val collection = MediaStore.Downloads.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY)
        for (index in 0 until 1000) {
            val candidate = ExportNames.numbered(wanted, index)
            val projection = arrayOf(MediaStore.MediaColumns._ID)
            val selection = MediaStore.MediaColumns.RELATIVE_PATH + "=? AND " + MediaStore.MediaColumns.DISPLAY_NAME + "=?"
            val exists = resolver.query(collection, projection, selection, arrayOf(relativeDir, candidate), null)?.use { cursor ->
                cursor.moveToFirst()
            } ?: false
            if (!exists) return candidate
        }
        return ExportNames.numbered(wanted, (System.currentTimeMillis() % 100000).toInt())
    }

    private fun publishToAppStorage(entry: PendingSave, mime: String): SavedFile {
        val baseDir = activity.getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS) ?: activity.filesDir
        val dir = File(baseDir, EXPORT_FOLDER)
        if (!dir.exists() && !dir.mkdirs()) {
            throw IOException("cannot create export directory")
        }
        var target = File(dir, entry.name)
        for (index in 1 until 1000) {
            if (!target.exists()) break
            target = File(dir, ExportNames.numbered(entry.name, index))
        }
        entry.file.inputStream().use { input -> target.outputStream().use { output -> input.copyTo(output) } }
        val uri = FileProvider.getUriForFile(activity, activity.packageName + ".fileprovider", target)
        Log.i(TAG, "saved via app storage: $uri (${target.absolutePath})")
        return SavedFile(target.name, uri, mime, target.absolutePath)
    }

    private fun runOnUiThread(block: () -> Unit) {
        activity.runOnUiThread {
            if (!activity.isFinishing && !activity.isDestroyed) block()
        }
    }

    companion object {
        private const val TAG = "UtauTTSHost"
        private const val EXPORT_FOLDER = "UtauTTS"

        fun shareIntent(resolver: ContentResolver, uri: Uri, mime: String, name: String, title: String): Intent {
            val send = Intent(Intent.ACTION_SEND).apply {
                type = mime
                putExtra(Intent.EXTRA_STREAM, uri)
                clipData = ClipData.newUri(resolver, name, uri)
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
            return Intent.createChooser(send, title).apply {
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
        }
    }
}
