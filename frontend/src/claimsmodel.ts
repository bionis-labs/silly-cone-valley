import type { Claim, Task } from "./api.ts";
import { countText } from "./goalmodel.ts";

export type ClaimPatterns = { first: string; second: string };

export type ClaimPair = { first: Task; second: Task; patterns: ClaimPatterns[]; more: number };

export type ClaimGroup = { mark: number; tasks: Task[]; pairs: ClaimPair[] };

export type Claims = { groups: ClaimGroup[]; markOf: ReadonlyMap<string, number>; overlaps: number; unscoped: number; tooMany: boolean };

export const pairsShownPerGroup = 50;

export const namesShownInATitle = 3;

const finished = new Set<Task["state"]>(["done", "cancelled"]);

function rootOf(parents: Map<string, string>, id: string): string {
  let root = id;
  while (parents.get(root) !== root) root = parents.get(root) ?? root;
  return root;
}

export function claimsOf(claims: readonly Claim[], tasks: readonly Task[], tooMany = false): Claims {
  const byId = new Map(tasks.map((task) => [task.id, task]));
  const known = claims.filter((claim) => byId.has(claim.first) && byId.has(claim.second));
  const parents = new Map<string, string>();
  for (const claim of known) for (const id of [claim.first, claim.second]) parents.set(id, id);
  for (const claim of known) parents.set(rootOf(parents, claim.first), rootOf(parents, claim.second));
  const groups: ClaimGroup[] = [];
  const marks = new Map<string, number>();
  const markOf = new Map<string, number>();
  for (const claim of known) {
    const root = rootOf(parents, claim.first);
    let mark = marks.get(root);
    if (mark === undefined) {
      mark = groups.length + 1;
      marks.set(root, mark);
      groups.push({ mark, tasks: [], pairs: [] });
    }
    const group = groups[mark - 1];
    for (const id of [claim.first, claim.second]) {
      const task = byId.get(id);
      if (task !== undefined && !markOf.has(id)) {
        markOf.set(id, mark);
        group.tasks.push(task);
      }
    }
    group.pairs.push({ first: byId.get(claim.first) as Task, second: byId.get(claim.second) as Task, patterns: claim.patterns.map((pair) => ({ first: pair.first, second: pair.second })), more: claim.more ?? 0 });
  }
  return { groups, markOf, overlaps: known.length, tooMany, unscoped: tasks.filter((task) => !finished.has(task.state) && task.kind !== "research" && task.scope.length === 0).length };
}

export const markLabel = (mark: number): string => `Overlap ${mark}`;

export const tooManyText = "Too many scopes to compare. Use fewer or narrower file patterns, or finish some tasks.";

export function claimsSummary(claims: Claims): string {
  if (claims.tooMany) return tooManyText;
  if (claims.overlaps === 0) return "No overlapping claims.";
  const tasks = claims.groups.reduce((sum, group) => sum + group.tasks.length, 0);
  return `${countText(claims.overlaps, "overlap", "overlaps")} between ${countText(tasks, "task", "tasks")}.`;
}

export function claimsEmpty(claims: Claims): string {
  const unchecked = claims.unscoped === 0 ? "" : ` ${countText(claims.unscoped, "open task has", "open tasks have")} no file patterns, so ${claims.unscoped === 1 ? "it is" : "they are"} not checked.`;
  return `No two open tasks claim the same files.${unchecked}`;
}

export const patternsText = (pair: ClaimPatterns): string => (pair.first === pair.second ? pair.first : `${pair.first} and ${pair.second}`);

export const claimsToggleLabelOf = (overlaps: number, tooMany: boolean): string => `Show claims (${tooMany ? "too many scopes to compare" : countText(overlaps, "overlap", "overlaps")})`;

export const claimsToggleLabel = (claims: Claims): string => claimsToggleLabelOf(claims.overlaps, claims.tooMany);

export const morePatternsText = (more: number): string => (more > 0 ? ` and ${countText(more, "more pattern", "more patterns")}` : "");

export function partnersOf(group: ClaimGroup, id: string): string[] {
  return group.pairs.flatMap((pair) => (pair.first.id === id ? [pair.second.title] : pair.second.id === id ? [pair.first.title] : []));
}

export function partnersText(names: readonly string[]): string {
  const shown = names.slice(0, namesShownInATitle);
  const more = names.length - shown.length;
  if (more > 0) return `${shown.join(", ")} and ${more} more`;
  return shown.length < 2 ? shown.join("") : `${shown.slice(0, -1).join(", ")} and ${shown[shown.length - 1]}`;
}
