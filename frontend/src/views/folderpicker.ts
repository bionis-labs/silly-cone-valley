import { fetchFolders, inputMessage, type FileEntry, type FolderEntry, type FolderListing, type RootKind } from "../api.ts";
import type { DropItem } from "../dropmodel.ts";
import { attachLabel, countLine, fileWords, filesLine, folderWords, headingFor, itemOfEntry, itemOfFolder, kindNote, matching, type Search } from "../foldermodel.ts";
import { announce, bdi, h } from "../dom.ts";
import { sizeText } from "../dropmodel.ts";
import { visible } from "../format.ts";
import { pixelIcon } from "../pixelsvg.ts";

const SEARCH_DELAY_MS = 300;

export type Picked = Pick<FolderListing, "path" | "git" | "branch">;

let made = 0;

const nothingFound: Search = { query: "", searching: false, found: [], foundMore: false };

function describe(target: HTMLElement, id: string, on: boolean) {
  const tokens = (target.getAttribute("aria-describedby") ?? "").split(" ").filter((token) => token !== "" && token !== id);
  if (on) tokens.push(id);
  if (tokens.length === 0) target.removeAttribute("aria-describedby");
  else target.setAttribute("aria-describedby", tokens.join(" "));
}

function moveAmong(buttons: HTMLButtonElement[], key: string): boolean {
  const at = buttons.indexOf(document.activeElement as HTMLButtonElement);
  if (at < 0 || (key !== "ArrowDown" && key !== "ArrowUp")) return false;
  buttons[Math.max(0, Math.min(buttons.length - 1, at + (key === "ArrowDown" ? 1 : -1)))].focus();
  return true;
}

type Chosen = { folder: Picked | null; items: DropItem[] };

export async function openFolderPicker(start: string, kind: RootKind, opener: HTMLElement): Promise<Picked | null> {
  return (await runPicker(start, kind, opener, false)).folder;
}

export async function openFilePicker(start: string, opener: HTMLElement, one = false): Promise<DropItem[] | null> {
  const { items } = await runPicker(start, "folder", opener, true, one);
  return items.length === 0 ? null : items;
}

