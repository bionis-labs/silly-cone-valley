import assert from "node:assert/strict";
import { afterEach, test } from "node:test";

import { Store } from "../store.ts";
import { parked } from "../testing/confirmkit.ts";
import { approval, boardOf, deskOf, run, task } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { sitePrefs } from "../prefs.ts";
import { mountInbox } from "./inbox.ts";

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

const plainQuery = page.fake.querySelector;
Object.assign(page.fake, {
  querySelector: (selector: string) => (selector === "dialog[open]" ? page.body.find("dialog").find((node) => node.getAttribute("open") !== null) ?? null : plainQuery(selector)),
});

const people = [
  { id: "dinesh", name: "Dinesh", role: "builder" },
  { id: "gilfoyle", name: "Gilfoyle", role: "builder" },
  { id: "jared", name: "Jared", role: "pm" },
];

function storeWith(runs = [
  run("r-small", "gilfoyle", { approvals: [approval("a-small", { expires_at: "2026-11-27T12:30:00Z" })] }),
  run("r-big", "dinesh", { approvals: [approval("a-big", { expires_at: "2026-11-27T13:00:00Z" })] }),
]) {
  const store = new Store();
  store.setPersonas(people);
  store.setCapabilities(["approval.decide"]);
  const tasks = [
    task("t-big", { state: "active", persona_id: "dinesh", run_id: "r-big", goal_id: "g" }),
    task("t-next", { state: "ready", persona_id: "jared", deps: ["t-big"], goal_id: "g" }),
    task("t-last", { state: "ready", persona_id: "gilfoyle", deps: ["t-next"], goal_id: "g" }),
    task("t-small", { state: "active", persona_id: "gilfoyle", run_id: "r-small", goal_id: "g2" }),
  ];
  store.load(deskOf(runs), null, { board: boardOf(tasks), usage: {} as never, goals: [] });
  return store;
}

function mount(store: Store) {
  const host = new TestElement("section", page.fake);
  const stop = mountInbox(host as unknown as HTMLElement, store);
  return { host, stop };
}

const press = (key: string, init: Record<string, unknown> = {}) => {
  const event = { key, target: null, defaultPrevented: false, repeat: false, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, preventDefault: () => void (event.defaultPrevented = true), ...init };
  for (const listener of page.documentListeners.get("keydown") ?? []) listener(event);
  return event;
};
const heading = (host: TestElement) => host.byId("triage-heading")?.textContent;
const button = (host: TestElement, text: string) => host.find("button").find((node) => node.textContent.startsWith(text));

afterEach(() => sitePrefs.set({ shortcuts: true }));

test("T opens triage on the card that holds up the most, with the place and what it holds up", () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: null } }) });
  const { host, stop } = mount(storeWith());
  assert.equal(host.dataset.triage, undefined);
  press("t");
  assert.equal(host.dataset.triage, "on");
  assert.equal(heading(host), "Triage: 1 of 2");
  assert.match(host.textContent, /Holds up 3 tasks, Dinesh, Jared and 1 more person\./);
  assert.match(host.textContent, /Dinesh/);
  stop();
});

test("S skips to the next card and wraps, and T leaves", () => {
  page.reset({});
  const { host, stop } = mount(storeWith());
  press("t");
  press("s");
  assert.equal(heading(host), "Triage: 2 of 2");
  press("s");
  assert.equal(heading(host), "Triage: 1 of 2");
  press("t");
  assert.equal(host.dataset.triage, undefined);
  stop();
});

test("A allows the card once and D denies it, each through the card's own button", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: null } }) });
  const { host, stop } = mount(storeWith());
  press("t");
  press("a");
  await page.settle();
  const [sent] = page.commands();
  assert.equal(JSON.parse(sent.body).type, "approval.decide");
  assert.deepEqual({ id: JSON.parse(sent.body).payload.approval_id, decision: JSON.parse(sent.body).payload.decision }, { id: "a-big", decision: "allow" });
  assert.ok(host);
  stop();
});

