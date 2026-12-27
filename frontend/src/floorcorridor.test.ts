import assert from "node:assert/strict";
import { test } from "node:test";

import { presets } from "./colour.ts";
import { spotTarget } from "./flooridle.ts";
import { officeOf } from "./flooroffice.ts";
import { newPathFinder, pathFinder, type Path } from "./floorpath.ts";
import { WALKER, type Block, type Box, type Office, type Point } from "./floorwalk.ts";
import { tintArt, tintOf } from "./floortint.ts";
import { advance, isWalking, seatTarget, settle, type Figure, type Target, type WalkState } from "./floorwalker.ts";
import { showPack, type Rect, type Walkway } from "./pack.ts";
import { contrast } from "./testing/colours.ts";
const MIN_WIDTH = 1.6;
const FRAME = 1 / 30;
const FIXED_FRAMES = 20 * 30;

const roomRect = (id: string): Rect => showPack.rooms.find((room) => room.id === id)!.rect;
const PITCH_DECK = roomRect("pitch-deck");
const OWNER_OFFICE = roomRect("office");
const inRect = (rect: Rect, [x, y]: readonly [number, number]) => x > rect.x + 0.05 && x < rect.x + rect.w - 0.05 && y > rect.y + 0.05 && y < rect.y + rect.h - 0.05;
const inBlock = (block: Box, [x, y]: readonly [number, number]) => x > block.x0 + 0.05 && x < block.x1 - 0.05 && y > block.y0 + 0.05 && y < block.y1 - 0.05;

function sampled(path: Path): Point[] {
  const out: Point[] = [];
  for (let k = 1; k < path.length; k++) {
    const steps = Math.max(1, Math.ceil(Math.hypot(path[k][0] - path[k - 1][0], path[k][1] - path[k - 1][1]) / 0.1));
    for (let s = 0; s <= steps; s++) out.push([path[k - 1][0] + ((path[k][0] - path[k - 1][0]) * s) / steps, path[k - 1][1] + ((path[k][1] - path[k - 1][1]) * s) / steps]);
  }
  return out.length === 0 ? [...path.map((p): Point => [p[0], p[1]])] : out;
}

const lengthOf = (path: Path): number => path.reduce((sum, point, i) => (i === 0 ? 0 : sum + Math.hypot(point[0] - path[i - 1][0], point[1] - path[i - 1][1])), 0);

function clearWidth(office: Office, walk: Rect): number {
  const faces = [...office.walls, ...office.props];
  const vertical = walk.h > walk.w;
  const centre = vertical ? walk.x + walk.w / 2 : walk.y + walk.h / 2;
  const [from, to] = vertical ? [walk.y + 0.5, walk.y + walk.h] : [walk.x + 0.5, walk.x + walk.w - 0.5];
  let narrowest = Infinity;
  for (let along = from; along <= to; along += 0.1) {
    let near = -Infinity;
    let far = Infinity;
    for (const face of faces) {
      const [a0, a1, c0, c1] = vertical ? [face.y0, face.y1, face.x0, face.x1] : [face.x0, face.x1, face.y0, face.y1];
      if (along <= a0 || along >= a1) continue;
      if (c1 <= centre) near = Math.max(near, c1);
      else if (c0 >= centre) far = Math.min(far, c0);
      else return 0;
    }
    narrowest = Math.min(narrowest, far - near);
  }
  return narrowest;
}

