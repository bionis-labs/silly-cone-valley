import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { ApiError, type RecordDetail, type RecordHeader, type RecordSource } from "./api.ts";
import {
  hostParts, inertLine, longAddressLine, inertLines, isUntrusted, noOpenText, openFailureText, openFollowUp, openedText, researchNotice, sourceOpener, sourceRow, sourceRows, webHostOf,
} from "./sourcemodel.ts";

const header = (over: Partial<RecordHeader> = {}): RecordHeader => ({
  id: "research/2026-11-27-comparison", type: "research", title: "Comparison", author: "laurie", decided_by: "", item: "t1", run: "", project: "p1",
  status: "accepted", created: "2026-11-27T12:00:00Z", updated: "2026-11-27T12:00:00Z", readable: true, problem: "", untrusted: true, ...over,
});
const source = (over: Partial<RecordSource> = {}): RecordSource => ({ id: "s1", url: "https://example.org/a/docs/limits", title: "Library A: limits", opened: true, record: "", ...over });
const detail = (record: Partial<RecordHeader>, sources: RecordSource[]): Pick<RecordDetail, "record" | "sources"> => ({ record: header(record), sources });

test("only a plain https address on a named host is a web address, and its host is read from the address as written", () => {
  assert.equal(webHostOf("https://example.org/a/docs/limits"), "example.org");
  assert.equal(webHostOf("https://blog.example.net/benchmarks?page=2"), "blog.example.net");
  assert.equal(webHostOf("https://xn--bcher-kva.example/x"), "xn--bcher-kva.example");
  for (const bad of [
    "http://example.org/", "file:///etc/passwd", "javascript:alert(1)", "data:text/html,x", "record:research/2026-11-26-survey", "//evil.example/", "https://localhost/",
    "https://user@example.org/", "https://example.org:8443/", "HTTPS://example.org/", "https://Example.org/", "https://example.org/a b", "https://example.org\\@evil.example/",
    "https://127.0.0.1/", "https://0x7f.1/", "https://example.org\u202e/", "https:///example.org", "https://example", "",
  ]) {
    assert.equal(webHostOf(bad), null, JSON.stringify(bad));
  }
});

test("the page offers to open exactly the addresses the engine's link.open and record.open_source accept, from the golden list the engine checks too", () => {
  type Case = { address: string; pad_to?: number; opens: boolean };
  const cases = JSON.parse(readFileSync(new URL("../../domain/testdata/web_addresses.json", import.meta.url), "utf8")) as Case[];
  assert.ok(cases.length > 50);
  for (const { address, pad_to, opens } of cases) {
    const written = address.padEnd(pad_to ?? 0, "a");

    assert.equal(webHostOf(written) !== null, opens, `${JSON.stringify(address)} (${written.length} bytes)`);
  }
  assert.equal(webHostOf("https://example.org/a?f[x]=1"), null);
  assert.equal(webHostOf("https://example.org/<U+200B>"), null);
  assert.equal(webHostOf("https://example.org/".padEnd(501, "a")), null);
  assert.equal(webHostOf("https://example.org/".padEnd(500, "a")), "example.org");
});

test("a web source is shown as text with its host and may be opened; a record source and a strange address are text only", () => {
  const web = sourceRow(source());
  const record = sourceRow(source({ id: "s3", url: "record:research/2026-11-26-survey", title: "The survey" }));
  const strange = sourceRow(source({ id: "s4", url: "file:///etc/passwd" }));
  const encoded = sourceRow(source({ id: "s5", url: "https://xn--bcher-kva.example/x" }));

  assert.equal(web.kind, "web");
  assert.deepEqual(web.open, { host: "example.org", hostHead: "", hostTail: "example.org", address: "https://example.org/a/docs/limits", note: "", long: false });
  assert.equal(record.kind, "record");
  assert.equal(record.open, null);
  assert.equal(strange.kind, "other");
  assert.equal(strange.open, null);
  assert.equal(strange.address, "file:///etc/passwd");
  assert.equal(encoded.open?.host, "xn--bcher-kva.example", "an encoded name stays encoded and is never decoded into letters");
  assert.match(encoded.open?.note ?? "", /xn--/);
  assert.equal(web.open?.note, "");
  assert.match(sourceRow(source({ url: "https://www.xn--bcher-kva.example/x" })).open?.note ?? "", /xn--/, "an encoded label that is not the first still gets the note");
  assert.match(sourceRow(source({ url: "https://example.xn--p1ai/x" })).open?.note ?? "", /xn--/, "nor is the last");
  assert.equal(sourceRow(source({ url: "https://exampxn--le.org/x" })).open?.note, "", "xn-- inside a label is not an encoded label");
  assert.match(noOpenText, /not a web address/);
});

