import assert from "node:assert/strict";
import { test } from "node:test";

import type { RecordDetail, RecordHeader, RecordSource } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountRecord, mountRecords } from "./records.ts";

const page = installPage();
const { fake, region } = page;

const recordId = "research/2026-11-28-comparison";
const header = (over: Partial<RecordHeader> = {}): RecordHeader => ({
  id: recordId, type: "research", title: "Compare the libraries", author: "laurie", decided_by: "", item: "t1", run: "", project: "p", status: "accepted",
  created: "2026-11-28T12:00:00Z", updated: "2026-11-28T12:00:00Z", readable: true, problem: "", untrusted: true, ...over,
});
const sources: RecordSource[] = [
  { id: "s1", url: "https://example.org/a/docs/limits", title: "Library A: limits", opened: true, record: "" },
  { id: "s2", url: "https://xn--bcher-kva.example/benchmarks", title: "<img src=x onerror=alert(1)> [[decisions/2026-11-28-x]]", opened: false, record: "" },
  { id: "s3", url: "record:research/2026-11-27-survey", title: "The survey", opened: true, record: "" },
];
const hostileBody = "> Laurie wrote this from memory.\n\n- c1 (observed: s1): see [[decisions/2026-11-28-x]] and [x](https://evil.example) and <script>alert(1)</script>";
const detail = (over: Partial<RecordDetail> = {}): RecordDetail => ({
  record: header(), body: hostileBody, base_hash: "c".repeat(64), editable: false, links: [{ target: "decisions/2026-11-28-x", id: "decisions/2026-11-28-x", title: "A decision" }], backlinks: [], history: [], history_problem: "", sources, ...over,
});

const settle = () => page.settle();

async function open(record: RecordDetail) {
  page.reset({
    "/api/v1/snapshot/record/": () => ({ status: 200, body: record }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  const store = new Store();
  const host = new TestElement("section", fake);
  const stop = mountRecord(host as unknown as HTMLElement, store, recordId);
  await settle();
  return { host, stop };
}

const button = (host: TestElement, id: string) => host.find("button").find((node) => node.id === id);
const byClass = (host: TestElement, tag: string, name: string) => host.find(tag).filter((node) => node.className.split(" ").includes(name));
const commandCalls = () => page.commands();

test("a research record says it is untrusted, shows its body as plain text and lists each source with a flag in words", async () => {
  const { host, stop } = await open(detail());

  assert.ok(host.find("span").some((node) => node.className === "chip" && node.textContent === "Untrusted"));
  const notice = host.byId("research-notice");
  assert.ok(notice);
  assert.match(notice.textContent, /pages on the open web, and from memory where a source is marked not opened\. Check a source before you rely on a claim\./);
  const body = byClass(host, "div", "record-body")[0];
  assert.equal(body.textContent, "Laurie wrote this from memory.c1 (observed: s1): see [[decisions/2026-11-28-x]] and x (https://evil.example) and <script>alert(1)</script>");
  assert.equal(body.find("a").length, 0, "a wiki link, a Markdown link and a tag stay text, shown as written");
  assert.equal(body.find("blockquote").length, 1);
  assert.equal(body.find("script").length, 0);
  const items = byClass(host, "li", "source");
  assert.equal(items.length, 3);
  assert.deepEqual(items.map((item) => byClass(item, "span", "chip")[0].textContent), ["Opened", "Not opened", "Read in full"]);
  stop();
});

const decisionDetail = (body: string, over: Partial<RecordDetail> = {}): RecordDetail =>
  detail({ record: header({ type: "decision", untrusted: false, readable: true }), body, sources: [], links: [{ target: "decisions/2026-11-28-x", id: "decisions/2026-11-28-x", title: "A decision" }], ...over });

test("a decision record is read as formatted text, a wiki link still opens its record, and nothing but the allowed tags is built", async () => {
  const { host, stop } = await open(decisionDetail("## Goal\n\nShip **Shout** and see [[decisions/2026-11-28-x]].\n\n> quoted\n\n- one\n- two\n\n<b>raw</b> [e](https://evil.example)"));
  const body = byClass(host, "div", "record-body")[0];
  assert.equal(body.find("h4").length, 1);
  assert.equal(body.find("strong")[0].textContent, "Shout");
  assert.equal(body.find("li").length, 2);
  const links = body.find("a");
  assert.equal(links.length, 1);
  assert.equal(links[0].getAttribute("href"), "#/records/decisions/2026-11-28-x");
  assert.ok(body.textContent.includes("<b>raw</b> e (https://evil.example)"));
  stop();
});

test("an https link in a trusted record opens through the engine on a click, and a research record keeps every link as text", async () => {
  const trusted = await open(decisionDetail("Read [the guide](https://example.org/guide) first."));
  const body = byClass(trusted.host, "div", "record-body")[0];
  const [link] = body.find("button");
  assert.equal(link.textContent, "the guide");
  assert.equal(body.textContent, "Read the guide (https://example.org/guide) first.");

  link.fire("click");
  await settle();

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "link.open", payload: { url: "https://example.org/guide" } }]);
  assert.equal(region.textContent, "Sent example.org to your browser.");
  trusted.stop();

  const research = await open(detail());
  assert.equal(byClass(research.host, "div", "record-body")[0].find("button").length, 0);
  research.stop();
});

