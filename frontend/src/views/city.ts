import { fetchCity, fetchCityWork, messageOf } from "../api.ts";
import { bustUrl, type BustCells } from "../bust.ts";
import { airMoves, airOf, skyColoursOf } from "../cityair.ts";
import { drawSky } from "../cityairdraw.ts";
import { blimpAt, blimpUnder, placeBlimp, workOf, type Blimp, type FlownGoal } from "../cityblimp.ts";
import { centreOn, clampCamera, fitCamera, layoutOf, panBy, project, zoomAt, type CityCamera, type CityLayout } from "../citycamera.ts";
import { anchorOf, hideNearer, movedFrame, pickAt, readPalette, renderCity, renderOverlay, type Frame, type Palette, type Pick } from "../citydraw.ts";
import { carCount, carsAt, lanesOf, type Car } from "../citylife.ts";
import { cameraBetween, eased, FADE_OVER_MS, hasMoved, MOVE_MS, movedBetween } from "../citymove.ts";
import { layoutCity, litDue, litOf, numbersLine, pathOf, seenOf, topFiles, type Building, type City, type CityWire, type Lit } from "../citymodel.ts";
import { drawFaces, faceAnchor, faceSize, faceUnder, placeFaces, siteBust, type Area, type FaceWant, type PlacedFace } from "../cityfaces.ts";
import { isFar, sitePlanOf, type SiteFacts, type SitePlan } from "../citysitedraw.ts";
import { buildingRows, inspectorOf, leadSite, momentsOf, siteLine, sitePeople, type CityWork, type Moment, type Site } from "../citysites.ts";
import { followCityWork, needsRescan } from "../citywork.ts";
import { h } from "../dom.ts";
import { dragTurn, snapTurn, wheelFactor } from "../floorcamera.ts";
import { skyDueIn } from "../floorsky.ts";
import { tintOf } from "../floortint.ts";
import { conditionsOf, outsideOf } from "../floorweather.ts";
import { dateTime, isActive, tabTitle, visible } from "../format.ts";
import type { AnyEvent } from "../events.ts";
import { lookOfPersona, showPack } from "../pack.ts";
import { motionAllowed, nightOn, sitePrefs } from "../prefs.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { openCityFile } from "./cityfile.ts";
import { cityEffects } from "./cityfx.ts";
import { goalLinks } from "./citygoals.ts";
import { cityList } from "./citylist.ts";
import { alertBox, pageHead, showHeadNumbers, skeleton } from "./ui.ts";

const DRAG_PIXELS = 5;
const KEY_PAN = 48;
const STILL_MS = 120;
const TURN_MS = 240;
const FRAME_MS = 33;
const FIRST_ANSWER_MS = 1000;

type Mode = "map" | "list";

