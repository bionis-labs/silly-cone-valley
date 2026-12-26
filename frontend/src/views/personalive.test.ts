import assert from "node:assert/strict";
import { test } from "node:test";

import type { Run, Thread } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, run } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { bustUrl } from "../bust.ts";
import { showPack } from "../pack.ts";
import { withCanvases } from "../testing/canvas.ts";
import { mountPersona } from "./persona.ts";
import { liveReply } from "./shared.ts";

const page = installPage();

class QuietEventSource {
  static readonly CLOSED = 2;
  readyState = 1;
  addEventListener() {}
  close() {
    this.readyState = QuietEventSource.CLOSED;
  }
}
(globalThis as unknown as { EventSource: typeof QuietEventSource }).EventSource = QuietEventSource;

const threadOf = (chat: boolean): Thread => ({
  persona_id: "dinesh", role: "builder", conversation: "c1", live: true, live_run_id: "r1", chat, turn_running: true, background: [],
  context_tokens: 0, context_window: 0, suggestions: [], items: [],
});

const replies = (host: TestElement) => host.find("li").filter((node) => node.textContent.startsWith("Replying…") && !node.hidden);

test("the streamed text of a run that is not a chat never shows as a reply on the persona's page", async () => {
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: threadOf(false) }) });
  const store = new Store();
  store.appendLive("r1", "a room turn thinking aloud");
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();

  assert.equal(replies(host).length, 0);
  assert.ok(!host.textContent.includes("a room turn thinking aloud"), host.textContent);
  stop();
});

test("the streamed text of a chat run shows as the persona's reply", async () => {
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: threadOf(true) }) });
  const store = new Store();
  store.appendLive("r1", "an answer in progress");
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();

  assert.equal(replies(host).length, 1);
  assert.ok(host.textContent.includes("an answer in progress"), host.textContent);
  stop();
});

const roomCard = (extra: Record<string, unknown> = {}) => ({
  seq: 3, at: null, run_id: "", message_id: "", text: "", kind: "room", goal: null, task: null,
  room: { id: "r9", topic: "Where?", role: "party", state: "decided", decision: "Here.", task_id: "", goal_id: "", ...extra },
});

async function personaWith(items: unknown[], role = "builder") {
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: { ...threadOf(true), role, items } }) });
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, new Store(), "dinesh");
  await page.settle();
  return { host, stop };
}

test("the persona's header links its profile page", async () => {
  const { host, stop } = await personaWith([]);

  const link = host.byId("open-profile")!;
  assert.equal(link.textContent, "Open profile");
  assert.equal(link.getAttribute("href"), "#/team/dinesh/profile");
  const tasks = host.byId("open-persona-tasks")!;
  assert.equal(tasks.textContent, "Their tasks");
  assert.equal(tasks.getAttribute("href"), "#/tasks?persona=dinesh");
  const records = host.byId("open-persona-records")!;
  assert.equal(records.textContent, "Records");
  assert.equal(records.getAttribute("href"), "#/records?author=dinesh");
  assert.equal(host.find("details").filter((node) => node.className === "memory").length, 0, "what the persona remembers lives on Records and the profile, not on this page");
  stop();
});

async function personaWithRuns(live: Run[], past: Run[]) {
  page.reset({
    "/api/v1/snapshot/thread/": () => ({ status: 200, body: { ...threadOf(true), items: [] } }),
    "/api/v1/snapshot/runs": () => ({ status: 200, body: { runs: past.slice(0, 1), next: 0 } }),
  });
  const store = new Store();
  store.load(deskOf(live), null, { board: boardOf([]), usage: null as never, goals: [] });
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();
  return { link: host.byId("open-persona-run")!, stop };
}

test("the persona's header watches the live run, which a task run is as much as a chat run", async () => {
  const { link, stop } = await personaWithRuns([run("r7", "dinesh"), run("r8", "carla")], []);

  assert.equal(link.hidden, false);
  assert.equal(link.textContent, "Watch the run");
  assert.equal(link.getAttribute("href"), "#/runs/r7");
  stop();
});

