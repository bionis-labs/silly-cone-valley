import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Persona, Run, Task } from "../api.ts";
import type { AnyEvent } from "../events.ts";
import { PROGRESS_MS } from "../progressmodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, run, task, team } from "../testing/floorkit.ts";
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

const t0 = Date.parse("2026-12-08T12:00:00Z");
const iso = (ms: number) => new Date(ms).toISOString();

type Item = { text: string; state: string };
const items = (...pairs: [string, string][]): Item[] => pairs.map(([text, state]) => ({ text, state }));
const kept = (runId: string, list: Item[], at = t0) => ({ run_id: runId, at: iso(at), items: list });
const working = (list: Item[] | null, runId = "r1", extra: Partial<Task> = {}): Task => task("t1", { title: "Add a cache", state: "active", persona_id: "dinesh", run_id: "r1", ...(list === null ? {} : { progress: kept(runId, list) }), ...extra });

function open(options: { runs?: Run[]; tasks?: Task[]; personas?: Persona[] } = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: true, width: 1000, height: 760, wall: t0 });
  const store = new Store();
  store.setPersonas(options.personas ?? roster);
  store.load(deskOf(options.runs ?? [run("r1", "dinesh")]), null, { board: boardOf(options.tasks ?? []), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, store, host, stop };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const stageOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0];
const tagOf = (host: TestElement, id: string) => stageOf(host).find("button").find((node) => node.id === `tag-${id}`)!;
const doingOf = (host: TestElement, id: string) => tagOf(host, id).find("span").find((node) => node.className === "tag-doing")!;
const describedBy = (host: TestElement, id: string) => stageOf(host).find("span").find((node) => node.id === tagOf(host, id).getAttribute("aria-describedby"))!.textContent;
const detailsOf = (host: TestElement) => host.find("section").find((node) => node.className.split(" ").includes("floor-details"))!;
const detailLine = (host: TestElement, className: string) => detailsOf(host).find("p").find((node) => node.className.split(" ").includes(className));
const progressList = (host: TestElement) => detailsOf(host).find("ul").find((node) => node.className === "progress-list");

const requested = (runId: string, tool: string, input: object, at = t0, seq = 10): AnyEvent => ({
  seq, type: "tool.requested", v: 1, at: iso(at),
  data: { run_id: runId, tool_use_id: "u", tool, input: JSON.stringify(input), input_hash: "h", verdict: "allow", tier: "T1" },
});

const listSet = (personaId: string, runId: string, list: Item[], at = t0, seq = 20, taskId = ""): AnyEvent => ({
  seq, type: "progress.set", v: 1, at: iso(at), data: { persona_id: personaId, run_id: runId, task_id: taskId, items: list as never },
});

const pick = (h: Harness, id: string) => {
  tagOf(h.host, id).fire("click", { detail: 1 });
  h.t.flush();
};

const cacheList = items(["Read the store", "done"], ["Write the cache tests", "doing"], ["Wire it", "pending"], ["Ask about eviction", "blocked"]);

test("a working person's own words win over the tool verb on the tag while their list is fresh, and Details shows both", () => {
  const h = open({ tasks: [working(cacheList)] });
  h.store.ingest(requested("r1", "Edit", { file_path: "/work/repo/store.ts" }));
  h.t.flush();
  assert.equal(doingOf(h.host, "dinesh").textContent, "Write the cache tests");
  assert.equal(doingOf(h.host, "dinesh").find("bdi")[0].textContent, "Write the cache tests", "the persona's words are model text in a bdi");
  assert.equal(describedBy(h.host, "dinesh"), "Write the cache tests", "the tag's description follows the line");
  assert.doesNotMatch(tagOf(h.host, "dinesh").getAttribute("aria-label")!, /cache tests/, "the name is not rewritten by a list");
  pick(h, "dinesh");
  assert.equal(detailLine(h.host, "floor-details-doing")!.textContent, "Now: Write the cache tests");
  assert.equal(detailLine(h.host, "floor-details-tool")!.textContent, "Editing store.ts");
  assert.equal(progressList(h.host)!.getAttribute("aria-label"), "Progress, 1 of 4 done, 1 blocked");
  assert.deepEqual(
    progressList(h.host)!.find("li").map((li) => [li.getAttribute("data-state"), li.textContent, li.find("svg").length]),
    [["done", "Done, Read the store", 1], ["doing", "Doing, Write the cache tests", 1], ["pending", "To do, Wire it", 1], ["blocked", "Blocked, Ask about eviction", 1]],
    "each state has its word and its own glyph, so colour is never the only cue",
  );
  assert.equal(detailLine(h.host, "progress-meta")!.textContent?.startsWith("Set at "), true);
});

