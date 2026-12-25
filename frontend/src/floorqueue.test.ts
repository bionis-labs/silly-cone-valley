import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";

import { floorOf, floorSignature, type FloorView } from "./floormodel.ts";
import { showPack } from "./pack.ts";
import { markBox } from "./floorpaint.ts";
import { FIGURE_HEIGHT, fitCamera, layoutOf, planOf, project, type Area } from "./floorscene.ts";
import { turnCamera } from "./floorcamera.ts";
import { facingOf } from "./floorpath.ts";
import { Store } from "./store.ts";
import { crosses, labelSpots, lineOf, lineSpots, nextDue, queueTargets, type Doorway, type Head, type Kept, type Spot } from "./floorqueue.ts";
import { parseAskList, type AskList } from "./askmodel.ts";
import { approval, deskOf, inputOf, room, run, task, team } from "./testing/floorkit.ts";
import { needyStore, noon, snoozedEvent, wokenEvent } from "./testing/snoozekit.ts";
import { installPage } from "./testing/pageenv.ts";
import { floorViewOf } from "./views/floorview.ts";

installPage();

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const asksWire = parseAskList(JSON.parse(readFileSync(new URL("./testdata/asks_wire.json", import.meta.url), "utf8"))) as AskList;
const now = Date.parse("2026-11-27T12:00:00Z");
const nobody: ReadonlySet<string> = new Set();

const card = (id: string, ageMs: number) => approval(id, { opened_at: new Date(now - ageMs).toISOString() });
const asking = (personaId: string, ...ages: number[]) => run(`r-${personaId}`, personaId, { waiting: true, approvals: ages.map((age, i) => card(`${personaId}-${i}`, age)) });
const floor = (...runs: ReturnType<typeof run>[]): FloorView => floorOf(inputOf({ roster, runs, now }));

test("a person joins the line when their oldest need is a minute old, and not before", () => {
  assert.deepEqual(lineOf(floor(asking("dinesh", 59_999)), now, nobody, nobody), []);
  assert.deepEqual(lineOf(floor(asking("dinesh", 60_000)), now, nobody, nobody), ["dinesh"]);
});

test("the oldest need stands first, equal times go by persona id, and five is all the line holds", () => {
  const view = floor(asking("jared", 70_000), asking("gabe", 90_000), asking("dinesh", 80_000), asking("carla", 80_000), asking("gwart", 100_000), asking("bighead", 65_000));

  assert.deepEqual(lineOf(view, now, nobody, nobody), ["gwart", "gabe", "carla", "dinesh", "jared"]);
});

test("people in a war room, away from their desk, without a seat or busy with a turn stay out", () => {
  const busy = { ...asking("carla", 90_000), waiting: false, approvals: [] };
  const view = floorOf(inputOf({ roster, now, runs: [asking("dinesh", 90_000), asking("gabe", 90_000), asking("gwart", 90_000), busy], tasks: [task("t1", { persona_id: "carla", state: "active", attention: "blocked" })], rooms: [room("r1")] }));
  const unseated = { ...view, desks: view.desks.map((desk) => (desk.personaId === "gabe" ? { ...desk, seat: null } : desk)) };
  const seen = { ...unseated, desks: unseated.desks.map((desk) => ({ ...desk, needs: desk.needs.map((need) => ({ ...need, since: now - 90_000 })) })) };

  assert.deepEqual(lineOf(seen, now, new Set(["gwart"]), nobody), []);
  assert.deepEqual(lineOf(seen, now, nobody, nobody), ["gwart"]);
});

test("a coned off person with no need of their own stays out, and one with another need follows that need", () => {
  const frozen = task("t1", { persona_id: "gwart", state: "frozen", attention: "frozen", frozen: "stop" });
  const seen = new Map([["task:t1", now - 3_600_000]]);
  const view = (...runs: ReturnType<typeof run>[]) => floorOf({ ...inputOf({ roster, now, runs, tasks: [frozen] }), seen });

  assert.deepEqual(lineOf(view(), now, nobody, new Set(["gwart"])), []);
  assert.deepEqual(lineOf(view(asking("gwart", 10_000)), now, nobody, nobody), []);
  assert.deepEqual(lineOf(view(asking("gwart", 60_000)), now, nobody, nobody), ["gwart"]);
});

