import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { floorOf, type Desk, type FloorView, type StateKind } from "./floormodel.ts";
import {
  facing,
  fitCamera,
  isAttention,
  layoutOf,
  baysOf,
  lifted,
  lodOf,
  planOf,
  project,
  ringOf,
  roomTagsOf,
  sceneOf,
  sceneSignature,
  footOf,
  depthOrder,
  drawOrder,
  segmentsOf,
  tagLabel,
  tagLevel,
  tagsOf,
  clampTag,
  TAG_MARGIN,
  wallsOf,
  TAG_EDGE,
  FIGURE_HEIGHT,
  FOLD,
  SQUASH,
  offStage,
  boxOf as thingBox,
  circleOf,
  CIRCLE_RADIUS,
  inCircle,
  roomAt,
  shownThing,
  thingsOf,
  type Camera,
} from "./floorscene.ts";
import { modelsOf, SIZES, type ModelName } from "./floormodels.ts";
import { zoomAt } from "./floorcamera.ts";
import type { Look, Usage } from "./api.ts";
import { showPack, type Monitor, type Rect, type RoomId, type Theme } from "./pack.ts";
import { goal, inputOf, room, run, task, team, everySeat, spareSeats } from "./testing/floorkit.ts";
import { PROP_DEPTH, PROP_WIDTH, slotsOf } from "./floorprops.ts";
import { wallStyleOf } from "./floordraw.ts";
const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const near = (a: number, b: number, what: string) => assert.ok(Math.abs(a - b) < 1e-9, `${what}: ${a} vs ${b}`);
const pageRoom: Record<string, RoomId> = { front: "pitch-deck", you: "office", garage: "stealth-garage", review: "goethe", records: "bansuri", meter: "fife", lounge: "conjoined-triangles", meeting: "fishbowl", pod: "nap-pod", serve: "soft-serve" };
const packRoomOf = (pageId: string) => pageRoom[pageId];

const calm = () => floorOf(inputOf({ roster }));
const warnedUsage = { windows: [{ kind: "seven_day", status: "allowed_warning", utilization: 0.9, resets_at: "2026-11-30T12:00:00Z", seen_at: "2026-11-27T11:59:00Z" }] } as Usage;
const warned = () => floorOf(inputOf({ roster, usage: warnedUsage }));
const plan = planOf(showPack);
const stage = (w: number, h: number, cam: Camera = fitCamera(plan)) => layoutOf(plan, w, h, cam);
const sizes: [number, number][] = [
  [1440, 900],
  [1000, 760],
  [375, 337],
];

function inStates(states: Partial<Record<string, StateKind>>): FloorView {
  const view = calm();
  return { ...view, desks: view.desks.map((desk): Desk => ({ ...desk, state: stateOf(states[desk.personaId] ?? "idle") })) };
}

function stateOf(kind: StateKind): Desk["state"] {
  switch (kind) {
    case "coned_off":
      return { kind, task: { id: "t", title: "Stopped" }, reason: "safety stop" };
    case "working":
      return { kind, doing: { kind: "unknown" } };
    case "in_review":
      return { kind, task: { id: "t", title: "Reviewed" }, reviewer: "Gilfoyle", more: 0 };
    case "away":
      return { kind, back: null };
    case "needs_you":
    case "idle":
      return { kind };
  }
}

const pageName: Record<string, string> = { bean: "beanSmall", tbl: "table", char: "figure", mon: "monitor" };

test("a coned-off desk adds its cone beside the desk, as the floor study places it, and no other desk has one", () => {
  const scene = sceneOf(showPack, inStates({ gwart: "coned_off" }));
  const cones = scene.objects.filter((object) => object.kind === "cone");
  assert.equal(cones.length, 1);
  const [at] = everySeat.gwart.at.map((value) => value);
  near(cones[0].x, at + 2.3, "cone x");
  near(cones[0].y, everySeat.gwart.at[1] + 0.7, "cone y");
  near(cones[0].zb, 6, "cone height");
  assert.equal(sceneOf(showPack, calm()).objects.filter((object) => object.kind === "cone").length, 0);
});

test("the pose and the monitor of each state are the plan's: working types, needs you waves, coned off freezes, idle and away sleep, in review sits", () => {
  const poses: Record<StateKind, string> = { working: "work0", needs_you: "wave0", coned_off: "freeze", idle: "sleep", away: "sleep", in_review: "still" };
  const tones: Record<StateKind, Monitor> = { working: "working", needs_you: "needs", coned_off: "frozen", idle: "idle", away: "idle", in_review: "working" };
  for (const kind of Object.keys(poses) as StateKind[]) {
    const scene = sceneOf(showPack, inStates({ dinesh: kind }));
    const figure = scene.objects.find((object) => object.kind === "figure" && object.personaId === "dinesh");
    const screen = scene.objects.filter((object) => object.kind === "monitor").find((object) => object.kind === "monitor" && Math.abs(object.x - (everySeat.dinesh.at[0] + 1)) < 1e-9 && Math.abs(object.y - (everySeat.dinesh.at[1] + 0.55)) < 1e-9);
    assert.equal(figure?.kind === "figure" && figure.pose, poses[kind], kind);
    assert.equal(screen?.kind === "monitor" && screen.tone, tones[kind], kind);
  }
});

test("every persona has a figure at its seat exactly once, the owner sits at their own desk, and a spare desk is a desk and a chair", () => {
  const scene = sceneOf(showPack, calm());
  const figures = scene.objects.flatMap((object) => (object.kind === "figure" ? [object] : []));
  assert.equal(figures.length, 16);
  for (const id of Object.keys(everySeat)) {
    const own = figures.filter((figure) => figure.personaId === id);
    assert.equal(own.length, 1, id);
    near(own[0].x, everySeat[id].at[0] + 1, `${id} x`);
    near(own[0].y, everySeat[id].at[1] - 0.5, `${id} y`);
  }
  const owner = figures.filter((figure) => figure.personaId === null);
  assert.equal(owner.length, 1);
  near(owner[0].x, showPack.you[0] + 1, "owner x");
  near(owner[0].y, showPack.you[1] - 0.5, "owner y");
  assert.equal(owner[0].pose, "still");
  assert.equal(owner[0].zb, 0);
  assert.equal(scene.spare.length, 1);
  assert.equal(scene.objects.filter((object) => object.kind === "model" && object.model === "desk").length, 17);
  assert.equal(scene.objects.filter((object) => object.kind === "monitor").length, 15);
});

test("a persona the pack does not seat takes a spare desk and gets a figure there, and the desk stops being spare", () => {
  const extra = [...roster, { id: "new-1", name: "New", role: "builder" }];
  const scene = sceneOf(showPack, floorOf(inputOf({ roster: extra })));
  const figure = scene.objects.find((object) => object.kind === "figure" && object.personaId === "new-1");
  assert.ok(figure && figure.kind === "figure");
  near(figure.x, spareSeats[0].at[0] + 1, "x");
  assert.equal(scene.spare.length, 0);
  assert.equal(scene.seats.length, 16);
  const nobody = sceneOf(showPack, floorOf(inputOf({ roster: [...extra, { id: "new-2", name: "N2", role: "x" }, { id: "new-3", name: "N3", role: "x" }] })));
  assert.equal(nobody.objects.filter((object) => object.kind === "figure").length, 17);
  assert.equal(nobody.spare.length, 0);
});

