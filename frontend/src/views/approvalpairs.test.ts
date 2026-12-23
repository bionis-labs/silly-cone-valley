import assert from "node:assert/strict";
import { test } from "node:test";

import type { GoalDetail, GoalTaskDetail, TaskPage } from "../api.ts";
import { parseShare, type Share } from "../sharemodel.ts";
import { Store } from "../store.ts";
import { boardOf, goal as blankGoal, task as blankTask, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { cutsOf, drag, loadPictures, pairFiles, rangesIn } from "../testing/pairs.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoal } from "./goal.ts";
import { createMobileGoal } from "./mobilegoal.ts";
import { createMobileTask } from "./mobiletask.ts";
import { mountTask } from "./task.ts";

const page = installPage();

const shareOf = (taskId: string, extra: Record<string, unknown> = {}): Share => {
  const id = (extra.id as string | undefined) ?? `s-${taskId}`;
  return parseShare({ id, task_id: taskId, title: taskId, created_at: "2026-12-01T00:00:00Z", files: pairFiles(1, 1, `Screen of ${taskId}`).map((file) => ({ ...file, url: `/shared/${id}/${file.n}/${file.name}` })), ...extra })!;
};

type Opened = { host: TestElement; store: Store; stop: () => void; reload: () => Promise<void>; ship: () => Promise<void> };
type Place = { name: string; goal: boolean; phone: boolean; href: (id: string) => string; command: (stage: string) => unknown; open: (shares: Share[], taskIds?: string[]) => Promise<Opened> };
type Mounted = { stop: () => void; reload: () => void };

const row = (id: string): GoalTaskDetail => ({
  task_id: id, key: id, title: `Task ${id}`, state: "done", persona_id: "", kind: "code", attempts: 1, attention: "", deps: [], size: "S", role: "builder",
  waiting: "", waiting_needs_you: false, merge: "", stalled: "", review: null,
});

function goalPlace(name: string, phone: boolean, href: (id: string) => string, mount: (host: TestElement, store: Store) => Mounted): Place {
  return {
    name, goal: true, phone, href,
    command: (stage) => ({ type: "goal.ship", payload: { goal_id: "g1", stage } }),
    async open(shares, taskIds = ["t1", "t2"]) {
      const detail: GoalDetail = {
        goal: blankGoal("g1", { brief: "Redraw the settings", branch: "scv/goal-g1", state: "ready_to_ship", total: taskIds.length, merged: taskIds.length, tasks: taskIds.map((id) => ({ task_id: id, key: id, title: `Task ${id}`, state: "done", persona_id: "", kind: "code", attempts: 1, attention: "" })) }),
        tasks: taskIds.map(row),
        ship: { tasks: taskIds.map((id) => ({ task_id: id, title: `Task ${id}`, commit: "c".repeat(40), own: [] })), roots: [], folder_roots: [], checks: [], diff_problem: "", diff: null },
      };
      page.reset({
        "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }),
        "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { goal: {}, note: "" } } }),
      });
      const store = new Store();
      store.goals = [detail.goal];
      store.shares = shares;
      const listeners: ((goalId: string) => void)[] = [];
      store.onGoalActivity = (listener) => (listeners.push(listener), () => {});
      const host = new TestElement("section", page.fake);
      const mounted = mount(host, store);
      await page.settle();
      const reload = async () => {
        for (const listener of listeners) listener("g1");
        await page.settle();
      };
      return {
        host, store, stop: mounted.stop, reload,
        async ship() {
          detail.goal = { ...detail.goal, state: "shipped" };
          await reload();
        },
      };
    },
  };
}

function taskPlace(name: string, phone: boolean, mount: (host: TestElement, store: Store) => Mounted): Place {
  return {
    name, goal: false, phone, href: () => "",
    command: (stage) => ({ type: "task.approve", payload: { task_id: "t1", stage } }),
    async open(shares, goalIds) {
      const body: TaskPage = { task: blankTask("t1", { goal_id: goalIds?.[0] ?? "", state: "verified", attention: "approve", commit: "c".repeat(40), branch: "scv/task-t1" }), receipts: [], events: [], next_after: 0, more: false };
      page.reset({
        "/api/v1/snapshot/task/t1/review": () => ({ status: 200, body: { commit: "c".repeat(40), files: [], text: "", truncated: false } }),
        "/api/v1/snapshot/task/t1": () => ({ status: 200, body }),
        "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { task: {}, note: "" } } }),
      });
      const store = new Store();
      store.board = boardOf([body.task]);
      store.shares = shares;
      const listeners: ((taskId: string) => void)[] = [];
      store.onTaskEvent = (listener) => (listeners.push(listener), () => {});
      const host = new TestElement("section", page.fake);
      const mounted = mount(host, store);
      await page.settle();
      const reload = async () => {
        for (const listener of listeners) listener("t1");
        mounted.reload();
        await page.settle();
      };
      return {
        host, store, stop: mounted.stop, reload,
        async ship() {
          body.task = { ...body.task, state: "done", attention: "" };
          store.board = boardOf([body.task]);
          await reload();
        },
      };
    },
  };
}

const places: Place[] = [
  goalPlace("goal page", false, (id) => `#/tasks/${id}`, (host, store) => ({ stop: mountGoal(host as unknown as HTMLElement, store, "g1"), reload: () => {} })),
  goalPlace("phone goal", true, (id) => `#/task/${id}`, (host, store) => {
    const screen = createMobileGoal(store, "g1");
    host.append(screen.node as unknown as TestElement);
    screen.render();
    return { stop: screen.stop, reload: () => {} };
  }),
  taskPlace("task page", false, (host, store) => ({ stop: mountTask(host as unknown as HTMLElement, store, "t1"), reload: () => {} })),
  taskPlace("phone task", true, (host, store) => {
    const screen = createMobileTask(store, "t1");
    host.append(screen.node as unknown as TestElement);
    screen.render();
    const unsubscribe = store.subscribe(screen.render);
    return { stop: () => (unsubscribe(), screen.stop()), reload: screen.render };
  }),
];

const cardOf = (host: TestElement) => host.find("section").find((node) => node.className === "ba-card") ?? null;
const slidersOnCard = (host: TestElement) => (cardOf(host) === null ? [] : rangesIn(cardOf(host)!).map((range) => range.getAttribute("aria-label")!.replace(", before and after", "")));
const linksOnCard = (host: TestElement) => (cardOf(host)?.find("a") ?? []).map((link) => [link.textContent, link.getAttribute("href")]);
const pushButtons = (host: TestElement) => host.find("div").filter((node) => node.className === "delivery-steps").flatMap((steps) => steps.find("button"));
const described = (host: TestElement) => pushButtons(host).map((button) => [button.id, button.textContent, button.disabled, button.className]);
const sent = () => page.commands().map((call) => JSON.parse(call.body));
const moreButton = (host: TestElement) => host.find("button").find((button) => /^Show \d+ more$/.test(button.textContent)) ?? null;
const inOrder = (host: TestElement, first: TestElement, then: TestElement) => {
  const all = host.find("*");
  return all.indexOf(first) < all.indexOf(then);
};
let people = 0;
const repaint = async (opened: Opened) => {
  opened.store.setPersonas(team(`p${++people}\tNew\tbuilder`));
  await opened.reload();
};
const remove = async (store: Store, id: string) => {
  store.shareRemoved({ ...store.shareById(id)!, removedAt: "2026-12-10T00:00:00Z" });
  await page.settle();
};

for (const place of places) {
  const mine = place.goal ? ["t1", "t2"] : ["t1"];
  const shares = () => mine.map((id) => shareOf(id));
  const names = mine.map((id) => `Screen of ${id}`);
  const during = async (shared: Share[], taskIds: string[] | undefined, body: (opened: Opened) => Promise<void> | void) => {
    const opened = await place.open(shared, taskIds);
    try {
      await body(opened);
    } finally {
      opened.stop();
    }
  };

  test(`${place.name}: the pairs are on the push card, headed Before and after${place.goal ? ", each under its task's title as a link" : " with no title of its own"}`, () =>
    during(shares(), undefined, ({ host }) => {
      assert.deepEqual(slidersOnCard(host), names);
      assert.equal(cardOf(host)!.find(place.phone ? "h2" : "h3")[0]?.textContent, "Before and after");
      assert.deepEqual(linksOnCard(host), place.goal ? mine.map((id) => [`Task ${id}`, place.href(id)]) : []);
      if (place.name === "task page") assert.ok(host.find("section").find((node) => node.getAttribute("aria-label") === "Approve the push")!.contains(cardOf(host)));
      else assert.ok(inOrder(host, cardOf(host)!, pushButtons(host)[0]!), "the pairs come above the push buttons");
    }));

  test(`${place.name}: without a pair there is nothing and no new words`, () => {
    const plain = parseShare({ id: "s-plain", task_id: "t1", title: "notes", files: [{ n: 1, name: "a.md", kind: "markdown", url: "/shared/s-plain/1/a.md" }] })!;
    return during([plain, shareOf("t1", { id: "s-removed", removed_at: "2026-12-02T00:00:00Z" })], undefined, ({ host }) => {
      assert.ok(pushButtons(host).length > 1);
      assert.equal(cardOf(host), null);
      assert.ok(!host.textContent.includes("Before and after"));
    });
  });

  test(`${place.name}: the push buttons are the same with pairs, and work while a picture loads and after it failed`, async () => {
    let without: unknown[] = [];
    await during([], undefined, ({ host }) => void (without = described(host)));
    for (const fail of [false, true]) {
      await during(shares(), undefined, async ({ host }) => {
        if (fail) {
          for (const img of host.find("img")) img.fire("error");
          assert.ok(cardOf(host)!.textContent.includes("picture could not be read"));
        }
        assert.deepEqual(described(host), without);
        pushButtons(host)[1]!.click();
        await page.settle();
        assert.deepEqual(sent(), [place.command("pushed")]);
      });
    }
  });

  test(`${place.name}: a handle and a drag outlive a repaint, and no old push button does`, () =>
    during(shares(), undefined, async (opened) => {
      const { host } = opened;
      const [range] = rangesIn(cardOf(host)!);
      loadPictures(cardOf(host)!);
      drag(range!, 20);
      range!.focus();
      const cuts = cutsOf(range!);
      const old = pushButtons(host);
      await repaint(opened);
      assert.equal(rangesIn(cardOf(host)!)[0], range);
      assert.equal(range!.value, "20");
      assert.equal(cutsOf(range!), cuts, "the slider was never taken off the page");
      assert.equal(page.fake.activeElement, range);
      const fresh = pushButtons(host);
      assert.equal(fresh.length, old.length);
      assert.ok(old.every((button) => !button.isConnected), "no button from before the repaint is left standing");
      fresh[1]!.click();
      await page.settle();
      assert.deepEqual(sent(), [place.command("pushed")]);
    }));

  test(`${place.name}: while a push runs every push button standing is disabled`, () =>
    during(shares(), undefined, async (opened) => {
      let release = () => {};
      page.gate = new Promise<void>((resolve) => (release = resolve));
      pushButtons(opened.host)[1]!.click();
      await repaint(opened);
      assert.ok(pushButtons(opened.host).length > 1);
      assert.ok(pushButtons(opened.host).every((button) => button.disabled));
      release();
      await page.settle();
    }));

  test(`${place.name}: a pair shared or removed while the card is open appears or goes`, () =>
    during([], undefined, async ({ host, store }) => {
      assert.equal(cardOf(host), null);
      store.shareRemoved(shareOf("t1"));
      await page.settle();
      assert.deepEqual(slidersOnCard(host), ["Screen of t1"]);
      store.shareRemoved(shareOf("t1", { id: "s-newer", created_at: "2026-12-09T00:00:00Z", files: pairFiles(1, 1, "Newer screen") }));
      await page.settle();
      assert.deepEqual(slidersOnCard(host), ["Newer screen"]);
      await remove(store, "s-newer");
      assert.deepEqual(slidersOnCard(host), ["Screen of t1"]);
      await remove(store, "s-t1");
      assert.equal(cardOf(host), null);
      assert.ok(!host.textContent.includes("Before and after"));
    }));

  test(`${place.name}: once pushed the pairs leave the card`, () =>
    during(shares(), undefined, async (opened) => {
      assert.ok(cardOf(opened.host));
      await opened.ship();
      assert.equal(cardOf(opened.host), null);
    }));

  if (!place.goal) {
    test(`${place.name}: a task of a goal has no push card of its own, so no pairs on one`, () =>
      during(shares(), ["g1"], ({ host }) => assert.equal(cardOf(host), null)));
    continue;
  }

  const six = ["t1", "t2", "t3", "t4", "t5", "t6"];

  test(`${place.name}: six tasks with a pair show four, and Show 2 more opens the other two in place, once`, () =>
    during(six.map((id) => shareOf(id)), six, async (opened) => {
      const { host, store } = opened;
      assert.deepEqual(slidersOnCard(host), six.slice(0, 4).map((id) => `Screen of ${id}`));
      assert.equal(moreButton(host)?.textContent, "Show 2 more");
      const [first] = rangesIn(cardOf(host)!);
      const cuts = cutsOf(first!);
      moreButton(host)!.click();
      assert.deepEqual(slidersOnCard(host), six.map((id) => `Screen of ${id}`));
      assert.equal(moreButton(host), null);
      assert.equal(page.fake.activeElement?.textContent, "Task t5", "focus goes to the first pair that opened");
      await repaint(opened);
      assert.equal(slidersOnCard(host).length, 6, "what was opened stays open");
      assert.equal(moreButton(host), null);
      assert.equal(rangesIn(cardOf(host)!)[0], first);
      assert.equal(cutsOf(first!), cuts);
      await remove(store, "s-t6");
      assert.equal(slidersOnCard(host).length, 5);
      assert.equal(moreButton(host), null);
    }));

  test(`${place.name}: the count behind Show more is the tasks whose pair is not shown`, () =>
    during(["t1", "t2", "t3", "t4", "t6"].map((id) => shareOf(id)), six, async ({ host, store }) => {
      assert.equal(moreButton(host)?.textContent, "Show 1 more");
      await remove(store, "s-t6");
      assert.equal(moreButton(host), null);
    }));
}
