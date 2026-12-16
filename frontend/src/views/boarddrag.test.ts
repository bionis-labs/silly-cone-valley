import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Task } from "../api.ts";
import type { Rect } from "../boarddrag.ts";
import { holdMs, slop } from "../boarddrag.ts";
import { stages } from "../board.ts";
import type { Prefs } from "../prefs.ts";
import { Store } from "../store.ts";
import { boardOf, run, task as blankTask, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { parked } from "../testing/confirmkit.ts";
import { memoryPrefs } from "../testing/prefskit.ts";
import { TestElement } from "../testing/testdom.ts";
import type { DragEnv } from "./boarddrag.ts";
import { mountTasks } from "./tasks.ts";

const page = installPage();

const roster = team("dinesh\tDinesh\tbuilder\nbighead\tBig Head\tbuilder\ngilfoyle\tGilfoyle\treviewer");

const t = (id: string, state: Task["state"], extra: Partial<Task> = {}) => blankTask(id, { state, title: id, objective: "o", criteria: [{ id: "c1", text: "x" }], ...extra });

type Listener = (event: Record<string, unknown>) => void;

class DomRectLike implements Rect {
  readonly #box: Rect;

  constructor(box: Rect) {
    this.#box = box;
  }

  get left(): number {
    return this.#box.left;
  }

  get top(): number {
    return this.#box.top;
  }

  get right(): number {
    return this.#box.right;
  }

  get bottom(): number {
    return this.#box.bottom;
  }
}

function kit(host: () => TestElement) {
  const listeners = new Map<string, Set<Listener>>();
  const body = new TestElement("body", page.fake);
  const timers: { run: () => void; ms: number; live: boolean }[] = [];
  const frames: { run: () => void; live: boolean }[] = [];
  const scrolled: number[] = [];
  const view = { height: 800, canScroll: true, hidden: false, offerTop: 730, below: 0 };
  const columnNodes = () => host().find("section").filter((node) => node.className === "column");
  const rectOf = (node: TestElement): Rect => {
    if (node.className === "drop-strip") return { left: 0, top: view.offerTop - 12, right: 1000, bottom: view.offerTop + 72 };
    if (node.className === "drop-target") {
      const left = node.getAttribute("data-offer") === "deferred" ? 200 : 420;
      return { left, top: view.offerTop, right: left + 200, bottom: view.offerTop + 60 };
    }
    const columns = columnNodes();
    const at = columns.indexOf(node);
    if (at >= 0) {
      const left = (at % 7) * 100;
      const top = Math.floor(at / 7) * 1000 + (at % 7 >= 2 ? view.below : 0);
      return { left, top, right: left + 90, bottom: top + 600 };
    }
    const owner = columns.findIndex((column) => column.contains(node));
    if (owner < 0) return { left: 0, top: 0, right: 0, bottom: 0 };
    const left = (owner % 7) * 100 + 5;
    const top = Math.floor(owner / 7) * 1000 + 40 + 60 * columns[owner].find("li").filter((li) => li.className === "board-card").indexOf(node);
    return { left, top, right: left + 80, bottom: top + 50 };
  };
  const env: DragEnv = {
    on: (type, listener) => {
      const set = listeners.get(type) ?? new Set<Listener>();
      listeners.set(type, set);
      const wrapped = listener as unknown as Listener;
      set.add(wrapped);
      return () => void set.delete(wrapped);
    },
    body: () => body as unknown as HTMLElement,
    rectOf: (node) => new DomRectLike(rectOf(node as unknown as TestElement)),
    viewportHeight: () => view.height,
    scrollBy: (dy) => {
      scrolled.push(dy);
      if (view.canScroll) view.below -= dy;
      return view.canScroll;
    },
    hidden: () => view.hidden,
    later: (run, ms) => {
      const timer = { run, ms, live: true };
      timers.push(timer);
      return () => void (timer.live = false);
    },
    frame: (run) => {
      const frame = { run, live: true };
      frames.push(frame);
      return () => void (frame.live = false);
    },
  };
  return {
    env,
    body,
    scrolled,
    view,
    fire(type: string, init: Record<string, unknown> = {}) {
      const event: Record<string, unknown> = { type, defaultPrevented: false, preventDefault: () => void (event.defaultPrevented = true), stopPropagation: () => void (event.propagationStopped = true), ...init };
      for (const listener of [...(listeners.get(type) ?? [])]) listener(event);
      return event;
    },
    live: () => [...listeners.values()].reduce((sum, set) => sum + set.size, 0),
    liveTimers: () => timers.filter((timer) => timer.live),
    liveFrames: () => frames.filter((frame) => frame.live),
    flushTimers(ms?: number) {
      for (const timer of timers.filter((candidate) => candidate.live && (ms === undefined || candidate.ms === ms))) {
        timer.live = false;
        timer.run();
      }
    },
    runFrame() {
      const next = frames.find((frame) => frame.live);
      if (next === undefined) return false;
      next.live = false;
      next.run();
      return true;
    },
    ghosts: () => body.children.filter((child): child is TestElement => child instanceof TestElement && child.className === "drag-ghost"),
  };
}

function open(tasks: Task[], prefs: Partial<Prefs> = {}, answers: Record<string, () => { status: number; body: unknown }> = {}, host = new TestElement("section", page.fake)) {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { result: {} } }), ...answers });
  const store = new Store();
  store.setPersonas(roster);
  store.setCapabilities(["task.create"]);
  store.board = boardOf(tasks);
  store.goals = [];
  const drag = kit(() => host);
  const stop = mountTasks(host as unknown as HTMLElement, store, memoryPrefs(prefs).prefs, drag.env);
  return { store, host, stop, drag };
}

type Host = TestElement;
const card = (host: Host, id: string) => host.byId(`card-${id}`)!;
const item = (host: Host, id: string) => card(host, id).parent!;
const moveButton = (host: Host, id: string) => host.byId(`move-${id}`)!;
const dialog = (host: Host) => host.find("dialog")[0];
const boardNode = (host: Host) => host.find("div").find((node) => node.className === "board" || node.className === "board-groups")!;
const column = (host: Host, name: string) => host.find("section").find((node) => node.className === "column" && node.getAttribute("aria-label") === name)!;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, string> });
const said = () => page.region.textContent;
const problem = (host: Host) => host.byId("board-problem")!;
const center = (rect: Rect) => ({ x: (rect.left + rect.right) / 2, y: (rect.top + rect.bottom) / 2 });
const stageIndex = (title: string) => stages.filter((stage) => stage.id !== "off").findIndex((stage) => stage.title === title);
const into = (title: string, group = 0) => ({ x: stageIndex(title) * 100 + 45, y: group * 1000 + 300 });

