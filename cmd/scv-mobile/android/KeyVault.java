package com.wails.app;

import android.content.ComponentCallbacks;
import android.content.res.Configuration;
import android.net.Uri;
import android.os.Build;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyInfo;
import android.security.keystore.KeyPermanentlyInvalidatedException;
import android.security.keystore.KeyProperties;
import android.security.keystore.UserNotAuthenticatedException;
import android.util.Base64;
import android.util.Log;
import android.webkit.WebResourceResponse;
import android.webkit.WebView;

import androidx.activity.OnBackPressedCallback;
import androidx.biometric.BiometricManager;
import androidx.biometric.BiometricPrompt;
import androidx.core.content.ContextCompat;
import androidx.core.view.WindowCompat;
import androidx.fragment.app.FragmentActivity;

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
import java.util.Map;

public class KeyVault {
    static native void nativeInit(KeyVault vault);
    static native void nativeResult(String id, String json);

    private static final String TAG = "ScvKeyVault";
    private static final String ALIAS = "scv-phone";
    private static final String APP_URL = "https://wails.localhost/";
    private static final String TITLE = "Sign in to your Mac";
    private static final String CANCEL = "Cancel";

    private static volatile boolean engineShown;
    private static volatile String engineHost = "";

    private final FragmentActivity activity;
    private final WebView webView;
    private final WailsBridge bridge;
    private final Map<String, BiometricPrompt> prompts = new HashMap<>();
    private final OnBackPressedCallback backToApp;

    private KeyVault(FragmentActivity activity, WebView webView, WailsBridge bridge) {
        this.activity = activity;
        this.webView = webView;
        this.bridge = bridge;
        this.backToApp = new OnBackPressedCallback(false) {
            @Override
            public void handleOnBackPressed() {
                load(APP_URL, true);
            }
        };
    }

    public static void install(FragmentActivity activity, WebView webView, WailsBridge bridge) {
        engineShown = false;
        KeyVault vault = new KeyVault(activity, webView, bridge);
        activity.getOnBackPressedDispatcher().addCallback(activity, vault.backToApp);
        nativeInit(vault);
        followSystemBars(activity);
    }

