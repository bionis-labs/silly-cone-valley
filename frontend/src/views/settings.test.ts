import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { createPrefs, floorViews, motions, storageKey, themes } from "../prefs.ts";
import { listPreference, listPreferred, motionChoices, textSizeAnnouncement, themeChoices, viewChoices } from "../settingsmodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { engineSettings, notifySnapshot } from "../testing/settingskit.ts";
import { memoryPrefs, throwingStorage } from "../testing/prefskit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountSettings } from "./settings.ts";

const page = installPage();
const { fake, region } = page;

function loadedStore(): Store {
  const store = new Store();
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  return store;
}

function open(initial: Parameters<typeof memoryPrefs>[0] = {}) {
  page.reset({ "/api/v1/snapshot/settings": () => ({ status: 200, body: engineSettings }), "/api/v1/snapshot/notify": () => ({ status: 200, body: notifySnapshot() }) });
  const { storage, prefs } = memoryPrefs(initial);
  const host = new TestElement("section", fake);
  const store = loadedStore();
  const stop = mountSettings(host as unknown as HTMLElement, store, prefs);
  return { host, stop, storage, prefs, store };
}

const radios = (host: TestElement, name: string) => host.find("input").filter((input) => input.getAttribute("name") === name);
const radio = (host: TestElement, name: string, value: string) => radios(host, name).find((input) => input.getAttribute("value") === value)!;
const choose = (host: TestElement, name: string, value: string) => {
  const input = radio(host, name, value);
  (input as unknown as { checked: boolean }).checked = true;
  input.fire("change");
};
const checkedOf = (input: TestElement) => (input as unknown as { checked: boolean }).checked;
const checkedValue = (host: TestElement, name: string) => radios(host, name).find(checkedOf)?.getAttribute("value");
const box = (host: TestElement, id: string) => host.find("input").find((input) => input.id === id)!;
const toggle = (host: TestElement, id: string, on: boolean) => {
  const input = box(host, id);
  (input as unknown as { checked: boolean }).checked = on;
  input.fire("change");
};
const button = (host: TestElement, label: string) => host.find("button").find((node) => node.textContent === label)!;
const isDisabled = (node: TestElement) => (node as unknown as { disabled: boolean }).disabled === true;
const petFieldsets = (host: TestElement) => host.find("div").filter((node) => node.id === "settings-pet").flatMap((node) => node.find("fieldset"));
const sizeText = (host: TestElement) => host.find("span").find((node) => node.id === "settings-text-size-value")!.textContent;

test("the page has one heading and twelve sections, the browser's first and the engine's after, each with its own heading and a link in the section list", () => {
  const { host } = open();
  assert.deepEqual(host.find("h1").map((node) => node.textContent), ["Settings"]);
  assert.equal(host.find("h1")[0].getAttribute("tabindex"), "-1", "main.ts focuses it on every visit");
  const order = ["Appearance", "Floor", "Keyboard", "Accessibility", "Notifications", "Lane", "Weather", "GitHub", "Phone", "Engine", "Projects", "Footprint"];
  assert.deepEqual(host.find("h2").map((node) => node.textContent), order);
  const nav = host.find("nav")[0];
  assert.equal(nav.getAttribute("aria-label"), "Settings sections");
  assert.deepEqual(nav.find("p").map((node) => node.textContent), ["This browser", "Kept by the engine"]);
  assert.deepEqual(nav.find("a").map((node) => node.textContent), order);
  assert.deepEqual(nav.find("a").map((node) => node.getAttribute("data-section")), host.find("h2").map((node) => node.id));
  for (const section of host.find("section").filter((node) => node !== host)) {
    const heading = section.find("h2")[0];
    assert.equal(section.getAttribute("aria-labelledby"), heading.id);
  }
});

