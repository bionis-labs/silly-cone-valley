import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Task } from "./api.ts";
import { floorOf, type Desk, type FloorView } from "./floormodel.ts";
import { commandOf, detailsOf, edgeId, floorGestures, floorHelp, floorHelpWithoutLetters, floorKeys, groupLabel, mapLabel, nearestId, roomStep, selectionOf, type Dir } from "./floornav.ts";
import { fitCamera, layoutOf, planOf, project, tagLevel, tagsOf, type Camera } from "./floorscene.ts";
import { showPack } from "./pack.ts";
import { approval, goal, inputOf, run, task, team } from "./testing/floorkit.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const plan = planOf(showPack);
const stage = (w: number, h: number, cam: Camera = fitCamera(plan)) => layoutOf(plan, w, h, cam);
const calm = () => floorOf(inputOf({ roster }));
const noMods = { ctrl: false, meta: false, alt: false };

const flagged = (kinds: Record<string, "needs_you" | "coned_off">): FloorView => {
  const view = calm();
  return {
    ...view,
    desks: view.desks.map((desk): Desk => {
      const kind = kinds[desk.personaId];
      if (kind === undefined) return desk;
      return { ...desk, state: kind === "needs_you" ? { kind } : { kind, task: { id: `t-${desk.personaId}`, title: "Stopped" }, reason: "safety stop" } };
    }),
  };
};

const pointsAt = (view: FloorView, w = 1000, h = 760) => {
  const layout = stage(w, h);
  return tagsOf(showPack, view, layout).map((tag) => {
    const [x, y] = project(layout, tag.at[0] + 1, tag.at[1] - 0.5);
    return { id: tag.personaId, x, y };
  });
};

test("an arrow key goes to the nearest desk in that direction on the screen, and stays where it is when nothing lies that way", () => {
  const points = pointsAt(calm());
  const go = (from: string, dir: Dir) => nearestId(points, from, dir);
  assert.equal(go("dinesh", "right"), "jared");
  assert.equal(go("jared", "left"), "dinesh");
  assert.equal(go("dinesh", "down"), "richard");
  assert.equal(go("richard", "up"), "dinesh");
  assert.equal(go("richard", "right"), "bighead");
  assert.equal(go("bighead", "left"), "richard");
  assert.equal(go("richard", "down"), "gwart");
  assert.equal(go("dinesh", "left"), "erlich");
  assert.equal(go("richard", "left"), "erlich");
  assert.equal(go("erlich", "up"), "dinesh");
  assert.equal(go("erlich", "right"), "gwart");
  assert.equal(go("monica", "right"), "becky");
  assert.equal(go("becky", "right"), "gilfoyle");
  assert.equal(go("becky", "down"), "danny");
  assert.equal(go("gilfoyle", "down"), "laurie");
  assert.equal(go("laurie", "down"), "laflamme");
  assert.equal(go("laflamme", "left"), "john");
  assert.equal(go("dinesh", "up"), null);
  assert.equal(go("erlich", "down"), null);
  assert.equal(go("laurie", "right"), null);
  assert.equal(go("nobody", "right"), null);
});

test("from any desk the four arrows reach every other desk", () => {
  const points = pointsAt(calm());
  const dirs: Dir[] = ["left", "right", "up", "down"];
  for (const start of points) {
    const seen = new Set([start.id]);
    const queue = [start.id];
    while (queue.length > 0) {
      const from = queue.shift()!;
      for (const dir of dirs) {
        const next = nearestId(points, from, dir);
        if (next !== null && !seen.has(next)) {
          seen.add(next);
          queue.push(next);
        }
      }
    }
    assert.equal(seen.size, points.length, `from ${start.id}`);
  }
});

test("a tie goes to the earlier desk, and a desk at the same spot is not 'to the right'", () => {
  const points = [
    { id: "a", x: 0, y: 0 },
    { id: "b", x: 10, y: 5 },
    { id: "c", x: 10, y: -5 },
    { id: "d", x: 0.2, y: 0 },
  ];
  assert.equal(nearestId(points, "a", "right"), "b");
  assert.equal(nearestId(points, "a", "down"), "b");
  assert.equal(nearestId(points, "a", "left"), null);
});

