import { h } from "../dom.ts";
import { itemsOf, currentProjectId, projectsOf, type ItemsEnv } from "../paletteitems.ts";
import { PALETTE_LIMIT, clip, isPaletteKey, jumpGroup, moreText, pieces, recordPick, resultsText, search, sectionsOf, stepRow, wantsGoal, type PaletteItem, type Results, type Row } from "../palettemodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { pixelIcon, toast } from "./ui.ts";

export type PaletteEnv = ItemsEnv & {
  keys: { addEventListener: (type: "keydown", listener: (event: KeyboardEvent) => void) => void };
  submitGoal: (projectId: string, text: string) => Promise<{ id: string }>;
  failure: (error: unknown) => string;
};

const idle = "Search or jump to anything";

export function createPalette(store: Store, env: PaletteEnv) {
  const dialog = h("dialog", { class: "palette-dialog", "aria-label": "Command palette" });
  const input = h("input", { type: "text", class: "palette-input", role: "combobox", "aria-expanded": "true", "aria-controls": "palette-list", "aria-autocomplete": "list", "aria-label": "Search", "aria-describedby": "palette-preview", placeholder: idle, autocomplete: "off", spellcheck: "false" });
  const list = h("ul", { class: "palette-list", id: "palette-list", role: "listbox", "aria-label": "Results" });
  const more = h("p", { class: "palette-more", hidden: true });
  const preview = h("p", { class: "palette-preview", id: "palette-preview" });
  const status = h("p", { class: "visually-hidden", role: "status" });
  dialog.append(input, list, more, preview, status);
  let all: PaletteItem[] = [];
  let results: Results = search([], "", []);
  let rows: Row[] = [];
  let at = 0;
  let pending: string | null = null;
  let busy = false;
  let said = "";
  let nodes: HTMLElement[] = [];

  const history = () => env.prefs.get().paletteHistory;

  function projectStep(text: string): PaletteItem[] {
    return projectsOf(store).map((project) => ({
      id: `pick-${project.id}`,
      label: project.name,
      hint: "project",
      group: "Projects" as const,
      icon: "projects" as const,
      preview: `Sends the goal to ${project.name} for the host to plan.`,
      run: () => void start(project.id, text),
    }));
  }

  function goalRow(text: string): Row {
    const known = currentProjectId(env.route(), store);
    const projects = projectsOf(store);
    const target = known !== "" ? known : projects.length === 1 ? projects[0]!.id : "";
    const item: PaletteItem = {
      id: "goal-start",
      label: `Start a goal: ${clip(text, 60)}`,
      hint: "goal",
      group: "Actions",
      icon: "goals",
      preview: target !== "" ? `Sends this to ${store.projectNameOf(target)} for the host to plan.` : projects.length === 0 ? "Add a project first." : "Asks which project, then sends it to the host.",
      run: () => {
        if (projects.length === 0) return;
        if (target !== "") void start(target, text);
        else {
          pending = text;
          input.value = "";
          input.placeholder = "Which project?";
          at = 0;
          paint();
        }
      },
    };
    return { item, marks: [], group: "Actions" };
  }

  function searchRow(text: string): Row {
    const item: PaletteItem = { id: "search-chats", label: `Search chats for “${clip(text, 40)}”`, hint: "", group: "Chats", icon: "search", preview: "Opens Search with these words.", run: () => env.go(hrefOf.search(text)) };
    return { item, marks: [], group: "Chats" };
  }

  function compute() {
    if (pending !== null) {
      results = search(projectStep(pending), input.value, [], PALETTE_LIMIT, true);
      rows = results.rows;
      return;
    }
    results = search(all, input.value, history());
    rows = results.rows;
    if (wantsGoal(results)) {
      const extra = goalRow(results.parsed.text);
      rows = [extra];
      results = { ...results, rows, sections: sectionsOf(rows), more: 0 };
    }
    if (results.parsed.mode === "all" && results.parsed.text !== "") {
      rows = [...rows, searchRow(results.parsed.text)];
      results = { ...results, rows, sections: sectionsOf(rows) };
    }
  }

  function paint() {
    compute();
    at = Math.min(at, Math.max(0, rows.length - 1));
    let index = 0;
    nodes = [];
    list.replaceChildren(
      ...results.sections.map((section) => {
        const headingId = `palette-group-${section.group.toLowerCase().replace(/\W+/g, "-")}`;
        const own = h("ul", { role: "none", class: "palette-group-list" });
        for (const row of section.rows) {
          const place = index++;
          const label = h("span", { class: "palette-label" }, ...pieces(row.item.label, row.marks).map((part) => (part.hit ? h("span", { class: "palette-hit" }, part.text) : part.text)));
          const meta = h("span", { class: "palette-meta" }, row.item.hint === "" ? "" : h("span", { class: "palette-hint" }, row.item.hint), row.item.chord === undefined ? "" : h("kbd", { class: "palette-chord" }, row.item.chord));
          const node = h("li", { class: "palette-row", id: `palette-${place}`, role: "option", "aria-selected": String(place === at) }, h("span", { class: "palette-icon", "aria-hidden": "true" }, pixelIcon(row.item.icon)), label, meta);
          node.addEventListener("pointermove", () => {
            if (at !== place) move(place);
          });
          node.addEventListener("click", () => run(place));
          nodes.push(node);
          own.append(node);
        }
        return h("li", { class: "palette-group", role: "group", "aria-labelledby": headingId }, h("span", { class: "palette-group-name", id: headingId }, section.group), own);
      }),
    );
    more.hidden = results.more === 0;
    more.textContent = results.more === 0 ? "" : moreText(results.more);
    input.setAttribute("aria-activedescendant", rows.length === 0 ? "" : `palette-${at}`);
    showPreview();
    const text = resultsText(rows.filter((row) => row.group !== "Chats").length, results.more);
    if (text !== said) {
      said = text;
      status.textContent = text;
    }
  }

  function showPreview() {
    preview.textContent = rows[at]?.item.preview ?? "";
  }

  function move(next: number) {
    at = next;
    nodes.forEach((node, index) => node.setAttribute("aria-selected", String(index === at)));
    input.setAttribute("aria-activedescendant", rows.length === 0 ? "" : `palette-${at}`);
    showPreview();
    nodes[at]?.scrollIntoView?.({ block: "nearest" });
  }

  async function start(projectId: string, text: string) {
    if (busy) return;
    busy = true;
    dialog.close();
    try {
      const goal = await env.submitGoal(projectId, text);
      toast("Goal submitted. The host is planning it.");
      env.go(hrefOf.goal(goal.id));
    } catch (error) {
      toast(env.failure(error), { tone: "problem" });
      open();
      input.value = `goal: ${text}`;
      paint();
    } finally {
      busy = false;
    }
  }

  function run(index: number) {
    const row = rows[index];
    if (row === undefined) return;
    const picked = row.item;
    if (picked.id === "goal-start") {
      picked.run();
      return;
    }
    if (pending === null && picked.group !== "Chats") env.prefs.set({ paletteHistory: recordPick(history(), picked.id) });
    dialog.close();
    picked.run();
  }

  function open() {
    if (dialog.open) return;
    all = itemsOf(store, env);
    pending = null;
    input.value = "";
    input.placeholder = idle;
    at = 0;
    said = "";
    paint();
    dialog.showModal();
    input.focus();
  }

  input.addEventListener("input", () => {
    at = 0;
    paint();
  });
  input.addEventListener("keydown", (event) => {
    if (event.isComposing) return;
    const end = input.value.length;
    const caretAt = input.selectionStart === input.selectionEnd ? input.selectionStart : null;
    if (event.key === "ArrowDown") move(stepRow(rows.length, at, "next"));
    else if (event.key === "ArrowUp") move(stepRow(rows.length, at, "previous"));
    else if (event.key === "Home" && (caretAt === 0 || end === 0)) move(stepRow(rows.length, at, "first"));
    else if (event.key === "End" && (caretAt === end || end === 0)) move(stepRow(rows.length, at, "last"));
    else if (event.key === "Tab" && rows.length > 0) move(jumpGroup(rows, at, event.shiftKey ? -1 : 1));
    else if (event.key === "Enter") run(at);
    else if (event.key === "Escape" && pending !== null) {
      pending = null;
      input.value = "";
      input.placeholder = idle;
      at = 0;
      paint();
    } else return;
    event.preventDefault();
  });
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) dialog.close();
  });
  env.keys.addEventListener("keydown", (event) => {
    if (event.defaultPrevented || !isPaletteKey(event)) return;
    event.preventDefault();
    if (dialog.open) dialog.close();
    else if (document.querySelector("dialog[open]") === null) open();
  });

  return { dialog, open };
}
