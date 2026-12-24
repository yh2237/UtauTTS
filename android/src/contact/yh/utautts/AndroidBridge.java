package contact.yh.utautts;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.ContentResolver;
import android.content.ContentValues;
import android.content.Context;
import android.content.Intent;
import android.database.Cursor;
import android.net.Uri;
import android.os.Build;
import android.os.Environment;
import android.os.Handler;
import android.os.Looper;
import android.provider.MediaStore;
import android.provider.OpenableColumns;
import android.util.Log;
import android.webkit.MimeTypeMap;
import android.widget.Toast;

import androidx.core.content.FileProvider;

import org.json.JSONObject;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.Locale;
import java.util.UUID;
import java.util.zip.ZipEntry;
import java.util.zip.ZipInputStream;

public final class AndroidBridge {
    private static final String TAG = "UtauTTS";
    private static final String EXPORT_FOLDER = "UtauTTS";
    private static final int REQUEST_PICK = 4201;

    private static final int PICK_IDLE = 0;
    private static final int PICK_PENDING = 1;
    private static final int PICK_DONE = 2;

    private static final Object lock = new Object();
    private static MainActivity activity;
    private static int pickState = PICK_IDLE;
    private static String pickKind = "";
    private static String pickResult = "";

    private AndroidBridge() {
    }

    static void setActivity(MainActivity value) {
        synchronized (lock) {
            activity = value;
        }
    }

    static void clearActivity(MainActivity value) {
        synchronized (lock) {
            if (activity == value) {
                activity = null;
            }
        }
    }

    private static MainActivity currentActivity() {
        synchronized (lock) {
            return activity;
        }
    }

    private static void runOnUiThread(Runnable runnable) {
        new Handler(Looper.getMainLooper()).post(runnable);
    }

    public static String getFilesDir(Context context) {
        return context.getFilesDir().getAbsolutePath();
    }

    public static String getNativeLibraryDir(Context context) {
        return context.getApplicationInfo().nativeLibraryDir;
    }

    public static String ensureRuntime(Context context, String assetName, String destDir, String runtimeId) {
        try {
            final File root = new File(destDir);
            if (!root.exists() && !root.mkdirs()) {
                return "アプリの保存先を作成できませんでした";
            }
            final String rootPath = root.getCanonicalPath();
            final File stamp = new File(root, ".utautts-runtime-id");
            if (stamp.isFile() && runtimeId.equals(readSmallFile(stamp))) {
                return "";
            }
            Log.i(TAG, "Extracting runtime assets: " + runtimeId);
            final File modelsDir = new File(root, "models");
            final String modelsPath = modelsDir.getCanonicalPath();
            if (!modelsPath.startsWith(rootPath + File.separator)) {
                return "アプリデータの保存先が不正です";
            }
            // 新しいランタイムに含まれない旧モデルが残らないよう、管理下のmodelsを一度消す。
            if (modelsDir.exists() && !deleteRecursively(modelsDir)) {
                return "更新前のモデルを削除できませんでした";
            }
            final long started = System.currentTimeMillis();
            try (InputStream input = context.getAssets().open(assetName);
                 ZipInputStream zip = new ZipInputStream(input)) {
                byte[] buffer = new byte[64 * 1024];
                ZipEntry entry;
                while ((entry = zip.getNextEntry()) != null) {
                    String name = entry.getName();
                    File target = new File(root, name);
                    String targetPath = target.getCanonicalPath();
                    if (!targetPath.equals(rootPath) && !targetPath.startsWith(rootPath + File.separator)) {
                        zip.closeEntry();
                        continue;
                    }
                    if (entry.isDirectory()) {
                        target.mkdirs();
                        zip.closeEntry();
                        continue;
                    }
                    File parent = target.getParentFile();
                    if (parent != null && !parent.exists() && !parent.mkdirs()) {
                        throw new IOException("create directory failed: " + parent);
                    }
                    try (OutputStream output = new FileOutputStream(target)) {
                        int read;
                        while ((read = zip.read(buffer)) > 0) {
                            output.write(buffer, 0, read);
                        }
                    }
                    zip.closeEntry();
                }
            }
            File tempStamp = new File(root, ".utautts-runtime-id.tmp");
            try (FileOutputStream output = new FileOutputStream(tempStamp)) {
                output.write(runtimeId.getBytes("UTF-8"));
            }
            if (stamp.exists() && !stamp.delete()) {
                return "更新前の印を削除できませんでした";
            }
            if (!tempStamp.renameTo(stamp)) {
                return "展開の完了を記録できませんでした";
            }
            Log.i(TAG, "Runtime extracted in " + (System.currentTimeMillis() - started) + " ms");
            return "";
        } catch (Exception error) {
            Log.e(TAG, "runtime extraction failed", error);
            return "アプリデータを展開できませんでした: " + error.getMessage();
        }
    }

