import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

import { blue, cssToken, derive, parseHex, presets, tokenNames } from "./colour.ts";
import { backdropOf, tintOf } from "./floortint.ts";
import { applyPrefs, bootKey, createPrefs, defaults, floorViews, keepBoot, motionLocked, motions, nightOn, parsePrefs, rootState, startPrefs, steppedTextSize, storageKey, textSizes, themes, toggled, type Prefs, type RootState } from "./prefs.ts";
import { fakeRoot, memoryPrefs, memoryStorage, throwingStorage } from "./testing/prefskit.ts";

const stored = (value: unknown) => JSON.stringify(value);

test("nothing stored, or a value that is not an object, gives the defaults: match the system, 100 percent, shortcuts on, automatic view", () => {
  assert.deepEqual(parsePrefs(null), defaults);
  assert.deepEqual(defaults, { theme: "system", motion: "system", textSize: 100, shortcuts: true, hands: true, floorView: "automatic", dockPersona: "", dockSeq: 0, lastSeen: 0, primary: "#1f6fc9", accent: "#3be3ff", paletteHistory: [], foldedCards: [], openCalls: [], pet: "cat", catColour: "orange", dogColour: "golden", petName: "" });
  for (const raw of ["", "not json", "null", "7", '"night"', "[1,2]", "{"]) assert.deepEqual(parsePrefs(raw), defaults, raw);
});

test("every field is checked against its closed set and anything else falls back to the default for that field alone", () => {
  const raw = stored({ theme: "night", motion: "sepia", textSize: 125, shortcuts: "yes", floorView: "list", extra: "ignored" });
  assert.deepEqual(parsePrefs(raw), { ...defaults, theme: "night", textSize: 125, floorView: "list" });
  assert.deepEqual(parsePrefs(stored({ theme: "Night", motion: 1, textSize: "125", shortcuts: 0, floorView: null })), defaults);
});

test("each closed set holds exactly its values, and each value round-trips", () => {
  assert.deepEqual([...themes], ["system", "night", "daylight"]);
  assert.deepEqual([...motions], ["system", "reduced", "full"]);
  assert.deepEqual([...floorViews], ["automatic", "map", "list"]);
  assert.deepEqual([...textSizes], [80, 90, 100, 110, 125, 150, 175, 200]);
  for (const theme of themes) assert.equal(parsePrefs(stored({ theme })).theme, theme);
  for (const motion of motions) assert.equal(parsePrefs(stored({ motion })).motion, motion);
  for (const floorView of floorViews) assert.equal(parsePrefs(stored({ floorView })).floorView, floorView);
  for (const textSize of textSizes) assert.equal(parsePrefs(stored({ textSize })).textSize, textSize);
  for (const shortcuts of [true, false]) assert.equal(parsePrefs(stored({ shortcuts })).shortcuts, shortcuts);
});

test("hand cursors are on unless the stored value is exactly false", () => {
  assert.equal(parsePrefs(stored({ hands: false })).hands, false);
  for (const hands of [true, "no", 0, null]) assert.equal(parsePrefs(stored({ hands })).hands, true, String(hands));
});

test("a text size outside the set, a fraction, a negative and a huge number are all ignored", () => {
  for (const textSize of [0, 79, 100.5, -100, 1000, 201, Number.NaN, null, "100%"]) assert.equal(parsePrefs(stored({ textSize })).textSize, 100, String(textSize));
});

test("a set writes only the choices that differ from the defaults, under one key, and a new store reads them back", () => {
  const { storage, prefs } = memoryPrefs();
  prefs.set({ theme: "daylight" });
  prefs.set({ textSize: 150 });
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), { theme: "daylight", textSize: 150 });
  assert.deepEqual([...storage.values.keys()], [storageKey]);
  const again = createPrefs(() => storage);
  assert.deepEqual(again.get(), { ...defaults, theme: "daylight", textSize: 150 });
  prefs.set({ theme: "system", textSize: 100 });
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), {}, "back to the defaults stores nothing");
});

test("a set merges into what storage holds now, so a second store with an old cache does not undo the first one's choice", () => {
  const storage = memoryStorage();
  const first = createPrefs(() => storage);
  const second = createPrefs(() => storage);
  assert.equal(second.get().theme, "system");
  first.set({ theme: "night" });
  second.set({ textSize: 150 });
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), { theme: "night", textSize: 150 });
  assert.equal(second.get().theme, "night");
});

test("with storage that cannot be read a set still merges into the page's own choices", () => {
  const prefs = createPrefs(() => throwingStorage);
  prefs.set({ theme: "night" });
  prefs.set({ textSize: 150 });
  assert.deepEqual([prefs.get().theme, prefs.get().textSize], ["night", 150]);
});

