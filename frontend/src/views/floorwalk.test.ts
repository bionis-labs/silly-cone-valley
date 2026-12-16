import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Persona, Room } from "../api.ts";
import { decodeEvent } from "../events.ts";
import { floorOf } from "../floormodel.ts";
import { officeOf } from "../flooroffice.ts";
import { pathFinder } from "../floorpath.ts";
import { fitCamera, layoutOf, planOf, project, tagsOf } from "../floorscene.ts";
import { advance, MAX_FRAME, seatTarget, settle, walkingOf, type Target, type WalkState } from "../floorwalker.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, inputOf, room, run, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const realWindow = (globalThis as { window?: unknown }).window;

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined };
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
});

type Options = { rooms?: Room[]; reduced?: boolean; choice?: boolean; runs?: ReturnType<typeof run>[]; people?: Persona[] };

function open(options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: options.reduced ?? false, narrow: false, visible: true, width: 1000, height: 760, time: 1000 }, { floorView: "automatic", motion: options.choice === false ? "reduced" : "system" });
  const store = new Store();
  store.setPersonas(options.people ?? roster);
  const load = (list: Room[], runs = options.runs ?? []) => store.load({ ...deskOf(runs), as_of_seq: 1 }, null, { board: boardOf([]), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms: list } });
  load(options.rooms ?? []);
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return {
    t,
    host,
    stop,
    store,
    set(list: Room[], runs = options.runs ?? []) {
      load(list, runs);
      t.flush();
    },
    step(ms: number) {
      t.state.time = (t.state.time ?? 0) + ms;
      t.flush();
    },
  };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const region = (host: TestElement) => byClass(host, "section", "floor-region")[0];
const tags = (host: TestElement) => byClass(host, "div", "floor-stage")[0].find("button").filter((node) => node.className === "floor-tag");
const tagOf = (host: TestElement, id: string) => tags(host).find((node) => node.id === `tag-${id}`)!;
const details = (host: TestElement) => host.find("section").find((node) => node.className.split(" ").includes("floor-details"))!;
const walkLine = (host: TestElement) => {
  const node = details(host).find("p").find((candidate) => candidate.className.includes("floor-details-walk"));
  return node === undefined || node.hidden ? null : node.textContent;
};
const groups = (host: TestElement) => byClass(host, "div", "floor-tags")[0].find("div").filter((node) => node.className === "floor-group");
const menuItem = (host: TestElement, name: string) => host.find("button").find((button) => button.textContent.startsWith(name))!;
const motionButton = (host: TestElement) => host.find("button").find((button) => button.className.split(" ").includes("floor-motion"))!;
const glowsOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0].find("span").filter((node) => node.className === "floor-glow");
const positionOf = (node: TestElement) => {
  const [, x, y] = node.style.transform.match(/translate\((-?[\d.]+)px, (-?[\d.]+)px\)/)!;
  return { x: Number(x), y: Number(y) };
};
const select = (h: Harness, id: string) => {
  tagOf(h.host, id).focus();
  tagOf(h.host, id).fire("click");
};
const press = (h: Harness, key: string) => region(h.host).fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
const walkingNow = (h: Harness): boolean => h.t.frames.length > 0;
const finish = (h: Harness, seconds = 12) => {
  for (let k = 0; k < seconds * 10; k++) h.step(100);
};
const asked = (id: string, persona: string) => run(id, persona, { approvals: [approval(`a-${id}`)] });

