import { groupByPersona, groupLabel, orderAsks, type Ask } from "../askmodel.ts";
import { personaBust } from "../bust.ts";
import { bdi, h, keepFocus } from "../dom.ts";
import { needKeyOf } from "../notifymodel.ts";
import type { Store } from "../store.ts";
import { createAskDialog, type AskDialog, type HeadingLevel } from "./askdialog.ts";
import { fold, type Fold } from "./fold.ts";
import { askLabel } from "../askmodel.ts";
import { snoozeRow } from "./snooze.ts";

export type AskListOptions = {
  level: HeadingLevel;
  group: boolean;
  escape?: () => void;
  away?: () => HTMLElement | null;
  snoozing?: boolean;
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
  const folds = new Map<string, Fold>();
  const kept = new Set<string>();
  const footers = new Map<string, HTMLElement>();
  let waiting = new Set<string>();
  let order: string[] = [];
  let shown = "";

  function nextOpenAfter(askId: string): AskDialog | undefined {
    const at = order.indexOf(askId);
    return [...order.slice(at + 1), ...order.slice(0, at)].map((id) => dialogs.get(id)).find((dialog) => dialog?.ask().state === "open");
  }

  function focusAfter(askId: string) {
    (nextOpenAfter(askId)?.heading ?? dialogs.get(askId)?.heading ?? options.away?.())?.focus({ preventScroll: false });
  }

  function focusAfterSnooze(askId: string) {
    (nextOpenAfter(askId)?.heading ?? options.away?.())?.focus({ preventScroll: false });
  }

  const labelOfAsk = (ask: Ask) => askLabel(ask, store.nameOf(ask.personaId), store.taskById(ask.taskId)?.title ?? "");

  function dialogOf(ask: Ask): AskDialog {
    const known = dialogs.get(ask.id);
    if (known !== undefined) {
      known.update(ask);
      return known;
    }
    const made = createAskDialog(store, ask, { level: options.level, escape: options.escape, sent: () => focusAfter(ask.id) });
    dialogs.set(ask.id, made);
    const footer = options.snoozing ? snoozeRow(needKeyOf.ask(ask.id), { now: () => store.now(), snoozed: () => focusAfterSnooze(ask.id), place: "ask", about: () => labelOfAsk(dialogs.get(ask.id)?.ask() ?? ask) }) : null;
    if (footer !== null) footers.set(ask.id, footer);
    folds.set(ask.id, fold(ask.id, made.element, () => made.heading.textContent ?? "", "div", footer));
    return made;
  }

  function nodeOf(ask: Ask): HTMLElement {
    dialogOf(ask);
    const folded = folds.get(ask.id)!;
    folded.sync();
    const footer = footers.get(ask.id);
    if (footer !== undefined) {
      footer.hidden = !waiting.has(ask.id);
    }
    return folded.node;
  }

  function groupNode(personaId: string, asks: Ask[], open: number): HTMLElement {
    return h(
      "section",
      { class: "ask-group", "data-persona": personaId },
      h(groupTag(options.level), { class: "ask-group-head" }, personaBust(store.bustOf(personaId), "sm", "waiting"), h("span", { "data-persona-id": personaId }, bdi(groupLabel(store.nameOf(personaId), open)))),
      ...asks.map(nodeOf),
    );
  }

  function render(asks: readonly Ask[]): number {
    for (const ask of asks) kept.add(ask.id);
    for (const id of kept) if (store.isSnoozed(needKeyOf.ask(id))) kept.delete(id);
    waiting = new Set(asks.map((ask) => ask.id));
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
            : ordered.map(nodeOf)),
        ),
      );
    } else for (const ask of ordered) nodeOf(ask);
    element.hidden = ordered.length === 0;
    return asks.length;
  }

  return {
    element,
    render,
    open(askId) {
      const dialog = dialogs.get(askId);
      if (dialog === undefined) return false;
      folds.get(askId)?.open();
      dialog.element.scrollIntoView?.({ block: "nearest" });
      dialog.heading.focus({ preventScroll: true });
      return true;
    },
    stop() {
      for (const dialog of dialogs.values()) dialog.stop();
      dialogs.clear();
      folds.clear();
      footers.clear();
    },
  };
}
