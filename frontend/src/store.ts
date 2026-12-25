import { fetchShares, messageOf, isSessionEnded, fixPull, fetchSnoozes, fetchAsk, fetchAsks, fetchBoard, fetchDesk, fetchConfirmations, fetchGoals, fetchMetrics, fetchNoteProposals, fetchRooms, fetchRun, fetchRunHistory, fetchRunPage, fetchUsage, fetchWeather, fetchGithub, fetchPush, type GithubWire, type RedPullWire, type Board, type RuntimeCheck, type Desk, type FirstRunState, type Goal, type HireNeed, type Hirable, type NoteProposal, type Metrics, type Persona, type Room, type RoomList, type Root, type Run, type SuggestionWaiting, type Task, type Usage } from "./api.ts";
import type { WeatherWire } from "./floorweather.ts";
import type { PushView } from "./pushmodel.ts";
import { sharedOfTask, type Share } from "./sharemodel.ts";
import { AskDrafts, forOwner, isPastDeadline, isWaiting, orderAsks, type Ask, type AskList } from "./askmodel.ts";
import { bannerRuntime, blockedRuntimes } from "./runtimemodel.ts";
import type { ConnectionState } from "./connection.ts";
import { decodeEvent, type AnyEvent, type WireEvent } from "./events.ts";
import { noteActivity, type ActivityMark } from "./floordoing.ts";
import { firstSeen, noteDone, type DoneMark } from "./floormodel.ts";
import { noteEffect, type EffectMark, type Names } from "./floorcelebrate.ts";
import { Feed } from "./feed.ts";
import { Barcode } from "./runbarcode.ts";
import { visible } from "./format.ts";
import { applyGoalEvent, firstLine, goalIdOf, goalsNeedingYou, tasksNeedingYou, type Need } from "./goalmodel.ts";
import { currentList, parseProgress, type Progress, type ProgressFacts } from "./progressmodel.ts";
import { isLive, roomsNeedingYou } from "./roommodel.ts";
import { Latest } from "./snapshot.ts";
import { onceKey, type AttemptKey } from "./idempotency.ts";
import { refusalLine } from "./snoozemodel.ts";
import { changingRole, goingHome, pendingNote, waitingToHost, withLook, withProps, withSuggestion, withTitle, withoutSuggestion } from "./teammodel.ts";
import type { Look } from "./voxel.js";
import type { SetupFacts } from "./firstrunmodel.ts";
import { confirmationNeedKey, needKeyOf, needsOf, taskNeedKey, type Need as NotifyNeed } from "./notifymodel.ts";
import { labelOfKey } from "./needlabel.ts";
import { hides, nextWakeMs } from "./snoozemodel.ts";
import { pendingOf } from "./proposalsmodel.ts";
import { orderConfirmations, unconfirmedCards, type Confirmation, type ConfirmationList } from "./confirmmodel.ts";

const REFRESH_MS = 120;
const USAGE_REFRESH_MS = 300;
const WEATHER_REFRESH_MS = 30 * 60_000;
const WEATHER_RETRY_MS = 5 * 60_000;
const METRICS_MIN_MS = 5000;
const MAX_TIMER_MS = 2 ** 31 - 1;
const endsLiveText = new Set(["run.message", "run.turn.completed", "run.turn.interrupted", "run.ended", "run.interrupted"]);
const rerouting = new Set(["persona.created", "persona.rehired", "persona.dismissed", "persona.role_changed"]);

type Listener = () => void;

const inNameOrder = (board: Board): Board => ({ ...board, projects: [...board.projects].sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: "base" })) });

export type SnoozedNeed = { need: NotifyNeed; until: string; label: string };

const sameGithub = (before: GithubWire | null, after: GithubWire): boolean => before !== null && JSON.stringify({ ...before, checked_at: null }) === JSON.stringify({ ...after, checked_at: null });

export class Store {
  connection: ConnectionState = "connecting";
  connectionFailures = 0;
  epoch = 0;
  capabilities: string[] = [];
  desk: Desk | null = null;
  metrics: Metrics | null = null;
  board: Board | null = null;
  editRevision = 0;
  settingsRevision = 0;
  usage: Usage | null = null;
  weather: WeatherWire | null = null;
  github: GithubWire | null = null;
  push: PushView | null = null;
  goals: Goal[] | null = null;
  rooms: Room[] | null = null;
  proposals: NoteProposal[] | null = null;
  asks: AskList | null = null;
  readonly askDrafts = new AskDrafts();
  confirmations: ConfirmationList | null = null;
  doneMarks: DoneMark[] = [];
  effectMarks: readonly EffectMark[] = [];
  effectEnv = { wall: (): number => Date.now() };
  say: (text: string) => void = () => {};
  activityMarks: ActivityMark[] = [];
  private seenNeeds: ReadonlyMap<string, number> = new Map();
  private confirmationsTimer: number | undefined;
  private confirmationRequests = new Latest();
  private liveAfter = 0;
  private personas = new Map<string, Persona>();
  private away: Hirable[] = [];
  private feeds = new Map<string, Feed>();
  private barcodes = new Map<string, Barcode>();
  private liveText = new Map<string, string>();
  private liveEnded = new Map<string, number>();
  private listeners = new Set<Listener>();
  private taskListeners = new Set<(taskId: string) => void>();
  private goalListeners = new Set<(goalId: string) => void>();
  private roomListeners = new Set<(roomId: string) => void>();
  private eventListeners = new Set<(event: AnyEvent) => void>();
  private runPersonas = new Map<string, string>();
  private pastRuns = new Map<string, Run>();
  private lookups = new Map<string, "loading" | "failed">();
  private latestEnded = new Map<string, Run | null>();
  private latestAsked = new Set<string>();
  private latestGeneration = 0;
  private history: { runs: Run[]; next: number } | null = null;
  private loadingHistory = false;
  private goalsTimer: number | undefined;
  private roomsTimer: number | undefined;
  private proposalsTimer: number | undefined;
  private asksTimer: number | undefined;
  private sharesTimer: number | undefined;
  shares: Share[] = [];
  sharesListed = false;
  snoozes = new Map<string, string>();
  snoozesRead = false;
  private needsFailed = new Set<"asks" | "confirmations" | "snoozes">();
  private snoozeTimer: number | undefined;
  private snoozeRequests = new Latest();
  private githubRequests = new Latest();
  private githubTimer: number | undefined;
  readonly redBusy = new Set<string>();
  readonly redErrors = new Map<string, string>();
  private redAttempts = new Map<string, AttemptKey>();
  private snoozeEvents = new Map<string, { seq: number; until: string | null }>();
  private lookedUpAsks = new Map<string, Ask>();
  private askLookups = new Map<string, "loading" | "failed">();
  private boardTimer: number | undefined;
  private refreshTimer: number | undefined;
  private usageTimer: number | undefined;
  private usageFollowers = 0;
  private weatherTimer: number | undefined;
  private weatherFollowers = 0;
  private metricsTimer: number | undefined;
  private metricsFollowers = 0;
  private metricRequests = new Latest();
  private metricsAt = Number.NEGATIVE_INFINITY;
  now = (): number => Date.now();
  private wantRooms = false;
  private refreshes = 0;
  private goalRequests = new Latest();
  private boardRequests = new Latest();
  private roomRequests = new Latest();
  private proposalRequests = new Latest();
  private askRequests = new Latest();
  private shareRequests = new Latest();

