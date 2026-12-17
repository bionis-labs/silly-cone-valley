import { answerAsk, ApiError, dismissAsk, messageOf } from "../api.ts";
import { checkAnswer, deadlineText, headingParts, initialDraft, isRecommended, NOTE_LIMIT, OPTION_KEYS, optionKeyIndex, OTHER_LIMIT, outcomeOf, routeHint, sentText, statusText, type Ask, type AskDraft, type AskQuestion, type Verdict } from "../askmodel.ts";
import { personaBust } from "../bust.ts";
import { announce, bdi, chip, h, keepFocus, partNode, type Child } from "../dom.ts";
import { clockTime, visible } from "../format.ts";
import { firstLine } from "../goalmodel.ts";
import { onceKey } from "../idempotency.ts";
import { markdownBody } from "../markdown.ts";
import { hireFor } from "../hiremodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { hireOne } from "./hirecommon.ts";
import { heldBy, heldTextOf, holdsLine } from "./holdsup.ts";

export type HeadingLevel = 1 | 2 | 3 | 4;

export type AskDialogOptions = {
  level: HeadingLevel;
  sent?: (ask: Ask) => void;
  escape?: () => void;
  rail?: boolean;
};

export type AskDialog = {
  element: HTMLElement;
  heading: HTMLElement;
  ask: () => Ask;
  update: (ask: Ask) => void;
  stop: () => void;
};

type Choice = "answer" | Verdict | "dismiss";
type ItemField = { node: HTMLElement; inputs: { input: HTMLInputElement; label: string }[]; other: HTMLInputElement; otherText: HTMLInputElement; single: boolean; first: () => HTMLElement; sync: () => void };

let made = 0;

function typingIn(target: EventTarget | null): boolean {
  const node = target as { tagName?: string; tag?: string; getAttribute?: (name: string) => string | null; isContentEditable?: boolean } | null;
  if (node === null) return false;
  const tag = (node.tagName ?? node.tag ?? "").toUpperCase();
  return tag === "TEXTAREA" || node.isContentEditable === true || (tag === "INPUT" && !["radio", "checkbox"].includes(node.getAttribute?.("type") ?? "text"));
}

const headingTag = (level: HeadingLevel) => (["h1", "h2", "h3", "h4"] as const)[level - 1];
const subTag = (level: HeadingLevel) => (["h2", "h3", "h4", "h5"] as const)[level - 1];

function contextOf(store: Store, ask: Ask): Child[] {
  const link = (href: string, text: string) => h("a", { href }, bdi(text));
  const task = store.taskById(ask.taskId);
  const taskLink = task === undefined ? (ask.taskId === "" ? null : h("a", { href: hrefOf.task(ask.taskId) }, "the task")) : link(hrefOf.task(task.id), task.title);
  switch (ask.askedIn) {
    case "conversation":
      return ["in ", h("a", { href: hrefOf.persona(ask.personaId) }, "your conversation")];
    case "task":
      return taskLink === null ? ["on a task"] : ["working on ", taskLink];
    case "research":
      return taskLink === null ? ["researching"] : ["researching ", taskLink];
    case "review":
      return taskLink === null ? ["in a review"] : ["reviewing ", taskLink];
    case "planning": {
      const goal = store.goalById(ask.goalId);
      return ask.goalId === "" ? ["planning"] : ["planning ", goal === undefined ? h("a", { href: hrefOf.goal(ask.goalId) }, "a goal") : link(hrefOf.goal(goal.id), firstLine(goal.brief))];
    }
    case "room": {
      const room = store.roomById(ask.roomId);
      return ask.roomId === "" ? ["in a war room"] : ["in the war room ", room === undefined ? h("a", { href: hrefOf.room(ask.roomId) }, "on the Bikeshed") : link(hrefOf.room(room.id), room.topic)];
    }
  }
}

function factsOf(store: Store, ask: Ask) {
  return {
    onFloor: store.personaOf(ask.personaId) !== undefined,
    taskState: store.taskById(ask.taskId)?.state ?? "",
    roomState: store.roomById(ask.roomId)?.state ?? "",
  };
}

const holdsOf = (store: Store, ask: Ask): string => (ask.state === "open" && ask.blocking && ask.colleague === null ? heldTextOf(store, heldBy(store, ask.personaId, ask.taskId)) : "");

