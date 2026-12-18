import { authorizePhone, fetchPhoneHost, messageOf } from "../api.ts";
import { announce, h } from "../dom.ts";
import { addedText, phoneKeyFault, trimmedKey } from "../phonemodel.ts";
import type { Store } from "../store.ts";
import { settle } from "./confirmdialog.ts";
import { createPairingBlock } from "./pairingsection.ts";
import { settingsSection, toast } from "./ui.ts";

const FIELD = "settings-phone-key";
const PROBLEM = "settings-phone-problem";

export function createPhoneSection(store: Store): { node: HTMLElement; render: () => void; load: () => Promise<void>; stop: () => void } {
  const field = h("textarea", { id: FIELD, rows: "3", autocomplete: "off", spellcheck: "false", "aria-describedby": PROBLEM });
  const add = h("button", { type: "submit", "data-kind": "primary", disabled: true }, "Add this phone");
  const problem = h("p", { class: "field-error", id: PROBLEM, hidden: true });
  let busy = false;

  function showProblem(text: string, keyIsWrong = false) {
    problem.textContent = text;
    problem.hidden = text === "";
    if (keyIsWrong) field.setAttribute("aria-invalid", "true");
    else field.removeAttribute("aria-invalid");
  }

  function check() {
    const text = trimmedKey(field.value);
    const fault = text === "" ? null : phoneKeyFault(text);
    showProblem(fault ?? "", fault !== null);
    render();
  }

  async function send() {
    const text = trimmedKey(field.value);
    if (busy || phoneKeyFault(text) !== null) return;
    busy = true;
    showProblem("");
    render();
    try {
      const host = await fetchPhoneHost();
      const outcome = await settle(authorizePhone(host, text), store, add);
      if (outcome.kind === "done") {
        field.value = "";
        toast(addedText(outcome.result.added), outcome.result.added ? {} : { tone: "info" });
      }
      if (outcome.kind === "failed") showProblem(outcome.reason);
    } catch (error) {
      const sentence = messageOf(error);
      showProblem(sentence);
      announce(sentence);
    }
    busy = false;
    render();
  }

  function render() {
    add.disabled = busy || phoneKeyFault(trimmedKey(field.value)) !== null;
  }

  const form = h(
    "form",
    { class: "setting" },
    h("label", { class: "field-label", for: FIELD }, "Paste the phone's key"),
    field,
    problem,
    h("div", { class: "actions" }, add),
  );
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    void send();
  });
  field.addEventListener("input", check);

  const pairing = createPairingBlock(store);
  const node = settingsSection(
    "settings-phone",
    "Phone",
    h("h3", {}, "Pair with a number"),
    pairing.node,
    h("h3", {}, "Paste its key"),
    h("p", { class: "hint" }, "Adds one line to ~/.ssh/authorized_keys after you confirm it. The phone signs in over SSH."),
    form,
  );
  render();
  return { node, render, load: pairing.load, stop: pairing.stop };
}
