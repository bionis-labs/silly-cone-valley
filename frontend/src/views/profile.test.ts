import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Memory, Persona, Usage } from "../api.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, run, task, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { library } from "../testing/skillskit.ts";
import { engineSettings } from "../testing/settingskit.ts";
import { chooseChip, chosenOf, pressChip } from "../testing/lookkit.ts";
import { TestElement } from "../testing/testdom.ts";
import { bustUrl } from "../bust.ts";
import { withCanvases } from "../testing/canvas.ts";
import { mountProfile } from "./profile.ts";

const page = installPage();
const { fake, region } = page;
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));


const usage: Usage = {
  as_of_seq: 1, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, chip: false, limits: 0, windows: [],
  personas: [{ persona_id: "dinesh", runs: 4, turns: 12, input_tokens: 1500, output_tokens: 90000, cache_read_tokens: 5, cache_write_tokens: 6, context_tokens: 42000 }],
  rooms: { opened: 0, decided: 0, to_you: 0, closed: 0, runs: 0, turns: 0, input_tokens: 0, output_tokens: 0, cache_read_tokens: 0, cache_write_tokens: 0 },
};

const memory: Memory = {
  persona_id: "dinesh",
  notes: [{ id: "personas/dinesh/notes/n1", title: "Cache keys", text: "Keys hash the whole request.", saved_at: "2026-11-27T10:00:00Z" }],
  log: [{ at: "2026-11-27T11:00:00Z", kind: "task", subject: "Add a limiter", text: "Merged." }],
};

type Answer = { status: number; body: unknown };
const failing: Answer = { status: 500, body: { error: { code: "internal", message: "The engine is busy." } } };

const server = { tier: null as string | null, brief: "Plain words.", settings: (): Answer => ({ status: 200, body: engineSettings }), memory: (): Answer => ({ status: 200, body: memory }), command: (): Answer => ({ status: 200, body: { accepted: true, result: {} } }) };

const detailOf = (personaId: string, extra: Record<string, unknown> = {}) => ({
  id: personaId, name: "Celeste", role: "pm", custom: true, brief: server.brief, model_tier: server.tier, model: { effective: "sonnet", source: server.tier === null ? "default" : "persona", setting: server.tier === null ? "model_builder" : "model_deep" }, notes_enabled: true, ...extra,
});

const typeOf = (call: { body: string }) => JSON.parse(call.body).type as string;

function open(personaId: string, options: { people?: Persona[]; capabilities?: string[]; tasks?: ReturnType<typeof task>[]; runs?: ReturnType<typeof run>[]; past?: ReturnType<typeof run>[]; usage?: Usage | null } = {}) {
  server.settings = () => ({ status: 200, body: engineSettings });
  server.memory = () => ({ status: 200, body: memory });
  server.command = () => ({ status: 200, body: { accepted: true, result: {} } });
  page.reset({
    "/api/v1/snapshot/settings": () => server.settings(),
    "/api/v1/snapshot/memory/": () => server.memory(),
    "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: [] } }),
    "/api/v1/snapshot/skills": () => ({ status: 200, body: library() }),
    "/api/v1/snapshot/runs": () => ({ status: 200, body: { runs: [(options.runs ?? []).filter((live) => live.persona_id === personaId).at(-1) ?? (options.past ?? []).find((past) => past.persona_id === personaId)].filter((found) => found !== undefined), next: 0 } }),
    "/api/v1/snapshot/usage": () => (options.usage === null ? failing : { status: 200, body: options.usage ?? usage }),
    "/api/v1/snapshot/persona/": () => ({ status: 200, body: detailOf(personaId) }),
    "/api/v1/commands": () => server.command(),
  });
  const store = new Store();
  store.setPersonas(options.people ?? roster);
  store.setCapabilities(options.capabilities ?? ["persona.rename"]);
  store.load(deskOf(options.runs ?? []), null, { board: boardOf(options.tasks ?? []), usage: options.usage === null ? (null as never) : (options.usage ?? usage), goals: [] });
  const host = new TestElement("section", fake);
  const renamed: string[] = [];
  const ended: unknown[] = [];
  const stop = mountProfile(host as unknown as HTMLElement, store, personaId, {
    async rename(id, name) {
      renamed.push(`${id}:${name}`);
      const response = await fetch("/api/v1/commands", { method: "POST", body: JSON.stringify({ type: "persona.rename", payload: { persona_id: id, name } }) });
      const body = (await response.json()) as { error?: { message: string; field?: string; code: string }; result?: Persona };
      if (!response.ok) throw new (await import("../api.ts")).ApiError(response.status, (body.error?.code ?? "internal") as never, body.error?.message ?? "", body.error?.field);
      return { id, name, role: roster.find((persona) => persona.id === id)?.role ?? "" };
    },
    onError: (error) => void ended.push(error),
  });
  return { host, store, stop, renamed, ended };
}

const sectionOf = (host: TestElement, id: string) => [...host.find("section"), ...host.find("div")].find((node) => node.getAttribute("aria-labelledby") === id)!;
const factsOf = (box: TestElement) => Object.fromEntries(box.find("dt").map((term, i) => [term.textContent, box.find("dd")[i].textContent]));
const button = (box: TestElement, label: string) => box.find("button").find((node) => node.textContent === label);
const headings = (host: TestElement, tag: string) => host.find(tag).map((node) => node.textContent);

