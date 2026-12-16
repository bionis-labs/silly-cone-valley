import { fetchMemory, type Memory } from "../api.ts";
import { announce, bdi, h } from "../dom.ts";
import { dateTime } from "../format.ts";
import { hrefOf } from "../router.ts";

const REFRESH_MS = 15000;

function memoryBody(memory: Memory): HTMLElement[] {
  const notes =
    memory.notes.length === 0
      ? h("p", { class: "hint" }, "No notes yet. A persona saves one when it decides something is worth keeping.")
      : h("ul", { class: "memory-list" }, ...memory.notes.map((n) => h("li", {}, h("strong", {}, bdi(n.title)), " ", h("span", { class: "row-meta" }, dateTime(n.saved_at)), h("span", { class: "row-meta" }, " · ", h("a", { href: hrefOf.record(n.id) }, "Open as a record")), h("p", { class: "said" }, n.text))));
  const log =
    memory.log.length === 0
      ? h("p", { class: "hint" }, "The work log is empty. The engine writes it as tasks, reviews and goals happen.")
      : h("ul", { class: "memory-list" }, ...memory.log.slice(0, 40).map((e) => h("li", {}, h("span", { class: "row-meta" }, dateTime(e.at)), " ", h("strong", {}, e.subject), ": ", e.text)));
  return [h("h3", {}, "Notes"), notes, h("h3", {}, "Work log, newest first"), log];
}

export function memoryPanel(personaId: string): { node: HTMLElement; close: () => void } {
  const summary = h("summary", {}, "What this persona remembers");
  const node = h("details", { class: "memory" }, summary);
  const content = h("div", { class: "memory-body" });
  const retry = h("button", { type: "button" }, "Try again");
  const failure = h("div", {}, h("p", { class: "hint" }, "Memory could not be read right now."), h("div", { class: "actions" }, retry));
  node.append(content);
  let failed = false;

  async function load(fromButton: boolean) {
    retry.disabled = fromButton;
    try {
      content.replaceChildren(...memoryBody(await fetchMemory(personaId)));
      failed = false;
      if (fromButton) {
        announce("Memory loaded.");
        summary.focus({ preventScroll: true });
      }
    } catch {
      if (!failed) content.replaceChildren(failure);
      failed = true;
      retry.disabled = false;
      if (fromButton) retry.focus({ preventScroll: true });
    } finally {
      retry.disabled = false;
    }
  }

  retry.addEventListener("click", () => void load(true));
  node.addEventListener("toggle", () => {
    if (node.open) void load(false);
  });
  const tick = window.setInterval(() => {
    if (node.open) void load(false);
  }, REFRESH_MS);
  return { node, close: () => window.clearInterval(tick) };
}
