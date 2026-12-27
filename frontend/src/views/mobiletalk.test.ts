import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Thread, ThreadItem } from "../api.ts";
import { routeHref } from "../mobilemodel.ts";
import { decodeEvent } from "../events.ts";
import { parseShare } from "../sharemodel.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { cutsOf, drag, loadPictures, only, pairFiles, rangesIn } from "../testing/pairs.ts";
import { createMobileTalk } from "./mobiletalk.ts";

const page = installPage();
const css = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8");

class QuietEventSource {
  static readonly CLOSED = 2;
  readyState = 1;
  addEventListener() {}
  close() {
    this.readyState = QuietEventSource.CLOSED;
  }
}
(globalThis as unknown as { EventSource: typeof QuietEventSource }).EventSource = QuietEventSource;

const said = (seq: number, kind: string, text: string) => ({ seq, at: null, run_id: "r1", message_id: `m${seq}`, text, kind, goal: null, task: null, room: null }) as unknown as ThreadItem;

const threadOf = (items: ThreadItem[], extra: Partial<Thread> = {}): Thread => ({
  persona_id: "dinesh", role: "builder", conversation: "c1", live: false, live_run_id: "", chat: false, turn_running: false, background: [],
  context_tokens: 0, context_window: 0, suggestions: [], items, ...extra,
});

async function open(items: ThreadItem[] = [said(1, "persona", "Hello there")], extra: Partial<Thread> = {}) {
  page.reset({
    "/api/v1/snapshot/thread/": () => ({ status: 200, body: threadOf(items, extra) }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  const screen = createMobileTalk(store, "dinesh");
  screen.render();
  await page.settle();
  const node = screen.node as unknown as TestElement;
  return { store, screen, node };
}

const rule = (selector: string): string => {
  const escaped = selector.replace(/[.[\]]/g, "\\$&");
  const match = new RegExp(`(?:^|\\n)(?:[^{\\n]*, )?${escaped}(?:,[^{\\n]*)? \\{([^}]*)\\}`).exec(css);
  assert.ok(match, `no rule for ${selector}`);
  return match[1]!;
};

test("the screen is one section whose heading is the person's name", async () => {
  const { node, screen } = await open();
  assert.equal(node.localName, "section");
  assert.equal(node.className, "mobile-screen mobile-talk");
  assert.equal(node.getAttribute("aria-labelledby"), "mobile-title");
  const heading = node.find("h1")[0]!;
  assert.equal(heading.textContent, "Dinesh");
  assert.equal(heading.getAttribute("tabindex"), "-1");
  screen.stop();
});

test("the screen shows the thread and a composer, and no share viewer", async () => {
  const { node, screen } = await open();
  assert.ok(node.textContent.includes("Hello there"));
  assert.equal(node.find("textarea").length, 1);
  assert.equal(node.find("aside").length, 0);
  screen.stop();
});

test("a rename shows in the heading without reloading the thread", async () => {
  const { node, screen, store } = await open();
  store.upsertPersona({ id: "dinesh", name: "Dinesh K", role: "builder" });
  screen.render();
  assert.equal(node.find("h1")[0]!.textContent, "Dinesh K");
  screen.stop();
});

test("sending posts one thread.send, also when Send is pressed twice while it goes out", async () => {
  const { node, screen } = await open();
  const composer = node.find("textarea")[0] as TestElement & { value: string };
  composer.value = "ship it";
  const send = node.find("button").find((button) => button.getAttribute("aria-label") === "Send")!;
  send.fire("click");
  send.fire("click");
  await page.settle();
  const sent = page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: { persona_id: string; text: string } });
  assert.deepEqual(sent, [{ type: "thread.send", payload: { persona_id: "dinesh", text: "ship it" } }]);
  screen.stop();
});

test("a reply that is still streaming is plain text, and the finished one is formatted", async () => {
  const { node, screen, store } = await open([said(1, "persona", "Done with **this**")], { live: true, live_run_id: "r9", chat: true, turn_running: true });
  store.appendLive("r9", "## Working\n\n- a **bold** item");
  const live = node.find("li").find((item) => item.textContent.startsWith("Replying…") && !item.hidden)!;
  const said1 = live.find("p").find((part) => part.className === "said")!;
  assert.equal(said1.textContent, "## Working\n\n- a **bold** item");
  assert.equal(said1.find("strong").length + said1.find("li").length + said1.find("h4").length, 0);
  assert.equal(node.find("strong").filter((part) => part.textContent === "this").length, 1);
  screen.stop();
});

test("stop closes the thread's timers and subscriptions so nothing runs after the screen is left", async () => {
  const { screen } = await open();
  screen.stop();
  const before = page.calls.length;
  await page.settle();
  assert.equal(page.calls.length, before);
});

test("the talk screen fills the viewport and the composer sits below the thread in the flow, with no sticky and no magic height", () => {
  assert.match(rule('.mobile[data-screen="talk"]'), /height: 100dvh/);
  assert.match(rule(".mobile-talk"), /min-height: 0/);
  assert.match(rule(".mobile-talk .thread"), /flex: 1 1 auto/);
  assert.match(rule(".mobile-talk .thread"), /min-height: 0/);
  const scroller = rule(".mobile-talk .scroller");
  assert.match(scroller, /flex: 1 1 auto/);
  assert.match(scroller, /min-height: 0/);
  assert.match(scroller, /max-height: none/);
  const talkRules = css.split("\n").filter((line) => line.startsWith(".mobile-talk"));
  assert.ok(talkRules.length > 8);
  assert.ok(talkRules.every((line) => !line.includes("position: sticky") && !line.includes("calc(100dvh")));
});

test("the bottom safe area is kept by the tab bar the composer sits above, its controls are at least 44 px and a long name in its hint wraps", () => {
  assert.match(rule(".mobile-tabs"), /env\(safe-area-inset-bottom\)/);
  assert.match(rule(".mobile-talk textarea"), /min-height: var\(--composer-min, var\(--touch\)\)/);
  const hint = rule(".mobile-talk .composer .hint");
  assert.match(hint, /min-width: 0/);
  assert.match(hint, /overflow-wrap: anywhere/);
});

test("Jump to latest floats over the end of the conversation without taking a row, and is a square the size of a touch target", () => {
  const jump = rule(".mobile-talk .jump");
  assert.match(jump, /position: relative/);
  assert.match(jump, /width: var\(--touch\)/);
  assert.match(jump, /height: var\(--touch\)/);
  assert.match(jump, /margin: 0 auto calc\(-1 \* var\(--touch\)\)/);
});

test("Profile is an icon button on the heading's row, at the right, not a link under the name", async () => {
  const { node, screen } = await open();
  const profile = node.find("a").find((link) => link.getAttribute("aria-label") === "Profile")!;
  assert.equal(profile.textContent, "");
  assert.ok(profile.className.includes("link-button"));
  assert.equal(profile.parent, node.find("h1")[0]!.parent);
  assert.match(rule(".mobile-corner"), /width: var\(--touch\)[^}]*height: var\(--touch\)/);
  assert.match(rule(".screen-line"), /justify-content: space-between/);
  screen.stop();
});