test("a walled side facing away from the viewer is left out, and the others are kept", () => {
  const layout = stage(1000, 760);
  assert.equal(facing(layout, "N"), true);
  assert.equal(facing(layout, "W"), true);
  assert.equal(facing(layout, "E"), true);
  assert.equal(facing(layout, "S"), false);
  const scene = sceneOf(showPack, calm());
  const drawn = drawOrder(layout, scene.objects).filter((object) => object.kind === "wall" && object.wall.outer === "S");
  assert.equal(drawn.length, 0);
  assert.ok(scene.objects.some((object) => object.kind === "wall" && object.wall.outer === "S"));
});

test("every seat, with its figure and its tag, projects inside the stage at Fit for a 1440 wide and a 375 wide stage", () => {
  for (const [w, h] of [[1440, 900], [375, 337]] as [number, number][]) {
    const layout = stage(w, h);
    for (const [id, seat] of Object.entries(everySeat)) {
      for (const z of [0, 19]) {
        const [x, y] = project(layout, seat.at[0] + 1, seat.at[1] - 0.5, z);
        assert.ok(x > 0 && x < w && y > 0 && y < h, `${id} at ${w} (${x}, ${y}, z ${z})`);
      }
      for (const [dx, dy] of [[-0.5, -1.3], [2.9, 1.25]]) {
        const [x, y] = project(layout, seat.at[0] + dx, seat.at[1] + dy, 0);
        assert.ok(x > 0 && x < w && y > 0 && y < h, `${id} desk edge at ${w}`);
      }
    }
    for (const room of showPack.rooms) {
      for (const [x, y] of [[room.rect.x, room.rect.y], [room.rect.x + room.rect.w, room.rect.y + room.rect.h]]) {
        const [px, py] = project(layout, x, y, 0);
        assert.ok(px >= 0 && px <= w && py >= 0 && py <= h, `${room.id} at ${w}`);
      }
    }
    const [yx, yy] = project(layout, showPack.you[0], showPack.you[1], 23);
    assert.ok(yx > 0 && yx < w && yy > 0 && yy < h);
  }
});

test("the stage keeps the office's proportions at Fit: it fills the narrower side and centres on the plan", () => {
  const wide = stage(1440, 400);
  const tall = stage(400, 1440);
  const [left] = project(wide, 0, 0);
  const [right] = project(wide, plan.w, 0);
  near((left + right) / 2, 720, "centre");
  assert.ok(wide.base < tall.base * 3);
  assert.ok(right - left <= 1440 * 0.97 + 1e-9);
  assert.ok(project(tall, 0, 0)[0] >= 400 * 0.015 - 1e-9);
});

test("the level of detail switches at 24 and 50 pixels a tile", () => {
  assert.equal(lodOf(23.999), "dot");
  assert.equal(lodOf(24), "pill");
  assert.equal(lodOf(49.999), "pill");
  assert.equal(lodOf(50), "card");
  assert.equal(lodOf(0), "dot");
  assert.equal(lodOf(stage(375, 337).scale), "dot");
  assert.equal(lodOf(stage(1000, 760).scale), "pill");
  assert.ok(stage(1000, 760).scale > 25 && stage(1000, 760).scale < 40, "the Floor at 1000 by 760 is comfortably at pill level, not at the edge of dot level");
  assert.equal(lodOf(layoutOf(plan, 1000, 760, { x: plan.w / 2, y: plan.h / 2, k: 3.6, r: 0 }).scale), "card");
});

test("a needs-you or coned-off desk keeps its name pill at dot level, and a calm desk is a dot until the card level", () => {
  for (const kind of ["needs_you", "coned_off"] as StateKind[]) {
    assert.equal(tagLevel("dot", kind), "pill", kind);
    assert.equal(tagLevel("pill", kind), "pill", kind);
    assert.equal(tagLevel("card", kind), "card", kind);
  }
  for (const kind of ["working", "in_review", "away", "idle"] as StateKind[]) {
    assert.equal(tagLevel("dot", kind), "dot", kind);
    assert.equal(tagLevel("pill", kind), "dot", kind);
    assert.equal(tagLevel("card", kind), "card", kind);
    assert.equal(isAttention(kind), false);
  }
  const tags = tagsOf(showPack, inStates({ dinesh: "needs_you", gwart: "coned_off" }), stage(375, 337));
  assert.equal(tags.find((tag) => tag.personaId === "dinesh")?.level, "pill");
  assert.equal(tags.find((tag) => tag.personaId === "gwart")?.level, "pill");
  assert.equal(tags.find((tag) => tag.personaId === "jared")?.level, "dot");
  assert.equal(new Set(tagsOf(showPack, calm(), stage(375, 337)).map((tag) => tag.level)).size, 1);
});

test("at the fit every tag is clamped inside the stage and none is off; zoomed in, a tag is where its desk is, and one whose box would not fit is off", () => {
  for (const [w, h] of sizes) {
    const fitted = layoutOf(plan, w, h, fitCamera(plan));
    for (const tag of tagsOf(showPack, inStates({ dinesh: "needs_you" }), fitted)) {
      assert.ok(tag.x >= TAG_EDGE && tag.x <= Math.max(TAG_EDGE, w - TAG_EDGE), `${tag.personaId} x ${tag.x} in ${w}`);
      assert.ok(tag.y >= TAG_EDGE && tag.y <= Math.max(TAG_EDGE, h), `${tag.personaId} y ${tag.y} in ${h}`);
      assert.equal(tag.off, false, tag.personaId);
    }
    const zoomed = layoutOf(plan, w, h, { x: 0, y: 0, k: 3.6, r: 0 });
    const tags = tagsOf(showPack, calm(), zoomed);
    for (const tag of tags) {
      const [x, y] = project(zoomed, tag.at[0] + 1, tag.at[1] - 0.5, FIGURE_HEIGHT);
      assert.ok(Math.abs(tag.x - x) < 1e-9, `${tag.personaId} sits over its desk, not at the edge`);
      assert.equal(tag.off, offStage(tag.level, tag.x, tag.y, zoomed), tag.personaId);
    }
    assert.ok(tags.some((tag) => tag.off), `desks far from a corner camera are off at ${w}`);
  }
});