test("someone in line keeps a place while any need is left, at the place that need gives them", () => {
  const inLine = new Set(["dinesh"]);
  const view = floor(asking("dinesh", 10_000), asking("carla", 80_000));

  assert.deepEqual(lineOf(view, now, nobody, inLine), ["carla", "dinesh"]);
  assert.deepEqual(lineOf(view, now, nobody, nobody), ["carla"]);
  assert.deepEqual(lineOf(floor(asking("carla", 80_000)), now, nobody, inLine), ["carla"]);
});

test("the next due moment is when the next person reaches the minute", () => {
  const view = floor(asking("dinesh", 90_000), asking("carla", 10_000), asking("gabe", 40_000));

  assert.equal(nextDue(view, now, nobody), now + 20_000);
  assert.equal(nextDue(view, now, new Set(["gabe"])), now + 50_000);
  assert.equal(nextDue(floor(asking("dinesh", 90_000)), now, nobody), null);
  assert.equal(nextDue(floor(), now, nobody), null);
});

test("the line starts at the owner's door and runs right, down the walkway and right along the hallway, each facing the one ahead", () => {
  const places = showPack.queue.map(({ place }) => place);
  const within = ([x, y]: readonly [number, number], { rect }: { rect: { x: number; y: number; w: number; h: number } }) => x > rect.x && x < rect.x + rect.w && y > rect.y && y < rect.y + rect.h;
  const [west, south] = ["walk-west", "walk-south"].map((id) => showPack.art.walks.find((walk) => walk.id === id)!);
  const [door, turn, down, corner, along] = places;

  assert.deepEqual(door, [5.5, 8.6]);
  assert.ok(turn[0] > door[0] && turn[1] === door[1] && within(turn, west), `${turn}`);
  assert.ok(down[1] > turn[1] && within(down, west), `${down}`);
  assert.ok(corner[1] > down[1] && within(corner, south), `${corner}`);
  assert.ok(along[0] > corner[0] && within(along, south), `${along}`);
  for (const [i, place] of places.entries()) for (const other of places.slice(i + 1)) assert.ok(Math.hypot(place[0] - other[0], place[1] - other[1]) >= 3, `${place} and ${other}`);
  assert.deepEqual(showPack.queue.map(({ facing }) => facing), [2, ...places.slice(1).map((place, i) => facingOf(place, places[i]))]);
  assert.deepEqual([...queueTargets(showPack, ["dinesh", "carla"])], ["dinesh", "carla"].map((id, i) => [id, { ...showPack.queue[i], seated: false }]));
});

const noAsks = { as_of_seq: 1, open: [], past_deadline: [], recent: [] } as never as AskList;
const note = { id: "n1", persona_id: "dinesh", run_id: "r1", title: "t", text: "x", state: "pending" as const, proposed_at: "", decided_at: null, record_id: "", reason: "" };
const viewAt = (store: Store, at: number): FloorView => {
  store.now = () => at;
  return floorViewOf(store, showPack, at);
};
const changeAt = (store: Store, at: number, suggested = true) => {
  store.now = () => at;
  store.setPersonas(store.roster.map((persona) => (persona.role === "host" ? { ...persona, suggestions: suggested ? [{ id: "s1", brief: "Add a logo", at: null }] : [] } : persona)));
};
const needsIn = (view: FloorView) => [...view.desks.flatMap((desk) => desk.needs), ...view.you];
const sinceOf = (view: FloorView, key: string) => needsIn(view).find((need) => need.key === key)?.since;

function seededStore(t: TestContext): Store {
  const store = needyStore(noAsks);
  t.after(() => store.stopSnoozeTimer());
  store.proposals = [note];
  store.github = { red: [{ address: "o/r#1", repo: "o/r", number: 1, title: "t", tries: 0, reason: "host_off" }] } as never;
  changeAt(store, noon);
  return store;
}