test("Page Up and Page Down move between rooms in plan order, to the room's first desk, and stop at the ends", () => {
  const seats = tagsOf(showPack, calm(), stage(1000, 760)).map((tag) => ({ id: tag.personaId, room: tag.room }));
  const rooms = [...new Set(seats.map((seat) => seat.room))];
  assert.deepEqual(rooms, ["pitch-deck", "stealth-garage", "goethe", "bansuri", "fife"]);
  const first = (room: string) => seats.find((seat) => seat.room === room)!.id;
  assert.equal(roomStep(seats, "erlich", 1), first("stealth-garage"));
  assert.equal(roomStep(seats, "john", 1), "gilfoyle");
  assert.equal(roomStep(seats, "russ", -1), first("pitch-deck"));
  assert.equal(roomStep(seats, "gilfoyle", -1), first("stealth-garage"));
  assert.equal(roomStep(seats, "erlich", -1), null);
  assert.equal(roomStep(seats, "laflamme", 1), null);
  assert.equal(roomStep(seats, "nobody", 1), null);
});

test("Home and End are the first and the last desk of the floor, and an empty floor has none", () => {
  assert.equal(edgeId(["richard", "erlich", "laflamme"], "first"), "richard");
  assert.equal(edgeId(["richard", "erlich", "laflamme"], "last"), "laflamme");
  assert.equal(edgeId([], "first"), null);
  assert.equal(edgeId([], "last"), null);
});

test("each key is one command, a modified key is none, and a single letter works in either case", () => {
  const key = (name: string) => commandOf(name, noMods);
  assert.deepEqual(key("ArrowLeft"), { kind: "move", dir: "left" });
  assert.deepEqual(key("ArrowDown"), { kind: "move", dir: "down" });
  assert.deepEqual(key("PageUp"), { kind: "room", step: -1 });
  assert.deepEqual(key("PageDown"), { kind: "room", step: 1 });
  assert.deepEqual(key("Home"), { kind: "edge", end: "first" });
  assert.deepEqual(key("End"), { kind: "edge", end: "last" });
  assert.deepEqual(key("Escape"), { kind: "clear" });
  assert.deepEqual([key("l"), key("L")], [{ kind: "list" }, { kind: "list" }]);
  assert.deepEqual([key("d"), key("D")], [{ kind: "describe" }, { kind: "describe" }]);
  assert.deepEqual(key("?"), { kind: "help" });
  assert.deepEqual([key("o"), key("O")], [{ kind: "menu" }, { kind: "menu" }]);
  assert.deepEqual([key("n"), key("N")], [{ kind: "needs" }, { kind: "needs" }]);
  assert.equal(key("m"), null);
  assert.deepEqual([key("q"), key("Q")], [{ kind: "turn", way: "left" }, { kind: "turn", way: "left" }]);
  assert.deepEqual([key("e"), key("E")], [{ kind: "turn", way: "right" }, { kind: "turn", way: "right" }]);
  assert.equal(key("z"), null);
  assert.equal(key("Z"), null);
  assert.deepEqual([key("+"), key("=")], [{ kind: "zoom", way: "in" }, { kind: "zoom", way: "in" }]);
  assert.deepEqual([key("-"), key("_")], [{ kind: "zoom", way: "out" }, { kind: "zoom", way: "out" }]);
  assert.deepEqual(key("0"), { kind: "fit" });
  for (const other of ["a", "Enter", " ", "Tab", "1", "x", "F5"]) assert.equal(key(other), null, other);
  for (const mods of [{ ...noMods, ctrl: true }, { ...noMods, meta: true }, { ...noMods, alt: true }]) {
    for (const name of ["l", "d", "?", "o", "n", "+", "-", "0", "ArrowLeft", "Home", "Escape", "PageDown"]) assert.equal(commandOf(name, mods), null, name);
  }
});

test("the help sentence names every key the floor answers to", () => {
  for (const word of ["Arrow keys", "Page Up", "Page Down", "Home", "End", "Space", "Enter", "Escape", "N shows", "O opens", "question mark", "L shows", "D describes", "Plus and minus", "zero fits", "Q and E"]) assert.ok(floorHelp.includes(word), word);
  assert.ok(!floorHelp.includes("Z "));
});

test("with single-key shortcuts off the help names no letter key and points at the office menu", () => {
  for (const word of ["Arrow keys", "Page Up", "Page Down", "Home", "End", "Space", "Enter", "Escape", "office menu"]) assert.ok(floorHelpWithoutLetters.includes(word), word);
  assert.ok(!/ [A-Z] (shows|opens|describes)/.test(floorHelpWithoutLetters));
});

