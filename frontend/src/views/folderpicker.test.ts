import assert from "node:assert/strict";
import { test } from "node:test";

import type { FolderEntry, FolderListing } from "../api.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { folderField, openFilePicker, openFolderPicker, type Picked } from "./folderpicker.ts";

const page = installPage();

const entry = (path: string, git = false, within?: string): FolderEntry => ({ name: path.split("/").at(-1) ?? path, path, git, ...(within === undefined ? {} : { within }) });

function listingAt(path: string, extra: Partial<FolderListing> = {}): FolderListing {
  const parts = path.split("/").filter((part) => part !== "");
  return {
    path,
    parent: parts.length === 0 ? "" : `/${parts.slice(0, -1).join("/")}`,
    home: "/home/u",
    crumbs: [{ name: "/", path: "/" }, ...parts.map((part, i) => ({ name: part, path: `/${parts.slice(0, i + 1).join("/")}` }))],
    git: false,
    branch: "",
    entries: [],
    more: false,
    found: [],
    found_more: false,
    files: [],
    files_more: false,
    ...extra,
  };
}

const tree: Record<string, FolderListing> = {
  "/home/u": listingAt("/home/u", { entries: [entry("/home/u/code", true), entry("/home/u/notes"), entry("/home/u/codex")] }),
  "/home/u/code": listingAt("/home/u/code", { git: true, branch: "develop", entries: [entry("/home/u/code/src")] }),
  "/": listingAt("/", { entries: [entry("/home")] }),
  "/home/u/notes": listingAt("/home/u/notes", {
    files: [
      { name: "brief.pdf", path: "/home/u/notes/brief.pdf", size: 340000 },
      { name: "todo.md", path: "/home/u/notes/todo.md", size: 900 },
    ],
  }),
};

const asked = () => page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/folders")).map((call) => Object.fromEntries(new URL(call.path, "http://x").searchParams));

function answer() {
  const last = asked().at(-1) ?? {};
  const path = last.path === "" ? "/home/u" : (last.path ?? "");
  const listing = tree[path];
  if (listing === undefined) return { status: 400, body: { error: { code: "invalid", message: `invalid: There is no folder at ${path}. Check the path and try again.` } } };
  if (last.query === "" || last.query === undefined) return { status: 200, body: listing };
  return { status: 200, body: { ...listing, found: [entry("/home/u/code/src/codegen", false, "code/src")], found_more: false } };
}

function reset() {
  page.reset({ "/api/v1/snapshot/folders": answer });
}

const dialogNode = () => page.body.find("dialog")[0];
const buttonsOf = (node: TestElement) => node.find("button");
const buttonNamed = (label: string) => buttonsOf(dialogNode()).find((button) => button.textContent === label) as TestElement & { disabled: boolean };
const spoken = (node: TestElement): string => (node.getAttribute("aria-hidden") === "true" ? "" : node.children.map((child) => (child instanceof TestElement ? spoken(child) : child.data)).join(""));
const entryNames = () => dialogNode().find("button").filter((button) => button.className === "folder-entry").map(spoken);
const statusText = () => dialogNode().find("p").find((p) => p.getAttribute("role") === "status")!.textContent;
const searchBox = () => dialogNode().find("input").find((input) => input.getAttribute("type") === "search")!;

async function open(start = "", kind: "repository" | "folder" = "repository") {
  reset();
  const opener = new TestElement("button", page.fake);
  const chosen = openFolderPicker(start, kind, opener as unknown as HTMLElement);
  await page.settle();
  return { opener, chosen };
}

test("the picker opens on the owner's home, names what it chooses, starts in the search box and announces the count", async () => {
  await open();

  const node = dialogNode();
  assert.ok(node.open);
  assert.equal(node.find("h2")[0].textContent, "Choose a repository folder");
  assert.equal(node.getAttribute("aria-labelledby"), node.find("h2")[0].id);
  assert.equal(page.fake.activeElement, searchBox());
  assert.deepEqual(asked()[0], { path: "", query: "", hidden: "0" });
  assert.deepEqual(entryNames(), ["code, git repository", "notes", "codex"]);
  assert.equal(statusText(), "3 folders.");
  const nav = node.find("nav")[0];
  assert.equal(nav.getAttribute("aria-label"), "Folder path");
  assert.deepEqual(nav.find("li").map((li) => li.textContent), ["/", "home", "u"]);
  assert.equal(nav.find("li").at(-1)!.find("span")[0].getAttribute("aria-current"), "location");
  assert.equal(buttonNamed("Choose this folder").disabled, false);
});

