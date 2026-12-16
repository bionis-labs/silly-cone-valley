import assert from "node:assert/strict";
import { afterEach, test } from "node:test";

import { parseConfirmation, type Confirmation } from "../confirmmodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { confirmationWire, longRequest } from "../testing/confirmkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { openConfirmation, type Settled } from "./confirmdialog.ts";

const page = installPage();

type Watcher = { callback: (entries: { isIntersecting: boolean; intersectionRatio: number }[]) => void; options: { threshold: number[]; root: unknown }; disconnected: boolean };
const watchers: Watcher[] = [];

function stubObserver() {
  watchers.length = 0;
  (globalThis as { IntersectionObserver?: unknown }).IntersectionObserver = class {
    private readonly watcher: Watcher;
    constructor(callback: Watcher["callback"], options: Watcher["options"]) {
      this.watcher = { callback, options, disconnected: false };
      watchers.push(this.watcher);
    }
    observe() {}
    disconnect() {
      this.watcher.disconnected = true;
    }
  };
}

afterEach(() => {
  delete (globalThis as { IntersectionObserver?: unknown }).IntersectionObserver;
});

function storeWith(answers: Record<string, () => { status: number; body: unknown }> = {}) {
  page.reset({ "/api/v1/snapshot/confirmations": () => ({ status: 200, body: { as_of_seq: 1, open: [], recent: [] } }), ...answers });
  const store = new Store();
  store.now = () => Date.parse("2026-12-08T14:30:00Z");
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  return store;
}

const make = (extra: Parameters<typeof confirmationWire>[0] = {}): Confirmation => parseConfirmation(confirmationWire(extra)) as Confirmation;
const dialogNode = () => page.body.find("dialog")[0];
const buttonOf = (label: string) => dialogNode().find("button").find((node) => node.textContent === label) as TestElement & { disabled: boolean };
const opener = () => new TestElement("button", page.fake);
const settle = () => page.settle();

test("a request that is only the engine's sentence shows it and enables Allow at once", async () => {
  stubObserver();
  const store = storeWith();
  const from = opener();
  void openConfirmation(store, make({ text: "Push the goal \"Add a cache\"." }), from as unknown as HTMLElement);

  const node = dialogNode();
  assert.ok(node.open);
  assert.equal(node.getAttribute("aria-labelledby"), node.find("h2")[0].id);
  assert.equal(node.find("h2")[0].textContent, "Confirm before it runs");
  assert.ok(node.textContent.includes("Push the goal \"Add a cache\"."));
  assert.equal(buttonOf("Allow").disabled, false);
  assert.equal(buttonOf("Deny").disabled, false);
  assert.equal(node.find("div").filter((div) => div.className.includes("confirm-box")).length, 0);
  assert.equal(watchers.length, 0);
  assert.equal(page.fake.activeElement, node.find("h2")[0], "focus starts on the heading, never on a button");
});

test("a request with a body is a labelled box with its size, the end marker after the text, and Allow waits for the end", async () => {
  stubObserver();
  const store = storeWith();
  void openConfirmation(store, make({ text: longRequest(95) }), opener() as unknown as HTMLElement);

  const node = dialogNode();
  const box = node.find("div").find((div) => div.className.includes("confirm-box"))!;
  assert.equal(box.getAttribute("tabindex"), "0");
  assert.equal(box.getAttribute("role"), "region");
  const caption = node.byId(box.getAttribute("aria-labelledby")!)!;
  assert.match(caption.textContent, /^[\d\u00a0]+ characters, 95 lines$/);
  const kids = box.children as TestElement[];
  assert.equal(kids.at(-1)!.textContent, "End of the request");
  assert.ok(box.textContent.indexOf("line 95 of the request") < box.textContent.indexOf("End of the request"));
  assert.ok(node.textContent.startsWith("Confirm before it runs"));
  assert.ok(node.textContent.includes("Push 3 branches."));
  assert.equal(buttonOf("Allow").disabled, true);
  assert.equal(buttonOf("Deny").disabled, false);
  const hint = node.byId(buttonOf("Allow").getAttribute("aria-describedby")!)!;
  assert.equal(hint.textContent, "Scroll to the end of the request to allow it");
  assert.equal(watchers.length, 1);
  assert.deepEqual(watchers[0].options.threshold, [0.99, 1], "a box whose zoom leaves the end a hair short of whole still reports it");

  watchers[0].callback([{ isIntersecting: true, intersectionRatio: 0.4 }]);
  assert.equal(buttonOf("Allow").disabled, true, "a half-visible end does not count");
  watchers[0].callback([{ isIntersecting: true, intersectionRatio: 0.995 }]);
  assert.equal(buttonOf("Allow").disabled, false);
  assert.equal(buttonOf("Allow").getAttribute("aria-describedby"), null);
  assert.equal(hint.hidden, true);
  assert.equal(watchers[0].disconnected, true);
});

