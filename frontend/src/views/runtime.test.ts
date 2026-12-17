import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { RuntimeCheck, RuntimeState, Lane } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, noLane, okClaude, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { testStage } from "../testing/stageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { withCanvases } from "../testing/canvas.ts";
import { renderRuntimeBanner } from "./runtime.ts";
import { mountFloor } from "./floor.ts";
import { mountInbox } from "./inbox.ts";
import { renderLane } from "./lane.ts";

const page = installPage();
const { fake, region } = page;
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

const claude = (state: RuntimeState, extra: Partial<RuntimeCheck> = {}): RuntimeCheck => ({
  state, blocked: !["ok", "ok_newer_minor"].includes(state), found: "", minimum: "2.1.332", tested: "2.1.332", path: "/usr/local/bin/claude", printed: "", ...extra,
});

const loginLane: Lane = { paused: true, reason: "login", resumes_at: null, detail: "the CLI needs a new login" };
const usageLane: Lane = { paused: true, reason: "usage_limit", resumes_at: "2026-11-27T21:40:00Z", detail: "" };

function storeWith(check: RuntimeCheck, lane: Lane = noLane): Store {
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([], lane, check), null, { board: boardOf([]), usage: {} as never, goals: [] });
  return store;
}

const hostFor = () => new TestElement("div", fake);
const as = (host: TestElement) => host as unknown as HTMLElement;
const checkAgain = (host: TestElement) => host.find("button").find((node) => node.textContent === "Check again");
const answerWith = (next: RuntimeCheck, desk?: unknown) =>
  page.reset({
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: next } }),
    ...(desk === undefined ? {} : { "/api/v1/snapshot/desk": () => ({ status: 200, body: desk }) }),
  });
const noticeOf = (host: TestElement, which: string) => host.find("div").find((node) => node.getAttribute("data-notice") === which)!;

test("nothing shows while the check passes, and a desk without the field shows nothing either", () => {
  const host = hostFor();

  renderRuntimeBanner(as(host), storeWith(okClaude), "claude", () => {});
  assert.equal(host.hidden, true);
  assert.equal(host.children.length, 0);

  const store = storeWith(okClaude);
  (store.desk as { runtimes: Record<string, RuntimeCheck | undefined> }).runtimes = {};
  const bare = hostFor();
  renderRuntimeBanner(as(bare), store, "claude", () => {});
  assert.equal(bare.hidden, true);
});

test("a blocked check shows a banner with the problem, the fix and one Check again button, and no live role of its own", () => {
  const host = hostFor();

  renderRuntimeBanner(as(host), storeWith(claude("not_signed_in", { found: "2.1.332" })), "claude", () => {});

  assert.equal(host.hidden, false);
  assert.equal(host.className, "banner");
  assert.equal(host.find("strong")[0].textContent, "Claude Code is not signed in");
  assert.match(host.textContent, /Run claude in a terminal and sign in, then choose Check again\./);
  assert.match(host.textContent, /No runs start until this is fixed\./);
  assert.equal(host.find("button").length, 1);
  assert.equal(checkAgain(host)?.getAttribute("type"), "button", "a real button, so the keyboard and a screen reader reach it");
  const live = host.find("p").filter((node) => node.getAttribute("role") !== null && node.getAttribute("hidden") === null);
  assert.deepEqual(live.map((node) => node.getAttribute("role")), [], "main.ts announces a failing check once, so the banner does not announce it again on every page");
});

test("a command in the fix is code and the rest is plain text", () => {
  const host = hostFor();

  renderRuntimeBanner(as(host), storeWith(claude("too_old", { found: "2.1.331" })), "claude", () => {});

  assert.deepEqual(host.find("code").map((node) => node.textContent), ["claude update"]);
  assert.match(host.textContent, /Run claude update in a terminal, then choose Check again\./);
});

test("a newer minor release is a quiet note with no button and no live role", () => {
  const host = hostFor();

  renderRuntimeBanner(as(host), storeWith(claude("ok_newer_minor", { found: "2.2.0" })), "claude", () => {});

  assert.equal(host.hidden, false);
  assert.equal(host.className, "hint");
  assert.equal(host.find("button").length, 0);
  assert.equal(host.find("p").filter((node) => node.getAttribute("role") !== null && node.getAttribute("hidden") === null).length, 0);
  assert.match(host.textContent, /Claude Code 2\.2\.0 is newer than the version this app was tested on/);
  assert.match(host.textContent, /Tested on 2\.1\.332\./);
});

