import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Show } from "./floorcelebrate.ts";
import { cheerPose, cheerers, CHEER_FLIP_MS, fishbowlCentre, figureSpot, GLANCE_RADIUS, glancers, lookers, MAX_GLANCERS, MAX_LOOKERS, planFx, planned, quiet, SIREN_RADIUS, sirenSpot, withEffects } from "./floorglance.ts";
import { SIREN_SIZE } from "./floorfxdraw.ts";
import { floorOf, type FloorView } from "./floormodel.ts";
import { officeOf } from "./flooroffice.ts";
import { depthOrder, fitCamera, layoutOf, planOf, sceneOf, type Layout, type SceneObject } from "./floorscene.ts";
import { showPack } from "./pack.ts";
import { room, task, inputOf, team } from "./testing/floorkit.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const plan = planOf(showPack);
const view = floorOf(inputOf({ roster }));
const none = new Set<string>();
const layoutAt = (r: number): Layout => layoutOf(plan, 1000, 760, { ...fitCamera(plan), r });
const show = (extra: Partial<Show>): Show => ({ ship: null, pending: false, sirens: [], heads: null, ...extra });
const withDesk = (id: string, change: Partial<FloorView["desks"][number]>): FloorView => ({ ...view, desks: view.desks.map((desk) => (desk.personaId === id ? { ...desk, ...change } : desk)) });
const figureOf = (objects: SceneObject[], id: string) => objects.find((object) => object.kind === "figure" && object.personaId === id) as Extract<SceneObject, { kind: "figure" }>;

test("the people who glance at the Fishbowl are seated bullpen people within sixteen tiles, nearest first, never more than eight, never the ones going there", () => {
  const all = glancers(view, showPack, none, none);
  assert.ok(all.size > 0 && all.size <= MAX_GLANCERS);
  const centre = fishbowlCentre(showPack);
  const bullpen = new Set(view.desks.filter((desk) => desk.room === "stealth-garage").map((desk) => desk.personaId));
  let last = 0;
  for (const id of all.keys()) {
    assert.ok(bullpen.has(id), `${id} is in the bullpen`);
    const spot = figureSpot(view.desks.find((desk) => desk.personaId === id)!.at!);
    const distance = Math.hypot(spot[0] - centre[0], spot[1] - centre[1]);
    assert.ok(distance <= GLANCE_RADIUS && distance >= last, `${id} at ${distance}`);
    last = distance;
  }
  const going = glancers(view, showPack, new Set(all.keys()), none);
  for (const id of all.keys()) assert.equal(going.has(id), false, "the people called to the war room are not onlookers");
});

test("nobody in the pitch deck, a booth or the lounge glances: the bullpen only", () => {
  const ids = [...glancers(view, showPack, none, none).keys()];
  for (const id of ids) assert.equal(view.desks.find((desk) => desk.personaId === id)!.room, "stealth-garage");
  assert.equal(ids.includes("erlich"), false);
  assert.equal(ids.includes("gilfoyle"), false);
});

test("a person who walks, is on a break or is carried does not glance, and nor does one already at the war room", () => {
  const [first] = glancers(view, showPack, none, none).keys();
  assert.equal(glancers(view, showPack, none, new Set([first])).has(first), false);
  assert.equal(glancers(withDesk(first, { atWarRoom: true }), showPack, none, none).has(first), false);
  assert.equal(glancers(withDesk(first, { at: null, room: null }), showPack, none, none).has(first), false);
});

test("the turn is the quarter turn towards the Fishbowl, in world axes: a person west of it turns to +x, one east of it to -x, one north of it keeps facing +y", () => {
  const west = glancers(withDesk("dinesh", { at: [9.8, 21.9] }), showPack, none, none).get("dinesh");
  assert.equal(west, 3, "the Fishbowl is to the +x side");
  const east = glancers(withDesk("dinesh", { at: [17.8, 21.9] }), showPack, none, none);
  assert.equal(east.get("dinesh"), 1);
  assert.equal(glancers(view, showPack, none, none).get("richard"), 0, "the bullpen already faces south, towards the Fishbowl");
});

test("onlookers choose by distance and then by id, so the same floor always gives the same people", () => {
  const a = [...glancers(view, showPack, none, none)];
  const b = [...glancers({ ...view, desks: [...view.desks].reverse() }, showPack, none, none)];
  assert.deepEqual(a, b);
});

