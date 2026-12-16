import type { FolderChanges, Landing, Project, Root, RootKind, Task } from "./api.ts";
import { httpsOnly, shortHash, visible } from "./format.ts";

export const rootWords = {
  heading: "Repositories",
  intro: "Every task gets a git worktree of every repository and changes only the ones its work needs. Runs start in the first, the home repository or folder.",
  folderHint: "Tasks change this folder's files in place, several at a time, with no branch and no push. As the first root it also holds the app's .scv folder of shared files and backups, which you can delete.",
  kind: "What it is",
  repository: "Git repository",
  folder: "Folder",
  name: "Name in the project",
  nameHint: "Scope patterns start with it, such as web/src/**. Leave it empty to use the folder's name.",
  addAnother: "Add another repository or folder",
  add: "Add repository",
  home: "Home",
  homeStays: "The home repository stays. Runs start in it.",
  branch: "Branch tasks start from",
  changeBranch: "Change branch",
  formHint: "Each task gets its own git worktree under .scv/worktrees, so your branch stays clean. A plain folder is changed in place.",
  projectName: "Project name",
  projectNameHint: "Leave it empty to use the folder's name.",
  projectNameEmpty: "The folder's name",
} as const;

export const homeOf = (project: Project): Root | undefined => project.roots[0];

export function folderName(path: string): string {
  return path.trim().split(/[\\/]+/).filter((part) => part !== "").at(-1) ?? "";
}

export type WorkFolder = { path: string; holds: string };

export const workFoldersOf = (projects: readonly Project[]): WorkFolder[] =>
  projects.flatMap((project) =>
    project.roots.flatMap((root, i) => {
      if (i > 0 && isFolder(root)) return [];
      const kept = i === 0 ? (isFolder(root) ? "shared files and backups" : "worktrees, shared files and backups") : "worktrees";
      return [{ path: `${visible(root.path)}/.scv`, holds: `${visible(project.name)}: ${kept}.` }];
    }),
  );

export const isFolder = (root: { kind: RootKind }): boolean => root.kind === "folder";

const nounOf = (kind: RootKind): string => (kind === "folder" ? "folder" : "repository");

export function headingOf(roots: readonly { kind: RootKind }[]): string {
  const folders = roots.filter(isFolder).length;
  return folders === 0 ? "Repositories" : folders === roots.length ? "Folders" : "Repositories and folders";
}

export const andList = (items: readonly string[]): string => (items.length < 2 ? items.join("") : `${items.slice(0, -1).join(", ")} and ${items.at(-1)}`);

