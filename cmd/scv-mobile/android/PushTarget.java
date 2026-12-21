package com.wails.app;

import android.Manifest;
import android.app.Activity;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.os.Build;
import android.os.SystemClock;
import android.util.Base64;
import android.util.Log;
import android.webkit.JavascriptInterface;
import android.webkit.WebView;

import androidx.core.app.NotificationCompat;

import com.google.firebase.FirebaseApp;
import com.google.firebase.FirebaseOptions;
import com.google.firebase.messaging.FirebaseMessaging;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.math.BigInteger;
import java.nio.charset.StandardCharsets;
import java.security.KeyFactory;
import java.security.MessageDigest;
import java.security.interfaces.ECPublicKey;
import java.security.spec.X509EncodedKeySpec;
import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.regex.Pattern;

final class PushTarget {
    static final String EXTRA_REMOTE = "remote";
    static final String EXTRA_HREF = "href";

    private static final String TAG = "ScvPush";
    private static final String CHANNEL = "notices";
    private static final String CHANNEL_NAME = "Notices";
    private static final String APP_NAME = "Silly-Cone Valley";
    private static final String PREFS = "scv-push";
    private static final String OPTIONS = "options";
    private static final String TOKEN = "token";
    private static final String REMOTES = "remotes";
    private static final String KEY_TYPE = "ecdsa-sha2-nistp256";
    private static final String CURVE = "nistp256";
    private static final int COORDINATE_BYTES = 32;
    private static final int PERMISSION_REQUEST = 4721;
    private static final long TAP_LIFETIME_MS = 120_000;
    private static final Pattern REMOTE = Pattern.compile("[A-Za-z0-9]{1,64}");
    private static final Pattern HREF = Pattern.compile("#/[A-Za-z0-9._~%/?&=-]{0,300}");
    private static final String[] OPTION_FIELDS = {"project_id", "app_id", "api_key", "sender_id"};
    private static final Object LOCK = new Object();
    private static final AtomicBoolean fetching = new AtomicBoolean();
    private static volatile String open = "";
    private static Tap pending;

    private PushTarget() {
    }

    private static final class Tap {
        final String remote;
        final String href;
        final long at = SystemClock.elapsedRealtime();
        boolean switching;

        Tap(String remote, String href) {
            this.remote = remote;
            this.href = href;
        }
    }

    static final class Bridge {
        private final Activity activity;

        Bridge(Activity activity) {
            this.activity = activity;
        }

        @JavascriptInterface
        public boolean configure(String settingsJson) {
            JSONObject options = parseOptions(settingsJson);
            if (options == null) {
                return false;
            }
            Context app = activity.getApplicationContext();
            SharedPreferences prefs = prefs(app);
            if (!options.toString().equals(prefs.getString(OPTIONS, ""))) {
                prefs.edit().putString(OPTIONS, options.toString()).remove(TOKEN).apply();
            }
            askForNotifications();
            if (!start(app)) {
                return false;
            }
            fetchToken(app);
            return true;
        }

        @JavascriptInterface
        public String state() {
            Context app = activity.getApplicationContext();
            String token = prefs(app).getString(TOKEN, "");
            if (token.isEmpty() && start(app)) {
                fetchToken(app);
            }
            JSONObject out = new JSONObject();
            try {
                out.put("token", token);
                out.put("remote", open);
                out.put("phone", phoneFingerprint());
            } catch (JSONException e) {
                return "{}";
            }
            return out.toString();
        }

        @JavascriptInterface
        public String takeLink() {
            return PushTarget.takeLink();
        }

        private void askForNotifications() {
            if (Build.VERSION.SDK_INT >= 33
                    && activity.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                activity.runOnUiThread(() -> activity.requestPermissions(new String[] {Manifest.permission.POST_NOTIFICATIONS}, PERMISSION_REQUEST));
            }
        }
    }