test("the page has one h1 with the name and four sections in order, each a landmark named by its heading, with the parts inside them", async () => {
  const { host, stop } = open("dinesh");
  await page.settle();

  assert.deepEqual(headings(host, "h1"), ["Dinesh"]);
  const sections = host.find("section").filter((node) => node.getAttribute("aria-labelledby") !== null);
  assert.deepEqual(sections.map((node) => node.getAttribute("aria-labelledby")), ["profile-identity", "profile-lookdesk", "profile-settings", "profile-memory"]);
  assert.deepEqual(sections.map((node) => node.find("h2")[0].textContent), ["Conversation", "Look and desk", "Settings", "Memory"]);
  for (const node of sections) {
    const heading = node.find("h2")[0];
    assert.equal(heading.id, node.getAttribute("aria-labelledby"));
    assert.equal(heading.getAttribute("tabindex"), "-1");
  }
  const parts = host.find("div").filter((node) => node.className === "profile-part");
  assert.deepEqual(parts.map((node) => node.getAttribute("aria-labelledby")), ["profile-brief", "profile-history", "profile-look", "profile-desk", "profile-model", "profile-permissions", "profile-memory-defaults"]);
  assert.deepEqual(parts.map((node) => node.find("h3")[0].textContent), ["Brief", "History", "Look", "Desk", "Model defaults", "Permissions", "Memory defaults"]);
  stop();
});

test("the Profile section gives the name, the role in plain words, what it does and the bust the Team page draws", async () => {
  const { host, stop } = open("dinesh");
  await page.settle();

  const section = sectionOf(host, "profile-identity");
  const facts = factsOf(section);
  assert.equal(facts.Name, "Dinesh");
  assert.equal(facts.Role, "Builder");
  assert.match(facts["What it does"], /code and document tasks/);
  const bust = section.find("span").find((node) => node.className === "bust")!;
  assert.equal(bust.getAttribute("aria-hidden"), "true");
  assert.equal(bust.getAttribute("data-state"), "idle");
  assert.equal(bust.find("img")[0].getAttribute("alt"), "");
  stop();
});

test("the head links the conversation, the engine settings and the Team page", async () => {
  const { host, stop } = open("dinesh");
  await page.settle();

  const hrefs = host.find("a").map((node) => [node.textContent, node.getAttribute("href")]);
  assert.deepEqual(hrefs.slice(0, 3), [["Team", "#/team"], ["Open conversation", "#/team/dinesh"], ["Engine settings", "#/settings"]]);
  assert.equal(host.find("h1")[0].getAttribute("tabindex"), "-1");
  stop();
});

test("Model for a builder names the builder model, its window and variables, and says they are set before start", async () => {
  const { host, stop } = open("dinesh");
  await page.settle();

  const section = sectionOf(host, "profile-model");
  assert.match(section.textContent, /Read when the engine starts/);
  assert.deepEqual(factsOf(section), {
    "Builder model": "sonnet Set with SCV_MODEL_BUILDER.",
    "Builder window": "200000 tokens Set with SCV_WINDOW_BUILDER.",
  });
  assert.match(section.textContent, /Its tasks, its conversation and its war room turns use the builder model/);
  stop();
});

test("Model for the host names the host model and the fast model with what the fast one does", async () => {
  const { host, stop } = open("erlich");
  await page.settle();

  const facts = factsOf(sectionOf(host, "profile-model"));
  assert.equal(facts["Host model"], "opus Set with SCV_MODEL_HOST.");
  assert.match(facts["Fast model"], /^haiku Writes the standup's one-sentence lede and the host's summary in a war room\. Set with SCV_MODEL_FAST\.$/);
  stop();
});

test("Model for the reviewer names the reviewer model", async () => {
  const { host, stop } = open("gilfoyle");
  await page.settle();

  const facts = factsOf(sectionOf(host, "profile-model"));
  assert.deepEqual(Object.keys(facts), ["Reviewer model", "Reviewer window"]);
  assert.match(facts["Reviewer model"], /SCV_MODEL_REVIEWER/);
  stop();
});

test("a role that takes documents and research says so and shows the memory switches of those tasks", async () => {
  const { host, stop } = open("jared");
  await page.settle();

  assert.match(factsOf(sectionOf(host, "profile-identity"))["What it does"], /Takes document and research tasks\./);
  const model = sectionOf(host, "profile-model");
  assert.match(model.textContent, /Its tasks, its conversation and its war room turns use the builder model/);
  assert.match(factsOf(model)["Builder model"], /SCV_MODEL_BUILDER/);
  const memory = sectionOf(host, "profile-memory");
  assert.match(memory.textContent, /SCV_BUILDER_MEMORY/);
  assert.match(memory.textContent, /SCV_RESEARCH_MEMORY/);
  stop();
});