test("ten minutes on, the words give way on their own timer, and the list stays in Details", () => {
  const h = open({ tasks: [working(cacheList)] });
  pick(h, "dinesh");
  h.t.advance(PROGRESS_MS - 1000);
  h.t.flush();
  assert.equal(doingOf(h.host, "dinesh").textContent, "Write the cache tests");
  h.t.advance(2000);
  h.t.flush();
  assert.equal(doingOf(h.host, "dinesh").textContent, "", "no tool call is fresh either, so the line is empty");
  assert.equal(detailLine(h.host, "floor-details-doing"), undefined);
  assert.equal(progressList(h.host)!.find("li").length, 4, "the list itself does not go stale: it is the last one they set");
  h.store.ingest(requested("r1", "Read", { file_path: "/x/a.ts" }, h.t.state.wall));
  h.t.flush();
  assert.equal(doingOf(h.host, "dinesh").textContent, "Reading a.ts");
  assert.equal(detailLine(h.host, "floor-details-doing")!.textContent, "Now: Reading a.ts");
  assert.equal(detailLine(h.host, "floor-details-tool"), undefined, "with no words of their own the verb is the only line");
});

test("the tool verb stays when nothing is being done, and a list an earlier run left is not what they are doing now", () => {
  const h = open({ runs: [run("r1", "dinesh"), run("r2", "carla")], tasks: [working(items(["Read the store", "done"], ["Wire it", "pending"])), task("t2", { state: "active", persona_id: "carla", run_id: "r2", progress: kept("r0", items(["Before the crash", "doing"])) })] });
  h.store.ingest(requested("r1", "Grep", { pattern: "x" }));
  h.store.ingest(requested("r2", "Edit", { file_path: "/x/b.ts" }, t0, 11));
  h.t.flush();
  assert.equal(doingOf(h.host, "dinesh").textContent, "Searching the code");
  assert.equal(doingOf(h.host, "carla").textContent, "Editing b.ts");
  pick(h, "carla");
  assert.equal(detailLine(h.host, "floor-details-doing")!.textContent, "Now: Editing b.ts");
  assert.deepEqual(progressList(h.host)!.find("li").map((li) => li.textContent), ["Doing, Before the crash"], "Details still shows the task's last list");
});

test("long words are cut at 40 characters on the tag and read whole in Details", () => {
  const long = `Write ${"the cache tests ".repeat(7)}end`;
  const h = open({ tasks: [working(items([long, "doing"]))] });
  assert.equal(doingOf(h.host, "dinesh").textContent, `${long.slice(0, 40)}…`);
  pick(h, "dinesh");
  assert.equal(detailLine(h.host, "floor-details-doing")!.textContent, `Now: ${long}`);
  assert.equal(progressList(h.host)!.find("bdi")[0].textContent, long);
});

test("a conversation's list arrives as an event, shows on the person, and New conversation clears it", () => {
  const h = open({ runs: [run("c1", "erlich")] });
  h.store.ingest(listSet("erlich", "c1", items(["Plan the cache goal", "doing"])));
  h.t.flush();
  assert.equal(doingOf(h.host, "erlich").textContent, "Plan the cache goal");
  pick(h, "erlich");
  assert.deepEqual(progressList(h.host)!.find("li").map((li) => li.textContent), ["Doing, Plan the cache goal"]);
  h.store.ingest({ seq: 21, type: "persona.conversation_ended", v: 1, at: iso(t0), data: { persona_id: "erlich", session: "s" } });
  h.t.flush();
  assert.equal(doingOf(h.host, "erlich").textContent, "");
  assert.equal(progressList(h.host), undefined);
});

test("hostile words are shown as marks, never obeyed, on the tag and in Details", () => {
  const h = open({ tasks: [working(items(["Fix \u202eevil\u2066 name", "doing"], ["<img src=x onerror=alert(1)>", "pending"]))] });
  assert.equal(doingOf(h.host, "dinesh").textContent, "Fix <U+202E>evil<U+2066> name");
  pick(h, "dinesh");
  assert.doesNotMatch(detailsOf(h.host).textContent ?? "", /[\u2066-\u2069\u202a-\u202e]/);
  assert.equal(progressList(h.host)!.find("img").length, 0, "text is text");
  assert.equal(progressList(h.host)!.find("bdi")[1].textContent, "<img src=x onerror=alert(1)>");
});

test("the new engine tools have verbs of their own", () => {
  const h = open({ runs: [run("r1", "dinesh"), run("r2", "carla"), run("r3", "gabe"), run("r4", "russ")] });
  h.store.ingest(requested("r1", "mcp__scv__owner_ask", {}, t0, 30));
  h.store.ingest(requested("r2", "mcp__scv__owner_propose", {}, t0, 31));
  h.store.ingest(requested("r3", "mcp__scv__task_progress", {}, t0, 32));
  h.store.ingest(requested("r4", "mcp__scv__owner_ask_withdraw", {}, t0, 33));
  h.t.flush();
  assert.deepEqual(["dinesh", "carla", "gabe", "russ"].map((id) => doingOf(h.host, id).textContent), ["Asking you a question", "Proposing a plan to you", "Updating the checklist", "Withdrawing a question"]);
});