const counted = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`;

function more(rest: readonly Root[]): string {
  const folders = rest.filter(isFolder).length;
  const repositories = rest.length - folders;
  if (folders === 0) return `${counted(repositories, "more repository", "more repositories")}`;
  if (repositories === 0) return `${counted(folders, "more folder", "more folders")}`;
  return `${counted(repositories, "more repository", "more repositories")} and ${counted(folders, "folder", "folders")}`;
}

const placeOf = (root: Root): string => (isFolder(root) ? `${root.path}, a folder` : `${root.path}, branch ${root.branch}`);

export function whereText(project: Project): string {
  const home = homeOf(project);
  if (home === undefined) return "";
  const rest = project.roots.slice(1);
  return `${placeOf(home)}${rest.length === 0 ? "" : `, and ${more(rest)}`}`;
}

export function foldersText(project: Project): string {
  const home = homeOf(project);
  if (home === undefined) return "";
  const rest = project.roots.slice(1);
  return rest.length === 0 ? home.path : `${home.path} and ${more(rest)}`;
}

export type Fact = { label: string; value: string; mono: boolean };

export function rootFacts(project: Project): Fact[] {
  if (project.roots.length === 1) {
    const [only] = project.roots;
    if (isFolder(only)) return [{ label: "Folder", value: only.path, mono: true }, { label: "Changes", value: "Made in place, never pushed", mono: false }];
    return [{ label: "Branch", value: only.branch, mono: false }, { label: "Folder", value: only.path, mono: true }];
  }
  return project.roots.map((root, i) => ({ label: i === 0 ? `${root.id} (home)` : root.id, value: placeOf(root), mono: true }));
}

const capital = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1);

export const legendOf = (index: number, count: number, kind: RootKind = "repository"): string =>
  count === 1 ? capital(nounOf(kind)) : index === 0 ? `Home ${nounOf(kind)}` : `${capital(nounOf(kind))} ${index + 1}`;

export const removeLabel = (index: number, kind: RootKind = "repository"): string => `Remove ${nounOf(kind)} ${index + 1}`;

export const projectAddedText = (project: Project): string => `Added ${project.name}.`;

export const rootMissedText = (path: string, problem: string, kind: RootKind = "repository"): string => `The ${nounOf(kind)} ${path} was not added: ${problem}`;

export const rootAddedText = (root: Root): string => `Added the ${nounOf(root.kind)} ${root.id}.`;

export const rootRemovedText = (id: string, kind: RootKind = "repository"): string => `Removed the ${nounOf(kind)} ${id} from the project.`;

export const branchSetText = (id: string, branch: string): string => `The repository ${id} now starts tasks from ${branch}.`;

export type Delivery = "changed" | "in_place" | "unchanged" | "pending";

export type RootLine = { root: string; base: string; folder: boolean; delivery: Delivery; commit: string; changes: FolderChanges | null; landing: Landing | null };

function deliveryOf(delivered: Task["delivery"][number] | undefined): Delivery {
  if (delivered === undefined) return "pending";
  if (delivered.changes) return "in_place";
  return delivered.commit ? "changed" : "unchanged";
}

export function rootLinesOf(task: Pick<Task, "bases" | "delivery" | "landings">, roots: readonly Pick<Root, "id" | "kind">[] = []): RootLine[] {
  return task.bases.map(({ root, commit }) => {
    const delivered = task.delivery.find((d) => d.root === root);
    return {
      root,
      base: commit,
      folder: roots.some((r) => r.id === root && isFolder(r)) || delivered?.changes !== undefined,
      delivery: deliveryOf(delivered),
      commit: delivered?.commit ?? "",
      changes: delivered?.changes ?? null,
      landing: task.landings.find((l) => l.root === root) ?? null,
    };
  });
}

export function changesText(changes: FolderChanges): string {
  return [
    changes.added.length === 0 ? "" : `${changes.added.length} added`,
    changes.changed.length === 0 ? "" : `${changes.changed.length} changed`,
    changes.removed.length === 0 ? "" : `${changes.removed.length} removed`,
    changes.left === 0 ? "" : `${changes.left} more not listed`,
  ]
    .filter((part) => part !== "")
    .join(", ");
}

export type ChangedFile = { path: string; kind: "added" | "changed" | "removed" };

export const changedFilesOf = (changes: FolderChanges): ChangedFile[] => [
  ...changes.added.map((path) => ({ path: visible(path), kind: "added" as const })),
  ...changes.changed.map((path) => ({ path: visible(path), kind: "changed" as const })),
  ...changes.removed.map((path) => ({ path: visible(path), kind: "removed" as const })),
];

export function deliveryText(line: RootLine): string {
  switch (line.delivery) {
    case "in_place":
      return line.changes === null ? "Changed in place." : `Changed in place: ${changesText(line.changes)}.`;
    case "changed":
      return `Changed, commit ${shortHash(line.commit)}.`;
    case "unchanged":
      return "Unchanged.";
    case "pending":
      return "Not handed in yet.";
  }
}

export const baseText = (line: RootLine): string => (line.folder ? "Started from the folder as it was." : `Started from ${shortHash(line.base)}.`);

export const inRoot = (label: string, root: string | undefined, several: boolean): string => (several && root ? `${label} in ${root}` : label);

export type PushLine = { root: string; kind: RootKind; changed: boolean; text: string };

export const pushLines = (roots: readonly Root[], pushed: readonly string[], branch: string): PushLine[] =>
  roots.map((root) => {
    if (isFolder(root)) return { root: root.id, kind: root.kind, changed: false, text: `Not pushed: a folder. Its files are changed in place in ${visible(root.path)}.` };
    const changed = pushed.includes(root.id);
    const remote = `the remote origin of ${visible(root.path)}`;
    return {
      root: root.id,
      kind: root.kind,
      changed,
      text: changed ? `Pushes ${visible(branch)} to ${remote}, with a draft pull request into ${visible(root.branch)}.` : `Unchanged. Nothing is pushed to ${remote}.`,
    };
  });

export const changedRoots = (task: Pick<Task, "delivery">): string[] => task.delivery.filter((d) => d.commit && !d.changes).map((d) => d.root);

export const inPlaceRoots = (task: Pick<Task, "delivery">): string[] => task.delivery.filter((d) => d.changes).map((d) => d.root);

export function planStartText(roots: readonly { kind: RootKind }[]): string {
  const start = "Approving creates these tasks and starts every one that is ready.";
  const folders = roots.filter(isFolder).length;
  if (folders === 0) return `${start} Each runs in its own git worktree, so the team's work stays off your current branch.`;
  if (folders === roots.length) return `${start} They change the files of ${folders === 1 ? "the folder" : "the folders"} in place, several at a time, and nothing is pushed.`;
  return `${start} Each runs in its own git worktree, so the team's work stays off your current branch, and changes folders in place.`;
}

