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
import { createCardPairs } from "./beforeafter.ts";
import { mountTask } from "./task.ts";

const page = installPage();

const shareOf = (taskId: string, extra: Record<string, unknown> = {}): Share => {
  const id = (extra.id as string | undefined) ?? `s-${taskId}`;
  return parseShare({ id, task_id: taskId, title: taskId, created_at: "2026-12-01T00:00:00Z", files: pairFiles(1, 1, `Screen of ${taskId}`).map((file) => ({ ...file, url: `/shared/${id}/${file.n}/${file.name}` })), ...extra })!;
};

const rawShare = (taskId: string) => ({ id: `s-${taskId}`, task_id: taskId, title: taskId, created_at: "2026-12-01T00:00:00Z", files: pairFiles(1, 1, `Screen of ${taskId}`).map((file) => ({ ...file, url: `/shared/s-${taskId}/${file.n}/${file.name}` })) });

type Opened = { host: TestElement; store: Store; stop: () => void; reload: () => Promise<void>; ship: () => Promise<void> };
type Place = { name: string; goal: boolean; phone: boolean; href: (id: string) => string; command: (stage: string) => unknown; open: (shares: Share[], taskIds?: string[], busy?: boolean) => Promise<Opened> };
type Mounted = { stop: () => void; reload: () => void };

const row = (id: string): GoalTaskDetail => ({
  task_id: id, key: id, title: `Task ${id}`, state: "done", persona_id: "", kind: "code", attempts: 1, attention: "", deps: [], size: "S", role: "builder",
  waiting: "", waiting_needs_you: false, merge: "", stalled: "", review: null,
});

