export function freshOf<T>(known: ReadonlySet<string> | null, items: T[], keyOf: (item: T) => string): { fresh: T[]; known: Set<string> } {
  return { fresh: known === null ? [] : items.filter((item) => !known.has(keyOf(item))), known: new Set(items.map(keyOf)) };
}
