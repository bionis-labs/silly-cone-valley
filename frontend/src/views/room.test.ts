import assert from "node:assert/strict";
import { test } from "node:test";

import type { RoomDetail, RoomStatement } from "../api.ts";
import { decodeEvent } from "../events.ts";
import { bustUrl } from "../bust.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { withCanvases } from "../testing/canvas.ts";
import { room } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountRoom } from "./room.ts";

const page = installPage();

const said = (turn: number, extra: Partial<RoomStatement> = {}): RoomStatement => ({
  turn, part: "statement", persona_id: "dinesh", name: "Dinesh", run_id: "run", round: 1, stance: "propose", text: `Statement ${turn}`, rationale: "", refs: [], at: "2026-12-01T12:00:00Z", ...extra,
});

const detail = (extra: Partial<RoomDetail> = {}): RoomDetail => ({ ...room("r1", { topic: "Who owns the limiter" }), facts: "", said: [], decision: null, ...extra });

type Control = TestElement & { disabled: boolean; value: string };

let current: RoomDetail = detail();
let refuse: { status: number; code: string; message: string } | null = null;

const answers = () => ({
  "/api/v1/snapshot/room/r1": () => ({ status: 200, body: current }),
  "/api/v1/commands": () => (refuse ? { status: refuse.status, body: { error: { code: refuse.code, message: refuse.message } } } : { status: 200, body: { result: current } }),
});

async function open(start: RoomDetail = detail(), store: Store = new Store()) {
  current = start;
  refuse = null;
  page.reset(answers());
  const host = new TestElement("section", page.fake);
  const stop = mountRoom(host as unknown as HTMLElement, store, "r1");
  await page.settle();
  const control = (id: string) => host.byId(id) as Control;
  const click = async (id: string) => {
    control(id).fire("click");
    await page.settle();
  };
  return { host, stop, store, control, click };
}

const event = (type: string, data: object, seq = 1) => decodeEvent({ seq, type, v: 1, at: "2026-12-01T12:00:00Z", data })!;
const alerts = (host: TestElement) => host.find("p").filter((node) => node.getAttribute("role") === "alert" && !node.hidden).map((node) => node.textContent);
const note = (host: TestElement) => host.find("p").find((node) => node.textContent.startsWith("An overrule applies"));
const items = (host: TestElement) => host.find("ol").find((node) => node.getAttribute("aria-label") === "Transcript")!.find("li");

test("the page is the topic with its state, the people in the room, why it opened, and the transcript as an ordered list labelled by speaker, round and stance", async () => {
  const { host, stop } = await open(detail({
    state: "deciding", said: [said(1), said(2, { persona_id: "gilfoyle", name: "Gilfoyle", stance: "object", round: 1 }), said(3, { part: "summary", name: "Erlich", stance: "", persona_id: "erlich", round: 1 })],
  }));

  assert.equal(host.find("h1")[0].textContent, "Who owns the limiter");
  assert.ok(host.find("span").some((node) => node.className === "chip" && node.textContent === "Deciding"));
  const people = host.find("ul").find((node) => node.getAttribute("aria-label") === "Who is in the room")!;
  assert.deepEqual(people.find("a").map((a) => [a.textContent, a.getAttribute("href")]), [["Dinesh", "#/team/dinesh"], ["Gilfoyle", "#/team/gilfoyle"], ["Erlich", "#/team/erlich"]]);
  assert.match(people.textContent, /Erlich moderates/);
  assert.ok(host.textContent.includes("You opened this war room."));
  const rows = items(host);
  assert.deepEqual(rows.map((row) => row.find("p")[0].textContent.replace(/\d\d:\d\d:\d\d.*$/, "").trim()), ["Dinesh, round 1, proposes", "Gilfoyle, round 1, objects", "Erlich, summary of round 1"]);
  assert.deepEqual(rows.map((row) => row.find("p")[1].textContent), ["Statement 1", "Statement 2", "Statement 3"]);
  stop();
});