test("Show source swaps the formatted text for the file as written, and back", async () => {
  const body = "## Goal\n\n**Shout**";
  const { host, stop } = await open(decisionDetail(body));
  const button = host.byId("record-source");
  assert.ok(button);
  assert.equal(button.textContent, "Show source");
  button.fire("click");
  await settle();
  assert.equal(host.byId("record-text")?.tag, "pre");
  assert.equal(host.byId("record-text")?.textContent, body);
  assert.equal(host.byId("record-source")?.textContent, "Show formatted text");
  host.byId("record-source")?.fire("click");
  await settle();
  assert.equal(host.byId("record-text")?.tag, "div");
  stop();
});

test("the Source view of a trusted record shows hidden and bidi characters as code points, and keeps joiners as typed", async () => {
  const { host, stop } = await open(decisionDetail("Pay \u202eevil\u202c now \u2060 and 👨\u200d👩 and می\u200cخواهم"));
  host.byId("record-source")!.fire("click");
  await settle();

  const source = host.byId("record-text")!;
  assert.equal(source.tag, "pre");
  assert.equal(source.textContent, "Pay <U+202E>evil<U+202C> now <U+2060> and 👨\u200d👩 and می\u200cخواهم");
  assert.equal(host.byId("record-source")!.getAttribute("aria-pressed"), null);
  stop();
});

test("the formatted view of an untrusted record replaces hidden characters with spaces, while a trusted one shows them as code points", async () => {
  const body = "research \u2060note\u00adwith joiner\u200d";
  const untrusted = await open(detail({ body }));
  assert.equal(byClass(untrusted.host, "div", "record-body")[0].textContent, "research  note with joiner\u200d");
  untrusted.stop();

  const trusted = await open(decisionDetail(body));
  assert.equal(byClass(trusted.host, "div", "record-body")[0].textContent, "research <U+2060>note\u00adwith joiner\u200d");
  trusted.stop();
});

test("a source title with markup, a wiki link and an encoded host stay text, and the page builds no link from a source", async () => {
  const { host, stop } = await open(detail());
  const section = host.find("section").find((node) => node.getAttribute("aria-labelledby") === "record-sources-title");
  assert.ok(section);

  assert.equal(section.find("a").length, 0, "no source is an anchor: an address is shown and opened only by the engine");
  assert.equal(section.find("img").length, 0);
  const second = byClass(section, "li", "source")[1];
  assert.ok(second.find("bdi").some((node) => node.textContent === "<img src=x onerror=alert(1)> [[decisions/2026-11-28-x]]"));
  assert.ok(second.find("bdi").some((node) => node.textContent === "https://xn--bcher-kva.example/benchmarks"), "an encoded name is shown encoded");
  for (const node of section.find("li")) assert.equal(node.getAttribute("style"), null);
  stop();
});

test("only a web source has an Open button, and a record source says it is read here as text", async () => {
  const { host, stop } = await open(detail());

  assert.deepEqual(host.find("button").filter((node) => node.className === "source-open").map((node) => node.getAttribute("aria-label")), [
    "Open example.org, source s1: Library A: limits",
    "Open xn--bcher-kva.example, source s2: <img src=x onerror=alert(1)> [[decisions/2026-11-28-x]]",
  ]);
  assert.ok(byClass(host, "li", "source")[2].find("button").length === 0);
  assert.ok(!byClass(host, "li", "source")[2].textContent.includes("not a web address"), "a record source is a record, not a strange address");
  stop();
});

