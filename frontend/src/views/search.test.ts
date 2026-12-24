import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createMobileSearch } from "./mobilesearch.ts";
import { mountSearch } from "./search.ts";

const page = installPage();

const hit = (seq: number, said: string, over: Record<string, unknown> = {}) => ({ seq, at: "2026-12-20T10:00:00Z", kind: "chat", persona: "dinesh", run: "r1", room: "", role: "persona", snippet: [{ text: said, match: false }, { text: "alpha", match: true }], ...over });

const addresses: string[] = [];
Object.assign(globalThis, { history: { replaceState: (_state: unknown, _title: string, hash: string) => void addresses.push(hash) } });
const location = () => (globalThis as unknown as { window: { location: { hash: string } } }).window.location;

type Answer = { status: number; body: unknown };

function open(answers: (query: URLSearchParams) => Answer, q = "", persona = "", store = new Store()) {
  addresses.length = 0;
  page.reset({ "/api/v1/snapshot/chat-search": () => answers(new URL(page.calls.at(-1)!.path, "http://engine").searchParams) });
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  const host = new TestElement("main", page.fake);
  const stop = mountSearch(host as unknown as HTMLElement, store, q, persona);
  const field = host.find("input")[0]!;
  const select = host.find("select")[0]!;
  const type = (text: string) => {
    field.value = text;
    field.fire("input");
  };
  const rows = () => host.find("a").filter((link) => link.className === "search-row");
  const shown = (word: string) => host.find("p").some((node) => node.className === "empty-title" && node.textContent === word && !node.parent!.hidden);
  const button = (word: string) => host.find("button").find((node) => node.textContent === word)!;
  return { host, stop, store, field, select, type, rows, shown, button };
}

const asked = () => page.calls.map((call) => call.path);

test("the field is focused on open and nothing typed asks nothing", async () => {
  const t = open(() => ({ status: 200, body: { results: [] } }));
  await page.settle();
  assert.equal(page.fake.activeElement, t.field);
  assert.equal(t.shown("Nothing searched yet"), true);
  assert.deepEqual(asked(), []);
  t.stop();
});

test("typing searches once after the pause, keeps the query in the address and links each result to its message or room", async () => {
  const t = open(() => ({ status: 200, body: { results: [hit(12, "the "), hit(7, "we ", { kind: "room", room: "room-1", role: "owner", persona: "" })] } }));
  t.type("al");
  t.type("alpha");
  await page.settle();
  assert.deepEqual(asked(), ["/api/v1/snapshot/chat-search?q=alpha"]);
  assert.equal(addresses.at(-1), "#/search?q=alpha");
  assert.deepEqual(t.rows().map((row) => row.getAttribute("href")), ["#/team/dinesh?at=12", "#/rooms/room-1"]);
  assert.ok(t.rows()[0]!.textContent.startsWith("Dinesh"), t.rows()[0]!.textContent);
  assert.ok(t.rows()[1]!.textContent.startsWith("You in a war room"), t.rows()[1]!.textContent);
  assert.deepEqual(t.rows()[0]!.find("mark").map((mark) => mark.textContent), ["alpha"]);
  t.stop();
});

test("a person from the list narrows the search, and Show more asks from the cursor", async () => {
  const t = open((query) => ({ status: 200, body: query.get("before") === null ? { results: [hit(12, "a")], next: "12" } : { results: [hit(3, "b")] } }), "alpha");
  await page.settle();
  t.button("Show more").click();
  await page.settle();
  assert.equal(t.rows().length, 2);
  assert.equal(t.button("Show more").hidden, true);
  t.select.value = "dinesh";
  t.select.fire("change");
  await page.settle();
  assert.deepEqual(asked(), ["/api/v1/snapshot/chat-search?q=alpha", "/api/v1/snapshot/chat-search?q=alpha&before=12", "/api/v1/snapshot/chat-search?q=alpha&persona=dinesh"]);
  assert.equal(addresses.at(-1), "#/search?q=alpha&persona=dinesh");
  t.stop();
});