test("the people in the room are drawn in the look the owner gave them, including a party who was sent home", async () => {
  const restore = withCanvases(page.fake);
  const gave = { ...showPack.looks.dinesh, style: "bun", outfit: "blazer", hair: "#c0392b" };
  const dressed = { ...showPack.looks.gilfoyle, hair: "#0a3b5c" };
  const store = new Store();
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }, { id: "gilfoyle", name: "Gilfoyle", role: "reviewer", look: dressed }]);
  store.setHirable([{ id: "dinesh", name: "Dinesh", role: "builder", dismissed: true, look: gave }]);
  const { host, stop } = await open(detail(), store);
  const people = host.find("ul").find((node) => node.getAttribute("aria-label") === "Who is in the room")!;
  const srcs = people.find("li").map((item) => item.find("img")[0].getAttribute("src"));
  const expected = [bustUrl(gave, "md"), bustUrl(dressed, "md"), bustUrl(showPack.looks.erlich, "md")];
  restore();

  assert.deepEqual(srcs, expected);
  stop();
});

test("there is no countdown on the page: no timer, no deadline, no running seconds", async () => {
  const { host, stop } = await open(detail({ waiting: "persona" }));

  assert.equal(host.find("span").filter((node) => node.getAttribute("role") === "timer").length, 0);
  assert.ok(!host.textContent.match(/\d+\s*(s|sec|seconds|min|minutes)\b/i), host.textContent);
  assert.equal(page.intervals.length, 1, "the only timer is the slow fallback reload");
  assert.match(host.textContent, /Waiting for Dinesh, who has another run live\./);
  stop();
});

test("a topic, a statement, a rationale, a ref and the facts with markup show as text and make no element", async () => {
  const bad = "<img src=x onerror=alert(1)><script>boom()</script>";
  const { host, stop } = await open(detail({
    topic: bad, facts: bad, said: [said(1, { text: bad, rationale: bad, refs: [bad], name: bad })],
    state: "decided", decision: { text: bad, rationale: bad, by: "owner", at: "2026-12-01T12:00:00Z", record: "", replaces: "" },
  }));

  assert.equal(host.find("script").length + host.find("img").filter((img) => img.getAttribute("src") === "x").length, 0);
  assert.equal(host.find("h1")[0].textContent, bad);
  assert.ok(host.textContent.split(bad).length > 6, "every place shows the markup as characters");
  stop();
});

test("the facts show once, as plain wrapped text with no box of their own to scroll, and are left out when there are none", async () => {
  const withFacts = await open(detail({ facts: "The contract says X.\nThe review said Y." }));
  const panel = withFacts.host.find("section").find((node) => node.getAttribute("aria-label") === "The facts")!;
  assert.equal(panel.hidden, false);
  assert.equal(withFacts.host.find("pre").length, 0);
  assert.equal(panel.find("p").find((node) => node.className === "said")!.textContent, "The contract says X.\nThe review said Y.");
  withFacts.stop();

  const none = await open(detail());
  assert.equal(none.host.find("section").find((node) => node.getAttribute("aria-label") === "The facts")?.hidden, true);
  none.stop();
});

test("Post sends the text, empties the box, and shows the room again", async () => {
  const { host, stop, control, click } = await open();
  control("room-post").value = "  Keep the limiter in the gateway.  ";

  await click("room-post-send");

  const sent = page.commands().map((call) => JSON.parse(call.body));
  assert.deepEqual(sent, [{ type: "room.post", payload: { room_id: "r1", text: "Keep the limiter in the gateway." } }]);
  assert.equal(control("room-post").value, "");
  assert.deepEqual(alerts(host), []);
  assert.ok(page.calls.filter((call) => call.path === "/api/v1/snapshot/room/r1").length >= 2, "the room is read again after the post");
  stop();
});

