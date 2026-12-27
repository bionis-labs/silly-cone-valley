import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona } from "./api.ts";
import { byAttention, floorOf, type FloorView } from "./floormodel.ts";
import { officeOf } from "./flooroffice.ts";
import { pathFinder } from "./floorpath.ts";
import { fitCamera, layoutOf, planOf, sceneOf, seatedOf, tagsOf } from "./floorscene.ts";
import { advance, seatTarget, settle, walkingOf, type Target } from "./floorwalker.ts";
import { assignDesks, hostDeskOf, showPack } from "./pack.ts";
import { Store } from "./store.ts";
import { decodeEvent } from "./events.ts";
import { inputOf, team } from "./testing/floorkit.ts";

type TableSitter = { id: string; role: string; desk: string | null; home?: boolean };
type TableCase = { name: string; roster: TableSitter[]; seats: { id: string; desk: string | null }[] };

const table = JSON.parse(readFileSync(new URL("../../domain/testdata/seatrule.json", import.meta.url), "utf8")) as TableCase[];
const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true };
const deskIds = showPack.desks.map((desk) => desk.id);
const key = (at: [number, number]) => at.join(",");
const deskOf = (view: FloorView, id: string) => view.desks.find((desk) => desk.personaId === id)!;
const withDesk = (people: Persona[], id: string, desk: string | null): Persona[] => people.map((person) => (person.id === id ? { ...person, desk } : person));

test("the seat rule gives every roster of the shared table exactly the desks the engine's rule gives", () => {
  assert.ok(table.length >= 15);
  for (const entry of table) {
    const { seats } = assignDesks(showPack, entry.roster.map((sitter) => ({ id: sitter.id, role: sitter.role, desk: sitter.desk, dismissed: sitter.home === true })));
    const got = entry.seats.map((answer) => ({ id: answer.id, desk: seats.get(answer.id)?.id ?? null }));
    assert.deepEqual(got, entry.seats, entry.name);
    for (const sitter of entry.roster) if (sitter.home === true) assert.equal(seats.has(sitter.id), false, `${entry.name}: ${sitter.id} was sent home`);
  }
});

test("an explicit desk wins over the persona's own desk and sends the owner of that desk to the spare desk", () => {
  const view = floorOf(inputOf({ roster: withDesk([...roster, celeste], "celeste", "stealth-garage-1-1") }));

  assert.equal(deskOf(view, "celeste").seat?.id, "stealth-garage-1-1");
  assert.equal(deskOf(view, "dinesh").seat?.id, "stealth-garage-3-4");
  assert.deepEqual(deskOf(view, "celeste").at, showPack.desks.find((desk) => desk.id === "stealth-garage-1-1")!.at);
});

test("an explicit desk that does not exist, the host desk for a non-host, a second claim on one desk and a sent-home persona's desk are all ignored", () => {
  const people = [
    ...roster.slice(0, 3),
    { ...celeste, desk: "pitch-deck" },
    { id: "g1", name: "G1", role: "qa", custom: true, desk: "no-such-desk" },
    { id: "g2", name: "G2", role: "qa", custom: true, desk: "bansuri" },
    { id: "g3", name: "G3", role: "qa", custom: true, desk: "bansuri" },
  ];
  const { seats } = assignDesks(showPack, people);

  assert.equal(seats.get("erlich")?.id, "pitch-deck");
  assert.equal(seats.get("celeste")?.id, "stealth-garage-3-4", "the host desk is not theirs");
  assert.equal(seats.get("g2")?.id, "bansuri");
  assert.notEqual(seats.get("g3")?.id, "bansuri");
  assert.notEqual(seats.get("g1")?.id, undefined);
  assert.equal(new Set([...seats.values()].map((desk) => desk?.id)).size, seats.size, "no two on one desk");
  const gone = assignDesks(showPack, [{ id: "erlich", role: "host" }, { id: "dinesh", role: "builder" }, { id: "celeste", role: "pm", desk: "stealth-garage-1-1", dismissed: true }]);
  assert.equal(gone.seats.get("dinesh")?.id, "stealth-garage-1-1");
  assert.equal(gone.seats.has("celeste"), false);
});

