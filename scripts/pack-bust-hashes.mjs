import { createHash } from "node:crypto";
import { writeFileSync } from "node:fs";

import { bustCells } from "../frontend/src/bust.ts";
import { showPack } from "../frontend/src/pack.ts";

export function packBustHashes() {
  return Object.fromEntries(Object.entries(showPack.looks).map(([who, look]) => [who, createHash("sha1").update(JSON.stringify(bustCells(look))).digest("hex")]));
}

if (import.meta.url === new URL(process.argv[1], "file:").href) {
  const text = `${JSON.stringify(packBustHashes(), null, 1)}\n`;
  if (process.argv.includes("--write")) writeFileSync(new URL("../frontend/src/testdata/pack_bust_hashes.json", import.meta.url), text);
  else process.stdout.write(text);
}
