import { ApiError, messageOf, type RecordDetail, type RecordHeader, type RecordSource } from "./api.ts";
import { onceKey, type AttemptKey } from "./idempotency.ts";

const hazards = /(?![\u200c\u200d])[\p{Cc}\p{DI}\u2028\u2029\ufff9-\ufffb]/gu;
const lineHazards = /(?![\t\n\u200c\u200d])[\p{Cc}\p{DI}\u2028\u2029\ufff9-\ufffb]/gu;
const urlPart = String.raw`(?:[A-Za-z0-9\-._~!&'(),;=+:@\/?]|%[0-9A-Fa-f]{2})*`;
const webAddress = new RegExp(String.raw`^https:\/\/([a-z0-9.\-]+)((?:[\/?]${urlPart})?)(?:#${urlPart})?$`);
const numericLabel = /^(?:[0-9]+|0x[0-9a-f]*)$/;
const topLevelName = /^[a-z]{2,}$/;
const localSuffixes = [".localhost", ".local", ".internal", ".lan", ".home.arpa", ".onion", ".test", ".invalid", ".localdomain", ".home", ".corp", ".mail", ".svc"];
const MAX_WEB_ADDRESS_BYTES = 500;
const MAX_HOST_BYTES = 253;
const MAX_LABEL_BYTES = 63;
const recordPrefix = "record:";

export const inertLine = (text: string): string => text.replace(hazards, " ");

export const inertLines = (text: string): string => text.replace(lineHazards, " ");

const badLabel = (label: string) => label === "" || label.length > MAX_LABEL_BYTES || label.startsWith("-") || label.endsWith("-") || (label.slice(2, 4) === "--" && !label.startsWith("xn--"));

function hostRefused(host: string): boolean {
  const bare = host.endsWith(".") ? host.slice(0, -1) : host;
  if (bare !== "" && bare.split(".").every((label) => numericLabel.test(label))) return true;
  if (bare === "localhost" || localSuffixes.some((suffix) => bare.endsWith(suffix))) return true;
  const labels = host.split(".");
  const top = labels[labels.length - 1];
  return labels.some(badLabel) || host.length > MAX_HOST_BYTES || labels.length === 1 || !(top.startsWith("xn--") ? top.length > 4 : topLevelName.test(top));
}

export function webHostOf(address: string): string | null {
  if (address.length > MAX_WEB_ADDRESS_BYTES) return null;
  const found = webAddress.exec(address);
  if (found === null || hostRefused(found[1])) return null;
  const [, host, path] = found;
  const canonical = "https://".length + host.length + (path === "" || path.startsWith("?") ? 1 : 0) + path.length;
  return canonical > MAX_WEB_ADDRESS_BYTES ? null : host;
}

export type SourceKind = "web" | "record" | "other";

export type OpenTarget = { host: string; hostHead: string; hostTail: string; address: string; note: string; long: boolean };

export type SourceRow = {
  id: string;
  title: string;
  address: string;
  kind: SourceKind;
  flag: string;
  flagTone: "ok" | "idle";
  meaning: string;
  open: OpenTarget | null;
  openLabel: string;
  record: string;
};

const encodedNote = "Its name is written in the encoded xn-- form, so letters that look alike cannot hide who runs it.";

const isEncodedName = (host: string) => host.split(".").some((label) => label.startsWith("xn--"));

const LONG_ADDRESS_BYTES = 200;

export const longAddressLine = "This address is long. The site receives all of it.";

export function hostParts(host: string): { head: string; tail: string } {
  const labels = host.split(".");
  const tail = labels.slice(-2).join(".");
  return { head: labels.length > 2 ? `${labels.slice(0, -2).join(".")}.` : "", tail };
}

function openTarget(address: string): OpenTarget | null {
  const host = webHostOf(address);
  if (host === null) return null;
  const { head, tail } = hostParts(host);
  return { host, hostHead: head, hostTail: tail, address, note: isEncodedName(host) ? encodedNote : "", long: address.length - "https://".length > LONG_ADDRESS_BYTES };
}

const meanings: Record<SourceKind, { opened: string; kept: string }> = {
  web: {
    opened: "The researcher opened this page and read it.",
    kept: "The researcher did not open this page. It rests on what the researcher remembers or on a search result.",
  },
  record: {
    opened: "The researcher read this earlier research record in full.",
    kept: "The researcher cites this earlier research record without having read all of it.",
  },
  other: {
    opened: "The researcher opened this source and read it.",
    kept: "The researcher did not open this source.",
  },
};