test("the flags say in plain words what was read and what is only remembered, for a web page and for a record", () => {
  assert.deepEqual(
    [sourceRow(source()).flag, sourceRow(source({ opened: false })).flag, sourceRow(source({ url: "record:research/2026-11-26-survey" })).flag, sourceRow(source({ url: "record:research/2026-11-26-survey", opened: false })).flag],
    ["Opened", "Not opened", "Read in full", "Not read in full"],
  );
  assert.match(sourceRow(source()).meaning, /opened this page and read it/);
  assert.match(sourceRow(source({ opened: false })).meaning, /did not open this page.*remembers/);
  assert.match(sourceRow(source({ url: "record:research/2026-11-26-survey" })).meaning, /read this earlier research record in full/);
  assert.match(sourceRow(source({ url: "record:research/2026-11-26-survey", opened: false })).meaning, /without having read all of it/);
  assert.equal(sourceRow(source()).flagTone, "ok");
  assert.equal(sourceRow(source({ opened: false })).flagTone, "idle");
});

test("a source whose title or address carries bidirectional, tag or control characters is shown as one plain line", () => {
  const row = sourceRow(source({ title: "Evil\u202e\u2066 title\u0007\nsecond\u{e0041}line", url: "https://example.org/a\u200bb" }));

  assert.equal(row.title, "Evil   title  second line");
  assert.equal(row.address, "https://example.org/a b");
  assert.equal(row.open, null, "an address that had to be cleaned is not one the engine produced, so it is not opened from here");
  assert.equal(inertLine("a\tb\nc\r\nd"), "a b c  d");
  assert.equal(inertLines("a\tb\nc\u202ed"), "a\tb\nc d", "a body keeps its tabs and line breaks");
});

test("every class of invisible or controlling character is flattened wherever the engine's own rules flatten it, and joiners stay", () => {
  const hidden: Record<string, string> = {
    "a bidirectional embedding": "\u202a\u202b\u202c\u202d\u202e", "a bidirectional isolate": "\u2066\u2067\u2068\u2069", "a directional mark": "\u200e\u200f", "an arabic letter mark": "\u061c",
    "a line or paragraph separator": "\u2028\u2029", "a zero width space": "\u200b", "a word joiner and its range": "\u2060\u2064\u206f", "a byte order mark": "\ufeff", "a soft hyphen": "\u00ad",
    "a mongolian vowel separator": "\u180e", "a variation selector": "\ufe00\ufe0f", "a supplementary variation selector": "\u{e0100}\u{e01ef}", "a tag character": "\u{e0000}\u{e0041}\u{e007f}",
    "a combining grapheme joiner": "\u034f", "a hangul filler": "\u115f\u1160\u3164\uffa0", "an annotation mark": "\ufff9\ufffa\ufffb", "a c1 control": "\u0085\u009f", "a nul and an escape": "\u0000\u001b\u007f",
  };
  for (const [name, chars] of Object.entries(hidden)) {
    const row = sourceRow(source({ id: `s${chars}1`, title: `a${chars}b`, url: `https://example.org/${chars}` }));
    assert.equal(row.title, `a${" ".repeat(Array.from(chars).length)}b`, name);
    assert.equal(row.id, `s${" ".repeat(Array.from(chars).length)}1`, `${name}: the id is flattened too`);
    assert.equal(/[\p{Cc}\p{DI}]/u.test(row.address.replace(/[\u200c\u200d]/g, "")), false, `${name}: the address`);
    assert.equal(inertLines(`x${chars}y`), `x${" ".repeat(Array.from(chars).length)}y`, name);
  }
  assert.equal(inertLine("a\u200cb\u200dc"), "a\u200cb\u200dc");
  assert.equal(inertLines("a\tb\nc"), "a\tb\nc");
});

test("the rows keep the order of the list", () => {
  assert.deepEqual(sourceRows([source({ id: "s2" }), source({ id: "s1" })]).map((row) => row.id), ["s2", "s1"]);
});

