import assert from "node:assert/strict";
import { test } from "node:test";

import { buildingRows, DUST_MS, inspectorOf, leadSite, momentsOf, parseCityWork, siteLine, siteState, sitePeople, type Site } from "./citysites.ts";
import { sitePlanOf } from "./citysitedraw.ts";
import { folderRows, layoutCity, litOf, numbersLine, pathOf, topFiles, type City, type CityFile, type CityWire } from "./citymodel.ts";
import { shapeOf } from "./cityshape.ts";

const files: CityFile[] = [
  ["src/a.go", 9000, 3],
  ["src/b.go", 4000, 900],
  ["src/c.go", 700, 0],
  ["docs/guide.md", 2000, 40],
  ["main.go", 500, 1],
];

const wire = (list: CityFile[] = files): CityWire => ({ project: "p", name: "town", days: 90, scanned_at: "", roots: [{ id: "repo", kind: "repository", path: "/w", branch: "main", files: list, truncated: false }] });

const site = (path: string, over: Partial<Site> = {}): Site => ({ root: "repo", path, change: "changed", phase: "building", size: 1000, taskId: "t1", goalId: "g1", personaId: "d", ...over });

const at = (city: City, path: string) => city.buildings.find((building) => building.path === path);
const ground = (city: City) => city.buildings.map((building) => [pathOf(building), building.rect, building.footprint]);

test("an added file has a lot before it is scanned, and nothing moves when the scan has it at that size", () => {
  const added = site("src/new.go", { change: "added", size: 30_000 });
  const before = layoutCity(wire(), [added]);
  const lot = at(before, "src/new.go")!;
  assert.equal(lot.unbuilt, true);
  assert.equal(lot.size, 30_000);
  assert.deepEqual(lot.sites, [added]);
  const after = layoutCity(wire([...files, ["src/new.go", 30_000, 0]]));
  assert.deepEqual(ground(before), ground(after));
  assert.equal(at(after, "src/new.go")!.unbuilt, undefined);
});

test("a changed file the scan does not have gets a lot, a deleted one draws nothing and has no row", () => {
  const city = layoutCity(wire(), [site("src/later.go"), site("src/gone.go", { change: "deleted", size: 0 })]);
  assert.equal(at(city, "src/later.go")!.unbuilt, true);
  assert.equal(at(city, "src/gone.go"), undefined);
  assert.deepEqual(buildingRows(city).map((building) => building.path), ["src/later.go"]);
});

test("folder rows, their totals and the busiest files count the checkout only", () => {
  const plain = layoutCity(wire());
  const city = layoutCity(wire(), [site("src/new.go", { change: "added" }), site("fresh/one.go", { change: "added" })]);
  const totals = (of: City) => folderRows(of).map((row) => [row.path, row.files, row.bytes, row.churn]);
  assert.deepEqual(totals(city), totals(plain));
  const src = city.districts.find((district) => district.path === "repo/src")!;
  assert.deepEqual(topFiles(city, src, 9).map((file) => file.path), ["src/b.go", "src/a.go", "src/c.go"]);
  const rootOnly: CityWire = wire([["main.go", 500, 1]]);
  assert.deepEqual(folderRows(layoutCity(rootOnly, [site("fresh/one.go", { change: "added" })])).map((row) => [row.path, row.files]), [["repo", 1]]);
});

test("a finished change keeps its lot and takes the height and numbers of the new size, one still being built does not", () => {
  const plain = layoutCity(wire());
  const done = layoutCity(wire(), [site("src/c.go", { phase: "done", size: 200_000 })]);
  assert.deepEqual(ground(done), ground(plain));
  assert.ok(shapeOf(at(done, "src/c.go")!).top > shapeOf(at(plain, "src/c.go")!).top);
  assert.equal(numbersLine(at(done, "src/c.go")!, 90), "195.3 KB, no changes in 90 days");
  for (const phase of ["building", "checking"] as const) {
    const open = layoutCity(wire(), [site("src/c.go", { phase, size: 200_000 })]);
    assert.equal(shapeOf(at(open, "src/c.go")!).top, shapeOf(at(plain, "src/c.go")!).top);
    assert.equal(numbersLine(at(open, "src/c.go")!, 90), "700 B, no changes in 90 days");
  }
});

test("a file that is not in the checkout has its size for a number line", () => {
  assert.equal(numbersLine(at(layoutCity(wire(), [site("n.go", { change: "added", size: 2048 })]), "n.go")!, 90), "2 KB");
});

