import { fetchSkill, isSessionEnded, messageOf, removeSkill } from "../api.ts";
import { bdi, chip, h, keepFocus } from "../dom.ts";
import { shortHash, visible } from "../format.ts";
import { defaultNote, enabledNames, fileCountText, originText, sizeText, skillProblem, type SkillDetail, type SkillInfo, type SkillsSnapshot } from "../skillsmodel.ts";
import type { Store } from "../store.ts";
import { fileBlocks } from "./skillreview.ts";
import { emptyState, sectionHead, titleWithCount, toast } from "./ui.ts";

function sourceFacts(skill: SkillInfo): HTMLElement {
  return h(
    "p",
    { class: "row-meta" },
    `${sizeText(skill.size)} · ${fileCountText(skill.files.length)} · fingerprint `,
    h("code", { class: "mono", title: skill.hash }, shortHash(skill.hash)),
  );
}

export type SkillLibrary = {
  head: HTMLElement;
  list: HTMLElement;
  empty: HTMLElement;
  problem: HTMLElement;
  render(snapshot: SkillsSnapshot | null): void;
  close(): void;
};

export function createSkillLibrary(store: Store, options: { root: HTMLElement; emptyAction: HTMLElement; reload(): Promise<void>; afterRemove(): void }): SkillLibrary {
  let snapshot: SkillsSnapshot | null = null;
  let opened = new Map<string, SkillDetail | "loading" | "failed">();
  let confirming = "";
  let removing = false;
  let closed = false;

  const problem = h("p", { class: "field-error", id: "skills-problem", role: "alert", hidden: true });
  const library = sectionHead("Library", { id: "skills-library-title" });
  library.head.hidden = true;
  const list = h("ul", { class: "rows skills-list", "aria-label": "Skills in the library", "data-arrivals": "skills" });
  const empty = emptyState({ icon: "skills", title: "The library is empty", body: "Install a skill to give a persona a new habit.", action: options.emptyAction });
  empty.hidden = true;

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
      await options.reload();
      options.afterRemove();
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return;
      problem.textContent = skillProblem(error, messageOf);
      problem.hidden = false;
    }
    removing = false;
    renderList();
  }

  function askToRemove(skill: SkillInfo): HTMLButtonElement {
    const removeButton = h("button", { type: "button", class: "quiet-danger", id: `skill-remove-${skill.id}` }, "Remove") as HTMLButtonElement;
    removeButton.disabled = removing || !store.can("skill.remove");
    removeButton.addEventListener("click", () => {
      confirming = skill.id;
      renderList();
      list.querySelector<HTMLElement>(`#skill-confirm-${skill.id}`)?.focus({ preventScroll: true });
    });
    return removeButton;
  }

  function confirmButtons(skill: SkillInfo): HTMLElement[] {
    const yes = h("button", { type: "button", class: "danger", id: `skill-confirm-${skill.id}` }, "Yes, remove skill") as HTMLButtonElement;
    yes.disabled = removing;
    yes.addEventListener("click", () => void remove(skill));
    const keep = h("button", { type: "button", id: `skill-keep-${skill.id}` }, "Keep skill");
    keep.addEventListener("click", () => {
      confirming = "";
      renderList();
      list.querySelector<HTMLElement>(`#skill-remove-${skill.id}`)?.focus({ preventScroll: true });
    });
    return [yes, keep];
  }

  const confirmBox = (skill: SkillInfo, question: string): HTMLElement | null =>
    confirming === skill.id ? h("div", { class: "skill-confirm", role: "group", "aria-label": `Remove ${skill.id}` }, h("p", {}, question), h("div", { class: "actions" }, ...confirmButtons(skill))) : null;

  function damagedRowOf(skill: SkillInfo): HTMLElement {
    return h(
      "li",
      { class: "skill-row", id: `skill-row-${skill.id}` },
      h(
        "div",
        { class: "skill-main" },
        h("p", { class: "skill-title" }, h("code", { class: "mono" }, skill.id), " ", chip("Damaged: not offered", "danger")),
        h("p", {}, `Its files can no longer be read as a skill: ${visible(skill.damaged)}. Nothing uses it. Remove it, then install it again if you still want it.`),
      ),
      h("div", { class: "skill-buttons" }, askToRemove(skill)),
      confirmBox(skill, `Remove ${skill.id}? Its files are deleted.`),
    );
  }

  function rowOf(skill: SkillInfo): HTMLElement {
    if (skill.damaged !== "") return damagedRowOf(skill);
    const names = enabledNames(skill, snapshot?.personas ?? []);
    const shownText = opened.get(skill.id);
    const showing = shownText !== undefined && shownText !== "failed";
    const toggle = h("button", { type: "button", id: `skill-text-${skill.id}`, "aria-expanded": showing ? "true" : "false", "aria-controls": `skill-body-${skill.id}` }, showing ? "Hide the text" : "Read the text");
    toggle.addEventListener("click", () => void toggleText(skill));
    const buttons: HTMLElement[] = [toggle];
    if (skill.source === "installed") buttons.push(askToRemove(skill));
    const body = h("div", { class: "skill-body", id: `skill-body-${skill.id}`, hidden: shownText === undefined });
    if (shownText === "loading") body.append(h("p", { class: "hint", role: "status" }, "Reading the text."));
    else if (shownText === "failed") body.append(h("p", { class: "field-error", role: "alert" }, "Could not read the text. Try again."));
    else if (shownText !== undefined) body.append(...fileBlocks(shownText.contents, `skill-view-${skill.id}`));
    return h(
      "li",
      { class: "skill-row", id: `skill-row-${skill.id}` },
      h(
        "div",
        { class: "skill-main" },
        h("p", { class: "skill-title" }, h("code", { class: "mono" }, skill.id), " ", chip(skill.source === "shipped" ? "Ships with the app" : "Installed", skill.source === "shipped" ? "idle" : "signal"), ...(skill.modified ? [" ", chip("Changed outside the app: not offered", "warning")] : [])),
        h("p", { class: "skill-description", title: visible(skill.description) }, visible(skill.description)),
        sourceFacts(skill),
        skill.origin.kind === "shipped" ? null : h("p", { class: "row-meta" }, originText(skill.origin)),
        h("p", { class: "row-meta skill-on" }, `${defaultNote(skill)} `, ...(names.length === 0 ? ["Not on for anyone."] : ["On for ", ...names.flatMap((name, i) => (i === 0 ? [bdi(name)] : [", ", bdi(name)])), "."])),
      ),
      h("div", { class: "skill-buttons" }, ...buttons),
      confirmBox(skill, `Remove ${skill.id}? Its files are deleted and every persona loses it from their next run.`),
      body,
    );
  }

  function renderList() {
    const skills = snapshot?.skills ?? [];
    keepFocus(options.root, () => list.replaceChildren(...skills.map(rowOf)));
    list.hidden = skills.length === 0;
    empty.hidden = snapshot === null || skills.length > 0;
    library.head.hidden = library.heading.hidden = skills.length === 0;
    titleWithCount(library.heading, "Library", skills.length);
  }

  return {
    head: library.head,
    list,
    empty,
    problem,
    render(next) {
      snapshot = next;
      renderList();
    },
    close() {
      closed = true;
    },
  };
}
