import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona, Run, Task } from "../api.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, goal, run, task, team } from "../testing/floorkit.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { withCanvases } from "../testing/canvas.ts";
import { testStage } from "../testing/stageenv.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

function open(personas: Persona[], runs: Run[] = [], tasks: Task[] = []) {
  const store = new Store();
  store.setPersonas(personas);
  store.load(deskOf(runs), null, { board: boardOf(tasks), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, testStage(fake, { narrow: true }).env);
  return { store, host, stop };
}

const summary = (host: TestElement) => host.find("p").find((node) => node.className === "floor-summary")!;
const rows = (host: TestElement) => host.find("tr").filter((row) => row.getAttribute("data-state") !== null);
const link = (host: TestElement, href: string) => host.find("a").find((anchor) => anchor.getAttribute("href") === href);
const waitingLink = (host: TestElement) => host.find("p").find((node) => node.className === "floor-waiting")!.find("a")[0];

test("the List has every persona once, grouped, in a table with a caption and column headers", () => {
  const { host } = open(roster);
  const [table] = host.find("table");

  assert.equal(host.find("h1")[0].textContent, "Floor");
  assert.equal(table.find("caption").length, 1);
  assert.deepEqual(table.find("th").filter((th) => th.getAttribute("scope") === "col").map((th) => th.textContent), ["Name", "Role", "Room", "State", "Details"]);
  assert.equal(rows(host).length, 17);
  assert.equal(table.find("th").filter((th) => th.getAttribute("scope") === "row").length, 17);
  assert.equal(summary(host).textContent, "17 personas: 17 idle");
  assert.equal(link(host, "#/team/gwart")?.textContent, "Gwart");
});

test("the room each persona sits in is the pack's name for it", () => {
  const { host } = open(roster);
  const rowOf = rows(host).find((row) => row.find("a")[0].getAttribute("href") === "#/team/laurie")!;

  assert.ok(rowOf.textNodes().includes("Bansuri"));
  assert.ok(rows(host).find((row) => row.find("a")[0].getAttribute("href") === "#/team/dinesh")!.textNodes().includes("Stealth garage"));
});

test("a persona's name and a model-written task title with markup stay text and never become elements", () => {
  const personas = roster.map((persona) => (persona.id === "dinesh" ? { ...persona, name: "<img src=x onerror=alert(1)>" } : persona));
  const title = "<b>bold</b> & <script>alert(2)</script>";
  const { host } = open(personas, [run("r1", "carla")], [task("t1", { title, persona_id: "carla", run_id: "r1", state: "active" })]);

  assert.equal(host.find("img").length, 17);
  assert.ok(host.find("img").every((image) => image.getAttribute("alt") === "" && [...image.attributes.keys()].every((name) => name === "alt" || name === "src")));
  assert.equal(host.find("b").length, 0);
  assert.equal(host.find("script").length, 0);
  assert.equal(link(host, "#/team/dinesh")?.textContent, "<img src=x onerror=alert(1)>");
  assert.ok(link(host, "#/team/dinesh")!.find("bdi")[0].textNodes().includes("<img src=x onerror=alert(1)>"));
  assert.equal(link(host, "#/tasks/t1")?.textContent, title);
  assert.ok(link(host, "#/tasks/t1")!.textNodes().includes(title));
});

test("the waiting link shows the whole Inbox count and follows the store, and needs-you desks come first", () => {
  const { store, host } = open(roster);
  assert.equal(waitingLink(host).textContent, "Nothing is waiting for you.");

  store.load(deskOf([run("r1", "dinesh", { approvals: [approval("a1")] }), run("r2", "ghost", { approvals: [approval("a2")] })]), null, { board: boardOf([task("t1", { state: "verified" })]), usage: {} as never, goals: [goal("g1", { state: "proposed" })] });

  assert.equal(store.waitingCount, 4);
  assert.equal(waitingLink(host).textContent, "4 things are waiting for you.");
  assert.equal(summary(host).textContent, "17 personas: 2 need you, 15 idle");
  assert.deepEqual(rows(host).slice(0, 2).map((row) => row.find("a")[0].getAttribute("href")), ["#/team/erlich", "#/team/dinesh"]);
  assert.equal(host.find("tbody")[0].getAttribute("data-state"), "needs_you");
});

test("a change in the store rebuilds the table, and a leave stops the updates", () => {
  const { store, host, stop } = open(roster);
  assert.equal(link(host, "#/tasks/t9"), undefined);

  store.load(deskOf([run("r1", "carla")]), null, { board: boardOf([task("t9", { title: "Nine", persona_id: "carla", run_id: "r1", state: "active" })]), usage: {} as never, goals: [] });
  assert.equal(link(host, "#/tasks/t9")?.textContent, "Nine");

  stop();
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.equal(link(host, "#/tasks/t9")?.textContent, "Nine");
});

test("an empty roster shows no table and says there is nobody yet", () => {
  const { host } = open([]);

  assert.equal(summary(host).textContent, "No personas yet");
  const box = host.find("div").find((node) => node.className === "table-box")!;
  assert.equal(box.hidden, true);
});

test("a persona the pack does not seat is still in the List, with a room that says it has no desk", () => {
  const extra = [1, 2, 3].map((n) => ({ id: `new-${n}`, name: `New ${n}`, role: "builder" }));
  const { host } = open([...roster, ...extra]);
  const third = rows(host).find((row) => row.find("a")[0].getAttribute("href") === "#/team/new-3")!;

  assert.ok(third.textNodes().includes("No desk"));
  assert.equal(rows(host).length, 20);
});

test("the page writes no markup: no innerHTML, outerHTML or style attribute anywhere in its code", () => {
  for (const file of ["floor.ts", "../floormodel.ts", "../pack.ts", "../dom.ts", "../bust.ts"]) {
    const source = readFileSync(new URL(file, import.meta.url), "utf8");
    assert.doesNotMatch(source, /innerHTML|outerHTML|insertAdjacentHTML|document\.write|"style"|\.style\./, file);
  }
});

const focusedId = () => fake.activeElement?.id ?? "";
const building = (title: string) => task("t1", { title, persona_id: "carla", run_id: "r1", state: "active" });

function reload(store: Store, runs: Run[], tasks: Task[]) {
  store.load(deskOf(runs), null, { board: boardOf(tasks), usage: {} as never, goals: [] });
}

test("keyboard focus on a desk's line link stays on it when the line's words change", () => {
  const { store, host } = open(roster, [run("r1", "carla")], [building("Build the beta module")]);
  const before = link(host, "#/tasks/t1")!;
  before.focus();
  assert.equal(focusedId(), "line-carla");

  reload(store, [run("r1", "carla", { state: "ended" }), run("r2", "gilfoyle", { workspace: "/w/review-t1-abc" })], [{ ...building("Build the beta module"), state: "verifying" }]);

  assert.equal(link(host, "#/tasks/t1")?.textContent, "Build the beta module, with Gilfoyle");
  assert.equal(focusedId(), "line-carla");
  assert.notEqual(fake.activeElement, before);
});

test("keyboard focus on a name link stays on it when the table is rebuilt", () => {
  const { store, host } = open(roster);
  link(host, "#/team/richard")!.focus();

  reload(store, [run("r1", "carla")], [building("Anything")]);

  assert.equal(focusedId(), "who-richard");
  assert.ok(host.contains(fake.activeElement));
});

test("focus on a line link whose line goes away moves to that persona's name link and is not lost", () => {
  const { store, host } = open(roster, [run("r1", "carla")], [building("Build the beta module")]);
  link(host, "#/tasks/t1")!.focus();

  reload(store, [], []);

  assert.equal(focusedId(), "who-carla");
  assert.ok(host.contains(fake.activeElement));
});

test("the table is rebuilt only when what it shows changes, not on every store notification", () => {
  const { store, host } = open(roster);
  const firstGroup = () => host.find("table")[0].children[2];
  const before = firstGroup();

  store.appendLive("r1", "a streamed word");
  store.appendLive("r1", "another");
  assert.equal(firstGroup(), before);

  reload(store, [run("r1", "carla")], [building("Now working")]);
  assert.notEqual(firstGroup(), before);
});

test("before the first load the page says it is loading and shows no table and no count, and a failed load says why", () => {
  const store = new Store();
  store.setPersonas(roster);
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, testStage(fake, { narrow: true }).env);
  const box = () => host.find("div").find((node) => node.className === "table-box")!;
  const waiting = () => host.find("p").find((node) => node.className === "floor-waiting")!;

  assert.equal(summary(host).textContent, "Loading the team…");
  assert.equal(box().hidden, true);
  assert.equal(waiting().hidden, true);

  store.setConnection("reconnecting");
  assert.equal(summary(host).textContent, "The team can't be shown until the engine answers.");
  assert.equal(box().hidden, true);
  assert.equal(waiting().hidden, true);

  reload(store, [], []);
  assert.equal(summary(host).textContent, "17 personas: 17 idle");
  assert.equal(box().hidden, false);
  assert.equal(waiting().hidden, false);
  assert.equal(waitingLink(host).textContent, "Nothing is waiting for you.");
});

