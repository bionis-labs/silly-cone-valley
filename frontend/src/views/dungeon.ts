import { bustUrl, toTheWaist } from "../bust.ts";
import { h } from "../dom.ts";
import { centreOn, clampCam, fitCam, panBy, viewOf, zoomable, zoomAt, type Cam } from "../dungeoncamera.ts";
import { boxOf, readPalette, renderOverlay, renderStill, roomAt, type Palette } from "../dungeondraw.ts";
import { layoutDungeon, moveFrom, type Direction, type Dungeon } from "../dungeonlayout.ts";
import { kindOf, roomLabel, type DungeonInput, type RoomView } from "../dungeonstate.ts";
import { wheelFactor } from "../floorcamera.ts";
import { visible } from "../format.ts";
import { lookOfPersona, showPack } from "../pack.ts";
import { motionAllowed, nightOn, sitePrefs } from "../prefs.ts";
import { sectionHead } from "./ui.ts";
import type { Look } from "../voxel.js";

const DRAG_PIXELS = 5;
const TYPING_MS = 500;
const KEY_ZOOM = 1.4;

export type DungeonEnv = {
  personOf: (personId: string) => { id: string; look?: Look };
  open: (room: RoomView) => void;
};

export type DungeonMap = { element: HTMLElement; update: (input: DungeonInput) => void; destroy: () => void };

