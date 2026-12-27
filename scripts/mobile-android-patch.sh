#!/usr/bin/env bash
set -euo pipefail

APP_ID="com.bionislabs.scvmobile"
APP_NAME="Silly-Cone Valley"
BIOMETRIC='implementation '\''androidx.biometric:biometric:1.1.0'\'''
ANCHOR='addJavascriptInterface(new WailsJSBridge(bridge, webView), "wails");'
INSTALL='KeyVault.install(this, webView, bridge);'
PATH_ANCHOR='String path = request.getUrl().getPath();'
REFUSE='if (KeyVault.refuses(path)) {'
GO_BACK='webView.goBack();'
SUPER_BACK='super.onBackPressed();'
LOG_URL='"Page loaded: " + url'
LOG_QUIET='"Page loaded"'
DEBUG_TAGS='-tags android,debug '
PRODUCTION_TAGS='-tags android,production '
DEV_SERVER='public static String devServerURL(Activity activity) {'
BRACE_DEPTH='function depth(line, opened) { opened = gsub(/[{]/, "", line); return opened - gsub(/[}]/, "", line) }'
UNUSED_PERMISSION='<uses-permission android:name="android[.]permission[.](CAMERA|ACCESS_FINE_LOCATION|ACCESS_COARSE_LOCATION)"'
SHARE_FILTER='android.intent.action.SEND'
SHARE_FIELD='    private ConnectivityManager.NetworkCallback networkCallback;'
SHARE_INTERCEPT_ANCHOR='public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {'
SHARE_INTERCEPT='WebResourceResponse shared = ShareTarget.serve(request);'
SHARE_FINISHED_ANCHOR='bridge.onPageFinished(url);'
SHARE_FINISHED='ShareTarget.deliver(view);'
SHARE_CREATE='ShareTarget.accept(this, webView, getIntent());'
SHARE_NEW_INTENT='ShareTarget.accept(this, webView, intent);'
FIREBASE='implementation '\''com.google.firebase:firebase-messaging:24.1.2'\'''
NOTIFICATION_PERMISSION='android.permission.POST_NOTIFICATIONS'
PUSH_SERVICE='android:name=".PushService"'
PUSH_CREATE='PushTarget.accept(this, getIntent());'
PUSH_NEW_INTENT='PushTarget.accept(this, intent);'
PUSH_NEW_INTENT_DELIVER='PushTarget.deliver(webView);'
PUSH_FINISHED='PushTarget.deliver(view);'
CONFIG_CHANGES='orientation|screenSize|screenLayout|smallestScreenSize|density|fontScale|keyboard|keyboardHidden|navigation|locale|layoutDirection|uiMode'

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source_dir="$here/../cmd/scv-mobile/android"
icons_dir="$source_dir/icons/res"
classes=(KeyVault.java LockScreen.java WailsRoutes.java ShareTarget.java FileSaver.java PushTarget.java PushService.java)
theme_dir="$source_dir/theme"
theme_files=(values/themes.xml values-night/themes.xml)
push_dir="$source_dir/push"
push_files=(drawable/ic_stat_notice.xml)
check=0
project=""
for arg in "$@"; do
  if [ "$arg" = "--check" ]; then
    check=1
  else
    project="$arg"
  fi
done
project="${project:-$here/../cmd/scv-mobile/build/android}"

if [ ! -d "$project" ]; then
  echo "no generated Android project at $project; build it first with wails3 task android:build" >&2
  exit 2
fi

java_dir="$project/app/src/main/java/com/wails/app"
gradle="$project/app/build.gradle"
taskfile="$project/Taskfile.yml"
res_dir="$project/app/src/main/res"
strings_xml="$res_dir/values/strings.xml"
manifest="$project/app/src/main/AndroidManifest.xml"
activity="$java_dir/MainActivity.java"
bridge="$java_dir/WailsBridge.java"
for required in "$gradle" "$taskfile" "$strings_xml" "$activity" "$bridge" "$manifest" "$source_dir/KeyVault.java" "$source_dir/LockScreen.java" "$source_dir/WailsRoutes.java" "$source_dir/ShareTarget.java" "$source_dir/FileSaver.java" "$source_dir/PushTarget.java" "$source_dir/PushService.java" "$push_dir/drawable/ic_stat_notice.xml" "$theme_dir/values/themes.xml" "$theme_dir/values-night/themes.xml" "$icons_dir/mipmap-anydpi-v26/ic_launcher.xml"; do
  if [ ! -f "$required" ]; then
    echo "missing $required" >&2
    exit 2
  fi
