package com.wails.app;

import android.app.AlertDialog;
import android.content.ComponentCallbacks;
import android.content.Context;
import android.content.SharedPreferences;
import android.content.res.Configuration;
import android.net.Uri;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyInfo;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import android.util.Log;
import android.view.View;
import android.view.ViewGroup;
import android.webkit.JavascriptInterface;
import android.webkit.WebResourceResponse;
import android.webkit.WebView;
import android.widget.Toast;

import androidx.activity.OnBackPressedCallback;
import androidx.biometric.BiometricManager;
import androidx.biometric.BiometricPrompt;
import androidx.core.content.ContextCompat;
import androidx.core.view.WindowCompat;
import androidx.core.view.WindowInsetsControllerCompat;
import androidx.fragment.app.FragmentActivity;
import androidx.lifecycle.DefaultLifecycleObserver;
import androidx.lifecycle.LifecycleOwner;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.nio.charset.StandardCharsets;
import java.security.KeyFactory;
import java.security.KeyPairGenerator;
import java.security.KeyStore;
import java.security.PrivateKey;
import java.security.Signature;
import java.security.spec.ECGenParameterSpec;
import java.util.HashMap;

public class KeyVault {
    static native void nativeInit(KeyVault vault);

    private static final String TAG = "ScvKeyVault";
    private static final String ALIAS = "scv-phone";
    private static final String APP_URL = "https://wails.localhost/";
    private static final String PREFS = "scv-lock";
    private static final String WINDOW = "window";
    private static final int DEFAULT_WINDOW = 28800;
    private static final String UNLOCK_TITLE = "Unlock Silly-Cone Valley";
    private static final String NAME = "Silly-Cone Valley";
    private static final String RECONNECTING = "Reconnecting";
    private static final long COVER_DELAY_MS = 600;
    private static final String UNLOCK = "Unlock";
    private static final String CANCEL = "Cancel";
    private static final String REMOTES_BRIDGE = "scvRemotes";
    private static final String SWITCH_TITLE = "Switch remote";
    private static final String SWITCH_FRAGMENT = "#switch=";
    private static final String SWITCH_NAME = "&name=";
    private static final String PUSH_BRIDGE = "ScvPush";
    private static final String BARS_BRIDGE = "scvBars";
    private static final String ASK_PAGE_BACK = "window.scvBack ? window.scvBack() : false";
    private static final String WENT_BACK = "true";
    private static final String LEAVE = "Press back again to see your Remotes";
    private static final long PAGE_ANSWER_MS = 500;
    private static final long LEAVE_WINDOW_MS = 2500;

    private static volatile boolean engineShown;
    private static volatile String engineHost = "";
    private static volatile KeyVault installed;

    private final FragmentActivity activity;
    private final WebView webView;
    private final WailsBridge bridge;
    private final SharedPreferences prefs;
    private final OnBackPressedCallback backToApp;
    private final OnBackPressedCallback backWhileLocked;
    private final Handler ui = new Handler(Looper.getMainLooper());
    private View lockScreen;
    private View reconnectCover;
    private Runnable coverPending;
    private volatile JSONArray remotes = new JSONArray();
    private volatile String openRemote = "";
    private boolean prompting;
    private long unlockedAt = -1;
    private long leftAt = -1;
    private Boolean pageLight;
    private long backAsked;
    private long leaveUntil;
    private Toast leaveToast;

    private KeyVault(FragmentActivity activity, WebView webView, WailsBridge bridge) {
        this.activity = activity;
        this.webView = webView;
        this.bridge = bridge;
        this.prefs = activity.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
        this.backToApp = new OnBackPressedCallback(false) {
            @Override
            public void handleOnBackPressed() {
                if (reconnectCover != null) {
                    leave();
                    return;
                }
                askPageBack();
            }
        };
        this.backWhileLocked = new OnBackPressedCallback(false) {
            @Override
            public void handleOnBackPressed() {
                activity.moveTaskToBack(true);
            }
        };
    }

    public static void install(FragmentActivity activity, WebView webView, WailsBridge bridge) {
        engineShown = false;
        KeyVault vault = new KeyVault(activity, webView, bridge);
        installed = vault;
        activity.getOnBackPressedDispatcher().addCallback(activity, vault.backToApp);
        activity.getOnBackPressedDispatcher().addCallback(activity, vault.backWhileLocked);
        nativeInit(vault);
        FileSaver.install(activity, webView);
        vault.followSystemBars();
        vault.guardTheApp();
    }

    private void askPageBack() {
        long asked = ++backAsked;
        ui.postDelayed(() -> pageAnsweredBack(asked, false), PAGE_ANSWER_MS);
        webView.evaluateJavascript(ASK_PAGE_BACK, answer -> pageAnsweredBack(asked, WENT_BACK.equals(answer)));
    }