test("a refused Post keeps the text and the button usable, and says why in an alert", async () => {
  const { host, stop, control, click } = await open();
  control("room-post").value = "Too long";
  refuse = { status: 400, code: "invalid", message: "invalid: text has 2601 characters once quoted for the turn packets and the limit is 2500" };

  await click("room-post-send");

  assert.deepEqual(alerts(host), ["text has 2601 characters once quoted for the turn packets and the limit is 2500"]);
  assert.equal(control("room-post").value, "Too long");
  assert.equal(control("room-post-send").disabled, false);
  refuse = null;
  await click("room-post-send");
  assert.deepEqual(alerts(host), []);
  assert.equal(page.commands().length, 2);
  stop();
});

test("an empty Post is refused at the page, with no request", async () => {
  const { host, stop, control, click } = await open();
  control("room-post").value = "  ";

  await click("room-post-send");

  assert.deepEqual(alerts(host), ["Write what you want the room to take into account."]);
  assert.equal(page.commands().length, 0);
  stop();
});

test("Decide is disabled while its request is pending, so two clicks in a second are one request", async () => {
  const { host, stop, control } = await open(detail({ state: "escalated" }));
  control("room-decide").value = "Keep it in the gateway.";
  let release: () => void = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));

  control("room-decide-send").fire("click");
  await page.settle();
  assert.equal(control("room-decide-send").disabled, true);
  control("room-decide-send").fire("click");
  await page.settle();
  assert.equal(page.commands().length, 1);

  current = detail({ state: "decided", decision: { text: "Keep it in the gateway.", rationale: "", by: "owner", at: "2026-12-01T12:05:00Z", record: "", replaces: "" } });
  release();
  await page.settle();
  assert.equal(page.commands().length, 1);
  assert.equal(control("room-decide-send").disabled, false);
  assert.deepEqual(alerts(host), []);
  stop();
});

test("a refused Decide keeps the text and the button usable and says why", async () => {
  const { host, stop, control, click } = await open(detail({ state: "escalated" }));
  control("room-decide").value = "Do it";
  refuse = { status: 409, code: "conflict", message: "conflict: the war room is closed" };

  await click("room-decide-send");

  assert.equal(alerts(host).length, 1);
  assert.match(alerts(host)[0], /The war room changed while you were looking at it/);
  assert.equal(control("room-decide").value, "Do it");
  assert.equal(control("room-decide-send").disabled, false);
  stop();
});

test("after a decision the room is read again, and the record link appears when the record is written, with no event to say so", async () => {
  const { host, stop, control, click } = await open(detail({ state: "escalated" }));
  control("room-decide").value = "Keep it in the gateway.";
  const decided = (record: string) => detail({ state: "decided", decision: { text: "Keep it in the gateway.", rationale: "", by: "owner", at: "2026-12-01T12:05:00Z", record, replaces: "" } });
  const record = "decisions/2026-12-01-war-room-who-owns-the-limiter";
  current = decided("");
  let reads = 0;
  let release!: () => void;
  page.gatePath = "/api/v1/snapshot/room/r1";
  page.answers["/api/v1/snapshot/room/r1"] = () => {
    if (++reads === 1) page.gate = new Promise<void>((resolve) => (release = resolve));
    return { status: 200, body: reads > 1 ? decided(record) : decided("") };
  };

  await click("room-decide-send");
  assert.ok(host.textContent.includes("The decision record is being written."));
  assert.equal(host.byId("open-decision-record"), null);

  release();
  for (let tries = 0; tries < 50 && host.byId("open-decision-record") === null; tries++) await page.settle();
  assert.equal(host.byId("open-decision-record")?.getAttribute("href"), `#/records/${record}`);
  assert.ok(!host.textContent.includes("The decision record is being written."));
  stop();
});

