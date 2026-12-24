import type { AnyEvent } from "./events.ts";

export type FeedKind = "owner" | "assistant" | "tool" | "request" | "turn" | "notice" | "problem";

export type FeedEntry = {
  key: string;
  seq: number;
  at: string;
  kind: FeedKind;
  title: string;
  detail?: string;
  mono?: boolean;
  status?: "open" | "allowed" | "denied" | "expired" | "done" | "failed";
  note?: string;
  approvalId?: string;
};

const breakerTitles: Record<string, string> = {
  steer: "Told to change approach",
  stop: "Stopped by a circuit breaker",
  freeze: "Coned off by a circuit breaker",
};

export function breakerTitle(action: string, enforced: boolean): string {
  if (action === "") return "Circuit breakers lost this run's history";
  const title = breakerTitles[action] ?? "A circuit breaker tripped";
  return enforced ? title : `${title} (breakers are off, nothing was done)`;
}

const scheduled = /^Scheduled: [^\n]*\n(?:The schedule ran\.|Run by hand\.|This schedule stopped working\. Tell the owner\.)/;

export const isScheduled = (text: string): boolean => scheduled.test(text);

export class Feed {
  readonly entries: FeedEntry[] = [];
  private lastSeq = 0;
  private loaded = false;
  private handed = false;
  private pending: AnyEvent[] = [];
  private byTool = new Map<string, FeedEntry>();
  private byApproval = new Map<string, FeedEntry>();

  get isLoaded() {
    return this.loaded;
  }

  get handedIn() {
    return this.handed;
  }

  endedAs(outcome: string) {
    return this.handed && outcome === "stopped" ? "handed_in" : outcome;
  }

  get cursor() {
    return this.lastSeq;
  }

  load(history: AnyEvent[]) {
    for (const event of history) this.take(event);
    this.loaded = true;
    const waiting = this.pending;
    this.pending = [];
    for (const event of waiting) this.take(event);
  }

  add(event: AnyEvent): boolean {
    if (!this.loaded) {
      this.pending.push(event);
      return false;
    }
    return this.take(event);
  }

  private take(event: AnyEvent): boolean {
    if (event.seq <= this.lastSeq) return false;
    this.lastSeq = event.seq;
    return this.apply(event);
  }

  private push(entry: FeedEntry) {
    this.entries.push(entry);
    return true;
  }

  private apply(event: AnyEvent): boolean {
    const base = { key: String(event.seq), seq: event.seq, at: event.at };
    switch (event.type) {
      case "run.started":
        return this.push({ ...base, kind: "notice", title: "Run started", detail: event.data.model });
      case "run.init.validated":
        return this.push({ ...base, kind: "notice", title: `Claude CLI ${event.data.cli_version} is ready`, detail: event.data.note });
      case "run.message":
        return this.push({
          ...base,
          kind: event.data.role === "owner" ? "owner" : "assistant",
          title: event.data.role !== "owner" ? "Reply" : isScheduled(event.data.text) ? "Schedule" : "You",
          detail: event.data.text,
        });
      case "tool.requested":
        return this.requested(base, event.data);
      case "tool.completed":
        return this.completed(event.data);
      case "approval.opened":
        return this.opened(base, event.data);
      case "approval.decided":
        return this.closed(event.data.approval_id, event.data.decision === "allow" ? "allowed" : "denied", event.data.note);
      case "approval.expired":
        return this.closed(event.data.approval_id, "expired", event.data.reason);
      case "run.turn.completed":
        if (event.data.is_error && event.data.terminal_reason.startsWith("aborted")) {
          return this.push({ ...base, kind: "turn", title: "Turn stopped" });
        }
        return this.push({
          ...base,
          kind: event.data.is_error ? "problem" : "turn",
          title: event.data.is_error ? "The turn ended with an error" : "Turn finished",
          detail: `${event.data.input + event.data.cache_read + event.data.cache_write} tokens in, ${event.data.output} out`,
        });
      case "run.turn.interrupted":
        return this.push({
          ...base,
          kind: "notice",
          title: event.data.escalated ? "Interrupt forced the process to stop" : "You interrupted the turn",
        });
      case "run.breaker_tripped":
        return this.push({ ...base, kind: "problem", title: breakerTitle(event.data.action, event.data.enforced), detail: event.data.detail });
      case "run.interrupted":
        return this.push({ ...base, kind: "problem", title: "Run interrupted", detail: event.data.reason });
      case "run.hibernated":
        return this.push({ ...base, kind: "notice", title: "Run is away" });
      case "run.resumed":
        return this.push({ ...base, kind: "notice", title: "Run resumed", detail: event.data.note });
      case "run.ended":
        return this.push({ ...base, kind: "notice", title: "Run ended", detail: this.endedAs(event.data.outcome) });
      default:
        return false;
    }
  }

  private requested(base: { key: string; seq: number; at: string }, data: { tool_use_id: string; tool: string; input: string; verdict: string }) {
    if (data.verdict === "ask") return false;
    const entry: FeedEntry = {
      ...base,
      kind: "tool",
      title: data.tool,
      detail: data.input,
      mono: true,
      status: data.verdict === "deny" ? "denied" : undefined,
      note: data.verdict === "left_to_runtime" ? "your Claude settings decide" : data.verdict,
    };
    this.byTool.set(data.tool_use_id, entry);
    return this.push(entry);
  }

  private completed(data: { tool_use_id: string; is_error: boolean }) {
    const entry = this.byTool.get(data.tool_use_id);
    if (!entry) return false;
    entry.status = data.is_error ? "failed" : "done";
    if (entry.title === "mcp__scv__work_submit" && !data.is_error) this.handed = true;
    return true;
  }

  private opened(base: { key: string; seq: number; at: string }, data: { approval_id: string; tool: string; input: string; tier: string }) {
    const entry: FeedEntry = {
      ...base,
      kind: "request",
      title: data.tool,
      detail: data.input,
      mono: true,
      status: "open",
      note: data.tier,
      approvalId: data.approval_id,
    };
    this.byApproval.set(data.approval_id, entry);
    return this.push(entry);
  }

  private closed(approvalId: string, status: "allowed" | "denied" | "expired", note: string) {
    const entry = this.byApproval.get(approvalId);
    if (!entry) return false;
    entry.status = status;
    entry.note = note;
    return true;
  }
}
