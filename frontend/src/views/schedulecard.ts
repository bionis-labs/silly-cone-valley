import { bdi, chip, h, type Child } from "../dom.ts";
import { visible } from "../format.ts";
import { hrefOf } from "../router.ts";
import { actionWords, failureText, readingWords, ruleLabel, stateChip, whenWords, type Schedule, type ScheduleCard } from "../schedulesmodel.ts";

export function factList(facts: readonly (readonly [string, Child] | null)[], className = "schedule-facts"): HTMLElement {
  return h(
    "dl",
    { class: className },
    ...facts.filter((fact) => fact !== null).map(([label, value]) => h("div", {}, h("dt", { dir: "auto" }, label), h("dd", { dir: "auto" }, value))),
  );
}

export function ruleFacts(schedule: Pick<Schedule, "rules" | "match" | "readings">): (readonly [string, Child])[] {
  return (schedule.rules ?? []).map((rule, i) => {
    const reading = schedule.readings?.rules[i];
    const value = h("span", { "data-holds": String(reading?.holds ?? false) }, readingWords(rule, reading));
    return [ruleLabel(rule), value] as const;
  });
}

export const whenLine = (schedule: Schedule, projectName: (id: string) => string): HTMLElement =>
  h("p", { class: "schedule-when" }, h("bdi", {}, whenWords(schedule)), h("span", { class: "schedule-then" }, h("bdi", {}, visible(actionWords(schedule, projectName)))));

export type ScheduleCardEnv = {
  projectName: (id: string) => string;
  linked: boolean;
  busy: boolean;
  problem: string;
  switchOn: ((on: boolean) => void) | null;
};

const changeWords = { made: "Schedule", changed: "Schedule changed", removed: "Schedule removed" } as const;

export function scheduleCard(card: ScheduleCard, env: ScheduleCardEnv): HTMLElement {
  const schedule = card.current;
  const name = bdi(visible(card.name));
  const state = schedule === null ? { label: "Removed", tone: "idle" } : stateChip(schedule.state);
  const switchOn = env.switchOn;
  const turn = schedule?.on ? "Turn off" : "Turn on";
  const toggle = schedule !== null && switchOn !== null ? h("button", { type: "button", id: `schedule-switch-${card.id}`, "aria-disabled": env.busy ? "true" : undefined, "aria-label": `${turn} ${visible(card.name)}` }, turn) : null;
  toggle?.addEventListener("click", () => {
    if (!env.busy) switchOn!(!schedule!.on);
  });
  const open = schedule !== null && env.linked ? h("a", { class: "link-button quiet", id: `schedule-open-${card.id}`, href: hrefOf.schedule(card.id), "aria-label": `Open ${visible(card.name)}` }, "Open") : null;
  return h(
    "li",
    { class: "thread-card", "data-kind": "schedule" },
    h("p", { class: "who" }, schedule === null ? changeWords.removed : changeWords[card.change]),
    h("div", { class: "schedule-title" }, h("p", { class: "card-title" }, name), h("p", { class: "chips" }, chip(state.label, state.tone))),
    schedule === null ? null : whenLine(schedule, env.projectName),
    schedule === null || !schedule.path ? null : factList(ruleFacts(schedule)),
    schedule?.failure ? h("p", { class: "field-error", dir: "auto" }, failureText(schedule.failure)) : null,
    env.problem === "" ? null : h("p", { class: "field-error", role: "alert" }, env.problem),
    toggle === null && open === null ? null : h("div", { class: "actions" }, toggle, open),
  );
}
