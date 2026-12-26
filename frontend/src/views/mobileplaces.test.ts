import assert from "node:assert/strict";
import { test } from "node:test";

import type { Project, RecordDetail, RecordsListing } from "../api.ts";
import { projectRowsOf, runRowsOf } from "../mobilemodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, projectAt, rootAt, run, task, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileMore } from "./mobilemore.ts";
import { createMobileProjects } from "./mobileprojects.ts";
import { createMobileRecord } from "./mobilerecord.ts";
import { createMobileRecords } from "./mobilerecords.ts";
import { createMobileRuns } from "./mobileruns.ts";

const page = installPage();

const storeWith = (runs = [run("r1", "dinesh", { waiting: true })], tasks = [task("t1", { state: "active" }), task("t2", { state: "done" })]) => {
  const store = new Store();
  store.setPersonas(team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder"));
  store.load(deskOf(runs), null, { board: boardOf(tasks), usage: {} as never, goals: [] });
  return store;
};

const links = (node: TestElement) => node.find("a").filter((link) => link.className === "work-row").map((link) => link.getAttribute("href"));

test("project rows count open tasks and say whether auto-approval is on", () => {
  const projects: Project[] = [projectAt("p", "Demo", rootAt("/r", "main"))];
  const rows = projectRowsOf(projects, [task("t1", { state: "active" }), task("t2", { state: "done" }), task("t3", { state: "frozen" })], () => "main");
  assert.deepEqual(rows, [{ id: "p", name: "Demo", home: "main", auto: true, open: 1 }]);
});

test("run rows put runs that need you first and say how an ended run finished", () => {
  const rows = runRowsOf(
    [run("a", "dinesh", { state: "ended", ended_as: "completed", turns: 2 }), run("b", "erlich", { waiting: true })],
    [run("c", "dinesh", { state: "ended", ended_as: "crashed", turns: 1 }), run("a", "dinesh", { state: "ended" })],
    (id) => id.toUpperCase(),
  );
  assert.deepEqual(rows.map((row) => [row.id, row.name, row.needsYou, row.tone]), [["b", "ERLICH", true, "live"], ["a", "DINESH", false, "ok"], ["c", "DINESH", false, "danger"]]);
  assert.ok(rows[1]!.line.startsWith("Completed") || rows[1]!.line.includes("2 turns"));
  assert.ok(rows[2]!.line.includes("1 turn"));
});

test("the More screen links to the Morning brief, Search, Projects, Runs, Schedules, Records, Knowledge, Skills, War rooms, Footprint and Settings", () => {
  const more = createMobileMore(storeWith());
  more.render();
  assert.deepEqual(links(more.node as unknown as TestElement), ["#/brief", "#/search", "#/projects", "#/runs", "#/schedules", "#/records", "#/knowledge", "#/skills", "#/rooms", "#/footprint", "#/settings"]);
});

test("the Projects screen lists each project and switching auto-approval sends project.set_auto_approval with the other settings kept", async () => {
  const store = storeWith();
  store.setCapabilities(["project.set_auto_approval"]);
  page.reset({
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { ...projectAt("p", "Demo"), ended_holds: 0 } } }),
    "/api/v1/snapshot/board": () => ({ status: 200, body: boardOf([]) }),
  });
  const screen = createMobileProjects(store);
  screen.render();
  const node = screen.node as unknown as TestElement;
  assert.equal(node.find("h1")[0]!.textContent, "Projects");
  assert.ok(node.textContent.includes("Demo"));
  assert.ok(node.textContent.includes("1 open task"));
  const button = node.find("button").find((candidate) => candidate.getAttribute("role") === "switch")!;
  assert.deepEqual([button.textContent, button.getAttribute("aria-checked"), button.getAttribute("aria-label")], ["Auto on", "true", "Auto on, Demo"]);
  button.click();
  await page.settle();
  const sent = page.commands().map((call) => String(call.body)).find((body) => body.includes("project.set_auto_approval"))!;
  assert.ok(sent.includes('"on":false'));
  assert.ok(sent.includes('"max_items":12'));
  screen.stop();
});

test("the Projects screen disables the switch when the Remote does not offer it", () => {
  const screen = createMobileProjects(storeWith());
  screen.render();
  const button = (screen.node as unknown as TestElement).find("button")[0]!;
  assert.equal(button.disabled, true);
});

