import { fetchAlwaysBlue, recordAlwaysBlue, type AlwaysBlueBoard, type AlwaysBlueGame } from "../api.ts";
import { bdi, h } from "../dom.ts";
import { boardText, CAPTION, moreText, RULE_TEXT, standingText } from "../alwaysbluemodel.ts";
import type { Store } from "../store.ts";

export type AlwaysBluePanel = { element: HTMLElement; sync: () => void; record: (game: AlwaysBlueGame) => void; line: (personaId: string) => string | null; subscribe: (listener: () => void) => () => void; stop: () => void };

const COLUMNS = ["Name", "Best"];

export function createAlwaysBlue(store: Store): AlwaysBluePanel {
  const title = h("h2", { id: "floor-board-title" }, "Always Blue");
  const rule = h("p", { class: "hint" }, RULE_TEXT);
  const summary = h("p", { class: "floor-board-line" });
  const table = h("table", { class: "table floor-board-table" });
  const box = h("div", { class: "floor-board-box" });
  const more = h("p", { class: "row-meta", hidden: true });
  const element = h("section", { class: "panel floor-board", "aria-labelledby": title.id, hidden: true }, title, rule, summary, box, more);

  let board: AlwaysBlueBoard | null = null;
  let asked = "";
  let reads = 0;
  let shown = "";
  let failed = false;
  let stopped = false;
  const listeners = new Set<() => void>();
  const changed = () => void [...listeners].forEach((listener) => listener());

  function paint() {
    const names = new Map(store.everyone.map((persona) => [persona.id, persona.name]));
    const text = boardText(board, names, failed);
    const key = JSON.stringify(text);
    if (key === shown) return;
    shown = key;
    summary.textContent = text.summary;
    summary.hidden = text.summary === "";
    box.replaceChildren(...(text.empty ? [] : [table]));
    more.hidden = text.more === 0;
    more.textContent = moreText(text.more);
    table.replaceChildren(
      h("caption", { class: "visually-hidden" }, CAPTION),
      h("thead", {}, h("tr", {}, ...COLUMNS.map((name) => h("th", { scope: "col" }, name)))),
      h(
        "tbody",
        {},
        ...text.rows.map((row) => h("tr", {}, h("th", { scope: "row" }, `${row.rank}. `, bdi(row.name)), h("td", {}, String(row.best)))),
      ),
    );
  }

  async function read() {
    const mine = ++reads;
    try {
      const next = await fetchAlwaysBlue();
      if (mine !== reads || stopped) return;
      board = next;
      failed = false;
      paint();
      changed();
    } catch (error) {
      failed = true;
      paint();
      console.warn("Always Blue: the board was not read", error);
    }
  }

  return {
    element,
    sync() {
      const wanted = store.can("snapshot.always_blue");
      element.hidden = !wanted;
      const key = `${wanted}|${store.connection}`;
      if (key !== asked) {
        asked = key;
        if (wanted && store.connection === "live") void read();
      }
      paint();
    },
    record(game) {
      if (!store.can("always_blue.record")) return;
      recordAlwaysBlue(game).then(
        () => read(),
        (error) => console.warn("Always Blue: the game was not recorded", error),
      );
    },
    line(personaId) {
      const standing = board?.ranking.find((entry) => entry.persona === personaId);
      return standing === undefined ? null : standingText(standing);
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
    stop() {
      stopped = true;
    },
  };
}
