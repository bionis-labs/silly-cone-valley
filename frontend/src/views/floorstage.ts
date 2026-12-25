import { escapeFromAnywhere } from "../escape.ts";
import { watchAlt } from "./altkey.ts";
import type { DropZone } from "./floortaskdrop.ts";
import { announce, bdi, glyph, h, keepFocus, partNode } from "../dom.ts";
import { clamp } from "../colour.ts";
import { bearingCamera, bearingOf, centreCamera, clampCamera, degreesOf, dragTurn, faceText, panCamera, revealCamera, sameCamera, snapTurn, turnCamera, wheelFactor, zoomAt, ZOOM_STEP, zoomCamera, type Bearing } from "../floorcamera.ts";
import { createDrawer } from "../floordraw.ts";
import { NoContextError, type MakeCanvas } from "../floorpaint.ts";
import type { FloorView, StateKind } from "../floormodel.ts";
import { animating, arrivalsOf, cameraAt, frameKey, glideMix, glowAt, kindsOf, loopWanted, MAX_GLOWS, motionOn, PAN_MS, walkText, type Arrival } from "../floormotion.ts";
import { officeOf } from "../flooroffice.ts";
import { doorWords, lineOf, lineSpots, nextDue, queueTargets, QUEUE_GOING, QUEUE_TEXT, type Doorway, type Lead, type Point, type Size, type Spot } from "../floorqueue.ts";
import { choiceOf, type PetChoice } from "../petmodel.ts";
import { createPetRun } from "./floorpetrun.ts";
import { pathFinder, type PathFinder } from "../floorpath.ts";
import { advance, deskOfPlace, emptyWalk, HIDDEN_SNAP, isWalking, MAX_FRAME, placed, reached, seatTarget, settle, walkingOf, type Finder, type Target, type Walking, type WalkState } from "../floorwalker.ts";
import { admit, crowdOf, entranceOf, exitTarget, reap, type Crowd } from "../floorcast.ts";
import { conditionsDueIn, conditionsKey, conditionsOf } from "../floorweather.ts";
import { skyDueIn, skyOf } from "../floorsky.ts";
import { DRILL_TEXT, drillEnd, drillTargets, startDrill, type Drill } from "../floordrill.ts";
import { reactionFrame, reactionOf, pushWaiting, type Reaction } from "../floorreact.ts";
import { dueOf, fidgetText, frameOf, ownerKey, STILL, stepFidget, turningAt, withFidget, type Fidget, type OwnerFrame } from "../floorowner.ts";
import { arrive, awayOf, breakText, calm, capLone, circleOf, deadlineOf, dispatch, goingText, isFriday, playing, release, restsOf, sendBack, seeded, spotTarget, stayUntil, stepLife, wanderers, type Away, type Life, type Person, type Rest, type Rng } from "../flooridle.ts";
import { ballAt, finished, leaveGame, MAX_SECONDS, MIN_PLAYERS, chantText, posted, recordOf, stancesOf, startGame, stepGame, throwText, waitText, type Game, type GameRecord } from "../flooralwaysblue.ts";
import type { Look } from "../voxel.js";
import { clientOrigin, deskAt, figureAt, spotAt, unproject } from "../floorgrab.ts";
import { visitOf, type Refusal, type Visit } from "../floordrop.ts";
import type { Waypoint } from "../floorpath.ts";
import type { DeskActions } from "./deskactions.ts";
import { createCursor, type HandArt } from "./floorcursor.ts";
import { loadHands } from "./pagehand.ts";
import { createDrag, type DragHost } from "./floordrag.ts";
import { edgeId, groupLabel, nearestId, roomStep, selectionOf, type Command } from "../floornav.ts";
import { boxOf, clampTag, figureFoot, FIGURE_HEIGHT, fitCamera, footOf, inCircle, isAttention, layoutOf, lodOf, highAt, planOf, project, rectOf, roomAt, roomTagsOf, sceneOf, sceneSignature, shownThing, tagLevel, tagRaise, tagsOf, thingsOf, petFoot, petHeight, withBall, withCarried, withPet, withWalkers, ZOOMED, type Area, type Camera, type Carried, type Layout, type Scene, type Tag, type Thing, type ThingId } from "../floorscene.ts";
import { TICK_MS } from "../floorpose.ts";
import { admit as admitEffects, effectText, KEEP_MS, nothing, NOTE_MS, remainingMs, showAt, showing, showKey, type EffectMark, type Show } from "../floorcelebrate.ts";
import { confettiOf, type Piece } from "../floorconfetti.ts";
import { glancers, planFx, quiet, withEffects, type Plan } from "../floorglance.ts";
import type { DrawEffects } from "../floorfxdraw.ts";
import { usedText } from "../floorusage.ts";
import { wallLabel } from "../floorwall.ts";
import { coneLabel } from "../floorneeds.ts";
import { deskPlace } from "../deskmove.ts";
import { roomLabel, type LeisureSpot, type Pack, type PackDesk, type RoomId, type Theme } from "../pack.ts";
import { pixelDigits } from "./ui.ts";
import { motionLocked, nightOn, sitePrefs, type PrefStore } from "../prefs.ts";
import { tintOf, type Tint } from "../floortint.ts";
import { hrefOf } from "../router.ts";

function publishHand(stage: HTMLElement, state: string | null) {
  if (stage.getAttribute("data-hand-state") === state) return;
  if (state === null) stage.removeAttribute("data-hand-state");
  else stage.setAttribute("data-hand-state", state);
  stage.dispatchEvent(new Event("handstate", { bubbles: true }));
}

export type StageEnv = {
  escape?: (close: () => boolean) => () => void;
  measure: (stage: HTMLElement) => { width: number; height: number };
  origin: (stage: HTMLElement) => { x: number; y: number };
  guardTouch: (guarded: boolean) => void;
  ratio: () => number;
  dark: () => boolean;
  tint: () => Tint;
  frame: (run: () => void) => void;
  clock: () => number;
  watch: (stage: HTMLElement, changed: () => void) => () => void;
  alt?: (changed: (held: boolean) => void) => () => void;
  canvas: MakeCanvas;
  drawn: (ms: number) => void;
  laid: (ms: number) => void;
  open: (href: string) => void;
  speak: (text: string) => void;
  later: (ms: number, run: () => void) => () => void;
  reduced: () => boolean;
  visible: () => boolean;
  wander: Rng | null;
  fidget: Rng | null;
  pet: () => PetChoice;
  gameId: () => string;
  wall: () => number;
  hands: () => boolean;
  sprites: (ready: (art: HandArt) => void) => void;
};

export type MotionState = { on: boolean; reduced: boolean };

export type StageHooks = {
  played: (game: GameRecord) => void;
  unavailable: () => void;
  selected: (id: string | null, focusIn: boolean) => void;
  list: () => void;
  describe: () => void;
  motion: (state: MotionState) => void;
  walking: () => void;
  fidget: () => void;
  pet: () => void;
  noticed: () => void;
  shortcuts: () => boolean;
  monitor: (personaId: string) => void;
  thing: (id: ThingId, opener: HTMLElement) => void;
  hire: (desk: PackDesk, opener: HTMLElement) => void;
  open: (personaId: string, href: string) => void;
  quick: (personaId: string) => void;
  peek: (personaId: string | null) => void;
  alt: (held: boolean) => void;
  zone?: DropZone;
  help: () => void;
  moved: () => void;
  dismiss: () => void;
};

export type Stage = {
  element: HTMLElement;
  render: (view: FloorView) => void;
  show: (visible: boolean) => void;
  selected: () => string | null;
  clear: () => void;
  walkingTo: (id: string) => string | null;
  noticeText: () => string | null;
  personAt: (x: number, y: number) => string | null;
  fidgetText: () => string | null;
  petText: () => { name: string; sentence: string } | null;
  pat: () => string | null;
  focus: (id: string) => void;
  pick: (id: string) => void;
  tagNode: (id: string) => HTMLElement | undefined;
  thingNode: (id: ThingId) => HTMLElement | undefined;
  hireNode: (deskId: string) => HTMLElement | undefined;
  personBox: (id: string) => Area | null;
  thingBox: (id: ThingId) => Area | null;
  deskBox: (deskId: string) => Area | null;
  roomBox: (id: RoomId) => Area | null;
  hiring: (needed: boolean) => void;
  zoom: (factor: number) => void;
  deskZoom: (id: string) => void;
  fit: () => void;
  turn: (way: "left" | "right") => void;
  run: (command: Command) => boolean;
  prefer: (motion: boolean) => void;
  stop: () => void;
};

const WAKE_MIN_MS = 50;
const WANDER_FRAME_MS = 1000 / 30;
const CLICK_SLOP = 5;
const DESK_ZOOM = 2.8;
const HINT_MS = 1600;
const LANDING_REACH = 2;
const MIN_TARGET = 28;
const TAG_ROOM = 30;
const DOOR_GAP = 3;
const DESK_DOT = { w: 24, h: 24 };
const DESK_CARD = { w: 216, h: 60 };
const HIRE_BADGE = { w: 26, h: 26 };
const CONE_COUNT = { w: 28, h: 22 };

export const clientSize = (stage: { clientWidth: number; clientHeight: number }) => ({ width: stage.clientWidth, height: stage.clientHeight });

export function browserEnv(prefs: PrefStore = sitePrefs): StageEnv {
  const dark = window.matchMedia("(prefers-color-scheme: dark)");
  const reduced = window.matchMedia("(prefers-reduced-motion: reduce)");
  const ratioQuery = () => window.matchMedia(`(resolution: ${window.devicePixelRatio}dppx)`);
  return {
    measure: clientSize,
    origin: clientOrigin,
    guardTouch: (guarded) => {
      if (guarded) document.addEventListener("touchmove", stopScroll, { passive: false });
      else document.removeEventListener("touchmove", stopScroll);
    },
    ratio: () => Math.min(window.devicePixelRatio || 1, 2),
    dark: () => nightOn(prefs.get().theme, dark.matches),
    tint: () => tintOf(prefs.get().primary, prefs.get().accent),
    frame: (run) => void window.requestAnimationFrame(run),
    clock: () => performance.now(),
    alt: watchAlt,
    escape: (close) => escapeFromAnywhere(document, close),
    watch: (stage, changed) => {
      const observer = new ResizeObserver(changed);
      observer.observe(stage);
      dark.addEventListener("change", changed);
      reduced.addEventListener("change", changed);
      document.addEventListener("visibilitychange", changed);
      const stopPrefs = prefs.subscribe(changed);
      let ratio = ratioQuery();
      const ratioChanged = () => {
        ratio.removeEventListener("change", ratioChanged);
        ratio = ratioQuery();
        ratio.addEventListener("change", ratioChanged);
        changed();
      };
      ratio.addEventListener("change", ratioChanged);
      return () => {
        observer.disconnect();
        dark.removeEventListener("change", changed);
        reduced.removeEventListener("change", changed);
        document.removeEventListener("visibilitychange", changed);
        stopPrefs();
        ratio.removeEventListener("change", ratioChanged);
      };
    },
    canvas: (width, height) => {
      const canvas = document.createElement("canvas");
      canvas.width = width;
      canvas.height = height;
      return canvas;
    },
    drawn: (ms) => void performance.measure("floor.draw", { start: performance.now() - ms, duration: ms }),
    laid: (ms) => void performance.measure("floor.labels", { start: performance.now() - ms, duration: ms }),
    open: (href) => void (window.location.hash = href),
    speak: announce,
    later: (ms, run) => {
      const timer = window.setTimeout(run, ms);
      return () => window.clearTimeout(timer);
    },
    reduced: () => motionLocked(prefs.get().motion, reduced.matches),
    visible: () => document.visibilityState === "visible",
    wander: seeded(crypto.getRandomValues(new Uint32Array(1))[0]),
    fidget: seeded(crypto.getRandomValues(new Uint32Array(1))[0]),
    pet: () => choiceOf(prefs.get()),
    gameId: () => crypto.randomUUID(),
    wall: () => Date.now(),
    hands: () => prefs.get().hands,
    sprites: (ready) => void loadHands().then(ready, () => {}),
  };
}

