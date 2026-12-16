import assert from "node:assert/strict";
import { test } from "node:test";

import type { Persona } from "../api.ts";
import { knownProps } from "../deskmodel.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createDeskEditor } from "./deskeditor.ts";

const page = installPage();
const { fake, region } = page;

type Control = TestElement & { value: string; disabled: boolean; checked: boolean };
type Answer = { status: number; body: unknown };
type Sent = { type: string; payload: Record<string, unknown> };

const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true };
const richard: Persona = { id: "richard", name: "Richard", role: "architect" };

let stored: { title: string | null; props: string[] | null } = { title: null, props: null };

const echo = (): Answer => {
  const call = page.calls.at(-1)!;
  const { type, payload } = JSON.parse(call.body) as Sent;
  if (type === "persona.set_title") stored.title = payload.title as string | null;
  if (type === "persona.set_props") stored.props = payload.props as string[] | null;
  return { status: 200, body: { accepted: true, result: { ...celeste, brief: "", ...(stored.title === null ? {} : { title: stored.title }), ...(stored.props === null ? {} : { props: knownProps(stored.props as string[]) }) } } };
};

function open(persona: Persona = celeste, answer: () => Answer = echo) {
  page.reset({ "/api/v1/commands": answer });
  stored = { title: persona.title ?? null, props: persona.props ?? null };
  const saved: { title: string | null; props: string[] | null }[] = [];
  const ended: unknown[] = [];
  let focused = 0;
  const editor = createDeskEditor(persona, { onSaved: (desk) => void saved.push(desk), onEnded: (error) => void ended.push(error), afterSave: () => void focused++ });
  const root = editor.node as unknown as TestElement;
  return { editor, root, saved, ended, focused: () => focused };
}

const part = (root: TestElement, id: string) => root.byId(id) as Control;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as Sent);
const type = (root: TestElement, text: string) => {
  part(root, "desk-title").value = text;
  part(root, "desk-title").fire("input");
};
const tick = (root: TestElement, id: string, on: boolean) => {
  part(root, `desk-prop-${id}`).checked = on;
  part(root, `desk-prop-${id}`).fire("change");
};

test("the section has a labelled title field with a counter, seven prop checkboxes in a fieldset, Save and Clear, and starts with nothing to save", () => {
  const { root } = open();

  const label = root.find("label").find((candidate) => candidate.getAttribute("for") === "desk-title");
  assert.equal(label?.textContent, "Title");
  assert.equal(part(root, "desk-title").getAttribute("type"), "text");
  assert.match(part(root, "desk-title").getAttribute("aria-describedby")!, /desk-title-help/);
  assert.equal(part(root, "desk-title-count").textContent, "0 of 40");
  const boxes = root.find("input").filter((input) => input.getAttribute("type") === "checkbox");
  assert.deepEqual(boxes.map((box) => box.getAttribute("value")), ["plant", "mug", "lamp", "figurine", "frame", "stickers", "books"]);
  assert.ok(boxes.every((box) => root.find("label").some((candidate) => candidate.className === "choice" && candidate.children.includes(box))));
  assert.deepEqual(root.find("legend").map((legend) => legend.textContent), ["Desk props"]);
  assert.equal(part(root, "desk-save").disabled, true);
  assert.equal(part(root, "desk-clear").disabled, true);
  assert.equal(part(root, "desk-status").textContent, "No title and no props yet.");
  assert.equal(part(root, "desk-status").getAttribute("role"), "status");
  assert.match(root.textContent, /never sent to a model/);
});

test("typing counts by code points live, shows the nameplate as it will read, and enables Save", () => {
  const { root } = open();

  type(root, "  Chief of Vibes ");

  assert.equal(part(root, "desk-title-count").textContent, "14 of 40");
  assert.equal(part(root, "desk-title-problem").textContent, "");
  assert.equal(part(root, "desk-title-problem").hidden, false, "the live region stays rendered so the reason is announced when it arrives");
  assert.equal(part(root, "desk-title-problem").getAttribute("aria-live"), "polite");
  assert.equal(part(root, "desk-save").disabled, false);
  assert.equal(part(root, "desk-status").textContent, "Not saved yet.");
  assert.equal(root.find("span").find((node) => node.className === "desk-plate")!.textContent, "Chief of Vibes");
});

test("a title the engine would refuse is refused on the page with the engine's sentence, as the person types, and cannot be saved", () => {
  const { root } = open();

  type(root, "Chief\u200bVibes");
  assert.notEqual(part(root, "desk-title-problem").textContent, "");
  assert.equal(part(root, "desk-title-problem").textContent, "A title cannot hold control, hidden, invisible or unassigned characters, other than the joiners inside an emoji.");
  assert.equal(part(root, "desk-title").getAttribute("aria-invalid"), "true");
  assert.equal(part(root, "desk-save").disabled, true);
  assert.equal(part(root, "desk-status").textContent, "Fix the title to save.");

  type(root, "a".repeat(45));
  assert.equal(part(root, "desk-title-count").textContent, "45 of 40, 5 too many");
  assert.equal(part(root, "desk-title-problem").textContent, "A title is at most 40 characters.");

  type(root, "Chief\u202eVibes");
  assert.equal(part(root, "desk-title-problem").textContent, "A title cannot hold control, hidden, invisible or unassigned characters, other than the joiners inside an emoji.");

  type(root, "Fine");
  assert.equal(part(root, "desk-title-problem").textContent, "");
  assert.equal(part(root, "desk-title-problem").hidden, false, "the live region stays rendered so the reason is announced when it arrives");
  assert.equal(part(root, "desk-title-problem").getAttribute("aria-live"), "polite");
  assert.equal(part(root, "desk-title").getAttribute("aria-invalid"), null);
  assert.equal(part(root, "desk-save").disabled, false);
});

