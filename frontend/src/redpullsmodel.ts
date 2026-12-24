import type { RedPullWire } from "./api.ts";

export type RedCard = { address: string; title: string; ref: string; chip: string; tone: "interrupted" | "warning" | "danger" };

const reasonChip = ({ reason, tries }: RedPullWire): Pick<RedCard, "chip" | "tone"> => {
  if (reason === "tries_spent") return { chip: `${tries} fixes failed`, tone: "danger" };
  if (reason === "not_finished") return { chip: "Checks not finished", tone: "warning" };
  return { chip: "Checks failing", tone: "interrupted" };
};

export const redCardsOf = (red: readonly RedPullWire[]): RedCard[] => red.map((pull) => ({ address: pull.address, title: pull.title, ref: `${pull.repo}#${pull.number}`, ...reasonChip(pull) }));

export const redFixedText = (ref: string): string => `Fix started for ${ref}.`;