test("every choice of a group is a real radio input inside a fieldset with a legend, sharing one name, each in a label that names it", () => {
  const { host } = open();
  const groups = host.find("fieldset").filter((group) => !petFieldsets(host).includes(group));
  assert.deepEqual(groups.map((group) => group.find("legend")[0].textContent), ["Theme", "Colours", "Motion", "Open the Floor as"]);
  for (const group of groups) {
    const inputs = group.find("input");
    assert.ok(inputs.every((input) => input.getAttribute("type") === "radio"));
    assert.equal(new Set(inputs.map((input) => input.getAttribute("name"))).size, 1);
    assert.equal(new Set(inputs.map((input) => input.id)).size, inputs.length);
    const labels = group.find("label");
    assert.equal(labels.length, inputs.length);
    for (const label of labels) assert.ok(label.contains(host.find("input").find((input) => input.id === label.getAttribute("for"))!));
  }
  assert.deepEqual(groups.map((group) => group.find("label").map((label) => label.textContent)), [["Match system", "Night", "Daylight"], ["Blue", "Violet", "Purple", "Plain black", "Graphite", "Laguna"], ["Match system", "Reduced", "Full"], ["Automatic", "Map", "List"]]);
});

test("each checkbox is a switch with a label that names it", () => {
  const { host } = open();
  for (const id of ["settings-shortcuts", "settings-prefer-list", "settings-hands"]) {
    const input = box(host, id);
    assert.equal(input.getAttribute("type"), "checkbox");
    assert.equal(input.getAttribute("role"), "switch");
    assert.ok(host.find("label").some((node) => node.getAttribute("for") === id));
  }
  assert.equal(host.find("label").find((node) => node.getAttribute("for") === "settings-shortcuts")!.textContent, "Use single-key shortcuts");
  assert.equal(host.find("label").find((node) => node.getAttribute("for") === "settings-prefer-list")!.textContent, "Prefer the list view of the Floor");
  assert.equal(host.find("label").find((node) => node.getAttribute("for") === "settings-hands")!.textContent, "Hand cursors");
});

test("with nothing stored the page shows the defaults", () => {
  const { host } = open();
  assert.equal(checkedValue(host, "floor-view"), "automatic");
  assert.equal(checkedValue(host, "theme"), "system");
  assert.equal(checkedValue(host, "motion"), "system");
  assert.equal(checkedOf(box(host, "settings-shortcuts")), true);
  assert.equal(checkedOf(box(host, "settings-prefer-list")), false);
  assert.equal(sizeText(host), "100%");
});

test("the page shows what is stored", () => {
  const { host } = open({ theme: "night", motion: "full", textSize: 150, shortcuts: false, floorView: "list" });
  assert.equal(checkedValue(host, "theme"), "night");
  assert.equal(checkedValue(host, "motion"), "full");
  assert.equal(checkedValue(host, "floor-view"), "list");
  assert.equal(checkedOf(box(host, "settings-shortcuts")), false);
  assert.equal(checkedOf(box(host, "settings-prefer-list")), true);
  assert.equal(sizeText(host), "150%");
});

test("choosing a theme or a motion setting stores it at once and the group follows", () => {
  const { host, prefs, storage } = open();
  choose(host, "theme", "night");
  choose(host, "motion", "reduced");
  assert.deepEqual([prefs.get().theme, prefs.get().motion], ["night", "reduced"]);
  assert.equal(checkedValue(host, "theme"), "night");
  assert.equal(checkedValue(host, "motion"), "reduced");
  assert.equal(JSON.parse(storage.values.get(storageKey)!).theme, "night");
  choose(host, "theme", "daylight");
  assert.equal(prefs.get().theme, "daylight");
  assert.equal(radios(host, "theme").filter(checkedOf).length, 1);
});