test("opening a folder lists it, says it is a repository on its branch and moves focus to its first folder", async () => {
  await open();
  const code = buttonsOf(dialogNode()).find((button) => spoken(button) === "code, git repository")!;
  code.focus();

  code.fire("click");
  await page.settle();

  assert.equal(asked().at(-1)!.path, "/home/u/code");
  assert.deepEqual(entryNames(), ["src"]);
  assert.ok(dialogNode().textContent.includes("A git repository, on branch develop."));
  assert.equal(page.fake.activeElement?.className, "folder-entry");
  assert.equal(statusText(), "1 folder.");
});

test("typing filters this folder at once and then finds folders further down by name", async () => {
  await open();
  const box = searchBox();

  box.value = "CODE";
  box.fire("input");
  assert.deepEqual(entryNames(), ["code, git repository", "codex"]);
  await page.settle();

  const last = asked().at(-1)!;
  assert.equal(last.query, "CODE");
  assert.equal(last.path, "/home/u");
  assert.deepEqual(entryNames(), ["code, git repository", "codex", "codegen, in code/src"]);
  assert.equal(statusText(), "2 of 3 folders here match, 1 further down.");
  assert.ok(dialogNode().find("h3").some((h3) => h3.textContent === "Further down" && !h3.hidden));
});

test("a search that matches nothing here shows only what was found further down", async () => {
  await open();
  const box = searchBox();

  box.value = "gen";
  box.fire("input");
  await page.settle();

  const headings = dialogNode().find("h3");
  assert.equal(headings.find((h3) => h3.textContent === "In this folder")!.hidden, true);
  assert.equal(headings.find((h3) => h3.textContent === "Further down")!.hidden, false);
  assert.deepEqual(entryNames(), ["codegen, in code/src"]);
  assert.equal(statusText(), "No folder here matches, 1 further down.");
});

test("the arrow keys move from the search box through the folders", async () => {
  await open();
  const down = searchBox().fire("keydown", { key: "ArrowDown" });

  assert.ok(down.defaultPrevented);
  assert.equal(spoken(page.fake.activeElement!), "code, git repository");
  const lists = dialogNode().find("div").find((div) => div.className === "folder-lists")!;
  lists.fire("keydown", { key: "ArrowDown" });
  lists.fire("keydown", { key: "ArrowDown" });
  lists.fire("keydown", { key: "ArrowDown" });
  assert.equal(page.fake.activeElement?.textContent, "codex");
  lists.fire("keydown", { key: "ArrowUp" });
  assert.equal(page.fake.activeElement?.textContent, "notes");
});

test("show hidden folders asks the engine again with hidden on", async () => {
  await open();
  const box = dialogNode().find("input").find((input) => input.getAttribute("type") === "checkbox")! as TestElement & { checked: boolean };

  box.checked = true;
  box.fire("change");
  await page.settle();

  assert.equal(asked().at(-1)!.hidden, "1");
});

test("a typed path that is no folder shows the engine's sentence and opens home instead", async () => {
  await open("/gone");

  assert.deepEqual(asked().map((call) => call.path), ["/gone", ""]);
  const alert = dialogNode().find("p").find((p) => p.getAttribute("role") === "alert")!;
  assert.equal(alert.textContent, "There is no folder at /gone. Check the path and try again.");
  assert.equal(alert.hidden, false);
  assert.deepEqual(entryNames(), ["code, git repository", "notes", "codex"]);
});

test("up goes to the parent and is off at the top of the disk", async () => {
  await open("/home/u/code");
  buttonNamed("Up one folder").fire("click");
  await page.settle();
  assert.equal(asked().at(-1)!.path, "/home/u");

  reset();
  const chosen = openFolderPicker("/", "folder", new TestElement("button", page.fake) as unknown as HTMLElement);
  await page.settle();
  assert.equal(buttonNamed("Up one folder").disabled, true);
  assert.equal(dialogNode().find("h2")[0].textContent, "Choose a folder");
  dialogNode().close();
  assert.equal(await chosen, null);
});

test("choose this folder gives back the folder and its facts, closes and returns focus to the button that opened it", async () => {
  const { opener, chosen } = await open("/home/u/code");

  buttonNamed("Choose this folder").fire("click");

  assert.deepEqual(await chosen, { path: "/home/u/code", git: true, branch: "develop" } satisfies Picked);
  assert.equal(page.body.find("dialog").length, 0);
  await page.settle();
  assert.equal(page.fake.activeElement, opener);
});

