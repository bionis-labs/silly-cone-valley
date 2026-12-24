import { ApiError, fetchSchedules, isGone, messageOf, removeSchedule, runSchedule, switchSchedule } from "../api.ts";
import { announce, bdi, chip, h, keepFocus } from "../dom.ts";
import { visible } from "../format.ts";
import { onceKey, type AttemptKey } from "../idempotency.ts";
import { routeHref } from "../mobilemodel.ts";
import { hrefOf } from "../router.ts";
import { failureText, lastRunWords, matchWords, nextLabel, nextWords, scheduleGoneText, repeatWords, stateChip, type Schedule, type ScheduleList } from "../schedulesmodel.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { pageHead } from "./pagehead.ts";
import { factList, ruleFacts, whenLine } from "./schedulecard.ts";
import { alertBox, emptyState, pixelIcon, skeleton, toast } from "./ui.ts";

const POLL_MS = 10000;
const SOON_MS = 250;

export function watchSchedules(store: Store, apply: (list: ScheduleList) => void, failed: (error: unknown) => void): { load: () => Promise<void>; close: () => void } {
  const loads = new Latest();
  let soon = 0;
  let closed = false;
  const hidden = () => document.visibilityState === "hidden";

  async function load() {
    const ticket = loads.begin();
    try {
      const next = await fetchSchedules();
      if (!closed && loads.accept(ticket)) apply(next);
    } catch (error) {
      if (!closed && loads.isCurrent(ticket)) failed(error);
    }
  }

  const stopEvents = store.onEvent((event) => {
    if (!event.type.startsWith("schedule.") && !event.type.startsWith("goal.")) return;
    window.clearTimeout(soon);
    soon = window.setTimeout(() => void load(), SOON_MS);
  });
  const poll = window.setInterval(() => {
    if (!hidden()) void load();
  }, POLL_MS);
  const shown = () => {
    if (!hidden()) void load();
  };
  document.addEventListener("visibilitychange", shown);
  void load();
  return {
    load,
    close() {
      closed = true;
      stopEvents();
      window.clearInterval(poll);
      window.clearTimeout(soon);
      document.removeEventListener("visibilitychange", shown);
    },
  };
}

