import { suppressNativeMenu } from "./nativemenu.ts";
import { announce } from "./dom.ts";
import { startConnection } from "./connection.ts";
import { startGithubPoll } from "./githubpoll.ts";
import { messageText, type MiniMessage } from "./minimodel.ts";
import { startPrefs } from "./prefs.ts";
import { Store } from "./store.ts";
import { browserMotion, startMotion } from "./views/motion.ts";
import { mountMini } from "./views/mini.ts";
import { browserPageHands, startPageHands } from "./views/pagehand.ts";

type Bridge = { postMessage: (message: string) => void };

const bridgeOf = (): Bridge | null => {
  const scope = window as unknown as { webkit?: { messageHandlers?: { external?: Bridge } }; chrome?: { webview?: Bridge } };
  return scope.webkit?.messageHandlers?.external ?? scope.chrome?.webview ?? null;
};

function tell(message: MiniMessage) {
  const bridge = bridgeOf();
  if (bridge !== null) bridge.postMessage(messageText(message));
  else if (message.kind === "open") window.location.assign(new URL(`/${message.href}`, window.location.origin));
}

startPrefs();
startPageHands(browserPageHands());
startMotion(document, browserMotion());

const store = new Store();
store.say = announce;
startConnection({ replace: () => {}, apply: () => {} }, store);
startGithubPoll(store, document, (run, ms) => void window.setInterval(run, ms));

const env = {
  wall: () => Date.now(),
  later: (ms: number, run: () => void) => {
    const timer = window.setTimeout(run, ms);
    return () => window.clearTimeout(timer);
  },
};

mountMini(
  { needs: document.getElementById("mini-needs")!, grid: document.getElementById("mini-grid")!, open: document.getElementById("mini-open") as HTMLButtonElement },
  store,
  env,
  (href) => tell({ kind: "open", href }),
  (width, height) => tell({ kind: "size", width, height }),
);

suppressNativeMenu(document);

document.addEventListener("keydown", (event) => {
  if (event.key === "Escape") tell({ kind: "hide" });
});
