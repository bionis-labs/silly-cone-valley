import { fetchGlobalSkills, fetchSkill, fetchSkills, isSessionEnded, messageOf, previewSkill, removeSkill } from "../api.ts";
import { announce, bdi, chip, h, keepFocus } from "../dom.ts";
import { alertBox, emptyState, pageHead, sectionHead, skeleton, titleWithCount, toast } from "./ui.ts";
import { shortHash, visible } from "../format.ts";
import {
  bulkResultText,
  defaultNote,
  enabledNames,
  fileCountText,
  globalIntro,
  globalSkillState,
  libraryIntro,
  noCapabilityNote,
  notRefreshedText,
  originText,
  requestOf,
  sizeText,
  skillProblem,
  sourceOptions,
  type GlobalSkill,
  type SkillDetail,
  type SkillInfo,
  type SkillsSnapshot,
  type SourceKind,
} from "../skillsmodel.ts";
import type { Store } from "../store.ts";
import { formDialog } from "./formdialog.ts";
import { createBulk, createBulkControl } from "./skillbulk.ts";
import { createCatalogue } from "./skillcatalogue.ts";
import { createReviewFlow, createReviewPanel, fileBlocks } from "./skillreview.ts";

function sourceFacts(skill: SkillInfo): HTMLElement {
  return h(
    "p",
    { class: "row-meta" },
    `${sizeText(skill.size)} · ${fileCountText(skill.files.length)} · fingerprint `,
    h("code", { class: "mono", title: skill.hash }, shortHash(skill.hash)),
  );
}

const installHint = "You see everything the skill holds before anything is written. A skill from an address, a folder or a repository is text someone else wrote.";