test("the default view and Prefer the list view are one stored choice: each shows what the other sets", () => {
  const { host, prefs, storage } = open();
  toggle(host, "settings-prefer-list", true);
  assert.equal(prefs.get().floorView, "list");
  assert.equal(checkedValue(host, "floor-view"), "list");
  choose(host, "floor-view", "map");
  assert.equal(checkedOf(box(host, "settings-prefer-list")), false);
  choose(host, "floor-view", "list");
  assert.equal(checkedOf(box(host, "settings-prefer-list")), true);
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), { floorView: "list" }, "stored once, under one name");
  toggle(host, "settings-prefer-list", false);
  assert.equal(prefs.get().floorView, "automatic");
  assert.equal(checkedValue(host, "floor-view"), "automatic");
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), {}, "back to the default stores nothing");
});

test("Hand cursors sits under Appearance, since it is for every page, starts on, and stores off and on", () => {
  const { host, prefs, storage } = open();
  const section = (id: string) => host.find("section").find((candidate) => candidate.getAttribute("aria-labelledby") === id)!;
  assert.ok(section("settings-appearance").contains(box(host, "settings-hands")));
  assert.equal(section("settings-floor").contains(box(host, "settings-hands")), false);
  assert.equal(checkedOf(box(host, "settings-hands")), true);
  toggle(host, "settings-hands", false);
  assert.equal(prefs.get().hands, false);
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), { hands: false });
  toggle(host, "settings-hands", true);
  assert.equal(prefs.get().hands, true);
  assert.equal(checkedOf(open({ hands: false }).host.find("input").find((input) => input.id === "settings-hands")!), false);
});

test("the shortcuts switch stores on or off", () => {
  const { host, prefs } = open();
  toggle(host, "settings-shortcuts", false);
  assert.equal(prefs.get().shortcuts, false);
  toggle(host, "settings-shortcuts", true);
  assert.equal(prefs.get().shortcuts, true);
});

test("text size steps up and down through the set, shows the percentage, and Reset goes back to 100", () => {
  const { host, prefs } = open();
  assert.equal(isDisabled(button(host, "Reset text size")), true);
  button(host, "Make text larger").fire("click");
  assert.equal(prefs.get().textSize, 110);
  assert.equal(sizeText(host), "110%");
  assert.equal(isDisabled(button(host, "Reset text size")), false);
  button(host, "Make text smaller").fire("click");
  button(host, "Make text smaller").fire("click");
  assert.equal(prefs.get().textSize, 90);
  button(host, "Reset text size").fire("click");
  assert.equal(prefs.get().textSize, 100);
  assert.equal(sizeText(host), "100%");
});

test("the size buttons stop at 80 and 200, are disabled there, and hand the focus to a button that still works", () => {
  const { host, prefs } = open({ textSize: 175 });
  const larger = button(host, "Make text larger");
  larger.focus();
  larger.fire("click");
  assert.equal(prefs.get().textSize, 200);
  assert.equal(isDisabled(larger), true);
  assert.equal(fake.activeElement, button(host, "Make text smaller"));
  const low = open({ textSize: 90 });
  const smaller = button(low.host, "Make text smaller");
  smaller.focus();
  smaller.fire("click");
  assert.equal(low.prefs.get().textSize, 80);
  assert.equal(isDisabled(smaller), true);
  assert.equal(fake.activeElement, button(low.host, "Make text larger"));
});

test("Reset hands the focus on when it disables itself", () => {
  const { host } = open({ textSize: 110 });
  const reset = button(host, "Reset text size");
  reset.focus();
  reset.fire("click");
  assert.equal(isDisabled(reset), true);
  assert.equal(fake.activeElement, button(host, "Make text larger"));
});

test("a text size change is announced in words, once", async () => {
  const { host } = open();
  button(host, "Make text larger").fire("click");
  await page.settle();
  assert.equal(region.textContent, "Text size is 110%.");
  assert.equal(textSizeAnnouncement(125), "Text size is 125%.");
});

