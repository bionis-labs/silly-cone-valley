import type { StateKind } from "./floormodel.ts";
import type { Look, Pose } from "./voxel.js";

export type RoomId = "office" | "pitch-deck" | "stealth-garage" | "goethe" | "bansuri" | "fife" | "conjoined-triangles" | "fishbowl" | "nap-pod" | "soft-serve";
export type RoomKind = "office" | "booth" | "bullpen" | "band" | "lounge";
export type Rect = { x: number; y: number; w: number; h: number };
export type Room = { id: RoomId; label: string; kind: RoomKind; rect: Rect };
export type Seat = { room: RoomId; at: [number, number] };
export type PackDesk = { id: string; room: RoomId; at: [number, number]; own?: string };
export type Theme = "night" | "day";
export type Tone = Record<Theme, string>;
export type Pair = [string, string];
export type Span = [number, number];
export type FloorPattern = "carpet" | "rug" | "poly" | "foil" | "grid" | "felt" | "wood" | "deck";
export type WallKind = "glass" | "gV" | "gB" | "gG" | "brick" | "navy" | "low";
export type Side = "N" | "S" | "W" | "E";
export type WallSpec = { room: RoomId | "plan"; side: Side; gaps: Span[]; kind: WallKind; height: number; outer?: Side };
export type RoomFloor = { room: RoomId; pattern: FloorPattern; night: Pair; day: Pair };
export type Walkway = { id: string; rect: Rect; pattern: FloorPattern; night: Pair; day: Pair; edge: Side; kerb: Tone };
export type Palette = {
  wall: string;
  wallHi: string;
  wallLo: string;
  cap: string;
  glass: string;
  frame: string;
  desk: string;
  deskHi: string;
  deskLo: string;
  chair: string;
  slab0: string;
  slab1: string;
  foil: string;
  foilHi: string;
};
export type PropModel = "plant" | "lamp" | "fridge" | "serve" | "neon" | "stoolW" | "bench" | "pend" | "chair" | "chairS" | "chairW" | "chairE" | "pong" | "pod" | "stool" | "sofaD" | "arcade" | "beanSmall" | "beanV" | "desk" | "womb" | "diamond" | "ottoman" | "globe" | "sidelamp";
export type PropSpec = { model: PropModel; at: [number, number]; zb?: number } | { model: "table"; at: [number, number]; size: [number, number]; fit: number };
export type Rug = { rect: Rect; night: Pair; day: Pair };
export type FixtureId = "cone" | "console" | "lamp" | "stack";
export type Fixture = { id: FixtureId; room: RoomId; at: [number, number]; zb: number; key?: [number, number] };
export type Monitor = "working" | "needs" | "frozen" | "idle" | "done";
export type StateArt = { pose: Pose; tone: Monitor };
export type Art = {
  palette: Record<Theme, Palette>;
  ground: Record<Theme, Pair>;
  floors: RoomFloor[];
  walks: Walkway[];
  tints: Record<"gV" | "gB" | "gG", string>;
  shades: Record<"brick" | "navy", Record<Theme, Pair>>;
  walls: WallSpec[];
  tones: Record<Monitor, Tone>;
  sparkle: Tone;
  states: Record<StateKind, StateArt>;
  props: PropSpec[];
  tables: Tone[];
  rug: Rug;
  fixtures: Fixture[];
  wash: { rooms: RoomId[]; tables: number[] };
};

export type WarRoomSeats = { partyA: Seat; partyB: Seat; host: Seat };
export type Activity = "sit" | "stand" | "play" | "nap" | "ball";
export type LeisureSpot = { id: string; room: RoomId; at: [number, number]; facing: 0 | 1 | 2 | 3; activity: Activity; where: string; mate?: string; circle?: string };