    static boolean start(Context context) {
        Context app = context.getApplicationContext();
        if (!FirebaseApp.getApps(app).isEmpty()) {
            return true;
        }
        JSONObject options = parseOptions(prefs(app).getString(OPTIONS, ""));
        if (options == null) {
            return false;
        }
        try {
            FirebaseApp.initializeApp(app, new FirebaseOptions.Builder()
                    .setProjectId(options.getString("project_id"))
                    .setApplicationId(options.getString("app_id"))
                    .setApiKey(options.getString("api_key"))
                    .setGcmSenderId(options.getString("sender_id"))
                    .build());
            return true;
        } catch (JSONException | RuntimeException e) {
            Log.w(TAG, "firebase did not start: " + e.getClass().getSimpleName());
            return false;
        }
    }

    static void keep(Context context, String token) {
        prefs(context.getApplicationContext()).edit().putString(TOKEN, token).apply();
    }

    static void remember(Context context, JSONArray remotes, String current) {
        prefs(context.getApplicationContext()).edit().putString(REMOTES, remotes.toString()).apply();
        open = current;
    }

    static void post(Context context, Map<String, String> data) {
        String remote = field(data, EXTRA_REMOTE);
        String title = field(data, "title");
        String body = field(data, "body");
        String href = field(data, EXTRA_HREF);
        if (title.isEmpty() && body.isEmpty()) {
            return;
        }
        Context app = context.getApplicationContext();
        String label = labelOf(app, remote);
        Intent tap = new Intent(app, MainActivity.class).setFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TOP);
        if (REMOTE.matcher(remote).matches()) {
            tap.putExtra(EXTRA_REMOTE, remote);
            if (HREF.matcher(href).matches()) {
                tap.putExtra(EXTRA_HREF, href);
            }
        }
        int id = (remote + "\n" + href + "\n" + title + "\n" + body).hashCode();
        PendingIntent target = PendingIntent.getActivity(app, id, tap, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
        String headline = title.isEmpty() ? body : title;
        String full = title.isEmpty() || body.isEmpty() ? headline : title + "\n" + body;
        NotificationManager manager = (NotificationManager) app.getSystemService(Context.NOTIFICATION_SERVICE);
        if (Build.VERSION.SDK_INT >= 26) {
            manager.createNotificationChannel(new NotificationChannel(CHANNEL, CHANNEL_NAME, NotificationManager.IMPORTANCE_DEFAULT));
        }
        manager.notify(id, new NotificationCompat.Builder(app, CHANNEL)
                .setSmallIcon(R.drawable.ic_stat_notice)
                .setContentTitle(label.isEmpty() ? APP_NAME : label)
                .setContentText(headline)
                .setStyle(new NotificationCompat.BigTextStyle().bigText(full))
                .setContentIntent(target)
                .setAutoCancel(true)
                .build());
    }

    static void accept(Context context, Intent intent) {
        if (intent == null) {
            return;
        }
        String remote = intent.getStringExtra(EXTRA_REMOTE);
        String href = intent.getStringExtra(EXTRA_HREF);
        intent.removeExtra(EXTRA_REMOTE);
        intent.removeExtra(EXTRA_HREF);
        if (remote == null || !REMOTE.matcher(remote).matches()) {
            return;
        }
        synchronized (LOCK) {
            pending = new Tap(remote, href != null && HREF.matcher(href).matches() ? href : "");
        }
    }

    static void deliver(WebView webView) {
        Tap tap;
        synchronized (LOCK) {
            tap = pending;
            if (tap != null && SystemClock.elapsedRealtime() - tap.at > TAP_LIFETIME_MS) {
                pending = null;
                return;
            }
        }
        if (tap == null) {
            return;
        }
        if (KeyVault.engineShown() && tap.remote.equals(open)) {
            return;
        }
        if (tap.switching) {
            return;
        }
        String label = labelOf(webView.getContext(), tap.remote);
        if (label.isEmpty()) {
            synchronized (LOCK) {
                pending = null;
            }
            return;
        }
        tap.switching = true;
        KeyVault.openRemote(tap.remote, label);
    }