const stopScroll = (event: Event) => void (event.cancelable && event.preventDefault());

const place = (node: HTMLElement, x: number, y: number, anchor: string) => {
  node.style.transform = `translate(${x.toFixed(1)}px, ${y.toFixed(1)}px)${anchor}`;
};

const centred = " translate(-50%, -100%)";

const turnedText = (r: number): string => `Floor turned to ${degreesOf(r)} degrees, window wall ${faceText(r)}.`;

export function createStage(pack: Pack, env: StageEnv, hooks: StageHooks, actions: DeskActions): Stage {
  const plan = planOf(pack);
  let drawer = createDrawer(env.canvas);
  const canvas = env.canvas(1, 1);
  canvas.setAttribute("aria-hidden", "true");
  const glows = h("div", { class: "floor-glows", "aria-hidden": "true" });
  const groups = h("div", { class: "floor-tags" });
  const roomHint = h("div", { class: "floor-room-hint", "aria-hidden": "true", hidden: true });
  const things = thingsOf(pack).map((thing) => {
    const label = h("span", { class: "thing-label" });
    const badge = thing.id === "cone" ? h("span", { class: "thing-badge", "aria-hidden": "true", hidden: true }) : null;
    const node = h("button", { type: "button", class: "floor-thing", id: `tag-${thing.id}`, "data-thing": thing.id, "aria-haspopup": thing.id === "lamp" ? undefined : "dialog" }, label, badge);
    node.addEventListener("click", (event) => {
      if (thingPress !== null && Math.hypot(event.clientX - thingPress.x, event.clientY - thingPress.y) > CLICK_SLOP) return;
      hooks.thing(thing.id, node);
    });
    node.addEventListener("focus", () => {
      const layout = layoutNow();
      if (node.getAttribute("data-off") === "true" && layout !== null) moveCamera(centreCamera(plan, layout, thing.centre[0], thing.centre[1]));
    });
    return { thing, node, label, badge };
  });
  const petNode = h("button", { type: "button", class: "floor-thing", id: "tag-pet", "data-thing": "pet", "aria-haspopup": "dialog", hidden: true }, h("span", { class: "thing-label" }));
  petNode.addEventListener("click", (event) => {
    if (thingPress !== null && Math.hypot(event.clientX - thingPress.x, event.clientY - thingPress.y) > CLICK_SLOP) return;
    hooks.thing("pet", petNode);
  });
  const instruments = h("div", { class: "floor-instruments", role: "group", "aria-label": "Things in the office" }, ...things.map(({ node }) => node), petNode);
  const hires = h("div", { class: "floor-hires", role: "group", "aria-label": "Empty desks" });
  const host: DragHost = {
    get element() {
      return element;
    },
    pack,
    actions,
    later: env.later,
    clock: env.clock,
    origin: () => env.origin(element),
    open: () => visible && !broken,
    view: () => view,
    layout: shownNow,
    falling: (id) => cursor.falling().has(id),
    landing: (ground) => finderNow().snap(ground, LANDING_REACH),
    visiting: (id, ground) => visitingFor(id, ground),
    visit: (id, spot) => setLife(dispatch(life, id, spot.id, env.wander ?? Math.random)),
    spot: (id) => {
      const at = seatOf(id);
      return shownAt(0).get(id)?.pos ?? (at === null ? null : seatTarget(at).place);
    },
    tag: (id) => tagNodes.get(`tag-${id}`),
    select: pick,
    carried: setCarried,
    dropped: (holding, to) => cursor.drop(holding, to),
    lifted: () => void (pan = null),
    say: env.speak,
    touch: env.guardTouch,
    zone: hooks.zone,
  };
  const dragging = createDrag(host);

  const takenBy = (spot: LeisureSpot, id: string): boolean => [...trips].some(([other, away]) => other !== id && away.spot.id === spot.id);

  function refusalFor(id: string, spot: LeisureSpot): Refusal | null {
    const desk = view?.desks.find((candidate) => candidate.personaId === id);
    if (desk === undefined || desk.state.kind !== "idle" || desk.atWarRoom || drill?.ids.includes(id) === true) return "busy";
    if (takenBy(spot, id)) return "taken";
    return game !== null && spot.circle !== undefined && !game.ring.includes(id) ? "closed" : null;
  }

  function visitingFor(id: string, ground: Waypoint): Visit | null {
    const spot = spotAt(pack, ground[0], ground[1], (candidate) => !takenBy(candidate, id));
    if (spot === null) return null;
    return visitOf(view?.desks.find((candidate) => candidate.personaId === id)?.name ?? id, spot, refusalFor(id, spot));
  }
  const hand = env.canvas(1, 1);
  hand.className = "floor-hand";
  hand.setAttribute("aria-hidden", "true");
  hand.hidden = true;
  const element = h("div", { class: "floor-stage", "data-zoomed": "false", "data-carrying": "false", "data-hand": "off", tabindex: "-1" }, canvas, dragging.nodes.marks, glows, roomHint, groups, instruments, hires, dragging.nodes.hint, dragging.nodes.notes, hand);
  const cursor = createCursor({ element, canvas: hand, frame: env.frame, later: env.later, clock: env.clock, ratio: env.ratio, layout: shownNow, moving: () => moving(), enabled: env.hands, drawer: () => drawer, held: dragging.held, dragging: () => turning !== null || pan?.held === true, landed: update, publish: (state) => publishHand(element, state) });

  let view: FloorView | null = null;
  let visible = false;
  let broken = false;
  let camera = fitCamera(plan);
  let shown = camera;
  let bearing: Bearing | null = null;
  let turnedByHand = false;
  let tween: { from: Camera; start: number; mix: number } | null = null;
  let tweenQueued = false;
  let preferred = true;
  let tick = 0;
  let cancelTick: (() => void) | null = null;
  let lastMotion: MotionState | null = null;
  let walkState: WalkState = emptyWalk;
  let ringed: string | null = null;
  let walkMap: ReadonlyMap<string, Walking> = new Map();
  let walkRev = 0;
  let planQueued = false;
  let walkQueued = false;
  let lastFrame: number | null = null;
  let hiddenSince: number | null = null;
  let targets: ReadonlyMap<string, Target> = new Map();
  let destinations = new Map<string, string>();
  let finder: PathFinder | null = null;
  const finderNow = (): PathFinder => (finder ??= pathFinder(officeOf(pack)));
  const petRun = createPetRun(pack, { clock: env.clock, later: env.later, wander: env.wander }, finderNow, petChanged);
  const lazyFinder: Finder = { pathOf: (from, to) => finderNow().pathOf(from, to), approachesOf: (seat, facing) => finderNow().approachesOf(seat, facing), lengthOf: (path) => finderNow().lengthOf(path) };
  let kinds: Map<string, StateKind> | null = null;
  let life: Life = calm;
  let trips: ReadonlyMap<string, Away> = new Map();
  let game: Game | null = null;
  let gameSig = "";
  let updateQueued = false;
  let homes: ReadonlyMap<string, Target> = new Map();
  const ghosts = new Map<string, Look>();
  const looks = new Map<string, Look>();
  let seen: ReadonlySet<string> | null = null;
  let crowd: Crowd = { joined: new Set(), left: new Set() };
  let cancelWake: (() => void) | null = null;
  let fidget: Fidget | null = null;
  let cancelFidget: (() => void) | null = null;
  let fidgetAt: number | null = null;
  let fidgetQueued = false;
  let reaction: Reaction | null = null;
  let drill: Drill | null = null;
  let cancelDrill: (() => void) | null = null;
  let wakeAt: number | null = null;
  let inLine: readonly string[] = [];
  let arriving = true;
  const restSizes = new WeakMap<HTMLElement, { text: string; size: Size }>();
  let lineLayout: { key: string; spots: Spot[] } = { key: "", spots: [] };
  let cancelDue: (() => void) | null = null;
  let dueAt: number | null = null;
  let cancelSky: (() => void) | null = null;
  let skyAt: number | null = null;
  let restSig = "";
  let seenMarks: ReadonlySet<string> | null = null;
  let held: EffectMark[] = [];
  let fxQueued = false;
  let cancelFxEnd: (() => void) | null = null;
  let fxEndAt: number | null = null;
  let notice: string | null = null;
  let cancelNotice: (() => void) | null = null;
  let confetti: { id: string; pieces: Piece[] } | null = null;
  const entrance = entranceOf(pack);
  const exit = exitTarget(entrance);
  let stopped = false;
  const glowNodes = new Map<string, HTMLElement>();
  let drawnKey = "";
  let sceneKey = "";
  let scene: Scene | null = null;
  let queued = false;
  let structureKey = "";
  let selected: string | null = null;
  let resting: string | null = null;
  let latest: Tag[] = [];
  let pan: { x: number; y: number; layout: Layout; id: number; held: boolean } | null = null;
  let floorPress: { x: number; y: number; id: number; moved: number; at: "desk" | "circle" | "floor"; desk: PackDesk | null } | null = null;
  let thingPress: { x: number; y: number } | null = null;
  let turning: { id: number; x: number; from: number; person: string | null; right: boolean } | null = null;
  const touches = new Map<number, { x: number; y: number }>();
  let pinch: { distance: number; layout: Layout } | null = null;
  let carriedList: Carried[] = [];
  const tagNodes = new Map<string, HTMLElement>();
  const tagKeys = new Map<string, string>();
  const groupNodes = new Map<RoomId, HTMLElement>();
  const hireNodes = new Map<string, { desk: PackDesk; node: HTMLElement }>();
  let hiresKey = "";
  let hireStop: string | null = null;
  let hoverDesk: string | null = null;
  let hiringNeeded = false;
  let hintRoom: RoomId | null = null;
  let cancelHint: (() => void) | null = null;

  const themeNow = (): Theme => (env.dark() ? "night" : "day");

  function stopId(): string | null {
    const ids = latest.map((tag) => tag.personaId);
    if (selected !== null && ids.includes(selected)) return selected;
    if (resting !== null && ids.includes(resting)) return resting;
    return ids[0] ?? null;
  }

  function applyRoving() {
    const stop = stopId();
    for (const [key, node] of tagNodes) {
      const id = key.slice("tag-".length);
      node.setAttribute("tabindex", id === stop ? "0" : "-1");
      node.setAttribute("aria-pressed", String(id === selected));
    }
  }

  function focusedId(): string | null {
    const active = document.activeElement;
    return active !== null && tagNodes.get(active.id) === active ? active.id.slice("tag-".length) : null;
  }

  function choose(next: string | null, focusIn = true) {
    if (next === selected) return;
    selected = next;
    hooks.selected(next, focusIn);
    update();
  }

  function pick(id: string) {
    tagNodes.get(`tag-${id}`)?.focus();
    choose(id);
  }

  function tagContent(tag: Tag): HTMLElement[] {
    return [
      h("span", { class: "tag-dot" }, glyph(pack.glyphs[tag.state])),
      h("span", { class: "tag-txt" }, h("span", { class: "tag-row" }, h("span", { class: "tag-name" }, bdi(tag.name)), h("span", { class: "tag-state" }, tag.word)), h("span", { class: "tag-line" }, ...tag.parts.map(partNode)), h("span", { class: "tag-doing", id: `doing-${tag.personaId}` }, ...tag.activity.map(partNode))),
      h("span", { class: "tag-lead", "aria-hidden": "true" }),
    ];
  }

  function tagNode(tag: Tag): HTMLElement {
    const node = h(
      "button",
      {
        type: "button",
        class: "floor-tag",
        id: `tag-${tag.personaId}`,
        "data-drop-persona": tag.personaId,
        "aria-label": tag.label,
        "aria-describedby": `doing-${tag.personaId}`,
        "aria-pressed": "false",
        tabindex: "-1",
        "data-state": tag.state,
        "data-level": tag.level,
        ondblclick: () => hooks.open(tag.personaId, tag.href),
        onfocus: () => {
          resting = tag.personaId;
          applyRoving();
          const current = latest.find((candidate) => candidate.personaId === tag.personaId);
          const layout = layoutNow();
          const figure = shownAt(0).get(tag.personaId);
          if (current?.off && layout !== null) moveCamera(figure === undefined ? centreCamera(plan, layout, current.at[0] + 1, current.at[1]) : centreCamera(plan, layout, figure.pos[0], figure.pos[1]));
        },
      },
      ...tagContent(tag),
    );
    node.addEventListener("pointerdown", (event) => {
      if (event.button === 0) dragging.press(tag.personaId, "tag", event);
    });
    node.addEventListener("click", (event) => {
      if (dragging.swallowClick() || event.detail > 1) return;
      if (selected === tag.personaId) choose(null);
      else pick(tag.personaId);
    });
    node.addEventListener("keydown", (event) => {
      if (event.key !== "Enter") return;
      event.preventDefault();
      hooks.open(tag.personaId, tag.href);
    });
    return node;
  }

  function syncTags(tags: Tag[], current: FloorView) {
    const wanted = [...new Set(tags.map((tag) => tag.room))].map((room) => ({
      room,
      ids: tags.filter((tag) => tag.room === room).map((tag) => tag.personaId),
      label: groupLabel(roomLabel(pack, room), current.desks.filter((desk) => desk.room === room && desk.at !== null)),
    }));
    const present = new Set(tags.map((tag) => `tag-${tag.personaId}`));
    for (const id of [...tagNodes.keys()]) {
      if (present.has(id)) continue;
      tagNodes.delete(id);
      tagKeys.delete(id);
    }
    for (const tag of tags) {
      const id = `tag-${tag.personaId}`;
      const key = `${tag.label}\u0000${tag.activity.map((part) => part.text).join("")}`;
      const known = tagNodes.get(id);
      if (known === undefined) tagNodes.set(id, tagNode(tag));
      else if (tagKeys.get(id) !== key) {
        if (known.getAttribute("aria-label") !== tag.label) known.setAttribute("aria-label", tag.label);
        known.setAttribute("data-state", tag.state);
        known.replaceChildren(...tagContent(tag));
      }
      tagKeys.set(id, key);
    }
    const nodes = wanted.map((group) => {
      const known = groupNodes.get(group.room);
      const node = known ?? h("div", { class: "floor-group", role: "group" });
      if (known === undefined) groupNodes.set(group.room, node);
      if (node.getAttribute("aria-label") !== group.label) node.setAttribute("aria-label", group.label);
      return { node, members: group.ids.flatMap((id) => tagNodes.get(`tag-${id}`) ?? []) };
    });
    const structure = JSON.stringify(wanted.map((group) => [group.room, group.ids]));
    if (structure === structureKey) return;
    structureKey = structure;
    keepFocus(element, () =>
      groups.replaceChildren(
        ...nodes.map(({ node, members }) => {
          node.replaceChildren(...members);
          return node;
        }),
      ),
    );
  }

  let usageShown = false;

  function syncThings(current: FloorView) {
    usageShown = current.usage.shown.kind === "known";
    for (const { thing, node, label, badge } of things) {
      const words = thingWords(thing, current);
      if (node.getAttribute("aria-label") !== words.name) node.setAttribute("aria-label", words.name);
      if (label.textContent !== words.label) label.textContent = words.label;
      if (badge === null) continue;
      badge.hidden = current.waiting === 0;
      node.setAttribute("data-waiting", String(current.waiting > 0));
      if (badge.getAttribute("data-count") === String(current.waiting)) continue;
      badge.setAttribute("data-count", String(current.waiting));
      badge.replaceChildren(pixelDigits(current.waiting));
    }
  }

  function thingWords(thing: Thing, current: FloorView): { name: string; label: string } {
    switch (thing.id) {
      case "cone":
        return { name: coneLabel(current.waiting), label: "Needs you" };
      case "console":
        return { name: "Office menu", label: "Office menu" };
      case "lamp":
        return env.dark() ? { name: "Lamp: switch the office to day", label: "Lamp: day" } : { name: "Lamp: switch the office to night", label: "Lamp: night" };
      case "wall":
        return { name: wallLabel(current.wall), label: "Task wall" };
      case "stack": {
        const reading = current.usage.shown;
        return { name: reading.words, label: `${reading.label}: ${usedText(reading)}` };
      }
      case "circle":
        return { name: "Always Blue board", label: "Always Blue" };
      case "you":
        return { name: "You", label: "You" };
      case "pet":
        return { name: petWords(), label: petWords() };
    }
  }

  const padded = (box: Area): Area => {
    const w = Math.max(box.w, MIN_TARGET);
    const h = Math.max(box.h, MIN_TARGET);
    return { x: box.x - (w - box.w) / 2, y: box.y - (h - box.h) / 2, w, h };
  };

  function placeThings(layout: Layout) {
    for (const { thing, node } of things) {
      const shown = shownThing(layout, thing);
      node.hidden = !shown || (thing.id === "stack" && !usageShown);
      if (node.hidden) continue;
      const box = padded(boxOf(layout, thing.foot, thing.low, thing.high));
      node.setAttribute("data-off", String(box.x + box.w < 0 || box.y + box.h < 0 || box.x > layout.w || box.y > layout.h));
      node.style.width = `${box.w.toFixed(1)}px`;
      node.style.height = `${box.h.toFixed(1)}px`;
      place(node, box.x, box.y, "");
    }
  }

  function petWords(): string {
    return petRun.label() ?? "";
  }

  function placePet(layout: Layout) {
    const draw = petRun.draw();
    petNode.hidden = draw === null;
    if (draw === null) return;
    const label = petWords();
    if (petNode.getAttribute("aria-label") !== label) petNode.setAttribute("aria-label", label);
    const shownLabel = petNode.firstElementChild;
    if (shownLabel !== null && shownLabel.textContent !== label) shownLabel.textContent = label;
    const box = padded(boxOf(layout, petFoot(draw), draw.z, draw.z + petHeight(draw)));
    petNode.setAttribute("data-off", String(box.x + box.w < 0 || box.y + box.h < 0 || box.x > layout.w || box.y > layout.h));
    petNode.style.width = `${box.w.toFixed(1)}px`;
    petNode.style.height = `${box.h.toFixed(1)}px`;
    place(petNode, box.x, box.y, "");
  }

  function petChanged() {
    if (stopped || broken || view === null) return;
    const live = shownNow();
    if (live === null) return;
    placePet(live);
    hooks.pet();
    queuePaint(live);
  }

  function syncHires(current: FloorView) {
    const free = new Set(current.free.map(([x, y]) => `${x},${y}`));
    const desks = pack.desks.filter((desk) => free.has(`${desk.at[0]},${desk.at[1]}`));
    const key = desks.map((desk) => desk.id).join();
    if (key !== hiresKey) {
      hiresKey = key;
      for (const id of [...hireNodes.keys()]) if (!desks.some((desk) => desk.id === id)) hireNodes.delete(id);
      for (const desk of desks) {
        if (hireNodes.has(desk.id)) continue;
        const node = h("button", { type: "button", class: "floor-hire", id: `hire-desk-${desk.id}`, tabindex: "-1", "aria-haspopup": "dialog", "aria-label": `Hire someone at ${deskPlace(pack, desk)}`, "data-shown": "false" }, h("span", { class: "hire-plus", "aria-hidden": "true" }, "+"), h("span", { class: "hire-word" }, "Hire"));
        node.addEventListener("click", () => hooks.hire(desk, node));
        node.addEventListener("focus", () => {
          hireStop = desk.id;
          applyHireRoving();
        });
        hireNodes.set(desk.id, { desk, node });
      }
      keepFocus(element, () => hires.replaceChildren(...desks.map((desk) => hireNodes.get(desk.id)!.node)));
    }
    hires.hidden = desks.length === 0;
    hires.setAttribute("aria-label", desks.length === 1 ? "Empty desks, 1 free" : `Empty desks, ${desks.length} free`);
    applyHireRoving();
  }

  function applyHireRoving() {
    const ids = [...hireNodes.keys()];
    const stop = hireStop !== null && ids.includes(hireStop) ? hireStop : (ids[0] ?? null);
    for (const [id, { node }] of hireNodes) {
      node.setAttribute("tabindex", id === stop ? "0" : "-1");
      node.setAttribute("data-shown", String(id === hoverDesk));
      node.setAttribute("data-needed", String(hiringNeeded));
    }
  }

  function placeHires(layout: Layout) {
    for (const { desk, node } of hireNodes.values()) {
      const [x, y] = project(layout, desk.at[0] + 1, desk.at[1] + 0.5, 9);
      place(node, x, y, centred);
    }
  }

  function hireFocus(): string | null {
    const active = document.activeElement;
    for (const [id, { node }] of hireNodes) if (node === active) return id;
    return null;
  }

  function stepHire(command: Command): boolean {
    const from = hireFocus();
    if (from === null) return false;
    const ids = [...hireNodes.keys()];
    const at = ids.indexOf(from);
    const next =
      command.kind === "edge"
        ? command.end === "first"
          ? ids[0]
          : ids[ids.length - 1]
        : command.kind === "move"
          ? ids[(at + (command.dir === "left" || command.dir === "up" ? -1 : 1) + ids.length) % ids.length]
          : null;
    if (next === null || next === undefined) return false;
    hireNodes.get(next)?.node.focus();
    return true;
  }

  function settleTags(tags: Tag[], layout: Layout) {
    const door = doorNow();
    for (const [key, node] of tagNodes) {
      if (door.has(key.slice("tag-".length))) node.setAttribute("data-door", "");
      else node.removeAttribute("data-door");
    }
    const lifted = new Set(carriedList.map((entry) => entry.personaId));
    const placed = tags.flatMap((tag) => {
      const node = tagNodes.get(`tag-${tag.personaId}`);
      if (node) { if (lifted.has(tag.personaId)) node.setAttribute("data-lifted", ""); else node.removeAttribute("data-lifted"); }
      return node ? [{ node, level: tag.level, off: tag.off, free: tag.free, at: { x: tag.x, y: tag.y } }] : [];
    });
    for (const { node, level, off } of placed) {
      node.setAttribute("data-level", level);
      node.setAttribute("data-off", String(off));
    }
    const spots = new Map(placed.map(({ node, at, free }) => [node, free ? at : clampTag(at, { width: node.offsetWidth, height: node.offsetHeight }, layout)]));
    stackDoor(tags, spots, layout);
    for (const [node, spot] of spots) place(node, spot.x, spot.y, centred);
  }

  function restSize(node: HTMLElement, tag: Tag): Size {
    const text = `${tag.name}\u0000${tag.word}\u0000${tag.level}`;
    const known = restSizes.get(node);
    if (known?.text === text) return known.size;
    node.setAttribute("data-measure", "");
    const size = { w: node.offsetWidth, h: node.offsetHeight };
    node.removeAttribute("data-measure");
    restSizes.set(node, { text, size });
    return size;
  }

  function doorwayOf(layout: Layout, line: readonly string[]): Doorway {
    const headAt = (x: number, y: number): Point => project(layout, x, y, FIGURE_HEIGHT);
    const thingArea = (id: ThingId): Area => {
      const { thing } = things.find((entry) => entry.thing.id === id)!;
      return padded(boxOf(layout, thing.foot, thing.low, thing.high));
    };
    const cone = thingArea("cone");
    const you = thingArea("you");
    const desks = (view?.desks ?? []).flatMap((desk) => {
      const own = desk.seat?.at ?? desk.at;
      if (own === null || line.includes(desk.personaId)) return [];
      const head = headAt(own[0] + 1, own[1] - 0.5);
      const level = tagLevel(lodOf(layout.scale), desk.state.kind);
      const node = tagNodes.get(`tag-${desk.personaId}`);
      const { w, h } = level === "card" ? DESK_CARD : level === "dot" || node === undefined ? DESK_DOT : { w: node.offsetWidth, h: node.offsetHeight };
      return [{ head, tag: { x: head[0] - w / 2, y: head[1] - tagRaise(desk.state.kind, level, Number(highAt(pack, own))) - h, w, h } }];
    });
    const hireAreas = hiringNeeded
      ? [...hireNodes.values()].map(({ desk }) => {
          const [x, y] = project(layout, desk.at[0] + 1, desk.at[1] + 0.5, 9);
          return { x: x - HIRE_BADGE.w / 2, y: y - HIRE_BADGE.h / 2, ...HIRE_BADGE };
        })
      : [];
    return {
      scale: layout.scale,
      line: line.map((_, i) => headAt(...pack.queue[i].place)),
      desks: desks.map((desk) => desk.head),
      tags: [...desks.map((desk) => desk.tag), ...hireAreas],
      count: { x: cone.x + cone.w - CONE_COUNT.w, y: cone.y, ...CONE_COUNT },
      cone,
      owner: { x: you.x - 1.5 * layout.scale, y: you.y - layout.scale, w: you.w + 3 * layout.scale, h: you.h + layout.scale },
    };
  }

  function stackDoor(tags: readonly Tag[], spots: Map<HTMLElement, { x: number; y: number }>, layout: Layout) {
    const standing = standersNow();
    const ids = [...doorNow().keys()];
    const line = ids.flatMap((id) => {
      const node = tagNodes.get(`tag-${id}`);
      const tag = tags.find((candidate) => candidate.personaId === id);
      return node === undefined || tag === undefined ? [] : [{ id, node, size: restSize(node, tag) }];
    });
    const leads = new Map<HTMLElement, Lead>();
    if (line.length > 0) {
      const doorway = doorwayOf(layout, line.map(({ id }) => id));
      const sizes = line.map(({ size }) => size);
      const key = JSON.stringify([sizes, doorway]);
      if (lineLayout.key !== key) {
        const started = env.clock();
        lineLayout = { key, spots: lineSpots(doorway, sizes, layout, DOOR_GAP) };
        env.laid(env.clock() - started);
      }
      for (const [i, { id, node, size }] of line.entries()) {
        if (!standing.has(id) || !spots.has(node)) continue;
        const { left, top, lead } = lineLayout.spots[i];
        spots.set(node, { x: left + size.w / 2, y: top + size.h });
        if (lead !== null) leads.set(node, lead);
      }
    }
    for (const node of tagNodes.values()) {
      const lead = leads.get(node);
      const cue = node.querySelector<HTMLElement>(".tag-lead")!;
      cue.style.width = `${(lead?.length ?? 0).toFixed(1)}px`;
      cue.style.transform = `translate(${(lead?.dx ?? 0).toFixed(1)}px, ${(lead?.dy ?? 0).toFixed(1)}px) rotate(${(lead?.turn ?? 0).toFixed(3)}rad)`;
    }
  }

  function showHint(room: RoomId | null) {
    if (room === hintRoom) return;
    hintRoom = room;
    cancelHint?.();
    cancelHint = null;
    const live = shownNow();
    if (room === null || view === null || live === null) {
      roomHint.hidden = true;
      return;
    }
    const tag = roomTagsOf(pack, view, live).find((candidate) => candidate.id === room);
    if (tag === undefined) return;
    roomHint.textContent = tag.label;
    roomHint.hidden = false;
    place(roomHint, tag.x, tag.y, "");
    cancelHint = env.later(HINT_MS, () => {
      cancelHint = null;
      roomHint.hidden = true;
    });
  }

  function personBox(id: string): Area | null {
    const live = shownNow();
    const desk = view?.desks.find((candidate) => candidate.personaId === id);
    if (live === null || desk === undefined || desk.at === null) return null;
    const [x, y] = shownAt(0).get(id)?.pos ?? [desk.at[0] + 1, desk.at[1] - 0.5];
    const box = boxOf(live, figureFoot(x, y), 0, FIGURE_HEIGHT);
    return { x: box.x, y: box.y - TAG_ROOM, w: box.w, h: box.h + TAG_ROOM };
  }

  function thingBox(id: ThingId): Area | null {
    const live = shownNow();
    if (id === "pet") {
      const draw = petRun.draw();
      return live === null || draw === null ? null : padded(boxOf(live, petFoot(draw), draw.z, draw.z + petHeight(draw)));
    }
    const found = things.find(({ thing }) => thing.id === id)?.thing;
    return live === null || found === undefined ? null : padded(boxOf(live, found.foot, found.low, found.high));
  }

  function deskBox(deskId: string): Area | null {
    const live = shownNow();
    const desk = pack.desks.find((candidate) => candidate.id === deskId);
    return live === null || desk === undefined ? null : boxOf(live, footOf(desk.at[0] + 1, desk.at[1] + 0.5, 16, 8), 0, 9);
  }

  function roomBox(id: RoomId): Area | null {
    const live = shownNow();
    const rect = rectOf(pack, id);
    return live === null ? null : boxOf(live, { x0: rect.x, y0: rect.y, x1: rect.x + rect.w, y1: rect.y + rect.h }, 0, 0);
  }

  function freeDeskAt(x: number, y: number): PackDesk | null {
    const desk = deskAt(pack, x, y);
    return desk !== null && hireNodes.has(desk.id) ? (hireNodes.get(desk.id)?.desk ?? null) : null;
  }

  function layoutNow(): Layout | null {
    const { width, height } = env.measure(element);
    return width > 0 && height > 0 ? layoutOf(plan, width, height, camera) : null;
  }

  const moving = (): boolean => motionOn(preferred, env.reduced());

  function restsNow(at: number): Map<string, Rest> {
    const rests = restsOf(trips, at);
    if (game === null) return rests;
    for (const [id, stance] of stancesOf(game, env.clock() / 1000)) {
      const rest = rests.get(id);
      if (rest !== undefined) rests.set(id, { ...rest, ...stance });
    }
    return rests;
  }

  const restKey = (at: number): string => [...restsNow(at)].map(([id, rest]) => `${id}${rest.pose}${rest.facing}`).join();

  function ballNow() {
    return game === null ? null : ballAt(game, env.clock() / 1000);
  }

  function ballKey(): string {
    const ball = ballNow();
    return ball === null ? "" : `${ball.state}${ball.spin}:${Math.round(ball.pos[0] * 40)},${Math.round(ball.pos[1] * 40)},${Math.round(ball.z)}`;
  }

  function restsAt(at: number): Map<string, Walking> {
    const out = new Map<string, Walking>();
    for (const [id, rest] of restsNow(at)) out.set(id, { pos: rest.pos, facing: rest.facing, pose: rest.pose, from: rest.pos, progress: 1 });
    return out;
  }

  function standersNow(): Map<string, Walking> {
    const out = new Map<string, Walking>();
    for (const [id, { walk, goal, pos, facing, heading }] of walkState.figures)
      if (walk === null && !goal.seated && homes.has(id) && !trips.has(id)) out.set(id, { pos, facing, heading, pose: "still", from: pos, progress: 1 });
    return out;
  }

  const shownAt = (at: number): ReadonlyMap<string, Walking> => new Map([...standersNow(), ...walkMap, ...(restSig === "" ? [] : restsAt(at))]);

  const doorNow = () => (view === null ? new Map<string, string>() : doorWords(view, inLine));

  const fxShow = (): Show => (visible && env.visible() && moving() ? showAt(held, env.wall()) : nothing);

  const busyNow = (): ReadonlySet<string> => new Set([...shownAt(tick).keys(), ...carriedList.map((entry) => entry.personaId)]);

  function piecesFor(id: string): Piece[] {
    if (confetti?.id !== id) confetti = { id, pieces: confettiOf(id, [rectOf(pack, "pitch-deck"), rectOf(pack, "stealth-garage")]) };
    return confetti.pieces;
  }

  function effectsNow(current: FloorView): { plan: Plan; draw: DrawEffects | undefined } {
    const show = fxShow();
    if (!showing(show)) return { plan: quiet, draw: undefined };
    const plan = planFx(pack, current, show, busyNow());
    return { plan, draw: { confetti: show.ship === null ? null : { pieces: piecesFor(show.ship.id), age: show.ship.age / 1000 }, notices: plan.notices, touched: plan.touched } };
  }

  function keyOf(layout: Layout, theme: Theme, dpr: number): string {
    return JSON.stringify([view === null ? "" : sceneSignature(view), theme, env.tint().key, layout.w, layout.h, dpr, layout.cam, view !== null && moving() ? frameKey(view, pack, tick, standersNow()) : -1, walkMap.size === 0 ? 0 : walkRev, [...standersNow()].map(([id, stander]) => [id, stander.pos, stander.facing]), moving() ? restKey(tick) : "", game === null ? "" : ballKey(), view === null ? "" : [view.wall, view.usage, view.waiting, skyOf(env.wall()).key, conditionsKey(conditionsOf(view.outside ?? null, env.wall(), moving()))], showKey(fxShow()), moving() ? ownerKey(ownerNow()) : "", petRun.key(), carriedNow().map((entry) => (entry.hidden ? entry.personaId : [entry.personaId, entry.pos])), ringed]);
  }

  function shownNow(): Layout | null {
    const { width, height } = env.measure(element);
    return width > 0 && height > 0 ? layoutOf(plan, width, height, shown) : null;
  }

  function unavailable() {
    broken = true;
    hooks.unavailable();
  }

  function paint() {
    queued = false;
    const layout = shownNow();
    if (stopped || broken || view === null || layout === null) return;
    const theme = themeNow();
    const dpr = env.ratio();
    const key = keyOf(layout, theme, dpr);
    if (key === drawnKey) return;
    const tint = env.tint();
    const width = Math.round(layout.w * dpr);
    const height = Math.round(layout.h * dpr);
    if (canvas.width !== width) canvas.width = width;
    if (canvas.height !== height) canvas.height = height;
    const ctx = canvas.getContext?.("2d") ?? null;
    if (ctx === null) return unavailable();
    const started = env.clock();
    try {
      const wanted = sceneSignature(view);
      if (scene === null || sceneKey !== wanted) {
        scene = sceneOf(pack, view);
        sceneKey = wanted;
      }
      const fx = effectsNow(view);
      drawer.draw(ctx, { pack, scene: withPet(withBall(withCarried(withWalkers(withEffects(withFidget(scene, ownerNow()), fx.plan), shownAt(moving() ? tick : 0), ghosts), carriedNow()), ballNow()), petRun.draw()), layout, theme, dpr, tick: moving() ? tick : 0, motion: moving(), wall: view.wall, sky: skyOf(env.wall()), conditions: conditionsOf(view.outside ?? null, env.wall(), moving()), usage: view.usage, effects: fx.draw, waiting: view.waiting, tint, outline: ringed });
    } catch (error) {
      if (error instanceof NoContextError) return unavailable();
      throw error;
    }
    env.drawn(env.clock() - started);
    drawnKey = key;
  }

  function refresh(now = false) {
    if (stopped || broken || !visible || view === null) return;
    const layout = layoutNow();
    const live = shownNow();
    if (layout === null || live === null) return;
    const hadFocus = focusedId() !== null;
    const lod = lodOf(layout.scale);
    element.dataset.lod = lod;
    element.dataset.zoomed = String(camera.k > ZOOMED);
    const began = camera;
    const door = doorNow();
    latest = tagsOf(pack, view, layout, selected, live, tagWalkers(), focusedId()).map((tag) => {
      const reason = door.get(tag.personaId);
      return reason === undefined ? tag : { ...tag, word: reason, level: tag.level === "dot" ? "pill" : tag.level, label: `${tag.label} ${destinations.get(tag.personaId) ?? QUEUE_TEXT}: ${reason}.` };
    });
    syncTags(latest, view);
    syncThings(view);
    syncHires(view);
    if (camera !== began) return;
    applyRoving();
    settleTags(latest, layout);
    placeThings(live);
    placePet(live);
    placeHires(live);
    placeGlows(live);
    dragging.placed(live);
    hooks.moved();
    if (now && keyOf(live, themeNow(), env.ratio()) !== drawnKey) paint();
    else queuePaint(live);
    const stop = stopId();
    if (hadFocus && focusedId() === null && stop !== null) tagNodes.get(`tag-${stop}`)?.focus();
  }

  function queuePaint(live: Layout) {
    if (queued || keyOf(live, themeNow(), env.ratio()) === drawnKey) return;
    queued = true;
    env.frame(paint);
  }

  function syncMotion() {
    const state = { on: moving(), reduced: env.reduced() };
    if (lastMotion !== null && lastMotion.on === state.on && lastMotion.reduced === state.reduced) return;
    const turnedOff = lastMotion !== null && lastMotion.on && !state.on;
    lastMotion = state;
    if (turnedOff) {
      tween = null;
      shown = camera;
    }
    hooks.motion(state);
  }

  function syncLoop() {
    const open = !stopped && visible && env.visible();
    const want = loopWanted({ motion: moving(), animating: view !== null && (animating(view, standersNow()) || playing(trips) || game !== null), walking: false, visible: open });
    if (want && cancelTick === null) cancelTick = env.later(TICK_MS, onTick);
    if (!want && cancelTick !== null) {
      cancelTick();
      cancelTick = null;
    }
    const walk = loopWanted({ motion: moving(), animating: false, walking: isWalking(walkState), visible: open });
    if (walk && !walkQueued) {
      walkQueued = true;
      lastFrame ??= env.clock();
      env.frame(walkFrame);
    }
    if (!walk) lastFrame = null;
    if (!open || !moving()) held = [];
    else if (held.some((mark) => env.wall() - mark.at >= KEEP_MS)) held = held.filter((mark) => env.wall() - mark.at < KEEP_MS);
    const show = fxShow();
    if ((show.ship !== null || show.pending) && !fxQueued) {
      fxQueued = true;
      env.frame(effectFrame);
    }
    const left = show.ship !== null || show.pending ? null : remainingMs(show);
    if (left === null) {
      cancelFxEnd?.();
      cancelFxEnd = null;
      fxEndAt = null;
    } else if (fxEndAt === null || Math.abs(fxEndAt - (env.wall() + left)) > 1) {
      cancelFxEnd?.();
      fxEndAt = env.wall() + left;
      cancelFxEnd = env.later(Math.ceil(left) + 1, onFxEnd);
    }
    const deadline = open && moving() ? deadlineOf(life) : null;
    if (deadline === null) {
      cancelWake?.();
      cancelWake = null;
      wakeAt = null;
    } else if (wakeAt !== deadline) {
      cancelWake?.();
      wakeAt = deadline;
      cancelWake = env.later(Math.max(WAKE_MIN_MS, deadline * 1000 - env.clock()), onWake);
    }
    syncFidget(open);
    syncSky(open);
  }

  function syncSky(open: boolean) {
    const now = env.wall();
    const watching = open && view !== null && view.outside !== undefined && moving();
    const due = watching ? Math.min(skyDueIn(now), conditionsDueIn(view?.outside ?? null, now, true) ?? Infinity) : null;
    if (due === null) {
      cancelSky?.();
      cancelSky = null;
      skyAt = null;
    } else if (skyAt === null || Math.abs(skyAt - (now + due)) > 1000) {
      cancelSky?.();
      skyAt = now + due;
      cancelSky = env.later(Math.max(WAKE_MIN_MS, due), onSky);
    }
  }

  function onSky() {
    cancelSky = null;
    skyAt = null;
    if (stopped || broken || view === null) return;
    syncLoop();
    const live = shownNow();
    if (visible && live !== null) queuePaint(live);
  }

  const reactionAge = (): number => (fxShow().ship?.age ?? 0) / 1000;

  const ownerNow = (): OwnerFrame => (reaction !== null ? reactionFrame(reaction, reactionAge()) : fidget === null ? STILL : frameOf(fidget, env.clock() / 1000));

  const ownerText = (): string | null => reaction?.words ?? fidgetText(fidget);

  function reactionNow(open: boolean): Reaction | null {
    if (!open || view === null) return null;
    const shipped = held.find((mark) => mark.id === fxShow().ship?.id);
    const shown = view.usage.shown;
    return reactionOf({ push: pushWaiting(view), level: shown.kind === "known" ? shown.level : null, shipped: shipped?.kind === "ship" && shipped.what === "goal" ? { what: shipped.what } : null });
  }

  function syncFidget(open: boolean) {
    const rng = env.fidget;
    const said = ownerText();
    reaction = moving() ? reactionNow(open) : null;
    const now = open && moving() && rng !== null && reaction === null ? env.clock() / 1000 : null;
    const next = now === null || rng === null ? null : stepFidget(fidget, now, rng);
    fidget = next;
    if (ownerText() !== said) hooks.fidget();
    if (now === null || next === null) {
      cancelFidget?.();
      cancelFidget = null;
      fidgetAt = null;
      return;
    }
    const turning = turningAt(next, now);
    if (turning && !fidgetQueued) {
      fidgetQueued = true;
      env.frame(fidgetFrame);
    }
    const due = turning ? null : dueOf(next, now);
    if (due === null) {
      cancelFidget?.();
      cancelFidget = null;
      fidgetAt = null;
    } else if (fidgetAt !== due) {
      cancelFidget?.();
      fidgetAt = due;
      cancelFidget = env.later(Math.max(WAKE_MIN_MS, due * 1000 - env.clock()), onFidget);
    }
  }

  function onFidget() {
    cancelFidget = null;
    fidgetAt = null;
    if (stopped || broken || view === null) return;
    syncLoop();
    const live = shownNow();
    if (visible && live !== null) queuePaint(live);
  }

  function fidgetFrame() {
    fidgetQueued = false;
    if (stopped || broken || view === null) return;
    syncLoop();
    if (visible && shownNow() !== null) paint();
  }

  function effectFrame() {
    fxQueued = false;
    if (stopped || broken || view === null) return;
    syncLoop();
    if (visible && shownNow() !== null) paint();
  }

  function onFxEnd() {
    cancelFxEnd = null;
    fxEndAt = null;
    if (stopped || broken || view === null) return;
    syncLoop();
    if (visible && shownNow() !== null) paint();
  }

  function admitMarks(next: FloorView) {
    const { seen, fresh } = admitEffects(seenMarks, next.effects, visible && env.visible());
    seenMarks = seen;
    if (fresh.length === 0) return;
    held = [...held, ...fresh];
    const calmIds = view === null ? [] : peopleNow(view).flatMap((person) => (person.idle ? [person.id] : []));
    const drilled = fresh.some((mark) => mark.kind === "siren") && moving() ? beginDrill(calmIds) : false;
    const looked = (mark: EffectMark): boolean => mark.kind === "heads" && moving() && glancers(next, pack, new Set(mark.away), busyNow()).size > 0;
    const words = fresh.map((mark) => effectText(mark, roomLabel(pack, "fishbowl"), looked(mark), drilled));
    notice = words[words.length - 1];
    env.speak(words.join(" "));
    cancelNotice?.();
    cancelNotice = env.later(NOTE_MS, () => {
      notice = null;
      cancelNotice = null;
      hooks.noticed();
    });
    hooks.noticed();
  }

  function beginDrill(calmIds: readonly string[]): boolean {
    const now = env.clock() / 1000;
    const started = startDrill(drill, now, calmIds);
    if (started === null) return false;
    drill = started;
    setLife(release(life, started.ids));
    cancelDrill?.();
    cancelDrill = env.later(Math.max(WAKE_MIN_MS, drillEnd(started) * 1000 - env.clock()), () => {
      cancelDrill = null;
      if (stopped || broken) return;
      drill = null;
      update();
    });
    queueUpdate();
    return true;
  }

  function onWake() {
    cancelWake = null;
    wakeAt = null;
    update();
  }

  function tagWalkers(): ReadonlyMap<string, Walking> {
    const placed = shownAt(0);
    if (carriedList.length === 0) return placed;
    const held = carriedList.flatMap((entry) => (view?.desks.some((desk) => desk.personaId === entry.personaId) ? [[entry.personaId, { pos: entry.pos, facing: 0, pose: "still", from: entry.pos, progress: 1 }] as const] : []));
    return new Map<string, Walking>([...placed, ...held]);
  }

  function carriedNow(): Carried[] {
    const falling = cursor.falling();
    if (falling.size === 0) return carriedList;
    const listed = new Set(carriedList.map((entry) => entry.personaId));
    const landing = [...falling].flatMap(([personaId, look]) => (listed.has(personaId) ? [] : [{ personaId, look, pos: [0, 0] as Waypoint, hidden: true }]));
    return [...carriedList.map((entry) => (falling.has(entry.personaId) ? { ...entry, hidden: true } : entry)), ...landing];
  }

  function setCarried(list: Carried[], released: { id: string; pos: Waypoint; standing?: boolean }[]) {
    carriedList = list;
    for (const { id, pos, standing } of released) if (targets.has(id)) walkState = { ...walkState, figures: new Map(walkState.figures).set(id, placed({ place: pos, facing: 0, seated: standing !== true })) };
    update();
  }

  function setLife(next: Life) {
    if (next === life) return;
    life = next;
    trips = awayOf(next, pack.leisure);
  }

  function arrivedNow(): Set<string> {
    const here = new Set<string>();
    for (const [id, { spot, there }] of trips) if (!there && reached(walkState, id, spotTarget(spot))) here.add(id);
    return here;
  }

  function wording(): Map<string, string> {
    const wanted = new Map<string, string>();
    const known = (id: string) => view?.desks.find((candidate) => candidate.personaId === id);
    for (const id of walkMap.keys()) {
      const desk = known(id);
      const trip = trips.get(id);
      if (desk !== undefined) wanted.set(id, trip !== undefined && !trip.there ? goingText(trip.spot) : drill?.ids.includes(id) ? DRILL_TEXT : walkText(pack, desk));
    }
    for (const [id, { spot, there }] of trips) if (there && known(id) !== undefined) wanted.set(id, spot.circle === undefined ? breakText(spot) : circleText(id));
    for (const [id, target] of queueTargets(pack, inLine)) wanted.set(id, reached(walkState, id, target) ? QUEUE_TEXT : QUEUE_GOING);
    return wanted;
  }

  function circleText(id: string): string {
    if (game === null || !game.ring.includes(id)) return waitText;
    const name = (other: string) => view?.desks.find((candidate) => candidate.personaId === other)?.name ?? other;
    const others = game.ring.filter((other) => other !== id);
    return id === game.thrower ? throwText(others.map(name)) : chantText(name(game.thrower), others.map(name));
  }

  function onlyWanderers(): boolean {
    const wandering = wanderers(life);
    return [...walkMap.keys()].every((id) => wandering.has(id));
  }

  function setWalk(next: WalkState) {
    const was = isWalking(walkState);
    walkState = next;
    const arrived = arrivedNow();
    const at = env.clock() / 1000;
    setLife(capLone(arrive(life, arrived, at), arrived, pack.leisure, at));
    walkMap = walkingOf(next);
    const resting = [...trips].flatMap(([id, trip]) => (trip.there ? [`${id}:${trip.spot.id}`] : [])).join();
    if (was || walkMap.size > 0 || resting !== restSig) walkRev += 1;
    restSig = resting;
    refreshWording();
    syncGame();
  }

  function refreshWording() {
    const wanted = wording();
    const changed = wanted.size !== destinations.size || [...wanted].some(([id, text]) => destinations.get(id) !== text);
    destinations = wanted;
    if (changed) hooks.walking();
  }

  function queueUpdate() {
    if (updateQueued) return;
    updateQueued = true;
    env.frame(() => {
      updateQueued = false;
      if (!stopped && !broken) update();
    });
  }

  function syncGame() {
    const now = env.clock() / 1000;
    const rng = env.wander;
    const open = !stopped && visible && env.visible() && moving() && rng !== null;
    const before = game;
    if (!open) game = null;
    else if (game === null) {
      const here = circleOf(trips);
      const coming = [...trips.values()].some((trip) => !trip.there && trip.spot.circle !== undefined);
      const started = here.size >= MIN_PLAYERS && !coming ? startGame(env.gameId(), here, now, rng) : null;
      if (started !== null) {
        game = started;
        setLife(stayUntil(life, started.ring, now + MAX_SECONDS));
      }
    } else {
      const here = circleOf(trips);
      let next = game;
      for (const id of game.ring) if (!here.has(id)) next = leaveGame(next, id, now, rng);
      next = stepGame(next, now, rng);
      const record = recordOf(next);
      if (record !== null) {
        next = posted(next);
        hooks.played(record);
      }
      game = next;
      if (finished(next)) {
        game = null;
        setLife(sendBack(life, next.ring, now, rng));
        targets = compose();
        setWalk(advanced(0));
        queueUpdate();
      }
    }
    const sig = game === null ? "" : `${game.id}|${game.ring.join()}`;
    if (sig === gameSig && before === game) return;
    gameSig = sig;
    refreshWording();
  }

  const compose = (): ReadonlyMap<string, Target> =>
    new Map<string, Target>([
      ...homes,
      ...[...trips].flatMap(([id, trip]) => (homes.has(id) ? [[id, spotTarget(trip.spot)] as const] : [])),
      ...[...queueTargets(pack, inLine)].filter(([id]) => homes.has(id)),
      ...[...drillTargets(drill, env.clock() / 1000, entrance)].filter(([id]) => homes.has(id)),
      ...[...ghosts.keys()].map((id) => [id, exit] as const),
    ]);

  const peopleNow = (current: FloorView): Person[] => {
    const held = new Set(carriedList.map((entry) => entry.personaId));
    const out = new Set(drill?.ids ?? []);
    return current.desks.flatMap((desk) => (desk.at === null || held.has(desk.personaId) ? [] : [{ id: desk.personaId, idle: desk.state.kind === "idle" && !desk.atWarRoom && !out.has(desk.personaId) }]));
  };

  function stepIdle() {
    setLife(env.wander === null || view === null ? calm : stepLife(life, env.clock() / 1000, peopleNow(view), pack.leisure, env.wander, game !== null, isFriday(env.wall())));
  }

  function putAt(at: ReadonlyMap<string, Target>) {
    if (at.size === 0) return;
    const figures = new Map(walkState.figures);
    for (const [id, target] of at) if (homes.has(id)) figures.set(id, placed(target));
    walkState = { ...walkState, figures };
    walkMap = walkingOf(walkState);
    walkRev += 1;
  }

  function wakeFor(due: number | null) {
    if (due === dueAt) return;
    cancelDue?.();
    dueAt = due;
    cancelDue =
      due === null
        ? null
        : env.later(Math.max(WAKE_MIN_MS, due - env.wall()), () => {
            dueAt = null;
            if (!stopped && !broken) update();
          });
  }

  function stepQueue(open: boolean) {
    const away = new Set([...carriedList.map((entry) => entry.personaId), ...cursor.falling().keys(), ...(drill?.ids ?? [])]);
    const now = env.wall();
    const ready = view?.needsReady === true;
    const next = open && ready ? lineOf(view!, now, away, new Set(inLine)) : [];
    if (!open) putAt(new Map(inLine.flatMap((id) => (homes.has(id) ? [[id, homes.get(id)!] as const] : []))));
    else if (arriving) putAt(queueTargets(pack, next));
    arriving = !open || (arriving && !ready);
    inLine = next;
    wakeFor(open && view !== null ? nextDue(view, now, away) : null);
  }

  function calmDown() {
    inLine = [];
    wakeFor(null);
    drill = null;
    cancelDrill?.();
    cancelDrill = null;
    setLife(calm);
    ghosts.clear();
    crowd = { joined: new Set(), left: new Set() };
    targets = compose();
    setWalk(settle(targets));
  }

  function admitCrowd(open: boolean) {
    const pending = crowd;
    crowd = { joined: new Set(), left: new Set() };
    if (!open) return;
    const admitted = admit(walkState, pending, ghosts, looks, new Set(carriedList.map((entry) => entry.personaId)), entrance);
    walkState = admitted.state;
    ghosts.clear();
    for (const [id, look] of admitted.ghosts) ghosts.set(id, look);
  }

  function retarget() {
    const before = homes;
    homes = new Map((view?.desks ?? []).flatMap((desk) => (desk.at === null ? [] : [[desk.personaId, seatTarget(desk.at)] as const])));
    setLife(release(life, [...homes].filter(([id, target]) => before.has(id) && (before.get(id)!.place[0] !== target.place[0] || before.get(id)!.place[1] !== target.place[1])).map(([id]) => id)));
    const open = visible && env.visible();
    if (!open) hiddenSince ??= env.clock();
    else if (hiddenSince !== null) {
      const gone = (env.clock() - hiddenSince) / 1000;
      hiddenSince = null;
      if (gone > HIDDEN_SNAP) {
        calmDown();
        arriving = moving();
        if (moving()) {
          stepIdle();
          stepQueue(true);
          targets = compose();
          refreshWording();
        }
        return;
      }
    }
    if (!moving()) {
      if (open) arriving = false;
      calmDown();
      return refreshWording();
    }
    admitCrowd(open);
    if (open) stepIdle();
    stepQueue(open);
    syncGame();
    targets = compose();
    refreshWording();
    if (planQueued) return;
    planQueued = true;
    env.frame(planFrame);
  }

  function advanced(seconds: number): WalkState {
    const reaped = reap(advance(walkState, seconds, targets, lazyFinder), new Set(ghosts.keys()));
    const { gone } = reaped;
    const state = holdFalling(reaped.state);
    for (const id of gone) ghosts.delete(id);
    if (gone.length > 0) targets = compose();
    return state;
  }

  function holdFalling(next: WalkState): WalkState {
    const dropping = cursor.falling();
    if (dropping.size === 0) return next;
    const figures = new Map(next.figures);
    for (const id of dropping.keys()) {
      const before = walkState.figures.get(id);
      if (before !== undefined && figures.has(id)) figures.set(id, before);
    }
    return { ...next, figures };
  }

  function planFrame() {
    planQueued = false;
    if (stopped || broken || view === null) return;
    const was = isWalking(walkState);
    setWalk(moving() ? advanced(0) : settle(targets));
    if (was || isWalking(walkState)) refresh(true);
    syncLoop();
  }

  function walkFrame() {
    walkQueued = false;
    if (stopped || broken || view === null || !visible || !env.visible() || !moving() || !isWalking(walkState)) {
      lastFrame = null;
      const live = shownNow();
      if (!stopped && !broken && visible && live !== null) queuePaint(live);
      return;
    }
    const now = env.clock();
    if (lastFrame !== null && now - lastFrame < WANDER_FRAME_MS && onlyWanderers()) {
      walkQueued = true;
      env.frame(walkFrame);
      return;
    }
    const seconds = lastFrame === null ? 0 : clamp((now - lastFrame) / 1000, 0, MAX_FRAME);
    lastFrame = now;
    setWalk(advanced(seconds));
    refresh(true);
    syncLoop();
  }

  function onTick() {
    cancelTick = null;
    tick += 1;
    syncGame();
    const live = shownNow();
    if (!stopped && !broken && visible && live !== null && !walkQueued) queuePaint(live);
    syncLoop();
  }

  function settleBearing() {
    const { width, height } = env.measure(element);
    if (width <= 0 || height <= 0) return;
    const next = bearingOf(plan, width, height, bearing);
    if (next === bearing) return;
    bearing = next;
    if (turnedByHand || turning !== null) return;
    pan = null;
    tween = null;
    camera = shown = bearingCamera(plan, camera.r, next);
  }

  function update() {
    settleBearing();
    syncMotion();
    retarget();
    petRun.configure(env.pet());
    petRun.sync(view, !stopped && visible && env.visible(), moving());
    refresh();
    syncLoop();
    cursor.changed();
  }

  function stepTween() {
    tweenQueued = false;
    if (tween === null || stopped) return;
    const elapsed = env.clock() - tween.start;
    shown = cameraAt(tween.from, camera, elapsed);
    tween.mix = glideMix(elapsed);
    if (elapsed >= PAN_MS) tween = null;
    else {
      tweenQueued = true;
      env.frame(stepTween);
    }
    refresh(!walkQueued);
  }

  function moveCamera(next: Camera, instant = false) {
    if (sameCamera(next, camera) && !(instant && tween !== null)) return;
    pan = null;
    camera = next;
    if (instant || !moving()) {
      tween = null;
      shown = next;
    } else {
      tween = { from: shown, start: env.clock(), mix: 0 };
      if (!tweenQueued) {
        tweenQueued = true;
        env.frame(stepTween);
      }
    }
    update();
  }

  function startGlows(arrivals: Arrival[]) {
    if (!visible) return;
    for (const arrival of arrivals) {
      glowNodes.get(arrival.personaId)?.remove();
      glowNodes.delete(arrival.personaId);
      if (glowNodes.size >= MAX_GLOWS) continue;
      const node = h("span", { class: "floor-glow", "data-state": arrival.kind });
      node.addEventListener("animationend", () => {
        node.remove();
        glowNodes.delete(arrival.personaId);
      });
      glows.append(node);
      glowNodes.set(arrival.personaId, node);
    }
  }

  function clearGlows() {
    for (const node of glowNodes.values()) node.remove();
    glowNodes.clear();
  }

  function placeGlows(layout: Layout) {
    for (const [id, node] of [...glowNodes]) {
      const desk = view?.desks.find((candidate) => candidate.personaId === id);
      if (!moving() || !env.visible() || desk === undefined || desk.at === null || !isAttention(desk.state.kind)) {
        node.remove();
        glowNodes.delete(id);
        continue;
      }
      const walker = shownAt(0).get(id);
      const at = glowAt(layout, walker === undefined ? desk.at : deskOfPlace(walker.pos));
      place(node, at.x, at.y, ` scale(${at.sx.toFixed(3)}, ${at.sy.toFixed(3)})`);
    }
  }

  function seatOf(id: string | null): [number, number] | null {
    return id === null ? null : (view?.desks.find((desk) => desk.personaId === id)?.at ?? null);
  }

  function whereIs(id: string | null): [number, number] | null {
    const figure = id === null ? undefined : shownAt(0).get(id);
    return figure === undefined ? seatOf(id) : deskOfPlace(figure.pos);
  }

  function keepSelectionInView(next: Camera): Camera {
    const at = whereIs(focusedId() ?? selected);
    const { width, height } = env.measure(element);
    if (at === null || next.k <= ZOOMED || width <= 0 || height <= 0) return next;
    return revealCamera(plan, layoutOf(plan, width, height, next), at);
  }

  function zoomBy(factor: number) {
    moveCamera(keepSelectionInView(zoomCamera(plan, camera, factor)));
  }

  function deskZoom(id: string) {
    const at = whereIs(id);
    if (at === null) return;
    moveCamera(clampCamera(plan, { ...camera, x: at[0] + 1, y: at[1], k: DESK_ZOOM }));
  }

  function fitView() {
    const { width, height } = env.measure(element);
    if (width > 0 && height > 0) bearing = bearingOf(plan, width, height);
    turnedByHand = false;
    const before = degreesOf(camera.r);
    const next = bearingCamera(plan, camera.r, bearing ?? 0);
    moveCamera(next);
    if (degreesOf(next.r) !== before) env.speak(turnedText(next.r));
  }

  function turnBy(way: "left" | "right") {
    turnedByHand = true;
    moveCamera(keepSelectionInView(turnCamera(camera, way === "right" ? 1 : -1)));
    env.speak(turnedText(camera.r));
  }

  function pointsNow(): { id: string; x: number; y: number }[] {
    const layout = layoutNow();
    return layout === null
      ? []
      : latest.map((tag) => {
          const [x, y] = project(layout, tag.at[0] + 1, tag.at[1] - 0.5);
          return { id: tag.personaId, x, y };
        });
  }

  function run(command: Command): boolean {
    switch (command.kind) {
      case "zoom":
        zoomBy(command.way === "in" ? ZOOM_STEP : 1 / ZOOM_STEP);
        return true;
      case "fit":
        fitView();
        return true;
      case "turn":
        turnBy(command.way);
        return true;
      case "help":
        hooks.help();
        return true;
      case "menu":
      case "needs": {
        const found = things.find(({ thing }) => thing.id === (command.kind === "menu" ? "console" : "cone"));
        if (found === undefined) return false;
        hooks.thing(found.thing.id, found.node);
        return true;
      }
      case "list":
        hooks.list();
        return true;
      case "describe":
        hooks.describe();
        return true;
      case "clear":
        if (selected === null) return false;
        choose(null);
        return true;
      case "monitor": {
        const id = focusedId() ?? selected;
        if (id === null) return false;
        hooks.monitor(id);
        return true;
      }
      case "move":
      case "room":
      case "edge": {
        const from = focusedId();
        if (from === null) return stepHire(command);
        const seats = latest.map((tag) => ({ id: tag.personaId, room: tag.room }));
        const next = command.kind === "move" ? nearestId(pointsNow(), from, command.dir) : command.kind === "room" ? roomStep(seats, from, command.step) : edgeId(seats.map((seat) => seat.id), command.end);
        if (next !== null) tagNodes.get(`tag-${next}`)?.focus();
        return true;
      }
    }
  }

  canvas.addEventListener("contextlost", (event) => event.preventDefault());
  canvas.addEventListener("contextrestored", () => {
    drawer = createDrawer(env.canvas);
    drawnKey = "";
    update();
  });

  const standingFigures = (current: FloorView) => {
    const figures = shownAt(0);
    return current.desks.flatMap((desk) => {
      if (desk.at === null) return [];
      const [x, y] = figures.get(desk.personaId)?.pos ?? [desk.at[0] + 1, desk.at[1] - 0.5];
      return [{ id: desk.personaId, x, y }];
    });
  };

  function clickable(target: EventTarget | null, x: number, y: number): boolean {
    if (target !== canvas) {
      for (let node = target as Element | null; node !== null && node !== element; node = node.parentElement) if (node.localName === "button" || node.localName === "a") return true;
      return false;
    }
    const layout = shownNow();
    if (layout === null || view === null) return false;
    const [wx, wy] = unproject(layout, x, y);
    return figureAt(layout, standingFigures(view), x, y) !== null || deskAt(pack, wx, wy) !== null || inCircle(pack, wx, wy);
  }

  function hover(event: PointerEvent, x: number, y: number) {
    if (event.pointerType !== "mouse" || dragging.lifted() || turning !== null) return;
    if (hireNodes.get(hoverDesk ?? "")?.node === event.target) return;
    const layout = shownNow();
    if (event.target !== canvas || layout === null) {
      setHover(null, false);
      if (event.target !== canvas) showHint(null);
      return;
    }
    const [wx, wy] = unproject(layout, x, y);
    const desk = freeDeskAt(wx, wy);
    setHover(desk?.id ?? null, desk === null && inCircle(pack, wx, wy) && view !== null && figureAt(layout, standingFigures(view), x, y) === null);
    showHint(roomAt(pack, wx, wy));
  }

  let altHeld = false;
  let peeking: string | null = null;
  let lastAt: { x: number; y: number; over: boolean; canvas: boolean } | null = null;

  function peekAt(alt: boolean) {
    const layout = shownNow();
    const id = alt && lastAt !== null && lastAt.over && layout !== null && view !== null && !dragging.lifted() && turning === null ? figureAt(layout, standingFigures(view), lastAt.x, lastAt.y) : null;
    if (id === peeking) return;
    peeking = id;
    hooks.peek(id);
  }

  function setHover(desk: string | null, circle: boolean) {
    const over = desk !== null || circle;
    if (element.dataset.over !== String(over)) element.dataset.over = String(over);
    things.find(({ thing }) => thing.id === "circle")?.node.setAttribute("data-hover", String(circle));
    if (desk === hoverDesk) return;
    hoverDesk = desk;
    applyHireRoving();
  }

  function ringNow(): string | null {
    const layout = shownNow();
    if (lastAt === null || !lastAt.canvas || layout === null || view === null || dragging.lifted() || turning !== null) return null;
    return figureAt(layout, standingFigures(view), lastAt.x, lastAt.y);
  }

  function refreshRing() {
    const next = ringNow();
    if (next === ringed) return;
    ringed = next;
    queueUpdate();
  }

  function pointAt(event: PointerEvent) {
    if (event.pointerType !== "mouse") {
      lastAt = null;
      refreshRing();
      peekAt(false);
      return cursor.point(null, false);
    }
    cursor.shift(event.shiftKey === true);
    const origin = env.origin(element);
    const x = event.clientX - origin.x;
    const y = event.clientY - origin.y;
    cursor.point({ x, y }, clickable(event.target, x, y));
    hover(event, x, y);
    lastAt = { x, y, over: event.target === canvas || String((event.target as Element | null)?.className ?? "").includes("floor-tag"), canvas: event.target === canvas };
    refreshRing();
    if ((event.altKey === true) !== altHeld) {
      altHeld = event.altKey === true;
      hooks.alt(altHeld);
    }
    peekAt(altHeld);
  }

  const spread = (): number => {
    const [a, b] = [...touches.values()];
    return a === undefined || b === undefined ? 0 : Math.hypot(a.x - b.x, a.y - b.y);
  };

  const middleOf = (): { x: number; y: number } => {
    const points = [...touches.values()];
    const origin = env.origin(element);
    return { x: points.reduce((sum, point) => sum + point.x, 0) / points.length - origin.x, y: points.reduce((sum, point) => sum + point.y, 0) / points.length - origin.y };
  };

  const turnPress = (event: PointerEvent): boolean => event.button === 2 || (event.button === 0 && event.ctrlKey === true && event.pointerType === "mouse");

  element.addEventListener("contextmenu", (event) => event.preventDefault());
  element.addEventListener("pointerdown", (event) => {
    floorPress = null;
    thingPress = { x: event.clientX, y: event.clientY };
    if (event.pointerType === "touch") {
      touches.set(event.pointerId, { x: event.clientX, y: event.clientY });
      if (touches.size === 2) {
        const layout = layoutNow();
        for (const id of touches.keys()) dragging.abort({ pointerId: id, clientX: event.clientX, clientY: event.clientY });
        pan = null;
        pinch = layout === null ? null : { distance: spread(), layout };
        return;
      }
    }
    if (turnPress(event)) {
      event.preventDefault();
      if (tween !== null) moveCamera({ ...shown }, true);
      const under = shownNow();
      const origin = env.origin(element);
      const person = event.button === 2 && under !== null && view !== null && event.target === canvas ? figureAt(under, standingFigures(view), event.clientX - origin.x, event.clientY - origin.y) : null;
      turning = { id: event.pointerId, x: event.clientX, from: camera.r, person, right: event.button === 2 };
      element.setPointerCapture?.(event.pointerId);
      pointAt(event);
      return;
    }
    if (event.button === 0) cursor.press(true);
    pointAt(event);
    const onThing = things.some(({ node }) => node === event.target) || event.target === petNode;
    if ((event.target !== canvas && !onThing) || event.button !== 0) return;
    if (tween !== null) moveCamera({ ...shown, r: camera.r }, true);
    const layout = shownNow();
    if (layout === null) return;
    const origin = env.origin(element);
    const x = event.clientX - origin.x;
    const y = event.clientY - origin.y;
    if (event.target === canvas) {
      const id = view === null ? null : figureAt(layout, standingFigures(view), x, y);
      const [wx, wy] = unproject(layout, x, y);
      const desk = id === null ? freeDeskAt(wx, wy) : null;
      floorPress = id !== null ? null : { x: event.clientX, y: event.clientY, id: event.pointerId, moved: 0, at: desk !== null ? "desk" : inCircle(pack, wx, wy) ? "circle" : "floor", desk };
      const grabbed = id !== null && dragging.press(id, "figure", event);
      if (grabbed && event.pointerType !== "touch") return;
    }
    if (camera.k <= ZOOMED) return;
    pan = { x: event.clientX, y: event.clientY, layout, id: event.pointerId, held: false };
  });
  element.addEventListener("pointermove", (event) => {
    if (touches.has(event.pointerId)) touches.set(event.pointerId, { x: event.clientX, y: event.clientY });
    if (pinch !== null && touches.size >= 2) {
      const middle = middleOf();
      moveCamera(zoomAt(plan, pinch.layout, spread() / Math.max(1, pinch.distance), middle.x, middle.y), true);
      return;
    }
    if (turning !== null && event.pointerId === turning.id) {
      moveCamera({ ...camera, r: dragTurn(turning.from, event.clientX - turning.x) }, true);
      pointAt(event);
      return;
    }
    dragging.move(event);
    pointAt(event);
    if (floorPress !== null && event.pointerId === floorPress.id) floorPress.moved = Math.max(floorPress.moved, Math.hypot(event.clientX - floorPress.x, event.clientY - floorPress.y));
    if (pan === null) return;
    const held = pan;
    if (!held.held) {
      if (Math.hypot(event.clientX - held.x, event.clientY - held.y) <= CLICK_SLOP) return;
      held.held = true;
      element.setPointerCapture?.(held.id);
    }
    moveCamera(panCamera(plan, held.layout, event.clientX - held.x, event.clientY - held.y), true);
    pan = held;
  });
  element.addEventListener("pointerup", (event) => {
    touches.delete(event.pointerId);
    if (touches.size < 2) pinch = null;
    if (turning !== null && event.pointerId === turning.id) {
      const before = degreesOf(turning.from);
      const quick = turning.person !== null && Math.abs(event.clientX - turning.x) <= CLICK_SLOP ? turning.person : null;
      turning = null;
      const next = snapTurn(camera.r);
      const turned = degreesOf(next) !== before;
      if (quick !== null) {
        moveCamera({ ...camera, r: next });
        hooks.quick(quick);
        pointAt(event);
        return;
      }
      turnedByHand ||= turned;
      moveCamera({ ...camera, r: next });
      if (turned) env.speak(turnedText(next));
      pointAt(event);
      return;
    }
    const press = floorPress;
    floorPress = null;
    const lifted = dragging.lifted();
    dragging.release(event);
    pan = null;
    cursor.press(false);
    pointAt(event);
    if (press === null || press.id !== event.pointerId || lifted || Math.max(press.moved, Math.hypot(event.clientX - press.x, event.clientY - press.y)) > CLICK_SLOP) return;
    if (press.at === "desk" && press.desk !== null) {
      const node = hireNodes.get(press.desk.id)?.node;
      if (node !== undefined) hooks.hire(press.desk, node);
    } else if (press.at === "circle") {
      const node = things.find(({ thing }) => thing.id === "circle")?.node;
      if (node !== undefined) hooks.thing("circle", node);
    } else hooks.dismiss();
  });
  element.addEventListener("pointercancel", (event) => {
    touches.delete(event.pointerId);
    if (touches.size < 2) pinch = null;
    if (turning !== null && event.pointerId === turning.id) {
      turnedByHand ||= degreesOf(snapTurn(camera.r)) !== degreesOf(turning.from);
      turning = null;
      moveCamera({ ...camera, r: snapTurn(camera.r) });
    }
    floorPress = null;
    dragging.abort(event);
    pan = null;
    cursor.press(false);
    cursor.point(null, false);
  });
  element.addEventListener("pointerleave", () => {
    lastAt = null;
    refreshRing();
    peekAt(false);
    cursor.point(null, false);
    setHover(null, false);
    showHint(null);
  });
  element.addEventListener("keyup", (event) => {
    if (event.key === "Shift") cursor.shift(false);
  });
  element.addEventListener("keydown", (event) => {
    if (event.key === "Shift") cursor.shift(true);
    if (event.key !== "Escape" || !dragging.escape()) return;
    event.preventDefault();
    event.stopPropagation();
  });
  element.addEventListener(
    "wheel",
    (event) => {
      event.preventDefault();
      const layout = layoutNow();
      if (layout === null) return;
      const origin = env.origin(element);
      moveCamera(zoomAt(plan, layout, wheelFactor(event.deltaY, event.deltaMode === 1), event.clientX - origin.x, event.clientY - origin.y), true);
    },
    { passive: false },
  );
  element.addEventListener("dblclick", (event) => {
    if (event.target !== canvas) return;
    const layout = shownNow();
    const origin = env.origin(element);
    const id = layout === null || view === null ? null : figureAt(layout, standingFigures(view), event.clientX - origin.x, event.clientY - origin.y);
    if (id === null) return fitView();
    hooks.open(id, hrefOf.persona(id));
  });

  const stopWatching = env.watch(element, update);
  const stopAlt =
    env.alt?.((held) => {
      altHeld = held;
      peekAt(held);
      hooks.alt(held);
    }) ?? (() => {});
  env.sprites(cursor.art);

  return {
    element,
    render(next) {
      const arrivals = arrivalsOf(kinds, next);
      kinds = kindsOf(next);
      const present = new Set(next.desks.flatMap((desk) => (desk.at === null ? [] : [desk.personaId])));
      crowd = crowdOf(seen, present);
      seen = present;
      for (const desk of next.desks) looks.set(desk.personaId, desk.look);
      view = next;
      admitMarks(next);
      dragging.viewChanged(next);
      if (selectionOf(next, selected) === null && selected !== null) choose(null);
      startGlows(arrivals);
      update();
    },
    show(next) {
      visible = next;
      if (!next) clearGlows();
      update();
    },
    selected: () => selected,
    clear: () => choose(null, false),
    walkingTo: (id) => destinations.get(id) ?? null,
    noticeText: () => notice,
    personAt(clientX, clientY) {
      const layout = shownNow();
      if (layout === null || view === null) return null;
      const origin = env.origin(element);
      const x = clientX - origin.x;
      const y = clientY - origin.y;
      const figure = figureAt(layout, standingFigures(view), x, y);
      if (figure !== null) return figure;
      const [wx, wy] = unproject(layout, x, y);
      const desk = deskAt(pack, wx, wy);
      return desk === null ? null : (view.desks.find((candidate) => candidate.seat?.id === desk.id && candidate.at !== null)?.personaId ?? null);
    },
    fidgetText: ownerText,
    petText() {
      const name = petRun.name();
      const sentence = petRun.sentence();
      return name === null || sentence === null ? null : { name, sentence };
    },
    pat: () => {
      const said = petRun.pat();
      petChanged();
      return said;
    },
    focus: (id) => void tagNodes.get(`tag-${id}`)?.focus(),
    pick,
    tagNode: (id) => tagNodes.get(`tag-${id}`),
    thingNode: (id) => (id === "pet" ? (petNode.hidden ? undefined : petNode) : things.find(({ thing }) => thing.id === id)?.node),
    hireNode: (deskId) => hireNodes.get(deskId)?.node,
    personBox,
    thingBox,
    deskBox,
    roomBox,
    hiring(needed) {
      if (needed === hiringNeeded) return;
      hiringNeeded = needed;
      applyHireRoving();
      update();
    },
    zoom: zoomBy,
    deskZoom,
    fit: fitView,
    turn: turnBy,
    run,
    prefer(next) {
      preferred = next;
      update();
    },
    stop() {
      stopped = true;
      dragging.stop();
      cancelTick?.();
      cancelTick = null;
      cancelWake?.();
      cancelWake = null;
      cancelFidget?.();
      cancelFidget = null;
      cancelSky?.();
      cancelSky = null;
      cancelNotice?.();
      cancelNotice = null;
      cancelFxEnd?.();
      cancelFxEnd = null;
      cancelDrill?.();
      cancelDrill = null;
      cancelHint?.();
      cancelHint = null;
      wakeFor(null);
      petRun.stop();
      clearGlows();
      stopWatching();
      stopAlt();
      cursor.stop();
    },
  };
}