export type Pack = {
  id: string;
  name: string;
  warRoom: string;
  rooms: Room[];
  hostDesk: string;
  desks: PackDesk[];
  warRoomSeats: WarRoomSeats;
  leisure: LeisureSpot[];
  you: [number, number];
  glyphs: Record<StateKind, string>;
  looks: Record<string, Look>;
  youLook: Look;
  fallbackLook: Look;
  art: Art;
};

export const showPack: Pack = {
  id: "show",
  name: "Show pack",
  warRoom: "Bikeshed",
  rooms: [
    { id: "office", label: "Your office", kind: "office", rect: { x: 0, y: 0, w: 9, h: 7.6 } },
    { id: "pitch-deck", label: "Pitch deck", kind: "office", rect: { x: 0, y: 9.6, w: 9, h: 7.6 } },
    { id: "stealth-garage", label: "Stealth garage", kind: "bullpen", rect: { x: 9.6, y: 0, w: 18.3, h: 17.4 } },
    { id: "goethe", label: "Goethe", kind: "booth", rect: { x: 28.3, y: 0.4, w: 5.8, h: 3.8 } },
    { id: "bansuri", label: "Bansuri", kind: "booth", rect: { x: 28.3, y: 6.8, w: 5.8, h: 3.8 } },
    { id: "fife", label: "Fife", kind: "booth", rect: { x: 28.3, y: 13.2, w: 5.8, h: 3.8 } },
    { id: "conjoined-triangles", label: "Conjoined triangles", kind: "lounge", rect: { x: 0, y: 19.4, w: 9.2, h: 8 } },
    { id: "fishbowl", label: "Fishbowl", kind: "band", rect: { x: 9.8, y: 19.4, w: 9, h: 8 } },
    { id: "nap-pod", label: "Nap pod", kind: "band", rect: { x: 19.4, y: 19.4, w: 5.4, h: 8 } },
    { id: "soft-serve", label: "Soft-serve machine", kind: "band", rect: { x: 25.4, y: 19.4, w: 9.3, h: 8 } },
  ],
  hostDesk: "pitch-deck",
  desks: [
    { id: "pitch-deck", room: "pitch-deck", at: [3.5, 13.2] },
    { id: "stealth-garage-1-1", room: "stealth-garage", at: [12.4, 3.6], own: "dinesh" },
    { id: "stealth-garage-1-2", room: "stealth-garage", at: [15.4, 3.6], own: "jared" },
    { id: "stealth-garage-1-3", room: "stealth-garage", at: [18.4, 3.6], own: "jianyang" },
    { id: "stealth-garage-1-4", room: "stealth-garage", at: [21.4, 3.6], own: "monica" },
    { id: "stealth-garage-2-1", room: "stealth-garage", at: [12.4, 8.6], own: "richard" },
    { id: "stealth-garage-2-2", room: "stealth-garage", at: [15.4, 8.6], own: "bighead" },
    { id: "stealth-garage-2-3", room: "stealth-garage", at: [18.4, 8.6], own: "carla" },
    { id: "stealth-garage-2-4", room: "stealth-garage", at: [21.4, 8.6], own: "gabe" },
    { id: "stealth-garage-3-1", room: "stealth-garage", at: [12.4, 13.6], own: "gwart" },
    { id: "stealth-garage-3-2", room: "stealth-garage", at: [15.4, 13.6], own: "russ" },
    { id: "stealth-garage-3-3", room: "stealth-garage", at: [18.4, 13.6], own: "john" },
    { id: "goethe", room: "goethe", at: [29.9, 2], own: "gilfoyle" },
    { id: "bansuri", room: "bansuri", at: [29.9, 8.4], own: "laurie" },
    { id: "fife", room: "fife", at: [29.9, 14.8], own: "laflamme" },
    { id: "stealth-garage-3-4", room: "stealth-garage", at: [21.4, 13.6] },
    { id: "stealth-garage-1-5", room: "stealth-garage", at: [24.4, 3.6], own: "becky" },
    { id: "stealth-garage-2-5", room: "stealth-garage", at: [24.4, 8.6], own: "danny" },
    { id: "stealth-garage-3-5", room: "stealth-garage", at: [24.4, 13.6] },
  ],
  warRoomSeats: {
    partyA: { room: "fishbowl", at: [11.6, 22.25] },
    host: { room: "fishbowl", at: [13.3, 22.25] },
    partyB: { room: "fishbowl", at: [15, 22.25] },
  },
  leisure: [
    { id: "soft-serve-machine", room: "soft-serve", at: [28, 25.5], facing: 1, activity: "stand", where: "the Soft-serve machine" },
    { id: "fridge", room: "soft-serve", at: [28, 21], facing: 1, activity: "stand", where: "the fridge" },
    { id: "bar-1", room: "soft-serve", at: [29.3, 24], facing: 2, activity: "sit", where: "the bar" },
    { id: "bar-2", room: "soft-serve", at: [30.7, 24], facing: 2, activity: "sit", where: "the bar" },
    { id: "bar-3", room: "soft-serve", at: [32.1, 24], facing: 2, activity: "sit", where: "the bar" },
    { id: "lounge-womb", room: "conjoined-triangles", at: [1.9, 24.35], facing: 0, activity: "sit", where: "the Conjoined triangles lounge" },
    { id: "lounge-ottoman", room: "conjoined-triangles", at: [4.6, 24.35], facing: 0, activity: "sit", where: "the Conjoined triangles lounge" },
    { id: "lounge-diamond", room: "conjoined-triangles", at: [7.4, 24.35], facing: 0, activity: "sit", where: "the Conjoined triangles lounge" },
    { id: "ping-pong-north", room: "nap-pod", at: [22, 20.75], facing: 0, activity: "play", where: "the ping-pong table", mate: "ping-pong-south" },
    { id: "ping-pong-south", room: "nap-pod", at: [23, 24.5], facing: 2, activity: "play", where: "the ping-pong table", mate: "ping-pong-north" },
    { id: "nap-pod-1", room: "nap-pod", at: [20.7, 26.4], facing: 0, activity: "nap", where: "a nap pod" },
    { id: "nap-pod-2", room: "nap-pod", at: [23.5, 26.4], facing: 0, activity: "nap", where: "a nap pod" },
    { id: "always-blue-nw", room: "conjoined-triangles", at: [2.85, 21.15], facing: 3, activity: "ball", where: "the Always Blue circle", circle: "always-blue" },
    { id: "always-blue-ne", room: "conjoined-triangles", at: [5.55, 21.15], facing: 1, activity: "ball", where: "the Always Blue circle", circle: "always-blue" },
    { id: "always-blue-sw", room: "conjoined-triangles", at: [4.15, 22.45], facing: 3, activity: "ball", where: "the Always Blue circle", circle: "always-blue" },
    { id: "always-blue-se", room: "conjoined-triangles", at: [6.75, 22.45], facing: 1, activity: "ball", where: "the Always Blue circle", circle: "always-blue" },
  ],
  you: [4.4, 2.2],
  glyphs: {
    needs_you: "M8 3v6.2M8 12.3v.4",
    coned_off: "M8 2.6l5.2 10.4H2.8zM5.2 8.6h5.6",
    working: "M5 3.4v9.2l7.2-4.6z",
    in_war_room: "M2.4 3.2h11.2v7H8.6L5.4 13v-2.8H2.4z",
    done: "M3.4 8.6l3 3 6.2-6.6",
    in_review: "M1.8 8s2.3-4.2 6.2-4.2S14.2 8 14.2 8s-2.3 4.2-6.2 4.2S1.8 8 1.8 8zM8 6.2a1.8 1.8 0 1 0 0 3.6 1.8 1.8 0 0 0 0-3.6z",
    away: "M8 2.2a5.8 5.8 0 1 0 0 11.6 5.8 5.8 0 0 0 0-11.6zM8 5v3.2l2.2 1.4",
    idle: "M11.8 9.8A4.9 4.9 0 1 1 6.2 3.6a3.9 3.9 0 0 0 5.6 6.2z",
  },
  looks: {
    erlich: { skin: "#e2b494", hair: "#8a6a45", style: "curly", shirt: "#4d5a3c", outfit: "flannel", pattern: "plaid", accent: "#c9bc8a", under: "#a85a44", pants: "#4c4d46", beard: "#7a5a3a", acc: ["beard"] },
    richard: { skin: "#f0d6c2", hair: "#7a6350", style: "messy", shirt: "#6a5880", outfit: "ziphoodie", under: "#b4bccb", pants: "#3a3f4d", acc: [] },
    jared: { skin: "#ecc9b0", hair: "#2a1c14", style: "part", shirt: "#4a4a4e", outfit: "vest", under: "#9a94b8", pants: "#b89a80", acc: [] },
    dinesh: { skin: "#b98560", hair: "#1a1a22", style: "quiff", shirt: "#4e3a7a", outfit: "polo", pattern: "stripes", accent: "#6f6f3a", under: "#eef1f8", pants: "#5a1a28", acc: [] },
    bighead: { skin: "#f0cdb0", hair: "#3a2a22", style: "bob", shirt: "#2f5f9a", outfit: "ziphoodie", pattern: "stripes", accent: "#d9a07a", under: "#c8424a", pants: "#2b4a6a", beard: "#6b5648", acc: ["stubble"] },
    carla: { skin: "#f0d0b8", hair: "#d9d2b0", hair2: "#2f4fa0", style: "bob", shirt: "#eef1f8", outfit: "overalls", accent: "#1f2a4a", pants: "#1f2740", acc: ["scarf"] },
    gabe: { skin: "#d9b08c", hair: "#1c1a1e", style: "messy", shirt: "#e8836a", outfit: "tee", accent: "#1c2030", pants: "#1d1f2b", frame: "#d8dee8", beard: "#3a2a22", acc: ["glasses", "watch", "print", "stubble"] },
    gwart: { skin: "#d4a98a", hair: "#4a3a30", style: "shoulder", shirt: "#5a3a6a", outfit: "sweater", under: "#e0b84a", pants: "#3a3f4d", frame: "#4a3a30", acc: ["round"] },
    gilfoyle: { skin: "#e8c9ae", hair: "#35261f", style: "long", shirt: "#8a2a2e", outfit: "flannel", pattern: "plaid", accent: "#1a1214", under: "#7a7d84", pants: "#16161a", frame: "#6a6e78", beard: "#2a1f1a", acc: ["beard", "glasses"] },
    jianyang: { skin: "#e8c8a0", hair: "#14141a", style: "bobpart", shirt: "#7ac943", outfit: "tee", accent: "#2a5a2a", pants: "#2d3552", frame: "#161824", acc: ["glasses", "print"] },
    laurie: { skin: "#f0d2bd", hair: "#8a5a3a", style: "shoulder", shirt: "#a9b4e6", outfit: "vest", under: "#e4e6f4", bottom: "skirt", pants: "#1e2238", acc: [] },
    russ: { skin: "#d9a882", hair: "#4a3426", style: "quiff", shirt: "#2a2a4a", outfit: "shirt", pattern: "pinstripe", accent: "#6a5ab0", under: "#3a3a5a", pants: "#3c3a35", frame: "#161824", beard: "#5a3f2f", acc: ["shades", "beard", "watch"] },
    laflamme: { skin: "#f0cdb4", hair: "#3a2a22", style: "quiff", shirt: "#2f5f9a", outfit: "vneck", under: "#eef1f8", pants: "#c9c0b0", acc: ["necklace", "watch"] },
    john: { skin: "#e8c9ad", hair: "#b4ab9c", style: "ponytail", shirt: "#9b958c", outfit: "shirt", pattern: "plaid", accent: "#6f6a64", pants: "#3a3f4d", acc: ["stubble", "badge"] },
    monica: { skin: "#efc6aa", hair: "#8a4f35", style: "long", shirt: "#1f6b4a", outfit: "vneck", under: "#efc6aa", bottom: "skirt", pants: "#b89a80", acc: [] },
    danny: { skin: "#eec9a6", hair: "#1c1a1e", style: "part", shirt: "#a9c0cf", outfit: "shirt", pattern: "plaid", accent: "#27304a", under: "#eef1f8", pants: "#3a3f4d", frame: "#161824", acc: ["glasses"] },
    becky: { skin: "#f3dcc8", hair: "#bd7747", style: "shoulder", shirt: "#1d1f2b", outfit: "ziphoodie", accent: "#d9763c", under: "#3a3f4d", pants: "#2b4a6a", frame: "#4a3426", acc: ["glasses", "headphones", "emblem"], acc_colours: { headphones: "#dfe4ee" } },
  },
  youLook: { skin: "#f0c4a0", hair: "#d98a5c", style: "part", shirt: "#f2a87c", acc: ["headset"] },
  fallbackLook: { skin: "#d9b08c", hair: "#5a5f6b", style: "part", shirt: "#8a8f9c", outfit: "tee", acc: [] },
  art: {
    palette: {
      night: { wall: "#35437a", wallHi: "#5568a8", wallLo: "#232d57", cap: "#6a7cc0", glass: "#8fd3ff", frame: "#141a33", desk: "#3c4666", deskHi: "#6674a2", deskLo: "#1f263d", chair: "#40508c", slab0: "#7a5642", slab1: "#241712", foil: "#8e9cc0", foilHi: "#c9d4ee" },
      day: { wall: "#b9cfec", wallHi: "#d9e7f9", wallLo: "#8ea9cf", cap: "#f0f6fd", glass: "#cfeaff", frame: "#6b7fa6", desk: "#56607c", deskHi: "#8591b0", deskLo: "#2e3752", chair: "#7f93b5", slab0: "#e4c294", slab1: "#a07c58", foil: "#c3cde0", foilHi: "#f4f7fc" },
    },
    ground: { night: ["#202948", "#2c375c"], day: ["#cdd5e4", "#dfe5f0"] },
    floors: [
      { room: "pitch-deck", pattern: "carpet", night: ["#1b4a55", "#216068"], day: ["#c4e8e4", "#d6f1ee"] },
      { room: "office", pattern: "wood", night: ["#4a3126", "#5d3f31"], day: ["#fbdcc8", "#fde9dc"] },
      { room: "stealth-garage", pattern: "poly", night: ["#27304f", "#323b62"], day: ["#d3d9e6", "#e3e8f1"] },
      { room: "goethe", pattern: "foil", night: ["#5b6a8e", "#8b9ac0"], day: ["#dfe6f3", "#f6f8fc"] },
      { room: "bansuri", pattern: "grid", night: ["#102448", "#1a3a70"], day: ["#d1e4fa", "#e6f1ff"] },
      { room: "fife", pattern: "felt", night: ["#174231", "#1f5640"], day: ["#cdeedd", "#e0f7ea"] },
      { room: "conjoined-triangles", pattern: "wood", night: ["#5e4c3a", "#76624a"], day: ["#f1dfba", "#f8ecd0"] },
      { room: "fishbowl", pattern: "carpet", night: ["#1d2a44", "#26385c"], day: ["#dbe5f4", "#eaf0fa"] },
      { room: "nap-pod", pattern: "deck", night: ["#1d4a38", "#27604a"], day: ["#c6e8d2", "#d9f2e2"] },
      { room: "soft-serve", pattern: "wood", night: ["#6a4d34", "#82603f"], day: ["#ecd0a4", "#f6e2bf"] },
    ],
    walks: [
      { id: "walk-west", rect: { x: 9, y: 0, w: 2, h: 17.4 }, pattern: "poly", night: ["#4a5683", "#5d6a9c"], day: ["#a9b4cc", "#bcc6da"], edge: "E", kerb: { night: "#a9b9ee", day: "#f6f8fd" } },
      { id: "walk-south", rect: { x: 0, y: 17.4, w: 34.7, h: 2 }, pattern: "poly", night: ["#4a5683", "#5d6a9c"], day: ["#a9b4cc", "#bcc6da"], edge: "N", kerb: { night: "#a9b9ee", day: "#f6f8fd" } },
    ],
    tints: { gV: "#8b52e6", gB: "#3578e6", gG: "#44c25a" },
    shades: {
      brick: { night: ["#6e3a34", "#93544a"], day: ["#b4685a", "#d28d7a"] },
      navy: { night: ["#16254c", "#2a3d78"], day: ["#7f97c8", "#aec1e6"] },
    },
    walls: [
      { room: "office", side: "E", gaps: [[3, 5]], kind: "glass", height: 8 },
      { room: "office", side: "S", gaps: [[4.5, 6.5]], kind: "glass", height: 8 },
      { room: "pitch-deck", side: "E", gaps: [[3, 5]], kind: "glass", height: 8 },
      { room: "pitch-deck", side: "N", gaps: [[4.5, 6.5]], kind: "glass", height: 8 },
      { room: "pitch-deck", side: "S", gaps: [], kind: "glass", height: 8 },
      { room: "goethe", side: "W", gaps: [[1, 3]], kind: "gV", height: 8 },
      { room: "goethe", side: "N", gaps: [], kind: "gV", height: 4 },
      { room: "goethe", side: "E", gaps: [], kind: "gV", height: 8 },
      { room: "goethe", side: "S", gaps: [], kind: "gV", height: 4 },
      { room: "bansuri", side: "W", gaps: [[1, 3]], kind: "gB", height: 8 },
      { room: "bansuri", side: "N", gaps: [], kind: "gB", height: 4 },
      { room: "bansuri", side: "E", gaps: [], kind: "gB", height: 8 },
      { room: "bansuri", side: "S", gaps: [], kind: "gB", height: 4 },
      { room: "fife", side: "W", gaps: [[1, 3]], kind: "gG", height: 8 },
      { room: "fife", side: "N", gaps: [], kind: "gG", height: 4 },
      { room: "fife", side: "E", gaps: [], kind: "gG", height: 8 },
      { room: "fife", side: "S", gaps: [], kind: "gG", height: 4 },
      { room: "conjoined-triangles", side: "N", gaps: [[3.6, 5.8]], kind: "brick", height: 6 },
      { room: "conjoined-triangles", side: "E", gaps: [], kind: "low", height: 4 },
      { room: "fishbowl", side: "N", gaps: [[3.2, 5.2]], kind: "glass", height: 8 },
      { room: "fishbowl", side: "W", gaps: [], kind: "glass", height: 8 },
      { room: "fishbowl", side: "E", gaps: [], kind: "glass", height: 8 },
      { room: "nap-pod", side: "N", gaps: [[1.6, 3.6]], kind: "low", height: 4 },
      { room: "nap-pod", side: "W", gaps: [], kind: "low", height: 4 },
      { room: "nap-pod", side: "E", gaps: [], kind: "low", height: 4 },
      { room: "soft-serve", side: "N", gaps: [[3.4, 5.6]], kind: "brick", height: 6 },
      { room: "soft-serve", side: "W", gaps: [], kind: "low", height: 4 },
      { room: "plan", side: "W", gaps: [[17.3, 19.3]], kind: "low", height: 8, outer: "W" },
      { room: "plan", side: "E", gaps: [], kind: "low", height: 8, outer: "E" },
      { room: "plan", side: "S", gaps: [], kind: "low", height: 8, outer: "S" },
    ],
    tones: {
      working: { night: "#3BE3FF", day: "#1F6FC9" },
      needs: { night: "#FF52D9", day: "#B51C79" },
      frozen: { night: "#FFC857", day: "#B77610" },
      idle: { night: "#6C7AA3", day: "#8193AB" },
      done: { night: "#25B583", day: "#359B75" },
    },
    sparkle: { night: "#7ff0c3", day: "#359b75" },
    states: {
      needs_you: { pose: "wave0", tone: "needs" },
      coned_off: { pose: "freeze", tone: "frozen" },
      working: { pose: "work0", tone: "working" },
      in_war_room: { pose: "still", tone: "working" },
      done: { pose: "done0", tone: "done" },
      in_review: { pose: "still", tone: "working" },
      away: { pose: "sleep", tone: "idle" },
      idle: { pose: "sleep", tone: "idle" },
    },
    props: [
      { model: "plant", at: [8.1, 0.9] },
      { model: "plant", at: [8.1, 10.5] },
      { model: "desk", at: [5.4, 2.7] },
      { model: "chair", at: [5.4, 1.65] },
      { model: "plant", at: [27.4, 11.9] },
      { model: "lamp", at: [27.4, 5.5] },
      { model: "plant", at: [13, 16.7] },
      { model: "plant", at: [19.4, 16.7] },
      { model: "plant", at: [25.8, 16.7] },
      { model: "plant", at: [33.6, 1.1] },
      { model: "plant", at: [33.6, 7.5] },
      { model: "plant", at: [33.6, 13.9] },
      { model: "plant", at: [0.6, 20.3] },
      { model: "plant", at: [8.5, 20.3] },
      { model: "sidelamp", at: [0.7, 22.7] },
      { model: "womb", at: [1.9, 24.3] },
      { model: "ottoman", at: [4.6, 24.3] },
      { model: "diamond", at: [7.4, 24.3] },
      { model: "globe", at: [0.7, 26.6] },
      { model: "table", at: [14.3, 23.6], size: [40, 20], fit: 0 },
      { model: "chair", at: [12.6, 21.7] },
      { model: "chairS", at: [12.6, 25.5] },
      { model: "chair", at: [14.3, 21.7] },
      { model: "chairS", at: [14.3, 25.5] },
      { model: "chair", at: [16, 21.7] },
      { model: "chairS", at: [16, 25.5] },
      { model: "plant", at: [10.5, 26.6] },
      { model: "plant", at: [18.1, 26.6] },
      { model: "lamp", at: [12.8, 26.6] },
      { model: "lamp", at: [15.8, 26.6] },
      { model: "pong", at: [23, 22.4] },
      { model: "pod", at: [20.7, 26.4] },
      { model: "pod", at: [23.5, 26.4] },
      { model: "plant", at: [24.3, 20.3] },
      { model: "fridge", at: [26.2, 20.15] },
      { model: "table", at: [26.2, 22.8], size: [8, 36], fit: 4 },
      { model: "serve", at: [26.2, 25.7] },
      { model: "neon", at: [27.6, 19.7], zb: 8 },
      { model: "table", at: [30.7, 22.9], size: [32, 12], fit: 4 },
      { model: "stoolW", at: [29.3, 23.95] },
      { model: "stoolW", at: [30.7, 23.95] },
      { model: "stoolW", at: [32.1, 23.95] },
      { model: "pend", at: [29.7, 22.9], zb: 11 },
      { model: "pend", at: [30.7, 22.9], zb: 11 },
      { model: "pend", at: [31.7, 22.9], zb: 11 },
      { model: "plant", at: [33.8, 26.6] },
    ],
    tables: [
      { night: "#7a5238", day: "#d9ac7c" },
      { night: "#4a6a9a", day: "#c9d9ee" },
      { night: "#6a4630", day: "#c99a68" },
      { night: "#cfd6e6", day: "#f2f5fa" },
      { night: "#a8794a", day: "#e0b98a" },
    ],
    rug: { rect: { x: 1.2, y: 22.9, w: 6.8, h: 3.2 }, night: ["#2f4a86", "#d4c9a8"], day: ["#5a7cc0", "#efe6c8"] },
    fixtures: [
      { id: "cone", room: "office", at: [1.9, 4.6], zb: 0 },
      { id: "console", room: "office", at: [4.85, 2.85], zb: 6, key: [5.4, 2.7] },
      { id: "lamp", room: "office", at: [0.75, 0.95], zb: 0 },
      { id: "stack", room: "pitch-deck", at: [1.6, 14.7], zb: 0 },
    ],
    wash: { rooms: ["office", "pitch-deck", "fife", "conjoined-triangles", "nap-pod", "soft-serve"], tables: [0, 2, 4] },
  },
};

