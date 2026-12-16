import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { presets } from "./colour.ts";
import { seeded } from "./flooridle.ts";
import { floorOf } from "./floormodel.ts";
import { createDrawer } from "./floordraw.ts";
import { ACTS, dueOf, FIDGET_ACTS, fidgetText, frameOf, lengthOf, REST_MAX, REST_MIN, STILL, stepFidget, turningAt, withFidget, type Fidget, type FidgetAct } from "./floorowner.ts";
import { REACTION_POSES } from "./floorreact.ts";
import { fitCamera, layoutOf, planOf, sceneOf, type Scene } from "./floorscene.ts";
import { tintOf } from "./floortint.ts";
import { showPack } from "./pack.ts";
import { inputOf, team } from "./testing/floorkit.ts";
import { plainCall } from "./testing/officeshots.ts";
import { asContext, recordingCanvas, recordingFactory } from "./testing/recording.ts";
import { OWNER_POSES, type OwnerPose } from "./voxelowner.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const owner = { activeElement: null };

function run(seed: number, seconds: number, step = 0.25): { act: FidgetAct; at: number }[] {
  const rng = seeded(seed);
  const acts: { act: FidgetAct; at: number }[] = [];
  let fidget: Fidget | null = null;
  for (let now = 0; now <= seconds; now += step) {
    const next = stepFidget(fidget, now, rng);
    if (next.phase === "acting" && next !== fidget) acts.push({ act: next.act, at: now });
    fidget = next;
  }
  return acts;
}

test("the same seed plays the same acts at the same times, and another seed plays others", () => {
  assert.deepEqual(run(7, 1800), run(7, 1800));
  assert.notDeepEqual(run(7, 1800), run(8, 1800));
});

test("the first act waits a rest of 25 to 75 seconds, every act comes up over half an hour, and none plays twice in a row", () => {
  for (const seed of [1, 2, 3, 4, 5]) {
    const acts = run(seed, 1800);
    assert.ok(acts[0].at >= REST_MIN && acts[0].at <= REST_MAX + 0.25, `seed ${seed}: first at ${acts[0].at}`);
    assert.deepEqual(new Set(acts.map(({ act }) => act)), new Set(FIDGET_ACTS), `seed ${seed}`);
    acts.slice(1).forEach(({ act }, k) => assert.notEqual(act, acts[k].act, `seed ${seed}: ${act} twice`));
    acts.slice(1).forEach(({ at }, k) => assert.ok(at - acts[k].at >= lengthOf(acts[k].act) + REST_MIN - 0.25, `seed ${seed}: rested too little before ${at}`));
  }
});

test("a step that is not due takes nothing from the generator and returns the same state", () => {
  let draws = 0;
  const counted = () => ((draws += 1), 0.5);
  const resting = stepFidget(null, 0, counted);
  assert.equal(draws, 1);
  assert.equal(stepFidget(resting, 10, counted), resting);
  const acting = stepFidget(resting, 60, counted);
  assert.equal(acting.phase, "acting");
  assert.equal(stepFidget(acting, 61, counted), acting);
  assert.equal(draws, 2);
});

const acting = (act: FidgetAct, since = 100): Fidget => ({ phase: "acting", act, since });

test("a resting owner and no owner at all are the still frame, and an act ends in the still frame", () => {
  assert.deepEqual(frameOf(null, 5), STILL);
  assert.deepEqual(frameOf({ phase: "resting", until: 40, last: null }, 5), STILL);
  for (const act of FIDGET_ACTS) assert.deepEqual(frameOf(acting(act), 100 + lengthOf(act)), STILL, act);
});

