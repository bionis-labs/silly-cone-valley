import assert from "node:assert/strict";
import { afterEach, test } from "node:test";

import type { GithubWire, RedPullWire } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { installPopovers, TestElement } from "../testing/testdom.ts";
import { createRedPulls } from "./redpulls.ts";

const page = installPage();
installPopovers();

type Answer = () => { status: number; body: unknown };

const red = (number: number, extra: Partial<RedPullWire> = {}): RedPullWire => ({ address: `https://github.com/acme/shop/pull/${number}`, repo: "acme/shop", number, title: `Pull ${number}`, tries: 0, reason: "host_off", ...extra });
const wire = (list: RedPullWire[]): GithubWire => ({ watch: true, host_acts: false, personas_act: false, delivery: "draft_pr", login: "me", checked_at: null, failure: "", open: list.length, events: [], red: list });

const stops: (() => void)[] = [];
afterEach(() => {
  for (const stop of stops.splice(0)) stop();
});

function open(options: { list?: RedPullWire[]; command?: Answer; phone?: boolean; can?: string[] } = {}) {
  page.reset({ "/api/v1/commands": options.command ?? (() => ({ status: 200, body: { accepted: true, result: { id: "g7" } } })) });
  const store = new Store();
  store.setCapabilities(options.can ?? ["pull.fix", "link.open"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  store.github = wire(options.list ?? [red(12), red(13, { tries: 2, reason: "tries_spent" })]);
  const shelf = new TestElement("div", page.fake);
  shelf.setAttribute("id", "toasts");
  shelf.setAttribute("popover", "manual");
  const away = new TestElement("h1", page.fake);
  away.setAttribute("tabindex", "-1");
  const pulls = createRedPulls(store, { phone: options.phone === true, away: () => away as unknown as HTMLElement });
  const root = pulls.list as unknown as TestElement;
  page.body.append(shelf, away, root);
  pulls.render();
  stops.push(store.subscribe(pulls.render));
  return { store, pulls, root, shelf };
}

const button = (root: TestElement, text: string) => root.find("button").find((candidate) => candidate.textContent === text)!;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });

test("each card shows the title, the pull request, the reason, Fix it and Open in browser", () => {
  const { root, pulls } = open();

  assert.equal(pulls.render(), 2);
  const [first, second] = root.find("li");
  for (const part of ["Pull 12", "acme/shop#12", "Checks failing", "Fix it", "Open in browser"]) assert.ok(first!.textContent.includes(part), part);
  assert.ok(second!.textContent.includes("2 fixes failed"));
  assert.equal(button(first!, "Fix it").className, "primary");
});

test("with no red pull request there is no card", () => {
  const { pulls, root } = open({ list: [] });

  assert.equal(pulls.render(), 0);
  assert.equal(root.find("li").length, 0);
});

test("Fix it is busy while it runs, sends pull.fix once, then the card goes and a toast links the goal", async () => {
  const { root, store, shelf } = open();
  let release = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));

  button(root.find("li")[0]!, "Fix it").fire("click");
  const busy = button(root.find("li")[0]!, "Fixing…");
  assert.equal(busy.getAttribute("aria-disabled"), "true");
  busy.fire("click");
  release();
  await page.settle();

  assert.deepEqual(sent(), [{ type: "pull.fix", payload: { address: "https://github.com/acme/shop/pull/12" } }]);
  assert.equal(root.find("li").length, 1);
  assert.equal(store.github!.red.length, 1);
  assert.ok(shelf.textContent.includes("Fix started for acme/shop#12."));
  button(shelf, "Open goal").fire("click");
  assert.equal(window.location.hash, "#/goals/g7");
});

test("on the phone the toast opens the phone's goal page", async () => {
  const { root, shelf } = open({ phone: true });

  button(root, "Fix it").fire("click");
  await page.settle();
  button(shelf, "Open goal").fire("click");

  assert.equal(window.location.hash, "#/goal/g7");
});