test("a war room opens: the logical place changes at once and the figures walk to it; counts, tags' words, the List and Details never wait", () => {
  const h = open();
  const before = positionOf(tagOf(h.host, "dinesh"));
  assert.equal(walkingNow(h), false, "nothing is scheduled while nothing moves");
  assert.equal(h.t.timers.length, 0);
  select(h, "dinesh");
  h.set([room("r1")]);
  assert.match(tagOf(h.host, "dinesh").getAttribute("aria-label") ?? "", /Fishbowl\.$/, "the tag says Fishbowl at once");
  assert.match(details(h.host).textContent, /builder, Fishbowl/);
  assert.equal(walkLine(h.host), "Walking to the Fishbowl");
  const rows = h.host.find("tr").filter((row) => /Dinesh/.test(row.textContent));
  assert.match(rows.map((row) => row.textContent).join("|"), /builder, Fishbowl/);
  assert.deepEqual(groups(h.host).map((group) => group.getAttribute("aria-label")), ["Stealth garage, 10 personas", "Bansuri, 1 persona", "Fife, 1 persona", "Fishbowl, 3 personas"]);
  assert.equal(walkingNow(h), true, "a frame is scheduled while someone walks");
  assert.deepEqual(positionOf(tagOf(h.host, "dinesh")), before, "the tag has not left the desk yet");
  h.step(500);
  assert.notDeepEqual(positionOf(tagOf(h.host, "dinesh")), before);
  assert.equal(walkLine(h.host), "Walking to the Fishbowl");
  assert.equal(h.t.spoken.length, 0, "nothing announces a walk");
  finish(h);
  assert.equal(walkLine(h.host), null, "the line goes when the walk ends");
  assert.equal(walkingNow(h), false, "the loop stops with the last walk");
  assert.equal(h.t.timers.length, 0);
  h.set([room("r1", { state: "decided" })]);
  assert.match(details(h.host).textContent, /builder, Stealth garage/);
  assert.equal(walkLine(h.host), "Walking to their desk");
  finish(h);
  assert.equal(walkLine(h.host), null);
  assert.equal(walkingNow(h), false);
});

test("the tag arrives where a figure that never walked would have its tag, and leaves where it started", () => {
  const walked = open();
  const start = positionOf(tagOf(walked.host, "dinesh"));
  walked.set([room("r1")]);
  finish(walked);
  const direct = open({ rooms: [room("r1")] });
  assert.deepEqual(positionOf(tagOf(walked.host, "dinesh")), positionOf(tagOf(direct.host, "dinesh")));
  walked.set([]);
  finish(walked);
  assert.deepEqual(positionOf(tagOf(walked.host, "dinesh")), start);
});

test("the tag moves with the figure: its screen delta between frames is the figure's, with the model run by the same clock", () => {
  const h = open();
  const calm = floorOf(inputOf({ roster }));
  const opened = floorOf(inputOf({ roster, rooms: [room("r1")] }));
  const targets = (view: typeof calm): ReadonlyMap<string, Target> => new Map(view.desks.flatMap((desk) => (desk.at === null ? [] : [[desk.personaId, seatTarget(desk.at)] as const])));
  const finder = pathFinder(officeOf(showPack));
  let state: WalkState = advance(settle(targets(calm)), 0, targets(opened), finder);
  h.set([room("r1")]);
  const plan = planOf(showPack);
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
  let last = positionOf(tagOf(h.host, "dinesh"));
  let lastAt = tagsOf(showPack, opened, layout, null, layout, walkingOf(state)).find((tag) => tag.personaId === "dinesh")!;
  for (let k = 0; k < 15; k++) {
    h.step(100);
    state = advance(state, 0.1, targets(opened), finder);
    const tag = tagsOf(showPack, opened, layout, null, layout, walkingOf(state)).find((candidate) => candidate.personaId === "dinesh")!;
    const now = positionOf(tagOf(h.host, "dinesh"));
    assert.ok(Math.abs(now.x - last.x - (tag.x - lastAt.x)) < 0.25 && Math.abs(now.y - last.y - (tag.y - lastAt.y)) < 0.25, `frame ${k}`);
    last = now;
    lastAt = tag;
  }
  const [px, py] = project(layout, walkingOf(state).get("dinesh")!.pos[0], walkingOf(state).get("dinesh")!.pos[1], 19);
  assert.ok(Number.isFinite(px) && Number.isFinite(py));
});

test("with nothing animating and nothing walking no frame and no timer is ever scheduled", () => {
  const h = open();
  h.step(5000);
  assert.equal(h.t.frames.length, 0);
  assert.equal(h.t.timers.length, 0);
  h.set([]);
  assert.equal(h.t.frames.length, 0);
  assert.equal(h.t.timers.length, 0);
});