test("the page works with storage that throws: it renders the defaults, and a choice holds for the page", () => {
  page.reset({});
  const prefs = createPrefs(() => throwingStorage);
  const host = new TestElement("section", fake);
  assert.doesNotThrow(() => mountSettings(host as unknown as HTMLElement, loadedStore(), prefs));
  assert.equal(checkedValue(host, "theme"), "system");
  assert.doesNotThrow(() => choose(host, "theme", "night"));
  assert.equal(checkedValue(host, "theme"), "night");
  assert.doesNotThrow(() => button(host, "Make text larger").fire("click"));
  assert.equal(sizeText(host), "110%");
});

test("the page works with no storage at all", () => {
  page.reset({});
  const prefs = createPrefs(() => undefined);
  const host = new TestElement("section", fake);
  mountSettings(host as unknown as HTMLElement, loadedStore(), prefs);
  toggle(host, "settings-shortcuts", false);
  assert.equal(prefs.get().shortcuts, false);
});

test("leaving the page stops it following the preferences", () => {
  const { host, stop, prefs } = open();
  stop();
  prefs.set({ theme: "night" });
  assert.equal(checkedValue(host, "theme"), "system");
});

test("the words are plain: sentence case labels, no exclamation marks, no money, and buttons start with a verb", () => {
  const { host } = open();
  const words = host.textContent;
  assert.doesNotMatch(words, /!/);
  assert.doesNotMatch(words, /\$|dollar|price|cost|cap\b|budget/i);
  assert.deepEqual(host.find("button").filter((node) => !node.hidden).map((node) => node.textContent), ["Reset to Blue", "Make text smaller", "Make text larger", "Reset text size", "Check again", "Pause new runs", "Save", "Turn off", "Pair a phone"]);
  for (const label of [...host.find("label"), ...host.find("legend"), ...host.find("h2")]) assert.match(label.textContent.replace(/(?<=.)Floor/, "floor").replace("GitHub", "Github"), /^[A-Z][^A-Z]*$/, label.textContent);
});

test("the choice lists name exactly the stored sets", () => {
  assert.deepEqual(themeChoices.map((choice) => choice.value), [...themes]);
  assert.deepEqual(motionChoices.map((choice) => choice.value), [...motions]);
  assert.deepEqual(viewChoices.map((choice) => choice.value), [...floorViews]);
  assert.equal(listPreferred({ theme: "system", motion: "system", textSize: 100, shortcuts: true, floorView: "list" }), true);
  assert.equal(listPreference(true), "list");
  assert.equal(listPreference(false), "automatic");
});

test("the three size buttons are described by the current size, so a screen reader hears it with each name", () => {
  const { host } = open();
  for (const label of ["Make text smaller", "Make text larger", "Reset text size"]) assert.equal(button(host, label).getAttribute("aria-describedby"), "settings-text-size-value", label);
  assert.ok(host.find("span").some((node) => node.id === "settings-text-size-value"));
});

test("the page writes no markup and keeps storage to the preferences module", () => {
  const source = readFileSync(new URL("./settings.ts", import.meta.url), "utf8");
  for (const forbidden of [/innerHTML/, /outerHTML/, /insertAdjacentHTML/, /localStorage/, /\bfetch\b/]) assert.doesNotMatch(source, forbidden);
});

const valueOf = (node: TestElement | null) => (node as unknown as { value: string }).value;

test("a section link scrolls its heading to the top, smoothly unless motion is off, and keeps the link marked", () => {
  for (const [motion, behavior] of [["full", "smooth"], ["reduced", "auto"]] as const) {
    const { host, stop } = open({ motion });
    page.body.append(host);
    const heading = host.find("h2").find((node) => node.id === "settings-floor")!;
    const scrolls: unknown[] = [];
    (heading as unknown as { scrollIntoView: (options: unknown) => void }).scrollIntoView = (options) => void scrolls.push(options);
    const link = host.find("nav")[0].find("a").find((node) => node.getAttribute("data-section") === "settings-floor")!;
    link.fire("click");
    assert.deepEqual(scrolls, [{ block: "start", behavior }]);
    assert.equal(link.getAttribute("aria-current"), "true");
    stop();
  }
});

