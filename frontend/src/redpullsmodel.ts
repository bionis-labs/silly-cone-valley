import type { RedPullWire } from "./api.ts";

export type RedCard = { address: string; title: string; ref: string; chip: string; tone: "interrupted" | "danger" };

export const redCardsOf = (red: readonly RedPullWire[]): RedCard[] =>
  red.map(({ address, repo, number, title, tries, reason }) => ({
    address,
    title,
    ref: `${repo}#${number}`,
    ...(reason === "tries_spent" ? { chip: `${tries} fixes failed`, tone: "danger" as const } : { chip: "Checks failing", tone: "interrupted" as const }),
  }));

export const redFixedText = (ref: string): string => `Fix started for ${ref}.`;