test("with no live run the persona's header offers the latest one, and with none at all it offers nothing", async () => {
  const past = await personaWithRuns([], [run("r3", "dinesh", { state: "ended" })]);
  assert.equal(past.link.hidden, false);
  assert.equal(past.link.textContent, "Latest run");
  assert.equal(past.link.getAttribute("href"), "#/runs/r3");
  past.stop();

  const none = await personaWithRuns([], []);
  assert.equal(none.link.hidden, true);
  none.stop();
});

test("a room card in the thread is a card with the topic, the persona's role, the state and the decision, linking the room page", async () => {
  const { host, stop } = await personaWith([roomCard()]);

  const card = host.find("li").find((node) => node.getAttribute("data-kind") === "room")!;
  assert.ok(card, host.textContent);
  assert.match(card.textContent, /War room, party/);
  assert.match(card.textContent, /Where\?/);
  assert.match(card.textContent, /Decided/);
  assert.match(card.textContent, /Here\./);
  assert.equal(card.find("a")[0].getAttribute("href"), "#/rooms/r9");
  assert.equal(host.find("li").filter((node) => node.getAttribute("class") === "msg assistant").length, 0, "no empty message is drawn for it");
  stop();
});

test("the moderator's card says moderator, and markup in a topic or a decision stays text", async () => {
  const { host, stop } = await personaWith([roomCard({ role: "moderator", topic: "<img src=x onerror=alert(1)>", decision: "<b>Do it</b>" })]);

  const card = host.find("li").find((node) => node.getAttribute("data-kind") === "room")!;
  assert.match(card.textContent, /War room, moderator/);
  assert.ok(card.textContent.includes("<img src=x onerror=alert(1)>"));
  assert.ok(card.textContent.includes("<b>Do it</b>"));
  assert.equal(card.find("img").length + card.find("b").length, 0);
  stop();
});

test("a persona whose thread holds only room cards no longer shows the empty line, and the host's page has no war room button", async () => {
  const { host, stop } = await personaWith([roomCard()], "host");

  const line = host.find("p").find((node) => node.textContent.startsWith("Nothing here yet"));
  assert.equal(line?.hidden, true);
  assert.equal(host.byId("open-war-room"), null);
  stop();
});

test("a persona who is not the host can open a war room from the page, with themselves chosen first", async () => {
  const { host, stop } = await personaWith([]);

  const link = host.byId("open-war-room");
  assert.equal(link?.getAttribute("href"), "#/rooms/new/dinesh");
  assert.equal(link?.textContent, "Open a war room");
  stop();
});

test("the persona's header portrait is drawn from her own look and follows a look set while the page is open", async () => {
  const own = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", acc: ["headset"] };
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: { ...threadOf(true), persona_id: "celeste", role: "pm" } }) });
  const store = new Store();
  store.setPersonas([{ id: "celeste", name: "Celeste", role: "pm", custom: true }]);
  const restore = withCanvases(page.fake);
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "celeste");
  await page.settle();
  const portrait = () => host.find("div").find((node) => node.className === "desk-head")!.children[0] as TestElement;
  const srcOf = () => portrait().find("img")[0].getAttribute("src");
  const plain = srcOf();

  store.upsertPersona({ id: "celeste", name: "Celeste", role: "pm", custom: true, look: own });
  const styled = srcOf();
  const styledPortrait = portrait();
  store.upsertPersona({ id: "celeste", name: "Celeste", role: "pm", custom: true, look: own });
  const unchanged = portrait();
  const expected = { plain: bustUrl(showPack.fallbackLook, "xl"), own: bustUrl(own, "xl") };
  restore();

  assert.equal(plain, expected.plain);
  assert.equal(styled, expected.own);
  assert.equal(unchanged, styledPortrait, "the same look draws nothing again");
  stop();
});