  subscribe(listener: Listener): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  get needsSeen(): ReadonlyMap<string, number> {
    return this.seenNeeds;
  }

  private noteNeeds() {
    const untimed = (wire: string) => Number.isNaN(Date.parse(wire));
    const keys = [
      ...this.rawAsksWaiting.filter((ask) => untimed(ask.askedAt)).map((ask) => needKeyOf.ask(ask.id)),
      ...this.rawOpenConfirmations.filter((confirmation) => untimed(confirmation.requestedAt)).map((confirmation) => needKeyOf.confirmation(confirmation.id)),
      ...this.rawOpenCards.filter(({ approval }) => untimed(approval.opened_at)).map(({ approval }) => `card:${approval.id}`),
      ...this.rawTasksWaiting.map((task) => needKeyOf.task(task.id)),
      ...this.rawGoalsWaiting.map(({ goal, need }) => needKeyOf.goal(goal.id, need.kind)),
      ...this.rawHiresWaiting.map((hire) => needKeyOf.hire(hire.role)),
      ...this.rawRoomsWaiting.map((room) => needKeyOf.room(room.id)),
      ...this.rawSuggestionsWaiting.map(({ suggestion }) => needKeyOf.suggestion(suggestion.id)),
      ...this.rawNotesWaiting.map((proposal) => needKeyOf.note(proposal.id)),
      ...this.redPulls.map((pull) => `pull:${pull.address}`),
    ];
    this.seenNeeds = firstSeen(this.seenNeeds, keys, this.now());
  }

  private changed() {
    this.noteNeeds();
    for (const listener of [...this.listeners]) {
      try {
        listener();
      } catch (error) {
        console.error(error);
      }
    }
  }

  setConnection(state: ConnectionState, failures = 0) {
    this.connection = state;
    this.connectionFailures = failures;
    this.changed();
  }

  setCapabilities(capabilities: string[]) {
    this.capabilities = capabilities;
    this.changed();
    if (this.weatherFollowers > 0) void this.refreshWeather();
  }

  can(capability: string) {
    return this.capabilities.includes(capability);
  }

  setPersonas(personas: Persona[]) {
    this.personas = new Map(personas.map((persona) => [persona.id, persona]));
    this.changed();
  }

  upsertPersona(persona: Persona) {
    this.personas.set(persona.id, persona);
    this.changed();
  }

  seated(moved: Pick<Persona, "id" | "desk">[]) {
    for (const { id, desk } of moved) {
      const known = this.personas.get(id);
      if (known) this.personas.set(id, { ...known, desk: desk ?? null });
    }
    this.changed();
  }

  setHirable(hirable: Hirable[]) {
    this.away = hirable;
    this.changed();
  }

  dismissed(personaId: string) {
    const left = this.personas.get(personaId);
    this.personas.delete(personaId);
    if (left !== undefined && !this.away.some((entry) => entry.id === left.id)) this.away = [...this.away, { id: left.id, name: left.name, role: left.role, dismissed: true, ...(left.look === undefined ? {} : { look: left.look }), ...(left.title === undefined ? {} : { title: left.title }), ...(left.props === undefined ? {} : { props: left.props }) }];
    this.changed();
  }

  private dressAway(personaId: string, look: Look | null) {
    if (!this.away.some((entry) => entry.id === personaId)) return;
    this.away = this.away.map((entry) => {
      if (entry.id !== personaId) return entry;
      const { look: _previous, ...rest } = entry;
      return look === null ? rest : { ...rest, look };
    });
    this.changed();
  }

  private deskAway(personaId: string, change: { title: string | null } | { props: string[] }) {
    if (!this.away.some((entry) => entry.id === personaId)) return;
    this.away = this.away.map((entry) => {
      if (entry.id !== personaId) return entry;
      if ("title" in change) {
        const { title: _previous, ...rest } = entry;
        return change.title === null ? rest : { ...rest, title: change.title };
      }
      const { props: _previous, ...rest } = entry;
      return change.props.length === 0 ? rest : { ...rest, props: change.props };
    });
    this.changed();
  }

  hired(persona: Persona) {
    this.away = this.away.filter((entry) => entry.id !== persona.id);
    this.refreshBoardSoon();
    this.upsertPersona(persona);
  }

  get hirable(): Hirable[] {
    return this.away;
  }

  get everyone(): Persona[] {
    const floor = this.roster;
    return [...floor, ...this.away.filter((entry) => entry.dismissed && !this.personas.has(entry.id)).map(({ id, name, role }) => ({ id, name, role }))];
  }

  get roster(): Persona[] {
    return [...this.personas.values()];
  }

  personaOf(personaId: string): Persona | undefined {
    return this.personas.get(personaId);
  }

  bustOf(personaId: string): { id: string; look?: Look } {
    const known = this.personas.get(personaId);
    if (known !== undefined) return known;
    const look = this.away.find((entry) => entry.id === personaId)?.look;
    return look === undefined ? { id: personaId } : { id: personaId, look };
  }

  titleOf(personaId: string): string {
    return visible(this.personas.get(personaId)?.title ?? this.away.find((entry) => entry.id === personaId)?.title ?? "");
  }

  nameOf(personaId: string): string {
    return this.personas.get(personaId)?.name ?? this.away.find((entry) => entry.id === personaId)?.name ?? personaId;
  }