test("a walk with Motion off or under reduced motion does not happen: the figures are at their places at once and nothing is scheduled", () => {
  for (const options of [{ choice: false }, { reduced: true }]) {
    const h = open(options);
    h.set([room("r1")]);
    assert.equal(walkingNow(h), false);
    assert.equal(walkLine(h.host), null);
    assert.equal(h.t.timers.length, 0);
    const direct = open({ ...options, rooms: [room("r1")] });
    assert.deepEqual(positionOf(tagOf(h.host, "dinesh")), positionOf(tagOf(direct.host, "dinesh")));
    h.set([]);
    assert.equal(walkingNow(h), false);
  }
});

test("turning Motion off during a walk cancels it: the figure is at its place, the line is gone, no frame is left", () => {
  const h = open();
  select(h, "dinesh");
  h.set([room("r1")]);
  h.step(600);
  assert.equal(walkLine(h.host), "Walking to the Fishbowl");
  motionButton(h.host).fire("click");
  assert.equal(walkLine(h.host), null);
  h.step(100);
  assert.equal(walkingNow(h), false);
  const direct = open({ rooms: [room("r1")], choice: false });
  assert.deepEqual(positionOf(tagOf(h.host, "dinesh")), positionOf(tagOf(direct.host, "dinesh")));
  motionButton(h.host).fire("click");
  h.set([]);
  assert.equal(walkLine(h.host), "Walking to their desk", "Motion on again, a walk starts again");
});

test("reduced motion that arrives mid-walk finishes it at once", () => {
  const h = open();
  h.set([room("r1")]);
  h.step(600);
  h.t.state.reduced = true;
  h.t.changed();
  h.step(100);
  assert.equal(walkingNow(h), false);
  assert.equal(walkLine(h.host), null);
});

test("a page hidden for more than a second finishes every walk when it returns, and one hidden for less carries on", () => {
  const long = open();
  select(long, "dinesh");
  long.set([room("r1")]);
  long.step(400);
  long.t.state.visible = false;
  long.t.changed();
  long.t.state.time! += 2500;
  long.t.state.visible = true;
  long.t.changed();
  long.t.flush();
  assert.equal(walkLine(long.host), null, "snapped");
  assert.equal(walkingNow(long), false);
  const short = open();
  select(short, "dinesh");
  short.set([room("r1")]);
  short.step(400);
  short.t.state.visible = false;
  short.t.changed();
  short.t.state.time! += 600;
  short.t.state.visible = true;
  short.t.changed();
  short.t.flush();
  assert.equal(walkLine(short.host), "Walking to the Fishbowl");
  assert.equal(walkingNow(short), true);
});

test("a stalled tab cannot teleport a walker: one frame after a minute moves it by the capped frame, not through the office", () => {
  const h = open();
  select(h, "dinesh");
  h.set([room("r1")]);
  h.step(100);
  const before = positionOf(tagOf(h.host, "dinesh"));
  h.step(60000);
  const after = positionOf(tagOf(h.host, "dinesh"));
  assert.equal(walkLine(h.host), "Walking to the Fishbowl");
  const plan = planOf(showPack);
  const { scale } = layoutOf(plan, 1000, 760, fitCamera(plan));
  assert.ok(Math.hypot(after.x - before.x, after.y - before.y) <= 7 * MAX_FRAME * scale, `moved ${Math.hypot(after.x - before.x, after.y - before.y)} pixels, the cap allows ${7 * MAX_FRAME * scale}`);
});

test("selection, focus and the roving stop stay with the persona through a walk, the tag is never re-focused or replaced, and the group order holds", () => {
  const h = open();
  select(h, "dinesh");
  const node = tagOf(h.host, "dinesh");
  h.set([room("r1")]);
  const focuses = node.focusOptions.length;
  const order = tags(h.host).map((tag) => tag.id);
  const groupNames = groups(h.host).map((group) => group.getAttribute("aria-label"));
  for (let k = 0; k < 40; k++) {
    h.step(100);
    assert.equal(tagOf(h.host, "dinesh"), node, "the same node");
    assert.equal(fake.activeElement, details(h.host).find("h2")[0], "focus stays in Details, where the selection put it");
    assert.equal(node.getAttribute("aria-pressed"), "true");
    assert.equal(node.getAttribute("tabindex"), "0");
    assert.deepEqual(tags(h.host).map((tag) => tag.id), order);
    assert.deepEqual(groups(h.host).map((group) => group.getAttribute("aria-label")), groupNames);
  }
  assert.equal(node.focusOptions.length, focuses, "focus() was not called again");
  assert.equal(h.t.spoken.length, 0);
  assert.match(details(h.host).textContent, /Dinesh/);
});