function pointer(init: Record<string, unknown> = {}) {
  return { pointerId: 1, pointerType: "mouse", isPrimary: true, button: 0, buttons: 1, ...init };
}

function grab(host: Host, drag: ReturnType<typeof kit>, id: string, init: Record<string, unknown> = {}, via: TestElement = card(host, id)) {
  const owner = item(host, id);
  const start = center(drag.env.rectOf(owner as never));
  owner.fire("pointerdown", { ...pointer(init), clientX: start.x, clientY: start.y, target: via });
  return start;
}

const moveTo = (drag: ReturnType<typeof kit>, at: { x: number; y: number }, init: Record<string, unknown> = {}) => drag.fire("pointermove", { ...pointer(init), clientX: at.x, clientY: at.y });
const letGo = (drag: ReturnType<typeof kit>, at: { x: number; y: number }, init: Record<string, unknown> = {}) => drag.fire("pointerup", { ...pointer(init), buttons: 0, clientX: at.x, clientY: at.y });

async function drop(host: Host, drag: ReturnType<typeof kit>, id: string, title: string, group = 0) {
  const start = grab(host, drag, id);
  moveTo(drag, { x: start.x + 40, y: start.y });
  moveTo(drag, into(title, group));
  letGo(drag, into(title, group));
  await page.settle();
}

const clean = (drag: ReturnType<typeof kit>, host: Host) => {
  assert.equal(drag.live(), 0, "no listener is left on the document");
  assert.deepEqual([...host.listeners].filter(([, listeners]) => listeners.length > 0).map(([type]) => type), [], "nothing is left on the page element");
  assert.equal(drag.ghosts().length, 0, "no ghost is left");
  assert.equal(drag.body.getAttribute("data-board-dragging"), null);
  assert.equal(drag.liveTimers().filter((timer) => timer.ms !== 0).length, 0, "no hold timer is left");
  assert.equal(drag.liveFrames().length, 0, "no frame is left");
};

test("a press that barely moves is a click: no ghost, no listener left, no command, and the click goes through", () => {
  const { host, drag, stop } = open([t("a", "draft")]);

  grab(host, drag, "a");
  assert.ok(drag.live() > 0, "listening while the press is down");
  moveTo(drag, { x: center(drag.env.rectOf(item(host, "a") as never)).x + slop.mouse - 1, y: center(drag.env.rectOf(item(host, "a") as never)).y });
  assert.equal(drag.ghosts().length, 0);
  letGo(drag, into("Planning"));
  const click = { defaultPrevented: false, preventDefault: () => void (click.defaultPrevented = true), stopPropagation() {} };
  boardNode(host).fire("click", click);
  assert.ok(!click.defaultPrevented, "the link still opens the task");
  assert.equal(sent().length, 0);
  clean(drag, host);
  stop();
});

test("the Move to button, a second button and a second finger do not start a drag", () => {
  const { host, drag, stop } = open([t("a", "draft")]);

  grab(host, drag, "a", {}, moveButton(host, "a"));
  assert.equal(drag.live(), 0, "a press on Move to is left to the button");
  grab(host, drag, "a", { button: 2 });
  assert.equal(drag.live(), 0);
  grab(host, drag, "a", { isPrimary: false });
  assert.equal(drag.live(), 0);
  stop();
});

test("while a card is dragged the real card stays and dims, a ghost follows the pointer, and every column says what a drop would do", async () => {
  const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" }), t("b", "verified")]);

  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  await page.settle();

  assert.equal(item(host, "a").getAttribute("data-dragging"), "");
  assert.ok(card(host, "a").parent === item(host, "a"), "the real card has not moved");
  assert.equal(drag.body.getAttribute("data-board-dragging"), "");
  assert.equal(drag.ghosts().length, 1);
  const ghost = drag.ghosts()[0];
  assert.equal(ghost.getAttribute("aria-hidden"), "true");
  assert.equal(ghost.querySelectorAll().length, 0, "nothing in the ghost can take focus");
  assert.ok(ghost.textContent.startsWith("Rate limiter"));
  assert.equal(ghost.style.width, "80px");
  assert.equal(ghost.style.transform, `translate(${start.x + 40 - (start.x - drag.env.rectOf(item(host, "a") as never).left)}px, ${start.y - (start.y - drag.env.rectOf(item(host, "a") as never).top)}px)`);
  assert.equal(said(), "Dragging Rate limiter. Drop on a highlighted column, or on its own column to leave it. At the bottom of the screen: Defer and Cancel. Press Escape to put it back.");
  assert.deepEqual(
    stages.filter((stage) => stage.id !== "off").map((stage) => column(host, stage.title).getAttribute("data-drop")),
    ["refused", "home", "legal", "refused", "refused", "refused", "refused"],
  );
  stop();
});

