import { fetchAppearance } from "./api.ts";
import { announce } from "./dom.ts";
import { startConnection } from "./connection.ts";
import { installShareReceiver } from "./incoming.ts";
import { startRemoteLook } from "./mobilelook.ts";
import { routeHref } from "./mobilemodel.ts";
import { sitePrefs, startPrefs } from "./prefs.ts";
import { Store } from "./store.ts";
import { browserMotion, startMotion } from "./views/motion.ts";
import { mountMobile } from "./views/mobile.ts";

installShareReceiver(window, () => {
  window.location.hash = routeHref("incoming");
});
startPrefs();
startMotion(document, browserMotion());

const store = new Store();
store.say = announce;
startRemoteLook(store, sitePrefs, fetchAppearance);
startConnection({ replace: () => {}, apply: () => {} }, store);

mountMobile(document.getElementById("mobile")!, store);
