export const RECENT_SHOWN = 12;

export type Capped<T> = { shown: T[]; hidden: number };

export function capped<T>(items: readonly T[], expanded: boolean, limit: number = RECENT_SHOWN): Capped<T> {
  if (expanded || items.length <= limit) return { shown: [...items], hidden: 0 };
  return { shown: items.slice(0, limit), hidden: items.length - limit };
}

export const moreLabel = (hidden: number, expanded: boolean): string => (expanded ? "Show fewer" : `Show ${hidden} more`);

export const overLimit = (count: number, limit: number = RECENT_SHOWN): boolean => count > limit;

export function newestFirst<T extends { state_since: string }>(items: readonly T[]): T[] {
  return [...items].sort((a, b) => Date.parse(b.state_since) - Date.parse(a.state_since) || 0);
}