done

unpatched=0

rewrite() {
  local file="$1"
  shift
  local scratch
  scratch="$(mktemp)"
  if ! "$@" <"$file" >"$scratch"; then
    rm -f "$scratch"
    echo "failed: rewriting $file stopped part way, the file is unchanged" >&2
    exit 1
  fi
  cat "$scratch" >"$file"
  rm -f "$scratch"
}

run_step() {
  local name="$1" done_fn="$2" apply_fn="$3"
  if "$done_fn"; then
    echo "already: $name"
  elif [ "$check" = 1 ]; then
    echo "unpatched: $name"
    unpatched=1
  else
    "$apply_fn"
    if ! "$done_fn"; then
      echo "failed: $name did not take effect, the generated project differs from the template this script knows" >&2
      exit 1
    fi
    echo "patched: $name"
  fi
}

keyvault_done() {
  local name
  for name in "${classes[@]}"; do
    [ -f "$java_dir/$name" ] && cmp -s "$source_dir/$name" "$java_dir/$name" || return 1
  done
}
keyvault_apply() {
  local name
  for name in "${classes[@]}"; do
    cp "$source_dir/$name" "$java_dir/$name"
  done
}
keyvault_anchor() { [ -d "$java_dir" ]; }

application_id_done() { grep -qF "applicationId = \"$APP_ID\"" "$gradle"; }
application_id_anchor() { grep -qE 'applicationId = "[^"]*"' "$gradle"; }
application_id_apply() { rewrite "$gradle" sed -E "s|applicationId = \"[^\"]*\"|applicationId = \"$APP_ID\"|"; }

app_id_done() { grep -qF "default \"$APP_ID\"" "$taskfile"; }
app_id_anchor() { grep -qE 'APP_ID \| default "[^"]*"' "$taskfile"; }
app_id_apply() { rewrite "$taskfile" sed -E "s#(APP_ID \| default \")[^\"]*(\")#\1$APP_ID\2#"; }

app_name_done() { grep -qF "<string name=\"app_name\">$APP_NAME</string>" "$strings_xml"; }
app_name_anchor() { grep -qE '<string name="app_name">[^<]*</string>' "$strings_xml"; }
app_name_apply() { rewrite "$strings_xml" sed -E "s#(<string name=\"app_name\">)[^<]*(</string>)#\1$APP_NAME\2#"; }

install_done() { grep -qF "$INSTALL" "$activity"; }
install_anchor() { grep -qF "$ANCHOR" "$activity"; }
install_apply() {
  rewrite "$activity" awk -v anchor="$ANCHOR" -v line="        $INSTALL" '
    { print }
    index($0, anchor) && !placed { print line; placed = 1 }
  '
}

