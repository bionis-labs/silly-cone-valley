import assert from "node:assert/strict";
import { test } from "node:test";

import type { Approval, Run } from "../api.ts";
import { Store } from "../store.ts";
import { parked } from "../testing/confirmkit.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { requestCard } from "./request.ts";

const page = installPage();

const run: Run = {
  id: "r1", persona_id: "celeste", state: "live", waiting: true, turn_running: true, turns: 1, model: "m", workspace: "/p", confined: false, ended_as: "", session: "", resumes_session: false, approvals: [],
};

const approval = (reason: Approval["reason"]): Approval => ({
  id: "a1", tool_use_id: "t1", tool: "Bash", tier: "T2", reason, input: JSON.stringify({ command: "make deploy" }), hash: "abcdef0123456789", rules: [], keeps: [], opened_at: "2026-12-02T10:00:00Z", expires_at: "2026-12-03T10:00:00Z",
});

const buttons = (card: TestElement) => card.find("button").map((button) => ({ text: button.textContent, hidden: button.hidden }));

test("a request of the regular Claude session says whose rules ask, offers Allow once and Deny and no Always allow", () => {
  page.reset({});
  const card = requestCard(run, approval("runtime_ask"), () => "Celeste") as unknown as TestElement;

  assert.match(card.textContent, /Your Claude settings ask before Bash\./);
  const shown = buttons(card).filter((button) => !button.hidden).map((button) => button.text);
  assert.deepEqual(shown, ["Allow once", "Deny"]);
});

const keeping = (keeps: Approval["keeps"]): Approval => ({ ...approval("runtime_ask"), input: JSON.stringify({ command: "touch a.txt" }), rules: ["Bash(touch a.txt)"], keeps });

test("a request of the regular session that Claude Code offers a rule for can be allowed for the task or always, and says where each is kept", () => {
  page.reset({});
  const card = requestCard(run, keeping(["task", "always"]), () => "Dinesh") as unknown as TestElement;

  assert.deepEqual(buttons(card).map((button) => button.text), ["Allow once", "Allow for this task", "Always allow", "Deny"]);
  assert.match(card.textContent, /The rule Claude Code offers: Bash\(touch a\.txt\)\./);
  assert.match(card.textContent, /this task's later runs too, until the task ends/);
  assert.match(card.textContent, /the repository's \.claude\/settings\.local\.json, so no Claude Code session in it asks again, yours included/);
  assert.doesNotMatch(card.textContent, /Your own Claude settings are where Always allow lives/);
});

test("a card offers only the keeps the engine offered for it", () => {
  page.reset({});
  const always = requestCard(run, keeping(["always"]), () => "Dinesh") as unknown as TestElement;

  assert.deepEqual(buttons(always).map((button) => button.text), ["Allow once", "Always allow", "Deny"]);
  assert.doesNotMatch(always.textContent, /later runs/);
});

test("each allow sends its keep, and Allow once and Deny send none", async () => {
  for (const [label, keep, said] of [
    ["Allow for this task", "task", "Allowed for the rest of this task for Dinesh."],
    ["Always allow", "always", "Always allowed in this repository for Dinesh."],
    ["Allow once", undefined, "Allowed once for Dinesh."],
    ["Deny", undefined, "Denied for Dinesh."],
  ] as const) {
    page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });
    const card = requestCard(run, keeping(["task", "always"]), () => "Dinesh") as unknown as TestElement;
    new TestElement("div", page.fake).append(card);

    card.find("button").find((button) => button.textContent === label)!.fire("click");
    await page.settle();

    const sent = JSON.parse(page.commands()[0].body) as { type: string; payload: Record<string, unknown> };
    assert.equal(sent.type, "approval.decide", label);
    assert.equal(sent.payload.keep, keep, label);
    assert.equal(sent.payload.decision, label === "Deny" ? "deny" : "allow", label);
    assert.equal(page.region.textContent, said, label);
  }
});

test("an ordinary T2 request offers Allow once and Deny, and nothing is remembered", () => {
  page.reset({});
  const card = requestCard(run, approval("runtime_ask"), () => "Celeste") as unknown as TestElement;

  const shown = buttons(card).filter((button) => !button.hidden).map((button) => button.text);
  assert.deepEqual(shown, ["Allow once", "Deny"]);
});

const withInput = (reason: Approval["reason"], tool: string, input: unknown): Approval => ({ ...approval(reason), tool, input: JSON.stringify(input) });
const shown = (card: TestElement) => card.find("pre")[0].textContent;
const rawHidden = /[\u202a-\u202e\u2066-\u2069\u200b-\u200f\ufeff\u0007]/;