test("the layout does not depend on the order of the scan or of the sites", () => {
  const sites = [site("src/new.go", { change: "added" }), site("docs/more.md", { change: "added" }), site("z", { change: "added" }), site("z/inner.go", { change: "added" })];
  assert.deepEqual(ground(layoutCity(wire(), sites)), ground(layoutCity(wire([...files].reverse()), [...sites].reverse())));
});

test("a site whose path runs into a file or names a folder of the scan leaves the scan standing", () => {
  const city = layoutCity(wire(), [site("src", { change: "added" }), site("main.go/x.go", { change: "added" })]);
  assert.deepEqual(ground(city), ground(layoutCity(wire())));
});

test("a file with a site is never lit by a read", () => {
  const seen = [{ runId: "r", at: 0, name: "b.go" }];
  assert.equal(litOf(layoutCity(wire()), seen, 1, () => true).length, 1);
  assert.equal(litOf(layoutCity(wire(), [site("src/b.go")]), seen, 1, () => true).length, 0);
});

const names: Record<string, string> = { d: "Dinesh", g: "Gilfoyle", r: "Richard" };
const nameOf = (id: string) => names[id] ?? id;
const line = (...sites: Site[]) => siteLine(sites, nameOf);
const checking = { phase: "checking" } as const;

test("one person is named with what they are doing", () => {
  assert.equal(line(site("a")), "Dinesh is changing this");
  assert.equal(line(site("a", { change: "added" })), "Dinesh is adding this");
  assert.equal(line(site("a", { change: "deleted" })), "Dinesh is deleting this");
  assert.equal(line(site("a", checking)), "Dinesh changed this, being checked");
  assert.equal(line(site("a", { ...checking, change: "added" })), "Dinesh added this, being checked");
  assert.equal(line(site("a", { ...checking, change: "deleted" })), "Dinesh deleted this, being checked");
});

test("with nobody known it is being changed, and finished work says so once", () => {
  assert.equal(line(site("a", { personaId: "", change: "added" })), "Being changed");
  assert.equal(line(site("a", { personaId: "", ...checking })), "Being changed");
  assert.equal(line(site("a", { phase: "done" })), "Done, not in your checkout yet");
  assert.equal(line(site("a", { phase: "done" }), site("a", { phase: "done", personaId: "g" })), "Done, not in your checkout yet");
  assert.equal(siteLine([], nameOf), "");
});

test("several people are listed newest first, each once", () => {
  assert.equal(line(site("a"), site("a", { personaId: "g" })), "Dinesh and Gilfoyle are changing this");
  assert.equal(line(site("a", { personaId: "g" }), site("a"), site("a", { personaId: "r" })), "Gilfoyle, Dinesh, and Richard are changing this");
  assert.equal(line(site("a", checking), site("a", { ...checking, personaId: "g" })), "Dinesh and Gilfoyle changed this, being checked");
  assert.equal(line(site("a", checking), site("a", { personaId: "g" })), "Dinesh and Gilfoyle are changing this");
  assert.equal(line(site("a"), site("a", { taskId: "t2" })), "Dinesh is changing this");
});

test("the state and who columns say the same facts", () => {
  const row = (...sites: Site[]) => [siteState(sites), sitePeople(sites, nameOf)];
  assert.deepEqual(row(site("a")), ["Being changed", "Dinesh"]);
  assert.deepEqual(row(site("a", { change: "added" })), ["Being added", "Dinesh"]);
  assert.deepEqual(row(site("a", { change: "deleted", personaId: "" })), ["Being deleted", ""]);
  assert.deepEqual(row(site("a", checking), site("a", { ...checking, personaId: "g" })), ["Being checked", "Dinesh and Gilfoyle"]);
  assert.deepEqual(row(site("a", { phase: "done" })), ["Done, not in your checkout yet", "Dinesh"]);
});

test("names are shown with hidden characters spelled out", () => {
  assert.ok(!siteLine([site("a")], () => "Di‮nesh").includes("‮"));
});

test("the engine's answer is read into sites that know their root, and anything else is refused", () => {
  const body = { project: "p", roots: [{ id: "repo", commit: "abc", truncated: false, sites: [{ path: "a", change: "added", phase: "checking", size: 3, task: "t", goal: "g", persona: "d" }] }] };
  assert.deepEqual(parseCityWork(body), { roots: [{ id: "repo", commit: "abc", truncated: false, sites: [{ root: "repo", path: "a", change: "added", phase: "checking", size: 3, taskId: "t", goalId: "g", personaId: "d" }] }] });
  const broken = (patch: object) => ({ ...body, roots: [{ ...body.roots[0], sites: [{ ...body.roots[0].sites[0], ...patch }] }] });
  for (const bad of [null, {}, { roots: [{}] }, broken({ change: "moved" }), broken({ phase: "later" }), broken({ size: "3" }), broken({ persona: undefined })]) assert.equal(parseCityWork(bad), null);
});