function runPicker(start: string, kind: RootKind, opener: HTMLElement, files: boolean, one = false): Promise<Chosen> {
  return new Promise((resolve) => {
    const key = `folders-${++made}`;
    let listing: FolderListing | null = null;
    let search: Search = nothingFound;
    let hidden = false;
    let asked = 0;
    let timer = 0;
    let picked: Picked | null = null;
    let items: DropItem[] = [];
    const selected = new Map<string, FileEntry>();
    let fileRows: Array<[HTMLButtonElement, FileEntry]> = [];

    const heading = h("h2", { id: `${key}-h`, tabindex: "-1" }, files ? (one ? fileWords.headingOne : fileWords.heading) : headingFor(kind));
    const crumbs = h("ol", {});
    const home = h("button", { type: "button" }, folderWords.home);
    const up = h("button", { type: "button" }, folderWords.up);
    const find = h("input", { id: `${key}-find`, type: "search", autocomplete: "off", spellcheck: false });
    const showHidden = h("input", { id: `${key}-hidden`, type: "checkbox" });
    const note = h("p", { class: "hint", id: `${key}-note`, hidden: true });
    const hereHeading = h("h3", { id: `${key}-here`, hidden: true }, folderWords.here);
    const hereList = h("ul", { class: "folder-list", "aria-labelledby": hereHeading.id });
    const filesHeading = h("h3", { id: `${key}-files`, hidden: true }, fileWords.files);
    const fileList = h("ul", { class: "folder-list", "aria-labelledby": filesHeading.id });
    const belowHeading = h("h3", { id: `${key}-below` }, folderWords.below);
    const belowList = h("ul", { class: "folder-list", "aria-labelledby": belowHeading.id });
    const below = h("div", { hidden: true }, belowHeading, belowList);
    const lists = h("div", { class: "folder-lists" }, hereHeading, hereList, files ? filesHeading : null, files ? fileList : null, below);
    const status = h("p", { class: "hint folder-status", role: "status" });
    const problem = h("p", { class: "field-error", role: "alert", hidden: true });
    const cancel = h("button", { type: "button", class: "quiet" }, folderWords.cancel);
    const choose = h("button", { type: "button", class: "primary", disabled: true }, files ? (one ? fileWords.chooseOne : attachLabel(0)) : folderWords.choose);
    const attachFolder = files && !one ? h("button", { type: "button" }, fileWords.attachFolder) : null;
    const trail = h("nav", { class: "folder-crumbs", "aria-label": folderWords.path }, crumbs);
    const dialog = h(
      "dialog",
      { class: "move-dialog folder-dialog", "aria-labelledby": heading.id },
      heading,
      trail,
      h("div", { class: "folder-tools" }, home, up),
      h("div", {}, h("label", { class: "field-label", for: find.id }, files ? fileWords.find : folderWords.find), find),
      h("label", { class: "choice", for: showHidden.id }, showHidden, files ? fileWords.hidden : folderWords.hidden),
      note,
      lists,
      status,
      problem,
      h("div", { class: "actions" }, choose, attachFolder, cancel),
    );

    function say(text: string) {
      problem.textContent = text;
      problem.hidden = text === "";
    }

    function entryNode(entry: FolderEntry): HTMLLIElement {
      const name = visible(entry.name);
      const within = visible(entry.within ?? "");
      const button = h(
        "button",
        { type: "button", class: "folder-entry" },
        pixelIcon("projects"),
        h("span", { class: "folder-name", title: name }, bdi(name)),
        entry.git ? h("span", { class: "chip folder-git", "aria-hidden": "true" }, folderWords.gitMark) : null,
        entry.git ? h("span", { class: "visually-hidden" }, folderWords.gitName) : null,
        within === "" ? null : h("span", { class: "folder-within", title: within }, h("span", { class: "visually-hidden" }, ", "), "in ", bdi(within)),
      );
      button.addEventListener("click", () => go(entry.path));
      return h("li", {}, button);
    }

    function paintFile(button: HTMLButtonElement, file: FileEntry) {
      const on = selected.has(file.path);
      button.setAttribute("aria-pressed", String(on));
      button.firstElementChild?.replaceWith(pixelIcon(on ? "check" : "kindDocument"));
    }

    function fileNode(file: FileEntry): HTMLLIElement {
      const name = visible(file.name);
      const button = h("button", { type: "button", class: "folder-entry file-entry", "aria-pressed": "false" }, pixelIcon("kindDocument"), h("span", { class: "folder-name", title: name }, bdi(name)), h("span", { class: "folder-within" }, h("span", { class: "visually-hidden" }, ", "), sizeText(file.size)));
      button.addEventListener("click", () => {
        if (one) {
          selected.clear();
          selected.set(file.path, file);
          for (const [row, entry] of fileRows) paintFile(row, entry);
        } else {
          if (selected.has(file.path)) selected.delete(file.path);
          else selected.set(file.path, file);
          paintFile(button, file);
        }
        paintChoose();
      });
      fileRows.push([button, file]);
      paintFile(button, file);
      return h("li", {}, button);
    }

    function paintChoose() {
      choose.textContent = one ? fileWords.chooseOne : attachLabel(selected.size);
      choose.disabled = selected.size === 0;
    }

    function crumbNode(crumb: FolderListing["crumbs"][number], last: boolean): HTMLLIElement {
      const label = bdi(visible(crumb.name));
      if (last) return h("li", {}, h("span", { "aria-current": "location" }, label));
      const button = h("button", { type: "button", class: "folder-crumb" }, label);
      button.addEventListener("click", () => go(crumb.path));
      return h("li", {}, button);
    }

    function render() {
      if (listing === null) return;
      const current = listing;
      crumbs.replaceChildren(...current.crumbs.map((crumb, i) => crumbNode(crumb, i === current.crumbs.length - 1)));
      trail.scrollLeft = trail.scrollWidth;
      up.disabled = current.parent === "";
      const searching = search.query.trim() !== "";
      const here = matching(current.entries, search.query);
      hereHeading.hidden = !searching || here.length === 0;
      hereList.replaceChildren(...here.map(entryNode));
      below.hidden = !searching;
      belowList.replaceChildren(...search.found.map(entryNode));
      if (files) {
        fileRows = [];
        fileList.replaceChildren(...current.files.map(fileNode));
        filesHeading.hidden = current.files.length === 0;
        paintChoose();
        return;
      }
      const facts = kindNote(kind, current, "");
      note.textContent = facts.text;
      note.hidden = facts.text === "";
      describe(choose, note.id, !note.hidden);
      choose.disabled = false;
    }

    function settleFocus() {
      const active = document.activeElement as HTMLElement | null;
      if (active !== null && active.isConnected && dialog.contains(active) && !(active as HTMLButtonElement).disabled) return;
      (lists.querySelector<HTMLButtonElement>("button") ?? heading).focus();
    }

    async function load(path: string, keepProblem = false) {
      const mine = ++asked;
      window.clearTimeout(timer);
      lists.setAttribute("aria-busy", "true");
      try {
        const next = await fetchFolders(path, search.query.trim(), hidden, files);
        if (mine !== asked) return;
        listing = next;
        search = { ...search, searching: false, found: next.found, foundMore: next.found_more };
        if (!keepProblem) say("");
        render();
        status.textContent = files ? filesLine(next, search) : countLine(next, search);
        settleFocus();
      } catch (error) {
        if (mine !== asked) return;
        say(visible(inputMessage(error)));
        if (listing === null && path !== "") return void load("", true);
        settleFocus();
      } finally {
        if (mine === asked) lists.removeAttribute("aria-busy");
      }
    }

    function go(path: string) {
      find.value = "";
      search = nothingFound;
      void load(path);
    }

    find.addEventListener("input", () => {
      const query = find.value;
      search = { query, searching: query.trim() !== "", found: [], foundMore: false };
      render();
      window.clearTimeout(timer);
      if (listing === null) return;
      if (!search.searching) {
        status.textContent = files ? filesLine(listing, search) : countLine(listing, search);
        return;
      }
      const at = listing.path;
      timer = window.setTimeout(() => void load(at), SEARCH_DELAY_MS);
    });
    find.addEventListener("keydown", (event) => {
      const first = lists.querySelector<HTMLButtonElement>("button");
      if ((event as KeyboardEvent).key !== "ArrowDown" || first === null) return;
      event.preventDefault();
      first.focus();
    });
    lists.addEventListener("keydown", (event) => {
      if (moveAmong([...lists.querySelectorAll<HTMLButtonElement>("button")], (event as KeyboardEvent).key)) event.preventDefault();
    });
    showHidden.addEventListener("change", () => {
      hidden = showHidden.checked;
      void load(listing?.path ?? start);
    });
    home.addEventListener("click", () => go(""));
    up.addEventListener("click", () => {
      if (listing !== null && listing.parent !== "") go(listing.parent);
    });
    cancel.addEventListener("click", () => dialog.close());
    choose.addEventListener("click", () => {
      if (listing === null) return;
      if (files) items = [...selected.values()].map(itemOfEntry);
      else picked = { path: listing.path, git: listing.git, branch: listing.branch };
      dialog.close();
    });
    attachFolder?.addEventListener("click", () => {
      if (listing === null) return;
      items = [...[...selected.values()].map(itemOfEntry), itemOfFolder(listing)];
      dialog.close();
    });
    dialog.addEventListener("close", () => {
      window.clearTimeout(timer);
      asked++;
      dialog.remove();
      resolve({ folder: picked, items });
      window.setTimeout(() => opener.focus(), 0);
    });

    document.body.append(dialog);
    dialog.showModal();
    const touch = window.matchMedia?.("(pointer: coarse)")?.matches ?? false;
    (files || touch ? heading : find).focus();
    void load(start);
  });
}

