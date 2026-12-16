import { ApiError } from "./api.ts";
import { dateTime, shortHash, visible } from "./format.ts";

export type SkillSource = "shipped" | "installed";
export type OriginKind = "shipped" | "folder" | "text" | "address" | "catalogue" | "github" | "global";
export type SourceKind = "folder" | "text" | "address" | "catalogue" | "github";
export type SkillRequest =
  | { kind: "folder" | "text" | "address"; value: string }
  | { kind: "catalogue" | "global"; name: string }
  | { kind: "github"; source: string; path: string; ref: string };
export type CatalogueRole = { role: string; tier: "core" | "also" };
export type CatalogueSkill = { name: string; source: string; path: string; commit: string; user_run: boolean; description: string; roles: CatalogueRole[]; installed: boolean };
export type SkillOrigin = { kind: OriginKind; detail: string; at: string | null; source: string; path: string; commit: string };
export type SkillFileInfo = { path: string; size: number; script: boolean; unshown: string };
export type SkillInfo = {
  id: string; description: string; source: SkillSource; hash: string; size: number; files: SkillFileInfo[]; ignored: string[];
  origin: SkillOrigin; modified: boolean; damaged: string; default_roles: string[]; enabled_for: string[];
};
export type SkillPersona = { id: string; name: string; role: string; enabled: string[] };
export type SkillLimits = { max_bytes: number; max_files: number; max_file_bytes: number; max_description: number };
export type SkillsSnapshot = { skills: SkillInfo[]; personas: SkillPersona[]; catalogue: CatalogueSkill[]; limits: SkillLimits; not_refreshed?: { name: string; reason: string }[] };

export const notRefreshedText = (names: readonly string[]): string => `${names.length === 1 ? "One installed skill could not be updated from its source" : `${names.length} installed skills could not be updated from their source`} and may be missing files: ${names.join(", ")}. The app tries again each time it starts.`;
export type SkillTextFile = SkillFileInfo & { text: string };
export type SkillDetail = SkillInfo & { contents: SkillTextFile[] };
export type SkillReview = { skill: SkillDetail | null; skipped: string[]; asked: string; commit: string; choose: string[] };
export type GlobalSkill = { name: string; damaged: string; in_library: boolean; in_catalogue: boolean };
export type GlobalSkills = { skills: GlobalSkill[] };

export const sourceOptions: { value: SourceKind; label: string; fieldLabel: string; hint: string }[] = [
  { value: "folder", label: "A folder on this computer", fieldLabel: "Full path of the folder", hint: "The folder that holds SKILL.md, like /Users/you/skills/small-changes. Links are never followed." },
  { value: "text", label: "Pasted text", fieldLabel: "The text of SKILL.md", hint: "The whole file, starting with the three hyphens, the name and the description." },
  { value: "address", label: "An address", fieldLabel: "Address of a SKILL.md (https)", hint: "The app fetches this one file itself and stays on the site you name." },
  { value: "catalogue", label: "A catalogue skill, by name", fieldLabel: "Name of the skill", hint: "The name in the catalogue below, like systematic-debugging. The app fetches the commit the catalogue pins." },
  { value: "github", label: "A GitHub repository", fieldLabel: "Repository, as owner/name or a github.com address", hint: "A repository with one skill at the top, or a folder in it. A repository with several skills lists them for you to pick." },
];

export const installedNote = "Off for every persona until you switch it on.";

export const libraryIntro = "Short instruction texts that personas read when they apply; the app never runs a script a skill holds.";

export const reviewWarning =
  "Read all of it. A skill is your own instruction to the persona. It can ask for anything their tools allow, but it cannot give them a tool, a permission or a folder they do not already have.";

export const offeredNote =
  "Every run of a persona lists these: tasks, reviews, planning, research and your own conversation with them. Skills in your own Claude folder that are not on this list are hidden from them.";

