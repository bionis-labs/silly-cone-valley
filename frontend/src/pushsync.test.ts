import assert from "node:assert/strict";
import { test } from "node:test";

import { phoneRouteOf, startPushSync, type PushBridge, type PushSyncEnv } from "./pushsync.ts";

const settings = { project_id: "demo-project", app_id: "1:123:android:abc", api_key: "AIza-client-key-7", sender_id: "123" };
const snapshot = (over: Record<string, unknown> = {}) => ({ enabled: true, project_id: "demo-project", has_key: true, phones: 1, settings, ...over });
const flush = () => new Promise((resolve) => setImmediate(resolve));

function rig(start: { token?: string; remote?: string; phone?: string; link?: string; snapshot?: unknown } = {}) {
  const calls = { configure: [] as string[], takeLink: 0, sends: [] as [string, object][], hashes: [] as string[], reads: 0 };
  const device = { token: start.token ?? "", remote: start.remote ?? "mac-1", phone: start.phone ?? "phone-1", link: start.link ?? "" };
  const wire = { current: "snapshot" in start ? start.snapshot : snapshot() };
  const bridge: PushBridge = {
    configure: (json) => (calls.configure.push(json), true),
    state: () => JSON.stringify({ token: device.token, remote: device.remote, phone: device.phone }),
    takeLink: () => {
      calls.takeLink += 1;
      const link = device.link;
      device.link = "";
      return link;
    },
  };
  let now = 0;
  const scheduled: { at: number; run: () => void; live: boolean }[] = [];
  const rounds = { again: () => {} };
  const env: PushSyncEnv = {
    live: (run) => ((rounds.again = run), run(), () => (rounds.again = () => {})),
    win: { ScvPush: bridge },
    read: async () => (calls.reads += 1, wire.current),
    send: async (command, body) => void calls.sends.push([command, body]),
    setHash: (hash) => void calls.hashes.push(hash),
    after: (run, ms) => {
      const entry = { at: now + ms, run, live: true };
      scheduled.push(entry);
      return () => {
        entry.live = false;
      };
    },
  };
  const advance = async (ms: number) => {
    const until = now + ms;
    for (;;) {
      const next = scheduled.filter((entry) => entry.live && entry.at <= until).sort((a, b) => a.at - b.at)[0];
      if (next === undefined) break;
      next.live = false;
      now = next.at;
      next.run();
      await flush();
    }
    now = until;
  };
  return { env, calls, device, wire, advance, again: () => rounds.again(), pending: () => scheduled.filter((entry) => entry.live).length };
}

test("with no native bridge it does nothing", async () => {
  const { env, calls } = rig();
  const stop = startPushSync({ ...env, win: {} });
  await flush();
  assert.equal(calls.reads, 0);
  assert.deepEqual(calls.sends, []);
  stop();
});

test("with push off it configures nothing", async () => {
  for (const wire of [snapshot({ enabled: false }), snapshot({ settings: null }), snapshot({ settings: { project_id: "x" } }), "garbage", null]) {
    const { env, calls } = rig({ token: "t", snapshot: wire });
    startPushSync(env);
    await flush();
    assert.deepEqual(calls.configure, []);
    assert.deepEqual(calls.sends, []);
  }
});

test("with push on it configures once with the public settings and registers the token with its remote and phone", async () => {
  const { env, calls } = rig({ token: "tok-1" });
  startPushSync(env);
  await flush();
  assert.deepEqual(calls.configure.map((json) => JSON.parse(json)), [settings]);
  assert.deepEqual(calls.sends, [["push.register", { token: "tok-1", remote: "mac-1", phone: "phone-1" }]]);
});

test("it registers again when the token or remote changes and not otherwise", async () => {
  const { env, calls, device, again } = rig({ token: "tok-1" });
  startPushSync(env);
  await flush();
  again();
  await flush();
  assert.equal(calls.sends.length, 1);
  device.token = "tok-2";
  again();
  await flush();
  device.remote = "mac-2";
  again();
  await flush();
  assert.deepEqual(calls.sends.map(([, body]) => body), [
    { token: "tok-1", remote: "mac-1", phone: "phone-1" },
    { token: "tok-2", remote: "mac-1", phone: "phone-1" },
    { token: "tok-2", remote: "mac-2", phone: "phone-1" },
  ]);
});

test("it never logs or sends the settings key anywhere but the bridge", async () => {
  const logged: unknown[] = [];
  const originals = { log: console.log, warn: console.warn, error: console.error, info: console.info };
  for (const name of Object.keys(originals) as (keyof typeof originals)[]) console[name] = (...args: unknown[]) => void logged.push(args);
  try {
    const { env, calls, advance } = rig({ token: "tok-1", snapshot: snapshot({ settings: { ...settings, api_key: "AIza-secret-key" } }) });
    env.read = async () => {
      throw new Error("boom AIza-secret-key");
    };
    startPushSync(env);
    await advance(40_000);
    const good = rig({ token: "tok-1", snapshot: snapshot({ settings: { ...settings, api_key: "AIza-secret-key" } }) });
    startPushSync(good.env);
    await good.advance(40_000);
    assert.equal(JSON.stringify(good.calls.sends).includes("AIza-secret-key"), false);
    assert.equal(JSON.stringify(good.calls.hashes).includes("AIza-secret-key"), false);
    assert.equal(JSON.stringify(calls.sends).includes("AIza-secret-key"), false);
  } finally {
    Object.assign(console, originals);
  }
  assert.equal(JSON.stringify(logged).includes("AIza-secret-key"), false);
});