test("the Runs screen lists live runs and the ones the engine kept", async () => {
  const store = storeWith();
  page.reset({ "/api/v1/snapshot/runs": () => ({ status: 200, body: { runs: [run("old", "erlich", { state: "ended", ended_as: "completed" })], next: 0 } }) });
  const screen = createMobileRuns(store);
  screen.render();
  await page.settle();
  screen.render();
  const node = screen.node as unknown as TestElement;
  assert.equal(node.find("h1")[0]!.textContent, "Runs");
  const titles = node.find("span").filter((span) => span.className === "work-title").map((span) => span.textContent);
  assert.deepEqual(titles, ["Dinesh", "Erlich"]);
  assert.ok(node.textContent.includes("Needs you"));
  assert.deepEqual(links(node), ["#/run/r1", "#/run/old"]);
  screen.stop();
});

const listing = (records: Partial<RecordsListing["records"][number]>[]): RecordsListing => ({
  indexing: false,
  vault: "",
  state: { problem: "", waiting: 0 },
  counts: { note: records.length, decision: 0, standup: 0, research: 0, knowledge: 0 },
  not_records: 0,
  partial: false,
  records: records.map((record, index) => ({ id: `n${index}`, type: "note", title: `Note ${index}`, author: "dinesh", item: "", project: "", status: "", created: "", updated: "", readable: true, problem: "", snippet: "", snippet_start: 0, snippet_end: 0, ...record })),
});

test("the Records screen lists records as links with who wrote them, and says so when there are none", async () => {
  const asked: string[] = [];
  const screen = createMobileRecords(storeWith(), async (query) => {
    asked.push(query);
    return listing([{ id: "notes/a", title: "Design notes" }]);
  });
  await page.settle();
  screen.render();
  const node = screen.node as unknown as TestElement;
  assert.deepEqual(links(node), ["#/record/notes/a"]);
  assert.ok(node.textContent.includes("Note · Dinesh"));
  assert.deepEqual(asked, [""]);
  screen.stop();

  const empty = createMobileRecords(storeWith(), async () => listing([]));
  await page.settle();
  empty.render();
  assert.deepEqual(links(empty.node as unknown as TestElement), []);
  assert.equal((empty.node as unknown as TestElement).find("div").find((div) => div.className.includes("empty-state") && div.textContent.includes("No records yet"))!.hidden, false);
  empty.stop();
});

test("choosing a type asks the engine for that type only", async () => {
  const asked: string[] = [];
  const screen = createMobileRecords(storeWith(), async (query) => {
    asked.push(query);
    return listing([{}]);
  });
  await page.settle();
  screen.render();
  const decisions = (screen.node as unknown as TestElement).find("button").find((button) => button.textContent.startsWith("Decisions"))!;
  decisions.click();
  await page.settle();
  assert.deepEqual(asked, ["", "?type=decision"]);
  screen.stop();
});

const detailOf = (extra: Partial<RecordDetail["record"]> = {}, body = "Plain **bold** text"): RecordDetail => ({
  record: { id: "notes/a", type: "decision", title: "Use SQLite", author: "dinesh", decided_by: "", item: "", run: "", project: "", status: "accepted", created: "", updated: "", readable: true, problem: "", untrusted: false, ...extra },
  body,
  base_hash: "h",
  editable: false,
  links: [],
  backlinks: [],
  history: [],
  history_problem: "",
  sources: [],
});

test("the Record screen shows the title, type, status, author and body, without any edit control", async () => {
  const screen = createMobileRecord(storeWith(), "notes/a", async () => detailOf());
  await page.settle();
  const node = screen.node as unknown as TestElement;
  assert.equal(node.find("h1")[0]!.textContent, "Use SQLite");
  assert.ok(node.textContent.includes("Decision"));
  assert.ok(node.textContent.includes("Accepted"));
  assert.ok(node.textContent.includes("Dinesh"));
  assert.ok(node.textContent.includes("bold"));
  assert.deepEqual(node.find("button"), []);
});

test("the Record screen says so when the record is gone or cannot be read", async () => {
  const { ApiError } = await import("../api.ts");
  const gone = createMobileRecord(storeWith(), "x", async () => {
    throw new ApiError(404, "not_found", "no");
  });
  await page.settle();
  assert.equal((gone.node as unknown as TestElement).find("h1")[0]!.textContent, "Record not found");
  const broken = createMobileRecord(storeWith(), "y", async () => detailOf({ readable: false }));
  await page.settle();
  assert.ok((broken.node as unknown as TestElement).textContent.includes("can't be read"));
});
