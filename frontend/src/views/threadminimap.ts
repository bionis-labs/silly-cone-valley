import { h } from "../dom.ts";
import { grabOf, markerOf, marksOf, scrollAt, ticksOf, type Placed, type Scroll } from "../threadminimap.ts";

export type MinimapEntry = { kind: Placed["kind"]; runId: string; node: HTMLElement };

export type ThreadMinimap = { node: HTMLElement; update(entries?: readonly MinimapEntry[]): void; close(): void };

export function createThreadMinimap(scroller: HTMLElement, content: HTMLElement): ThreadMinimap {
  const marker = h("span", { class: "minimap-marker" });
  const ticks = h("span", { class: "minimap-ticks" });
  const node = h("div", { class: "minimap", "aria-hidden": "true", tabindex: -1, hidden: true }, ticks, marker);
  if (typeof ResizeObserver === "undefined") return { node, update() {}, close() {} };

  let entries: readonly MinimapEntry[] = [];
  let drawn = "";
  let grab: number | null = null;
  let frame = 0;

  const scrollNow = (): Scroll => ({ content: scroller.scrollHeight, view: scroller.clientHeight, top: scroller.scrollTop });
  const track = () => node.clientHeight;

  function drawMarker() {
    const where = markerOf(scrollNow(), track());
    if (where === null) return;
    marker.style.setProperty("--top", `${where.top}px`);
    marker.style.setProperty("--height", `${where.height}px`);
  }

  function drawTicks() {
    const scrolls = scroller.scrollHeight > scroller.clientHeight;
    node.hidden = !scrolls;
    if (!scrolls) return;
    const origin = scroller.getBoundingClientRect().top - scroller.scrollTop;
    const placed = entries.map((entry): Placed => ({ kind: entry.kind, runId: entry.runId, top: entry.node.getBoundingClientRect().top - origin }));
    const found = ticksOf(marksOf(placed), scroller.scrollHeight, track());
    const key = JSON.stringify([found, track()]);
    if (key === drawn) return;
    drawn = key;
    ticks.replaceChildren(
      ...found.map((tick) => {
        const mark = h("span", { class: "minimap-tick", "data-kind": tick.kind, "data-merged": String(tick.count > 1) });
        mark.style.setProperty("--y", `${tick.y}px`);
        return mark;
      }),
    );
  }

  function refresh() {
    frame = 0;
    drawTicks();
    drawMarker();
  }

  function later() {
    if (frame === 0) frame = window.requestAnimationFrame(refresh);
  }

  const watching = new ResizeObserver(later);
  watching.observe(scroller);
  watching.observe(content);
  scroller.addEventListener("scroll", drawMarker);

  const along = (event: PointerEvent) => event.clientY - node.getBoundingClientRect().top;
  const jump = (event: PointerEvent) => {
    if (grab !== null) scroller.scrollTop = scrollAt(along(event), grab, scrollNow(), track());
  };
  node.addEventListener("pointerdown", (event) => {
    if (event.button !== 0) return;
    event.preventDefault();
    node.setPointerCapture(event.pointerId);
    grab = grabOf(along(event), scrollNow(), track());
    jump(event);
  });
  node.addEventListener("pointermove", jump);
  const release = (event: PointerEvent) => {
    grab = null;
    if (node.hasPointerCapture(event.pointerId)) node.releasePointerCapture(event.pointerId);
  };
  node.addEventListener("pointerup", release);
  node.addEventListener("pointercancel", release);

  return {
    node,
    update(next) {
      if (next !== undefined) entries = next;
      later();
    },
    close() {
      watching.disconnect();
      scroller.removeEventListener("scroll", drawMarker);
      if (frame !== 0) window.cancelAnimationFrame(frame);
    },
  };
}
