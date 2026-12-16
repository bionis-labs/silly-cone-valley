import type { TestElement } from "./testdom.ts";

export const chosenOf = (root: TestElement, key: string): string | undefined => {
  const prefix = `look-${key}-`;
  const chip = root.byId(`look-${key}`)?.find("button").find((button) => button.getAttribute("aria-checked") === "true");
  return chip?.getAttribute("id")?.slice(prefix.length);
};

export const chooseChip = (root: TestElement, key: string, value: string): void => {
  root.byId(`look-${key}-${value}`)!.fire("click");
};

export const isPressed = (root: TestElement, id: string): boolean => root.byId(`look-acc-${id}`)?.getAttribute("aria-pressed") === "true";

export const pressChip = (root: TestElement, id: string, on: boolean): void => {
  if (isPressed(root, id) !== on) root.byId(`look-acc-${id}`)!.fire("click");
};
