import assert from "node:assert/strict";
import { test } from "node:test";

import { FIXTURE_SIZES, fixtureLook, fixtureModels, type FixtureLook, type StillFixtureId } from "./floorfixtures.ts";
import { showPack, type FixtureId, type Theme } from "./pack.ts";

const ids = Object.keys(FIXTURE_SIZES) as FixtureId[];
const still = ids.filter((id): id is StillFixtureId => id !== "stack");
const looks: FixtureLook[] = ["lit", "dim"];
const themes: Theme[] = ["night", "day"];

test("the cone is lit while something waits and dim otherwise, in either theme", () => {
  for (const theme of themes) {
    assert.equal(fixtureLook("cone", theme, 0), "dim", theme);
    assert.equal(fixtureLook("cone", theme, 1), "lit", theme);
    assert.equal(fixtureLook("cone", theme, 25), "lit", theme);
  }
});

test("the lamp is lit at night and dim by day, whatever waits", () => {
  for (const waiting of [0, 3]) {
    assert.equal(fixtureLook("lamp", "night", waiting), "lit");
    assert.equal(fixtureLook("lamp", "day", waiting), "dim");
  }
});

test("the console is always lit", () => {
  for (const theme of themes) for (const waiting of [0, 1, 9]) assert.equal(fixtureLook("console", theme, waiting), "lit");
});

test("every fixture the pack places has a size and a model in both looks", () => {
  assert.deepEqual([...ids].sort(), showPack.art.fixtures.map((spec) => spec.id).sort());
  const models = fixtureModels();
  for (const id of still) for (const look of looks) assert.ok(models[id][look], `${id} ${look}`);
});

test("each model is exactly as large as its size table says, and its voxel grid has that shape", () => {
  const models = fixtureModels();
  for (const id of still)
    for (const look of looks) {
      const model = models[id][look];
      const [wd, dd, hd] = FIXTURE_SIZES[id];
      assert.deepEqual([model.wd, model.dd, model.hd], [wd, dd, hd], `${id} ${look}`);
      assert.equal(model.vox.length, hd);
      assert.ok(model.vox.every((layer) => layer.length === dd && layer.every((row) => row.length === wd)), `${id} ${look} grid`);
    }
});

test("every model has voxels and the lit and dim looks of a fixture differ", () => {
  const models = fixtureModels();
  const filled = (id: StillFixtureId, look: FixtureLook) => models[id][look].vox.flat(2).filter((voxel) => voxel !== null && voxel !== undefined);
  for (const id of still) {
    assert.ok(filled(id, "lit").length > 0, id);
    assert.ok(filled(id, "dim").length > 0, id);
    assert.notDeepEqual(models[id].lit.vox, models[id].dim.vox, `${id} lit and dim differ`);
  }
});

test("a fixture sits inside its room at its spec's place", () => {
  for (const spec of showPack.art.fixtures) {
    const room = showPack.rooms.find((candidate) => candidate.id === spec.room)!;
    assert.ok(spec.at[0] >= room.rect.x && spec.at[0] <= room.rect.x + room.rect.w && spec.at[1] >= room.rect.y && spec.at[1] <= room.rect.y + room.rect.h, `${spec.id} in ${spec.room}`);
  }
});