test("a desk id from an older build is no desk: the persona is seated automatically and nothing throws", () => {
  const old = ["tinfoil-booth", "data-lake", "capn-table", "bullpen-1-1"];
  const people = [roster[0], { id: "gilfoyle", name: "Gilfoyle", role: "reviewer", desk: "tinfoil-booth" }, { ...celeste, desk: "bullpen-1-1" }, { id: "visitor", name: "Visitor", role: "pm", custom: true, desk: "capn-table" }];
  const { seats } = assignDesks(showPack, people);

  assert.equal(seats.get("gilfoyle")?.id, "goethe", "at his own desk");
  assert.equal(seats.get("celeste")?.id, "stealth-garage-3-4");
  assert.equal(seats.get("visitor")?.id, "stealth-garage-3-5");
  assert.equal(old.every((id) => !deskIds.includes(id)), true);
});

test("with a small roster everyone still has a desk: the spare desks first, then the desks of people who are not hired, and every desk nobody sits at is free", () => {
  const guests: Persona[] = ["a", "b", "c", "d"].map((id) => ({ id: `guest-${id}`, name: id, role: "pm", custom: true }));
  const view = floorOf(inputOf({ roster: [roster[0], ...guests] }));

  assert.deepEqual(view.desks.map((desk) => desk.seat?.id), ["pitch-deck", "stealth-garage-3-4", "stealth-garage-3-5", "stealth-garage-1-1", "stealth-garage-1-2"]);
  assert.equal(view.free.length, 14);
});

test("a swap of two explicit desks moves only the two figures", () => {
  const before = floorOf(inputOf({ roster }));
  const swapped = withDesk(withDesk(roster, "dinesh", "stealth-garage-1-2"), "jared", "stealth-garage-1-1");
  const after = floorOf(inputOf({ roster: swapped }));

  assert.deepEqual(deskOf(after, "dinesh").at, deskOf(before, "jared").at);
  assert.deepEqual(deskOf(after, "jared").at, deskOf(before, "dinesh").at);
  for (const desk of before.desks.filter((candidate) => !["dinesh", "jared"].includes(candidate.personaId))) assert.deepEqual(deskOf(after, desk.personaId).at, desk.at, desk.personaId);
});

function rng(seed: number) {
  let state = seed >>> 0;
  return () => {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
    return state / 2 ** 32;
  };
}

test("property: over random rosters, explicit desks (valid or not) and swaps, no desk has two figures, everyone has a desk up to nineteen and the host sits at the host desk", () => {
  const plan = planOf(showPack);
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
  for (let seed = 1; seed <= 40; seed++) {
    const next = rng(seed * 2654435761);
    const count = 2 + Math.floor(next() * 18);
    const pool = [...roster.slice(1)];
    const people: Persona[] = [roster[0]];
    while (people.length < count) {
      if (pool.length > 0 && next() < 0.5) people.push(pool.splice(Math.floor(next() * pool.length), 1)[0]);
      else people.push({ id: `guest-${people.length}`, name: `Guest ${people.length}`, role: "pm", custom: true });
    }
    let current = people;
    for (let step = 0; step < 15; step++) {
      const pick = 1 + Math.floor(next() * (current.length - 1));
      const roll = next();
      const view0 = floorOf(inputOf({ roster: current }));
      if (roll < 0.35) {
        const other = 1 + Math.floor(next() * (current.length - 1));
        const a = deskOf(view0, current[pick].id).seat?.id;
        const b = deskOf(view0, current[other].id).seat?.id;
        if (a && b && pick !== other) current = withDesk(withDesk(current, current[pick].id, b), current[other].id, a);
      } else if (roll < 0.8) {
        current = withDesk(current, current[pick].id, next() < 0.15 ? null : deskIds[Math.floor(next() * deskIds.length)]);
      } else {
        current = withDesk(current, current[pick].id, "nowhere");
      }
      const view = floorOf(inputOf({ roster: current }));
      const scene = sceneOf(showPack, view);
      const spots = seatedOf(view).map(({ at }) => key(at));
      assert.equal(spots.length, current.length, `seed ${seed} step ${step}: everyone has a desk`);
      assert.equal(new Set(spots).size, spots.length, `seed ${seed} step ${step}: no desk has two figures`);
      assert.deepEqual(deskOf(view, current[0].id).seat, hostDeskOf(showPack), "the host sits at the host desk");
      for (const empty of scene.spare) assert.equal(spots.includes(key(empty)), false);
      const listed = byAttention(view).flatMap((group) => group.desks.map((desk) => desk.personaId)).sort();
      assert.deepEqual(listed, current.map((person) => person.id).sort());
      assert.deepEqual(tagsOf(showPack, view, layout).map((tag) => tag.personaId).sort(), listed);
    }
  }
});

