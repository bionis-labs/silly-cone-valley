import assert from "node:assert/strict";
import { test } from "node:test";

import type { RoomDetail, RoomStatement } from "../api.ts";
import { phoneHrefOf, roomRowsOf } from "../mobilemodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, room, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileInbox } from "./mobileinbox.ts";
import { createMobileRoom } from "./mobileroom.ts";
import { createMobileRooms } from "./mobilerooms.ts";

const page = installPage();

const storeWith = (rooms = [room("a", { state: "open" }), room("b", { state: "escalated", topic: "Who owns the cache" }), room("c", { state: "closed", ended_at: "2026-12-02T12:00:00Z" })]) => {
  const store = new Store();
  store.setPersonas(team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\treviewer"));
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms } });
  return store;
};

const said = (extra: Partial<RoomStatement> = {}): RoomStatement => ({ turn: 1, part: "statement", persona_id: "dinesh", name: "Dinesh", run_id: "r", round: 1, stance: "propose", text: "Keep it in the gateway", rationale: "", refs: [], at: "2026-12-01T12:01:00Z", ...extra });

const detailOf = (extra: Partial<RoomDetail> = {}): RoomDetail => ({ ...room("a", { task_id: "t1", goal_id: "g1" }), facts: "Two services own the cache.", said: [said()], decision: null, ...extra });

test("war room rows put the ones that need you first, then live ones, then ended ones", () => {
  const rows = roomRowsOf([room("c", { state: "closed", ended_at: "2026-12-02T12:00:00Z" }), room("a", { state: "open" }), room("b", { state: "escalated" })]);
  assert.deepEqual(rows.map((row) => [row.id, row.needsYou]), [["b", true], ["a", false], ["c", false]]);
  assert.equal(rows[1]!.line, "Dinesh and Gilfoyle");
});

test("desktop links to a war room, task, goal or record become phone routes, and other desktop pages stay unmapped", () => {
  assert.equal(phoneHrefOf("#/rooms/r1"), "#/room/r1");
  assert.equal(phoneHrefOf("#/tasks/t%201"), "#/task/t%201");
  assert.equal(phoneHrefOf("#/goals/g1"), "#/goal/g1");
  assert.equal(phoneHrefOf("#/records/notes/a"), "#/record/notes/a");
  assert.equal(phoneHrefOf("#/rooms/new"), null);
  assert.equal(phoneHrefOf("#/team/dinesh"), null);
  assert.equal(phoneHrefOf("https://example.com"), null);
});

test("the War rooms screen lists each room as a link and marks the one that needs you", () => {
  const screen = createMobileRooms(storeWith());
  screen.render();
  const node = screen.node as unknown as TestElement;
  assert.equal(node.find("h1")[0]!.textContent, "War rooms");
  assert.deepEqual(node.find("a").filter((link) => link.className === "work-row").map((link) => link.getAttribute("href")), ["#/room/b", "#/room/a", "#/room/c"]);
  assert.ok(node.textContent.includes("Needs you"));
});

test("the Inbox lists a war room that needs you and links to it", () => {
  const screen = createMobileInbox(storeWith());
  screen.render();
  const node = screen.node as unknown as TestElement;
  assert.ok(node.find("a").some((link) => link.getAttribute("href") === "#/room/b"));
  assert.ok(node.textContent.includes("Who owns the cache"));
  screen.stop();
});

async function roomScreen(detail: RoomDetail) {
  page.reset({
    "/api/v1/snapshot/room/": () => ({ status: 200, body: detail }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: detail } }),
  });
  const screen = createMobileRoom(storeWith(), detail.id);
  await page.settle();
  screen.render();
  const node = screen.node as unknown as TestElement;
  const buttons = () => node.find("button").filter((button) => !button.hidden).map((button) => button.textContent);
  return { screen, node, buttons };
}

test("a war room shows its topic, state, facts, transcript and the links to its task and goal", async () => {
  const { screen, node } = await roomScreen(detailOf({ topic: "Who owns the cache" }));
  assert.equal(node.find("h1")[0]!.textContent, "Who owns the cache");
  assert.ok(node.textContent.includes("Two services own the cache."));
  assert.ok(node.textContent.includes("Keep it in the gateway"));
  const hrefs = node.find("a").map((link) => link.getAttribute("href"));
  assert.ok(hrefs.includes("#/task/t1") && hrefs.includes("#/goal/g1"));
  screen.stop();
});

test("posting in the room sends room.post with the text", async () => {
  const { screen, node } = await roomScreen(detailOf());
  node.find("textarea").find((field) => field.getAttribute("id") === "room-post")!.value = "The limiter stays";
  node.find("button").find((button) => button.textContent === "Post")!.click();
  await page.settle();
  const sent = page.commands().map((call) => String(call.body)).find((body) => body.includes("room.post"))!;
  assert.ok(sent.includes("The limiter stays"));
  screen.stop();
});

test("a room sent to you opens the decision form, and sending it sends room.decide", async () => {
  const { screen, node } = await roomScreen(detailOf({ state: "escalated", ending: "no agreement" }));
  assert.equal(node.find("form").find((form) => form.getAttribute("aria-label") === "Decide")!.hidden, false);
  node.find("textarea").find((field) => field.getAttribute("id") === "room-decide")!.value = "Ship the smaller change";
  node.find("button").find((button) => button.textContent === "Send decision")!.click();
  await page.settle();
  assert.ok(page.commands().some((call) => String(call.body).includes("room.decide") && String(call.body).includes("Ship the smaller change")));
  screen.stop();
});

test("a decided room offers Overrule, and a closed room offers neither Decide nor Close", async () => {
  const decided = await roomScreen(detailOf({ state: "decided", decision: { text: "Gateway", rationale: "", by: "engine", at: "", record: "decisions/d1", replaces: "" } }));
  assert.ok(decided.buttons().includes("Overrule"));
  assert.ok(decided.node.find("a").some((link) => link.getAttribute("href") === "#/record/decisions/d1"));
  decided.screen.stop();
  const closed = await roomScreen(detailOf({ state: "closed", closed_by: "owner" }));
  assert.ok(!closed.buttons().includes("Decide") && !closed.buttons().includes("Close the war room"));
  closed.screen.stop();
});

test("closing asks first, and only Close it sends room.close", async () => {
  const { screen, node } = await roomScreen(detailOf({ state: "open" }));
  node.find("button").find((button) => button.textContent === "Close the war room")!.click();
  assert.ok(!page.commands().some((call) => String(call.body).includes("room.close")));
  node.find("button").find((button) => button.textContent === "Close it")!.click();
  await page.settle();
  assert.ok(page.commands().some((call) => String(call.body).includes("room.close")));
  screen.stop();
});

test("a war room the engine does not know says so", async () => {
  page.reset({ "/api/v1/snapshot/room/": () => ({ status: 404, body: { error: { code: "not_found", message: "no" } } }) });
  const screen = createMobileRoom(storeWith(), "nope");
  await page.settle();
  assert.equal((screen.node as unknown as TestElement).find("h1")[0]!.textContent, "War room not found");
  screen.stop();
});