const pushWire = (edit: Record<string, unknown> = {}) => ({ enabled: false, project_id: "", has_key: false, phones: 0, settings: null, ...edit });
const readyWire = (edit: Record<string, unknown> = {}) => pushWire({ enabled: true, project_id: "demo-project", has_key: true, phones: 2, settings: { project_id: "demo-project", app_id: "1:1:android:a", api_key: "k", sender_id: "1" }, ...edit });
const refusal = (status: number, message: string) => ({ status, body: { error: { code: "conflict", message } } });
const fakeFile = (text: string, size = text.length) => {
  const reads = { count: 0 };
  return { file: { size, text: async () => (reads.count++, text) }, reads };
};

function openPush(wire: unknown, command: () => { status: number; body: unknown } = () => ({ status: 200, body: { accepted: true, result: wire } })) {
  page.reset({
    "/api/v1/snapshot/settings": () => ({ status: 200, body: engineSettings }),
    "/api/v1/snapshot/notify": () => ({ status: 200, body: notifySnapshot() }),
    "/api/v1/snapshot/push": () => ({ status: 200, body: wire }),
    "/api/v1/commands": command,
  });
  const { prefs } = memoryPrefs({});
  const host = new TestElement("section", fake);
  const store = loadedStore();
  store.setCapabilities(["snapshot.push"]);
  const stop = mountSettings(host as unknown as HTMLElement, store, prefs);
  return { host, stop };
}

const pushSwitch = (host: TestElement) => box(host, "settings-push-enabled");
const picker = (host: TestElement, id: string) => host.find("input").find((input) => input.id === id)!;
const choosing = async (host: TestElement, id: string, file: unknown) => {
  const input = picker(host, id);
  (input as unknown as { files: unknown[] }).files = [file];
  input.value = "C:\\fakepath\\chosen.json";
  input.fire("change");
  await page.settle();
};
const pushCommands = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });
const alertTexts = (host: TestElement) => host.find("p").filter((node) => node.getAttribute("role") === "alert" && !node.hidden).map((node) => node.textContent);

test("settings shows the Push to phone switch off by default", async () => {
  const { host, stop } = openPush(pushWire());
  await page.settle();
  const input = pushSwitch(host);
  assert.equal(input.getAttribute("type"), "checkbox");
  assert.equal(input.getAttribute("role"), "switch");
  assert.equal(checkedOf(input), false);
  assert.equal(host.find("label").find((node) => node.getAttribute("for") === "settings-push-enabled")!.textContent, "Push to phone");
  assert.deepEqual(pushCommands(), []);
  stop();
});

test("the Push to phone switch sits in the Notifications section and is absent from an engine that cannot push", async () => {
  const { host, stop } = openPush(pushWire());
  const notifications = host.find("section").find((node) => node.getAttribute("aria-labelledby") === "settings-notifications")!;
  assert.ok(notifications.contains(pushSwitch(host)));
  stop();
  page.reset({ "/api/v1/snapshot/settings": () => ({ status: 200, body: engineSettings }), "/api/v1/snapshot/notify": () => ({ status: 200, body: notifySnapshot() }) });
  const bare = new TestElement("section", fake);
  const stopBare = mountSettings(bare as unknown as HTMLElement, loadedStore(), memoryPrefs({}).prefs);
  await page.settle();
  assert.equal(bare.find("input").some((node) => node.id === "settings-push-enabled"), false);
  assert.deepEqual(pushCommands(), []);
  stopBare();
});

test("turning the switch on sends push.set and follows the engine's answer", async () => {
  const { host, stop } = openPush(readyWire());
  await page.settle();
  (pushSwitch(host) as unknown as { checked: boolean }).checked = true;
  pushSwitch(host).fire("change");
  await page.settle();
  assert.deepEqual(pushCommands(), [{ type: "push.set", payload: { enabled: true } }]);
  assert.equal(checkedOf(pushSwitch(host)), true);
  stop();
});