test("the notice shows for every untrusted record and for an unreadable research record whatever it says, and for no trusted record", () => {
  assert.equal(researchNotice(detail({ untrusted: false, type: "note" }, [])), null);
  assert.equal(researchNotice(detail({ untrusted: false, type: "decision" }, [source()])), null);
  assert.notEqual(researchNotice(detail({ untrusted: true }, [])), null);
  assert.notEqual(researchNotice(detail({ untrusted: true, type: "note" }, [])), null, "an owner may mark any record");
  assert.notEqual(researchNotice(detail({ untrusted: false, readable: false }, [])), null, "an unreadable research record is untrusted even when the engine did not say so");
  assert.notEqual(researchNotice(detail({ untrusted: false }, [source()])), null, "a research record is untrusted on the page whatever its header says");
  assert.notEqual(researchNotice(detail({ untrusted: undefined as unknown as boolean }, [source()])), null, "and when the header says nothing");
  assert.equal(isUntrusted(header({ untrusted: undefined as unknown as boolean, type: "note" })), false);
  assert.equal(isUntrusted(header({ untrusted: undefined as unknown as boolean })), true);
  assert.equal(researchNotice(detail({ untrusted: false, readable: false, type: "note" }, [])), null, "an unreadable note is not marked");
  assert.equal(isUntrusted(header({ untrusted: false, readable: false })), true);
  assert.equal(isUntrusted(header({ untrusted: false, readable: true })), true, "a research record is untrusted whatever its header says");
  assert.equal(isUntrusted(header({ untrusted: false, readable: true, type: "decision" })), false);
});

