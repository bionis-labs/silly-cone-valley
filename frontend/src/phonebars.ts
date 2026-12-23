import { nightOn, type PrefStore } from "./prefs.ts";

export type BarsWindow = { scvBars?: { light: (on: boolean) => void } };

export function startPhoneBars(target: BarsWindow, prefs: PrefStore, systemDark: Pick<MediaQueryList, "matches" | "addEventListener">, page: Pick<Document, "querySelector" | "addEventListener"> = document) {
  const bars = target.scvBars;
  if (bars === undefined) return;
  const tell = () => bars.light(page.querySelector(".lightbox[open]") === null && !nightOn(prefs.get().theme, systemDark.matches));
  tell();
  prefs.subscribe(tell);
  systemDark.addEventListener("change", tell);
  page.addEventListener("toggle", tell, true);
}
