import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona, Room } from "./api.ts";
import { byAttention, floorOf, floorSignature, type FloorView } from "./floormodel.ts";
import { detailsOf } from "./floornav.ts";
import { fitCamera, layoutOf, lifted, planOf, sceneOf, seatedOf, tagsOf } from "./floorscene.ts";
import { deskSpots, showPack, type PackDesk } from "./pack.ts";
import { everySeat, hostSeat, inputOf, room, spareSeats, team } from "./testing/floorkit.ts";

const ownSeats = Object.entries(everySeat).filter(([id]) => id !== "erlich");

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true };
const ada: Persona = { id: "ada", name: "Ada", role: "pm", custom: true };
const everyone = [...roster, celeste, ada];
const plan = planOf(showPack);
const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
const key = (at: [number, number]) => at.join(",");
const hostOf = (people: Persona[], id: string): Persona[] => people.map((person) => (person.id === id ? { ...person, role: "host" } : person.role === "host" ? { ...person, role: "pm" } : person));
const deskOf = (view: FloorView, id: string) => view.desks.find((desk) => desk.personaId === id)!;
const viewOf = (people: Persona[], rooms: Room[] = []) => floorOf(inputOf({ roster: people, rooms }));
const sorted = (ids: string[]) => [...ids].sort();
const named = (id: string): Persona => ({ id, name: id, role: "pm", custom: true });
const at = (view: FloorView, id: string) => deskOf(view, id).at;

function assertOneFloor(people: Persona[], rooms: Room[] = []): FloorView {
  const view = viewOf(people, rooms);
  const scene = sceneOf(showPack, view);
  const wanted = sorted(people.map((person) => person.id));
  const list = sorted(byAttention(view).flatMap((group) => group.desks.map((desk) => desk.personaId)));
  const map = sorted(tagsOf(showPack, view, layout).map((tag) => tag.personaId));
  const figures = sorted(scene.objects.flatMap((object) => (object.kind === "figure" && object.personaId !== null ? [object.personaId] : [])));

  assert.deepEqual(list, wanted, "the List");
  assert.deepEqual(map, wanted, "the Map's tags");
  assert.deepEqual(figures, wanted, "the Map's figures");
  const spots = seatedOf(view).map(({ at: spot }) => key(spot));
  assert.equal(new Set(spots).size, spots.length, "no desk has two figures");
  for (const empty of scene.spare) assert.equal(spots.includes(key(empty)), false, `an empty desk at ${empty} has no figure on it`);
  assert.equal(new Set(scene.spare.map(key)).size, scene.spare.length, "no empty desk is drawn twice");
  const everyDesk = deskSpots(showPack).map(key);
  const accounted = [...view.desks.flatMap((desk) => (desk.at === null || desk.atWarRoom ? [] : [key(desk.at)])), ...scene.spare.map(key)];
  assert.deepEqual(sorted(accounted), sorted(everyDesk), "every desk is occupied or drawn empty");
  const host = people.find((person) => person.role === "host");
  if (host !== undefined) assert.deepEqual(deskOf(view, host.id).seat, hostSeat, "the host's own desk is the host seat");
  return view;
}

test("the default roster: the host at the host seat, everyone else at their own desk, the spare desks empty", () => {
  const view = assertOneFloor(roster);

  assert.deepEqual(at(view, "erlich"), hostSeat.at);
  for (const [id, seat] of ownSeats) assert.deepEqual(at(view, id), seat.at, id);
  assert.deepEqual(sceneOf(showPack, view).spare, spareSeats.map((desk) => desk.at));
});

test("a custom persona made host takes the host seat and the old host takes the first spare desk", () => {
  const view = assertOneFloor(hostOf(everyone, "celeste"));

  assert.deepEqual(at(view, "celeste"), hostSeat.at);
  assert.deepEqual(at(view, "erlich"), spareSeats[0].at);
  assert.equal(deskOf(view, "erlich").room, "stealth-garage");
  assert.deepEqual(sceneOf(showPack, view).spare, []);
});