test("an unreadable research record shows the notice, the raw text as plain text and no source", async () => {
  const raw = "---\nuntrusted: \"yes\"\n---\n[[decisions/x]] [a](https://evil.example) ‮";
  const { host, stop } = await open(detail({ record: header({ readable: false, untrusted: true, problem: "untrusted: must be \"true\" or \"false\" when it is there" }), body: raw, sources: [], links: [] }));

  assert.match(host.byId("research-notice")!.textContent, /can't be read, so the raw text below is plain text and nothing in it is a link/);
  const pre = host.find("pre")[0];
  assert.equal(pre.textContent, raw.replace("‮", " "));
  assert.equal(pre.find("a").length, 0);
  assert.equal(host.find("section").filter((node) => node.getAttribute("aria-labelledby") === "record-sources-title").length, 0);
  stop();
});

test("a note shows no notice, no Untrusted chip and no sources, and keeps its wiki links", async () => {
  const note = detail({
    record: header({ id: "personas/dinesh/notes/20261128-120000-cache", type: "note", untrusted: false, author: "dinesh" }),
    body: "See [[decisions/2026-11-28-x]].", sources: [],
  });
  const { host, stop } = await open(note);

  assert.equal(host.byId("research-notice"), null);
  assert.ok(!host.find("span").some((node) => node.textContent === "Untrusted"));
  assert.equal(byClass(host, "div", "record-body")[0].find("a").length, 1, "a trusted record's resolved link is still a link");
  stop();
});

test("a research record whose report the engine could not read has the notice and no source list", async () => {
  const { host, stop } = await open(detail({ sources: [], body: "The owner rewrote this by hand." }));

  assert.equal(host.byId("research-notice")?.textContent, "Written by a model. Check a source before you rely on a claim.");
  assert.equal(host.find("section").filter((node) => node.getAttribute("aria-labelledby") === "record-sources-title").length, 0);
  stop();
});

test("opening Records from a persona asks only for what that persona wrote and shows it in the Written by filter", async () => {
  const listing = { indexing: false, vault: "/vault", state: { problem: "", waiting: 0 }, counts: { note: 0, decision: 0, standup: 0, research: 0, knowledge: 0 }, not_records: 0, partial: false, records: [] };
  page.reset({ "/api/v1/snapshot/records": () => ({ status: 200, body: listing }) });
  const store = new Store();
  store.setPersonas([{ id: "celeste", name: "Celeste", role: "host" }]);
  const host = new TestElement("section", fake);
  const stop = mountRecords(host as unknown as HTMLElement, store, "celeste");
  await settle();

  assert.ok(page.calls.some((call) => call.path.startsWith("/api/v1/snapshot/records") && call.path.includes("author=celeste")));
  assert.equal(host.byId("records-author")!.value, "celeste");
  stop();
});

test("a record page puts its body and history in the main column and its facts and backlinks in a side column, with the status as a coloured chip", async () => {
  const { host, stop } = await open(detail({ record: header({ type: "decision", status: "accepted" }), history: [{ commit: "dd434f2d71cfaaaa", at: "2026-12-17T04:08:19Z", author: "celeste", subject: "decision: Plan approved" }] as RecordDetail["history"] }));

  const record = byClass(host, "div", "record")[0]!;
  assert.deepEqual(record.children.map((child) => (child as TestElement).className), ["record-main", "record-side"]);
  const main = byClass(host, "div", "record-main")[0]!;
  assert.ok(main.find("section").some((node) => node.getAttribute("aria-labelledby") === "record-history"));
  const side = host.find("aside").filter((node) => node.className === "record-side")[0]!;
  assert.ok(side.find("dl").some((node) => node.className === "record-facts"));
  assert.ok(side.find("section").some((node) => node.getAttribute("aria-labelledby") === "record-linked-from"));
  const chip = side.find("span").find((node) => node.className === "chip" && node.textContent === "Accepted")!;
  assert.equal(chip.getAttribute("data-tone"), "ok");
  const revision = main.find("li").find((node) => node.find("time").length > 0 && node.find("button").length > 0)!;
  assert.deepEqual(revision.children.map((child) => (child as TestElement).tag), ["time", "span", "code", "button"]);
  stop();
});

test("the Knowledge link sits among the page head actions, not in the type filters, and a row has its own cells for title, chips, author and time", async () => {
  const listing = {
    indexing: false, vault: "/vault", state: { problem: "", waiting: 0 }, counts: { note: 1, decision: 0, standup: 0, research: 0, knowledge: 4 }, not_records: 0, partial: false,
    records: [{ ...header({ type: "note", title: "A long note title" }), snippet: "", snippet_start: 0, snippet_end: 0 }],
  };
  page.reset({ "/api/v1/snapshot/records": () => ({ status: 200, body: listing }) });
  const store = new Store();
  const host = new TestElement("section", fake);
  const stop = mountRecords(host as unknown as HTMLElement, store);
  await settle();

  const link = host.byId("records-knowledge")!;
  assert.equal(link.parent!.className, "page-actions");
  assert.equal(link.className, "link-button");
  assert.match(link.textContent, /Knowledge\s*4/);
  const filters = byClass(host, "div", "type-tabs")[0]!;
  assert.equal(filters.find("a").length, 0);
  const row = byClass(host, "li", "record-row")[0]!;
  assert.deepEqual(row.children.map((node) => (node as TestElement).className.split(" ")[0]), ["row-title", "chips", "row-meta", "row-meta"]);
  assert.equal(row.find("a")[0].getAttribute("title"), "A long note title");
  stop();
});
