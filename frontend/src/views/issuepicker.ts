import { fetchProjectIssues, messageOf, type Goal, type IssueRefWire, type IssueWire, type ProjectIssuesWire } from "../api.ts";
import { announce, bdi, chip, clippedChip, h } from "../dom.ts";
import { goalStateLabel, goalStateTone } from "../goalmodel.ts";
import { briefOfIssue, issueRefText, labelsShown, matchingIssues, replacesTyped, updatedWords } from "../issuesmodel.ts";
import { routeHref } from "../mobilemodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { skeleton } from "./ui.ts";
import { webLinks } from "./weblink.ts";

let made = 0;

const goalHref = (id: string, phone: boolean): string => (phone ? routeHref("goal", id) : hrefOf.goal(id));

type PickerOptions = { projectId: string; phone: boolean; opener: HTMLElement; mustAsk: () => boolean; goalOf: (id: string) => Goal | undefined };

export function openIssuePicker({ projectId, phone, opener, mustAsk, goalOf }: PickerOptions): Promise<IssueWire | null> {
  return new Promise((resolve) => {
    const key = `issues-${++made}`;
    let listing: ProjectIssuesWire | null = null;
    let problem = "";
    let asked = 0;
    let picked: IssueWire | null = null;

    const heading = h("h2", { id: `${key}-h`, tabindex: "-1" }, "Open issues");
    const close = h("button", { type: "button", class: "quiet" }, "Cancel");
    const find = h("input", { id: `${key}-find`, type: "search", autocomplete: "off", spellcheck: false });
    const body = h("div", { class: "issue-body" });
    const status = h("p", { class: "visually-hidden", role: "status" });
    const dialog = h(
      "dialog",
      { class: "move-dialog issue-dialog", "aria-labelledby": heading.id },
      h("div", { class: "dialog-head" }, heading, close),
      h("div", {}, h("label", { class: "field-label", for: find.id }, "Filter"), find),
      body,
      status,
    );

    const rows = () => body.querySelectorAll<HTMLElement>(".issue-row");

    function choose(issue: IssueWire) {
      picked = issue;
      dialog.close();
    }

    let question: HTMLDialogElement | null = null;

    function ask(title: (Node | string)[], yes: string, no: string, confirmed: () => void, back: HTMLElement) {
      const accept = h("button", { type: "button", class: "primary" }, yes);
      const refuse = h("button", { type: "button", class: "quiet" }, no);
      const nested = h(
        "dialog",
        { class: "move-dialog", "aria-labelledby": `${key}-ask` },
        h("h2", { id: `${key}-ask` }, ...title),
        h("div", { class: "actions" }, accept, refuse),
      );
      let accepted = false;
      accept.addEventListener("click", () => {
        accepted = true;
        nested.close();
      });
      refuse.addEventListener("click", () => nested.close());
      nested.addEventListener("close", () => {
        question = null;
        nested.remove();
        if (accepted) confirmed();
        else back.focus();
      });
      question = nested;
      document.body.append(nested);
      nested.showModal();
      refuse.focus();
    }

    function stateChip(goalId: string): HTMLElement {
      const goal = goalOf(goalId);
      return goal === undefined ? chip("In progress", "idle") : chip(goalStateLabel(goal), goalStateTone(goal));
    }

    function rowNode(issue: IssueWire, severalRepos: boolean): HTMLElement {
      const { shown, more } = labelsShown(issue.labels);
      const parts = [
        h("span", { class: "issue-number" }, `#${issue.number}`),
        h("span", { class: "issue-title", dir: "auto", title: issue.title }, issue.title),
        h(
          "span",
          { class: "issue-meta" },
          issue.goal_id === "" ? null : stateChip(issue.goal_id),
          ...shown.map((label) => clippedChip(label, "idle")),
          more === 0 ? null : chip(`+${more}`, "idle"),
          severalRepos ? h("span", {}, bdi(issue.repo)) : null,
          h("span", {}, updatedWords(issue.updated_at, Date.now())),
        ),
      ];
      if (issue.goal_id !== "") {
        const href = goalHref(issue.goal_id, phone);
        const link = h("a", { class: "issue-row", href }, ...parts);
        link.addEventListener("click", (event) => {
          if (!mustAsk()) return dialog.close();
          event.preventDefault();
          ask(["Leave this goal unsent?"], "Open the goal", "Keep writing", () => {
            dialog.close();
            window.location.hash = href;
          }, link);
        });
        return h("li", {}, link);
      }
      const button = h("button", { type: "button", class: "issue-row" }, ...parts);
      button.addEventListener("click", () => (mustAsk() ? ask(["Replace your text with ", bdi(issueRefText(issue)), "?"], "Replace text", "Keep text", () => choose(issue), button) : choose(issue)));
      return h("li", {}, button);
    }

    function failureNode(text: string): HTMLElement {
      const again = h("button", { type: "button" }, "Try again");
      again.addEventListener("click", () => {
        heading.focus();
        void load();
      });
      return h("div", { class: "issue-failure" }, h("p", { class: "field-error", role: "alert" }, text), again);
    }

    function emptyNode(): HTMLElement {
      const query = find.value.trim();
      if (query === "" || (listing?.issues.length ?? 0) === 0) return h("p", { class: "issue-empty" }, "No open issues");
      const clear = h("button", { type: "button" }, "Clear filter");
      clear.addEventListener("click", () => {
        find.value = "";
        render();
        find.focus();
      });
      return h("div", { class: "issue-empty" }, h("p", {}, "No issues match “", bdi(query), "”"), clear);
    }

    function render() {
      if (problem !== "") return void body.replaceChildren(failureNode(problem));
      if (listing === null) return void body.replaceChildren(skeleton(5, "Loading issues"));
      const several = new Set(listing.repos.map((root) => root.repo.toLowerCase())).size > 1;
      const found = matchingIssues(listing.issues, find.value);
      body.replaceChildren(
        ...(listing.failure === "" ? [] : [failureNode(listing.failure)]),
        ...(found.length > 0 ? [h("ul", { class: "issue-list", "aria-label": "Open issues" }, ...found.map((issue) => rowNode(issue, several)))] : listing.failure !== "" && listing.issues.length === 0 ? [] : [emptyNode()]),
        ...(listing.more === true ? [h("p", { class: "issue-more" }, "Newest 100 shown")] : []),
      );
      status.textContent = found.length === 1 ? "1 issue" : `${found.length} issues`;
    }

    async function load() {
      const mine = ++asked;
      listing = null;
      problem = "";
      status.textContent = "";
      render();
      try {
        const answer = await fetchProjectIssues(projectId);
        if (mine !== asked) return;
        listing = answer;
      } catch (error) {
        if (mine !== asked) return;
        problem = messageOf(error);
      }
      render();
    }

    find.addEventListener("input", render);
    find.addEventListener("keydown", (event) => {
      const first = rows()[0];
      if ((event as KeyboardEvent).key !== "ArrowDown" || first === undefined) return;
      event.preventDefault();
      first.focus();
    });
    body.addEventListener("keydown", (event) => {
      const { key: pressed } = event as KeyboardEvent;
      const all = [...rows()];
      const at = all.indexOf(document.activeElement as HTMLElement);
      if (at < 0 || (pressed !== "ArrowDown" && pressed !== "ArrowUp")) return;
      event.preventDefault();
      if (pressed === "ArrowUp" && at === 0) find.focus();
      else all[Math.min(all.length - 1, at + (pressed === "ArrowDown" ? 1 : -1))]!.focus();
    });
    const leave = () => {
      question?.close();
      dialog.close();
    };
    close.addEventListener("click", leave);
    window.addEventListener("hashchange", leave);
    dialog.addEventListener("close", () => {
      asked++;
      window.removeEventListener("hashchange", leave);
      dialog.remove();
      resolve(picked);
      if (picked === null) window.setTimeout(() => opener.focus(), 0);
    });

    document.body.append(dialog);
    dialog.showModal();
    (phone ? heading : find).focus();
    void load();
  });
}