function walkwayProblems(office: Office, walks: { id: string; rect: Rect }[]): string[] {
  const finder = newPathFinder(office);
  const problems: string[] = [];
  for (const { id, rect } of walks) {
    const width = clearWidth(office, rect);
    if (width < MIN_WIDTH) problems.push(`${id} is ${width.toFixed(2)} tiles clear at its narrowest, under ${MIN_WIDTH}`);
    const vertical = rect.h > rect.w;
    const along: [Point, Point] = vertical ? [[rect.x + rect.w / 2, rect.y + WALKER + 0.2], [rect.x + rect.w / 2, rect.y + rect.h + 1]] : [[rect.x + WALKER + 0.2, rect.y + rect.h / 2], [rect.x + rect.w - WALKER - 0.2, rect.y + rect.h / 2]];
    const path = finder.pathOf(along[0], along[1]);
    if (path === null) {
      problems.push(`${id} cannot be walked end to end`);
      continue;
    }
    const straight = Math.hypot(along[1][0] - along[0][0], along[1][1] - along[0][1]);
    if (lengthOf(path) > straight * 1.05) problems.push(`${id} is walked end to end in ${lengthOf(path).toFixed(1)} tiles for ${straight.toFixed(1)} straight`);
    const mine = walks.map((walk) => walk.rect);
    const strays = sampled(path).filter(([x, y]) => !mine.some((r) => x >= r.x - 0.01 && x <= r.x + r.w + 0.01 && y >= r.y - 0.01 && y <= r.y + r.h + 0.01));
    if (strays.length > 0) problems.push(`${id} is walked end to end by leaving it at ${strays[0].map((n) => n.toFixed(1)).join(",")}`);
  }
  return problems;
}

const appWalks = showPack.art.walks.map((walk) => ({ id: walk.id, rect: walk.rect }));
const blockAt = (name: string, x: number, y: number, half = 0.3): Block => ({ name, x0: x - half, y0: y - half, x1: x + half, y1: y + half });
const withProp = (office: Office, prop: Block): Office => ({ ...office, props: [...office.props, prop] });

const trip = (finder: ReturnType<typeof newPathFinder>, from: [number, number], to: Target): Path | null => finder.pathOf(finder.approachOf(from, 0)!, finder.approachOf(to.place, to.facing)!);

test("no walk from a bullpen desk to a leisure spot or a war room seat goes through the Pitch deck or the owner's office, and every one has a path", () => {
  const finder = pathFinder(officeOf(showPack));
  const targets: [string, Target][] = [
    ...showPack.leisure.map((spot): [string, Target] => [spot.id, spotTarget(spot)]),
    ...Object.entries(showPack.warRoomSeats).map(([name, seat]): [string, Target] => [`war room ${name}`, seatTarget(seat.at)]),
  ];
  assert.equal(targets.length, showPack.leisure.length + 3);
  let walks = 0;
  for (const desk of showPack.desks) {
    if (desk.room === "pitch-deck") continue;
    for (const [name, to] of targets) {
      const path = trip(finder, desk.at, to);
      assert.ok(path, `${desk.id} to ${name}: no path`);
      walks++;
      for (const point of sampled(path)) {
        assert.ok(!inRect(PITCH_DECK, point), `${desk.id} to ${name} walks through the Pitch deck at ${point.map((n) => n.toFixed(1)).join(",")}`);
        assert.ok(!inRect(OWNER_OFFICE, point), `${desk.id} to ${name} walks through the owner's office at ${point.map((n) => n.toFixed(1)).join(",")}`);
      }
    }
  }
  assert.ok(walks > 200, `${walks} walks`);
});

test("with the west walk and the aisle beside it closed the same walks do go through the offices, so the test above has teeth", () => {
  const closed = withProp(officeOf(showPack), { name: "shelf", x0: 9, y0: 7.9, x1: 12.4, y1: 8.7 });
  const finder = pathFinder(closed);
  const dinesh = showPack.desks.find((desk) => desk.id === "stealth-garage-1-1")!;
  const spot = showPack.leisure.find((candidate) => candidate.id === "lounge-womb")!;
  const path = trip(finder, dinesh.at, spotTarget(spot));
  assert.ok(path);
  assert.ok(sampled(path).some((point) => inRect(PITCH_DECK, point) || inRect(OWNER_OFFICE, point)));
});