export function mountSkills(host: HTMLElement, store: Store): () => void {
  let snapshot: SkillsSnapshot | null = null;
  let globals: GlobalSkill[] | null = null;
  let globalsProblem = "";
  let closed = false;
  let latest = 0;
  let opened = new Map<string, SkillDetail | "loading" | "failed">();
  let confirming = "";
  let removing = false;
  let kind: SourceKind = "folder";
  let reviewing = false;
  let copying = "";
  const copyProblems = new Map<string, string>();

  const problem = h("p", { class: "field-error", id: "skills-problem", role: "alert", hidden: true });
  const retry = h("button", { type: "button", id: "skills-retry" }, "Try again");
  const loadFailed = alertBox("danger", "The skills could not be read", "", retry);
  loadFailed.setAttribute("id", "skills-load-problem");
  loadFailed.setAttribute("role", "alert");
  loadFailed.hidden = true;
  const loadFailedBody = loadFailed.children[2] as HTMLElement;
  const stale = alertBox("warning", "Some skills may be incomplete", "");
  stale.setAttribute("id", "skills-stale");
  stale.hidden = true;
  const loading = skeleton(3, "Loading the skills");
  const library = sectionHead("Library", { id: "skills-library-title" });
  library.head.hidden = true;
  const list = h("ul", { class: "rows skills-list", "aria-label": "Skills in the library", "data-arrivals": "skills" });
  const emptyInstall = h("button", { type: "button", class: "primary", id: "skills-install-empty", "aria-haspopup": "dialog", "aria-controls": "skill-dialog" }, "Install a skill");
  const empty = emptyState({ icon: "skills", title: "The library is empty", body: "Install a skill to give a persona a new habit.", action: emptyInstall });
  empty.hidden = true;

  const computer = sectionHead("Copy from this computer", { id: "skills-computer-title" });
  const computerProblem = h("p", { class: "field-error", id: "skills-computer-problem", role: "alert", hidden: true });
  const computerList = h("ul", { class: "rows skills-list", "aria-label": "Skills on this computer" });
  const computerBox = h("div", { class: "skills-computer", hidden: true }, h("p", { class: "hint" }, globalIntro), computerProblem, computerList);
  computer.head.hidden = computer.heading.hidden = true;

  const radios = sourceOptions.map((option) =>
    h("input", { type: "radio", name: "skill-source", id: `skill-source-${option.value}`, value: option.value, checked: option.value === kind }),
  ) as HTMLInputElement[];
  const fieldLabel = h("label", { class: "field-label", for: "skill-value" });
  const fieldHint = h("p", { class: "hint", id: "skill-value-hint" });
  const single = h("input", { id: "skill-value", autocomplete: "off", spellcheck: "false", "aria-describedby": "skill-value-hint skill-form-problem" }) as HTMLInputElement;
  const multi = h("textarea", { id: "skill-value-text", rows: 10, spellcheck: "false", "aria-describedby": "skill-value-hint skill-form-problem" }) as HTMLTextAreaElement;
  const githubPath = h("input", { id: "skill-github-path", autocomplete: "off", spellcheck: "false" }) as HTMLInputElement;
  const githubRef = h("input", { id: "skill-github-ref", autocomplete: "off", spellcheck: "false" }) as HTMLInputElement;
  const githubFields = h(
    "div",
    { class: "skill-github", hidden: true },
    h("div", { class: "field" }, h("label", { for: "skill-github-path" }, "Folder in the repository (optional)"), githubPath),
    h("div", { class: "field" }, h("label", { for: "skill-github-ref" }, "Branch, tag or commit (optional)"), githubRef),
  );
  const formProblem = h("p", { class: "field-error", id: "skill-form-problem", role: "alert", hidden: true });
  const reviewButton = h("button", { type: "submit", class: "primary", id: "skill-review" }, "Review the skill");
  const formStatus = h("p", { class: "hint", id: "skill-form-status", role: "status" });
  const jump = h("button", { type: "button", class: "primary", id: "skills-install-jump", "aria-haspopup": "dialog", "aria-controls": "skill-dialog" }, "Install a skill");

  const valueNode = (): HTMLInputElement | HTMLTextAreaElement => (kind === "text" ? multi : single);
  const option = () => sourceOptions.find((candidate) => candidate.value === kind)!;

  const panel = createReviewPanel(store, {
    prefix: "skill",
    onInstalled: (installed) => void installedDone(installed),
    onProblem: (message) => flagField(message, false),
    onCancel: () => valueNode().focus({ preventScroll: true }),
    onChoose: (folder) => {
      githubPath.value = folder;
      void startReview();
    },
    onChange: () => paintForm(),
  });
  const flow = createReviewFlow(store, { id: "skill-flow", onInstalled: (installed) => void installedDone(installed) });
  const startFlow: typeof flow.start = (request, opener, report) => {
    if (flow.dialog.parentElement === null) host.append(flow.dialog);
    return flow.start(request, opener, report);
  };
  const catalogue = createCatalogue(store, startFlow);
  const bulk = createBulk(store, {
    id: "skill-bulk-dialog",
    onDone(result) {
      toast(bulkResultText(result));
      void load(false);
    },
    onChange: () => bulkControl.render(snapshot?.personas ?? []),
  });
  const bulkControl = createBulkControl(store, bulk);

  const form = h(
    "form",
    { class: "rule-form skill-form", id: "skill-install-form", novalidate: true, "aria-labelledby": "skill-dialog-title" },
    h("fieldset", { class: "skill-sources" }, h("legend", {}, "Where is the skill?"), ...sourceOptions.map((candidate, i) => h("div", { class: "switch-row" }, radios[i], h("label", { for: `skill-source-${candidate.value}` }, candidate.label)))),
    h("div", { class: "field" }, fieldLabel, single, multi),
    fieldHint,
    githubFields,
    h("div", { class: "actions" }, reviewButton),
  );

  function paintForm() {
    const chosen = option();
    fieldLabel.textContent = chosen.fieldLabel;
    fieldLabel.setAttribute("for", kind === "text" ? "skill-value-text" : "skill-value");
    fieldHint.textContent = chosen.hint;
    single.hidden = kind === "text";
    multi.hidden = kind !== "text";
    githubFields.hidden = kind !== "github";
    single.setAttribute("type", kind === "address" ? "url" : "text");
    for (const [i, radio] of radios.entries()) radio.checked = sourceOptions[i].value === kind;
    const allowed = store.can("skill.preview");
    reviewButton.disabled = reviewing || panel.busy() || !allowed;
    if (!allowed) formProblem.textContent = noCapabilityNote;
    formProblem.hidden = allowed && formProblem.textContent === "";
  }

  function flagField(message: string, focus = true) {
    formProblem.textContent = message;
    formProblem.hidden = false;
    valueNode().setAttribute("aria-invalid", "true");
    if (focus) valueNode().focus({ preventScroll: true });
  }

  function clearField() {
    formProblem.textContent = "";
    formProblem.hidden = true;
    single.removeAttribute("aria-invalid");
    multi.removeAttribute("aria-invalid");
  }

  function dropReview() {
    panel.hide();
    formStatus.textContent = "";
  }

  async function installedDone(installed: SkillInfo) {
    dropReview();
    valueNode().value = "";
    modal.close();
    toast(`Installed ${installed.id}. It is off for every persona until you switch it on, under Recommended skills on their Profile page.`);
    await load(false);
    host.querySelector<HTMLElement>(`#skill-row-${installed.id}`)?.scrollIntoView?.({ block: "nearest" });
  }

  async function startReview() {
    if (reviewing || panel.busy()) return;
    const request = requestOf(kind, { value: valueNode().value, path: githubPath.value, ref: githubRef.value });
    if (typeof request === "string") {
      flagField(request);
      return;
    }
    reviewing = true;
    clearField();
    dropReview();
    formStatus.textContent = "Reading it.";
    paintForm();
    try {
      const reviewed = await previewSkill(request);
      if (closed) return;
      formStatus.textContent = "";
      panel.show(request, reviewed);
      announce(reviewed.skill === null ? "This repository holds several skills. Pick one to review." : `Review ${reviewed.skill.id} before you install it. Nothing is installed yet.`);
      panel.node.scrollIntoView({ block: "start" });
      panel.focusHeading();
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return;
      formStatus.textContent = "";
      flagField(skillProblem(error, messageOf));
    }
    reviewing = false;
    paintForm();
  }

  function globalRow(skill: GlobalSkill): HTMLElement {
    const failure = copyProblems.get(skill.name);
    const button = h("button", { type: "button", id: `skill-copy-${skill.name}`, "aria-label": `Copy ${skill.name}`, "aria-haspopup": "dialog" }, copying === skill.name ? "Reading it" : "Copy");
    button.disabled = copying !== "" || !store.can("skill.copy_global");
    button.addEventListener("click", () => {
      copyProblems.delete(skill.name);
      void startFlow({ kind: "global", name: skill.name }, button, {
        busy(on) {
          copying = on ? skill.name : "";
          renderGlobals();
        },
        problem(message) {
          copyProblems.set(skill.name, message);
          renderGlobals();
        },
      });
    });
    const state = globalSkillState(skill);
    return h(
      "li",
      { class: "skill-row", id: `skill-global-${skill.name}` },
      h("div", { class: "skill-main" }, h("p", { class: "skill-title" }, h("code", { class: "mono" }, visible(skill.name))), ...(state === "" ? [] : [h("p", { class: "row-meta" }, state)])),
      h("div", { class: "skill-buttons" }, ...(skill.damaged === "" && !skill.in_library ? [button] : [])),
      failure === undefined ? null : h("p", { class: "field-error skill-problem", role: "alert" }, failure),
    );
  }

  function renderGlobals() {
    const found = globals ?? [];
    keepFocus(host, () => computerList.replaceChildren(...found.map(globalRow)));
    computerProblem.textContent = globalsProblem;
    computerProblem.hidden = globalsProblem === "";
    computer.head.hidden = computer.heading.hidden = computerBox.hidden = found.length === 0 && globalsProblem === "";
    computerList.hidden = found.length === 0;
    titleWithCount(computer.heading, "Copy from this computer", found.length);
  }

  async function toggleText(skill: SkillInfo) {
    const current = opened.get(skill.id);
    if (current !== undefined && current !== "failed") {
      opened.delete(skill.id);
      renderList();
      return;
    }
    opened.set(skill.id, "loading");
    renderList();
    try {
      const detail = await fetchSkill(skill.id);
      if (closed) return;
      opened.set(skill.id, detail);
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return;
      opened.set(skill.id, "failed");
    }
    renderList();
  }

  async function remove(skill: SkillInfo) {
    if (removing) return;
    removing = true;
    problem.hidden = true;
    renderList();
    try {
      await removeSkill(skill.id);
      if (closed) return;
      confirming = "";
      opened.delete(skill.id);
      toast(`Removed ${skill.id}.`);
      await load(false);
      host.querySelector<HTMLElement>("h1")?.focus({ preventScroll: true });
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return;
      problem.textContent = skillProblem(error, messageOf);
      problem.hidden = false;
    }
    removing = false;
    renderList();
  }

  function damagedRowOf(skill: SkillInfo): HTMLElement {
    const removeButton = h("button", { type: "button", class: "quiet-danger", id: `skill-remove-${skill.id}` }, "Remove");
    removeButton.disabled = removing || !store.can("skill.remove");
    removeButton.addEventListener("click", () => {
      confirming = skill.id;
      renderList();
      host.querySelector<HTMLElement>(`#skill-confirm-${skill.id}`)?.focus({ preventScroll: true });
    });
    const confirm =
      confirming === skill.id
        ? h(
            "div",
            { class: "skill-confirm", role: "group", "aria-label": `Remove ${skill.id}` },
            h("p", {}, `Remove ${skill.id}? Its files are deleted.`),
            h("div", { class: "actions" }, ...confirmButtons(skill)),
          )
        : null;
    return h(
      "li",
      { class: "skill-row", id: `skill-row-${skill.id}` },
      h(
        "div",
        { class: "skill-main" },
        h("p", { class: "skill-title" }, h("code", { class: "mono" }, skill.id), " ", chip("Damaged: not offered", "danger")),
        h("p", {}, `Its files can no longer be read as a skill: ${visible(skill.damaged)}. Nothing uses it. Remove it, then install it again if you still want it.`),
      ),
      h("div", { class: "skill-buttons" }, removeButton),
      confirm,
    );
  }

  function rowOf(skill: SkillInfo): HTMLElement {
    if (skill.damaged !== "") return damagedRowOf(skill);
    const personas = snapshot?.personas ?? [];
    const names = enabledNames(skill, personas);
    const shownText = opened.get(skill.id);
    const toggle = h("button", { type: "button", id: `skill-text-${skill.id}`, "aria-expanded": shownText !== undefined && shownText !== "failed" ? "true" : "false", "aria-controls": `skill-body-${skill.id}` }, shownText !== undefined && shownText !== "failed" ? "Hide the text" : "Read the text");
    toggle.addEventListener("click", () => void toggleText(skill));
    const buttons: HTMLElement[] = [toggle];
    if (skill.source === "installed") {
      const removeButton = h("button", { type: "button", class: "quiet-danger", id: `skill-remove-${skill.id}` }, "Remove");
      removeButton.disabled = removing || !store.can("skill.remove");
      removeButton.addEventListener("click", () => {
        confirming = skill.id;
        renderList();
        host.querySelector<HTMLElement>(`#skill-confirm-${skill.id}`)?.focus({ preventScroll: true });
      });
      buttons.push(removeButton);
    }
    const body = h("div", { class: "skill-body", id: `skill-body-${skill.id}`, hidden: shownText === undefined });
    if (shownText === "loading") body.append(h("p", { class: "hint", role: "status" }, "Reading the text."));
    else if (shownText === "failed") body.append(h("p", { class: "field-error", role: "alert" }, "Could not read the text. Try again."));
    else if (shownText !== undefined) body.append(...fileBlocks(shownText.contents, `skill-view-${skill.id}`));
    body.hidden = shownText === undefined;
    const confirm =
      confirming === skill.id
        ? h(
            "div",
            { class: "skill-confirm", role: "group", "aria-label": `Remove ${skill.id}` },
            h("p", {}, `Remove ${skill.id}? Its files are deleted and every persona loses it from their next run.`),
            h("div", { class: "actions" }, ...confirmButtons(skill)),
          )
        : null;
    return h(
      "li",
      { class: "skill-row", id: `skill-row-${skill.id}` },
      h(
        "div",
        { class: "skill-main" },
        h("p", { class: "skill-title" }, h("code", { class: "mono" }, skill.id), " ", chip(skill.source === "shipped" ? "Ships with the app" : "Installed", skill.source === "shipped" ? "idle" : "signal"), ...(skill.modified ? [" ", chip("Changed outside the app: not offered", "warning")] : [])),
        h("p", {}, visible(skill.description)),
        sourceFacts(skill),
        skill.origin.kind === "shipped" ? null : h("p", { class: "row-meta" }, originText(skill.origin)),
        h("p", { class: "row-meta skill-on" }, `${defaultNote(skill)} `, ...(names.length === 0 ? ["Not on for anyone."] : ["On for ", ...names.flatMap((name, i) => (i === 0 ? [bdi(name)] : [", ", bdi(name)])), "."])),
      ),
      h("div", { class: "skill-buttons" }, ...buttons),
      confirm,
      body,
    );
  }

  function confirmButtons(skill: SkillInfo): HTMLElement[] {
    const yes = h("button", { type: "button", class: "danger", id: `skill-confirm-${skill.id}` }, "Yes, remove skill");
    yes.disabled = removing;
    yes.addEventListener("click", () => void remove(skill));
    const keep = h("button", { type: "button", id: `skill-keep-${skill.id}` }, "Keep skill");
    keep.addEventListener("click", () => {
      confirming = "";
      renderList();
      host.querySelector<HTMLElement>(`#skill-remove-${skill.id}`)?.focus({ preventScroll: true });
    });
    return [yes, keep];
  }

  function renderList() {
    const skills = snapshot?.skills ?? [];
    keepFocus(host, () => list.replaceChildren(...skills.map(rowOf)));
    list.hidden = skills.length === 0;
    empty.hidden = snapshot === null || skills.length > 0;
    loading.hidden = snapshot !== null || !loadFailed.hidden;
    const behind = snapshot?.not_refreshed ?? [];
    stale.hidden = behind.length === 0;
    if (behind.length > 0) (stale.children[2] as HTMLElement).textContent = notRefreshedText(behind.map((f) => f.name));
    library.head.hidden = library.heading.hidden = skills.length === 0;
    titleWithCount(library.heading, "Library", skills.length);
    const entries = snapshot?.catalogue ?? [];
    catalogue.head.hidden = catalogue.heading.hidden = catalogue.body.hidden = snapshot === null || entries.length === 0;
    catalogue.render(entries);
    bulkControl.render(snapshot?.personas ?? []);
  }

  async function loadGlobals(request: number) {
    try {
      const found = await fetchGlobalSkills();
      if (closed || request !== latest) return;
      globals = found.skills;
      globalsProblem = "";
    } catch (error) {
      if (closed || request !== latest) return;
      if (isSessionEnded(error)) return;
      globalsProblem = `Could not read the skills on this computer. ${messageOf(error)}`;
    }
    renderGlobals();
  }

  async function load(announceIt: boolean) {
    const mine = ++latest;
    void loadGlobals(mine);
    try {
      const fresh = await fetchSkills();
      if (closed || mine !== latest) return;
      snapshot = fresh;
      problem.hidden = true;
      loadFailed.hidden = true;
      renderList();
      if (announceIt) announce("The skills changed.");
    } catch (error) {
      if (closed || mine !== latest) return;
      if (isSessionEnded(error)) return;
      loadFailedBody.textContent = `Could not read the skills. ${messageOf(error)}`;
      loadFailed.hidden = false;
      renderList();
    }
  }

  for (const [i, radio] of radios.entries()) {
    radio.addEventListener("change", () => {
      if (!radio.checked) return;
      kind = sourceOptions[i].value;
      clearField();
      dropReview();
      paintForm();
    });
  }
  for (const input of [single, multi, githubPath, githubRef]) {
    input.addEventListener("input", () => {
      clearField();
      if (panel.shown()) dropReview();
    });
  }
  jump.addEventListener("click", () => modal.open(jump, () => valueNode().focus({ preventScroll: true })));
  emptyInstall.addEventListener("click", () => modal.open(emptyInstall, () => valueNode().focus({ preventScroll: true })));

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    void startReview();
  });
  retry.addEventListener("click", () => void load(false));

  const modal = formDialog("skill-dialog", "Install a skill", true, h("p", { class: "hint" }, installHint), form, formProblem, formStatus, panel.node);
  host.append(
    pageHead({ title: "Skills", purpose: libraryIntro, actions: [bulkControl.node, jump] }),
    loadFailed,
    stale,
    problem,
    loading,
    empty,
    library.head,
    list,
    computer.head,
    computerBox,
    catalogue.head,
    catalogue.body,
    modal.dialog,
    bulk.dialog,
  );
  catalogue.head.hidden = catalogue.heading.hidden = catalogue.body.hidden = true;
  paintForm();
  void load(false);

  const stop = store.subscribe(() => {
    paintForm();
    renderGlobals();
    catalogue.render(snapshot?.catalogue ?? []);
    bulkControl.render(snapshot?.personas ?? []);
  });
  return () => {
    closed = true;
    panel.close();
    flow.close();
    bulk.close();
    stop();
  };
}