test("Permissions states the policy in two groups for every persona, with no tier numbers", async () => {
  const { host, stop } = open("dinesh");
  await page.settle();

  const section = sectionOf(host, "profile-permissions");
  assert.deepEqual(headings(section, "h4"), ["What the app still does", "What the app leaves to Claude"]);
  assert.match(section.textContent, /Every persona works as your regular Claude session, in a git worktree for each task/);
  assert.match(section.textContent, /Writes by file tools to the app's own folder are refused/);
  assert.doesNotMatch(section.textContent, /\bT[0-4]\b/);
  assert.equal(section.find("input").length + section.find("select").length, 0, "nothing here edits the policy");
  stop();
});

test("the policy words are the same on the host's page as on a builder's", async () => {
  const a = open("dinesh");
  await page.settle();
  const builderWords = headings(sectionOf(a.host, "profile-permissions"), "li").filter((text) => !text.startsWith("rm"));
  a.stop();
  const b = open("erlich");
  await page.settle();
  assert.deepEqual(headings(sectionOf(b.host, "profile-permissions"), "li"), builderWords);
  b.stop();
});

test("Memory lists the switches that apply with their variables and values, read only", async () => {
  const { host, stop } = open("dinesh");
  await page.settle();

  const section = sectionOf(host, "profile-memory");
  const facts = factsOf(section);
  assert.match(facts["Builder memory"], /^on On, a task continues the persona's own conversation, except a task that reads research, which always starts fresh\. Off, every task starts fresh\. Set with SCV_BUILDER_MEMORY\.$/);
  assert.match(facts["Builder compaction"], /SCV_BUILDER_COMPACT/);
  assert.equal(section.find("input").length + section.find("select").length, 0);
  assert.match(section.textContent, /Read when the engine starts/);
  stop();
});

test("Memory for the reviewer and the researcher names their own switch", async () => {
  const reviewer = open("gilfoyle");
  await page.settle();
  assert.deepEqual(Object.keys(factsOf(sectionOf(reviewer.host, "profile-memory"))), ["Reviewer memory"]);
  reviewer.stop();
  const researcher = open("laurie");
  await page.settle();
  const facts = factsOf(sectionOf(researcher.host, "profile-memory"));
  assert.deepEqual(Object.keys(facts), ["Research memory"]);
  assert.match(facts["Research memory"], /^off /);
  researcher.stop();
});

test("the existing memory panel is in the section and shows the notes and the work log when opened", async () => {
  const { host, stop } = open("dinesh");
  await page.settle();

  const details = sectionOf(host, "profile-memory").find("details")[0];
  assert.equal(details.find("summary")[0].textContent, "What this persona remembers");
  details.setAttribute("open", "");
  details.fire("toggle");
  await page.settle();
  assert.match(details.textContent, /Cache keys/);
  assert.match(details.textContent, /Add a limiter/);
  assert.equal(details.find("a").find((node) => node.textContent === "Open as a record")?.getAttribute("href"), "#/records/personas/dinesh/notes/n1");
  stop();
});

test("a memory that cannot be read says so plainly with Try again, and Try again reads it again", async () => {
  const { host, stop } = open("dinesh");
  await page.settle();
  server.memory = () => failing;
  const details = sectionOf(host, "profile-memory").find("details")[0];
  details.fire("toggle");
  details.setAttribute("open", "");
  details.fire("toggle");
  await page.settle();
  assert.match(details.textContent, /Memory could not be read right now\./);

  server.memory = () => ({ status: 200, body: memory });
  button(details, "Try again")!.fire("click");
  await page.settle();
  assert.match(details.textContent, /Cache keys/);
  stop();
});

test("History shows runs, turns and tokens with no money, and links the latest run", async () => {
  const { host, stop } = open("dinesh", { runs: [run("r1", "dinesh", { state: "ended", ended_as: "done" }), run("r2", "dinesh", { turns: 3, model: "sonnet" }), run("r3", "carla")], tasks: [task("t1", { persona_id: "dinesh", state: "done" })] });
  await page.settle();

  const section = sectionOf(host, "profile-history");
  assert.deepEqual(factsOf(section), { Runs: "4", "Running now": "1", Turns: "12", "Tokens in": "1,500", "Tokens out": "90K", Tasks: "1 given, 1 done" });
  const link = section.find("a")[0];
  assert.equal(link.textContent, "Open the latest run");
  assert.equal(link.getAttribute("href"), "#/runs/r2");
  assert.match(section.textContent, /3 turns, sonnet/);
  assert.doesNotMatch(section.textContent, /[$€£]/);
  stop();
});

test("History links the newest ended run of a persona that has none live, read from the engine", async () => {
  const { host, stop } = open("dinesh", { past: [run("r9", "dinesh", { state: "ended", ended_as: "done", turns: 2, model: "haiku" })] });
  await page.settle();

  const section = sectionOf(host, "profile-history");
  assert.equal(section.find("a")[0].getAttribute("href"), "#/runs/r9");
  assert.match(section.textContent, /Ended, 2 turns, haiku|2 turns, haiku/);
  assert.equal(page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/runs")).length, 1);
  stop();
});

test("History for a persona with no run says so", async () => {
  const { host, stop } = open("john");
  await page.settle();

  const section = sectionOf(host, "profile-history");
  assert.equal(factsOf(section).Runs, "0");
  assert.match(section.textContent, /No run yet\./);
  stop();
});

test("History says not known yet until the usage snapshot has loaded", async () => {
  const { host, stop } = open("dinesh", { usage: null });
  await page.settle();
  assert.equal(factsOf(sectionOf(host, "profile-history")).Runs, "Not known yet");
  stop();
});

test("Rename sends exactly persona.rename with the id and the typed name and the heading follows", async () => {
  const { host, store, stop, renamed } = open("erlich");
  await page.settle();
  const input = sectionOf(host, "profile-identity").find("input")[0];
  (input as unknown as { value: string }).value = "Erlich Bachman";

  sectionOf(host, "profile-identity").find("form")[0].fire("submit");
  await page.settle();

  assert.deepEqual(renamed, ["erlich:Erlich Bachman"]);
  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "persona.rename", payload: { persona_id: "erlich", name: "Erlich Bachman" } }]);
  assert.equal(store.nameOf("erlich"), "Erlich Bachman");
  assert.deepEqual(headings(host, "h1"), ["Erlich Bachman"]);
  assert.equal(factsOf(sectionOf(host, "profile-identity")).Name, "Erlich Bachman");
  stop();
});