test("each act plays its own poses in order, and only owner poses or the still pose", () => {
  const posesOf = (act: FidgetAct) => {
    const seen: string[] = [];
    for (let k = 0; k * 0.05 < lengthOf(act) - 1e-6; k++) {
      const { pose } = frameOf(acting(act), 100 + k * 0.05);
      if (seen[seen.length - 1] !== pose) seen.push(pose);
    }
    return seen;
  };
  assert.deepEqual(posesOf("stretch"), ["stretch0", "stretch1", "stretch0"]);
  assert.deepEqual(posesOf("sip"), ["sip0", "sip1", "sip0", "sip1", "sip0"]);
  assert.deepEqual(posesOf("lean"), ["lean"]);
  assert.deepEqual(posesOf("phone"), ["phone0", "phone1", "phone0", "phone1", "phone0", "phone1", "phone0"]);
  assert.deepEqual(posesOf("music").slice(0, 4), ["nod0", "nod1", "nod0", "nod1"]);
  assert.equal(posesOf("music").length, 14);
  assert.deepEqual(posesOf("glance"), ["still"]);
  assert.deepEqual(posesOf("spin"), ["still"]);
  const used = new Set(FIDGET_ACTS.flatMap(posesOf));
  assert.deepEqual([...used].filter((pose) => pose !== "still" && !OWNER_POSES.includes(pose as OwnerPose)), []);
  assert.deepEqual(new Set(OWNER_POSES.filter((pose) => !REACTION_POSES.includes(pose))), new Set([...used].filter((pose) => pose !== "still")), "every owner pose is played by some act or by a reaction");
});

test("a spin turns the chair once round, easing in and out, and a glance looks left, then right, then back", () => {
  const spin = acting("spin");
  const headings = Array.from({ length: 24 }, (_, k) => frameOf(spin, 100 + (k * lengthOf("spin")) / 24).heading);
  const unwrapped = headings.map((heading) => (heading < 0 ? heading + Math.PI * 2 : heading));
  unwrapped.forEach((heading, k) => k > 0 && assert.ok(heading >= unwrapped[k - 1], `step ${k}`));
  assert.ok(unwrapped[1] - unwrapped[0] < unwrapped[12] - unwrapped[11], "it starts slowly");
  assert.ok(turningAt(spin, 101));
  assert.ok(Math.max(...headings.map(Math.abs)) <= Math.PI + 1e-9);
  const glance = acting("glance");
  assert.ok(frameOf(glance, 101).heading > 0.7);
  assert.ok(frameOf(glance, 103).heading < -0.7);
  assert.equal(turningAt(glance, 101), false, "holding the look is not a turn");
  assert.equal(turningAt(acting("stretch"), 101), false);
});

test("the turn is sampled 30 times a second, so a frame drawn twice in that time is the same frame", () => {
  const spin = acting("spin");
  assert.deepEqual(frameOf(spin, 101.0001), frameOf(spin, 101.03));
  assert.notDeepEqual(frameOf(spin, 101.0001), frameOf(spin, 101.04));
});

test("the next change is the next key of the act, the end of the act or the end of the rest", () => {
  assert.equal(dueOf(null, 0), null);
  assert.equal(dueOf({ phase: "resting", until: 42, last: "sip" }, 10), 42);
  assert.equal(dueOf(acting("stretch"), 100), 100.35);
  assert.equal(dueOf(acting("stretch"), 101), 102.4);
  assert.equal(dueOf(acting("lean"), 101), 105);
  for (const act of FIDGET_ACTS) {
    for (let k = 0; k * 0.1 < lengthOf(act) - 1e-6; k++) {
      const now = 100 + k * 0.1;
      const due = dueOf(acting(act), now)!;
      assert.ok(due > now, `${act} at ${now}`);
      if (!turningAt(acting(act), now) && !turningAt(acting(act), due - 1e-6)) assert.deepEqual(frameOf(acting(act), due - 1e-6), frameOf(acting(act), now), `${act} changed before ${due}`);
    }
  }
});

test("the words say what the owner is doing, and nothing while they rest", () => {
  assert.equal(fidgetText(null), null);
  assert.equal(fidgetText({ phase: "resting", until: 1, last: null }), null);
  assert.equal(fidgetText(acting("stretch")), "You are stretching.");
  assert.equal(fidgetText(acting("spin")), "You are spinning in your chair.");
  for (const act of FIDGET_ACTS) assert.match(ACTS[act].words, /^You are [a-z ,]+\.$/);
});

const plan = planOf(showPack);
const view = floorOf(inputOf({ roster }));
const scene = sceneOf(showPack, view);

