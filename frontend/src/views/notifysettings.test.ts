import assert from "node:assert/strict";
import { test } from "node:test";

import type { BrowserNotifications } from "../notifybrowser.ts";
import { kindChoices, needKinds, type Permission } from "../notifymodel.ts";
import { installPage } from "../testing/pageenv.ts";
import { notifySnapshot } from "../testing/settingskit.ts";
import { TestElement } from "../testing/testdom.ts";
import { createNotifySection } from "./notifysettings.ts";

const page = installPage();
const { fake, region } = page;

type Answer = { status: number; body: unknown };

function fakeBrowser(inShell: boolean, start: Permission) {
  const state = { permission: start, requests: 0, posted: 0 };
  const browser: BrowserNotifications = {
    inShell,
    permission: () => state.permission,
    async request() {
      state.requests += 1;
      state.permission = "granted";
      return state.permission;
    },
    post: () => void (state.posted += 1),
  };
  return { browser, state };
}

const echo = (): Answer => {
  const { payload } = JSON.parse(page.calls.at(-1)!.body) as { payload: { disabled: string[]; quiet: string } };
  return { status: 200, body: { accepted: true, result: notifySnapshot(payload.disabled, payload.quiet) } };
};

function open(options: { inShell?: boolean; permission?: Permission; snapshot?: () => Answer; command?: () => Answer } = {}) {
  const fakeState = fakeBrowser(options.inShell ?? false, options.permission ?? "default");
  page.reset({
    "/api/v1/snapshot/notify": options.snapshot ?? (() => ({ status: 200, body: notifySnapshot() })),
    "/api/v1/commands": options.command ?? echo,
  });
  const { node, stop } = createNotifySection(fakeState.browser);
  const host = new TestElement("div", fake);
  host.append(node as unknown as TestElement);
  return { host, stop, ...fakeState };
}

const input = (host: TestElement, id: string) => host.find("input").find((node) => node.id === id)!;
const checked = (node: TestElement) => (node as unknown as { checked: boolean }).checked;
const set = (node: TestElement, value: string) => {
  node.value = value;
  node.fire("change");
};
const tick = (node: TestElement, on: boolean) => {
  (node as unknown as { checked: boolean }).checked = on;
  node.fire("change");
};
const button = (host: TestElement, label: string) => host.find("button").find((node) => node.textContent === label);
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: { disabled: string[]; quiet: string } });

test("every kind is a labelled checkbox, all on until the owner turns one off", async () => {
  const { host } = open();
  await page.settle();
  assert.equal(host.find("h2")[0].textContent, "Notifications");
  for (const choice of kindChoices) {
    const box = input(host, `notify-kind-${choice.kind}`);
    assert.equal(box.getAttribute("type"), "checkbox");
    assert.equal(checked(box), true, choice.kind);
    const label = host.find("label").find((node) => node.getAttribute("for") === box.id)!;
    assert.equal(label.textContent, choice.label);
  }
  assert.equal(kindChoices.length, needKinds.length);
});

test("kinds the engine says are off show unchecked, and the quiet hours show as the engine has them", async () => {
  const { host } = open({ snapshot: () => ({ status: 200, body: notifySnapshot(["hire", "plan"], "23:30-06:15") }) });
  await page.settle();
  assert.equal(checked(input(host, "notify-kind-hire")), false);
  assert.equal(checked(input(host, "notify-kind-plan")), false);
  assert.equal(checked(input(host, "notify-kind-ship")), true);
  assert.equal(checked(input(host, "notify-quiet-on")), true);
  assert.equal(input(host, "notify-quiet-from").value, "23:30");
  assert.equal(input(host, "notify-quiet-to").value, "06:15");
});

test("turning a kind off sends the whole choice to the engine and says so", async () => {
  const { host } = open();
  await page.settle();
  tick(input(host, "notify-kind-room"), false);
  await page.settle();
  assert.deepEqual(sent(), [{ type: "notify.set", payload: { disabled: ["room"], quiet: "" } }]);
  assert.equal(region.textContent, "Notification settings saved.");
});

test("GitHub activity is a kind of its own and turning it off is sent like any other", async () => {
  const { host } = open();
  await page.settle();
  const label = host.find("label").find((node) => node.getAttribute("for") === "notify-kind-github")!;
  assert.equal(label.textContent, "GitHub activity");
  tick(input(host, "notify-kind-github"), false);
  await page.settle();
  assert.deepEqual(sent(), [{ type: "notify.set", payload: { disabled: ["github"], quiet: "" } }]);
});