export const whyListNote = "Only these are listed to the persona, because a persona that sees skills it was not recommended wastes context and picks the wrong one.";

export const catalogueIntro = "Public skills, each pinned to one commit of its repository, recommended by role. Install reads the whole skill first, and installs only what you read.";

export const globalIntro = "Skills in your own Claude folder. Copy puts a copy in the app's library, so every persona gets the same version whatever you change later. The folder itself is never touched.";

export const noCapabilityNote = "This version of the engine cannot change skills.";

export function sizeText(bytes: number): string {
  if (bytes < 1024) return "under 1 KB";
  return `${Math.round(bytes / 1024)} KB`;
}

export function fileCountText(count: number): string {
  return count === 1 ? "1 file" : `${count} files`;
}

const plurals: Record<string, string> = {
  host: "the host", architect: "architects", pm: "product managers", builder: "builders", qa: "testers", reviewer: "reviewers",
  researcher: "researchers", legal: "legal", growth: "growth", devops: "devops", ux: "designers",
};

export const roleWord = (role: string): string => plurals[role] ?? role;

export function rolesText(roles: string[]): string {
  const words = roles.map(roleWord);
  if (words.length <= 1) return words.join("");
  return `${words.slice(0, -1).join(", ")} and ${words[words.length - 1]}`;
}

export function defaultNote(skill: Pick<SkillInfo, "source" | "default_roles">): string {
  return skill.source === "shipped" && skill.default_roles.length > 0 ? `On by default for ${rolesText(skill.default_roles)}.` : installedNote;
}

export function originText(origin: SkillOrigin): string {
  const when = origin.at === null ? "" : ` on ${dateTime(origin.at)}`;
  switch (origin.kind) {
    case "shipped":
      return "Ships with the app and is updated with it.";
    case "folder":
      return `Installed${when} from the folder ${visible(origin.detail)}.`;
    case "address":
      return `Installed${when} from ${visible(origin.detail)}.`;
    case "catalogue":
    case "github":
      return `Installed${when} from ${repositoryText(origin)}.`;
    case "global":
      return `Installed${when} from your own skills on this computer.`;
    default:
      return `Installed${when} from pasted text.`;
  }
}

function hostOf(address: string): string {
  try {
    return new URL(address).hostname;
  } catch {
    return "";
  }
}

function repositoryText(origin: SkillOrigin): string {
  const folder = origin.path === "" || origin.path === "." ? "" : `, the folder ${visible(origin.path)}`;
  const commit = origin.commit === "" ? "" : `, commit ${shortHash(origin.commit)}`;
  return `${visible(origin.source)}${folder}${commit}`;
}

export function reviewOriginText(origin: SkillOrigin, asked: string): string {
  switch (origin.kind) {
    case "catalogue":
    case "github":
      return `From ${repositoryText(origin)}.`;
    case "global":
      return "From your own skills on this computer. The app reads that folder and never changes it.";
    case "folder":
      return `From the folder ${visible(origin.detail)}.`;
    case "address": {
      if (asked === "" || asked === origin.detail) return `From the address ${visible(origin.detail)}.`;
      const typed = hostOf(asked);
      const final = hostOf(origin.detail);
      return typed !== "" && final !== "" && typed !== final
        ? `Fetched from ${visible(final)} after a redirect from ${visible(typed)}. The address is ${visible(origin.detail)}.`
        : `From the address ${visible(origin.detail)}. You typed ${visible(asked)} and the site answered from there, on the same site.`;
    }
    default:
      return "From pasted text.";
  }
}

export function lineCount(text: string): number {
  return text === "" ? 0 : text.split("\n").length - (text.endsWith("\n") ? 1 : 0);
}

export type SwitchState = { on: boolean; byDefault: boolean; reason: string };