test("a decided room offers Overrule, and a task room says an overrule applies from the task's next start", async () => {
  const decision = { text: "Gateway.", rationale: "Because.", by: "engine" as const, at: "2026-12-01T12:05:00Z", record: "decisions/x", replaces: "" };
  const task = await open(detail({ state: "decided", task_id: "t1", goal_id: "g1", kind: "review_pingpong", decision }));

  assert.equal(task.control("room-decide-open").textContent, "Overrule");
  assert.equal(task.control("room-decide-send").textContent, "Send overrule");
  assert.equal(note(task.host)?.hidden, false);
  assert.equal(note(task.host)?.textContent, "An overrule applies from the task's next start. Stop the task and start it again to apply it now.");
  assert.ok(task.host.textContent.includes("Both parties agreed."));
  assert.deepEqual(task.host.find("a").filter((a) => ["Open the task", "Open the goal"].includes(a.textContent)).map((a) => a.getAttribute("href")), ["#/tasks/t1", "#/goals/g1"]);
  assert.equal(task.host.byId("room-close")?.hidden ?? true, true, "a decided room has no Close");
  task.stop();

  const own = await open(detail({ state: "decided", decision }));
  assert.equal(note(own.host)?.hidden, true);
  own.stop();
});

test("a closed room has no Decide and no Close, but Post is still there", async () => {
  const { host, stop, control } = await open(detail({ state: "closed", closed_by: "owner", ending: "you changed your mind" }));

  assert.equal(host.find("form").find((node) => node.getAttribute("aria-label") === "Decide")?.hidden, true);
  assert.equal(host.find("section").find((node) => node.getAttribute("aria-label") === "Close the war room")?.hidden, true);
  assert.equal(host.find("form").find((node) => node.getAttribute("aria-label") === "Post in the room")?.hidden, false);
  assert.ok(control("room-post"));
  assert.ok(host.textContent.includes("Closed by you: you changed your mind"));
  stop();
});

test("Close asks again inside the page, can be kept open, and sends nothing until it is confirmed", async () => {
  const { host, stop, control, click } = await open();

  await click("room-close");
  assert.equal(page.commands().length, 0);
  assert.ok(host.textContent.includes("Close the war room?"));
  assert.equal(page.fake.activeElement, control("room-close-keep"), "the focus moves to the safe answer");

  await click("room-close-keep");
  assert.equal(page.commands().length, 0);
  assert.ok(control("room-close"));
  assert.equal(page.fake.activeElement, control("room-close"));

  await click("room-close");
  current = detail({ state: "closed", closed_by: "owner", ending: "you closed the war room" });
  await click("room-close-yes");
  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "room.close", payload: { room_id: "r1" } }]);
  assert.equal(host.find("span").find((node) => node.className === "chip")?.textContent, "Closed");
  assert.equal(page.fake.activeElement, host.find("h1")[0], "the focus goes to the heading when the control is gone");
  stop();
});

test("a refused Close shows the reason, and Close is usable again", async () => {
  const { host, stop, control, click } = await open();
  await click("room-close");
  refuse = { status: 500, code: "internal", message: "the store is not answering" };

  await click("room-close-yes");

  assert.deepEqual(alerts(host), ["the store is not answering"]);
  assert.equal(control("room-close").disabled, false);
  assert.equal(page.commands().length, 1);
  stop();
});

const visibleAlerts = (host: TestElement) =>
  host.find("p").filter((node) => {
    if (node.getAttribute("role") !== "alert" || node.textContent === "") return false;
    for (let up: TestElement | null = node; up !== null; up = up.parent) if (up.hidden) return false;
    return true;
  }).map((node) => node.textContent);

test("a refused Close leaves the focus on Close, so the keyboard is not lost", async () => {
  const { host, stop, control, click } = await open();
  await click("room-close");
  refuse = { status: 500, code: "internal", message: "the store is not answering" };
  let release: () => void = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));

  control("room-close-yes").fire("click");
  await page.settle();
  page.fake.activeElement = null;
  release();
  await page.settle();

  assert.deepEqual(visibleAlerts(host), ["the store is not answering"]);
  assert.equal(page.fake.activeElement, control("room-close"));
  stop();
});