const office = officeOf(showPack);
const finder = pathFinder(office);
const targetsOf = (view: FloorView): ReadonlyMap<string, Target> => new Map(view.desks.flatMap((desk) => (desk.at === null ? [] : [[desk.personaId, seatTarget(desk.at)] as const])));

test("a desk change makes the walker plan a walk from the old desk to the new one, and the swap walks both", () => {
  const before = floorOf(inputOf({ roster }));
  const moved = floorOf(inputOf({ roster: withDesk([...roster, celeste], "celeste", "fife") }));
  const calm = floorOf(inputOf({ roster: [...roster, celeste] }));
  const state = advance(settle(targetsOf(calm)), 0, targetsOf(moved), finder);
  const walk = state.figures.get("celeste")!;
  assert.ok(walk.walk !== null, "Celeste walks");
  assert.deepEqual(walk.pos, seatTarget(deskOf(calm, "celeste").at!).place, "from the old desk");
  assert.deepEqual(walkingOf(state).size, 2, "Celeste and LaFlamme, who takes her old desk, are the only movers");

  const swapped = floorOf(inputOf({ roster: withDesk(withDesk(roster, "dinesh", "stealth-garage-1-2"), "jared", "stealth-garage-1-1") }));
  const both = advance(settle(targetsOf(before)), 0, targetsOf(swapped), finder);
  assert.deepEqual([...walkingOf(both).keys()].sort(), ["dinesh", "jared"]);
});

test("a persona.desk_set event updates the persona and the seat rule re-seats without a reload", () => {
  const store = new Store();
  store.setPersonas([roster[0], roster[3], celeste]);
  const event = (type: string, data: object) => decodeEvent({ seq: 1, type, v: 1, at: "2026-12-02T12:00:00Z", data })!;
  let changes = 0;
  store.subscribe(() => void changes++);

  store.ingest(event("persona.desk_set", { persona_id: "celeste", from: null, to: "fife" }));
  assert.equal(store.personaOf("celeste")?.desk, "fife");
  assert.equal(assignDesks(showPack, store.roster).seats.get("celeste")?.id, "fife");
  assert.equal(changes, 1);

  store.ingest(event("persona.desk_set", { persona_id: "celeste", from: "fife", to: null }));
  assert.equal(store.personaOf("celeste")?.desk, null);
  assert.equal(assignDesks(showPack, store.roster).seats.get("celeste")?.id, "stealth-garage-3-4");
  store.ingest(event("persona.desk_set", { persona_id: "ghost", from: null, to: "bansuri" }));
  assert.equal(store.personaOf("ghost"), undefined);
  assert.throws(() => decodeEvent({ seq: 1, type: "persona.desk_set", v: 1, at: "x", data: { persona_id: "celeste", from: 3, to: null } }), /string_or_null/);
});