export function switchState(skill: SkillInfo, persona: SkillPersona): SwitchState {
  const on = persona.enabled.includes(skill.id);
  const byDefault = skill.default_roles.includes(persona.role);
  if (on) return { on, byDefault, reason: "" };
  if (skill.damaged !== "") return { on, byDefault, reason: `Damaged (${skill.damaged}), so it is not offered. Remove it on the Skills page.` };
  if (skill.modified) return { on, byDefault, reason: "Changed outside the app since it was installed, so it is not offered. Remove it and install it again." };
  return { on, byDefault, reason: "" };
}

export function switchHint(skill: SkillInfo, state: SwitchState): string {
  if (state.on && state.byDefault) return "On by default for their role.";
  if (state.on) return "Switched on by you.";
  if (state.byDefault) return "Off. You switched it off, though it is on by default for their role.";
  return "";
}

export function skillProblem(error: unknown, fallback: (error: unknown) => string): string {
  if (error instanceof ApiError && error.field) return error.message.replace(new RegExp(`^${error.field}: `), "");
  return fallback(error).replace(/^invalid: /, "");
}

const emptyProblems: Record<SourceKind, string> = {
  text: "Paste the text of SKILL.md first.",
  folder: "Type the full path of the folder first.",
  address: "Type the address first.",
  catalogue: "Type the name of a catalogue skill first.",
  github: "Type the repository first, like anthropics/skills.",
};

export type GithubParts = { source: string; path: string; ref: string };

export function parseGithub(input: string): GithubParts | null {
  let text = input.trim().replace(/\/+$/, "");
  const prefix = /^https:\/\/github\.com\//i;
  const addressed = prefix.test(text);
  text = text.replace(prefix, "").replace(/\.git$/, "");
  const parts = text.split("/");
  if (parts.length < 2 || !parts.slice(0, 2).every((part) => /^[A-Za-z0-9_.-]+$/.test(part))) return null;
  const source = `${parts[0]}/${parts[1]}`;
  if (parts.length === 2) return { source, path: "", ref: "" };
  if (!addressed || parts[2] !== "tree" || parts.length < 4) return null;
  return { source, ref: parts[3], path: parts.slice(4).join("/") };
}

const githubProblem = "Type the repository as owner/name, like anthropics/skills, or paste its github.com address.";

export type SourceFields = { value: string; path: string; ref: string };

export function requestOf(kind: SourceKind, fields: SourceFields): SkillRequest | string {
  if (fields.value.trim() === "") return emptyProblems[kind];
  switch (kind) {
    case "catalogue":
      return { kind, name: fields.value.trim() };
    case "github": {
      const parts = parseGithub(fields.value);
      if (parts === null) return githubProblem;
      return { kind, source: parts.source, path: fields.path.trim() || parts.path, ref: fields.ref.trim() || parts.ref };
    }
    default:
      return { kind, value: fields.value };
  }
}

export function payloadOf(request: SkillRequest): Record<string, unknown> {
  switch (request.kind) {
    case "catalogue":
      return { catalogue: request.name };
    case "global":
      return { name: request.name };
    case "github":
      return { github: { source: request.source, path: request.path, ref: request.ref } };
    default:
      return { source: request.kind, value: request.value };
  }
}

export function enabledNames(skill: SkillInfo, personas: SkillPersona[]): string[] {
  return skill.enabled_for.map((id) => personas.find((p) => p.id === id)?.name ?? id);
}

export type CatalogueBy = "source" | "role";
export type CatalogueQuery = { by: CatalogueBy; role: string; text: string };
export type CatalogueGroup = { key: string; title: string; entries: { entry: CatalogueSkill; tier: "core" | "also" | null }[]; installed: number };

const tierRank = (tier: "core" | "also" | null) => (tier === "core" ? 0 : tier === "also" ? 1 : 2);

function matches(entry: CatalogueSkill, text: string): boolean {
  const needle = text.trim().toLowerCase();
  return needle === "" || entry.name.toLowerCase().includes(needle) || entry.description.toLowerCase().includes(needle) || entry.source.toLowerCase().includes(needle);
}

