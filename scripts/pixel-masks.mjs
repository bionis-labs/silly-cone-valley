import { readFileSync, writeFileSync } from "node:fs";

import { maskSheet } from "../frontend/src/pixelmasks.ts";

const sheet = new URL("../frontend/public/pixel-masks.css", import.meta.url);

if (import.meta.url === new URL(process.argv[1], "file:").href) {
  const next = maskSheet();
  let current = "";
  try {
    current = readFileSync(sheet, "utf8");
  } catch {}
  if (process.argv.includes("--write")) writeFileSync(sheet, next);
  process.stdout.write(next === current ? "The pixel masks are current.\n" : "The pixel masks differ from the icon set; run with --write to update them.\n");
}
