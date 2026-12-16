import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { depthOrder, fitCamera, layoutOf, planOf, roomTagsOf, sceneOf, tagsOf, type Scene, type SceneObject } from "./floorscene.ts";
import { byAttention, describeFloor, floorOf, warRoomPlaces, type Desk, type FloorView } from "./floormodel.ts";
import { detailsOf, selectionOf } from "./floornav.ts";
import { needsListOf } from "./floorneeds.ts";
import { describeFindings, findingsOf, turned } from "./floorwalk.ts";
import { showPack, type RoomId } from "./pack.ts";
import { approval, inputOf, room, run, spareSeats, task, team, type World } from "./testing/floorkit.ts";
const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const floor = (world: Partial<Omit<World, "roster">> = {}): FloorView => floorOf(inputOf({ roster, ...world }));
const deskOf = (view: FloorView, id: string): Desk => view.desks.find((desk) => desk.personaId === id)!;
const seats = showPack.warRoomSeats;
const live = (id = "r1") => room(id, { topic: "Who owns the limiter" });
const placeOf = (view: FloorView, id: string) => [deskOf(view, id).room, deskOf(view, id).at];
const figures = (scene: Scene) => scene.objects.filter((object): object is Extract<SceneObject, { kind: "figure" }> => object.kind === "figure" && object.personaId !== null);
const models = (scene: Scene, name: string) => scene.objects.filter((object) => object.kind === "model" && object.model === name);
const plan = planOf(showPack);

test("the pack seats party A, party B and the host at the Fishbowl's three north chairs, each exactly where a chair prop stands", () => {
  const places = [seats.partyA, seats.host, seats.partyB];
  for (const seat of places) assert.equal(seat.room, "fishbowl");
  const rect = showPack.rooms.find((candidate) => candidate.id === "fishbowl")!.rect;
  for (const seat of places) {
    const chair = showPack.art.props.find((prop) => prop.model === "chair" && Math.abs(prop.at[0] - (seat.at[0] + 1)) < 1e-9 && Math.abs(prop.at[1] - (seat.at[1] - 0.55)) < 1e-9);
    assert.ok(chair, `a chair stands under the seat at ${seat.at}`);
    assert.ok(seat.at[0] + 1 > rect.x && seat.at[0] + 1 < rect.x + rect.w && seat.at[1] > rect.y && seat.at[1] < rect.y + rect.h, "inside the Fishbowl");
  }
  assert.equal(new Set(places.map((seat) => seat.at.join())).size, 3);
  assert.ok(seats.partyA.at[0] < seats.host.at[0] && seats.host.at[0] < seats.partyB.at[0], "the host sits between the parties");
});

test("a live room seats its two parties and its host in the Fishbowl, and no one else moves", () => {
  const calm = floor();
  const view = floor({ rooms: [live()] });

  assert.deepEqual(placeOf(view, "dinesh"), ["fishbowl", seats.partyA.at]);
  assert.deepEqual(placeOf(view, "gilfoyle"), ["fishbowl", seats.partyB.at]);
  assert.deepEqual(placeOf(view, "erlich"), ["fishbowl", seats.host.at]);
  for (const id of ["dinesh", "gilfoyle", "erlich"]) {
    assert.equal(deskOf(view, id).atWarRoom, true, id);
    assert.deepEqual(deskOf(view, id).seat, deskOf(calm, id).seat, `${id} keeps their desk as their seat`);
  }
  for (const desk of view.desks.filter((candidate) => !["dinesh", "gilfoyle", "erlich"].includes(candidate.personaId))) {
    assert.equal(desk.atWarRoom, false, desk.personaId);
    assert.deepEqual([desk.room, desk.at], [deskOf(calm, desk.personaId).room, deskOf(calm, desk.personaId).at], desk.personaId);
  }
});

test("a deciding room seats them too", () => {
  const view = floor({ rooms: [room("r1", { state: "deciding" })] });

  assert.deepEqual(["dinesh", "gilfoyle", "erlich"].map((id) => deskOf(view, id).room), ["fishbowl", "fishbowl", "fishbowl"]);
});

test("a decided, closed or escalated room, or no room, puts everyone back at their desks at once", () => {
  const calm = floor();
  const home = (view: FloorView) => view.desks.map((desk) => [desk.personaId, desk.room, desk.at, desk.atWarRoom]);
  for (const state of ["decided", "closed", "escalated"] as const) {
    const view = floor({ rooms: [room("r1", { state, task_id: "t1", kind: "review_pingpong" })], tasks: [task("t1")] });
    assert.deepEqual(home(view), home(calm), state);
  }
  assert.deepEqual(home(floor({ rooms: [live()] })).filter((row) => row[3]).length, 3);
});

