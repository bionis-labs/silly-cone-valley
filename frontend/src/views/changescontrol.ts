import type { RecordRevision } from "../api.ts";
import { changesKey, changesLoadedText, opened, stillThere, withDiff, withFailure, withMode, type ChangesState } from "../changesmodel.ts";
import { announce } from "../dom.ts";
import type { DiffMode, DiffText } from "../redlinemodel.ts";
import { Latest } from "../snapshot.ts";
import { changesButtonId, changesPanelId } from "./changes.ts";

export type ChangesView = {
  state: ChangesState | null;
  diff: DiffText | null;
  toggle(commit: string): void;
  close(): void;
  retry(): void;
  choose(mode: DiffMode): void;
};

export type ChangesInput = {
  host: HTMLElement;
  history(): RecordRevision[];
  fetch(commit: string): Promise<DiffText | null>;
  render(): void;
  closed(): boolean;
};

export type ChangesControl = { view(): ChangesView; reconcile(history: RecordRevision[]): void; key(): string };

export function changesControl(input: ChangesInput): ChangesControl {
  let changes: ChangesState | null = null;
  const diffs = new Map<string, DiffText>();
  const loads = new Latest();
  const shownDiff = () => (changes === null ? null : (diffs.get(changes.commit) ?? null));
  const button = (commit: string) => input.host.querySelector<HTMLElement>(`#${changesButtonId(input.history().findIndex((rev) => rev.commit === commit))}`);

  async function load(commit: string) {
    const ticket = loads.begin();
    try {
      const diff = await input.fetch(commit);
      if (input.closed() || !loads.isCurrent(ticket) || changes?.commit !== commit || diff === null) return;
      diffs.set(commit, diff);
      changes = withDiff(changes);
      input.render();
      announce(changesLoadedText);
    } catch (error) {
      if (input.closed() || !loads.isCurrent(ticket) || changes?.commit !== commit) return;
      changes = withFailure(changes, error);
      input.render();
    }
  }

  function close() {
    if (changes === null) return;
    const commit = changes.commit;
    changes = null;
    loads.begin();
    input.render();
    button(commit)?.focus({ preventScroll: true });
  }

  return {
    view: () => ({
      state: changes,
      diff: shownDiff(),
      toggle(commit) {
        if (changes?.commit === commit) {
          close();
          return;
        }
        changes = diffs.has(commit) ? withDiff(opened(commit)) : opened(commit);
        if (changes.phase === "loading") void load(commit);
        input.render();
        button(commit)?.focus({ preventScroll: true });
      },
      close,
      retry() {
        if (changes === null) return;
        const commit = changes.commit;
        changes = opened(commit);
        input.render();
        void load(commit);
        input.host.querySelector<HTMLElement>(`#${changesPanelId}`)?.focus({ preventScroll: true });
      },
      choose(mode) {
        if (changes === null) return;
        changes = withMode(changes, mode);
        input.render();
        announce(mode === "redline" ? "Showing the redline." : "Showing the plain diff.");
        input.host.querySelector<HTMLElement>(`#diff-mode-${mode}`)?.focus({ preventScroll: true });
      },
    }),
    reconcile(history) {
      if (changes !== null && stillThere(changes, history) === null) {
        changes = null;
        loads.begin();
      }
    },
    key: () => changesKey(changes, shownDiff()),
  };
}