test("the aisle between the last desk column and the booths is walked straight from the windows to the south walk", () => {
  const lastColumn = Math.max(...showPack.desks.filter((desk) => desk.room === "stealth-garage").map((desk) => desk.at[0])) + 2;
  const booths = roomRect("goethe").x;
  const x = (lastColumn + booths) / 2;
  const [from, to]: [Point, Point] = [[x, 1.2], [x, 18.4]];
  const path = pathFinder(officeOf(showPack)).pathOf(from, to);
  assert.ok(path);
  assert.ok(sampled(path).every((point) => point[0] > lastColumn && point[0] < booths), "the walk leaves the aisle");
  const furnished = newPathFinder(withProp(officeOf(showPack), blockAt("plant", 27.4, 11.9, 0.44))).pathOf(from, to);
  assert.ok(furnished === null || lengthOf(furnished) > lengthOf(path) * 2, "a plant in the aisle no longer closes it");
});

const figureOf = (state: WalkState): Figure => state.figures.get("p")!;

test("a war room party walks from a desk on the west side of the bullpen to the Fishbowl along the west walk or the aisle beside it and the south walk, never through an office", () => {
  const finder = pathFinder(officeOf(showPack));
  const west = showPack.art.walks[0].rect;
  const south = showPack.art.walks[1].rect;
  const firstColumn = Math.min(...showPack.desks.filter((desk) => desk.room === "stealth-garage").map((desk) => desk.at[0]));
  const dinesh = showPack.desks.find((desk) => desk.id === "stealth-garage-1-1")!;
  const richard = showPack.desks.find((desk) => desk.id === "stealth-garage-2-1")!;
  for (const [desk, seat] of [[dinesh, showPack.warRoomSeats.partyA], [richard, showPack.warRoomSeats.host], [dinesh, showPack.warRoomSeats.partyB]] as const) {
    let state = advance(settle(new Map([["p", seatTarget(desk.at)]])), 0, new Map([["p", seatTarget(seat.at)]]), finder);
    const seen: Point[] = [];
    for (let frame = 0; frame < FIXED_FRAMES && isWalking(state); frame++) {
      state = advance(state, FRAME, new Map([["p", seatTarget(seat.at)]]), finder);
      seen.push([figureOf(state).pos[0], figureOf(state).pos[1]]);
    }
    assert.equal(isWalking(state), false, `${desk.id} to ${seat.at}`);
    assert.ok(seen.every((point) => !inRect(PITCH_DECK, point) && !inRect(OWNER_OFFICE, point)), `${desk.id}: the party walked through an office`);
    const inWest = (point: Point) => point[0] >= west.x && point[0] <= firstColumn && point[1] >= west.y && point[1] <= west.y + west.h;
    const inSouth = (point: Point) => point[0] >= south.x && point[0] <= south.x + south.w && point[1] >= south.y && point[1] <= south.y + south.h;
    assert.ok(seen.some(inWest), `${desk.id}: the walk never used the west walk or its aisle`);
    assert.ok(seen.some(inSouth), `${desk.id}: the walk never used the south walk`);
  }
});

test("a walkway reads as a lane in both themes and every colour preset: its floor is told apart from the ground and the bullpen floor, and its kerb on the desk side is told apart from its floor", () => {
  for (const preset of presets) {
    const art = tintArt(showPack.art, tintOf(preset.primary, preset.accent));
    const bullpenFloor = art.floors.find((floor) => floor.room === "stealth-garage")!;
    for (const theme of ["night", "day"] as const) {
      const ground = art.ground[theme];
      for (const walk of art.walks) {
        const lane = walk[theme][0];
        const name = `${preset.name} ${walk.id} ${theme}`;
        for (const other of [ground[0], bullpenFloor[theme][0]]) assert.ok(contrast(lane, other) >= 1.3, `${name}: ${lane} against ${other} is ${contrast(lane, other).toFixed(2)}`);
        assert.ok(contrast(walk.kerb[theme], walk[theme][0]) >= 1.8, `${name}: the kerb is ${contrast(walk.kerb[theme], walk[theme][0]).toFixed(2)} against the lane`);
      }
    }
  }
  const [west, south] = showPack.art.walks;
  assert.equal(west.edge, "E");
  assert.equal(south.edge, "N");
});
