import { h } from "../dom.ts";
import { atEnd, clampOffset, COLUMN_GAP, COLUMN_WIDTH, dragOffset, followOffset, keyOffset, MAX_COLUMNS, partsOf, summaryOf, TRACK_PAD, trimmedOffset, type Barcode, type Column } from "../runbarcode.ts";
import type { Store } from "../store.ts";

export type RunBarcodeView = { node: HTMLElement; paint(runId: string): void };

const columnNode = (column: Column, fresh: boolean): HTMLElement => h("span", { class: "barcode-col", "data-verb": column.kind, "data-repeat": column.repeat > 1 ? "true" : undefined, "data-fresh": fresh ? "true" : undefined });

export function createRunBarcode(store: Pick<Store, "barcodeFor">): RunBarcodeView {
  const strip = h("div", { class: "barcode-strip" });
  const pan = h("div", { class: "barcode-pan", tabindex: 0, role: "group", "data-pan": "" }, strip);
  const line = h("p", { class: "barcode-line" });
  const latest = h("button", { type: "button", class: "barcode-latest", hidden: true }, "Latest");
  const node = h("div", { class: "barcode", hidden: true }, pan, h("div", { class: "barcode-foot" }, line, latest));
  pan.style.setProperty("--col-w", `${COLUMN_WIDTH}px`);
  pan.style.setProperty("--col-gap", `${COLUMN_GAP}px`);
  pan.style.setProperty("--col-pad", `${TRACK_PAD}px`);
  let shown: Barcode | null = null;
  let drawn = 0;
  let painted = false;
  let glowing: HTMLElement | null = null;
  let said = "";
  let offset = 0;
  let following = true;
  let drag: { id: number; x: number; offset: number } | null = null;

  function place() {
    const viewport = pan.offsetWidth;
    const count = strip.children.length;
    if (viewport === 0) {
      latest.hidden = true;
      return;
    }
    offset = followOffset(following, offset, count, viewport);
    strip.style.transform = `translateX(${-offset}px)`;
    latest.hidden = atEnd(offset, count, viewport);
  }

  function panTo(next: number) {
    const viewport = pan.offsetWidth;
    const count = strip.children.length;
    offset = clampOffset(next, count, viewport);
    following = atEnd(offset, count, viewport);
    place();
  }

  function endDrag(event: PointerEvent) {
    if (drag === null || event.pointerId !== drag.id) return;
    drag = null;
    pan.removeAttribute("data-dragging");
    pan.releasePointerCapture(event.pointerId);
  }

  pan.addEventListener("pointerdown", (event) => {
    if (drag !== null || (event.pointerType === "mouse" && event.button !== 0)) return;
    drag = { id: event.pointerId, x: event.clientX, offset };
    pan.setAttribute("data-dragging", "");
    pan.setPointerCapture(event.pointerId);
  });
  pan.addEventListener("pointermove", (event) => {
    if (drag === null || event.pointerId !== drag.id) return;
    panTo(dragOffset(drag, event.clientX, strip.children.length, pan.offsetWidth));
  });
  pan.addEventListener("pointerup", endDrag);
  pan.addEventListener("pointercancel", endDrag);
  pan.addEventListener("keydown", (event) => {
    const next = keyOffset(event.key, offset, strip.children.length, pan.offsetWidth);
    if (next === null) return;
    event.preventDefault();
    panTo(next);
  });
  latest.addEventListener("click", () => {
    following = true;
    place();
  });
  if (typeof ResizeObserver === "function") new ResizeObserver(place).observe(pan);

  function reset(barcode: Barcode | null) {
    shown = barcode;
    drawn = 0;
    painted = false;
    glowing = null;
    said = "";
    offset = 0;
    following = true;
    drag = null;
    pan.removeAttribute("data-dragging");
    strip.replaceChildren();
  }

  function sayLine(barcode: Barcode) {
    const cut = barcode.columns.length > MAX_COLUMNS ? `. The strip shows the latest ${MAX_COLUMNS} columns.` : "";
    const words = summaryOf(barcode.columns) + cut;
    if (words === said) return;
    said = words;
    const children: (Node | string)[] = [];
    partsOf(barcode.columns).forEach((part, index) => {
      if (index > 0) children.push(", ");
      children.push(h("span", { class: "barcode-part" }, part.verb === null ? null : h("i", { class: "barcode-swatch", "data-verb": part.verb, "aria-hidden": "true" }), part.text));
    });
    if (cut !== "") children.push(cut);
    line.replaceChildren(...children);
    pan.setAttribute("aria-label", `${words}. Pan with the arrow keys, Home and End.`);
  }

  function paint(runId: string) {
    if (runId === "") {
      node.hidden = true;
      if (shown !== null) reset(null);
      return;
    }
    const barcode = store.barcodeFor(runId);
    if (barcode !== shown) reset(barcode);
    if (!barcode.isLoaded) {
      node.hidden = true;
      return;
    }
    node.hidden = false;
    const columns = barcode.columns;
    const grew = painted;
    painted = true;
    const fresh = columns.slice(Math.max(drawn, columns.length - MAX_COLUMNS));
    if (fresh.length > 0) glowing?.removeAttribute("data-fresh");
    fresh.forEach((column, index) => {
      const added = columnNode(column, grew && index === fresh.length - 1);
      glowing = added;
      strip.append(added);
    });
    drawn = columns.length;
    const removed = Math.max(0, strip.children.length - MAX_COLUMNS);
    for (let index = 0; index < removed; index++) strip.firstElementChild?.remove();
    offset = trimmedOffset(offset, removed);
    place();
    sayLine(barcode);
  }

  return { node, paint };
}
