import { createHash } from "node:crypto";
import { writeFileSync } from "node:fs";

import { showPack } from "../frontend/src/pack.ts";
import { OWNER_POSES, ownerVox } from "../frontend/src/voxelowner.ts";

export function ownerPoseHashes() {
  const looks = { ...showPack.looks, you: showPack.youLook, fallback: showPack.fallbackLook };
  const hashes = {};
  for (const [who, look] of Object.entries(looks)) {
    for (const pose of OWNER_POSES) hashes[`${who} ${pose}`] = createHash("sha1").update(JSON.stringify(ownerVox(look, pose))).digest("hex");
  }
  return hashes;
}

if (import.meta.url === new URL(process.argv[1], "file:").href) {
  const text = `${JSON.stringify(ownerPoseHashes(), null, 1)}\n`;
  if (process.argv.includes("--write")) writeFileSync(new URL("../frontend/src/testdata/owner_pose_hashes.json", import.meta.url), text);
  else process.stdout.write(text);
}
