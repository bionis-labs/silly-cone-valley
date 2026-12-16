import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Persona } from "../api.ts";
import { hangOf, SWING_LIMIT, WIGGLE_ANGLE } from "../floorhand.ts";
import { fitCamera, FIGURE_HEIGHT, layoutOf, planOf, project } from "../floorscene.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const realWindow = (globalThis as { window?: unknown }).window;

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined };
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
});

const pair: Persona[] = ["erlich", "dinesh"].map((id) => roster.find((candidate) => candidate.id === id)!);
const plan = planOf(showPack);
const layout = layoutOf(plan, 1000, 760, fitCamera(plan));

function open() {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: false, narrow: false, visible: true, width: 1000, height: 760, time: 1000, wander: () => 0 }, { floorView: "automatic", motion: "system" });
  const store = new Store();
  store.setCapabilities(["persona.set_desk", "persona.swap_desks", "persona.hire"]);
  store.setPersonas(pair);
  store.load({ ...deskOf([]), as_of_seq: 1 }, null, { board: boardOf([]), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms: [] } });
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return {
    host,
    elapse(seconds: number) {
      for (let spent = 0; spent < seconds * 1000 - 1e-6; spent += 100) {
        t.state.time = (t.state.time ?? 0) + 100;
        t.advance(100);
        t.flush();
      }
    },
  };
}

const find = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className.split(" ").includes(className));
const stageOf = (host: TestElement) => find(host, "div", "floor-stage")[0];
const canvasOf = (host: TestElement) => stageOf(host).find("canvas")[0];
const walkLine = (host: TestElement) => {
  const node = host.find("section").find((candidate) => candidate.className.split(" ").includes("floor-details"))!.find("p").find((candidate) => candidate.className.includes("floor-details-walk"));
  return node === undefined || node.hidden ? null : node.textContent;
};

type Drawn = { name: string; transform: number[] };
const angleOf = (call: Drawn) => Math.atan2(call.transform[1], call.transform[0]);
const at = (call: Drawn, x: number, y: number) => call.name === "drawImage" && call.transform.length === 6 && Math.abs(call.transform[4] - x) < 40 && Math.abs(call.transform[5] - y) < 120;

test("a person lifted off a break hangs from the hand turned only by the swing and wiggle, whatever the hidden walk home under them is doing", () => {
  const h = open();
  const tag = stageOf(h.host).find("button").find((node) => node.id === "tag-dinesh")!;
  tag.focus();
  tag.fire("click");
  for (let spent = 0; spent < 60 && !/^Taking a break/.test(walkLine(h.host) ?? ""); spent += 0.1) h.elapse(0.1);
  assert.match(walkLine(h.host) ?? "", /^Taking a break/);
  h.elapse(0.2);
  const main = canvasOf(h.host) as unknown as { calls: Drawn[] };
  const hand = stageOf(h.host).find("canvas").find((node) => node.className === "floor-hand") as unknown as { calls: Drawn[] };
  const [x, y] = project(layout, ...showPack.leisure.find((spot) => spot.id === "soft-serve-machine")!.at, FIGURE_HEIGHT / 2);
  const pointer = { pointerId: 1, pointerType: "mouse", button: 0, buttons: 1 };
  stageOf(h.host).fire("pointerdown", { target: canvasOf(h.host), clientX: x, clientY: y, ...pointer });
  stageOf(h.host).fire("pointermove", { clientX: x + 12, clientY: y + 6, ...pointer });
  stageOf(h.host).fire("pointermove", { clientX: x + 212, clientY: y + 106, ...pointer });
  assert.equal(stageOf(h.host).getAttribute("data-carrying"), "true");
  const feet = hangOf(layout, { x: x + 212, y: y + 106 });
  let drawn = 0;
  for (let k = 0; k < 20; k++) {
    main.calls.length = 0;
    hand.calls.length = 0;
    h.elapse(0.1);
    assert.equal(main.calls.filter((call) => at(call, feet.x, feet.y) || at(call, x + 212, y + 106)).length, 0, `step ${k}: the floor draws nobody where they hang`);
    const paints = hand.calls.map((call) => call.name).lastIndexOf("clearRect");
    const layers = hand.calls.slice(paints).filter((call) => at(call, feet.x, feet.y) && !("sprite" in (call as unknown as { args: object[] }).args[0]));
    drawn += layers.length;
    const angles = layers.map(angleOf);
    assert.ok(angles.every((angle) => Math.abs(angle - angles[0]) < 1e-9), `step ${k}: every layer turns as one body`);
    assert.ok(Math.abs(angles[0]) <= SWING_LIMIT + WIGGLE_ANGLE + 1e-9, `step ${k}: turned ${angles[0]} rad, more than the swing and wiggle allow`);
  }
  assert.ok(drawn > 100, `${drawn} slices drawn in the hand`);
});