test("a name the engine refuses shows its words under the field, marks the field and keeps the name", async () => {
  const { host, store, stop } = open("erlich");
  await page.settle();
  server.command = () => ({ status: 400, body: { error: { code: "invalid", message: "name is too long", field: "name" } } });
  const section = sectionOf(host, "profile-identity");
  const input = section.find("input")[0];
  (input as unknown as { value: string }).value = "x".repeat(60);

  section.find("form")[0].fire("submit");
  await page.settle();

  const error = section.find("p").find((node) => node.className === "field-error" && !node.hidden);
  assert.equal(error?.textContent, "name is too long");
  assert.equal(input.getAttribute("aria-invalid"), "true");
  assert.equal(store.nameOf("erlich"), "Erlich");
  stop();
});

test("a failure that is not about the name shows plainly on the page and a session that ended goes to the page's own handler", async () => {
  const { host, stop, ended } = open("erlich");
  await page.settle();
  server.command = () => ({ status: 500, body: { error: { code: "internal", message: "The engine is busy." } } });
  const section = sectionOf(host, "profile-identity");

  section.find("form")[0].fire("submit");
  await page.settle();
  const alert = section.find("p").find((node) => node.getAttribute("role") === "alert" && !node.hidden);
  assert.equal(alert?.textContent, "The engine is busy.");
  assert.equal(ended.length, 0);

  server.command = () => ({ status: 401, body: { error: { code: "unauthenticated", message: "Your session ended." } } });
  section.find("form")[0].fire("submit");
  await page.settle();
  assert.equal(ended.length, 1);
  stop();
});

test("the rename form names itself by the persona so a screen reader hears who is renamed, with ids that do not clash with the Team page", async () => {
  const { host, stop } = open("erlich");
  await page.settle();

  const section = sectionOf(host, "profile-identity");
  const input = section.find("input")[0];
  const submit = section.find("button")[0];
  assert.equal(submit.textContent, "Rename");
  assert.match(input.getAttribute("aria-labelledby")!, /label-profile-erlich profile-name-erlich/);
  assert.ok(!input.id.startsWith("field-erlich"), input.id);
  assert.equal(host.byId("profile-name-erlich")?.textContent, "Erlich");
  stop();
});

test("without the rename capability the form is hidden", async () => {
  const { host, stop } = open("erlich", { capabilities: [] });
  await page.settle();

  assert.equal(sectionOf(host, "profile-identity").find("form")[0].hidden, true);
  stop();
});

test("the rename form follows the name the engine lists, persona.rename, and not the retired roster.rename", async () => {
  const listed = open("erlich", { capabilities: ["persona.rename"] });
  const retired = open("erlich", { capabilities: ["roster.rename"] });
  await page.settle();

  assert.equal(sectionOf(listed.host, "profile-identity").find("form")[0].hidden, false);
  assert.equal(sectionOf(retired.host, "profile-identity").find("form")[0].hidden, true);
  listed.stop();
  retired.stop();
});

function openBroken() {
  page.reset({
    "/api/v1/snapshot/settings": () => failing,
    "/api/v1/snapshot/memory/": () => ({ status: 200, body: memory }),
    "/api/v1/snapshot/usage": () => ({ status: 200, body: usage }),
    "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: [] } }),
    "/api/v1/snapshot/skills": () => ({ status: 200, body: library() }),
    "/api/v1/commands": () => server.command(),
  });
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), usage, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountProfile(host as unknown as HTMLElement, store, "dinesh", { rename: async (id, name) => ({ id, name, role: "builder" }), onError: () => {} });
  return { host, stop };
}