const arrows: Record<string, Direction> = { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down" };

export function createDungeon(env: DungeonEnv): DungeonMap {
  const summary = h("p", { class: "row-meta dungeon-summary" });
  const hint = h("p", { class: "row-meta dungeon-hint", hidden: true }, "Drag to move around and scroll to zoom.");
  const canvas = h("canvas", { class: "dungeon-canvas", "aria-hidden": "true" });
  const popup = h("div", { class: "dungeon-popup", hidden: true, "aria-hidden": "true" });
  const fit = h("button", { type: "button", class: "dungeon-fit", hidden: true }, "Fit");
  const rooms = h("ul", { class: "dungeon-rooms", role: "group", "aria-label": "Rooms of the map. Arrow keys follow the corridors, Enter opens the task." });
  const badge = h("span", { class: "dungeon-replay", hidden: true }, "Replay");
  const stage = h("div", { class: "dungeon-stage" }, canvas, popup, badge, h("div", { class: "dungeon-tools" }, fit), rooms);
  const element = h("section", { class: "dungeon", "aria-label": "Map of the plan" }, sectionHead("Map").head, summary, stage, hint);

  const context = typeof canvas.getContext === "function" ? canvas.getContext("2d") : null;
  const still = document.createElement("canvas");
  let input: DungeonInput | null = null;
  let dungeon: Dungeon | null = null;
  let structureKey = "";
  let contentKey = "";
  let views = new Map<string, RoomView>();
  let cam: Cam = { k: 1, x: 0, y: 0 };
  let size = { w: 0, h: 0, ratio: 1 };
  let hover: string | null = null;
  let focused: string | null = null;
  let rover: string | null = null;
  let frame: 0 | 1 = 0;
  let timer = 0;
  let paintRequest = 0;
  let onScreen = true;
  let closed = false;
  let stillKey = "";
  let stillPalette: Palette | null = null;
  const buttons = new Map<string, HTMLButtonElement>();
  const images = new Map<string, HTMLImageElement>();

  const media = (query: string) => typeof window.matchMedia === "function" && window.matchMedia(query).matches;
  const night = () => nightOn(sitePrefs.get().theme, media("(prefers-color-scheme: dark)"));
  const motion = () => motionAllowed(sitePrefs.get().motion, media("(prefers-reduced-motion: reduce)"));
  const movable = () => dungeon !== null && size.w > 0 && zoomable(dungeon, size.w, size.h);
  const typing = () => motion() && !document.hidden && onScreen && [...views.values()].some((room) => room.personId !== "");

  function schedule() {
    if (paintRequest !== 0 || closed || context === null) return;
    paintRequest = requestAnimationFrame(() => {
      paintRequest = 0;
      paint();
    });
  }

  function personImage(personId: string): HTMLImageElement | null {
    const url = bustUrl(lookOfPersona(showPack, env.personOf(personId)), "sm", undefined, true, toTheWaist(frame === 1 ? "work1" : "work0"));
    if (url === null) return null;
    const known = images.get(url);
    if (known !== undefined) return known.complete && known.naturalWidth > 0 ? known : null;
    const image = new Image();
    image.onload = schedule;
    image.src = url;
    images.set(url, image);
    return null;
  }

  function paint() {
    if (dungeon === null || context === null || size.w === 0) return;
    const view = viewOf(dungeon, size.w, size.h, cam);
    const palette = readPalette(getComputedStyle(document.documentElement), night());
    const key = [size.w, size.h, size.ratio, cam.k, cam.x, cam.y, contentKey].join("|");
    const stillContext = still.getContext("2d");
    if (stillContext === null) return;
    const surface = { ctx: stillContext, dungeon, views, palette, view, ratio: size.ratio };
    if (key !== stillKey || palette !== stillPalette) {
      stillContext.setTransform(size.ratio, 0, 0, size.ratio, 0, 0);
      renderStill(surface);
      stillKey = key;
      stillPalette = palette;
    }
    context.setTransform(1, 0, 0, 1, 0, 0);
    context.clearRect(0, 0, canvas.width, canvas.height);
    context.drawImage(still, 0, 0);
    context.setTransform(size.ratio, 0, 0, size.ratio, 0, 0);
    const persons = new Map<string, HTMLImageElement>();
    for (const room of views.values()) {
      if (room.personId === "") continue;
      const image = personImage(room.personId);
      if (image !== null) persons.set(room.id, image);
    }
    renderOverlay({ ...surface, ctx: context }, { hover, selected: focused }, persons);
    placePopup(view);
  }

  function placePopup(view = dungeon === null ? null : viewOf(dungeon, size.w, size.h, cam)) {
    const id = hover ?? focused;
    const room = id === null ? undefined : views.get(id);
    const place = id === null || dungeon === null ? undefined : dungeon.rooms.find((candidate) => candidate.id === id);
    popup.hidden = room === undefined || place === undefined || view === null;
    if (room === undefined || place === undefined || view === null) return;
    const line = [kindOf(room), room.label, room.person === "" ? "" : `${visible(room.person)} is working on it`, room.warRoom === true ? "A war room is open" : ""].filter((part) => part !== "").join(" · ");
    popup.replaceChildren(h("p", { class: "dungeon-popup-name" }, h("bdi", {}, visible(room.title))), h("p", { class: "row-meta" }, line));
    const box = boxOf(view, place, size.ratio);
    const width = popup.offsetWidth || 220;
    const height = popup.offsetHeight || 64;
    popup.style.left = `${Math.max(4, Math.min(size.w - width - 4, box.x + box.w / 2 - width / 2))}px`;
    popup.style.top = `${box.y - height - 8 < 4 ? Math.min(size.h - height - 4, box.y + box.h + 8) : box.y - height - 8}px`;
  }

  function syncMotion() {
    if (typing()) {
      if (timer === 0) timer = window.setTimeout(tick, TYPING_MS);
      return;
    }
    window.clearTimeout(timer);
    timer = 0;
    if (frame !== 0) {
      frame = 0;
      schedule();
    }
  }

  function tick() {
    timer = 0;
    if (closed || !typing()) return syncMotion();
    frame = frame === 0 ? 1 : 0;
    schedule();
    timer = window.setTimeout(tick, TYPING_MS);
  }

  function setCam(next: Cam) {
    if (dungeon === null) return;
    cam = clampCam(dungeon, size.w, size.h, next);
    schedule();
  }

  function refreshTools() {
    const can = movable();
    fit.hidden = !can;
    hint.hidden = !can;
    if (can) stage.setAttribute("data-pan", "");
    else stage.removeAttribute("data-pan");
    canvas.style.cursor = can ? "grab" : "default";
  }

  function resize() {
    const box = stage.getBoundingClientRect();
    const ratio = window.devicePixelRatio || 1;
    if (box.width === size.w && box.height === size.h && ratio === size.ratio) return;
    size = { w: box.width, h: box.height, ratio };
    canvas.width = Math.round(box.width * ratio);
    canvas.height = Math.round(box.height * ratio);
    still.width = canvas.width;
    still.height = canvas.height;
    stillKey = "";
    if (dungeon !== null) cam = clampCam(dungeon, size.w, size.h, cam);
    refreshTools();
    schedule();
  }

  function choose(id: string | null) {
    if (focused === id) return;
    focused = id;
    if (id !== null) rover = id;
    schedule();
  }

  function reveal(id: string) {
    const place = dungeon?.rooms.find((room) => room.id === id);
    if (dungeon === null || place === undefined || !movable() || cam.k <= 1) return;
    setCam(centreOn(dungeon, size.w, size.h, cam, place.col + place.w / 2, place.row + place.h / 2));
  }

  function rebuildButtons() {
    buttons.clear();
    if (dungeon === null) return;
    if (rover === null || !dungeon.rooms.some((room) => room.id === rover)) rover = dungeon.rooms[0]?.id ?? null;
    const items = dungeon.rooms.map((room) => {
      const button = h("button", { type: "button", class: "dungeon-room visually-hidden", tabindex: room.id === rover ? 0 : -1, "data-room": room.id });
      button.addEventListener("click", () => {
        const view = views.get(room.id);
        if (view !== undefined) env.open(view);
      });
      button.addEventListener("focus", () => {
        rover = room.id;
        for (const [id, other] of buttons) other.tabIndex = id === room.id ? 0 : -1;
        choose(room.id);
        reveal(room.id);
      });
      button.addEventListener("blur", () => choose(null));
      buttons.set(room.id, button);
      return h("li", {}, button);
    });
    rooms.replaceChildren(...items);
  }

  function labelButtons() {
    for (const [id, button] of buttons) {
      const room = views.get(id);
      if (room === undefined) continue;
      const text = visible(roomLabel(room));
      if (button.textContent !== text) button.textContent = text;
    }
  }

  function update(next: DungeonInput) {
    const content = JSON.stringify([next.items, next.views, next.summary, next.replay === true]);
    if (content === contentKey && input !== null) return;
    input = next;
    contentKey = content;
    views = new Map(next.views.map((room) => [room.id, room]));
    const shape = JSON.stringify(next.items);
    if (shape !== structureKey || dungeon === null) {
      structureKey = shape;
      dungeon = layoutDungeon(next.items);
      stage.style.setProperty("--dungeon-ratio", `${dungeon.cols} / ${dungeon.rows}`);
      rebuildButtons();
      cam = size.w > 0 ? clampCam(dungeon, size.w, size.h, cam) : fitCam(dungeon);
      refreshTools();
    }
    summary.textContent = next.summary;
    badge.hidden = next.replay !== true;
    labelButtons();
    syncMotion();
    schedule();
  }

  const point = (event: { clientX: number; clientY: number }): [number, number] => {
    const box = canvas.getBoundingClientRect();
    return [event.clientX - box.left, event.clientY - box.top];
  };
  const roomUnder = (event: { clientX: number; clientY: number }): string | null => {
    if (dungeon === null) return null;
    const [x, y] = point(event);
    return roomAt(dungeon, viewOf(dungeon, size.w, size.h, cam), size.ratio, x, y);
  };

  let gesture: { x: number; y: number; from: Cam; moved: boolean } | null = null;
  canvas.addEventListener("pointerdown", (event) => {
    if (event.button !== 0 || dungeon === null) return;
    gesture = { x: event.clientX, y: event.clientY, from: cam, moved: false };
  });
  canvas.addEventListener("pointermove", (event) => {
    if (dungeon === null) return;
    if (gesture === null) {
      const next = roomUnder(event);
      if (next !== hover) {
        hover = next;
        canvas.style.cursor = next !== null ? "pointer" : movable() ? "grab" : "default";
        schedule();
      }
      return;
    }
    const dx = event.clientX - gesture.x;
    const dy = event.clientY - gesture.y;
    if (!gesture.moved && Math.hypot(dx, dy) < DRAG_PIXELS) return;
    if (!gesture.moved) {
      gesture.moved = true;
      hover = null;
      if (movable()) canvas.setPointerCapture(event.pointerId);
      canvas.style.cursor = movable() ? "grabbing" : "default";
    }
    if (movable()) setCam(panBy(dungeon, size.w, size.h, gesture.from, dx, dy));
  });
  canvas.addEventListener("pointerup", (event) => {
    const was = gesture;
    gesture = null;
    if (was === null) return;
    if (canvas.hasPointerCapture(event.pointerId)) canvas.releasePointerCapture(event.pointerId);
    canvas.style.cursor = movable() ? "grab" : "default";
    if (was.moved) return;
    const id = roomUnder(event);
    const room = id === null ? undefined : views.get(id);
    if (room !== undefined) env.open(room);
  });
  canvas.addEventListener("pointercancel", () => {
    gesture = null;
  });
  canvas.addEventListener("pointerleave", () => {
    if (hover !== null && gesture === null) {
      hover = null;
      schedule();
    }
  });
  canvas.addEventListener(
    "wheel",
    (event) => {
      if (dungeon === null || !movable()) return;
      event.preventDefault();
      const [x, y] = point(event);
      setCam(zoomAt(dungeon, size.w, size.h, cam, wheelFactor(event.deltaY, event.deltaMode === 1), x, y));
    },
    { passive: false },
  );
  fit.addEventListener("click", () => dungeon !== null && setCam(fitCam(dungeon)));

  rooms.addEventListener("keydown", (event) => {
    if (dungeon === null) return;
    const at = (event.target as HTMLElement).getAttribute("data-room");
    if (at === null) return;
    const direction = arrows[event.key];
    const ids = dungeon.rooms.map((room) => room.id);
    const target = direction !== undefined ? moveFrom(dungeon, at, direction) : event.key === "Home" ? ids[0] : event.key === "End" ? ids[ids.length - 1] : null;
    if (target !== null && target !== undefined) {
      event.preventDefault();
      buttons.get(target)?.focus();
      return;
    }
    if (!movable()) return;
    const centre = [size.w / 2, size.h / 2] as const;
    if (event.key === "+" || event.key === "=") setCam(zoomAt(dungeon, size.w, size.h, cam, KEY_ZOOM, ...centre));
    else if (event.key === "-") setCam(zoomAt(dungeon, size.w, size.h, cam, 1 / KEY_ZOOM, ...centre));
    else if (event.key === "0") setCam(fitCam(dungeon));
    else return;
    event.preventDefault();
  });

  const observer = typeof ResizeObserver === "function" ? new ResizeObserver(resize) : null;
  observer?.observe(stage);
  const watcher =
    typeof IntersectionObserver === "function"
      ? new IntersectionObserver((entries) => {
          onScreen = entries.some((entry) => entry.isIntersecting);
          syncMotion();
        })
      : null;
  watcher?.observe(stage);
  const unsubscribe = sitePrefs.subscribe(() => {
    stillKey = "";
    syncMotion();
    schedule();
  });
  const visibility = () => syncMotion();
  document.addEventListener("visibilitychange", visibility);

  return {
    element,
    update,
    destroy() {
      closed = true;
      window.clearTimeout(timer);
      if (paintRequest !== 0) cancelAnimationFrame(paintRequest);
      observer?.disconnect();
      watcher?.disconnect();
      unsubscribe();
      document.removeEventListener("visibilitychange", visibility);
    },
  };
}
