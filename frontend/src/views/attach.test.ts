import assert from "node:assert/strict";
import { test } from "node:test";

import type { FolderListing } from "../api.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createAttach } from "./attach.ts";
import { heldFor, release } from "./givefiles.ts";

const page = installPage();

const home: FolderListing = {
  path: "/home/u",
  parent: "/home",
  home: "/home/u",
  crumbs: [{ name: "/", path: "/" }, { name: "home", path: "/home" }, { name: "u", path: "/home/u" }],
  git: false,
  branch: "",
  entries: [],
  more: false,
  found: [],
  found_more: false,
  files: [{ name: "brief.pdf", path: "/home/u/brief.pdf", size: 340000 }],
  files_more: false,
};

function start(phone: boolean) {
  page.reset({ "/api/v1/snapshot/folders": () => ({ status: 200, body: home }) });
  release("dinesh");
  const attach = createAttach("dinesh", { phone, nameOf: () => "Dinesh" });
  const button = attach.button as unknown as TestElement;
  page.body.append(button);
  const input = (attach.nodes[1] ?? null) as unknown as TestElement | null;
  return { attach, button, input };
}

const dialogs = () => page.body.find("dialog");
const named = (label: string) => dialogs()[0].find("button").find((button) => button.textContent === label)!;

test("the attach button is an icon button named Attach files that says it opens a dialog", () => {
  const { button } = start(false);

  assert.equal(button.getAttribute("aria-label"), "Attach files");
  assert.equal(button.getAttribute("title"), "Attach files");
  assert.equal(button.getAttribute("aria-haspopup"), "dialog");
  assert.equal(button.getAttribute("type"), "button");
});

test("on the desktop the button opens the file picker at once and gives the persona what is chosen", async () => {
  const { button } = start(false);

  button.fire("click");
  await page.settle();
  assert.equal(dialogs()[0].find("h2")[0].textContent, "Choose files");
  dialogs()[0].find("button").find((entry) => entry.className.includes("file-entry"))!.fire("click");
  named("Attach 1 file").fire("click");
  await page.settle();

  assert.deepEqual(heldFor("dinesh"), [{ name: "brief.pdf", path: "/home/u/brief.pdf", kind: "file", size: 340000 }]);
  assert.equal(page.region.textContent, "1 item ready to give to Dinesh. Type what to do with it and send.");
});

test("on the desktop there is no hidden file input", () => {
  const { attach } = start(false);

  assert.equal(attach.nodes.length, 1);
});

test("on the phone the button first asks where the files are", () => {
  const { button } = start(true);

  button.fire("click");

  assert.equal(dialogs().length, 1);
  assert.equal(dialogs()[0].find("h2")[0].textContent, "Attach files");
  assert.deepEqual(dialogs()[0].find("button").map((entry) => entry.textContent), ["From this phone", "From the computer", "Cancel"]);
  assert.equal(page.fake.activeElement, named("From this phone"));
});

test("from this phone opens the system chooser and gives the persona the files with their bytes", async () => {
  const { button, input } = start(true);
  let opened = 0;
  input!.addEventListener("click", () => (opened += 1));
  button.fire("click");

  named("From this phone").fire("click");
  assert.equal(opened, 1);
  assert.equal(dialogs().length, 0);
  const photo = new Blob(["pixels"]);
  Object.assign(photo, { name: "site-photo.jpg" });
  Object.assign(input!, { files: [photo], value: "C:\\fakepath\\site-photo.jpg" });
  input!.fire("change");
  await page.settle();

  const [held] = heldFor("dinesh");
  assert.equal(held.name, "site-photo.jpg");
  assert.equal(held.path, null);
  assert.equal(held.kind, "file");
  assert.equal(held.file, photo);
  assert.equal(input!.value, "");
});

test("from the computer opens the same file picker the desktop uses", async () => {
  const { button } = start(true);
  button.fire("click");

  named("From the computer").fire("click");
  await page.settle();

  assert.equal(dialogs()[0].find("h2")[0].textContent, "Choose files");
});

test("cancelling the source question gives nothing and returns focus to the button", async () => {
  const { button } = start(true);
  button.fire("click");

  named("Cancel").fire("click");
  await page.settle();

  assert.equal(dialogs().length, 0);
  assert.equal(heldFor("dinesh").length, 0);
  assert.equal(page.fake.activeElement, button);
});

test("choosing nothing in the picker or from the phone changes nothing", async () => {
  const { button, input } = start(true);
  Object.assign(input!, { files: [] });

  input!.fire("change");
  button.fire("click");
  named("From the computer").fire("click");
  await page.settle();
  dialogs()[0].close();
  await page.settle();

  assert.equal(heldFor("dinesh").length, 0);
});
