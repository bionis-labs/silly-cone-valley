import { fetchGlobalSkills, fetchSkills, isSessionEnded, messageOf } from "../api.ts";
import { announce, h } from "../dom.ts";
import { onHostChange } from "../hostchange.ts";
import { pageHead } from "./pagehead.ts";
import { alertBox, skeleton, toast } from "./ui.ts";
import { bulkResultText, notRefreshedText, type GlobalSkill, type SkillInfo, type SkillsSnapshot } from "../skillsmodel.ts";
import type { Store } from "../store.ts";
import { formDialog } from "./formdialog.ts";
import { createBulk, createBulkControl } from "./skillbulk.ts";
import { createCatalogue } from "./skillcatalogue.ts";
import { createSkillGlobals } from "./skillglobals.ts";
import { createSkillInstall } from "./skillinstall.ts";
import { createSkillLibrary } from "./skilllibrary.ts";
import { createReviewFlow } from "./skillreview.ts";

export function mountSkills(host: HTMLElement, store: Store): () => void {
  let snapshot: SkillsSnapshot | null = null;
  let globals: GlobalSkill[] | null = null;
  let globalsProblem = "";
  let closed = false;
  let latest = 0;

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
  const emptyInstall = h("button", { type: "button", class: "primary", id: "skills-install-empty", "aria-haspopup": "dialog", "aria-controls": "skill-dialog" }, "Install a skill");
  const library = createSkillLibrary(store, {
    root: host,
    emptyAction: emptyInstall,
    reload: () => load(false),
    afterRemove: () => host.querySelector<HTMLElement>("h1")?.focus({ preventScroll: true }),
  });

  const jump = h("button", { type: "button", class: "primary", id: "skills-install-jump", "aria-haspopup": "dialog", "aria-controls": "skill-dialog" }, "Install a skill");

  const install = createSkillInstall(store, { onInstalled: (installed) => void installedDone(installed) });
  const flow = createReviewFlow(store, { id: "skill-flow", onInstalled: (installed) => void installedDone(installed) });
  const startFlow: typeof flow.start = (request, opener, report) => {
    if (flow.dialog.parentElement === null) host.append(flow.dialog);
    return flow.start(request, opener, report);
  };
  const catalogue = createCatalogue(store, startFlow);
  const computer = createSkillGlobals(store, { root: host, title: "Copy from this computer", listLabel: "Skills on this computer", start: startFlow });
  const bulk = createBulk(store, {
    id: "skill-bulk-dialog",
    onDone(result) {
      toast(bulkResultText(result));
      void load(false);
    },
    onChange: () => bulkControl.render(snapshot?.personas),
  });
  const bulkControl = createBulkControl(store, bulk);

  async function installedDone(installed: SkillInfo) {
    install.reset();
    modal.close();
    toast(`Installed ${installed.id}. It is off for every persona until you switch it on.`);
    await load(false);
    host.querySelector<HTMLElement>(`#skill-row-${installed.id}`)?.scrollIntoView?.({ block: "nearest" });
  }

  function renderList() {
    library.render(snapshot);
    loading.hidden = snapshot !== null || !loadFailed.hidden;
    if (snapshot === null) library.head.hidden = loading.hidden;
    const behind = snapshot?.not_refreshed ?? [];
    stale.hidden = behind.length === 0;
    if (behind.length > 0) (stale.children[2] as HTMLElement).textContent = notRefreshedText(behind.map((f) => f.name));
    const entries = snapshot?.catalogue ?? [];
    catalogue.head.hidden = catalogue.heading.hidden = catalogue.body.hidden = snapshot === null || entries.length === 0;
    catalogue.render(entries);
    bulkControl.render(snapshot?.personas);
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
    computer.render(globals, globalsProblem);
  }

  async function load(announceIt: boolean) {
    const mine = ++latest;
    void loadGlobals(mine);
    try {
      const fresh = await fetchSkills();
      if (closed || mine !== latest) return;
      snapshot = fresh;
      library.problem.hidden = true;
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

  jump.addEventListener("click", () => modal.open(jump, install.focus));
  emptyInstall.addEventListener("click", () => modal.open(emptyInstall, install.focus));
  retry.addEventListener("click", () => void load(false));

  const modal = formDialog("skill-dialog", "Install a skill", true, install.form, install.problem, install.status, install.panel.node);
  host.append(
    ...pageHead({ title: "Skills", actions: [bulkControl.node, jump] }).nodes,
    loadFailed,
    stale,
    library.problem,
    library.empty,
    library.head,
    loading,
    library.list,
    computer.head,
    computer.box,
    catalogue.head,
    catalogue.body,
    modal.dialog,
    bulk.dialog,
  );
  catalogue.head.hidden = catalogue.heading.hidden = catalogue.body.hidden = true;
  install.paint();
  void load(false);

  const stopHost = onHostChange(store, () => void load(false));
  const stop = store.subscribe(() => {
    install.paint();
    computer.render(globals, globalsProblem);
    catalogue.render(snapshot?.catalogue ?? []);
    bulkControl.render(snapshot?.personas);
  });
  return () => {
    closed = true;
    library.close();
    install.close();
    flow.close();
    bulk.close();
    stopHost();
    stop();
  };
}