    private static boolean deleteRecursively(File file) {
        if (!file.exists()) {
            return true;
        }
        if (file.isDirectory()) {
            File[] children = file.listFiles();
            if (children != null) {
                for (File child : children) {
                    if (!deleteRecursively(child)) {
                        return false;
                    }
                }
            }
        }
        return file.delete();
    }

    private static String readSmallFile(File file) {
        try (FileInputStream input = new FileInputStream(file)) {
            byte[] data = new byte[(int) Math.min(file.length(), 4096)];
            int read = input.read(data);
            return read > 0 ? new String(data, 0, read, "UTF-8").trim() : "";
        } catch (IOException error) {
            return "";
        }
    }

    public static String saveFile(Context context, String localPath, String displayName,
                                  String mime, boolean showDialog) {
        try {
            String name = sanitizeName(displayName);
            SavedFile saved = publish(context, new File(localPath), name, mime);
            if (showDialog) {
                showSavedDialog(context, saved.name, saved.location, saved.uri.toString(), mime);
            }
            JSONObject result = new JSONObject();
            result.put("ok", true);
            result.put("uri", saved.uri.toString());
            result.put("location", saved.location);
            result.put("name", saved.name);
            return result.toString();
        } catch (Exception error) {
            Log.e(TAG, "save failed", error);
            try {
                JSONObject result = new JSONObject();
                result.put("ok", false);
                result.put("error", error.getMessage() != null ? error.getMessage() : error.getClass().getSimpleName());
                return result.toString();
            } catch (Exception ignored) {
                return "{\"ok\":false,\"error\":\"save failed\"}";
            }
        }
    }

    private static final class SavedFile {
        final String name;
        final Uri uri;
        final String location;

        SavedFile(String name, Uri uri, String location) {
            this.name = name;
            this.uri = uri;
            this.location = location;
        }
    }