test("reloading drops what the store knew, reads storage again and tells every subscriber", () => {
  const storage = memoryStorage();
  const first = createPrefs(() => storage);
  const second = createPrefs(() => storage);
  const seen: Prefs[] = [];
  second.subscribe((next) => seen.push(next));
  assert.equal(second.get().theme, "system");
  first.set({ theme: "night" });
  assert.equal(second.get().theme, "system", "nothing has told it yet");
  second.reload();
  assert.equal(second.get().theme, "night");
  assert.deepEqual(seen.map((next) => next.theme), ["night"]);
});

test("a storage event for the preferences key, or for a clear, makes the page read them again and apply them; another key does nothing", () => {
  const storage = memoryStorage();
  const here = createPrefs(() => storage);
  const other = createPrefs(() => storage);
  const root = fakeRoot();
  const listeners: ((event: { key: string | null }) => void)[] = [];
  startPrefs(here, root, { addEventListener: (_type, listener) => void listeners.push(listener) });
  assert.equal(listeners.length, 1);
  other.set({ theme: "night", textSize: 150 });
  listeners[0]({ key: "something-else" });
  assert.equal(root.attributes.has("data-theme"), false);
  listeners[0]({ key: storageKey });
  assert.equal(root.attributes.get("data-theme"), "dark");
  assert.equal(root.properties.get("--text-scale"), "1.5");
  other.set({ theme: "daylight" });
  listeners[0]({ key: null });
  assert.equal(root.attributes.get("data-theme"), "light");
});

test("a set with a value outside the set is not kept", () => {
  const { prefs } = memoryPrefs();
  prefs.set({ theme: "sepia" as Prefs["theme"], textSize: 133 as Prefs["textSize"] });
  assert.equal(prefs.get().theme, "system");
  assert.equal(prefs.get().textSize, 100);
});

test("storage that throws on read gives the defaults, and one that throws on write keeps the choice for the page", () => {
  const prefs = createPrefs(() => throwingStorage);
  assert.deepEqual(prefs.get(), defaults);
  assert.doesNotThrow(() => prefs.set({ theme: "night", shortcuts: false }));
  assert.equal(prefs.get().theme, "night");
  assert.equal(prefs.get().shortcuts, false);
});

test("storage that is missing, or whose lookup throws, still works for the page", () => {
  for (const lookup of [() => undefined, () => { throw new Error("blocked"); }]) {
    const prefs = createPrefs(lookup);
    assert.deepEqual(prefs.get(), defaults);
    assert.doesNotThrow(() => prefs.set({ motion: "full" }));
    assert.equal(prefs.get().motion, "full");
  }
});

test("a value stored by hand that is broken is read as the defaults and replaced by the next set", () => {
  const storage = memoryStorage({ [storageKey]: "{broken" });
  const prefs = createPrefs(() => storage);
  assert.deepEqual(prefs.get(), defaults);
  prefs.set({ theme: "night" });
  assert.equal(JSON.parse(storage.values.get(storageKey)!).theme, "night");
});

test("the store reads storage once for its first look and tells each subscriber of every change until it leaves", () => {
  let reads = 0;
  const storage = memoryStorage();
  const prefs = createPrefs(() => ({ ...storage, getItem: (key: string) => (reads++, storage.getItem(key)) }));
  const seen: Prefs[] = [];
  const stop = prefs.subscribe((next) => seen.push(next));
  prefs.get();
  prefs.get();
  assert.equal(reads, 1);
  prefs.set({ theme: "night" });
  prefs.set({ theme: "daylight" });
  assert.deepEqual(seen.map((next) => next.theme), ["night", "daylight"]);
  stop();
  prefs.set({ theme: "system" });
  assert.equal(seen.length, 2);
});

test("applying the choices sets data-theme to dark or light, leaves it off for the system, sets data-motion likewise, and scales the text", () => {
  const root = fakeRoot();
  applyPrefs(root, defaults);
  assert.equal(root.attributes.has("data-theme"), false);
  assert.equal(root.attributes.has("data-motion"), false);
  assert.equal(root.properties.get("--text-scale"), "1");
  applyPrefs(root, { ...defaults, theme: "night", motion: "reduced", textSize: 125 });
  assert.equal(root.attributes.get("data-theme"), "dark");
  assert.equal(root.attributes.get("data-motion"), "reduced");
  assert.equal(root.properties.get("--text-scale"), "1.25");
  applyPrefs(root, { ...defaults, theme: "daylight", motion: "full", textSize: 80 });
  assert.equal(root.attributes.get("data-theme"), "light");
  assert.equal(root.attributes.get("data-motion"), "full");
  assert.equal(root.properties.get("--text-scale"), "0.8");
  applyPrefs(root, defaults);
  assert.equal(root.attributes.has("data-theme"), false);
  assert.equal(root.attributes.has("data-motion"), false);
});