test("a failing settings snapshot shows a plain error with Try again in Model and Memory while the other sections work", async () => {
  const { host, stop } = openBroken();
  await page.settle();

  for (const id of ["profile-model", "profile-memory"]) {
    const section = sectionOf(host, id);
    const problem = section.find("p").find((node) => node.className === "field-error" && !node.hidden);
    assert.equal(problem?.textContent, "Could not read the engine settings. The engine is busy.", id);
    assert.equal(problem?.getAttribute("role"), null, "the error is announced once, not by two live regions");
    assert.equal(button(section, "Try again")?.hidden, false, id);
    assert.equal(section.find("dl").length, 0, id);
  }
  assert.equal(region.textContent, "Could not read the engine settings. The engine is busy.", "announced once");
  assert.match(sectionOf(host, "profile-permissions").textContent, /A run that repeats one call, or fails again and again, is steered and then stopped/);
  assert.equal(factsOf(sectionOf(host, "profile-history")).Runs, "4");
  assert.equal(factsOf(sectionOf(host, "profile-identity")).Role, "Builder");
  stop();
});

test("Try again reads the settings again, shows them, announces it and puts the focus on that section's heading", async () => {
  const { host, stop } = openBroken();
  await page.settle();
  const before = page.calls.filter((call) => call.path === "/api/v1/snapshot/settings").length;

  page.answers["/api/v1/snapshot/settings"] = () => ({ status: 200, body: engineSettings });
  const model = sectionOf(host, "profile-model");
  button(model, "Try again")!.fire("click");
  await page.settle();

  assert.equal(page.calls.filter((call) => call.path === "/api/v1/snapshot/settings").length, before + 1);
  assert.match(factsOf(model)["Builder model"], /SCV_MODEL_BUILDER/);
  assert.match(factsOf(sectionOf(host, "profile-memory"))["Builder memory"], /SCV_BUILDER_MEMORY/, "the other section is filled by the same read");
  assert.equal(button(model, "Try again")?.hidden, true);
  assert.equal(region.textContent, "Engine settings loaded.");
  assert.equal(fake.activeElement, model.find("h3")[0]);
  stop();
});

test("Try again that fails again keeps the error and the button", async () => {
  const { host, stop } = openBroken();
  await page.settle();

  const memorySection = sectionOf(host, "profile-memory");
  button(memorySection, "Try again")!.fire("click");
  await page.settle();

  assert.equal(button(memorySection, "Try again")?.hidden, false);
  assert.equal((button(memorySection, "Try again") as unknown as { disabled: boolean }).disabled, false);
  assert.equal(region.textContent, "Could not read the engine settings. The engine is busy.", "a second failure is announced again");
  stop();
});

test("an unknown persona id shows a plain not-found with a way back and no sections", async () => {
  const { host, stop } = open("nobody");
  await page.settle();

  assert.deepEqual(headings(host, "h1"), ["Persona not found"]);
  const gone = host.find("div").find((node) => node.className.includes("empty-state"))!;
  assert.equal(gone.hidden, false);
  assert.match(gone.textContent, /That persona doesn't exist/);
  assert.equal(gone.find("a")[0].getAttribute("href"), "#/team");
  assert.equal(host.find("div").find((node) => node.className === "profile-sections")!.hidden, true);
  assert.equal(page.calls.filter((call) => call.path === "/api/v1/snapshot/settings").length, 0, "it does not read what it will not show");
  stop();
});

test("before the team has loaded the page says it is loading and then fills in", async () => {
  const { host, store, stop } = open("dinesh", { people: [] });
  await page.settle();
  assert.deepEqual(headings(host, "h1"), ["Loading…"]);
  assert.equal(host.find("div").find((node) => node.className.includes("empty-state"))!.hidden, true);

  store.setPersonas(roster);
  await page.settle();
  assert.deepEqual(headings(host, "h1"), ["Dinesh"]);
  assert.equal(host.find("section").filter((node) => node.getAttribute("aria-labelledby") !== null).length, 4);
  stop();
});

test("the words are plain: no exclamation marks, no money, sentence case headings, buttons that start with a verb", async () => {
  const { host, stop } = open("dinesh");
  await page.settle();

  assert.doesNotMatch(host.textContent, /!/);
  assert.doesNotMatch(host.textContent, /[$€£]/);
  for (const heading of [...host.find("section").flatMap((node) => node.find("h2")), ...host.find("h3")]) assert.doesNotMatch(heading.textContent, /^[A-Z][a-z]+ [A-Z][a-z]+/, heading.textContent);
  const labelled = host.find("button").filter((node) => !node.hidden && node.textContent !== "" && node.className !== "look-chip").map((node) => node.textContent);
  assert.deepEqual([...new Set(labelled)].sort(), ["Clear", "Clear title and props", "Rename", "Save brief", "Save desk", "Save look", "Save model", "Turn left", "Turn right", "Use the show's look"]);
  stop();
});

test("the page writes no markup", async () => {
  const hostile: Persona[] = [{ id: "dinesh", name: "<img src=x onerror=alert(1)>", role: "builder" }];
  const { host, stop } = open("dinesh", { people: hostile });
  await page.settle();

  assert.equal(host.find("img").filter((node) => node.getAttribute("src") === "x").length, 0);
  assert.ok(host.textContent.includes("<img src=x onerror=alert(1)>"));
  stop();
});

test("a streamed chunk in the store replaces no node of the Model list, the Memory list, the name or the heading", async () => {
  const { host, store, stop } = open("dinesh");
  await page.settle();
  const watched = () => [
    sectionOf(host, "profile-model").find("dl")[0],
    sectionOf(host, "profile-memory").find("dl")[0],
    sectionOf(host, "profile-identity").find("bdi")[0],
    host.find("h1")[0].children[0],
    sectionOf(host, "profile-history").find("dl")[0],
    sectionOf(host, "profile-permissions").find("ul")[0],
  ];
  const before = watched();

  store.appendLive("r1", "a chunk of live text");
  store.appendLive("r1", " and another");

  const after = watched();
  assert.equal(before.length, 6);
  before.forEach((node, i) => assert.equal(after[i], node, `node ${i} was replaced`));
  stop();
});

test("a rename writes the new name once into the heading and the Profile section", async () => {
  const { host, store, stop } = open("dinesh");
  await page.settle();
  const heading = host.find("h1")[0].children[0];

  store.upsertPersona({ id: "dinesh", name: "Dinesh C", role: "builder" });

  assert.notEqual(host.find("h1")[0].children[0], heading);
  assert.equal(host.find("h1")[0].textContent, "Dinesh C");
  assert.equal(factsOf(sectionOf(host, "profile-identity")).Name, "Dinesh C");
  stop();
});

test("the page reads usage again every 20 seconds and clears its timers when it is left", async () => {
  const w = (globalThis as unknown as { window: { setInterval: (run: () => void, ms: number) => number; clearInterval: (id: number) => void } }).window;
  const realSet = w.setInterval;
  const realClear = w.clearInterval;
  const delays: number[] = [];
  const cleared: number[] = [];
  w.setInterval = (run, ms) => {
    delays.push(ms);
    return realSet(run, ms);
  };
  w.clearInterval = (id) => void cleared.push(id);
  try {
    const { stop } = open("dinesh");
    await page.settle();
    const reads = () => page.calls.filter((call) => call.path === "/api/v1/snapshot/usage").length;
    const first = reads();
    assert.ok(delays.includes(20000), String(delays));

    await page.refresh();
    assert.equal(reads(), first + 1);

    stop();
    assert.deepEqual([...cleared].sort(), page.intervals.map((_, i) => i + 1), "every timer the page started is cleared");
  } finally {
    w.setInterval = realSet;
    w.clearInterval = realClear;
  }
});

test("leaving the page stops it reading and following the store", async () => {
  const { host, store, stop } = open("dinesh");
  await page.settle();
  stop();
  const before = host.textContent;

  store.upsertPersona({ id: "dinesh", name: "Changed", role: "builder" });
  assert.equal(host.textContent, before);
});

const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true };
const people = (extra: Persona = celeste) => [...roster, extra];

