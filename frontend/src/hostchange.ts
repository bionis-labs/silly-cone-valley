import type { Store } from "./store.ts";

export function onHostChange(store: Pick<Store, "onEvent">, reload: () => void): () => void {
  const running = new Set<string>();
  return store.onEvent((event) => {
    if (event.type === "tool.requested" && event.data.tool === "mcp__scv__app_change") running.add(event.data.tool_use_id);
    if (event.type === "tool.completed" && running.delete(event.data.tool_use_id) && !event.data.is_error) reload();
  });
}