test("a refused switch goes back off and shows the engine's sentence beside it", async () => {
  const sentence = "Add the service account key and the app settings first.";
  const { host, stop } = openPush(pushWire(), () => refusal(409, sentence));
  await page.settle();
  (pushSwitch(host) as unknown as { checked: boolean }).checked = true;
  pushSwitch(host).fire("change");
  await page.settle();
  assert.equal(checkedOf(pushSwitch(host)), false);
  assert.deepEqual(alertTexts(host), [sentence]);
  stop();
});

test("choosing the service-account file sends push.set_service_account with its text", async () => {
  const text = '{"type":"service_account","project_id":"demo-project"}';
  const { host, stop } = openPush(pushWire({ project_id: "demo-project", has_key: true }));
  await page.settle();
  await choosing(host, "settings-push-key", fakeFile(text).file);
  assert.deepEqual(pushCommands(), [{ type: "push.set_service_account", payload: { json: text } }]);
  assert.equal(button(host, "Choose service account").getAttribute("type"), "button");
  stop();
});

test("choosing google-services.json sends push.set_settings with its text", async () => {
  const text = '{"project_info":{"project_id":"demo-project"}}';
  const { host, stop } = openPush(pushWire());
  await page.settle();
  await choosing(host, "settings-push-settings", fakeFile(text).file);
  assert.deepEqual(pushCommands(), [{ type: "push.set_settings", payload: { json: text } }]);
  assert.ok(button(host, "Choose google-services.json"));
  stop();
});

test("a refused file shows the engine's sentence beside its picker and nowhere else", async () => {
  const sentence = "That file is not a Firebase service account key.";
  const { host, stop } = openPush(pushWire(), () => refusal(409, sentence));
  await page.settle();
  await choosing(host, "settings-push-key", fakeFile("not json").file);
  const problem = host.find("p").find((node) => node.id === "settings-push-key-problem")!;
  assert.equal(problem.textContent, sentence);
  assert.equal(problem.hidden, false);
  assert.equal(problem.getAttribute("role"), "alert");
  assert.equal(button(host, "Choose service account").getAttribute("aria-describedby"), "settings-push-key-problem");
  assert.equal(host.find("p").find((node) => node.id === "settings-push-settings-problem")!.hidden, true);
  stop();
});

test("the key file's text goes only into the command: not the page, not an attribute, not an error", async () => {
  const secret = "-----BEGIN PRIVATE KEY-----SECRETBODY-----END PRIVATE KEY-----";
  const text = JSON.stringify({ type: "service_account", private_key: secret });
  const { host, stop } = openPush(pushWire(), () => refusal(409, "That file is not a Firebase service account key."));
  await page.settle();
  await choosing(host, "settings-push-key", fakeFile(text).file);
  const everything = JSON.stringify(host, (key, value) => (key === "parent" ? undefined : value instanceof Map ? Object.fromEntries(value) : value));
  assert.equal(everything.includes("SECRETBODY"), false);
  assert.equal(picker(host, "settings-push-key").value, "");
  stop();
});

test("files over 64 KiB are not read", async () => {
  const { host, stop } = openPush(pushWire());
  await page.settle();
  const big = fakeFile("{}", 64 * 1024 + 1);
  await choosing(host, "settings-push-key", big.file);
  assert.equal(big.reads.count, 0);
  assert.deepEqual(pushCommands(), []);
  const problem = host.find("p").find((node) => node.id === "settings-push-key-problem")!;
  assert.equal(problem.textContent, "That file is over 64 KiB.");
  assert.equal(problem.hidden, false);
  const exact = fakeFile("{}", 64 * 1024);
  await choosing(host, "settings-push-settings", exact.file);
  assert.equal(exact.reads.count, 1);
  stop();
});