  load(desk: Desk, metrics: Metrics | null, work: { board: Board; usage: Usage; goals: Goal[]; goalsAsOf?: number; rooms?: RoomList } | null = null) {
    this.desk = desk;
    this.metrics = metrics ?? this.metrics;
    if (this.metricsFollowers > 0) void this.refreshMetrics();
    this.liveAfter = Math.max(desk.as_of_seq, work?.board.as_of_seq ?? 0, work?.goalsAsOf ?? 0, work?.rooms?.as_of_seq ?? 0);
    if (work) {
      this.board = inNameOrder(work.board);
      this.boardRequests.adopt(work.board.as_of_seq);
      this.usage = work.usage;
      this.goals = work.goals;
      if (work.goalsAsOf !== undefined) this.goalRequests.adopt(work.goalsAsOf);
      if (work.rooms !== undefined) {
        this.rooms = work.rooms.rooms;
        this.roomRequests.adopt(work.rooms.as_of_seq);
      }
    }
    this.liveText.clear();
    this.feeds.clear();
    this.barcodes.clear();
    this.runPersonas.clear();
    this.adoptRuns();
    this.epoch += 1;
    this.changed();
  }

  get tasks(): Task[] {
    return this.board?.tasks ?? [];
  }

  taskById(id: string): Task | undefined {
    return this.tasks.find((task) => task.id === id);
  }

  projectNameOf(projectId: string): string {
    return this.board?.projects.find((project) => project.id === projectId)?.name ?? "Unknown project";
  }

  rootsOf(projectId: string): Root[] {
    return this.board?.projects.find((project) => project.id === projectId)?.roots ?? [];
  }

  get progressFacts(): ProgressFacts {
    const conversations = new Map<string, Progress>();
    for (const persona of this.personas.values()) {
      const list = parseProgress(persona.progress);
      if (list !== null) conversations.set(persona.id, list);
    }
    const tasks = new Map<string, Progress>();
    for (const task of this.tasks) {
      const list = parseProgress(task.progress);
      if (list !== null) tasks.set(task.id, list);
    }
    return { lists: [...conversations.values(), ...tasks.values()], conversations, tasks };
  }

  progressOf(personaId: string): Progress | null {
    const runIds = new Set(this.runs.filter((run) => run.persona_id === personaId).map((run) => run.id));
    return currentList(this.progressFacts, personaId, runIds, this.tasks.find((task) => task.persona_id === personaId && task.state === "active")?.id ?? null);
  }

  taskOfRun(runId: string): Task | undefined {
    return this.tasks.find((task) => task.run_id === runId && task.state === "active");
  }

  private get rawTasksWaiting(): Task[] {
    return tasksNeedingYou(this.tasks);
  }

  get tasksWaiting(): Task[] {
    return this.rawTasksWaiting.filter((task) => !this.isSnoozed(taskNeedKey(task, this.rooms ?? [])));
  }

  private get rawRoomsWaiting(): Room[] {
    return roomsNeedingYou(this.rooms ?? []);
  }

  get roomsWaiting(): Room[] {
    return this.rawRoomsWaiting.filter((room) => !this.isSnoozed(needKeyOf.room(room.id)));
  }

  private get rawHiresWaiting(): HireNeed[] {
    return this.board?.hires ?? [];
  }

  get hiresWaiting(): HireNeed[] {
    return this.rawHiresWaiting.filter((hire) => !this.isSnoozed(needKeyOf.hire(hire.role)));
  }

  private get rawSuggestionsWaiting(): SuggestionWaiting[] {
    return this.roster.flatMap((persona) => (persona.suggestions ?? []).map((suggestion) => ({ personaId: persona.id, suggestion })));
  }

  get suggestionsWaiting(): SuggestionWaiting[] {
    return this.rawSuggestionsWaiting.filter(({ suggestion }) => !this.isSnoozed(needKeyOf.suggestion(suggestion.id)));
  }

  private get rawNotesWaiting(): NoteProposal[] {
    return pendingOf(this.proposals ?? []);
  }

  get notesWaiting(): NoteProposal[] {
    return this.rawNotesWaiting.filter((proposal) => !this.isSnoozed(needKeyOf.note(proposal.id)));
  }

  get waitingCount(): number {
    return unconfirmedCards(this.openCards, this.openConfirmations).length + this.tasksWaiting.length + this.goalsWaiting.length + this.roomsWaiting.length + this.hiresWaiting.length + this.asksWaiting.length + this.openConfirmations.length + this.suggestionsWaiting.length + this.notesWaiting.length;
  }

  get openAsks(): Ask[] {
    return orderAsks((this.asks?.open ?? []).filter((ask) => ask.state === "open"));
  }

  get ownerAsks(): Ask[] {
    return this.openAsks.filter(forOwner);
  }

  get colleagueAsks(): Ask[] {
    return this.openAsks.filter((ask) => !forOwner(ask));
  }

  private get rawAsksWaiting(): Ask[] {
    const now = this.now();
    return this.ownerAsks.filter((ask) => isWaiting(ask, now));
  }

  get asksWaiting(): Ask[] {
    return this.rawAsksWaiting.filter((ask) => !this.isSnoozed(needKeyOf.ask(ask.id)));
  }

  get pastDeadlineAsks(): Ask[] {
    const now = this.now();
    return this.ownerAsks.filter((ask) => isPastDeadline(ask, now));
  }

  asksOf(personaId: string): Ask[] {
    const host = this.personas.get(personaId)?.role === "host";
    return this.openAsks.filter((ask) => ask.personaId === personaId || (ask.colleague !== null && (ask.colleague.handedTo === personaId || (host && ask.colleague.role === "host" && ask.colleague.handedTo === ""))));
  }

  askById(id: string): Ask | undefined {
    return this.asks?.open.find((ask) => ask.id === id) ?? this.asks?.recent.find((ask) => ask.id === id) ?? this.lookedUpAsks.get(id);
  }

  askIsUnknown(id: string): boolean {
    return this.askLookups.get(id) === "failed" && this.askById(id) === undefined;
  }

  lookUpAsk(id: string) {
    if (this.askById(id) !== undefined || this.askLookups.has(id)) return;
    this.askLookups.set(id, "loading");
    void fetchAsk(id).then(
      (ask) => {
        this.askLookups.delete(id);
        if (ask === null) this.askLookups.set(id, "failed");
        else this.lookedUpAsks.set(ask.id, ask);
        this.changed();
      },
      () => {
        this.askLookups.set(id, "failed");
        this.changed();
      },
    );
  }

  askSettled(ask: Ask) {
    this.askDrafts.forget(ask.id);
    if (this.asks !== null) this.asks = { ...this.asks, open: this.asks.open.filter((known) => known.id !== ask.id), recent: [ask, ...this.asks.recent.filter((known) => known.id !== ask.id)] };
    else this.lookedUpAsks.set(ask.id, ask);
    this.changed();
    this.refreshAsksSoon();
  }

  askEvent(event: { type: string; data?: unknown }) {
    const askId = (event.data as { ask_id?: unknown } | undefined)?.ask_id;
    if (typeof askId === "string") {
      this.lookedUpAsks.delete(askId);
      this.askLookups.delete(askId);
    }
    this.refreshAsksSoon();
  }