test("a column under the ghost is marked over and the caption gives the reason for a refused one and the effect of a legal one", () => {
  const { host, drag, stop } = open([t("a", "ready")]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  const caption = () => drag.ghosts()[0].find("p")[0].textContent;
  const cardOf = () => drag.ghosts()[0].children[0] as TestElement;

  moveTo(drag, into("Working"));
  assert.equal(column(host, "Working").getAttribute("data-over"), "");
  assert.equal(caption(), "Drop to move to Working. You pick who works on it.");
  assert.equal(cardOf().getAttribute("data-verdict"), "legal");

  moveTo(drag, into("Done"));
  assert.equal(column(host, "Working").getAttribute("data-over"), null, "only one column is over");
  assert.equal(column(host, "Done").getAttribute("data-over"), "");
  assert.equal(caption(), "Done: It needs your approval to push, after every check passes.");
  assert.equal(cardOf().getAttribute("data-verdict"), "refused");

  moveTo(drag, into("Ready"));
  assert.equal(caption(), "Drop to leave it where it is.");
  moveTo(drag, { x: 95, y: 300 });
  assert.equal(caption(), "Drop on a highlighted column, or on its own column to leave it.");
  assert.equal(cardOf().getAttribute("data-verdict"), "none");
  stop();
});

test("dropping a draft on Ready sends task.ready, the same command the menu sends, and cleans up", async () => {
  const { host, drag, stop } = open([t("a", "draft", { title: "Rate limiter" })]);

  await drop(host, drag, "a", "Ready");

  assert.deepEqual(sent(), [{ type: "task.ready", payload: { task_id: "a" } }]);
  assert.equal(said(), "Moved Rate limiter to Ready.");
  assert.ok(!dialog(host).open);
  clean(drag, host);
  stop();
});

test("dropping a ready task on Working opens the persona picker, and nothing is sent until Start", async () => {
  const { store, host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);
  store.desk = { as_of_seq: 1, lane_paused: false, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, runtime: undefined as never, first_run: { state: "finished" }, owner: { look: null }, chip: false, max_live: 4, runs: [run("r1", "dinesh")] };

  await drop(host, drag, "a", "Working");

  assert.ok(dialog(host).open);
  assert.equal(dialog(host).find("h2")[0].textContent, "Who works on it?");
  const select = host.byId("move-persona")! as TestElement & { value: string };
  assert.deepEqual(select.find("option").map((option) => [option.textContent, option.attributes.has("disabled")]), [["Dinesh (busy)", true], ["Big Head", false]], "the same busy rule as the menu");
  assert.equal(sent().length, 0);

  host.byId("move-start")!.fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.start", payload: { task_id: "a", persona_id: "bighead" } }]);
  clean(drag, host);
  stop();
});

test("dropping a verified task on Done sends task.approve at once and shows the engine's confirmation, so a drop never ships by itself", async () => {
  const { host, drag, stop } = open([t("a", "verified", { title: "Rate limiter", commit: "abcdef1234567", branch: "scv/a" })], {}, { "/api/v1/commands": parked({ command: "task.approve", text: "Send scv/a to the remote." }) });

  await drop(host, drag, "a", "Done");

  assert.deepEqual(sent(), [{ type: "task.approve", payload: { task_id: "a" } }]);
  const asking = page.body.find("dialog")[0];
  assert.ok(asking.open);
  assert.ok(asking.textContent.includes("Send scv/a to the remote."));
  assert.ok(asking.find("button").some((node) => node.textContent === "Allow"));
  assert.ok(!dialog(host).open);
  stop();
});

test("a drop on a column the task cannot reach changes nothing, says why in the line and the live region, and puts the focus on the card", async () => {
  const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);

  await drop(host, drag, "a", "Done");

  assert.equal(sent().length, 0);
  assert.equal(problem(host).textContent, "Rate limiter can't move to Done. It needs your approval to push, after every check passes.");
  assert.equal(problem(host).hidden, false);
  assert.equal(said(), problem(host).textContent);
  assert.equal(page.fake.activeElement, card(host, "a"));
  assert.deepEqual(card(host, "a").focusOptions.at(-1), { preventScroll: true }, "the focus returns without scrolling the page");
  assert.ok(!dialog(host).open);
  clean(drag, host);
  stop();
});

test("a drop on Checking or on a column of another stage a persona owns is refused with the menu's own sentence", async () => {
  const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);

  await drop(host, drag, "a", "Checking");

  assert.equal(problem(host).textContent, "Rate limiter can't move to Checking. Checks start when a persona hands in work.");
  assert.equal(sent().length, 0);
  stop();
});

test("a drop on its own column, or on nothing, puts the card back and says where it stays", async () => {
  const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);

  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  letGo(drag, into("Ready"));
  await page.settle();
  assert.equal(said(), "Rate limiter stays in Ready.");
  assert.equal(sent().length, 0);
  assert.ok(problem(host).hidden);
  clean(drag, host);

  grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  letGo(drag, { x: 95, y: 300 });
  await page.settle();
  assert.equal(said(), "Rate limiter stays in Ready.");
  assert.equal(sent().length, 0);
  assert.equal(item(host, "a").getAttribute("data-dragging"), null, "the card is no longer dimmed");
  clean(drag, host);
  stop();
});

test("Escape puts the card back, the release afterwards does not open the task, and the next click is a click again", async () => {
  const { host, drag, stop } = open([t("a", "draft", { title: "Rate limiter" })]);
  const start = grab(host, drag, "a");
  moveTo(drag, into("Ready"));
  assert.equal(drag.ghosts().length, 1);

  const escape = drag.fire("keydown", { key: "Escape" });
  await page.settle();

  assert.ok(escape.defaultPrevented);
  assert.equal(drag.ghosts().length, 0);
  assert.equal(item(host, "a").getAttribute("data-dragging"), null);
  assert.equal(said(), "Rate limiter stays in Planning.");
  assert.equal(sent().length, 0);
  assert.equal(page.fake.activeElement, card(host, "a"));
  assert.ok(drag.live() > 0, "waiting only for the button to come up");

  letGo(drag, start);
  assert.equal(drag.live(), 0);
  const first = boardNode(host).fire("click", { stopPropagation() {} });
  assert.ok(first.defaultPrevented, "the click that ends the cancelled drag is swallowed");
  const second = boardNode(host).fire("click", { stopPropagation() {} });
  assert.ok(!second.defaultPrevented, "and only that one");
  stop();
});

test("a click that never comes is not swallowed forever: the guard clears itself on the next turn", () => {
  const { host, drag, stop } = open([t("a", "draft")]);
  grab(host, drag, "a");
  moveTo(drag, into("Ready"));
  letGo(drag, into("Planning"));

  drag.flushTimers(0);
  const click = boardNode(host).fire("click", { stopPropagation() {} });
  assert.ok(!click.defaultPrevented);
  stop();
});

test("a drop swallows the click that follows it, so the dragged card's link does not open", async () => {
  const { host, drag, stop } = open([t("a", "draft")]);
  await drop(host, drag, "a", "Ready");

  assert.ok(boardNode(host).fire("click", { stopPropagation() {} }).defaultPrevented);
  stop();
});

