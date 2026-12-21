export type PushView = { enabled: boolean; projectId: string; hasKey: boolean; phones: number; ready: boolean };

const record = (raw: unknown): Record<string, unknown> => (typeof raw === "object" && raw !== null && !Array.isArray(raw) ? (raw as Record<string, unknown>) : {});

export function parsePush(raw: unknown): PushView {
  const wire = record(raw);
  const enabled = wire.enabled === true;
  const hasKey = wire.has_key === true;
  const hasSettings = Object.keys(record(wire.settings)).length > 0;
  const phones = typeof wire.phones === "number" && Number.isInteger(wire.phones) && wire.phones > 0 ? wire.phones : 0;
  return { enabled, projectId: typeof wire.project_id === "string" ? wire.project_id : "", hasKey, phones, ready: enabled && hasKey && hasSettings };
}

export const pushRows = (view: PushView): { label: string; value: string }[] => [
  { label: "Project", value: view.projectId === "" ? "None" : view.projectId },
  { label: "Key", value: view.hasKey ? "Saved" : "None" },
  { label: "Phones", value: String(view.phones) },
];