test("the camera does not follow the walker, and turning or zooming the floor mid-walk keeps it walking to the same place", () => {
  const h = open();
  select(h, "dinesh");
  h.set([room("r1")]);
  h.step(500);
  tagOf(h.host, "dinesh").focus();
  press(h, "e");
  h.step(500);
  assert.equal(walkLine(h.host), "Walking to the Fishbowl");
  menuItem(h.host, "Turn left").fire("click");
  h.step(300);
  assert.equal(walkLine(h.host), "Walking to the Fishbowl");
  finish(h);
  assert.equal(walkLine(h.host), null);
  assert.equal(walkingNow(h), false);
  const turnedDirect = open({ rooms: [room("r1")] });
  press(turnedDirect, "e");
  turnedDirect.step(300);
  menuItem(turnedDirect.host, "Turn left").fire("click");
  finish(turnedDirect);
  assert.deepEqual(positionOf(tagOf(h.host, "dinesh")), positionOf(tagOf(turnedDirect.host, "dinesh")), "after the walk the tag is where a figure seated there from the start has it");
});

test("a Needs you glow follows the person walking", () => {
  const h = open();
  h.set([room("r1")], []);
  h.step(300);
  h.set([room("r1")], [asked("r1", "dinesh")]);
  const glow = glowsOf(h.host)[0];
  assert.ok(glow, "the glow starts on the arrival");
  const first = positionOf(glow);
  h.step(500);
  assert.notDeepEqual(positionOf(glowsOf(h.host)[0]), first);
});

test("every frame of a walk paints, and a floor that is not walking paints nothing new", () => {
  const h = open();
  h.set([room("r1")]);
  const drawn = h.t.draws.length;
  h.step(100);
  h.step(100);
  assert.ok(h.t.draws.length >= drawn + 2);
  finish(h);
  const settled = h.t.draws.length;
  h.step(1000);
  assert.equal(h.t.draws.length, settled);
});

function wallSeconds(paintMs: number, frameMs: number): { took: number; intended: number } {
  const h = open();
  const realDrawn = h.t.env.drawn;
  h.t.env.drawn = (ms) => {
    h.t.state.time! += paintMs;
    realDrawn(ms);
  };
  h.set([room("r1")]);
  const calm = floorOf(inputOf({ roster }));
  const opened = floorOf(inputOf({ roster, rooms: [room("r1")] }));
  const targets = (view: typeof calm): ReadonlyMap<string, Target> => new Map(view.desks.flatMap((desk) => (desk.at === null ? [] : [[desk.personaId, seatTarget(desk.at)] as const])));
  const planned = advance(settle(targets(calm)), 0, targets(opened), pathFinder(officeOf(showPack)));
  const intended = Math.max(...[...planned.figures.values()].map((figure) => (figure.walk === null ? 0 : figure.walk.length / figure.walk.speed)));
  const start = h.t.state.time!;
  for (let frames = 0; h.t.frames.length > 0 && frames < 5000; frames++) {
    const next = start + Math.ceil((h.t.state.time! - start + 1e-9) / frameMs) * frameMs;
    h.t.state.time = Math.max(next, h.t.state.time!);
    h.t.flush();
    for (const canvas of h.t.made) canvas.calls.length = 0;
    h.t.draws.length = 0;
  }
  return { took: (h.t.state.time! - start) / 1000, intended };
}

test("a walk takes the time its length and speed say, at 60 and 120 frames a second, however long a frame's own work takes", () => {
  for (const frameMs of [1000 / 60, 1000 / 120])
    for (const paintMs of [0, 2, 4, 6]) {
      const { took, intended } = wallSeconds(paintMs, frameMs);
      console.log(`frame ${frameMs.toFixed(1)} ms, work ${paintMs} ms: the walk should take ${intended.toFixed(2)} s and took ${took.toFixed(2)} s`);
      assert.ok(intended > 5, `${intended}`);
      assert.ok(took >= intended - 0.05 && took <= intended + (2 * frameMs) / 1000 + 0.05, `frame ${frameMs.toFixed(1)} ms, work ${paintMs} ms: the walk should take ${intended.toFixed(2)} s and took ${took.toFixed(2)} s`);
    }
});

