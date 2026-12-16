import { h } from "./dom.ts";
import { pixelIcon } from "./pixelsvg.ts";
import { edge, entriesOf, match, place, step, type Entry } from "./selectboxmodel.ts";

const TYPING_MS = 700;
const OPENERS = new Set(["Enter", " ", "ArrowDown", "ArrowUp"]);

type Open = { select: HTMLSelectElement; list: HTMLElement; entries: Entry[]; active: number; typed: string; typedAt: number; close: (restore: boolean) => void };

const plainSelect = (target: EventTarget | null): HTMLSelectElement | null => {
  const select = (target as Element | null)?.closest?.("select");
  return select instanceof HTMLSelectElement && !select.multiple && select.size <= 1 && !select.disabled ? select : null;
};

export function installSelectBoxes(doc: Document) {
  let current: Open | null = null;
  let serial = 0;

  const paint = (box: Open) => {
    const id = box.list.id;
    for (const node of box.list.querySelectorAll<HTMLElement>("[role=option]")) {
      const active = Number(node.dataset.index) === box.active;
      if (active) node.dataset.active = "";
      else delete node.dataset.active;
      if (active) {
        box.select.setAttribute("aria-activedescendant", `${id}-${node.dataset.index}`);
        node.scrollIntoView({ block: "nearest" });
      }
    }
  };

  const choose = (box: Open, index: number) => {
    const entry = box.entries[index];
    if (entry === undefined || entry.disabled) return;
    const changed = box.select.selectedIndex !== index;
    box.close(true);
    if (!changed) return;
    box.select.selectedIndex = index;
    box.select.dispatchEvent(new Event("input", { bubbles: true }));
    box.select.dispatchEvent(new Event("change", { bubbles: true }));
  };

  const open = (select: HTMLSelectElement) => {
    current?.close(false);
    serial += 1;
    const id = `selectbox-${serial}`;
    const entries = entriesOf(select);
    if (entries.length === 0) return;
    let lastGroup: string | null = null;
    const rows = entries.flatMap((entry) => {
      const heading = entry.group !== null && entry.group !== lastGroup ? [h("div", { class: "selectbox-group", role: "presentation" }, entry.group)] : [];
      lastGroup = entry.group;
      const option = h(
        "div",
        { class: "selectbox-option", role: "option", id: `${id}-${entry.index}`, "data-index": String(entry.index), "aria-selected": String(entry.index === select.selectedIndex), "aria-disabled": entry.disabled ? "true" : undefined, "data-grouped": entry.group === null ? undefined : "" },
        entry.index === select.selectedIndex ? pixelIcon("check") : null,
        h("span", {}, entry.label),
      );
      return [...heading, option];
    });
    const list = h("div", { class: "selectbox", role: "listbox", id, "aria-label": select.labels?.[0]?.textContent ?? select.getAttribute("aria-label") ?? "" }, ...rows);
    (select.closest("dialog") ?? doc.body).append(list);

    const rect = select.getBoundingClientRect();
    const placed = place({ top: rect.top, bottom: rect.bottom, left: rect.left, width: rect.width }, list.scrollHeight, { width: doc.documentElement.clientWidth, height: doc.documentElement.clientHeight });
    list.style.top = `${placed.top}px`;
    list.style.left = `${placed.left}px`;
    list.style.minWidth = `${placed.minWidth}px`;
    list.style.maxHeight = `${placed.maxHeight}px`;
    list.dataset.above = String(placed.above);

    const box: Open = {
      select,
      list,
      entries,
      active: entries[select.selectedIndex]?.disabled === false ? select.selectedIndex : edge(entries, false),
      typed: "",
      typedAt: 0,
      close: (restore) => {
        if (current !== box) return;
        current = null;
        list.remove();
        select.setAttribute("aria-expanded", "false");
        select.removeAttribute("aria-activedescendant");
        select.removeAttribute("aria-controls");
        if (restore) select.focus({ preventScroll: true });
      },
    };
    current = box;
    select.setAttribute("aria-expanded", "true");
    select.setAttribute("aria-controls", id);
    list.addEventListener("mousedown", (event) => event.preventDefault());
    list.addEventListener("mousemove", (event) => {
      const option = (event.target as Element).closest<HTMLElement>("[role=option]");
      const index = option === null ? -1 : Number(option.dataset.index);
      if (index >= 0 && !entries[index]?.disabled && index !== box.active) {
        box.active = index;
        paint(box);
      }
    });
    list.addEventListener("click", (event) => {
      const option = (event.target as Element).closest<HTMLElement>("[role=option]");
      if (option !== null) choose(box, Number(option.dataset.index));
    });
    paint(box);
  };

  doc.addEventListener(
    "mousedown",
    (event) => {
      const select = plainSelect(event.target);
      if (event.button !== 0) return;
      if (select === null) {
        if (current !== null && !current.list.contains(event.target as Node)) current.close(false);
        return;
      }
      event.preventDefault();
      select.focus({ preventScroll: true });
      if (current?.select === select) current.close(false);
      else open(select);
    },
    true,
  );

  doc.addEventListener(
    "keydown",
    (event) => {
      if (event.isComposing) return;
      const box = current;
      if (box === null) {
        const select = plainSelect(event.target);
        if (select !== null && OPENERS.has(event.key) && !event.ctrlKey && !event.metaKey) {
          event.preventDefault();
          open(select);
        }
        return;
      }
      if (event.key === "Tab") return box.close(false);
      event.stopPropagation();
      if (event.key === "Escape") {
        event.preventDefault();
        box.close(true);
        return;
      }
      if (event.key === "Enter" || (event.key === " " && box.typed === "")) {
        event.preventDefault();
        choose(box, box.active);
        return;
      }
      const target = event.key === "ArrowDown" ? step(box.entries, box.active, 1) : event.key === "ArrowUp" ? step(box.entries, box.active, -1) : event.key === "Home" ? edge(box.entries, false) : event.key === "End" ? edge(box.entries, true) : null;
      if (target !== null) {
        event.preventDefault();
        if (target >= 0) box.active = target;
        paint(box);
        return;
      }
      if (event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) type(box, event.key, event);
    },
    true,
  );

  const type = (box: Open, letter: string, event: KeyboardEvent) => {
    event.preventDefault();
    const now = event.timeStamp;
    box.typed = now - box.typedAt > TYPING_MS ? letter : box.typed + letter;
    box.typedAt = now;
    const found = match(box.entries, box.typed, box.active);
    if (found >= 0) {
      box.active = found;
      paint(box);
    }
  };

  const away = (event: Event) => {
    if (current !== null && !current.list.contains(event.target as Node)) current.close(false);
  };
  doc.addEventListener("scroll", away, true);
  doc.defaultView?.addEventListener("resize", () => current?.close(false));
  doc.addEventListener("focusout", (event) => {
    if (current !== null && event.target === current.select) current.close(false);
  });
}