test("a need with no time on the wire keeps the first time the store saw it, until it ends", (t) => {
  const store = seededStore(t);
  const untimed = (view: FloorView) => needsIn(view).filter((need) => !/^(card|ask|confirmation):/.test(need.key));
  const first = viewAt(store, noon);
  const later = viewAt(store, noon + 120_000);

  assert.ok(untimed(first).length >= 11);
  assert.deepEqual(untimed(later).map((need) => [need.key, need.since]), untimed(first).map((need) => [need.key, noon]));
  assert.equal(floorSignature(later).includes(String(noon + 120_000)), false);

  changeAt(store, noon + 180_000, false);
  changeAt(store, noon + 240_000);
  const back = viewAt(store, noon + 300_000);

  assert.equal(sinceOf(back, "suggestion:s1"), noon + 240_000);
  assert.equal(sinceOf(back, "note:n1"), noon);
});

test("a snoozed need wakes with the time it had", (t) => {
  const store = seededStore(t);
  const broken = store.desk!.runs.map((held) => ({ ...held, approvals: held.approvals.map((one) => ({ ...one, opened_at: "soon" })) }));
  store.asks = { ...store.asks!, open: [{ ...asksWire.open.find((held) => held.id === "ask-db")!, askedAt: "soon" }] };
  store.confirmations = { ...store.confirmations!, open: store.confirmations!.open.map((held) => ({ ...held, requestedAt: "soon" })) };
  store.load({ ...store.desk!, runs: broken }, null);
  const keys = ["approval:a1", "ask:ask-db", "confirmation:c1", "task:t1", "goal:g1:ship", "room:rm1", "hire:builder", "suggestion:s1", "note:n1"];
  const shown = keys.map((key) => key.replace("approval:", "card:"));
  store.now = () => noon + 60_000;
  keys.forEach((key, i) => store.ingest(snoozedEvent(key, 10 + i)));

  assert.deepEqual(shown.filter((key) => sinceOf(viewAt(store, noon + 60_000), key) !== undefined), []);

  store.now = () => noon + 120_000;
  keys.forEach((key, i) => store.ingest(wokenEvent(key, 30 + i)));
  const woken = viewAt(store, noon + 180_000);

  assert.deepEqual(shown.map((key) => [key, sinceOf(woken, key)]), shown.map((key) => [key, noon]));
});

test("a suggestion made hours ago puts the host in line at once after a reload", () => {
  const view = floorOf(inputOf({ roster, now, suggestions: [{ id: "s1", brief: "Add a logo", at: new Date(now - 3 * 3_600_000).toISOString() }] }));

  assert.deepEqual(lineOf(view, now, nobody, nobody), ["erlich"]);
});

test("a request with a broken time counts from first sight and does not put a person first", (t) => {
  const store = new Store();
  t.after(() => store.stopSnoozeTimer());
  store.now = () => noon;
  store.setPersonas(roster);
  const early = run("r2", "carla", { waiting: true, approvals: [approval("a2", { opened_at: new Date(noon - 30_000).toISOString() })] });
  store.load(deskOf([run("r1", "dinesh", { waiting: true, approvals: [approval("a1", { opened_at: "soon" })] }), early]), null);
  const first = viewAt(store, noon);
  const later = viewAt(store, noon + 60_000);

  assert.deepEqual(lineOf(first, noon, nobody, nobody), []);
  assert.deepEqual(lineOf(later, noon + 60_000, nobody, nobody), ["carla", "dinesh"]);
  assert.equal(sinceOf(later, "card:a1"), noon);
});

test("a person in a second live war room stays out", () => {
  const earlier = room("r1", { opened_at: "2026-11-27T10:00:00Z", parties: [{ id: "carla", name: "Carla", role: "builder" }, { id: "gilfoyle", name: "Gilfoyle", role: "reviewer" }] });
  const later = room("r2", { opened_at: "2026-11-27T11:00:00Z" });
  const view = floorOf(inputOf({ roster, now, runs: [asking("dinesh", 3_600_000)], rooms: [earlier, later] }));

  assert.deepEqual(lineOf(view, now, nobody, nobody), []);
});

const SIZES = [[1185, 720], [1826, 1080]] as const;
const TURNS = [0, 1, 2, 3];
const TAG = { w: 150, h: 30 };