  private refreshAsksSoon() {
    window.clearTimeout(this.asksTimer);
    this.asksTimer = window.setTimeout(() => void this.refreshAsks(), REFRESH_MS);
  }

  async refreshAsks() {
    const ticket = this.askRequests.begin();
    try {
      const list = await fetchAsks();
      if (list === null) return this.needsReadFailed("asks");
      if (!this.askRequests.accept(ticket, list.asOfSeq)) return;
      this.asks = list;
      this.changed();
    } catch {
      if (this.askRequests.isCurrent(ticket)) this.needsReadFailed("asks");
    }
  }

  shareById(id: string): Share | undefined {
    return this.shares.find((share) => share.id === id);
  }

  sharesOfTask(taskId: string): Share[] {
    return sharedOfTask(this.shares, taskId);
  }

  shareRemoved(share: Share) {
    this.shares = this.shares.some((known) => known.id === share.id) ? this.shares.map((known) => (known.id === share.id ? share : known)) : [share, ...this.shares];
    this.changed();
  }

  private shareEvent(event: { type: string; data?: unknown }) {
    const id = (event.data as { share_id?: unknown } | undefined)?.share_id;
    if (event.type === "share.removed" && typeof id === "string") {
      const known = this.shareById(id);
      if (known !== undefined && known.removedAt === null) this.shareRemoved({ ...known, removedAt: new Date(this.now()).toISOString() });
    }
    window.clearTimeout(this.sharesTimer);
    this.sharesTimer = window.setTimeout(() => void this.refreshShares(), REFRESH_MS);
  }

  async refreshShares() {
    const ticket = this.shareRequests.begin();
    try {
      const list = await fetchShares();
      if (list === null || !this.shareRequests.accept(ticket, list.asOfSeq)) return;
      const gone = this.shares.filter((share) => share.removedAt !== null && !list.shares.some((known) => known.id === share.id));
      this.shares = [...list.shares, ...gone];
      this.sharesListed = true;
      this.changed();
    } catch {
      return;
    }
  }

  get needsReady(): boolean {
    return (this.asks !== null || this.needsFailed.has("asks")) && (this.confirmations !== null || this.needsFailed.has("confirmations")) && (this.snoozesRead || this.needsFailed.has("snoozes"));
  }

  private needsReadFailed(kind: "asks" | "confirmations" | "snoozes") {
    this.needsFailed.add(kind);
    this.changed();
  }

  isSnoozed(key: string): boolean {
    return hides(this.snoozes, key, this.now());
  }

  get snoozedNeeds(): SnoozedNeed[] {
    const now = this.now();
    const needs = needsOf({
      openCards: this.rawOpenCards,
      openConfirmations: this.rawOpenConfirmations,
      asksWaiting: this.rawAsksWaiting,
      goalsWaiting: this.rawGoalsWaiting,
      tasksWaiting: this.rawTasksWaiting,
      roomsWaiting: this.rawRoomsWaiting,
      hiresWaiting: this.rawHiresWaiting,
      suggestionsWaiting: this.rawSuggestionsWaiting,
      notesWaiting: this.rawNotesWaiting,
      personaOf: (id) => this.personaOf(id),
      rooms: this.rooms,
      desk: null,
    });
    const lists = {
      cards: this.rawOpenCards,
      confirmations: this.rawOpenConfirmations,
      asks: this.rawAsksWaiting,
      goals: this.rawGoalsWaiting,
      tasks: this.rawTasksWaiting,
      rooms: this.rooms ?? [],
      hires: this.rawHiresWaiting,
      suggestions: this.rawSuggestionsWaiting,
      notes: this.rawNotesWaiting,
      nameOf: (id: string) => this.nameOf(id),
      taskById: (id: string) => this.taskById(id),
    };
    return needs.flatMap((need) => (hides(this.snoozes, need.key, now) ? [{ need, until: this.snoozes.get(need.key) ?? "", label: labelOfKey(need.key, lists) || need.detail }] : []));
  }

  private snoozeEvent(event: { seq: number; type: "need.snoozed" | "need.woken"; data: { key: string; until?: string } }) {
    const until = event.type === "need.snoozed" ? (event.data.until ?? null) : null;
    this.snoozeEvents.set(event.data.key, { seq: event.seq, until });
    this.holdSnooze(event.data.key, until);
    this.armSnoozeTimer();
    this.changed();
  }

  private holdSnooze(key: string, until: string | null) {
    const held = new Map(this.snoozes);
    if (until === null) held.delete(key);
    else held.set(key, until);
    this.snoozes = held;
  }

  async refreshSnoozes() {
    const ticket = this.snoozeRequests.begin();
    try {
      const list = await fetchSnoozes();
      if (!this.snoozeRequests.accept(ticket, list.as_of_seq)) return;
      this.snoozes = new Map(list.snoozes.map(({ key, until }) => [key, until]));
      this.snoozesRead = true;
      for (const [key, heard] of this.snoozeEvents) if (heard.seq > list.as_of_seq) this.holdSnooze(key, heard.until);
      this.armSnoozeTimer();
      this.changed();
    } catch {
      if (this.snoozeRequests.isCurrent(ticket)) this.needsReadFailed("snoozes");
    }
  }

  private armSnoozeTimer() {
    window.clearTimeout(this.snoozeTimer);
    this.snoozeTimer = undefined;
    const wake = nextWakeMs(this.snoozes, this.now());
    if (wake === null) return;
    this.snoozeTimer = window.setTimeout(() => {
      this.armSnoozeTimer();
      this.changed();
    }, Math.min(wake - this.now(), MAX_TIMER_MS));
  }

  stopSnoozeTimer() {
    window.clearTimeout(this.snoozeTimer);
    this.snoozeTimer = undefined;
  }

  roomById(id: string): Room | undefined {
    return this.rooms?.find((room) => room.id === id);
  }

  onRoomEvent(listener: (roomId: string) => void): () => void {
    this.roomListeners.add(listener);
    return () => this.roomListeners.delete(listener);
  }

  get blockedRuntimes(): string[] {
    return blockedRuntimes(this.desk?.runtimes, this.roster);
  }

  get bannerRuntime(): string {
    return bannerRuntime(this.desk?.runtimes, this.roster);
  }

  get attentionCount(): number {
    return this.waitingCount + this.blockedRuntimes.length + this.redPulls.length;
  }

  private get rawOpenConfirmations(): Confirmation[] {
    return orderConfirmations((this.confirmations?.open ?? []).filter((confirmation) => confirmation.state === "open"));
  }

