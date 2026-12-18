import { fetchPairedPhones, messageOf, removePhone, type PairedPhone } from "../api.ts";
import { announce, h, iconButton } from "../dom.ts";
import { NO_PAIRED_PHONES, phoneName, removedText, shortFingerprint } from "../phonemodel.ts";
import type { Store } from "../store.ts";
import { settle } from "./confirmdialog.ts";
import { toast } from "./ui.ts";

const PROBLEM = "settings-paired-problem";
const HEADING = "settings-paired-heading";

export type PairedPhones = { node: HTMLElement; load: () => Promise<void> };

export function createPairedPhones(store: Store): PairedPhones {
  const empty = h("p", { class: "hint", hidden: true }, NO_PAIRED_PHONES);
  const list = h("ul", { class: "rows", "aria-labelledby": HEADING });
  const problem = h("p", { class: "field-error", id: PROBLEM, hidden: true });
  const node = h("div", { class: "paired-phones" }, h("h3", { id: HEADING }, "Paired phones"), empty, list, problem);
  let busy = false;

  function showProblem(text: string) {
    problem.textContent = text;
    problem.hidden = text === "";
  }

  function row(phone: PairedPhone): HTMLElement {
    const name = phoneName(phone.comment);
    const trash = iconButton("trash", `Remove ${name}`, "quiet-danger");
    trash.addEventListener("click", () => void remove(phone, trash));
    return h(
      "li",
      { class: "row row-end", "data-fingerprint": phone.fingerprint },
      h("div", { class: "row-name" }, h("span", { class: "row-title" }, name), h("span", { class: "row-meta mono", title: phone.fingerprint }, shortFingerprint(phone.fingerprint))),
      h("div", { class: "row-buttons" }, trash),
    );
  }

  function show(phones: PairedPhone[]) {
    list.replaceChildren(...phones.map(row));
    list.hidden = phones.length === 0;
    empty.hidden = phones.length > 0;
  }

  async function load() {
    try {
      show(await fetchPairedPhones());
    } catch (error) {
      showProblem(messageOf(error));
    }
  }

  async function remove(phone: PairedPhone, opener: HTMLElement) {
    if (busy) return;
    busy = true;
    showProblem("");
    try {
      const outcome = await settle(removePhone(phone.fingerprint), store, opener);
      if (outcome.kind === "done") {
        const text = removedText(phoneName(phone.comment), outcome.result.removed);
        toast(text);
        announce(text);
      }
      if (outcome.kind === "failed") {
        showProblem(outcome.reason);
        announce(outcome.reason);
      }
    } catch (error) {
      showProblem(messageOf(error));
      announce(messageOf(error));
    }
    busy = false;
    await load();
  }

  return { node, load };
}
