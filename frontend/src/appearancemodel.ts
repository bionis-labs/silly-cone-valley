import { blue, deriveWithNotes, presetOf, readout, type Hex, type Reading, type Theme, type Tokens } from "./colour.ts";

export type ThemeReading = { readonly theme: Theme; readonly name: string; readonly tokens: Tokens; readonly rows: readonly Reading[]; readonly notes: readonly string[] };

export const themeNames: Readonly<Record<Theme, string>> = { night: "Night", day: "Daylight" };

export function readingsOf(primary: Hex, accent: Hex): ThemeReading[] {
  return (["night", "day"] as const).map((theme) => {
    const { tokens, notes } = deriveWithNotes(primary, accent, theme);
    return { theme, name: themeNames[theme], tokens, rows: readout(tokens, theme), notes };
  });
}

export const ratioText = (ratio: number): string => `${(Math.floor(ratio * 10) / 10).toFixed(1)} to 1`;

const needText = (min: number): string => `${min} to 1`;

const lowerFirst = (text: string): string => text.charAt(0).toLowerCase() + text.slice(1);

export const rowText = (row: Reading): string => `${row.label}: ${ratioText(row.ratio)}, needs ${needText(row.min)}`;

export function contrastSummary(readings: readonly ThemeReading[]): string {
  const all = readings.flatMap((reading) => reading.rows.map((row) => ({ row, theme: reading.name })));
  const below = all.filter(({ row }) => row.ratio < row.min);
  if (below.length > 0) return below.map(({ row, theme }) => `${row.label} in ${theme} is ${ratioText(row.ratio)}, below the ${needText(row.min)} it needs.`).join(" ");
  const closest = all.reduce((best, next) => (next.row.ratio / next.row.min < best.row.ratio / best.row.min ? next : best));
  return `Every pair is readable in Night and Daylight. The closest is ${lowerFirst(closest.row.label)} in ${closest.theme}, at ${ratioText(closest.row.ratio)} where ${needText(closest.row.min)} is needed.`;
}

export function noteLines(readings: readonly ThemeReading[]): string[] {
  return readings.flatMap((reading) => reading.notes.map((note) => `${reading.name}: ${note}`));
}

export function colourAnnouncement(primary: Hex, accent: Hex): string {
  const preset = presetOf(primary, accent);
  return preset === null ? `Colours set to primary ${primary} and accent ${accent}.` : `Colours set to ${preset.name}.`;
}

export const isBlue = (primary: Hex, accent: Hex): boolean => primary === blue.primary && accent === blue.accent;
