import { h } from "../dom.ts";
import { deskPlace, hostKeeps, liftedLine, moveOf, seatedMover, stayLine, targetsOf, type DeskTarget, type Move, type Mover } from "../deskmove.ts";
import type { FloorView } from "../floormodel.ts";
import type { Waypoint } from "../floorpath.ts";
import { deskAt, deskCentre, deskCorners, GRAB_SLOP, groundUnder, HOLD_MS, HOLD_SLOP, unproject } from "../floorgrab.ts";
import { downLine, type Visit } from "../floordrop.ts";
import { landsAt } from "../floorhand.ts";
import { seatTarget } from "../floorwalker.ts";
import { clamp } from "../colour.ts";
import { project, type Carried, type Layout } from "../floorscene.ts";
import type { Pack } from "../pack.ts";
import type { Look } from "../voxel.js";
import { refusalNode } from "./deskconfirm.ts";
import type { DeskActions } from "./deskactions.ts";
import type { Holding } from "./floorcursor.ts";
import type { DropZone } from "./floortaskdrop.ts";

export type Press = { clientX: number; clientY: number; pointerId: number; pointerType?: string; buttons?: number };

export type DragHost = {
  readonly element: HTMLElement;
  pack: Pack;
  actions: DeskActions;
  later: (ms: number, run: () => void) => () => void;
  clock: () => number;
  origin: () => { x: number; y: number };
  open: () => boolean;
  view: () => FloorView | null;
  layout: () => Layout | null;
  falling: (id: string) => boolean;
  landing: (ground: Waypoint) => Waypoint | null;
  visiting: (personaId: string, ground: Waypoint) => Visit | null;
  visit: (personaId: string, spot: Visit["spot"]) => void;
  spot: (id: string) => Waypoint | null;
  tag: (id: string) => HTMLElement | undefined;
  select: (id: string) => void;
  carried: (list: Carried[], released: { id: string; pos: Waypoint; standing?: boolean }[]) => void;
  dropped: (holding: Holding, to: Waypoint) => void;
  lifted: () => void;
  say: (text: string) => void;
  touch: (guarded: boolean) => void;
  zone?: DropZone;
};

export type Drag = {
  nodes: { marks: HTMLElement; hint: HTMLElement; notes: HTMLElement };
  press: (id: string, source: Source, event: Press) => boolean;
  move: (event: Press) => void;
  release: (event: Press) => void;
  abort: (event: Press) => void;
  escape: () => boolean;
  swallowClick: () => boolean;
  lifted: () => boolean;
  held: () => Holding | null;
  viewChanged: (view: FloorView) => void;
  placed: (layout: Layout) => void;
  stop: () => void;
};

type Source = "figure" | "tag";
type Pending = Start & { source: Source; mover: Mover; look: Look; cancelHold: () => void };
type Session = { source: Source; mover: Mover; look: Look; id: number; targets: DeskTarget[]; over: DeskTarget | null; floor: Waypoint | null; visit: Visit | null; pos: Waypoint; px: { x: number; y: number }; from: Waypoint | null; home: Waypoint | null; at: number };
type Standing = { look: Look; pos: Waypoint };
type Note = { node: HTMLElement; mover: Mover; at: DeskTarget };

export type Start = { id: number; x0: number; y0: number; x: number; y: number; touch: boolean };

export const startOf = (event: Press): Start => ({ id: event.pointerId, x0: event.clientX, y0: event.clientY, x: event.clientX, y: event.clientY, touch: event.pointerType === "touch" });

export function advanceStart(start: Start, event: Press): "lift" | "drop" | "wait" {
  if (event.buttons === 0) return "drop";
  const away = Math.hypot(event.clientX - start.x0, event.clientY - start.y0);
  if (!start.touch) return away > GRAB_SLOP ? "lift" : "wait";
  if (away > HOLD_SLOP) return "drop";
  start.x = event.clientX;
  start.y = event.clientY;
  return "wait";
}

const SVG_NS = "http://www.w3.org/2000/svg";

function svg(tag: string, attributes: Record<string, string> = {}, ...children: Element[]): SVGElement {
  const node = document.createElementNS(SVG_NS, tag);
  for (const [name, value] of Object.entries(attributes)) node.setAttribute(name, value);
  node.append(...children);
  return node;
}

const glyphs: Record<DeskTarget["verdict"], string> = { free: "+", swap: "⇄", blocked: "×", here: "Here" };