function doorway(width: number, height: number, turn: number) {
  const plan = planOf(showPack);
  let camera = fitCamera(plan);
  for (let i = 0; i < turn; i++) camera = turnCamera(camera, 1);
  const layout = layoutOf(plan, width, height, camera);
  const points = showPack.queue.map(({ place: [x, y] }) => project(layout, x, y, FIGURE_HEIGHT));
  const marks = points.map(([x, y]) => markBox(x, y, layout.scale, true));
  const heads: Area[] = points.map(([x, y]) => ({ x: x - layout.scale * 0.4, y, w: layout.scale * 0.8, h: layout.scale * 0.8 }));
  return { layout, points, marks, heads };
}

const centre = (area: Area): [number, number] => [area.x + area.w / 2, area.y + area.h / 2];
const apart = ([ax, ay]: [number, number], [bx, by]: [number, number]) => Math.hypot(ax - bx, ay - by);
const boxOfSpot = ({ left, top }: Spot): Area => ({ x: left, y: top, ...TAG });
const touch = (a: Area, b: Area) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
const linkOf = (spot: Spot) => {
  const from: [number, number] = [spot.left + TAG.w / 2 + spot.lead!.dx, spot.top + TAG.h + spot.lead!.dy];
  return { from, to: [from[0] + spot.lead!.length * Math.cos(spot.lead!.turn), from[1] + spot.lead!.length * Math.sin(spot.lead!.turn)] as [number, number] };
};

function clean(spots: Spot[], kept: Kept[], message: string) {
  const boxes = spots.map(boxOfSpot);
  for (const [i, box] of boxes.entries()) {
    for (const other of boxes.slice(i + 1)) assert.equal(touch(box, other), false, message);
    for (const { area } of kept) assert.equal(touch(box, area), false, `${message}, tag ${i} on ${JSON.stringify(area)}`);
    if (spots[i].lead === null) continue;
    for (const [j, other] of boxes.entries()) assert.equal(j !== i && crosses(linkOf(spots[i]), other), false, `${message}, lead ${i} into tag ${j}`);
  }
}

test("in line, each mark is nearer its own head than any other, at every turn", () => {
  for (const turn of TURNS) {
    const { points, marks } = doorway(1185, 720, turn);
    for (const [i, mark] of marks.entries())
      for (const [j, point] of points.entries()) if (i !== j) assert.ok(apart(centre(mark), points[i]) < apart(centre(mark), point), `turn ${turn}, mark ${i} against head ${j}`);
  }
});

test("five in line get tags that keep clear of each other, the marks, the heads, a kept area and each other's leads, at every turn", () => {
  for (const [width, height] of SIZES)
    for (const turn of TURNS) {
      const { layout, marks, heads } = doorway(width, height, turn);
      const beside: Area = { x: Math.max(...marks.map((mark) => mark.x)) + 2 * layout.scale, y: marks[0].y - layout.scale, w: 25, h: 25 };
      const above: Area = { x: marks[2].x, y: Math.min(...marks.map((mark) => mark.y)) - 40, w: 25, h: 25 };
      const kept = [...[...marks, ...heads].map((area) => ({ area, weight: 1_000 })), { area: beside, weight: 1_000_000 }, { area: above, weight: 1_000_000 }];
      const spots = labelSpots(marks.map((mark, i): Head => ({ mark, feet: { ...heads[i], y: heads[i].y + 2 * layout.scale, h: 0.3 * layout.scale }, ...TAG })), kept, layout, 3);
      clean(spots, kept, `${width} turn ${turn}`);
      for (const [i, spot] of spots.entries()) {
        if (spot.lead !== null) for (const [j, mark] of marks.entries()) assert.equal(i !== j && crosses(linkOf(spot), mark), false, `${width} turn ${turn}: line ${i} over mark ${j}`);
        if (spot.lead !== null) continue;
        const away = (mark: Area) => Math.hypot(Math.max(mark.x - spot.left - TAG.w, spot.left - mark.x - mark.w, 0), Math.max(mark.y - spot.top - TAG.h, spot.top - mark.y - mark.h, 0));
        for (const [j, mark] of marks.entries()) if (i !== j) assert.ok(away(marks[i]) < away(mark), `${width} turn ${turn}: tag ${i} has no line and is as near mark ${j}`);
      }
    }
});

