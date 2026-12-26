package com.wails.app;

import android.content.ContentResolver;
import android.content.Context;
import android.content.Intent;
import android.database.Cursor;
import android.net.Uri;
import android.provider.OpenableColumns;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebView;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.io.InputStream;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Locale;

final class ShareTarget {
    private static final String SERVE = "/__scvshare__/";
    private static final long MAX_BYTES = 512L << 20;
    private static final int MAX_FILES = 20;
    private static final int MAX_NAME = 120;
    private static final Object LOCK = new Object();
    private static final List<Held> held = new ArrayList<>();
    private static String pending;
    private static Context application;

    private ShareTarget() {
    }

    private static final class Held {
        final Uri uri;
        final String type;

        Held(Uri uri, String type) {
            this.uri = uri;
            this.type = type;
        }
    }

    static void accept(Context context, WebView webView, Intent intent) {
        if (intent == null) {
            return;
        }
        String action = intent.getAction();
        if (!Intent.ACTION_SEND.equals(action) && !Intent.ACTION_SEND_MULTIPLE.equals(action)) {
            return;
        }
        JSONObject shared = new JSONObject();
        JSONArray files = new JSONArray();
        JSONArray refused = new JSONArray();
        List<Held> kept = new ArrayList<>();
        try {
            CharSequence text = intent.getCharSequenceExtra(Intent.EXTRA_TEXT);
            if (text != null) {
                shared.put("text", text.toString());
            }
            CharSequence subject = intent.getCharSequenceExtra(Intent.EXTRA_SUBJECT);
            if (subject != null) {
                shared.put("subject", subject.toString());
            }
            ContentResolver resolver = context.getContentResolver();
            for (Uri uri : streams(intent)) {
                describe(context, resolver, intent, uri, kept, files, refused);
            }
            shared.put("files", files);
            shared.put("refused", refused);
        } catch (JSONException e) {
            return;
        }
        intent.setAction(Intent.ACTION_MAIN);
        synchronized (LOCK) {
            application = context.getApplicationContext();
            held.clear();
            held.addAll(kept);
            pending = shared.toString();
        }
        deliver(webView);
    }

    static void deliver(WebView webView) {
        final String json;
        synchronized (LOCK) {
            json = pending;
        }
        if (json == null || !KeyVault.engineShown()) {
            return;
        }
        String script = "window.scvShare ? (window.scvShare(JSON.parse(" + JSONObject.quote(json) + ")), true) : false";
        webView.evaluateJavascript(script, result -> {
            if ("true".equals(result)) {
                synchronized (LOCK) {
                    if (json.equals(pending)) {
                        pending = null;
                    }
                }
            }
        });
    }

    static WebResourceResponse serve(WebResourceRequest request) {
        Uri url = request.getUrl();
        String path = url.getPath();
        if (path == null || !path.startsWith(SERVE)) {
            return null;
        }
        if (!KeyVault.fromEngine(url) || !"GET".equals(request.getMethod())) {
            return KeyVault.refusal();
        }
        Held file;
        Context context;
        try {
            int index = Integer.parseInt(path.substring(SERVE.length()));
            synchronized (LOCK) {
                if (index < 0 || index >= held.size()) {
                    return missing();
                }
                file = held.get(index);
                context = application;
            }
        } catch (NumberFormatException e) {
            return missing();
        }
        try {
            InputStream stream = context.getContentResolver().openInputStream(file.uri);
            if (stream == null) {
                return missing();
            }
            HashMap<String, String> headers = new HashMap<>();
            headers.put("Cache-Control", "no-store");
            return new WebResourceResponse(file.type, null, 200, "OK", headers, stream);
        } catch (Exception e) {
            return missing();
        }
    }

    private static WebResourceResponse missing() {
        return new WebResourceResponse("text/plain", "UTF-8", 404, "Not Found", new HashMap<String, String>(),
                new ByteArrayInputStream(new byte[0]));
    }

    @SuppressWarnings({"deprecation", "unchecked"})
    private static List<Uri> streams(Intent intent) {
        List<Uri> uris = new ArrayList<>();
        try {
            if (Intent.ACTION_SEND.equals(intent.getAction())) {
                Uri one = intent.getParcelableExtra(Intent.EXTRA_STREAM);
                if (one != null) {
                    uris.add(one);
                }
            } else {
                List<Uri> many = intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM);
                if (many != null) {
                    uris.addAll(many);
                }
            }
        } catch (RuntimeException e) {
            uris.clear();
        }
        return uris;
    }

    private static void describe(Context context, ContentResolver resolver, Intent intent, Uri uri, List<Held> kept, JSONArray files, JSONArray refused) throws JSONException {
        String name = "file";
        long size = -1;
        if (!"content".equals(uri.getScheme()) || uri.getAuthority() == null || uri.getAuthority().startsWith(context.getPackageName())) {
            refused.put(refusal(name, "not_shareable"));
            return;
        }
        try (Cursor cursor = resolver.query(uri, new String[] {OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE}, null, null, null)) {
            if (cursor != null && cursor.moveToFirst()) {
                int nameAt = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME);
                if (nameAt >= 0 && !cursor.isNull(nameAt)) {
                    name = clean(cursor.getString(nameAt));
                }
                int sizeAt = cursor.getColumnIndex(OpenableColumns.SIZE);
                if (sizeAt >= 0 && !cursor.isNull(sizeAt)) {
                    size = cursor.getLong(sizeAt);
                }
            }
        } catch (RuntimeException e) {
            refused.put(refusal(name, "unreadable"));
            return;
        }
        if (kept.size() >= MAX_FILES) {
            refused.put(refusal(name, "too_many"));
            return;
        }
        if (size > MAX_BYTES) {
            refused.put(refusal(name, "too_large"));
            return;
        }
        String type = resolver.getType(uri);
        if (type == null || type.isEmpty()) {
            type = intent.getType();
        }
        if (type == null || type.isEmpty() || type.contains("*")) {
            type = "application/octet-stream";
        }
        JSONObject file = new JSONObject();
        file.put("id", kept.size());
        file.put("name", name);
        file.put("type", type.toLowerCase(Locale.ROOT));
        file.put("size", size);
        files.put(file);
        kept.add(new Held(uri, type));
    }

    private static JSONObject refusal(String name, String reason) throws JSONException {
        JSONObject out = new JSONObject();
        out.put("name", name);
        out.put("reason", reason);
        return out;
    }

    private static String clean(String raw) {
        String name = raw == null ? "" : raw.replaceAll("[\\p{Cntrl}/\\\\]", " ").trim();
        if (name.isEmpty()) {
            return "file";
        }
        return name.length() > MAX_NAME ? name.substring(name.length() - MAX_NAME) : name;
    }
}