test("the siren's lookers are the three nearest seated people within nine tiles, not the one with the siren, facing it", () => {
  const dinesh = view.desks.find((desk) => desk.personaId === "dinesh")!;
  const spot = sirenSpot(dinesh.at!);
  const looking = lookers(view, spot, "dinesh", none);
  assert.ok(looking.size > 0 && looking.size <= MAX_LOOKERS);
  assert.equal(looking.has("dinesh"), false);
  for (const id of looking.keys()) {
    const at = figureSpot(view.desks.find((desk) => desk.personaId === id)!.at!);
    assert.ok(Math.hypot(at[0] - spot[0], at[1] - spot[1]) <= SIREN_RADIUS);
  }
  const eastNeighbour = [...looking].find(([id]) => id === "jared");
  assert.equal(eastNeighbour?.[1], 1, "the person to the east turns west, towards the siren");
});

test("people who are away do not look at a siren either", () => {
  const dinesh = view.desks.find((desk) => desk.personaId === "dinesh")!;
  const looking = lookers(view, sirenSpot(dinesh.at!), "dinesh", none);
  const [first] = looking.keys();
  assert.equal(lookers(view, sirenSpot(dinesh.at!), "dinesh", new Set([first])).has(first), false);
});

test("cheering is for the seated people of the pitch deck and the bullpen, not the ones who need you, are coned off, are away or are at the war room", () => {
  const all = cheerers(view, none);
  assert.ok(all.has("erlich") && all.has("richard") && all.has("dinesh"));
  assert.equal(all.has("gilfoyle"), false, "a booth is not the pitch deck or the bullpen");
  assert.equal(cheerers(withDesk("richard", { state: { kind: "needs_you" } }), none).has("richard"), false);
  assert.equal(cheerers(withDesk("richard", { state: { kind: "coned_off", task: { id: "t1", title: "T" }, reason: "r" } }), none).has("richard"), false);
  assert.equal(cheerers(withDesk("richard", { atWarRoom: true }), none).has("richard"), false);
  assert.equal(cheerers(view, new Set(["richard"])).has("richard"), false);
});

test("the cheer is the done pose, two frames flipping every half second and a person's own phase apart: under three changes a second", () => {
  assert.equal(CHEER_FLIP_MS, 500);
  assert.equal(cheerPose(0, 0), "done0");
  assert.equal(cheerPose(499, 0), "done0");
  assert.equal(cheerPose(500, 0), "done1");
  assert.equal(cheerPose(0, 1), "done1");
  assert.equal(cheerPose(1000, 0), "done0");
  assert.ok(1000 / CHEER_FLIP_MS <= 3);
});

test("with nothing showing the plan is quiet and the scene is handed back untouched", () => {
  const scene = sceneOf(showPack, view);
  assert.equal(planned(quiet), false);
  assert.equal(withEffects(scene, quiet), scene);
  const idle = planFx(showPack, view, show({}), none);
  assert.equal(planned(idle), false);
  assert.equal(withEffects(scene, idle), scene);
});

test("a celebration poses the cheerers in the done pose with no state of their own, and touches no one else and nothing else", () => {
  const scene = sceneOf(showPack, view);
  const untouched = JSON.stringify(scene);
  const posed = planFx(showPack, view, show({ ship: { id: "a", age: 600 } }), none);
  const result = withEffects(scene, posed);
  assert.notEqual(result, scene);
  assert.equal(result.objects.length, scene.objects.length, "no object is added: the confetti is drawn over the scene");
  for (const id of cheerers(view, none)) {
    const figure = figureOf(result.objects, id);
    assert.equal(figure.state, null);
    assert.equal(figure.pose, cheerPose(600, figure.phase));
  }
  const before = figureOf(scene.objects, "gilfoyle");
  assert.equal(figureOf(result.objects, "gilfoyle"), before, "the booth person is the very same object");
  scene.objects.forEach((object, i) => {
    if (object.kind !== "figure" || object.personaId === null || !cheerers(view, none).has(object.personaId)) assert.equal(result.objects[i], object);
  });
  assert.equal(JSON.stringify(scene), untouched, "the source scene is never changed");
});

test("heads turn only the glancers, and the turn changes the figure's footprint as a walker's does", () => {
  const scene = sceneOf(showPack, view);
  const moved = withDesk("dinesh", { at: [9.8, 21.9] });
  const sceneMoved = sceneOf(showPack, moved);
  const result = withEffects(sceneMoved, planFx(showPack, moved, show({ heads: { id: "h", away: ["gilfoyle"], age: 100 } }), none));
  const turned = figureOf(result.objects, "dinesh");
  assert.equal(turned.facing, 3);
  assert.equal(turned.foot.x1 - turned.foot.x0, 7 / 8, "a sideways figure is seven wide and eight deep");
  assert.equal(figureOf(sceneMoved.objects, "dinesh").facing, undefined);
  assert.equal(figureOf(result.objects, "erlich"), figureOf(sceneMoved.objects, "erlich"));
  assert.equal(scene.objects.length, result.objects.length);
});