  private needKeyOfConfirmation(confirmation: Confirmation): string {
    return confirmationNeedKey(confirmation, this.tasks, this.rooms ?? []);
  }

  get openConfirmations(): Confirmation[] {
    return this.rawOpenConfirmations.filter((confirmation) => !this.isSnoozed(this.needKeyOfConfirmation(confirmation)));
  }

  confirmationsOf(personaId: string): Confirmation[] {
    return this.openConfirmations.filter((confirmation) => confirmation.personaId === personaId);
  }

  confirmationById(id: string): Confirmation | undefined {
    return this.confirmations?.open.find((confirmation) => confirmation.id === id) ?? this.confirmations?.recent.find((confirmation) => confirmation.id === id);
  }

  confirmationSettled(confirmation: Confirmation) {
    if (this.confirmations !== null) this.confirmations = { ...this.confirmations, open: this.confirmations.open.filter((known) => known.id !== confirmation.id), recent: [confirmation, ...this.confirmations.recent.filter((known) => known.id !== confirmation.id)] };
    this.changed();
    this.refreshConfirmationsSoon();
  }

  private refreshConfirmationsSoon() {
    window.clearTimeout(this.confirmationsTimer);
    this.confirmationsTimer = window.setTimeout(() => void this.refreshConfirmations(), REFRESH_MS);
  }

  async refreshConfirmations() {
    const ticket = this.confirmationRequests.begin();
    try {
      const list = await fetchConfirmations();
      if (list === null) return this.needsReadFailed("confirmations");
      if (!this.confirmationRequests.accept(ticket, list.asOfSeq)) return;
      this.confirmations = list;
      this.changed();
    } catch {
      if (this.confirmationRequests.isCurrent(ticket)) this.needsReadFailed("confirmations");
    }
  }

  get setupFacts(): SetupFacts {
    return {
      loaded: this.desk !== null && this.board !== null && this.goals !== null,
      state: this.desk?.first_run.state ?? "open",
      runtimes: this.desk?.runtimes ?? {},
      projects: this.board?.projects ?? [],
      goals: this.goals ?? [],
    };
  }

  goalById(id: string): Goal | undefined {
    return this.goals?.find((goal) => goal.id === id);
  }

  hostId(): string {
    return this.roster.find((persona) => persona.role === "host")?.id ?? "";
  }

  hostName(): string {
    return this.roster.find((persona) => persona.role === "host")?.name ?? "The host";
  }

  private get rawGoalsWaiting(): { goal: Goal; need: Need }[] {
    return goalsNeedingYou(this.goals ?? [], this.tasks);
  }

  get goalsWaiting(): { goal: Goal; need: Need }[] {
    return this.rawGoalsWaiting.filter(({ goal, need }) => !this.isSnoozed(needKeyOf.goal(goal.id, need.kind)));
  }

  onGoalActivity(listener: (goalId: string) => void): () => void {
    this.goalListeners.add(listener);
    return () => this.goalListeners.delete(listener);
  }

  onEvent(listener: (event: AnyEvent) => void): () => void {
    this.eventListeners.add(listener);
    return () => this.eventListeners.delete(listener);
  }

  personaOfRun(runId: string): string {
    return this.runById(runId)?.persona_id ?? this.runPersonas.get(runId) ?? "";
  }

  onTaskEvent(listener: (taskId: string) => void): () => void {
    this.taskListeners.add(listener);
    return () => this.taskListeners.delete(listener);
  }

  get runs(): Run[] {
    return this.desk?.runs ?? [];
  }

  runById(id: string): Run | undefined {
    return this.runs.find((run) => run.id === id) ?? this.pastRuns.get(id);
  }

  runIsUnknown(id: string): boolean {
    return this.desk !== null && this.lookups.get(id) === "failed" && this.runById(id) === undefined;
  }

  lookUpRun(id: string) {
    if (this.runById(id) !== undefined || this.lookups.has(id)) return;
    this.lookups.set(id, "loading");
    void fetchRun(id).then(
      (run) => {
        this.lookups.delete(id);
        this.pastRuns.set(run.id, run);
        this.changed();
      },
      () => {
        this.lookups.set(id, "failed");
        this.changed();
      },
    );
  }

  get historyBusy(): boolean {
    return this.loadingHistory;
  }

  get runHistory(): { runs: Run[]; more: boolean } | null {
    return this.history === null ? null : { runs: this.history.runs, more: this.history.next > 0 };
  }

  async loadRunHistory(older = false) {
    if (this.loadingHistory || (older && (this.history === null || this.history.next === 0))) return;
    this.loadingHistory = true;
    try {
      const page = await fetchRunHistory({ before: older ? this.history?.next : undefined });
      const kept = this.history === null ? [] : this.history.runs.filter((known) => !page.runs.some((run) => run.id === known.id));
      const runs = older ? [...kept, ...page.runs] : [...page.runs, ...kept];
      this.history = { runs, next: older || this.history === null ? page.next : this.history.next };
      this.loadingHistory = false;
      this.adoptRuns();
      this.changed();
    } catch {
      return;
    } finally {
      this.loadingHistory = false;
    }
  }

  latestRunOf(personaId: string): Run | null | undefined {
    if (this.latestEnded.has(personaId)) {
      const newest = this.latestEnded.get(personaId) ?? null;
      return newest === null ? null : (this.runs.find((run) => run.id === newest.id) ?? newest);
    }
    if (this.latestAsked.has(personaId)) return undefined;
    this.latestAsked.add(personaId);
    const generation = this.latestGeneration;
    void fetchRunHistory({ persona: personaId, limit: 1 }).then(
      (page) => {
        if (generation !== this.latestGeneration) return this.changed();
        this.latestEnded.set(personaId, page.runs[0] ?? null);
        this.changed();
      },
      () => this.latestAsked.delete(personaId),
    );
    return undefined;
  }

  private adoptRuns() {
    for (const [id, state] of this.lookups) if (state === "failed") this.lookups.delete(id);
    const onDesk = new Set(this.runs.map((run) => run.id));
    for (const [id, run] of this.pastRuns) if (run.state !== "ended" || onDesk.has(id)) this.pastRuns.delete(id);
    for (const run of this.history?.runs ?? []) if (run.state === "ended") this.pastRuns.set(run.id, run);
  }

  private get rawOpenCards() {
    return this.runs
      .flatMap((run) => run.approvals.map((approval) => ({ run, approval })))
      .sort((a, b) => Date.parse(a.approval.expires_at) - Date.parse(b.approval.expires_at));
  }

