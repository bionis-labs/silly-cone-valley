import assert from "node:assert/strict";
import { test } from "node:test";

import { addressAsked, askedLine, askTitle, bytes, everyField, visible, clockTime, duration, goalFailureText, httpsOnly, expiresIn, gateLabel, lines, percent, perHour, sessionText, plain, targetOf, taskStateLabel, whatItDoes, windowLabel } from "./format.ts";

test("duration says seconds, minutes and hours the way a person would", () => {
  assert.equal(duration(9), "9 s");
  assert.equal(duration(60), "1 min");
  assert.equal(duration(250), "4 min 10 s");
  assert.equal(duration(3600), "1 h");
  assert.equal(duration(7500), "2 h 5 min");
});

test("expiresIn counts down and says when it is over", () => {
  const now = Date.parse("2026-11-25T10:00:00Z");
  assert.equal(expiresIn("2026-11-25T10:00:00Z", now), "Expired");
  assert.equal(expiresIn("2026-11-25T10:00:30Z", now), "Expires in 1 min");
  assert.equal(expiresIn("2026-11-25T10:26:00Z", now), "Expires in 26 min");
  assert.equal(expiresIn("2026-11-26T09:58:00Z", now), "Expires in 23 h 58 min");
});

test("whatItDoes shows the part of the input a person reads", () => {
  assert.equal(whatItDoes("Bash", '{"command":"rm -rf build"}'), "rm -rf build");
  assert.equal(whatItDoes("Write", '{"file_path":"/w/a.txt","content":"x"}'), "/w/a.txt\n\nx");
  assert.equal(whatItDoes("Mystery", '{"a":1}'), '{\n  "a": 1\n}');
  assert.equal(whatItDoes("Bash", "not json"), "not json");
});

test("a long web address on a card is shown whole, end included, with the decisions every card has", () => {
  const address = "https://example.org/" + "a".repeat(190) + "?q=the-end";
  const input = JSON.stringify({ url: address, offset: 0 });
  assert.equal(addressAsked("mcp__scv__web_fetch", input), address);
  assert.equal(askTitle("Laurie", "mcp__scv__web_fetch", input), `Laurie wants to open ${address}.`);
  assert.equal(askedLine("mcp__scv__web_fetch", input), `wants to open ${address}.`);
  assert.equal(whatItDoes("mcp__scv__web_fetch", input), address);
  assert.ok(askTitle("Laurie", "mcp__scv__web_fetch", input).endsWith("?q=the-end."));
});

test("a card for any other tool keeps its old words", () => {
  assert.equal(addressAsked("Bash", '{"command":"npm test"}'), "");
  assert.equal(addressAsked("mcp__scv__web_fetch", "not json"), "");
  assert.equal(askTitle("Dinesh", "Bash", '{"command":"npm test"}'), "Dinesh asks to run a command");
  assert.equal(askTitle("Dinesh", "Write", '{"file_path":"a"}'), "Dinesh asks to use Write");
  assert.equal(askedLine("Bash", '{"command":"npm test\\nnpm run lint"}'), "Bash: npm test");
});

test("perHour is honest about having no data", () => {
  assert.equal(perHour(null), "Not enough run time yet");
  assert.equal(perHour(1.234), "1.2");
});

test("bytes picks a unit a person reads", () => {
  assert.equal(bytes(0), "0 B");
  assert.equal(bytes(1023), "1,023 B");
  assert.equal(bytes(1536), "1.5 KB");
  assert.equal(bytes(5 * 1024 * 1024), "5 MB");
});

test("task states and gates read as plain words, and unknown ones pass through", () => {
  assert.equal(taskStateLabel("changes_requested"), "Needs changes");
  assert.equal(taskStateLabel("verified"), "Ready to push");
  assert.equal(taskStateLabel("somethingnew"), "somethingnew");
  assert.equal(gateLabel("guard"), "Protected files");
  assert.equal(gateLabel("build"), "build");
  assert.equal(windowLabel("five_hour"), "5-hour window");
  assert.equal(windowLabel("seven_day_fable"), "Weekly window, Fable");
  assert.equal(windowLabel("seven_day_sonnet_5"), "Weekly window, Sonnet 5");
});

test("a fraction shows as a whole percent and a textarea turns into trimmed lines", () => {
  assert.equal(percent(0.846), "85%");
  assert.deepEqual(lines("  returns 429 \n\n configurable\n"), ["returns 429", "configurable"]);
  assert.deepEqual(lines(""), []);
});

test("a time today shows as a clock time and a time on another day shows its date", () => {
  const now = Date.parse("2026-11-26T12:00:00");
  assert.match(clockTime("2026-11-26T21:00:00", now), /^\d{1,2}:\d{2}/);
  assert.match(clockTime("2100-01-01T00:00:00", now), /2100/);
});

test("only an https address is ever turned into a link", () => {
  assert.equal(httpsOnly("https://github.com/o/r/pull/9"), "https://github.com/o/r/pull/9");
  assert.equal(httpsOnly("javascript:alert(1)"), "");
  assert.equal(httpsOnly("http://example.com"), "");
  assert.equal(httpsOnly(""), "");
});