test("a pack persona made host leaves their own desk to the next persona without one, in roster order", () => {
  const view = assertOneFloor(hostOf(everyone, "richard"));

  assert.deepEqual(at(view, "richard"), hostSeat.at);
  assert.deepEqual(at(view, "erlich"), spareSeats[0].at);
  assert.deepEqual(at(view, "celeste"), spareSeats[1].at);
  assert.deepEqual(at(view, "ada"), everySeat.richard.at);
  assert.deepEqual(sceneOf(showPack, view).spare, []);
  assert.deepEqual(deskOf(view, "richard").seat, hostSeat);
});

test("a vacated desk nobody takes is drawn empty", () => {
  const view = assertOneFloor(hostOf(roster, "richard"));

  assert.deepEqual(at(view, "erlich"), spareSeats[0].at);
  assert.deepEqual(sceneOf(showPack, view).spare, [spareSeats[1].at, everySeat.richard.at]);
});

test("a desk in another room vacated by a new host is taken in that room", () => {
  const view = assertOneFloor(hostOf(everyone, "gilfoyle"));

  assert.deepEqual(at(view, "ada"), everySeat.gilfoyle.at);
  assert.equal(deskOf(view, "ada").room, "goethe");
});

test("swapping back puts every persona where they were", () => {
  const places = (view: FloorView) => view.desks.map((desk) => [desk.personaId, desk.room, desk.at]);
  const before = places(viewOf(everyone));
  const there = assertOneFloor(hostOf(everyone, "richard"));
  const back = assertOneFloor(hostOf(hostOf(everyone, "richard"), "erlich"));

  assert.notDeepEqual(places(there), before);
  assert.deepEqual(places(back), before);
});

test("nineteen personas with a custom host fill all nineteen desks", () => {
  const view = assertOneFloor(hostOf(everyone, "celeste"));

  assert.equal(seatedOf(view).length, 19);
  assert.equal(new Set(seatedOf(view).map(({ at: spot }) => key(spot))).size, 19);
  assert.equal(view.desks.every((desk) => desk.at !== null), true);
});

test("a twentieth persona, which the engine refuses, has no desk and nothing crashes", () => {
  const extra: Persona = { id: "extra", name: "Extra", role: "qa" };
  const view = viewOf(hostOf([...everyone, extra], "celeste"));

  assert.equal(deskOf(view, "extra").at, null);
  assert.equal(seatedOf(view).length, 19);
  assert.equal(sceneOf(showPack, view).seats.length, 19);
});

test("a host in a war room sits in the Fishbowl and the host seat is drawn empty, then the host is back when the room closes", () => {
  const people = hostOf(everyone, "celeste");
  const open = room("r1", { moderator: { id: "celeste", name: "Celeste", role: "host" } });
  const during = assertOneFloor(people, [open]);

  assert.equal(deskOf(during, "celeste").atWarRoom, true);
  assert.deepEqual([deskOf(during, "celeste").room, at(during, "celeste")], ["fishbowl", showPack.warRoomSeats.host.at]);
  assert.deepEqual(deskOf(during, "celeste").seat, hostSeat);
  const empty = sceneOf(showPack, during).spare.map(key);
  assert.equal(empty.includes(key(hostSeat.at)), true);
  assert.equal(empty.includes(key(everySeat.dinesh.at)), true);
  assert.equal(empty.includes(key(everySeat.gilfoyle.at)), true);
  assert.equal(detailsOf(deskOf(during, "celeste"), showPack).roomId, "fishbowl");
  assert.equal(deskOf(during, "erlich").atWarRoom, false);
  assert.deepEqual(at(during, "erlich"), spareSeats[0].at);

  const after = assertOneFloor(people, [{ ...open, state: "closed", ended_at: "2026-12-01T13:00:00Z" }]);
  assert.deepEqual(at(after, "celeste"), hostSeat.at);
  assert.equal(floorSignature(after), floorSignature(assertOneFloor(people)));
});