    private void pageAnsweredBack(long asked, boolean wentBack) {
        if (asked != backAsked || !engineShown) {
            return;
        }
        backAsked++;
        if (wentBack) {
            forgetLeave();
            return;
        }
        if (SystemClock.elapsedRealtime() < leaveUntil) {
            leave();
            return;
        }
        leaveUntil = SystemClock.elapsedRealtime() + LEAVE_WINDOW_MS;
        leaveToast = Toast.makeText(activity, LEAVE, Toast.LENGTH_SHORT);
        leaveToast.show();
    }

    private void leave() {
        forgetLeave();
        load(APP_URL, true);
    }

    private void forgetLeave() {
        leaveUntil = 0;
        if (leaveToast != null) {
            leaveToast.cancel();
            leaveToast = null;
        }
    }

    private void followSystemBars() {
        activity.registerComponentCallbacks(new ComponentCallbacks() {
            @Override
            public void onConfigurationChanged(Configuration config) {
                tintBars(isNight(config));
            }

            @Override
            public void onLowMemory() {
            }
        });
    }

    private void tintBars(boolean night) {
        boolean pageOnTop = engineShown && !isLocked() && reconnectCover == null;
        boolean light = pageOnTop && pageLight != null ? pageLight : !night;
        WindowInsetsControllerCompat bars = WindowCompat.getInsetsController(activity.getWindow(), activity.getWindow().getDecorView());
        bars.setAppearanceLightStatusBars(light);
        bars.setAppearanceLightNavigationBars(light);
    }

    private boolean isLocked() {
        return lockScreen != null && lockScreen.getVisibility() == View.VISIBLE;
    }

    public static boolean engineShown() {
        return engineShown;
    }

    public static boolean fromEngine(Uri uri) {
        String host = uri.getHost();
        return engineShown && host != null && host.equals(engineHost);
    }

    static void openRemote(String id, String name) {
        KeyVault vault = installed;
        if (vault != null) {
            vault.switchTo(id, name);
        }
    }

    static byte[] publicKeyBytes() throws Exception {
        synchronized (KeyVault.class) {
            ensureKey();
            return keyStore().getCertificate(ALIAS).getPublicKey().getEncoded();
        }
    }

    public static boolean refuses(String path) {
        return WailsRoutes.refuses(path, engineShown);
    }

    public static WebResourceResponse refusal() {
        return new WebResourceResponse("text/plain", "UTF-8", 403, "Forbidden", new HashMap<String, String>(),
                new ByteArrayInputStream(new byte[0]));
    }

    public String filesDir() {
        return ok(activity.getFilesDir().getAbsolutePath());
    }

    public String navigate(String urlBase64, String bridges) {
        load(text(urlBase64), "1".equals(bridges));
        return ok("");
    }

    public String reconnecting(String nameBase64) {
        String name = text(nameBase64);
        activity.runOnUiThread(() -> {
            hideReconnectCover();
            coverPending = () -> showReconnectCover(name.isEmpty() ? RECONNECTING : RECONNECTING + " to " + name);
            ui.postDelayed(coverPending, COVER_DELAY_MS);
        });
        return ok("");
    }

    public String reconnected() {
        activity.runOnUiThread(this::hideReconnectCover);
        return ok("");
    }

    public String setRemotes(String listBase64, String currentBase64) {
        try {
            remotes = new JSONArray(text(listBase64));
            openRemote = text(currentBase64);
            PushTarget.remember(activity, remotes, openRemote);
            return ok("");
        } catch (JSONException e) {
            return failed(e);
        }
    }

    public String publicKey() {
        try {
            return ok(Base64.encodeToString(publicKeyBytes(), Base64.NO_WRAP));
        } catch (Throwable t) {
            return failed(t);
        }
    }

    public String sign(String dataBase64) {
        try {
            byte[] data = Base64.decode(dataBase64, Base64.NO_WRAP);
            PrivateKey key = (PrivateKey) keyStore().getKey(ALIAS, null);
            if (key == null) {
                return failure("failed", "no key");
            }
            return ok(Base64.encodeToString(sign(key, data), Base64.NO_WRAP));
        } catch (Throwable t) {
            return failed(t);
        }
    }

    public String lockWindow(String defaultWindow) {
        return ok(String.valueOf(prefs.getInt(WINDOW, seconds(defaultWindow))));
    }

    public String setLockWindow(String window) {
        prefs.edit().putInt(WINDOW, seconds(window)).apply();
        return ok("");
    }

    public String reset() {
        try {
            synchronized (KeyVault.class) {
                KeyStore store = keyStore();
                if (store.containsAlias(ALIAS)) {
                    store.deleteEntry(ALIAS);
                }
                ensureKey();
            }
            return ok("");
        } catch (Throwable t) {
            return failed(t);
        }
    }

