import assert from "node:assert/strict";
import { test } from "node:test";

import type { DropItem } from "../dropmodel.ts";
import { createFileDrop, type FileDropEnv, type Hit } from "./filedrop.ts";

function setup(known: string[] = ["a"]) {
  const attributes = new Map<string, string>();
  const mark = { setAttribute: (name: string, value: string) => void attributes.set(name, value), removeAttribute: (name: string) => void attributes.delete(name) };
  const listeners = new Map<string, (event: unknown) => void>();
  const given: [string, DropItem[]][] = [];
  const hints: (string | null)[] = [];
  const win: FileDropEnv["win"] = {};
  const at = (x: number): Hit | null => (x < 10 ? { id: "a", mark } : x < 20 ? { id: "gone", mark } : null);
  const drop = createFileDrop({
    win,
    doc: { addEventListener: (type, listener) => void listeners.set(type, listener as (event: unknown) => void), removeEventListener: (type) => void listeners.delete(type) },
    at,
    known: (id) => known.includes(id),
    nameOf: (id) => id.toUpperCase(),
    given: (id, items) => void given.push([id, items]),
    hint: (text) => void hints.push(text),
  });
  return { attributes, listeners, given, hints, win, drop };
}

test("the shell's drag hooks mark the person under the pointer and name them", () => {
  const { attributes, win, hints } = setup();
  const wails = win._wails as Record<string, (...args: unknown[]) => void>;
  wails.handleDragOver(5, 5);
  assert.equal(attributes.has("data-drop-over"), true);
  assert.equal(hints.at(-1), "Drop to give to A");
  wails.handleDragOver(50, 5);
  assert.equal(attributes.has("data-drop-over"), false);
  assert.equal(hints.at(-1), null);
});

test("a native drop on a person gives them the paths, with their names", () => {
  const { given, win, attributes } = setup();
  (win._wails as Record<string, (...args: unknown[]) => void>).handlePlatformFileDrop(["/Users/u/a b.pdf", "/Users/u/src"], 3, 3);
  assert.equal(given.length, 1);
  assert.equal(given[0][0], "a");
  assert.deepEqual(given[0][1].map((item) => [item.name, item.path]), [["a b.pdf", "/Users/u/a b.pdf"], ["src", "/Users/u/src"]]);
  assert.equal(attributes.size, 0);
});

test("a person who is not on the floor and empty floor receive nothing", () => {
  const { given, win, attributes } = setup();
  const wails = win._wails as Record<string, (...args: unknown[]) => void>;
  wails.handleDragOver(15, 0);
  assert.equal(attributes.size, 0);
  wails.handlePlatformFileDrop(["/x"], 15, 0);
  wails.handlePlatformFileDrop(["/x"], 99, 0);
  assert.equal(given.length, 0);
});

test("a browser drop of files is kept from navigating the window, and on empty floor gives nothing", () => {
  const { listeners, given } = setup();
  let prevented = 0;
  const event = (x: number) => ({ clientX: x, clientY: 0, relatedTarget: null, preventDefault: () => void (prevented += 1), dataTransfer: { types: ["Files"], files: [{ name: "n.txt", size: 4 }], items: [] } });
  listeners.get("dragover")?.(event(99));
  listeners.get("drop")?.(event(99));
  assert.equal(prevented, 2);
  assert.equal(given.length, 0);
  listeners.get("drop")?.(event(2));
  assert.equal(given[0][1][0].name, "n.txt");
  assert.equal(given[0][1][0].path, null);
});

test("a drag that carries no files is left alone", () => {
  const { listeners } = setup();
  let prevented = 0;
  listeners.get("drop")?.({ clientX: 0, clientY: 0, preventDefault: () => void (prevented += 1), dataTransfer: { types: ["text/plain"] } });
  assert.equal(prevented, 0);
});

test("pasting files into a person's chat gives them the files with their bytes, and a paste of plain text is left alone", () => {
  const { listeners, given } = setup();
  const target = (id: string) => ({ closest: () => ({ getAttribute: () => id }) });
  let prevented = 0;
  const paste = (files: unknown[], id: string) => ({ target: target(id), clipboardData: { files }, preventDefault: () => void (prevented += 1) });
  const file = { name: "image.png", size: 620 };

  listeners.get("paste")!(paste([], "a"));
  listeners.get("paste")!(paste([file], "gone"));
  assert.equal(prevented, 0);
  assert.equal(given.length, 0);

  listeners.get("paste")!(paste([file], "a"));
  assert.equal(prevented, 1);
  assert.equal(given[0][0], "a");
  assert.equal(given[0][1][0].name, "image.png");
  assert.equal(given[0][1][0].file, file);
});

test("a late drag-over from the shell after a drop does not bring the highlight back", () => {
  const { attributes, win } = setup();
  const wails = win._wails as Record<string, (...args: unknown[]) => void>;
  wails.handleDragOver(5, 5);
  wails.handlePlatformFileDrop(["/x"], 5, 5);
  wails.handleDragOver(5, 5);
  assert.equal(attributes.size, 0);
});
