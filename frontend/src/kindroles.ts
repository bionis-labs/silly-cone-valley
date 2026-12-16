export type TaskKindName = "code" | "document" | "research";

export const kindRoles: Record<TaskKindName, string[]> = {
  code: ["builder", "qa", "devops", "ux"],
  document: ["architect", "builder", "pm", "qa", "legal", "growth", "devops", "ux"],
  research: ["researcher", "pm", "growth", "legal", "ux"],
};

export const kindsOfRole = (role: string): TaskKindName[] => (Object.keys(kindRoles) as TaskKindName[]).filter((kind) => kindRoles[kind].includes(role));

export function takesLine(role: string): string {
  const words = kindsOfRole(role);
  const list = words.length < 2 ? (words[0] ?? "") : `${words.slice(0, -1).join(", ")} and ${words[words.length - 1]}`;
  return `${list} tasks`;
}
