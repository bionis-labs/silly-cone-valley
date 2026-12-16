import type { ThreadItem } from "./api.ts";
import { newDraft, TITLE_LIMIT, type EditState } from "./knowledgemodel.ts";

export const keepWords = "Keep this";
export const goalWords = "Make it a goal";

export const keepLabel = (who: string): string => `${keepWords}, reply from ${who}`;
export const goalLabel = (who: string): string => `${goalWords}, reply from ${who}`;
export const keepDialogTitle = (who: string): string => `Keep this reply from ${who}`;
export const goalDialogTitle = (who: string): string => `Make a goal from ${who}'s reply`;
export const keptText = (title: string): string => `Kept “${title}” in Knowledge.`;

export function replyTextOf(item: ThreadItem): string | null {
  return item.kind === "persona" && item.text.trim() !== "" ? item.text : null;
}

const LEAD_LIMIT = 400;
const ELLIPSIS = "…";

function withoutMarks(line: string): string {
  let rest = line;
  for (;;) {
    const next = rest.replace(/^(?:#{1,6}|>|[-*+]|\d{1,3}[.)])\s+/, "").replace(/^>+/, "");
    if (next === rest) break;
    rest = next;
  }
  const wrapped = /^(\*\*|__|\*|_|`)(.+)\1$/.exec(rest);
  return wrapped === null ? rest : wrapped[2]!;
}

export function titleOfReply(text: string): string {
  const lead = text.split(/\r\n|\r|\n/, 40).map((line) => line.trim()).find((line) => line !== "") ?? "";
  const line = withoutMarks(lead.slice(0, LEAD_LIMIT)).replace(/[\p{Cc}؜‎‏‪-‮⁦-⁩]/gu, " ").replace(/\s+/g, " ").trim();
  const letters = [...line];
  if (letters.length <= TITLE_LIMIT) return line;
  const room = letters.slice(0, TITLE_LIMIT - 1);
  const space = room.lastIndexOf(" ");
  return `${(space > TITLE_LIMIT / 2 ? room.slice(0, space) : room).join("").trimEnd()}${ELLIPSIS}`;
}

export function keepState(text: string, projectId = ""): EditState {
  const blank = newDraft(projectId === "" ? { level: "global", project_id: "", root_id: "" } : { level: "project", project_id: projectId, root_id: "" });
  const draft = { ...blank.draft, title: titleOfReply(text), text };
  return { ...blank, draft, base: { hash: "", draft } };
}

function projectOfCard(item: ThreadItem, projectOfGoal: (goalId: string) => string): string {
  if (item.kind === "goal") return item.goal.project_id;
  if (item.kind === "task") return projectOfGoal(item.task.goal_id);
  if (item.kind === "room") return projectOfGoal(item.room.goal_id);
  return "";
}

export function projectOfThread(items: readonly ThreadItem[], item: ThreadItem, projectOfGoal: (goalId: string) => string): string {
  const at = items.indexOf(item);
  if (at < 0) return "";
  const before = items.slice(0, at).reverse();
  const after = items.slice(at + 1);
  for (const other of [...before, ...after]) {
    const project = projectOfCard(other, projectOfGoal);
    if (project !== "") return project;
  }
  return "";
}
