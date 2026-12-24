import { freshText } from "./askmodel";
import { checkBlocked, runtimeNotice, plainText } from "./runtimemodel";
import { tabTitle } from "./format.ts";
import { announce, h, settleFocus } from "./dom";
import { firstLine, taskNeedText } from "./goalmodel";
import { freshOf } from "./fresh";
import { newcomerNews } from "./newcomers.ts";
import { setupGate } from "./firstrunmodel";
import { type AlwaysBlueBoard, fetchAlwaysBlue, fetchUpdate, installUpdate, isSessionEnded, messageOf, renamePersona, setAppearance, submitGoal, type Task } from "./api";
import { startConnection, type ConnectionState } from "./connection";
import { startGithubPoll } from "./githubpoll";
import { hashAction } from "./hashchange";
import { followInputMode } from "./inputmode";
import { suppressNativeMenu } from "./nativemenu";
import { installSelectBoxes } from "./selectbox";
import { holdAt } from "./leaveguard";
import { goStep, goTargets } from "./gokeys";
import { hrefOf, onHashReplaced, parse, type Route } from "./router";
import { backOf, standingOf } from "./cardbackmodel";
import { createRoster, type RenameHooks, type RosterHooks } from "./roster";
import { needText, roomNeedingYouFor } from "./roommodel";
import { Store } from "./store";
import { createDock } from "./views/dock";
import { mountPersonCards } from "./views/personacard";
import { createFileDrop, resolvedAt, type DropWindow } from "./views/filedrop";
import { give, heldFor, said } from "./views/givefiles";
import { dropHint } from "./views/drophint";
import { createPalette } from "./views/palette";
import { goalFailure } from "./views/shared";
import { mountDesk } from "./views/desk";
import { browserFloorEnv, mountFloor } from "./views/floor";
import { mountCity } from "./views/city";
import { mountWrap } from "./views/wrap";
import { mountFootprint } from "./views/footprint";
import { mountInbox } from "./views/inbox";
import { mountGoal } from "./views/goal";
import { mountGoals } from "./views/goals";
import { mountPersona } from "./views/persona";
import { mountQuestion, mountQuestions } from "./views/questions";
import { createHireList } from "./views/hirelist";
import { createMakeHost } from "./views/makehost";
import { createSendHome } from "./views/sendhome";
import { createPendingLine } from "./views/pending";
import { createPersonaForm } from "./views/personaform";
import { mountProfile } from "./views/profile";
import { mountRecord, mountRecords } from "./views/records";
import { mountRoom } from "./views/room";
import { mountRoomNew } from "./views/roomnew";
import { mountSkills } from "./views/skills";
import { mountSchedules } from "./views/schedules";
import { mountScheduleForm } from "./views/scheduleform";
import { mountKnowledge, mountKnowledgeEntry } from "./views/knowledge";
import { mountProjects } from "./views/projects";
import { mountProject } from "./views/project";
import { mountRuns } from "./views/runs";
import { mountSearch } from "./views/search";
import { mountTask } from "./views/task";
import { mountTasks } from "./views/tasks";
import { mountUsage } from "./views/usage";
import { mountWelcome } from "./views/welcome";
import { clockTime } from "./format";
import { siteNotifications, startNotifications } from "./notifybrowser";
import { sideLayoutQuery } from "./dockmodel";
import { sitePrefs, startPrefs } from "./prefs";
import { startAway } from "./away";
import { startOwnerColours } from "./ownercolours";
import { browserPageHands, startPageHands } from "./views/pagehand";
import { mountFigure } from "./views/figure";
import { mountSettings } from "./views/settings";
import { createNavMenu } from "./views/navmenu";
import { createNavMore } from "./views/navmore";
import { createVersionChip } from "./views/versionchip";
import { browserMotion, enterPage, startMotion } from "./views/motion";
import { playIntro } from "./launchintro";
import { browserIntro } from "./views/launchintro";
import { pageHead } from "./views/pagehead";
import { emptyState, sectionHead, showCount, toast } from "./views/ui";

