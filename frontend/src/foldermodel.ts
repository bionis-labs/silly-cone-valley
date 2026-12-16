import type { FolderEntry, FolderListing, RootKind } from "./api.ts";
import { visible } from "./format.ts";

export const folderWords = {
  browse: "Browse",
  headingFolder: "Choose a folder",
  headingRepository: "Choose a repository folder",
  path: "Folder path",
  home: "Home",
  up: "Up one folder",
  find: "Find a folder by name",
  hidden: "Show hidden folders",
  here: "In this folder",
  below: "Further down",
  choose: "Choose this folder",
  cancel: "Cancel",
  loading: "Loading the folder.",
  gitMark: "git",
  gitName: ", git repository",
} as const;

const plural = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`;

export function matching(entries: readonly FolderEntry[], query: string): FolderEntry[] {
  const text = query.trim().toLowerCase();
  return text === "" ? [...entries] : entries.filter((entry) => entry.name.toLowerCase().includes(text));
}

export type Search = { query: string; searching: boolean; found: readonly FolderEntry[]; foundMore: boolean };

function belowWords(search: Search): string {
  if (search.searching) return "looking further down";
  const count = search.found.length === 0 ? "none further down" : `${search.found.length} further down`;
  return search.foundMore ? `${count}; the search stopped early, so open a folder to search inside it` : count;
}

export function countLine(listing: FolderListing, search: Search): string {
  const total = listing.entries.length;
  if (search.query.trim() === "") {
    if (total === 0) return "No folders in this folder.";
    const count = `${plural(total, "folder", "folders")}.`;
    return listing.more ? `Showing the first ${count}` : count;
  }
  const here = matching(listing.entries, search.query).length;
  const shown = here === 0 ? "No folder here matches" : `${here} of ${plural(total, "folder", "folders")} here match`;
  return `${shown}, ${belowWords(search)}.`;
}

export type KindNote = { text: string; branch: string | null };

export function kindNote(kind: RootKind, facts: Pick<FolderListing, "git" | "branch">, currentBranch: string): KindNote {
  if (kind === "folder") return { text: facts.git ? "This folder is the top of a git repository. Add it as a Git repository, or choose a folder that is not one." : "", branch: null };
  if (!facts.git) return { text: "Not the top of a git repository: this folder has no .git.", branch: null };
  if (facts.branch === "") return { text: "A git repository.", branch: null };
  return { text: `A git repository, on branch ${visible(facts.branch)}.`, branch: facts.branch === currentBranch.trim() ? null : facts.branch };
}

export const headingFor = (kind: RootKind): string => (kind === "folder" ? folderWords.headingFolder : folderWords.headingRepository);