test("a box that already fits enables Allow when the observer first reports the end", async () => {
  stubObserver();
  const store = storeWith();
  void openConfirmation(store, make({ text: longRequest(2) }), opener() as unknown as HTMLElement);
  assert.equal(buttonOf("Allow").disabled, true);
  watchers[0].callback([{ isIntersecting: true, intersectionRatio: 1 }]);
  assert.equal(buttonOf("Allow").disabled, false);
});

test("right-to-left runs are isolated in bdi and hostile marks stay literal text", async () => {
  stubObserver();
  const store = storeWith();
  const text = "Edit the checks.\nrun שלום עולם then <U+202E>evil";
  void openConfirmation(store, make({ text }), opener() as unknown as HTMLElement);

  const box = dialogNode().find("div").find((div) => div.className.includes("confirm-box"))!;
  assert.deepEqual(box.find("bdi").map((node) => node.textContent), ["שלום עולם"]);
  assert.ok(box.textContent.includes("run שלום עולם then <U+202E>evil"));
});

test("Enter on Allow never allows, and Allow is only a click", async () => {
  stubObserver();
  const store = storeWith({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });
  void openConfirmation(store, make(), opener() as unknown as HTMLElement);

  const event = buttonOf("Allow").fire("keydown", { key: "Enter" });
  await settle();
  assert.equal(event.defaultPrevented, true);
  assert.equal(page.commands().length, 0);
  const space = buttonOf("Allow").fire("keydown", { key: " " });
  assert.equal(space.defaultPrevented, false);
});

test("Escape closes the dialog without deciding, resolves as left and puts the focus back on the opener", async () => {
  stubObserver();
  const store = storeWith();
  const from = opener();
  let settled: Settled | null = null;
  void openConfirmation(store, make(), from as unknown as HTMLElement).then((result) => (settled = result));

  dialogNode().close();
  await settle();
  assert.deepEqual(settled, { kind: "left" });
  assert.equal(page.commands().length, 0);
  assert.equal(page.body.find("dialog").length, 0);
  assert.equal(page.fake.activeElement, from);
});

test("Escape gives the focus back to an opener its caller kept disabled until the dialog settled", async () => {
  stubObserver();
  const store = storeWith();
  const from = opener();
  from.disabled = true;
  void openConfirmation(store, make(), from as unknown as HTMLElement).then(() => {
    from.disabled = false;
  });

  dialogNode().close();
  await settle();
  assert.equal(page.fake.activeElement, from);
});

test("Allow sends confirmation.decide and resolves with the inner command's own result", async () => {
  stubObserver();
  const store = storeWith({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { note: "pushed" } } }) });
  const from = opener();
  let settled: Settled | null = null;
  void openConfirmation(store, make(), from as unknown as HTMLElement).then((result) => (settled = result));

  buttonOf("Allow").fire("click");
  await settle();
  assert.deepEqual(settled, { kind: "allowed", result: { note: "pushed" } });
  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "confirmation.decide", payload: { confirmation_id: "c1", decision: "allow" } }]);
  assert.equal(page.body.find("dialog").length, 0);
  assert.equal(page.fake.activeElement, from);
  assert.equal(page.region.textContent, "Allowed.");
});

function pageWithHeading() {
  const main = new TestElement("main", page.fake);
  main.setAttribute("id", "main");
  const title = new TestElement("h1", page.fake);
  title.setAttribute("tabindex", "-1");
  main.append(title);
  page.body.append(main);
  return { main, title };
}

function openCardIn(main: TestElement, id: string) {
  const heading = new TestElement("h2", page.fake);
  heading.setAttribute("id", `${id}-h`);
  heading.setAttribute("tabindex", "-1");
  const card = new TestElement("section", page.fake);
  card.setAttribute("data-confirmation", id);
  card.setAttribute("aria-labelledby", `${id}-h`);
  card.dataset.state = "open";
  card.append(heading);
  main.append(card);
  return heading;
}

test("after Allow, an opener its caller keeps disabled gives the focus to the next open confirmation's heading", async () => {
  stubObserver();
  const store = storeWith({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { note: "pushed" } } }) });
  const { main } = pageWithHeading();
  const next = openCardIn(main, "c2");
  const from = opener();
  from.disabled = true;
  void openConfirmation(store, make(), from as unknown as HTMLElement);

  buttonOf("Allow").fire("click");
  await settle();
  assert.equal(page.fake.activeElement, next);
});