test("a tag box that crosses an edge of the stage is off, and one inside it is not", () => {
  const stageBox = { w: 800, h: 600 };
  assert.equal(offStage("dot", 400, 300, stageBox), false);
  assert.equal(offStage("dot", 10, 300, stageBox), true);
  assert.equal(offStage("dot", 14, 300, stageBox), false);
  assert.equal(offStage("pill", 81, 300, stageBox), true);
  assert.equal(offStage("pill", 83, 300, stageBox), false);
  assert.equal(offStage("card", 107, 300, stageBox), true);
  assert.equal(offStage("card", 693, 300, stageBox), true);
  assert.equal(offStage("card", 400, 63, stageBox), true);
  assert.equal(offStage("card", 400, 65, stageBox), false);
  assert.equal(offStage("card", 400, 601, stageBox), true);
  assert.equal(offStage("card", 400, 600, stageBox), false);
  assert.equal(offStage("card", 100, 300, { w: 300, h: 600 }), false, "on a narrow stage the margin is a third of it at most");
});

test("selecting a calm person does not move their tag: the hovered dot and the selected pill sit in the same place, even at a lifted bullpen seat", () => {
  const layout = stage(1000, 760);
  const resting = tagsOf(showPack, calm(), layout);
  assert.ok(resting.some((tag) => lifted(showPack, tag.at)), "the bullpen has lifted seats");
  for (const tag of resting) {
    const chosen = tagsOf(showPack, calm(), layout, tag.personaId).find((candidate) => candidate.personaId === tag.personaId)!;
    assert.equal(chosen.level, tag.level === "card" ? "card" : "pill", tag.personaId);
    near(chosen.x, tag.x, `${tag.personaId} x`);
    near(chosen.y, tag.y, `${tag.personaId} y`);
  }
});

test("the window bays sit in the middle of the window wall: the gap at each end is the same", () => {
  const bays = baysOf(plan);
  assert.ok(bays.length > 3);
  const left = bays[0][0] - plan.bx0;
  const right = plan.bx1 - bays[bays.length - 1][1];
  near(left, right, "the end gaps");
  assert.ok(left > 0);
  bays.forEach(([a, b], k) => {
    near(b - a, 2.2, `bay ${k} width`);
    if (k > 0) near(a - bays[k - 1][0], 2.5, `bay ${k} pitch`);
  });
});

test("the tags are one link per seated desk, in plan order and then roster order, each to the persona's page", () => {
  const tags = tagsOf(showPack, calm(), stage(1000, 760));
  assert.equal(tags.length, 15);
  assert.deepEqual(
    tags.map((tag) => tag.room),
    [...showPack.rooms.map((room) => room.id).flatMap((id) => Object.values(everySeat).filter((seat) => seat.room === id).map(() => id))],
  );
  assert.deepEqual(tags.filter((tag) => tag.room === "stealth-garage").map((tag) => tag.personaId), ["dinesh", "jared", "jianyang", "monica", "richard", "bighead", "carla", "gabe", "gwart", "russ", "john"].sort((a, b) => roster.findIndex((p) => p.id === a) - roster.findIndex((p) => p.id === b)));
  for (const tag of tags) assert.equal(tag.href, `#/team/${tag.personaId}`);
  const hostile = floorOf(inputOf({ roster: roster.map((persona) => (persona.id === "dinesh" ? { ...persona, id: "a/b c", name: "<img src=x onerror=alert(1)>" } : persona)) }));
  assert.equal(tagsOf(showPack, hostile, stage(1000, 760)).find((tag) => tag.name.startsWith("<img"))?.href, "#/team/a%2Fb%20c");
});

test("the spoken name puts the name first, then the state, the role and the room, and isolates the model's words", () => {
  const view = floorOf(inputOf({ roster, runs: [run("r1", "carla")], tasks: [task("t1", { title: "evil", persona_id: "carla", run_id: "r1", state: "active" })] }));
  const desk = view.desks.find((candidate) => candidate.personaId === "carla")!;
  assert.equal(tagLabel(desk, "Stealth garage"), "\u2068Carla\u2069, working, \u2068evil\u2069. builder, Stealth garage.");
  const calmDesk = calm().desks[0];
  assert.equal(tagLabel(calmDesk, "Pitch deck"), `\u2068${calmDesk.name}\u2069, idle. ${calmDesk.role}, Pitch deck.`);
  const waiting = floorOf(inputOf({ roster, goals: [goal("g1", { state: "proposed" })] })).desks.find((candidate) => candidate.state.kind === "needs_you")!;
  assert.match(tagLabel(waiting, "Pitch deck"), /needs you, Read the plan and approve it/);
});

test("a name or a title that holds bidirectional format characters cannot break out of its isolate in the spoken name", () => {
  const marks = /[\u202A-\u202E\u2066-\u2069\u200E\u200F\u061C]/g;
  const depth = (text: string) => {
    let open = 0;
    let lowest = 0;
    for (const char of text) {
      if (char === "\u2068" || char === "\u2066" || char === "\u2067") open++;
      if (char === "\u2069") open--;
      lowest = Math.min(lowest, open);
    }
    return { open, lowest };
  };
  const hostile = "x\u2069\u202e evil \u2068y";
  const personas = roster.map((persona) => (persona.id === "carla" ? { ...persona, name: hostile } : persona));
  const view = floorOf(inputOf({ roster: personas, runs: [run("r1", "carla")], tasks: [task("t1", { title: "a\u2069b\u202ec", persona_id: "carla", run_id: "r1", state: "active" })] }));
  const label = tagLabel(view.desks.find((candidate) => candidate.personaId === "carla")!, "Stealth garage");
  assert.deepEqual(depth(label), { open: 0, lowest: 0 });
  assert.equal(label, "\u2068x evil y\u2069, working, \u2068abc\u2069. builder, Stealth garage.");
  assert.equal((label.match(marks) ?? []).length, 4);
  const after = label.slice(label.lastIndexOf("\u2069") + 1);
  assert.equal(after, ". builder, Stealth garage.");
  assert.doesNotMatch(after, marks);
  const rlo = floorOf(inputOf({ roster: roster.map((persona) => (persona.id === "carla" ? { ...persona, name: "\u202eevil" } : persona)) }));
  assert.equal(tagLabel(rlo.desks.find((candidate) => candidate.personaId === "carla")!, "Stealth garage"), "\u2068evil\u2069, idle. builder, Stealth garage.");
  for (const mark of ["\u200e", "\u200f", "\u061c", "\u202a", "\u202b", "\u202c", "\u2066", "\u2067"]) {
    const named = floorOf(inputOf({ roster: roster.map((persona) => (persona.id === "carla" ? { ...persona, name: `a${mark}b` } : persona)) }));
    assert.equal(tagLabel(named.desks.find((candidate) => candidate.personaId === "carla")!, "x"), "\u2068ab\u2069, idle. builder, x.", JSON.stringify(mark));
  }
});