export function catalogueGroups(catalogue: CatalogueSkill[], query: CatalogueQuery): CatalogueGroup[] {
  const groups = new Map<string, CatalogueGroup>();
  const add = (key: string, title: string, entry: CatalogueSkill, tier: "core" | "also" | null) => {
    const group = groups.get(key) ?? { key, title, entries: [], installed: 0 };
    group.entries.push({ entry, tier });
    if (entry.installed) group.installed++;
    groups.set(key, group);
  };
  for (const entry of catalogue) {
    if (!matches(entry, query.text)) continue;
    const forRole = query.role === "" ? null : entry.roles.find((r) => r.role === query.role);
    if (query.role !== "" && forRole === undefined) continue;
    if (query.by === "source") add(entry.source, entry.source, entry, forRole?.tier ?? null);
    else for (const r of entry.roles) if (query.role === "" || r.role === query.role) add(r.role, roleTitle(r.role), entry, r.tier);
  }
  const list = [...groups.values()];
  for (const group of list) group.entries.sort((a, b) => tierRank(a.tier) - tierRank(b.tier) || a.entry.name.localeCompare(b.entry.name));
  return list.sort((a, b) => a.title.localeCompare(b.title));
}

export const roleTitle = (role: string): string => {
  const word = roleWord(role);
  return word.charAt(0).toUpperCase() + word.slice(1);
};

export function catalogueRoles(catalogue: CatalogueSkill[]): string[] {
  return [...new Set(catalogue.flatMap((entry) => entry.roles.map((r) => r.role)))].sort((a, b) => roleWord(a).localeCompare(roleWord(b)));
}

export const tierWord = (tier: "core" | "also" | null): string => (tier === "core" ? "Recommended" : tier === "also" ? "Also offered" : "");

export const userRunNote = "Read by file path: the persona opens its SKILL.md instead of loading it as a command.";

export function catalogueCountText(shown: number, total: number): string {
  return shown === total ? `${total} skills` : `${shown} of ${total} skills`;
}

export type Tier = "platform" | "core" | "also" | "other";
export type RecommendedRow = { skill: SkillInfo; entry: CatalogueSkill | null } | { skill: null; entry: CatalogueSkill; onComputer: boolean };
export type RecommendedGroup = { tier: Tier; title: string; hint: string; rows: RecommendedRow[] };

const tierText: Record<Tier, { title: string; hint: string }> = {
  platform: { title: "Platform skills", hint: "Written for this app's tools. On for their role." },
  core: { title: "Recommended for their role", hint: "On by default once installed." },
  also: { title: "Also offered", hint: "Off until you switch it on." },
  other: { title: "Other skills in the library", hint: "Not recommended for their role." },
};

export function recommendedGroups(snapshot: SkillsSnapshot, role: string, onComputer: ReadonlySet<string>): RecommendedGroup[] {
  const library = new Map(snapshot.skills.filter((skill) => skill.damaged === "").map((skill) => [skill.id, skill]));
  const used = new Set<string>();
  const byName = (a: RecommendedRow, b: RecommendedRow) => (a.skill?.id ?? a.entry!.name).localeCompare(b.skill?.id ?? b.entry!.name);
  const groups: RecommendedGroup[] = [];
  const platform: RecommendedRow[] = [];
  for (const skill of library.values()) {
    if (skill.source === "shipped" && skill.default_roles.includes(role)) {
      platform.push({ skill, entry: null });
      used.add(skill.id);
    }
  }
  groups.push({ tier: "platform", ...tierText.platform, rows: platform.sort(byName) });
  for (const tier of ["core", "also"] as const) {
    const rows: RecommendedRow[] = [];
    for (const entry of snapshot.catalogue) {
      if (entry.roles.find((r) => r.role === role)?.tier !== tier || used.has(entry.name)) continue;
      used.add(entry.name);
      const skill = library.get(entry.name);
      rows.push(skill === undefined ? { skill: null, entry, onComputer: onComputer.has(entry.name) } : { skill, entry });
    }
    groups.push({ tier, ...tierText[tier], rows: rows.sort(byName) });
  }
  const other = [...library.values()].filter((skill) => !used.has(skill.id)).map((skill): RecommendedRow => ({ skill, entry: null }));
  groups.push({ tier: "other", ...tierText.other, rows: other.sort(byName) });
  return groups.filter((group) => group.rows.length > 0);
}