test("an owner room that is closed by the owner or sent to the owner is a need on the host's desk and is not drawn as a meeting", () => {
  const view = floor({ rooms: [room("r1", { state: "escalated", topic: "Tabs or spaces" })] });

  assert.equal(deskOf(view, "erlich").state.kind, "needs_you");
  assert.equal(deskOf(view, "erlich").atWarRoom, false);
  assert.equal(deskOf(view, "erlich").room, "pitch-deck");
});

test("the war room is a wait and not a need: the counts and the states do not change when the room's people sit down", () => {
  const rooms = [live(), room("r2", { state: "escalated", topic: "Other", parties: [{ id: "carla", name: "Carla", role: "builder" }, { id: "gabe", name: "Gabe", role: "builder" }] })];
  const withRooms = floor({ rooms });
  const scattered = floor({ rooms: [rooms[1]] });

  assert.equal(withRooms.waiting, scattered.waiting);
  assert.equal(withRooms.waiting, 1);
  assert.deepEqual(withRooms.desks.flatMap((desk) => desk.needs.map((need) => need.key)), scattered.desks.flatMap((desk) => desk.needs.map((need) => need.key)));
  assert.deepEqual(byAttention(withRooms).map((group) => [group.state, group.desks.length]), [["needs_you", 1], ["in_war_room", 2], ["idle", 12]]);
  assert.match(describeFloor(floor({ rooms: [live()] })), /3 in a war room/);
});

test("a persona who needs you, or is coned off, still sits in the room's chair and keeps the state, the need and the line", () => {
  const asked = floor({ runs: [run("r2", "dinesh", { approvals: [approval("a")] })], rooms: [live()] });

  assert.equal(deskOf(asked, "dinesh").state.kind, "needs_you");
  assert.equal(deskOf(asked, "dinesh").atWarRoom, true);
  assert.equal(deskOf(asked, "dinesh").needs.length, 1);
  assert.equal(asked.waiting, 1);
});

test("with two live rooms the oldest one has the Fishbowl; the other room's people stay at their desks, and take the chairs at once when the first ends", () => {
  const older = room("zz", { opened_at: "2026-12-01T10:00:00Z" });
  const younger = room("aa", { opened_at: "2026-12-01T11:00:00Z", parties: [{ id: "carla", name: "Carla", role: "builder" }, { id: "gabe", name: "Gabe", role: "builder" }] });
  const both = floor({ rooms: [younger, older] });

  assert.deepEqual(["dinesh", "gilfoyle", "erlich"].map((id) => deskOf(both, id).room), ["fishbowl", "fishbowl", "fishbowl"]);
  for (const id of ["carla", "gabe"]) {
    assert.deepEqual([deskOf(both, id).room, deskOf(both, id).atWarRoom], ["stealth-garage", false], id);
    assert.equal(deskOf(both, id).state.kind, "in_war_room", `${id} is still In a war room, with the Bikeshed's line`);
    assert.equal(deskOf(both, id).warRooms.length, 1);
  }
  const after = floor({ rooms: [younger, { ...older, state: "decided" }] });
  assert.deepEqual([deskOf(after, "carla").room, deskOf(after, "carla").at, deskOf(after, "gabe").at], ["fishbowl", seats.partyA.at, seats.partyB.at]);
  assert.deepEqual([deskOf(after, "erlich").room, deskOf(after, "erlich").at], ["fishbowl", seats.host.at]);
  assert.equal(deskOf(after, "dinesh").room, "stealth-garage");
});

test("two rooms opened in the same second are told apart by the room's id, and the order of the list does not matter", () => {
  const a = room("a1");
  const b = room("b1", { parties: [{ id: "carla", name: "Carla", role: "builder" }, { id: "gabe", name: "Gabe", role: "builder" }] });

  for (const rooms of [[a, b], [b, a]]) assert.deepEqual([...warRoomPlaces(inputOf({ roster, rooms })).keys()].sort(), ["dinesh", "erlich", "gilfoyle"]);
});

test("a persona who is the host of one room and a party of another sits only where the oldest room puts them", () => {
  const first = room("r1", { opened_at: "2026-12-01T10:00:00Z" });
  const second = room("r2", { opened_at: "2026-12-01T11:00:00Z", parties: [{ id: "erlich", name: "Erlich", role: "host" }, { id: "carla", name: "Carla", role: "builder" }], moderator: { id: "jared", name: "Jared", role: "builder" } });
  const view = floor({ rooms: [second, first] });

  assert.deepEqual(placeOf(view, "erlich"), ["fishbowl", seats.host.at]);
  assert.equal(deskOf(view, "carla").atWarRoom, false);
  assert.equal(deskOf(view, "jared").atWarRoom, false);
  assert.equal(view.desks.filter((desk) => desk.atWarRoom).length, 3);
});

