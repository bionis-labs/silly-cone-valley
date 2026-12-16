import { bust, bustStateOf } from "../bust.ts";
import { propLabel } from "../deskmodel.ts";
import { bdi, h, keepFocus, partNode } from "../dom.ts";
import type { Details } from "../floornav.ts";
import { createShot, type Station } from "../floorcloseup.ts";
import { NoContextError } from "../floorpaint.ts";
import type { Pack } from "../pack.ts";
import { stateChip } from "./floorchip.ts";
import { shortcutNodes, type ShortcutHooks } from "./shortcuts.ts";
import { progressItems, setAtText } from "./progress.ts";
import type { StageEnv } from "./floorstage.ts";

export type DetailsPanel = { element: HTMLElement; render: (details: Details | null) => void; walking: (text: string | null) => void; record: (text: string | null) => void; stop: () => void };

export type CloseupEnv = Pick<StageEnv, "canvas" | "ratio" | "dark" | "tint" | "watch" | "measure">;

export function createDetails(pack: Pack, env: CloseupEnv, shortcuts: ShortcutHooks, ...extras: (HTMLElement | null)[]): DetailsPanel {
  const heading = h("h2", { tabindex: "-1" }, "Details");
  const sub = h("p", { class: "hint" });
  const state = h("p", { class: "floor-details-state" });
  const portrait = h("span", { class: "floor-details-portrait" });
  const links = h("p", { class: "floor-details-links" });
  const body = h("div", { class: "floor-details-body" });
  const walk = h("p", { class: "hint floor-details-walk", hidden: true });
  const record = h("p", { class: "hint floor-details-record", hidden: true });
  const canvas = env.canvas(1, 1);
  canvas.setAttribute("class", "floor-closeup");
  canvas.setAttribute("aria-hidden", "true");
  canvas.hidden = true;
  const element = h("section", { class: "panel floor-details", "aria-label": "Details" }, h("div", { class: "floor-details-head" }, portrait, h("div", {}, heading, sub, state)), canvas, links, walk, record, body, ...extras);
  let shot = createShot(env.canvas);
  let station: Station | null = null;
  let away = false;
  let drawnKey = "";
  let broken = false;

  function redraw() {
    canvas.hidden = station === null || broken;
    if (station === null || broken) return;
    const { width, height } = env.measure(canvas);
    if (width <= 0 || height <= 0) return;
    const theme = env.dark() ? "night" : "day";
    const dpr = env.ratio();
    const tint = env.tint();
    const key = JSON.stringify([station, theme, tint.key, width, height, dpr]);
    if (key === drawnKey) return;
    if (canvas.width !== Math.round(width * dpr)) canvas.width = Math.round(width * dpr);
    if (canvas.height !== Math.round(height * dpr)) canvas.height = Math.round(height * dpr);
    const ctx = canvas.getContext("2d");
    try {
      if (ctx === null) throw new NoContextError("no 2D canvas");
      shot.draw(ctx, { pack, station, theme, width, height, dpr, tint });
    } catch (error) {
      if (!(error instanceof NoContextError)) throw error;
      broken = true;
      canvas.hidden = true;
      return;
    }
    drawnKey = key;
  }

  canvas.addEventListener("contextlost", (event) => event.preventDefault());
  canvas.addEventListener("contextrestored", () => {
    shot = createShot(env.canvas);
    drawnKey = "";
    redraw();
  });

  const unwatch = env.watch(canvas, redraw);
  let shown = "";
  let shownName = "Details";
  let shownPortrait = "";

  function below(details: Details): (Node | null)[] {
    return [
      details.title === "" ? null : h("p", { class: "floor-details-title" }, "Title: ", bdi(details.title)),
      details.props.length === 0 ? null : h("p", { class: "floor-details-props-label", id: "floor-details-props-label" }, "Desk props"),
      details.props.length === 0 ? null : h("ul", { class: "floor-details-props", "aria-labelledby": "floor-details-props-label" }, ...details.props.map((id) => h("li", {}, propLabel(id)))),
      details.activity.length === 0 ? null : h("p", { class: "floor-details-doing" }, "Now: ", ...details.activity.map(partNode)),
      details.also.length === 0 ? null : h("p", { class: "hint floor-details-tool" }, ...details.also.map(partNode)),
      details.progress === null ? null : h("h3", { class: "floor-details-progress-title" }, "Progress"),
      details.progress === null ? null : progressItems(details.progress),
      details.progress === null ? null : h("p", { class: "hint progress-meta" }, setAtText(details.progress)),
      details.needs.length === 0
        ? null
        : h(
            "ul",
            { class: "floor-details-needs", "aria-label": "Waiting for you" },
            ...details.needs.map((need) => h("li", {}, h("span", {}, need.source === "model" ? bdi(need.text) : need.text), " ", h("a", { href: need.href }, need.label))),
          ),
      details.warRooms.length === 0
        ? null
        : h(
            "ul",
            { class: "floor-details-rooms", "aria-label": "War rooms" },
            ...details.warRooms.map((room) => h("li", {}, h("a", { href: room.href }, "War room: ", bdi(room.topic)), h("span", { class: "row-meta" }, `${room.role}, with `, bdi(room.with)))),
          ),
    ];
  }

  return {
    element,
    render(details) {
      const key = JSON.stringify(details);
      if (key === shown) return;
      shown = key;
      const name = details === null ? "Details" : details.name;
      if (name !== shownName) {
        shownName = name;
        heading.replaceChildren(details === null ? "Details" : bdi(details.name));
      }
      const who = details === null ? "" : `${details.personaId}|${details.state}|${JSON.stringify(details.look)}`;
      if (who !== shownPortrait) {
        shownPortrait = who;
        portrait.replaceChildren(...(details === null ? [] : [bust(details.look, "xl", bustStateOf(details.state))]));
      }
      sub.replaceChildren(details === null ? "" : `${details.role}, ${details.room}`);
      state.replaceChildren(...(details === null ? [] : [stateChip(details.state, pack), ...(details.parts.length === 0 ? [] : [" ", ...details.parts.map(partNode)])]));
      station = details === null ? null : { personaId: details.personaId, look: details.look, title: details.title, props: details.props, state: details.state, room: details.roomId, away };
      redraw();
      const hadFocus = body.contains(document.activeElement) || links.contains(document.activeElement);
      keepFocus(links, () => links.replaceChildren(...(details === null ? [] : shortcutNodes(details, "details", shortcuts))));
      keepFocus(body, () => body.replaceChildren(...(details === null ? [] : below(details).filter((node): node is Node => node !== null))));
      if (hadFocus && !body.contains(document.activeElement) && !links.contains(document.activeElement)) heading.focus();
    },
    walking(text) {
      walk.hidden = text === null;
      if (text !== null && walk.textContent !== text) walk.textContent = text;
      away = text !== null;
      if (station !== null && station.away !== away) {
        station = { ...station, away };
        redraw();
      }
    },
    record(text) {
      record.hidden = text === null;
      if (text !== null && record.textContent !== text) record.textContent = text;
    },
    stop: unwatch,
  };
}
