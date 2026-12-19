import { messageOf } from "../api.ts";
import { h } from "../dom.ts";
import { laneFacts, signInCovered } from "../settingsmodel.ts";
import type { Store } from "../store.ts";
import { laneButtons } from "./lane.ts";
import { checkRuntimeAgain } from "./runtime.ts";
import { fact } from "./settingsfact.ts";
import { settingsSection } from "./ui.ts";

export function createLaneSection(store: Store): { node: HTMLElement; render: () => void } {
  const facts = h("dl", { class: "facts" });
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const again = h("button", { type: "button" }, "Check again");
  const actions = h("div", { class: "actions" }, again);
  let buttons: HTMLButtonElement[] = [];
  let shown = "";
  let pressed = false;
  again.addEventListener("click", async () => {
    again.disabled = true;
    problem.hidden = true;
    try {
      await checkRuntimeAgain(store);
    } catch (error) {
      problem.textContent = messageOf(error);
      problem.hidden = false;
    }
    again.disabled = false;
    again.focus();
  });
  const node = settingsSection(
    "settings-lane",
    "Lane",
    facts,
    actions,
    problem,
  );
  return {
    node,
    render() {
      const { desk } = store;
      const signature = JSON.stringify([desk?.runtimes.claude ?? null, desk?.lane ?? null]);
      if (signature === shown) return;
      shown = signature;
      facts.replaceChildren(...laneFacts(desk).flatMap(({ label, value }) => fact(label, value)));
      const active = document.activeElement;
      const hadFocus = buttons.some((button) => button === active) || (pressed && (active === null || active === document.body));
      pressed = false;
      for (const button of buttons) button.remove();
      buttons = desk === null || signInCovered(desk) ? [] : laneButtons(store, desk.lane, problem, () => void (pressed = false));
      for (const button of buttons) button.addEventListener("click", () => void (pressed = true));
      actions.append(...buttons);
      if (hadFocus) buttons[0]?.focus();
    },
  };
}
