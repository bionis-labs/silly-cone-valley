import type { Persona, Usage } from "../api.ts";
import { createShot, type Station } from "../floorcloseup.ts";
import { createDrawer } from "../floordraw.ts";
import { stackOf } from "../floorusage.ts";
import { floorOf, type Desk, type FloorView } from "../floormodel.ts";
import { fitCamera, layoutOf, planOf, sceneOf } from "../floorscene.ts";
import type { Tint } from "../floortint.ts";
import { wallOf } from "../floorwall.ts";
import { showPack, type Theme } from "../pack.ts";
import { inputOf, task } from "./floorkit.ts";
import { asContext, recordingCanvas, recordingFactory, type Call, type Recorded } from "./recording.ts";

const owner = { activeElement: null };
const plan = planOf(showPack);
const now = Date.parse("2026-11-27T12:00:00Z");

const states: Desk["state"][] = [
  { kind: "working", doing: { kind: "unknown" } },
  { kind: "needs_you" },
  { kind: "coned_off", task: { id: "t", title: "Stopped" }, reason: "safety stop" },
  { kind: "done", task: { id: "t", title: "Shipped" }, cause: "verified" },
  { kind: "idle" },
  { kind: "in_review", task: { id: "t", title: "Reviewed" }, reviewer: "Gilfoyle", more: 0 },
  { kind: "away", back: null },
];

const usage: Usage = {
  as_of_seq: 1,
  lane: { paused: false, reason: "", resumes_at: null, detail: "" },
  chip: false,
  limits: 0,
  windows: [
    { kind: "five_hour", status: "allowed", utilization: 0.86, resets_at: "2026-11-27T15:00:00Z", seen_at: "2026-11-27T11:59:00Z" },
    { kind: "seven_day", status: "allowed", utilization: 0.3, resets_at: "2026-12-01T00:00:00Z", seen_at: "2026-11-27T11:59:00Z" },
  ],
  personas: [],
  rooms: { opened: 0, decided: 0, to_you: 0, closed: 0, runs: 0, turns: 0, input_tokens: 0, output_tokens: 0, cache_read_tokens: 0, cache_write_tokens: 0 },
};

export function busyView(roster: Persona[]): FloorView {
  const view = floorOf(inputOf({ roster, now }));
  const tasks = (["draft", "ready", "deferred", "verifying", "changes_requested", "verified", "done", "ready", "deferred"] as const).map((state, i) => task(`w${i}`, { state }));
  return {
    ...view,
    waiting: 2,
    wall: wallOf(tasks),
    usage: stackOf(usage, now),
    desks: view.desks.map((desk, i): Desk => ({ ...desk, state: states[i % states.length], title: i % 3 === 0 ? `Chief ${desk.name}` : "", props: i % 2 === 0 ? ["plant", "mug", "lamp"] : [] })),
  };
}

export const plainCall = (call: Call): string =>
  JSON.stringify([call.name, call.args.map((arg) => (typeof arg === "object" && arg !== null ? "object" : arg)), call.transform, call.alpha, call.fill === undefined || typeof call.fill === "string" ? call.fill : "gradient", call.stroke === undefined || typeof call.stroke === "string" ? call.stroke : "gradient", call.smooth]);

const streamOf = (canvases: Recorded[]): string[] => canvases.flatMap((canvas, i) => [`canvas ${i} ${canvas.width}x${canvas.height}`, ...canvas.calls.map(plainCall)]);

const cameras: { turn: number; k: number }[] = [
  { turn: 0, k: 1 },
  { turn: 1, k: 1 },
  { turn: 2, k: 1.6 },
  { turn: 3, k: 1 },
  { turn: 0, k: 3.2 },
];

export function officeStream(roster: Persona[], theme: Theme, tint?: Tint): string[] {
  const view = busyView(roster);
  const scene = sceneOf(showPack, view);
  const { make, made } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const lines: string[] = [];
  for (const { turn, k } of cameras) {
    const main = recordingCanvas(owner);
    const layout = layoutOf(plan, 1000, 760, { ...fitCamera(plan, turn), k });
    drawer.draw(asContext(main), { pack: showPack, scene, layout, theme, dpr: 1, tick: 0, motion: false, wall: view.wall, usage: view.usage, waiting: view.waiting, tint });
    lines.push(`camera ${turn} ${k}`, ...streamOf([main]));
  }
  return [...lines, "assets", ...streamOf(made)];
}

export function figureStream(roster: Persona[], theme: Theme, tint?: Tint): string[] {
  const view = busyView(roster);
  const { make, made } = recordingFactory(owner);
  const drawer = createDrawer(make);
  const main = recordingCanvas(owner);
  drawer.draw(asContext(main), { pack: showPack, scene: sceneOf(showPack, view), layout: layoutOf(plan, 1000, 760, fitCamera(plan, 0)), theme, dpr: 1, tick: 0, motion: false, tint });
  const before = made.length;
  const atlases = view.desks.map((desk) => drawer.atlasOf(drawer.figure(desk.personaId, desk.look, showPack.art.states[desk.state.kind].pose)).canvas as unknown as Recorded);
  if (made.length !== before) throw new Error("a figure atlas was baked after the draw");
  return streamOf(atlases);
}

const stations: Station[] = [
  { personaId: "dinesh", look: showPack.looks.dinesh, title: "Chief of Vibes", props: ["plant", "mug", "books"], state: "working", room: "stealth-garage", away: false },
  { personaId: "erlich", look: showPack.looks.erlich, title: "", props: [], state: "needs_you", room: "pitch-deck", away: false },
  { personaId: "gilfoyle", look: showPack.looks.gilfoyle, title: "", props: ["frame"], state: "coned_off", room: "goethe", away: false },
  { personaId: "laurie", look: showPack.looks.laurie, title: "Researcher", props: [], state: "idle", room: "bansuri", away: false },
  { personaId: "laflamme", look: showPack.looks.laflamme, title: "", props: [], state: "done", room: "fife", away: false },
];

export function closeupStream(theme: Theme, tint?: Tint): string[] {
  const { make, made } = recordingFactory(owner);
  const shot = createShot(make);
  const lines: string[] = [];
  for (const station of stations) {
    const main = recordingCanvas(owner);
    shot.draw(asContext(main), { pack: showPack, station, theme, width: 304, height: 253, dpr: 1, tint });
    lines.push(`station ${station.personaId}`, ...streamOf([main]));
  }
  return [...lines, "assets", ...streamOf(made)];
}