test("a persona the owner added and a pack persona both have a Brief section with the saved brief", async () => {
  const mine = open("celeste", { people: people() });
  await page.settle();
  const brief = sectionOf(mine.host, "profile-brief");

  assert.ok(brief, "the Brief section exists");
  assert.equal(brief.find("h3")[0].textContent, "Brief");
  assert.equal((mine.host.byId("profile-brief-text") as unknown as { value: string }).value, "Plain words.");
  assert.equal(mine.host.byId("profile-brief-count")!.textContent, "12 of 4,000 characters");
  const order = mine.host.find("section").filter((node) => node.getAttribute("aria-labelledby") !== null).map((node) => node.getAttribute("aria-labelledby"));
  assert.deepEqual(order, ["profile-identity", "profile-lookdesk", "profile-settings", "profile-memory"]);
  mine.stop();

  const pack = open("dinesh");
  await page.settle();
  assert.ok(sectionOf(pack.host, "profile-brief"), "the cast has a brief too");
  assert.equal((pack.host.byId("profile-brief-text") as unknown as { value: string }).value, "Plain words.");
  pack.stop();
});

test("a role change shows the new role's facts without reloading the page", async () => {
  const { host, store, stop } = open("celeste", { people: people() });
  await page.settle();
  const identity = sectionOf(host, "profile-identity");

  store.upsertPersona({ ...celeste, role: "host" });

  assert.equal(factsOf(identity).Role, "Host");
  assert.match(factsOf(identity)["What it does"], /Turns your goals into plans/);
  stop();
});

const sky = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", acc: ["headset"] };

test("a persona the owner added and a pack persona both have a Look section with the editor, and only the words of the clear button differ", async () => {
  const mine = open("celeste", { people: people() });
  await page.settle();
  const look = sectionOf(mine.host, "profile-look");

  assert.ok(look, "the Look section exists");
  assert.equal(look.find("h3")[0].textContent, "Look");
  assert.equal(look.find("h3")[0].getAttribute("tabindex"), "-1");
  assert.ok(mine.host.byId("look-style"));
  assert.ok(mine.host.byId("look-save"));
  mine.stop();

  assert.equal(mine.host.byId("look-clear")!.textContent, "Use the plain look");
  const pack = open("dinesh");
  await page.settle();
  const shown = sectionOf(pack.host, "profile-look");
  assert.ok(shown, "the Look section exists for the show's people too");
  assert.equal(shown.find("h3")[0].textContent, "Look");
  assert.equal(chosenOf(pack.host, "style"), showPack.looks.dinesh.style, "the editor starts from the look the person is drawn with");
  assert.equal(pack.host.byId("look-status")!.textContent, "Using the show's look. Change a piece to give them their own.");
  assert.equal(pack.host.byId("look-clear")!.textContent, "Use the show's look");
  pack.stop();
});

