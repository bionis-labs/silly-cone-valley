const targetKeys: Record<string, string> = {
  Bash: "command",
  Read: "file_path",
  Edit: "file_path",
  MultiEdit: "file_path",
  Write: "file_path",
  NotebookEdit: "notebook_path",
  Grep: "pattern",
  Glob: "pattern",
  WebFetch: "url",
  WebSearch: "query",
  mcp__scv__web_fetch: "url",
};

export type CallFace = { name: string; target: string; body: string; syntax: "shell" | "json" | "text" };

export const toolName = (tool: string): string => tool.replace(/^mcp__scv__/, "").replace(/^mcp__/, "").replace(/__/g, " ").replace(/_/g, " ");

function parsed(input: string): Record<string, unknown> | null {
  try {
    const value: unknown = JSON.parse(input);
    return typeof value === "object" && value !== null && !Array.isArray(value) ? (value as Record<string, unknown>) : null;
  } catch {
    return null;
  }
}

export function faceOf(tool: string, input: string): CallFace {
  const fields = parsed(input);
  const name = toolName(tool);
  if (fields === null) return { name, target: input.split("\n")[0]!.trim(), body: input, syntax: "text" };
  const key = targetKeys[tool];
  const chosen = key === undefined ? undefined : fields[key];
  if (typeof chosen === "string") return { name, target: chosen.split("\n")[0]!.trim(), body: key === "command" ? chosen : JSON.stringify(fields, null, 2), syntax: key === "command" ? "shell" : "json" };
  const empty = Object.keys(fields).length === 0;
  return { name, target: empty ? "" : JSON.stringify(fields), body: empty ? "" : JSON.stringify(fields, null, 2), syntax: "json" };
}