function signatureOf(store: Store, ask: Ask, now: number): string {
  const task = store.taskById(ask.taskId);
  const goal = store.goalById(ask.goalId);
  const room = store.roomById(ask.roomId);
  const colleague = ask.colleague === null ? null : [store.nameOf(ask.colleague.handedTo), hireFor(ask.colleague.role, store.hirable, store.roster.length)?.id, store.can("persona.hire")];
  return JSON.stringify([ask, store.nameOf(ask.personaId), factsOf(store, ask), task?.title, goal?.brief, room?.topic, deadlineText(ask, now), clockTime(ask.askedAt, now), colleague, holdsOf(store, ask)]);
}

function itemField(question: AskQuestion, group: string, legendId: string): ItemField {
  const kind = question.multi ? "checkbox" : "radio";
  const previews = question.options.some((option) => option.preview !== "");
  const inputs = question.options.map((option, i) => {
    const id = `${group}-${i}`;
    const keyed = i < OPTION_KEYS;
    const input = h("input", { type: kind, name: group, id, value: option.label, ...(option.description === "" ? {} : { "aria-describedby": `${id}-d` }), ...(keyed ? { "aria-keyshortcuts": String(i + 1) } : {}) });
    const recommended = isRecommended(question, option.label);
    const row = h(
      "div",
      { class: "ask-option", "data-recommended": recommended ? "true" : undefined },
      input,
      keyed ? h("span", { class: "ask-key", "aria-hidden": "true" }, String(i + 1)) : null,
      h("label", { for: id }, bdi(visible(option.label)), recommended ? h("span", { class: "ask-recommended" }, " Recommended") : null),
      option.description === "" ? null : h("p", { class: "hint", id: `${id}-d` }, bdi(visible(option.description))),
    );
    return { input, label: option.label, row, preview: option.preview };
  });
  const otherId = `${group}-other`;
  const other = h("input", { type: kind, name: group, id: otherId, value: "" });
  const named = visible(question.header || question.question);
  const otherText = h("input", { type: "text", class: "ask-other-text", id: `${otherId}-text`, "aria-label": `Your own answer to ${named}`, autocomplete: "off", maxlength: OTHER_LIMIT });
  const pane = h("pre", { class: "ask-preview-text" });
  const preview = previews ? h("div", { class: "ask-preview", role: "region", tabindex: 0, "aria-label": "Preview" }, pane) : null;

  function showPreview(index: number) {
    if (preview === null) return;
    const shown = inputs[index] ?? inputs.find(({ preview: text }) => text !== "") ?? inputs[0];
    preview.setAttribute("aria-label", `Preview of ${visible(shown.label)}`);
    pane.textContent = shown.preview === "" ? `${visible(shown.label)} has no preview.` : visible(shown.preview);
    pane.dataset.empty = String(shown.preview === "");
  }

  const pickedIndex = () => inputs.findIndex(({ input }) => input.checked);
  inputs.forEach(({ input }, i) => {
    input.addEventListener("focus", () => showPreview(i));
    input.addEventListener("change", () => showPreview(i));
  });
  for (const node of [other, otherText]) node.addEventListener("focus", () => showPreview(pickedIndex()));
  const node = h(
    "fieldset",
    { class: "ask-item", "data-preview": previews ? "true" : undefined },
    h("legend", { id: legendId }, question.header === "" ? null : h("strong", {}, bdi(visible(question.header)), ": "), bdi(visible(question.question))),
    h(
      "div",
      { class: "ask-choices" },
      h("div", { class: "ask-options" }, ...inputs.map(({ row }) => row), h("div", { class: "ask-option ask-other" }, other, h("label", { for: otherId }, "Other"), otherText)),
      preview,
    ),
  );
  showPreview(pickedIndex());
  return {
    node,
    inputs: inputs.map(({ input, label }) => ({ input, label })),
    other,
    otherText,
    single: !question.multi,
    first: () => inputs.find(({ input }) => input.checked)?.input ?? inputs[0].input,
    sync: () => showPreview(pickedIndex()),
  };
}