test("starting applies what is stored before anything is drawn and follows every later change", () => {
  const { prefs } = memoryPrefs({ theme: "night", textSize: 150 });
  const root = fakeRoot();
  startPrefs(prefs, root, { addEventListener: () => {} });
  assert.equal(root.attributes.get("data-theme"), "dark");
  assert.equal(root.properties.get("--text-scale"), "1.5");
  prefs.set({ theme: "daylight", textSize: 100 });
  assert.equal(root.attributes.get("data-theme"), "light");
  assert.equal(root.properties.get("--text-scale"), "1");
});

test("the system's wish is followed unless the owner chose night or daylight", () => {
  assert.deepEqual([nightOn("system", true), nightOn("system", false), nightOn("night", false), nightOn("daylight", true)], [true, false, true, false]);
});

test("motion is locked only when the system asks for less and the owner has made no choice", () => {
  assert.deepEqual([motionLocked("system", true), motionLocked("reduced", true), motionLocked("full", true), motionLocked("system", false), motionLocked("reduced", false), motionLocked("full", false)], [true, false, false, false, false, false]);
});

test("the text size steps through the set and stops at both ends", () => {
  assert.equal(steppedTextSize(100, 1), 110);
  assert.equal(steppedTextSize(100, -1), 90);
  assert.equal(steppedTextSize(110, 1), 125);
  assert.equal(steppedTextSize(200, 1), 200);
  assert.equal(steppedTextSize(80, -1), 80);
  const walked = [...textSizes].map((size) => steppedTextSize(size, 1));
  assert.deepEqual(walked, [90, 100, 110, 125, 150, 175, 200, 200]);
});

function sourcesUnder(folder: URL): URL[] {
  return readdirSync(folder, { withFileTypes: true }).flatMap((entry) => {
    const at = new URL(entry.name + (entry.isDirectory() ? "/" : ""), folder);
    if (entry.isDirectory()) return sourcesUnder(at);
    return entry.name.endsWith(".ts") && !entry.name.endsWith(".test.ts") ? [at] : [];
  });
}

test("every source file except prefs.ts is free of storage and cookies, and prefs.ts is the one that uses localStorage", () => {
  const files = sourcesUnder(new URL("./", import.meta.url));
  assert.ok(files.length > 50);
  const users = files.filter((file) => /localStorage|sessionStorage|indexedDB|document\.cookie/.test(readFileSync(file, "utf8")));
  assert.deepEqual(users.map((file) => file.pathname.split("/").at(-1)), ["prefs.ts"]);
});

test("a tray choice stored before the Hire tray went is dropped", () => {
  assert.deepEqual(parsePrefs(stored({ hireTray: "open" })), defaults);
  assert.deepEqual(parsePrefs(stored({ hireTray: "closed", floorView: "list" })), { ...defaults, floorView: "list" });
});

test("the place in the host chat is a persona id and a whole number of at least zero, anything else falls back, and both are stored only when they differ", () => {
  assert.deepEqual(parsePrefs(stored({ dockPersona: "celeste", dockSeq: 12 })), { ...defaults, dockPersona: "celeste", dockSeq: 12 });
  for (const dockSeq of [-1, 1.5, "7", null, Number.MAX_VALUE]) assert.equal(parsePrefs(stored({ dockSeq })).dockSeq, 0);
  for (const dockPersona of [4, null, "x".repeat(201)]) assert.equal(parsePrefs(stored({ dockPersona })).dockPersona, "");
  const { storage, prefs } = memoryPrefs();

  prefs.set({ dockPersona: "celeste", dockSeq: 9 });
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), { dockPersona: "celeste", dockSeq: 9 });
  prefs.set({ dockPersona: "", dockSeq: 0 });
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), {});
});

test("the last time the window was seen is a whole number of milliseconds of at least zero, anything else is a first launch, and it is stored only when set", () => {
  assert.equal(parsePrefs(stored({ lastSeen: 1765800000000 })).lastSeen, 1765800000000);
  for (const lastSeen of [-1, 1.5, "7", null, Number.MAX_VALUE]) assert.equal(parsePrefs(stored({ lastSeen })).lastSeen, 0);
  const { storage, prefs } = memoryPrefs();
  prefs.set({ lastSeen: 5 });
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), { lastSeen: 5 });
  prefs.set({ lastSeen: 0 });
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), {});
});

