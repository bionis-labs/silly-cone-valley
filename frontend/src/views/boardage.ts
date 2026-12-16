import { ageTick, ageWords, type AgeClock } from "../age.ts";
import { h } from "../dom.ts";

export function createAges(clock: AgeClock) {
  const live = new Map<HTMLElement, { since: string; words: string }>();

  function tick() {
    for (const [node, entry] of live) {
      const words = ageWords(entry.since, clock.now());
      if (words === null || words === entry.words) continue;
      node.textContent = words;
      entry.words = words;
    }
  }

  return {
    node(since: string): HTMLElement | null {
      const words = ageWords(since, clock.now());
      if (words === null) return null;
      const node = h("span", { class: "row-meta card-age" }, words);
      live.set(node, { since, words });
      return node;
    },
    forget: () => live.clear(),
    tick,
    start: () => clock.every(tick, ageTick),
  };
}