test("after Allow with nothing else open, the focus goes to the page's heading, never to nothing", async () => {
  stubObserver();
  const store = storeWith({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { note: "pushed" } } }) });
  const { title } = pageWithHeading();
  const from = opener();
  page.body.append(from);
  void openConfirmation(store, make(), from as unknown as HTMLElement);
  from.remove();

  buttonOf("Allow").fire("click");
  await settle();
  assert.equal(page.fake.activeElement, title);
});

test("on the phone page, whose main is not #main, the focus still lands on the screen's heading", async () => {
  stubObserver();
  const store = storeWith({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { note: "pushed" } } }) });
  const main = new TestElement("main", page.fake);
  main.setAttribute("id", "mobile");
  const screen = new TestElement("section", page.fake);
  const title = new TestElement("h1", page.fake);
  title.setAttribute("tabindex", "-1");
  screen.append(title);
  main.append(screen);
  page.body.append(main);
  const from = opener();
  page.body.append(from);
  void openConfirmation(store, make(), from as unknown as HTMLElement);
  from.remove();

  buttonOf("Allow").fire("click");
  await settle();
  assert.equal(page.fake.activeElement, title);
});

test("a view that already placed the focus after the dialog closed keeps it", async () => {
  stubObserver();
  const store = storeWith({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { note: "pushed" } } }) });
  pageWithHeading();
  const placed = new TestElement("button", page.fake);
  page.body.append(placed);
  const from = opener();
  from.disabled = true;
  void openConfirmation(store, make(), from as unknown as HTMLElement).then(() => placed.focus());

  buttonOf("Allow").fire("click");
  await settle();
  assert.equal(page.fake.activeElement, placed);
});

test("Deny sends deny, runs nothing and resolves as denied", async () => {
  stubObserver();
  const store = storeWith({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: confirmationWire({ state: "denied" }) } }) });
  let settled: Settled | null = null;
  void openConfirmation(store, make({ text: longRequest(60) }), opener() as unknown as HTMLElement).then((result) => (settled = result));

  assert.equal(buttonOf("Deny").disabled, false, "Deny never waits for the end");
  buttonOf("Deny").fire("click");
  await settle();
  assert.deepEqual(settled, { kind: "denied" });
  assert.deepEqual(JSON.parse(page.commands()[0].body).payload, { confirmation_id: "c1", decision: "deny" });
  assert.equal(page.region.textContent, "Denied.");
});

test("a refused Allow shows the engine's sentence beside the buttons and leaves the dialog open", async () => {
  stubObserver();
  const store = storeWith({ "/api/v1/commands": () => ({ status: 409, body: { error: { code: "conflict", message: "The goal moved on. Nothing was pushed." } } }) });
  void openConfirmation(store, make(), opener() as unknown as HTMLElement);

  buttonOf("Allow").fire("click");
  await settle();
  const alert = dialogNode().find("p").find((node) => node.getAttribute("role") === "alert")!;
  assert.equal(alert.textContent, "The goal moved on. Nothing was pushed.");
  assert.equal(alert.hidden, false);
  assert.ok(dialogNode().open);
  assert.equal(buttonOf("Deny").disabled, false);
});

test("decided somewhere else, the dialog collapses to one line with a Close button", async () => {
  stubObserver();
  const store = storeWith();
  let settled: Settled | null = null;
  void openConfirmation(store, make(), opener() as unknown as HTMLElement).then((result) => (settled = result));

  store.confirmations = { asOfSeq: 2, open: [], recent: [make({ state: "allowed", outcome: "ok" })] };
  store.confirmationSettled(make({ state: "allowed", outcome: "ok" }));
  assert.ok(dialogNode().textContent.includes("Allowed and it ran"));
  assert.equal(dialogNode().find("button").map((node) => node.textContent).join("|"), "Close");
  buttonOf("Close").fire("click");
  await settle();
  assert.deepEqual(settled, { kind: "left" });
});

test("the persona's name shows as who asked, and the time of asking", async () => {
  stubObserver();
  const store = storeWith();
  void openConfirmation(store, make({ persona_id: "dinesh", approval_id: "a1" }), opener() as unknown as HTMLElement);
  const meta = dialogNode().find("p").find((node) => node.className === "ask-meta")!;
  assert.ok(meta.textContent.includes("asked by Dinesh"));
  assert.equal(meta.find("time").length, 1);
});