    private static SavedFile publish(Context context, File source, String name, String mime) throws IOException {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            try {
                return publishToDownloads(context, source, name);
            } catch (Exception error) {
                Log.w(TAG, "MediaStore save failed; using app storage", error);
            }
        }
        return publishToAppStorage(context, source, name, mime);
    }

    private static SavedFile publishToDownloads(Context context, File source, String name) throws IOException {
        ContentResolver resolver = context.getContentResolver();
        String relativeDir = Environment.DIRECTORY_DOWNLOADS + "/" + EXPORT_FOLDER + "/";
        String displayName = uniqueMediaStoreName(resolver, relativeDir, name);
        ContentValues values = new ContentValues();
        values.put(MediaStore.MediaColumns.DISPLAY_NAME, displayName);
        values.put(MediaStore.MediaColumns.MIME_TYPE, mediaStoreMimeType(name));
        values.put(MediaStore.MediaColumns.RELATIVE_PATH, relativeDir);
        values.put(MediaStore.MediaColumns.IS_PENDING, 1);
        Uri collection = MediaStore.Downloads.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY);
        Uri uri = resolver.insert(collection, values);
        if (uri == null) {
            throw new IOException("MediaStore insert failed");
        }
        try {
            try (InputStream input = new FileInputStream(source);
                 OutputStream output = resolver.openOutputStream(uri)) {
                if (output == null) {
                    throw new IOException("MediaStore output failed");
                }
                byte[] buffer = new byte[64 * 1024];
                int read;
                while ((read = input.read(buffer)) > 0) {
                    output.write(buffer, 0, read);
                }
            }
            ContentValues done = new ContentValues();
            done.put(MediaStore.MediaColumns.IS_PENDING, 0);
            resolver.update(uri, done, null, null);
        } catch (Exception error) {
            try {
                resolver.delete(uri, null, null);
            } catch (Exception ignored) {
            }
            throw new IOException(error.getMessage() != null ? error.getMessage() : "MediaStore write failed", error);
        }
        try (Cursor cursor = resolver.query(uri, new String[]{MediaStore.MediaColumns.DISPLAY_NAME},
                null, null, null)) {
            if (cursor != null && cursor.moveToFirst() && cursor.getString(0) != null) {
                displayName = cursor.getString(0);
            }
        }
        String location = Environment.DIRECTORY_DOWNLOADS + "/" + EXPORT_FOLDER + "/" + displayName;
        Log.i(TAG, "saved via MediaStore: " + uri + " (" + location + ")");
        return new SavedFile(displayName, uri, location);
    }

    private static String mediaStoreMimeType(String name) {
        int dot = name.lastIndexOf('.');
        String mime = dot > 0
                ? MimeTypeMap.getSingleton().getMimeTypeFromExtension(name.substring(dot + 1).toLowerCase(Locale.ROOT))
                : null;
        return mime != null ? mime : "application/octet-stream";
    }

    private static String uniqueMediaStoreName(ContentResolver resolver, String relativeDir, String wanted) {
        for (int index = 0; index < 1000; ++index) {
            String candidate = numbered(wanted, index);
            boolean exists = mediaStoreNameExists(resolver, relativeDir, candidate);
            if (!exists && candidate.endsWith(".wav")) {
                String base = candidate.substring(0, candidate.length() - 4);
                exists = mediaStoreNameExists(resolver, relativeDir, base + ".txt")
                        || mediaStoreNameExists(resolver, relativeDir, base + ".lab");
            }
            if (!exists) {
                return candidate;
            }
        }
        return numbered(wanted, (int) (System.currentTimeMillis() % 100000));
    }

    private static boolean mediaStoreNameExists(ContentResolver resolver, String relativeDir, String name) {
        Uri collection = MediaStore.Downloads.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY);
        String[] projection = new String[]{MediaStore.MediaColumns._ID};
        String selection = MediaStore.MediaColumns.RELATIVE_PATH + "=? AND "
                + MediaStore.MediaColumns.DISPLAY_NAME + "=?";
        try (Cursor cursor = resolver.query(collection, projection, selection,
                new String[]{relativeDir, name}, null)) {
            return cursor != null && cursor.moveToFirst();
        }
    }

    private static SavedFile publishToAppStorage(Context context, File source, String name,
                                                 String mime) throws IOException {
        File baseDir = context.getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS);
        if (baseDir == null) {
            baseDir = context.getFilesDir();
        }
        File dir = new File(baseDir, EXPORT_FOLDER);
        if (!dir.exists() && !dir.mkdirs()) {
            throw new IOException("create export directory failed");
        }
        File target = new File(dir, name);
        for (int index = 1; index < 1000 && target.exists(); ++index) {
            target = new File(dir, numbered(name, index));
        }
        try (InputStream input = new FileInputStream(source);
             OutputStream output = new FileOutputStream(target)) {
            byte[] buffer = new byte[64 * 1024];
            int read;
            while ((read = input.read(buffer)) > 0) {
                output.write(buffer, 0, read);
            }
        }
        Uri uri = FileProvider.getUriForFile(context,
                context.getPackageName() + ".utauttsfileprovider", target);
        Log.i(TAG, "saved via app storage: " + uri + " (" + target.getAbsolutePath() + ")");
        return new SavedFile(target.getName(), uri, target.getAbsolutePath());
    }

    private static void showSavedDialog(Context context, String displayName, String location,
                                        String uriString, String mime) {
        final Activity act = currentActivity();
        if (act == null) {
            return;
        }
        runOnUiThread(() -> {
            try {
                new AlertDialog.Builder(act)
                        .setTitle(act.getString(R.string.save_done_title))
                        .setMessage(location)
                        .setPositiveButton(act.getString(R.string.action_share),
                                (dialog, which) -> share(act, displayName, uriString, mime))
                        .setNegativeButton(act.getString(R.string.action_close), null)
                        .show();
            } catch (Exception error) {
                Log.e(TAG, "show saved dialog failed", error);
            }
        });
    }

    private static void share(Activity act, String name, String uriString, String mime) {
        try {
            Uri uri = Uri.parse(uriString);
            Intent send = new Intent(Intent.ACTION_SEND);
            send.setType(mime);
            send.putExtra(Intent.EXTRA_STREAM, uri);
            send.setClipData(ClipData.newUri(act.getContentResolver(), name, uri));
            send.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            Intent chooser = Intent.createChooser(send, act.getString(R.string.share_chooser_title));
            chooser.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            act.startActivity(chooser);
        } catch (ActivityNotFoundException error) {
            Log.w(TAG, "no share target", error);
            Toast.makeText(act, R.string.no_app_for_action, Toast.LENGTH_SHORT).show();
        } catch (Exception error) {
            Log.e(TAG, "share failed", error);
        }
    }

    public static String startPick(Context context, String kind, String mime) {
        final Activity act = currentActivity();
        if (act == null) {
            return "ファイル選択を開けませんでした";
        }
        synchronized (lock) {
            pickKind = kind != null ? kind : "";
            pickState = PICK_PENDING;
            pickResult = "";
        }
        runOnUiThread(() -> {
            try {
                Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT);
                intent.addCategory(Intent.CATEGORY_OPENABLE);
                if ("voicebank".equals(kind)) {
                    intent.setType("*/*");
                    intent.putExtra(Intent.EXTRA_MIME_TYPES,
                            new String[]{"application/zip", "application/x-zip-compressed", "application/octet-stream"});
                } else {
                    intent.setType((mime == null || mime.isEmpty()) ? "*/*" : mime);
                }
                act.startActivityForResult(intent, REQUEST_PICK);
            } catch (Exception error) {
                finishPickError("ファイル選択を開けませんでした: " + error.getMessage());
            }
        });
        return "";
    }

    static boolean handleActivityResult(Activity act, int requestCode, int resultCode, Intent data) {
        if (requestCode != REQUEST_PICK) {
            return false;
        }
        if (resultCode != Activity.RESULT_OK || data == null || data.getData() == null) {
            finishPickCanceled();
            return true;
        }
        final Uri uri = data.getData();
        final String kind;
        synchronized (lock) {
            kind = pickKind;
        }
        new Thread(() -> {
            try {
                String displayName = queryDisplayName(act.getContentResolver(), uri);
                String safeName = sanitizeName(displayName);
                File directory = new File(act.getCacheDir(), "picked");
                if (!directory.exists() && !directory.mkdirs()) {
                    throw new IOException("create cache directory failed");
                }
                File target = new File(directory,
                        UUID.randomUUID().toString().replace("-", "") + "_" + safeName);
                try (InputStream input = act.getContentResolver().openInputStream(uri);
                     OutputStream output = new FileOutputStream(target)) {
                    if (input == null) {
                        throw new IOException("input stream unavailable");
                    }
                    byte[] buffer = new byte[64 * 1024];
                    int read;
                    while ((read = input.read(buffer)) > 0) {
                        output.write(buffer, 0, read);
                    }
                }
                JSONObject result = new JSONObject();
                result.put("state", "done");
                result.put("ok", true);
                result.put("path", target.getAbsolutePath());
                result.put("name", safeName);
                result.put("kind", kind);
                finishPick(result.toString());
            } catch (Exception error) {
                finishPickError("ファイルを読み込めませんでした: " + error.getMessage());
            }
        }, "UtauTTSPick").start();
        return true;
    }

    public static String takePickResult() {
        synchronized (lock) {
            if (pickState == PICK_PENDING) {
                return "pending";
            }
            if (pickState == PICK_DONE) {
                String result = pickResult;
                pickState = PICK_IDLE;
                pickResult = "";
                return result;
            }
            return "";
        }
    }

    private static void finishPick(String result) {
        synchronized (lock) {
            pickResult = result;
            pickState = PICK_DONE;
        }
    }

    private static void finishPickCanceled() {
        try {
            JSONObject result = new JSONObject();
            result.put("state", "done");
            result.put("ok", false);
            result.put("canceled", true);
            finishPick(result.toString());
        } catch (Exception ignored) {
            finishPick("{\"state\":\"done\",\"ok\":false,\"canceled\":true}");
        }
    }

    private static void finishPickError(String message) {
        try {
            JSONObject result = new JSONObject();
            result.put("state", "done");
            result.put("ok", false);
            result.put("error", message);
            finishPick(result.toString());
        } catch (Exception ignored) {
            finishPick("{\"state\":\"done\",\"ok\":false,\"error\":\"pick failed\"}");
        }
    }

    private static String queryDisplayName(ContentResolver resolver, Uri uri) {
        try (Cursor cursor = resolver.query(uri, new String[]{OpenableColumns.DISPLAY_NAME}, null, null, null)) {
            if (cursor != null && cursor.moveToFirst()) {
                String value = cursor.getString(0);
                if (value != null && !value.isEmpty()) {
                    return value;
                }
            }
        } catch (Exception ignored) {
        }
        String last = uri.getLastPathSegment();
        return (last != null && !last.isEmpty()) ? last : "utautts.bin";
    }

    private static String sanitizeName(String rawName) {
        String base = rawName == null ? "" : rawName;
        int slash = Math.max(base.lastIndexOf('/'), base.lastIndexOf('\\'));
        if (slash >= 0) {
            base = base.substring(slash + 1);
        }
        String forbidden = "\\/:*?\"<>|";
        StringBuilder builder = new StringBuilder();
        for (int index = 0; index < base.length(); ++index) {
            char ch = base.charAt(index);
            if (ch < 0x20 || ch == 0x7f || forbidden.indexOf(ch) >= 0) {
                builder.append('_');
            } else {
                builder.append(ch);
            }
        }
        String cleaned = builder.toString().trim();
        while (cleaned.endsWith(".")) {
            cleaned = cleaned.substring(0, cleaned.length() - 1).trim();
        }
        if (cleaned.isEmpty() || cleaned.equals(".") || cleaned.equals("..")) {
            return "utautts.bin";
        }
        return cleaned.length() > 120 ? cleaned.substring(0, 120) : cleaned;
    }

    private static String numbered(String name, int index) {
        if (index <= 0) {
            return name;
        }
        int dot = name.lastIndexOf('.');
        if (dot > 0) {
            return name.substring(0, dot) + " (" + index + ")" + name.substring(dot);
        }
        return name + " (" + index + ")";
    }
}
