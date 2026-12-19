import { messageOf, setGithub, type GithubWire } from "../api.ts";
import { defaultDeliveryTarget, isDeliveryTarget, targetOptions } from "../deliverymodel.ts";
import { announce, h } from "../dom.ts";
import type { Store } from "../store.ts";
import { settingsSection, switchSetting, toast } from "./ui.ts";

const shownEvents = 8;

type Choices = Pick<GithubWire, "watch" | "host_acts" | "personas_act" | "delivery">;

export const githubStatus = (wire: GithubWire | null): string => {
  if (wire === null || !wire.watch) return "Off.";
  if (wire.failure !== "") return `Could not look at GitHub: ${wire.failure}`;
  if (wire.login === "") return "Looking at GitHub.";
  return `Watching as ${wire.login}, ${wire.open} open ${wire.open === 1 ? "pull request" : "pull requests"}.`;
};

export const eventText = (line: string): string => line.replace(/ \(https:\/\/[^)]*\)$/, "");

export function createGithubSection(store: Store): { node: HTMLElement; render: () => void } {
  const watch = h("input", { id: "settings-github-watch" }) as HTMLInputElement;
  const hostActs = h("input", { id: "settings-github-host" }) as HTMLInputElement;
  const personasAct = h("input", { id: "settings-github-personas" }) as HTMLInputElement;
  const delivery = h("select", { id: "settings-github-delivery" }, ...targetOptions.map((option) => h("option", { value: option.value }, option.label))) as HTMLSelectElement;
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const status = h("p", { class: "row-meta", id: "settings-github-status" });
  const events = h("ul", { class: "settings-list", "aria-label": "Recent GitHub activity" });
  let busy = false;

  async function save() {
    if (busy) return;
    busy = true;
    problem.hidden = true;
    const choices: Choices = { watch: watch.checked, host_acts: hostActs.checked, personas_act: personasAct.checked, delivery: isDeliveryTarget(delivery.value) ? delivery.value : defaultDeliveryTarget };
    try {
      await setGithub(choices);
      await store.refreshGithub();
      toast(choices.watch ? "Watching GitHub." : "Not watching GitHub.");
    } catch (error) {
      problem.textContent = messageOf(error);
      problem.hidden = false;
      announce(problem.textContent);
    } finally {
      busy = false;
      render();
    }
  }

  for (const input of [watch, hostActs, personasAct, delivery]) input.addEventListener("change", () => void save());

  function render() {
    const wire = store.github;
    watch.checked = wire?.watch ?? false;
    hostActs.checked = wire?.host_acts ?? false;
    personasAct.checked = wire?.personas_act ?? false;
    delivery.value = wire?.delivery ?? defaultDeliveryTarget;
    for (const input of [watch, hostActs, personasAct, delivery]) input.disabled = busy || wire === null;
    status.textContent = githubStatus(wire);
    const rows = (wire?.events ?? []).slice(0, shownEvents).map((event) => h("li", {}, h("a", { href: event.address, target: "_blank", rel: "noreferrer" }, eventText(event.line))));
    events.replaceChildren(...rows);
    events.hidden = rows.length === 0;
  }

  const node = settingsSection(
    "settings-github",
    "GitHub",
    switchSetting(watch, "Watch my pull requests"),
    switchSetting(hostActs, "Let the host act on what it sees"),
    switchSetting(personasAct, "Let personas act on pull requests without asking"),
    h("div", { class: "switch-setting" }, h("div", { class: "switch-text" }, h("label", { for: delivery.id }, "Deliver finished work")), delivery),
    problem,
    status,
    events,
  );
  render();
  return { node, render };
}