test("pointercancel and a lost capture end the drag with nothing sent, but a capture moved to the rebuilt card does not", async () => {
  const { host, drag, stop } = open([t("a", "draft", { title: "Rate limiter" })]);

  let start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  assert.ok((item(host, "a") as TestElement).hasPointerCapture(1), "the card holds the pointer while dragged");
  drag.fire("pointercancel", { pointerId: 1 });
  await page.settle();
  assert.equal(said(), "Rate limiter stays in Planning.");
  assert.equal((item(host, "a") as TestElement).hasPointerCapture(1), false, "the capture is released");
  clean(drag, host);

  start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  drag.fire("lostpointercapture", { pointerId: 1 });
  assert.equal(drag.ghosts().length, 1, "still captured, so nothing was lost");
  (item(host, "a") as TestElement).captures.clear();
  drag.fire("lostpointercapture", { pointerId: 1 });
  await page.settle();
  assert.equal(drag.ghosts().length, 0);
  assert.equal(sent().length, 0);
  clean(drag, host);

  start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  moveTo(drag, into("Ready"), { buttons: 0 });
  assert.equal(drag.ghosts().length, 0, "a button released outside the window ends the drag");
  clean(drag, host);
  stop();
});

test("events of another pointer do not move, drop or cancel the drag", () => {
  const { host, drag, stop } = open([t("a", "draft")]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });

  moveTo(drag, into("Ready"), { pointerId: 9 });
  letGo(drag, into("Ready"), { pointerId: 9 });
  drag.fire("pointercancel", { pointerId: 9 });
  assert.equal(drag.ghosts().length, 1);
  assert.equal(column(host, "Ready").getAttribute("data-over"), null);
  assert.equal(sent().length, 0);
  stop();
});

test("a snapshot refresh during a drag keeps the same card dragged, captured on its rebuilt element, and the drop still works", async () => {
  const { store, host, drag, stop } = open([t("a", "draft", { title: "Rate limiter" }), t("b", "ready")]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  moveTo(drag, into("Ready"));
  const before = item(host, "a");

  store.board = boardOf([t("a", "draft", { title: "Rate limiter" }), t("b", "ready"), t("c", "ready")]);
  store.setCapabilities(["task.create"]);

  const after = item(host, "a");
  assert.notEqual(after, before, "the board was rebuilt");
  assert.equal(after.getAttribute("data-dragging"), "");
  assert.ok(after.hasPointerCapture(1), "the pointer is held by the new card");
  assert.equal(drag.ghosts().length, 1);
  assert.equal(column(host, "Ready").getAttribute("data-over"), "", "the new column is marked over again");
  assert.equal(column(host, "Ready").getAttribute("data-drop"), "legal");
  drag.fire("lostpointercapture", { pointerId: 1, target: before });
  assert.equal(drag.ghosts().length, 1, "the old card's lost capture is not a loss");

  letGo(drag, into("Ready"));
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.ready", payload: { task_id: "a" } }]);
  clean(drag, host);
  stop();
});

test("when the dragged task leaves the board during the drag, the drag ends cleanly and says nothing was moved", async () => {
  const { store, host, drag, stop } = open([t("a", "draft", { title: "Rate limiter" }), t("b", "ready")]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });

  store.board = boardOf([t("a", "cancelled", { title: "Rate limiter" }), t("b", "ready")]);
  store.setCapabilities(["task.create"]);
  await page.settle();

  assert.equal(said(), "Rate limiter is no longer on the board. Nothing was moved.");
  assert.equal(problem(host).textContent, "Rate limiter is no longer on the board. Nothing was moved.", "the words are on the page too, not only announced");
  assert.equal(problem(host).hidden, false);
  assert.equal(sent().length, 0);
  clean(drag, host);
  letGo(drag, into("Ready"));
  assert.equal(sent().length, 0);
  stop();
});