test("the header portrait of someone sent home is drawn in the look the owner gave them, and follows a look set while they are away", async () => {
  const gave = { ...showPack.looks.dinesh, style: "bun", outfit: "blazer", hair: "#c0392b" };
  const other = { ...gave, hair: "#0a3b5c" };
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: threadOf(true) }) });
  const store = new Store();
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }]);
  store.setHirable([{ id: "dinesh", name: "Dinesh", role: "builder", dismissed: true, look: gave }]);
  const restore = withCanvases(page.fake);
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();
  const srcOf = () => (host.find("div").find((node) => node.className === "desk-head")!.children[0] as TestElement).find("img")[0].getAttribute("src");
  const first = srcOf();
  store.setHirable([{ id: "dinesh", name: "Dinesh", role: "builder", dismissed: true, look: other }]);
  const second = srcOf();
  const expected = { gave: bustUrl(gave, "xl"), other: bustUrl(other, "xl") };
  restore();

  assert.equal(first, expected.gave);
  assert.equal(second, expected.other);
  assert.notEqual(first, bustUrl(showPack.looks.dinesh, "xl"));
  stop();
});

const sayItem = (kind: string, text: string) => ({ seq: 4, at: null, run_id: "r1", message_id: `m-${kind}`, text, kind, goal: null, task: null, room: null });

test("the persona's reply is shown as formatted text and the owner's own message stays as typed", async () => {
  const { host, stop } = await personaWith([sayItem("owner", "what is **waiting**?"), sayItem("assistant", "## Waiting\n\n- the **push**\n- a <b>tag</b>")]);
  const messages = host.find("li").filter((node) => node.className.startsWith("msg "));
  const [mine, hers] = messages;
  assert.equal(mine.find("strong").length, 0);
  assert.equal(mine.textContent.includes("what is **waiting**?"), true);
  assert.equal(hers.find("h4").length, 1);
  assert.equal(hers.find("strong")[0].textContent, "push");
  assert.equal(hers.find("b").length, 0);
  assert.ok(hers.textContent.includes("a <b>tag</b>"));
  stop();
});

test("an https link in the persona's reply opens through the engine on a click, and a link in the owner's own message stays text", async () => {
  const { host, stop } = await personaWith([sayItem("owner", "see [mine](https://example.org/mine)"), sayItem("assistant", "See [the docs](https://pkg.go.dev/net/http) and [this](http://example.org/plain).")]);
  const [mine, hers] = host.find("li").filter((node) => node.className.startsWith("msg "));
  assert.equal(mine.find("button").length, 0);
  const links = hers.find("button").filter((node) => node.className === "md-open");
  assert.deepEqual(links.map((node) => node.textContent), ["the docs"]);
  assert.ok(hers.textContent.includes("the docs (https://pkg.go.dev/net/http) and this (http://example.org/plain)."));
  page.answers["/api/v1/commands"] = () => ({ status: 200, body: { accepted: true, result: {} } });

  links[0].fire("click");
  await page.settle();

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "link.open", payload: { url: "https://pkg.go.dev/net/http" } }]);
  assert.equal(page.region.textContent, "Sent pkg.go.dev to your browser.");
  stop();
});

test("a streamed reply stays plain text while it grows, however many deltas arrive, and the finished message is the formatted one", async () => {
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: threadOf(true) }) });
  const store = new Store();
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();
  const markdown = "## Heading\n\n- a **bold** item\n".repeat(400);
  assert.ok(markdown.length > 10_000);

  const started = performance.now();
  for (let at = 0; at < markdown.length; at += 4) store.appendLive("r1", markdown.slice(at, at + 4));
  const took = performance.now() - started;

  const said = replies(host)[0].find("p").filter((node) => node.className === "said")[0];
  assert.equal(said.textContent, markdown);
  assert.equal(said.find("strong").length + said.find("h4").length + said.find("li").length, 0, "no Markdown is built while it streams");
  assert.ok(took < 1000, `${took.toFixed(0)} ms for ${markdown.length / 4} deltas`);
  stop();
});