test("the notice says where the record came from by what the flags show, and says nothing it cannot know", () => {
  const web = researchNotice(detail({}, [source(), source({ id: "s2", opened: false })]));
  const records = researchNotice(detail({}, [source({ url: "record:research/2026-11-26-survey" }), source({ id: "s2", opened: false })]));
  const memory = researchNotice(detail({}, [source({ opened: false })]));
  const unknown = researchNotice(detail({}, []));
  const unreadable = researchNotice(detail({ readable: false }, []));

  assert.match(web?.text ?? "", /pages on the open web/);
  assert.match(web?.text ?? "", /Check a source before you rely on a claim\./);
  assert.match(records?.text ?? "", /from memory and from earlier research records\. No web page was opened\./);
  assert.match(memory?.text ?? "", /from memory\. No source was opened\./);
  assert.doesNotMatch(memory?.text ?? "", /open web/);
  assert.equal(unknown?.text, "Written by a model. Check a source before you rely on a claim.");
  assert.match(unreadable?.text ?? "", /can't be read.*plain text and nothing in it is a link/);
  assert.doesNotMatch(unreadable?.text ?? "", /open web/);
  assert.deepEqual([web, records, memory, unknown, unreadable].map((notice) => notice?.tone), ["warn", "warn", "warn", "warn", "warn"]);
});

test("the Open button puts the end of the host where the eye lands, and the whole host and address stay text", () => {
  const target = sourceRow(source()).open;
  assert.ok(target);

  assert.equal(target.hostHead + target.hostTail, "example.org");
  assert.deepEqual(hostParts("example.org"), { head: "", tail: "example.org" });
  assert.deepEqual(hostParts("blog.example.net"), { head: "blog.", tail: "example.net" });
  const lookalike = sourceRow(source({ url: "https://accounts.google.com.sign-in.evil-example.com/login?next=/" })).open;
  assert.ok(lookalike);
  assert.equal(lookalike.hostTail, "evil-example.com", "the part that is shown strong is the end of the host");
  assert.equal(lookalike.hostHead, "accounts.google.com.sign-in.");
  assert.equal(lookalike.host, "accounts.google.com.sign-in.evil-example.com");
  assert.equal(lookalike.hostHead + lookalike.hostTail, lookalike.host);
  const encoded = sourceRow(source({ url: "https://xn--bcher-kva.example/x" })).open;
  assert.ok(encoded);
  assert.equal(encoded.host, "xn--bcher-kva.example");
  assert.match(encoded.note, /encoded xn-- form/);
  assert.equal(openedText(target), "Sent example.org to your browser.");
});

test("an address of more than two hundred bytes after the scheme is long, and the source says the site receives all of it", () => {
  const path = (n: number) => `https://example.org/${"a".repeat(n - "example.org/".length)}`;

  assert.equal(sourceRow(source({ url: path(200) })).open?.long, false, "200 bytes is not long");
  assert.equal(sourceRow(source({ url: path(201) })).open?.long, true, "201 bytes is");
  assert.equal(longAddressLine, "This address is long. The site receives all of it.");
});

test("the button names the source, the host it opens and the title, and a record source that the engine resolved names its record", () => {
  assert.equal(sourceRow(source()).openLabel, "Open example.org, source s1: Library A: limits");
  assert.equal(sourceRow(source({ url: "record:research/2026-11-26-survey" })).openLabel, "");
  assert.equal(sourceRow(source({ url: "record:research/2026-11-26-survey", record: "research/2026-11-26-survey" })).record, "research/2026-11-26-survey");
  assert.equal(sourceRow(source({ url: "record:research/2026-11-26-survey", record: "" })).record, "", "a record the vault does not hold is not linked");
  assert.equal(sourceRow(source({ url: "record:research/2026-11-26-survey", record: "research/2026-11-26-other" })).record, "", "a record that is not the one the source names is not linked");
  assert.equal(sourceRow(source({ record: "research/2026-11-26-survey" })).record, "", "a web source links no record");
});

test("a failed open says what to do, in words of its own and not the engine's", () => {
  assert.match(openFailureText(new ApiError(409, "open_unavailable", "the address could not be opened in your browser")), /Copy the address and open it there\./);
  assert.match(openFailureText(new ApiError(404, "not_found", "x")), /Reload the page/);
  assert.match(openFailureText(new ApiError(400, "invalid", "x")), /Reload the page/);
  assert.equal(openFailureText(new ApiError(500, "internal", "something went wrong, see the engine log")), "something went wrong, see the engine log");
  assert.equal(openFailureText(new TypeError("fetch failed")), "Can't reach the engine. Try again.");
});

test("the opener sends the record id, the source id and the host the button showed, and never the address", async () => {
  const sent: string[][] = [];
  const opener = sourceOpener(async (record, source, host, key) => {
    sent.push([record, source, host, key]);
  }, { for: () => "k1", done() {} });

  const result = await opener.click("research/2026-11-27-comparison", "s2", "example.net");

  assert.deepEqual(result, { kind: "opened" });
  assert.deepEqual(sent, [["research/2026-11-27-comparison", "s2", "example.net", "k1"]]);
  assert.equal(opener.pending, "");
});

test("a second click while the address is being sent issues no second command", async () => {
  let finish: () => void = () => {};
  let calls = 0;
  const opener = sourceOpener(() => {
    calls++;
    return new Promise<void>((resolve) => (finish = resolve));
  });

  const first = opener.click("research/2026-11-27-comparison", "s1", "example.org");
  assert.equal(opener.pending, "s1");
  const second = await opener.click("research/2026-11-27-comparison", "s2", "example.net");
  finish();

  assert.deepEqual(second, { kind: "busy" });
  assert.deepEqual(await first, { kind: "opened" });
  assert.equal(calls, 1);
});

test("a failed open keeps its key for the retry and an opened one starts the next click with a new key", async () => {
  const keys: string[] = [];
  const answers = [() => Promise.reject(new Error("the line dropped")), () => Promise.resolve(), () => Promise.resolve()];
  let n = 0;
  const opener = sourceOpener(async (_record, _source, _host, key) => {
    keys.push(key);
    await answers[n++]();
  });

  const first = await opener.click("research/2026-11-27-comparison", "s1", "example.org");
  const retry = await opener.click("research/2026-11-27-comparison", "s1", "example.org");
  const again = await opener.click("research/2026-11-27-comparison", "s1", "example.org");

  assert.equal(first.kind, "failed");
  assert.equal(retry.kind, "opened");
  assert.equal(again.kind, "opened");
  assert.equal(keys[0], keys[1], "the retry of a dropped line is the same command");
  assert.notEqual(keys[1], keys[2], "opening the same page again later is a new command");
});

test("what follows an open says only what is known: it was sent, not that the browser showed it", () => {
  const target = { host: "example.org", hostHead: "", hostTail: "example.org", address: "https://example.org/a", note: "", long: false };
  const failed = { kind: "failed" as const, error: new ApiError(409, "open_unavailable", "x") };
  const words = openFailureText(failed.error);

  assert.deepEqual(openFollowUp({ kind: "busy" }, target, false), { kind: "none" });
  assert.deepEqual(openFollowUp({ kind: "opened" }, target, true), { kind: "none" });
  assert.deepEqual(openFollowUp({ kind: "opened" }, target, false), { kind: "announce", text: "Sent example.org to your browser." });
  assert.deepEqual(openFollowUp(failed, target, false), { kind: "show-failure", text: words });
  assert.deepEqual(openFollowUp(failed, target, true), { kind: "none" });
});
