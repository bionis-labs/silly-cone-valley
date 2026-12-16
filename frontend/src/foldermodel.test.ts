import assert from "node:assert/strict";
import { test } from "node:test";

import type { FolderEntry, FolderListing } from "./api.ts";
import { countLine, headingFor, kindNote, matching, type Search } from "./foldermodel.ts";

const entry = (name: string, git = false): FolderEntry => ({ name, path: `/w/${name}`, git });

const listingOf = (entries: FolderEntry[], extra: Partial<FolderListing> = {}): FolderListing => ({
  path: "/w",
  parent: "/",
  home: "/w",
  crumbs: [{ name: "/", path: "/" }, { name: "w", path: "/w" }],
  git: false,
  branch: "",
  entries,
  more: false,
  found: [],
  found_more: false,
  ...extra,
});

const idle: Search = { query: "", searching: false, found: [], foundMore: false };

test("matching keeps every folder for an empty query and otherwise the names that contain it in any case", () => {
  const entries = [entry("Silly-Cone"), entry("notes"), entry("cone-zone")];

  assert.deepEqual(matching(entries, "  "), entries);
  assert.deepEqual(matching(entries, " CONE ").map((e) => e.name), ["Silly-Cone", "cone-zone"]);
  assert.deepEqual(matching(entries, "zzz"), []);
});

test("the count line says how many folders are here, and that only the first ones show when there are more", () => {
  assert.equal(countLine(listingOf([]), idle), "No folders in this folder.");
  assert.equal(countLine(listingOf([entry("a")]), idle), "1 folder.");
  assert.equal(countLine(listingOf([entry("a"), entry("b")]), idle), "2 folders.");
  assert.equal(countLine(listingOf([entry("a"), entry("b")], { more: true }), idle), "Showing the first 2 folders.");
});

test("while searching the count line says what matches here and what was found further down", () => {
  const listing = listingOf([entry("web"), entry("api"), entry("webhooks")]);
  const searching: Search = { query: "web", searching: true, found: [], foundMore: false };

  assert.equal(countLine(listing, searching), "2 of 3 folders here match, looking further down.");
  assert.equal(countLine(listing, { ...searching, searching: false }), "2 of 3 folders here match, none further down.");
  assert.equal(countLine(listing, { ...searching, query: "zzz", searching: false, found: [entry("zzz")] }), "No folder here matches, 1 further down.");
  assert.equal(
    countLine(listing, { ...searching, searching: false, found: [entry("web"), entry("web")], foundMore: true }),
    "2 of 3 folders here match, 2 further down; the search stopped early, so open a folder to search inside it.",
  );
});

test("the note says what the chosen folder is for the kind of root being added", () => {
  assert.deepEqual(kindNote("repository", { git: false, branch: "" }, "main"), { text: "Not the top of a git repository: this folder has no .git.", branch: null });
  assert.deepEqual(kindNote("repository", { git: true, branch: "" }, "main"), { text: "A git repository.", branch: null });
  assert.deepEqual(kindNote("repository", { git: true, branch: "main" }, " main "), { text: "A git repository, on branch main.", branch: null });
  assert.deepEqual(kindNote("repository", { git: true, branch: "develop" }, "main"), { text: "A git repository, on branch develop.", branch: "develop" });
  assert.deepEqual(kindNote("folder", { git: true, branch: "main" }, ""), { text: "This folder is the top of a git repository. Add it as a Git repository, or choose a folder that is not one.", branch: null });
  assert.deepEqual(kindNote("folder", { git: false, branch: "" }, ""), { text: "", branch: null });
});

test("a branch name with a hidden character is shown with its code point", () => {
  assert.equal(kindNote("repository", { git: true, branch: "fix\u202e" }, "main").text, "A git repository, on branch fix<U+202E>.");
});

test("the picker's heading names what is being chosen", () => {
  assert.equal(headingFor("repository"), "Choose a repository folder");
  assert.equal(headingFor("folder"), "Choose a folder");
});