test("a refused Post or Decide gives the focus back to its button when disabling it dropped it", async () => {
  const { stop, control } = await open(detail({ state: "escalated" }));
  control("room-decide").value = "Do it";
  refuse = { status: 500, code: "internal", message: "no" };
  let release: () => void = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));

  control("room-decide-send").fire("click");
  await page.settle();
  page.fake.activeElement = null;
  release();
  await page.settle();

  assert.equal(page.fake.activeElement, control("room-decide-send"));
  stop();
});

test("when the room changed meanwhile and the control is gone, the reason is shown in an alert that is still there", async () => {
  const closing = await open(detail({ state: "escalated" }));
  await closing.click("room-close");
  refuse = { status: 409, code: "conflict", message: "conflict: the war room is decided" };
  current = detail({ state: "decided", decision: { text: "d", rationale: "", by: "owner", at: "2026-12-01T12:05:00Z", record: "", replaces: "" } });

  await closing.click("room-close-yes");

  assert.equal(closing.host.find("section").find((node) => node.getAttribute("aria-label") === "Close the war room")?.hidden, true);
  assert.deepEqual(visibleAlerts(closing.host), ["The war room changed while you were looking at it. It is shown again now, so try again if it still applies."]);
  assert.equal(page.fake.activeElement, closing.host.find("h1")[0], "the focus goes to the heading when the control is gone");
  closing.stop();

  const deciding = await open(detail({ state: "escalated" }));
  deciding.control("room-decide").value = "Do it";
  refuse = { status: 409, code: "conflict", message: "conflict" };
  current = detail({ state: "closed", closed_by: "owner" });

  await deciding.click("room-decide-send");

  assert.equal(deciding.host.find("form").find((node) => node.getAttribute("aria-label") === "Decide")?.hidden, true);
  assert.equal(visibleAlerts(deciding.host).length, 1);
  deciding.stop();
});

test("with two answers pending and one run live the page names nobody as writing, unless the run's persona is known, and then only that persona's bust works", async () => {
  const answering = detail({ state: "deciding", turn_run_id: "run-1", said: Array.from({ length: 6 }, (_, i) => said(i + 1)) });
  const busts = (host: TestElement) => host.find("span").filter((node) => node.getAttribute("data-state") !== null).map((node) => node.getAttribute("data-state"));
  const unknown = await open(answering);
  assert.ok(unknown.host.textContent.includes("Waiting for both answers."));
  assert.ok(!unknown.host.textContent.includes("writing now"));
  assert.deepEqual(busts(unknown.host), ["idle", "idle", "idle"]);
  unknown.stop();

  const store = new Store();
  store.ingest(event("run.started", { run_id: "run-1", persona_id: "gilfoyle", workspace: "w", model: "m", confined: true }));
  const known = await open(answering, store);
  assert.ok(known.host.textContent.includes("Gilfoyle is writing now."));
  assert.deepEqual(busts(known.host), ["idle", "working", "idle"]);
  known.stop();
});

test("a change of state is announced once, and a new statement is not announced at all", async () => {
  const store = new Store();
  const { host, stop } = await open(detail({ said: [said(1)] }), store);
  assert.equal(page.region.textContent, "", "opening the page announces nothing");

  current = detail({ said: [said(1), said(2, { persona_id: "gilfoyle", name: "Gilfoyle" })] });
  store.ingest(event("room.said", { room_id: "r1", turn: 2, part: "statement", persona_id: "gilfoyle", run_id: "x", round: 1, stance: "support", text: "t", rationale: "", refs: [] }));
  await page.settle();
  assert.equal(items(host).length, 2, "the statement is on the page");
  assert.equal(page.region.textContent, "");

  current = detail({ state: "escalated", ending: "Gilfoyle objected: no.", said: [said(1), said(2)] });
  store.ingest(event("room.escalated", { room_id: "r1", reason: "Gilfoyle objected: no." }, 2));
  await page.settle();
  await page.settle();
  assert.equal(page.region.textContent, "The war room needs you. Gilfoyle objected: no.");
  assert.ok(host.textContent.includes("Sent to you: Gilfoyle objected: no."));

  page.region.textContent = "";
  store.ingest(event("room.said", { room_id: "r1", turn: 0, part: "owner", persona_id: "", run_id: "", round: 0, stance: "", text: "t", rationale: "", refs: [] }, 3));
  await page.settle();
  assert.equal(page.region.textContent, "", "the same state is not announced again");
  stop();
});