test("quiet hours are sent as one HH:MM-HH:MM range and an empty one when switched off again", async () => {
  const { host } = open();
  await page.settle();
  tick(input(host, "notify-quiet-on"), true);
  await page.settle();
  set(input(host, "notify-quiet-from"), "21:00");
  await page.settle();
  tick(input(host, "notify-quiet-on"), false);
  await page.settle();
  assert.deepEqual(sent().map((call) => call.payload.quiet), ["22:00-07:00", "21:00-07:00", ""]);
});

test("two equal times are not sent: both fields are marked invalid and point at the sentence that says why", async () => {
  const { host } = open();
  await page.settle();
  tick(input(host, "notify-quiet-on"), true);
  await page.settle();
  const before = sent().length;
  set(input(host, "notify-quiet-to"), "22:00");
  await page.settle();
  assert.equal(sent().length, before);
  const error = host.find("p").find((node) => node.id === "notify-quiet-error")!;
  assert.equal(error.textContent, "Pick two different times for the quiet hours.");
  assert.equal(error.hidden, false);
  for (const id of ["notify-quiet-from", "notify-quiet-to"]) {
    assert.equal(input(host, id).getAttribute("aria-invalid"), "true");
    assert.match(input(host, id).getAttribute("aria-describedby")!, /notify-quiet-error/);
  }
  set(input(host, "notify-quiet-to"), "07:00");
  await page.settle();
  assert.equal(error.hidden, true);
  assert.equal(input(host, "notify-quiet-to").getAttribute("aria-invalid"), null);
  assert.equal(input(host, "notify-quiet-to").getAttribute("aria-describedby"), null, "the error is only described while it shows");
});

test("unticking the quiet hours keeps the owner's times, disables the fields, and ticking again sends the same times", async () => {
  const { host } = open({ snapshot: () => ({ status: 200, body: notifySnapshot([], "21:15-05:45") }) });
  await page.settle();
  tick(input(host, "notify-quiet-on"), false);
  await page.settle();
  assert.equal(input(host, "notify-quiet-from").value, "21:15");
  assert.equal(input(host, "notify-quiet-to").value, "05:45");
  assert.equal((input(host, "notify-quiet-from") as unknown as { disabled: boolean }).disabled, true);
  assert.equal((input(host, "notify-quiet-to") as unknown as { disabled: boolean }).disabled, true);
  tick(input(host, "notify-quiet-on"), true);
  await page.settle();
  assert.equal((input(host, "notify-quiet-from") as unknown as { disabled: boolean }).disabled, false);
  assert.deepEqual(sent().map((call) => call.payload.quiet), ["", "21:15-05:45"]);
});

test("a kind ticked while the quiet times are invalid is still saved, with the quiet hours the engine already has", async () => {
  const { host } = open({ snapshot: () => ({ status: 200, body: notifySnapshot([], "") }) });
  await page.settle();
  tick(input(host, "notify-quiet-on"), true);
  await page.settle();
  set(input(host, "notify-quiet-to"), "22:00");
  await page.settle();
  const before = sent().length;
  tick(input(host, "notify-kind-hire"), false);
  await page.settle();
  assert.deepEqual(sent().slice(before), [{ type: "notify.set", payload: { disabled: ["hire"], quiet: "22:00-07:00" } }]);
  assert.equal(checked(input(host, "notify-kind-hire")), false);
  assert.equal(checked(input(host, "notify-quiet-on")), true, "the owner's unfinished quiet hours are not undone");
  assert.equal(input(host, "notify-quiet-to").value, "22:00");
  assert.equal(host.find("p").find((node) => node.id === "notify-quiet-error")!.hidden, false);
});

test("a refused save puts the old choice back and shows the engine's words", async () => {
  const { host } = open({ command: () => ({ status: 400, body: { error: { code: "invalid", message: "That is not a kind of notification." } } }) });
  await page.settle();
  tick(input(host, "notify-kind-ship"), false);
  await page.settle();
  assert.equal(checked(input(host, "notify-kind-ship")), true);
  const problem = host.find("p").find((node) => node.id === "notify-problem")!;
  assert.match(problem.textContent, /^The notification settings were not saved\. /);
  assert.equal(problem.hidden, false);
});