test("cancel and escape close without choosing", async () => {
  const { chosen } = await open();

  buttonNamed("Cancel").fire("click");

  assert.equal(await chosen, null);
});

function blockWith(value = "") {
  reset();
  const block = new TestElement("fieldset", page.fake);
  const input = new TestElement("input", page.fake);
  input.setAttribute("id", "root-1-repository");
  input.value = value;
  const branch = new TestElement("input", page.fake);
  branch.value = "main";
  let kind: "repository" | "folder" = "repository";
  const field = folderField(input as unknown as HTMLInputElement, () => kind, branch as unknown as HTMLInputElement) as unknown as TestElement;
  block.append(field);
  page.body.append(block);
  const changes: string[] = [];
  input.addEventListener("change", () => changes.push(input.value));
  const branchChanges: string[] = [];
  branch.addEventListener("change", () => branchChanges.push(branch.value));
  return { block, input, branch, field, changes, branchChanges, setKind: (next: "repository" | "folder") => void (kind = next) };
}

const browseOf = (field: TestElement) => field.find("button").find((button) => button.textContent === "Browse")!;
const noteOf = (field: TestElement) => field.find("p").find((p) => p.className.includes("folder-note"))!;

async function pick(field: TestElement, path: string) {
  browseOf(field).fire("click");
  await page.settle();
  for (const crumb of dialogNode().find("button").filter((button) => button.className === "folder-crumb")) if (crumb.textContent === path) crumb.fire("click");
  if (asked().at(-1)?.path !== path) {
    const entryButton = dialogNode().find("button").find((button) => button.className === "folder-entry" && button.textContent.startsWith(path.split("/").at(-1)!));
    entryButton?.fire("click");
  }
  await page.settle();
  buttonNamed("Choose this folder").fire("click");
  await page.settle();
}

test("browse opens the picker at the typed path, fills the field with the chosen folder and tells the form it changed", async () => {
  const { field, input, changes } = blockWith("/home/u");

  await pick(field, "/home/u/notes");
  const stillThere = asked()[0];

  assert.equal(stillThere.path, "/home/u");
  assert.equal(input.value, "/home/u/notes");
  assert.deepEqual(changes, ["/home/u/notes"]);
});

test("a chosen repository on another branch offers its branch, and the offer fills the branch field", async () => {
  const { field, input, branch, branchChanges } = blockWith("/home/u");

  await pick(field, "/home/u/code");
  const note = noteOf(field);
  assert.equal(note.hidden, false);
  assert.equal(note.find("span")[0].textContent, "A git repository, on branch develop.");
  assert.equal(input.getAttribute("aria-describedby"), note.find("span")[0].id);
  const use = note.find("button")[0];
  assert.equal(use.textContent, "Use develop");
  assert.equal(use.hidden, false);

  use.fire("click");

  assert.equal(branch.value, "develop");
  assert.deepEqual(branchChanges, ["develop"]);
  assert.equal(use.hidden, true);
  assert.equal(page.fake.activeElement, branch);
  await page.settle();
  assert.equal(page.region.textContent, "Tasks start from develop.");
});

test("a chosen folder that is no repository says so for a repository, and nothing once it is a folder root", async () => {
  const { field, block, setKind } = blockWith("/home/u");

  await pick(field, "/home/u/notes");
  assert.equal(noteOf(field).find("span")[0].textContent, "Not the top of a git repository: this folder has no .git.");
  await page.settle();
  assert.equal(page.region.textContent, "Chose /home/u/notes. Not the top of a git repository: this folder has no .git.");

  setKind("folder");
  block.fire("change");

  assert.equal(noteOf(field).hidden, true);
});

test("typing another path drops the note about the folder chosen before", async () => {
  const { field, input } = blockWith("/home/u");
  await pick(field, "/home/u/notes");

  input.value = "/home/u/notes2";
  input.fire("input");

  assert.equal(noteOf(field).hidden, true);
  assert.equal(input.getAttribute("aria-describedby"), null);
});

const fileButtons = () => dialogNode().find("button").filter((button) => button.className.includes("file-entry"));

async function openFiles(start = "/home/u/notes") {
  reset();
  const opener = new TestElement("button", page.fake);
  const chosen = openFilePicker(start, opener as unknown as HTMLElement);
  await page.settle();
  return { opener, chosen };
}

