import type { Goal, Room, TaskPage } from "../api.ts";
import { h } from "../dom.ts";
import type { DungeonInput } from "../dungeonstate.ts";
import { countText } from "../goalmodel.ts";
import { motionAllowed, sitePrefs } from "../prefs.ts";
import { createReplayLoader, type Wanted } from "../replayload.ts";
import { stateAt, stepsOf, valueText, type Step, type Words, type World } from "../replaymodel.ts";

export const STEP_MS = 700;
const SPEEDS = [1, 2, 4] as const;

export type ReplayContext = {
  goal: World["goal"] & { id: string; state: Goal["state"] };
  live: DungeonInput;
  publishes: boolean;
  rooms: readonly Room[];
};

export type ReplayEnv = {
  fetchTask: (taskId: string) => Promise<TaskPage>;
  nameOf: (personaId: string) => string;
  show: (input: DungeonInput) => void;
  announce: (text: string) => void;
  now?: () => number;
};

export type Replay = { element: HTMLElement; update: (context: ReplayContext) => DungeonInput; destroy: () => void };

const replayable: readonly Goal["state"][] = ["running", "ready_to_ship", "shipped", "cancelled"];

export function createReplay(env: ReplayEnv): Replay {
  const line = h("p", { class: "row-meta replay-line", hidden: true });
  const previous = h("button", { type: "button", class: "replay-previous" }, "Previous step");
  const play = h("button", { type: "button", class: "replay-play" }, "Play");
  const next = h("button", { type: "button", class: "replay-next" }, "Next step");
  const slider = h("input", { type: "range", id: "replay-slider", class: "replay-slider", min: "0", step: "1", "aria-label": "Replay position" });
  const speeds = SPEEDS.map((speed) => h("button", { type: "button", class: "replay-speed", "data-speed": speed, "aria-pressed": speed === 1 ? "true" : "false", "aria-label": `Speed ${speed}x` }, `${speed}x`));
  const speedGroup = h("div", { class: "replay-speeds", role: "group", "aria-label": "Replay speed" }, ...speeds);
  const back = h("button", { type: "button", class: "replay-back", hidden: true }, "Back to now");
  const value = h("p", { class: "row-meta replay-value" });
  const controls = h("div", { class: "replay-controls", hidden: true }, previous, play, next, slider, speedGroup, back);
  const element = h("div", { class: "replay", role: "group", "aria-label": "Replay of the goal", hidden: true }, line, controls, value);

  let context: ReplayContext | null = null;
  let steps: Step[] = [];
  let stepsKey = "";
  let version = 0;
  let replaying = false;
  let playing = false;
  let speed = 1;
  let cursor = 0;
  let timer = 0;
  let closed = false;

  const loader = createReplayLoader({
    fetch: env.fetchTask,
    changed: () => {
      version++;
      if (context === null || closed) return;
      rebuild();
      refresh();
      if (replaying) env.show(current());
    },
  });

  const media = (query: string) => typeof window.matchMedia === "function" && window.matchMedia(query).matches;
  const motion = () => motionAllowed(sitePrefs.get().motion, media("(prefers-reduced-motion: reduce)"));
  const shownCursor = () => (replaying ? Math.min(cursor, steps.length) : steps.length);

  function worldOf(live: ReplayContext): World {
    return { goal: live.goal, nameOf: env.nameOf, publishes: live.publishes };
  }

  function wordsOf(live: ReplayContext): Words {
    const titles = new Map(live.live.views.map((view) => [view.id, view.title]));
    return { titleOf: (room) => titles.get(room) ?? "", nameOf: env.nameOf, publishes: live.publishes };
  }

  function rebuild() {
    if (context === null) return;
    const rooms = context.rooms
      .filter((room) => room.goal_id === context!.goal.id)
      .map((room) => ({ taskId: room.task_id, otherTaskId: room.other_task_id, openedAt: room.opened_at, endedAt: room.ended_at }));
    const key = [version, context.goal.state, JSON.stringify(rooms)].join("|");
    if (key === stepsKey) return;
    stepsKey = key;
    steps = stepsOf({ tasks: loader.facts(), wars: rooms, goalState: context.goal.state, now: (env.now ?? Date.now)() });
    if (cursor > steps.length) cursor = steps.length;
  }

  function current(): DungeonInput {
    if (context === null) throw new Error("replay has no context");
    return replaying && steps.length > 0 ? stateAt(steps, cursor, worldOf(context)) : context.live;
  }

  function refresh() {
    if (context === null) return;
    const progress = loader.progress();
    const reading = progress.done < progress.total;
    const ready = !reading && steps.length > 0;
    element.hidden = progress.total === 0;
    line.hidden = !(reading || progress.failed > 0);
    line.textContent = reading
      ? `Reading ${progress.done} of ${countText(progress.total, "task", "tasks")}`
      : progress.failed > 0
        ? `Could not read ${countText(progress.failed, "task", "tasks")}, so the replay leaves ${progress.failed === 1 ? "it" : "them"} out.`
        : "";
    controls.hidden = !ready;
    value.hidden = !ready;
    if (!ready) return;
    const at = shownCursor();
    const text = valueText(steps, at, wordsOf(context));
    slider.max = String(steps.length);
    slider.value = String(at);
    const spoken = replaying ? text : `Live map. ${text}`;
    slider.setAttribute("aria-valuetext", spoken);
    value.textContent = spoken;
    previous.disabled = at <= 0;
    next.disabled = at >= steps.length;
    const movement = motion();
    play.hidden = !movement;
    speedGroup.hidden = !movement;
    play.textContent = playing ? "Pause" : "Play";
    speeds.forEach((button, index) => button.setAttribute("aria-pressed", SPEEDS[index] === speed ? "true" : "false"));
    back.hidden = !replaying;
  }

  function stopTimer() {
    window.clearTimeout(timer);
    timer = 0;
  }

  function syncTimer() {
    const run = playing && replaying && !closed && motion() && !document.hidden && cursor < steps.length;
    if (!run) {
      stopTimer();
      return;
    }
    if (timer === 0) timer = window.setTimeout(tick, STEP_MS / speed);
  }

  function tick() {
    timer = 0;
    if (closed || !playing || !replaying) return;
    cursor = Math.min(steps.length, cursor + 1);
    if (cursor >= steps.length) playing = false;
    refresh();
    env.show(current());
    syncTimer();
  }

  function go(to: number, speak: boolean) {
    if (context === null || steps.length === 0) return;
    cursor = Math.max(0, Math.min(steps.length, Math.floor(Number.isFinite(to) ? to : 0)));
    replaying = true;
    refresh();
    env.show(current());
    if (speak) env.announce(valueText(steps, cursor, wordsOf(context)));
    syncTimer();
  }

  function leave() {
    if (context === null) return;
    replaying = false;
    playing = false;
    stopTimer();
    cursor = steps.length;
    refresh();
    env.show(context.live);
    env.announce("Back on the live map.");
    slider.focus({ preventScroll: true });
  }

  slider.addEventListener("input", () => {
    playing = false;
    go(Number(slider.value), false);
  });
  slider.addEventListener("change", () => {
    if (replaying && context !== null) env.announce(valueText(steps, cursor, wordsOf(context)));
  });
  previous.addEventListener("click", () => {
    playing = false;
    go(shownCursor() - 1, true);
  });
  next.addEventListener("click", () => {
    playing = false;
    go(shownCursor() + 1, true);
  });
  play.addEventListener("click", () => {
    if (playing) {
      playing = false;
      stopTimer();
      refresh();
      return;
    }
    playing = true;
    go(shownCursor() >= steps.length ? 0 : shownCursor(), false);
  });
  speeds.forEach((button, index) =>
    button.addEventListener("click", () => {
      speed = SPEEDS[index];
      stopTimer();
      refresh();
      syncTimer();
    }),
  );
  back.addEventListener("click", leave);

  const unsubscribe = sitePrefs.subscribe(() => {
    if (!motion()) playing = false;
    refresh();
    syncTimer();
  });
  const visibility = () => syncTimer();
  document.addEventListener("visibilitychange", visibility);

  return {
    element,
    update(next) {
      context = next;
      const wanted: Wanted[] = replayable.includes(next.goal.state)
        ? next.goal.plan.items.flatMap((item): Wanted[] => {
            const task = next.goal.tasks.find((candidate) => candidate.key === item.key);
            const taskId = item.task_id || task?.task_id || "";
            return taskId === "" ? [] : [{ taskId, room: item.key, version: task === undefined ? "" : [task.state, task.attempts, task.attention, task.persona_id].join("|") }];
          })
        : [];
      loader.sync(wanted);
      rebuild();
      refresh();
      return current();
    },
    destroy() {
      closed = true;
      stopTimer();
      loader.destroy();
      unsubscribe();
      document.removeEventListener("visibilitychange", visibility);
    },
  };
}