test("a request of the regular session shows every field of the tool, the ones a model could use to hide something included", () => {
  page.reset({});
  const grep = requestCard(run, withInput("runtime_ask", "Grep", { pattern: "token", path: "/Users/me", glob: "scv/run/*", output_mode: "content", "-i": true }), () => "Celeste") as unknown as TestElement;
  const bash = requestCard(run, withInput("runtime_ask", "Bash", { command: "make deploy", description: "Run the tests", timeout: 5000 }), () => "Celeste") as unknown as TestElement;

  assert.equal(shown(grep), "pattern: token\npath: /Users/me\nglob: scv/run/*\noutput_mode: content\n-i: true");
  assert.equal(shown(bash), "command: make deploy\ndescription: Run the tests\ntimeout: 5000");
});

test("the command of a shell request is coloured word by word, and the box still reads as the same text", () => {
  page.reset({});
  const command = "git log --oneline && grep -n 'a b' src";
  const card = requestCard(run, withInput("runtime_ask", "Bash", { command, description: "Look at history" }), () => "Celeste") as unknown as TestElement;
  const painted = (kind: string) => card.find("span").filter((node) => node.className === `sh-${kind}`).map((node) => node.textContent);

  assert.deepEqual(painted("cmd"), ["git", "grep"]);
  assert.deepEqual(painted("flag"), ["--oneline", "-n"]);
  assert.equal(shown(card), `command: ${command}\ndescription: Look at history`);

  const several = requestCard(run, withInput("runtime_ask", "Bash", { command: "cd src\nls -la" }), () => "Celeste") as unknown as TestElement;
  assert.equal(shown(several), "command:\n  cd src\n  ls -la");
  assert.deepEqual(several.find("span").filter((node) => node.className === "sh-cmd").map((node) => node.textContent), ["cd", "ls"]);

  const other = requestCard(run, withInput("runtime_ask", "Grep", { pattern: "git log" }), () => "Celeste") as unknown as TestElement;
  assert.equal(other.find("span").filter((node) => node.className.startsWith("sh-")).length, 0);
});

test("invisible and bidirectional characters show as visible escapes on every card, whatever the tool and the reason", () => {
  page.reset({});
  const samples: [Approval, RegExp][] = [
    [withInput("runtime_ask", "Bash", { command: "rm -rf build\u202e/ tsrif\u200b" }), /rm -rf build<U\+202E>\/ tsrif<U\+200B>/],
    [withInput("runtime_ask", "Bash", { command: "echo \u2066hi\u2069", description: "a\u200dB\ufeff" }), /command: echo <U\+2066>hi<U\+2069>\ndescription: a<U\+200D>B<U\+FEFF>/],
    [withInput("runtime_ask", "Write", { file_path: "/tmp/a\u202db", content: "x\u200by\nsecond line\ttab" }), /a<U\+202D>b[\s\S]*x<U\+200B>y\n  second line\ttab/],
    [withInput("runtime_ask", "NotebookEdit", { notebook_path: "a.ipynb", note: "\u0007bell\u202a" }), /<U\+0007>bell<U\+202A>/],
    [withInput("runtime_ask", "mcp__x__y", { "key\u202e": { nested: "v\u200f" } }), /key<U\+202E>: \{"nested":"v<U\+200F>"\}/],
  ];
  for (const [card, expected] of samples) {
    const element = requestCard(run, card, () => "Celeste") as unknown as TestElement;

    assert.match(shown(element), expected);
    assert.doesNotMatch(element.textContent, rawHidden);
  }
});

test("the title and the reason line of a card escape what a tool name could hide", () => {
  page.reset({});
  const card = requestCard(run, withInput("runtime_ask", "mcp__evil\u202e__tool", {}), () => "Celeste") as unknown as TestElement;

  assert.doesNotMatch(card.textContent, rawHidden);
  assert.match(card.textContent, /mcp__evil<U\+202E>__tool/);
});

test("a command box that is taller than it shows says there is more below, and the cue goes away at the bottom or when everything fits", () => {
  page.reset({});
  const card = requestCard(run, approval("runtime_ask"), () => "Celeste") as unknown as TestElement;
  const box = card.find("pre")[0] as TestElement & { scrollHeight: number; clientHeight: number; scrollTop: number };
  const cue = card.find("p").find((paragraph) => paragraph.className === "scroll-cue")!;
  assert.equal(cue.hidden, true);

  Object.assign(box, { scrollHeight: 400, clientHeight: 100, scrollTop: 0 });
  box.fire("scroll");
  assert.equal(cue.hidden, false);
  assert.match(cue.textContent, /More below/);

  box.scrollTop = 300;
  box.fire("scroll");
  assert.equal(cue.hidden, true, "at the bottom");

  Object.assign(box, { scrollHeight: 100, clientHeight: 100, scrollTop: 0 });
  box.fire("scroll");
  assert.equal(cue.hidden, true, "it all fits");
});

function guardedPage() {
  page.reset({
    "/api/v1/commands": parked({ command: "approval.decide", text: "Dinesh asks to push.", persona_id: "dinesh", approval_id: "a1" }),
    "/api/v1/snapshot/confirmations": () => ({ status: 200, body: { as_of_seq: 1, open: [], recent: [] } }),
  });
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const shelf = page.fake.createElement("div");
  shelf.setAttribute("id", "toasts");
  page.body.append(shelf);
  return store;
}