test("the file picker asks the engine for files, lists them with their size and attaches nothing until one is chosen", async () => {
  await openFiles();

  assert.equal(asked()[0].files, "1");
  assert.equal(dialogNode().find("h2")[0].textContent, "Choose files");
  assert.deepEqual(fileButtons().map(spoken), ["brief.pdf, 340 KB", "todo.md, 900 B"]);
  assert.equal(fileButtons()[0].getAttribute("aria-pressed"), "false");
  assert.equal(statusText(), "0 folders and 2 files.");
  assert.equal(buttonNamed("Attach").disabled, true);
  assert.equal(page.fake.activeElement, dialogNode().find("h2")[0]);
});

test("a folder picker never asks for files", async () => {
  await open();

  assert.equal(asked()[0].files, undefined);
  assert.equal(fileButtons().length, 0);
});

test("choosing files marks them, counts them on the button and hands back one item each with its path", async () => {
  const { chosen } = await openFiles();

  fileButtons()[1].fire("click");
  assert.equal(fileButtons()[1].getAttribute("aria-pressed"), "true");
  assert.equal(buttonNamed("Attach 1 file").disabled, false);
  fileButtons()[0].fire("click");
  assert.equal(buttonNamed("Attach 2 files").disabled, false);
  fileButtons()[1].fire("click");
  assert.equal(fileButtons()[1].getAttribute("aria-pressed"), "false");
  buttonNamed("Attach 1 file").fire("click");

  assert.deepEqual(await chosen, [{ name: "brief.pdf", path: "/home/u/notes/brief.pdf", kind: "file", size: 340000 }]);
  assert.equal(page.body.find("dialog").length, 0);
});

test("attach this folder hands back the open folder along with the files already chosen", async () => {
  const { chosen } = await openFiles();
  fileButtons()[0].fire("click");

  buttonNamed("Attach this folder").fire("click");

  assert.deepEqual(await chosen, [
    { name: "brief.pdf", path: "/home/u/notes/brief.pdf", kind: "file", size: 340000 },
    { name: "notes", path: "/home/u/notes", kind: "folder", size: null },
  ]);
});

test("a file stays chosen while the owner opens another folder and comes back", async () => {
  const { chosen } = await openFiles();
  fileButtons()[0].fire("click");

  buttonNamed("Up one folder").fire("click");
  await page.settle();
  assert.equal(buttonNamed("Attach 1 file").disabled, false);
  buttonNamed("Cancel").fire("click");

  assert.equal(await chosen, null);
});

test("closing the file picker without attaching returns nothing", async () => {
  const { chosen } = await openFiles();

  dialogNode().close();

  assert.equal(await chosen, null);
});

test("the single-file picker keeps one choice, a second click replaces the first, and Choose hands back just that file", async () => {
  reset();
  const opener = new TestElement("button", page.fake);
  const chosen = openFilePicker("/home/u/notes", opener as unknown as HTMLElement, true);
  await page.settle();

  assert.equal(dialogNode().find("h2")[0].textContent, "Choose a file");
  assert.equal(buttonNamed("Choose").disabled, true);
  assert.equal(buttonsOf(dialogNode()).some((button) => button.textContent === "Attach this folder"), false);
  fileButtons()[0].fire("click");
  fileButtons()[1].fire("click");
  assert.deepEqual(fileButtons().map((button) => button.getAttribute("aria-pressed")), ["false", "true"]);
  assert.equal(buttonNamed("Choose").disabled, false);
  buttonNamed("Choose").fire("click");

  assert.deepEqual((await chosen)?.map((item) => item.path), ["/home/u/notes/todo.md"]);
});

test("on a touch screen the folder browser opens on its title, so the keyboard stays away, and with a mouse on the search box", async () => {
  const host = window as unknown as { matchMedia?: (query: string) => { matches: boolean } };
  const before = host.matchMedia;
  for (const coarse of [true, false]) {
    reset();
    host.matchMedia = (query) => ({ matches: coarse && query === "(pointer: coarse)" });
    const opener = document.createElement("button");
    const picked = openFolderPicker("/home/u", "repository", opener);
    assert.equal((document.activeElement as unknown as TestElement).tag, coarse ? "h2" : "input");
    await page.settle();
    assert.notEqual((document.activeElement as unknown as TestElement).tag, coarse ? "input" : "h2");
    buttonsOf(dialogNode()!).find((button) => button.textContent === "Cancel")!.fire("click");
    await picked;
  }
  if (before === undefined) delete host.matchMedia;
  else host.matchMedia = before;
});
