import { fetchNotify, messageOf, setNotify } from "../api.ts";
import { announce, h } from "../dom.ts";
import type { BrowserNotifications } from "../notifybrowser.ts";
import { settingsSection, switchSetting, toast } from "./ui.ts";
import { deliveryLine, kindChoices, needKinds, quietTimes, quietValue, type NeedKind, type NotifyPrefs } from "../notifymodel.ts";

type Inputs = { kinds: Map<NeedKind, HTMLInputElement>; quietOn: HTMLInputElement; from: HTMLInputElement; to: HTMLInputElement };

export function createNotifySection(browser: BrowserNotifications): { node: HTMLElement; stop: () => void } {
  const problem = h("p", { class: "field-error", id: "notify-problem", role: "alert", hidden: true });
  const retry = h("button", { type: "button", hidden: true }, "Read the notification settings again");
  const delivery = h("p", { class: "hint", id: "notify-delivery" });
  const allow = h("button", { type: "button", id: "notify-allow" }, "Allow notifications in this browser");
  const body = h("div", { class: "notify-settings", hidden: true });
  const quietProblem = h("p", { class: "field-error", id: "notify-quiet-error", role: "alert", hidden: true }, "Pick two different times for the quiet hours.");
  let saved: NotifyPrefs = { disabled: [], quiet: "" };
  let remembered = quietTimes("");
  let inputs: Inputs | null = null;
  let closed = false;
  let latest = 0;

  const kindBox = (kind: NeedKind): { node: HTMLElement; input: HTMLInputElement } => {
    const choice = kindChoices.find((entry) => entry.kind === kind)!;
    const id = `notify-kind-${kind}`;
    const input = h("input", { type: "checkbox", id, onchange: () => void save() });
    return { node: switchSetting(input, choice.label, choice.hint), input };
  };

  function showKinds(prefs: NotifyPrefs) {
    if (inputs === null) return;
    for (const [kind, input] of inputs.kinds) input.checked = !prefs.disabled.includes(kind);
  }

  function show(prefs: NotifyPrefs) {
    saved = prefs;
    if (inputs === null) return;
    showKinds(prefs);
    if (prefs.quiet !== "") remembered = quietTimes(prefs.quiet);
    inputs.quietOn.checked = prefs.quiet !== "";
    inputs.from.value = remembered.from;
    inputs.to.value = remembered.to;
    syncQuiet();
  }

  function syncQuiet() {
    if (inputs === null) return;
    inputs.from.disabled = inputs.to.disabled = !inputs.quietOn.checked;
    const bad = inputs.quietOn.checked && quietValue(inputs.from.value, inputs.to.value) === null;
    for (const field of [inputs.from, inputs.to]) {
      field.setAttribute("aria-describedby", bad ? "notify-quiet-hint notify-quiet-error" : "notify-quiet-hint");
      if (bad) field.setAttribute("aria-invalid", "true");
      else field.removeAttribute("aria-invalid");
    }
    quietProblem.hidden = !bad;
  }

  function read(): { next: NotifyPrefs; quietPending: boolean } | null {
    if (inputs === null) return null;
    const disabled = needKinds.filter((kind) => !inputs!.kinds.get(kind)!.checked);
    if (!inputs.quietOn.checked) return { next: { disabled, quiet: "" }, quietPending: false };
    const quiet = quietValue(inputs.from.value, inputs.to.value);
    if (quiet === null) return { next: { disabled, quiet: saved.quiet }, quietPending: true };
    remembered = { from: inputs.from.value, to: inputs.to.value };
    return { next: { disabled, quiet }, quietPending: false };
  }

  const same = (a: NotifyPrefs, b: NotifyPrefs) => a.quiet === b.quiet && [...a.disabled].sort().join() === [...b.disabled].sort().join();

  async function save() {
    const result = read();
    syncQuiet();
    if (result === null || same(result.next, saved)) return;
    const { next, quietPending } = result;
    const mine = ++latest;
    problem.hidden = true;
    try {
      const answer = await setNotify(next);
      if (closed || mine !== latest) return;
      if (quietPending) {
        saved = answer;
        showKinds(answer);
      } else show(answer);
      toast("Notification settings saved.");
    } catch (error) {
      if (closed || mine !== latest) return;
      if (quietPending) showKinds(saved);
      else show(saved);
      problem.textContent = `The notification settings were not saved. ${messageOf(error)}`;
      problem.hidden = false;
    }
  }

  function build() {
    const boxes = needKinds.map(kindBox);
    const quietOn = h("input", { type: "checkbox", role: "switch", id: "notify-quiet-on", "aria-describedby": "notify-quiet-hint", onchange: () => void save() });
    const quietDescribed = "notify-quiet-hint";
    const from = h("input", { type: "time", id: "notify-quiet-from", "aria-describedby": quietDescribed, onchange: () => void save() });
    const to = h("input", { type: "time", id: "notify-quiet-to", "aria-describedby": quietDescribed, onchange: () => void save() });
    inputs = { kinds: new Map(needKinds.map((kind, index) => [kind, boxes[index].input])), quietOn, from, to };
    body.replaceChildren(
      h("fieldset", { class: "choices" }, h("legend", { class: "field-label" }, "Tell me about"), ...boxes.map((box) => box.node)),
      h(
        "fieldset",
        { class: "choices" },
        h("legend", { class: "field-label" }, "Quiet hours"),
        h("div", { class: "switch-setting" }, h("div", { class: "switch-text" }, h("label", { for: "notify-quiet-on" }, "Hold notifications during quiet hours"), h("p", { class: "hint", id: "notify-quiet-hint" }, "They wait, then arrive as one when the hours end, by your computer's clock.")), quietOn),
        h("div", { class: "actions quiet-times" }, h("label", { for: "notify-quiet-from" }, "From"), from, h("label", { for: "notify-quiet-to" }, "Until"), to),
        quietProblem,
      ),
    );
  }

  function renderDelivery() {
    const permission = browser.permission();
    delivery.textContent = deliveryLine(browser.inShell, permission);
    allow.hidden = browser.inShell || permission !== "default";
  }

  async function load(retried: boolean) {
    const mine = ++latest;
    problem.hidden = true;
    retry.disabled = true;
    try {
      const snapshot = await fetchNotify();
      if (closed || mine !== latest) return;
      if (inputs === null) build();
      body.hidden = false;
      retry.hidden = true;
      show({ disabled: snapshot.disabled as NeedKind[], quiet: snapshot.quiet });
      if (retried) announce("Notification settings loaded.");
    } catch (error) {
      if (closed || mine !== latest) return;
      problem.textContent = `Could not read the notification settings. ${messageOf(error)}`;
      problem.hidden = false;
      retry.hidden = false;
    } finally {
      retry.disabled = false;
    }
  }

  allow.addEventListener("click", async () => {
    allow.disabled = true;
    try {
      await browser.request();
    } finally {
      allow.disabled = false;
      renderDelivery();
      announce(delivery.textContent ?? "");
    }
  });
  retry.addEventListener("click", () => void load(true));
  renderDelivery();
  void load(false);
  const node = settingsSection(
    "settings-notifications",
    "Notifications",
    "When something needs you while this window is not in front. The engine keeps these choices for the app and every browser.",
    body,
    problem,
    h("div", { class: "actions" }, retry),
    h("h3", {}, "Where they show"),
    delivery,
    h("div", { class: "actions" }, allow),
  );
  return {
    node,
    stop() {
      closed = true;
    },
  };
}