    private void showReconnectCover(String text) {
        coverPending = null;
        if (isLocked()) {
            return;
        }
        reconnectCover = LockScreen.connecting(activity, isNight(), text);
        activity.addContentView(reconnectCover, new ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        tintBars(isNight());
    }

    private void hideReconnectCover() {
        if (coverPending != null) {
            ui.removeCallbacks(coverPending);
            coverPending = null;
        }
        if (reconnectCover != null) {
            ((ViewGroup) reconnectCover.getParent()).removeView(reconnectCover);
            reconnectCover = null;
            tintBars(isNight());
        }
    }

    private boolean isNight() {
        return isNight(activity.getResources().getConfiguration());
    }

    private static boolean isNight(Configuration config) {
        return (config.uiMode & Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES;
    }

    private void load(String url, boolean bridges) {
        activity.runOnUiThread(() -> {
            hideReconnectCover();
            if (bridges) {
                webView.addJavascriptInterface(new WailsJSBridge(bridge, webView), "wails");
                webView.removeJavascriptInterface(REMOTES_BRIDGE);
                webView.removeJavascriptInterface(PUSH_BRIDGE);
                webView.removeJavascriptInterface(BARS_BRIDGE);
            } else {
                webView.removeJavascriptInterface("wails");
                webView.addJavascriptInterface(new RemotePicker(), REMOTES_BRIDGE);
                webView.addJavascriptInterface(new PushTarget.Bridge(activity), PUSH_BRIDGE);
                webView.addJavascriptInterface(new PageBars(), BARS_BRIDGE);
            }
            engineShown = !bridges;
            engineHost = bridges ? "" : String.valueOf(Uri.parse(url).getHost());
            backToApp.setEnabled(!bridges);
            pageLight = null;
            tintBars(isNight());
            webView.loadUrl(url);
        });
    }

    private final class RemotePicker {
        @JavascriptInterface
        public void pick() {
            activity.runOnUiThread(KeyVault.this::chooseRemote);
        }
    }

    private final class PageBars {
        @JavascriptInterface
        public void light(boolean on) {
            activity.runOnUiThread(() -> {
                pageLight = on;
                tintBars(isNight());
            });
        }
    }

    private void chooseRemote() {
        if (!engineShown || isLocked() || remotes.length() < 2) {
            return;
        }
        try {
            int open = indexOfOpenRemote();
            if (remotes.length() == 2) {
                switchTo(remotes.getJSONObject(open == 0 ? 1 : 0));
                return;
            }
            String[] names = new String[remotes.length()];
            for (int i = 0; i < names.length; i++) {
                names[i] = remotes.getJSONObject(i).getString("name");
            }
            new AlertDialog.Builder(activity)
                    .setTitle(SWITCH_TITLE)
                    .setSingleChoiceItems(names, open, (dialog, which) -> {
                        dialog.dismiss();
                        if (which != open) {
                            chooseRemoteAt(which);
                        }
                    })
                    .setNegativeButton(CANCEL, null)
                    .show();
        } catch (JSONException e) {
            Log.e(TAG, "the remotes list is unreadable", e);
        }
    }

    private void chooseRemoteAt(int index) {
        try {
            switchTo(remotes.getJSONObject(index));
        } catch (JSONException e) {
            Log.e(TAG, "the remotes list is unreadable", e);
        }
    }

    private int indexOfOpenRemote() throws JSONException {
        for (int i = 0; i < remotes.length(); i++) {
            if (remotes.getJSONObject(i).getString("id").equals(openRemote)) {
                return i;
            }
        }
        return -1;
    }

    private void switchTo(JSONObject remote) throws JSONException {
        switchTo(remote.getString("id"), remote.getString("name"));
    }

    private void switchTo(String id, String name) {
        load(APP_URL + SWITCH_FRAGMENT + Uri.encode(id) + SWITCH_NAME + Uri.encode(name), true);
    }

    private static byte[] sign(PrivateKey key, byte[] data) throws Exception {
        Signature signature = signature(key);
        signature.update(data);
        return signature.sign();
    }

    private static boolean needsFingerprint(PrivateKey key) throws Exception {
        KeyFactory factory = KeyFactory.getInstance(key.getAlgorithm(), "AndroidKeyStore");
        return factory.getKeySpec(key, KeyInfo.class).isUserAuthenticationRequired();
    }

    private static int seconds(String text) {
        return Integer.parseInt(text);
    }

    private static Signature signature(PrivateKey key) throws Exception {
        Signature signature = Signature.getInstance("SHA256withECDSA");
        signature.initSign(key);
        return signature;
    }

    private static KeyStore keyStore() throws Exception {
        KeyStore store = KeyStore.getInstance("AndroidKeyStore");
        store.load(null);
        return store;
    }

    private boolean canAskFingerprint() {
        return BiometricManager.from(activity).canAuthenticate(BiometricManager.Authenticators.BIOMETRIC_STRONG)
                == BiometricManager.BIOMETRIC_SUCCESS;
    }

    private static synchronized void ensureKey() throws Exception {
        KeyStore store = keyStore();
        if (store.containsAlias(ALIAS)) {
            if (!needsFingerprint((PrivateKey) store.getKey(ALIAS, null))) {
                return;
            }
            store.deleteEntry(ALIAS);
        }
        try {
            generate(true);
        } catch (Exception e) {
            generate(false);
        }
    }

    private static void generate(boolean strongBox) throws Exception {
        KeyGenParameterSpec.Builder spec = new KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_SIGN)
                .setAlgorithmParameterSpec(new ECGenParameterSpec("secp256r1"))
                .setDigests(KeyProperties.DIGEST_SHA256)
                .setUserAuthenticationRequired(false);
        if (strongBox && Build.VERSION.SDK_INT >= 28) {
            spec.setIsStrongBoxBacked(true);
        }
        KeyPairGenerator generator = KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, "AndroidKeyStore");
        generator.initialize(spec.build());
        generator.generateKeyPair();
    }

