import { TestElement } from "./testdom.ts";

export const sideFile = (n: number, pair: number, side: "before" | "after", label: string, extra: Record<string, unknown> = {}) => ({ n, name: `${side}-${pair}.png`, kind: "image", media: "image/png", size: 400_000, hash: "h", table: false, url: `/shared/s1/${n}/${side}-${pair}.png`, pair, side, label, ...extra });

export const pairFiles = (first: number, pair: number, label: string) => [sideFile(first, pair, "before", label), sideFile(first + 1, pair, "after", label)];

export const only = (nodes: TestElement[], test: (node: TestElement) => boolean): TestElement => {
  const found = nodes.find(test);
  if (found === undefined) throw new Error("no such element in the test document");
  return found;
};

export const rangesIn = (root: TestElement) => root.find("input").filter((node) => node.getAttribute("type") === "range");

export function drag(range: TestElement, to: number) {
  range.value = String(to);
  range.fire("input");
}

export function loadPictures(root: TestElement, before: [number, number] = [800, 500], after: [number, number] = before) {
  for (const img of root.find("img").filter((node) => node.parent?.getAttribute("data-side") != null)) {
    const [width, height] = img.parent!.getAttribute("data-side") === "before" ? before : after;
    Object.assign(img, { naturalWidth: width, naturalHeight: height });
    img.fire("load");
  }
}

export const cutsOf = (node: TestElement | null): number => (node === null ? 0 : node.cuts + cutsOf(node.parent));
