package contact.yh.utautts

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ExportNamesTest {
    @Test
    fun sanitizeRemovesPathSegmentsAndReservedCharacters() {
        assertEquals("utautts.wav", ExportNames.sanitize("../../utautts.wav"))
        assertEquals("utautts.wav", ExportNames.sanitize("..\\..\\utautts.wav"))
        assertEquals("b_c_d_e_f.wav", ExportNames.sanitize("a/b:c*d?e\"f.wav"))
        assertEquals("a_b_c_d.wav", ExportNames.sanitize("a:b*c?d.wav"))
        assertEquals("こんにちは_テスト.wav", ExportNames.sanitize("  こんにちは_テスト.wav... "))
    }

    @Test
    fun sanitizeFallsBackWhenNameIsBlankOrDotOnly() {
        assertEquals("utautts.wav", ExportNames.sanitize(""))
        assertEquals("utautts.wav", ExportNames.sanitize("   "))
        assertEquals("utautts.wav", ExportNames.sanitize("."))
        assertEquals("utautts.wav", ExportNames.sanitize(".."))
    }

    @Test
    fun sanitizeKeepsExtensionWhenTruncating() {
        val sanitized = ExportNames.sanitize("あ".repeat(200) + ".wav")
        assertTrue(sanitized.endsWith(".wav"))
        assertTrue(sanitized.length <= 120)
    }

    @Test
    fun numberedInsertsIndexBeforeExtension() {
        assertEquals("utautts.wav", ExportNames.numbered("utautts.wav", 0))
        assertEquals("utautts (1).wav", ExportNames.numbered("utautts.wav", 1))
        assertEquals("utautts (2)", ExportNames.numbered("utautts", 2))
        assertEquals("archive.tar (3).gz", ExportNames.numbered("archive.tar.gz", 3))
    }

    @Test
    fun mimeTypeCoversWebAndExportAssets() {
        assertEquals("application/wasm", ExportNames.mimeType("site/utautts.wasm"))
        assertEquals("application/javascript", ExportNames.mimeType("engine-worker.js"))
        assertEquals("text/html", ExportNames.mimeType("index.html"))
        assertEquals("image/png", ExportNames.mimeType("ADACHI.PNG"))
        assertEquals("audio/wav", ExportNames.mimeType("utautts.wav"))
        assertEquals("application/zip", ExportNames.mimeType("voice.zip"))
        assertEquals("application/json", ExportNames.mimeType("project.utautts"))
        assertEquals("application/octet-stream", ExportNames.mimeType("file.bin"))
    }

    @Test
    fun assetTextEncodingOnlyForTextualAssets() {
        assertTrue(AssetPathHandler.isText("application/javascript"))
        assertTrue(AssetPathHandler.isText("application/json"))
        assertTrue(AssetPathHandler.isText("text/html"))
        assertFalse(AssetPathHandler.isText("application/wasm"))
        assertFalse(AssetPathHandler.isText("audio/wav"))
    }
}