test("a war room moves nobody but the three in it, whoever the host is", () => {
  const people = hostOf(everyone, "celeste");
  const calm = assertOneFloor(people);
  const during = assertOneFloor(people, [room("r1")]);

  for (const desk of during.desks.filter((candidate) => !["dinesh", "gilfoyle", "erlich"].includes(candidate.personaId))) assert.deepEqual(desk.at, at(calm, desk.personaId), desk.personaId);
});

function rng(seed: number) {
  let state = seed >>> 0;
  return () => {
    state ^= state << 13;
    state >>>= 0;
    state ^= state >>> 17;
    state ^= state << 5;
    state >>>= 0;
    return state / 4294967296;
  };
}

test("over random sequences of swaps on a full and a short roster, with and without a war room, the List and the Map agree, no desk is shared and every desk is occupied or drawn empty unless its pack persona is off the roster", () => {
  for (let seed = 1; seed <= 25; seed++) {
    const next = rng(seed * 2654435761);
    let people = next() < 0.5 ? everyone : roster;
    for (let step = 0; step < 12; step++) {
      people = hostOf(people, people[Math.floor(next() * people.length)].id);
      const host = people.find((person) => person.role === "host")!;
      const rooms = next() < 0.4 ? [room("r1", { moderator: { id: host.id, name: host.name, role: "host" } })] : [];
      const view = assertOneFloor(people, rooms);
      for (const desk of view.desks) {
        const own: PackDesk | undefined = ownSeats.find(([id]) => id === desk.personaId)?.[1];
        if (desk.role !== "host" && own !== undefined) assert.deepEqual(desk.seat, own, `${desk.personaId} keeps their own desk (seed ${seed})`);
      }
    }
  }
});

test("a custom persona whose id is a name every object inherits gets a desk of its own, as a guest, as host and in a war room", () => {
  for (const id of ["constructor", "toString", "valueOf", "hasOwnProperty", "__proto__"]) {
    const guest = [...roster, named(id)];
    const asGuest = assertOneFloor(guest);
    assert.deepEqual(at(asGuest, id), spareSeats[0].at, `${id} sits at the spare desk`);
    const asHost = assertOneFloor(hostOf(guest, id));
    assert.deepEqual(at(asHost, id), hostSeat.at, `${id} sits at the host seat`);
    assert.deepEqual(at(asHost, "erlich"), spareSeats[0].at, `${id}: Erlich takes the spare desk`);
    const party = { id, name: id, role: "pm" };
    const inRoom = assertOneFloor(guest, [room("r1", { parties: [party, { id: "gilfoyle", name: "Gilfoyle", role: "reviewer" }] })]);
    assert.deepEqual([deskOf(inRoom, id).room, at(inRoom, id)], ["fishbowl", showPack.warRoomSeats.partyA.at], `${id} sits in the Fishbowl`);
    assert.equal(sceneOf(showPack, inRoom).spare.every((spot) => spot !== undefined), true);
    const hosting = assertOneFloor(hostOf(guest, id), [room("r1", { moderator: { id, name: id, role: "host" } })]);
    assert.deepEqual(at(hosting, id), showPack.warRoomSeats.host.at, `${id} moderates from the Fishbowl`);
  }
});

test("a short roster with a custom host leaves the vacated desks and the absent personas' desks drawn empty", () => {
  const short = roster.filter((person) => !["dinesh", "gilfoyle"].includes(person.id));
  const view = assertOneFloor(hostOf([...short, named("celeste")], "celeste"));

  assert.deepEqual(at(view, "erlich"), spareSeats[0].at);
  assert.equal(seatedOf(view).length, 16);
});

test("tags of neighbouring desks in a row are never both low, the spare desk's included", () => {
  const rows = new Map<number, [number, number][]>();
  for (const spot of showPack.desks.filter((desk) => desk.room === "stealth-garage").map((desk) => desk.at)) rows.set(spot[1], [...(rows.get(spot[1]) ?? []), spot]);
  for (const spots of rows.values()) {
    const row = [...spots].sort((a, b) => a[0] - b[0]);
    row.slice(1).forEach((spot, i) => assert.notEqual(lifted(showPack, spot), lifted(showPack, row[i]), `${row[i]} and ${spot}`));
  }
});