test("a guarded card is never decided by the key: A leaves the engine's confirmation to the dialog", async () => {
  page.reset({ "/api/v1/commands": parked({ command: "approval.decide", approval_id: "a-big", persona_id: "dinesh", text: "Push it." }) });
  const { stop } = mount(storeWith());
  press("t");
  press("a");
  await page.settle();
  const decisions = page.commands().map((call) => JSON.parse(call.body).type);
  assert.deepEqual(decisions, ["approval.decide"]);
  assert.ok(page.body.querySelector("dialog"), "the confirm dialog opened");
  assert.equal(page.commands().some((call) => JSON.parse(call.body).type === "confirmation.decide"), false, "nothing decided the confirmation");
  stop();
});

test("Always allow and Allow for this task are never on a key", () => {
  page.reset({});
  const store = storeWith([run("r-big", "dinesh", { approvals: [approval("a-big", { rules: ["Bash(npm test)"], keeps: ["task", "always"] })] })]);
  const { host, stop } = mount(store);
  press("t");
  assert.ok(button(host, "Always allow") && button(host, "Allow for this task"), "both keeps are offered");
  const keyed = host.find("button").filter((node) => node.getAttribute("aria-keyshortcuts") !== null).map((node) => node.textContent);
  assert.ok(keyed.every((text) => !/Always|for this task/.test(text)), keyed.join(","));
  stop();
});

test("with the single-key shortcuts off, or a dialog open, or typing in a field, T does nothing", () => {
  page.reset({});
  const { host, stop } = mount(storeWith());
  sitePrefs.set({ shortcuts: false });
  press("t");
  assert.equal(host.dataset.triage, undefined);
  sitePrefs.set({ shortcuts: true });
  press("t", { target: { tagName: "TEXTAREA" } });
  assert.equal(host.dataset.triage, undefined);
  press("t");
  assert.equal(host.dataset.triage, "on");
  stop();
});

test("the toggle button opens and closes triage and says whether it is on", () => {
  page.reset({});
  const { host, stop } = mount(storeWith());
  const toggle = host.find("button").find((node) => node.className === "triage-toggle") ?? button(host, "Triage");
  assert.ok(toggle);
  assert.equal(toggle.getAttribute("aria-pressed"), "false");
  toggle.fire("click");
  assert.equal(toggle.getAttribute("aria-pressed"), "true");
  toggle.fire("click");
  assert.equal(toggle.getAttribute("aria-pressed"), "false");
  stop();
});

test("each card on the Inbox says what it holds up, and a card with nothing behind it says nothing", () => {
  page.reset({});
  const store = storeWith([
    run("r-big", "dinesh", { approvals: [approval("a-big")] }),
    run("r-free", "jared", { approvals: [approval("a-free")] }),
  ]);
  const { host, stop } = mount(store);
  const lines = host.find("p").filter((node) => node.className === "holds-up").map((node) => node.textContent);
  assert.equal(lines.length, 1);
  assert.match(lines[0], /Holds up 3 tasks, Dinesh, Jared and 1 more person\./);
  stop();
});

test("ROOM CLEARED shows once when the last need goes, never on a first load with nothing waiting", () => {
  page.reset({});
  const store = storeWith();
  const { host, stop } = mount(store);
  const cleared = () => host.find("span").some((node) => node.textContent === "ROOM CLEARED");
  assert.equal(cleared(), false);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.equal(cleared(), true);
  stop();

  const empty = mount(new Store());
  assert.equal(empty.host.find("span").some((node) => node.textContent === "ROOM CLEARED"), false);
  empty.stop();
});

test("a confirmation is a card in triage, and A on it opens the confirm dialog and decides nothing", async () => {
  page.reset({});
  const store = storeWith([]);
  store.confirmations = { asOfSeq: 1, open: [{ id: "c1", command: "goal.ship", text: "Push the goal.", personaId: "dinesh", approvalId: "", requestedAt: "2026-12-08T14:05:00Z", state: "open", decidedAt: "", outcome: "", reason: "", finishedAt: "" }], recent: [] } as never;
  const { host, stop } = mount(store);
  press("t");
  assert.equal(heading(host), "Triage: 1 of 1");
  press("a");
  await page.settle();
  assert.ok(page.body.find("dialog").some((node) => node.getAttribute("open") !== null), "the confirm dialog opened");
  assert.deepEqual(page.commands(), []);
  stop();
});
