import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { petHashes } from "../../scripts/pet-hashes.mjs";
import { createDrawer } from "./floordraw.ts";
import { floorOf, type FloorView } from "./floormodel.ts";
import { plateSpot, overlaps, type Rect } from "./floornameplate.ts";
import { officeOf } from "./flooroffice.ts";
import { CAT_ROLES, DOG_ROLES, PET_POSES, petModel, sizeOf, type PetDraw } from "./floorpet.ts";
import { deskPlace, groundOf } from "./floorpetlife.ts";
import { pathFinder } from "./floorpath.ts";
import { walkOf } from "./floorwalk.ts";
import { boxOf, fitCamera, layoutOf, petFoot, petHeight, planOf, sceneOf, withPet, type Foot } from "./floorscene.ts";
import { deskSpots, showPack } from "./pack.ts";
import { catColours, dogColours } from "./petmodel.ts";
import { inputOf, team } from "./testing/floorkit.ts";
import { asContext, recordingCanvas, recordingFactory } from "./testing/recording.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const owner = { activeElement: null };
const plan = planOf(showPack);
const pinned: Record<string, string> = JSON.parse(readFileSync(new URL("./testdata/pet_hashes.json", import.meta.url), "utf8"));
const office = officeOf(showPack);
const ground = groundOf(showPack, walkOf(office), pathFinder(office));
const seats = deskSpots(showPack);

const draw = (overrides: Partial<PetDraw> = {}): PetDraw => ({ animal: "cat", colour: "orange", pos: [8, 8], z: 0, facing: 0, pose: "stand", petted: false, ...overrides });

test("every cat and dog colour draws voxel for voxel as pinned, in every pose", () => {
  const now: Record<string, string> = petHashes();
  assert.equal(Object.keys(pinned).length, (catColours.length + dogColours.length) * PET_POSES.length);
  const changed = Object.keys({ ...pinned, ...now }).filter((key) => pinned[key] !== now[key]);
  assert.deepEqual(changed, [], "A pet model changed. If that is deliberate, run `node scripts/pet-hashes.mjs --write` and say why in the build log.");
});

test("every pet model has voxels in the owner's colours and the size its pose says, and a colour is its own look", () => {
  const seen = new Set<string>();
  for (const [animal, colours] of [["cat", catColours], ["dog", dogColours]] as const) {
    for (const { id } of colours) {
      for (const pose of PET_POSES) {
        const model = petModel(animal, id, pose);
        const size = sizeOf(animal, pose);
        const filled = model.vox.flat(2).filter((cell) => cell !== null).length;
        assert.ok(filled > 20, `${animal} ${id} ${pose}`);
        assert.ok(model.hd <= size.h + 2 && model.wd <= Math.max(size.w, size.d) + 2 && model.dd <= Math.max(size.w, size.d) + 2, `${animal} ${id} ${pose} stays in its box`);
      }
      seen.add(createHash("sha1").update(JSON.stringify(petModel(animal, id, "stand"))).digest("hex"));
    }
  }
  assert.equal(seen.size, catColours.length + dogColours.length);
  assert.ok(Object.keys(CAT_ROLES).length === catColours.length && Object.keys(DOG_ROLES).length === dogColours.length);
});

test("the drawer keeps one model per animal, colour, pose and quarter turn, and a quarter turn is a different model", () => {
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const front = drawer.pet("cat", "grey", "sit");
  assert.equal(drawer.pet("cat", "grey", "sit"), front);
  const turned = [1, 2, 3].map((turns) => drawer.pet("cat", "grey", "sit", turns));
  assert.equal(new Set([front, ...turned]).size, 4);
  assert.equal(drawer.pet("cat", "grey", "sit", 4), front);
  assert.notEqual(drawer.pet("dog", "golden", "sit"), front);
});

test("withPet adds exactly one pet object and leaves the rest of the scene as it was, and none leaves the scene itself", () => {
  const view = floorOf(inputOf({ roster }));
  const scene = sceneOf(showPack, view);
  assert.equal(withPet(scene, null), scene);
  const added = withPet(scene, draw());
  assert.equal(added.objects.length, scene.objects.length + 1);
  assert.equal(added.objects.filter((object) => object.kind === "pet").length, 1);
  assert.deepEqual(added.objects.filter((object) => object.kind !== "pet"), scene.objects);
  assert.equal(added.walls, scene.walls);
  assert.equal(scene.objects.some((object) => object.kind === "pet"), false);
});

