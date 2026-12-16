import { hrefOf } from "./router.ts";

export type GoTarget = { key: string; label: string; href: string; nav: string };

export const goTargets: GoTarget[] = [
  { key: "f", nav: "floor", label: "Floor", href: hrefOf.floor },
  { key: "i", nav: "inbox", label: "Inbox", href: hrefOf.inbox },
  { key: "p", nav: "projects", label: "Projects", href: hrefOf.projects },
  { key: "g", nav: "goals", label: "Goals", href: hrefOf.goals },
  { key: "t", nav: "tasks", label: "Tasks", href: hrefOf.tasks },
  { key: "e", nav: "team", label: "Team", href: hrefOf.team },
  { key: "r", nav: "records", label: "Records", href: hrefOf.records },
  { key: "k", nav: "knowledge", label: "Knowledge", href: hrefOf.knowledge() },
  { key: "u", nav: "usage", label: "Usage", href: hrefOf.usage },
  { key: "s", nav: "settings", label: "Settings", href: hrefOf.settings },
];

export const goWindowMs = 1500;

export type GoKeyEvent = { key: string; ctrlKey: boolean; metaKey: boolean; altKey: boolean; defaultPrevented: boolean; repeat?: boolean; timeStamp: number; target: EventTarget | null };

export type GoStep = { armedAt: number | null; go: string | null; search: boolean; consume: boolean };

const typingTags = new Set(["INPUT", "TEXTAREA", "SELECT"]);

const idle: GoStep = { armedAt: null, go: null, search: false, consume: false };

export function goStep(armedAt: number | null, event: GoKeyEvent, shortcuts: boolean, modalOpen: boolean): GoStep {
  if (!shortcuts || modalOpen || event.defaultPrevented || event.repeat === true) return idle;
  if (event.ctrlKey || event.metaKey || event.altKey) return idle;
  const target = event.target as { tagName?: string; isContentEditable?: boolean } | null;
  if (target !== null && (typingTags.has(target.tagName ?? "") || target.isContentEditable === true)) return idle;
  const key = event.key.toLowerCase();
  if (armedAt !== null && event.timeStamp - armedAt <= goWindowMs) {
    const found = goTargets.find((candidate) => candidate.key === key);
    if (found !== undefined) return { armedAt: null, go: found.href, search: false, consume: true };
  }
  if (event.key === "/") return { armedAt: null, go: null, search: true, consume: true };
  return { armedAt: event.key === "g" ? event.timeStamp : null, go: null, search: false, consume: false };
}
