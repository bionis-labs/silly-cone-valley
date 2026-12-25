import type { FloorView, Need } from "./floormodel.ts";

export type NeedLine = Need & { who: string | null; personaId: string | null };
export type NeedsList = { lines: NeedLine[]; more: number; total: number };

export function needsListOf(view: FloorView): NeedsList {
  const lines: NeedLine[] = [
    ...view.desks.flatMap((desk) => desk.needs.map((need) => ({ ...need, who: desk.name, personaId: desk.personaId }))),
    ...view.you.map((need) => ({ ...need, who: null, personaId: null })),
  ];
  return { lines, more: Math.max(0, view.waiting - lines.length), total: view.waiting };
}

export const answerable = (line: NeedLine): boolean => line.personaId !== null && /^(card|ask|confirmation):/.test(line.key);

export const coneLabel = (waiting: number): string => (waiting === 0 ? "Needs you: nothing waiting" : `Needs you: ${waiting} waiting`);

export const moreLine = (more: number): string => (more === 1 ? "1 more waits in the Inbox." : `${more} more wait in the Inbox.`);

export const needsTitle = (total: number): string => (total === 0 ? "Nothing waits for you" : total === 1 ? "1 thing waits for you" : `${total} things wait for you`);