    private void guardTheApp() {
        activity.getLifecycle().addObserver(new DefaultLifecycleObserver() {
            @Override
            public void onStart(LifecycleOwner owner) {
                lockIfDue();
            }

            @Override
            public void onStop(LifecycleOwner owner) {
                leftAt = SystemClock.elapsedRealtime();
            }
        });
    }

    private void lockIfDue() {
        if (!canAskFingerprint()) {
            return;
        }
        long now = SystemClock.elapsedRealtime();
        long window = prefs.getInt(WINDOW, DEFAULT_WINDOW) * 1000L;
        boolean due = unlockedAt < 0 || (leftAt >= 0 && now - unlockedAt >= window);
        if (!due) {
            return;
        }
        showLockScreen();
        askFingerprint();
    }

    private void showLockScreen() {
        if (lockScreen != null) {
            ((ViewGroup) lockScreen.getParent()).removeView(lockScreen);
        }
        lockScreen = LockScreen.build(activity, isNight(), NAME, UNLOCK, v -> askFingerprint());
        activity.addContentView(lockScreen, new ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        tintBars(isNight());
        webView.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
        backWhileLocked.setEnabled(true);
    }

    private void askFingerprint() {
        if (prompting) {
            return;
        }
        prompting = true;
        BiometricPrompt prompt = new BiometricPrompt(activity, ContextCompat.getMainExecutor(activity),
                new BiometricPrompt.AuthenticationCallback() {
                    @Override
                    public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result) {
                        prompting = false;
                        unlockedAt = SystemClock.elapsedRealtime();
                        leftAt = -1;
                        lockScreen.setVisibility(View.GONE);
                        tintBars(isNight());
                        webView.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_AUTO);
                        backWhileLocked.setEnabled(false);
                    }

                    @Override
                    public void onAuthenticationError(int code, CharSequence message) {
                        prompting = false;
                    }
                });
        prompt.authenticate(new BiometricPrompt.PromptInfo.Builder()
                .setTitle(UNLOCK_TITLE)
                .setNegativeButtonText(CANCEL)
                .setAllowedAuthenticators(BiometricManager.Authenticators.BIOMETRIC_STRONG)
                .build());
    }

    private static String text(String base64) {
        return new String(Base64.decode(base64, Base64.NO_WRAP), StandardCharsets.UTF_8);
    }

    private static String ok(String value) {
        return reply(true, value, null, null);
    }

    private static String failure(String code, String message) {
        return reply(false, null, code, message);
    }

    private static String failed(Throwable t) {
        Log.w(TAG, "failed: " + t.getClass().getSimpleName());
        return failure("failed", t.getClass().getSimpleName() + ": " + t.getMessage());
    }

    private static String asciiOnly(String json) {
        StringBuilder out = new StringBuilder(json.length());
        for (int i = 0; i < json.length(); i++) {
            char c = json.charAt(i);
            if (c > 126) {
                out.append(String.format("\\u%04x", (int) c));
            } else {
                out.append(c);
            }
        }
        return out.toString();
    }

    private static String reply(boolean ok, String value, String error, String message) {
        try {
            JSONObject out = new JSONObject();
            out.put("ok", ok);
            out.put("value", value);
            out.put("error", error);
            out.put("message", message);
            return asciiOnly(out.toString());
        } catch (Exception e) {
            return "{\"ok\":false,\"error\":\"failed\",\"message\":\"reply\"}";
        }
    }
}
