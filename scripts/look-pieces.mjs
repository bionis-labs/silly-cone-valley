import { writeFileSync } from "node:fs";
import { LOOK } from "../frontend/src/voxel.js";

const maxAccessories = 8;

export const piecesText = () =>
  [
    ...LOOK.styles.map(([id]) => `style ${id}`),
    ...LOOK.outfits.map(([id]) => `outfit ${id}`),
    ...LOOK.patterns.map(([id]) => `pattern ${id}`),
    ...LOOK.bottoms.map(([id]) => `bottom ${id}`),
    ...LOOK.splits.map(([id]) => `split ${id}`),
    ...[...LOOK.glasses, ...LOOK.faces, ...LOOK.extras, ...LOOK.fun].map(([id]) => `accessory ${id}`),
    `max_accessories ${maxAccessories}`,
    "",
  ].join("\n");

if (import.meta.url === new URL(process.argv[1], "file:").href) {
  const target = new URL("../domain/testdata/look_pieces.txt", import.meta.url);
  if (process.argv.includes("--write")) writeFileSync(target, piecesText());
  else process.stdout.write(piecesText());
}
