import assert from "node:assert/strict";
import { test } from "node:test";

import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createComposer, followScroll } from "./shared.ts";

const page = installPage();

type Watch = () => void;

function setup(initial: { clientHeight: number; scrollHeight: number; scrollTop: number }) {
  const watchers: Watch[] = [];
  const globals = globalThis as unknown as { ResizeObserver?: unknown };
  const before = globals.ResizeObserver;
  globals.ResizeObserver = class {
    constructor(run: Watch) {
      watchers.push(run);
    }
    observe() {}
  };
  const listeners = new Map<string, () => void>();
  const scroller = {
    ...initial,
    addEventListener: (name: string, run: () => void) => listeners.set(name, run),
  };
  const jump = { hidden: true, addEventListener: (name: string, run: () => void) => listeners.set(`jump-${name}`, run) };
  const scroll = followScroll(scroller as unknown as HTMLElement, jump as unknown as HTMLElement);
  globals.ResizeObserver = before;
  return {
    scroller,
    scroll,
    resize: (clientHeight: number) => {
      scroller.clientHeight = clientHeight;
      for (const run of watchers) run();
    },
    scrolled: (scrollTop: number) => {
      scroller.scrollTop = scrollTop;
      listeners.get("scroll")?.();
    },
  };
}

test("a scroller away from the bottom keeps its bottom edge when the pane shrinks and grows", () => {
  const view = setup({ clientHeight: 700, scrollHeight: 2000, scrollTop: 1300 });
  view.scrolled(1000);
  view.resize(570);
  assert.equal(view.scroller.scrollTop, 1130);
  view.resize(700);
  assert.equal(view.scroller.scrollTop, 1000);
  assert.equal(view.scroll.isFollowing(), false);
});

test("a following scroller stays on the last line when the pane shrinks", () => {
  const view = setup({ clientHeight: 700, scrollHeight: 2000, scrollTop: 1300 });
  view.resize(570);
  assert.equal(view.scroller.scrollTop, 2000);
  assert.equal(view.scroll.isFollowing(), true);
});

test("a resize that leaves the height alone does not move a scroller away from the bottom", () => {
  const view = setup({ clientHeight: 700, scrollHeight: 2000, scrollTop: 1300 });
  view.scrolled(1000);
  view.resize(700);
  assert.equal(view.scroller.scrollTop, 1000);
});

test("a pinned message is shown again after the pane takes its size, until the pin is let go", () => {
  const view = setup({ clientHeight: 0, scrollHeight: 2000, scrollTop: 0 });
  view.scroll.hold();
  view.scroll.pin(() => void (view.scroller.scrollTop = 400));
  view.scroller.scrollTop = 0;
  view.resize(700);
  assert.equal(view.scroller.scrollTop, 400);
  view.scroll.pin(null);
  view.resize(600);
  assert.equal(view.scroller.scrollTop, 500);
});

const LINE = 22;
const PANE = 900;
const CONTENT = 2000;

function chatWithInput() {
  const watchers: Watch[] = [];
  const globals = globalThis as unknown as { ResizeObserver?: unknown };
  const before = globals.ResizeObserver;
  globals.ResizeObserver = class {
    constructor(run: Watch) {
      watchers.push(run);
    }
    observe() {}
  };
  const composer = createComposer({ id: "chat-text", deliver: async () => {}, changed: () => {} });
  const text = composer.text as unknown as TestElement & { value: string; style: Record<string, string> };
  const form = composer.form as unknown as TestElement & { style: Record<string, string> };
  const wanted = () => text.value.split("\n").length * LINE;
  const inputHeight = () => Math.max(2 * LINE, Number.parseFloat(text.style.height ?? "") || 0);
  const formHeight = () => Math.max(inputHeight(), Number.parseFloat(form.style.minHeight ?? "") || 0);
  const listeners = new Map<string, () => void>();
  const scroller = { scrollTop: CONTENT, scrollHeight: CONTENT, clientHeight: 0, addEventListener: (name: string, run: () => void) => listeners.set(name, run) };
  const layout = () => {
    scroller.clientHeight = PANE - formHeight();
    scroller.scrollTop = Math.min(scroller.scrollTop, CONTENT - scroller.clientHeight);
  };
  Object.defineProperty(form, "offsetHeight", { get: () => (layout(), formHeight()) });
  Object.defineProperty(text, "scrollHeight", { get: () => (layout(), Math.max(wanted(), inputHeight())) });
  layout();
  const jump = new TestElement("button", page.fake) as unknown as TestElement & { hidden: boolean };
  jump.hidden = true;
  const scroll = followScroll(scroller as unknown as HTMLElement, jump as unknown as HTMLElement);
  globals.ResizeObserver = before;
  let shown = { top: scroller.scrollTop, height: scroller.clientHeight };
  const frame = () => {
    layout();
    if (scroller.scrollTop !== shown.top) listeners.get("scroll")?.();
    if (scroller.clientHeight !== shown.height) for (const run of watchers) run();
    layout();
    shown = { top: scroller.scrollTop, height: scroller.clientHeight };
  };
  return {
    type(value: string) {
      text.value = value;
      composer.fit();
      frame();
    },
    gap: () => scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight,
    inputHeight,
    jump,
    scroll,
  };
}

test("a chat at the bottom stays there while the input grows line by line, on a browser that moves the scroll as soon as the input is measured", () => {
  const chat = chatWithInput();
  for (let lines = 1; lines <= 8; lines++) {
    chat.type(Array.from({ length: lines }, () => "a line").join("\n"));
    assert.equal(chat.gap(), 0, `${lines} lines`);
    assert.equal(chat.jump.hidden, true, `${lines} lines`);
  }
  assert.equal(chat.inputHeight(), 8 * LINE);
  chat.type(`${Array.from({ length: 8 }, () => "a line").join("\n")} and more`);
  assert.equal(chat.gap(), 0);
  chat.type("");
  assert.equal(chat.inputHeight(), 2 * LINE);
  assert.equal(chat.gap(), 0);
  assert.equal(chat.scroll.isFollowing(), true);
});

function longInput(caret: "end" | "middle") {
  const composer = createComposer({ id: "chat-text", deliver: async () => {}, changed: () => {} });
  const text = composer.text as unknown as TestElement & { value: string; selectionEnd: number; scrollTop: number };
  text.value = Array.from({ length: 14 }, () => "a line").join("\n");
  text.selectionEnd = caret === "end" ? text.value.length : 20;
  text.scrollTop = 80;
  Object.defineProperty(text, "scrollHeight", { value: 14 * LINE });
  text.fire("input");
  return text.scrollTop;
}

test("typing at the end of a long message shows the space under its last line", () => {
  assert.equal(longInput("end"), 14 * LINE);
});

test("typing in the middle of a long message does not jump to its end", () => {
  assert.equal(longInput("middle"), 80);
});
