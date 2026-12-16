import assert from "node:assert/strict";
import { test } from "node:test";

import type { RuntimeCheck, RuntimeState } from "./api.ts";
import { bannerRuntime, checkBlocked, runtimeNotice, runtimeUsing, pieces, plainText } from "./runtimemodel.ts";

const check = (state: RuntimeState, extra: Partial<RuntimeCheck> = {}): RuntimeCheck => ({
  state, blocked: !["ok", "ok_newer_minor"].includes(state), found: "", minimum: "2.1.332", tested: "2.1.332", path: "/usr/local/bin/claude", printed: "", ...extra,
});

test("a usable CLI, an unknown state and no answer show nothing", () => {
  assert.equal(runtimeNotice(check("ok", { found: "2.1.332" })), null);
  assert.equal(runtimeNotice(null), null);
  assert.equal(runtimeNotice(undefined), null);
  assert.equal(checkBlocked(check("ok")), false);
  assert.equal(checkBlocked(undefined), false);
});

test("each blocking state says what is wrong and exactly what to do", () => {
  const cases: [RuntimeCheck, string, string][] = [
    [check("missing"), "Claude Code was not found", "Install Claude Code, then choose Check again. This app also looks in ~/.local/bin, ~/.claude/local, /opt/homebrew/bin and /usr/local/bin. If it is somewhere else, set `SCV_CLAUDE_BIN` to its full path and restart the app."],
    [check("too_old", { found: "2.1.331" }), "Claude Code 2.1.331 is too old", "This app needs 2.1.332 or newer. Run `claude update` in a terminal, then choose Check again."],
    [check("unknown_version"), "The version of Claude Code could not be read", "Run `claude --version` in a terminal. If it prints nothing or an error, reinstall Claude Code, then choose Check again."],
    [check("unknown_version", { printed: "2.1.333-beta (Claude Code)" }), "Claude Code printed a version this app cannot read (2.1.333-beta (Claude Code))", "Update or reinstall Claude Code, then choose Check again."],
    [check("not_signed_in", { found: "2.1.332" }), "Claude Code is not signed in", "Run `claude` in a terminal and sign in, then choose Check again. This app never sees your login."],
  ];
  for (const [input, title, fix] of cases) {
    const notice = runtimeNotice(input);
    assert.ok(notice, input.state);
    assert.equal(notice.blocked, true, input.state);
    assert.equal(notice.title, title);
    assert.equal(notice.fix, fix);
    assert.match(notice.lead, /^No runs start until this is fixed\./);
    assert.equal(checkBlocked(input), true, input.state);
  }
});

test("the minimum shown is the one the engine sent, not a number in the page", () => {
  assert.match(runtimeNotice(check("too_old", { found: "2.0.1", minimum: "9.9.9" }))!.fix, /needs 9\.9\.9 or newer/);
});

test("a newer minor release is a note that never blocks and names the tested version", () => {
  const notice = runtimeNotice(check("ok_newer_minor", { found: "2.2.0", tested: "2.1.332" }));

  assert.ok(notice);
  assert.equal(notice.blocked, false);
  assert.equal(notice.title, "Claude Code 2.2.0 is newer than the version this app was tested on");
  assert.equal(notice.fix, "Tested on 2.1.332.");
  assert.equal(notice.lead, "Runs are not blocked.");
});

test("a blocked state this page does not know still blocks and offers the check", () => {
  const notice = runtimeNotice({ ...check("missing"), state: "future_state" as RuntimeState });

  assert.deepEqual(notice && [notice.blocked, notice.title, notice.fix], [true, "Claude Code cannot be used", "Choose Check again."]);
});

test("no wording mentions money", () => {
  for (const state of ["missing", "too_old", "unknown_version", "not_signed_in", "ok_newer_minor"] as RuntimeState[]) {
    const notice = runtimeNotice(check(state, { found: "2.1.331" }))!;
    assert.doesNotMatch(`${notice.title} ${notice.lead} ${notice.fix}`, /\$|dollar|cost|price|pay/i, state);
  }
});

test("a version it cannot read never sends the owner round in a circle", () => {
  const printed = runtimeNotice(check("unknown_version", { printed: "Update available!" }))!;
  const silent = runtimeNotice(check("unknown_version"))!;

  assert.doesNotMatch(printed.fix, /--version/);
  assert.doesNotMatch(printed.fix, /prints a version number/);
  assert.match(printed.title, /\(Update available!\)$/);
  assert.doesNotMatch(silent.fix, /prints a version number, choose/);
});

test("the path in use is said only for a usable CLI that has one", () => {
  assert.equal(runtimeUsing(check("ok", { found: "2.1.332", path: "/opt/homebrew/bin/claude" })), "Using Claude Code 2.1.332 at /opt/homebrew/bin/claude.");
  assert.equal(runtimeUsing(check("ok_newer_minor", { found: "2.2.0", path: "/a/claude" })), "Using Claude Code 2.2.0 at /a/claude.");
  assert.equal(runtimeUsing(check("ok", { found: "2.1.332", path: "" })), null);
  assert.equal(runtimeUsing(check("missing", { path: "claude" })), null);
  assert.equal(runtimeUsing(undefined), null);
});

test("backticks in a fix mark the commands to show as code, and nothing else", () => {
  assert.deepEqual(pieces("Run `claude update` in a terminal."), [{ text: "Run ", code: false }, { text: "claude update", code: true }, { text: " in a terminal.", code: false }]);
  assert.deepEqual(pieces("Choose Check again."), [{ text: "Choose Check again.", code: false }]);
  assert.equal(plainText("Run `claude` and `claude update`."), "Run claude and claude update.");
});

test("a fix shows each command as one code piece and never an unmarked command", () => {
  for (const state of ["missing", "too_old", "unknown_version", "not_signed_in"] as RuntimeState[]) {
    const notice = runtimeNotice(check(state, { found: "2.1.331" }))!;
    for (const command of ["claude update", "claude --version", "SCV_CLAUDE_BIN"]) {
      if (plainText(notice.fix).includes(command)) assert.ok(pieces(notice.fix).some((piece) => piece.code && piece.text === command), `${state}: ${command}`);
    }
  }
});

test("the banner is about an agent somebody uses: the blocked one first, else the first used, else Claude Code", () => {
  const runtimes = { claude: { blocked: true }, codex: { blocked: false } };
  assert.equal(bannerRuntime(runtimes, [{ runtime: "codex" }, { runtime: "codex" }]), "codex");
  assert.equal(bannerRuntime(runtimes, [{ runtime: "codex" }, { runtime: "claude" }]), "claude");
  assert.equal(bannerRuntime(runtimes, [{}]), "claude");
  assert.equal(bannerRuntime(runtimes, []), "claude");
  assert.equal(bannerRuntime({ claude: { blocked: false }, codex: { blocked: true } }, [{ runtime: "codex" }]), "codex");
  assert.equal(bannerRuntime({ claude: { blocked: true }, codex: { blocked: false }, antigravity: { blocked: false } }, [{ runtime: "codex" }, { runtime: "antigravity" }]), "codex");
});
