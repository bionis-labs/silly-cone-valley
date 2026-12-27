import { fetchAppearance, fetchPushWire, sendPush } from "./api.ts";
import { announce } from "./dom.ts";
import { startConnection } from "./connection.ts";
import { startGithubPoll } from "./githubpoll.ts";
import { installShareReceiver } from "./incoming.ts";
import { startRemoteLook } from "./mobilelook.ts";
import { routeHref } from "./mobilemodel.ts";
import { startPhoneBack } from "./phoneback.ts";
import { startPhoneBars, type BarsWindow } from "./phonebars.ts";
import { sitePrefs, startPrefs } from "./prefs.ts";
import { startPushSync, type PushWindow } from "./pushsync.ts";
import { Store } from "./store.ts";
import { lastSearchHref } from "./views/search.ts";
import { browserMotion, startMotion } from "./views/motion.ts";
import { mountMobile } from "./views/mobile.ts";

installShareReceiver(window, () => {
  window.location.hash = routeHref("incoming");
});
startPrefs();
startPhoneBars(window as BarsWindow, sitePrefs, window.matchMedia("(prefers-color-scheme: dark)"));
startMotion(document, browserMotion());

const store = new Store();
store.say = announce;
startPhoneBack(window, document, () => lastSearchHref(store));
startRemoteLook(store, sitePrefs, fetchAppearance);
startConnection({ replace: () => {}, apply: () => {} }, store);
startGithubPoll(store, document, (run, ms) => void window.setInterval(run, ms));

startPushSync({
  win: window as PushWindow,
  read: fetchPushWire,
  send: sendPush,
  live: (run) => {
    const looking = () => store.connection === "live" && document.visibilityState === "visible";
    let was = false;
    const check = () => {
      const now = looking();
      if (now && !was) run();
      was = now;
    };
    document.addEventListener("visibilitychange", check);
    const unsubscribe = store.subscribe(check);
    check();
    return () => {
      document.removeEventListener("visibilitychange", check);
      unsubscribe();
    };
  },
});

mountMobile(document.getElementById("mobile")!, store);
