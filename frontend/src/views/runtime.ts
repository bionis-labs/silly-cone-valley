import { checkRuntime, messageOf, type RuntimeCheck } from "../api.ts";
import { runtimeLabel, runtimeNotice, runtimeUsing, pieces } from "../runtimemodel.ts";
import { announce, h } from "../dom.ts";
import type { Store } from "../store.ts";
import { laneNeeds } from "./lane.ts";

const withCode = (text: string): (Node | string)[] => pieces(text).map((piece) => (piece.code ? h("code", {}, piece.text) : piece.text));

export async function checkRuntimeAgain(store: Store, kind = "claude"): Promise<RuntimeCheck> {
  const label = runtimeLabel(kind);
  const next = await checkRuntime(kind);
  store.setRuntime(kind, next);
  if (next.blocked) {
    announce(`${label} still cannot be used.`);
    return next;
  }
  await store.refreshLane();
  const lane = store.desk?.lane;
  announce(lane?.paused ? `${label} passed the check. New runs are still paused. ${laneNeeds(lane)}` : `${label} passed the check. Runs can start.`);
  return next;
}

export function renderRuntimeBanner(host: HTMLElement, store: Store, kind: string, onCleared: () => void, showUsing = false) {
  const check = store.desk?.runtimes[kind];
  const signature = JSON.stringify(check ?? null);
  if (host.dataset.shown === signature) return;
  host.dataset.shown = signature;
  const notice = runtimeNotice(check);
  const using = showUsing ? runtimeUsing(check) : null;
  const refocus = host.dataset.refocus === "1";
  host.hidden = notice === null && using === null;
  if (notice === null && using === null) {
    host.replaceChildren();
    return;
  }
  host.className = notice?.blocked ? "banner" : "hint";
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const again = h("button", { type: "button" }, "Check again");
  again.addEventListener("click", async () => {
    again.disabled = true;
    problem.hidden = true;
    host.dataset.refocus = "1";
    try {
      if (!(await checkRuntimeAgain(store, kind)).blocked) onCleared();
    } catch (error) {
      problem.textContent = messageOf(error);
      problem.hidden = false;
    }
    delete host.dataset.refocus;
    again.disabled = false;
    if (host.contains(again)) again.focus();
  });
  host.replaceChildren(
    ...(notice === null
      ? []
      : [
          h("p", {}, h("strong", {}, notice.title)),
          ...(notice.lead === "" ? [] : [h("p", {}, notice.lead)]),
          h("p", {}, ...withCode(notice.fix)),
          ...(notice.blocked ? [h("div", { class: "actions" }, again)] : []),
          problem,
        ]),
    ...(using === null ? [] : [h("p", {}, using)]),
  );
  if (refocus && notice?.blocked) again.focus();
}