export function installedToast(id: string, tier: Tier, persona: string): string {
  return tier === "core" ? `Installed ${id}. It is on for ${persona} from their next run.` : `Installed ${id}. It is off for ${persona} until you switch it on.`;
}

export function globalSkillState(skill: GlobalSkill): string {
  if (skill.damaged !== "") return `Cannot be read: ${visible(skill.damaged)}.`;
  if (skill.in_library) return "Already in the library.";
  return skill.in_catalogue ? "In the catalogue too, pinned to a commit." : "";
}

export type BulkScope = { scope: "floor" | "all" } | { scope: "role"; role: string };
export type BulkItem = { name: string; description: string; source: string; path: string; commit: string; hash: string; size: number; skipped: string[]; roles: string[] };
export type BulkReason = { name: string; reason: string };
export type BulkReview = { items: BulkItem[]; failed: BulkReason[]; left: BulkReason[]; size: number };
export type BulkResult = { installed: string[]; already: string[]; failed: BulkReason[] };
export type BulkProgress = { phase: "idle" | "previewing" | "installing"; done: number; total: number };

export const roleCount = Object.keys(plurals).length;

export function floorRoles(personas: SkillPersona[]): string[] {
  return [...new Set(personas.map((persona) => persona.role))];
}

export function bulkScopeOptions(personas: SkillPersona[]): { value: "floor" | "all"; label: string }[] {
  const floor = floorRoles(personas).length;
  return [
    { value: "floor", label: `Roles on the floor now (${floor})` },
    { value: "all", label: `All ${roleCount} roles` },
  ];
}

export const bulkTitle = "Install all recommended";

export function totalSizeText(bytes: number): string {
  return bytes >= 1024 * 1024 ? `${(bytes / (1024 * 1024)).toFixed(1)} MB` : sizeText(bytes);
}

export function hashesOf(review: BulkReview): Record<string, string> {
  return Object.fromEntries(review.items.map((item) => [item.name, item.hash]));
}

export function bulkSummaryText(review: BulkReview): string {
  const repositories = new Set(review.items.map((item) => `${item.source}@${item.commit}`)).size;
  const skills = review.items.length === 1 ? "1 skill" : `${review.items.length} skills`;
  return `${skills} from ${repositories === 1 ? "1 repository" : `${repositories} repositories`}, ${totalSizeText(review.size)} in all.`;
}

export function bulkProgressText(progress: BulkProgress, label: "Reading" | "Installing"): string {
  return progress.total === 0 ? `${label}.` : `${label} ${Math.min(progress.done, progress.total)} of ${progress.total}.`;
}

export function bulkResultText(result: BulkResult): string {
  const parts = [`Installed ${result.installed.length}`];
  if (result.already.length > 0) parts.push(`${result.already.length} already there`);
  if (result.failed.length > 0) parts.push(`${result.failed.length} failed`);
  return `${parts.join(", ")}.`;
}

export function bulkNothingText(review: BulkReview): string {
  if (review.failed.length > 0) return "None of the recommended skills could be read.";
  return review.left.length > 0 ? "Every recommended skill is already installed or has nothing to install." : "No role has recommended skills to install.";
}

export function bulkPayload(scope: BulkScope): Record<string, unknown> {
  return scope.scope === "role" ? { scope: "role", role: scope.role } : { scope: scope.scope };
}

export function missingCount(group: RecommendedGroup): number {
  return group.rows.filter((row) => row.skill === null).length;
}