export function sourceRow(source: RecordSource): SourceRow {
  const address = inertLine(source.url);
  const kind: SourceKind = source.url.startsWith(recordPrefix) ? "record" : webHostOf(source.url) === null ? "other" : "web";
  const flag = source.opened ? (kind === "record" ? "Read in full" : "Opened") : kind === "record" ? "Not read in full" : "Not opened";
  const open = openTarget(source.url);
  const id = inertLine(source.id);
  const title = inertLine(source.title);
  return {
    id,
    title,
    address,
    kind,
    flag,
    flagTone: source.opened ? "ok" : "idle",
    meaning: source.opened ? meanings[kind].opened : meanings[kind].kept,
    open,
    openLabel: open === null ? "" : `Open ${open.host}, source ${id}: ${title}`,
    record: kind === "record" && source.record !== "" && recordPrefix + source.record === source.url ? source.record : "",
  };
}

export const sourceRows = (sources: RecordSource[]): SourceRow[] => sources.map(sourceRow);

export const sourcesHint = "Addresses are shown as text. Open sends one to your browser through the engine; this page never opens it.";

export const noOpenText = "This source is not a web address the engine will open. Read it here as text.";

export type ResearchNotice = { tone: "warn"; text: string };

const checkLine = "Check a source before you rely on a claim.";

const notices = {
  unreadable: `This record can't be read, so the raw text below is plain text and nothing in it is a link. A model wrote it, so check any claim before you rely on it.`,
  web: `Written by a model from pages on the open web, and from memory where a source is marked not opened. ${checkLine}`,
  records: `Written by a model from memory and from earlier research records. No web page was opened. ${checkLine}`,
  memory: `Written by a model from memory. No source was opened. ${checkLine}`,
  model: `Written by a model. ${checkLine}`,
};

export const isUntrusted = (record: Pick<RecordHeader, "type" | "untrusted">): boolean => record.untrusted === true || record.type === "research";

export function researchNotice(detail: Pick<RecordDetail, "record" | "sources">): ResearchNotice | null {
  const { record, sources } = detail;
  if (!isUntrusted(record)) return null;
  if (!record.readable) return { tone: "warn", text: notices.unreadable };
  const opened = sources.filter((source) => source.opened);
  if (opened.some((source) => !source.url.startsWith(recordPrefix))) return { tone: "warn", text: notices.web };
  if (opened.length > 0) return { tone: "warn", text: notices.records };
  return { tone: "warn", text: sources.length > 0 ? notices.memory : notices.model };
}

export const openedText = (target: OpenTarget): string => `Sent ${target.host} to your browser.`;

export function openFailureText(error: unknown): string {
  if (error instanceof ApiError && error.code === "open_unavailable") return "The engine could not open your browser. Copy the address and open it there.";
  if (error instanceof ApiError && (error.code === "not_found" || error.code === "invalid")) return "This record has no web address for that source any more. Reload the page.";
  return messageOf(error);
}

export type OpenResult = { kind: "opened" } | { kind: "failed"; error: unknown } | { kind: "busy" };

export type SourceOpener = { readonly pending: string; click(recordId: string, sourceId: string, expectHost: string): Promise<OpenResult> };

export function sourceOpener(send: (recordId: string, sourceId: string, expectHost: string, key: string) => Promise<unknown>, attempt: AttemptKey = onceKey()): SourceOpener {
  let pending = "";
  return {
    get pending(): string {
      return pending;
    },
    async click(recordId: string, sourceId: string, expectHost: string): Promise<OpenResult> {
      if (pending !== "") return { kind: "busy" };
      pending = sourceId;
      try {
        await send(recordId, sourceId, expectHost, attempt.for(`${recordId}\n${sourceId}\n${expectHost}`));
        attempt.done();
        return { kind: "opened" };
      } catch (error) {
        return { kind: "failed", error };
      } finally {
        pending = "";
      }
    },
  };
}

export type OpenFollowUp = { kind: "none" } | { kind: "announce"; text: string } | { kind: "show-failure"; text: string };

export function openFollowUp(result: OpenResult, target: OpenTarget, pageLeft: boolean): OpenFollowUp {
  if (result.kind === "busy" || pageLeft) return { kind: "none" };
  if (result.kind === "opened") return { kind: "announce", text: openedText(target) };
  return { kind: "show-failure", text: openFailureText(result.error) };
}