startPrefs();
startPageHands(browserPageHands());
const motion = browserMotion();
startMotion(document, motion);
playIntro(browserIntro());
followInputMode(document, document.documentElement);
suppressNativeMenu(document);
installSelectBoxes(document);

const byId = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;

const statusEl = byId("status");
const versionEl = byId("version");
const bannerEl = byId("banner");
const countEl = byId("inbox-count");
const versionChip = createVersionChip(versionEl, {
  read: fetchUpdate,
  upgrade: installUpdate,
  every: (run, ms) => void window.setInterval(run, ms),
  later: (run, ms) => void window.setTimeout(run, ms),
  failed: (text) => toast(`Update failed. ${text}`, { tone: "problem" }),
});
const navMenu = createNavMenu(document.querySelector<HTMLElement>(".rail")!, byId("nav-toggle"), byId("nav-count"));
const navMore = createNavMore(byId("nav-more"), byId("more-nav"), {
  place() {
    const list = byId("more-nav");
    const button = byId("nav-more").getBoundingClientRect();
    const rail = document.querySelector<HTMLElement>(".rail")!.getBoundingClientRect();
    list.style.insetInlineStart = `${document.dir === "rtl" ? window.innerWidth - rail.left : rail.right}px`;
    list.style.top = `${Math.max(8, Math.min(button.bottom - list.offsetHeight, window.innerHeight - list.offsetHeight - 8))}px`;
  },
  outside: (listener) => document.addEventListener("pointerdown", (event) => listener(event.target)),
});
const pageEl = byId("page");
const teamEl = byId("team");
const noticeEl = byId("notice");
const listEl = byId("roster");
const emptyEl = byId("empty");
emptyEl.append(emptyState({ icon: "team", title: "No team members yet", body: "Hire from the cast below, or add a persona of your own." }));
const teamHead = pageHead({ title: "Team", purpose: "Who works for you. Rename, hire, send home, or choose who hosts. Every change is recorded.", numbers: ["On the floor", "Available to hire"] });
byId("team-head").replaceWith(teamHead.node);
const hireHead = sectionHead("Hire", { id: "team-hire-title" });
hireHead.heading.tabIndex = -1;
byId("team-hire-head").replaceWith(hireHead.head, h("p", { class: "hint" }, "Hire from the show's cast, or bring back someone you sent home."));
const usageChipEl = byId<HTMLAnchorElement>("usage-chip");

const statusText: Record<ConnectionState, string> = {
  connecting: "Connecting…",
  live: "Live",
  reconnecting: "Reconnecting…",
  ended: "Session ended",
};

const bannerText: Partial<Record<ConnectionState, string>> = {
  reconnecting: "The engine isn't responding. Your runs keep their state while it reconnects.",
  ended: "Your session ended. Reopen the app to continue.",
};

const store = new Store();
const away = startAway(sitePrefs, {
  now: Date.now,
  visible: () => document.visibilityState === "visible",
  listen: (type, listener) => (type === "pagehide" ? window : document).addEventListener(type, listener),
  every: (ms, run) => {
    const timer = window.setInterval(run, ms);
    return () => window.clearInterval(timer);
  },
  read: () => (store.board === null || store.goals === null || store.rooms === null || store.asks === null ? null : { tasks: store.tasks, asks: store.ownerAsks, rooms: store.rooms, goals: store.goals, nameOf: (id) => store.nameOf(id) }),
});
store.subscribe(away.refresh);
startOwnerColours(store, sitePrefs, setAppearance);
startNotifications(store, siteNotifications, (href) => {
  window.focus();
  location.hash = href;
});
let knownCards: Set<string> | null = null;
let knownNeeds: Set<string> | null = null;
let knownTaskNeeds: Set<string> | null = null;
let knownRoomNeeds: Set<string> | null = null;
let knownAsks: Set<string> | null = null;
const announceNewcomers = newcomerNews(store, announce);
let knownClaude = "";
const setup = setupGate(parse(location.hash).name);

