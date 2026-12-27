package com.wails.app;

import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.ContentResolver;
import android.content.ContentValues;
import android.content.Intent;
import android.net.Uri;
import android.os.Build;
import android.provider.MediaStore;
import android.util.Log;
import android.webkit.CookieManager;
import android.webkit.MimeTypeMap;
import android.webkit.WebView;
import android.widget.Toast;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.util.Locale;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

final class FileSaver {
    private static final String TAG = "ScvFileSaver";
    private static final String SHARED = "/shared/";
    private static final String UNKNOWN_TYPE = "application/octet-stream";
    private static final int TIMEOUT_MS = 30_000;
    private static final ExecutorService WORK = Executors.newSingleThreadExecutor();

    private FileSaver() {
    }

    static void install(Activity activity, WebView webView) {
        webView.setDownloadListener((address, agent, disposition, type, length) -> {
            Uri uri = Uri.parse(address);
            String path = uri.getPath();
            if (!KeyVault.fromEngine(uri) || path == null || !path.startsWith(SHARED)) {
                return;
            }
            String name = nameOf(uri);
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
                say(activity, "Saving a file needs Android 10 or newer.");
                return;
            }
            String cookie = CookieManager.getInstance().getCookie(address);
            say(activity, "Saving " + name);
            WORK.execute(() -> save(activity, address, cookie, name));
        });
    }

    private static String nameOf(Uri uri) {
        String last = uri.getLastPathSegment();
        String clean = last == null ? "" : last.replaceAll("[\\\\/:*?\"<>|\\p{Cntrl}]", "_").replaceFirst("^\\.+", "");
        return clean.isEmpty() ? "file" : clean;
    }

    private static String typeOf(String name) {
        int dot = name.lastIndexOf('.');
        String known = dot < 0 ? null : MimeTypeMap.getSingleton().getMimeTypeFromExtension(name.substring(dot + 1).toLowerCase(Locale.ROOT));
        return known == null ? UNKNOWN_TYPE : known;
    }

    private static void save(Activity activity, String address, String cookie, String name) {
        ContentResolver resolver = activity.getContentResolver();
        String type = typeOf(name);
        Uri saved = null;
        try {
            ContentValues entry = new ContentValues();
            entry.put(MediaStore.MediaColumns.DISPLAY_NAME, name);
            entry.put(MediaStore.MediaColumns.MIME_TYPE, type);
            entry.put(MediaStore.MediaColumns.IS_PENDING, 1);
            saved = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, entry);
            if (saved == null) {
                throw new IOException("no place in Downloads");
            }
            copy(resolver, address, cookie, saved);
            ContentValues done = new ContentValues();
            done.put(MediaStore.MediaColumns.IS_PENDING, 0);
            resolver.update(saved, done, null, null);
        } catch (IOException | RuntimeException failure) {
            Log.w(TAG, "a shared file could not be saved: " + failure.getClass().getSimpleName());
            if (saved != null) {
                resolver.delete(saved, null, null);
            }
            activity.runOnUiThread(() -> say(activity, "Could not save " + name + "."));
            return;
        }
        Uri file = saved;
        activity.runOnUiThread(() -> {
            say(activity, "Saved " + name + " to Downloads.");
            if (opensElsewhere(type)) {
                open(activity, file, type);
            }
        });
    }

    private static void copy(ContentResolver resolver, String address, String cookie, Uri into) throws IOException {
        HttpURLConnection connection = (HttpURLConnection) new URL(address).openConnection();
        connection.setInstanceFollowRedirects(false);
        connection.setConnectTimeout(TIMEOUT_MS);
        connection.setReadTimeout(TIMEOUT_MS);
        if (cookie != null) {
            connection.setRequestProperty("Cookie", cookie);
        }
        try {
            if (connection.getResponseCode() != HttpURLConnection.HTTP_OK) {
                throw new IOException("the engine refused the file");
            }
            try (InputStream from = connection.getInputStream(); OutputStream to = resolver.openOutputStream(into)) {
                if (to == null) {
                    throw new IOException("the file in Downloads cannot be written");
                }
                byte[] part = new byte[1 << 16];
                int read;
                while ((read = from.read(part)) != -1) {
                    to.write(part, 0, read);
                }
            }
        } finally {
            connection.disconnect();
        }
    }

    private static boolean opensElsewhere(String type) {
        return !type.equals(UNKNOWN_TYPE) && !type.startsWith("image/") && !type.startsWith("text/");
    }

    private static void open(Activity activity, Uri file, String type) {
        Intent intent = new Intent(Intent.ACTION_VIEW);
        intent.setDataAndType(file, type);
        intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
        try {
            activity.startActivity(intent);
        } catch (ActivityNotFoundException none) {
            Log.i(TAG, "no app opens " + type);
        }
    }

    private static void say(Activity activity, String words) {
        Toast.makeText(activity, words, Toast.LENGTH_LONG).show();
    }
}