test("the keys list names every command key and the gestures list every pointer gesture of the office", () => {
  const keys = floorKeys.map((line) => line.keys).join(" | ");
  for (const name of ["Arrow keys", "Page Up", "Page Down", "Home", "End", "Space", "Enter", "Escape", "N", "O", "L", "D", "Plus", "0", "Q, E", "?"]) assert.ok(keys.split(" | ").some((entry) => entry.includes(name)), name);
  const gestures = floorGestures.map((line) => line.keys).join(" | ");
  for (const word of ["Click a person", "Double-click a person", "Drag a person", "empty desk", "cone", "console", "lamp", "wall", "wheel", "Right-drag", "Double-click the floor"]) assert.ok(gestures.includes(word), word);
  for (const line of [...floorKeys, ...floorGestures]) assert.ok(line.keys.trim() !== "" && line.does.trim() !== "");
  assert.equal(new Set(floorKeys.map((line) => line.keys)).size, floorKeys.length);
});

test("every letter key that commandOf answers to appears in the keys list", () => {
  const listed = new Set(floorKeys.flatMap((line) => line.keys.split(/,\s*| /)).map((word) => word.toUpperCase()));
  for (const letter of ["l", "d", "o", "n", "q", "e"]) {
    assert.notEqual(commandOf(letter, noMods), null, letter);
    assert.ok(listed.has(letter.toUpperCase()), letter);
  }
  assert.ok(listed.has("?"));
});

test("the floor is a region named with the number of personas on the map, and a room's group says how many need you", () => {
  assert.equal(mapLabel(calm()), "Floor, 17 personas");
  assert.equal(mapLabel({ ...calm(), desks: [calm().desks[0]] }), "Floor, 1 persona");
  assert.equal(mapLabel({ ...calm(), desks: [] }), "Floor, 0 personas");
  const view = flagged({ dinesh: "needs_you", jared: "needs_you", gwart: "coned_off" });
  const garage = view.desks.filter((desk) => desk.room === "stealth-garage");
  assert.equal(groupLabel("Stealth garage", garage), "Stealth garage, 13 personas, 2 need you, 1 coned off");
  assert.equal(groupLabel("Stealth garage", garage.slice(0, 1).map((desk) => ({ ...desk, state: { kind: "needs_you" } }))), "Stealth garage, 1 persona, 1 needs you");
  assert.equal(groupLabel("Pitch deck", view.desks.filter((desk) => desk.room === "pitch-deck")), "Pitch deck, 1 persona");
});

test("a persona with no desk is not counted on the map", () => {
  const extra = [1, 2, 3].map((n) => ({ id: `new-${n}`, name: `New ${n}`, role: "builder" }));
  const view = floorOf(inputOf({ roster: [...roster, ...extra] }));
  assert.equal(view.desks.length, 20);
  assert.equal(mapLabel(view), "Floor, 19 personas");
});

test("a selected desk keeps at least a name pill at dot level, and is a card at card level", () => {
  assert.equal(tagLevel("dot", "idle", true), "pill");
  assert.equal(tagLevel("dot", "idle", false), "dot");
  assert.equal(tagLevel("pill", "working", true), "pill");
  assert.equal(tagLevel("card", "idle", true), "card");
  const tags = tagsOf(showPack, calm(), stage(375, 337), "gwart");
  assert.deepEqual(tags.filter((tag) => tag.level === "pill").map((tag) => tag.personaId), ["gwart"]);
});

test("a selection is kept while the persona has a desk, and dropped when it leaves the roster or has no desk", () => {
  const view = calm();
  assert.equal(selectionOf(view, "gwart"), "gwart");
  assert.equal(selectionOf(view, null), null);
  assert.equal(selectionOf(view, "ghost"), null);
  assert.equal(selectionOf({ ...view, desks: view.desks.filter((desk) => desk.personaId !== "gwart") }, "gwart"), null);
  const extra = [1, 2, 3].map((n) => ({ id: `new-${n}`, name: `New ${n}`, role: "builder" }));
  assert.equal(selectionOf(floorOf(inputOf({ roster: [...roster, ...extra] })), "new-3"), null);
  assert.equal(selectionOf(floorOf(inputOf({ roster: [...roster, ...extra] })), "new-2"), "new-2");
  assert.equal(selectionOf(floorOf(inputOf({ roster: [...roster, ...extra] })), "new-1"), "new-1");
});

const tasks = (...list: Partial<Task>[]) => list.map((extra, i) => task(`t${i + 1}`, extra));
const deskOf = (view: FloorView, id: string) => view.desks.find((desk) => desk.personaId === id)!;

