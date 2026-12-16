import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { ACTS, lengthOf, REST_MAX, REST_MIN } from "../floorowner.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { testStage } from "../testing/stageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const page = installPage();
const { fake } = page;
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8")).filter((person) => ["erlich", "dinesh"].includes(person.id));
const fixed = (value: number) => () => value;
const PHONE = 0.5;
const SPIN = 0.95;
const restOf = (draw: number) => REST_MIN + draw * (REST_MAX - REST_MIN);

type Options = { fidget?: (() => number) | null; reduced?: boolean; motion?: "system" | "reduced" };

function open(options: Options = {}) {
  fake.activeElement = null;
  page.reset({});
  const t = testStage(fake, { reduced: options.reduced ?? false, narrow: false, visible: true, width: 1000, height: 760, time: 0, fidget: options.fidget === undefined ? fixed(PHONE) : options.fidget }, { floorView: "automatic", motion: options.motion ?? "system" });
  const store = new Store();
  store.setPersonas(roster);
  store.load({ ...deskOf([]), as_of_seq: 1 }, null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return {
    t,
    host,
    elapse(seconds: number, slice = 100) {
      for (let spent = 0; spent < seconds * 1000 - 1e-6; spent += slice) {
        t.state.time = (t.state.time ?? 0) + slice;
        t.advance(slice);
        t.flush();
      }
    },
  };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className.split(" ").includes(className));
const buttonOf = (host: TestElement, id: string) => host.find("button").find((node) => node.id === id)!;
const popupOf = (host: TestElement) => host.find("*").find((node) => node.getAttribute("data-popup") === "you")!;
const nowLine = (host: TestElement) => byClass(host, "p", "floor-you-now")[0];
const said = (host: TestElement) => (nowLine(host).hidden ? null : nowLine(host).textContent);
const motionButton = (host: TestElement) => host.find("button").find((button) => button.className.split(" ").includes("floor-motion"))!;
const openYou = (h: Harness) => buttonOf(h.host, "tag-you").fire("click", { clientX: 0, clientY: 0 });
const scheduled = (h: Harness): boolean => {
  h.t.flush();
  return h.t.frames.length > 0 || h.t.timers.length > 0;
};
const words = (h: Harness) => ({
  tags: h.host.find("button").map((node) => [node.id, node.textContent, node.getAttribute("aria-label"), node.getAttribute("aria-describedby")]),
  list: h.host.find("tr").map((row) => row.textContent),
  groups: byClass(h.host, "div", "floor-group").map((group) => group.getAttribute("aria-label")),
});
const canvasCalls = (h: Harness) => h.t.made.reduce((sum, canvas) => sum + canvas.calls.length, 0);

test("after a rest of 25 to 75 seconds the owner plays an act, the You popup says what they are doing in a quiet line, and the line goes when the act ends", () => {
  const h = open();
  openYou(h);
  const line = nowLine(h.host);
  assert.equal(popupOf(h.host).hidden, false);
  assert.equal(said(h.host), null, "a resting owner says nothing");
  assert.equal(line.getAttribute("aria-live"), null);
  assert.equal(line.getAttribute("role"), null);
  h.elapse(restOf(PHONE) - 0.5);
  assert.equal(said(h.host), null);
  const spoken = h.t.spoken.length;
  h.elapse(1);
  assert.equal(said(h.host), "You are checking your phone.");
  assert.equal(h.t.spoken.length, spoken, "nothing is announced");
  h.elapse(lengthOf("phone"));
  assert.equal(said(h.host), null, "the line goes when the act ends");
});

test("the figure is never a status: tags, their names, the List and the counts read the same before, during and after an act", () => {
  const h = open();
  const before = words(h);
  h.elapse(restOf(PHONE) + 1);
  openYou(h);
  assert.equal(said(h.host), "You are checking your phone.");
  buttonOf(h.host, "tag-you").fire("click", { clientX: 0, clientY: 0 });
  assert.deepEqual(words(h), before);
  h.elapse(lengthOf("phone"));
  assert.deepEqual(words(h), before);
});

test("a pose that holds paints nothing, a change of pose paints once, and opening the popup mid-act shows the act at once", () => {
  const h = open();
  h.elapse(restOf(PHONE) + 0.7);
  for (const canvas of h.t.made) canvas.calls.length = 0;
  h.elapse(0.1);
  assert.equal(canvasCalls(h), 0, "phone1 holds until 0.9 seconds");
  h.elapse(0.2);
  assert.ok(canvasCalls(h) > 0, "phone0 again at 0.9 seconds is painted");
  openYou(h);
  assert.equal(said(h.host), "You are checking your phone.");
});

test("a spin runs a frame chain only while the chair turns, and a click on the turning figure still opens You", () => {
  const h = open({ fidget: fixed(SPIN) });
  h.elapse(restOf(SPIN) + 0.2);
  assert.equal(h.t.frames.length > 0, true, "the turn asks for the next frame");
  openYou(h);
  assert.equal(popupOf(h.host).hidden, false);
  assert.equal(said(h.host), ACTS.spin.words);
  h.elapse(lengthOf("spin"));
  assert.equal(said(h.host), null);
  h.t.flush();
  assert.equal(h.t.frames.length, 0, "no frame is asked for once the chair stops");
});

test("with Motion off, reduced motion or no generator the owner stays still and nothing is scheduled for them", () => {
  for (const options of [{ motion: "reduced" as const }, { reduced: true }, { fidget: null }]) {
    const h = open(options);
    openYou(h);
    assert.equal(scheduled(h), false, JSON.stringify(options));
    h.elapse(REST_MAX * 4);
    assert.equal(said(h.host), null, JSON.stringify(options));
    assert.equal(scheduled(h), false, JSON.stringify(options));
  }
});

test("turning Motion off mid-act stills the owner at once and drops the timer, and on again starts a fresh rest", () => {
  const h = open();
  openYou(h);
  h.elapse(restOf(PHONE) + 1);
  assert.equal(said(h.host), "You are checking your phone.");
  motionButton(h.host).fire("click");
  assert.equal(said(h.host), null);
  assert.equal(scheduled(h), false);
  motionButton(h.host).fire("click");
  h.elapse(restOf(PHONE) - 0.5);
  assert.equal(said(h.host), null, "the rest starts over");
  h.elapse(1);
  assert.equal(said(h.host), "You are checking your phone.", "it starts as from a fresh page");
});

test("a hidden page schedules nothing for the owner and comes back resting", () => {
  const h = open();
  openYou(h);
  h.elapse(restOf(PHONE) + 1);
  assert.equal(said(h.host), "You are checking your phone.");
  h.t.state.visible = false;
  h.t.changed();
  assert.equal(said(h.host), null);
  assert.equal(scheduled(h), false);
  h.t.state.time! += 10 * 60 * 1000;
  h.t.state.visible = true;
  h.t.changed();
  h.t.flush();
  assert.equal(said(h.host), null, "no act is replayed on the way back");
  h.elapse(restOf(PHONE) - 0.5);
  assert.equal(said(h.host), null);
});
