import { inputMessage, sendLineComments, type CommentsSent, type Task } from "../api.ts";
import { announce, h } from "../dom.ts";
import { anchorKey, commentCount, destinationWords, draftAt, lineName, maxCommentLength, readDrafts, withDraft, withoutDraft, withoutSent, writeDrafts, type DraftComment, type LineAnchor } from "../linecommentsmodel.ts";
import { draftStorage, type StorageLike } from "../prefs.ts";
import { sentence } from "../goalmodel.ts";
import type { DiffComments, DiffLineNode } from "./diffpanel.ts";
import { formDialog } from "./formdialog.ts";
import { pixelIcon, toast } from "./ui.ts";

type Editor = { anchor: LineAnchor; text: string };
type Box = { element: HTMLElement; shows: string };

export type LineCommentsOptions = {
  taskId: string;
  touch: boolean;
  builderName: (task: Task) => string;
  links: { task: (id: string) => string; goal: (id: string) => string };
  storage?: StorageLike;
};

export type LineComments = { show: (task: Task) => DiffComments };

export function createLineComments({ taskId, touch, builderName, links, storage = draftStorage() }: LineCommentsOptions): LineComments {
  const drafts = readDrafts(storage, taskId);
  const editors = new Map<string, Editor>();
  const boxes = new WeakMap<HTMLElement, Map<string, Box>>();
  const anchorsOf = new WeakMap<HTMLElement, LineAnchor[]>();
  const wired = new WeakSet<HTMLElement>();
  let task: Task | null = null;
  let commit = "";
  let body: HTMLElement | null = null;
  let lines: DiffLineNode[] = [];
  let tabStop = "";
  let sending = false;
  let refusal = "";
  let boxCount = 0;

  const route = () => task?.comments_to ?? "";
  const current = () => drafts[commit] ?? [];
  const save = (next: DraftComment[]) => {
    drafts[commit] = next;
    if (next.length === 0) delete drafts[commit];
    refusal = "";
    writeDrafts(storage, taskId, drafts);
  };
  const lineOfKey = (key: string) => lines.find(({ anchors }) => anchors.some((anchor) => anchorKey(anchor) === key))?.node;

  function focusLine(key: string) {
    (lineOfKey(key) ?? lines[0]?.node)?.focus({ preventScroll: true });
  }

  function open(anchor: LineAnchor) {
    const key = anchorKey(anchor);
    if (!editors.has(key)) editors.set(key, { anchor, text: draftAt(current(), key)?.text ?? "" });
    sync();
    const node = lineOfKey(key);
    const box = node === undefined ? undefined : boxes.get(node)?.get(key)?.element;
    box?.querySelector("textarea")?.focus({ preventScroll: true });
    box?.scrollIntoView({ block: "nearest" });
  }

  function close(key: string) {
    editors.delete(key);
    sync();
    focusLine(key);
  }

  function add(key: string, field: HTMLTextAreaElement) {
    const editor = editors.get(key);
    if (editor === undefined) return;
    const text = editor.text.trim();
    if (text === "") {
      field.setAttribute("aria-invalid", "true");
      field.focus();
      return;
    }
    save(withDraft(current(), { ...editor.anchor, text }));
    announce("Comment added.");
    close(key);
  }

  function remove(key: string) {
    save(withoutDraft(current(), key));
    announce("Comment removed.");
    sync();
    focusLine(key);
  }

  function editorBox(key: string, editor: Editor): HTMLElement {
    const id = `line-comment-${++boxCount}`;
    const name = `Comment on ${lineName(editor.anchor)}`;
    const field = h("textarea", { id, rows: 3, maxlength: maxCommentLength, "aria-label": name });
    field.value = editor.text;
    field.addEventListener("input", () => {
      editor.text = field.value;
      field.removeAttribute("aria-invalid");
    });
    field.addEventListener("keydown", (event) => {
      if (event.isComposing) return;
      const sends = event.key === "Enter" && (event.metaKey || event.ctrlKey);
      if (!sends && event.key !== "Escape") return;
      event.preventDefault();
      event.stopPropagation();
      if (sends) add(key, field);
      else close(key);
    });
    const verb = draftAt(current(), key) === undefined ? "Add comment" : "Save comment";
    return h(
      "div",
      { class: "lc-box lc-editor" },
      field,
      h("div", { class: "lc-actions" }, h("button", { type: "button", id: `${id}-add`, class: "primary", onclick: () => add(key, field) }, verb), h("button", { type: "button", id: `${id}-cancel`, class: "quiet", onclick: () => close(key) }, "Cancel")),
    );
  }

  function savedBox(draft: DraftComment): HTMLElement {
    const id = `line-comment-${++boxCount}`;
    const key = anchorKey(draft);
    const where = `comment on ${draft.path} ${lineName(draft)}`;
    return h(
      "div",
      { class: "lc-box lc-saved", role: "group", "aria-label": `Your ${where}` },
      h("p", { class: "lc-text" }, draft.text),
      h(
        "div",
        { class: "lc-actions" },
        h("button", { type: "button", id: `${id}-edit`, class: "quiet", "aria-label": `Edit ${where}`, onclick: () => open(draft) }, "Edit"),
        h("button", { type: "button", id: `${id}-remove`, class: "quiet lc-remove", "aria-label": `Remove ${where}`, onclick: () => remove(key) }, "Remove"),
      ),
    );
  }

  function placeBoxes({ node, anchors }: DiffLineNode) {
    const had = boxes.get(node);
    const next = new Map<string, Box>();
    for (const anchor of anchors) {
      const key = anchorKey(anchor);
      const editor = editors.get(key);
      const draft = draftAt(current(), key);
      if (editor === undefined && draft === undefined) continue;
      const shows = editor === undefined ? `saved:${draft!.text}` : "editor";
      const kept = had?.get(key);
      next.set(key, kept?.shows === shows ? kept : { element: editor === undefined ? savedBox(draft!) : editorBox(key, editor), shows });
    }
    if (had === undefined && next.size === 0) return;
    const wanted = new Set([...next.values()].map((box) => box.element));
    for (const box of had?.values() ?? []) if (!wanted.has(box.element)) box.element.remove();
    let after = node;
    for (const element of wanted) {
      if (after.nextElementSibling !== element) after.parentElement!.insertBefore(element, after.nextElementSibling);
      after = element;
    }
    boxes.set(node, next);
  }

  function setTabStop(node: HTMLElement) {
    const anchor = anchorsOf.get(node)?.[0];
    if (anchor === undefined) return;
    const before = lineOfKey(tabStop);
    if (before !== node) before?.setAttribute("tabindex", "-1");
    tabStop = anchorKey(anchor);
    node.setAttribute("tabindex", "0");
  }

  function wire(node: HTMLElement) {
    if (wired.has(node)) return;
    wired.add(node);
    node.addEventListener("focus", () => route() !== "" && setTabStop(node));
    node.addEventListener("keydown", (event) => {
      if (route() === "" || event.target !== node || event.metaKey || event.ctrlKey || event.altKey) return;
      const at = lines.findIndex((line) => line.node === node);
      const to = event.key === "ArrowDown" ? at + 1 : event.key === "ArrowUp" ? at - 1 : event.key === "Home" ? 0 : event.key === "End" ? lines.length - 1 : null;
      if (to !== null) {
        event.preventDefault();
        lines[to]?.node.focus();
      } else if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        open(anchorsOf.get(node)![0]!);
      }
    });
    if (!touch) return;
    node.addEventListener("click", () => {
      if (route() === "" || window.getSelection?.()?.isCollapsed === false) return;
      const anchor = anchorsOf.get(node)![0]!;
      if (editors.get(anchorKey(anchor))?.text === "") close(anchorKey(anchor));
      else open(anchor);
    });
  }

  function addButton(node: HTMLElement): HTMLElement {
    const button = h("span", { class: "lc-add", role: "button", "aria-hidden": "true" }, pixelIcon("plus"));
    button.addEventListener("mousedown", (event) => event.preventDefault());
    button.addEventListener("click", () => open(anchorsOf.get(node)![0]!));
    return button;
  }

  function mark({ node, anchors }: DiffLineNode) {
    anchorsOf.set(node, anchors);
    const marked = node.getAttribute("data-comment-line") !== null;
    if (route() === "") {
      if (!marked) return;
      for (const name of ["data-comment-line", "role", "tabindex", "aria-label"]) node.removeAttribute(name);
      if (!touch) node.firstElementChild?.remove();
      return;
    }
    if (!marked) {
      wire(node);
      node.setAttribute("data-comment-line", touch ? "tap" : "keys");
      node.setAttribute("role", "button");
      node.setAttribute("aria-label", `Comment on ${lineName(anchors[0]!)}: ${anchors[0]!.quote}`);
      if (!touch) node.prepend(addButton(node));
    }
    node.setAttribute("tabindex", anchorKey(anchors[0]!) === tabStop ? "0" : "-1");
  }

  const count = h("p", { class: "lc-count" });
  const problem = h("p", { class: "field-error", role: "alert" });
  const send = h("button", { type: "button", id: "line-comments-send", class: "primary", onclick: () => void sendAll() }, "Send comments");
  const discard = h("button", { type: "button", id: "line-comments-discard", class: "quiet", onclick: () => discardAsked(current().length, discard, () => save([])) }, "Discard");
  const bar = h("div", { class: "lc-bar", role: "region", "aria-label": "Your comments" }, problem, h("div", { class: "lc-bar-row" }, count, h("div", { class: "lc-actions" }, discard, send)));
  const olderCount = h("p", { class: "lc-count" });
  const dropOlder = h("button", {
    type: "button",
    id: "line-comments-discard-older",
    class: "quiet",
    "aria-label": "Discard comments on an older commit",
    onclick: () =>
      discardAsked(olderDrafts(), dropOlder, () => {
        for (const other of Object.keys(drafts)) if (other !== commit) delete drafts[other];
        writeDrafts(storage, taskId, drafts);
      }),
  }, "Discard");
  const older = h("div", { class: "lc-older" }, olderCount, dropOlder);

  const olderDrafts = () => Object.entries(drafts).reduce((sum, [other, list]) => (other === commit ? sum : sum + list.length), 0);

  function discardAsked(many: number, opener: HTMLElement, drop: () => void) {
    const done = () => {
      drop();
      announce("Comments discarded.");
      sync();
      focusLine(tabStop);
    };
    if (many < 2) return done();
    let dropped = false;
    const yes = h("button", { type: "button", id: "line-comments-drop", class: "danger", onclick: () => {
      dropped = true;
      form.close();
    } }, "Discard comments");
    const no = h("button", { type: "button", id: "line-comments-keep", onclick: () => form.close() }, "Keep comments");
    const form = formDialog("line-comments-ask", `Discard ${commentCount(many)}?`, false, h("div", { class: "actions" }, yes, no));
    form.dialog.addEventListener("close", () => {
      form.dialog.remove();
      if (dropped) window.setTimeout(done, 0);
    });
    document.body.append(form.dialog);
    form.open(opener, () => no.focus());
  }

  function paintBar() {
    const list = current();
    const to = route();
    bar.hidden = list.length === 0;
    count.textContent = to === "" ? commentCount(list.length) : `${commentCount(list.length)} ${destinationWords(to, builderName(task!))}`;
    problem.textContent = refusal === "" ? "" : `${sentence(refusal).replace(/\.$/, "")}.`;
    problem.hidden = refusal === "";
    send.hidden = to === "";
    send.textContent = list.length === 1 ? "Send comment" : "Send comments";
    send.disabled = sending;
    const stale = olderDrafts();
    older.hidden = stale === 0;
    olderCount.textContent = `${commentCount(stale)} on an older commit`;
  }

  function sentToast(result: CommentsSent, builder: string) {
    if (result.outcome === "task") return void toast(`Sent back to ${builder || "the builder"}`);
    const [text, label, href] = result.outcome === "goal" ? ["Added a task to the goal", "Open the new task", links.task(result.task_id)] : ["Started a goal on the pull request", "Open the goal", links.goal(result.goal_id)];
    toast(text!, { action: { label: label!, run: () => void (window.location.hash = href!) } });
  }

  async function sendAll() {
    const list = current();
    const from = commit;
    const builder = builderName(task!);
    sending = true;
    refusal = "";
    paintBar();
    try {
      const result = await sendLineComments(taskId, from, list);
      drafts[from] = withoutSent(drafts[from] ?? [], list);
      if (drafts[from]!.length === 0) delete drafts[from];
      writeDrafts(storage, taskId, drafts);
      sentToast(result, builder);
    } catch (error) {
      refusal = inputMessage(error);
    }
    sending = false;
    sync();
  }

  function sync() {
    for (const line of lines) {
      mark(line);
      placeBoxes(line);
    }
    if (body?.localName === "pre") body.setAttribute("tabindex", route() === "" ? "0" : "-1");
    if (route() !== "" && lineOfKey(tabStop) === undefined && lines[0] !== undefined) setTabStop(lines[0].node);
    paintBar();
  }

  function moveTo(next: string) {
    for (const { anchor, text } of editors.values()) if (text.trim() !== "") save(withDraft(current(), { ...anchor, text: text.trim() }));
    editors.clear();
    refusal = "";
    commit = next;
  }

  const frame = h("section", { class: "panel lc-panel" });
  const comments: DiffComments = {
    frame,
    attach: (nextBody, nextLines, nextCommit) => {
      if (nextCommit !== commit) moveTo(nextCommit);
      body = nextBody;
      lines = nextLines;
      sync();
      return [older, bar];
    },
  };

  return {
    show: (shown) => {
      task = shown;
      return comments;
    },
  };
}
