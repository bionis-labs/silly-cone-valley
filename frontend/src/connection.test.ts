import assert from "node:assert/strict";
import { test } from "node:test";

import type { Persona } from "./api.ts";
import { startConnection } from "./connection.ts";
import type { Roster } from "./roster.ts";
import { Store } from "./store.ts";

type Listener = (message: { data: string }) => void;

class FakeSource {
  static last: FakeSource | null = null;
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  listeners = new Map<string, Listener>();
  url: string;
  constructor(url: string) {
    this.url = url;
    FakeSource.last = this;
  }
  addEventListener(type: string, listener: Listener) {
    this.listeners.set(type, listener);
  }
  close() {}
  send(type: string, seq: number, data: object) {
    this.listeners.get(type)?.({ data: JSON.stringify({ seq, type, v: 1, at: "2026-12-02T12:00:00Z", data }) });
  }
}

const look = { skin: "#e2b494", hair: "#8a6a45", style: "curly", shirt: "#4d5a3c", acc: [] };
const wanted = (path: string, body: object) => ({ path, body });

test("a persona hired back is drawn with the look the engine stores, not the plain one the event could carry", async () => {
  const realWindow = (globalThis as { window?: unknown }).window;
  const realFetch = globalThis.fetch;
  const realSource = (globalThis as { EventSource?: unknown }).EventSource;
  const realLocation = (globalThis as { location?: unknown }).location;
  const asked: string[] = [];
  const answers = [
    wanted("/hello", { engine_version: "t", protocol: "1.0", capabilities: [] }),
    wanted("/snapshot/desk", { as_of_seq: 1, lane_paused: false, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, runtimes: { claude: { state: "ok", blocked: false } }, first_run: { state: "finished" }, runs: [] }),
    wanted("/snapshot/metrics", { as_of_seq: 1 }),
    wanted("/snapshot/board", { as_of_seq: 1, projects: [], tasks: [] }),
    wanted("/snapshot/usage", {}),
    wanted("/snapshot/goals", { as_of_seq: 1, goals: [] }),
    wanted("/snapshot/rooms", { as_of_seq: 1, rooms: [] }),
  ];
  let rosterAnswer: { as_of_seq: number; personas: Persona[] } = { as_of_seq: 1, personas: [{ id: "erlich", name: "Erlich", role: "host" }] };
  (globalThis as { window?: unknown }).window = globalThis;
  (globalThis as { location?: unknown }).location = { hash: "", pathname: "/", search: "" };
  (globalThis as { EventSource?: unknown }).EventSource = FakeSource;
  globalThis.fetch = (async (input: string | URL | Request) => {
    const url = String(input);
    asked.push(url);
    const body = url.endsWith("/snapshot/roster") ? rosterAnswer : answers.find((a) => url.endsWith(a.path))?.body ?? {};
    return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
  }) as typeof fetch;
  try {
    const store = new Store();
    const replaced: Persona[][] = [];
    const roster = { replace: (personas: Persona[]) => replaced.push(personas), apply: () => {} } as unknown as Roster;
    startConnection(roster, store);
    await new Promise((resolve) => setTimeout(resolve, 100));
    assert.ok(FakeSource.last, "the stream opened");
    rosterAnswer = { as_of_seq: 9, personas: [{ id: "erlich", name: "Erlich", role: "host" }, { id: "dinesh", name: "Dinesh", role: "builder", look }] };

    FakeSource.last.send("persona.rehired", 9, { persona_id: "dinesh", name: "Dinesh", role: "builder", custom: false });
    await new Promise((resolve) => setTimeout(resolve, 100));

    assert.deepEqual(store.personaOf("dinesh")?.look, look);
    assert.equal(replaced.at(-1)?.find((persona) => persona.id === "dinesh")?.look?.hair, "#8a6a45");
  } finally {
    (globalThis as { window?: unknown }).window = realWindow;
    (globalThis as { EventSource?: unknown }).EventSource = realSource;
    (globalThis as { location?: unknown }).location = realLocation;
    globalThis.fetch = realFetch;
  }
});
