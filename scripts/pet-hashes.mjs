import { createHash } from "node:crypto";
import { writeFileSync } from "node:fs";

import { PET_POSES, petModel } from "../frontend/src/floorpet.ts";
import { catColours, dogColours } from "../frontend/src/petmodel.ts";

export function petHashes() {
  const hashes = {};
  for (const [animal, colours] of [["cat", catColours], ["dog", dogColours]]) {
    for (const { id } of colours) {
      for (const pose of PET_POSES) hashes[`${animal} ${id} ${pose}`] = createHash("sha1").update(JSON.stringify(petModel(animal, id, pose))).digest("hex");
    }
  }
  return hashes;
}

if (import.meta.url === new URL(process.argv[1], "file:").href) {
  const text = `${JSON.stringify(petHashes(), null, 1)}\n`;
  if (process.argv.includes("--write")) writeFileSync(new URL("../frontend/src/testdata/pet_hashes.json", import.meta.url), text);
  else process.stdout.write(text);
}