test("where it is asked to, a passing check says which program is in use and where it is not it stays silent", () => {
  const store = storeWith(claude("ok", { found: "2.1.332", path: "/opt/homebrew/bin/claude" }));
  const quiet = hostFor();
  const saying = hostFor();

  renderRuntimeBanner(as(quiet), store, "claude", () => {});
  renderRuntimeBanner(as(saying), store, "claude", () => {}, true);

  assert.equal(quiet.hidden, true);
  assert.equal(saying.hidden, false);
  assert.equal(saying.className, "hint");
  assert.equal(saying.textContent, "Using Claude Code 2.1.332 at /opt/homebrew/bin/claude.");
  assert.equal(saying.find("button").length, 0);
});

test("Check again asks the engine, shows the new answer, announces it and hands focus back when the banner goes", async () => {
  answerWith(okClaude, deskOf([], noLane, okClaude));
  const store = storeWith(claude("missing"));
  const host = hostFor();
  let cleared = 0;
  renderRuntimeBanner(as(host), store, "claude", () => (cleared += 1));

  checkAgain(host)!.fire("click");
  await page.settle();

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "runtime.check", payload: { kind: "claude" } }]);
  assert.equal(store.desk?.runtimes.claude?.state, "ok");
  renderRuntimeBanner(as(host), store, "claude", () => {});
  assert.equal(host.hidden, true);
  assert.equal(cleared, 1);
  assert.equal(region.textContent, "Claude Code passed the check. Runs can start.");
});

test("a passing check says runs can start only when the lane is open, and says what is still needed when it is not", async () => {
  answerWith(okClaude, deskOf([], loginLane, okClaude));
  const store = storeWith(claude("not_signed_in", { found: "2.1.332" }), loginLane);
  const host = hostFor();
  renderRuntimeBanner(as(host), store, "claude", () => {});

  checkAgain(host)!.fire("click");
  await page.settle();

  assert.equal(region.textContent, "Claude Code passed the check. New runs are still paused. Sign in with the claude command in a terminal, then confirm here.");
  assert.doesNotMatch(region.textContent, /Runs can start/);
});

test("once the engine cleared the login pause with the check the page says runs can start, and it learned that from the engine", async () => {
  answerWith(okClaude, deskOf([], noLane, okClaude));
  const store = storeWith(claude("not_signed_in", { found: "2.1.332" }), loginLane);
  const host = hostFor();
  renderRuntimeBanner(as(host), store, "claude", () => {});
  assert.equal(store.desk?.lane.paused, true);

  checkAgain(host)!.fire("click");
  await page.settle();

  assert.equal(store.desk?.lane.paused, false, "the page reloaded the desk, whose lane the engine opened");
  assert.equal(region.textContent, "Claude Code passed the check. Runs can start.");
});

test("when the check still fails the banner stays, says so aloud and the button works again", async () => {
  answerWith(claude("missing"));
  const store = storeWith(claude("missing"));
  const host = hostFor();
  let cleared = 0;
  renderRuntimeBanner(as(host), store, "claude", () => (cleared += 1));
  const button = checkAgain(host)!;

  button.fire("click");
  assert.equal((button as unknown as { disabled: boolean }).disabled, true, "it cannot be pressed twice while it asks");
  await page.settle();
  renderRuntimeBanner(as(host), store, "claude", () => (cleared += 1));

  assert.equal(cleared, 0);
  assert.equal(host.hidden, false);
  assert.match(host.textContent, /Claude Code was not found/);
  assert.equal(region.textContent, "Claude Code still cannot be used.");
  assert.equal(checkAgain(host), button, "the same button, not replaced");
  assert.equal((button as unknown as { disabled: boolean }).disabled, false);
  assert.equal(fake.activeElement, button);
});