test("a snapshot that fails shows a retry that reads again and then shows the choices", async () => {
  let fail = true;
  const { host } = open({ snapshot: () => (fail ? { status: 500, body: { error: { code: "internal", message: "Something went wrong." } } } : { status: 200, body: notifySnapshot() }) });
  await page.settle();
  assert.equal(input(host, "notify-quiet-on"), undefined);
  assert.match(host.find("p").find((node) => node.id === "notify-problem")!.textContent, /^Could not read the notification settings\./);
  fail = false;
  button(host, "Read the notification settings again")!.fire("click");
  await page.settle();
  assert.equal(checked(input(host, "notify-kind-approval")), true);
  assert.equal(host.find("p").find((node) => node.id === "notify-problem")!.hidden, true);
});

test("in a plain browser the permission is never asked on load, only by the button, once", async () => {
  const { host, state } = open();
  await page.settle();
  assert.equal(state.requests, 0);
  const allow = button(host, "Allow notifications in this browser")!;
  assert.equal(allow.hidden, false);
  allow.fire("click");
  await page.settle();
  assert.equal(state.requests, 1);
  assert.equal(allow.hidden, true);
  assert.equal(host.find("p").find((node) => node.id === "notify-delivery")!.textContent, "This browser allows notifications from this app.");
});

test("a blocked or unsupported browser shows why and no button", async () => {
  for (const [permission, words] of [["denied", /blocks notifications/], ["unsupported", /cannot show notifications/]] as const) {
    const { host, state } = open({ permission });
    await page.settle();
    assert.match(host.find("p").find((node) => node.id === "notify-delivery")!.textContent, words);
    assert.equal(button(host, "Allow notifications in this browser")!.hidden, true);
    assert.equal(state.requests, 0);
  }
});

test("inside the app the page never asks for a permission: the app posts them and says how macOS decides", async () => {
  const { host, state } = open({ inShell: true });
  await page.settle();
  assert.equal(button(host, "Allow notifications in this browser")!.hidden, true);
  const line = host.find("p").find((node) => node.id === "notify-delivery")!.textContent;
  assert.match(line, /^The app posts these itself\./);
  assert.match(line, /development build, posts nothing\./);
  assert.equal(state.requests, 0);
});

test("the copy is plain: no exclamation marks, headings in sentence case, buttons start with a verb", async () => {
  const { host } = open();
  await page.settle();
  assert.doesNotMatch(host.textContent, /!/);
  assert.doesNotMatch(host.textContent, /you did yourself/);
  for (const heading of [...host.find("h2"), ...host.find("h3")]) assert.match(heading.textContent, /^[A-Z][^A-Z]*$/);
  for (const label of host.find("button").map((node) => node.textContent)) assert.ok(["Allow", "Read"].includes(label.split(" ")[0]), label);
});

test("Goal updates is a kind of its own and turning it off is sent like any other", async () => {
  const { host } = open();
  await page.settle();
  const label = host.find("label").find((node) => node.getAttribute("for") === "notify-kind-done")!;
  assert.equal(label.textContent, "Goal updates");
  tick(input(host, "notify-kind-done"), false);
  await page.settle();
  assert.deepEqual(sent(), [{ type: "notify.set", payload: { disabled: ["done"], quiet: "" } }]);
});

test("Morning brief is a kind of its own, on by default, and turning it off is sent like any other", async () => {
  const { host } = open();
  await page.settle();
  const label = host.find("label").find((node) => node.getAttribute("for") === "notify-kind-brief")!;
  assert.equal(label.textContent, "Morning brief");
  assert.equal(checked(input(host, "notify-kind-brief")), true);
  tick(input(host, "notify-kind-github"), false);
  await page.settle();
  assert.deepEqual(sent(), [{ type: "notify.set", payload: { disabled: ["github"], quiet: "" } }]);
  tick(input(host, "notify-kind-brief"), false);
  await page.settle();
  assert.deepEqual(sent().at(-1), { type: "notify.set", payload: { disabled: ["github", "brief"], quiet: "" } });
});

test("Suggested goals and Notes to accept are kinds of their own, on by default, and turning them off is sent", async () => {
  const { host } = open();
  await page.settle();
  for (const [kind, words] of [["suggestion", "Suggested goals"], ["note", "Notes to accept"]]) {
    const label = host.find("label").find((node) => node.getAttribute("for") === `notify-kind-${kind}`)!;
    assert.equal(label.textContent, words);
    assert.equal(checked(input(host, `notify-kind-${kind}`)), true);
    tick(input(host, `notify-kind-${kind}`), false);
    await page.settle();
  }
  assert.deepEqual(sent().at(-1), { type: "notify.set", payload: { disabled: ["suggestion", "note"], quiet: "" } });
});
