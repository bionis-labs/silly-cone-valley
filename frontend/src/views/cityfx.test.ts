import assert from "node:assert/strict";
import { test } from "node:test";

import { fitCamera, layoutOf, project } from "../citycamera.ts";
import { layoutCity, pathOf, type Building } from "../citymodel.ts";
import type { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { cityEffects } from "./cityfx.ts";

installPage();

const city = layoutCity({ project: "p", name: "t", days: 90, scanned_at: "", roots: [{ id: "repo", kind: "folder", path: "repo", branch: "", truncated: false, files: Array.from({ length: 90 }, (_, i) => [`d${i % 3}/f${i}.go`, 900 + ((i * 977) % 30000), i % 40]) }] });
const layout = layoutOf(city, 1100, 800, fitCamera(city));
const context = new Proxy({} as CanvasRenderingContext2D, { get: () => () => {}, set: () => true });

const fromMiddle = ({ footprint }: Building): number => {
  const [x, y] = project(layout, footprint.x + footprint.w / 2, footprint.y + footprint.d / 2, 0);
  return Math.hypot(x - layout.w / 2, y - layout.h / 2);
};

test("when not every building can have its dust, those nearest the middle of the view do", () => {
  const effects = cityEffects({ store: { effectMarks: [] } as unknown as Store, projectId: "p", playable: () => true, wake: () => {} });
  const dusted: number[] = [];
  effects.topOut(city.buildings.slice(0, 30).map(pathOf));
  effects.tick();
  effects.dust(context, city, city, layout, false, (building) => (dusted.push(building.id), 0));
  const far = city.buildings.slice(0, 30).map(fromMiddle).sort((a, b) => a - b);
  assert.equal(dusted.length, 20);
  assert.deepEqual(dusted.map((id) => fromMiddle(city.buildings[id])), far.slice(0, 20));
  effects.close();
});