test("when the problem changes and the banner is rebuilt the new button has the focus the old one had", async () => {
  answerWith(claude("not_signed_in", { found: "2.1.332" }));
  const store = storeWith(claude("missing"));
  store.subscribe(() => renderRuntimeBanner(as(host), store, "claude", () => {}));
  const host = hostFor();
  renderRuntimeBanner(as(host), store, "claude", () => {});
  const old = checkAgain(host)!;
  old.focus();

  old.fire("click");
  await page.settle();

  const fresh = checkAgain(host)!;
  assert.notEqual(fresh, old, "the banner was rebuilt for the new problem");
  assert.match(host.textContent, /Claude Code is not signed in/);
  assert.equal(fake.activeElement, fresh, "keyboard focus did not fall to the page");
  assert.equal((fresh as unknown as { disabled?: boolean }).disabled ?? false, false);
});

test("a failed command shows its message next to the button and leaves the banner as it was", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 500, body: { error: { code: "internal", message: "something went wrong" } } }) });
  const store = storeWith(claude("missing"));
  const host = hostFor();
  renderRuntimeBanner(as(host), store, "claude", () => {});

  checkAgain(host)!.fire("click");
  await page.settle();

  const problem = host.find("p").find((node) => node.className === "field-error")!;
  assert.equal(problem.hidden, false);
  assert.equal(problem.getAttribute("role"), "alert");
  assert.notEqual(problem.textContent, "");
  assert.equal(store.desk?.runtimes.claude?.state, "missing");
});

test("a render with the same answer leaves the banner alone and a new answer replaces it", () => {
  const store = storeWith(claude("missing"));
  const host = hostFor();
  renderRuntimeBanner(as(host), store, "claude", () => {});
  const first = host.children[0];

  renderRuntimeBanner(as(host), store, "claude", () => {});
  assert.equal(host.children[0], first);

  store.setRuntime("claude", claude("unknown_version"));
  renderRuntimeBanner(as(host), store, "claude", () => {});
  assert.notEqual(host.children[0], first);
  assert.match(host.textContent, /could not be read/);
});

test("while Claude Code is not signed in only its banner shows and the lane's login banner hides", () => {
  const claudeHost = hostFor();
  const laneHost = hostFor();
  const store = storeWith(claude("not_signed_in", { found: "2.1.332" }), loginLane);

  renderRuntimeBanner(as(claudeHost), store, "claude", () => {});
  renderLane(as(laneHost), store);

  assert.equal(claudeHost.hidden, false);
  assert.equal(laneHost.hidden, true);
  assert.equal(laneHost.children.length, 0);
});

test("when the check passes but the lane is still paused for a login the lane banner shows by itself", () => {
  const claudeHost = hostFor();
  const laneHost = hostFor();
  const store = storeWith(claude("not_signed_in", { found: "2.1.332" }), loginLane);
  renderRuntimeBanner(as(claudeHost), store, "claude", () => {});
  renderLane(as(laneHost), store);
  assert.equal(laneHost.hidden, true);

  store.setRuntime("claude", okClaude);
  renderRuntimeBanner(as(claudeHost), store, "claude", () => {});
  renderLane(as(laneHost), store);

  assert.equal(claudeHost.hidden, true);
  assert.equal(laneHost.hidden, false);
  assert.ok(laneHost.find("button").some((node) => node.textContent === "I signed in again"));
});

test("a lane paused for anything but a login keeps its banner beside the claude banner", () => {
  const laneHost = hostFor();
  const store = storeWith(claude("not_signed_in", { found: "2.1.332" }), usageLane);

  renderLane(as(laneHost), store);

  assert.equal(laneHost.hidden, false);
  assert.match(laneHost.textContent, /Usage limit reached/);

  const other = storeWith(claude("missing"), loginLane);
  const otherHost = hostFor();
  renderLane(as(otherHost), other);
  assert.equal(otherHost.hidden, false, "only a not-signed-in check explains a login pause");
});

test("the Floor shows the banner above the lane's and takes it away by itself when the check passes", () => {
  page.reset({});
  const store = storeWith(claude("too_old", { found: "2.1.331" }));
  const host = hostFor();
  const restore = withCanvases(fake);
  mountFloor(as(host), store, testStage(fake, { narrow: true }).env);
  restore();

  const banner = noticeOf(host, "claude");
  assert.ok(banner.textContent.includes("too old"));
  assert.equal(banner.hidden, false);
  assert.equal(noticeOf(host, "lane").hidden, true);
  assert.equal(host.children[0] instanceof TestElement && host.children[0].tag, "h1");

  store.setRuntime("claude", okClaude);

  assert.equal(banner.hidden, true);
});

