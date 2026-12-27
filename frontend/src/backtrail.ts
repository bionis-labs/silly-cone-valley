import { parseRoute, routeHref, type MobileScreen } from "./mobilemodel.ts";

export type Move = "go" | "tab" | "up";

const home = routeHref("inbox");
const forms: ReadonlySet<MobileScreen> = new Set(["goalnew", "tasknew", "roomnew", "personnew", "projectnew", "entrynew", "skillnew", "taskedit", "recordedit", "entryedit", "incoming"]);

const isForm = (hash: string): boolean => forms.has(parseRoute(hash).screen);

function placeOf(hash: string): string {
  const { screen, persona, item } = parseRoute(hash);
  return [screen, persona ?? "", screen === "talk" || screen === "knowledge" ? "" : (item ?? "")].join("/");
}

export function trailAfter(trail: readonly string[], hash: string, move: Move): readonly string[] {
  const place = placeOf(hash);
  if (place === placeOf(home)) return [home];
  if (move === "tab") return [home, hash];
  const at = trail.findIndex((kept) => placeOf(kept) === place);
  if (at >= 0) return [...trail.slice(0, at), hash];
  const settled = isForm(hash) ? trail : trail.slice(0, trail.findLastIndex((kept) => !isForm(kept)) + 1);
  const dropsTop = move === "up" && settled.length === trail.length;
  return [home, ...settled.slice(1, dropsTop ? -1 : undefined), hash];
}

export const trailFrom = (hash: string): readonly string[] => trailAfter([home], hash, "go");
