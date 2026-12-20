import assert from "node:assert/strict";
import { test } from "node:test";

import { clearShare, receiveShare } from "../incoming.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, run, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { heldFor, release } from "./givefiles.ts";
import { createMobileIncoming, type IncomingDeps } from "./mobileincoming.ts";
import { drafts } from "./threaddrafts.ts";

const page = installPage();
const el = (node: unknown) => node as TestElement;

const roster = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder");

function open(deps: Partial<IncomingDeps> = {}) {
  page.reset({});
  clearShare();
  drafts.clear();
  release("dinesh");
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([run("r1", "dinesh", {})]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const opened: string[] = [];
  const screen = createMobileIncoming(store, { fetchFile: async () => new Blob(["hello"]), open: (hash) => opened.push(hash), ...deps });
  return { screen, node: el(screen.node), opened };
}

const rowOf = (node: TestElement, id: string) => node.find("button").find((button) => button.getAttribute("data-id") === id)!;

test("with nothing shared the screen says so and lists nobody", () => {
  const { node, screen } = open();
  assert.match(node.textContent, /Nothing to send\./);
  assert.equal(node.find("button").filter((button) => button.className === "person-row").length, 0);
  screen.stop();
});

test("a shared link shows what arrives and one row per persona, and picking one hands the link over as a draft", async () => {
  const { node, screen, opened } = open();
  receiveShare({ text: "https://example.com/a", subject: "A page" }, () => {});
  assert.equal(node.find("h1")[0]!.textContent, "Send to");
  assert.match(node.textContent, /A page\nhttps:\/\/example\.com\/a/);
  assert.deepEqual(node.find("button").filter((button) => button.className === "person-row").map((button) => button.getAttribute("data-id")), ["dinesh", "erlich"]);

  rowOf(node, "dinesh").click();
  await page.settle();

  assert.equal(drafts.get("dinesh"), "A page\nhttps://example.com/a");
  assert.deepEqual(opened, ["#/talk/dinesh"]);
  receiveShare({ text: "https://example.com/b" }, () => {});
  assert.match(node.textContent, /A link/);
  clearShare();
  screen.stop();
});

test("a link joins the draft the persona already has, and shared files travel with the next message", async () => {
  const { node, screen, opened } = open();
  drafts.set("dinesh", "Look at this.");
  receiveShare({ text: "https://example.com", files: [{ id: 3, name: "notes.pdf", type: "application/pdf", size: 5 }], refused: [{ name: "big.mov", reason: "too_large" }] }, () => {});
  assert.match(node.textContent, /notes\.pdf, 5 B/);
  assert.match(node.textContent, /big\.mov is over 25 MB and was left out\./);

  rowOf(node, "dinesh").click();
  await page.settle();

  assert.equal(drafts.get("dinesh"), "Look at this.\n\nhttps://example.com");
  assert.deepEqual(heldFor("dinesh").map((item) => [item.name, item.kind, item.size]), [["notes.pdf", "file", 5]]);
  assert.deepEqual(opened, ["#/talk/dinesh"]);
  release("dinesh");
  screen.stop();
});

test("a file the phone cannot hand over stops the send and keeps the share for another try", async () => {
  const { node, screen, opened } = open({ fetchFile: async () => Promise.reject(new Error("gone")) });
  receiveShare({ files: [{ id: 0, name: "notes.pdf", type: "", size: 5 }] }, () => {});

  rowOf(node, "dinesh").click();
  await page.settle();

  assert.match(node.textContent, /Could not read the shared files/);
  assert.match(node.textContent, /notes\.pdf did not arrive/);
  assert.deepEqual(opened, []);
  assert.equal(heldFor("dinesh").length, 0);
  assert.ok(rowOf(node, "dinesh"));
  clearShare();
  screen.stop();
});

test("cancel drops the share and returns to the floor", () => {
  const { node, screen, opened } = open();
  receiveShare({ text: "https://example.com" }, () => {});
  node.byId("incoming-cancel")!.click();
  assert.deepEqual(opened, ["#/floor"]);
  assert.match(node.textContent, /Nothing to send\./);
  screen.stop();
});

test("a second share that arrives while the screen is open is the one a persona receives", async () => {
  const { node, screen, opened } = open();
  receiveShare({ text: "first" }, () => {});
  receiveShare({ text: "second" }, () => {});
  assert.match(node.textContent, /second/);

  rowOf(node, "dinesh").click();
  await page.settle();

  assert.equal(drafts.get("dinesh"), "second");
  assert.deepEqual(opened, ["#/talk/dinesh"]);
  screen.stop();
});
