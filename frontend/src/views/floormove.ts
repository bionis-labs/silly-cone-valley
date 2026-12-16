import { bdi, h, keepFocus } from "../dom.ts";
import { menuLabel, menuOf, moveOf, type DeskTarget, type Mover } from "../deskmove.ts";
import type { DeskActions } from "./deskactions.ts";

export type MoveModel = { mover: Mover; targets: DeskTarget[] };

export type MoveMenu = { element: HTMLElement; render: (model: MoveModel | null) => void; focus: () => boolean; stop: () => void };

export function createMoveMenu(actions: DeskActions): MoveMenu {
  const element = h("div", { class: "floor-move", hidden: true });
  let model: MoveModel | null = null;
  let chosen = "";
  let failure = "";
  let shown = "";
  const select = (): (HTMLElement & { value: string; disabled: boolean }) | null => (element.querySelector("select") as never) ?? null;

  function focusSelect() {
    select()?.focus({ preventScroll: false });
  }

  function targetOf(): DeskTarget | undefined {
    return model?.targets.find((target) => target.desk.id === chosen);
  }

  async function go(target: DeskTarget) {
    if (model === null) return;
    const mover = model.mover;
    const move = moveOf(mover, target);
    if (move === null) return;
    failure = "";
    const outcome = await actions.run(move);
    if (model?.mover.id !== mover.id) return;
    if (outcome.done) chosen = "";
    else failure = outcome.sentence;
    draw(true);
    focusSelect();
  }

  function draw(force = false) {
    if (model === null || !actions.allowed("set")) {
      element.hidden = true;
      shown = "";
      return;
    }
    const { mover, targets } = model;
    const busy = actions.busy(mover.id);
    const menu = menuOf(targets, mover);
    const key = JSON.stringify([mover, targets.map((target) => [target.desk.id, target.verdict, target.holder?.name ?? ""]), busy, failure]);
    if (key === shown && !force) return;
    shown = key;
    element.hidden = false;
    const describedBy = menu.note !== "" ? "move-note" : failure !== "" ? "move-error" : undefined;
    const field = h("select", { id: "move-select", "aria-describedby": describedBy }, h("option", { value: "" }, "Choose a desk"));
    const optionsOf = (label: string, list: DeskTarget[]) => (list.length === 0 ? null : h("optgroup", { label }, ...list.map((target) => h("option", { value: target.desk.id }, menuLabel(target)))));
    for (const group of [optionsOf("Free desks", menu.free), optionsOf("Swap with", menu.swap)]) if (group !== null) field.append(group);
    field.disabled = busy || menu.note !== "";
    const go1 = h("button", { type: "button", id: "move-go" }, busy ? "Moving…" : "Move");
    go1.disabled = busy || menu.note !== "" || targetOf() === undefined;
    field.addEventListener("change", () => {
      chosen = field.value;
      go1.disabled = targetOf() === undefined;
      if (failure === "") return;
      failure = "";
      draw(true);
      focusSelect();
    });
    go1.addEventListener("click", () => {
      const target = targetOf();
      if (target !== undefined) void go(target);
    });
    const empty = menu.free.length === 0 && menu.swap.length === 0 && menu.note === "";
    const nodes: (HTMLElement | null)[] = [
      h("label", { for: "move-select", class: "floor-move-label" }, "Move to desk"),
      h("div", { class: "floor-move-row" }, field, go1),
      menu.note === "" ? null : h("p", { class: "hint", id: "move-note" }, bdi(menu.note)),
      empty ? h("p", { class: "hint" }, "There is no other desk to move to.") : null,
      failure === "" ? null : h("p", { class: "field-error", id: "move-error" }, failure),
    ];
    keepFocus(element, () => element.replaceChildren(...nodes.filter((node): node is HTMLElement => node !== null)));
    field.value = chosen;
  }

  const stop = actions.subscribe(() => draw());

  return {
    element,
    render(next) {
      if (next?.mover.id !== model?.mover.id) {
        chosen = "";
        failure = "";
      }
      model = next;
      if (targetOf() === undefined) chosen = "";
      draw();
    },
    focus() {
      const field = select();
      if (field === null || field.disabled) return false;
      field.focus();
      return true;
    },
    stop,
  };
}