test("showing the same reply text again changes nothing", () => {
  const reply = liveReply();
  const said = (reply.node as unknown as TestElement).find("p").find((node) => node.className === "said")!;
  let writes = 0;
  let value = "";
  Object.defineProperty(said, "textContent", { get: () => value, set: (next: string) => { writes += 1; value = next; } });

  reply.show("one");
  reply.show("one");
  reply.show("one");
  reply.show("one two");

  assert.equal(writes, 2);
});

test("the conversation page puts the title under the name as text, and drops it when the title is cleared", async () => {
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: threadOf(true) }) });
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder", title: "<i>Chief of Vibes</i>" }]);
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();

  const line = () => host.find("p").find((node) => node.className.includes("page-purpose"))!;
  assert.equal(line().hidden, false);
  assert.equal(line().textContent, "<i>Chief of Vibes</i>");
  assert.equal(host.find("i").length, 0);
  assert.equal(host.find("h1")[0].textContent, "Dinesh");
  store.upsertPersona({ id: "dinesh", name: "Dinesh", role: "builder" });
  assert.equal(line().hidden, true);
  stop();
});

test("the header links are plain text links in one nav, and New conversation and Open a war room wait in the More menu", async () => {
  const { host, stop } = await personaWith([]);

  const nav = host.find("nav").find((node) => node.className === "persona-links")!;
  assert.deepEqual(nav.find("a").map((node) => node.id), ["open-profile", "open-persona-tasks", "open-persona-records", "open-persona-run"]);
  assert.equal(nav.find("a").some((node) => node.className.includes("link-button")), false, "no boxed buttons for navigation");
  const menu = host.find("details").find((node) => node.className === "more-actions")!;
  assert.ok(menu.contains(host.byId("new-conversation")));
  assert.ok(menu.contains(host.byId("open-war-room")));
  assert.equal(host.byId("new-conversation")!.className, "quiet-danger");
  assert.equal(nav.contains(host.byId("new-conversation")), false);
  stop();
});

test("asking for a new conversation shows the confirmation as a row under the header, not inside it, and keeping the thread gives the focus back to the menu", async () => {
  const { host, stop } = await personaWith([]);
  const header = host.find("header").find((node) => node.className === "page-head")!;
  const row = host.byId("new-conversation-yes")!.parent!;
  assert.equal(row.hidden, true, "nothing is asked until the menu item is used");

  host.byId("new-conversation")!.fire("click");
  await page.settle();
  assert.equal(row.hidden, false);
  assert.equal(header.contains(row), false);
  assert.ok(row.textContent.includes("forgets"));
  assert.equal(page.fake.activeElement, host.byId("new-conversation-keep"));

  host.byId("new-conversation-keep")!.fire("click");
  await page.settle();
  assert.equal(row.hidden, true);
  assert.equal(page.fake.activeElement, host.find("summary")[0]);
  stop();
});

test("the conversation size, the kept entries and the notes to accept share one muted line under the chips, with the count in mono", async () => {
  const { host, stop } = await personaWith([]);

  const meta = host.find("p").find((node) => node.className.includes("persona-meta"))!;
  assert.equal(meta.hidden, false);
  assert.ok(meta.textContent.startsWith("Conversation size: "));
  assert.ok(meta.contains(host.byId("persona-knowledge")));
  assert.ok(meta.contains(host.byId("persona-notes-waiting")));
  stop();
});

test("the persona page shows the portrait, name, job title and role it already knows while the conversation loads, and none of them move when it arrives", async () => {
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: threadOf(true) }) });
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder", title: "Chief of Vibes" }]);
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  const shown = () => {
    const head = host.find("div").find((node) => node.className === "desk-head")!;
    return { portrait: !(head.children[0] as TestElement).hidden, name: head.find("h1")[0].textContent, job: head.find("p")[0].textContent, role: head.find("span").find((node) => node.className.startsWith("chip"))!.textContent, meta: !head.find("p")[1].hidden };
  };

  const loading = shown();
  await page.settle();

  assert.deepEqual(loading, { portrait: true, name: "Dinesh", job: "Chief of Vibes", role: "builder", meta: true });
  assert.deepEqual(shown(), loading);
  stop();
});
