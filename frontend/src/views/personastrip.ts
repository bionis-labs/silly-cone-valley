import type { Persona, Task } from "../api.ts";
import { personaBust } from "../bust.ts";
import { h } from "../dom.ts";
import { dropVerdict } from "../personadrop.ts";
import type { Store } from "../store.ts";
import { personaBusy } from "./shared.ts";

export type StripHooks = { pick: (personaId: string) => void; active: () => string; start: (task: Task, persona: Persona) => Promise<void>; say: (text: string) => void };

const SLOP = 5;

const taskUnder = (store: Store, x: number, y: number): { task: Task; item: Element } | null => {
  const item = document.elementFromPoint(x, y)?.closest(".board-card") ?? null;
  const id = item?.querySelector("a.task-card")?.id.slice("card-".length);
  const task = id === undefined ? undefined : store.taskById(id);
  return item === null || task === undefined ? null : { task, item };
};

export function createPersonaStrip(store: Store, hooks: StripHooks) {
  const list = h("ul", { class: "strip-people", "aria-label": "People" });
  const node = h(
    "section",
    { class: "persona-strip", "aria-label": "People you can hand a task to" },
    list,
  );

  let dragged = false;

  function begin(event: PointerEvent, persona: Persona, source: HTMLElement) {
    if (event.button !== 0 || event.pointerType === "touch") return;
    const from = { x: event.clientX, y: event.clientY };
    let ghost: HTMLElement | null = null;
    let over: Element | null = null;
    const mark = (item: Element | null, value: string | null) => {
      if (over !== null && over !== item) over.removeAttribute("data-drop");
      if (item !== null) value === null ? item.removeAttribute("data-drop") : item.setAttribute("data-drop", value);
      over = value === null ? null : item;
    };
    const move = (next: PointerEvent) => {
      if (ghost === null) {
        if (Math.hypot(next.clientX - from.x, next.clientY - from.y) < SLOP) return;
        ghost = source.cloneNode(true) as HTMLElement;
        ghost.className = "strip-ghost";
        document.body.append(ghost);
        source.setAttribute("data-lifted", "true");
      }
      ghost.style.transform = `translate(${next.clientX + 8}px, ${next.clientY + 8}px)`;
      const found = taskUnder(store, next.clientX, next.clientY);
      mark(found?.item ?? null, found === null ? null : dropVerdict(found.task, persona, personaBusy(store, persona.id)).ok ? "ok" : "no");
    };
    const finish = (next: PointerEvent | null) => {
      document.removeEventListener("pointermove", move);
      document.removeEventListener("pointerup", up);
      document.removeEventListener("pointercancel", cancel);
      document.removeEventListener("keydown", key);
      ghost?.remove();
      source.removeAttribute("data-lifted");
      mark(null, null);
      if (ghost !== null) {
        dragged = true;
        window.setTimeout(() => void (dragged = false), 0);
      }
      if (ghost === null || next === null) return;
      const found = taskUnder(store, next.clientX, next.clientY);
      if (found === null) return;
      const verdict = dropVerdict(found.task, persona, personaBusy(store, persona.id));
      if (verdict.ok) void hooks.start(found.task, persona);
      else hooks.say(verdict.reason);
    };
    const up = (next: PointerEvent) => finish(next);
    const cancel = () => finish(null);
    const key = (next: KeyboardEvent) => {
      if (next.key === "Escape") finish(null);
    };
    document.addEventListener("pointermove", move);
    document.addEventListener("pointerup", up);
    document.addEventListener("pointercancel", cancel);
    document.addEventListener("keydown", key);
  }

  function update() {
    const people = store.roster;
    node.hidden = people.length === 0 || store.tasks.length === 0;
    list.replaceChildren(
      ...people.map((persona) => {
        const busy = personaBusy(store, persona.id);
        const item = h(
          "button",
          { type: "button", class: "strip-person", "data-busy": String(busy), "aria-pressed": String(hooks.active() === persona.id) },
          personaBust(store.bustOf(persona.id), "sm", busy ? "working" : "idle"),
          h("span", { class: "strip-name" }, persona.name),
          h("span", { class: "row-meta" }, busy ? "working" : persona.role),
        );
        item.addEventListener("pointerdown", (event) => begin(event, persona, item));
        item.addEventListener("click", () => {
          if (!dragged) hooks.pick(persona.id);
        });
        item.addEventListener("dragstart", (event) => event.preventDefault());
        return h("li", {}, item);
      }),
    );
  }

  return { node, update };
}
