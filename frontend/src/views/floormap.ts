import { bdi, h } from "../dom.ts";
import { addDropSurface } from "./filedrop.ts";
import { ZOOM_STEP } from "../floorcamera.ts";
import { describeFloor, type Desk, type FloorView } from "../floormodel.ts";
import { outsideText } from "../floorweather.ts";
import { chatHelp } from "../dockmodel.ts";
import { commandOf, detailsOf, floorGestures, floorHelp, floorHelpWithoutLetters, floorKeys, mapLabel, type HelpLine } from "../floornav.ts";
import { moreLine, needsListOf, needsTitle } from "../floorneeds.ts";
import { placeSign, type Box } from "../floorpopover.ts";
import type { ThingId } from "../floorscene.ts";
import { deskPlace } from "../deskmove.ts";
import type { EmptySign } from "../hiremodel.ts";
import type { Pack, PackDesk } from "../pack.ts";
import { hrefOf } from "../router.ts";
import type { DeskActions } from "./deskactions.ts";
import { createDetails } from "./floordetails.ts";
import { createPeek } from "./floorpeek.ts";
import { createTip } from "./floorlabel.ts";
import { createTaskDrop } from "./floortaskdrop.ts";
import type { Persona, Task } from "../api.ts";
import type { Store } from "../store.ts";
import { shortcutNodes, type ShortcutHooks } from "./shortcuts.ts";
import { browserMotion } from "./motion.ts";
import { motionOn } from "../floormotion.ts";
import { createMonitor, type MonitorHooks } from "./floormonitor.ts";
import { createPopups, type PopupKind } from "./floorpopup.ts";
import { createPetCard } from "./floorpetcard.ts";
import { createUsageSign, createWallSign, createYouCard } from "./floorsigns.ts";
import type { GameRecord } from "../flooralwaysblue.ts";
import type { HireList, HireSpot } from "./hirelist.ts";
import { createStage, type StageEnv } from "./floorstage.ts";
import { emptyState } from "./ui.ts";

export type FloorMap = {
  element: HTMLElement;
  render: (view: FloorView) => void;
  latestRuns: () => void;
  show: (visible: boolean) => void;
  hiring: (needed: boolean) => void;
  alone: (sign: EmptySign | null) => void;
  away: (text: string) => void;
  stop: () => void;
};

const motionNote = "Motion is off because your system asks for reduced motion.";
const TOAST_MS = 8000;
const AWAY_TOAST_MS = 15000;

export type FloorAsks = { element: HTMLElement; show: (personaId: string | null) => void };

export type FloorPending = { element: HTMLElement; show: (personaId: string | null) => void };

export type MapHooks = {
  asks?: FloorAsks;
  board: HTMLElement;
  standing: { line: (personaId: string) => string | null; subscribe: (listener: () => void) => () => void };
  played: (game: GameRecord) => void;
  startTask: (task: Task, persona: Persona) => Promise<void>;
  taskStore: Store;
  unavailable: () => void;
  list: () => void;
  shortcuts: () => boolean;
  shortcutActions: Omit<ShortcutHooks, "monitor">;
  readMonitor: MonitorHooks["read"];
  host: () => string;
  chat: () => void;
  lamp: () => string;
  motion: { get: () => boolean; set: (on: boolean) => void };
  desks: DeskActions;
  hireList: (spot: () => HireSpot | null, fallback: () => HTMLElement | null) => HireList;
  hireLine: () => string;
  pending?: (restoreFocus: () => void) => FloorPending;
};

const keyChips = (keys: string) => keys.split(", ").flatMap((key, index) => [index === 0 ? null : h("span", { class: "visually-hidden" }, ", "), h("kbd", {}, key)]);

const helpList = (label: string, lines: readonly HelpLine[], keys: boolean) =>
  h("dl", { class: keys ? "floor-help-list floor-help-keys" : "floor-help-list", "aria-label": label }, ...lines.flatMap((line) => [h("dt", {}, ...(keys ? keyChips(line.keys) : [line.keys])), h("dd", {}, line.does)]));