test("the title field has no length limit that would silently cut what was typed", () => {
  const { root } = open();
  assert.equal(part(root, "desk-title").getAttribute("maxlength"), null);
});

test("ticking props counts them, and a full desk of four disables the rest and says why", () => {
  const { root } = open();

  tick(root, "books", true);
  tick(root, "plant", true);
  assert.equal(part(root, "desk-prop-count").textContent, "2 of 4 props");
  tick(root, "mug", true);
  tick(root, "lamp", true);

  assert.match(part(root, "desk-prop-count").textContent, /^4 of 4 props\. That is the most a desk holds\./);
  for (const id of ["figurine", "frame", "stickers"]) assert.equal(part(root, `desk-prop-${id}`).disabled, true, id);
  for (const id of ["plant", "mug", "lamp", "books"]) assert.equal(part(root, `desk-prop-${id}`).disabled, false, `${id} can still be unticked`);
  tick(root, "mug", false);
  assert.equal(part(root, "desk-prop-frame").disabled, false);
  assert.equal(part(root, "desk-prop-count").textContent, "3 of 4 props");
});

test("Save sends the title for a new title and the props in the engine's order, once each, then announces, tells the page and moves focus", async () => {
  const { root, saved, focused } = open();
  type(root, "Chief of Vibes");
  tick(root, "books", true);
  tick(root, "plant", true);

  part(root, "desk-save").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [
    { type: "persona.set_title", payload: { persona_id: "celeste", title: "Chief of Vibes" } },
    { type: "persona.set_props", payload: { persona_id: "celeste", props: ["plant", "books"] } },
  ]);
  assert.deepEqual(saved, [{ title: "Chief of Vibes", props: ["plant", "books"] }]);
  assert.equal(part(root, "desk-status").textContent, "Saved.");
  assert.equal(region.textContent, "Saved the title and props for Celeste.");
  assert.equal(part(root, "desk-save").disabled, true);
  assert.equal(part(root, "desk-clear").disabled, false);
  assert.equal(focused(), 1);
});

test("Save sends only what changed: a new title alone is one command, a prop alone is one command", async () => {
  const { root } = open({ ...celeste, title: "Chief of Vibes", props: ["plant"] });
  type(root, "Head of Snacks");

  part(root, "desk-save").fire("click");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "persona.set_title", payload: { persona_id: "celeste", title: "Head of Snacks" } }]);

  tick(root, "mug", true);
  part(root, "desk-save").fire("click");
  await page.settle();
  assert.deepEqual(sent().slice(1), [{ type: "persona.set_props", payload: { persona_id: "celeste", props: ["plant", "mug"] } }]);
});

test("a blank title over a stored title is a null, and unticking every prop is a null", async () => {
  const { root, saved } = open({ ...celeste, title: "Chief of Vibes", props: ["plant"] });
  type(root, "   ");
  tick(root, "plant", false);

  part(root, "desk-save").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [
    { type: "persona.set_title", payload: { persona_id: "celeste", title: null } },
    { type: "persona.set_props", payload: { persona_id: "celeste", props: null } },
  ]);
  assert.deepEqual(saved, [{ title: null, props: null }]);
  assert.equal(part(root, "desk-status").textContent, "Saved.");
  assert.equal(part(root, "desk-save").disabled, true);
  assert.equal(part(root, "desk-clear").disabled, true, "nothing is left to clear");
});

test("Clear removes the title and the props in two commands, announces it in words and leaves the fields empty", async () => {
  const { root, saved, focused } = open({ ...celeste, title: "Chief of Vibes", props: ["plant", "mug"] });
  assert.equal(part(root, "desk-clear").disabled, false);

  part(root, "desk-clear").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [
    { type: "persona.set_title", payload: { persona_id: "celeste", title: null } },
    { type: "persona.set_props", payload: { persona_id: "celeste", props: null } },
  ]);
  assert.deepEqual(saved, [{ title: null, props: null }]);
  assert.equal(part(root, "desk-title").value, "");
  assert.equal(part(root, "desk-prop-plant").checked, false);
  assert.equal(part(root, "desk-status").textContent, "Cleared.");
  assert.equal(region.textContent, "Cleared the title and props for Celeste.");
  assert.equal(part(root, "desk-clear").disabled, true);
  assert.equal(focused(), 1);
});