test("saving a look on the Profile page sends the command, puts the look in the store and redraws the header bust, and focuses the Look heading", async () => {
  const restore = withCanvases(fake);
  const mine = open("celeste", { people: people() });
  await page.settle();
  page.answers["/api/v1/commands"] = () => ({ status: 200, body: { accepted: true, result: { ...celeste, brief: "", look: sky } } });
  const head = () => mine.host.find("div").find((node) => node.className === "profile-head")!.children[0] as TestElement;
  const before = head();
  const control = (id: string) => mine.host.byId(id) as unknown as TestElement & { value: string };
  chooseChip(mine.host, "style", "long");
  control("look-hair").value = "#8fb4d9";
  control("look-hair").fire("input");
  control("look-skin").value = "#f0d6c2";
  control("look-skin").fire("input");
  control("look-shirt").value = "#eef1f8";
  control("look-shirt").fire("input");
  pressChip(mine.host, "headset", true);

  mine.host.byId("look-save")!.fire("click");
  await page.settle();
  const src = (head().find("img")[0] as TestElement).getAttribute("src");
  const expected = bustUrl(sky, "md");
  restore();

  const sent = page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: { persona_id: string; look: { style: string; acc: string[] } } });
  assert.equal(sent.length, 1);
  assert.equal(sent[0].type, "persona.set_look");
  assert.equal(sent[0].payload.persona_id, "celeste");
  assert.equal(sent[0].payload.look.style, "long");
  assert.deepEqual(sent[0].payload.look.acc, ["headset"]);
  assert.deepEqual(mine.store.personaOf("celeste")?.look, sky);
  assert.notEqual(head(), before, "the header bust was replaced");
  assert.equal(src, expected);
  assert.equal(fake.activeElement, sectionOf(mine.host, "profile-look").find("h3")[0]);
  mine.stop();
});

test("a look that arrives from elsewhere redraws the header bust and fills the editor", async () => {
  const restore = withCanvases(fake);
  const mine = open("celeste", { people: people() });
  await page.settle();

  mine.store.upsertPersona({ ...celeste, look: sky });
  const head = mine.host.find("div").find((node) => node.className === "profile-head")!.children[0] as TestElement;
  const src = head.find("img")[0].getAttribute("src");
  const expected = bustUrl(sky, "md");
  restore();

  assert.equal(src, expected);
  assert.equal(chosenOf(mine.host, "style"), "long");
  assert.equal(mine.host.byId("look-status")!.textContent, "Saved.");
  mine.stop();
});

test("dressing a pack persona on the Profile page sends the command for that persona, keeps the show's look as the way back, redraws the header, and Use the show's look returns to it", async () => {
  const restore = withCanvases(fake);
  const pack = open("dinesh");
  await page.settle();
  const control = (id: string) => pack.host.byId(id) as unknown as TestElement & { value: string };
  const head = () => pack.host.find("div").find((node) => node.className === "profile-head")!.children[0] as TestElement;
  const srcOf = () => (head().find("img")[0] as TestElement).getAttribute("src");
  const shows = srcOf();
  const dressed = { ...showPack.looks.dinesh, style: "bun", outfit: "blazer" };
  page.answers["/api/v1/commands"] = () => ({ status: 200, body: { accepted: true, result: { id: "dinesh", name: "Dinesh", role: "builder", brief: "", look: dressed } } });
  chooseChip(pack.host, "style", "bun");
  chooseChip(pack.host, "outfit", "blazer");

  pack.host.byId("look-save")!.fire("click");
  await page.settle();
  const mine = srcOf();

  page.answers["/api/v1/commands"] = () => ({ status: 200, body: { accepted: true, result: { id: "dinesh", name: "Dinesh", role: "builder", brief: "" } } });
  pack.host.byId("look-clear")!.fire("click");
  await page.settle();
  const back = srcOf();
  const afterClear = pack.store.personaOf("dinesh")?.look;
  restore();

  const sent = page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: { persona_id: string; look: { style: string; outfit: string } | null } });
  assert.equal(sent.length, 2);
  assert.equal(sent[0].payload.persona_id, "dinesh");
  assert.equal(sent[0].payload.look?.style, "bun");
  assert.equal(sent[0].payload.look?.outfit, "blazer");
  assert.deepEqual(sent[1], { type: "persona.set_look", payload: { persona_id: "dinesh", look: null } });
  assert.notEqual(mine, shows, "the header shows the owner's look");
  assert.equal(back, shows, "the header is the show's look again");
  assert.equal(afterClear, undefined, "the override is removed from the store, not replaced with the pack look");
  assert.equal(pack.host.byId("look-status")!.textContent, "Using the show's look.");
  assert.equal(region.textContent, "Dinesh is back to the show's look.");
  pack.stop();
});

