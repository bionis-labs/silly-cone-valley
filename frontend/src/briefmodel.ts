export type DigestSection = { title: string; items: string[] };
export type StandupDigest = { lede: string | null; sections: DigestSection[] };

const SHOWN_PER_SECTION = 3;
const LINE_LIMIT = 110;
const NOTHING = "Nothing.";

export function greetingAt(hour: number): string {
  if (hour < 5) return "Up late";
  if (hour < 12) return "Good morning";
  if (hour < 18) return "Good afternoon";
  return "Good evening";
}

export const dayLabel = (ms: number): string => new Date(ms).toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" });

const plain = (text: string): string => text.replace(/\[\[(?:[^\]|]*\|)?([^\]]+)\]\]/g, "$1").replace(/\s+/g, " ").trim();

export function shortLine(text: string): string {
  const line = plain(text);
  return line.length <= LINE_LIMIT ? line : `${line.slice(0, LINE_LIMIT - 1).trimEnd()}…`;
}

export function digestOf(body: string): StandupDigest {
  const lede: string[] = [];
  const sections: DigestSection[] = [];
  for (const raw of body.split("\n")) {
    const heading = /^##\s+(.+?)\s*$/.exec(raw);
    if (heading !== null) {
      sections.push({ title: heading[1]!, items: [] });
      continue;
    }
    const current = sections.at(-1);
    if (current === undefined) {
      const quoted = /^>\s?(.*)$/.exec(raw);
      if (quoted !== null && quoted[1]!.trim() !== "") lede.push(quoted[1]!.trim());
      continue;
    }
    const bullet = /^-\s+(.+)$/.exec(raw);
    if (bullet !== null && bullet[1]!.trim() !== NOTHING) current.items.push(bullet[1]!);
  }
  return { lede: lede.length === 0 ? null : plain(lede.join(" ")), sections };
}

export type DigestRow = { title: string; count: number; lines: string[]; more: number };

export function digestRows(digest: StandupDigest, titles: readonly string[]): DigestRow[] {
  return titles.flatMap((title) => {
    const section = digest.sections.find((candidate) => candidate.title === title);
    if (section === undefined) return [];
    return [{ title, count: section.items.length, lines: section.items.slice(0, SHOWN_PER_SECTION).map(shortLine), more: Math.max(0, section.items.length - SHOWN_PER_SECTION) }];
  });
}

export const BRIEF_SECTIONS = ["Shipped", "Decided", "In progress", "At risk"] as const;

export const needsLine = (count: number): string => (count === 0 ? "Nothing needs you." : count === 1 ? "1 item needs you." : `${count} items need you.`);

export const moreText = (count: number): string => `${count} more in the standup`;
