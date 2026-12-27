//go:build !android

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	stepCount   = 23
	patchScript = "../../scripts/mobile-android-patch.sh"
	iconScript  = "../../scripts/mobile-android-icons.sh"
	iconsSource = "android/icons"
)

var generatedProject = map[string]string{
	"Taskfile.yml":                                      "vars:\n  APP_ID: '{{.APP_ID | default \"dev.wails.app\"}}'\ntasks:\n  build:\n    cmds:\n      - go build -buildmode=c-shared -tags android,debug -buildvcs=false -o libwails.so .\n",
	"app/build.gradle":                                  "android {\n    defaultConfig {\n        applicationId = \"com.wails.app\"\n    }\n}\n\ndependencies {\n    implementation 'androidx.appcompat:appcompat:1.6.1'\n}\n",
	"app/src/main/res/values/strings.xml":               "<resources>\n    <string name=\"app_name\">Wails App</string>\n</resources>\n",
	"app/src/main/AndroidManifest.xml":                  "<manifest>\n    <uses-permission android:name=\"android.permission.INTERNET\" />\n    <uses-permission android:name=\"android.permission.USE_BIOMETRIC\" />\n    <uses-permission android:name=\"android.permission.ACCESS_FINE_LOCATION\" />\n    <uses-permission android:name=\"android.permission.ACCESS_COARSE_LOCATION\" />\n    <uses-permission android:name=\"android.permission.CAMERA\" />\n    <uses-permission android:name=\"android.permission.FOREGROUND_SERVICE\" />\n    <application\n        android:allowBackup=\"true\"\n        android:label=\"@string/app_name\"\n        android:theme=\"@style/Theme.WailsApp\">\n        <activity\n            android:name=\".MainActivity\"\n            android:configChanges=\"orientation|screenSize|keyboardHidden|uiMode\">\n            <intent-filter>\n                <action android:name=\"android.intent.action.MAIN\" />\n                <category android:name=\"android.intent.category.LAUNCHER\" />\n            </intent-filter>\n        </activity>\n    </application>\n</manifest>\n",
	"app/src/main/java/com/wails/app/WailsBridge.java":  "class WailsBridge {\n    public static String devServerURL(Activity activity) {\n        if (debuggable(activity)) return null;\n        String server = activity.getIntent().getStringExtra(\"FRONTEND_DEVSERVER_URL\");\n        return isDevLoopbackURL(server) ? server : null;\n    }\n\n    private static boolean isDevLoopbackURL(String value) {\n        return value != null;\n    }\n}\n",
	"app/src/main/res/mipmap-mdpi/ic_launcher.png":      "template icon",
	"app/src/main/java/com/wails/app/MainActivity.java": "class MainActivity {\n    private ConnectivityManager.NetworkCallback networkCallback;\n\n    public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {\n        return null;\n    }\n\n    void setupWebView() {\n        String path = request.getUrl().getPath();\n        if (path.startsWith(\"/wails/\")) {\n            bridge.serveAsset(path);\n        }\n        webView.addJavascriptInterface(new WailsJSBridge(bridge, webView), \"wails\");\n        webView.setWebChromeClient(null);\n    }\n\n    void onPageFinished(String url) {\n        if (DEBUG) Log.d(TAG, \"Page loaded: \" + url);\n        bridge.onPageFinished(url);\n    }\n\n    public void onBackPressed() {\n        if (webView.canGoBack()) {\n            webView.goBack();\n        } else {\n            super.onBackPressed();\n        }\n    }\n}\n",
}

func writeProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range generatedProject {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	return dir
}

func runPatch(t *testing.T, args ...string) (string, int) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	out, err := exec.Command(bash, append([]string{patchScript}, args...)...).CombinedOutput()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return string(out), exit.ExitCode()
	}
	require.NoError(t, err)
	return string(out), 0
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		files[path] = string(content)
		return err
	}))
	return files
}