test("one person in line has their tag right above, without a lead", () => {
  const { layout, marks } = doorway(1185, 720, 0);
  const [spot] = labelSpots([{ mark: marks[0], feet: marks[0], ...TAG }], [{ area: marks[0], weight: 1_000 }], layout, 3);

  assert.equal(spot.left + TAG.w / 2, marks[0].x + marks[0].w / 2);
  assert.equal(spot.top + TAG.h, marks[0].y - 3);
  assert.equal(spot.lead, null);
});

const S = 40;
const ROOM = { w: 108, h: 400 };
const nowhere = { x: -500, y: -500, w: 1, h: 1 };
const doorway_ = (extra: Partial<Doorway> = {}): Doorway => ({ scale: S, line: [[54, 100]], desks: [], tags: [], count: nowhere, cone: nowhere, owner: nowhere, ...extra });
const only = (scene: Doorway) => {
  const [spot] = lineSpots(scene, [{ w: 100, h: 30 }], ROOM, 3);
  return { x: spot.left, y: spot.top, w: 100, h: 30 };
};
const above: Area = { x: 0, y: 0, w: 108, h: 100 };
const below: Area = { x: 0, y: 100, w: 108, h: 300 };
const natural: Area = { x: 4, y: 45, w: 100, h: 30 };

test("the whole drawn head, the cone's count and the owner are kept free", () => {
  assert.deepEqual(only(doorway_()), natural);
  const head: Area = { x: 54 - 0.4 * S, y: 0, w: 0.8 * S, h: 1.3 * S };
  assert.equal(touch(only(doorway_({ desks: [[54, 0]] })), head), false);
  assert.equal(touch(only(doorway_({ count: natural })), natural), false);
  assert.equal(touch(only(doorway_({ owner: natural })), natural), false);
});

test("where no spot is free, another tag stays free before the count, the count before the owner, the owner before heads", () => {
  const heads = Array.from({ length: 5 }, (_, row): [number, number] => [54, 100 + row * 1.3 * S]);
  assert.ok(only(doorway_({ tags: [above], count: below })).y >= 100);
  assert.ok(only(doorway_({ count: above, owner: below })).y >= 100);
  assert.ok(only(doorway_({ owner: above, desks: heads })).y >= 100);
});

test("a line that leaves a tag from its side starts on the drawn pill", () => {
  const [spot] = lineSpots(doorway_({ line: [[200, 100]], count: { x: 140, y: 0, w: 120, h: 74 }, owner: { x: 140, y: 100, w: 120, h: 200 } }), [{ w: 100, h: 30 }], { w: 400, h: 140 }, 3);
  assert.notEqual(spot.lead, null);
  const from = [spot.left + 50 + spot.lead!.dx, spot.top + 30 + spot.lead!.dy];
  const core = Math.min(Math.max(from[0], spot.left + 15), spot.left + 85);
  assert.ok(Math.abs(Math.hypot(from[0] - core, from[1] - spot.top - 15) - 15) < 0.5, JSON.stringify({ spot, from }));
});

test("a line goes round another tag and another head rather than across it", () => {
  const strip: Area = { x: 0, y: 100, w: 300, h: 52 };
  const seated = Array.from({ length: 10 }, (_, i): [number, number] => [16 + i * 0.8 * S, 100]);
  for (const blocked of [{ tags: [strip] }, { desks: seated }]) {
    const [spot] = lineSpots(doorway_({ line: [[200, 250]], count: { x: 0, y: 152, w: 400, h: 248 }, ...blocked }), [{ w: 100, h: 30 }], { w: 400, h: 400 }, 3);
    assert.equal(spot.lead !== null && crosses(linkOf(spot), strip), false, `${Object.keys(blocked)}: ${JSON.stringify(spot)}`);
  }
});

test("a tag keeps off the body of someone in line and off the cone", () => {
  assert.equal(touch(only(doorway_({ count: above })), { x: 54 - 0.4 * S, y: 100 + 1.3 * S, w: 0.8 * S, h: S }), false);
  assert.equal(touch(only(doorway_({ cone: natural })), natural), false);
});