test("the heads show turns no one who is called to the war room, and only the notice marks of the onlookers are listed", () => {
  const onlookers = [...glancers(view, showPack, none, none).keys()];
  const planned = planFx(showPack, view, show({ heads: { id: "h", away: [onlookers[0]], age: 0 } }), none);
  assert.equal(planned.turns.has(onlookers[0]), false);
  assert.equal(planned.notices.length, planned.turns.size);
});

test("a siren stands on the cone of a coned-off person and on the desk of one who is not, and it is there only while the show lists it", () => {
  const coned = withDesk("dinesh", { state: { kind: "coned_off", task: { id: "t1", title: "T" }, reason: "r" } });
  const sceneConed = sceneOf(showPack, coned);
  const lamp = (scene: ReturnType<typeof sceneOf>, v: FloorView) => withEffects(scene, planFx(showPack, v, show({ sirens: [{ id: "s", personaId: "dinesh", age: 100 }] }), none)).objects.filter((object) => object.kind === "siren");
  const [onCone] = lamp(sceneConed, coned);
  const cone = sceneConed.objects.find((object) => object.kind === "cone")!;
  assert.equal(onCone.x, cone.x);
  assert.equal(onCone.y, cone.y);
  assert.equal(onCone.zb, cone.high, "on top of the cone");
  const [onDesk] = lamp(sceneOf(showPack, view), view);
  assert.equal(onDesk.zb, 6, "on the desk top");
  assert.equal(onDesk.high - onDesk.low, SIREN_SIZE[2]);
  assert.equal(sceneConed.objects.some((object) => object.kind === "siren"), false, "the base scene has no siren");
  assert.equal(withEffects(sceneConed, planFx(showPack, coned, show({}), none)).objects.some((object) => object.kind === "siren"), false);
});

test("no siren for a person who is not seated at a desk, and the others do not look at nothing", () => {
  const away = withDesk("dinesh", { at: null, room: null });
  const result = planFx(showPack, away, show({ sirens: [{ id: "s", personaId: "dinesh", age: 0 }] }), none);
  assert.equal(result.sirens.length, 0);
  assert.equal(result.turns.size, 0);
  assert.equal(planFx(showPack, view, show({ sirens: [{ id: "s", personaId: "nobody", age: 0 }] }), none).sirens.length, 0);
  assert.equal(planFx(showPack, withDesk("dinesh", { atWarRoom: true }), show({ sirens: [{ id: "s", personaId: "dinesh", age: 0 }] }), none).sirens.length, 0);
});

test("the siren turns its nearest neighbours towards it and the figures' footprints follow the turn", () => {
  const result = withEffects(sceneOf(showPack, view), planFx(showPack, view, show({ sirens: [{ id: "s", personaId: "dinesh", age: 0 }] }), none));
  const jared = figureOf(result.objects, "jared");
  assert.equal(jared.facing, 1);
  assert.equal(jared.foot.x1 - jared.foot.x0, 7 / 8);
});

test("a person with a siren and a war room glance at once keeps the siren's turn, and a person who is both cheering and turned does both", () => {
  const both = planFx(showPack, view, show({ ship: { id: "a", age: 0 }, sirens: [{ id: "s", personaId: "dinesh", age: 0 }], heads: { id: "h", away: [], age: 0 } }), none);
  assert.ok(both.cheer.size > 0 && both.turns.size > 0 && both.sirens.length === 1);
  const jared = figureOf(withEffects(sceneOf(showPack, view), both).objects, "jared");
  assert.equal(jared.facing, 1);
  assert.equal(jared.state, null);
});

test("the depth sort stays whole with a siren and turned figures at all four quarter turns, and the siren is drawn after the desk it stands on and after the cone", () => {
  const coned = withDesk("dinesh", { state: { kind: "coned_off", task: { id: "t1", title: "T" }, reason: "r" } });
  const scene = withEffects(sceneOf(showPack, coned), planFx(showPack, coned, show({ ship: { id: "a", age: 0 }, heads: { id: "h", away: [], age: 0 }, sirens: [{ id: "s", personaId: "dinesh", age: 0 }] }), none));
  const baseline = sceneOf(showPack, coned);
  for (const r of [0, 1, 2, 3]) {
    const layout = layoutAt(r);
    const got = depthOrder(layout, scene.objects);
    assert.equal(got.cycles, depthOrder(layout, baseline.objects).cycles, `quarter ${r}: no cycle the plain scene did not have`);
    assert.equal(got.order.length, depthOrder(layout, baseline.objects).order.length + 1, `quarter ${r}: only the siren is added`);
    const index = new Map(got.order.map((object, i) => [object, i]));
    const siren = scene.objects.find((object) => object.kind === "siren")!;
    const cone = scene.objects.find((object) => object.kind === "cone")!;
    assert.ok(index.get(siren)! > index.get(cone)!, `quarter ${r}: the siren is above the cone`);
  }
});

