import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "../store.ts";
import { boardOf, deskOf, goal } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoals } from "./goals.ts";

const page = installPage();

test("a goal that moves to Ready to push or Pushed, even into another section, gets its stamp once and keeps its words", () => {
  page.reset({});
  const clock = { now: 0 };
  const real = performance.now.bind(performance);
  performance.now = () => clock.now;
  try {
    const goals = (a: string, b: string) => [goal("g1", { brief: "Add the limiter", state: a }), goal("g2", { brief: "Tidy the config", state: b })];
    const store = new Store();
    store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: goals("running", "ready_to_ship") });
    const host = new TestElement("section", page.fake);
    const stop = mountGoals(host as unknown as HTMLElement, store);
    const stamps = () => host.find("span").filter((node) => node.getAttribute("class") === "stamp").map((node) => node.textContent);
    assert.deepEqual(stamps(), []);
    clock.now = 3000;
    store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: goals("ready_to_ship", "shipped") });
    assert.deepEqual(stamps().sort(), ["SHIPPED", "VERIFIED"]);
    assert.ok(host.textContent.includes("Ready to push") && host.textContent.includes("Pushed"));
    clock.now = 6000;
    store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: goals("ready_to_ship", "shipped").map((g) => ({ ...g, brief: g.brief + "!" })) });
    assert.deepEqual(stamps(), []);
    stop();
  } finally {
    performance.now = real;
  }
});
