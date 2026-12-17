import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "../store.ts";
import { boardOf, deskOf, run, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountDesk } from "./desk.ts";

const page = installPage();
const { fake } = page;
const roster = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder");

function open(runId: string, answers: Record<string, () => { status: number; body: unknown }>) {
  page.reset(answers);
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountDesk(host as unknown as HTMLElement, store, runId);
  return { host, stop };
}

const heading = (host: TestElement) => host.find("h1")[0].textContent;

test("a run that ended is not on the desk and the page reads it by id and shows it as ended", async () => {
  const old = run("old", "dinesh", { state: "ended", ended_as: "stopped", turns: 3 });
  const { host, stop } = open("old", { "/api/v1/snapshot/run/old": () => ({ status: 200, body: { run: old, events: [], next_after: 0, more: false } }) });
  assert.equal(heading(host), "Loading…");

  await page.settle();

  assert.equal(heading(host), "Dinesh");
  assert.match(host.textContent, /Ended/);
  assert.match(host.textContent, /This run ended\./);
  assert.equal(host.find("button").some((button) => button.textContent === "Stop run"), false);
  stop();
});

test("a run the engine does not know says it was not found once it has asked", async () => {
  const { host, stop } = open("nobody", {});
  assert.equal(heading(host), "Loading…");

  await page.settle();

  assert.equal(heading(host), "Run not found");
  stop();
});

test("a run that ends while its page is open keeps showing until the engine answers, and then shows as ended", async () => {
  (globalThis as { EventSource?: unknown }).EventSource = class { static CLOSED = 2; readyState = 0; addEventListener() {} close() {} };
  page.reset({ "/api/v1/snapshot/run/live": () => ({ status: 200, body: { run: run("live", "dinesh", { state: "ended", ended_as: "stopped" }), events: [], next_after: 0, more: false } }) });
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([run("live", "dinesh")]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountDesk(host as unknown as HTMLElement, store, "live");
  assert.equal(heading(host), "Dinesh");

  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.equal(heading(host), "Dinesh", "no Loading flash while the run is looked up");
  await page.settle();

  assert.match(host.textContent, /This run ended\./);
  stop();
});

test("the run page's heading marks its person once, with the name unchanged", async () => {
  const old = run("old", "dinesh", { state: "ended", ended_as: "stopped" });
  const { host, stop } = open("old", { "/api/v1/snapshot/run/old": () => ({ status: 200, body: { run: old, events: [], next_after: 0, more: false } }) });
  await page.settle();

  const marked = host.find("span").filter((node) => node.getAttribute("data-persona-id") !== null);
  assert.deepEqual(marked.map((node) => [node.getAttribute("data-persona-id"), node.textContent]), [["dinesh", "Dinesh"]]);
  assert.equal(heading(host), "Dinesh");
  stop();
});

test("a run that handed its work in before the engine stopped it says so instead of stopped", async () => {
  const at = "2026-12-16T17:25:28Z";
  const events = [
    { seq: 1, type: "tool.requested", v: 1, at, data: { run_id: "done", tool_use_id: "s1", tool: "mcp__scv__work_submit", input: "{}", input_hash: "h", verdict: "allow", tier: "T0" } },
    { seq: 2, type: "tool.completed", v: 1, at, data: { run_id: "done", tool_use_id: "s1", is_error: false, size: 4, preview: "" } },
    { seq: 3, type: "run.ended", v: 1, at, data: { run_id: "done", outcome: "stopped", exit_code: 1, swept: 0 } },
  ];
  const ended = run("done", "erlich", { state: "ended", ended_as: "stopped" });
  const { host, stop } = open("done", { "/api/v1/snapshot/run/done": () => ({ status: 200, body: { run: ended, events, next_after: 3, more: false } }) });

  await page.settle();

  assert.match(host.textContent, /Run ended: Work handed in/);
  assert.equal(host.find("span").some((chip) => chip.textContent === "Work handed in"), true);
  assert.doesNotMatch(host.textContent, /Stopped/);
  stop();
});

test("a shell command in the feed is coloured word by word and still reads as the same text", async () => {
  const at = "2026-12-16T17:25:28Z";
  const command = "git log --oneline -5 && grep -n 'a b' src | head";
  const events = [{ seq: 1, type: "tool.requested", v: 1, at, data: { run_id: "sh", tool_use_id: "b1", tool: "Bash", input: JSON.stringify({ command }), input_hash: "h", verdict: "allow", tier: "T0" } }];
  const { host, stop } = open("sh", { "/api/v1/snapshot/run/sh": () => ({ status: 200, body: { run: run("sh", "erlich", { state: "ended", ended_as: "stopped" }), events, next_after: 1, more: false } }) });

  await page.settle();

  const painted = (kind: string) => host.find("span").filter((node) => node.className === `sh-${kind}`).map((node) => node.textContent);
  assert.deepEqual(painted("cmd"), ["git", "grep", "head"]);
  assert.deepEqual(painted("flag"), ["--oneline", "-5", "-n"]);
  assert.deepEqual(painted("str"), ["'a b'"]);
  assert.match(host.textContent, new RegExp(`Bash: ${command.replace(/[|]/g, "\\|")}`));
  stop();
});

test("a reply in the feed is rendered as markdown like the chat, and the owner's words stay plain text", async () => {
  const at = "2026-12-16T17:25:28Z";
  const events = [
    { seq: 1, type: "run.message", v: 1, at, data: { run_id: "md", role: "owner", text: "**not bold**" } },
    { seq: 2, type: "run.message", v: 1, at, data: { run_id: "md", role: "assistant", text: "**Where it stands**\n\n- one\n- two" } },
  ];
  const { host, stop } = open("md", { "/api/v1/snapshot/run/md": () => ({ status: 200, body: { run: run("md", "erlich", { state: "ended", ended_as: "stopped" }), events, next_after: 2, more: false } }) });

  await page.settle();

  const said = host.find("div").filter((node) => node.className === "said md");
  assert.equal(said.length, 1);
  assert.equal(said[0]!.find("strong")[0]!.textContent, "Where it stands");
  assert.equal(said[0]!.find("li").length, 2);
  assert.equal(host.find("p").some((node) => node.className === "said" && node.textContent === "**not bold**"), true);
  stop();
});