test("a file write shows what it writes and an edit shows what changes, not just the path", () => {
  assert.equal(whatItDoes("Write", '{"file_path":"/etc/x","content":"hello"}'), "/etc/x\n\nhello");
  assert.equal(whatItDoes("Edit", '{"file_path":"/etc/x","old_string":"a","new_string":"b"}'), "/etc/x\n\n- a\n+ b");
  assert.equal(whatItDoes("Read", '{"file_path":"/etc/x"}'), "/etc/x");
});

test("a goal that cannot be pushed or planned says how to fix it, and other errors keep the engine's words", () => {
  assert.match(goalFailureText("no_remote", "x"), /git remote add origin/);
  assert.match(goalFailureText("base_missing", "x"), /Check that the branch exists/);
  assert.equal(goalFailureText("run_busy", "the engine's words"), "the engine's words");
  assert.equal(gateLabel("review"), "Review");
  assert.equal(gateLabel("artifact"), "Documents and links");
  assert.equal(gateLabel("integrate"), "Merge");
});

test("only an https address is a link on a pushed goal", () => {
  assert.equal(httpsOnly("https://github.com/o/r/compare/main...b"), "https://github.com/o/r/compare/main...b");
  assert.equal(httpsOnly("data:text/html,<script>1</script>"), "");
  assert.equal(httpsOnly("HTTPS://github.com/x"), "");
});

test("a run says which conversation it belongs to, or that it has its own", () => {
  assert.equal(sessionText({ id: "r1", session: "r1", resumes_session: false }), "Its own session");
  assert.equal(sessionText({ id: "r2", session: "0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01", resumes_session: false }), "Conversation 0b6c3a52, opened here");
  assert.equal(sessionText({ id: "r3", session: "0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01", resumes_session: true }), "Conversation 0b6c3a52, continued");
});

const grepInput = JSON.stringify({ pattern: "x", path: "/etc" });
const newlinePath = JSON.stringify({ file_path: "/home/me/notes.txt\n/etc/shadow" });
const bidiPath = JSON.stringify({ file_path: "/home/me/\u202etxt.exe" });

test("a search shows where it looks as well as what it looks for, on the card and in the list", () => {
  assert.equal(whatItDoes("Grep", grepInput), "Search for: x\nIn: /etc");
  assert.equal(whatItDoes("Glob", JSON.stringify({ pattern: "**/*.go", path: "/home/me" })), "Match: **/*.go\nIn: /home/me");
  assert.equal(whatItDoes("Grep", JSON.stringify({ pattern: "x" })), "Search for: x\nIn: the task's folder");
  assert.equal(targetOf("Grep", grepInput), "x in /etc");
  assert.equal(askedLine("Grep", grepInput), "Grep: x in /etc");
});

test("a path with a newline or a bidi override is shown whole, with the marks written out", () => {
  assert.equal(targetOf("Read", newlinePath), "/home/me/notes.txt\\n/etc/shadow");
  assert.equal(whatItDoes("Read", newlinePath), "/home/me/notes.txt\\n/etc/shadow");
  assert.equal(askedLine("Read", newlinePath), "Read: /home/me/notes.txt\\n/etc/shadow");
  assert.equal(targetOf("Read", bidiPath), "/home/me/\\u202etxt.exe");
  assert.equal(whatItDoes("Grep", JSON.stringify({ pattern: "a\u2067b", path: "/x\ny" })), "Search for: a\\u2067b\nIn: /x\\ny");
  assert.equal(plain('a"b\\c\u0000\u200f'), 'a\\"b\\\\c\\u0000\\u200f');
});

test("visible escapes every control, format and bidirectional character except a newline and a tab", () => {
  assert.equal(visible("a\u202eb\u200bc\u2066d\u2069e\u061cf\u00adg\ufeffh"), "a<U+202E>b<U+200B>c<U+2066>d<U+2069>e<U+061C>f<U+00AD>g<U+FEFF>h");
  assert.equal(visible("line\n\tindented\r\u0000\u0085\u2028"), "line\n\tindented<U+000D><U+0000><U+0085><U+2028>");
  assert.equal(visible("\u{e0041}\u{1f600}plain"), "<U+E0041>\u{1f600}plain");
  assert.equal(visible("ordinary text, ünïcode and 日本語"), "ordinary text, ünïcode and 日本語");
});

test("everyField lists every field and escapes keys, values and a non-JSON input the same way", () => {
  assert.equal(everyField('{"a":"x","b":2,"c":{"d":[1,"\\u200b"]},"e":"l1\\nl2"}'), 'a: x\nb: 2\nc: {"d":[1,"<U+200B>"]}\ne:\n  l1\n  l2');
  assert.equal(everyField("not json \u202e"), "not json <U+202E>");
  assert.equal(everyField("{}"), "(no fields)");
});

test("the JSON fallback of what a card does escapes hidden characters too", () => {
  assert.equal(whatItDoes("mcp__x__y", '{"k":"v\\u202e"}'), '{\n  "k": "v<U+202E>"\n}');
});