test("a tag box is moved to lie inside the stage with a margin, whatever its anchor, and a box wider than the stage is centred", () => {
  const stageBox = { w: 375, h: 337 };
  const table: [{ x: number; y: number }, { width: number; height: number }, { x: number; y: number }][] = [
    [{ x: 187, y: 200 }, { width: 143, height: 34 }, { x: 187, y: 200 }],
    [{ x: 28, y: 200 }, { width: 143, height: 34 }, { x: 75.5, y: 200 }],
    [{ x: 360, y: 200 }, { width: 143, height: 34 }, { x: 299.5, y: 200 }],
    [{ x: 187, y: 10 }, { width: 143, height: 34 }, { x: 187, y: 38 }],
    [{ x: 187, y: 500 }, { width: 143, height: 34 }, { x: 187, y: 333 }],
    [{ x: 28, y: 28 }, { width: 25, height: 25 }, { x: 28, y: 29 }],
    [{ x: 5, y: 337 }, { width: 25, height: 25 }, { x: 16.5, y: 333 }],
    [{ x: 10, y: 100 }, { width: 400, height: 40 }, { x: 187.5, y: 100 }],
    [{ x: 10, y: 100 }, { width: 100, height: 400 }, { x: 54, y: 337 }],
  ];
  for (const [at, box, want] of table) {
    const got = clampTag(at, box, stageBox);
    near(got.x, want.x, `x of ${JSON.stringify([at, box])}`);
    near(got.y, want.y, `y of ${JSON.stringify([at, box])}`);
    if (box.width + 8 < stageBox.w) {
      assert.ok(got.x - box.width / 2 >= TAG_MARGIN - 1e-9 && got.x + box.width / 2 <= stageBox.w - TAG_MARGIN + 1e-9);
    }
  }
});

test("a room label never reaches past its room or the edge of the stage, so neighbours do not run into each other at 375 pixels", () => {
  for (const [w, h] of sizes) {
    const layout = stage(w, h);
    for (const label of roomTagsOf(showPack, calm(), layout)) {
      assert.ok(label.x + label.width <= w + 1e-9, `${label.id} at ${w}`);
      if (label.id !== "stealth-garage") assert.ok(label.width <= showPack.rooms.find((room) => room.id === label.id)!.rect.w * layout.scale, label.id);
    }
  }
});

test("the scene's signature ignores everything the canvas does not draw, and changes with a state, a seat or a new persona", () => {
  const base = calm();
  const renamed = { ...base, desks: base.desks.map((desk) => ({ ...desk, name: `${desk.name}!`, role: "x", needs: [] })), waiting: 9 };
  assert.equal(sceneSignature(renamed), sceneSignature(base));
  assert.notEqual(sceneSignature(inStates({ dinesh: "working" })), sceneSignature(base));
  assert.notEqual(sceneSignature(floorOf(inputOf({ roster: [...roster, { id: "x", name: "X", role: "y" }] }))), sceneSignature(base));
  const moved = { ...base, desks: base.desks.map((desk, i) => (i === 0 ? { ...desk, at: [1, 1] as [number, number] } : desk)) };
  assert.notEqual(sceneSignature(moved), sceneSignature(base));
  assert.notEqual(sceneSignature({ ...base, ownerLook: { ...showPack.youLook, style: "spiky" } }), sceneSignature(base));
});

test("the scene's signature changes when the usage stack appears, so a stage already open builds the stack once the first number arrives", () => {
  assert.notEqual(sceneSignature(warned()), sceneSignature(calm()));
  assert.equal(sceneSignature(floorOf(inputOf({ roster, usage: { windows: [{ ...warnedUsage.windows[0]!, utilization: 0.95 }] } as Usage }))), sceneSignature(warned()));
});

test("the owner's figure wears the look the owner saved, and the office's plain look when there is none", () => {
  const mine: Look = { ...showPack.youLook, style: "spiky", hair: "#2a1f1a", acc: ["headphones"] };
  const ownerOf = (view: FloorView) => sceneOf(showPack, view).objects.find((object) => object.kind === "figure" && object.personaId === null);
  const plain = ownerOf(calm());
  assert.ok(plain?.kind === "figure");
  assert.deepEqual(plain.look, showPack.youLook);

  const dressed = ownerOf(floorOf({ ...inputOf({ roster }), ownerLook: mine }));
  assert.ok(dressed?.kind === "figure");
  assert.deepEqual(dressed.look, mine);
  assert.deepEqual([dressed.x, dressed.y, dressed.pose], [plain.x, plain.y, plain.pose]);
  assert.equal(floorOf({ ...inputOf({ roster }), ownerLook: null }).ownerLook, undefined);
});

test("a floor with no personas still has a scene: the walls, the owner and the spare desks", () => {
  const scene = sceneOf(showPack, floorOf(inputOf({ roster: [] })));
  assert.equal(scene.seats.length, 0);
  assert.equal(scene.spare.length, 15);
  assert.equal(scene.objects.filter((object) => object.kind === "figure").length, 1);
  assert.deepEqual(tagsOf(showPack, floorOf(inputOf({ roster: [] })), stage(1000, 760)), []);
});

type Xy = [number, number];
type Scenery = ReturnType<typeof sceneOf>["objects"][number];
type Box = { x0: number; y0: number; x1: number; y1: number; z0: number; z1: number };

const describe = (object: Scenery): string => (object.kind === "wall" ? `wall ${object.wall.x0.toFixed(1)},${object.wall.y0.toFixed(1)}` : `${object.kind === "model" ? object.model : object.kind} ${object.x.toFixed(1)},${object.y.toFixed(1)}`);

const boxOf = (object: Scenery): Box => ({ ...object.foot, z0: object.low, z1: object.high });

function hullOf(layout: ReturnType<typeof stage>, box: Box): Xy[] {
  const points = ([box.z0, box.z1] as const).flatMap((z) => [[box.x0, box.y0], [box.x1, box.y0], [box.x1, box.y1], [box.x0, box.y1]].map(([x, y]) => project(layout, x, y, z))).sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const cross = (o: Xy, a: Xy, b: Xy) => (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0]);
  const half = (list: Xy[]) => {
    const out: Xy[] = [];
    for (const point of list) {
      while (out.length >= 2 && cross(out[out.length - 2], out[out.length - 1], point) <= 0) out.pop();
      out.push(point);
    }
    return out;
  };
  const lower = half(points);
  const upper = half([...points].reverse());
  return [...lower.slice(0, -1), ...upper.slice(0, -1)];
}

function penetration(a: Xy[], b: Xy[]): number {
  let least = Infinity;
  for (const polygon of [a, b])
    for (let i = 0; i < polygon.length; i++) {
      const [x0, y0] = polygon[i];
      const [x1, y1] = polygon[(i + 1) % polygon.length];
      const axis: Xy = [y0 - y1, x1 - x0];
      const length = Math.hypot(axis[0], axis[1]);
      if (length === 0) continue;
      const span = (list: Xy[]) => {
        const along = list.map((p) => (p[0] * axis[0] + p[1] * axis[1]) / length);
        return [Math.min(...along), Math.max(...along)];
      };
      const [aLow, aHigh] = span(a);
      const [bLow, bHigh] = span(b);
      least = Math.min(least, Math.min(aHigh, bHigh) - Math.max(aLow, bLow));
      if (least <= 0) return 0;
    }
  return least;
}