test("the Details of an idle desk are the person and a link to the conversation, and nothing else", () => {
  const details = detailsOf(deskOf(calm(), "gwart"), showPack);
  assert.deepEqual(
    { ...details, parts: undefined },
    { personaId: "gwart", name: "Gwart", role: "builder", look: showPack.looks.gwart, title: "", props: [], room: "Stealth garage", roomId: "stealth-garage", state: "idle", word: "Idle", parts: undefined, activity: [], also: [], progress: null, needs: [], warRooms: [], runId: null, links: [{ label: "Open profile", href: "#/team/gwart/profile" }, { label: "Open conversation", href: "#/team/gwart" }, { label: "Open a war room", href: "#/rooms/new/gwart" }] },
  );
  assert.deepEqual(details.parts, []);
});

test("the Details of a needs-you desk list every need with its own link, and do not say the first one twice", () => {
  const view = floorOf(
    inputOf({
      roster,
      runs: [run("r1", "dinesh", { approvals: [approval("a1")] })],
      tasks: tasks({ title: "Ship it", persona_id: "dinesh", state: "verified" }),
      goals: [],
    }),
  );
  const details = detailsOf(deskOf(view, "dinesh"), showPack);
  assert.equal(details.state, "needs_you");
  assert.deepEqual(details.needs.map((need) => [need.label, need.href]), [["Open the request", "#/inbox"], ["Open the task", "#/tasks/t1"]]);
  assert.deepEqual(details.parts, []);
  assert.deepEqual(details.links, [{ label: "Open profile", href: "#/team/dinesh/profile" }, { label: "Open conversation", href: "#/team/dinesh" }, { label: "Open a war room", href: "#/rooms/new/dinesh" }]);
  assert.ok(details.needs[0].text.startsWith("Bash: "));
});

test("a host with a plan waiting gets Open the goal", () => {
  const view = floorOf(inputOf({ roster, goals: [goal("g1", { state: "proposed" })] }));
  const details = detailsOf(deskOf(view, "erlich"), showPack);
  assert.deepEqual(details.needs.map((need) => [need.label, need.href]), [["Open the goal", "#/goals/g1"]]);
  assert.equal(details.needs[0].source, "app");
});

test("the Details of a desk with a task link to the task, and a task that is already a need is not linked twice", () => {
  const working = floorOf(inputOf({ roster, runs: [run("r1", "carla")], tasks: tasks({ title: "Build it", persona_id: "carla", run_id: "r1", state: "active" }) }));
  const carla = detailsOf(deskOf(working, "carla"), showPack);
  assert.equal(carla.state, "working");
  assert.deepEqual(carla.links.map((link) => [link.label, link.href]), [["Open profile", "#/team/carla/profile"], ["Open conversation", "#/team/carla"], ["Open the task", "#/tasks/t1"], ["Open a war room", "#/rooms/new/carla"]]);
  assert.deepEqual(carla.parts, [{ kind: "model", text: "Build it" }]);
  const review = floorOf(inputOf({ roster, tasks: tasks({ title: "Check it", persona_id: "gwart", state: "verifying" }) }));
  assert.deepEqual(detailsOf(deskOf(review, "gwart"), showPack).links.map((link) => link.href), ["#/team/gwart/profile", "#/team/gwart", "#/tasks/t1", "#/rooms/new/gwart"]);
  const coned = floorOf(inputOf({ roster, tasks: tasks({ title: "Stopped", persona_id: "gwart", state: "active", attention: "frozen", frozen: "safety stop", waiting_needs_you: true }) }));
  const gwart = detailsOf(deskOf(coned, "gwart"), showPack);
  assert.equal(gwart.state, "coned_off");
  assert.deepEqual(gwart.needs.map((need) => need.href), ["#/tasks/t1"]);
  assert.deepEqual(gwart.links.map((link) => link.href), ["#/team/gwart/profile", "#/team/gwart", "#/rooms/new/gwart"]);
});

test("a persona id that needs encoding is encoded in every link", () => {
  const odd = [{ id: "a/b c", name: "Odd", role: "builder" }];
  const view = floorOf(inputOf({ roster: odd, tasks: tasks({ persona_id: "a/b c", state: "verifying" }) }));
  assert.deepEqual(detailsOf(view.desks[0], showPack).links.map((link) => link.href), ["#/team/a%2Fb%20c/profile", "#/team/a%2Fb%20c", "#/tasks/t1", "#/rooms/new/a%2Fb%20c"]);
});


test("W opens the monitor of the person you are on, and only while single-key shortcuts are on", () => {
  const none = { ctrl: false, meta: false, alt: false };
  assert.deepEqual(commandOf("w", none), { kind: "monitor" });
  assert.deepEqual(commandOf("W", none), { kind: "monitor" });
  assert.equal(commandOf("w", none, false), null);
  assert.equal(commandOf("w", { ...none, ctrl: true }), null);
});