test("the walk model and the office are the same with and without any effect: the siren and the turns are drawn, never walked around", () => {
  const before = JSON.stringify(officeOf(showPack));
  withEffects(sceneOf(showPack, view), planFx(showPack, view, show({ ship: { id: "a", age: 0 }, sirens: [{ id: "s", personaId: "dinesh", age: 0 }], heads: { id: "h", away: [], age: 0 } }), none));
  assert.equal(JSON.stringify(officeOf(showPack)), before);
  assert.equal(JSON.stringify(officeOf(showPack, view)), JSON.stringify(officeOf(showPack, view)));
});

test("a floor with a task and a room in it plans the same effects: a view with war room people at the Fishbowl still turns the others", () => {
  const busy = floorOf(inputOf({ roster, tasks: [task("t1", { persona_id: "dinesh", state: "active" })], rooms: [room("r1")] }));
  const result = planFx(showPack, busy, show({ heads: { id: "h", away: ["dinesh", "gilfoyle", "erlich"], age: 0 } }), none);
  assert.ok(result.turns.size > 0);
  for (const id of ["dinesh", "gilfoyle", "erlich"]) assert.equal(result.turns.has(id), false);
});

test("a person who needs you or is coned off is not an onlooker, so no mark sits under their bubble", () => {
  const [first] = glancers(view, showPack, none, none).keys();
  assert.equal(glancers(withDesk(first, { state: { kind: "needs_you" } }), showPack, none, none).has(first), false);
  assert.equal(glancers(withDesk(first, { state: { kind: "coned_off", task: { id: "t1", title: "T" }, reason: "r" } }), showPack, none, none).has(first), false);
});

test("people who are busy do not count against the eight onlookers: the next nearest take their places", () => {
  const near = view.desks.filter((desk) => desk.room === "stealth-garage").slice(0, 10);
  const crowded: FloorView = { ...view, desks: view.desks.map((desk) => ({ ...desk, at: near.some((n) => n.personaId === desk.personaId) ? ([10 + near.findIndex((n) => n.personaId === desk.personaId) * 0.5, 19.9] as [number, number]) : desk.at })) };
  const all = glancers(crowded, showPack, none, none);
  assert.equal(all.size, MAX_GLANCERS);
  const busy = new Set([...all.keys()].slice(0, 2));
  const rest = glancers(crowded, showPack, none, busy);
  assert.equal(rest.size, MAX_GLANCERS, "the cap is filled again by people who are free");
  for (const id of busy) assert.equal(rest.has(id), false);
});

test("people who are busy do not count against the three who look at a siren", () => {
  const dinesh = view.desks.find((desk) => desk.personaId === "dinesh")!;
  const spot = sirenSpot(dinesh.at!);
  const all = lookers(view, spot, "dinesh", none);
  assert.equal(all.size, MAX_LOOKERS);
  const busy = new Set([...all.keys()].slice(0, 2));
  const rest = lookers(view, spot, "dinesh", busy);
  assert.equal(rest.size, MAX_LOOKERS);
  for (const id of busy) assert.equal(rest.has(id), false);
});

test("the plan lists everyone it touches, cheerers and the ones who turn, and nobody else", () => {
  const planned = planFx(showPack, view, show({ ship: { id: "a", age: 0 }, sirens: [{ id: "s", personaId: "dinesh", age: 0 }] }), none);
  assert.deepEqual([...planned.touched].sort(), [...new Set([...planned.cheer, ...planned.turns.keys()])].sort());
  assert.equal(planned.touched.has("gilfoyle"), false);
  assert.equal(planFx(showPack, view, show({}), none).touched.size, 0);
});

test("the scene never holds a siren, and an office built from a scene that does is the same office", () => {
  const scene = sceneOf(showPack, view);
  assert.equal(scene.objects.some((object) => object.kind === "siren"), false);
  const lit = withEffects(scene, planFx(showPack, view, show({ sirens: [{ id: "s", personaId: "dinesh", age: 0 }] }), none));
  assert.equal(lit.objects.some((object) => object.kind === "siren"), true);
  assert.equal(JSON.stringify(officeOf(showPack, view, lit)), JSON.stringify(officeOf(showPack, view)));
});
