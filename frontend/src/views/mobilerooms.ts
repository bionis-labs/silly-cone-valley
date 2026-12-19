import { chip, h } from "../dom.ts";
import { roomRowsOf, routeHref, type RoomRow } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { emptyState, skeleton } from "./ui.ts";

export type MobileRooms = { node: HTMLElement; render: () => void; stop: () => void };

const rowOf = (row: RoomRow): HTMLLIElement =>
  h(
    "li",
    {},
    h(
      "a",
      { class: "work-row", "data-id": row.id, href: routeHref("room", row.id), "aria-label": [row.topic, row.needsYou ? "needs you" : row.word, row.line].filter((part) => part !== "").join(", ") },
      h("span", { class: "work-title" }, row.topic),
      chip(row.needsYou ? "Needs you" : row.word, row.needsYou ? "signal" : row.tone),
      h("span", { class: "work-line" }, row.line),
    ),
  );

export function createMobileRooms(store: Store): MobileRooms {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "War rooms");
  const back = h("a", { class: "mobile-back", href: routeHref("more") }, "Back to More");
  const create = h("button", { type: "button", class: "primary", id: "mobile-room-new" }, "Open a war room");
  create.addEventListener("click", () => {
    window.location.hash = routeHref("roomnew");
  });
  const loading = skeleton(3, "Loading the war rooms");
  const empty = emptyState({ icon: "activity", title: "No war rooms yet.", body: "A war room opens when two people disagree or a task needs a decision." });
  const list = h("ul", { class: "work-list" });
  const node = h("section", { class: "mobile-screen mobile-work", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), create, loading, empty, list);
  let shown = "";

  function render() {
    const loaded = store.rooms !== null;
    const rows = roomRowsOf(store.rooms ?? []);
    create.disabled = !store.can("room.open");
    loading.hidden = loaded;
    empty.hidden = !loaded || rows.length > 0;
    list.hidden = rows.length === 0;
    const signature = JSON.stringify(rows);
    if (signature === shown) return;
    shown = signature;
    list.replaceChildren(...rows.map(rowOf));
  }

  return { node, render, stop: () => {} };
}