test("a refusal shows on its card and the next press sends again with the same key", async () => {
  const { root, shelf } = open({ command: () => ({ status: 409, body: { error: { code: "conflict", message: "no project has this repository" } } }) });

  button(root.find("li")[0]!, "Fix it").fire("click");
  await page.settle();

  const [first, second] = root.find("li");
  const alert = first!.find("p").find((node) => node.getAttribute("role") === "alert")!;
  assert.equal(alert.textContent, "Not fixed. No project has this repository.");
  assert.equal(second!.textContent.includes("Not fixed"), false);
  assert.equal(shelf.textContent, "");
  button(first!, "Fix it").fire("click");
  await page.settle();
  const keys = page.commands().map((call) => call.key);
  assert.equal(keys[0], keys[1]);
});

test("Fix it is off when the engine cannot fix", () => {
  const { root } = open({ can: [] });

  assert.equal((button(root, "Fix it") as TestElement & { disabled: boolean }).disabled, true);
});

test("on the Mac Open in browser asks the engine to open the pull request", async () => {
  const { root } = open();

  button(root.find("li")[0]!, "Open in browser").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "link.open", payload: { url: "https://github.com/acme/shop/pull/12" } }]);
});

test("on the phone Open in browser is a link that opens on the phone", () => {
  const { root } = open({ phone: true });

  const link = root.find("a")[0]!;
  assert.equal(link.textContent, "Open in browser");
  assert.equal(link.getAttribute("href"), "https://github.com/acme/shop/pull/12");
  assert.equal(link.getAttribute("target"), "_blank");
});

test("busy and the refusal survive leaving the page", async () => {
  const { root, store } = open({ command: () => ({ status: 409, body: { error: { code: "conflict", message: "no project has this repository" } } }) });
  let release = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));
  button(root.find("li")[0]!, "Fix it").fire("click");
  const again = createRedPulls(store, { phone: false, away: () => root as unknown as HTMLElement });
  again.render();
  assert.ok((again.list as unknown as TestElement).textContent.includes("Fixing…"));
  release();
  await page.settle();
  const later = createRedPulls(store, { phone: false, away: () => root as unknown as HTMLElement });
  later.render();

  assert.ok((later.list as unknown as TestElement).textContent.includes("Not fixed."));
});

test("a card that went away and came back gets a new key", async () => {
  let fails = true;
  const { root, store } = open({ command: () => (fails ? { status: 500, body: { error: { code: "internal", message: "lost" } } } : { status: 200, body: { accepted: true, result: { id: "g7" } } }) });
  button(root.find("li")[0]!, "Fix it").fire("click");
  await page.settle();
  const [gone, ...rest] = store.github!.red;

  page.answers["/api/v1/snapshot/github"] = () => ({ status: 200, body: wire(rest) });
  store.setCapabilities(["pull.fix", "snapshot.github"]);
  await store.refreshGithub();
  page.answers["/api/v1/snapshot/github"] = () => ({ status: 200, body: wire([gone!, ...rest]) });
  await store.refreshGithub();
  fails = false;
  button(root.find("li")[0]!, "Fix it").fire("click");
  await page.settle();

  const keys = page.commands().map((call) => call.key);
  assert.equal(keys.length, 2);
  assert.notEqual(keys[0], keys[1]);
});

test("the accessible names start with the words on the buttons", () => {
  const { root } = open();

  assert.equal(button(root, "Fix it").getAttribute("aria-label"), "Fix it, acme/shop#12");
  assert.equal(button(root, "Open in browser").getAttribute("aria-label"), "Open in browser, acme/shop#12");
});

test("a card for unfinished checks has the same two buttons", () => {
  const { root } = open({ list: [red(12, { reason: "not_finished" })] });

  const [card] = root.find("li");
  for (const part of ["Checks not finished", "Fix it", "Open in browser"]) assert.ok(card!.textContent.includes(part), part);
});
