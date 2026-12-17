import { confirmLogin, holdLane, messageOf, resumeLane, type Lane } from "../api.ts";
import { announce, h } from "../dom.ts";
import { clockTime, laneLabel } from "../format.ts";
import type { Store } from "../store.ts";

function laneMessage(lane: Lane): string {
  if (lane.reason === "usage_limit" && lane.resumes_at) return `Usage limit reached. New runs start again at ${clockTime(lane.resumes_at)}.`;
  return laneLabel(lane.reason);
}

const loginSteps = ["Sign in with the ", "claude", " command in a terminal, then confirm here."] as const;

export const laneNeeds = (lane: Lane | undefined): string => (lane?.reason === "login" ? loginSteps.join("") : "");

export function laneButtons(store: Store, lane: Lane, problem: HTMLElement, settled: () => void = () => {}): HTMLButtonElement[] {
  const act = (label: string, work: () => Promise<unknown>, done: string, tone = "") => {
    const button = h("button", { type: "button", class: tone }, label);
    button.addEventListener("click", async () => {
      button.disabled = true;
      problem.hidden = true;
      try {
        await work();
        announce(done);
        await store.refreshLane();
      } catch (error) {
        problem.textContent = messageOf(error);
        problem.hidden = false;
        button.disabled = false;
      }
      settled();
    });
    return button;
  };
  if (!lane.paused) return [act("Pause new runs", holdLane, "New runs stay paused until you resume them.")];
  if (lane.reason === "login") return [act("I signed in again", confirmLogin, "New runs can start again.", "primary")];
  if (lane.reason === "owner") return [act("Resume new runs", resumeLane, "New runs can start again.", "primary")];
  return [act("Pause new runs", holdLane, "New runs stay paused until you resume them.", "quiet"), act("Start new runs now", resumeLane, "New runs can start again.", "primary")];
}

export function renderLane(host: HTMLElement, store: Store) {
  const lane = store.desk?.lane;
  const covered = lane?.reason === "login" && store.desk?.runtimes.claude?.state === "not_signed_in";
  const signature = JSON.stringify([lane ?? null, covered]);
  if (host.dataset.shown === signature) return;
  host.dataset.shown = signature;
  host.hidden = !lane?.paused || covered;
  if (!lane?.paused || covered) {
    host.replaceChildren();
    return;
  }
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const buttons = laneButtons(store, lane, problem);
  const detail = laneNeeds(lane);
  host.replaceChildren(
    h("p", { role: "status" }, laneMessage(lane)),
    h("p", { class: "row-meta", hidden: !detail }, ...(detail === "" ? [] : [loginSteps[0], h("code", {}, loginSteps[1]), loginSteps[2]])),
    h("div", { class: "actions" }, ...buttons),
    problem,
  );
}