  get openCards() {
    const hiddenBehindConfirmation = new Set(this.rawOpenConfirmations.filter((confirmation) => this.isSnoozed(this.needKeyOfConfirmation(confirmation))).map((confirmation) => confirmation.approvalId));
    return this.rawOpenCards.filter(({ approval }) => !this.isSnoozed(needKeyOf.approval(approval.id)) && !hiddenBehindConfirmation.has(approval.id));
  }

  liveTextOf(runId: string): string {
    return this.liveText.get(runId) ?? "";
  }

  appendLive(runId: string, text: string, at: string) {
    if (Date.parse(at) <= (this.liveEnded.get(runId) ?? 0)) return;
    this.liveText.set(runId, this.liveTextOf(runId) + text);
    this.changed();
  }

  feedFor(runId: string): Feed {
    let feed = this.feeds.get(runId);
    if (!feed) {
      feed = new Feed();
      this.feeds.set(runId, feed);
      void this.loadFeed(runId, feed);
    }
    return feed;
  }

  barcodeFor(runId: string): Barcode {
    let barcode = this.barcodes.get(runId);
    if (!barcode) {
      barcode = new Barcode();
      this.barcodes.set(runId, barcode);
      void this.loadBarcode(runId, barcode);
    }
    return barcode;
  }

  private async eventsOf(runId: string): Promise<AnyEvent[]> {
    const history: AnyEvent[] = [];
    for (let after = 0; ; ) {
      const page = await fetchRunPage(runId, after);
      for (const raw of page.events) {
        const event = decodeEvent(raw);
        if (event) history.push(event);
      }
      after = page.next_after;
      if (!page.more) return history;
    }
  }

  private async loadFeed(runId: string, feed: Feed) {
    let history: AnyEvent[];
    try {
      history = await this.eventsOf(runId);
    } catch {
      if (this.feeds.get(runId) === feed) this.feeds.delete(runId);
      return;
    }
    feed.load(history);
    this.changed();
  }

  private async loadBarcode(runId: string, barcode: Barcode) {
    let history: AnyEvent[];
    try {
      history = await this.eventsOf(runId);
    } catch {
      if (this.barcodes.get(runId) === barcode) this.barcodes.delete(runId);
      return;
    }
    barcode.load(history);
    this.changed();
  }

  private ingestWork(event: AnyEvent) {
    const goalId = goalIdOf(event, (taskId) => this.taskById(taskId)?.goal_id ?? "");
    if (goalId !== "") {
      this.ingestGoal(event);
      for (const listener of [...this.goalListeners]) listener(goalId);
    }
    if (event.type.startsWith("task.") || event.type === "receipt.recorded") {
      this.refreshBoardSoon();
      const taskId = (event.data as { task_id: string }).task_id;
      for (const listener of [...this.taskListeners]) listener(taskId);
    } else if (event.type.startsWith("project.")) {
      this.refreshBoardSoon();
    } else if (event.type === "firstrun.closed") {
      this.refreshSoon();
    }
  }

  private ingestProgress(event: WireEvent<"progress.set">) {
    const { persona_id, run_id, task_id, items } = event.data;
    if (task_id === "") return this.changePersona(persona_id, { progress: { run_id, at: event.at, items } });
    this.refreshBoardSoon();
    for (const listener of [...this.taskListeners]) listener(task_id);
  }

  private ingestGoal(event: AnyEvent) {
    if (!event.type.startsWith("goal.")) return;
    const change = applyGoalEvent(this.goals ?? [], event);
    this.goals = change.goals;
    this.changed();
    if (change.refresh) this.refreshGoalsSoon();
  }

  private refreshGoalsSoon() {
    window.clearTimeout(this.goalsTimer);
    this.goalsTimer = window.setTimeout(() => void this.refreshGoals(), REFRESH_MS);
  }

  async refreshGoals() {
    const ticket = this.goalRequests.begin();
    try {
      const list = await fetchGoals();
      if (!this.goalRequests.accept(ticket, list.as_of_seq)) return;
      this.goals = list.goals;
      this.changed();
    } catch {
      return;
    }
  }

  private refreshProposalsSoon() {
    window.clearTimeout(this.proposalsTimer);
    this.proposalsTimer = window.setTimeout(() => void this.refreshProposals(), REFRESH_MS);
  }

  async refreshProposals() {
    const ticket = this.proposalRequests.begin();
    try {
      const list = await fetchNoteProposals();
      if (!this.proposalRequests.accept(ticket, list.as_of_seq)) return;
      this.proposals = list.proposals;
      this.changed();
    } catch {
      return;
    }
  }

  private refreshRoomsSoon() {
    window.clearTimeout(this.roomsTimer);
    this.roomsTimer = window.setTimeout(() => void this.refreshRooms(), REFRESH_MS);
  }

  async refreshRooms() {
    const ticket = this.roomRequests.begin();
    try {
      const list = await fetchRooms();
      if (!this.roomRequests.accept(ticket, list.as_of_seq)) return;
      this.rooms = list.rooms;
      this.changed();
    } catch {
      return;
    }
  }

  private ingestRoom(event: AnyEvent) {
    this.refreshRoomsSoon();
    if (event.type !== "room.said" && event.type !== "room.turn_failed") this.refreshBoardSoon();
    const roomId = (event.data as { room_id: string }).room_id;
    for (const listener of [...this.roomListeners]) listener(roomId);
  }

  private refreshBoardSoon() {
    window.clearTimeout(this.boardTimer);
    this.boardTimer = window.setTimeout(() => void this.refreshBoard(), REFRESH_MS);
  }

  async refreshBoard() {
    const ticket = this.boardRequests.begin();
    try {
      const board = await fetchBoard();
      if (!this.boardRequests.accept(ticket, board.as_of_seq)) return;
      this.board = inNameOrder(board);
      this.changed();
    } catch {
      return;
    }
  }

  setRuntime(kind: string, check: RuntimeCheck) {
    if (this.desk === null) return;
    this.desk = { ...this.desk, runtimes: { ...this.desk.runtimes, [kind]: check } };
    this.changed();
  }

  get ownerLook(): Look | null {
    return this.desk?.owner.look ?? null;
  }

  setOwnerLook(look: Look | null) {
    if (this.desk === null) return;
    this.desk = { ...this.desk, owner: { look } };
    this.changed();
  }

  setFirstRun(state: FirstRunState) {
    if (this.desk === null) return;
    this.desk = { ...this.desk, first_run: { state } };
    this.changed();
  }

  async refreshLane() {
    await this.refresh();
  }

  followMetrics(): () => void {
    this.metricsFollowers++;
    void this.refreshMetrics();
    return () => {
      this.metricsFollowers = Math.max(0, this.metricsFollowers - 1);
      if (this.metricsFollowers > 0 || this.metricsTimer === undefined) return;
      window.clearTimeout(this.metricsTimer);
      this.metricsTimer = undefined;
    };
  }

