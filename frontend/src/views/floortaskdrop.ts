import type { Persona, Task } from "../api.ts";
import { legalMoves } from "../board.ts";
import { h } from "../dom.ts";
import { dropVerdict } from "../personadrop.ts";
import type { Store } from "../store.ts";
import { personaBusy } from "./shared.ts";

export type DropZone = { move: (px: { x: number; y: number }, personaId: string) => void; release: (px: { x: number; y: number }, personaId: string) => boolean; leave: () => void };

export type TaskDropEnv = {
  wall: () => HTMLElement | null;
  origin: () => { x: number; y: number };
  start: (task: Task, persona: Persona) => Promise<void>;
  say: (text: string) => void;
};

const ROWS = 8;
const NEAR = 10;

type Rect = { left: number; right: number; top: number; bottom: number };

const rectOf = (node: HTMLElement | null): Rect | null => {
  const box = node?.getBoundingClientRect?.();
  return box === undefined ? null : { left: box.left, right: box.right, top: box.top, bottom: box.bottom };
};

const within = (rect: Rect | null, x: number, y: number, slack = 0): boolean => rect !== null && x >= rect.left - slack && x <= rect.right + slack && y >= rect.top - slack && y <= rect.bottom + slack;

export function createTaskDrop(store: Store, env: TaskDropEnv) {
  const element = h("div", { class: "floor-taskdrop", "aria-hidden": "true", hidden: true });
  let shown: { personaId: string; rows: { node: HTMLElement; task: Task; reason: string | null }[] } | null = null;
  let over: number | null = null;

  function close() {
    element.hidden = true;
    shown = null;
    over = null;
  }

  function open(persona: Persona, stage: Rect | null) {
    const startable = store.tasks.filter((task) => legalMoves(task).has("start"));
    const rows = startable.slice(0, ROWS).map((task) => {
      const verdict = dropVerdict(task, persona, personaBusy(store, persona.id));
      const reason = verdict.ok ? null : verdict.reason;
      const node = h("div", { class: "floor-taskdrop-row", "data-ok": String(verdict.ok) }, h("strong", {}, task.title), h("span", { class: "row-meta" }, reason ?? store.projectNameOf(task.project_id)));
      return { node, task, reason };
    });
    element.replaceChildren(
      h("p", { class: "floor-taskdrop-head" }, startable.length === 0 ? "No task is ready to start." : `Start a task with ${persona.name}`),
      ...rows.map((row) => row.node),
      ...(startable.length > ROWS ? [h("p", { class: "row-meta" }, `and ${startable.length - ROWS} more on the Board`)] : []),
    );
    shown = { personaId: persona.id, rows };
    element.hidden = false;
    const wall = rectOf(env.wall());
    const origin = env.origin();
    if (wall !== null) {
      const left = Math.max(4, Math.min(wall.left - origin.x, (stage?.right ?? 1000) - origin.x - element.offsetWidth - 4));
      element.style.transform = `translate(${left.toFixed(1)}px, ${(wall.bottom - origin.y + 4).toFixed(1)}px)`;
    }
  }

  function track(px: { x: number; y: number }, personaId: string) {
    const origin = env.origin();
    const x = px.x + origin.x;
    const y = px.y + origin.y;
    const persona = store.roster.find((candidate) => candidate.id === personaId);
    const near = persona !== undefined && (within(rectOf(env.wall()), x, y, NEAR) || (shown !== null && within(rectOf(element), x, y, NEAR)));
    if (!near) return close();
    if (shown === null || shown.personaId !== personaId) open(persona, null);
    over = null;
    shown?.rows.forEach((row, index) => {
      const hit = within(rectOf(row.node), x, y);
      if (hit) over = index;
      row.node.setAttribute("data-over", String(hit));
    });
  }

  return {
    element,
    zone: {
      move: track,
      release(px, personaId) {
        track(px, personaId);
        const row = over === null || shown === null ? null : shown.rows[over];
        const persona = store.roster.find((candidate) => candidate.id === personaId);
        close();
        if (row === null || persona === undefined) return false;
        if (row.reason !== null) env.say(row.reason);
        else void env.start(row.task, persona);
        return true;
      },
      leave: close,
    } satisfies DropZone,
  };
}