function goalPlace(name: string, phone: boolean, href: (id: string) => string, mount: (host: TestElement, store: Store) => Mounted): Place {
  return {
    name, goal: true, phone, href,
    command: (stage) => ({ type: "goal.ship", payload: { goal_id: "g1", stage } }),
    async open(shares, taskIds = ["t1", "t2"], busy = false) {
      const detail: GoalDetail = {
        goal: blankGoal("g1", { brief: "Redraw the settings", branch: "scv/goal-g1", state: busy ? "running" : "ready_to_ship", total: taskIds.length, merged: taskIds.length, tasks: taskIds.map((id) => ({ task_id: id, key: id, title: `Task ${id}`, state: "done", persona_id: "", kind: "code", attempts: 1, attention: "" })) }),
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
      store.sharesListed = listed;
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
    async open(shares, goalIds, busy = false) {
      const body: TaskPage = { task: blankTask("t1", { goal_id: goalIds?.[0] ?? "", ...(busy ? { state: "active", persona_id: "dinesh", run_id: "r1" } : { state: "verified", attention: "approve", commit: "c".repeat(40) }), branch: "scv/task-t1" }), receipts: [], events: [], next_after: 0, more: false };
      page.reset({
        "/api/v1/snapshot/task/t1/review": () => ({ status: 200, body: { commit: "c".repeat(40), files: [], text: "", truncated: false } }),
        "/api/v1/snapshot/task/t1": () => ({ status: 200, body }),
        "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { task: {}, note: "" } } }),
      });
      const store = new Store();
      store.board = boardOf([body.task]);
      store.shares = shares;
      store.sharesListed = listed;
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

const blockOf = (host: TestElement) => host.find("section").find((node) => node.className === "ba-card") ?? null;
const cardOf = (host: TestElement) => (blockOf(host)?.hidden === false ? blockOf(host) : null);
const slidersOnCard = (host: TestElement) => (cardOf(host) === null ? [] : rangesIn(cardOf(host)!).map((range) => range.getAttribute("aria-label")!.replace(", before and after", "")));
const seenText = (node: TestElement): string => (node.hidden ? "" : node.children.map((child) => (child instanceof TestElement ? seenText(child) : child.data)).join(""));
const ownsPictures = (node: TestElement | null): boolean => node !== null && (node.className === "ba-card" || node.getAttribute("aria-label") === "Before and after" || node.className.includes("task-shares") || ownsPictures(node.parent));
const controlsIn = (host: TestElement) => host.find("*").filter((node) => ["button", "input", "textarea", "select", "details", "ul"].includes(node.localName) && !ownsPictures(node));
const plainShare = () => parseShare({ id: "s-notes", task_id: "t1", title: "notes", created_at: "2026-12-05T00:00:00Z", files: [{ n: 1, name: "a.md", kind: "markdown", url: "/shared/s-notes/1/a.md" }] })!;
const imagesOf = (node: TestElement) => node.find("img");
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

let listed = true;
const scrollTo = (y: number) => void Object.assign((globalThis as unknown as { window: object }).window, { scrollY: y });
const scrolls: number[] = [];
function placedRow(host: TestElement, base: number) {
  const row = blockOf(host)!.nextElementSibling!;
  const top = () => {
    const card = cardOf(host);
    const figures = card?.find("figure") ?? [];
    return base + 100 * (card === null ? 0 : rangesIn(card).length) + 30 * figures.filter((figure) => figure.getAttribute("data-shape") !== null).length + 7 * (card?.find("p").length ?? 0);
  };
  row.getBoundingClientRect = () => ({ x: 0, y: top(), left: 0, top: top(), right: 100, bottom: top() + 40, width: 100, height: 40 });
  scrolls.length = 0;
  scrollTo(0);
  Object.assign((globalThis as unknown as { window: object }).window, { scrollBy: (_x: number, y: number) => void scrolls.push(y) });
  return top;
}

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
      assert.ok(!seenText(host).includes("Before and after"));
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
      assert.ok(!seenText(host).includes("Before and after"));
    }));

  test(`${place.name}: once pushed the pairs leave the card`, () =>
    during(shares(), undefined, async (opened) => {
      assert.ok(cardOf(opened.host));
      await opened.ship();
      assert.equal(cardOf(opened.host), null);
    }));

  for (const busy of [false, true]) {
    test(`${place.name}: a share touches no button, list or field while the ${place.goal ? "goal" : "task"} is ${busy ? "running" : "waiting for the push"}`, async () => {
      const opened = await place.open([], undefined, busy);
      const { host, store } = opened;
      try {
        for (const details of host.find("details")) details.setAttribute("open", "");
        const before = controlsIn(host);
        const cuts = before.map(cutsOf);
        assert.ok(before.some((node) => node.localName === "button"));
        const focused = busy ? before.find((node) => node.localName === "input" || node.localName === "textarea") ?? before[0]! : pushButtons(host)[1]!;
        focused.focus();
        for (const share of [plainShare(), shareOf("t1")]) {
          store.shareRemoved(share);
          await page.settle();
        }
        const after = controlsIn(host);
        assert.equal(after.length, before.length);
        assert.ok(after.every((node, at) => node === before[at] && node.isConnected), "the same nodes stand");
        assert.deepEqual(before.map(cutsOf), cuts, "none was taken off the page");
        assert.ok(host.find("details").every((details) => details.open));
        assert.equal(page.fake.activeElement, focused);
      } finally {
        opened.stop();
      }
    });
  }

  if (place.name !== "task page") {
    test(`${place.name}: a pair that appears, is read, fails or goes leaves the push buttons where they were`, () =>
      during([], undefined, async ({ host, store }) => {
        const top = placedRow(host, 200);
        const held = async (change: () => unknown) => {
          const from = top();
          scrolls.length = 0;
          await change();
          await page.settle();
          assert.notEqual(top(), from);
          assert.deepEqual(scrolls, [top() - from]);
        };
        await held(() => store.shareRemoved(shareOf("t1")));
        await held(() => loadPictures(cardOf(host)!));
        await held(() => imagesOf(cardOf(host)!)[0]!.fire("error"));
        await held(() => remove(store, "s-t1"));
      }));

    test(`${place.name}: nothing scrolls when the push buttons were out of view`, () =>
      during([], undefined, async ({ host, store }) => {
        placedRow(host, 2000);
        store.shareRemoved(shareOf("t1"));
        await page.settle();
        assert.deepEqual(scrolls, []);
      }));
  } else {
    test(`${place.name}: the buttons are in the header, so a pair never scrolls the page`, () =>
      during([], undefined, async ({ host, store }) => {
        scrolls.length = 0;
        Object.assign((globalThis as unknown as { window: object }).window, { scrollBy: (_x: number, y: number) => void scrolls.push(y) });
        store.shareRemoved(shareOf("t1"));
        await page.settle();
        loadPictures(cardOf(host)!);
        assert.deepEqual(scrolls, []);
      }));
  }

  if (place.name !== "task page") {
    test(`${place.name}: the pictures of the pairs it opened with leave the page at its top`, () =>
      during(shares(), undefined, ({ host }) => {
        const top = placedRow(host, 200);
        const from = top();
        loadPictures(cardOf(host)!);
        imagesOf(cardOf(host)!)[0]!.fire("error");
        assert.notEqual(top(), from);
        assert.deepEqual(scrolls, []);
      }));

    test(`${place.name}: a page pulled past its top counts as at its top`, () =>
      during(shares(), undefined, ({ host }) => {
        const top = placedRow(host, 200);
        const from = top();
        scrollTo(-40);
        loadPictures(cardOf(host)!);
        assert.notEqual(top(), from);
        assert.deepEqual(scrolls, []);
      }));

    test(`${place.name}: once the reader has scrolled, those pictures hold the push buttons`, () =>
      during(shares(), undefined, ({ host }) => {
        const top = placedRow(host, 200);
        scrollTo(50);
        for (const change of [() => loadPictures(cardOf(host)!), () => imagesOf(cardOf(host)!)[0]!.fire("error")]) {
          const from = top();
          scrolls.length = 0;
          change();
          assert.ok(scrolls.length > 0);
          assert.equal(scrolls.reduce((sum, by) => sum + by, 0), top() - from);
        }
      }));

    test(`${place.name}: a first list of shares that arrives after the page is up counts as opening`, async () => {
      listed = false;
      const opened = await place.open([]);
      listed = true;
      const { host, store } = opened;
      try {
        const top = placedRow(host, 200);
        const from = top();
        page.answers["/api/v1/snapshot/shares"] = () => ({ status: 200, body: { as_of_seq: 9, shares: mine.map((id) => rawShare(id)) } });
        await store.refreshShares();
        await page.settle();
        loadPictures(cardOf(host)!);
        assert.notEqual(top(), from);
        assert.deepEqual(scrolls, []);
        const second = top();
        store.shareRemoved(shareOf("t1", { id: "s-late", created_at: "2026-12-09T00:00:00Z", files: pairFiles(1, 1, "Late screen") }));
        await page.settle();
        loadPictures(cardOf(host)!);
        assert.equal(scrolls.reduce((sum, by) => sum + by, 0), top() - second, "a pair shared after the list holds");
        assert.ok(scrolls.length > 0);
      } finally {
        opened.stop();
      }
    });
  }

  test(`${place.name}: the big picture opened from the card ${place.phone ? "has no Save" : "saves the file of its share"}`, () =>
    during(shares(), undefined, async ({ host }) => {
      cardOf(host)!.find("button").find((button) => button.textContent === "Open the after picture")!.click();
      const dialog = page.body.find("dialog")[0]!;
      const keep = dialog.find("button").find((button) => button.textContent === "Download") ?? null;
      assert.equal(keep === null, place.phone);
      page.calls = [];
      keep?.click();
      await page.settle();
      if (!place.phone) assert.ok(page.calls.some((call) => call.body.includes("s-t1") || call.path.includes("s-t1")), JSON.stringify(page.calls));
      dialog.remove();
    }));

  test(`${place.name}: a pair that is replaced or removed gives up its node`, () =>
    during([shareOf("t1")], undefined, async ({ host, store }) => {
      const [first] = rangesIn(cardOf(host)!);
      store.shareRemoved(shareOf("t1", { id: "s-newer", created_at: "2026-12-09T00:00:00Z", files: pairFiles(1, 1, "Newer screen") }));
      await page.settle();
      await remove(store, "s-newer");
      assert.deepEqual(slidersOnCard(host), ["Screen of t1"]);
      assert.notEqual(rangesIn(cardOf(host)!)[0], first);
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
      moreButton(host)!.focus();
      moreButton(host)!.click();
      assert.deepEqual(slidersOnCard(host), six.map((id) => `Screen of ${id}`));
      assert.equal(moreButton(host), null);
      assert.equal(page.fake.activeElement?.textContent, "Task t5", "focus goes to the first pair that opened");
      assert.equal(cardOf(host)!.find("a").at(-1)!.focusOptions.length, 0, "focus moves once");
      await repaint(opened);
      assert.equal(slidersOnCard(host).length, 6, "what was opened stays open");
      assert.equal(moreButton(host), null);
      assert.equal(rangesIn(cardOf(host)!)[0], first);
      assert.equal(cutsOf(first!), cuts);
      await remove(store, "s-t6");
      assert.equal(slidersOnCard(host).length, 5);
      assert.equal(moreButton(host), null);
    }));

  test(`${place.name}: when Show 1 more goes while it has focus, the last pair's title takes it`, () =>
    during(["t1", "t2", "t3", "t4", "t6"].map((id) => shareOf(id)), six, async ({ host, store }) => {
      moreButton(host)!.focus();
      await remove(store, "s-t6");
      assert.equal(page.fake.activeElement?.textContent, "Task t4");
    }));

  test(`${place.name}: Show 2 more and the pictures it opens scroll nothing back`, () =>
    during(six.map((id) => shareOf(id)), six, async ({ host }) => {
      placedRow(host, 100);
      moreButton(host)!.click();
      const opened = blockOf(host)!.find("li").slice(4);
      for (const item of opened) loadPictures(item);
      imagesOf(opened[1]!)[0]!.fire("error");
      assert.deepEqual(scrolls, []);
    }));

  test(`${place.name}: the count behind Show more is the tasks whose pair is not shown`, () =>
    during(["t1", "t2", "t3", "t4", "t6"].map((id) => shareOf(id)), six, async ({ host, store }) => {
      assert.equal(moreButton(host)?.textContent, "Show 1 more");
      await remove(store, "s-t6");
      assert.equal(moreButton(host), null);
    }));
}

test("phone task: the pair on the card is left out of Before and after, and comes back", async () => {
  const two = shareOf("t1", { files: [...pairFiles(1, 1, "First screen"), ...pairFiles(3, 2, "Second screen")].map((file) => ({ ...file, url: `/shared/s-t1/${file.n}/${file.name}` })) });
  const opened = await places[3]!.open([two]);
  const { host, store } = opened;
  const section = () => host.find("section").find((node) => node.getAttribute("aria-label") === "Before and after" && node.className !== "ba-card")!;
  const inSection = () => (section().hidden ? [] : rangesIn(section()).map((range) => range.getAttribute("aria-label")!.replace(", before and after", "")));
  try {
    assert.deepEqual(slidersOnCard(host), ["First screen"]);
    assert.deepEqual(inSection(), ["Second screen"]);
    const [second] = rangesIn(section());
    store.shareRemoved(shareOf("t1", { id: "s-newer", created_at: "2026-12-09T00:00:00Z", files: pairFiles(1, 1, "Newer screen") }));
    await page.settle();
    assert.deepEqual(slidersOnCard(host), ["Newer screen"]);
    assert.deepEqual(inSection(), ["First screen", "Second screen"]);
    assert.ok(rangesIn(section()).includes(second!), "a kept pair keeps its node");
    await remove(store, "s-t1");
    assert.equal(section().hidden, true);
    store.shareRemoved(two);
    await page.settle();
    await remove(store, "s-newer");
    await opened.ship();
    assert.equal(cardOf(host), null);
    assert.deepEqual(inSection(), ["First screen", "Second screen"]);
  } finally {
    opened.stop();
  }
});

test("a card whose pairs have no title gives the focus to the last slider when Show 1 more goes", async () => {
  page.reset({});
  const store = new Store();
  const ids = ["t1", "t2", "t3", "t4", "t5"];
  store.shares = ids.map((id) => shareOf(id));
  const block = createCardPairs(store, false);
  const host = new TestElement("section", page.fake);
  host.append(block.node as unknown as TestElement);
  block.show(ids.map((id) => ({ id })));
  moreButton(host)!.focus();
  await remove(store, "s-t5");
  assert.equal(page.fake.activeElement, rangesIn(host)[3]);
  block.stop();
  await remove(store, "s-t4");
  assert.equal(rangesIn(host).length, 4, "a stopped block no longer follows the store");
});

for (const place of places) {
  test(`${place.name}: leaving the page ends the card's subscription`, async () => {
    const opened = await place.open([shareOf("t1")]);
    opened.stop();
    const range = rangesIn(cardOf(opened.host)!)[0];
    await remove(opened.store, "s-t1");
    assert.equal(rangesIn(blockOf(opened.host)!)[0], range);
  });
}

for (const [state, extra] of [["running", { state: "active", persona_id: "dinesh", run_id: "r1", attention: "" }], ["done", { state: "done", attention: "" }]] as const) {
  test(`phone task ${state}: with no card the pictures of Before and after scroll nothing`, async () => {
    const opened = await places[3]!.open([shareOf("t1")], undefined, true);
    const { host, store } = opened;
    try {
      store.board = boardOf([blankTask("t1", { goal_id: "", branch: "scv/task-t1", ...extra })]);
      await opened.reload();
      assert.equal(cardOf(host), null);
      let at = 100;
      const row = blockOf(host)!.nextElementSibling;
      if (row !== null) row.getBoundingClientRect = () => ((at += 10), { x: 0, y: at, left: 0, top: at, right: 100, bottom: at + 40, width: 100, height: 40 });
      assert.ok(state === "done" || row !== null);
      scrolls.length = 0;
      Object.assign((globalThis as unknown as { window: object }).window, { scrollBy: (_x: number, y: number) => void scrolls.push(y) });
      const section = () => host.find("section").find((node) => node.getAttribute("aria-label") === "Before and after" && node.className !== "ba-card")!;
      for (const y of [0, 300]) {
        scrollTo(y);
        store.shareRemoved(shareOf("t1", { id: `s-${y}`, created_at: `2026-12-0${y === 0 ? 7 : 8}T00:00:00Z`, files: pairFiles(1, 1, `Screen at ${y}`).map((file) => ({ ...file, url: `/shared/s-${y}/${file.n}/${file.name}` })) }));
        await page.settle();
        loadPictures(section());
        imagesOf(section())[0]!.fire("error");
      }
      assert.deepEqual(scrolls, []);
    } finally {
      opened.stop();
    }
  });
}

test("notices that leave the shares alone measure nothing", async () => {
  page.reset({});
  const store = new Store();
  store.shares = [shareOf("t1")];
  const block = createCardPairs(store, false);
  const host = new TestElement("section", page.fake);
  const row = new TestElement("div", page.fake);
  host.append(block.node as unknown as TestElement, row);
  block.show([{ id: "t1" }]);
  let measured = 0;
  row.getBoundingClientRect = () => ((measured += 1), { x: 0, y: 0, left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 });
  for (let i = 0; i < 10; i++) store.setPersonas(team(`q${i}\tNew\tbuilder`));
  assert.equal(measured, 0);
  block.stop();
});

test("phone task: the pictures of a pair that arrives in Before and after hold the buttons at the top too", async () => {
  const opened = await places[3]!.open([]);
  const { host, store } = opened;
  try {
    const row = blockOf(host)!.nextElementSibling!;
    const section = () => host.find("section").find((node) => node.getAttribute("aria-label") === "Before and after" && node.className !== "ba-card")!;
    const top = () => 200 + 30 * (section()?.find("figure").filter((figure) => figure.getAttribute("data-shape") !== null).length ?? 0);
    row.getBoundingClientRect = () => ({ x: 0, y: top(), left: 0, top: top(), right: 100, bottom: top() + 40, width: 100, height: 40 });
    scrollTo(0);
    Object.assign((globalThis as unknown as { window: object }).window, { scrollBy: (_x: number, y: number) => void scrolls.push(y) });
    store.shareRemoved(shareOf("t1", { files: [...pairFiles(1, 1, "First screen"), ...pairFiles(3, 2, "Second screen")].map((file) => ({ ...file, url: `/shared/s-t1/${file.n}/${file.name}` })) }));
    await page.settle();
    scrolls.length = 0;
    loadPictures(section());
    assert.deepEqual(scrolls, [30]);
  } finally {
    opened.stop();
  }
});