test("a file the page cannot read says so without the system's wording", async () => {
  const { host, stop } = openPush(pushWire());
  await page.settle();
  await choosing(host, "settings-push-key", { size: 10, text: async () => Promise.reject(new Error("/Users/someone/secret.json is gone")) });
  const problem = host.find("p").find((node) => node.id === "settings-push-key-problem")!;
  assert.equal(problem.textContent, "That file could not be read.");
  assert.deepEqual(pushCommands(), []);
  stop();
});

test("the rows are label and number only", async () => {
  const { host, stop } = openPush(readyWire());
  await page.settle();
  const facts = host.find("dl").find((node) => node.getAttribute("aria-label") === "Push to phone")!;
  assert.deepEqual(facts.find("dt").map((node) => node.textContent), ["Project", "Key", "Phones"]);
  assert.deepEqual(facts.find("dd").map((node) => node.textContent), ["demo-project", "Saved", "2"]);
  for (const node of facts.find("dd")) assert.ok(node.textContent.split(" ").length === 1);
  stop();
});

test("Send a test push sends push.test and shows how many phones got it", async () => {
  const { host, stop } = openPush(readyWire(), () => ({ status: 200, body: { accepted: true, result: { sent: 2 } } }));
  await page.settle();
  button(host, "Send a test push").fire("click");
  await page.settle();
  assert.deepEqual(pushCommands(), [{ type: "push.test", payload: {} }]);
  const result = host.find("p").find((node) => node.id === "settings-push-test-result")!;
  assert.equal(result.textContent, "Sent to 2 phones.");
  assert.equal(result.getAttribute("role"), "status");
  stop();
});

test("a test push says one phone in the singular and shows the engine's sentence when it is refused", async () => {
  const one = openPush(readyWire(), () => ({ status: 200, body: { accepted: true, result: { sent: 1 } } }));
  await page.settle();
  button(one.host, "Send a test push").fire("click");
  await page.settle();
  assert.equal(one.host.find("p").find((node) => node.id === "settings-push-test-result")!.textContent, "Sent to 1 phone.");
  one.stop();
  const refused = openPush(readyWire(), () => refusal(409, "Firebase did not accept the push."));
  await page.settle();
  button(refused.host, "Send a test push").fire("click");
  await page.settle();
  assert.deepEqual(alertTexts(refused.host), ["Firebase did not accept the push."]);
  refused.stop();
});

test("the test button waits until push is on with a key and settings", async () => {
  const off = openPush(pushWire());
  await page.settle();
  assert.equal(isDisabled(button(off.host, "Send a test push")), true);
  off.stop();
  const ready = openPush(readyWire());
  await page.settle();
  assert.equal(isDisabled(button(ready.host, "Send a test push")), false);
  ready.stop();
});

test("the switch comes alive when the engine's capabilities arrive after the page was mounted", async () => {
  page.reset({
    "/api/v1/snapshot/settings": () => ({ status: 200, body: engineSettings }),
    "/api/v1/snapshot/notify": () => ({ status: 200, body: notifySnapshot() }),
    "/api/v1/snapshot/push": () => ({ status: 200, body: readyWire() }),
  });
  const host = new TestElement("section", fake);
  const store = loadedStore();
  const stop = mountSettings(host as unknown as HTMLElement, store, memoryPrefs({}).prefs);
  await page.settle();
  assert.equal(host.find("input").some((node) => node.id === "settings-push-enabled"), false);
  store.setCapabilities(["snapshot.push"]);
  await page.settle();
  assert.equal(isDisabled(pushSwitch(host)), false);
  assert.equal(checkedOf(pushSwitch(host)), true);
  assert.deepEqual(host.find("dl").find((node) => node.getAttribute("aria-label") === "Push to phone")!.find("dd").map((node) => node.textContent), ["demo-project", "Saved", "2"]);
  assert.equal(isDisabled(button(host, "Send a test push")), false);
  stop();
});