const inside = (hull: Xy[], p: Xy) => hull.every((point, i) => {
  const next = hull[(i + 1) % hull.length];
  return (next[0] - point[0]) * (p[1] - point[1]) - (next[1] - point[1]) * (p[0] - point[0]) >= -1e-9;
});

function hitsAlong(layout: ReturnType<typeof stage>, box: Box, ground: Xy): [number, number] | null {
  const k = (SQUASH * layout.scale) / layout.lift;
  let low = -Infinity;
  let high = Infinity;
  for (const [start, direction, from, to] of [[ground[0], layout.s, box.x0, box.x1], [ground[1], layout.c, box.y0, box.y1], [0, k, box.z0, box.z1]] as const) {
    if (Math.abs(direction) < 1e-9) {
      if (start < from - 1e-9 || start > to + 1e-9) return null;
      continue;
    }
    const a = (from - start) / direction;
    const b = (to - start) / direction;
    low = Math.max(low, Math.min(a, b));
    high = Math.min(high, Math.max(a, b));
  }
  return low <= high ? [low, high] : null;
}

function floorPoint(layout: ReturnType<typeof stage>, sx: number, sy: number): Xy {
  const across = sx - layout.w / 2;
  const down = (sy - layout.h / 2 - FOLD - layout.offset) / SQUASH;
  return [layout.cam.x + (across * layout.c + down * layout.s) / layout.scale, layout.cam.y + (-across * layout.s + down * layout.c) / layout.scale];
}

function occlusionFaults(layout: ReturnType<typeof stage>, order: Scenery[]): string[] {
  const at = new Map(order.map((object, i) => [object, i]));
  const hulls = order.map((object) => ({ object, box: boxOf(object), hull: hullOf(layout, boxOf(object)) }));
  const wrong: string[] = [];
  for (let i = 0; i < hulls.length; i++)
    for (let j = i + 1; j < hulls.length; j++) {
      const a = hulls[i];
      const b = hulls[j];
      if (penetration(a.hull, b.hull) <= 0.5) continue;
      const interpenetrate = a.box.x0 < b.box.x1 - 1e-6 && b.box.x0 < a.box.x1 - 1e-6 && a.box.y0 < b.box.y1 - 1e-6 && b.box.y0 < a.box.y1 - 1e-6 && a.box.z0 < b.box.z1 - 1e-6 && b.box.z0 < a.box.z1 - 1e-6;
      if (interpenetrate) continue;
      const xs = [...a.hull, ...b.hull].map((p) => p[0]);
      const ys = [...a.hull, ...b.hull].map((p) => p[1]);
      const xLow = Math.max(Math.min(...a.hull.map((p) => p[0])), Math.min(...b.hull.map((p) => p[0])));
      const xHigh = Math.min(Math.max(...a.hull.map((p) => p[0])), Math.max(...b.hull.map((p) => p[0])));
      const yLow = Math.max(Math.min(...a.hull.map((p) => p[1])), Math.min(...b.hull.map((p) => p[1])));
      const yHigh = Math.min(Math.max(...a.hull.map((p) => p[1])), Math.max(...b.hull.map((p) => p[1])));
      void xs;
      void ys;
      for (let u = 1; u <= 6; u++)
        for (let v = 1; v <= 6; v++) {
          const p: Xy = [xLow + ((xHigh - xLow) * u) / 7, yLow + ((yHigh - yLow) * v) / 7];
          if (!inside(a.hull, p) || !inside(b.hull, p)) continue;
          const ground = floorPoint(layout, p[0], p[1]);
          const ta = hitsAlong(layout, a.box, ground);
          const tb = hitsAlong(layout, b.box, ground);
          if (ta === null || tb === null) continue;
          const [farther, nearer] = ta[1] < tb[0] - 1e-9 ? [a, b] : tb[1] < ta[0] - 1e-9 ? [b, a] : [null, null];
          if (farther === null || nearer === null) continue;
          if ((at.get(farther.object) ?? 0) > (at.get(nearer.object) ?? 0)) wrong.push(`${describe(farther.object)} is drawn after ${describe(nearer.object)}`);
        }
    }
  return [...new Set(wrong)];
}

const busy = () => inStates({ gwart: "coned_off", dinesh: "working", erlich: "needs_you", gabe: "in_review", russ: "away" });
const angles = [...Array.from({ length: 33 }, (_, i) => i / 8), 0.41, 2.77, -1, 4.6];

test("at every angle a thing nearer to the viewer is drawn after a thing it can cover: no pair whose outlines on screen overlap by more than half a pixel is the wrong way round, and the order has no cycle", () => {
  for (const scene of [sceneOf(showPack, calm()), sceneOf(showPack, busy())])
    for (const [w, h] of [[1440, 900], [375, 337]] as const)
      for (const turns of angles) {
        const layout = stage(w, h, fitCamera(plan, turns));
        const { order, cycles } = depthOrder(layout, scene.objects);
        assert.equal(cycles, 0, `a cycle at ${turns} quarter turns, ${w}x${h}`);
        assert.deepEqual(occlusionFaults(layout, order), [], `rotation of ${turns} quarter turns, ${w}x${h}`);
      }
});

test("the oracle can fail: a plain sort by depth is wrong at several pairs, and so is the floor study's order at the fit", () => {
  const scene = sceneOf(showPack, calm());
  const layout = stage(1440, 900, fitCamera(plan, 0.41));
  const plainSort = [...scene.objects].sort((a, b) => project(layout, a.kx, a.ky)[1] + a.bias - (project(layout, b.kx, b.ky)[1] + b.bias));
  assert.ok(occlusionFaults(layout, plainSort).length > 3);
  const flat = stage(1440, 900, fitCamera(plan, 1));
  const plainFlat = [...scene.objects].sort((a, b) => project(flat, a.kx, a.ky)[1] + a.bias - (project(flat, b.kx, b.ky)[1] + b.bias));
  assert.ok(occlusionFaults(flat, plainFlat).some((fault) => fault.includes("pend")), "a plain sort hides a pendant lamp behind the table under it at a quarter turn");
});

test("a pendant lamp or the neon sign hangs over the table under it at every turn, and is drawn after it", () => {
  const scene = sceneOf(showPack, calm());
  for (const turns of [0, 1, 2, 3, 0.5, 1.5, 2.5, 3.5]) {
    const layout = stage(1440, 900, fitCamera(plan, turns));
    const order = drawOrder(layout, scene.objects);
    const index = (object: Scenery) => order.indexOf(object);
    const tables = scene.objects.filter((object) => object.kind === "table");
    for (const hung of scene.objects.filter((object) => object.kind === "model" && (object.model === "pend" || object.model === "neon")))
      for (const table of tables) {
        const touching = hung.foot.x0 < table.foot.x1 && hung.foot.x1 > table.foot.x0 && hung.foot.y0 < table.foot.y1 && hung.foot.y1 > table.foot.y0;
        if (touching) assert.ok(index(hung) > index(table), `${describe(hung)} is over ${describe(table)} at ${turns} quarter turns`);
      }
  }
  const pendants = scene.objects.filter((object) => object.kind === "model" && object.model === "pend");
  assert.equal(pendants.length, 3);
});