export function startPlaceText(roots: readonly { kind: RootKind }[]): string {
  const folders = roots.filter(isFolder).length;
  if (folders === 0) return "The persona works in its own git worktree of the project, on its own branch, so its work stays off your current branch.";
  if (folders === roots.length) return "The persona changes the folder's files in place. Other tasks of the project may work there at the same time.";
  return "The persona works in its own git worktree of each repository, on its own branch, so its work stays off your current branch, and changes the folders in place.";
}

export const homeLabel = (project: Project): string => {
  const home = homeOf(project);
  return home === undefined ? "" : isFolder(home) ? "Folder" : home.branch;
};

export const autoPushText = (roots: readonly { kind: RootKind }[]): string =>
  roots.length > 0 && roots.every(isFolder)
    ? "It never pushes: a folder has nothing to push. The first plan of a project and a plan made again after you send one back always wait for you."
    : "It never pushes. The branch and the draft pull request always wait for your approval. The first plan of a project and a plan made again after you send one back always wait for you too.";

export const inPlaceText = (folders: readonly string[]): string =>
  folders.length === 1 ? `The folder ${visible(folders[0])} was changed in place. Nothing in it is pushed.` : `The folders ${andList(folders.map(visible))} were changed in place. Nothing in them is pushed.`;

export const taskPushLines = (task: Pick<Task, "bases" | "branch" | "delivery">, roots: readonly Root[]): PushLine[] =>
  pushLines(
    roots.filter((root) => task.bases.some((base) => base.root === root.id)),
    changedRoots(task),
    task.branch,
  );

export function pushIntro(task: Pick<Task, "branch" | "commit" | "delivery">): string {
  if (task.delivery.length < 2) return `Every check passed on ${shortHash(task.commit)}. Approving pushes ${task.branch} to origin and opens a draft pull request that lists the contract and the check results.`;
  return `Every check passed. Approving pushes ${task.branch} to origin in ${andList(changedRoots(task))} and opens a draft pull request in each that lists the contract and the check results.`;
}

export const shipPushText = (roots: readonly string[]): string =>
  roots.length < 2
    ? "Approving pushes this branch to origin and opens one draft pull request that lists every task and its checks."
    : `Approving pushes this branch to origin in ${andList(roots)} and opens one draft pull request in each that lists every task and its checks.`;

export type PushedLine = { root: string; text: string; pullRequest: string; pullLabel: string; compare: string; compareLabel: string };

export function pushedLinesOf(landings: readonly Landing[]): PushedLine[] {
  const several = landings.length > 1;
  return landings.map((l) => ({
    root: l.root,
    text: several ? `${l.root}: branch ${l.branch} is on origin.` : `Branch ${l.branch} is on origin.`,
    pullRequest: httpsOnly(l.pull_request),
    pullLabel: several ? `Open the draft pull request for ${l.root}` : "Open the draft pull request",
    compare: httpsOnly(l.compare),
    compareLabel: several ? `Compare the branch in ${l.root} on GitHub` : "Compare the branch on GitHub",
  }));
}

export function pushedFeedText(landings: readonly Landing[]): string {
  const opened = landings.filter((l) => l.pull_request !== "").length;
  if (landings.length === 0) return "Finished in place, with nothing to push";
  if (opened === 0) return "Pushed";
  return opened === 1 ? "Pushed with a draft pull request" : `Pushed with ${opened} draft pull requests`;
}