  private refreshMetricsSoon() {
    if (this.metricsFollowers === 0 || this.metricsTimer !== undefined) return;
    const wait = Math.max(REFRESH_MS, this.metricsAt + METRICS_MIN_MS - this.now());
    this.metricsTimer = window.setTimeout(() => {
      this.metricsTimer = undefined;
      void this.refreshMetrics();
    }, wait);
  }

  async refreshMetrics() {
    this.metricsAt = this.now();
    const ticket = this.metricRequests.begin();
    try {
      const fresh = await fetchMetrics();
      if (!this.metricRequests.accept(ticket, fresh.as_of_seq)) return;
      this.metrics = fresh;
      this.changed();
    } catch {
      return;
    }
  }

  get followsUsage() {
    return this.usageFollowers > 0;
  }

  followUsage(): () => void {
    this.usageFollowers++;
    if (this.usageFollowers === 1) void this.refreshUsage();
    return () => {
      this.usageFollowers = Math.max(0, this.usageFollowers - 1);
      if (this.usageFollowers > 0 || this.usageTimer === undefined) return;
      window.clearTimeout(this.usageTimer);
      this.usageTimer = undefined;
    };
  }

  followWeather(): () => void {
    this.weatherFollowers++;
    if (this.weatherFollowers === 1) void this.refreshWeather();
    return () => {
      this.weatherFollowers = Math.max(0, this.weatherFollowers - 1);
      if (this.weatherFollowers > 0 || this.weatherTimer === undefined) return;
      window.clearTimeout(this.weatherTimer);
      this.weatherTimer = undefined;
    };
  }

  async refreshGithub() {
    if (!this.can("snapshot.github")) return;
    const ticket = this.githubRequests.begin();
    try {
      const wire = await fetchGithub();
      if (!this.githubRequests.isCurrent(ticket) || sameGithub(this.github, wire)) return;
      this.github = wire;
      this.forgetGoneRed();
      this.changed();
    } catch {
      return;
    }
  }

  private refreshGithubSoon() {
    window.clearTimeout(this.githubTimer);
    this.githubTimer = window.setTimeout(() => void this.refreshGithub(), REFRESH_MS);
  }

  get redPulls(): RedPullWire[] {
    return this.github?.red ?? [];
  }

  redFixed(address: string) {
    if (this.github === null) return;
    this.githubRequests.begin();
    this.github = { ...this.github, red: this.redPulls.filter((pull) => pull.address !== address) };
    this.forgetGoneRed();
    this.changed();
  }

  async fixRed(address: string): Promise<{ id: string } | null> {
    if (this.redBusy.has(address)) return null;
    this.redBusy.add(address);
    this.redErrors.delete(address);
    this.changed();
    const attempt = this.redAttempts.get(address) ?? onceKey();
    this.redAttempts.set(address, attempt);
    try {
      const goal = await fixPull(address, attempt.for(address));
      attempt.done();
      this.redBusy.delete(address);
      this.redFixed(address);
      return goal;
    } catch (error) {
      this.redBusy.delete(address);
      if (!isSessionEnded(error)) this.redErrors.set(address, refusalLine("Not fixed", messageOf(error)));
      this.changed();
      return null;
    }
  }

  private forgetGoneRed() {
    const shown = new Set(this.redPulls.map((pull) => pull.address));
    for (const held of [this.redErrors, this.redAttempts])
      for (const address of held.keys()) if (!shown.has(address) && !this.redBusy.has(address)) held.delete(address);
  }

  async refreshPush() {
    if (!this.can("snapshot.push")) return;
    try {
      this.push = await fetchPush();
      this.changed();
    } catch {
      return;
    }
  }

  async refreshWeather() {
    if (!this.can("snapshot.weather")) return;
    window.clearTimeout(this.weatherTimer);
    this.weatherTimer = undefined;
    try {
      this.weather = await fetchWeather();
      this.changed();
    } catch {
      return;
    }
    window.clearTimeout(this.weatherTimer);
    if (this.weatherFollowers > 0 && this.weather.set) this.weatherTimer = window.setTimeout(() => void this.refreshWeather(), this.weather.outside === null ? WEATHER_RETRY_MS : WEATHER_REFRESH_MS);
  }

  private refreshUsageSoon() {
    window.clearTimeout(this.usageTimer);
    this.usageTimer = window.setTimeout(() => void this.refreshUsage(), USAGE_REFRESH_MS);
  }

  async refreshUsage() {
    try {
      this.usage = await fetchUsage();
      this.changed();
    } catch {
      return;
    }
  }

  ingest(event: AnyEvent) {
    if (event.type === "run.started") this.runPersonas.set(event.data.run_id, event.data.persona_id);
    this.activityMarks = noteActivity(this.activityMarks, event);
    this.apply(event);
    if (event.seq > this.liveAfter) this.noteFinished(event);
    for (const listener of [...this.eventListeners]) listener(event);
  }

  private noteFinished(event: AnyEvent) {
    const marks = noteDone(this.doneMarks, event);
    const effects = noteEffect(this.effectMarks, event, { wall: this.effectEnv.wall(), names: this.effectNames() });
    if (marks === this.doneMarks && effects === this.effectMarks) return;
    this.doneMarks = marks;
    this.effectMarks = effects;
    this.changed();
  }

  private effectNames(): Names {
    return {
      goal: (goalId) => firstLine(this.goals?.find((goal) => goal.id === goalId)?.brief ?? ""),
      task: (taskId) => {
        const task = this.taskById(taskId);
        return task === undefined ? null : { title: task.title, personaId: task.persona_id };
      },
      runPersona: (runId) => this.personaOfRun(runId),
      persona: (personaId) => this.personas.get(personaId)?.name ?? "",
    };
  }