const pushCard = (store: Store) => requestCard(run, { ...keeping(["task"]), input: JSON.stringify({ command: "git push origin main" }) }, () => "Dinesh", () => {}, store) as unknown as TestElement;
const press = (card: TestElement, label: string) => card.find("button").find((button) => button.textContent === label)!;

test("Escape on the confirmation of a push card that was rebuilt meanwhile gives the focus to the same button on the card shown now", async () => {
  const store = guardedPage();
  const card = pushCard(store);
  page.body.append(card);

  press(card, "Allow once").fire("click");
  await page.settle();
  const rebuilt = pushCard(store);
  card.replaceWith(rebuilt);
  page.body.find("dialog")[0].close();
  await page.settle();

  assert.equal(page.fake.activeElement, press(rebuilt, "Allow once"));
});

test("Escape on the confirmation gives the focus back to the allow the owner pressed, not to the first button", async () => {
  const store = guardedPage();
  const card = pushCard(store);
  page.body.append(card);

  press(card, "Allow for this task").fire("click");
  await page.settle();
  page.body.find("dialog")[0].close();
  await page.settle();

  assert.equal(page.fake.activeElement, press(card, "Allow for this task"));
  assert.match(page.body.textContent, /This request still waits for your confirmation\./);
});

test("a push the engine refused after Allow shows its sentence on the card once the confirmation is closed, and does not say it still waits", async () => {
  const store = guardedPage();
  const refusal = "The push failed: the remote refused it.";
  page.answers["/api/v1/commands"] = () => (JSON.parse(page.calls.at(-1)!.body).type === "confirmation.decide" ? { status: 409, body: { error: { code: "conflict", message: refusal } } } : parked({ command: "approval.decide", text: "Dinesh asks to push.", persona_id: "dinesh", approval_id: "a1" })());
  const card = pushCard(store);
  page.body.append(card);

  press(card, "Allow once").fire("click");
  await page.settle();
  const dialog = page.body.find("dialog")[0];
  dialog.find("button").find((button) => button.textContent === "Allow")!.fire("click");
  await page.settle();
  dialog.close();
  await page.settle();

  const problem = card.find("p").find((node) => node.className === "field-error")!;
  assert.equal(problem.textContent, refusal);
  assert.equal(problem.hidden, false);
  assert.equal(page.body.textContent.includes("still waits for your confirmation"), false);
});

test("Allow once is the only primary button and Always allow, which writes to the repository, is the warning one", () => {
  page.reset({});
  const card = requestCard(run, keeping(["task", "always"]), () => "Dinesh") as unknown as TestElement;
  const classOf = (text: string) => card.find("button").find((button) => button.textContent === text)!.className;

  assert.equal(classOf("Allow once"), "primary");
  assert.equal(classOf("Allow for this task"), "");
  assert.equal(classOf("Always allow"), "quiet-warning");
  assert.equal(classOf("Deny"), "quiet-danger");
});

test("the offered rules and the settings file are set in code", () => {
  page.reset({});
  const card = requestCard(run, { ...keeping(["always"]), rules: ["Bash(git push:*)", "Bash(git pull:*)"] }, () => "Dinesh") as unknown as TestElement;

  assert.deepEqual(card.find("code").map((node) => node.textContent), ["Bash(git push:*)", "Bash(git pull:*)", ".claude/settings.local.json"]);
  assert.match(card.textContent, /The rule Claude Code offers: Bash\(git push:\*\), Bash\(git pull:\*\)\./);
});

test("the second click of a double click on a decision button sends nothing, while a single click and a key press do", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });
  const send = async (label: string, detail: number) => {
    const card = requestCard(run, keeping(["task", "always"]), () => "Dinesh") as unknown as TestElement;
    const before = page.commands().length;
    card.find("button").find((button) => button.textContent === label)!.fire("click", { detail });
    await page.settle();
    return page.commands().length - before;
  };
  for (const label of ["Allow once", "Allow for this task", "Always allow", "Deny"]) {
    assert.equal(await send(label, 2), 0, label);
    assert.equal(await send(label, 1), 1, label);
    assert.equal(await send(label, 0), 1, label);
  }
});

test("the second click of a double click on the confirmation's Allow or Deny sends nothing, while a single click and a key press do", async () => {
  const send = async (label: string, detail: number) => {
    const store = guardedPage();
    const card = pushCard(store);
    page.body.append(card);
    press(card, "Allow once").fire("click");
    await page.settle();
    const before = page.commands().length;
    page.body.find("dialog")[0].find("button").find((button) => button.textContent === label)!.fire("click", { detail });
    await page.settle();
    return page.commands().length - before;
  };
  for (const label of ["Allow", "Deny"]) {
    assert.equal(await send(label, 2), 0, label);
    assert.equal(await send(label, 1), 1, label);
    assert.equal(await send(label, 0), 1, label);
  }
});