test("the Floor's waiting line, the Inbox figure and the nav badge agree when the check blocks", () => {
  page.reset({});
  const store = storeWith(claude("missing"));
  const host = hostFor();
  const restore = withCanvases(fake);
  mountFloor(as(host), store, testStage(fake, { narrow: true }).env);
  restore();

  const line = host.find("p").find((node) => node.className === "floor-waiting")!;
  assert.equal(line.textContent, "1 thing is waiting for you.");
  assert.equal(store.attentionCount, 1);
  assert.equal(store.waitingCount, 0, "the personas' own list is unchanged");

  store.setRuntime("claude", okClaude);

  assert.equal(line.textContent, "Nothing is waiting for you.");
  assert.equal(store.attentionCount, 0);
});

test("the Inbox carries the same banner, counts it and does not say nothing needs you", () => {
  page.reset({});
  const store = storeWith(claude("not_signed_in", { found: "2.1.332" }));
  const host = hostFor();

  mountInbox(as(host), store);

  const banner = noticeOf(host, "claude");
  assert.equal(banner.hidden, false);
  assert.match(banner.textContent, /Claude Code is not signed in/);
  assert.ok(checkAgain(banner));
  assert.equal(host.children[1], banner.parentElement, "the banner sits right under the page head");
  assert.equal(store.attentionCount, 1);
  const empty = host.find("div").find((node) => node.className.includes("empty-state"))!;
  assert.equal(empty.hidden, true, "it does not say nothing needs you");
  assert.ok(host.find("dd").some((node) => node.textContent === "1"), "the waiting figure counts it");

  store.setRuntime("claude", claude("ok", { found: "2.1.332", path: "/opt/homebrew/bin/claude" }));
  assert.equal(store.attentionCount, 0);
  assert.equal(empty.hidden, false);
  assert.equal(banner.textContent, "Using Claude Code 2.1.332 at /opt/homebrew/bin/claude.", "the Inbox says which program is in use");
});

test("with everyone on Codex, a missing Claude Code is no banner and no need, and a Codex that fails shows its own banner", () => {
  page.reset({});
  const store = new Store();
  store.setPersonas(roster.map((persona) => ({ ...persona, runtime: "codex" })));
  store.load(deskOf([], noLane, claude("missing")), null, { board: boardOf([]), usage: {} as never, goals: [] });
  store.setRuntime("codex", { ...okClaude, kind: "codex", path: "/opt/homebrew/bin/codex" });
  const host = hostFor();
  const restore = withCanvases(fake);
  mountFloor(as(host), store, testStage(fake, { narrow: true }).env);
  restore();

  const banner = noticeOf(host, "claude");
  assert.equal(banner.hidden, true);
  assert.equal(store.attentionCount, 0);

  store.setRuntime("codex", { ...claude("not_signed_in"), kind: "codex", path: "/opt/homebrew/bin/codex" });

  assert.equal(banner.hidden, false);
  assert.equal(banner.find("strong")[0].textContent, "Codex is not signed in");
});

test("the lane banner gives its main action the primary treatment and the other a quiet one, and sets the claude command in code", () => {
  const loginHost = hostFor();
  renderLane(as(loginHost), storeWith(claude("ok"), loginLane));
  assert.deepEqual(loginHost.find("button").map((node) => [node.textContent, node.className]), [["I signed in again", "primary"]]);
  assert.deepEqual(loginHost.find("code").map((node) => node.textContent), ["claude"]);
  assert.match(loginHost.textContent, /Sign in with the claude command in a terminal, then confirm here\./);

  const usageHost = hostFor();
  renderLane(as(usageHost), storeWith(claude("ok"), usageLane));
  assert.deepEqual(usageHost.find("button").map((node) => [node.textContent, node.className]), [["Pause new runs", "quiet"], ["Start new runs now", "primary"]]);
});