const renameHooks: RenameHooks = {
  async rename(personaId, name) {
    noticeEl.hidden = true;
    const persona = await renamePersona(personaId, name);
    if (store.connection !== "live") roster.setName(persona.id, persona.name);
    toast(`Renamed to ${persona.name}.`);
    return persona;
  },
  onError(error) {
    if (isSessionEnded(error)) return connection.end();
    noticeEl.textContent = messageOf(error);
    noticeEl.hidden = false;
  },
};

const makeHost = createMakeHost(store, {
  swapped(swap) {
    noticeEl.hidden = true;
    for (const persona of [swap.old_host, swap.new_host]) {
      store.upsertPersona(persona);
      roster.update(persona);
    }
  },
  ended: () => connection.end(),
});
const sendHome = createSendHome(store, {
  sent(persona) {
    noticeEl.hidden = true;
    store.dismissed(persona.id);
    roster.remove(persona.id);
    if (!teamEl.hidden) teamHead.title.focus({ preventScroll: true });
  },
  hiredBack: () => teamHead.title.focus({ preventScroll: true }),
  ended: () => connection.end(),
});
let alwaysBlue: AlwaysBlueBoard | null = null;
const record = {
  read: (personaId: string) => backOf(personaId, store.board?.tasks ?? null, store.rooms, standingOf(alwaysBlue, personaId)),
  async open() {
    alwaysBlue = await fetchAlwaysBlue().catch(() => alwaysBlue);
  },
};
const rosterHooks: RosterHooks = { ...renameHooks, makeHost, sendHome, pendingLine: (personaId, restoreFocus) => createPendingLine(store, personaId, restoreFocus), record };
const roster = createRoster(listEl, emptyEl, rosterHooks);
store.subscribe(() => {
  roster.showPending(store.roster);
  roster.refreshRecords();
  teamHead.showNumbers([{ label: "On the floor", value: store.roster.length }, { label: "Available to hire", value: store.hirable.length }]);
});
store.say = announce;
const personaForm = createPersonaForm(store, { ended: () => connection.end() });
byId("team-add").append(personaForm.root);
const teamHire = createHireList(store, "team", () => byId("team-hire-title"));
byId("team-hire").append(teamHire.root);
store.subscribe(teamHire.render);
teamHire.render();

const connection = startConnection(roster, store);

const dock = createDock(store, {
  app: document.querySelector<HTMLElement>(".app") as HTMLElement,
  pane: byId("dock"),
  toggle: byId("dock-toggle"),
  prefs: sitePrefs,
  route: () => parse(location.hash),
  wide: window.matchMedia(sideLayoutQuery),
  modalOpen: () => document.querySelector("dialog[open]") !== null,
  visibility: { visible: () => document.visibilityState === "visible", addEventListener: (type, listener) => document.addEventListener(type, listener) },
  keys: document,
});

let goArmedAt: number | null = null;
document.addEventListener(
  "keydown",
  (event) => {
    const step = goStep(goArmedAt, event, sitePrefs.get().shortcuts, document.querySelector("dialog[open]") !== null);
    goArmedAt = step.armedAt;
    if (step.go !== null) location.hash = step.go;
    const field = step.search ? pageEl.querySelector<HTMLElement>('[role="search"] select, [role="search"] input') : null;
    field?.focus();
    if (step.go !== null || field !== null) {
      event.preventDefault();
      event.stopPropagation();
    }
  },
  true,
);

function markGoKeys() {
  const on = sitePrefs.get().shortcuts;
  for (const target of goTargets) {
    for (const link of document.querySelectorAll<HTMLAnchorElement>(`[data-route="${target.nav}"]`)) {
      if (on) link.setAttribute("aria-keyshortcuts", `G ${target.key.toUpperCase()}`);
      else link.removeAttribute("aria-keyshortcuts");
    }
  }
}
markGoKeys();
sitePrefs.subscribe(markGoKeys);

mountPersonCards(store);