test("the rule is kept for every pair that matters: wherever two outlines overlap on screen, the order obeys the axis verdict and then the height rule, so the pruning left out nothing that the rule would have asked for", () => {
  const edge = (value: number): -1 | 0 | 1 => (value > 1e-6 ? 1 : value < -1e-6 ? -1 : 0);
  for (const scene of [sceneOf(showPack, calm()), sceneOf(showPack, busy())])
    for (const [w, h] of [[1440, 900], [375, 337]] as const)
      for (const turns of angles) {
        const layout = stage(w, h, fitCamera(plan, turns));
        const order = drawOrder(layout, scene.objects);
        const at = new Map(order.map((object, i) => [object, i]));
        const sx = edge(layout.s);
        const sy = edge(layout.c);
        const broken: string[] = [];
        for (const a of order)
          for (const b of order) {
            if (a === b || penetration(hullOf(layout, boxOf(a)), hullOf(layout, boxOf(b))) <= 0.5) continue;
            const across = sx === 0 ? 0 : a.foot.x1 <= b.foot.x0 + 1e-6 ? sx : b.foot.x1 <= a.foot.x0 + 1e-6 ? -sx : null;
            const down = sy === 0 ? 0 : a.foot.y1 <= b.foot.y0 + 1e-6 ? sy : b.foot.y1 <= a.foot.y0 + 1e-6 ? -sy : null;
            const verdict = across === null || across === 0 ? down : down === null || down === 0 ? across : across === down ? across : 0;
            const follows = verdict !== null && verdict !== 0 ? verdict < 0 : a.low >= b.high;
            if (follows && (at.get(a) as number) < (at.get(b) as number)) broken.push(`${describe(a)} before ${describe(b)}`);
          }
        assert.deepEqual(broken.slice(0, 3), [], `${broken.length} pairs broken at ${turns} quarter turns, ${w}x${h}`);
      }
});

test("every prop stands on the floor of the office, and has a footprint of its own size around its place", () => {
  const scene = sceneOf(showPack, calm());
  const props = scene.objects.filter((object) => object.kind === "model" || object.kind === "table");
  assert.equal(props.length, showPack.art.props.length + (spareSeats.length + roster.length) * 2);
  for (const object of props) {
    const [wd, dd] = object.kind === "table" ? object.size : SIZES[object.model];
    near(object.foot.x1 - object.foot.x0, wd / 8, `${describe(object)} width`);
    near(object.foot.y1 - object.foot.y0, dd / 8, `${describe(object)} depth`);
    near((object.foot.x0 + object.foot.x1) / 2, object.x, `${describe(object)} x`);
    near((object.foot.y0 + object.foot.y1) / 2, object.y, `${describe(object)} y`);
    assert.ok(object.foot.x0 >= -0.01 && object.foot.x1 <= scene.plan.w + 0.01 && object.foot.y0 >= -0.01 && object.foot.y1 <= scene.plan.h + 0.01, `${describe(object)} is inside the office`);
  }
});

test("the size table is the size of every model the drawer builds, in both themes", () => {
  for (const theme of ["night", "day"] as Theme[]) {
    const models = modelsOf(showPack.art, theme);
    for (const [name, [wd, dd, hd]] of Object.entries(SIZES) as [ModelName, [number, number, number]][]) assert.deepEqual([models[name].wd, models[name].dd, models[name].hd], [wd, dd, hd], `${theme} ${name}`);
    const table = models.table(48, 20, 0);
    assert.deepEqual([table.wd, table.dd, table.hd], [48, 20, 5]);
    assert.equal(models.table(48, 20, 0), table, "a table is built once");
    assert.notEqual(models.table(48, 20, 1), table);
  }
});

test("a prop made for the night is not the one made for the day, and a prop with no colour of the theme is the same in both", () => {
  const night = modelsOf(showPack.art, "night");
  const day = modelsOf(showPack.art, "day");
  for (const name of ["neon", "pong", "stoolW", "pend", "sofaD", "desk"] as ModelName[]) assert.notDeepEqual(night[name].vox, day[name].vox, name);
  for (const name of ["plant", "fridge", "serve", "arcade", "pod", "crate", "cone", "beanSmall"] as ModelName[]) assert.deepEqual(night[name].vox, day[name].vox, name);
});

test("a tag stays on its desk's head at every turn, and at the fit it stays inside the stage", () => {
  for (const r of [0, 1, 2, 3, 0.37]) {
    for (const [w, h] of sizes) {
      const layout = stage(w, h, fitCamera(plan, r));
      const view = inStates({ dinesh: "needs_you", gwart: "coned_off", laurie: "needs_you" });
      for (const tag of tagsOf(showPack, view, layout)) {
        const [hx, hy] = project(layout, tag.at[0] + 1, tag.at[1] - 0.5, FIGURE_HEIGHT);
        assert.ok(Math.abs(tag.x - Math.min(Math.max(hx, TAG_EDGE), Math.max(TAG_EDGE, w - TAG_EDGE))) < 1e-9, `${tag.personaId} x at r ${r} ${w}`);
        assert.ok(tag.y >= TAG_EDGE && tag.y <= Math.max(TAG_EDGE, h), `${tag.personaId} y at r ${r} ${w}`);
        assert.equal(tag.off, false);
        assert.equal(tag.free, false);
      }
    }
  }
});

test("zoomed in on a room at any quarter turn, no two visible tags sit on one spot, and each sits on its desk's head", () => {
  for (const r of [0, 1, 2, 3])
    for (const [w, h] of sizes) {
      const fitted = stage(w, h, fitCamera(plan, r));
      for (const room of showPack.rooms) {
        const [cx, cy] = project(fitted, room.rect.x + room.rect.w / 2, room.rect.y + room.rect.h / 2);
        const layout = stage(w, h, zoomAt(plan, fitted, 3, cx, cy));
        const tags = tagsOf(showPack, calm(), layout).filter((tag) => !tag.off);
        const spots = tags.map((tag) => `${Math.round(tag.x)},${Math.round(tag.y)}`);
        assert.equal(new Set(spots).size, spots.length, `${room.id} at r ${r} ${w}x${h}`);
        for (const tag of tags) near(tag.x, project(layout, tag.at[0] + 1, tag.at[1] - 0.5, FIGURE_HEIGHT)[0], `${tag.personaId} x`);
      }
    }
});