test("a long name does not widen the heading", () => {
  assert.match(rule(".mobile-talk"), /min-width: 0/);
  assert.match(rule(".screen-line > h1"), /overflow-wrap: anywhere/);
});

test("the composer stacks Attach files above Send in one column beside the box", async () => {
  const { node } = await open();

  const actions = node.find("div").find((div) => div.className === "composer-actions")!;

  assert.deepEqual(actions.find("button").map((button) => button.getAttribute("aria-label")), ["Attach files", "Send"]);
  assert.equal(actions.find("input")[0].getAttribute("type"), "file");
  assert.equal(actions.find("input")[0].hidden, true);
});

const sharing = () => ({ id: "s1", persona_id: "dinesh", run_id: "r1", task_id: "", title: "Settings", note: "", created_at: "2026-12-10T10:00:00Z", removed_at: null, files: [{ n: 1, name: "notes.md", kind: "markdown", media: "text/markdown", size: 2048, hash: "h", table: false, url: "/shared/s1/1/notes.md" }, ...pairFiles(2, 1, "Settings, dark")] });
const shareItem = () => ({ seq: 2, at: null, run_id: "r1", message_id: "", text: "", kind: "share", goal: null, task: null, room: null, share: sharing() }) as unknown as ThreadItem;

const plain = (n: number, name: string, kind: string) => ({ n, name, kind, media: "x/y", size: 2048, hash: "h", table: false, url: `/shared/s1/${n}/${name}` });
const cardOf = (node: TestElement) => node.find("li").find((item) => item.getAttribute("data-share") === "s1")!;
const mixedItem = () => ({ ...shareItem(), share: { ...sharing(), files: [plain(1, "wide.png", "image"), plain(2, "notes.md", "markdown"), plain(3, "narrow.png", "image"), plain(4, "report.html", "html"), plain(5, "plan.pdf", "pdf"), plain(6, "dump.bin", "file")] } }) as unknown as ThreadItem;

test("on the phone a pair is a slider in the card, and the other files stand under it as buttons", async () => {
  const { node, screen } = await open([shareItem()]);
  const card = cardOf(node);
  assert.equal(rangesIn(card).length, 1);
  assert.equal(card.find("a").length, 0);
  assert.ok(only(card.find("button"), (button) => button.className === "share-pill").textContent.includes("notes.md"));
  screen.stop();
});

test("on the phone a shared file opens full screen, and the next one follows it", async () => {
  const { node, screen } = await open([mixedItem()]);
  const card = cardOf(node);
  assert.deepEqual(card.find("img").map((picture) => picture.getAttribute("src")), ["/shared/s1/1/wide.png", "/shared/s1/3/narrow.png"]);
  only(card.find("button"), (button) => button.getAttribute("aria-label") === "Open narrow.png full size").fire("click");
  const dialog = page.body.find("dialog").at(-1)!;
  assert.equal(dialog.find("h2")[0]!.textContent, "narrow.png (3 of 4)");
  only(dialog.find("button"), (button) => button.getAttribute("aria-label") === "Next file").fire("click");
  assert.equal(dialog.find("h2")[0]!.textContent, "report.html (4 of 4)");
  assert.equal(dialog.find("iframe")[0]!.getAttribute("src"), "/shared/s1/4/report.html?frame=1");
  screen.stop();
});