test("a statement that arrives while you type does not move the focus or empty the box", async () => {
  const store = new Store();
  const { host, stop, control } = await open(detail({ said: [said(1)] }), store);
  control("room-post").value = "half a thought";
  control("room-post").focus();

  current = detail({ said: [said(1), said(2), said(3)] });
  store.ingest(event("room.said", { room_id: "r1", turn: 3, part: "statement", persona_id: "dinesh", run_id: "x", round: 1, stance: "support", text: "t", rationale: "", refs: [] }));
  await page.settle();

  assert.equal(items(host).length, 3);
  assert.equal(page.fake.activeElement, control("room-post"));
  assert.equal(control("room-post").value, "half a thought");
  stop();
});

test("the focus stays on a link of the page, in the header or the people, through every change of the store, such as a streamed chunk of another run", async () => {
  const store = new Store();
  const { host, stop } = await open(detail({ task_id: "t1", goal_id: "g1", kind: "review_pingpong", turn_run_id: "run-1", said: [said(1)] }), store);
  const link = (text: string) => host.find("a").find((a) => a.textContent === text)!;

  for (const text of ["Open the task", "Open the goal", "Dinesh"]) {
    link(text).focus();
    store.appendLive("another-run", "x");
    assert.equal(page.fake.activeElement, link(text), text);
    assert.ok(host.contains(page.fake.activeElement), text);
  }
  stop();
});

test("the people and the links are drawn again when they change, and the focus is kept on the same link", async () => {
  const store = new Store();
  const { host, stop } = await open(detail({ task_id: "t1", said: [] }), store);
  const dinesh = () => host.find("a").find((a) => a.textContent === "Dinesh")!;

  dinesh().focus();
  current = detail({ task_id: "t1", turn_run_id: "run-1", said: [] });
  store.ingest(event("room.said", { room_id: "r1", turn: 1, part: "statement", persona_id: "dinesh", run_id: "x", round: 1, stance: "propose", text: "t", rationale: "", refs: [] }));
  await page.settle();

  assert.equal(page.fake.activeElement?.textContent, "Dinesh");
  assert.ok(host.contains(page.fake.activeElement));
  stop();
});

test("a room event of another room does not reload this one", async () => {
  const store = new Store();
  const { stop } = await open(detail(), store);
  const reads = () => page.calls.filter((call) => call.path === "/api/v1/snapshot/room/r1").length;
  const before = reads();

  store.ingest(event("room.closed", { room_id: "other", by: "owner", reason: "" }));
  await page.settle();

  assert.equal(reads(), before);
  stop();
});

test("a room the engine does not know says so, with a way back", async () => {
  page.reset({ "/api/v1/snapshot/room/r1": () => ({ status: 404, body: { error: { code: "not_found", message: "no" } } }) });
  const missing = new TestElement("section", page.fake);
  const stopMissing = mountRoom(missing as unknown as HTMLElement, new Store(), "r1");
  await page.settle();
  assert.equal(missing.find("h1")[0].textContent, "War room not found");
  assert.ok(missing.textContent.includes("That war room doesn't exist"));
  stopMissing();
});