export const deskSpots = (pack: Pack): [number, number][] => pack.desks.map((desk) => desk.at);

export const hostDeskOf = (pack: Pack): PackDesk => pack.desks.find((desk) => desk.id === pack.hostDesk) ?? pack.desks[0];

export const ownDeskOf = (pack: Pack, personaId: string): PackDesk | undefined => pack.desks.find((desk) => desk.own === personaId);

export const spareDesksOf = (pack: Pack): PackDesk[] => pack.desks.filter((desk) => desk.id !== pack.hostDesk && desk.own === undefined);

type Sitter = { id: string; role: string; desk?: string | null; dismissed?: boolean };
type DeskAssignment = { seats: Map<string, PackDesk | null>; free: PackDesk[] };

export function assignDesks(pack: Pack, sitters: Sitter[]): DeskAssignment {
  const people = sitters.filter((sitter) => sitter.dismissed !== true);
  const seats = new Map<string, PackDesk | null>();
  const claimed = new Set<string>();
  const sit = (id: string, desk: PackDesk) => {
    seats.set(id, desk);
    claimed.add(desk.id);
  };
  const host = people.find((sitter) => sitter.role === "host");
  if (host) sit(host.id, hostDeskOf(pack));
  for (const { id, desk: asked } of people) {
    if (seats.has(id)) continue;
    const desk = pack.desks.find((candidate) => candidate.id === asked);
    if (desk && desk.id !== pack.hostDesk && !claimed.has(desk.id)) sit(id, desk);
  }
  for (const { id } of people) {
    const own = seats.has(id) ? undefined : ownDeskOf(pack, id);
    if (own && !claimed.has(own.id)) sit(id, own);
  }
  const present = new Set(people.map((sitter) => sitter.id));
  const unclaimed = pack.desks.filter((desk) => desk.id !== pack.hostDesk && !claimed.has(desk.id));
  const spare = unclaimed.filter((desk) => desk.own === undefined);
  const vacated = unclaimed.filter((desk) => desk.own !== undefined && present.has(desk.own));
  const absent = unclaimed.filter((desk) => desk.own !== undefined && !present.has(desk.own));
  const queue = [...spare, ...vacated, ...absent];
  const taken = new Set<string>();
  for (const { id } of people) {
    if (seats.has(id)) continue;
    const desk = queue.shift() ?? null;
    seats.set(id, desk);
    if (desk) taken.add(desk.id);
  }
  return { seats, free: [...spare, ...vacated, ...absent].filter((desk) => !taken.has(desk.id)) };
}

export function lookOfPersona(pack: Pack, persona: { id: string; look?: Look }): Look {
  if (persona.look !== undefined) return persona.look;
  return Object.hasOwn(pack.looks, persona.id) ? pack.looks[persona.id] : pack.fallbackLook;
}

export function roomLabel(pack: Pack, id: RoomId | null): string {
  return pack.rooms.find((room) => room.id === id)?.label ?? "No desk";
}
