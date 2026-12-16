import { h } from "../dom.ts";

export type Confirmed = { node: HTMLElement; first: HTMLButtonElement };

export function refusalNode(label: string, sentence: string, close: () => void): Confirmed {
  const first = h("button", { type: "button" }, "Close");
  first.addEventListener("click", close);
  const node = h("div", { class: "desk-note", "data-refused": "true", role: "group", "aria-label": label }, h("p", { class: "desk-note-text field-error" }, sentence), h("div", { class: "actions" }, first));
  node.addEventListener("keydown", (event) => {
    if (event.key !== "Escape") return;
    event.preventDefault();
    event.stopPropagation();
    close();
  });
  return { node, first };
}