test("every untrusted piece of a line sits inside a bdi, so a right-to-left override cannot reorder the app's own words", () => {
  const override = "\u202eevil title";
  const personas = roster.map((persona) => (persona.role === "reviewer" ? { ...persona, name: "\u202ereviewer" } : persona.id === "dinesh" ? { ...persona, name: "\u202edinesh" } : persona));
  const { host } = open(personas, [run("r1", "gilfoyle", { workspace: "/w/review-t1-abc" })], [task("t1", { title: override, persona_id: "dinesh", state: "verifying" })]);
  const line = link(host, "#/tasks/t1")!;

  assert.deepEqual(line.directText(), [", with "]);
  assert.deepEqual(line.find("bdi").map((node) => node.textContent), [override, "\u202ereviewer"]);
  const name = link(host, "#/team/dinesh")!;
  assert.deepEqual(name.directText(), []);
  assert.deepEqual(name.find("bdi").map((node) => node.textContent), ["\u202edinesh"]);
});

test("a request's words and a planning goal's brief sit inside a bdi, and the app's own words around them do not", () => {
  const store = new Store();
  store.setPersonas(roster);
  const hostile = approval("a1", { input: JSON.stringify({ command: "\u202erm" }) });
  store.load(deskOf([run("r1", "erlich"), run("r2", "dinesh", { approvals: [hostile] })]), null, { board: boardOf([]), usage: {} as never, goals: [goal("g1", { brief: "\u202eplan" })] });
  const page = new TestElement("section", fake);
  mountFloor(page as unknown as HTMLElement, store, testStage(fake, { narrow: true }).env);
  const lineOf = (id: string) => link(page, `#/${id === "dinesh" ? "inbox" : "goals/g1"}`)!;

  const request = rows(page).find((row) => row.find("a")[0].getAttribute("href") === "#/team/dinesh")!.find("a")[1];
  assert.deepEqual(request.directText(), []);
  assert.deepEqual(request.find("bdi").map((node) => node.textContent), ["Bash: <U+202E>rm"]);
  const planning = lineOf("erlich");
  assert.deepEqual(planning.directText(), ["Planning: "]);
  assert.deepEqual(planning.find("bdi").map((node) => node.textContent), ["\u202eplan"]);
});

