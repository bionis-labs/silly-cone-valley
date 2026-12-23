import { folderRows, pathOf, topFiles, type Building, type City, type District, type Lotless } from "../citymodel.ts";
import { buildingRows, sitePeople, siteState, type Site } from "../citysites.ts";
import { h } from "../dom.ts";
import { bytes, visible } from "../format.ts";
import { hrefOf } from "../router.ts";
import { emptyState } from "./ui.ts";

type Row<T> = { element: HTMLElement; fill: (item: T) => void };
type Actions = { focusFolder: (path: string) => void; openFile: (path: string, opener: HTMLElement) => void; nameOf: (personaId: string) => string; checkerOf: (sites: readonly Site[]) => string };

function keyed<T>(parent: HTMLElement, make: () => Row<T>): (items: [string, T][]) => void {
  const rows = new Map<string, Row<T>>();
  return (items) => {
    const wanted = new Set(items.map(([key]) => key));
    for (const [key, row] of rows) {
      if (wanted.has(key)) continue;
      row.element.remove();
      rows.delete(key);
    }
    items.forEach(([key, item], index) => {
      let row = rows.get(key);
      if (row === undefined) rows.set(key, (row = make()));
      row.fill(item);
      if (parent.children[index] !== row.element) parent.insertBefore(row.element, parent.children[index] ?? null);
    });
  };
}

const say = (element: HTMLElement, text: string) => {
  if (element.textContent !== text) element.textContent = text;
};

const headed = (...columns: (string | [string, "num"])[]) =>
  h("thead", {}, h("tr", {}, ...columns.map((column) => (typeof column === "string" ? h("th", { scope: "col" }, column) : h("th", { scope: "col", class: column[1] }, column[0])))));

export function cityList(listing: HTMLElement, act: Actions): (city: City, cut: readonly string[]) => void {
  const cutNotes = h("div", { class: "city-notes" });
  const fileButton = (path: () => string, label: HTMLElement) => h("button", { type: "button", class: "quiet city-file-open", onclick: (event: Event) => act.openFile(path(), event.currentTarget as HTMLElement) }, label);

  const siteBody = h("tbody", {});
  const siteTable = h("table", { class: "city-table city-now" }, h("caption", {}, "Now building"), headed("File", "State", "Who"), siteBody);
  const showSites = keyed<Lotless>(siteBody, () => {
    const file = h("th", { scope: "row", class: "mono" });
    const state = h("td", {});
    const who = h("td", {});
    let path = "";
    let shownAs = "";
    return {
      element: h("tr", {}, file, state, who),
      fill(building) {
        path = pathOf(building);
        const task = building.unbuilt ? (building.sites.find((site) => site.taskId !== "")?.taskId ?? "") : "";
        const as = building.unbuilt ? `task ${task}` : "file";
        if (as !== shownAs) {
          shownAs = as;
          const name = h("bdi", {}, visible(path));
          file.replaceChildren(!building.unbuilt ? fileButton(() => path, name) : task === "" ? name : h("a", { href: hrefOf.task(task) }, name));
        }
        say(state, siteState(building.sites, act.checkerOf(building.sites)));
        say(who, sitePeople(building.sites, act.nameOf));
      },
    };
  });

  const caption = h("caption", {});
  const folderBody = h("tbody", {});
  const folders = () => [...folderBody.children].map((row) => row.querySelector("button") as HTMLButtonElement);
  const roving = (event: KeyboardEvent) => {
    const buttons = folders();
    const at = buttons.indexOf(event.target as HTMLButtonElement);
    if (at < 0) return;
    const to = event.key === "ArrowDown" ? at + 1 : event.key === "ArrowUp" ? at - 1 : event.key === "Home" ? 0 : event.key === "End" ? buttons.length - 1 : -1;
    if (to < 0 || to >= buttons.length) return;
    event.preventDefault();
    for (const button of buttons) button.tabIndex = -1;
    buttons[to].tabIndex = 0;
    buttons[to].focus();
  };
  const folderTable = h("table", { class: "city-table", onkeydown: roving as EventListener }, caption, headed("Folder", ["Files", "num"], ["Size", "num"], ["Changed lines", "num"], "Busiest files"), folderBody);
  const showFolders = keyed<{ district: District; best: Building[] }>(folderBody, () => {
    let path = "";
    const name = h("bdi", {});
    const button = h("button", { type: "button", class: "city-folder", tabindex: -1, onclick: () => act.focusFolder(path) }, name);
    const [files, size, churn] = [0, 1, 2].map(() => h("td", { class: "num" }));
    const top = h("ul", { class: "city-top" });
    const showTop = keyed<Building>(top, () => {
      let file = "";
      const label = h("bdi", {});
      const changed = h("span", {});
      return {
        element: h("li", { class: "mono" }, fileButton(() => file, label), changed),
        fill(building) {
          file = pathOf(building);
          say(label, visible(building.name));
          say(changed, building.churn > 0 ? ` ${building.churn}` : "");
        },
      };
    });
    return {
      element: h("tr", {}, h("th", { scope: "row" }, button), files, size, churn, h("td", {}, top)),
      fill({ district, best }) {
        path = district.path;
        say(name, visible(district.depth === 0 ? district.name : district.path));
        say(files, String(district.files));
        say(size, bytes(district.bytes));
        say(churn, String(district.churn));
        showTop(best.map((building) => [pathOf(building), building]));
      },
    };
  });

  const empty = emptyState({ icon: "footprint", title: "Nothing to draw", body: "The scan found no files in this project's roots." });

  function fill(city: City) {
    const sites = buildingRows(city);
    siteTable.hidden = sites.length === 0;
    showSites(sites.map((building) => [pathOf(building), building]));
    const rows = folderRows(city);
    folderTable.hidden = rows.length === 0;
    say(caption, `Folders of ${visible(city.name)}, busiest first. Changed lines count the last ${city.days} days.`);
    showFolders(rows.map((district) => [district.path, { district, best: topFiles(city, district, 3) }]));
    const buttons = folders();
    const roved = buttons.find((button) => button.tabIndex === 0) ?? buttons[0];
    for (const button of buttons) button.tabIndex = button === roved ? 0 : -1;
  }

  return (city, cut) => {
    if (city.buildings.length === 0) {
      if (empty.parentElement !== listing) listing.replaceChildren(empty);
      return;
    }
    const held = document.activeElement as HTMLElement | null;
    const at = held === null ? -1 : [...listing.querySelectorAll<HTMLElement>("button, a[href]")].indexOf(held);
    if (siteTable.parentElement !== listing) listing.replaceChildren(siteTable, cutNotes, folderTable);
    cutNotes.replaceChildren(...cut.map((root) => h("p", { class: "row-meta" }, `Only the first part of the changes in ${visible(root)} is listed.`)));
    cutNotes.hidden = cut.length === 0;
    fill(city);
    if (at < 0 || held === null || document.activeElement === held) return;
    const controls = listing.querySelectorAll<HTMLElement>("button, a[href]");
    (listing.contains(held) ? held : controls[Math.min(at, controls.length - 1)])?.focus({ preventScroll: true });
  };
}