test("a room member who is not on the roster is skipped, and the rest still sit", () => {
  const places = warRoomPlaces(inputOf({ roster: roster.filter((persona) => persona.id !== "gilfoyle"), rooms: [live()] }));

  assert.deepEqual([...places.keys()].sort(), ["dinesh", "erlich"]);
});

test("a persona with a desk of their own in the pack and none on the roster's spare desk both sit in the Fishbowl, and the desk they left is drawn empty", () => {
  const stranger = { ...roster[0], id: "stranger", name: "Stranger", role: "builder" };
  const view = floorOf(inputOf({ roster: [...roster, stranger], rooms: [room("r1", { parties: [{ id: "stranger", name: "Stranger", role: "builder" }, { id: "dinesh", name: "Dinesh", role: "builder" }] })] }));
  const scene = sceneOf(showPack, view);

  assert.deepEqual(placeOf(view, "stranger"), ["fishbowl", seats.partyA.at]);
  assert.deepEqual(deskOf(view, "stranger").seat, { id: spareSeats[0].id, room: "stealth-garage", at: spareSeats[0].at });
  assert.ok(scene.spare.some(([x, y]) => x === spareSeats[0].at[0] && y === spareSeats[0].at[1]));
  assert.equal(scene.spare.filter(([x, y]) => x === spareSeats[0].at[0] && y === spareSeats[0].at[1]).length, 1);
});

test("the scene draws the three figures on the Fishbowl's chairs and leaves their desks empty, as spare desks are", () => {
  const calm = sceneOf(showPack, floor());
  const scene = sceneOf(showPack, floor({ rooms: [live()] }));
  const sitting = figures(scene).filter((figure) => ["dinesh", "gilfoyle", "erlich"].includes(figure.personaId ?? ""));

  assert.equal(figures(scene).length, figures(calm).length, "nobody is lost or doubled");
  assert.deepEqual(sitting.map((figure) => [figure.personaId, figure.x, figure.y]).sort(), [["dinesh", seats.partyA.at[0] + 1, seats.partyA.at[1] - 0.5], ["erlich", seats.host.at[0] + 1, seats.host.at[1] - 0.5], ["gilfoyle", seats.partyB.at[0] + 1, seats.partyB.at[1] - 0.5]].sort());
  assert.equal(scene.objects.filter((object) => object.kind === "monitor").length, calm.objects.filter((object) => object.kind === "monitor").length - 3);
  assert.equal(scene.spare.length, calm.spare.length + 3);
  assert.equal(models(scene, "desk").length, models(calm, "desk").length, "every desk is still drawn, three of them empty");
  assert.equal(models(scene, "chair").length, models(calm, "chair").length, "every chair is still drawn, and the Fishbowl's are the ones that were already there");
  for (const [x, y] of scene.spare) assert.ok(models(scene, "desk").some((desk) => desk.kind === "model" && desk.x === x + 1 && desk.y === y + 0.5));
  const home = [deskOf(floor(), "dinesh").seat!.at, deskOf(floor(), "gilfoyle").seat!.at, deskOf(floor(), "erlich").seat!.at];
  for (const [x, y] of home) {
    assert.ok(scene.spare.some(([sx, sy]) => sx === x && sy === y), `the desk at ${x},${y} is empty`);
    assert.ok(!figures(scene).some((figure) => figure.x === x + 1 && figure.y === y - 0.5), "and has no one at it");
  }
});

test("a seated figure faces the table in a still pose with the working tone; a persona who needs you keeps the wave, one who is working is still too, and the cone stays off the empty desk", () => {
  const talking = figures(sceneOf(showPack, floor({ rooms: [live()] }))).find((figure) => figure.personaId === "dinesh")!;
  assert.deepEqual([talking.pose, talking.state], ["still", "in_war_room"]);
  assert.equal(showPack.art.states.in_war_room.tone, "working");

  const asking = figures(sceneOf(showPack, floor({ runs: [run("r2", "dinesh", { approvals: [approval("a")] })], rooms: [live()] }))).find((figure) => figure.personaId === "dinesh")!;
  assert.deepEqual([asking.pose, asking.state], ["wave0", "needs_you"]);

  const busy = floor({ runs: [run("r2", "dinesh")], tasks: [task("t1", { persona_id: "dinesh", run_id: "r2", state: "active" })], rooms: [live()] });
  assert.equal(deskOf(busy, "dinesh").state.kind, "working");
  const typing = figures(sceneOf(showPack, busy)).find((figure) => figure.personaId === "dinesh")!;
  assert.deepEqual([typing.pose, typing.state], ["still", "in_war_room"], "no desk to type at");

  const coned = floor({ tasks: [task("t1", { persona_id: "dinesh", state: "frozen", attention: "frozen", frozen: "safety stop", waiting_needs_you: true })], rooms: [live()] });
  const scene = sceneOf(showPack, coned);
  assert.equal(scene.objects.filter((object) => object.kind === "cone").length, 0);
});

