import type { Thread } from "./api.ts";
import type { Route } from "./router.ts";

export const dockShortcutKey = "C";

export const sideLayoutQuery = "(min-width: 62rem)";

export type DockLayout = "side" | "sheet";

export const dockLayout = (wide: boolean): DockLayout => (wide ? "side" : "sheet");

export type Seen = { persona: string; seq: number };

export const onHostThread = (route: Route, hostId: string): boolean => hostId !== "" && route.name === "persona" && route.id === hostId;

export const dockHidden = (route: Route, hostId: string): boolean => hostId === "" || onHostThread(route, hostId);

const hostItems = (thread: Pick<Thread, "items">) => thread.items.filter((item) => item.kind === "persona");

export function latestHostSeq(thread: Pick<Thread, "items">): number {
  return hostItems(thread).reduce((latest, item) => Math.max(latest, item.seq), 0);
}

export function settledSeen(thread: Pick<Thread, "persona_id" | "items">, seen: Seen, viewing: boolean, logHead: number | null): Seen {
  const latest = latestHostSeq(thread);
  if (seen.persona !== thread.persona_id) return { persona: thread.persona_id, seq: latest };
  if (logHead !== null && seen.seq > logHead) return { persona: thread.persona_id, seq: latest };
  if (viewing) return { persona: thread.persona_id, seq: Math.max(seen.seq, latest) };
  return seen;
}

export function unreadCount(thread: Pick<Thread, "items">, seen: Seen): number {
  return hostItems(thread).filter((item) => item.seq > seen.seq).length;
}

export function newHostMessages(thread: Pick<Thread, "items">, afterSeq: number): Thread["items"] {
  return hostItems(thread).filter((item) => item.seq > afterSeq);
}

const ANNOUNCE_WORDS = 24;

export function announcementOf(host: string, messages: Thread["items"], open: boolean): string {
  if (!open) return messages.length === 1 ? `${host} sent a message. Open the chat to read it.` : `${host} sent ${messages.length} messages. Open the chat to read them.`;
  const words = (messages.at(-1)?.text ?? "").split(/\s+/).filter(Boolean);
  const excerpt = words.slice(0, ANNOUNCE_WORDS).join(" ") + (words.length > ANNOUNCE_WORDS ? "…" : "");
  return `${host} says: ${excerpt}`;
}

export type KeyLike = { key: string; ctrlKey: boolean; metaKey: boolean; altKey: boolean; defaultPrevented: boolean; repeat?: boolean; target: EventTarget | null };

const typingTags = new Set(["INPUT", "TEXTAREA", "SELECT"]);

export function isDockShortcut(event: KeyLike, shortcuts: boolean, modalOpen: boolean): boolean {
  if (!shortcuts || modalOpen || event.defaultPrevented || event.repeat === true) return false;
  if (event.ctrlKey || event.metaKey || event.altKey) return false;
  if (event.key.toUpperCase() !== dockShortcutKey) return false;
  const target = event.target as { tagName?: string; isContentEditable?: boolean } | null;
  return !(target !== null && (typingTags.has(target.tagName ?? "") || target.isContentEditable === true));
}

export const dockButtonLabel = (host: string, unread: boolean): string => `Chat with ${host}${unread ? ", new messages" : ""}`;

export const dockPaneLabel = (host: string): string => `Chat with ${host}`;

export const chatHelp = "C opens or closes the chat with the host.";