func TestPatchScript_PatchesAFreshProjectAndASecondRunChangesNothing(t *testing.T) {
	dir := writeProject(t)

	out, code := runPatch(t, "--check", dir)
	require.Equal(t, 1, code)
	require.Equal(t, stepCount, strings.Count(out, "unpatched:"), out)

	out, code = runPatch(t, dir)
	require.Zero(t, code, out)
	require.Equal(t, stepCount, strings.Count(out, "patched:"), out)
	require.NotContains(t, out, "unpatched:")
	after := snapshot(t, dir)

	out, code = runPatch(t, dir)
	require.Zero(t, code, out)
	require.Equal(t, stepCount, strings.Count(out, "already:"), out)
	require.Equal(t, after, snapshot(t, dir))
	_, code = runPatch(t, "--check", dir)
	require.Zero(t, code)

	read := func(name string) string { return after[filepath.Join(dir, filepath.FromSlash(name))] }
	require.Contains(t, read("app/build.gradle"), `applicationId = "com.bionislabs.scvmobile"`)
	require.Contains(t, read("app/build.gradle"), "implementation 'androidx.biometric:biometric:1.1.0'")
	require.Contains(t, read("Taskfile.yml"), `default "com.bionislabs.scvmobile"`)
	require.Contains(t, read("app/src/main/res/values/strings.xml"), ">Silly-Cone Valley<")
	activity := read("app/src/main/java/com/wails/app/MainActivity.java")
	require.Equal(t, 1, strings.Count(activity, "KeyVault.install(this, webView, bridge);"))
	require.Less(t, strings.Index(activity, `"wails");`), strings.Index(activity, "KeyVault.install"))
	require.Contains(t, after[filepath.Join(dir, "app/src/main/java/com/wails/app/KeyVault.java")], "class KeyVault")
	require.Contains(t, after[filepath.Join(dir, "app/src/main/java/com/wails/app/LockScreen.java")], "class LockScreen")
	require.Contains(t, after[filepath.Join(dir, "app/src/main/java/com/wails/app/WailsRoutes.java")], "class WailsRoutes")
	require.Equal(t, 1, strings.Count(activity, "if (KeyVault.refuses(path)) {\n                        return KeyVault.refusal();"))
	require.Less(t, strings.Index(activity, "String path ="), strings.Index(activity, "KeyVault.refuses(path)"))
	require.Less(t, strings.Index(activity, "KeyVault.refuses(path)"), strings.Index(activity, "bridge.serveAsset"))
	require.NotContains(t, activity, "goBack")
	require.Contains(t, activity, `Log.d(TAG, "Page loaded");`)
	require.NotContains(t, activity, "Page loaded: ")
	require.Equal(t, 2, strings.Count(activity, "super.onBackPressed();"))
	require.Equal(t, 1, strings.Count(activity, "ShareTarget.accept(this, webView, getIntent());"))
	require.Equal(t, 1, strings.Count(activity, "ShareTarget.accept(this, webView, intent);"))
	require.Equal(t, 1, strings.Count(activity, "protected void onNewIntent(Intent intent) {"))
	require.Equal(t, 1, strings.Count(activity, "ShareTarget.deliver(view);"))
	require.Less(t, strings.Index(activity, "ShareTarget.serve(request)"), strings.Index(activity, "String path ="))
	require.Greater(t, strings.Index(activity, "ShareTarget.accept(this, webView, getIntent());"), strings.Index(activity, "KeyVault.install"))
	require.Contains(t, after[filepath.Join(dir, "app/src/main/java/com/wails/app/ShareTarget.java")], "class ShareTarget")
	require.Contains(t, read("app/src/main/java/com/wails/app/FileSaver.java"), "class FileSaver")

	for _, name := range []string{"values/ic_launcher_background.xml", "drawable/ic_launcher_foreground.xml", "drawable/ic_launcher_monochrome.xml", "mipmap-anydpi-v26/ic_launcher.xml", "mipmap-anydpi-v26/ic_launcher_round.xml", "mipmap-xxxhdpi/ic_launcher_round.png"} {
		require.Contains(t, after, filepath.Join(dir, "app/src/main/res", filepath.FromSlash(name)), name)
	}
	want, err := os.ReadFile(filepath.Join(iconsSource, "res/mipmap-mdpi/ic_launcher.png"))
	require.NoError(t, err)
	require.Equal(t, string(want), read("app/src/main/res/mipmap-mdpi/ic_launcher.png"))
	require.Contains(t, read("app/src/main/res/mipmap-anydpi-v26/ic_launcher.xml"), "<monochrome")
	manifest := read("app/src/main/AndroidManifest.xml")
	require.Equal(t, 1, strings.Count(manifest, `android:icon="@mipmap/ic_launcher"`))
	require.Equal(t, 1, strings.Count(manifest, `android:roundIcon="@mipmap/ic_launcher_round"`))
	for _, gone := range []string{"CAMERA", "ACCESS_FINE_LOCATION", "ACCESS_COARSE_LOCATION"} {
		require.NotContains(t, manifest, gone)
	}
	for _, kept := range []string{"INTERNET", "USE_BIOMETRIC", "FOREGROUND_SERVICE", "POST_NOTIFICATIONS"} {
		require.Contains(t, manifest, `"android.permission.`+kept+`"`)
	}
	require.Equal(t, 1, strings.Count(manifest, `<action android:name="android.intent.action.SEND" />`))
	require.Equal(t, 1, strings.Count(manifest, `<action android:name="android.intent.action.SEND_MULTIPLE" />`))
	require.Less(t, strings.Index(manifest, "LAUNCHER"), strings.Index(manifest, "action.SEND"))
	require.Contains(t, manifest, `android:allowBackup="false"`)
	require.NotContains(t, manifest, `android:allowBackup="true"`)
	require.Contains(t, manifest, `android:configChanges="orientation|screenSize|screenLayout|smallestScreenSize|density|fontScale|keyboard|keyboardHidden|navigation|locale|layoutDirection|uiMode"`)

	require.Contains(t, read("Taskfile.yml"), "-tags android,production -buildvcs=false")
	require.NotContains(t, read("Taskfile.yml"), "android,debug")
	bridge := read("app/src/main/java/com/wails/app/WailsBridge.java")
	require.Contains(t, bridge, "public static String devServerURL(Activity activity) {\n        return null;\n    }\n\n    private static boolean isDevLoopbackURL(String value) {\n        return value != null;\n    }\n")
	require.NotContains(t, bridge, "getStringExtra")
}

