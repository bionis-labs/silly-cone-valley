import { fetchBoard, fetchDesk, fetchGoals, fetchHello, fetchRooms, fetchRoster, fetchUsage, isSessionEnded, type Persona } from "./api.ts";
import { decodeEvent, eventTypes } from "./events.ts";
import type { Roster } from "./roster.ts";
import { establishSession } from "./session.ts";
import type { Store } from "./store.ts";

export type ConnectionState = "connecting" | "live" | "reconnecting" | "ended";

const MAX_DELAY_MS = 15000;

export type RosterSink = Pick<Roster, "replace" | "apply">;

export function startConnection(roster: RosterSink, store: Store) {
  let source: EventSource | null = null;
  let timer: number | undefined;
  let failures = 0;
  let generation = 0;

  function closeStream() {
    source?.close();
    source = null;
  }

  function end() {
    closeStream();
    clearTimeout(timer);
    store.setConnection("ended");
  }

  function retryLater() {
    closeStream();
    const delay = Math.min(1000 * 2 ** failures, MAX_DELAY_MS);
    failures += 1;
    store.setConnection("reconnecting", failures);
    timer = window.setTimeout(run, delay);
  }

  async function reloadRoster() {
    try {
      const snapshot = await fetchRoster();
      roster.replace(snapshot.personas, snapshot.as_of_seq);
      store.setPersonas(snapshot.personas as Persona[]);
      store.setHirable(snapshot.hirable ?? []);
    } catch {
      return;
    }
  }

  function serverEvent(message: Event) {
    try {
      const event = decodeEvent(JSON.parse((message as MessageEvent<string>).data));
      if (!event) return;
      if (event.type === "persona.created" || event.type === "persona.updated" || event.type === "persona.role_changed" || event.type === "persona.look_set" || event.type === "persona.title_set" || event.type === "persona.props_set" || event.type === "persona.dismissed" || event.type === "persona.rehired") roster.apply(event);
      store.ingest(event);
      if (event.type === "persona.rehired") void reloadRoster();
    } catch {
      return;
    }
  }

  function subscribe(afterSeq: number) {
    const stream = new EventSource(`/api/v1/events?after=${afterSeq}`);
    source = stream;
    stream.onopen = () => {
      failures = 0;
      store.setConnection("live");
    };
    stream.onerror = () => {
      if (stream.readyState === EventSource.CLOSED) retryLater();
      else {
        failures += 1;
        store.setConnection("reconnecting", failures);
      }
    };
    stream.addEventListener("resync", () => {
      closeStream();
      store.setConnection("reconnecting");
      void run();
    });
    for (const type of eventTypes) stream.addEventListener(type, serverEvent);
  }

  function reconnect() {
    closeStream();
    clearTimeout(timer);
    failures = 0;
    store.setConnection("connecting");
    void run();
  }

  async function run() {
    const mine = ++generation;
    try {
      if ((await establishSession()) === "ended") return mine === generation ? end() : undefined;
      const [hello, snapshot, desk, board, usage, goals, rooms] = await Promise.all([
        fetchHello(), fetchRoster(), fetchDesk(), fetchBoard(), fetchUsage(), fetchGoals(), fetchRooms(),
      ]);
      if (mine !== generation) return;
      store.setCapabilities(hello.capabilities);
      roster.replace(snapshot.personas, snapshot.as_of_seq);
      store.setPersonas(snapshot.personas as Persona[]);
      store.setHirable(snapshot.hirable ?? []);
      store.load(desk, null, { board, usage, goals: goals.goals, goalsAsOf: goals.as_of_seq, rooms });
      void store.refreshProposals();
      void store.refreshAsks();
      void store.refreshShares();
      void store.refreshSnoozes();
      void store.refreshConfirmations();
      void store.refreshGithub();
      subscribe(Math.min(snapshot.as_of_seq, desk.as_of_seq, board.as_of_seq, goals.as_of_seq, rooms.as_of_seq));
    } catch (error) {
      if (mine !== generation) return;
      if (isSessionEnded(error)) end();
      else retryLater();
    }
  }

  function retryNow() {
    if (store.connection !== "reconnecting") return;
    closeStream();
    clearTimeout(timer);
    failures = 0;
    store.setConnection("reconnecting");
    void run();
  }

  if (typeof document !== "undefined") {
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") retryNow();
    });
    document.defaultView?.addEventListener("online", retryNow);
  }

  store.setConnection("connecting");
  void run();
  return { end, reconnect };
}