const pointsOf = (corners: [number, number][]): string => corners.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(" ");

const holdingOf = (session: Session): Holding => ({ personaId: session.mover.id, look: session.look, px: session.px, from: session.from, at: session.at, lands: landsAt(session.over, session.home, session.floor), home: session.home });

export function createDrag(host: DragHost): Drag {
  const marks = svg("svg", { class: "floor-marks", "aria-hidden": "true", focusable: "false", "data-active": "false" }) as unknown as HTMLElement;
  const hint = h("div", { class: "floor-drop-hint", "aria-hidden": "true", hidden: true });
  const noteHost = h("div", { class: "floor-drop-notes" });
  let pending: Pending | null = null;
  let session: Session | null = null;
  let note: Note | null = null;
  const standing = new Map<string, Standing>();
  let markNodes = new Map<string, { group: SVGElement; edge: SVGElement; halo: SVGElement; text: SVGElement }>();
  let guard = false;
  let cancelGuard: () => void = () => {};
  let marked: DeskTarget[] = [];
  let stopped = false;

  const carriedList = (): Carried[] => [
    ...(session === null ? [] : [{ personaId: session.mover.id, look: session.look, pos: session.pos, hidden: true }]),
    ...[...standing].map(([personaId, entry]) => ({ personaId, look: entry.look, pos: entry.pos, hidden: false })),
  ];

  const emit = (released: { id: string; pos: Waypoint; standing?: boolean }[] = []) => host.carried(carriedList(), released);

  const stagePoint = (event: Press) => {
    const origin = host.origin();
    return { x: event.clientX - origin.x, y: event.clientY - origin.y };
  };

  function clearPending() {
    pending?.cancelHold();
    pending = null;
  }

  function buildMarks(targets: DeskTarget[]) {
    marked = targets;
    markNodes = new Map();
    marks.replaceChildren(
      ...targets.map((target) => {
        const halo = svg("polygon", { class: "mark-halo" });
        const edge = svg("polygon", { class: "mark-edge" });
        const text = svg("text", { class: "mark-glyph" });
        text.textContent = glyphs[target.verdict];
        const group = svg("g", { class: "floor-mark", "data-verdict": target.verdict, "data-over": "false", "data-desk": target.desk.id }, halo, edge, text);
        markNodes.set(target.desk.id, { group, edge, halo, text });
        return group as unknown as Node;
      }) as unknown as Element[],
    );
  }

  function placeMarks(layout: Layout) {
    if (marks.getAttribute("data-active") !== "true") return;
    marks.setAttribute("font-size", String(Math.max(9, Math.min(18, layout.voxel * 2.6)).toFixed(1)));
    for (const target of marked) {
      const nodes = markNodes.get(target.desk.id);
      if (nodes === undefined) continue;
      const corners = deskCorners(layout, target.desk);
      const points = pointsOf(corners);
      nodes.halo.setAttribute("points", points);
      nodes.edge.setAttribute("points", points);
      const x = corners.reduce((sum, corner) => sum + corner[0], 0) / corners.length;
      const middle = corners.reduce((sum, corner) => sum + corner[1], 0) / corners.length;
      const front = Math.max(...corners.map((corner) => corner[1]));
      nodes.text.setAttribute("x", x.toFixed(1));
      nodes.text.setAttribute("y", (middle + (front - middle) * 0.6).toFixed(1));
    }
  }

  function placeHint(layout: Layout) {
    if (session === null) return;
    const text = session.over?.text ?? session.visit?.text ?? null;
    hint.hidden = text === null;
    if (text === null) return;
    if (hint.textContent !== text) hint.textContent = text;
    const width = Math.min(hint.offsetWidth || 220, layout.w - 8);
    const x = Math.max(4, Math.min(session.px.x - width - 14, layout.w - width - 4));
    const y = Math.max(4, Math.min(session.px.y + 22, layout.h - (hint.offsetHeight || 28) - 4));
    hint.style.transform = `translate(${x.toFixed(1)}px, ${y.toFixed(1)}px)`;
  }

  function markOver(next: DeskTarget | null) {
    for (const [id, nodes] of markNodes) nodes.group.setAttribute("data-over", String(next !== null && next.desk.id === id));
  }

  function placeNote(layout: Layout) {
    if (note === null) return;
    const [cx, cy] = deskCentre(note.at.desk);
    const [x, y] = project(layout, cx, cy + 1.4);
    const width = note.node.offsetWidth;
    const height = note.node.offsetHeight;
    const left = clamp(x - width / 2, 4, Math.max(4, layout.w - width - 4));
    const top = clamp(y, 4, Math.max(4, layout.h - height - 4));
    note.node.style.transform = `translate(${left.toFixed(1)}px, ${top.toFixed(1)}px)`;
  }

  function endSession() {
    session = null;
    host.zone?.leave();
    host.touch(false);
    marks.setAttribute("data-active", "false");
    hint.hidden = true;
    host.element.setAttribute("data-carrying", "false");
  }

  function closeNote() {
    note?.node.remove();
    note = null;
  }

  function stays(mover: Mover) {
    const seat = host.view()?.desks.find((desk) => desk.personaId === mover.id)?.seat ?? null;
    host.say(seat === null ? `${mover.name} stays where they are.` : stayLine(mover.name, deskPlace(host.pack, seat)));
  }

  function putBack(mover: Mover, pos: Waypoint | null) {
    standing.delete(mover.id);
    emit(pos === null ? [] : [{ id: mover.id, pos }]);
    host.tag(mover.id)?.focus({ preventScroll: true });
    stays(mover);
  }

  function setDown(mover: Mover, at: Waypoint, visit: Visit | null) {
    standing.delete(mover.id);
    if (visit !== null && visit.refusal === null) host.visit(mover.id, visit.spot);
    emit([{ id: mover.id, pos: at, standing: true }]);
    host.tag(mover.id)?.focus({ preventScroll: true });
    host.say(downLine(mover.name, visit));
  }

  function dismissNote() {
    if (note === null) return;
    const { mover } = note;
    closeNote();
    (host.tag(mover.id) ?? host.element).focus({ preventScroll: true });
  }

  function mount(next: Note, first: HTMLButtonElement) {
    note = next;
    noteHost.append(next.node);
    const layout = host.layout();
    if (layout !== null) placeNote(layout);
    first.focus({ preventScroll: true });
  }

  function refuse(mover: Mover, at: DeskTarget, sentence: string) {
    closeNote();
    const refused = refusalNode(`${mover.name} was not moved`, sentence, () => dismissNote());
    mount({ node: refused.node, mover, at }, refused.first);
  }

  async function commit(move: Move, look: Look, pos: Waypoint, at: DeskTarget) {
    standing.set(move.mover.id, { look, pos });
    emit();
    const outcome = await host.actions.run(move);
    standing.delete(move.mover.id);
    emit([{ id: move.mover.id, pos }]);
    if (outcome.done) host.tag(move.mover.id)?.focus({ preventScroll: true });
    else if (!stopped) refuse(move.mover, at, outcome.sentence);
  }

  function update(event: Press) {
    const layout = host.layout();
    if (session === null || layout === null) return;
    const px = stagePoint(event);
    const [x, y] = unproject(layout, px.x, px.y);
    const ground = groundUnder(layout, px);
    const desk = deskAt(host.pack, ground[0], ground[1]);
    session.px = px;
    session.pos = [x, y];
    session.over = desk === null ? null : (session.targets.find((target) => target.desk.id === desk.id) ?? null);
    session.floor = session.over === null ? host.landing(ground) : null;
    session.visit = session.over === null && session.floor !== null ? host.visiting(session.mover.id, ground) : null;
    markOver(session.over);
    host.zone?.move(px, session.mover.id);
    placeHint(layout);
    emit();
  }

  function begin(source: Session["source"], mover: Mover, look: Look, id: number, event: Press) {
    const view = host.view();
    const layout = host.layout();
    if (view === null || layout === null || !host.open()) return false;
    closeNote();
    const at = view.desks.find((desk) => desk.personaId === mover.id)?.at ?? null;
    const px = stagePoint(event);
    session = { source, mover, look, id, targets: targetsOf(host.pack, view, mover), over: null, floor: null, visit: null, pos: unproject(layout, px.x, px.y), px, from: host.spot(mover.id), home: at === null ? null : seatTarget(at).place, at: host.clock() };
    buildMarks(session.targets);
    marks.setAttribute("data-active", "true");
    hint.hidden = false;
    host.element.setAttribute("data-carrying", "true");
    host.touch(true);
    try {
      host.element.setPointerCapture?.(id);
    } catch {
      host.element.setAttribute("data-capture", "lost");
    }
    host.element.focus?.({ preventScroll: true });
    host.lifted();
    host.say(liftedLine(mover.name));
    placeMarks(layout);
    update(event);
    return true;
  }

  function cancel(fall = true) {
    clearPending();
    if (session !== null) {
      const grabbed = session;
      endSession();
      if (fall && grabbed.home !== null) host.dropped(holdingOf(grabbed), grabbed.home);
      putBack(grabbed.mover, grabbed.home);
      return;
    }
    dismissNote();
  }

  function lift(from: Pending, event: Press) {
    clearPending();
    if (from.mover.host) host.say(hostKeeps(from.mover.name));
    else begin(from.source, from.mover, from.look, from.id, event);
  }

  return {
    nodes: { marks, hint, notes: noteHost },
    press(id, source, event) {
      cancelGuard();
      guard = false;
      const view = host.view();
      const desk = view?.desks.find((candidate) => candidate.personaId === id);
      if (view === null || desk === undefined || session !== null || !host.open() || !host.actions.allowed("set") || host.actions.busy(id) || host.falling(id) || standing.has(id)) return false;
      dismissNote();
      clearPending();
      const next: Pending = { ...startOf(event), source, mover: seatedMover(id, desk.name, desk.role), look: desk.look, cancelHold: () => {} };
      if (next.touch) next.cancelHold = host.later(HOLD_MS, () => void (pending === next && lift(next, { clientX: next.x, clientY: next.y, pointerId: next.id, pointerType: "touch" })));
      pending = next;
      return true;
    },
    move(event) {
      if (session !== null) return session.id === event.pointerId ? update(event) : undefined;
      if (pending === null || event.pointerId !== pending.id) return;
      const next = advanceStart(pending, event);
      if (next === "lift") lift(pending, event);
      else if (next === "drop") clearPending();
    },
    release(event) {
      if (session === null) {
        const clicked = pending;
        clearPending();
        if (clicked !== null && clicked.source === "figure") host.select(clicked.mover.id);
        return;
      }
      if (session.id !== event.pointerId) return;
      update(event);
      const grabbed = session;
      const onTask = host.zone?.release(stagePoint(event), grabbed.mover.id) === true;
      endSession();
      guard = true;
      cancelGuard();
      cancelGuard = host.later(0, () => void (guard = false));
      const { mover, look, pos, over } = grabbed;
      if (onTask) {
        if (grabbed.home !== null) host.dropped(holdingOf(grabbed), grabbed.home);
        standing.delete(mover.id);
        emit(grabbed.home === null ? [] : [{ id: mover.id, pos: grabbed.home }]);
        host.tag(mover.id)?.focus({ preventScroll: true });
        return;
      }
      const to = landsAt(over, grabbed.home, grabbed.floor);
      if (to !== null) host.dropped(holdingOf(grabbed), to);
      const move = over === null ? null : moveOf(mover, over);
      if (over === null && grabbed.floor !== null) {
        setDown(mover, grabbed.floor, grabbed.visit);
        return;
      }
      if (over === null || move === null) {
        putBack(mover, to);
        return;
      }
      void commit(move, look, to ?? pos, over);
    },
    abort(event) {
      if (session !== null) {
        if (session.id === event.pointerId) cancel();
        return;
      }
      if (pending !== null && pending.id === event.pointerId) clearPending();
    },
    escape() {
      if (session === null && note === null) return false;
      cancel();
      return true;
    },
    swallowClick() {
      const was = guard;
      guard = false;
      return was;
    },
    lifted: () => session !== null,
    held: () => (session === null ? null : holdingOf(session)),
    viewChanged(view) {
      if (session !== null) {
        const here = view.desks.some((desk) => desk.personaId === session!.mover.id);
        if (!here) {
          cancel(false);
          return;
        }
        session.targets = targetsOf(host.pack, view, session.mover);
        buildMarks(session.targets);
        const layout = host.layout();
        if (layout !== null) placeMarks(layout);
        markOver(session.over);
      }
    },
    placed(layout) {
      placeMarks(layout);
      placeHint(layout);
      placeNote(layout);
    },
    stop() {
      stopped = true;
      cancelGuard();
      if (session !== null) host.touch(false);
      clearPending();
      session = null;
      closeNote();
    },
  };
}