test("a token that arrives late is picked up and registered once", async () => {
  const { env, calls, device, advance, pending } = rig({ token: "" });
  startPushSync(env);
  await flush();
  assert.deepEqual(calls.sends, []);
  await advance(6_000);
  assert.deepEqual(calls.sends, []);
  device.token = "late-token";
  await advance(2_000);
  await advance(20_000);
  assert.deepEqual(calls.sends, [["push.register", { token: "late-token", remote: "mac-1", phone: "phone-1" }]]);
  assert.equal(pending(), 0, "once everything is registered the schedule ends");
});

test("with a token that never lands the retries stop after about thirty seconds", async () => {
  const { env, calls, advance, pending } = rig({ token: "" });
  startPushSync(env);
  await flush();
  await advance(31_000);
  const reads = calls.takeLink;
  assert.ok(reads >= 2 && reads <= 20, `took the link ${reads} times`);
  assert.equal(pending(), 0);
  await advance(120_000);
  assert.equal(calls.takeLink, reads);
  assert.deepEqual(calls.sends, []);
});

test("configure is called again only when the settings change", async () => {
  const { env, calls, wire, again } = rig({ token: "tok-1" });
  startPushSync(env);
  await flush();
  again();
  await flush();
  assert.equal(calls.configure.length, 1);
  wire.current = snapshot({ settings: { ...settings, project_id: "other-project" } });
  again();
  await flush();
  assert.deepEqual(calls.configure.map((json) => JSON.parse(json).project_id), ["demo-project", "other-project"]);
});

test("a reconnect with nothing changed does not register again", async () => {
  const { env, calls, again } = rig({ token: "tok-1" });
  startPushSync(env);
  await flush();
  again();
  await flush();
  again();
  await flush();
  assert.equal(calls.sends.length, 1);
});

test("a tapped link is taken, mapped to the phone route and applied once", async () => {
  const { env, calls, device, advance } = rig({ token: "tok-1", link: "#/goals/g1" });
  startPushSync(env);
  await flush();
  await advance(10_000);
  assert.deepEqual(calls.hashes, ["#/goal/g1"]);
  device.link = "#/rooms/r%201";
  await advance(10_000);
  assert.deepEqual(calls.hashes, ["#/goal/g1"], "the schedule had ended, a new link waits for the next round");
});

test("a link that the native side only hands over later is still applied", async () => {
  const { env, calls, device, advance } = rig({ token: "", remote: "" });
  startPushSync(env);
  await flush();
  device.remote = "mac-1";
  device.link = "#/tasks/t9";
  await advance(4_000);
  assert.deepEqual(calls.hashes, ["#/task/t9"]);
});

test("a link works when push is off and the snapshot cannot be read", async () => {
  const { env, calls } = rig({ link: "#/goals/g2" });
  env.read = async () => {
    throw new Error("down");
  };
  startPushSync(env);
  await flush();
  assert.deepEqual(calls.hashes, ["#/goal/g2"]);
});

test("a pushed href maps to the phone route, unknown ones to the Inbox and garbage is ignored", () => {
  assert.equal(phoneRouteOf("#/goals/g1"), "#/goal/g1");
  assert.equal(phoneRouteOf("#/tasks/t1"), "#/task/t1");
  assert.equal(phoneRouteOf("#/rooms/r1"), "#/room/r1");
  assert.equal(phoneRouteOf("#/usage"), "#/inbox");
  assert.equal(phoneRouteOf("#/rooms/new"), "#/inbox");
  assert.equal(phoneRouteOf("#/goals/"), "#/inbox");
  assert.equal(phoneRouteOf("#/goals/%E0%A4%A"), "#/inbox");
  for (const garbage of ["", "javascript:alert(1)", "https://example.test/#/goals/g1", "#goals/g1", "#/goals/<script>", "#/goals/g1 x", "#/goals/\u202eg1", "#/" + "a".repeat(500)]) {
    assert.equal(phoneRouteOf(garbage), null, garbage);
  }
  assert.equal(phoneRouteOf(undefined as unknown as string), null);
});

test("the stop function cancels the timers and later rounds", async () => {
  const { env, calls, device, advance, again, pending } = rig({ token: "" });
  const stop = startPushSync(env);
  await flush();
  assert.equal(pending(), 1);
  stop();
  assert.equal(pending(), 0);
  device.token = "late";
  device.link = "#/goals/g1";
  await advance(60_000);
  again();
  await flush();
  assert.deepEqual(calls.sends, []);
  assert.deepEqual(calls.hashes, []);
  assert.equal(calls.reads, 1);
});

test("a failed register is tried again on the next tick", async () => {
  const { env, calls, advance } = rig({ token: "tok-1" });
  let failing = true;
  const send = env.send;
  env.send = async (command, body) => {
    if (failing) {
      failing = false;
      throw new Error("offline");
    }
    return send(command, body);
  };
  startPushSync(env);
  await flush();
  assert.equal(calls.sends.length, 0);
  await advance(2_000);
  assert.equal(calls.sends.length, 1);
});