function whenPresent(find: () => HTMLElement | null, then: (node: HTMLElement) => void, tries = 20) {
  const node = find();
  if (node !== null) then(node);
  else if (tries > 0) window.setTimeout(() => whenPresent(find, then, tries - 1), 50);
}

const palette = createPalette(store, {
  go: (href) => void (location.hash = href),
  chatWith: dock.openFor,
  keys: document,
  prefs: sitePrefs,
  route: () => parse(location.hash),
  systemDark: () => window.matchMedia("(prefers-color-scheme: dark)").matches,
  systemReduced: () => window.matchMedia("(prefers-reduced-motion: reduce)").matches,
  openSkillInstall: () => whenPresent(() => { const button = document.getElementById("skills-bulk-start") as HTMLButtonElement | null; return button !== null && !button.disabled ? button : null; }, (button) => button.click()),
  resetFloor: () => whenPresent(() => document.querySelector<HTMLElement>(".floor-stage"), (stage) => void stage.dispatchEvent(new KeyboardEvent("keydown", { key: "0", bubbles: true }))),
  scrollTo: (id) => whenPresent(() => document.getElementById(id), (node) => node.scrollIntoView({ block: "start" })),
  submitGoal: (projectId, text) => submitGoal(projectId, text, crypto.randomUUID()),
  failure: goalFailure,
});
const hint = dropHint(document);
createFileDrop({
  win: window as unknown as DropWindow,
  doc: document,
  at: (x, y) => resolvedAt(document, x, y),
  known: (id) => store.roster.some((persona) => persona.id === id),
  nameOf: (id) => store.nameOf(id),
  hint,
  given: (id, items) => {
    give(id, items);
    said(store.nameOf(id), heldFor(id).length);
    const route = parse(location.hash);
    if (route.name === "persona" && route.id === id) document.querySelector<HTMLElement>(`[data-drop-persona="${CSS.escape(id)}"] textarea`)?.focus({ preventScroll: true });
    else dock.openFor(id);
  },
});

document.body.append(palette.dialog);

let unmount: (() => void) | undefined;

type Page<N extends Route["name"]> = {
  nav: string;
  headingTitle: boolean;
  mount: ((route: Extract<Route, { name: N }>) => () => void) | null;
};