test("the answer for an older query is dropped and no second request starts until it is back", async () => {
  const t = open((query) => ({ status: 200, body: { results: [hit(1, `${query.get("q")} `)] } }));
  let release = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));
  page.gatePath = "/api/v1/snapshot/chat-search";
  t.type("old");
  await page.settle();
  t.type("new");
  await page.settle();
  assert.equal(asked().length, 1);
  page.gate = null;
  release();
  await page.settle();
  assert.deepEqual(asked(), ["/api/v1/snapshot/chat-search?q=old", "/api/v1/snapshot/chat-search?q=new"]);
  assert.equal(t.rows().length, 1);
  assert.ok(t.rows()[0]!.textContent.includes("new "), t.rows()[0]!.textContent);
  t.stop();
});

test("nothing found says so, and a failure offers Try again which asks once more", async () => {
  let down = true;
  const t = open(() => (down ? { status: 500, body: { error: { code: "internal", message: "Try again in a moment." } } } : { status: 200, body: { results: [] } }), "alpha");
  await page.settle();
  assert.ok(t.host.textContent.includes("Search did not load"), t.host.textContent);
  assert.ok(t.host.textContent.includes("Try again in a moment."));
  down = false;
  t.button("Try again").click();
  await page.settle();
  assert.equal(t.shown("No messages match"), true);
  t.stop();
});

test("the phone screen opens results in the talk screen and takes the query from the address", async () => {
  page.reset({ "/api/v1/snapshot/chat-search": () => ({ status: 200, body: { results: [hit(12, "a"), hit(7, "b", { kind: "room", room: "room-1" })] } }) });
  location().hash = "#/search?q=alpha";
  const store = new Store();
  const screen = createMobileSearch(store);
  await page.settle();
  const node = screen.node as unknown as TestElement;
  assert.equal(node.find("h1")[0]!.textContent, "Search");
  assert.deepEqual(node.find("a").filter((link) => link.className === "search-row").map((link) => link.getAttribute("href")), ["#/talk/dinesh?at=12", "#/room/room-1"]);
  assert.equal(screen.focus, undefined);
  screen.stop();
  location().hash = "#/search";
  assert.notEqual(createMobileSearch(store).focus, undefined);
});

const two = (query: URLSearchParams) => ({ status: 200, body: query.get("before") === null ? { results: [hit(12, "a")], next: "12" } : { results: [hit(3, "b"), hit(2, "c")] } });

test("the address is written with the request, after the pause, and a trailing space asks nothing", async () => {
  const t = open(two);
  t.type("alpha");
  assert.deepEqual(addresses, []);
  await page.settle();
  t.type("alpha ");
  await page.settle();
  assert.deepEqual(asked(), ["/api/v1/snapshot/chat-search?q=alpha"]);
  assert.deepEqual(addresses, ["#/search?q=alpha"]);
  assert.equal(t.field.getAttribute("dir"), "auto");
  assert.equal(t.rows()[0]!.find("span").find((node) => node.className === "search-said")!.getAttribute("dir"), "auto");
  t.stop();
});

test("the count and Show more stay while new words are being asked", async () => {
  const t = open(two, "alpha");
  await page.settle();
  page.gate = new Promise<void>(() => {});
  page.gatePath = "/api/v1/snapshot/chat-search";
  t.type("alphabet");
  await page.settle();
  assert.ok(t.host.textContent.includes("1+ results"), t.host.textContent);
  assert.equal(t.button("Show more").hidden, false);
  t.stop();
});

test("Show more moves the focus to the first new row when the button is about to hide", async () => {
  const t = open(two, "alpha");
  await page.settle();
  t.button("Show more").focus();
  t.button("Show more").click();
  await page.settle();
  assert.equal(page.fake.activeElement, t.rows()[1]);
  t.stop();
});

test("coming back with the same words paints the loaded pages at once and restores the scroll", async () => {
  const store = new Store();
  const first = open(two, "alpha", "", store);
  await page.settle();
  first.button("Show more").click();
  await page.settle();
  const view = window as unknown as { scrollY: number; scrollTo: (x: number, y: number) => void };
  view.scrollY = 640;
  first.rows()[2]!.fire("click");
  first.stop();
  const scrolled: number[] = [];
  view.scrollTo = (_x, y) => void scrolled.push(y);
  const back = open(two, "alpha", "", store);
  assert.equal(back.rows().length, 3);
  await page.settle();
  assert.deepEqual(asked(), []);
  assert.deepEqual(scrolled, [640]);
  back.stop();
});