test("when the dragged task changes state so the target is no longer legal, the columns repaint and the drop is refused with the reason", async () => {
  const { store, host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  moveTo(drag, into("Working"));
  assert.equal(column(host, "Working").getAttribute("data-drop"), "legal");

  store.board = boardOf([t("a", "active", { title: "Rate limiter", persona_id: "dinesh" })]);
  store.setCapabilities(["task.create"]);

  assert.equal(drag.ghosts().length, 1, "still dragging");
  assert.equal(column(host, "Working").getAttribute("data-drop"), "home", "it is in Working now");
  assert.equal(column(host, "Ready").getAttribute("data-drop"), "refused");
  moveTo(drag, into("Ready"));
  assert.equal(drag.ghosts()[0].find("p")[0].textContent, "Ready: Stop it on its page to make it ready again.");
  letGo(drag, into("Ready"));
  await page.settle();
  assert.equal(sent().length, 0);
  assert.equal(problem(host).textContent, "Rate limiter can't move to Ready. Stop it on its page to make it ready again.");
  stop();
});

test("a card that has just moved is held and cannot be picked up until the snapshot shows its new state", async () => {
  const { store, host, drag, stop } = open([t("a", "draft")]);
  await drop(host, drag, "a", "Ready");
  assert.equal(sent().length, 1);

  grab(host, drag, "a");
  assert.equal(drag.live(), 0, "no second drag on a card that is still moving");

  store.board = boardOf([t("a", "ready")]);
  store.setCapabilities(["task.create"]);
  grab(host, drag, "a");
  assert.ok(drag.live() > 0, "free again once the state changed");
  stop();
});

test("a drop on a card that was sent a move by the keyboard during the drag is refused instead of sending a second command", async () => {
  const { host, drag, stop } = open([t("a", "draft", { title: "Rate limiter" })]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  moveTo(drag, into("Ready"));

  item(host, "a").fire("keydown", { key: "ArrowRight", ctrlKey: false, metaKey: false, altKey: false, shiftKey: true });
  await page.settle();
  assert.equal(sent().length, 1);

  letGo(drag, into("Ready"));
  await page.settle();
  assert.equal(sent().length, 1, "still one command");
  assert.equal(problem(host).textContent, "Rate limiter is already moving. Wait for the board to update.");
  stop();
});

test("grouped by project, a card is refused in another project's columns and the reason says so", async () => {
  const project = boardOf([]).projects[0];
  const board = (tasks: Task[]) => ({ ...boardOf(tasks), projects: [{ ...project, id: "p", name: "p" }, { ...project, id: "q", name: "q" }] });
  const tasks = [t("a", "ready", { title: "Rate limiter", project_id: "p" }), t("b", "ready", { title: "Other", project_id: "q" })];
  const { store, host, drag, stop } = open(tasks);
  store.board = board(tasks);
  store.setCapabilities(["task.create"]);
  const group = host.byId("board-group")! as TestElement & { value: string };
  group.value = "project";
  group.fire("change");
  drag.view.offerTop = 1500;

  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  assert.equal(column(host, "p, Working").getAttribute("data-drop"), "legal");
  assert.equal(column(host, "q, Working").getAttribute("data-drop"), "refused");
  moveTo(drag, into("Working", 1));
  assert.equal(drag.ghosts()[0].find("p")[0].textContent, "Working: A task stays in its own project's columns.");
  letGo(drag, into("Working", 1));
  await page.settle();

  assert.equal(sent().length, 0);
  assert.equal(problem(host).textContent, "Rate limiter can't move to Working. A task stays in its own project's columns.");
  stop();
});

test("near the bottom edge the page scrolls by itself, the column under the pointer follows, and it stops when the pointer leaves the edge", () => {
  const { host, drag, stop } = open([t("a", "ready")]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  assert.equal(drag.liveFrames().length, 0, "mid-screen: no scrolling");

  moveTo(drag, { x: into("Working").x, y: 790 });
  assert.equal(drag.liveFrames().length, 1);
  assert.ok(drag.runFrame());
  assert.ok(drag.scrolled[0] > 0);
  assert.equal(drag.liveFrames().length, 1, "it keeps going while the pointer stays in the band");

  moveTo(drag, { x: into("Working").x, y: 300 });
  assert.equal(drag.liveFrames().length, 0);
  moveTo(drag, { x: into("Working").x, y: 5 });
  drag.runFrame();
  assert.ok(drag.scrolled[1] < 0);
  letGo(drag, into("Ready"));
  assert.equal(drag.liveFrames().length, 0, "a drop stops the scrolling");
  stop();
});

test("a touch that moves before the hold scrolls the page: nothing is lifted, nothing is blocked, and the hold timer is gone", () => {
  const { host, drag, stop } = open([t("a", "draft")]);
  const start = grab(host, drag, "a", { pointerType: "touch" });
  assert.equal(drag.liveTimers().filter((timer) => timer.ms === holdMs).length, 1);

  assert.ok(!item(host, "a").fire("touchmove", {}).defaultPrevented, "a swipe before the hold is never blocked");
  moveTo(drag, { x: start.x, y: start.y + slop.touch + 4 }, { pointerType: "touch" });

  assert.equal(drag.ghosts().length, 0);
  assert.equal(drag.liveTimers().filter((timer) => timer.ms === holdMs).length, 0);
  clean(drag, host);
  stop();
});

test("a touch that holds still lifts the card above the finger, blocks the scroll and the context menu, and drops like a mouse", async () => {
  const { host, drag, stop } = open([t("a", "draft", { title: "Rate limiter" })]);
  grab(host, drag, "a", { pointerType: "touch" });
  assert.ok(item(host, "a").fire("contextmenu", {}).defaultPrevented, "the long press does not open the browser's menu");
  assert.ok(!item(host, "a").fire("touchmove", {}).defaultPrevented, "but a swipe is still free before the hold");

  drag.flushTimers(holdMs);
  assert.equal(drag.ghosts().length, 1);
  const origin = drag.env.rectOf(item(host, "a") as never);
  const grabbed = center(origin);
  assert.equal(drag.ghosts()[0].style.transform, `translate(${grabbed.x - (grabbed.x - origin.left)}px, ${grabbed.y - (grabbed.y - origin.top) - 56}px)`, "the ghost sits above the finger so the caption can be read");
  assert.ok(item(host, "a").fire("touchmove", {}).defaultPrevented, "scrolling is blocked once the card is lifted");

  moveTo(drag, into("Ready"), { pointerType: "touch" });
  letGo(drag, into("Ready"), { pointerType: "touch" });
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.ready", payload: { task_id: "a" } }]);
  assert.ok(!item(host, "a").fire("touchmove", {}).defaultPrevented, "scrolling is free again");
  clean(drag, host);
  stop();
});

test("a touch released before the hold is a tap and lifts nothing", () => {
  const { host, drag, stop } = open([t("a", "draft")]);
  grab(host, drag, "a", { pointerType: "touch" });
  letGo(drag, into("Planning"), { pointerType: "touch" });

  assert.equal(drag.liveTimers().filter((timer) => timer.ms === holdMs).length, 0, "the hold timer is cancelled");
  drag.flushTimers();
  assert.equal(drag.ghosts().length, 0);
  clean(drag, host);
  stop();
});

test("leaving the page in the middle of a drag removes the ghost, the marks, the capture and every listener, and sends nothing", () => {
  const { host, drag, stop } = open([t("a", "draft")]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  moveTo(drag, into("Ready"));
  const owner = item(host, "a");
  const ready = column(host, "Ready");

  stop();

  assert.equal(drag.ghosts().length, 0);
  assert.equal(ready.getAttribute("data-drop"), null);
  assert.equal(ready.getAttribute("data-over"), null);
  assert.equal(owner.getAttribute("data-dragging"), null);
  assert.equal(owner.hasPointerCapture(1), false);
  assert.equal(drag.body.getAttribute("data-board-dragging"), null);
  assert.equal(drag.live(), 0);
  assert.equal(sent().length, 0);
});

test("a press that is still waiting for its hold is cleaned up when the page unmounts", () => {
  const { host, drag, stop } = open([t("a", "draft")]);
  grab(host, drag, "a", { pointerType: "touch" });

  stop();

  assert.equal(drag.live(), 0);
  assert.equal(drag.liveTimers().filter((timer) => timer.ms === holdMs).length, 0);
});

test("dragging works with reduced motion on, because moving a card is not an animation", async () => {
  const { host, drag, stop } = open([t("a", "draft")], { motion: "reduced" });

  await drop(host, drag, "a", "Ready");

  assert.deepEqual(sent(), [{ type: "task.ready", payload: { task_id: "a" } }]);
  stop();
});

const sheet = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8");

test("the ghost's animation exists only where motion is allowed, the columns change at once, and Reduced switches animation and transition off", () => {
  const animated = sheet.split("\n").filter((line) => line.includes("ghost-lift") && line.includes("animation"));
  assert.ok(animated.some((line) => line.startsWith(':root[data-motion="full"]')), "Full has its own twin");
  assert.deepEqual(sheet.split("\n").filter((line) => /^\.drag-ghost-card[^{]*\{[^}]*animation/.test(line)), [], "no ghost animation at the top level");
  assert.ok(!/\.column\s*\{[^}]*transition/.test(sheet));
  assert.ok(/:root\[data-motion="reduced"\] \*[^{]*\{[^}]*animation: none !important; transition: none !important;/.test(sheet));
});

test("a press does not select text in a card, so a drag does not leave a selection behind", () => {
  assert.ok(/\.board-card \{[^}]*user-select: none/.test(sheet));
});

test("each card's link opts out of the browser's own link drag", () => {
  const { host, stop } = open([t("a", "draft")]);
  assert.equal(card(host, "a").getAttribute("draggable"), "false");
  stop();
});

test("the page element keeps no listener after the page unmounts, and a second mount and unmount adds none", () => {
  const host = new TestElement("section", page.fake);
  const first = open([t("a", "ready")], {}, {}, host);
  first.stop();
  host.replaceChildren();
  const second = open([t("a", "ready")], {}, {}, host);
  second.stop();
  host.replaceChildren();

  assert.deepEqual([...host.listeners].filter(([, listeners]) => listeners.length > 0).map(([type]) => type), []);
});

test("the touch and click guards sit on each card and on the board, not on the page element", () => {
  const { host, stop } = open([t("a", "ready")]);

  for (const type of ["touchmove", "contextmenu", "dragstart", "pointerdown"]) assert.equal(item(host, "a").listeners.get(type)?.length, 1, type);
  assert.equal(boardNode(host).listeners.get("click")?.length, 1);
  assert.deepEqual([...host.listeners].filter(([, listeners]) => listeners.length > 0).map(([type]) => type), []);
  stop();
});

test("a rebuild while a card is pressed hands the press to the new card, so the lift dims and captures it", () => {
  const { store, host, drag, stop } = open([t("a", "ready"), t("b", "ready")]);
  const before = item(host, "a");
  grab(host, drag, "a", { pointerType: "touch" });

  store.board = boardOf([t("a", "ready"), t("b", "ready"), t("c", "draft")]);
  store.setCapabilities(["task.create"]);
  const after = item(host, "a");
  assert.notEqual(after, before);
  assert.ok(!before.isConnected);
  drag.flushTimers(holdMs);

  assert.equal(drag.ghosts().length, 1, "the lift went ahead");
  assert.equal(after.getAttribute("data-dragging"), "");
  assert.ok(after.hasPointerCapture(1));
  assert.equal(before.getAttribute("data-dragging"), null);
  assert.equal(before.hasPointerCapture(1), false);
  stop();
});

test("a rebuild that removes the pressed card ends the press quietly", () => {
  const { store, host, drag, stop } = open([t("a", "ready"), t("b", "ready")]);
  grab(host, drag, "a", { pointerType: "touch" });

  store.board = boardOf([t("a", "cancelled"), t("b", "ready")]);
  store.setCapabilities(["task.create"]);
  drag.flushTimers(holdMs);

  assert.equal(drag.ghosts().length, 0);
  assert.equal(said(), "");
  clean(drag, host);
  stop();
});

test("a touch drag survives a rebuild: the old card still blocks the scroll the finger is on, the new card blocks it too, and the drop works", async () => {
  const { store, host, drag, stop } = open([t("a", "draft", { title: "Rate limiter" }), t("b", "ready")]);
  const before = item(host, "a");
  grab(host, drag, "a", { pointerType: "touch" });
  drag.flushTimers(holdMs);
  assert.equal(drag.ghosts().length, 1);

  store.board = boardOf([t("a", "draft", { title: "Rate limiter" }), t("b", "ready"), t("c", "ready")]);
  store.setCapabilities(["task.create"]);

  assert.notEqual(item(host, "a"), before);
  assert.ok(before.fire("touchmove", {}).defaultPrevented, "the detached card the finger started on still carries its own blocker");
  assert.ok(item(host, "a").fire("touchmove", {}).defaultPrevented);
  assert.ok(before.fire("contextmenu", {}).defaultPrevented);
  moveTo(drag, into("Ready"), { pointerType: "touch" });
  letGo(drag, into("Ready"), { pointerType: "touch" });
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.ready", payload: { task_id: "a" } }]);
  clean(drag, host);
  stop();
});

test("after Escape the wait for the release ends at the next press anywhere, so a later click is not swallowed", () => {
  const { host, drag, stop } = open([t("a", "draft"), t("b", "ready")]);
  grab(host, drag, "a");
  moveTo(drag, into("Ready"));
  drag.fire("keydown", { key: "Escape" });
  assert.ok(drag.live() > 0, "waiting for the release");

  drag.fire("pointerdown", pointer({ clientX: 150, clientY: 65 }));
  assert.equal(drag.live(), 0);
  drag.fire("pointerup", pointer({ buttons: 0, clientX: 150, clientY: 65 }));
  assert.ok(!boardNode(host).fire("click", { stopPropagation() {} }).defaultPrevented);
  clean(drag, host);
  stop();
});

test("a page that goes to the background ends a drag with nothing sent, and a page that comes back does nothing", async () => {
  const { host, drag, stop } = open([t("a", "draft", { title: "Rate limiter" })]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  moveTo(drag, into("Ready"));

  drag.fire("visibilitychange");
  assert.equal(drag.ghosts().length, 1, "visible: nothing happens");
  drag.view.hidden = true;
  drag.fire("visibilitychange");
  await page.settle();

  assert.equal(said(), "Rate limiter stays in Planning.");
  assert.equal(sent().length, 0);
  clean(drag, host);

  grab(host, drag, "a");
  moveTo(drag, into("Ready"));
  drag.fire("keydown", { key: "Escape" });
  drag.fire("visibilitychange");
  assert.equal(drag.live(), 0, "the wait for a release that will never come ends too");
  drag.view.hidden = false;
  stop();
});

test("lifting near the bottom edge does not scroll until the pointer moves, and the loop ends when the page cannot scroll further", () => {
  const { host, drag, stop } = open([t("a", "ready")]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x, y: 790 });
  assert.equal(drag.ghosts().length, 1);
  assert.equal(drag.liveFrames().length, 0, "the lifting move alone starts no scrolling");

  moveTo(drag, { x: start.x, y: 792 });
  assert.equal(drag.liveFrames().length, 1);
  drag.view.canScroll = false;
  assert.ok(drag.runFrame());
  assert.equal(drag.liveFrames().length, 0, "the page did not move, so the loop stops");

  drag.view.canScroll = true;
  moveTo(drag, { x: start.x, y: 794 });
  assert.equal(drag.liveFrames().length, 1, "a later move starts it again");
  stop();
});

test("a lifted touch is told how to drop, without the Escape key a finger does not have", async () => {
  const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);
  grab(host, drag, "a", { pointerType: "touch" });
  drag.flushTimers(holdMs);
  await page.settle();

  assert.equal(said(), "Dragging Rate limiter. Drop on a highlighted column, or on its own column to leave it. At the bottom of the screen: Defer and Cancel.");
  stop();
});

const strip = (host: Host) => host.find("div").find((node) => node.className === "drop-strip")!;
const target = (host: Host, offer: "deferred" | "cancelled") => host.find("div").find((node) => node.className === "drop-target" && node.getAttribute("data-offer") === offer)!;
const visibleOffers = (host: Host) => (["deferred", "cancelled"] as const).filter((offer) => !target(host, offer).hidden);
const overTarget = (offer: "deferred" | "cancelled") => ({ x: offer === "deferred" ? 300 : 520, y: 760 });

test("Defer and Cancel are not on the page until a card that can take them is lifted, and they go away when it is put down", async () => {
  const { host, drag, stop } = open([t("a", "ready")]);
  assert.ok(strip(host).hidden, "hidden before any drag");

  const start = grab(host, drag, "a");
  assert.ok(strip(host).hidden, "a press alone shows nothing");
  moveTo(drag, { x: start.x + 40, y: start.y });
  assert.ok(!strip(host).hidden);
  assert.equal(strip(host).getAttribute("aria-hidden"), "true", "the strip is for the pointer, the Move to menu is the other way");
  assert.deepEqual(visibleOffers(host), ["deferred", "cancelled"]);
  assert.equal(target(host, "deferred").textContent, "DeferSet aside for later");
  assert.equal(target(host, "cancelled").textContent, "CancelCan't be undone");
  letGo(drag, into("Ready"));
  await page.settle();

  assert.ok(strip(host).hidden);
  assert.equal(target(host, "deferred").getAttribute("data-drop"), null);
  clean(drag, host);
  stop();
});

test("only the moves the engine allows are offered: a ready card both, a draft or a checked one only Cancel, a pushed one none", () => {
  const cases: [Task["state"], string[]][] = [["ready", ["deferred", "cancelled"]], ["draft", ["cancelled"]], ["verifying", ["cancelled"]], ["verified", ["cancelled"]], ["changes_requested", ["cancelled"]], ["done", []], ["active", []]];
  for (const [state, want] of cases) {
    const { host, drag, stop } = open([t("a", state)]);
    const start = grab(host, drag, "a");
    moveTo(drag, { x: start.x + 40, y: start.y });

    assert.deepEqual(visibleOffers(host), want, state);
    assert.equal(strip(host).hidden, want.length === 0, `${state}: no strip when nothing is offered`);
    drag.fire("keydown", { key: "Escape" });
    assert.ok(strip(host).hidden);
    stop();
  }
});

test("a lifted card says in the live region which targets wait at the bottom, and a card with one offer names only it", async () => {
  const ready = open([t("a", "ready", { title: "Rate limiter" })]);
  const start = grab(ready.host, ready.drag, "a");
  moveTo(ready.drag, { x: start.x + 40, y: start.y });
  await page.settle();
  assert.ok(said().includes("At the bottom of the screen: Defer and Cancel."));
  ready.stop();

  const draft = open([t("a", "draft", { title: "Rate limiter" })]);
  const first = grab(draft.host, draft.drag, "a");
  moveTo(draft.drag, { x: first.x + 40, y: first.y });
  await page.settle();
  assert.ok(said().includes("At the bottom of the screen: Cancel."));
  assert.ok(!said().includes("Defer"));
  draft.stop();
});

test("a target under the ghost is marked over and its caption says what a drop does", () => {
  const { host, drag, stop } = open([t("a", "ready")]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  const caption = () => drag.ghosts()[0].find("p")[0].textContent;

  assert.equal(target(host, "deferred").getAttribute("data-drop"), "legal");
  moveTo(drag, overTarget("deferred"));
  assert.equal(target(host, "deferred").getAttribute("data-over"), "");
  assert.equal(caption(), "Drop to set it aside for later. Bring it back from Off the board.");
  moveTo(drag, overTarget("cancelled"));
  assert.equal(target(host, "deferred").getAttribute("data-over"), null);
  assert.equal(target(host, "cancelled").getAttribute("data-over"), "");
  assert.equal(caption(), "Drop to cancel it. You confirm first, and it can't be undone.");
  stop();
});

test("dropping a ready task on Defer sends task.defer, the command the menu sends, and needs no confirmation", async () => {
  const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);

  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  moveTo(drag, overTarget("deferred"));
  letGo(drag, overTarget("deferred"));
  await page.settle();

  assert.deepEqual(sent(), [{ type: "task.defer", payload: { task_id: "a" } }]);
  assert.equal(said(), "Moved Rate limiter to Deferred.");
  assert.ok(!dialog(host).open);
  assert.ok(strip(host).hidden);
  clean(drag, host);
  stop();
});

test("dropping on Cancel opens the menu's own confirmation and sends nothing until Cancel task is pressed", async () => {
  const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);

  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  letGo(drag, overTarget("cancelled"));
  await page.settle();

  assert.ok(dialog(host).open);
  assert.equal(dialog(host).find("h2")[0].textContent, "Cancel this task?");
  assert.ok(dialog(host).textContent.includes("A cancelled task can't be brought back."));
  assert.equal(sent().length, 0, "the drop alone cancels nothing");
  host.byId("move-back")!.fire("click");
  assert.ok(!dialog(host).open, "Keep task closes the dialog: the Move to list was never shown, so it is not shown now");
  assert.equal(sent().length, 0, "and sends nothing");
  assert.ok(page.fake.activeElement === card(host, "a"), "the focus is back on the card");
  assert.ok(strip(host).hidden);

  const again = grab(host, drag, "a");
  moveTo(drag, { x: again.x + 40, y: again.y });
  letGo(drag, overTarget("cancelled"));
  await page.settle();
  host.byId("move-confirm")!.fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.cancel", payload: { task_id: "a" } }]);
  clean(drag, host);
  stop();
});

test("a verified card can be dropped on Cancel and is never offered Defer, which the engine would refuse", async () => {
  const { host, drag, stop } = open([t("a", "verified", { title: "Rate limiter" })]);

  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  assert.ok(target(host, "deferred").hidden);
  letGo(drag, overTarget("cancelled"));
  await page.settle();

  assert.equal(dialog(host).find("h2")[0].textContent, "Cancel this task?");
  stop();
});

test("Escape puts a card back from over a target: nothing is sent, the strip goes and no listener is left", async () => {
  const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);

  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  moveTo(drag, overTarget("cancelled"));
  drag.fire("keydown", { key: "Escape" });
  letGo(drag, overTarget("cancelled"));
  await page.settle();

  assert.equal(sent().length, 0);
  assert.ok(!dialog(host).open);
  assert.ok(strip(host).hidden);
  assert.equal(target(host, "cancelled").getAttribute("data-over"), null);
  clean(drag, host);
  stop();
});

test("a held touch lifts the card and offers the same targets, and a drop on Defer works with a finger", async () => {
  const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);

  grab(host, drag, "a", { pointerType: "touch" });
  assert.ok(strip(host).hidden, "nothing before the hold");
  drag.flushTimers(holdMs);
  assert.deepEqual(visibleOffers(host), ["deferred", "cancelled"]);
  moveTo(drag, overTarget("deferred"), { pointerType: "touch" });
  letGo(drag, overTarget("deferred"), { pointerType: "touch" });
  await page.settle();

  assert.deepEqual(sent(), [{ type: "task.defer", payload: { task_id: "a" } }]);
  clean(drag, host);
  stop();
});

test("over a target the page does not scroll, and the band above the strip still scrolls the board", () => {
  const { host, drag, stop } = open([t("a", "ready")]);
  drag.view.offerTop = 740;
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });

  moveTo(drag, { x: 300, y: 790 });
  assert.equal(target(host, "deferred").getAttribute("data-over"), "");
  assert.equal(drag.liveFrames().length, 0, "the strip holds the page still");
  moveTo(drag, { x: 150, y: 700 });
  assert.equal(drag.liveFrames().length, 1, "just above the strip the band scrolls");
  moveTo(drag, { x: 150, y: 300 });
  assert.equal(drag.liveFrames().length, 0, "mid-screen nothing scrolls");
  stop();
});

