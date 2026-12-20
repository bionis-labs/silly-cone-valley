import { bust, bustStateOf, toTheWaist } from "../bust.ts";
import { h, isShown } from "../dom.ts";
import { showPack } from "../pack.ts";
import { nextFrameIn, poseAt, type Presence, presenceOf } from "../presence.ts";
import type { Store } from "../store.ts";
import { floorViewOf } from "./floorview.ts";
import { browserMotion, type MotionEnv } from "./motion.ts";

export function createPresenceBust(store: Store, personaId: string, motion: MotionEnv = browserMotion()) {
  const face = h("span", { class: "presence-face" });
  const word = h("span", { class: "presence-word" });
  const node = h("div", { class: "presence", "aria-hidden": "true" }, face, word);
  let presence: Presence | null = null;
  let shown = "";
  let tick = 0;
  let timer = 0;
  let closed = false;

  const draw = () => {
    if (presence === null) return;
    face.replaceChildren(bust(presence.look, "md", bustStateOf(presence.kind), true, toTheWaist(poseAt(presence, tick, motion.allowed()))));
  };

  function schedule() {
    const wait = closed || !isShown(node) ? null : nextFrameIn(presence, motion.allowed(), true);
    if (wait === null) {
      window.clearInterval(timer);
      timer = 0;
      return;
    }
    if (timer !== 0) return;
    timer = window.setInterval(() => {
      schedule();
      if (timer === 0) return;
      tick++;
      draw();
    }, wait);
  }

  function update() {
    if (closed) return;
    presence = presenceOf(floorViewOf(store, showPack, Date.now()), personaId, showPack);
    node.hidden = presence === null && store.roster.length > 0;
    const key = JSON.stringify([presence?.kind, presence?.look, motion.allowed()]);
    if (key !== shown) {
      shown = key;
      tick = 0;
      word.textContent = presence?.word ?? "";
      draw();
    }
    schedule();
  }

  const resume = () => schedule();
  document.addEventListener("visibilitychange", resume);

  return {
    node,
    update,
    close() {
      closed = true;
      window.clearInterval(timer);
      timer = 0;
      document.removeEventListener("visibilitychange", resume);
    },
  };
}
