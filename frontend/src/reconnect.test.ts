import assert from "node:assert/strict";
import { test } from "node:test";

import { startConnection } from "./connection.ts";
import { hashAction } from "./hashchange.ts";
import type { Roster } from "./roster.ts";
import { carriesLaunchToken } from "./session.ts";
import { Store } from "./store.ts";

class FakeSource {
  static last: FakeSource | null = null;
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  closed = false;
  url: string;
  constructor(url: string) {
    this.url = url;
    FakeSource.last = this;
  }
  addEventListener() {}
  close() {
    this.closed = true;
  }
}

const unauthenticated = () => new Response(JSON.stringify({ error: { code: "unauthenticated", message: "no" } }), { status: 401, headers: { "Content-Type": "application/json" } });
const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
const empty = { as_of_seq: 1, personas: [], goals: [], rooms: [], projects: [], tasks: [], runs: [], capabilities: [], lane: { paused: false, reason: "", resumes_at: null, detail: "" }, runtimes: { claude: { state: "ok", blocked: false } }, first_run: { state: "finished" } };

type Globals = { window?: unknown; EventSource?: unknown; location?: unknown; history?: unknown };

async function inPage(where: { hash: string; pathname: string; search: string }, answer: (url: string, token: string | null) => Promise<Response>, body: () => Promise<void>) {
  const g = globalThis as Globals;
  const real = { window: g.window, EventSource: g.EventSource, location: g.location, history: g.history, fetch: globalThis.fetch };
  g.window = globalThis;
  g.location = where;
  g.history = { replaceState: () => { where.hash = ""; } };
  g.EventSource = FakeSource;
  FakeSource.last = null;
  globalThis.fetch = (async (input: string | URL | Request, init?: RequestInit) => {
    const url = String(input);
    const token = url.endsWith("/auth/session") ? (JSON.parse(String(init?.body)) as { token: string }).token : null;
    return answer(url, token);
  }) as typeof fetch;
  try {
    await body();
  } finally {
    g.window = real.window;
    g.EventSource = real.EventSource;
    g.location = real.location;
    g.history = real.history;
    globalThis.fetch = real.fetch;
  }
}

const snapshots = () => new Response(JSON.stringify(empty), { status: 200, headers: { "Content-Type": "application/json" } });

test("a new launch token in the address after the session ended starts a session again without a reload", async () => {
  const exchanged: string[] = [];
  const where = { hash: "#t=old", pathname: "/", search: "" };
  await inPage(where, async (_url, token) => {
    if (token === null) return snapshots();
    exchanged.push(token);
    return token === "old" ? unauthenticated() : new Response(null, { status: 204 });
  }, async () => {
    const store = new Store();
    const roster = { replace: () => {}, apply: () => {} } as unknown as Roster;
    const connection = startConnection(roster, store);
    await wait(100);
    assert.equal(store.connection, "ended");
    assert.equal(FakeSource.last, null);

    where.hash = "#t=fresh";
    connection.reconnect();
    await wait(100);

    assert.deepEqual(exchanged, ["old", "fresh"]);
    assert.notEqual(store.connection, "ended");
    assert.ok(FakeSource.last, "the stream opened again");
    assert.equal(where.hash, "", "the token was cleared from the address");
  });
});

test("an old run whose session answer arrives refused after a reconnect does not end the new one or close its stream", async () => {
  const where = { hash: "#t=old", pathname: "/", search: "" };
  await inPage(where, async (_url, token) => {
    if (token === null) return snapshots();
    if (token === "old") {
      await wait(150);
      return unauthenticated();
    }
    return new Response(null, { status: 204 });
  }, async () => {
    const store = new Store();
    const roster = { replace: () => {}, apply: () => {} } as unknown as Roster;
    const connection = startConnection(roster, store);
    await wait(20);

    where.hash = "#t=fresh";
    connection.reconnect();
    await wait(80);
    const stream = FakeSource.last;
    assert.ok(stream, "the new run opened its stream");

    await wait(250);

    assert.notEqual(store.connection, "ended", "the old run's refusal arrived and was dropped");
    assert.equal(stream.closed, false);
    assert.equal(FakeSource.last, stream);
  });
});

test("an old run whose snapshots arrive after a reconnect does not open a second stream", async () => {
  const where = { hash: "", pathname: "/", search: "" };
  let slow = true;
  await inPage(where, async (url, token) => {
    if (token !== null) return new Response(null, { status: 204 });
    if (slow && url.endsWith("/api/v1/hello")) {
      slow = false;
      await wait(150);
    }
    return snapshots();
  }, async () => {
    const store = new Store();
    const roster = { replace: () => {}, apply: () => {} } as unknown as Roster;
    const connection = startConnection(roster, store);
    await wait(20);
    connection.reconnect();
    await wait(80);
    const stream = FakeSource.last;
    assert.ok(stream);

    await wait(250);

    assert.equal(FakeSource.last, stream, "only the newest run subscribed");
    assert.equal(stream.closed, false);
  });
});

test("coming back to the front retries a failed connection at once instead of waiting out the pause", async () => {
  const where = { hash: "", pathname: "/", search: "" };
  const listeners = new Map<string, () => void>();
  const g = globalThis as { document?: unknown };
  const realDocument = g.document;
  g.document = { visibilityState: "hidden", addEventListener: (name: string, listener: () => void) => listeners.set(name, listener) };
  let up = false;
  try {
    await inPage(where, async (url, token) => {
      if (!up) throw new TypeError("network down");
      return token !== null ? new Response(null, { status: 204 }) : snapshots();
    }, async () => {
      const store = new Store();
      const roster = { replace: () => {}, apply: () => {} } as unknown as Roster;
      startConnection(roster, store);
      await wait(50);
      assert.equal(store.connection, "reconnecting");
      assert.equal(store.connectionFailures, 1, "one failed attempt is counted");
      assert.equal(FakeSource.last, null);

      up = true;
      (g.document as { visibilityState: string }).visibilityState = "visible";
      listeners.get("visibilitychange")!();
      await wait(100);

      assert.ok(FakeSource.last, "the stream opened without waiting for the pause");
      assert.equal(store.connectionFailures, 0, "the return starts the count again");
    });
  } finally {
    g.document = realDocument;
  }
});

test("only a fragment with a non-empty launch token counts as one", () => {
  assert.equal(carriesLaunchToken("#t=abc"), true);
  assert.equal(carriesLaunchToken("#t="), false);
  assert.equal(carriesLaunchToken("#/floor"), false);
  assert.equal(carriesLaunchToken(""), false);
  assert.equal(carriesLaunchToken("#/records/x?t=1"), false);
});

test("a hash change with a launch token reconnects before the route test, and the event's own new address decides", () => {
  assert.equal(hashAction("http://127.0.0.1:5000/#t=abc"), "reconnect");
  assert.equal(hashAction("http://127.0.0.1:5000/#t="), "ignore");
  assert.equal(hashAction("http://127.0.0.1:5000/#/floor"), "route");
  assert.equal(hashAction("http://127.0.0.1:5000/"), "route");
  assert.equal(hashAction("http://127.0.0.1:5000/#something"), "ignore");
  assert.equal(hashAction("http://127.0.0.1:5000/#/floor?x=1#t=abc"), "route");
});
