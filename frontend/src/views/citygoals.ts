import type { FlownGoal } from "../cityblimp.ts";
import { h } from "../dom.ts";
import { hrefOf } from "../router.ts";

export function goalLinks(id: string): { element: HTMLElement; show: (goals: readonly FlownGoal[]) => void } {
  const label = h("span", { id, class: "row-meta" }, "Running goals");
  const list = h("ul", {});
  const element = h("nav", { class: "city-goals", "aria-labelledby": id, hidden: true }, label, list);
  const rows = new Map<string, { row: HTMLElement; name: HTMLElement }>();
  const rowOf = (goal: FlownGoal) => {
    const known = rows.get(goal.id);
    if (known !== undefined) return known;
    const name = h("bdi", {});
    const made = { row: h("li", {}, h("a", { href: hrefOf.goal(goal.id) }, name)), name };
    rows.set(goal.id, made);
    return made;
  };
  return {
    element,
    show(goals) {
      element.hidden = goals.length === 0;
      for (const [goalId, { row }] of rows) {
        if (goals.some((goal) => goal.id === goalId)) continue;
        row.remove();
        rows.delete(goalId);
      }
      goals.forEach((goal, index) => {
        const { row, name } = rowOf(goal);
        if (name.textContent !== goal.name) name.textContent = goal.name;
        if (list.children[index] !== row) list.insertBefore(row, list.children[index] ?? null);
      });
    },
  };
}
