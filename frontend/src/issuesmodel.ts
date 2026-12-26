import type { IssueWire } from "./api.ts";

export const maxGoalBrief = 50000;
const LABELS_SHOWN = 5;

export function briefOfIssue(title: string, body: string): string {
  const characters = [...[title, body].filter((part) => part !== "").join("\n\n")];
  if (characters.length <= maxGoalBrief) return characters.join("");
  const enough = Math.ceil((maxGoalBrief * 3) / 4);
  const lineEnd = characters.lastIndexOf("\n", maxGoalBrief);
  const wordEnd = characters.findLastIndex((character, at) => at <= maxGoalBrief && /\s/.test(character));
  const end = [lineEnd, wordEnd].find((at) => at >= enough) ?? maxGoalBrief;
  return characters.slice(0, end).join("").trimEnd();
}

export function matchingIssues(issues: readonly IssueWire[], query: string): IssueWire[] {
  const words = query.toLowerCase().split(/\s+/).filter((word) => word !== "");
  return issues.filter((issue) => {
    const text = [`#${issue.number}`, issue.title, issue.repo, ...issue.labels].join("\n").toLowerCase();
    return words.every((word) => text.includes(word));
  });
}

export const labelsShown = (labels: readonly string[]): { shown: string[]; more: number } => ({ shown: labels.slice(0, LABELS_SHOWN), more: Math.max(0, labels.length - LABELS_SHOWN) });

export const replacesTyped = (brief: string, filled: string | null): boolean => brief.trim() !== "" && brief !== filled;

export const issueRefText = ({ repo, number }: { repo: string; number: number }): string => `${repo}#${number}`;

export function updatedWords(since: string, now: number): string {
  const seconds = (Date.parse(since) - now) / 1000;
  if (Number.isNaN(seconds)) return "";
  const [size, unit] = Math.abs(seconds) >= 86_400 ? ([86_400, "day"] as const) : Math.abs(seconds) >= 3600 ? ([3600, "hour"] as const) : ([60, "minute"] as const);
  return new Intl.RelativeTimeFormat(undefined, { numeric: "auto", style: "short" }).format(Math.trunc(seconds / size), unit);
}