const pages: { [N in Route["name"]]: Page<N> } = {
  floor: { nav: "floor", headingTitle: true, mount: () => mountFloor(pageEl, store, { ...browserFloorEnv(), chat: dock.open, chatWith: dock.openFor, away }) },
  runs: { nav: "runs", headingTitle: true, mount: () => mountRuns(pageEl, store) },
  run: { nav: "runs", headingTitle: false, mount: ({ id }) => mountDesk(pageEl, store, id) },
  inbox: { nav: "inbox", headingTitle: true, mount: () => mountInbox(pageEl, store, away) },
  questions: { nav: "inbox", headingTitle: true, mount: () => mountQuestions(pageEl, store) },
  question: { nav: "inbox", headingTitle: false, mount: ({ id }) => mountQuestion(pageEl, store, id) },
  team: { nav: "team", headingTitle: true, mount: null },
  persona: { nav: "team", headingTitle: false, mount: ({ id, at }) => mountPersona(pageEl, store, id, at) },
  search: { nav: "search", headingTitle: true, mount: ({ q, persona }) => mountSearch(pageEl, store, q, persona) },
  profile: { nav: "team", headingTitle: false, mount: ({ id, section }) => mountProfile(pageEl, store, id, rosterHooks, section) },
  footprint: { nav: "footprint", headingTitle: true, mount: () => mountFootprint(pageEl, store) },
  settings: { nav: "settings", headingTitle: true, mount: () => mountSettings(pageEl, store) },
  figure: { nav: "floor", headingTitle: true, mount: () => mountFigure(pageEl, store) },
  projects: { nav: "projects", headingTitle: true, mount: () => mountProjects(pageEl, store) },
  project: { nav: "projects", headingTitle: false, mount: ({ id }) => mountProject(pageEl, store, id) },
  city: { nav: "projects", headingTitle: false, mount: ({ id }) => mountCity(pageEl, store, id) },
  wrap: { nav: "records", headingTitle: true, mount: ({ week }) => mountWrap(pageEl, store, week) },
  tasks: { nav: "tasks", headingTitle: true, mount: ({ filters, create }) => mountTasks(pageEl, store, undefined, undefined, undefined, { filters, create }) },
  task: { nav: "tasks", headingTitle: false, mount: ({ id }) => mountTask(pageEl, store, id) },
  goals: { nav: "goals", headingTitle: true, mount: () => mountGoals(pageEl, store) },
  goal: { nav: "goals", headingTitle: false, mount: ({ id }) => mountGoal(pageEl, store, id) },
  skills: { nav: "skills", headingTitle: true, mount: () => mountSkills(pageEl, store) },
  schedules: { nav: "schedules", headingTitle: true, mount: () => mountSchedules(pageEl, store) },
  schedule: { nav: "schedules", headingTitle: false, mount: ({ id }) => mountScheduleForm(pageEl, store, id) },
  usage: { nav: "usage", headingTitle: true, mount: () => mountUsage(pageEl, store) },
  records: { nav: "records", headingTitle: true, mount: ({ author }) => mountRecords(pageEl, store, author) },
  record: { nav: "records", headingTitle: false, mount: ({ id }) => mountRecord(pageEl, store, id) },
  knowledge: { nav: "knowledge", headingTitle: true, mount: ({ filter }) => mountKnowledge(pageEl, store, filter) },
  knowledgeEntry: { nav: "knowledge", headingTitle: false, mount: ({ id }) => mountKnowledgeEntry(pageEl, store, id) },
  room: { nav: "inbox", headingTitle: false, mount: ({ id }) => mountRoom(pageEl, store, id) },
  roomnew: { nav: "inbox", headingTitle: true, mount: ({ persona }) => mountRoomNew(pageEl, store, persona) },
  welcome: { nav: "welcome", headingTitle: true, mount: ({ step }) => mountWelcome(pageEl, store, step) },
};

function mountRoute<N extends Route["name"]>(route: Extract<Route, { name: N }>): (() => void) | undefined {
  return (pages[route.name as N] as Page<N>).mount?.(route);
}