biometric_done() { grep -qF "androidx.biometric" "$gradle"; }
biometric_anchor() { grep -qE '^dependencies \{' "$gradle"; }
biometric_apply() {
  rewrite "$gradle" awk -v line="    $BIOMETRIC" '
    { print }
    /^dependencies \{/ && !placed { print line; placed = 1 }
  '
}

refusal_done() { grep -qF "$REFUSE" "$activity"; }
refusal_anchor() { grep -qF "$PATH_ANCHOR" "$activity"; }
refusal_apply() {
  rewrite "$activity" awk -v anchor="$PATH_ANCHOR" -v refuse="$REFUSE" '
    { print }
    index($0, anchor) && !placed {
      print "                    " refuse
      print "                        return KeyVault.refusal();"
      print "                    }"
      placed = 1
    }
  '
}

back_body() { awk '/void onBackPressed\(\)/ { inside = 1 } inside { print } inside && /^    }/ { exit }' "$activity"; }
back_done() { back_body | grep -qF "$SUPER_BACK" && ! grep -qF "goBack(" "$activity"; }
back_anchor() { grep -qF "$GO_BACK" "$activity"; }
back_apply() { rewrite "$activity" sed "s|$GO_BACK|super.onBackPressed();|"; }

page_log_done() { ! grep -qF "$LOG_URL" "$activity"; }
page_log_anchor() { grep -qF "$LOG_URL" "$activity"; }
page_log_apply() { rewrite "$activity" awk -v from="$LOG_URL" -v to="$LOG_QUIET" '{ while ((at = index($0, from)) > 0) $0 = substr($0, 1, at - 1) to substr($0, at + length(from)); print }'; }

icon_files() { (cd "$icons_dir" && find . -type f | sort); }
icon_manifest_done() {
  grep -qF 'android:icon="@mipmap/ic_launcher"' "$manifest" && grep -qF 'android:roundIcon="@mipmap/ic_launcher_round"' "$manifest"
}
icons_done() {
  local file
  while IFS= read -r file; do
    [ -f "$res_dir/$file" ] && cmp -s "$icons_dir/$file" "$res_dir/$file" || return 1
  done < <(icon_files)
  icon_manifest_done
}
icons_anchor() { [ -d "$res_dir" ] && grep -qF '<application' "$manifest"; }
set_manifest_attribute() {
  local name="$1" value="$2"
  if grep -qF "android:$name=" "$manifest"; then
    rewrite "$manifest" sed -E "s#(android:$name=\")[^\"]*(\")#\1$value\2#"
  else
    rewrite "$manifest" awk -v line="        android:$name=\"$value\"" '
      { print }
      index($0, "<application") && !placed { print line; placed = 1 }
    '
  fi
}
icons_apply() {
  cp -R "$icons_dir/." "$res_dir/"
  grep -qF 'android:icon="@mipmap/ic_launcher"' "$manifest" || set_manifest_attribute icon "@mipmap/ic_launcher"
  grep -qF 'android:roundIcon="@mipmap/ic_launcher_round"' "$manifest" || set_manifest_attribute roundIcon "@mipmap/ic_launcher_round"
}

theme_done() {
  local file
  for file in "${theme_files[@]}"; do
    [ -f "$res_dir/$file" ] && cmp -s "$theme_dir/$file" "$res_dir/$file" || return 1
  done
}
theme_anchor() { [ -d "$res_dir/values" ]; }
theme_apply() {
  local file
  for file in "${theme_files[@]}"; do
    mkdir -p "$(dirname "$res_dir/$file")"
    cp "$theme_dir/$file" "$res_dir/$file"
  done
}

build_tag_done() { grep -qF -- "$PRODUCTION_TAGS" "$taskfile" && ! grep -qF -- "$DEBUG_TAGS" "$taskfile"; }
build_tag_anchor() { grep -qF -- "$DEBUG_TAGS" "$taskfile"; }
build_tag_apply() { rewrite "$taskfile" sed "s|$DEBUG_TAGS|$PRODUCTION_TAGS|g"; }

dev_server_body() {
  awk -v head="$DEV_SERVER" "$BRACE_DEPTH"'
    !inside && index($0, head) { inside = 1; level = depth($0); next }
    inside { level += depth($0); if (level <= 0) { closed = ($0 ~ /^[ \t]*[}][ \t]*$/); exit } print }
    END { exit !closed }
  ' "$bridge"
}
dev_server_done() {
  local body
  body="$(dev_server_body)" || return 1
  [ "$(printf '%s' "$body" | tr -d ' \t')" = "returnnull;" ]
}
dev_server_anchor() { dev_server_body >/dev/null; }
dev_server_apply() {
  rewrite "$bridge" awk -v head="$DEV_SERVER" "$BRACE_DEPTH"'
    !skip && !replaced && index($0, head) { print; print "        return null;"; skip = 1; level = depth($0); next }
    skip { level += depth($0); if (level <= 0) { skip = 0; replaced = 1; print } next }
    { print }
    END { if (skip) exit 1 }
  '
}