test("a still frame leaves the scene as it is, and any other frame changes the owner's figure and nobody else's", () => {
  assert.equal(withFidget(scene, STILL), scene);
  for (const frame of [{ pose: "stretch1" as const, heading: 0 }, { pose: "still" as const, heading: 1.2 }]) {
    const next = withFidget(scene, frame);
    assert.equal(next.objects.length, scene.objects.length);
    next.objects.forEach((object, k) => {
      if (object.kind === "figure" && object.personaId === null) {
        assert.equal(object.pose, frame.pose);
        assert.equal(object.heading, frame.heading === 0 ? undefined : frame.heading);
      } else assert.equal(object, scene.objects[k]);
    });
  }
});

const digest = (lines: string[]) => createHash("sha256").update(lines.join("\n")).digest("hex").slice(0, 16);

function ownerStream(frame: { pose: OwnerPose | "still"; heading: number }, tint = tintOf(presets[0].primary, presets[0].accent)): string[] {
  const only: Scene = { ...withFidget(scene, frame), seats: [], spare: [], plates: [] };
  const shown: Scene = { ...only, objects: only.objects.filter((object) => object.kind === "figure" && object.personaId === null) };
  const { make, made } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const main = recordingCanvas(owner);
  const layout = layoutOf(plan, 1000, 760, { ...fitCamera(plan), k: 3, x: showPack.you[0] + 1, y: showPack.you[1] });
  drawer.draw(asContext(main), { pack: showPack, scene: shown, layout, theme: "night", dpr: 2, tick: 0, motion: true, tint });
  const atlas = drawer.atlasOf(frame.pose === "still" ? drawer.figure(null, showPack.youLook, "still", Math.round(frame.heading / (Math.PI / 2))) : drawer.owner(showPack.youLook, frame.pose));
  const mine = made.find((canvas) => (canvas as unknown) === atlas.canvas)!;
  const placed = main.calls.filter((call) => call.name === "drawImage" && call.args[0] === atlas.canvas).map((call) => JSON.stringify([call.args.slice(1), call.transform, call.smooth]));
  return [...placed, ...mine.calls.map(plainCall)];
}

const today: Record<string, string> = {
  still: "9025146cdce7e06e",
  stretch0: "8b8d55e732968f5c",
  stretch1: "08c3ec7b555abe04",
  sip0: "fb73e5d317c4b487",
  sip1: "7a348a12427b9a73",
  lean: "70b7582e4a2cf9f4",
  phone0: "d859aab429de9d3e",
  phone1: "4af95d9eab5c0d67",
  nod0: "d97bcdf26ecbd9c3",
  nod1: "aaadbf1a912e8b37",
  lookup: "29ddcfaa25add6aa",
  slump: "7470f7a1a727dc76",
  cheer0: "5208921ffc9a1577",
  cheer1: "17ddf93317095a52",
  turned: "176d9730b43ed8ca",
};

test("each owner pose draws as pinned, the still frame draws as the owner always did, and a turn draws the still figure turned", () => {
  const now: Record<string, string> = Object.fromEntries([["still", digest(ownerStream(STILL))], ...OWNER_POSES.map((pose) => [pose, digest(ownerStream({ pose, heading: 0 }))]), ["turned", digest(ownerStream({ pose: "still", heading: 1.2 }))]]);
  assert.deepEqual(now, today);
  assert.equal(new Set(Object.values(now)).size, Object.keys(now).length, "every pose draws differently");
});

test("no office tint reaches the owner: each pose draws the same in every preset", () => {
  for (const preset of presets) {
    const tint = tintOf(preset.primary, preset.accent);
    for (const pose of OWNER_POSES) assert.equal(digest(ownerStream({ pose, heading: 0 }, tint)), digest(ownerStream({ pose, heading: 0 })), `${preset.name} ${pose}`);
  }
});

test("the drawer keeps one model per owner pose and look, and forgets the least recently used past its bound like every figure", () => {
  const { make } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const look = showPack.youLook;
  const kept = drawer.owner(look, "stretch1");
  assert.equal(drawer.owner(look, "stretch1"), kept);
  assert.notEqual(drawer.owner(look, "stretch0"), kept);
  for (let k = 0; k < 600; k++) drawer.figure(`p${k}`, look, "still");
  assert.notEqual(drawer.owner(look, "stretch1"), kept, "it was forgotten once 600 others were drawn after it");
});
