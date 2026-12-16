import { announce, bdi, h } from "../dom.ts";
import type { AwayWatch } from "../away.ts";
import type { AwayLine } from "../awaymodel.ts";
import { personaBust } from "../bust.ts";
import type { Store } from "../store.ts";
import { pixelIcon } from "./ui.ts";

export type AwayStrip = { element: HTMLElement; render: () => void; stop: () => void };

const iconOf = { room: "room", goal: "goals" } as const;

export function createAwayStrip(watch: AwayWatch, store: Store, say: (text: string) => void = announce): AwayStrip {
  const title = h("h2", { id: "away-title", tabindex: -1 }, "Welcome back");
  const lead = h("p", { class: "page-purpose" });
  const lines = h("ul", { class: "away-lines", "aria-label": "What happened while you were away" });
  const dismiss = h("button", { type: "button", class: "quiet away-dismiss", "aria-label": "Dismiss the summary of what happened while you were away" }, "Dismiss");
  const element = h("section", { class: "panel away-strip", "aria-labelledby": "away-title", hidden: true }, h("div", { class: "away-text" }, title, lead, lines), dismiss);
  dismiss.addEventListener("click", () => {
    const focusWasInside = element.contains(document.activeElement);
    watch.dismiss();
    if (focusWasInside) document.querySelector<HTMLElement>("#page h1")?.focus({ preventScroll: true });
  });

  const lineNode = (line: AwayLine): HTMLElement => {
    const mark = line.kind === "person" ? personaBust(store.bustOf(line.personaId), "sm", "idle") : h("span", { class: "away-icon", "aria-hidden": "true" }, pixelIcon(iconOf[line.kind]));
    const link = h("a", { class: "away-link", href: line.href }, ...(line.kind === "person" ? [bdi(line.name), ` ${line.rest}`] : [line.rest]));
    link.addEventListener("click", () => watch.dismiss());
    return h("li", { class: "away-line" }, mark, link);
  };

  let shown = "";
  function render() {
    const found = watch.current();
    element.hidden = found === null;
    if (found === null) return;
    const signature = JSON.stringify([found.lead, found.more, found.lines.map((line) => line.key + line.text)]);
    if (signature === shown) return;
    shown = signature;
    lead.textContent = found.lead;
    lines.replaceChildren(...found.lines.map(lineNode), ...(found.more > 0 ? [h("li", { class: "away-more" }, `and ${found.more} more.`)] : []));
    const said = watch.claimAnnouncement();
    if (said !== null) say(said);
  }

  render();
  return { element, render, stop: watch.subscribe(render) };
}