test("every Permissions section says what the app still does and what it leaves to Claude, and has no sandbox policy", async () => {
  for (const id of ["celeste", "dinesh"]) {
    const page2 = open(id, { people: people() });
    await page.settle();
    const permissions = sectionOf(page2.host, "profile-permissions");

    const titles = permissions.find("h4").map((node) => node.textContent);
    assert.deepEqual(titles, ["What the app still does", "What the app leaves to Claude"], id);
    const said = permissions.textContent;
    assert.match(said, /regular Claude session/, id);
    assert.match(said, /Writes by file tools to the app's own folder are refused/, id);
    assert.match(said, /act as you through the app's API, including approving a push or deciding a card/, id);
    assert.match(said, /Always allow has Claude Code write the rule to the repository's \.claude\/settings\.local\.json\. The app never writes your own Claude settings/, id);
    assert.doesNotMatch(said, /sandbox|full access/i, id);
    assert.doesNotMatch(sectionOf(page2.host, "profile-identity").textContent, /Full access/, id);
    page2.stop();
  }
});

test("the Model section says so when a tier overrides the role's model", async () => {
  server.tier = "deep";
  const { host, stop } = open("dinesh");
  await page.settle();

  const note = host.byId("profile-model-tier-note")!;
  assert.equal(note.hidden, false);
  assert.match(note.textContent, /You chose the deep tier for Dinesh\. It overrides the model below/);
  server.tier = null;
  stop();
  const plain = open("dinesh");
  await page.settle();
  assert.equal(plain.host.byId("profile-model-tier-note")!.hidden, true);
  plain.stop();
});

test("every Profile page has a Desk section, owner text only, with the title field, the seven props and Save and Clear", async () => {
  for (const id of ["celeste", "dinesh", "erlich"]) {
    const view = open(id, { people: id === "celeste" ? people() : roster });
    await page.settle();
    const desk = sectionOf(view.host, "profile-desk");

    assert.ok(desk, id);
    assert.equal(desk.find("h3")[0].textContent, "Desk");
    assert.equal(desk.find("h3")[0].getAttribute("tabindex"), "-1");
    assert.ok(view.host.byId("desk-title"));
    assert.equal(view.host.find("input").filter((node) => node.id.startsWith("desk-prop-")).length, 7);
    assert.ok(view.host.byId("desk-save"));
    assert.ok(view.host.byId("desk-clear"));
    view.stop();
  }
});

test("saving a title and props on the Profile page sends both commands, puts them in the store, shows the title in the header facts and focuses the Desk heading", async () => {
  const mine = open("dinesh");
  await page.settle();
  page.answers["/api/v1/commands"] = () => {
    const { type, payload } = JSON.parse(page.calls.at(-1)!.body) as { type: string; payload: Record<string, unknown> };
    return { status: 200, body: { accepted: true, result: { ...detailOf("dinesh"), ...(type === "persona.set_title" ? { title: payload.title } : { props: payload.props }) } } };
  };
  const control = (id: string) => mine.host.byId(id) as unknown as TestElement & { value: string; checked: boolean };
  assert.equal(mine.host.find("dt").find((node) => node.textContent === "Title")!.hidden, true, "no title, no fact");
  control("desk-title").value = "Chief of Vibes";
  control("desk-title").fire("input");
  control("desk-prop-lamp").checked = true;
  control("desk-prop-lamp").fire("change");

  mine.host.byId("desk-save")!.fire("click");
  await page.settle();

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [
    { type: "persona.set_title", payload: { persona_id: "dinesh", title: "Chief of Vibes" } },
    { type: "persona.set_props", payload: { persona_id: "dinesh", props: ["lamp"] } },
  ]);
  assert.equal(mine.store.personaOf("dinesh")?.title, "Chief of Vibes");
  assert.deepEqual(mine.store.personaOf("dinesh")?.props, ["lamp"]);
  const term = mine.host.find("dt").find((node) => node.textContent === "Title")!;
  assert.equal(term.hidden, false);
  assert.equal(factsOf(sectionOf(mine.host, "profile-identity")).Title, "Chief of Vibes");
  assert.equal(fake.activeElement, sectionOf(mine.host, "profile-desk").find("h3")[0]);
  assert.equal(region.textContent, "Saved the title and props for Dinesh.");
  mine.stop();
});

test("a title that arrives from elsewhere shows in the header facts and fills the clean Desk form, and clearing it hides the fact", async () => {
  const mine = open("dinesh");
  await page.settle();

  mine.store.upsertPersona({ ...roster.find((person) => person.id === "dinesh")!, title: "Head of Snacks", props: ["mug"] });
  assert.equal(factsOf(sectionOf(mine.host, "profile-identity")).Title, "Head of Snacks");
  assert.equal((mine.host.byId("desk-title") as unknown as { value: string }).value, "Head of Snacks");
  assert.equal((mine.host.byId("desk-prop-mug") as unknown as { checked: boolean }).checked, true);
  mine.store.upsertPersona(roster.find((person) => person.id === "dinesh")!);

  assert.equal(mine.host.find("dt").find((node) => node.textContent === "Title")!.hidden, true);
  mine.stop();
});