test("with one person known the verb comes from that person's own newest open site", () => {
  const unknown = site("a", { personaId: "", change: "deleted" });
  const mine = site("a", { ...checking, change: "added" });
  assert.equal(line(unknown, mine), "Dinesh added this, being checked");
  assert.equal(siteState([unknown, mine]), "Being checked");
  assert.equal(line(unknown, site("a", { change: "added" })), "Dinesh is adding this");
  assert.equal(siteState([unknown, site("a", { change: "added" })]), "Being added");
});

test("a site that clashes with the scan has no lot and still has a row", () => {
  const sites = [site("src", { change: "added" }), site("main.go/x.go", { change: "added" }), site("gone/z.go", { change: "deleted" })];
  const city = layoutCity(wire(), sites);
  assert.equal(city.buildings.length, files.length);
  assert.deepEqual(buildingRows(city).map((row) => [row.path, row.unbuilt, row.sites.length]), [["main.go/x.go", true, 1], ["src", true, 1]]);
});

const facts = { live: (taskId: string) => taskId === "t1", reviewer: () => "g", verifying: (taskId: string) => taskId === "t1", outfit: (persona: string) => `#${persona}` };
const planOf = (path: string, ...sites: Site[]) => sitePlanOf(at(layoutCity(wire(), sites), path)!, facts);
const plan = { scaffold: false, fence: "none", frame: false, crane: "none", flag: false, faces: [] as string[], inspector: "", van: "" } as const;
const worked = { ...plan, faces: ["d"], van: "#d" };

test("a changed file wears scaffolding, a swinging crane, the face and the van", () => {
  assert.deepEqual(planOf("src/a.go", site("src/a.go")), { ...worked, scaffold: true, crane: "swinging" });
});

test("an added file is a fenced frame with a crane and the face", () => {
  assert.deepEqual(planOf("src/new.go", site("src/new.go", { change: "added" })), { ...worked, fence: "plain", frame: true, crane: "swinging" });
});

test("a file added in place that the scan already has wears scaffolding", () => {
  assert.deepEqual(planOf("src/a.go", site("src/a.go", { change: "added" })), { ...worked, scaffold: true, crane: "swinging" });
});

test("a file being deleted stands behind a striped fence with the face and no crane", () => {
  assert.deepEqual(planOf("src/a.go", site("src/a.go", { change: "deleted" })), { ...worked, fence: "striped" });
});

test("while the work is checked the crane is still and the reviewer is there only while the task verifies", () => {
  const checking = { phase: "checking" } as const;
  assert.deepEqual(planOf("src/a.go", site("src/a.go", checking)), { ...worked, scaffold: true, crane: "still", inspector: "g" });
  assert.deepEqual(planOf("src/a.go", site("src/a.go", { ...checking, taskId: "t2" })), { ...worked, scaffold: true, crane: "still" });
});

test("done work is a flag alone, and a deletion keeps its striped fence", () => {
  const done = { phase: "done" } as const;
  assert.deepEqual(planOf("src/a.go", site("src/a.go", done)), { ...plan, flag: true });
  assert.deepEqual(planOf("src/new.go", site("src/new.go", { ...done, change: "added" })), { ...plan, flag: true });
  assert.deepEqual(planOf("src/a.go", site("src/a.go", { ...done, change: "deleted" })), { ...plan, fence: "striped", flag: true });
});

test("a crane is still when no run of the site's task is going", () => {
  assert.equal(planOf("src/a.go", site("src/a.go", { taskId: "t2" })).crane, "still");
});

test("a site with no person has no face and no van and its crane is still", () => {
  assert.deepEqual(planOf("src/a.go", site("src/a.go", { personaId: "", taskId: "" })), { ...plan, scaffold: true, crane: "still" });
});

test("the newest open site decides, its face alone, and no flag while one is open", () => {
  const sites = [site("src/a.go", { phase: "done", personaId: "x" }), site("src/a.go", { personaId: "e", change: "deleted" }), site("src/a.go")];
  assert.deepEqual(planOf("src/a.go", ...sites), { ...plan, fence: "striped", faces: ["e"], van: "#e" });
});

const checkers = { reviewer: () => "r", verifying: (taskId: string) => taskId !== "queued" };

test("the newest open site leads, one with a person before one without", () => {
  const older = site("a");
  const newer = site("a", { ...checking, taskId: "t2" });
  assert.equal(leadSite([site("a", { phase: "done" }), newer, older]), newer);
  assert.equal(leadSite([site("a", { personaId: "" }), older]), older);
  assert.equal(line(newer, older), "Dinesh changed this, being checked");
  assert.equal(siteState([newer, older]), "Being checked");
});

