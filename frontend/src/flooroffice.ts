import type { FloorView } from "./floormodel.ts";
import { emptyStack } from "./floorusage.ts";
import { emptyWall } from "./floorwall.ts";
import { footOf, planOf, rectOf, sceneOf, wallFoot, type Scene, type Wall } from "./floorscene.ts";
import type { Block, Box, Door, Office, Point } from "./floorwalk.ts";
import { deskSpots, spareDesksOf, type Pack } from "./pack.ts";

export const HUNG = 8;
export const USES = new Set(["fridge", "serve", "pong", "pod", "sofaD", "arcade", "beanSmall", "beanV", "table", "womb", "diamond", "ottoman", "desk"]);

export const boxOf = (block: Box): Box => ({ x0: block.x0, y0: block.y0, x1: block.x1, y1: block.y1 });

export const union = (boxes: Box[]): Box => ({ x0: Math.min(...boxes.map((b) => b.x0)), y0: Math.min(...boxes.map((b) => b.y0)), x1: Math.max(...boxes.map((b) => b.x1)), y1: Math.max(...boxes.map((b) => b.y1)) });

export function wallBox(wall: Wall): Box {
  return boxOf(wallFoot(wall));
}

const WINDOW_DEPTH = 0.38;

export const windowBand = (width: number): Block => ({ name: "window wall", x0: 0, y0: -WINDOW_DEPTH, x1: width, y1: 0 });

const INWARD: Record<string, Point> = { N: [0, 1], S: [0, -1], W: [1, 0], E: [-1, 0] };

export function doorsOfPack(pack: Pack): { doors: Door[]; entrance: Door } {
  const plan = planOf(pack);
  const doors: Door[] = [];
  const entrances: Door[] = [];
  for (const spec of pack.art.walls) {
    const box = spec.room === "plan" ? { x: 0, y: 0, w: plan.w, h: plan.h } : rectOf(pack, spec.room);
    const label = spec.room === "plan" ? "entrance" : (pack.rooms.find((room) => room.id === spec.room)?.label ?? spec.room);
    for (const [from, to] of spec.gaps) {
      const [a, b]: [Point, Point] =
        spec.side === "N" ? [[box.x + from, box.y], [box.x + to, box.y]]
        : spec.side === "S" ? [[box.x + from, box.y + box.h], [box.x + to, box.y + box.h]]
        : spec.side === "W" ? [[box.x, box.y + from], [box.x, box.y + to]]
        : [[box.x + box.w, box.y + from], [box.x + box.w, box.y + to]];
      (spec.room === "plan" ? entrances : doors).push({ space: label, a, b, inward: INWARD[spec.side] });
    }
  }
  if (entrances.length !== 1) throw new Error(`a plan has one entrance, this one has ${entrances.length}`);
  return { doors, entrance: entrances[0] };
}

const standingDesks = (pack: Pack): FloorView => ({ desks: [], free: deskSpots(pack), you: [], waiting: 0, wall: emptyWall, usage: emptyStack, effects: [], hands: [], reviewables: [] });

export function officeOf(pack: Pack, view: FloorView = standingDesks(pack), scene: Scene = sceneOf(pack, view)): Office {
  const plan = planOf(pack);
  const walls = scene.walls.map(wallBox);
  const props: Block[] = [windowBand(plan.w)];
  const stops: Block[] = [];
  const seated = new Map(scene.seats.map(({ desk, at }) => [`${at[0]},${at[1]}`, desk.name]));
  for (const object of scene.objects) {
    if (object.kind === "wall" || object.kind === "monitor" || object.kind === "cone" || object.kind === "figure" || object.kind === "fixture" || object.kind === "prop" || object.kind === "siren" || object.kind === "pet" || object.low >= HUNG) continue;
    const name = object.kind === "model" ? object.model : object.kind;
    props.push({ name, ...boxOf(object.foot) });
    if ((object.kind === "model" && USES.has(object.model)) || object.kind === "table") stops.push({ name: `${name} at ${object.x.toFixed(1)},${object.y.toFixed(1)}`, ...boxOf(object.foot) });
  }
  const seats = deskSpots(pack).map((at): [string, [number, number]] => {
    const spare = spareDesksOf(pack).findIndex((desk) => desk.at[0] === at[0] && desk.at[1] === at[1]);
    return [spare >= 0 ? `spare desk ${spare + 1}` : `${seated.get(`${at[0]},${at[1]}`) ?? "free"}'s desk`, at];
  });
  for (const [name, [x, y]] of seats) stops.push({ name: `${name} at ${x},${y}`, ...union([footOf(x + 1, y + 0.5, 16, 8), footOf(x + 1, y - 0.55, 6, 6), footOf(x + 1, y - 0.5, 8, 7)]) });
  const { partyA, partyB, host } = pack.warRoomSeats;
  for (const [name, [x, y]] of [["party A", partyA.at], ["host", host.at], ["party B", partyB.at]] as const) stops.push({ name: `war room seat ${name} at ${x},${y}`, ...union([footOf(x + 1, y - 0.55, 6, 6), footOf(x + 1, y - 0.5, 8, 7)]) });
  const { doors, entrance } = doorsOfPack(pack);
  const rooms = pack.rooms.map((room): Block => ({ name: room.label, x0: room.rect.x, y0: room.rect.y, x1: room.rect.x + room.rect.w, y1: room.rect.y + room.rect.h }));
  return { name: `${pack.name} M`, w: plan.w, h: plan.h, walls, props, rooms, doors, entrance, stops, windowWall: { x0: 0, y0: 0, x1: plan.w, y1: 0 } };
}
