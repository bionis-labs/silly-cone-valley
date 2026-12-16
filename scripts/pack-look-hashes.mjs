import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";

import { showPack } from "../frontend/src/pack.ts";
import { charVox } from "../frontend/src/voxel.js";

const declarations = readFileSync(new URL("../frontend/src/voxel.d.ts", import.meta.url), "utf8");
export const poses = [...declarations.match(/export type Pose = ([^;]*);/)[1].matchAll(/"(\w+)"/g)].map((match) => match[1]);

export function packLookHashes() {
  const looks = { ...showPack.looks, you: showPack.youLook, fallback: showPack.fallbackLook };
  const hashes = {};
  for (const [who, look] of Object.entries(looks)) {
    for (const pose of poses) {
      for (const frame of [0, 1]) hashes[`${who} ${pose} ${frame}`] = createHash("sha1").update(JSON.stringify(charVox(look, pose, frame))).digest("hex");
    }
  }
  return hashes;
}

if (import.meta.url === new URL(process.argv[1], "file:").href) {
  const text = `${JSON.stringify(packLookHashes(), null, 1)}\n`;
  if (process.argv.includes("--write")) writeFileSync(new URL("../frontend/src/testdata/pack_look_hashes.json", import.meta.url), text);
  else process.stdout.write(text);
}
