import assert from "node:assert/strict";
import { test } from "node:test";

import { presets } from "../colour.ts";
import { storageKey } from "../prefs.ts";
import { memoryPrefs } from "../testing/prefskit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createColours } from "./appearance.ts";

const page = installPage();

function open(initial: Parameters<typeof memoryPrefs>[0] = {}) {
  page.reset({});
  const { storage, prefs } = memoryPrefs(initial);
  const colours = createColours(prefs);
  const host = new TestElement("section", page.fake);
  host.append(colours.node as unknown as TestElement);
  colours.sync(prefs.get());
  prefs.subscribe(colours.sync);
  return { host, prefs, storage };
}

const checked = (input: TestElement) => (input as unknown as { checked: boolean }).checked;
const presetInputs = (host: TestElement) => host.find("input").filter((input) => input.getAttribute("name") === "preset");
const byId = (host: TestElement, id: string) => host.find("*").find((node) => node.id === id)!;
const reset = (host: TestElement) => host.find("button").find((node) => node.textContent === "Reset to Blue")!;

test("the six presets are radios named by their colours, with Blue checked and Reset off when nothing is stored", () => {
  const { host } = open();
  const inputs = presetInputs(host);
  assert.deepEqual(inputs.map((input) => input.getAttribute("value")), presets.map((preset) => preset.id));
  assert.deepEqual(inputs.filter(checked).map((input) => input.getAttribute("value")), ["blue"]);
  assert.equal((reset(host) as unknown as { disabled: boolean }).disabled, true);
  for (const label of host.find("label").filter((node) => node.getAttribute("for")?.startsWith("settings-preset-"))) {
    assert.equal(label.find("span").find((span) => span.className === "swatch")!.getAttribute("aria-hidden"), "true");
  }
});

test("choosing a preset stores both colours, checks it and says so", async () => {
  const { host, prefs, storage } = open();
  const laguna = presetInputs(host).find((input) => input.getAttribute("value") === "laguna")!;
  (laguna as unknown as { checked: boolean }).checked = true;
  laguna.fire("change");
  await page.settle();
  assert.deepEqual([prefs.get().primary, prefs.get().accent], [presets[5].primary, presets[5].accent]);
  assert.deepEqual(JSON.parse(storage.values.get(storageKey)!), { primary: presets[5].primary, accent: presets[5].accent });
  assert.equal(page.region.textContent, "Colours set to Laguna.");
  assert.equal((reset(host) as unknown as { disabled: boolean }).disabled, false);
});

test("a picker is labelled, shows its code, stores what it picks and announces only when the pick is done", async () => {
  const { host, prefs } = open();
  const primary = host.find("input").find((input) => input.id === "settings-primary")!;
  assert.equal(host.find("label").find((node) => node.getAttribute("for") === "settings-primary")!.textContent, "Primary");
  assert.equal(byId(host, "settings-primary-code").textContent, presets[0].primary);
  primary.value = "#AA3300";
  primary.fire("input");
  await page.settle();
  assert.equal(prefs.get().primary, "#aa3300");
  assert.equal(page.region.textContent, "");
  primary.fire("change");
  await page.settle();
  assert.equal(page.region.textContent, `Colours set to primary #aa3300 and accent ${presets[0].accent}.`);
  assert.deepEqual(presetInputs(host).filter(checked), [], "no preset matches your own colours");
  assert.match(byId(host, "settings-preset-hint").textContent, /Your own colours/);
});

test("Reset to Blue puts both colours back, disables itself and hands the focus to Blue", async () => {
  const { host, prefs } = open({ primary: presets[1].primary, accent: presets[1].accent });
  reset(host).fire("click");
  await page.settle();
  assert.deepEqual([prefs.get().primary, prefs.get().accent], [presets[0].primary, presets[0].accent]);
  assert.equal((reset(host) as unknown as { disabled: boolean }).disabled, true);
  assert.equal(page.fake.activeElement, presetInputs(host)[0]);
  assert.equal(page.region.textContent, "Colours set to Blue.");
});

test("the preview is hidden from assistive technology and the contrast check says it in words for both themes", () => {
  const { host } = open({ primary: presets[3].primary, accent: presets[3].accent });
  assert.equal(host.find("figure")[0].getAttribute("aria-hidden"), "true");
  const panes = host.find("div").filter((node) => node.className === "preview-pane");
  assert.equal(panes.length, 2);
  assert.equal(panes[0].style["--primary-fill"] !== undefined && panes[1].style["--bg"] !== undefined, true);
  assert.notEqual(panes[0].style["--bg"], panes[1].style["--bg"]);
  assert.match(byId(host, "settings-contrast-summary").textContent, /^Every pair is readable in Night and Daylight\. The closest is .+ at \d+\.\d to 1 where (3|4\.5) to 1 is needed\.$/);
  assert.deepEqual(host.find("h3").map((node) => node.textContent), ["Night", "Daylight"]);
  assert.equal(host.find("summary")[0].textContent, "Every pair, measured");
});
