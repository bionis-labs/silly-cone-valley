import { h } from "../dom.ts";

export function dropHint(doc: Document): (text: string | null, x: number, y: number) => void {
  const node = h("div", { class: "drop-hint", "aria-hidden": "true", hidden: true });
  doc.body.append(node);
  return (text, x, y) => {
    node.hidden = text === null;
    if (text === null) return;
    node.textContent = text;
    node.style.transform = `translate(${Math.round(x + 14)}px, ${Math.round(y + 18)}px)`;
  };
}