  private ingestPersona(event: AnyEvent) {
    const note = pendingNote(event, this.roster);
    if (note !== null) this.say(note);
    if (rerouting.has(event.type) && this.openAsks.some((ask) => ask.colleague !== null)) this.refreshAsksSoon();
    if (event.type === "persona.created" || event.type === "persona.rehired") {
      this.refreshBoardSoon();
      const known = this.personas.get(event.data.persona_id) ?? this.away.find((entry) => entry.id === event.data.persona_id);
      const kept = known?.look;
      this.away = this.away.filter((entry) => entry.id !== event.data.persona_id);
      this.upsertPersona({ id: event.data.persona_id, name: event.data.name, role: event.data.role, custom: event.data.custom, ...(kept === undefined ? {} : { look: kept }), ...(known?.title === undefined ? {} : { title: known.title }), ...(known?.props === undefined ? {} : { props: known.props }) });
    } else if (event.type === "persona.dismissed") {
      this.refreshBoardSoon();
      this.dismissed(event.data.persona_id);
    } else if (event.type === "persona.updated") {
      this.changePersona(event.data.persona_id, { name: event.data.to });
    } else if (event.type === "persona.role_changed") {
      this.editRevision++;
      if (event.data.from === "host") for (const persona of this.roster) if (persona.host_swap !== undefined) this.personas.set(persona.id, waitingToHost(persona, null));
      this.restyle(event.data.persona_id, (known) => changingRole({ ...known, role: event.data.to }, null));
    } else if (event.type === "persona.model_set" || event.type === "persona.memory_set" || event.type === "persona.chrome_set") {
      this.editRevision++;
      this.changed();
    } else if (event.type === "persona.runtime_set") {
      this.editRevision++;
      this.changePersona(event.data.persona_id, { runtime: event.data.runtime });
    } else if (event.type === "persona.setup_set") {
      this.editRevision++;
      this.changePersona(event.data.persona_id, { own_setup: event.data.own_setup });
    } else if (event.type === "persona.look_set") {
      const known = this.personas.get(event.data.persona_id);
      if (known) this.upsertPersona(withLook(known, event.data.look));
      else this.dressAway(event.data.persona_id, event.data.look);
    } else if (event.type === "persona.title_set") {
      const known = this.personas.get(event.data.persona_id);
      if (known) this.upsertPersona(withTitle(known, event.data.title));
      else this.deskAway(event.data.persona_id, { title: event.data.title });
    } else if (event.type === "persona.props_set") {
      const known = this.personas.get(event.data.persona_id);
      if (known) this.upsertPersona(withProps(known, event.data.props));
      else this.deskAway(event.data.persona_id, { props: event.data.props });
    } else if (event.type === "persona.conversation_ended") {
      this.changePersona(event.data.persona_id, { progress: null });
    } else if (event.type === "persona.desk_set") {
      this.changePersona(event.data.persona_id, { desk: event.data.to });
    } else if (event.type === "persona.send_home_pending" || event.type === "persona.send_home_dropped") {
      this.restyle(event.data.persona_id, (known) => goingHome(known, event.type === "persona.send_home_pending"));
    } else if (event.type === "persona.host_swap_pending") {
      this.restyle(event.data.persona_id, (known) => waitingToHost(known, event.data.old_host_role));
    } else if (event.type === "persona.host_swap_dropped") {
      this.restyle(event.data.persona_id, (known) => waitingToHost(known, null));
    } else if (event.type === "persona.role_pending") {
      this.restyle(event.data.persona_id, (known) => changingRole(known, event.data.role));
    } else if (event.type === "persona.role_dropped") {
      this.restyle(event.data.persona_id, (known) => changingRole(known, null));
    } else if (event.type === "persona.goal_suggested") {
      const { persona_id, suggestion_id: id, brief, from, project_id } = event.data;
      this.restyle(persona_id, (known) => withSuggestion(known, { id, brief, at: event.at, from, project_id }));
    } else if (event.type === "persona.suggestion_resolved") {
      this.restyle(event.data.persona_id, (known) => withoutSuggestion(known, event.data.suggestion_id));
    }
  }

  private restyle(id: string, change: (known: Persona) => Persona) {
    const known = this.personas.get(id);
    if (known) this.upsertPersona(change(known));
  }

  private changePersona(id: string, change: Partial<Persona>) {
    const known = this.personas.get(id);
    if (known) this.upsertPersona({ ...known, ...change });
  }

  private apply(event: AnyEvent) {
    if (event.type.startsWith("goal.") && this.github !== null) this.refreshGithubSoon();
    if (event.type.startsWith("persona.")) return this.ingestPersona(event);
    if (event.type.startsWith("room.")) return this.ingestRoom(event);
    if (event.type.startsWith("memory.")) return this.refreshProposalsSoon();
    if (event.type.startsWith("ask.")) return this.askEvent(event);
    if (event.type.startsWith("share.")) return this.shareEvent(event);
    if (event.type === "need.snoozed" || event.type === "need.woken") return this.snoozeEvent(event);
    if (event.type.startsWith("confirmation.")) return this.refreshConfirmationsSoon();
    if (event.type === "progress.set") return this.ingestProgress(event);
    if (event.type === "owner.look_set") return this.setOwnerLook(event.data.look);
    if (event.type === "settings.changed") {
      this.settingsRevision++;
      if (event.data.key === "chrome") this.editRevision++;
      return this.changed();
    }
    this.ingestWork(event);
    const runId = "run_id" in event.data ? event.data.run_id : undefined;
    if (runId === undefined) return;
    this.wantRooms ||= (event.type === "run.started" || event.type === "run.ended") && (this.rooms ?? []).some(isLive);
    if (event.type === "run.turn.completed" && this.usageFollowers > 0) this.refreshUsageSoon();
    if (event.type === "run.turn.completed" && event.data.is_error) void this.refreshLane();
    if (endsLiveText.has(event.type)) {
      this.liveEnded.set(runId, Date.parse(event.at));
      this.liveText.delete(runId);
    }
    if (event.type === "run.ended" || event.type === "run.started") {
      this.latestEnded.clear();
      this.latestAsked.clear();
      this.latestGeneration += 1;
    }
    this.feeds.get(runId)?.add(event);
    this.barcodes.get(runId)?.add(event);
    this.refreshSoon();
    if (event.type.startsWith("approval.") || event.type === "run.ended" || event.type === "run.started") this.refreshMetricsSoon();
    this.changed();
  }

  private refreshSoon() {
    window.clearTimeout(this.refreshTimer);
    this.refreshTimer = window.setTimeout(() => {
      const rooms = this.wantRooms;
      this.wantRooms = false;
      void this.refresh(rooms);
    }, REFRESH_MS);
  }

  async refresh(withRooms = false) {
    const mine = ++this.refreshes;
    const ticket = withRooms ? this.roomRequests.begin() : 0;
    try {
      const [desk, rooms] = await Promise.all([fetchDesk(), withRooms ? fetchRooms().catch(() => null) : Promise.resolve(null)]);
      if (mine !== this.refreshes) return;
      if (rooms !== null && this.roomRequests.accept(ticket, rooms.as_of_seq)) this.rooms = rooms.rooms;
      if (this.desk && this.desk.lane.paused !== desk.lane.paused) this.refreshBoardSoon();
      this.desk = desk;
      this.adoptRuns();
      this.changed();
    } catch {
      return;
    }
  }
}