test("on the phone a PDF and a file with no view are handed to the phone, looking like the other buttons", async () => {
  const { node, screen } = await open([mixedItem()]);
  const links = cardOf(node).find("a");
  assert.deepEqual(links.map((link) => link.getAttribute("href")), ["/shared/s1/5/plan.pdf?download=1", "/shared/s1/6/dump.bin?download=1"]);
  assert.ok(links.every((link) => link.className === "link-button quiet share-pill"));
  screen.stop();
});

test("on the phone a slider stays where it was left when a new message arrives", async () => {
  const { node, store, screen } = await open([shareItem()]);
  const [range] = rangesIn(node);
  drag(range!, 20);
  const cuts = cutsOf(range!);
  page.answers["/api/v1/snapshot/thread/"] = () => ({ status: 200, body: threadOf([shareItem(), said(3, "persona", "And another thing")]) });
  store.ingest({ type: "share.added", seq: 100, at: "2026-12-10T12:00:00Z", data: { share_id: "s2", persona_id: "dinesh", run_id: "r1", task_id: "", title: "More", note: "", files: [] } } as never);
  await new Promise((resolve) => setTimeout(resolve, 20));
  await page.settle();
  assert.ok(node.textContent.includes("And another thing"), "the chat did repaint");
  assert.equal(rangesIn(node)[0], range);
  assert.equal(range!.value, "20");
  assert.equal(cutsOf(range!), cuts);
  screen.stop();
});

test("on the phone a removed share takes its slider away", async () => {
  const { node, store, screen } = await open([shareItem()]);
  store.shareRemoved({ ...parseShare(sharing())!, removedAt: "2026-12-10T12:00:00Z" });
  assert.equal(rangesIn(node).length, 0);
  screen.stop();
});

test("on the phone a pair opened full size downloads by link, with nothing saved on the Mac", async () => {
  const { node, screen } = await open([shareItem()]);
  only(node.find("button"), (button) => button.textContent === "Open the before picture").fire("click");
  const dialog = page.body.find("dialog").at(-1)!;
  assert.equal(dialog.find("button").some((button) => button.className === "lightbox-save"), false);
  assert.equal(only(dialog.find("a"), (link) => link.className.includes("lightbox-save")).getAttribute("href"), "/shared/s1/2/before-1.png?download=1");
  screen.stop();
});

test("on the phone a picture arriving above the reading place moves the chat with it", async () => {
  const { node, screen } = await open([shareItem()]);
  const scroller = only(node.find("div"), (item) => item.className === "scroller") as TestElement & { scrollTop: number; scrollHeight: number; clientHeight: number };
  Object.assign(scroller, { scrollTop: 300, scrollHeight: 2000, clientHeight: 400, box: { x: 0, y: 100, width: 400, height: 400 } });
  scroller.fire("scroll");
  const [figure] = node.find("figure");
  Object.assign(figure!, { box: { x: 0, y: 60, width: 400, height: 0 } });
  page.fake.sizeOf = (item) => ({ width: 0, height: item.getAttribute("data-shape") === null ? 30 : 250 });
  loadPictures(figure!);
  assert.equal(scroller.scrollTop, 520);
  screen.stop();
});

test("a schedule card in the chat is read again on each schedule event, turns it off and links nowhere the phone cannot go", async () => {
  const current = { id: "s1", name: "Error watch", every: 15, action: "tell", instructions: "Look.", on: true, made_by: "host", state: "waiting", failure: "", next_at: null, last_check_at: null, last_run_at: null, last_goal: "", readings: null };
  const card = { seq: 2, at: null, run_id: "r1", message_id: "", text: "", kind: "schedule", goal: null, task: null, room: null, schedule: { id: "s1", name: "Error watch", change: "made", current } } as unknown as ThreadItem;
  const { store, node, screen } = await open([card]);
  store.capabilities = ["schedule.switch"];
  screen.render();
  const reads = () => page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/thread/")).length;
  for (const [type, data] of [["schedule.saved", { schedule_id: "s1", name: "Error watch", by: "host" }], ["schedule.switched", { schedule_id: "s1", on: false }], ["schedule.removed", { schedule_id: "s1" }], ["schedule.fired", { schedule_id: "s1" }]] as const) {
    const before = reads();
    store.ingest(decodeEvent({ seq: 1, type, v: 1, at: "2026-12-24T10:00:00Z", data })!);
    await page.settle();
    assert.equal(reads(), before + 1, type);
  }
  assert.equal(node.find("a").filter((link) => link.getAttribute("href")!.startsWith("#/schedules")).length, 0);
  node.find("button").find((button) => button.textContent === "Turn off")!.click();
  await page.settle();
  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "schedule.switch", payload: { schedule_id: "s1", on: false } }]);
  screen.stop();
});
