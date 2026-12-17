import assert from "node:assert/strict";
import { test } from "node:test";

import type { Run } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, run, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountRuns } from "./runs.ts";

const page = installPage();
const { fake } = page;
const roster = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder");
const ended = (id: string, personaId: string): Run => run(id, personaId, { state: "ended", ended_as: "stopped" });

function open(live: Run[], pages: { runs: Run[]; next: number }[]) {
  page.reset({ "/api/v1/snapshot/runs": () => ({ status: 200, body: pages.shift() ?? { runs: [], next: 0 } }) });
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf(live), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountRuns(host as unknown as HTMLElement, store);
  return { host, stop };
}

const rowLinks = (host: TestElement) => host.find("li").filter((row) => !row.className.includes("older-row")).map((row) => row.find("a")[0]?.getAttribute("href"));
const older = (host: TestElement) => host.find("button").find((button) => button.textContent.startsWith("Show up to"))!;

test("the list shows the live runs first and then the history, newest first, from the engine's pages", async () => {
  const { host, stop } = open([run("live", "erlich")], [{ runs: [ended("e2", "dinesh"), ended("e1", "erlich")], next: 0 }]);
  await page.settle();

  assert.deepEqual(rowLinks(host), ["#/runs/live", "#/runs/e2", "#/runs/e1"]);
  assert.equal(older(host).parent!.hidden, true);
  stop();
});

test("Show older runs appears while the engine has more and adds the next page below", async () => {
  const { host, stop } = open([], [{ runs: [ended("e4", "erlich"), ended("e3", "erlich")], next: 3 }, { runs: [ended("e2", "erlich")], next: 0 }]);
  await page.settle();
  assert.equal(older(host).parent!.hidden, false);
  assert.deepEqual(rowLinks(host), ["#/runs/e4", "#/runs/e3"]);

  older(host).fire("click");
  await page.settle();

  assert.deepEqual(rowLinks(host), ["#/runs/e4", "#/runs/e3", "#/runs/e2"]);
  assert.equal(older(host).parent!.hidden, true);
  assert.deepEqual(page.calls.map((call) => call.path), ["/api/v1/snapshot/runs", "/api/v1/snapshot/runs?before=3"]);
  stop();
});

test("with no run anywhere the page says so, and not before the history was read", async () => {
  const { host, stop } = open([], [{ runs: [], next: 0 }]);
  const empty = () => host.find("div").find((node) => node.className.includes("empty-state"))!;
  assert.equal(empty().hidden, true);

  await page.settle();

  assert.equal(empty().hidden, false);
  stop();
});

test("a change of the live runs while the history is being read is not lost: the page reads it again when the first answer is in", async () => {
  let release: () => void = () => {};
  page.reset({ "/api/v1/snapshot/runs": () => ({ status: 200, body: { runs: [ended("e1", "erlich")], next: 0 } }) });
  page.gate = new Promise<void>((resolve) => (release = resolve));
  page.gatePath = "/api/v1/snapshot/runs";
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([run("live", "erlich")]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountRuns(host as unknown as HTMLElement, store);

  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  release();
  await page.settle();

  assert.equal(page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/runs")).length, 2);
  stop();
});

const marked = (host: TestElement) => host.find("a").filter((node) => node.getAttribute("data-persona-id") !== null).map((node) => [node.getAttribute("data-persona-id"), node.textContent, node.getAttribute("href")]);

test("each run row's name link carries the person marker and keeps its link to the run", async () => {
  const { host, stop } = open([run("live", "erlich")], [{ runs: [ended("e2", "dinesh")], next: 0 }]);
  await page.settle();

  assert.deepEqual(marked(host), [["erlich", "Erlich", "#/runs/live"], ["dinesh", "Dinesh", "#/runs/e2"]]);
  stop();
});

const metaOf = (host: TestElement) => host.find("li").filter((row) => !row.className.includes("older-row")).map((row) => row.find("span").filter((node) => node.className === "row-meta run-meta")[0]);

test("a run's meta line is one part each for the outcome, turns, model and conversation, with the model and the conversation in code", async () => {
  const { host, stop } = open([run("live", "erlich", { turns: 3, model: "opus", session: "3f9a1c2b-0000", resumes_session: true })], [{ runs: [ended("e1", "dinesh")], next: 0 }]);
  await page.settle();

  const [live, done] = metaOf(host);
  assert.deepEqual(live.children.map((part) => (part as TestElement).textContent), ["3 turns", "opus", "Conversation 3f9a1c2b, continued"]);
  assert.deepEqual(live.find("code").map((node) => node.textContent), ["opus", "3f9a1c2b"]);
  assert.equal((done.children[0] as TestElement).textContent, "Stopped");
  stop();
});

test("an ended run's chip takes its tone from how it ended", async () => {
  const handedIn = run("e1", "erlich", { state: "ended", ended_as: "handed_in" });
  const crashed = run("e2", "erlich", { state: "ended", ended_as: "crashed" });
  const { host, stop } = open([], [{ runs: [handedIn, crashed, ended("e3", "erlich")], next: 0 }]);
  await page.settle();

  const tones = host.find("span").filter((node) => node.className === "chip").map((node) => [node.textContent, node.getAttribute("data-tone")]);
  assert.deepEqual(tones, [["Ended", "ok"], ["Ended", "danger"], ["Ended", "ended"]]);
  stop();
});

test("a run row shows when it started, and when it ended once it has", async () => {
  const live = run("live", "erlich", { started_at: "2026-12-17T14:03:00Z" });
  const done = run("e1", "dinesh", { state: "ended", ended_as: "handed_in", started_at: "2026-12-16T09:00:00Z", ended_at: "2026-12-16T09:40:00Z" });
  const { host, stop } = open([live], [{ runs: [done], next: 0 }]);
  await page.settle();
  const metas = host.find("span").filter((node) => node.className.includes("run-meta")).map((node) => node.textContent);
  assert.match(metas[0], /Started /);
  assert.doesNotMatch(metas[0], /Ended /);
  assert.match(metas[1], /Started .*Ended /);
  stop();
});