    private static void followSystemBars(FragmentActivity activity) {
        activity.registerComponentCallbacks(new ComponentCallbacks() {
            @Override
            public void onConfigurationChanged(Configuration config) {
                boolean night = (config.uiMode & Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES;
                WindowCompat.getInsetsController(activity.getWindow(), activity.getWindow().getDecorView())
                        .setAppearanceLightStatusBars(!night);
                WindowCompat.getInsetsController(activity.getWindow(), activity.getWindow().getDecorView())
                        .setAppearanceLightNavigationBars(!night);
            }

            @Override
            public void onLowMemory() {
            }
        });
    }

    public static boolean engineShown() {
        return engineShown;
    }

    public static boolean fromEngine(Uri uri) {
        String host = uri.getHost();
        return engineShown && host != null && host.equals(engineHost);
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

    public String publicKey(String defaultWindow) {
        try {
            synchronized (KeyVault.class) {
                if (!keyStore().containsAlias(ALIAS) && !biometricEnrolled()) {
                    return failure("not_enrolled", "No fingerprint or face unlock is set up.");
                }
                ensureKey(seconds(defaultWindow));
                byte[] spki = keyStore().getCertificate(ALIAS).getPublicKey().getEncoded();
                return ok(Base64.encodeToString(spki, Base64.NO_WRAP));
            }
        } catch (Throwable t) {
            return failed(t);
        }
    }

    public String isInvalidated() {
        try {
            KeyStore store = keyStore();
            if (!store.containsAlias(ALIAS)) {
                return ok("false");
            }
            PrivateKey key = (PrivateKey) store.getKey(ALIAS, null);
            if (key == null) {
                return ok("false");
            }
            signature(key);
            return ok("false");
        } catch (KeyPermanentlyInvalidatedException e) {
            return ok("true");
        } catch (Throwable t) {
            return ok("false");
        }
    }

    public String keyWindow(String defaultWindow) {
        try {
            synchronized (KeyVault.class) {
                if (!keyStore().containsAlias(ALIAS)) {
                    return ok(String.valueOf(seconds(defaultWindow)));
                }
                return ok(String.valueOf(windowOf((PrivateKey) keyStore().getKey(ALIAS, null))));
            }
        } catch (Throwable t) {
            return failed(t);
        }
    }

    public String reset(String window) {
        try {
            synchronized (KeyVault.class) {
                KeyStore store = keyStore();
                if (store.containsAlias(ALIAS)) {
                    store.deleteEntry(ALIAS);
                }
                ensureKey(seconds(window));
            }
            return ok("");
        } catch (Throwable t) {
            return failed(t);
        }
    }

    public String signWithPrompt(String id, String dataBase64, String reasonBase64) {
        byte[] data = Base64.decode(dataBase64, Base64.NO_WRAP);
        String reason = text(reasonBase64);
        activity.runOnUiThread(() -> prompt(id, data, reason));
        return ok("");
    }

    public String cancelPrompt(String id) {
        activity.runOnUiThread(() -> {
            BiometricPrompt prompt = prompts.remove(id);
            if (prompt != null) {
                prompt.cancelAuthentication();
            }
        });
        return ok("");
    }

    private void load(String url, boolean bridges) {
        activity.runOnUiThread(() -> {
            if (bridges) {
                webView.addJavascriptInterface(new WailsJSBridge(bridge, webView), "wails");
            } else {
                webView.removeJavascriptInterface("wails");
            }
            engineShown = !bridges;
            engineHost = bridges ? "" : String.valueOf(Uri.parse(url).getHost());
            backToApp.setEnabled(!bridges);
            webView.loadUrl(url);
        });
    }

    private void prompt(String id, byte[] data, String reason) {
        try {
            PrivateKey key = (PrivateKey) keyStore().getKey(ALIAS, null);
            if (key == null) {
                deliver(id, failure("failed", "no key"));
                return;
            }
            boolean windowed = windowOf(key) > 0;
            if (windowed) {
                try {
                    deliver(id, ok(Base64.encodeToString(sign(key, data), Base64.NO_WRAP)));
                    return;
                } catch (UserNotAuthenticatedException e) {
                    Log.i(TAG, "the unlock window is over");
                }
            }
            Signature signature = windowed ? null : signature(key);
            BiometricPrompt prompt = new BiometricPrompt(activity, ContextCompat.getMainExecutor(activity),
                    new BiometricPrompt.AuthenticationCallback() {
                        @Override
                        public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result) {
                            prompts.remove(id);
                            try {
                                if (windowed) {
                                    deliver(id, ok(Base64.encodeToString(sign(key, data), Base64.NO_WRAP)));
                                    return;
                                }
                                Signature signed = result.getCryptoObject().getSignature();
                                signed.update(data);
                                deliver(id, ok(Base64.encodeToString(signed.sign(), Base64.NO_WRAP)));
                            } catch (KeyPermanentlyInvalidatedException e) {
                                deliver(id, failure("invalidated", "The key was invalidated."));
                            } catch (Throwable t) {
                                deliver(id, failed(t));
                            }
                        }

                        @Override
                        public void onAuthenticationError(int code, CharSequence message) {
                            prompts.remove(id);
                            deliver(id, failure(endOf(code), String.valueOf(message)));
                        }
                    });
            BiometricPrompt.PromptInfo info = new BiometricPrompt.PromptInfo.Builder()
                    .setTitle(TITLE)
                    .setSubtitle(reason)
                    .setNegativeButtonText(CANCEL)
                    .setAllowedAuthenticators(BiometricManager.Authenticators.BIOMETRIC_STRONG)
                    .build();
            prompts.put(id, prompt);
            if (windowed) {
                prompt.authenticate(info);
            } else {
                prompt.authenticate(info, new BiometricPrompt.CryptoObject(signature));
            }
        } catch (KeyPermanentlyInvalidatedException e) {
            deliver(id, failure("invalidated", "The key was invalidated."));
        } catch (Throwable t) {
            prompts.remove(id);
            deliver(id, failed(t));
        }
    }

    private static String endOf(int code) {
        if (code == BiometricPrompt.ERROR_USER_CANCELED || code == BiometricPrompt.ERROR_NEGATIVE_BUTTON) return "cancelled";
        if (code == BiometricPrompt.ERROR_CANCELED) return "interrupted";
        return "failed";
    }

    private static byte[] sign(PrivateKey key, byte[] data) throws Exception {
        Signature signature = signature(key);
        signature.update(data);
        return signature.sign();
    }

    private static int windowOf(PrivateKey key) throws Exception {
        KeyFactory factory = KeyFactory.getInstance(key.getAlgorithm(), "AndroidKeyStore");
        int seconds = factory.getKeySpec(key, KeyInfo.class).getUserAuthenticationValidityDurationSeconds();
        return Math.max(seconds, 0);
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

    private boolean biometricEnrolled() {
        return BiometricManager.from(activity).canAuthenticate(BiometricManager.Authenticators.BIOMETRIC_STRONG)
                != BiometricManager.BIOMETRIC_ERROR_NONE_ENROLLED;
    }

    private static synchronized void ensureKey(int window) throws Exception {
        if (keyStore().containsAlias(ALIAS)) {
            return;
        }
        try {
            generate(true, window);
        } catch (Exception e) {
            generate(false, window);
        }
    }

    private static void generate(boolean strongBox, int window) throws Exception {
        KeyGenParameterSpec.Builder spec = new KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_SIGN)
                .setAlgorithmParameterSpec(new ECGenParameterSpec("secp256r1"))
                .setDigests(KeyProperties.DIGEST_SHA256)
                .setUserAuthenticationRequired(true)
                .setInvalidatedByBiometricEnrollment(true);
        if (Build.VERSION.SDK_INT >= 30) {
            spec.setUserAuthenticationParameters(window, KeyProperties.AUTH_BIOMETRIC_STRONG);
        } else if (window > 0) {
            spec.setUserAuthenticationValidityDurationSeconds(window);
        }
        if (strongBox && Build.VERSION.SDK_INT >= 28) {
            spec.setIsStrongBoxBacked(true);
        }
        KeyPairGenerator generator = KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, "AndroidKeyStore");
        generator.initialize(spec.build());
        generator.generateKeyPair();
    }

    private static void deliver(String id, String json) {
        nativeResult(id, json);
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