test("the tag, its label, the room's count and the needs list follow the persona to the Fishbowl", () => {
  const view = floor({ runs: [run("r2", "dinesh", { approvals: [approval("a")] })], rooms: [live()] });
  const layout = layoutOf(plan, 1440, 900, fitCamera(plan));
  const tags = tagsOf(showPack, view, layout);
  const dinesh = tags.find((tag) => tag.personaId === "dinesh")!;

  assert.deepEqual([dinesh.room, dinesh.at], ["fishbowl", seats.partyA.at]);
  assert.match(dinesh.label, /Fishbowl\.$/);
  assert.equal(tags.length, 15);
  assert.equal(new Set(tags.map((tag) => tag.personaId)).size, 15);
  const counts = new Map(roomTagsOf(showPack, view, layout).map((tag) => [tag.id, tag.count]));
  assert.equal(counts.get("fishbowl"), 3);
  assert.equal(counts.get("stealth-garage"), 10);
  assert.equal(counts.get("pitch-deck"), 0);
  const needs = needsListOf(view);
  assert.deepEqual(needs.lines.map((line) => line.personaId), ["dinesh"]);
  assert.equal(needs.total, view.waiting);
});

test("a tag over a seated persona anchors above the figure on the chair, and the host's pill sits higher than its neighbours' so the three do not overlap", () => {
  const view = floor({ runs: [run("r2", "dinesh", { approvals: [approval("a")] }), run("r3", "gilfoyle", { approvals: [approval("b")] })], rooms: [live()] });
  const layout = layoutOf(plan, 1440, 900, { ...fitCamera(plan), k: 1.2 });
  const tags = tagsOf(showPack, view, layout, "erlich");
  const [a, host, b] = ["dinesh", "erlich", "gilfoyle"].map((id) => tags.find((tag) => tag.personaId === id)!);

  assert.ok(a.y > host.y && b.y > host.y, "the host's tag is the highest");
  assert.ok(host.x > a.x && host.x < b.x);
});

test("the roving order is the room's order in the pack, then the roster's: the Fishbowl's group comes after the three booths, with its people in roster order", () => {
  const view = floor({ rooms: [live()] });
  const order = tagsOf(showPack, view, layoutOf(plan, 1440, 900, fitCamera(plan))).map((tag) => tag.personaId);
  const meeting = order.filter((id) => deskOf(view, id).room === "fishbowl");

  assert.deepEqual(meeting, ["erlich", "dinesh", "gilfoyle"]);
  assert.deepEqual(order.slice(-3), ["erlich", "dinesh", "gilfoyle"], "the Fishbowl is the last room that holds anyone, so its group is last");
  assert.deepEqual(order, [...new Set(order)]);
  const rooms = showPack.rooms.map((candidate) => candidate.id);
  const roomIndexes = order.map((id) => rooms.indexOf(deskOf(view, id).room as RoomId));
  assert.deepEqual(roomIndexes, [...roomIndexes].sort((x, y) => x - y));
});

test("the selection and the Details follow the persona", () => {
  const before = floor();
  const view = floor({ rooms: [live()] });

  assert.equal(selectionOf(before, "dinesh"), "dinesh");
  assert.equal(selectionOf(view, "dinesh"), "dinesh");
  const details = detailsOf(deskOf(view, "dinesh"), showPack);
  assert.deepEqual([details.room, details.roomId, details.state], ["Fishbowl", "fishbowl", "in_war_room"]);
  assert.equal(detailsOf(deskOf(before, "dinesh"), showPack).room, "Stealth garage");
  assert.equal(details.warRooms.length, 1);
});

for (const turns of [0, 1, 2, 3]) {
  test(`at ${turns} quarter turns the three seated figures are drawn after their chairs and before nothing that hides them, with no cycle in the draw order`, () => {
    const scene = sceneOf(showPack, floor({ rooms: [live()] }));
    const layout = layoutOf(plan, 1440, 900, fitCamera(plan, turns));
    const { order, cycles } = depthOrder(layout, scene.objects);
    assert.equal(cycles, 0);
    for (const seat of [seats.partyA, seats.host, seats.partyB]) {
      const figure = order.findIndex((object) => object.kind === "figure" && object.x === seat.at[0] + 1 && object.y === seat.at[1] - 0.5);
      const chair = order.findIndex((object) => object.kind === "model" && object.model === "chair" && Math.abs(object.x - (seat.at[0] + 1)) < 1e-9 && Math.abs(object.y - (seat.at[1] - 0.55)) < 1e-9);
      assert.ok(figure >= 0 && chair >= 0 && figure > chair, `seat at ${seat.at}`);
    }
  });
}
