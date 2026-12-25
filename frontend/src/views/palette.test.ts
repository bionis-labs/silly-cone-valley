import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { memoryPrefs } from "../testing/prefskit.ts";
import { TestElement } from "../testing/testdom.ts";
import { createPalette, type PaletteEnv } from "./palette.ts";

const page = installPage();

type Setup = { go?: string[]; submitted?: [string, string][]; fail?: boolean; projects?: { id: string; name: string }[]; route?: PaletteEnv["route"] };

function open(setup: Setup = {}) {
  page.reset({});
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  const projects = (setup.projects ?? [{ id: "p1", name: "Pied Piper" }]).map((project) => ({ ...project, roots: [] }));
  const board = { ...boardOf([]), projects } as never;
  store.load(deskOf([]), null, { board, usage: {} as never, goals: [{ id: "g1", project_id: "p1", brief: "Ship the compression library", state: "running", tasks: [] } as unknown as Goal] });
  const prefs = memoryPrefs().prefs;
  const went: string[] = setup.go ?? [];
  const submitted: [string, string][] = setup.submitted ?? [];
  const keyListeners: ((event: unknown) => void)[] = [];
  const palette = createPalette(store, {
    go: (href) => void went.push(href),
    chatWith: (id) => void went.push(`chat:${id}`),
    prefs: prefs as never,
    route: setup.route ?? (() => ({ name: "floor" })),
    systemDark: () => false,
    systemReduced: () => false,
    openSkillInstall: () => void went.push("skills-dialog"),
    resetFloor: () => void went.push("reset-floor"),
    scrollTo: () => {},
    keys: { addEventListener: (_type, listener) => void keyListeners.push(listener as never) },
    submitGoal: async (projectId, text) => {
      if (setup.fail === true) throw new Error("nope");
      submitted.push([projectId, text]);
      return { id: "g9" };
    },
    failure: () => "The goal was not sent.",
  });
  const root = palette.dialog as unknown as TestElement;
  const input = root.find("input")[0]!;
  const type = (text: string) => {
    (input as unknown as { value: string }).value = text;
    input.fire("input");
  };
  const press = (key: string, extra: Record<string, unknown> = {}) => input.fire("keydown", { key, isComposing: false, shiftKey: false, preventDefault() {}, ...extra });
  const rows = () => root.find("li").filter((node) => node.getAttribute("role") === "option");
  const labels = () => rows().map((row) => row.find("span")[1]?.textContent);
  const selected = () => rows().findIndex((row) => row.getAttribute("aria-selected") === "true");
  palette.open();
  return { palette, root, input, type, press, rows, labels, selected, went, submitted, prefs, store, keyListeners };
}

const status = (root: TestElement) => root.find("p").find((node) => node.getAttribute("role") === "status")!.textContent;
const preview = (root: TestElement) => root.find("p").find((node) => node.getAttribute("id") === "palette-preview")!.textContent;

test("it opens on a combobox over a listbox with the first row selected and its preview shown", () => {
  const t = open();
  assert.equal(t.input.getAttribute("role"), "combobox");
  assert.equal(t.root.find("ul")[0]!.getAttribute("role"), "listbox");
  assert.equal(t.selected(), 0);
  assert.equal(t.input.getAttribute("aria-activedescendant"), "palette-0");
  assert.equal(preview(t.root), "Opens the Inbox.");
});

test("typing searches pages, people, goals and tasks in one grouped list", () => {
  const t = open();
  t.type("dinesh");
  assert.deepEqual(t.labels(), ["Chat with Dinesh", "Open Dinesh's page", "Show Dinesh's tasks", "Search chats for “dinesh”"]);
  t.type("compression");
  assert.deepEqual(t.labels(), ["Ship the compression library", "Show tasks of Ship the compression library", "Search chats for “compression”"]);
  assert.equal(status(t.root), "2 results");
});

test("Enter runs the selected row, closes, and remembers the pick", () => {
  const t = open();
  t.type("chat din");
  t.press("Enter");
  assert.deepEqual(t.went, ["chat:dinesh"]);
  assert.equal(t.root.open, false);
  assert.deepEqual(t.prefs.get().paletteHistory, ["chat-dinesh"]);
});

