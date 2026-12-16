import { chip, fillSelect, h, keepFocus } from "../dom.ts";
import { visible } from "../format.ts";
import {
  catalogueCountText,
  catalogueGroups,
  catalogueIntro,
  catalogueRoles,
  rolesText,
  roleTitle,
  tierWord,
  userRunNote,
  type CatalogueBy,
  type CatalogueGroup,
  type CatalogueSkill,
  type SkillRequest,
} from "../skillsmodel.ts";
import type { Store } from "../store.ts";
import type { Report } from "./skillreview.ts";
import { sectionHead, titleWithCount } from "./ui.ts";

export type Catalogue = { head: HTMLElement; heading: HTMLElement; body: HTMLElement; render(catalogue: CatalogueSkill[]): void };

export function createCatalogue(store: Store, review: (request: SkillRequest, opener: HTMLElement, report: Report) => Promise<void>): Catalogue {
  let catalogue: CatalogueSkill[] = [];
  let by: CatalogueBy = "source";
  let role = "";
  let text = "";
  let busy = "";
  const problems = new Map<string, string>();
  const opened = new Set<string>();

  const heading = sectionHead("Catalogue", { id: "skills-catalogue-title" });
  const search = h("input", { type: "search", id: "catalogue-search", autocomplete: "off", spellcheck: "false", "aria-describedby": "catalogue-count" }) as HTMLInputElement;
  const groupBy = h("select", { id: "catalogue-by" }) as HTMLSelectElement;
  fillSelect(groupBy, [{ value: "source", label: "Source repository" }, { value: "role", label: "Role" }]);
  const roleSelect = h("select", { id: "catalogue-role" }) as HTMLSelectElement;
  const count = h("p", { class: "hint", id: "catalogue-count", role: "status" });
  const groups = h("div", { class: "catalogue-groups" });
  const controls = h(
    "div",
    { class: "catalogue-controls", role: "search" },
    h("div", { class: "field" }, h("label", { for: "catalogue-search" }, "Search the catalogue"), search),
    h("div", { class: "field" }, h("label", { for: "catalogue-by" }, "Group by"), groupBy),
    h("div", { class: "field" }, h("label", { for: "catalogue-role" }, "Recommended for"), roleSelect),
  );
  const body = h("div", { class: "catalogue" }, h("p", { class: "hint" }, catalogueIntro), controls, count, groups);

  function rowOf({ entry, tier }: CatalogueGroup["entries"][number], showTier: boolean): HTMLElement {
    const core = entry.roles.filter((r) => r.tier === "core").map((r) => r.role);
    const also = entry.roles.filter((r) => r.tier === "also").map((r) => r.role);
    const id = `catalogue-${entry.name}`;
    const problem = problems.get(entry.name);
    const button = h("button", { type: "button", id: `${id}-install`, "aria-label": `Install ${entry.name}`, "aria-haspopup": "dialog" }, busy === entry.name ? "Reading it" : "Install");
    button.disabled = busy !== "" || !store.can("skill.preview");
    button.addEventListener("click", () => void start(entry, button));
    return h(
      "li",
      { class: "skill-row", id: `${id}-row` },
      h(
        "div",
        { class: "skill-main" },
        h("p", { class: "skill-title" }, h("code", { class: "mono" }, entry.name), " ", ...(entry.installed ? [chip("In the library", "idle")] : []), ...(showTier && tier !== null ? [" ", chip(tierWord(tier), tier === "core" ? "signal" : "idle")] : [])),
        h("p", {}, visible(entry.description)),
        h("p", { class: "row-meta" }, ...[core.length > 0 ? `Recommended for ${rolesText(core)}.` : "", also.length > 0 ? ` Also offered to ${rolesText(also)}.` : "", entry.user_run ? ` ${userRunNote}` : ""]),
      ),
      h("div", { class: "skill-buttons" }, ...(entry.installed ? [] : [button])),
      problem === undefined ? null : h("p", { class: "field-error skill-problem", role: "alert" }, problem),
    );
  }

  function groupNode(group: CatalogueGroup, open: boolean): HTMLElement {
    const node = h(
      "details",
      { class: "catalogue-group", "data-group": group.key, open },
      h("summary", {}, group.title, ` (${group.entries.length}${group.installed > 0 ? `, ${group.installed} in the library` : ""})`),
      h("ul", { class: "rows", "aria-label": `${group.title}: catalogue skills` }, ...group.entries.map((entry) => rowOf(entry, role !== "" || by === "role"))),
    );
    node.addEventListener("toggle", () => (node.open ? opened.add(group.key) : opened.delete(group.key)));
    return node;
  }

  function render(next?: CatalogueSkill[]) {
    if (next !== undefined) catalogue = next;
    const roles = catalogueRoles(catalogue);
    fillSelect(roleSelect, [{ value: "", label: "Any role" }, ...roles.map((value) => ({ value, label: roleTitle(value) }))]);
    const list = catalogueGroups(catalogue, { by, role, text });
    const shown = list.reduce((sum, group) => sum + new Set(group.entries.map((e) => e.entry.name)).size, 0);
    const narrowed = text.trim() !== "" || role !== "";
    keepFocus(body, () => groups.replaceChildren(...list.map((group) => groupNode(group, narrowed || list.length === 1 || opened.has(group.key)))));
    const total = catalogue.length;
    count.textContent = total === 0 ? "The catalogue is empty." : list.length === 0 ? "No catalogue skill matches." : catalogueCountText(shown, total);
    titleWithCount(heading.heading, "Catalogue", total);
  }

  async function start(entry: CatalogueSkill, opener: HTMLElement) {
    problems.delete(entry.name);
    await review({ kind: "catalogue", name: entry.name }, opener, {
      busy(on) {
        busy = on ? entry.name : "";
        render();
      },
      problem(message) {
        problems.set(entry.name, message);
        render();
      },
    });
  }

  search.addEventListener("input", () => {
    text = search.value;
    render();
  });
  groupBy.addEventListener("change", () => {
    by = groupBy.value === "role" ? "role" : "source";
    opened.clear();
    render();
  });
  roleSelect.addEventListener("change", () => {
    role = roleSelect.value;
    render();
  });

  return { head: heading.head, heading: heading.heading, body, render: (value) => render(value) };
}