test("with the strip showing, the bottom band is measured from the strip's top edge, so a column below the fold can be reached", async () => {
  const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);
  drag.view.below = 900;
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  const aim = { x: 245, y: 700 };

  moveTo(drag, aim);
  assert.equal(column(host, "Working").getAttribute("data-over"), null, "Working starts below the screen");
  let frames = 0;
  while (column(host, "Working").getAttribute("data-over") === null && frames < 60 && drag.runFrame()) frames++;

  assert.ok(frames > 0 && frames < 60, `the board scrolled until Working came up, in ${frames} frames`);
  assert.ok(drag.scrolled.every((dy) => dy > 0));
  assert.equal(column(host, "Working").getAttribute("data-over"), "", "Working came up under the pointer");
  letGo(drag, aim);
  await page.settle();
  assert.equal(dialog(host).find("h2")[0].textContent, "Who works on it?");
  clean(drag, host);
  stop();
});

test("without the strip the band keeps the viewport's own bottom edge", () => {
  const { host, drag, stop } = open([t("a", "active")]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  assert.ok(strip(host).hidden);

  moveTo(drag, { x: 150, y: 700 });
  assert.equal(drag.liveFrames().length, 0, "700 is above the 744 px band");
  moveTo(drag, { x: 150, y: 790 });
  assert.equal(drag.liveFrames().length, 1);
  stop();
});

test("a drop on the strip's padding or between its targets lands on nothing, never on the column hidden under it", async () => {
  for (const at of [{ x: 300, y: 724 }, { x: 410, y: 750 }, { x: 650, y: 760 }]) {
    const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);
    drag.view.below = 300;
    const start = grab(host, drag, "a");
    moveTo(drag, { x: start.x + 40, y: start.y });

    moveTo(drag, at);
    for (const name of ["Working", "Checking", "Needs changes", "Ready to push", "Done"]) assert.equal(column(host, name).getAttribute("data-over"), null, `${name} at ${at.x},${at.y}`);
    letGo(drag, at);
    await page.settle();

    assert.equal(sent().length, 0);
    assert.equal(problem(host).hidden, true, "no refusal for a column the pointer was not over");
    assert.equal(said(), "Rate limiter stays in Ready.");
    clean(drag, host);
    stop();
  }
});