    static String takeLink() {
        synchronized (LOCK) {
            Tap tap = pending;
            if (tap == null) {
                return "";
            }
            if (SystemClock.elapsedRealtime() - tap.at > TAP_LIFETIME_MS) {
                pending = null;
                return "";
            }
            if (!tap.remote.equals(open)) {
                return "";
            }
            pending = null;
            return tap.href;
        }
    }

    private static SharedPreferences prefs(Context context) {
        return context.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    private static String field(Map<String, String> data, String name) {
        String value = data.get(name);
        return value == null ? "" : value;
    }

    private static String labelOf(Context context, String remote) {
        try {
            JSONArray saved = new JSONArray(prefs(context.getApplicationContext()).getString(REMOTES, "[]"));
            for (int i = 0; i < saved.length(); i++) {
                JSONObject entry = saved.getJSONObject(i);
                if (entry.getString("id").equals(remote)) {
                    return entry.getString("name");
                }
            }
        } catch (JSONException e) {
            Log.w(TAG, "the saved remotes are unreadable");
        }
        return "";
    }

    private static JSONObject parseOptions(String json) {
        try {
            JSONObject given = new JSONObject(json);
            JSONObject options = new JSONObject();
            for (String name : OPTION_FIELDS) {
                String value = given.optString(name, "");
                if (value.isEmpty()) {
                    return null;
                }
                options.put(name, value);
            }
            return options;
        } catch (JSONException | NullPointerException e) {
            return null;
        }
    }

    private static void fetchToken(Context app) {
        if (!fetching.compareAndSet(false, true)) {
            return;
        }
        try {
            FirebaseMessaging.getInstance().getToken().addOnCompleteListener(task -> {
                fetching.set(false);
                if (task.isSuccessful() && task.getResult() != null && !task.getResult().isEmpty()) {
                    keep(app, task.getResult());
                }
            });
        } catch (RuntimeException e) {
            fetching.set(false);
        }
    }

    private static String phoneFingerprint() {
        try {
            return fingerprint(KeyVault.publicKeyBytes());
        } catch (Exception e) {
            Log.w(TAG, "the phone key is unreadable: " + e.getClass().getSimpleName());
            return "";
        }
    }

    static String fingerprint(byte[] spki) throws Exception {
        ECPublicKey key = (ECPublicKey) KeyFactory.getInstance("EC").generatePublic(new X509EncodedKeySpec(spki));
        byte[] point = new byte[1 + 2 * COORDINATE_BYTES];
        point[0] = 4;
        copyCoordinate(key.getW().getAffineX(), point, 1);
        copyCoordinate(key.getW().getAffineY(), point, 1 + COORDINATE_BYTES);
        ByteArrayOutputStream blob = new ByteArrayOutputStream();
        putString(blob, KEY_TYPE.getBytes(StandardCharsets.US_ASCII));
        putString(blob, CURVE.getBytes(StandardCharsets.US_ASCII));
        putString(blob, point);
        byte[] digest = MessageDigest.getInstance("SHA-256").digest(blob.toByteArray());
        return "SHA256:" + Base64.encodeToString(digest, Base64.NO_WRAP | Base64.NO_PADDING);
    }

    private static void copyCoordinate(BigInteger value, byte[] into, int at) {
        byte[] raw = value.toByteArray();
        int length = Math.min(raw.length, COORDINATE_BYTES);
        System.arraycopy(raw, raw.length - length, into, at + COORDINATE_BYTES - length, length);
    }

    private static void putString(ByteArrayOutputStream out, byte[] value) {
        out.write(value.length >>> 24);
        out.write(value.length >>> 16);
        out.write(value.length >>> 8);
        out.write(value.length);
        out.write(value, 0, value.length);
    }
}
