import { messageOf, setPush, setPushServiceAccount, setPushSettings, testPush } from "../api.ts";
import { announce, h } from "../dom.ts";
import { pushRows } from "../pushmodel.ts";
import type { Store } from "../store.ts";
import { openFilePicker } from "./folderpicker.ts";
import { fact } from "./settingsfact.ts";
import { switchSetting } from "./ui.ts";

const sentText = (sent: number) => `Sent to ${sent} ${sent === 1 ? "phone" : "phones"}.`;

type FileSend = (path: string) => Promise<unknown>;

function showProblem(node: HTMLElement, text: string) {
  node.textContent = text;
  node.hidden = text === "";
  if (text !== "") announce(text);
}

export function createPushSection(store: Store): { node: HTMLElement; render: () => void } {
  const enabled = h("input", { id: "settings-push-enabled", type: "checkbox", onchange: () => void toggle() }) as HTMLInputElement;
  const enabledProblem = h("p", { class: "field-error", id: "settings-push-enabled-problem", role: "alert", hidden: true });
  const facts = h("dl", { class: "facts", "aria-label": "Push to phone" });
  const test = h("button", { type: "button", id: "settings-push-test", "aria-describedby": "settings-push-test-result", onclick: () => void sendTest() }, "Send a test push");
  const testResult = h("p", { class: "row-meta", id: "settings-push-test-result", role: "status", hidden: true });
  const testProblem = h("p", { class: "field-error", id: "settings-push-test-problem", role: "alert", hidden: true });
  const node = h("div", { class: "push-settings", id: "settings-push" });
  let busy = false;
  let built = false;

  async function toggle() {
    if (busy) return;
    busy = true;
    showProblem(enabledProblem, "");
    try {
      await setPush(enabled.checked);
      await store.refreshPush();
    } catch (error) {
      showProblem(enabledProblem, messageOf(error));
    } finally {
      busy = false;
      render();
    }
  }

  async function sendTest() {
    if (busy) return;
    busy = true;
    test.disabled = true;
    showProblem(testProblem, "");
    testResult.hidden = true;
    try {
      const sent = await testPush();
      testResult.textContent = sentText(sent);
      testResult.hidden = false;
      announce(testResult.textContent);
    } catch (error) {
      showProblem(testProblem, messageOf(error));
    } finally {
      busy = false;
      render();
    }
  }

  function filePicker(id: string, label: string, send: FileSend): HTMLElement {
    const problem = h("p", { class: "field-error", id: `${id}-problem`, role: "alert", hidden: true });
    const open = h("button", { type: "button", id: `${id}-open`, "aria-describedby": problem.id, "aria-haspopup": "dialog", onclick: () => void chosen() }, label);

    async function chosen() {
      if (busy) return;
      showProblem(problem, "");
      const picked = (await openFilePicker("", open, true))?.[0]?.path;
      if (picked === undefined || picked === null || busy) return;
      busy = true;
      render();
      try {
        await send(picked);
        await store.refreshPush();
      } catch (error) {
        showProblem(problem, messageOf(error));
      } finally {
        busy = false;
        render();
      }
    }

    return h("div", { class: "actions" }, open, problem);
  }

  function build() {
    built = true;
    node.append(
      h("h3", {}, "Phone"),
      switchSetting(enabled, "Push to phone"),
      enabledProblem,
      filePicker("settings-push-key", "Choose service account", setPushServiceAccount),
      filePicker("settings-push-settings", "Choose google-services.json", setPushSettings),
      facts,
      h("div", { class: "actions" }, test, testResult),
      testProblem,
    );
  }

  function render() {
    if (!built && store.can("snapshot.push")) {
      build();
      void store.refreshPush();
    }
    const view = store.push;
    enabled.checked = view?.enabled ?? false;
    enabled.disabled = busy || view === null;
    test.disabled = busy || !(view?.ready ?? false);
    facts.replaceChildren(...(view === null ? [] : pushRows(view)).flatMap((row) => fact(row.label, row.value)));
  }

  render();
  return { node, render };
}