export function mountCity(host: HTMLElement, store: Store, projectId: string): () => void {
  const toggle = h("button", { type: "button" }, "Show the list");
  const rescan = h("button", { type: "button" }, "Scan again");
  const head = pageHead({ title: "City", purpose: "", actions: [toggle, rescan] });
  const heading = head.querySelector<HTMLElement>("h1")!;
  const purpose = head.querySelector<HTMLElement>("p")!;
  const projectLink = h("a", { href: hrefOf.project(projectId) }, store.projectNameOf(projectId));
  const crumb = h("p", { class: "crumb" }, h("a", { href: hrefOf.projects }, "Projects"), " / ", projectLink);
  const loading = skeleton(4, "Scanning the project");
  const problem = h("div", { hidden: true });
  const notes = h("div", { class: "city-notes" });
  const links = goalLinks("city-goals-label");
  const canvas = h("canvas", { class: "city-canvas", tabindex: 0, role: "img", "aria-label": "Map of the project as a city. Enter opens the selected file. The list shows the same data." });
  const popup = h("div", { class: "city-popup", hidden: true });
  const tools = h("div", { class: "city-tools", role: "group", "aria-label": "Camera" });
  const stage = h("section", { class: "city-stage", hidden: true, "aria-label": "City map" }, canvas, popup, tools);
  const listing = h("section", { class: "city-list", hidden: true, "aria-label": "Folders and busiest files" });
  const effects = cityEffects({ store, projectId, playable: () => city !== null && !stage.hidden && mode === "map" && !document.hidden && motion(), wake: () => schedule() });
  host.append(crumb, head, loading, problem, notes, links.element, effects.line, stage, listing);

  const nameOf = (personaId: string) => store.nameOf(personaId);
  const showList = cityList(listing, {
    focusFolder: (path) => focusOn(path),
    openFile: (path, opener) => {
      const building = city?.buildings.find((candidate) => pathOf(candidate) === path);
      if (building !== undefined) openFile(building.id, opener);
    },
    nameOf,
    checkerOf: (sites) => checkerOf(sites),
  });

  const canvasContext = canvas.getContext("2d");
  let city: City | null = null;
  let wire: CityWire | null = null;
  let rescanned: CityWire | null = null;
  let answer: CityWork | null = null;
  let scan: Promise<CityWire> | null = null;
  let reading = false;
  let heard = () => {};
  let unanswered = false;
  let stale = false;
  let missed = false;
  let waiting = false;
  let quiet = false;
  let workShown = "[[],[]]";
  let notesShown = "[]";
  let whoShown = "";
  let camera: CityCamera = { x: 0, y: 0, k: 1, r: 0 };
  let layout: CityLayout | null = null;
  let picks: Pick[] = [];
  let hover: number | null = null;
  let selected: number | null = null;
  let lit: Lit[] = [];
  let mode: Mode = "map";
  let closed = false;
  let frame = 0;
  let wake = 0;
  let dirty = true;
  let lastTick = 0;
  let skyWake = 0;
  let placed: [number, number, number, number] = [0, 0, 0, 0];
  const still = document.createElement("canvas");
  let stillKey = "";
  let stillPalette: Palette | null = null;
  let built: Frame | null = null;
  let drawnAt: CityLayout | null = null;
  let moving = 0;
  let turning = false;
  let turnFrame = 0;
  let shown: City | null = null;
  let fullPaint = 0;
  let motionRun: { from: City; eye: CityCamera; ghost: HTMLCanvasElement | null; start: number | null } | null = null;
  let size = { w: 0, h: 0, ratio: 1 };
  const people = new Map<string, HTMLImageElement>();
  let work: { goals: FlownGoal[]; working: number } = { goals: [], working: 0 };
  let blimp: Blimp | null = null;
  let pointer: [number, number] | null = null;
  let plans: ReadonlyMap<number, SitePlan> = new Map();
  let plansShown = "[]";
  let faces: PlacedFace[] = [];
  const busts = new Map<string, BustCells>();

  const night = () => nightOn(sitePrefs.get().theme, window.matchMedia("(prefers-color-scheme: dark)").matches);
  const motion = () => motionAllowed(sitePrefs.get().motion, window.matchMedia("(prefers-reduced-motion: reduce)").matches);

  const outside = () => outsideOf(store.weather);

  const swinging = () => layout !== null && !isFar(layout.lift) && [...plans.values()].some((plan) => plan.crane === "swinging");

  const animates = () => city !== null && !stage.hidden && !document.hidden && motion() && (lanesOf(city).length > 0 || work.goals.length > 0 || airMoves(outside()?.kind) || swinging());

  const lookFor = (personaId: string) => lookOfPersona(showPack, store.bustOf(personaId));

  const soleReviewer = (): string => {
    const reviewers = store.roster.filter((persona) => persona.role === "reviewer");
    return reviewers.length === 1 ? reviewers[0].id : "";
  };

  const facts = (): SiteFacts => ({
    live: (taskId) => {
      const run = store.runById(store.taskById(taskId)?.run_id ?? "");
      return run !== undefined && isActive(run);
    },
    reviewer: soleReviewer(),
    verifying: (taskId) => store.taskById(taskId)?.state === "verifying",
    outfit: (personaId) => lookFor(personaId).shirt,
  });

  function plansOf(of: City): Map<number, SitePlan> {
    const known = facts();
    return new Map(of.buildings.filter((building) => building.sites.length > 0).map((building) => [building.id, sitePlanOf(building, known)]));
  }

  const lineOf = (sites: readonly Site[]): string => siteLine(sites, nameOf, inspectorOf(sites, facts()));

  const checkerOf = (sites: readonly Site[]): string => {
    const inspector = inspectorOf(sites, facts());
    return inspector === "" ? "" : nameOf(inspector);
  };

  function bustOfFace({ persona, wear }: PlacedFace): BustCells {
    const look = lookFor(persona);
    const key = `${wear}${JSON.stringify(look)}`;
    const cells = busts.get(key) ?? siteBust(look, wear);
    busts.set(key, cells);
    return cells;
  }

  const under = (x: number, y: number): number | null => faceUnder(faces, x, y) ?? pickAt(picks, x, y);

  function watchSky() {
    window.clearTimeout(skyWake);
    if (stage.hidden || document.hidden) return;
    skyWake = window.setTimeout(() => {
      schedule();
      watchSky();
    }, skyDueIn(Date.now()));
  }

  function onBlimp(): string | null {
    const at = gesture?.moved ? null : pointer;
    const face = at !== null && faceUnder(faces, ...at) !== null;
    const hit = !face && at !== null && blimp !== null && blimpUnder(blimp, ...at) ? blimp.goal.id : null;
    const hand = face || hit !== null;
    if (hand === (canvas.getAttribute("data-hand") === "on")) return hit;
    canvas.style.cursor = hand ? "pointer" : "";
    if (!hand) {
      canvas.removeAttribute("data-hand");
      canvas.removeAttribute("data-hand-state");
    } else {
      canvas.setAttribute("data-hand", "on");
      canvas.setAttribute("data-hand-state", "hover-pointer");
    }
    canvas.dispatchEvent(new Event("handstate", { bubbles: true }));
    return hit;
  }

  function follow() {
    const next = workOf(store.goals ?? [], store.tasks, projectId);
    if (JSON.stringify(next) === JSON.stringify(work)) return;
    work = next;
    links.show(work.goals);
    schedule();
  }

  function request() {
    if (frame !== 0 || closed) return;
    frame = requestAnimationFrame((now) => {
      frame = 0;
      if (!dirty && now - lastTick < FRAME_MS) return request();
      dirty = false;
      lastTick = now;
      paint();
      commit();
      if (animates() || motionRun !== null || effects.playing()) request();
    });
  }

  function schedule() {
    dirty = true;
    request();
  }

  function stop() {
    if (motionRun !== null && motionRun.ghost === null) built = null;
    motionRun = null;
  }

  function arrive() {
    const fell = effects.hurry();
    if (!fell && motionRun === null) return;
    if (fell) commit();
    stop();
    paint();
  }

  function personFor(runId: string): HTMLImageElement | null {
    const run = store.runs.find((candidate) => candidate.id === runId);
    if (run === undefined) return null;
    const known = people.get(run.persona_id);
    if (known !== undefined) return known;
    const url = bustUrl(lookOfPersona(showPack, store.bustOf(run.persona_id)), "sm");
    if (url === null) return null;
    const image = new Image();
    image.onload = schedule;
    image.src = url;
    people.set(run.persona_id, image);
    return image;
  }

  function paint() {
    if (city === null || canvasContext === null || size.w === 0) return;
    effects.tick();
    if (!motion() || document.hidden) {
      effects.calm();
      effects.hurry();
    }
    const palette = readPalette(getComputedStyle(document.documentElement), night());
    const since = motionRun === null || motionRun.start === null ? 0 : (performance.now() - motionRun.start) / MOVE_MS;
    if (since >= 1 || !motion() || document.hidden || (motionRun?.ghost && motionRun.start !== null && palette !== stillPalette)) stop();
    const slide = motionRun?.ghost === null ? motionRun : null;
    const view = slide === null ? city : movedBetween(slide.from, city, since);
    shown = view;
    layout = layoutOf(view, size.w, size.h, slide === null ? camera : cameraBetween(slide.eye, camera, since));
    if (slide !== null) built = null;
    const flight = blimpAt(view, work.goals, performance.now() / 1000, motion());
    blimp = flight === null ? null : placeBlimp(view, layout, flight);
    if (onBlimp() !== null) hover = null;
    const rough = turning || slide !== null;
    const conditions = conditionsOf(outside(), Date.now(), motion());
    const air = airOf(conditions, Date.now() / 1000, motion());
    plans = plansOf(view);
    plansShown = JSON.stringify([...plans]);
    const swing = motion() && !document.hidden ? performance.now() / 1000 : null;
    const felled = effects.felled();
    const base = { city: view, layout, palette, ratio: size.ratio, lit, hover, selected, cars: [], rough, air, blimp, plans, swing, felled, sunk: effects.sunk() };
    const standing = JSON.stringify([...plans].map(([id, plan]) => [id, plan.scaffold, plan.fence, plan.frame, plan.flag, plan.crane === "none", plan.van]));
    const key = [size.w, size.h, size.ratio, camera.r, rough, air.snowy, lit.map((entry) => entry.building).join(","), standing, felled === undefined ? "" : [...felled].join(",")].join("|");
    const same = built !== null && key === stillKey && palette === stillPalette;
    const moved = drawnAt !== null && (drawnAt.cam.x !== camera.x || drawnAt.cam.y !== camera.y || drawnAt.cam.k !== camera.k);
    const reused = same && moved && moving !== 0;
    if (!same || (moved && !reused)) {
      const stillContext = still.getContext("2d");
      if (stillContext === null) return;
      stillContext.setTransform(size.ratio, 0, 0, size.ratio, 0, 0);
      const began = performance.now();
      built = renderCity(stillContext, base);
      if (!rough) fullPaint = performance.now() - began;
      stillKey = key;
      stillPalette = palette;
      drawnAt = layout;
      picks = built.picks;
    }
    if (built === null || drawnAt === null) return;
    canvasContext.setTransform(1, 0, 0, 1, 0, 0);
    canvasContext.clearRect(0, 0, canvas.width, canvas.height);
    canvasContext.setTransform(size.ratio, 0, 0, size.ratio, 0, 0);
    const prefs = sitePrefs.get();
    drawSky(canvasContext, size.w, size.h, skyColoursOf(Date.now(), palette.night, conditions?.kind ?? null, tintOf(prefs.primary, prefs.accent).primary));
    canvasContext.setTransform(1, 0, 0, 1, 0, 0);
    if (reused) {
      const grown = layout.scale / drawnAt.scale;
      const [x, y] = project(layout, 0, 0, 0);
      const [wasX, wasY] = project(drawnAt, 0, 0, 0);
      placed = [(x - wasX * grown) * size.ratio, (y - wasY * grown) * size.ratio, still.width * grown, still.height * grown];
      canvasContext.drawImage(still, ...placed);
    } else {
      placed = [0, 0, still.width, still.height];
      canvasContext.drawImage(still, 0, 0);
    }
    if (motionRun !== null) motionRun.start ??= performance.now();
    if (motionRun?.ghost) {
      canvasContext.globalAlpha = 1 - eased(since);
      canvasContext.drawImage(motionRun.ghost, 0, 0);
      canvasContext.globalAlpha = 1;
    }
    canvasContext.setTransform(size.ratio, 0, 0, size.ratio, 0, 0);
    const at = layout;
    const onPicture = ({ x0, y0, x1, y1 }: Car) => {
      const [x, y] = project(at, (x0 + x1) / 2, (y0 + y1) / 2, 0).map((v) => v * size.ratio);
      const [left, top, wide, tall] = placed;
      return x >= left && x <= left + wide && y >= top && y <= top + tall;
    };
    const cars = animates() && motionRun === null ? carsAt(city, performance.now() / 1000, carCount(work.working, lanesOf(city).length), layout.scale) : [];
    const over = reused ? movedFrame(built, drawnAt, layout) : built;
    renderOverlay(canvasContext, { ...base, cars: reused ? cars.filter(onPicture) : cars }, over);
    const context = canvasContext;
    effects.dust(context, city, view, layout, palette.night, (building, bounds) => hideNearer(context, base, over, building, bounds));
    const readers: Area[] = [];
    const readerBusts: [HTMLImageElement, number, number][] = [];
    for (const entry of lit) {
      const image = personFor(entry.runId);
      const building = view.buildings[entry.building];
      if (image === null || !image.complete || image.naturalWidth === 0) continue;
      const [x, y] = anchorOf(layout, building);
      readerBusts.push([image, Math.round(x) - 12, Math.round(y) - 46]);
      readers.push({ left: Math.round(x) - 12, top: Math.round(y) - 46, right: Math.round(x) + 12, bottom: Math.round(y) - 22 });
    }
    const headSize = faceSize(at.scale);
    const wants: FaceWant[] = [...plans].map(([id, plan]) => {
      const building = view.buildings[id];
      const task = leadSite(building.sites).taskId;
      const [x, y] = faceAnchor(at, building, plan, headSize);
      return { building: id, persona: plan.faces[0] ?? "", inspector: plan.inspector, task, since: store.taskById(task)?.state_since ?? "", x, y };
    });
    faces = placeFaces(wants, headSize, readers, isFar(at.lift));
    drawFaces(canvasContext, faces, bustOfFace, size.ratio);
    canvasContext.imageSmoothingEnabled = false;
    for (const [image, left, top] of readerBusts) canvasContext.drawImage(image, left, top, 24, 24);
    effects.fireworks(canvasContext, layout, palette.night);
    onBlimp();
    placePopup();
  }

  function resize() {
    const box = stage.getBoundingClientRect();
    const ratio = window.devicePixelRatio || 1;
    if (box.width === size.w && box.height === size.h && ratio === size.ratio) return;
    size = { w: box.width, h: box.height, ratio };
    canvas.width = Math.round(box.width * ratio);
    canvas.height = Math.round(box.height * ratio);
    still.width = canvas.width;
    still.height = canvas.height;
    motionRun = null;
    built = null;
    schedule();
  }

  function shownBuilding(): Building | null {
    const id = hover ?? selected;
    return shown === null || id === null ? null : shown.buildings[id];
  }

  function placePopup() {
    const building = shownBuilding();
    popup.hidden = building === null || mode !== "map";
    if (building === null || city === null || layout === null) return;
    const [x, y] = anchorOf(layout, building, plans.get(building.id));
    const own = faces.filter((face) => face.building === building.id);
    const head = Math.min(y - 40, ...own.map((face) => face.top - 11));
    popup.replaceChildren(
      h("p", { class: "city-popup-name" }, h("bdi", {}, visible(building.name))),
      h("p", { class: "mono city-popup-path" }, h("bdi", {}, visible(pathOf(building)))),
      h("p", { class: "row-meta" }, numbersLine(building, city.days)),
      ...(building.sites.length === 0 ? [] : [h("p", { class: "city-popup-site" }, lineOf(building.sites))]),
    );
    const width = popup.offsetWidth || 240;
    const height = popup.offsetHeight || 80;
    popup.style.left = `${Math.max(8, Math.min(size.w - width - 8, x - width / 2))}px`;
    const below = own.length > 0 && head - height < 8;
    popup.style.top = `${Math.max(8, Math.min(size.h - height - 8, below ? Math.max(...own.map((face) => face.top + face.size + 11)) : head - height))}px`;
  }

  function setCamera(next: CityCamera) {
    if (city === null) return;
    arrive();
    window.clearTimeout(moving);
    moving = 0;
    camera = next;
    schedule();
  }

  function move(next: CityCamera) {
    if (next.x === camera.x && next.y === camera.y && next.k === camera.k) return;
    setCamera({ ...next, r: camera.r });
    moving = window.setTimeout(settle, STILL_MS);
  }

  function settle() {
    window.clearTimeout(moving);
    moving = 0;
    schedule();
  }

  function lightUp() {
    window.clearTimeout(wake);
    if (city === null) return;
    const now = Date.now();
    const known = new Set(store.runs.map((run) => run.id));
    const before = JSON.stringify(lit);
    lit = litOf(city, seenOf(store.activityMarks), now, (runId) => known.has(runId) && store.taskOfRun(runId)?.project_id === projectId);
    if (JSON.stringify(lit) !== before) schedule();
    const due = litDue(lit);
    if (due !== null) wake = window.setTimeout(lightUp, Math.max(50, due - now + 20));
  }

  function turnTo(quarters: number) {
    cancelAnimationFrame(turnFrame);
    const from = camera.r;
    turning = from !== quarters && motion();
    if (!turning) return setCamera({ ...camera, r: quarters });
    const start = performance.now();
    let drawn = start;
    const step = (now: number) => {
      const t = Math.min(1, (now - start) / TURN_MS);
      turning = t < 1;
      if (!turning) return setCamera({ ...camera, r: quarters });
      if (now - drawn >= FRAME_MS) {
        drawn = now;
        setCamera({ ...camera, r: from + (quarters - from) * (1 - (1 - t) ** 3) });
      }
      turnFrame = requestAnimationFrame(step);
    };
    turnFrame = requestAnimationFrame(step);
  }

  function openFile(id: number, opener: HTMLElement) {
    if (city === null) return;
    const building = city.buildings[id];
    if (!building.unbuilt) return openCityFile(projectId, building, opener);
    const task = building.sites.find((site) => site.taskId !== "");
    if (task !== undefined) window.location.hash = hrefOf.task(task.taskId);
  }

  function select(id: number | null) {
    selected = id;
    schedule();
  }

  function focusOn(path: string) {
    const district = city?.districts.find((candidate) => candidate.path === path);
    if (city === null || district === undefined) return;
    const [best] = topFiles(city, district, 1);
    show("map");
    setCamera(centreOn(city, camera, district.rect.x + district.rect.w / 2, district.rect.y + district.rect.d / 2));
    select(best?.id ?? null);
    canvas.focus();
  }

  const point = (event: { clientX: number; clientY: number }): [number, number] => {
    const box = canvas.getBoundingClientRect();
    return [event.clientX - box.left, event.clientY - box.top];
  };

  let gesture: { pointerId: number; kind: "pan" | "turn"; x: number; y: number; from: CityCamera; moved: boolean; goal: string | null } | null = null;

  canvas.addEventListener("contextmenu", (event) => event.preventDefault());
  canvas.addEventListener("pointerdown", (event) => {
    arrive();
    if (city === null || layout === null) return;
    const turn = event.button === 2 || event.ctrlKey;
    if (event.button !== 0 && !turn) return;
    pointer = point(event);
    gesture = { pointerId: event.pointerId, kind: turn ? "turn" : "pan", x: event.clientX, y: event.clientY, from: camera, moved: false, goal: turn ? null : onBlimp() };
    if (turn) cancelAnimationFrame(turnFrame);
    canvas.setPointerCapture(event.pointerId);
  });
  canvas.addEventListener("pointermove", (event) => {
    pointer = point(event);
    if (gesture === null || city === null || layout === null) {
      if (onBlimp() !== null) {
        if (hover !== null) {
          hover = null;
          schedule();
        }
        return;
      }
      if (city === null || moving !== 0 || motionRun !== null) return;
      const [x, y] = point(event);
      const next = under(x, y);
      if (next !== hover) {
        hover = next;
        schedule();
      }
      return;
    }
    const dx = event.clientX - gesture.x;
    const dy = event.clientY - gesture.y;
    if (!gesture.moved && Math.hypot(dx, dy) < DRAG_PIXELS) return;
    if (!gesture.moved) {
      gesture.moved = true;
      hover = null;
      onBlimp();
    }
    if (gesture.kind === "turn") {
      turning = true;
      setCamera({ ...camera, r: dragTurn(gesture.from.r, dx) });
    } else if (gesture.from.k > 1) move(panBy(city, layoutOf(city, size.w, size.h, { ...gesture.from, r: camera.r }), dx, dy));
  });
  function letGo() {
    const was = gesture;
    if (was === null) return null;
    gesture = null;
    if (canvas.hasPointerCapture(was.pointerId)) canvas.releasePointerCapture(was.pointerId);
    return was;
  }

  function dropGesture() {
    if (letGo() !== null && turning) turnTo(snapTurn(camera.r));
    commit();
  }

  function release(event: PointerEvent) {
    const was = letGo();
    if (was === null || city === null) return;
    onBlimp();
    if (was.kind === "turn" && (was.moved || turning)) turnTo(snapTurn(camera.r));
    if (!was.moved && was.goal !== null) {
      window.location.hash = hrefOf.goal(was.goal);
      return;
    }
    if (!was.moved && was.kind === "pan") {
      settle();
      paint();
      const [x, y] = point(event);
      const picked = under(x, y);
      select(picked);
      if (picked !== null) openFile(picked, canvas);
    }
  }

  canvas.addEventListener("pointerup", (event) => {
    release(event);
    commit();
  });
  canvas.addEventListener("pointercancel", dropGesture);
  canvas.addEventListener("lostpointercapture", dropGesture);
  canvas.addEventListener("pointerleave", () => {
    pointer = null;
    onBlimp();
    if (hover !== null && gesture === null) {
      hover = null;
      schedule();
    }
  });
  canvas.addEventListener(
    "wheel",
    (event) => {
      arrive();
      if (city === null || layout === null) return;
      event.preventDefault();
      const [x, y] = point(event);
      move(zoomAt(city, layout, wheelFactor(event.deltaY, event.deltaMode === 1), x, y));
    },
    { passive: false },
  );
  canvas.addEventListener("dblclick", () => city !== null && setCamera(fitCamera(city, Math.round(camera.r))));
  canvas.addEventListener("keydown", (event) => {
    arrive();
    if (city === null || layout === null) return;
    const handled = ((): boolean => {
      switch (event.key) {
        case "ArrowLeft": return move(panBy(city, layout, KEY_PAN, 0)), true;
        case "ArrowRight": return move(panBy(city, layout, -KEY_PAN, 0)), true;
        case "ArrowUp": return move(panBy(city, layout, 0, KEY_PAN)), true;
        case "ArrowDown": return move(panBy(city, layout, 0, -KEY_PAN)), true;
        case "+":
        case "=": return move(zoomAt(city, layout, 1.4, size.w / 2, size.h / 2)), true;
        case "-": return move(zoomAt(city, layout, 1 / 1.4, size.w / 2, size.h / 2)), true;
        case "q": return turnTo(Math.round(camera.r) - 1), true;
        case "e": return turnTo(Math.round(camera.r) + 1), true;
        case "0": return setCamera(fitCamera(city, Math.round(camera.r))), true;
        case "Enter": return selected !== null && (openFile(selected, canvas), true);
        case "Escape": return select(null), true;
        default: return false;
      }
    })();
    if (handled) event.preventDefault();
  });

  const tool = (label: string, text: string, run: () => void) => h("button", { type: "button", "aria-label": label, title: label, onclick: () => (arrive(), run()) }, text);
  tools.append(
    tool("Turn left", "↶", () => turnTo(Math.round(camera.r) - 1)),
    tool("Turn right", "↷", () => turnTo(Math.round(camera.r) + 1)),
    tool("Zoom in", "+", () => city !== null && layout !== null && move(zoomAt(city, layout, 1.4, size.w / 2, size.h / 2))),
    tool("Zoom out", "−", () => city !== null && layout !== null && move(zoomAt(city, layout, 1 / 1.4, size.w / 2, size.h / 2))),
    tool("Fit the city", "Fit", () => city !== null && setCamera(fitCamera(city, Math.round(camera.r)))),
  );

  function placeLine(next: Mode) {
    const look = next === "map" ? "floor-toast" : "city-line";
    if (effects.line.className === look) return;
    effects.line.className = look;
    if (next === "map") stage.append(effects.line);
    else host.insertBefore(effects.line, listing);
  }

  function show(next: Mode) {
    mode = next;
    stage.hidden = city === null || next !== "map";
    listing.hidden = city === null || next !== "list";
    toggle.textContent = next === "map" ? "Show the list" : "Show the map";
    toggle.disabled = city === null;
    placeLine(next);
    if (next === "list") effects.calm();
    if (next === "map") {
      resize();
      schedule();
    }
    watchSky();
    request();
  }

  function reframe(before: City | null, next: City, inPlace: boolean) {
    const held = before === null || selected === null ? undefined : before.buildings[selected];
    const found = held === undefined ? undefined : next.buildings.find((building) => pathOf(building) === pathOf(held));
    selected = found?.id ?? null;
    if (before === null) camera = fitCamera(next);
    else if (found === undefined || held === undefined) camera = clampCamera(next, camera);
    else {
      const middle = ({ footprint }: Building): [number, number] => [footprint.x + footprint.w / 2, footprint.y + footprint.d / 2];
      const [x, y] = middle(found);
      const [wasX, wasY] = inPlace ? middle(held) : [camera.x, camera.y];
      camera = clampCamera(next, { ...camera, x: camera.x + x - wasX, y: camera.y + y - wasY });
    }
  }

  function copyOfCity(): HTMLCanvasElement {
    const copy = document.createElement("canvas");
    copy.width = canvas.width;
    copy.height = canvas.height;
    copy.getContext("2d")?.drawImage(still, ...placed);
    return copy;
  }

  function moveFrom(before: City | null, eye: CityCamera): typeof motionRun {
    if (city === null || before === null || canvas.width === 0 || canvas.height === 0 || mode !== "map" || document.hidden || !motion() || turning || gesture !== null || !hasMoved(before, city)) return null;
    return { from: before, eye, ghost: fullPaint > FADE_OVER_MS ? copyOfCity() : null, start: null };
  }

  const sitesNow = (): Site[] => answer?.roots.flatMap((root) => root.sites) ?? [];

  const cutNow = (): string[] => answer?.roots.flatMap((root) => (root.truncated ? [root.id] : [])) ?? [];

  const workNow = (): string => JSON.stringify([sitesNow(), cutNow()]);

  const peopleNow = (): string => (city === null ? "" : JSON.stringify(buildingRows(city).map((building) => [lineOf(building.sites), sitePeople(building.sites, nameOf)])));

  const pathsOf = (moments: readonly Moment[], kind: Moment["kind"]): string[] => moments.flatMap((moment) => (moment.kind === kind ? [moment.path] : []));

  function apply(data: CityWire, inPlace: boolean, fell: { inPlace: boolean } | null = null): boolean {
    const next = layoutCity(data, sitesNow());
    if (fell === null && city !== null && !quiet && effects.playable()) {
      const gone = new Set(pathsOf(momentsOf(city, next), "demolished"));
      if (gone.size > 0) {
        effects.fell(new Set(city.buildings.filter((building) => gone.has(pathOf(building))).map((building) => building.id)), inPlace);
        rescanned = data;
        waiting = true;
        schedule();
        return false;
      }
    }
    render(data, fell?.inPlace ?? inPlace, next);
    return true;
  }

  function render(data: CityWire, inPlace: boolean, laid: City) {
    arrive();
    const before = city;
    const eye = camera;
    wire = data;
    rescanned = null;
    workShown = workNow();
    city = laid;
    reframe(before, city, inPlace);
    window.clearTimeout(moving);
    moving = 0;
    built = null;
    picks = [];
    faces = [];
    lit = [];
    hover = null;
    whoShown = peopleNow();
    problem.hidden = true;
    heading.textContent = `City of ${visible(city.name)}`;
    projectLink.textContent = visible(city.name);
    document.title = tabTitle(heading.textContent);
    purpose.textContent = `Scanned ${dateTime(data.scanned_at)}`;
    const files = city.buildings.filter((building) => !building.unbuilt).length;
    showHeadNumbers(head, [{ label: "Files", value: files }, { label: "Folders", value: city.districts.filter((district) => district.depth > 0 && district.files > 0).length }]);
    const unread = JSON.stringify(city.roots.map((root) => [root.id, root.truncated, root.failed]));
    if (unread !== notesShown) {
      notesShown = unread;
      notes.replaceChildren(
        ...city.roots.filter((root) => root.truncated).map((root) => h("p", { class: "row-meta" }, `Only the first part of ${visible(root.id)} is drawn: the scan stops at 4000 files.`)),
        ...city.roots.filter((root) => root.failed).map((root) => alertBox("warning", `${visible(root.id)} could not be read`, root.path)),
      );
    }
    showList(city, cutNow());
    if (city.buildings.length === 0) {
      effects.calm();
      stage.hidden = true;
      listing.hidden = false;
      toggle.disabled = true;
      watchSky();
      return;
    }
    const next = moveFrom(before, eye);
    const pictured = size;
    if (mode === "map") {
      stage.hidden = false;
      resize();
    }
    if (next !== null && (next.ghost === null || pictured === size)) motionRun = next;
    show(mode);
    lightUp();
    if (before !== null && !quiet && effects.playable()) effects.topOut(pathsOf(momentsOf(before, city), "topped"));
    quiet &&= document.hidden;
  }

  function commit() {
    if (!waiting || closed || reading || scan !== null || stale || gesture !== null || turning || motionRun !== null || effects.falling()) return;
    const fell = effects.land();
    const data = rescanned ?? wire;
    if (data !== null && (rescanned !== null || workNow() !== workShown) && !apply(data, true, fell)) return;
    waiting = false;
    quiet &&= document.hidden;
  }

  async function scanUntilCurrent(): Promise<CityWire> {
    let data: CityWire;
    do {
      stale = false;
      data = await fetchCity(projectId);
      missed = false;
    } while (stale && !closed);
    return data;
  }

  const scanNow = () =>
    (scan ??= scanUntilCurrent().finally(() => {
      scan = null;
      stale = false;
    }));

  async function rescanByItself() {
    try {
      rescanned = await scanNow();
    } catch {
      missed = true;
    }
    commit();
  }

  function got(next: CityWork) {
    stale ||= needsRescan(answer, next) || (missed && scan === null);
    answer = next;
    waiting = true;
    heard();
    if (reading || scan !== null) return;
    if (stale) void rescanByItself();
    else commit();
  }

  const mayHear = () => !closed && answer === null && !unanswered && !document.hidden && (store.capabilities.length === 0 || store.can("snapshot.city_work"));

  async function firstAnswer() {
    if (!mayHear()) return;
    await new Promise<void>((resolve) => {
      const timer = window.setTimeout(() => heard(), FIRST_ANSWER_MS);
      heard = () => {
        window.clearTimeout(timer);
        heard = () => {};
        resolve();
      };
    });
  }

  async function load(again: boolean) {
    rescan.disabled = true;
    problem.hidden = true;
    reading = true;
    try {
      if (again) await asker.now();
      if (closed) return;
      const data = await scanNow();
      if (city === null) await firstAnswer();
      loading.hidden = true;
      if (closed) return;
      if (gesture === null && effects.felled() === undefined) {
        if (apply(data, false)) waiting = false;
      } else {
        rescanned = data;
        waiting = true;
      }
    } catch (error) {
      problem.replaceChildren(alertBox("danger", "Could not scan the project", messageOf(error)));
      problem.hidden = false;
    } finally {
      reading = false;
      loading.hidden = true;
      rescan.disabled = false;
    }
    commit();
  }

  const concerns = (event: AnyEvent): boolean => {
    if (event.type === "tool.completed") return store.taskOfRun(event.data.run_id)?.project_id === projectId;
    if (!event.type.startsWith("task.") && !event.type.startsWith("goal.")) return false;
    const { project_id, task_id, goal_id } = event.data as { project_id?: string; task_id?: string; goal_id?: string };
    return (project_id ?? store.taskById(task_id ?? "")?.project_id ?? store.goals?.find((goal) => goal.id === goal_id)?.project_id) === projectId;
  };

  toggle.addEventListener("click", () => {
    arrive();
    show(mode === "map" ? "list" : "map");
    dropGesture();
  });
  rescan.addEventListener("click", () => {
    loading.hidden = false;
    void load(true);
  });
  const observer = typeof ResizeObserver === "function" ? new ResizeObserver(resize) : null;
  observer?.observe(stage);
  let weatherShown = outside()?.kind;
  follow();
  let couldAsk = store.can("snapshot.city_work");
  const asker = followCityWork({
    ask: () => fetchCityWork(projectId),
    now: () => performance.now(),
    later: (run, ms) => {
      const timer = window.setTimeout(run, ms);
      return () => window.clearTimeout(timer);
    },
    open: () => !closed && !document.hidden && store.can("snapshot.city_work"),
    got,
    failed: () => {
      unanswered = true;
      heard();
    },
  });
  const unheard = store.onEvent((event) => concerns(event) && asker.poke());
  const unsubscribe = store.subscribe(() => {
    lightUp();
    follow();
    effects.hear();
    if (!couldAsk && store.can("snapshot.city_work")) asker.poke();
    if (!mayHear()) heard();
    couldAsk = store.can("snapshot.city_work");
    if (city !== null && JSON.stringify([...plansOf(city)]) !== plansShown) schedule();
    const who = peopleNow();
    if (who !== whoShown && city !== null) {
      whoShown = who;
      showList(city, cutNow());
      schedule();
    }
    const kind = outside()?.kind;
    if (kind === weatherShown) return;
    weatherShown = kind;
    schedule();
  });
  const unfollowWeather = store.followWeather();
  const wakeUp = () => {
    if (document.hidden) {
      quiet = true;
      effects.calm();
      arrive();
      asker.pause();
    } else {
      schedule();
      asker.resume();
    }
    watchSky();
  };
  const restyle = () => {
    arrive();
    schedule();
  };
  const unwatch = sitePrefs.subscribe(restyle);
  const scheme = window.matchMedia("(prefers-color-scheme: dark)");
  scheme.addEventListener("change", schedule);
  const calmness = window.matchMedia("(prefers-reduced-motion: reduce)");
  calmness.addEventListener("change", schedule);
  document.addEventListener("visibilitychange", wakeUp);
  window.addEventListener("focus", asker.resume);
  void load(false);
  return () => {
    closed = true;
    heard();
    document.removeEventListener("visibilitychange", wakeUp);
    window.removeEventListener("focus", asker.resume);
    asker.stop();
    unheard();
    window.clearTimeout(wake);
    window.clearTimeout(moving);
    window.clearTimeout(skyWake);
    cancelAnimationFrame(frame);
    cancelAnimationFrame(turnFrame);
    effects.close();
    observer?.disconnect();
    unsubscribe();
    unfollowWeather();
    unwatch();
    scheme.removeEventListener("change", schedule);
    calmness.removeEventListener("change", schedule);
  };
}