test("a target drawn over a column wins the drop, because it is what the owner sees on top", async () => {
  const { host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);
  drag.view.offerTop = 100;
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });

  moveTo(drag, { x: 250, y: 130 });
  assert.equal(target(host, "deferred").getAttribute("data-over"), "");
  assert.equal(column(host, "Working").getAttribute("data-over"), null);
  letGo(drag, { x: 250, y: 130 });
  await page.settle();
  assert.deepEqual(sent(), [{ type: "task.defer", payload: { task_id: "a" } }]);
  stop();
});

test("when the engine moves the lifted card on, the targets follow what it can now do", () => {
  const { store, host, drag, stop } = open([t("a", "ready", { title: "Rate limiter" })]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  assert.deepEqual(visibleOffers(host), ["deferred", "cancelled"]);

  store.board = boardOf([t("a", "verifying", { title: "Rate limiter" })]);
  store.setCapabilities([]);

  assert.deepEqual(visibleOffers(host), ["cancelled"]);
  stop();
});

test("leaving the page mid-drag takes the strip down with the ghost", () => {
  const { host, drag, stop } = open([t("a", "ready")]);
  const start = grab(host, drag, "a");
  moveTo(drag, { x: start.x + 40, y: start.y });
  assert.ok(!strip(host).hidden);

  stop();

  assert.ok(strip(host).hidden);
  clean(drag, host);
});

test("Back from the persona picker, entered by a drop, closes the dialog and returns to the card", async () => {
  const picker = open([t("a", "ready", { title: "Rate limiter" })]);
  await drop(picker.host, picker.drag, "a", "Working");
  assert.equal(dialog(picker.host).find("h2")[0].textContent, "Who works on it?");
  picker.host.byId("move-back")!.fire("click");
  assert.ok(!dialog(picker.host).open);
  assert.ok(page.fake.activeElement === card(picker.host, "a"));
  picker.stop();

});