func TestPatchScript_AddsThePushClassesTheLibraryAndTheManifestEntries(t *testing.T) {
	dir := writeProject(t)

	out, code := runPatch(t, dir)
	require.Zero(t, code, out)
	after := snapshot(t, dir)
	out, code = runPatch(t, dir)
	require.Zero(t, code, out)
	require.NotContains(t, out, "patched:")
	require.Equal(t, after, snapshot(t, dir))
	out, code = runPatch(t, "--check", dir)
	require.Zero(t, code, out)

	read := func(name string) string { return after[filepath.Join(dir, filepath.FromSlash(name))] }
	java := "app/src/main/java/com/wails/app/"
	require.Contains(t, read(java+"PushTarget.java"), "class PushTarget")
	require.Contains(t, read(java+"PushService.java"), "class PushService extends FirebaseMessagingService")
	require.Contains(t, read(java+"PushTarget.java"), "public String takeLink()")
	require.NotContains(t, read(java+"PushTarget.java"), "location.hash")
	require.NotContains(t, read(java+"PushTarget.java"), "evaluateJavascript")
	require.Equal(t, 1, strings.Count(read("app/build.gradle"), "implementation 'com.google.firebase:firebase-messaging:24.1.2'"))
	require.NotContains(t, read("app/build.gradle"), "google-services")
	manifest := read("app/src/main/AndroidManifest.xml")
	require.Equal(t, 1, strings.Count(manifest, `<uses-permission android:name="android.permission.POST_NOTIFICATIONS" />`))
	require.Equal(t, 1, strings.Count(manifest, `<service android:name=".PushService" android:exported="false">`))
	require.Equal(t, 1, strings.Count(manifest, `<action android:name="com.google.firebase.MESSAGING_EVENT" />`))
	require.Less(t, strings.Index(manifest, `.PushService`), strings.Index(manifest, "</application>"))
	require.Contains(t, read("app/src/main/res/drawable/ic_stat_notice.xml"), "<vector")
	activity := read(java + "MainActivity.java")
	require.Equal(t, 1, strings.Count(activity, "PushTarget.accept(this, getIntent());"))
	require.Equal(t, 1, strings.Count(activity, "PushTarget.accept(this, intent);"))
	require.Equal(t, 1, strings.Count(activity, "PushTarget.deliver(webView);"))
	require.Equal(t, 1, strings.Count(activity, "PushTarget.deliver(view);"))
	require.Greater(t, strings.Index(activity, "PushTarget.accept(this, getIntent());"), strings.Index(activity, "ShareTarget.accept(this, webView, getIntent());"))
}

func TestPatchScript_AManifestThatPointsAtAnotherIconIsRewritten(t *testing.T) {
	dir := writeProject(t)
	manifest := filepath.Join(dir, "app/src/main/AndroidManifest.xml")
	require.NoError(t, os.WriteFile(manifest, []byte("<manifest>\n    <application\n        android:icon=\"@drawable/other\"\n        android:roundIcon=\"@drawable/other_round\"\n        android:label=\"@string/app_name\">\n        <activity android:configChanges=\"orientation\">\n            <intent-filter>\n                <category android:name=\"android.intent.category.LAUNCHER\" />\n            </intent-filter>\n        </activity>\n    </application>\n</manifest>\n"), 0o644))

	out, code := runPatch(t, dir)

	require.Zero(t, code, out)
	content, err := os.ReadFile(manifest)
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(content), `android:icon="@mipmap/ic_launcher"`))
	require.Equal(t, 1, strings.Count(string(content), `android:roundIcon="@mipmap/ic_launcher_round"`))
	require.NotContains(t, string(content), "@drawable/other")
}

