export type FocusTarget = { id: string; href: string | null; text: string };

export function focusKeys(targets: FocusTarget[]): string[] {
  const seen = new Map<string, number>();
  return targets.map((target) => {
    if (target.id !== "") return `#${target.id}`;
    if (target.href === null) return "";
    const base = `a ${target.href} ${target.text.trim()}`;
    const occurrence = seen.get(base) ?? 0;
    seen.set(base, occurrence + 1);
    return `${base} ${occurrence}`;
  });
}
