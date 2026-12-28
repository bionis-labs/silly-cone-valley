import { fetchGlobalSkills, fetchSkills, isSessionEnded, messageOf } from "../api.ts";
import { announce, h } from "../dom.ts";
import { onHostChange } from "../hostchange.ts";
import { routeHref } from "../mobilemodel.ts";
import { bulkResultText, notRefreshedText, type GlobalSkill, type SkillsSnapshot } from "../skillsmodel.ts";
import type { Store } from "../store.ts";
import { createBulk, createBulkControl } from "./skillbulk.ts";
import { createCatalogue } from "./skillcatalogue.ts";
import { createSkillGlobals } from "./skillglobals.ts";
import { createSkillLibrary } from "./skilllibrary.ts";
import { createReviewFlow } from "./skillreview.ts";
import { screenHead } from "./pagehead.ts";
import { alertBox, skeleton, toast } from "./ui.ts";

export type MobileSkills = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileSkills(store: Store): MobileSkills {
  let snapshot: SkillsSnapshot | null = null;
  let globals: GlobalSkill[] | null = null;
  let globalsProblem = "";
  let stopped = false;
  let latest = 0;

  const head = screenHead({ title: "Skills" });
  const heading = head.title;
  const installLink = (id: string) => {
    const button = h("button", { type: "button", class: "primary", id }, "Install a skill") as HTMLButtonElement;
    button.addEventListener("click", () => {
      window.location.hash = routeHref("skillnew");
    });
    return button;
  };
  const install = installLink("mobile-skills-install");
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

  const emptyInstall = installLink("skills-install-empty");
  const library = createSkillLibrary(store, { root: document.body, emptyAction: emptyInstall, reload: () => load(), afterRemove: () => heading.focus({ preventScroll: true }) });

  const flow = createReviewFlow(store, { id: "skill-flow", onInstalled: () => void load() });
  const startFlow: typeof flow.start = (request, opener, report) => {
    if (flow.dialog.parentElement === null) node.append(flow.dialog);
    return flow.start(request, opener, report);
  };
  const catalogue = createCatalogue(store, startFlow);
  const computer = createSkillGlobals(store, { root: document.body, title: "Copy from the Remote", listLabel: "Skills on the Remote", start: startFlow });
  const bulk = createBulk(store, {
    id: "skill-bulk-dialog",
    onDone(result) {
      toast(bulkResultText(result));
      void load();
    },
    onChange: () => bulkControl.render(snapshot?.personas),
  });
  const bulkControl = createBulkControl(store, bulk);

  const node = h(
    "section",
    { class: "mobile-screen mobile-work", "aria-labelledby": "mobile-title" },
    head.node,
    install,
    bulkControl.node,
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
    bulk.dialog,
  );
  catalogue.head.hidden = catalogue.heading.hidden = catalogue.body.hidden = true;

  function paint() {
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
      if (stopped || request !== latest) return;
      globals = found.skills;
      globalsProblem = "";
    } catch (error) {
      if (stopped || request !== latest) return;
      if (isSessionEnded(error)) return;
      globalsProblem = `Could not read the skills on the Remote. ${messageOf(error)}`;
    }
    computer.render(globals, globalsProblem);
  }

  async function load(announceIt = false) {
    const mine = ++latest;
    void loadGlobals(mine);
    try {
      const fresh = await fetchSkills();
      if (stopped || mine !== latest) return;
      snapshot = fresh;
      library.problem.hidden = true;
      loadFailed.hidden = true;
      paint();
      if (announceIt) announce("The skills changed.");
    } catch (error) {
      if (stopped || mine !== latest) return;
      if (isSessionEnded(error)) return;
      loadFailedBody.textContent = `Could not read the skills. ${messageOf(error)}`;
      loadFailed.hidden = false;
      paint();
    }
  }

  retry.addEventListener("click", () => void load());
  void load();
  const stopHost = onHostChange(store, () => void load());

  return {
    node,
    render() {
      install.hidden = !store.can("skill.preview");
      computer.render(globals, globalsProblem);
      catalogue.render(snapshot?.catalogue ?? []);
      bulkControl.render(snapshot?.personas);
    },
    stop() {
      stopped = true;
      stopHost();
      library.close();
      flow.close();
      bulk.close();
    },
  };
}