test("leaving the page stops its reload timer and its listeners", async () => {
  const store = new Store();
  const { stop } = await open(detail(), store);
  const reads = () => page.calls.filter((call) => call.path === "/api/v1/snapshot/room/r1").length;

  stop();
  const before = reads();
  store.ingest(event("room.closed", { room_id: "r1", by: "owner", reason: "" }));
  await page.settle();

  assert.equal(reads(), before);
});

const showing = (node: TestElement): boolean => !node.hidden && (node.parent === null || showing(node.parent));
const filled = (host: TestElement) => host.find("button").filter((button) => showing(button) && button.className.split(" ").includes("primary")).map((button) => button.id);

test("Decide and Close are the page's secondary actions, Close last and quiet, and Post is the one filled button of a room that is still talking", async () => {
  const { host, stop } = await open(detail());
  const actions = host.find("div").find((node) => node.className === "page-actions")!;

  assert.deepEqual(actions.find("button").map((button) => [button.id, button.className]), [["room-decide-open", ""], ["room-close", "quiet-danger"]]);
  assert.deepEqual(filled(host), ["room-post-send"]);
  stop();
});

test("a room that needs you has one filled button, the Decide of its decision panel, and Close stays quiet", async () => {
  const { host, stop, control, click } = await open(detail({ state: "escalated" }));

  assert.deepEqual(filled(host), ["room-decide-send"]);
  assert.equal(control("room-close").className, "quiet-danger");
  await click("room-decide-cancel");
  assert.deepEqual(filled(host), ["room-decide-open"], "with the panel closed, the Decide that opens it is the filled one");
  stop();
});

test("the decision panel and the close question sit above the transcript, in the order of the keyboard, and the people sit in a rail beside the page", async () => {
  const { host, stop, control, click } = await open(detail({ state: "escalated", facts: "The facts.", said: [said(1)] }));
  await click("room-close");

  const main = host.find("div").find((node) => node.className === "record-main")!;
  const order = main.children.filter((node) => !(node as TestElement).hidden).map((node) => (node as TestElement).getAttribute("aria-label") ?? (node as TestElement).id ?? (node as TestElement).tag);
  const at = (label: string) => order.indexOf(label);
  assert.ok(at("Close the war room") >= 0 && at("Close the war room") < at("Decide") && at("Decide") < at("The facts") && at("The facts") < at("Transcript") && at("Transcript") < at("Post in the room"), order.join(" | "));
  assert.ok(control("room-decide-open").id !== "" && control("room-decide-open").getAttribute("aria-controls") === "room-decide-form");

  const rail = host.find("aside")[0];
  assert.equal(rail.className, "record-side");
  assert.ok(rail.find("ul").some((node) => node.getAttribute("aria-label") === "Who is in the room"));
  stop();
});

test("Decide in the head opens the decision box with the focus in it, and Cancel closes it again", async () => {
  const { host, stop, control, click } = await open(detail());
  const form = () => host.find("form").find((node) => node.getAttribute("aria-label") === "Decide")!;
  assert.equal(form().hidden, true);

  await click("room-decide-open");
  assert.equal(form().hidden, false);
  assert.equal(control("room-decide-open").getAttribute("aria-expanded"), "true");
  assert.equal(page.fake.activeElement, control("room-decide"));

  await click("room-decide-cancel");
  assert.equal(form().hidden, true);
  assert.equal(page.fake.activeElement, control("room-decide-open"));
  stop();
});

test("a room that needs you opens the decision box by itself, and the owner's own Post is announced once, as a note", async () => {
  const waiting = await open(detail({ state: "escalated" }));
  assert.equal(waiting.host.find("form").find((node) => node.getAttribute("aria-label") === "Decide")?.hidden, false);
  waiting.stop();

  const { control, click, stop } = await open();
  control("room-post").value = "Keep it.";
  await click("room-post-send");
  assert.equal(page.region.textContent, "Posted in the room.");
  stop();
});
