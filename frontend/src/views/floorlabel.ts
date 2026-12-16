import { h } from "../dom.ts";

const GAP = 6;

export type Tip = { element: HTMLElement; alt: (held: boolean) => void; over: (target: unknown, stage: { x: number; y: number; width: number; height: number }) => void };

const labelled = (target: unknown): HTMLElement | null => {
  let node = target as HTMLElement | null;
  while (node !== null && node !== undefined) {
    if (node.getAttribute?.("data-label")) return node;
    node = node.parentNode as HTMLElement | null;
  }
  return null;
};

export function createTip(): Tip {
  const element = h("div", { class: "floor-tip", "aria-hidden": "true", hidden: true });
  let held = false;
  let current: HTMLElement | null = null;
  let stage = { x: 0, y: 0, width: 0, height: 0 };

  function paint() {
    if (!held || current === null || !current.isConnected) {
      element.hidden = true;
      return;
    }
    element.textContent = current.getAttribute("data-label") ?? "";
    element.hidden = false;
    const box = current.getBoundingClientRect();
    const width = element.offsetWidth;
    const height = element.offsetHeight;
    const side = current.getAttribute("data-tip") === "side";
    const x = side ? (box.right + GAP + width <= stage.x + stage.width ? box.right + GAP : box.left - GAP - width) : box.left + box.width / 2 - width / 2;
    const y = side ? box.top + box.height / 2 - height / 2 : box.top - GAP - height;
    const left = Math.min(Math.max(x, stage.x + 2), stage.x + stage.width - width - 2);
    const top = Math.min(Math.max(y, stage.y + 2), stage.y + stage.height - height - 2);
    element.style.transform = `translate(${(left - stage.x).toFixed(1)}px, ${(top - stage.y).toFixed(1)}px)`;
  }

  return {
    element,
    alt(next) {
      held = next;
      paint();
    },
    over(target, next) {
      stage = next;
      current = labelled(target);
      paint();
    },
  };
}