export function folderField(input: HTMLInputElement, kind: () => RootKind, branch: HTMLInputElement): HTMLElement {
  const browse = h("button", { type: "button", class: "folder-browse", "aria-haspopup": "dialog" }, folderWords.browse);
  const text = h("span", { id: `${input.id}-folder-note` });
  const use = h("button", { type: "button", class: "folder-use", hidden: true });
  const note = h("p", { class: "hint folder-note", hidden: true }, text, use);
  const field = h("div", { class: "folder-field" }, h("div", { class: "folder-row" }, input, browse), note);
  let facts: Picked | null = null;
  let watching = false;

  function paint() {
    const shown = facts !== null && input.value.trim() === facts.path ? kindNote(kind(), facts, branch.value) : { text: "", branch: null };
    text.textContent = shown.text;
    use.hidden = shown.branch === null;
    use.textContent = shown.branch === null ? "" : `Use ${visible(shown.branch)}`;
    use.dataset.branch = shown.branch ?? "";
    note.hidden = shown.text === "";
    describe(input, text.id, !note.hidden);
  }

  input.addEventListener("input", paint);
  use.addEventListener("click", () => {
    const name = use.dataset.branch ?? "";
    if (name === "") return;
    branch.value = name;
    branch.dispatchEvent(new Event("change", { bubbles: true }));
    paint();
    branch.focus();
    announce(`Tasks start from ${visible(name)}.`);
  });
  browse.addEventListener("click", async () => {
    if (!watching && field.parentElement !== null) {
      field.parentElement.addEventListener("change", paint);
      watching = true;
    }
    const chosen = await openFolderPicker(input.value.trim(), kind(), browse);
    if (chosen === null) return;
    facts = chosen;
    input.value = chosen.path;
    input.dispatchEvent(new Event("change", { bubbles: true }));
    paint();
    announce([`Chose ${visible(chosen.path)}.`, text.textContent ?? ""].filter((part) => part !== "").join(" "));
  });
  return field;
}
