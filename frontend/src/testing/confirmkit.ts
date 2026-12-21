export type ConfirmationWire = { id: string; command: string; text: string; persona_id: string; approval_id: string; requested_at: string; state: string; decided_at: string; outcome: string; reason: string; finished_at: string; goal_id?: string; task_id?: string };

export const confirmationWire = (extra: Partial<ConfirmationWire> = {}): ConfirmationWire => ({
  id: "c1",
  command: "goal.ship",
  text: "Push the goal.",
  persona_id: "",
  approval_id: "",
  requested_at: "2026-12-08T14:05:00Z",
  state: "open",
  decided_at: "",
  outcome: "",
  reason: "",
  finished_at: "",
  ...extra,
});

export const parked = (extra: Partial<ConfirmationWire> = {}) => () => ({ status: 202, body: { accepted: false, code: "confirmation_required", confirmation: confirmationWire(extra) } });

export const longRequest = (lines = 40): string => ["Push 3 branches.", ...Array.from({ length: lines }, (_, i) => `line ${i + 1} of the request`)].join("\n");