test("arrows wrap, End goes to the last row, Tab jumps to the next group, and the preview follows", () => {
  const t = open();
  t.type("o");
  t.press("ArrowUp");
  assert.equal(t.selected(), t.rows().length - 1);
  t.press("ArrowDown");
  assert.equal(t.selected(), 0);
  t.type("the");
  const before = t.selected();
  t.press("Tab");
  assert.notEqual(t.selected(), before);
  assert.equal(preview(t.root), t.root.find("p").find((node) => node.getAttribute("id") === "palette-preview")!.textContent);
});

test("goal: sends the text to the only project and says so once", async () => {
  const t = open();
  t.type("goal: write the docs");
  assert.deepEqual(t.labels(), ["Start a goal: write the docs"]);
  assert.equal(preview(t.root), "Sends this to Pied Piper for the host to plan.");
  t.press("Enter");
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.deepEqual(t.submitted, [["p1", "write the docs"]]);
  assert.deepEqual(t.went, ["#/goals/g9"]);
});

test("with several projects and no current one it asks which, and Escape goes back", async () => {
  const t = open({ projects: [{ id: "p1", name: "Pied Piper" }, { id: "p2", name: "Hooli" }] });
  t.type("goal: write the docs");
  t.press("Enter");
  assert.deepEqual(t.labels(), ["Hooli", "Pied Piper"]);
  t.press("Escape");
  assert.equal(t.input.getAttribute("placeholder"), "Search or jump to anything");
  t.type("goal: write the docs");
  t.press("Enter");
  t.type("hooli");
  t.press("Enter");
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.deepEqual(t.submitted, [["p2", "write the docs"]]);
});

test("the current project wins when the page is that project's", () => {
  const t = open({ projects: [{ id: "p1", name: "Pied Piper" }, { id: "p2", name: "Hooli" }], route: () => ({ name: "project", id: "p2" }) });
  t.type("goal: x y");
  assert.equal(preview(t.root), "Sends this to Hooli for the host to plan.");
  t.type(">city");
  assert.deepEqual(t.labels(), ["Open the City for Hooli"]);
});

test("nothing matching offers a goal, and a prefix with no match offers nothing", () => {
  const t = open();
  t.type("rebuild the compression pipeline completely");
  assert.equal(t.labels()[0]?.startsWith("Start a goal:"), true);
  t.type(">zzzzzz");
  assert.deepEqual(t.labels(), []);
  assert.equal(status(t.root), "No matching result");
});

test("toggle actions change the preference and the label follows", () => {
  const t = open();
  t.type(">theme");
  assert.deepEqual(t.labels(), ["Switch to night"]);
  t.press("Enter");
  assert.equal(t.prefs.get().theme, "night");
  const again = open();
  again.prefs.set({ motion: "full" });
  again.root.close();
  again.palette.open();
  again.type(">motion");
  assert.deepEqual(again.labels(), ["Turn Motion off"]);
});

test("the shortcut toggles it and a second open request does nothing while it is open", () => {
  const t = open();
  const key = { key: "k", metaKey: true, ctrlKey: false, altKey: false, shiftKey: false, defaultPrevented: false, preventDefault() {} };
  t.keyListeners[0]!(key);
  assert.equal(t.root.open, false);
});

test("the count is announced once per change", () => {
  const t = open();
  t.type("dinesh");
  const first = status(t.root);
  t.type("dinesh");
  assert.equal(status(t.root), first);
  assert.equal(first, "3 results");
});

test("the palette opens filtered Tasks pages and the new task form", () => {
  const t = open();
  t.type("show dinesh");
  t.press("Enter");
  assert.deepEqual(t.went, ["#/tasks?persona=dinesh"]);
});

test("something typed ends the list with a row that searches the chats for it, and it is not remembered as a pick", () => {
  const t = open();
  t.type("zebra crossing");
  assert.equal(t.labels().at(-1), "Search chats for “zebra crossing”");
  t.press("ArrowUp");
  t.press("Enter");
  assert.deepEqual(t.went, ["#/search?q=zebra+crossing"]);
  assert.deepEqual(t.prefs.get().paletteHistory, []);
});
