import { readFileSync, writeFileSync } from "node:fs";

import { blue, cssToken, derive, tokenNames } from "../frontend/src/colour.ts";

const sheet = new URL("../frontend/public/style.css", import.meta.url);

export function withFallbacks(css) {
  let next = css;
  for (const theme of ["day", "night"]) {
    const tokens = derive(blue.primary, blue.accent, theme);
    for (const name of tokenNames) {
      const property = `--${theme}-${cssToken[name]}`;
      next = next.replaceAll(new RegExp(`var\\(${property}, #[0-9a-f]{6}\\)`, "g"), `var(${property}, ${tokens[name]})`);
    }
  }
  return next;
}

if (import.meta.url === new URL(process.argv[1], "file:").href) {
  const css = readFileSync(sheet, "utf8");
  const next = withFallbacks(css);
  if (process.argv.includes("--write")) writeFileSync(sheet, next);
  process.stdout.write(next === css ? "The fallbacks already match the Blue preset.\n" : "The fallbacks differ from the Blue preset; run with --write to update them.\n");
}