permissions_done() { ! grep -qE "$UNUSED_PERMISSION" "$manifest"; }
permissions_anchor() { grep -qE "$UNUSED_PERMISSION" "$manifest"; }
permissions_apply() { rewrite "$manifest" awk -v pattern="$UNUSED_PERMISSION" '$0 !~ pattern'; }

backup_done() { grep -qF 'android:allowBackup="false"' "$manifest"; }
backup_anchor() { grep -qF '<application' "$manifest"; }
backup_apply() { set_manifest_attribute allowBackup false; }

config_changes_done() { grep -qF "android:configChanges=\"$CONFIG_CHANGES\"" "$manifest"; }
config_changes_anchor() { grep -qF 'android:configChanges="' "$manifest"; }
config_changes_apply() { rewrite "$manifest" sed -E "s#(android:configChanges=\")[^\"]*(\")#\1$CONFIG_CHANGES\2#"; }

share_filter_done() { grep -qF "$SHARE_FILTER" "$manifest"; }
share_filter_anchor() { grep -qF 'android.intent.category.LAUNCHER' "$manifest" && grep -qF '</intent-filter>' "$manifest"; }
share_filter_apply() {
  rewrite "$manifest" awk '
    { print }
    index($0, "android.intent.category.LAUNCHER") { launcher = 1 }
    launcher && index($0, "</intent-filter>") && !placed {
      print "            <intent-filter>"
      print "                <action android:name=\"android.intent.action.SEND\" />"
      print "                <action android:name=\"android.intent.action.SEND_MULTIPLE\" />"
      print "                <category android:name=\"android.intent.category.DEFAULT\" />"
      print "                <data android:mimeType=\"*/*\" />"
      print "            </intent-filter>"
      placed = 1
    }
  '
}

share_activity_done() {
  grep -qF "$SHARE_CREATE" "$activity" && grep -qF "$SHARE_NEW_INTENT" "$activity" && grep -qF "$SHARE_INTERCEPT" "$activity" && grep -qF "$SHARE_FINISHED" "$activity"
}
share_activity_anchor() {
  grep -qF "$SHARE_FIELD" "$activity" && grep -qF "$SHARE_INTERCEPT_ANCHOR" "$activity" && grep -qF "$SHARE_FINISHED_ANCHOR" "$activity" && grep -qF "$ANCHOR" "$activity"
}
share_activity_apply() {
  rewrite "$activity" awk -v field="$SHARE_FIELD" -v icept_anchor="$SHARE_INTERCEPT_ANCHOR" -v icept="$SHARE_INTERCEPT" -v fin_anchor="$SHARE_FINISHED_ANCHOR" -v fin="$SHARE_FINISHED" -v install="$INSTALL" -v create="$SHARE_CREATE" -v fresh="$SHARE_NEW_INTENT" '
    { print }
    index($0, field) && !field_done {
      print ""
      print "    @Override"
      print "    protected void onNewIntent(Intent intent) {"
      print "        super.onNewIntent(intent);"
      print "        " fresh
      print "    }"
      field_done = 1
    }
    index($0, icept_anchor) && !icept_done {
      print "                " icept
      print "                if (shared != null) {"
      print "                    return shared;"
      print "                }"
      icept_done = 1
    }
    index($0, fin_anchor) && !fin_done { print "                " fin; fin_done = 1 }
    index($0, install) && !install_done {
      print "        " create
      install_done = 1
    }
  '
}