test("Clear sends only the command there is something to clear for", async () => {
  const { root } = open({ ...celeste, props: ["plant"] });

  part(root, "desk-clear").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_props", payload: { persona_id: "celeste", props: null } }]);
});

test("a refused save shows the engine's words, keeps what was typed, says it was not saved and puts focus back on the button", async () => {
  const refusal = () => ({ status: 400, body: { error: { code: "invalid", message: "title: A title is at most 40 characters.", field: "title" } } });
  const { root, saved } = open(celeste, refusal);
  type(root, "Chief of Vibes");

  part(root, "desk-save").fire("click");
  await page.settle();

  assert.equal(part(root, "desk-failure").hidden, false);
  assert.match(part(root, "desk-failure").textContent, /A title is at most 40 characters\./);
  assert.equal(part(root, "desk-status").textContent, "Not saved.");
  assert.equal(part(root, "desk-title").value, "Chief of Vibes", "what was typed is kept");
  assert.deepEqual(saved, []);
  assert.equal(fake.activeElement, part(root, "desk-save"));
  assert.equal(part(root, "desk-save").disabled, false, "it can be tried again");
});

test("when the title is saved and the props are refused the page learns of the title and the props stay to try again", async () => {
  let calls = 0;
  const answer = () => {
    calls++;
    return calls === 1 ? echo() : { status: 409, body: { error: { code: "conflict", message: "Try again in a moment." } } };
  };
  const { root, saved } = open(celeste, answer);
  type(root, "Chief of Vibes");
  tick(root, "mug", true);

  part(root, "desk-save").fire("click");
  await page.settle();

  assert.deepEqual(saved, [{ title: "Chief of Vibes", props: null }]);
  assert.equal(part(root, "desk-status").textContent, "Not saved.");
  assert.equal(part(root, "desk-prop-mug").checked, true, "the ticked prop stays");
  assert.equal(part(root, "desk-save").disabled, false);
});

test("an ended session is handed to the page and nothing else is announced", async () => {
  const { root, ended } = open(celeste, () => ({ status: 401, body: { error: { code: "unauthenticated", message: "Your session ended." } } }));
  type(root, "Chief");

  part(root, "desk-save").fire("click");
  await page.settle();

  assert.equal(ended.length, 1);
  assert.equal(region.textContent, "");
});

test("a person who has a title and props opens with them, and a prop this page does not know is left out of the boxes", () => {
  const { root } = open({ ...richard, title: "Head of Snacks", props: ["lamp", "telescope"] });

  assert.equal(part(root, "desk-title").value, "Head of Snacks");
  assert.equal(part(root, "desk-prop-lamp").checked, true);
  assert.equal(root.find("input").filter((input) => input.getAttribute("type") === "checkbox").length, 7);
  assert.equal(part(root, "desk-status").textContent.startsWith("Saved: title Head of Snacks"), true);
  assert.equal(part(root, "desk-save").disabled, true, "opening the page is not an edit");
});

test("a title or props that arrive from elsewhere fill a clean form and never overwrite what is being typed", () => {
  const { editor, root } = open();
  editor.setPersona({ ...celeste, title: "Chief of Vibes", props: ["mug"] });
  assert.equal(part(root, "desk-title").value, "Chief of Vibes");
  assert.equal(part(root, "desk-prop-mug").checked, true);

  type(root, "Mine");
  editor.setPersona({ ...celeste, title: "Theirs", props: ["mug"] });
  assert.equal(part(root, "desk-title").value, "Mine");
  assert.equal(part(root, "desk-status").textContent, "Not saved yet.");
});

test("a hostile title typed in is text in the counter and the plate, never markup", () => {
  const { root } = open();
  type(root, "<img src=x onerror=alert(1)>");

  assert.equal(root.find("img").length, 0);
  assert.equal(part(root, "desk-title-problem").textContent, "", "markup is only text, and a title may hold it");
  assert.equal(root.find("span").find((node) => node.className === "desk-plate")!.textContent, "<img src=x onerror=alert(1)>");
  const hostile = { ...richard, title: "<img src=x onerror=alert(1)>" };
  const stored = open(hostile).root;
  assert.equal(stored.find("img").length, 0);
  assert.ok(stored.textContent.includes("<img src=x onerror=alert(1)>") === false || part(stored, "desk-title").value === "<img src=x onerror=alert(1)>");
});

test("a stored title today's rules would refuse opens with the engine's sentence, cannot be saved as it is, and can be cleared", async () => {
  const { root } = open({ ...richard, title: "Mega\u200blead", props: ["mug"] });

  assert.equal(part(root, "desk-title").value, "Mega\u200blead");
  assert.match(part(root, "desk-title-problem").textContent, /^A title cannot hold control/);
  assert.equal(part(root, "desk-save").disabled, true);
  assert.equal(part(root, "desk-clear").disabled, false);
  part(root, "desk-clear").fire("click");
  await page.settle();
  assert.deepEqual(sent().map((command) => command.type), ["persona.set_title", "persona.set_props"]);
  assert.equal(part(root, "desk-title").value, "");
});
