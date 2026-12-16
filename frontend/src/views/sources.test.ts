import assert from "node:assert/strict";
import { test } from "node:test";

import type { RecordDetail, RecordHeader, RecordSource } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountRecord } from "./records.ts";

const page = installPage();
const { fake, region } = page;

const recordId = "research/2026-11-28-comparison";
const header = (over: Partial<RecordHeader> = {}): RecordHeader => ({
  id: recordId, type: "research", title: "Compare the libraries", author: "laurie", decided_by: "", item: "t1", run: "", project: "p", status: "accepted",
  created: "2026-11-28T12:00:00Z", updated: "2026-11-28T12:00:00Z", readable: true, problem: "", untrusted: true, ...over,
});
const sources: RecordSource[] = [
  { id: "s1", url: "https://example.org/a/docs/limits", title: "Library A: limits", opened: true, record: "" },
  { id: "s2", url: "https://example.net/benchmarks", title: "A blog benchmark", opened: false, record: "" },
];
const detail = (over: Partial<RecordDetail> = {}): RecordDetail => ({
  record: header(), body: "> Laurie wrote this from memory.", base_hash: "b".repeat(64), editable: false, links: [], backlinks: [], history: [], history_problem: "", sources, ...over,
});

async function open(record: RecordDetail) {
  page.reset({
    "/api/v1/snapshot/record/": () => ({ status: 200, body: record }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  const host = new TestElement("section", fake);
  const stop = mountRecord(host as unknown as HTMLElement, new Store(), recordId);
  await page.settle();
  return { host, stop };
}

const button = (host: TestElement, id: string) => host.find("button").find((node) => node.id === id);
const byClass = (host: TestElement, tag: string, name: string) => host.find(tag).filter((node) => node.className.split(" ").includes(name));
const unavailable = () => ({ status: 409, body: { error: { code: "open_unavailable", message: "x" } } });
const unavailableWords = "The engine could not open your browser. Copy the address and open it there.";

const sentCommands = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });

test("the Open button names the host with the end of a lookalike host strong, and the whole address stays text", async () => {
  const lookalike: RecordSource = { id: "s1", url: "https://accounts.google.com.sign-in.evil-example.com/login?next=/a", title: "Sign in", opened: false, record: "" };
  const { host, stop } = await open(detail({ sources: [lookalike] }));

  const trigger = button(host, "source-open-0")!;
  assert.equal(trigger.textContent, "Open accounts.google.com.sign-in.evil-example.com");
  assert.deepEqual(trigger.find("strong").map((node) => node.textContent), ["evil-example.com"]);
  assert.deepEqual(trigger.find("span").map((node) => node.textContent), ["accounts.google.com.sign-in."]);
  assert.equal(trigger.getAttribute("aria-label"), "Open accounts.google.com.sign-in.evil-example.com, source s1: Sign in");
  assert.ok(host.textContent.includes("https://accounts.google.com.sign-in.evil-example.com/login?next=/a"));
  assert.ok(!host.textContent.includes("This address is long"));
  assert.equal(host.find("a").filter((link) => (link.getAttribute("href") ?? "").startsWith("http")).length, 0);
  stop();
});

test("a long address and an encoded name say so beside the source, with no question first", async () => {
  const long: RecordSource = { id: "s1", url: `https://example.org/${"a".repeat(200)}`, title: "Long", opened: false, record: "" };
  const encoded: RecordSource = { id: "s2", url: "https://xn--bcher-kva.example/x", title: "Encoded", opened: false, record: "" };
  const { host, stop } = await open(detail({ sources: [long, encoded] }));

  assert.ok(host.textContent.includes("This address is long. The site receives all of it."));
  assert.ok(host.textContent.includes("encoded xn-- form"));
  stop();
});

test("Open sends the record, the source and the host to the engine at once, says it was sent, and keeps focus on the button", async () => {
  const { host, stop } = await open(detail());
  const trigger = button(host, "source-open-0")!;
  trigger.focus();

  trigger.fire("click");
  await page.settle();

  assert.deepEqual(sentCommands(), [{ type: "record.open_source", payload: { record_id: recordId, source_id: "s1", expect_host: "example.org" } }]);
  assert.equal(region.textContent, "Sent example.org to your browser.");
  assert.equal(fake.activeElement, button(host, "source-open-0"));
  stop();
});

test("a second click while the address is being sent sends nothing more", async () => {
  const { host, stop } = await open(detail());
  let release: () => void = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));
  button(host, "source-open-0")!.fire("click");
  assert.equal(button(host, "source-open-0")!.getAttribute("aria-disabled"), "true");
  assert.equal(button(host, "source-open-0")!.textContent, "Opening…");
  button(host, "source-open-0")!.fire("click");
  button(host, "source-open-1")!.fire("click");

  release();
  await page.settle();

  assert.equal(sentCommands().length, 1);
  stop();
});

test("a failure shows beside its button and is tied to it, and a refresh that drops the source clears it", async () => {
  const { host, stop } = await open(detail());
  page.answers["/api/v1/commands"] = unavailable;
  button(host, "source-open-0")!.focus();

  button(host, "source-open-0")!.fire("click");
  await page.settle();

  const alert = host.find("p").find((node) => node.getAttribute("role") === "alert")!;
  assert.equal(alert.textContent, unavailableWords);
  assert.equal(button(host, "source-open-0")!.getAttribute("aria-describedby"), alert.id);
  assert.equal(button(host, "source-open-1")!.getAttribute("aria-describedby"), null);
  assert.equal(fake.activeElement, button(host, "source-open-0"));

  page.answers["/api/v1/snapshot/record/"] = () => ({ status: 200, body: detail({ sources: sources.slice(1) }) });
  await page.refresh();
  assert.equal(host.find("p").filter((node) => node.getAttribute("role") === "alert").length, 0);
  stop();
});

test("a record source that the engine resolved links to its record, and one it did not stays text", async () => {
  const survey = "research/2026-11-27-survey";
  const { host, stop } = await open(detail({ sources: [{ id: "s1", url: `record:${survey}`, title: "The survey", opened: true, record: survey }, { id: "s2", url: "record:research/2026-11-27-gone", title: "Gone", opened: true, record: "" }] }));

  const items = byClass(host, "li", "source");

  assert.deepEqual(items[0].find("a").map((node) => [node.textContent, node.getAttribute("href"), node.getAttribute("aria-label")]), [["Read the record", `#/records/${survey}`, "Read the record: The survey"]]);
  assert.ok(items[0].textContent.includes(`record:${survey}`), "the text of the source is kept");
  assert.equal(items[1].find("a").length, 0);
  stop();
});

test("a research record is untrusted on the page whatever its header says, and keeps no live link", async () => {
  for (const untrusted of [false, undefined]) {
    const { host, stop } = await open(detail({ record: header({ untrusted: untrusted as boolean }), body: "See [[decisions/x]].", links: [{ target: "decisions/x", id: "decisions/x", title: "X" }] }));

    assert.ok(host.find("span").some((node) => node.className === "chip" && node.textContent === "Untrusted"), String(untrusted));
    assert.ok(host.byId("research-notice"), String(untrusted));
    assert.equal(byClass(host, "div", "record-body")[0].find("a").length, 0, String(untrusted));
    stop();
  }
});