test("in the middle of a turn a tag is where the shown floor draws its desk, and whether it is off, free or a pill is decided by the floor it is turning to", () => {
  const target = stage(1000, 760, fitCamera(plan, 1));
  const view = inStates({ dinesh: "needs_you" });
  const settled = tagsOf(showPack, view, target);
  for (const r of [0, 0.25, 0.5, 0.9]) {
    const shown = stage(1000, 760, fitCamera(plan, r));
    const gliding = tagsOf(showPack, view, target, null, shown);
    gliding.forEach((tag, i) => {
      const [hx] = project(shown, tag.at[0] + 1, tag.at[1] - 0.5, FIGURE_HEIGHT);
      near(tag.x, hx, `${tag.personaId} x at ${r}`);
      assert.equal(tag.free, true, "a tag glides free of the stage edges");
      assert.equal(tag.level, settled[i].level, `${tag.personaId} level`);
      assert.equal(tag.off, settled[i].off, `${tag.personaId} off`);
    });
  }
  assert.equal(tagsOf(showPack, view, target, null, target).some((tag) => tag.free), false);
});

test("the room labels sit at the lower left of their room as it is on screen, at every quarter turn, and never run past the stage", () => {
  for (const r of [0, 1, 2, 3])
    for (const [w, h] of sizes) {
      const layout = stage(w, h, fitCamera(plan, r));
      for (const tag of roomTagsOf(showPack, calm(), layout)) {
        const room = showPack.rooms.find((candidate) => candidate.id === tag.id)!.rect;
        assert.ok(tag.x + tag.width <= w + 1e-6, `${tag.id} at r ${r} ${w}: ${tag.x}+${tag.width}`);
        if (tag.id === "stealth-garage") continue;
        const corners = [[room.x, room.y], [room.x + room.w, room.y], [room.x, room.y + room.h], [room.x + room.w, room.y + room.h]].map(([x, y]) => project(layout, x, y));
        const left = Math.min(...corners.map((corner) => corner[0]));
        const bottom = Math.max(...corners.map((corner) => corner[1]));
        assert.ok(Math.abs(tag.x - 4 - left) < layout.scale * 0.2 + 1e-6, `${tag.id} left at r ${r}: ${tag.x - 4} vs ${left}`);
        assert.ok(Math.abs(tag.y + 28 - bottom) < layout.scale * 0.2 + 1e-6, `${tag.id} bottom at r ${r}`);
        near(tag.width, Math.max(0, Math.min((room.w * Math.abs(layout.c) + room.h * Math.abs(layout.s)) * layout.scale - 6, w - tag.x)), `${tag.id} width at r ${r}`);
      }
    }
});

test("the garage's label stays near the lower right of the garage as it is on screen, whichever way the floor is turned", () => {
  for (const r of [0, 1, 2, 3]) {
    const layout = stage(1440, 900, fitCamera(plan, r));
    const label = roomTagsOf(showPack, calm(), layout).find((tag) => tag.id === "stealth-garage")!;
    const garage = showPack.rooms.find((room) => room.id === "stealth-garage")!.rect;
    const corners = [[garage.x, garage.y], [garage.x + garage.w, garage.y], [garage.x, garage.y + garage.h], [garage.x + garage.w, garage.y + garage.h]].map(([x, y]) => project(layout, x, y));
    const bottom = Math.max(...corners.map((corner) => corner[1]));
    const right = Math.max(...corners.map((corner) => corner[0]));
    assert.ok(Math.abs(label.y + 28 - bottom) < layout.scale * 0.2, `bottom at r ${r}`);
    assert.ok(label.x - 4 < right && label.x - 4 > right - 4 * layout.scale, `right at r ${r}: ${label.x - 4} against ${right}`);
  }
});

test("the things of the office are you, the cone, the console, the lamp, the usage stack, the wall and the circle, each in its room", () => {
  const things = thingsOf(showPack);
  assert.deepEqual(things.map((thing) => thing.id), ["you", "cone", "console", "lamp", "stack", "wall", "circle"]);
  const room = (id: string) => things.find((thing) => thing.id === id)!.room;
  assert.equal(room("you"), "office");
  assert.equal(room("cone"), "office");
  assert.equal(room("console"), "office");
  assert.equal(room("lamp"), "office");
  assert.equal(room("stack"), "pitch-deck");
  assert.equal(room("circle"), "conjoined-triangles");
  assert.deepEqual(things.filter((thing) => thing.back).map((thing) => thing.id), ["wall"]);
  for (const thing of things) assert.ok(thing.high >= thing.low, thing.id);
});

test("a fixture is a scene object at its spec's place and height, drawn with the rest and skipped by the office", () => {
  const scene = sceneOf(showPack, warned());
  const fixtures = scene.objects.flatMap((object) => (object.kind === "fixture" ? [object] : []));
  assert.deepEqual(fixtures.map((object) => object.id), showPack.art.fixtures.map((spec) => spec.id));
  for (const spec of showPack.art.fixtures) {
    const object = fixtures.find((candidate) => candidate.id === spec.id)!;
    assert.deepEqual([object.x, object.y, object.zb], [spec.at[0], spec.at[1], spec.zb]);
    assert.deepEqual([object.kx, object.ky], spec.key ?? spec.at);
    assert.ok(object.high > object.low);
  }
  const layout = stage(1000, 760);
  assert.equal(drawOrder(layout, scene.objects).filter((object) => object.kind === "fixture").length, fixtures.length);
});

test("the usage stack is left out of the scene while the usage is unknown or has no warning, and stands once the CLI reports a number", () => {
  const stackIn = (view: ReturnType<typeof calm>) => sceneOf(showPack, view).objects.some((object) => object.kind === "fixture" && object.id === "stack");
  assert.equal(stackIn(calm()), false);
  assert.equal(stackIn(warned()), true);
});

