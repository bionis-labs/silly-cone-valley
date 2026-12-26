import { stopBackground, type BackgroundWork } from "../api.ts";
import { bdi, h, keepFocus } from "../dom.ts";
import { fullDateTime, minuteOfDay, visible } from "../format.ts";

export type BackgroundList = { node: HTMLUListElement; render(runId: string, work: readonly BackgroundWork[], canStop: boolean): void };

export function createBackgroundList(report: (error: unknown) => void, leave: () => void): BackgroundList {
  const node = h("ul", { class: "background-work", "aria-label": "Running in the background", hidden: true });
  const stopping = new Set<string>();
  let shown = "";
  let last: Parameters<BackgroundList["render"]> = ["", [], false];

  async function stop(runId: string, workId: string) {
    if (stopping.has(workId)) return;
    stopping.add(workId);
    render(...last);
    try {
      await stopBackground(runId, workId);
    } catch (error) {
      report(error);
    }
    stopping.delete(workId);
    render(...last);
  }

  function row(runId: string, { id, description, started_at }: BackgroundWork, canStop: boolean): HTMLElement {
    const name = visible(description);
    return h(
      "li",
      {},
      h("span", { class: "background-state" }, "Running"),
      h("span", { class: "background-name", title: name }, bdi(name)),
      h("time", { datetime: started_at, title: fullDateTime(started_at) }, minuteOfDay(started_at)),
      canStop ? h("button", { type: "button", class: "quiet", id: `background-stop-${id}`, "aria-label": `Stop ${name}`, "aria-disabled": stopping.has(id) ? "true" : undefined, onclick: () => void stop(runId, id) }, "Stop") : null,
    );
  }

  function render(runId: string, work: readonly BackgroundWork[], canStop: boolean) {
    last = [runId, work, canStop];
    const key = JSON.stringify([last, [...stopping]]);
    if (key === shown) return;
    shown = key;
    const held = node.contains(document.activeElement);
    keepFocus(node, () => node.replaceChildren(...work.map((item) => row(runId, item, canStop))));
    node.hidden = work.length === 0;
    if (held && work.length === 0) leave();
  }

  return { node, render };
}