func TestIconScript_RewritesTheCommittedIconsByteForByte(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	out := t.TempDir()

	output, err := exec.Command(bash, iconScript, out).CombinedOutput()

	require.NoError(t, err, string(output))
	relative := func(root string) map[string]string {
		files := map[string]string{}
		for path, content := range snapshot(t, root) {
			name, err := filepath.Rel(root, path)
			require.NoError(t, err)
			files[name] = content
		}
		return files
	}
	require.Equal(t, relative(filepath.Join(iconsSource, "res")), relative(filepath.Join(out, "res")))
}

func TestPatchScript_AMissingProjectExitsTwo(t *testing.T) {
	out, code := runPatch(t, filepath.Join(t.TempDir(), "nothing"))
	require.Equal(t, 2, code)
	require.Contains(t, out, "no generated Android project")
}

func TestPatchScript_AProjectWithAMissingAnchorIsLeftUntouched(t *testing.T) {
	cases := map[string]struct{ file, content, named string }{
		"no install anchor":                     {"app/src/main/java/com/wails/app/MainActivity.java", "class MainActivity {}\n", "MainActivity install line"},
		"no app name":                           {"app/src/main/res/values/strings.xml", "<resources></resources>\n", "app_name"},
		"a dev server method that never closes": {"app/src/main/java/com/wails/app/WailsBridge.java", "class WailsBridge {\n    public static String devServerURL(Activity activity) {\n        return null;\n", "dev server URL off"},
		"another Back spell":                    {"app/src/main/java/com/wails/app/MainActivity.java", "class MainActivity {\n    void a() {\n        String path = request.getUrl().getPath();\n        webView.addJavascriptInterface(new WailsJSBridge(bridge, webView), \"wails\");\n    }\n    public void onBackPressed() {\n        view.goBack();\n    }\n}\n", "Back through the dispatcher"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := writeProject(t)
			require.NoError(t, os.WriteFile(filepath.Join(dir, filepath.FromSlash(c.file)), []byte(c.content), 0o644))
			before := snapshot(t, dir)

			out, code := runPatch(t, dir)

			require.Equal(t, 1, code, out)
			require.Contains(t, out, "failed: "+c.named)
			require.NotContains(t, out, "patched:")
			require.Equal(t, before, snapshot(t, dir))
		})
	}
}

func TestPatchScript_ADevServerMethodClosedWithATabKeepsEverythingAfterIt(t *testing.T) {
	dir := writeProject(t)
	bridge := filepath.Join(dir, "app/src/main/java/com/wails/app/WailsBridge.java")
	rest := "\n    private static boolean isDevLoopbackURL(String value) {\n        return value != null;\n    }\n}\n"
	require.NoError(t, os.WriteFile(bridge, []byte("class WailsBridge {\n    public static String devServerURL(Activity activity) {\n        if (debuggable(activity)) { return null; }\n        return activity.getIntent().getStringExtra(\"FRONTEND_DEVSERVER_URL\");\n\t}\n"+rest), 0o644))

	out, code := runPatch(t, dir)

	require.Zero(t, code, out)
	content, err := os.ReadFile(bridge)
	require.NoError(t, err)
	require.Equal(t, "class WailsBridge {\n    public static String devServerURL(Activity activity) {\n        return null;\n\t}\n"+rest, string(content))
	out, code = runPatch(t, "--check", dir)
	require.Zero(t, code, out)
}

func TestPatchScript_ARewriteThatMatchesNothingFailsInsteadOfClaimingSuccess(t *testing.T) {
	dir := writeProject(t)
	gradle := filepath.Join(dir, "app/build.gradle")
	require.NoError(t, os.WriteFile(gradle, []byte("android {\n    defaultConfig {\n        applicationId \"com.wails.app\"\n    }\n}\n\ndependencies {\n}\n"), 0o644))

	out, code := runPatch(t, dir)

	require.Equal(t, 1, code)
	require.Contains(t, out, "failed: applicationId")
	require.NotContains(t, out, "patched: applicationId")
}