test("the cone in the office and the usage stack in the Pitch deck stand a tile or more from the doorways and the two tiles inside each, every desk, chair, figure and plant, and the walkways", () => {
  type Box = { x0: number; y0: number; x1: number; y1: number };
  const apart = (a: Box, b: Box) => Math.hypot(Math.max(0, a.x0 - b.x1, b.x0 - a.x1), Math.max(0, a.y0 - b.y1, b.y0 - a.y1));
  const within = (box: Box, room: Rect) => box.x0 >= room.x && box.x1 <= room.x + room.w && box.y0 >= room.y && box.y1 <= room.y + room.h;
  const inside = 2;
  const scene = sceneOf(showPack, warned());
  const walks = showPack.art.walks.map(({ rect }): Box => ({ x0: rect.x, y0: rect.y, x1: rect.x + rect.w, y1: rect.y + rect.h }));
  const things = scene.objects.flatMap((object) => object.kind === "fixture" && (object.id === "cone" || object.id === "stack") ? [{ id: object.id, foot: object.foot }] : []);
  const rooms: Record<string, RoomId> = { cone: "office", stack: "pitch-deck" };
  assert.deepEqual(things.map((thing) => thing.id), ["cone", "stack"]);
  for (const thing of things) {
    const room = showPack.rooms.find((candidate) => candidate.id === rooms[thing.id])!.rect;
    assert.ok(within(thing.foot, room), `${thing.id} is inside ${rooms[thing.id]}`);
    const doorways = showPack.art.walls
      .filter((wall) => wall.room === rooms[thing.id])
      .flatMap((wall) =>
        wall.gaps.map(([a, b]): Box => {
          if (wall.side === "N") return { x0: room.x + a, y0: room.y, x1: room.x + b, y1: room.y + inside };
          if (wall.side === "S") return { x0: room.x + a, y0: room.y + room.h - inside, x1: room.x + b, y1: room.y + room.h };
          if (wall.side === "W") return { x0: room.x, y0: room.y + a, x1: room.x + inside, y1: room.y + b };
          return { x0: room.x + room.w - inside, y0: room.y + a, x1: room.x + room.w, y1: room.y + b };
        }),
      );
    assert.equal(doorways.length, 2, rooms[thing.id]);
    const furniture = scene.objects.filter((object) => (object.kind === "model" || object.kind === "figure" || object.kind === "monitor") && within(object.foot, room));
    assert.ok(furniture.some((object) => object.kind === "model" && object.model === "desk"), `${rooms[thing.id]} has its desk`);
    const near = [...doorways.map((box, k) => [`doorway ${k}`, box] as const), ...furniture.map((object) => [object.kind === "model" ? object.model : object.kind, object.foot] as const), ...walks.map((box, k) => [`walk ${k}`, box] as const)];
    for (const [what, box] of near) assert.ok(apart(thing.foot, box) >= 1, `${thing.id}: the ${what} is ${apart(thing.foot, box).toFixed(2)} tiles away`);
  }
});

test("the box of a thing is the screen rectangle around its footprint between two heights", () => {
  const layout = stage(1000, 760);
  for (const thing of thingsOf(showPack)) {
    const box = thingBox(layout, thing.foot, thing.low, thing.high);
    assert.ok(box.w >= 0 && box.h >= 0, thing.id);
    const [x, y] = project(layout, thing.centre[0], thing.centre[1], thing.centre[2]);
    assert.ok(x >= box.x - 1e-9 && x <= box.x + box.w + 1e-9 && y >= box.y - 1e-9 && y <= box.y + box.h + 1e-9, `${thing.id} centre inside its box`);
  }
  const foot = { x0: 2, y0: 3, x1: 4, y1: 5 };
  const flat = thingBox(layout, foot, 0, 0);
  const tall = thingBox(layout, foot, 0, 10);
  near(tall.w, flat.w, "height keeps the width at no turn");
  assert.ok(tall.h > flat.h);
  assert.ok(tall.y < flat.y);
});

test("the wall is shown only while the north wall faces the viewer, and every other thing always is", () => {
  const things = thingsOf(showPack);
  const wall = things.find((thing) => thing.id === "wall")!;
  for (const r of [0, 1, 2, 3]) {
    const layout = stage(1000, 760, fitCamera(plan, r));
    assert.equal(shownThing(layout, wall), facing(layout, "N"), `r ${r}`);
    for (const thing of things.filter((candidate) => candidate.id !== "wall")) assert.equal(shownThing(layout, thing), true, `${thing.id} at r ${r}`);
  }
  const hidden = [0, 1, 2, 3].filter((r) => !shownThing(stage(1000, 760, fitCamera(plan, r)), wall));
  assert.ok(hidden.length > 0 && hidden.length < 4);
});

test("the circle is the middle of the Always Blue spots, and a point is in it up to the radius", () => {
  const spots = showPack.leisure.filter((spot) => spot.circle !== undefined);
  assert.ok(spots.length > 0);
  const middle = circleOf(showPack)!;
  near(middle[0], spots.reduce((sum, spot) => sum + spot.at[0], 0) / spots.length, "x");
  near(middle[1], spots.reduce((sum, spot) => sum + spot.at[1], 0) / spots.length, "y");
  assert.equal(inCircle(showPack, middle[0], middle[1]), true);
  assert.equal(inCircle(showPack, middle[0] + CIRCLE_RADIUS - 0.01, middle[1]), true);
  assert.equal(inCircle(showPack, middle[0] + CIRCLE_RADIUS + 0.01, middle[1]), false);
  assert.equal(inCircle(showPack, 0, 0), false);
  const bare = { ...showPack, leisure: showPack.leisure.filter((spot) => spot.circle === undefined) };
  assert.equal(circleOf(bare), null);
  assert.equal(inCircle(bare, middle[0], middle[1]), false);
  assert.equal(thingsOf(bare).some((thing) => thing.id === "circle"), false);
});

test("a point on the floor is in the first room whose rectangle holds it, and outside every room it is in none", () => {
  for (const room of showPack.rooms) {
    const { rect } = room;
    const [x, y] = [rect.x + rect.w / 2, rect.y + rect.h / 2];
    const found = roomAt(showPack, x, y);
    assert.equal(found, showPack.rooms.find((candidate) => x >= candidate.rect.x && x <= candidate.rect.x + candidate.rect.w && y >= candidate.rect.y && y <= candidate.rect.y + candidate.rect.h)!.id);
  }
  assert.equal(roomAt(showPack, -5, -5), null);
  assert.equal(roomAt(showPack, plan.w + 5, plan.h + 5), null);
  const owner = showPack.rooms.find((room) => room.id === "office")!;
  assert.equal(roomAt(showPack, owner.rect.x + 0.1, owner.rect.y + 0.1), "office");
});

test("a folder lies on the reviewer's own desk on the right, clear of every desk prop, and changes the scene signature", () => {
  const people = team("gilfoyle\tGilfoyle\treviewer\ndinesh\tDinesh\tbuilder\n");
  const idle = floorOf(inputOf({ roster: people }));
  const busy = floorOf(inputOf({ roster: people, tasks: [task("t1", { state: "verifying", persona_id: "dinesh" })], rooms: [room("w", { parties: [{ id: "gilfoyle", name: "Gilfoyle", role: "reviewer" }] })] }));
  const folders = (view: typeof idle) => sceneOf(showPack, view).objects.flatMap((object) => (object.kind === "model" && object.model === "folder" ? [object] : []));
  assert.equal(folders(idle).length, 0);
  const [folder] = folders(busy);
  const [x, y] = busy.desks.find((desk) => desk.personaId === "gilfoyle")!.seat!.at;
  assert.deepEqual(folder.foot, { x0: x + 1.5, y0: y + 0.625, x1: x + 2, y1: y + 1 });
  for (const slot of slotsOf(["plant", "mug", "lamp", "books"], [x, y])) {
    const prop = footOf(slot.x, slot.y, PROP_WIDTH, PROP_DEPTH);
    assert.ok(prop.x1 <= folder.foot.x0 || prop.y1 <= folder.foot.y0 || prop.y0 >= folder.foot.y1, slot.id);
  }
  assert.notEqual(sceneSignature(idle), sceneSignature(busy));
});