test("the pet is no obstacle: the office is the same with a pet in the scene, wherever it stands", () => {
  const view = floorOf(inputOf({ roster }));
  const scene = sceneOf(showPack, view);
  const bare = officeOf(showPack, view, scene);
  const crowded = officeOf(showPack, view, withPet(withPet(scene, draw({ pos: ground.spots[0].at })), null));
  assert.deepEqual(crowded, bare);
  assert.deepEqual(officeOf(showPack, view, withPet(scene, draw({ pos: seats[0] as [number, number] }))), bare);
});

function paintOf(pet: PetDraw | null, tick = 0) {
  const { make, made } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const main = recordingCanvas(owner);
  const view = floorOf(inputOf({ roster }));
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
  drawer.draw(asContext(main), { pack: showPack, scene: withPet(sceneOf(showPack, view), pet), layout, theme: "night", dpr: 1, wall: view.wall, tick });
  return { main, made };
}

test("a heart is painted over the pet only while it is petted", () => {
  const hearts = (pet: PetDraw) => paintOf(pet).main.calls.filter((call) => call.fill === "#e8506a").length;
  assert.equal(hearts(draw({ petted: false })), 0);
  assert.ok(hearts(draw({ petted: true, pose: "petted" })) > 0);
  assert.equal(paintOf(null).main.calls.filter((call) => call.fill === "#e8506a").length, 0);
});

const footsOverlap = (a: Foot, b: Foot) => a.x0 < b.x1 && b.x0 < a.x1 && a.y0 < b.y1 && b.y0 < a.y1;

test("the pet asleep on any desk lies clear of the monitor, every prop and the seated person, and of the nameplate at every quarter turn", () => {
  const base = floorOf(inputOf({ roster }));
  const view: FloorView = { ...base, desks: base.desks.map((desk) => ({ ...desk, title: "Chief of Vibes", props: ["plant", "mug", "lamp", "figurine"] })) };
  const scene = sceneOf(showPack, view);
  let checked = 0;
  for (const seat of seats) {
    const place = deskPlace({ id: "x", name: "X", at: seat, since: 1 }, ground)!;
    const sleeping = draw({ pos: place.at, z: place.z, facing: place.facing, pose: "sleep" });
    const foot = petFoot(sleeping);
    const desk: Foot = { x0: seat[0], y0: seat[1], x1: seat[0] + 2, y1: seat[1] + 1 };
    assert.ok(foot.x0 >= desk.x0 - 1e-9 && foot.x1 <= desk.x1 + 1e-9 && foot.y0 >= desk.y0 - 1e-9 && foot.y1 <= desk.y1 + 1e-9, `${seat.join()} on the desk`);
    const nearby = scene.objects.filter((object) => (object.kind === "monitor" || object.kind === "prop") && object.foot.x0 >= desk.x0 - 1e-9 && object.foot.x1 <= desk.x1 + 1e-9 && object.foot.y0 >= desk.y0 - 1e-9 && object.foot.y1 <= desk.y1 + 1e-9);
    if (nearby.length === 0) continue;
    checked += 1;
    assert.ok(nearby.length >= 5, `${seat.join()} has its monitor and four props`);
    for (const object of nearby) assert.equal(footsOverlap(foot, object.foot), false, `${seat.join()} ${object.kind}`);
    for (const turn of [0, 1, 2, 3]) {
      const layout = layoutOf(plan, 1000, 760, fitCamera(plan, turn));
      const box = boxOf(layout, foot, sleeping.z, sleeping.z + petHeight(sleeping));
      const spot = plateSpot(layout, seat as unknown as [number, number], seats as unknown as [number, number][]);
      if (spot === null) continue;
      const height = Math.min(Math.max(layout.scale * 0.2, 8), 16) * 1.7;
      const plate: Rect = { x0: spot.x - spot.width / 2, x1: spot.x + spot.width / 2, y0: spot.y - height / 2, y1: spot.y + height / 2 };
      assert.equal(overlaps(plate, { x0: box.x, x1: box.x + box.w, y0: box.y, y1: box.y + box.h }), false, `${seat.join()} turn ${turn} nameplate`);
    }
  }
  assert.ok(checked >= 12);
});