test("the 12 per second tick does not queue a second paint while the walk loop paints every frame", () => {
  const h = open({ runs: [run("r1", "gwart", { turn_running: true })] });
  h.set([room("r1")], [run("r1", "gwart", { turn_running: true })]);
  assert.equal(h.t.frames.length, 1, "the walk's frame");
  assert.equal(h.t.timers.length, 1, "the tick timer, a desk works");
  h.t.advance(250);
  assert.equal(h.t.frames.length, 1, "the tick added no paint of its own");
  finish(h);
  const idle = h.t.frames.length;
  h.t.advance(250);
  assert.ok(h.t.frames.length >= idle + 1, "with nobody walking the tick paints as before");
});

test("the walking line appears and goes without the rest of Details being rebuilt: every other node is the same object", () => {
  const h = open();
  select(h, "dinesh");
  h.set([room("r1")]);
  const body = details(h.host).find("div").find((node) => node.className === "floor-details-body")!;
  const kept = body.children.slice();
  assert.equal(walkLine(h.host), "Walking to the Fishbowl");
  h.step(300);
  h.step(300);
  assert.deepEqual(body.children.slice(), kept, "the Details body is untouched by the walk");
  const line = details(h.host).find("p").find((node) => node.className.includes("floor-details-walk"))!;
  finish(h);
  assert.equal(walkLine(h.host), null);
  assert.equal(details(h.host).find("p").find((node) => node.className.includes("floor-details-walk")), line, "the same line node");
});


const ingest = (h: Harness, type: string, data: object) => {
  const event = decodeEvent({ seq: 1, type, v: 1, at: "2026-12-03T12:00:00Z", data });
  assert.ok(event);
  h.store.ingest(event);
};

test("a hire's pins and its creation arrive one event at a time and only the newcomer walks, in from the entrance", () => {
  const people: Persona[] = [roster[0], ...["celeste", "ada", "grace"].map((id) => ({ id, name: id, role: "pm", custom: true }))];
  const h = open({ people });
  const home = Object.fromEntries(people.map((person) => [person.id, positionOf(tagOf(h.host, person.id))]));

  ingest(h, "persona.desk_set", { persona_id: "ada", from: null, to: "stealth-garage-1-1" });
  h.t.flush();
  ingest(h, "persona.desk_set", { persona_id: "grace", from: null, to: "stealth-garage-1-2" });
  h.t.flush();
  ingest(h, "persona.created", { persona_id: "dinesh", name: "Dinesh", role: "builder", custom: false });
  h.t.flush();
  h.step(300);

  for (const person of people) assert.deepEqual(positionOf(tagOf(h.host, person.id)), home[person.id], `${person.id} stayed at their desk`);
  assert.ok(tagOf(h.host, "dinesh"), "the newcomer has a tag");
  assert.equal(walkingNow(h), true, "the newcomer is on the way in");
  finish(h);
  assert.equal(walkingNow(h), false, "nothing walks once he is at his desk");
  for (const person of people) assert.deepEqual(positionOf(tagOf(h.host, person.id)), home[person.id], `${person.id} still at their desk`);
});

test("the two desk events of a swap plan one walk in the next frame, not one after each event", () => {
  const h = open();
  select(h, "jared");

  ingest(h, "persona.desk_set", { persona_id: "dinesh", from: null, to: "stealth-garage-1-2" });
  assert.equal(walkLine(h.host), null, "nothing is planned on the first event");
  ingest(h, "persona.desk_set", { persona_id: "jared", from: null, to: "stealth-garage-1-1" });
  assert.equal(walkLine(h.host), null, "nor on the second");
  h.t.flush();

  assert.equal(walkLine(h.host), "Walking to their desk", "both are planned together in the frame");
  const bystander = positionOf(tagOf(h.host, "gwart"));
  h.step(300);
  assert.deepEqual(positionOf(tagOf(h.host, "gwart")), bystander);
  finish(h);
  assert.equal(walkLine(h.host), null);
});