function showRoute() {
  const route = parse(location.hash);
  const page = pages[route.name];
  navMenu.close();
  navMore.close();
  unmount?.();
  pageEl.replaceChildren();
  teamEl.hidden = route.name !== "team";
  pageEl.hidden = route.name === "team";
  unmount = mountRoute(route);
  enterPage(route.name === "team" ? teamEl : pageEl, motion);
  dock.update();
  for (const link of document.querySelectorAll<HTMLAnchorElement>("[data-route]")) {
    if (link.dataset.route === page.nav) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  navMore.mark(document.querySelector("#more-nav [aria-current='page']") !== null);
  const heading = (route.name === "team" ? teamEl : pageEl).querySelector("h1");
  if (page.headingTitle) document.title = tabTitle(heading?.textContent ?? "");
  settleFocus(heading, route.name === "team" ? teamEl : pageEl);
}

function renderChrome() {
  if (store.can("snapshot.update")) versionChip.start();
  statusEl.dataset.state = store.connection;
  statusEl.textContent = statusText[store.connection];
  const banner = bannerText[store.connection];
  bannerEl.hidden = banner === undefined;
  bannerEl.textContent = banner ?? "";
  listEl.hidden = store.connection === "ended";
  listEl.dataset.rename = store.can("persona.rename") ? "on" : "off";
  listEl.dataset.makeHost = store.can("persona.make_host") ? "on" : "off";
  listEl.dataset.sendHome = store.can("persona.dismiss") ? "on" : "off";
  personaForm.render();
  const cards = store.openCards;
  const freshCards = freshOf(knownCards, cards, ({ approval }) => approval.id);
  if (freshCards.fresh.length > 0) {
    const [{ run }] = freshCards.fresh;
    announce(`${store.nameOf(run.persona_id)} is waiting for your decision.${freshCards.fresh.length > 1 ? ` ${freshCards.fresh.length} requests are waiting.` : ""}`);
  }
  knownCards = store.desk !== null ? freshCards.known : null;
  const freshNeeds = freshOf(knownNeeds, store.goalsWaiting, ({ goal, need }) => `${goal.id}:${need.kind}`);
  if (freshNeeds.fresh.length > 0) {
    const [{ goal, need }] = freshNeeds.fresh;
    announce(`${need.text.replace(/\.$/, "")}: ${firstLine(goal.brief)}.`);
  }
  knownNeeds = store.goals !== null ? freshNeeds.known : null;
  const freshTasks = freshOf(knownTaskNeeds, store.tasksWaiting.filter((task) => task.goal_id !== ""), (task) => `${task.id}:${taskNeedText(task)}`);
  const here = parse(location.hash);
  const onItsRoomPage = (task: Task) => here.name === "room" && roomNeedingYouFor(store.rooms ?? [], task)?.id === here.id;
  const unannounced = freshTasks.fresh.filter((task) => !onItsRoomPage(task));
  if (unannounced.length > 0) {
    const [task] = unannounced;
    announce(`${task.title}: ${taskNeedText(task)}.`);
  }
  knownTaskNeeds = store.board !== null ? freshTasks.known : null;
  const freshRooms = freshOf(knownRoomNeeds, store.roomsWaiting, (room) => room.id);
  const unseen = freshRooms.fresh.filter((room) => here.name !== "room" || here.id !== room.id);
  if (unseen.length > 0) announce(`${needText(unseen[0])}.`);
  knownRoomNeeds = store.rooms !== null ? freshRooms.known : null;
  const freshAsks = freshOf(knownAsks, store.ownerAsks, (ask) => ask.id);
  const unheard = freshAsks.fresh.filter((ask) => here.name !== "question" || here.id !== ask.id);
  if (unheard.length > 0) announce(freshText(unheard, (id) => store.nameOf(id)));
  knownAsks = store.asks !== null ? freshAsks.known : null;
  announceNewcomers();
  const agentCheck = store.desk?.runtimes[store.bannerRuntime];
  const claudeKey = checkBlocked(agentCheck) ? `${store.bannerRuntime}:${agentCheck?.state ?? ""}` : "";
  if (claudeKey !== knownClaude) {
    knownClaude = claudeKey;
    const notice = runtimeNotice(agentCheck);
    if (notice?.blocked) announce(`${notice.title}. ${plainText(notice.fix)}`);
  }
  if (setup.opens(store.setupFacts)) location.replace(hrefOf.welcome());
  const lane = store.desk?.lane;
  const hot = store.desk?.chip ?? false;
  usageChipEl.hidden = !hot;
  usageChipEl.textContent = lane?.reason === "usage_limit" && lane.resumes_at ? `Usage limit, back at ${clockTime(lane.resumes_at)}` : "Usage is getting close";
  const waiting = store.attentionCount;
  showCount(countEl, waiting, `${waiting} waiting`);
  navMenu.setCount(waiting);
}

store.subscribe(renderChrome);
window.setInterval(() => {
  void store.refreshLane();
  void store.refreshConfirmations();
}, 20000);
startGithubPoll(store, document, (run, ms) => void window.setInterval(run, ms));
window.setInterval(() => {
  if (store.followsUsage) void store.refreshUsage();
}, 60_000);
let settledHash = location.hash;
onHashReplaced((hash) => void (settledHash = hash));
window.addEventListener("hashchange", (event) => {
  const action = hashAction(event.newURL);
  if (action === "reconnect") return connection.reconnect();
  if (action === "ignore") return;
  if (holdAt(settledHash, location.hash, (hash) => history.pushState(null, "", hash))) return;
  settledHash = location.hash;
  setup.left();
  showRoute();
});
renderChrome();
showRoute();
