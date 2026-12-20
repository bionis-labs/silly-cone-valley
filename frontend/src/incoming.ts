import { parseShare, type Share } from "./incomingmodel.ts";

let pending: Share | null = null;
const listeners = new Set<() => void>();

export const pendingShare = (): Share | null => pending;

export function clearShare() {
  pending = null;
  listeners.forEach((listener) => listener());
}

export function watchShare(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function receiveShare(raw: unknown, open: () => void): boolean {
  const share = parseShare(raw);
  if (share === null) return true;
  pending = share;
  listeners.forEach((listener) => listener());
  open();
  return true;
}

export type ShareReceiver = { scvShare?: (raw: unknown) => boolean };

export function installShareReceiver(target: object, open: () => void) {
  Object.assign(target, { scvShare: (raw: unknown) => receiveShare(raw, open) } satisfies ShareReceiver);
}