test("the two colours are read as hex colours in lower case, anything else is the Blue preset, and Blue is never stored", () => {
  assert.deepEqual([parsePrefs(stored({ primary: "#7C5CFF", accent: "#ffb48c" })).primary, parsePrefs(stored({ primary: "#7C5CFF", accent: "#ffb48c" })).accent], ["#7c5cff", "#ffb48c"]);
  for (const bad of ["7c5cff", "#7c5", "red", 7, null, "url(x)", "#7c5cff;--x:1"]) {
    assert.equal(parsePrefs(stored({ primary: bad })).primary, blue.primary, String(bad));
    assert.equal(parsePrefs(stored({ accent: bad })).accent, blue.accent, String(bad));
  }
  const { storage, prefs } = memoryPrefs();
  prefs.set({ primary: parseHex("#236263")!, accent: parseHex("#e26d2d")! });
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), { primary: "#236263", accent: "#e26d2d" });
  prefs.set({ primary: blue.primary, accent: blue.accent });
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), {});
});

test("the root state carries every derived colour of both themes, the office's backdrop included, as a day or night property, so the theme switch stays in the stylesheet", () => {
  for (const preset of presets) {
    const state = rootState({ ...defaults, primary: preset.primary, accent: preset.accent });
    for (const theme of ["day", "night"] as const) {
      const tokens = derive(preset.primary, preset.accent, theme);
      for (const name of tokenNames) assert.equal(state.properties[`--${theme}-${cssToken[name]}`], tokens[name], `${preset.name} ${theme} ${name}`);
    }
    const backdrop = backdropOf(tintOf(preset.primary, preset.accent));
    for (const [name, colour] of backdrop) assert.equal(state.properties[name], colour, `${preset.name} ${name}`);
    assert.equal(Object.keys(state.properties).length, tokenNames.length * 2 + 1 + backdrop.length);
  }
  const root = fakeRoot();
  applyPrefs(root, { ...defaults, primary: presets[1].primary, accent: presets[1].accent });
  assert.equal(root.properties.get("--night-primary-fill"), derive(presets[1].primary, presets[1].accent, "night").primaryFill);
  assert.equal(root.properties.get("--day-bg"), derive(presets[1].primary, presets[1].accent, "day").bg);
});

test("starting keeps the root state for the next first paint, and writes it again only when it changes", () => {
  const { prefs } = memoryPrefs({ theme: "night" });
  const kept: RootState[] = [];
  startPrefs(prefs, fakeRoot(), { addEventListener: () => {} }, (state) => void kept.push(state));
  assert.equal(kept.length, 1);
  assert.equal(kept[0].attributes["data-theme"], "dark");
  prefs.set({ dockSeq: 4 });
  assert.equal(kept.length, 1, "a choice that changes nothing on the page writes nothing");
  prefs.set({ primary: presets[2].primary });
  assert.equal(kept.length, 2);
  const storage = memoryStorage();
  keepBoot(() => storage)(kept[1]);
  assert.deepEqual(JSON.parse(storage.values.get(bootKey)!), kept[1]);
  assert.doesNotThrow(() => keepBoot(() => throwingStorage)(kept[1]));
});

type EarlyRoot = { attributes: Map<string, string>; properties: Map<string, string> };

function runEarly(stored: string | null, reading: () => string | null = () => stored): EarlyRoot {
  const source = readFileSync(new URL("../public/early.js", import.meta.url), "utf8");
  const root: EarlyRoot = { attributes: new Map(), properties: new Map() };
  const documentElement = { setAttribute: (name: string, value: string) => void root.attributes.set(name, value), style: { setProperty: (name: string, value: string) => void root.properties.set(name, value) } };
  new Function("window", "document", source)({ localStorage: { getItem: (key: string) => (key === bootKey ? reading() : null) } }, { documentElement });
  return root;
}

test("the early script replays the kept root state before the stylesheet paints, and takes only theme, motion, colours and text scale", () => {
  const state = rootState({ ...defaults, theme: "daylight", motion: "reduced", textSize: 125, primary: presets[5].primary, accent: presets[5].accent });
  const root = runEarly(JSON.stringify(state));
  assert.deepEqual(Object.fromEntries(root.attributes), { "data-theme": "light", "data-motion": "reduced" });
  assert.deepEqual(Object.fromEntries(root.properties), state.properties);
  const hostile = runEarly(JSON.stringify({ attributes: { "data-theme": "x", onload: "y", "data-motion": "fast" }, properties: { "--day-bg": "red", "--x": "#000000", "--night-bg": "#000000;color:red", "--text-scale": "1;x", "--day-accent": "#ABCDEF", "--night-text": "#123456" } }));
  assert.deepEqual(Object.fromEntries(hostile.attributes), {});
  assert.deepEqual(Object.fromEntries(hostile.properties), { "--night-text": "#123456" });
  for (const broken of [null, "", "{", "7", "null", '"x"', "[]"]) assert.doesNotThrow(() => runEarly(broken), String(broken));
  assert.doesNotThrow(() =>
    runEarly(null, () => {
      throw new Error("storage is blocked");
    }),
  );
});