export function createAskDialog(store: Store, initial: Ask, options: AskDialogOptions): AskDialog {
  let ask = initial;
  const me = {};
  const key = `ask-${++made}`;
  const attempt = onceKey();
  const heading = h(headingTag(options.level), { id: `${key}-h`, class: "ask-heading", tabindex: "-1" });
  const element = h("section", { class: "ask", "aria-labelledby": heading.id, "data-ask": ask.id });
  let fields: ItemField[] = [];
  let note: HTMLTextAreaElement | null = null;
  let problem: HTMLElement | null = null;
  let buttons: HTMLButtonElement[] = [];
  let ownEnter = new Set<unknown>();
  let shown = "";
  let busy = false;

  const name = () => store.nameOf(ask.personaId);
  const nameOf = (id: string) => store.nameOf(id);
  let hiring = false;

  function readDraft(): AskDraft {
    return {
      items: fields.map((field) => ({ picked: field.inputs.filter(({ input }) => input.checked).map(({ label }) => label), other: field.other.checked, otherText: field.otherText.value })),
      note: note?.value ?? "",
    };
  }

  function writeDraft(draft: AskDraft) {
    fields.forEach((field, i) => {
      const item = draft.items[i] ?? initialDraft(ask).items[i];
      if (item === undefined) return;
      for (const { input, label } of field.inputs) input.checked = item.picked.includes(label) && !(item.other && field.single);
      field.other.checked = item.other;
      if (field.otherText.value !== item.otherText) field.otherText.value = item.otherText;
      field.sync();
    });
    if (note !== null && note.value !== draft.note) note.value = draft.note;
  }

  const save = () => store.askDrafts.set(ask.id, readDraft(), me);

  function choose(field: ItemField, index: number) {
    const picked = field.inputs[index].input;
    if (field.single) {
      for (const { input } of field.inputs) input.checked = input === picked;
      field.other.checked = false;
    } else picked.checked = !picked.checked;
    field.sync();
    save();
    picked.focus();
  }

  function say(text: string, at: HTMLElement | null = null) {
    if (problem === null) return;
    problem.textContent = text;
    problem.hidden = text === "";
    for (const node of [note, ...fields.map(({ node: item }) => item)]) {
      if (node === null) continue;
      const marked = node === at && text !== "";
      if (marked) node.setAttribute("aria-describedby", problem.id);
      else node.removeAttribute("aria-describedby");
      if (marked && node === note) node.setAttribute("aria-invalid", "true");
      else node.removeAttribute("aria-invalid");
    }
  }

  function settled(choice: Choice, draft: AskDraft, verdict: Verdict | ""): Ask {
    if (choice === "dismiss") return { ...ask, state: "dismissed", answer: null };
    const checked = checkAnswer(ask, draft, verdict === "" ? null : verdict);
    const answers = "payload" in checked && "answers" in checked.payload ? checked.payload.answers : [];
    return { ...ask, state: "answered", answer: { answers, verdict, note: draft.note.trim(), at: new Date().toISOString(), by: "" } };
  }

  async function send(choice: Choice) {
    if (busy || ask.state !== "open") return;
    const draft = readDraft();
    const verdict: Verdict | "" = choice === "approve" || choice === "send_back" ? choice : "";
    let run: (key: string) => Promise<Ask | null>;
    let content: string;
    if (choice === "dismiss") {
      content = JSON.stringify({ dismiss: ask.id, note: draft.note.trim() });
      run = (k) => dismissAsk(ask.id, draft.note, k);
    } else {
      const checked = checkAnswer(ask, draft, verdict === "" ? null : verdict);
      if ("problem" in checked) {
        say(checked.problem, checked.item >= 0 ? (fields[checked.item]?.node ?? null) : note);
        (checked.item >= 0 ? fields[checked.item]?.first() : note)?.focus();
        return;
      }
      content = JSON.stringify(checked.payload);
      run = (k) => answerAsk(checked.payload, k);
    }
    busy = true;
    for (const button of buttons) button.disabled = true;
    say("");
    try {
      const result = await run(attempt.for(content));
      attempt.done();
      const next = result ?? settled(choice, draft, verdict);
      announce(sentText(ask, name(), choice === "dismiss" ? "dismiss" : verdict === "" ? "answer" : verdict));
      busy = false;
      ask = next;
      render();
      store.askSettled(next);
      options.sent?.(next);
    } catch (error) {
      busy = false;
      say(visible(messageOf(error)));
      for (const button of buttons) button.disabled = false;
      if (error instanceof ApiError && (error.status === 409 || error.status === 404)) store.askEvent({ type: "ask.refresh", data: { ask_id: ask.id } });
    }
  }

  function header(): HTMLElement {
    const now = store.now();
    const task = store.taskById(ask.taskId);
    heading.replaceChildren(...headingParts(ask, name(), task?.title ?? "").map(partNode));
    return h(
      "header",
      { class: "ask-head" },
      personaBust(store.bustOf(ask.personaId), "sm", ask.state === "open" ? "waiting" : "idle"),
      h("div", { class: "ask-title" }, heading, options.rail ? null : h("p", { class: "ask-meta" }, h("time", { datetime: ask.askedAt }, clockTime(ask.askedAt, now)), ", ", ...contextOf(store, ask))),
    );
  }

  function factsRail(): HTMLElement {
    const now = store.now();
    const deadline = ask.state === "open" ? deadlineText(ask, now) : "";
    const fact = (label: string, ...value: Child[]) => h("div", {}, h("dt", {}, label), h("dd", {}, ...value));
    return h(
      "aside",
      { class: "record-side", "aria-label": ask.body.kind === "plan" ? "About this plan" : "About this question" },
      h(
        "dl",
        { class: "record-facts" },
        fact("From", h("a", { href: hrefOf.persona(ask.personaId) }, bdi(name()))),
        fact("Asked", h("time", { datetime: ask.askedAt }, clockTime(ask.askedAt, now))),
        fact("Where", h("span", {}, ...contextOf(store, ask))),
        ask.state === "open" ? fact("Status", chip(statusText(ask, nameOf), ask.blocking || ask.colleague?.waits === "hire" ? "signal" : "live")) : null,
        deadline === "" ? null : fact("Deadline", deadline),
      ),
    );
  }

  function closedBody(): Child[] {
    return [h("p", { class: "ask-outcome" }, bdi(outcomeOf(ask, name(), nameOf)))];
  }

  function hireRow(): HTMLElement | null {
    if (ask.colleague === null || ask.colleague.handedTo !== "" || ask.colleague.waits === "") return null;
    const entry = hireFor(ask.colleague.role, store.hirable, store.roster.length);
    if (entry === null && ask.colleague.waits === "free") return null;
    if (entry === null) return h("p", { class: "hint" }, "Nobody of this role is left to hire. ", h("a", { href: hrefOf.team }, "Add a persona on the Team page"), ".");
    const button = h("button", { type: "button", class: "ask-hire", "aria-disabled": hiring ? "true" : undefined }, hiring ? "Hiring…" : entry.label);
    button.disabled = !store.can("persona.hire");
    button.addEventListener("click", async () => {
      if (hiring) return;
      hiring = true;
      button.textContent = "Hiring…";
      button.setAttribute("aria-disabled", "true");
      const failure = await hireOne(store, entry);
      hiring = false;
      button.textContent = entry.label;
      button.removeAttribute("aria-disabled");
      say(failure === "" ? "" : visible(`${entry.name} was not hired. ${failure}`), null);
    });
    return h("div", { class: "actions" }, button);
  }

  function openBody(): Child[] {
    const now = store.now();
    const deadline = deadlineText(ask, now);
    const hint = routeHint(ask, name(), factsOf(store, ask), nameOf);
    const noteId = `${key}-note`;
    note = h("textarea", { id: noteId, class: "ask-note", rows: 2, maxlength: NOTE_LIMIT, autocomplete: "off" });
    problem = h("p", { class: "field-error", id: `${key}-problem`, role: "alert", hidden: true });
    const body: Child[] = [
      options.rail ? null : h("p", { class: "ask-status" }, chip(statusText(ask, nameOf), ask.blocking || ask.colleague?.waits === "hire" ? "signal" : "live"), deadline === "" ? null : h("span", { class: "row-meta" }, deadline)),
      holdsOf(store, ask) === "" ? null : holdsLine(store, heldBy(store, ask.personaId, ask.taskId)),
      ask.why.trim() === "" ? null : h("p", { class: "ask-why" }, h("strong", {}, "Why: "), bdi(visible(ask.why))),
      hint === "" ? null : h("p", { class: "hint ask-route" }, bdi(hint)),
      hireRow(),
    ];
    if (ask.body.kind === "question") {
      fields = ask.body.questions.map((question, i) => itemField(question, `${key}-q${i}`, `${key}-q${i}-l`));
      const sendButton = h("button", { type: "button", class: "primary" }, ask.body.questions.length === 1 ? "Send answer" : "Send answers");
      const dismiss = h("button", { type: "button", class: "quiet-danger" }, "Dismiss");
      sendButton.addEventListener("click", () => void send("answer"));
      dismiss.addEventListener("click", () => void send("dismiss"));
      buttons = [sendButton, dismiss];
      body.push(
        ...fields.map(({ node }) => node),
        h("label", { class: "field-label", for: noteId }, `Note for ${name()} (optional)`),
        note,
        problem,
        h("div", { class: "actions" }, sendButton, dismiss),
      );
    } else {
      fields = [];
      const approve = h("button", { type: "button", class: "primary" }, "Approve plan");
      const back = h("button", { type: "button" }, "Send back");
      const dismiss = h("button", { type: "button", class: "quiet-danger" }, "Dismiss");
      approve.addEventListener("click", () => void send("approve"));
      back.addEventListener("click", () => void send("send_back"));
      dismiss.addEventListener("click", () => void send("dismiss"));
      buttons = [approve, back, dismiss];
      body.push(
        h(subTag(options.level), { class: "ask-plan-title" }, bdi(visible(ask.body.title))),
        h("div", { class: "ask-plan", role: "region", tabindex: 0, "aria-label": `The plan from ${name()}` }, markdownBody(ask.body.plan, "plan md")),
        h("label", { class: "field-label", for: noteId }, `Note for ${name()} (needed to send back)`),
        note,
        problem,
        h("div", { class: "actions" }, approve, back, dismiss),
      );
    }
    return body;
  }

  function render() {
    const now = store.now();
    const signature = signatureOf(store, ask, now);
    if (signature === shown) return;
    const wasOpen = shown !== "" && element.dataset.state === "open";
    shown = signature;
    keepFocus(element, () => {
      element.dataset.kind = ask.body.kind;
      element.dataset.state = ask.state;
      element.dataset.blocking = String(ask.blocking);
      if (options.rail) element.dataset.layout = "page";
      const head = header();
      const place = (children: (Child | false | null | undefined)[]): (Node | string)[] => {
        const kept = children.filter((child): child is Node | string => child !== null && child !== undefined && child !== false);
        return options.rail ? [head, h("div", { class: "record ask-record" }, h("div", { class: "record-main" }, ...kept), factsRail())] : [head, ...kept];
      };
      if (ask.state !== "open") {
        fields = [];
        note = null;
        problem = null;
        buttons = [];
        element.replaceChildren(...place(closedBody()));
        return;
      }
      const draft = wasOpen ? readDraft() : store.askDrafts.get(ask);
      element.replaceChildren(...place(openBody()));
      writeDraft(draft);
    });
    ownEnter = new Set<unknown>([note, ...buttons, ...element.querySelectorAll("a[href]")]);
  }

  element.addEventListener("change", () => {
    if (ask.state === "open") save();
  });
  element.addEventListener("input", (event) => {
    if (ask.state !== "open") return;
    const target = event.target;
    const field = fields.find(({ otherText }) => otherText === target);
    if (field !== undefined && field.otherText.value.trim() !== "" && !field.other.checked) {
      field.other.checked = true;
      if (field.single) for (const { input } of field.inputs) input.checked = false;
    }
    save();
  });
  element.addEventListener("keydown", (event) => {
    const keyEvent = event as KeyboardEvent;
    if (keyEvent.isComposing) return;
    if (keyEvent.key === "Escape" && options.escape !== undefined) {
      event.preventDefault();
      options.escape();
      return;
    }
    if (ask.state !== "open" || ask.body.kind !== "question" || keyEvent.altKey) return;
    if (!keyEvent.metaKey && !keyEvent.ctrlKey && !keyEvent.shiftKey && !typingIn(event.target)) {
      const index = optionKeyIndex(keyEvent.key, Math.max(...fields.map(({ inputs }) => inputs.length)));
      const field = fields.find(({ node }) => node.contains(event.target as Node)) ?? fields[0];
      if (index !== null && field?.inputs[index] !== undefined && !busy) {
        event.preventDefault();
        choose(field, index);
        return;
      }
    }
    if (keyEvent.key !== "Enter" || keyEvent.shiftKey) return;
    const strong = keyEvent.metaKey || keyEvent.ctrlKey;
    if (!strong && (ownEnter.has(event.target) || readDraft().items.some((item) => item.other))) return;
    event.preventDefault();
    void send("answer");
  });
  const unsubscribe = store.askDrafts.subscribe((askId, source) => {
    if (askId !== ask.id || source === me || ask.state !== "open" || busy) return;
    writeDraft(store.askDrafts.get(ask));
  });

  render();

  return {
    element,
    heading,
    ask: () => ask,
    update(next) {
      ask = next;
      render();
    },
    stop: unsubscribe,
  };
}