export function createFloorMap(pack: Pack, env: StageEnv, hooks: MapHooks): FloorMap {
  let latest: FloorView | null = null;
  let spot: PackDesk | null = null;
  const chatButton = h("button", { type: "button", class: "floor-details-chat", onclick: () => hooks.chat() }, "Chat");
  const chatLine = h("p", { class: "floor-details-chat-line", hidden: true }, chatButton);
  const focusDetails = () => details.element.querySelector<HTMLElement>("h2")?.focus({ preventScroll: true });
  const pending = hooks.pending?.(focusDetails) ?? null;
  const actions: ShortcutHooks = { ...hooks.shortcutActions, monitor: (id) => openMonitor(id) };
  const details = createDetails(pack, env, actions, chatLine, pending?.element ?? null, hooks.asks?.element ?? null);
  const monitor = createMonitor(pack, env, { read: hooks.readMonitor, moving: () => motionOn(hooks.motion.get(), env.reduced()) });
  const wall = createWallSign(pack);
  const usage = createUsageSign(pack);

  const needsTitleNode = h("h2", { tabindex: "-1" }, needsTitle(0));
  const needsItems = h("ul", { class: "floor-needs-list" });
  const needsMore = h("p", { class: "hint", hidden: true });
  const needsBox = h("section", { class: "floor-needs" }, needsTitleNode, needsItems, needsMore, h("p", { class: "floor-popup-links" }, h("a", { class: "link-button", href: hrefOf.inbox }, "Open the Inbox")));

  const hireTitle = h("h2", { tabindex: "-1" }, "Hire people");
  const hireList = hooks.hireList(
    () => (spot === null ? null : { desk: spot, place: deskPlace(pack, spot), actions: hooks.desks }),
    () => hireTitle,
  );
  const hireBox = h("section", { class: "floor-hire-box" }, hireTitle, hireList.root);

  const helpBox = h(
    "section",
    { class: "floor-help-box" },
    h("h2", { tabindex: "-1" }, "Keys and gestures"),
    hooks.shortcuts() ? null : h("p", { class: "hint" }, "Single-key shortcuts are off in Settings, so the letter, plus, minus and zero keys do nothing here. The office menu has the same actions."),
    h("h3", {}, "Keys"),
    helpList("Keys", floorKeys, true),
    h("h3", {}, "Mouse and touch"),
    helpList("Mouse and touch", floorGestures, false),
  );

  const motionState = h("span", { class: "floor-motion-state", "aria-hidden": "true" }, "Off");
  const motion = h("button", { type: "button", class: "floor-menu-item floor-motion", "aria-pressed": "false", onclick: () => toggleMotion() }, "Motion", motionState);
  const note = h("p", { id: "floor-motion-note", class: "hint floor-motion-note", hidden: true }, motionNote, " ", h("a", { href: hrefOf.settings }, "Change motion in Settings"));
  const hireCount = h("span", { class: "floor-menu-count" });
  const outsideLine = h("p", { class: "row-meta floor-outside", hidden: true });
  const item = (text: string, act: () => void, key = "", extra: HTMLElement | null = null) =>
    h("button", { type: "button", class: "floor-menu-item", "aria-keyshortcuts": key !== "" && hooks.shortcuts() ? key : undefined, onclick: act }, text, extra, key !== "" && hooks.shortcuts() ? h("kbd", { "aria-hidden": "true" }, key) : null);
  const consoleNode = () => stage.thingNode("console") ?? null;
  const menuTitle = h("h2", { tabindex: "-1" }, "Office menu");
  const menuBox = h(
    "nav",
    { class: "floor-menu", "aria-label": "Office menu" },
    menuTitle,
    h(
      "div",
      { class: "floor-menu-group", role: "group", "aria-label": "Open" },
      item("Show the list", () => hooks.list(), "L"),
      item("Hire people", () => openHire(null, consoleNode()), "", hireCount),
      item("Task wall", () => openThing("wall", consoleNode())),
      item("Usage windows", () => openThing("stack", consoleNode())),
      item("Always Blue board", () => openThing("circle", consoleNode())),
      item("Keys and gestures", () => openHelp(consoleNode()), "?"),
    ),
    h(
      "div",
      { class: "floor-menu-group", role: "group", "aria-label": "View" },
      item("Zoom in", () => stage.zoom(ZOOM_STEP), "+"),
      item("Zoom out", () => stage.zoom(1 / ZOOM_STEP), "-"),
      item("Turn left", () => stage.turn("left"), "Q"),
      item("Turn right", () => stage.turn("right"), "E"),
      item("Reset the view", () => stage.fit(), "0"),
      motion,
    ),
    outsideLine,
    note,
    h("p", { class: "floor-popup-links" }, h("a", { class: "link-button", href: hrefOf.knowledge() }, "Knowledge"), " ", h("a", { class: "link-button", href: hrefOf.settings }, "Colours, theme and motion in Settings")),
  );

  const boardBox = h("div", { class: "floor-board-popup", "aria-labelledby": "floor-board-title" }, hooks.board);
  const you = createYouCard();
  const petCard = createPetCard(() => patPet());
  const toast = h("p", { class: "floor-toast", hidden: true });
  let cancelToast: (() => void) | null = null;

  const signButton = h("button", { type: "button", class: "primary", "aria-haspopup": "dialog", onclick: () => openHire(null, signButton, signBox) }, "Hire people");
  const sign = h("div", { class: "floor-empty-sign", hidden: true });
  let signWords = "";
  let signAt: { x: number; y: number } | null = null;
  let hireFromSign = false;
  const signBox = (): Box | null => (signAt === null || sign.hidden ? null : { ...signAt, w: sign.offsetWidth, h: sign.offsetHeight });

  const popups = createPopups({
    motion: browserMotion(),
    size: () => env.measure(stage.element),
    closed: (kind, restored) => {
      if (kind === "details" && stage.selected() !== null) stage.clear();
      if (kind === "monitor") monitor.hide();
      if (kind !== "hire") return;
      spot = null;
      if (restored && hireFromSign && sign.hidden) consoleNode()?.focus({ preventScroll: true });
      hireFromSign = false;
    },
  });
  popups.add("details", details.element, "Details");
  popups.add("monitor", monitor.element, "Monitor");
  popups.add("needs", needsBox, "What waits for you");
  popups.add("menu", menuBox, "Office menu");
  popups.add("hire", hireBox, "Hire people");
  popups.add("wall", wall.element, "Task wall");
  popups.add("usage", usage.element, "Usage windows");
  popups.add("board", boardBox, "Always Blue board");
  popups.add("help", helpBox, "Keys and gestures");
  popups.add("you", you.element, "You");
  popups.add("pet", petCard.element, "Office pet");
  const peek = createPeek();
  const tip = createTip();
  const taskDrop = createTaskDrop(hooks.taskStore, { wall: () => stage.thingNode("wall") ?? null, origin: () => env.origin(stage.element), start: hooks.startTask, say: env.speak });
  const tipStage = () => {
    const origin = env.origin(stage.element);
    return { ...origin, ...env.measure(stage.element) };
  };
  for (const type of ["pointerover", "pointerout", "focusin", "focusout"]) popups.element.addEventListener(type, (event) => tip.over(type.endsWith("out") ? null : event.target, tipStage()));
  const quickBox = h("div", { class: "floor-quick" });
  popups.add("quick", quickBox, "Shortcuts");

  const detailsFor = (desk: Desk) => detailsOf(desk, pack, desk.runId === null ? (hooks.taskStore.latestRunOf(desk.personaId)?.id ?? null) : null);

  function showPeek(id: string | null) {
    const desk = id === null ? undefined : latest?.desks.find((candidate) => candidate.personaId === id);
    const hidden = desk === undefined || popups.current() === "quick";
    peek.show(hidden ? null : detailsFor(desk), hidden || id === null ? null : stage.personBox(id), env.measure(stage.element));
  }

  let quickId: string | null = null;
  let quickRuns = "";

  function fillQuick(id: string, onlyIfChanged = false) {
    const desk = latest?.desks.find((candidate) => candidate.personaId === id);
    if (desk === undefined) return;
    const details = detailsFor(desk);
    const runs = `${details.runId}|${details.latestRunId}`;
    if (onlyIfChanged && runs === quickRuns) return;
    quickRuns = runs;
    quickBox.setAttribute("aria-label", `Shortcuts for ${desk.name}`);
    quickBox.replaceChildren(...shortcutNodes(details, "bar", actions));
  }

  function showQuick(id: string) {
    peek.show(null, null, { width: 0, height: 0 });
    if (latest?.desks.find((candidate) => candidate.personaId === id) === undefined) return;
    quickId = id;
    fillQuick(id);
    popups.open("quick", () => stage.personBox(id), stage.tagNode(id) ?? null, false);
  }

  function openMonitor(id: string) {
    const desk = latest?.desks.find((candidate) => candidate.personaId === id);
    if (desk === undefined) return;
    peek.show(null, null, { width: 0, height: 0 });
    if (stage.selected() !== null) stage.clear();
    stage.deskZoom(id);
    monitor.show(id, desk.name);
    popups.open("monitor", () => stage.personBox(id), stage.tagNode(id) ?? null);
  }

  function showDetails() {
    const id = stage.selected();
    const desk = id === null ? undefined : latest?.desks.find((candidate) => candidate.personaId === id);
    details.render(desk === undefined ? null : detailsFor(desk));
    details.walking(id === null || desk === undefined ? null : stage.walkingTo(id));
    details.record(id === null || desk === undefined ? null : hooks.standing.line(id));
    hooks.asks?.show(desk === undefined ? null : desk.personaId);
    pending?.show(desk === undefined ? null : desk.personaId);
    const host = desk !== undefined && desk.personaId === hooks.host();
    chatLine.hidden = !host;
    if (host) chatButton.replaceChildren("Chat with ", bdi(desk.name));
  }

  const kindOf: Record<Exclude<ThingId, "console" | "lamp" | "cone">, PopupKind> = { wall: "wall", stack: "usage", circle: "board", you: "you", pet: "pet" };

  function showPet() {
    const found = stage.petText();
    petCard.show(found?.name ?? null, found?.sentence ?? null);
    if (found === null && popups.current() === "pet") popups.close(false);
    else if (popups.current() === "pet") popups.place();
  }

  function patPet() {
    const said = stage.pat();
    if (said !== null) env.speak(said);
    showPet();
  }

  function openThing(id: ThingId, opener: HTMLElement | null) {
    if (id === "lamp") {
      env.speak(hooks.lamp());
      if (latest !== null) stage.render(latest);
      return;
    }
    const kind: PopupKind = id === "cone" ? "needs" : id === "console" ? "menu" : kindOf[id];
    if (id === "pet") {
      patPet();
      if (stage.selected() !== null) stage.clear();
      popups.open(kind, () => stage.thingBox("pet"), opener ?? stage.thingNode("pet") ?? null);
      return;
    }
    if (popups.current() === kind && opener !== null && opener === stage.thingNode(id)) return popups.close();
    if (stage.selected() !== null) stage.clear();
    if (id === "you") {
      you.render(latest?.ownerLook ?? pack.youLook, true);
      you.doing(stage.fidgetText());
    }
    popups.open(kind, () => stage.thingBox(id), opener ?? stage.thingNode(id) ?? null);
  }

  function openHire(desk: PackDesk | null, opener: HTMLElement | null, anchor: () => Box | null = () => (desk === null ? stage.thingBox("console") : stage.deskBox(desk.id))) {
    if (stage.selected() !== null) stage.clear();
    spot = desk;
    hireTitle.replaceChildren(desk === null ? "Hire people" : `Hire someone at ${deskPlace(pack, desk)}`);
    hireList.render();
    popups.open("hire", anchor, opener);
    hireFromSign = opener === signButton;
  }

  function placeSignNow() {
    if (sign.hidden) return;
    const room = stage.roomBox("stealth-garage");
    const { width, height } = env.measure(stage.element);
    if (room === null || width <= 0 || height <= 0) return;
    sign.style.maxWidth = `${Math.round(Math.max(room.w - 32, 240))}px`;
    const free = latest?.free ?? [];
    const avoid = pack.desks.filter((desk) => free.some(([x, y]) => x === desk.at[0] && y === desk.at[1])).flatMap((desk) => stage.deskBox(desk.id) ?? []);
    signAt = placeSign(room, { w: sign.offsetWidth, h: sign.offsetHeight }, { w: width, h: height }, avoid);
    if (signAt === null) return sign.setAttribute("data-away", "");
    sign.removeAttribute("data-away");
    sign.style.transform = `translate(${signAt.x.toFixed(1)}px, ${signAt.y.toFixed(1)}px)`;
  }

  function openHelp(opener: HTMLElement | null) {
    if (stage.selected() !== null) stage.clear();
    popups.open("help", () => stage.thingBox("console"), opener ?? consoleNode());
  }

  let awayToast = false;

  function showToast(label: string, text: string, ms: number) {
    cancelToast?.();
    awayToast = label !== "Just now";
    toast.hidden = false;
    toast.replaceChildren(h("strong", {}, label), " ", bdi(text));
    cancelToast = env.later(ms, () => {
      cancelToast = null;
      toast.hidden = true;
    });
  }

  function noticed() {
    const text = stage.noticeText();
    if (text !== null) return showToast("Just now", text, TOAST_MS);
    if (awayToast) return;
    cancelToast?.();
    cancelToast = null;
    toast.hidden = true;
  }

  const stage = createStage(
    pack,
    env,
    {
      played: hooks.played,
      unavailable: hooks.unavailable,
      selected: (id, focusIn) => {
        showDetails();
        if (id === null) {
          if (popups.current() === "details") popups.close();
          return;
        }
        popups.open("details", () => stage.personBox(id), stage.tagNode(id) ?? null, focusIn);
      },
      list: hooks.list,
      quick: showQuick,
      peek: showPeek,
      zone: taskDrop.zone,
      alt: (held) => tip.alt(held),
      shortcuts: hooks.shortcuts,
      monitor: openMonitor,
      walking: () => {
        const id = stage.selected();
        details.walking(id === null ? null : stage.walkingTo(id));
      },
      fidget: () => you.doing(stage.fidgetText()),
      pet: showPet,
      noticed,
      describe: () => void (latest !== null && env.speak(describeFloor(latest))),
      motion: ({ on, reduced }) => {
        const held = reduced && document.activeElement === motion;
        motion.setAttribute("aria-pressed", String(on));
        motionState.textContent = on ? "On" : "Off";
        if (reduced) {
          motion.setAttribute("disabled", "");
          motion.setAttribute("aria-describedby", note.id);
        } else {
          motion.removeAttribute("disabled");
          motion.removeAttribute("aria-describedby");
        }
        note.hidden = !reduced;
        if (held) menuTitle.focus();
      },
      thing: (id, opener) => openThing(id, opener),
      hire: (desk, opener) => openHire(desk, opener),
      open: (personaId, href) => {
        if (personaId === hooks.host()) hooks.chat();
        else env.open(href);
      },
      help: () => openHelp(null),
      moved: () => {
        placeSignNow();
        popups.place();
      },
      dismiss: () => {
        if (popups.current() !== null) popups.close(false);
        if (stage.selected() !== null) stage.clear();
      },
    },
    hooks.desks,
  );

  function toggleMotion() {
    hooks.motion.set(!hooks.motion.get());
    stage.prefer(hooks.motion.get());
  }

  const element = h(
    "section",
    { class: "floor-region", "aria-label": "Floor", "aria-describedby": "floor-help" },
    h("p", { id: "floor-help", class: "visually-hidden" }, hooks.shortcuts() ? (hooks.host() !== "" ? `${floorHelp} ${chatHelp}` : floorHelp) : floorHelpWithoutLetters),
    h("div", { class: "floor-main" }, stage.element, sign, popups.element, peek.element, tip.element, taskDrop.element, toast),
  );

  const stopEscape = env.escape?.(() => {
    const open = popups.current();
    if (open === null) return false;
    const id = stage.selected();
    if (open === "details" && id !== null) stage.clear();
    else popups.close();
    return true;
  });

  element.addEventListener("keydown", (event) => {
    const open = popups.current();
    if (open !== null && popups.holds(document.activeElement)) {
      if (event.key !== "Escape") return;
      event.preventDefault();
      const id = stage.selected();
      if (open === "details" && id !== null) {
        stage.clear();
        stage.focus(id);
      } else popups.close();
      return;
    }
    const command = commandOf(event.key, { ctrl: event.ctrlKey, meta: event.metaKey, alt: event.altKey }, hooks.shortcuts());
    if (command === null) return;
    if (command.kind === "turn" && event.repeat) return;
    if (command.kind === "clear" && open !== null && open !== "details") {
      event.preventDefault();
      popups.close();
      return;
    }
    if (stage.run(command)) event.preventDefault();
  });

  const unsubscribe = hooks.standing.subscribe(showDetails);
  details.render(null);
  stage.prefer(hooks.motion.get());

  function renderNeeds(view: FloorView) {
    const list = needsListOf(view);
    needsTitleNode.textContent = needsTitle(list.total);
    needsItems.replaceChildren(
      ...list.lines.map((line) =>
        h(
          "li",
          {},
          line.who === null ? null : h("strong", {}, bdi(line.who), ": "),
          line.source === "model" ? bdi(line.text) : line.text,
          line.about === undefined || line.about === "" ? null : h("span", { class: "need-about" }, bdi(line.about)),
          " ",
          h("a", { href: line.href }, line.label ?? "Open"),
        ),
      ),
    );
    needsItems.hidden = list.lines.length === 0;
    needsMore.hidden = list.more <= 0;
    needsMore.textContent = moreLine(list.more);
  }

  addDropSurface(stage.element, (x, y) => {
    const over = document.elementFromPoint(x, y);
    if (over === null || over.localName !== "canvas" || !stage.element.contains(over)) return null;
    const id = stage.personAt(x, y);
    return id === null ? null : { id, mark: stage.tagNode(id) ?? null };
  });

  return {
    element,
    latestRuns() {
      showDetails();
      if (popups.current() === "quick" && quickId !== null) fillQuick(quickId, true);
    },
    render(view) {
      latest = view;
      element.setAttribute("aria-label", mapLabel(view));
      stage.render(view);
      wall.render(view);
      usage.render(view);
      you.render(view.ownerLook ?? pack.youLook);
      renderNeeds(view);
      hireCount.textContent = ` (${hooks.hireLine()})`;
      outsideLine.hidden = view.outside === undefined;
      outsideLine.textContent = view.outside === undefined ? "" : `${outsideText(view.outside)}, ${view.outside.place}.`;
      hireList.render();
      showDetails();
      if (popups.current() === "hire" && spot !== null) {
        const desk = spot;
        if (!view.free.some(([x, y]) => x === desk.at[0] && y === desk.at[1])) {
          const seated = view.desks.find((candidate) => candidate.seat?.id === desk.id);
          popups.close(false);
          if (seated !== undefined) stage.focus(seated.personaId);
        }
      }
      popups.place();
    },
    show: stage.show,
    hiring: stage.hiring,
    alone(words) {
      sign.hidden = words === null;
      if (words === null) {
        signAt = null;
        return;
      }
      const key = `${words.title}\n${words.body}`;
      if (key !== signWords) {
        signWords = key;
        sign.replaceChildren(emptyState({ icon: "team", ...words, action: signButton }));
      }
      placeSignNow();
    },
    away: (text) => showToast("While you were away", text, AWAY_TOAST_MS),
    stop() {
      stopEscape?.();
      unsubscribe();
      cancelToast?.();
      monitor.stop();
      details.stop();
      hireList.stop();
      stage.stop();
    },
  };
}