test("each group heading is a row-group header cell, so a screen reader announces the group", () => {
  const { host } = open(roster, [run("r1", "carla")], [building("Work")]);
  const headings = host.find("tr").filter((row) => row.className === "group");

  assert.equal(headings.length, host.find("tbody").length);
  for (const heading of headings) {
    assert.equal(heading.find("th").length, 1);
    assert.equal(heading.find("th")[0].getAttribute("scope"), "rowgroup");
  }
});

test("the Role and Room columns, header and cells, are the ones the narrow layout hides, and only they", () => {
  const { host } = open(roster);
  const wide = host.find("th").filter((th) => th.getAttribute("data-only") === "wide").map((th) => th.textContent);
  const css = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8");
  const rule = css.indexOf('.floor-table [data-only="wide"] { display: none; }');

  assert.deepEqual(wide, ["Role", "Room"]);
  for (const row of rows(host)) assert.equal(row.find("td").filter((cell) => cell.getAttribute("data-only") === "wide").length, 2);
  assert.ok(rule > 0);
  assert.match(css.slice(css.lastIndexOf("@media", rule), rule), /^@media \(max-width: 46rem\) \{\s*$/);
});

test("at 375 pixels the bust stacks above the name, so the name column keeps its width", () => {
  const css = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8");
  const rule = css.indexOf(".floor-table .who-cell { flex-direction: column; align-items: flex-start; gap: 0.25rem; }");

  assert.ok(rule > 0);
  const block = css.slice(css.lastIndexOf("@media", rule), rule);
  assert.match(block, /^@media \(max-width: 46rem\) \{/);
  assert.doesNotMatch(block, /\n\}/);
});

test("in every row the bust plate is the first child of the name cell's wrapper, before the name and the room", () => {
  const restore = withCanvases(fake);
  const { host } = open(roster);
  restore();

  for (const row of rows(host)) {
    const cell = row.find("span").find((node) => node.className === "who-cell")!;
    const [first, second] = cell.children as TestElement[];
    assert.equal(first.className, "bust sm");
    assert.equal(second.className, "who-text");
    assert.equal(cell.children.length, 2);
    assert.equal(second.find("a").length, 1);
  }
});

test("the lane panel follows the lane on its own, though the lane is not part of the table's signature", () => {
  const { store, host } = open(roster);
  const panel = host.find("div").find((node) => node.getAttribute("data-notice") === "lane")!;
  assert.equal(panel.hidden, true);

  const lane = { paused: true, reason: "usage_limit" as const, resumes_at: "2026-11-27T21:40:00Z", detail: "" };
  const firstGroup = host.find("table")[0].children[2];
  store.load(deskOf([], lane), null, { board: boardOf([]), usage: {} as never, goals: [] });

  assert.equal(panel.hidden, false);
  assert.match(panel.textContent, /Usage limit reached/);
  assert.equal(host.find("table")[0].children[2], firstGroup);
});

const plateOf = (row: TestElement) => row.find("span").find((node) => node.className.startsWith("bust"))!;
const rowOf = (host: TestElement, personaId: string) => rows(host).find((row) => row.find("a")[0].getAttribute("href") === `#/team/${personaId}`)!;

test("each row has one small bust beside the name, hidden from assistive technology, with no second name or alt text", () => {
  const restore = withCanvases(fake);
  const { host } = open(roster);
  restore();

  assert.equal(host.find("img").length, 17);
  for (const row of rows(host)) {
    const plate = plateOf(row);
    assert.equal(plate.className, "bust sm");
    assert.equal(plate.getAttribute("aria-hidden"), "true");
    assert.equal(plate.find("img")[0].getAttribute("alt"), "");
    assert.match(plate.find("img")[0].getAttribute("src")!, /^data:image\/png/);
    assert.equal(row.find("th").filter((cell) => cell.getAttribute("scope") === "row")[0].find("a")[0].find("img").length, 0);
  }
  assert.equal(rowOf(host, "gwart").find("th")[0].textContent, `Gwart${roster.find((persona) => persona.id === "gwart")!.role}, Stealth garage`);
});

test("the ring follows the state: needs you is loud, working and in review are live, the rest are quiet", () => {
  const restore = withCanvases(fake);
  const { host } = open(roster, [run("r1", "carla")], [task("t1", { title: "Page it", persona_id: "carla", run_id: "r1", state: "active" }), task("t2", { title: "Check it", persona_id: "gwart", state: "verifying" })]);
  restore();

  assert.equal(plateOf(rowOf(host, "carla")).getAttribute("data-state"), "working");
  assert.equal(plateOf(rowOf(host, "gwart")).getAttribute("data-state"), "working");
  assert.equal(plateOf(rowOf(host, "dinesh")).getAttribute("data-state"), "idle");
});

test("a persona the pack does not seat or know still gets a bust, and a rename keeps the bust", () => {
  const restore = withCanvases(fake);
  const stranger: Persona = { id: "newhire", name: "Newhire", role: "builder" };
  const renamed = roster.map((persona) => (persona.id === "gilfoyle" ? { ...persona, name: "Someone else" } : persona));
  const before = open([...roster, stranger]);
  const after = open([...renamed, stranger]);
  restore();

  assert.equal(plateOf(rowOf(before.host, "newhire")).find("img").length, 1);
  assert.equal(plateOf(rowOf(before.host, "gilfoyle")).find("img")[0].getAttribute("src"), plateOf(rowOf(after.host, "gilfoyle")).find("img")[0].getAttribute("src"));
  assert.notEqual(plateOf(rowOf(before.host, "gilfoyle")).find("img")[0].getAttribute("src"), plateOf(rowOf(before.host, "newhire")).find("img")[0].getAttribute("src"));
});

test("a bust survives a rebuild of the table and a hostile name does not reach the image", () => {
  const restore = withCanvases(fake);
  const hostile = roster.map((persona) => (persona.id === "dinesh" ? { ...persona, name: '"><img src=x onerror=alert(1)>' } : persona));
  const { store, host } = open(hostile);
  store.setPersonas(hostile.map((persona) => (persona.id === "carla" ? { ...persona, name: "Carla R" } : persona)));
  restore();

  const images = host.find("img");
  assert.equal(images.length, 17);
  for (const image of images) for (const value of image.attributes.values()) assert.doesNotMatch(value, /onerror|"|</);
});

const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true };

test("an eighteenth persona is a row of the List with their role and the spare desk's room, and nothing throws", () => {
  const { host } = open([...roster, celeste]);

  assert.equal(rows(host).length, 18);
  assert.equal(summary(host).textContent, "18 personas: 18 idle");
  const row = rows(host).find((candidate) => candidate.find("a")[0].getAttribute("href") === "#/team/celeste")!;
  assert.ok(row.textNodes().includes("pm"));
  assert.ok(row.textNodes().includes("Stealth garage"));
});

