# Building the Android APK

Run from `cmd/scv-mobile`. Needs the Android SDK and NDK (`ANDROID_HOME`), a JDK 17 or newer, `wails3` 3.1.0 and Node.

```
bash ../../scripts/mobile-android-patch.sh
wails3 task android:build ARCH=arm64
wails3 task android:assemble:apk
```

The APK is `bin/scvmobile.apk` (app id `com.bionislabs.scvmobile`, name Silly-Cone Valley). Its Go code is built with `-tags android,production`, and Gradle assembles it as a debug APK signed with the debug key.

- The patch script runs first because it sets the build tag in `build/android/Taskfile.yml`, which `android:build` reads. It is safe to repeat, and `android:assemble:apk` runs it again.
- `android:build` builds the page (`npm run build:mobile` in `frontend/`), writes `build/android/overlay.json` and `gen/`, and compiles `libwails.so`.
- What the script changes in the generated project: the app id and name, `KeyVault.java`, `LockScreen.java`, `WailsRoutes.java`, `ShareTarget.java`, `FileSaver.java`, `PushTarget.java` and `PushService.java` copied in from `android/` with the install line in `MainActivity`, the biometric dependency, the `firebase-messaging` dependency (24.1.2, the newest that takes `minSdk` 21; 25.x needs 23 and 26.x needs 24), the notification permission, the `PushService` entry and the status bar icon `ic_stat_notice`, the refusal of the `/wails/` routes, Back through the dispatcher, the page address out of the log, the launcher icons, the production build tag, `WailsBridge.devServerURL` returning `null` (so no launch intent can point the WebView at another page), the camera and location permissions removed, `allowBackup="false"`, and the configuration changes the activity handles itself (size, layout, display size, font size, keyboard, navigation, language, layout direction, dark mode). Under Wails 3.1.0 any recreation that is left closes the app, because a second start of `main` in the same process cannot run the app again; the owner opens it again.
- System bars: `android/theme/values/themes.xml` and `values-night/themes.xml` replace the generated theme, so the status and navigation bars are transparent over the page colour (`#F4F8FD` light, `#060C14` dark) with dark or light icons to match. While a Remote's page is on top, `KeyVault` takes the icon colour from that page (`scvBars.light`, called by `frontend/src/phonebars.ts`), because the page follows the look of the Remote and not the dark mode of the phone. Everywhere else it follows the phone, including a dark-mode switch while the app runs, because the activity handles `uiMode` itself and never recreates.
- Back: while a Remote's page is on top, `KeyVault` asks the page (`window.scvBack`, `frontend/src/phoneback.ts`). The page closes an open dialog or menu, or goes up one screen, with the Inbox as the last one. On the Inbox, or when the page does not answer within half a second (an older Remote has no `scvBack`), a toast says that a second press within 2.5 seconds opens the list of Remotes. While the app is reconnecting, one press opens the list.
- Files: a WebView saves nothing by itself, so `FileSaver` takes the download of a file under the engine's `/shared/`, writes it to the phone's Downloads folder with the page's cookie, and opens it in another app when the page cannot show that kind (a PDF, a zip). It needs Android 10 or newer. Any other download is ignored.
- The launcher icon is the Mac icon's voxel cone as an Android adaptive icon (foreground vector, the navy background colour, a monochrome layer for themed icons and legacy PNGs). `bash ../../scripts/mobile-android-icons.sh` redraws it from `build/appicon.icon` into `android/icons/res` (committed, needs `python3`); the patch script copies that over the generated `res` and checks the manifest points at it.
- `build/android` is the generated Gradle project, kept in git with the script's changes applied except `KeyVault.java`, `LockScreen.java` and `WailsRoutes.java`, which the script copies in from `android/`.
- If you regenerate it with `wails3 generate build-assets`, run the script again and read its `failed:` lines.
- If the APK size jumps, delete `build/android/app/build` and `bin` and build again.
- Install with `adb install -r bin/scvmobile.apk`. Never use `android:run:device`, it uninstalls the app first.
- The engine embeds `frontend/dist`. For a device test run `cd frontend && npm run build` first, then build `scvd`, then the three commands above, or the phone loads a stale `mobile.html`.

## Before a release build

- Sign with a real key: set `ANDROID_KEYSTORE_FILE`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` and `ANDROID_KEY_PASSWORD`, then assemble `release`. Without them `build.gradle` signs `release` with the debug key.
- If `minifyEnabled` is turned on, add `-keep class com.wails.app.KeyVault { *; }` and `-keep class com.wails.app.PushTarget$Bridge { *; }` to `proguard-rules.pro`. The Go side calls `publicKey`, `keyWindow`, `signWithPrompt`, `cancelPrompt`, `isInvalidated`, `reset` and `navigate` by name through JNI, and R8 would rename or drop them.
- Raise `minSdk` from 21 to 23 (and `firebase-messaging` to 25.1.3 with it). `KeyVault` uses `KeyGenParameterSpec`, which API 21 and 22 do not have, so the app would fail there when it makes the phone's key.
