import { groupByPersona, groupLabel, orderAsks, type Ask } from "../askmodel.ts";
import { personaBust } from "../bust.ts";
import { bdi, h, keepFocus } from "../dom.ts";
import type { Store } from "../store.ts";
import { createAskDialog, type AskDialog, type HeadingLevel } from "./askdialog.ts";

export type AskListOptions = {
  level: HeadingLevel;
  group: boolean;
  escape?: () => void;
  away?: () => HTMLElement | null;
};

export type AskListView = {
  element: HTMLElement;
  render: (asks: readonly Ask[]) => number;
  open: (askId: string) => boolean;
  stop: () => void;
};

const groupTag = (level: HeadingLevel) => (["h1", "h1", "h2", "h3"] as const)[level - 1];

export function createAskList(store: Store, options: AskListOptions): AskListView {
  const element = h("div", { class: "ask-list" });
  const dialogs = new Map<string, AskDialog>();
  const kept = new Set<string>();
  let order: string[] = [];
  let shown = "";

  function focusAfter(askId: string) {
    const at = order.indexOf(askId);
    const next = [...order.slice(at + 1), ...order.slice(0, at)].map((id) => dialogs.get(id)).find((dialog) => dialog?.ask().state === "open");
    (next?.heading ?? dialogs.get(askId)?.heading ?? options.away?.())?.focus({ preventScroll: false });
  }

  function dialogOf(ask: Ask): AskDialog {
    const known = dialogs.get(ask.id);
    if (known !== undefined) {
      known.update(ask);
      return known;
    }
    const made = createAskDialog(store, ask, { level: options.level, escape: options.escape, sent: () => focusAfter(ask.id) });
    dialogs.set(ask.id, made);
    return made;
  }

  function groupNode(personaId: string, asks: Ask[], open: number): HTMLElement {
    return h(
      "section",
      { class: "ask-group", "data-persona": personaId },
      h(groupTag(options.level), { class: "ask-group-head" }, personaBust(store.bustOf(personaId), "sm", "waiting"), h("span", { "data-persona-id": personaId }, bdi(groupLabel(store.nameOf(personaId), open)))),
      ...asks.map((ask) => dialogOf(ask).element),
    );
  }

  function render(asks: readonly Ask[]): number {
    for (const ask of asks) kept.add(ask.id);
    const fresh = new Map(asks.map((ask) => [ask.id, ask]));
    const listed: Ask[] = [];
    for (const id of kept) {
      const ask = fresh.get(id) ?? store.askById(id) ?? dialogs.get(id)?.ask();
      if (ask !== undefined) listed.push(ask);
    }
    const ordered = orderAsks([...asks, ...listed.filter((ask) => !fresh.has(ask.id))]);
    const groups = options.group ? groupByPersona(ordered) : [{ personaId: "", asks: ordered }];
    order = groups.flatMap((group) => group.asks.map((ask) => ask.id));
    const signature = JSON.stringify(groups.map((group) => [group.personaId, group.asks.map((ask) => ask.id), group.asks.filter((ask) => fresh.has(ask.id)).length, store.nameOf(group.personaId)]));
    if (signature !== shown) {
      shown = signature;
      keepFocus(element, () =>
        element.replaceChildren(
          ...(options.group
            ? groups.map((group) => groupNode(group.personaId, group.asks, group.asks.filter((ask) => fresh.has(ask.id)).length))
            : ordered.map((ask) => dialogOf(ask).element)),
        ),
      );
    } else for (const ask of ordered) dialogOf(ask);
    element.hidden = ordered.length === 0;
    return asks.length;
  }

  return {
    element,
    render,
    open(askId) {
      const dialog = dialogs.get(askId);
      if (dialog === undefined) return false;
      dialog.element.scrollIntoView?.({ block: "nearest" });
      dialog.heading.focus({ preventScroll: true });
      return true;
    },
    stop() {
      for (const dialog of dialogs.values()) dialog.stop();
      dialogs.clear();
    },
  };
}