export type IssueField = { head: HTMLElement; picked: HTMLElement; address: () => string | undefined; asFilled: () => boolean; retry: () => void; refresh: (visible: boolean) => void };

export function alreadyHasGoal(goalId: string, phone: boolean): (Node | string)[] {
  return ["This issue already has a goal. ", h("a", { class: "goal-existing", href: goalHref(goalId, phone) }, "Open the goal")];
}

export function createIssueField(store: Store, options: { phone: boolean; project: HTMLSelectElement; brief: HTMLTextAreaElement; label: HTMLElement }): IssueField {
  const { project, brief, phone } = options;
  const onGitHub = new Map<string, boolean>();
  const restingRows = brief.rows;
  const asking = new Set<string>();
  const failed = new Set<string>();
  let chosen: { projectId: string; issue: IssueRefWire } | null = null;
  let filled: string | null = null;

  const open = h("button", { type: "button", class: "quiet issue-open", "aria-haspopup": "dialog", hidden: true }, "From an issue");
  const head = h("div", { class: "brief-head" }, options.label, open);
  const picked = h("div", { class: "issue-picked", hidden: true });

  function paint() {
    open.hidden = !store.can("snapshot.project_issues") || onGitHub.get(project.value) !== true;
    picked.hidden = chosen === null;
  }

  const asFilled = () => brief.value === filled;

  function drop() {
    if (asFilled()) {
      brief.value = "";
      filled = null;
    }
    chosen = null;
    brief.rows = restingRows;
    picked.replaceChildren();
    paint();
  }

  function show(projectId: string, issue: IssueRefWire) {
    chosen = { projectId, issue };
    const ref = issueRefText(issue);
    const remove = h("button", { type: "button", class: "quiet", "aria-label": `Remove ${ref}` }, "Remove");
    remove.addEventListener("click", () => {
      drop();
      brief.focus();
    });
    picked.replaceChildren(clippedChip(ref, "idle"), remove);
    paint();
  }

  open.addEventListener("click", async () => {
    const projectId = project.value;
    const issue = await openIssuePicker({ projectId, phone, opener: open, mustAsk: () => replacesTyped(brief.value, filled), goalOf: (id) => store.goalById(id) });
    if (issue === null || project.value !== projectId) return;
    brief.value = briefOfIssue(issue.title, issue.body);
    filled = brief.value;
    brief.rows = 10;
    brief.removeAttribute("aria-invalid");
    show(projectId, { address: issue.address, repo: issue.repo, number: issue.number });
    announce(`Filled the goal from ${issueRefText(issue)}.`);
    window.setTimeout(() => brief.focus(), 0);
  });

  return {
    head,
    picked,
    address: () => chosen?.issue.address,
    asFilled,
    retry: () => failed.clear(),
    refresh(visible) {
      if (chosen !== null && chosen.projectId !== project.value) drop();
      paint();
      const projectId = project.value;
      if (!visible || projectId === "" || onGitHub.has(projectId) || asking.has(projectId) || failed.has(projectId) || !store.can("snapshot.project_issues")) return;
      asking.add(projectId);
      void fetchProjectIssues(projectId, "repos")
        .then(
          (answer) => {
            onGitHub.set(projectId, answer.repos.length > 0);
            paint();
          },
          () => void failed.add(projectId),
        )
        .finally(() => asking.delete(projectId));
    },
  };
}

export function issueFact(issue: IssueRefWire, phone: boolean): HTMLElement {
  const ref = issueRefText(issue);
  const link = phone
    ? h("a", { href: issue.address, target: "_blank", rel: "noreferrer noopener" }, bdi(ref))
    : (webLinks([bdi(ref)], issue.address) as HTMLElement);
  link.setAttribute("id", "goal-issue");
  return h("p", { class: "goal-issue" }, h("span", { class: "field-label" }, "Issue"), link);
}