firebase_done() { grep -qF "$FIREBASE" "$gradle"; }
firebase_anchor() { grep -qE '^dependencies \{' "$gradle"; }
firebase_apply() {
  rewrite "$gradle" awk -v line="    $FIREBASE" '
    { print }
    /^dependencies \{/ && !placed { print line; placed = 1 }
  '
}

notification_permission_done() { grep -qF "$NOTIFICATION_PERMISSION" "$manifest"; }
notification_permission_anchor() { grep -qF '<application' "$manifest"; }
notification_permission_apply() {
  rewrite "$manifest" awk -v line="    <uses-permission android:name=\"$NOTIFICATION_PERMISSION\" />" '
    index($0, "<application") && !placed { print line; placed = 1 }
    { print }
  '
}

push_service_done() { grep -qF "$PUSH_SERVICE" "$manifest"; }
push_service_anchor() { grep -qF '</application>' "$manifest"; }
push_service_apply() {
  rewrite "$manifest" awk '
    index($0, "</application>") && !placed {
      print "        <service android:name=\".PushService\" android:exported=\"false\">"
      print "            <intent-filter>"
      print "                <action android:name=\"com.google.firebase.MESSAGING_EVENT\" />"
      print "            </intent-filter>"
      print "        </service>"
      placed = 1
    }
    { print }
  '
}

notification_icon_done() {
  local file
  for file in "${push_files[@]}"; do
    [ -f "$res_dir/$file" ] && cmp -s "$push_dir/$file" "$res_dir/$file" || return 1
  done
}
notification_icon_anchor() { [ -d "$res_dir" ]; }
notification_icon_apply() {
  local file
  for file in "${push_files[@]}"; do
    mkdir -p "$(dirname "$res_dir/$file")"
    cp "$push_dir/$file" "$res_dir/$file"
  done
}

push_activity_done() {
  grep -qF "$PUSH_CREATE" "$activity" && grep -qF "$PUSH_NEW_INTENT" "$activity" && grep -qF "$PUSH_NEW_INTENT_DELIVER" "$activity" && grep -qF "$PUSH_FINISHED" "$activity"
}
push_activity_anchor() { share_activity_done || share_activity_anchor; }
push_activity_apply() {
  rewrite "$activity" awk -v create_anchor="$SHARE_CREATE" -v create="$PUSH_CREATE" -v fresh_anchor="$SHARE_NEW_INTENT" -v fresh="$PUSH_NEW_INTENT" -v deliver_fresh="$PUSH_NEW_INTENT_DELIVER" -v fin_anchor="$SHARE_FINISHED" -v fin="$PUSH_FINISHED" '
    { print }
    index($0, create_anchor) && !create_done { print "        " create; create_done = 1 }
    index($0, fresh_anchor) && !fresh_done { print "        " fresh; print "        " deliver_fresh; fresh_done = 1 }
    index($0, fin_anchor) && !fin_done { print "                " fin; fin_done = 1 }
  '
}

steps=(
  "KeyVault.java, LockScreen.java, WailsRoutes.java, ShareTarget.java, FileSaver.java, PushTarget.java and PushService.java|keyvault"
  "applicationId|application_id"
  "APP_ID|app_id"
  "app_name|app_name"
  "MainActivity install line|install"
  "biometric dependency|biometric"
  "wails route refusal|refusal"
  "Back through the dispatcher|back"
  "page URL out of the log|page_log"
  "launcher icons|icons"
  "system bars follow the page theme|theme"
  "production build tag|build_tag"
  "dev server URL off|dev_server"
  "unused permissions out of the manifest|permissions"
  "backups off|backup"
  "configuration changes the activity keeps|config_changes"
  "share target filter in the manifest|share_filter"
  "share target in MainActivity|share_activity"
  "firebase messaging dependency|firebase"
  "notification permission in the manifest|notification_permission"
  "push service in the manifest|push_service"
  "notification icon|notification_icon"
  "push target in MainActivity|push_activity"
)

if [ "$check" = 0 ]; then
  missing=0
  for step in "${steps[@]}"; do
    name="${step%%|*}"
    id="${step##*|}"
    if ! "${id}_done" && ! "${id}_anchor"; then
      echo "failed: $name has nothing to patch, the generated project differs from the template this script knows" >&2
      missing=1
    fi
  done
  if [ "$missing" = 1 ]; then
    exit 1
  fi
fi

for step in "${steps[@]}"; do
  id="${step##*|}"
  run_step "${step%%|*}" "${id}_done" "${id}_apply"
done

if [ "$check" = 1 ] && [ "$unpatched" = 1 ]; then
  exit 1
fi
