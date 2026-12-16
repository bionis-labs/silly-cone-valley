export type StampWord = "VERIFIED" | "SENT BACK" | "SHIPPED";

export type StampTone = "ok" | "danger" | "primary";

export type Stamp = { readonly word: StampWord; readonly tone: StampTone };

const stampOfLabel: Readonly<Record<string, Stamp>> = {
  "Ready to push": { word: "VERIFIED", tone: "ok" },
  Merging: { word: "VERIFIED", tone: "ok" },
  Publishing: { word: "VERIFIED", tone: "ok" },
  "Needs changes": { word: "SENT BACK", tone: "danger" },
  Pushed: { word: "SHIPPED", tone: "primary" },
  Published: { word: "SHIPPED", tone: "primary" },
};

export const stampOfWords = (words: readonly string[]): Stamp | null => {
  for (const word of words) {
    const found = Object.hasOwn(stampOfLabel, word) ? stampOfLabel[word] : undefined;
    if (found !== undefined) return found;
  }
  return null;
};

export const wordsOfLook = (look: string): string[] => (look === "" ? [] : look.split("|").map((part) => part.slice(part.indexOf(":") + 1)));

export const stampOfLook = (look: string): Stamp | null => stampOfWords(wordsOfLook(look));

export const stampAfter = (before: string, now: string): Stamp | null => {
  const next = stampOfLook(now);
  return next !== null && next.word !== stampOfLook(before)?.word ? next : null;
};
