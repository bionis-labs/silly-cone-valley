import type { Thread } from "../api.ts";
import { bust, bustStateOf, toTheWaist } from "../bust.ts";
import { h, isShown } from "../dom.ts";
import { showPack } from "../pack.ts";
import { landedKey, leanStep, nextFrameIn, poseAt, type Presence, presenceOf } from "../presence.ts";
import type { Store } from "../store.ts";
import { floorViewOf } from "./floorview.ts";
import { browserMotion, MOTION, PIXEL, type MotionEnv } from "./motion.ts";

const LEAN = [{ translate: "0 0" }, { translate: "4px 2px", offset: 0.4 }, { translate: "0 0" }];

export function createPresenceBust(store: Store, personaId: string, motion: MotionEnv = browserMotion()) {
  const face = h("span", { class: "presence-face" });
  const word = h("span", { class: "presence-word" });
  const node = h("div", { class: "presence", "aria-hidden": "true", hidden: true }, face, word);
  let presence: Presence | null = null;
  let shown = "";
  let seen: string | null = null;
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

  function leanIn() {
    if (!motion.allowed() || !isShown(node) || typeof node.animate !== "function") return;
    node.animate(LEAN, { duration: MOTION.slow, easing: PIXEL });
  }

  function update(thread: Thread | null) {
    if (closed) return;
    presence = presenceOf(floorViewOf(store, showPack, Date.now()), personaId, showPack);
    node.hidden = presence === null;
    const step = leanStep(seen, landedKey(thread?.items ?? []), thread !== null);
    seen = step.seen;
    const key = JSON.stringify([presence?.kind, presence?.look, motion.allowed()]);
    if (key !== shown) {
      shown = key;
      tick = 0;
      word.textContent = presence?.word ?? "";
      draw();
    }
    schedule();
    if (step.lean) leanIn();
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