export function mountSchedules(host: HTMLElement, store: Store, phoneTitle: HTMLElement | null = null): () => void {
  const onPhone = phoneTitle !== null;
  const create = h("a", { class: "link-button primary", id: "schedule-new", href: hrefOf.scheduleNew }, "New schedule");
  const head = onPhone ? null : pageHead({ title: "Schedules", actions: [create] });
  const title = phoneTitle ?? head!.title;
  const state = h("div", {});
  const list = h("ul", { class: "rows schedule-rows", "aria-label": "Schedules", hidden: true });
  host.append(...(head?.nodes ?? []), state, list);

  let data: ScheduleList | null = null;
  let loadProblem = "";
  let removing = "";
  let shown = "";
  const busy = new Set<string>();
  const problems = new Map<string, string>();
  const runKeys = new Map<string, AttemptKey>();

  function runKeyOf(id: string): AttemptKey {
    const key = runKeys.get(id) ?? onceKey();
    runKeys.set(id, key);
    return key;
  }

  async function act(id: string, work: () => Promise<unknown>, done: string) {
    if (busy.has(id)) return;
    busy.add(id);
    problems.delete(id);
    render();
    try {
      await work();
      if (done !== "") toast(done);
    } catch (error) {
      if (isGone(error)) {
        toast(scheduleGoneText);
        title.focus({ preventScroll: true });
      }
      else {
        problems.set(id, messageOf(error));
        announce(messageOf(error));
      }
    }
    await watch.load();
    busy.delete(id);
    render();
  }

  function focus(id: string) {
    document.getElementById(id)?.focus({ preventScroll: true });
  }

  function buttons(schedule: Schedule): HTMLElement {
    const { id } = schedule;
    const name = visible(schedule.name);
    const waiting = busy.has(id) ? "true" : undefined;
    if (removing === id) {
      const keep = h("button", { type: "button", id: `schedule-keep-${id}`, class: "quiet" }, "Keep schedule");
      keep.addEventListener("click", () => {
        removing = "";
        render();
        focus(`schedule-remove-${id}`);
      });
      const yes = h("button", { type: "button", id: `schedule-remove-yes-${id}`, class: "danger", "aria-disabled": waiting }, "Remove schedule");
      yes.addEventListener("click", () =>
        void act(id, async () => {
          await removeSchedule(id);
          if (removing !== id) return;
          removing = "";
          title.focus({ preventScroll: true });
        }, `Removed ${name}.`),
      );
      return h(
        "div",
        { class: "actions schedule-actions", role: "group", "aria-labelledby": `schedule-ask-${id}` },
        h("p", { class: "schedule-ask", id: `schedule-ask-${id}` }, "Remove ", h("bdi", {}, name), "?"),
        keep,
        yes,
      );
    }
    const run = h("button", { type: "button", id: `schedule-run-${id}`, "aria-disabled": waiting, "aria-label": `Run ${name} now` }, "Run now");
    run.addEventListener("click", () =>
      void act(id, async () => {
        const key = runKeyOf(id);
        await runSchedule(id, key.for(id));
        key.done();
      }, `Ran ${name}.`),
    );
    const edit = onPhone ? null : h("a", { class: "link-button quiet", id: `schedule-edit-${id}`, href: hrefOf.schedule(id), "aria-label": `Edit ${name}` }, "Edit");
    const remove = h("button", { type: "button", id: `schedule-remove-${id}`, class: "quiet schedule-remove", "aria-label": `Remove ${name}` }, "Remove");
    remove.addEventListener("click", () => {
      removing = id;
      render();
      focus(`schedule-keep-${id}`);
    });
    return h("div", { class: "actions schedule-actions" }, store.can("schedule.run") ? run : null, edit, store.can("schedule.remove") ? remove : null);
  }

  function row(schedule: Schedule): HTMLElement {
    const { id } = schedule;
    const state = stateChip(schedule.state);
    const toggle = h("input", { type: "checkbox", role: "switch", id: `schedule-on-${id}`, "aria-label": `${visible(schedule.name)} is on`, "aria-disabled": busy.has(id) || !store.can("schedule.switch") ? "true" : undefined });
    toggle.checked = schedule.on;
    toggle.addEventListener("click", (event) => {
      event.preventDefault();
      if (!store.can("schedule.switch")) return;
      void act(id, () => switchSchedule(id, !schedule.on), "");
    });
    const problem = problems.get(id) ?? failureText(schedule.failure);
    const last = schedule.last_goal ? h("a", { href: onPhone ? routeHref("goal", schedule.last_goal) : hrefOf.goal(schedule.last_goal), id: `schedule-goal-${id}` }, lastRunWords(schedule)) : lastRunWords(schedule);
    return h(
      "li",
      { class: "schedule-row", "data-on": String(schedule.on) },
      h("div", { class: "schedule-top" }, h("h2", { class: "schedule-name" }, onPhone ? bdi(visible(schedule.name)) : h("a", { class: "row-title", id: `schedule-name-${id}`, href: hrefOf.schedule(id) }, bdi(visible(schedule.name)))), chip(state.label, state.tone), toggle),
      whenLine(schedule, (project) => store.projectNameOf(project)),
      schedule.path
        ? factList([
            ...ruleFacts(schedule),
            (schedule.rules?.length ?? 0) > 1 ? (["Runs when", `${matchWords(schedule.match)} hold${schedule.match === "any" ? "s" : ""}`] as const) : null,
            ["Again", repeatWords(schedule)],
          ])
        : null,
      factList([["Last run", last], [nextLabel(schedule), nextWords(schedule)]], "schedule-times"),
      problem === "" ? null : h("p", { class: "field-error", dir: "auto" }, problem),
      buttons(schedule),
    );
  }

  function render() {
    const key = JSON.stringify([data, loadProblem, removing, [...busy], [...problems], (data?.schedules ?? []).map((schedule) => store.projectNameOf(schedule.project ?? ""))]);
    if (key === shown) return;
    shown = key;
    const schedules = data?.schedules ?? [];
    const nodes =
      data === null
        ? [loadProblem === "" ? skeleton(3, "Loading schedules") : alertBox("danger", "Schedules could not be loaded", loadProblem)]
        : [
            loadProblem === "" ? null : alertBox("warning", "Schedules could not be refreshed", `What you see may be out of date. ${loadProblem}`),
            schedules.length === 0
              ? onPhone
                ? emptyState({ icon: "hourglass", title: "No schedules yet.", body: "Ask your host to make one, or make it in the desktop app." })
                : h("div", { class: "empty-state empty-panel" }, pixelIcon("hourglass"), h("p", { class: "empty-title" }, "No schedules yet"), h("a", { class: "link-button primary", id: "schedule-new-empty", href: hrefOf.scheduleNew }, "New schedule"))
              : null,
          ].filter((node) => node !== null);
    create.hidden = data !== null && schedules.length === 0;
    keepFocus(state, () => state.replaceChildren(...nodes));
    state.hidden = nodes.length === 0;
    list.hidden = schedules.length === 0;
    keepFocus(list, () => list.replaceChildren(...schedules.map(row)));
  }

  render();
  const watch = watchSchedules(
    store,
    (next) => {
      data = next;
      loadProblem = "";
      render();
    },
    (error) => {
      if (onPhone && data !== null && !(error instanceof ApiError)) return;
      loadProblem = messageOf(error);
      render();
    },
  );
  const stopStore = store.subscribe(render);
  return () => {
    watch.close();
    stopStore();
  };
}
