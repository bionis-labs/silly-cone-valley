import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";

import { floorOf, floorSignature, type FloorView } from "./floormodel.ts";
import { showPack } from "./pack.ts";
import { Store } from "./store.ts";
import { besideSpots, labelSpots, leadOf, lineOf, nextDue, queueTargets, type Head, type Label } from "./floorqueue.ts";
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

test("the line stands at the owner's door, the first facing north and the rest facing the one ahead", () => {
  const targets = queueTargets(showPack, ["dinesh", "carla"]);

  assert.deepEqual([...targets], [
    ["dinesh", { place: [5.5, 8.6], facing: 2, seated: false }],
    ["carla", { place: [4.4, 8.6], facing: 3, seated: false }],
  ]);
  assert.deepEqual(showPack.queue.slice(2), [{ place: [3.3, 8.6], facing: 3 }, { place: [2.2, 8.6], facing: 3 }, { place: [1.1, 8.6], facing: 3 }]);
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

test("up a line that runs up the screen, tags stand beside the people, taking turns, and step past a kept area", () => {
  const line = [0, 1, 2].map((i) => ({ x: 500, top: 300 - i * 40, w: 100, h: 28 }));
  const keep = { x: 560, y: 210, w: 28, h: 22 };
  const plain = besideSpots(line, 40, [], 3);
  const cleared = besideSpots(line, 40, [keep], 3);

  assert.deepEqual(plain.map(({ x }) => Math.sign(x - 500)), [1, -1, 1]);
  assert.equal(cleared[2].x, keep.x + keep.w + 3 + 50);
  assert.deepEqual([cleared[0], cleared[1], cleared[2].y], [plain[0], plain[1], plain[2].y]);
});

const HEADS = (count: number, step: number): Head[] => Array.from({ length: count }, (_, i) => ({ x: 500 - i * step, top: 300, w: 140, h: 28 }));
const boxes = (heads: Head[], labels: Label[]) => labels.map(({ left, bottom }, i) => ({ x: left, y: bottom - heads[i].h, w: heads[i].w, h: heads[i].h }));
const touch = (a: { x: number; y: number; w: number; h: number }, b: typeof a) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

test("five in line take three rows at most, without overlapping, the first one lowest and no lead crossing another tag", () => {
  for (const step of [27, 40, 55, -40]) {
    const heads = HEADS(5, step);
    const labels = labelSpots(heads, [], 3);
    const placed = boxes(heads, labels);
    for (const [i, a] of placed.entries())
      for (const b of placed.slice(i + 1)) assert.equal(touch(a, b), false, `step ${step}`);
    assert.equal(labels[0].bottom, 297);
    assert.equal(new Set(labels.map((label) => label.bottom)).size, 3);
    for (const [i, head] of heads.entries()) {
      const lead = leadOf(head, labels[i], 3);
      if (lead === null) continue;
      const x = labels[i].left + head.w / 2 + lead.dx;
      for (let t = 0.05; t < 1; t += 0.05) {
        const point = { x: x + (head.x - x) * t, y: labels[i].bottom + (head.top - labels[i].bottom) * t, w: 0, h: 0 };
        assert.equal(placed.some((other, j) => j !== i && touch(point, other)), false, `step ${step}, lead ${i}`);
      }
    }
  }
});

test("tags in line leave the kept areas free", () => {
  const heads = HEADS(5, 27);
  const keep = [{ x: 380, y: 190, w: 20, h: 20 }, { x: 470, y: 190, w: 24, h: 24 }];
  for (const box of boxes(heads, labelSpots(heads, keep, 3)))
    for (const area of keep) assert.equal(touch(box, area), false, JSON.stringify(box));
});

test("one person in line has their tag right above, without a lead", () => {
  const [head] = HEADS(1, 0);
  const [label] = labelSpots([head], [], 3);

  assert.equal(label.left + head.w / 2, head.x);
  assert.equal(leadOf(head, label, 3), null);
});
