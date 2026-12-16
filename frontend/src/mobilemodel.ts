import type { FloorView, StateKind } from "./floormodel.ts";
import { tilesOf } from "./minimodel.ts";
import type { Store } from "./store.ts";
import type { Look } from "./voxel.js";

export type MobileScreen = "needs" | "people" | "talk";
export type MobileRoute = { screen: MobileScreen; persona: string | null };
export type PersonRow = { id: string; name: string; look: Look; state: StateKind; word: string; line: string; needsYou: boolean; href: string };
export type TabId = "needs" | "people" | "host";
export type Tab = { id: TabId; label: string; href: string; count: number };

const needsRoute: MobileRoute = { screen: "needs", persona: null };
const peopleRoute: MobileRoute = { screen: "people", persona: null };

const decoded = (part: string): string | null => {
  try {
    return decodeURIComponent(part);
  } catch {
    return null;
  }
};

export function parseRoute(hash: string): MobileRoute {
  const [screen = "", ...rest] = hash.startsWith("#/") ? hash.slice(2).split("/") : [];
  if (screen === "people") return peopleRoute;
  if (screen !== "talk") return needsRoute;
  const persona = rest.length === 0 ? null : decoded(rest.join("/"));
  return persona === null || persona === "" ? peopleRoute : { screen: "talk", persona };
}

export function routeHref(screen: MobileScreen, persona = ""): string {
  if (screen === "talk" && persona !== "") return `#/talk/${encodeURIComponent(persona)}`;
  return screen === "needs" ? "#/needs" : "#/people";
}

export const resolveRoute = (route: MobileRoute, known: ReadonlySet<string> | null): MobileRoute => (route.screen === "talk" && known !== null && !known.has(route.persona ?? "") ? peopleRoute : route);

export const rowsOf = (view: FloorView): PersonRow[] =>
  tilesOf(view).map((tile) => ({ id: tile.id, name: tile.name, look: tile.look, state: tile.state, word: tile.word, line: tile.line, needsYou: tile.state === "needs_you", href: routeHref("talk", tile.id) }));

export const tabsOf = (hostId: string, needs: number): Tab[] => [
  { id: "needs", label: "Needs you", href: routeHref("needs"), count: needs },
  { id: "people", label: "People", href: routeHref("people"), count: 0 },
  ...(hostId === "" ? [] : [{ id: "host" as const, label: "Host", href: routeHref("talk", hostId), count: 0 }]),
];

export const currentTab = (route: MobileRoute, hostId: string): TabId => (route.screen === "talk" && hostId !== "" && route.persona === hostId ? "host" : route.screen === "needs" ? "needs" : "people");

export const tabCounts = (store: Pick<Store, "attentionCount">): { needs: number } => ({ needs: store.attentionCount });
