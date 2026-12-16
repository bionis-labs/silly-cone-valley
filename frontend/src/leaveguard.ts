export type LeaveGuard = (to: string) => boolean;

let active: LeaveGuard | null = null;

export function holdAt(settled: string, next: string, restore: (hash: string) => void): boolean {
  if (mayLeave(next)) return false;
  restore(settled);
  return true;
}

export const mayLeave = (to: string): boolean => active === null || active(to);

function ownLink(event: MouseEvent): string | null {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return null;
  const link = (event.target as Element | null)?.closest?.("a[href]");
  const href = link?.getAttribute("href") ?? "";
  return link?.getAttribute("target") !== "_blank" && href.startsWith("#/") ? href : null;
}

export function guardLeaving(guard: LeaveGuard): () => void {
  active = guard;
  const onClick = (event: MouseEvent) => {
    const to = ownLink(event);
    if (to !== null && !guard(to)) event.preventDefault();
  };
  document.addEventListener("click", onClick, true);
  return () => {
    if (active === guard) active = null;
    document.removeEventListener("click", onClick, true);
  };
}
