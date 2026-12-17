package contact.yh.utautts

internal object ExportNames {
    private const val maxNameLength = 120
    private const val forbidden = "\\/:*?\"<>|"

    fun sanitize(rawName: String): String {
        val base = rawName.substringAfterLast('/').substringAfterLast('\\')
        val cleaned = buildString {
            for (ch in base) {
                when {
                    ch.code < 0x20 || ch.code == 0x7f -> append('_')
                    forbidden.indexOf(ch) >= 0 -> append('_')
                    else -> append(ch)
                }
            }
        }.trim().trimEnd('.').trim()
        if (cleaned.isEmpty() || cleaned == "." || cleaned == "..") {
            return "utautts.wav"
        }
        return truncate(cleaned, maxNameLength)
    }

    fun numbered(name: String, index: Int): String {
        if (index <= 0) return name
        val dot = name.lastIndexOf('.')
        return if (dot > 0) {
            name.substring(0, dot) + " (" + index + ")" + name.substring(dot)
        } else {
            name + " (" + index + ")"
        }
    }

    fun extension(name: String): String {
        val dot = name.lastIndexOf('.')
        return if (dot >= 0 && dot < name.length - 1) name.substring(dot + 1).lowercase() else ""
    }

    fun mimeType(name: String): String = when (extension(name)) {
        "wasm" -> "application/wasm"
        "js", "mjs" -> "application/javascript"
        "html", "htm" -> "text/html"
        "css" -> "text/css"
        "json", "utautts" -> "application/json"
        "txt", "lab" -> "text/plain"
        "svg" -> "image/svg+xml"
        "png" -> "image/png"
        "jpg", "jpeg" -> "image/jpeg"
        "gif" -> "image/gif"
        "bmp" -> "image/bmp"
        "ico" -> "image/x-icon"
        "otf" -> "font/otf"
        "ttf" -> "font/ttf"
        "woff2" -> "font/woff2"
        "wav" -> "audio/wav"
        "mp3" -> "audio/mpeg"
        "zip" -> "application/zip"
        else -> "application/octet-stream"
    }

    private fun truncate(name: String, limit: Int): String {
        if (name.length <= limit) return name
        val dot = name.lastIndexOf('.')
        val extension = if (dot > 0 && name.length - dot <= 16) name.substring(dot) else ""
        val stem = if (extension.isEmpty()) name else name.substring(0, dot)
        val room = (limit - extension.length).coerceAtLeast(1)
        return stem.take(room).trimEnd() + extension
    }
}