test("the inspector is named in the line and the state while the leading work is being checked", () => {
  const sites = [site("a", checking)];
  assert.equal(inspectorOf(sites, checkers), "r");
  assert.equal(siteLine(sites, nameOf, "r"), "Dinesh changed this, being checked by Richard");
  assert.equal(siteLine([site("a", { ...checking, change: "added" })], nameOf, "r"), "Dinesh added this, being checked by Richard");
  assert.equal(siteLine([...sites, site("a", { ...checking, personaId: "g" })], nameOf, "r"), "Dinesh and Gilfoyle changed this, being checked by Richard");
  assert.equal(siteState(sites, "Richard"), "Being checked by Richard");
});

test("nobody inspects work that waits, is being built by one of two people, or has no one", () => {
  assert.equal(inspectorOf([site("a")], checkers), "");
  assert.equal(inspectorOf([site("a", { ...checking, taskId: "queued" })], checkers), "");
  assert.equal(inspectorOf([site("a", checking), site("a", { personaId: "g" })], checkers), "");
  assert.equal(inspectorOf([site("a", { ...checking, personaId: "" })], checkers), "");
  assert.equal(inspectorOf([site("a", { phase: "done" })], checkers), "");
});

test("work that finishes tops out, whether it was being built or checked, changed or added", () => {
  const done = (path: string, over: Partial<Site> = {}) => site(path, { phase: "done", ...over });
  for (const phase of ["building", "checking"] as const) {
    const before = layoutCity(wire(), [site("src/a.go", { phase }), site("src/new.go", { change: "added", phase })]);
    const after = layoutCity(wire(), [done("src/a.go"), done("src/new.go", { change: "added" })]);
    assert.deepEqual(momentsOf(before, after).sort((a, b) => (a.path < b.path ? -1 : 1)), [{ path: "repo/src/a.go", kind: "topped" }, { path: "repo/src/new.go", kind: "topped" }]);
  }
});

test("nothing tops out while one site is still open, when it was done already or when nothing was raised", () => {
  const two = (phase: Site["phase"]) => layoutCity(wire(), [site("src/a.go", { phase: "done" }), site("src/a.go", { taskId: "t2", phase })]);
  assert.deepEqual(momentsOf(two("building"), two("checking")), []);
  assert.deepEqual(momentsOf(two("done"), two("done")), []);
  assert.deepEqual(momentsOf(layoutCity(wire()), layoutCity(wire(), [site("src/a.go", { phase: "done" })])), []);
  assert.deepEqual(momentsOf(layoutCity(wire(), [site("src/a.go", { change: "deleted" })]), layoutCity(wire(), [site("src/a.go", { change: "deleted", phase: "done" })])), []);
  assert.deepEqual(momentsOf(layoutCity(wire(), [site("src/a.go")]), layoutCity(wire())), []);
});

test("work that was cancelled tops nothing out, even beside work that was done already", () => {
  const before = layoutCity(wire(), [site("src/a.go", { phase: "done" }), site("src/a.go", { taskId: "t2" })]);
  assert.deepEqual(momentsOf(before, layoutCity(wire(), [site("src/a.go", { phase: "done" })])), []);
  const two = layoutCity(wire(), [site("src/a.go"), site("src/a.go", { taskId: "t2" })]);
  assert.deepEqual(momentsOf(two, layoutCity(wire(), [site("src/a.go", { phase: "done" })])), []);
  assert.deepEqual(momentsOf(two, layoutCity(wire(), [site("src/a.go", { phase: "done" }), site("src/a.go", { taskId: "t2", phase: "done" })])), [{ path: "repo/src/a.go", kind: "topped" }]);
});

test("a building with a finished deletion that the scan no longer has is demolished", () => {
  const gone = wire(files.filter(([path]) => path !== "src/c.go"));
  const deleting = (phase: Site["phase"]) => layoutCity(wire(), [site("src/c.go", { change: "deleted", phase })]);
  assert.deepEqual(momentsOf(deleting("done"), layoutCity(gone)), [{ path: "repo/src/c.go", kind: "demolished" }]);
  assert.deepEqual(momentsOf(deleting("done"), deleting("done")), [], "it still stands in the checkout");
  assert.deepEqual(momentsOf(deleting("building"), layoutCity(gone)), []);
  assert.deepEqual(momentsOf(layoutCity(wire()), layoutCity(gone)), [], "a file removed by hand is not ours to play");
  assert.equal(DUST_MS, 900);
});