test("the page loads the early script as a file from its own origin, before the stylesheet, so the policy allows it and nothing flashes", () => {
  const html = readFileSync(new URL("../index.html", import.meta.url), "utf8");
  assert.ok(html.indexOf('<script src="/early.js"></script>') > 0);
  assert.ok(html.indexOf('<script src="/early.js"></script>') < html.indexOf('<link rel="stylesheet" href="/style.css">'));
});

test("the launch intro is seen once per session and a missing or failing store never blocks it", async () => {
  const { introSeen, markIntroSeen } = await import("./prefs.ts");
  const kept = new Map<string, string>();
  const store = { getItem: (key: string) => kept.get(key) ?? null, setItem: (key: string, value: string) => void kept.set(key, value) };
  assert.equal(introSeen(() => store), false);
  markIntroSeen(() => store);
  assert.equal(introSeen(() => store), true);
  const broken = () => {
    throw new Error("blocked");
  };
  assert.equal(introSeen(broken), false);
  assert.doesNotThrow(() => markIntroSeen(broken));
  assert.equal(introSeen(() => undefined), false);
});

test("the office pet is a cat by default, and None, the kind, each colour and the name are read back; anything else falls back to its own default alone", () => {
  assert.deepEqual([defaults.pet, defaults.catColour, defaults.dogColour, defaults.petName], ["cat", "orange", "golden", ""]);
  const picked = parsePrefs(stored({ pet: "none", catColour: "cream", dogColour: "spotted", petName: "Biscuit" }));
  assert.deepEqual([picked.pet, picked.catColour, picked.dogColour, picked.petName], ["none", "cream", "spotted", "Biscuit"]);
  assert.equal(parsePrefs(stored({ pet: "dog" })).pet, "dog");
  const wrong = parsePrefs(stored({ pet: "hamster", catColour: "golden", dogColour: "orange", petName: 4, theme: "night" }));
  assert.deepEqual([wrong.pet, wrong.catColour, wrong.dogColour, wrong.petName, wrong.theme], ["cat", "orange", "golden", "", "night"]);
});

test("a pet name that breaks the short text rules is not kept: too long, hidden characters, two spaces in a row, no letter or digit", () => {
  for (const name of ["x".repeat(25), "bad\u202ename", "two  spaces", "...", "\u0007bell"]) assert.equal(parsePrefs(stored({ petName: name })).petName, "", name);
  for (const name of ["Miso", "Señor Bigotes", "🐟 Fish", "x".repeat(24)]) assert.equal(parsePrefs(stored({ petName: name })).petName, name, name);
});

test("only a choice that differs from the default is written, so a cat in the default colour with no name stores nothing about the pet", () => {
  const { storage, prefs } = memoryPrefs();
  prefs.set({ pet: "cat", catColour: "orange", petName: "" });
  assert.equal(storage.getItem(storageKey) === null || !/pet|Colour/i.test(storage.getItem(storageKey)!), true);
  prefs.set({ pet: "dog", dogColour: "brown", petName: "Rex" });
  const kept = JSON.parse(storage.getItem(storageKey)!);
  assert.deepEqual([kept.pet, kept.dogColour, kept.petName, kept.catColour], ["dog", "brown", "Rex", undefined]);
});

test("the folded cards and open call lines are kept as short lists of ids, newest last, and a bad list is dropped", () => {
  const long = Array.from({ length: 130 }, (_, index) => `c${index}`);

  assert.equal(parsePrefs(JSON.stringify({ foldedCards: long })).foldedCards.length, 100);
  assert.equal(parsePrefs(JSON.stringify({ foldedCards: long })).foldedCards.at(-1), "c129");
  assert.deepEqual(parsePrefs(JSON.stringify({ openCalls: ["a", 3, "", "b"] })).openCalls, ["a", "b"]);
  assert.deepEqual(parsePrefs(JSON.stringify({ openCalls: "a" })).openCalls, []);
  assert.deepEqual(toggled(["a", "b"], "a", true), ["b", "a"]);
  assert.deepEqual(toggled(["a", "b"], "a", false), ["b"]);
});
