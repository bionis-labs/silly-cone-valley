import type { RuntimeCheck } from "./api.ts";

export type RuntimeInfo = { label: string; bin: string; envVar: string; login: string; update: string; searchedIn: string; lead: string; optional: boolean };

const blockedLead = "No runs start until this is fixed. Waiting tasks start by themselves once the check passes.";

const looksIn = "~/.local/bin, ~/.claude/local, /opt/homebrew/bin and /usr/local/bin";

export const runtimeInfos: Record<string, RuntimeInfo> = {
  claude: { label: "Claude Code", bin: "claude", envVar: "SCV_CLAUDE_BIN", login: "claude", update: "claude update", searchedIn: looksIn, lead: blockedLead, optional: false },
  codex: { label: "Codex", bin: "codex", envVar: "SCV_CODEX_BIN", login: "codex login", update: "", searchedIn: "", lead: "", optional: true },
  antigravity: { label: "Antigravity", bin: "agy", envVar: "SCV_ANTIGRAVITY_BIN", login: "agy login", update: "agy update", searchedIn: "", lead: "", optional: true },
};

export const runtimeKinds: string[] = Object.keys(runtimeInfos);

export const runtimeInfoOf = (kind: string): RuntimeInfo =>
  runtimeInfos[kind] ?? { label: kind, bin: kind, envVar: `SCV_${kind.toUpperCase()}_BIN`, login: kind, update: "", searchedIn: "", lead: "", optional: true };

export const runtimeChoice = (): string => {
  const labels = runtimeKinds.map((kind) => runtimeInfoOf(kind).label);
  return labels.length < 2 ? labels.join("") : `${labels.slice(0, -1).join(", ")} or ${labels.at(-1)}`;
};

export const runtimeLabel = (kind: string): string => runtimeInfoOf(kind).label;

export const blockedRuntimeNeed = (kind: string): string => `${runtimeLabel(kind)} is not ready, so people who run on it cannot start runs.`;

export function runtimeBlocked(runtimes: Record<string, RuntimeCheck> | undefined, kind: string | undefined): boolean {
  return checkBlocked(runtimes?.[kind || "claude"]);
}

export function blockedRuntimes(runtimes: Record<string, { blocked: boolean }> | undefined, personas: { runtime?: string }[]): string[] {
  const used = new Set(personas.map((persona) => persona.runtime || "claude"));
  return runtimeKinds.filter((kind) => runtimes?.[kind]?.blocked === true && used.has(kind));
}

export function bannerRuntime(runtimes: Record<string, { blocked: boolean }> | undefined, personas: { runtime?: string }[]): string {
  const used = new Set(personas.map((persona) => persona.runtime || "claude"));
  const kinds = runtimeKinds.filter((kind) => used.has(kind));
  return kinds.find((kind) => runtimes?.[kind]?.blocked === true) ?? kinds[0] ?? "claude";
}

export type RuntimeNotice = { blocked: boolean; title: string; lead: string; fix: string };

const kindOf = (check: RuntimeCheck): string => check.kind || "claude";

export function runtimeNotice(check: RuntimeCheck | null | undefined): RuntimeNotice | null {
  if (check === null || check === undefined) return null;
  const info = runtimeInfoOf(kindOf(check));
  const { label } = info;
  const blocked = (title: string, fix: string): RuntimeNotice => ({ blocked: true, title, lead: info.lead, fix });
  switch (check.state) {
    case "missing":
      return blocked(`${label} was not found`, `Install ${label}, then choose Check again.${info.searchedIn === "" ? "" : ` This app also looks in ${info.searchedIn}.`} If it is somewhere else, set \`${info.envVar}\` to its full path and restart the app.`);
    case "too_old":
      return blocked(`${label} ${check.found} is too old`, `This app needs ${check.minimum} or newer. ${info.update === "" ? `Update ${label}` : `Run \`${info.update}\` in a terminal`}, then choose Check again.`);
    case "unknown_version":
      return check.printed
        ? blocked(`${label} printed a version this app cannot read (${check.printed})`, `Update or reinstall ${label}, then choose Check again.`)
        : blocked(`The version of ${label} could not be read`, `Run \`${info.bin} --version\` in a terminal. If it prints nothing or an error, reinstall ${label}, then choose Check again.`);
    case "not_signed_in":
      return blocked(`${label} is not signed in`, `Run \`${info.login}\` in a terminal and sign in, then choose Check again. This app never sees your login.`);
    case "ok_newer_minor":
      return { blocked: false, title: `${label} ${check.found} is newer than the version this app was tested on`, lead: "Runs are not blocked.", fix: `Tested on ${check.tested}.` };
    default:
      return check.blocked ? blocked(`${label} cannot be used`, "Choose Check again.") : null;
  }
}

export function runtimeUsing(check: RuntimeCheck | null | undefined): string | null {
  if (check === null || check === undefined || check.blocked || check.path === "") return null;
  return `Using ${runtimeLabel(kindOf(check))} ${check.found} at ${check.path}.`;
}

export const checkBlocked = (check: RuntimeCheck | null | undefined): boolean => check?.blocked ?? false;

export const plainText = (text: string): string => text.replaceAll("`", "");

export type Piece = { text: string; code: boolean };

export function pieces(text: string): Piece[] {
  return text.split("`").map((part, i) => ({ text: part, code: i % 2 === 1 })).filter((piece) => piece.text !== "");
}
