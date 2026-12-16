import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { lchOf, parseHex, presets, type Hex } from "./colour.ts";
import { CARDBOARD, stackColours } from "./floorstack.ts";
import { paintNameplate } from "./floornameplate.ts";
import { BACKDROP, backdropOf, blueTint, tintArt, tintOf } from "./floortint.ts";
import { showPack, type Art } from "./pack.ts";
import { contrast } from "./testing/colours.ts";
import { team } from "./testing/floorkit.ts";
import { closeupStream, figureStream, officeStream } from "./testing/officeshots.ts";
import { asContext, recordingCanvas } from "./testing/recording.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const digest = (lines: string[]): string => createHash("sha256").update(lines.join("\n")).digest("hex").slice(0, 16);
const themes = ["night", "day"] as const;
const tinted = presets.map((preset) => ({ preset, tint: tintOf(preset.primary, preset.accent), art: tintArt(showPack.art, tintOf(preset.primary, preset.accent)) }));

const today = { office: { night: "19c29f561eb24451", day: "7651daf03e001340" }, closeup: { night: "ebee426aeb77105d", day: "8d4021c433909b7c" }, figures: "bb2e579f1d4e9334" };

test("the Blue preset draws today's office call for call, with no tint and with the Blue tint", () => {
  for (const theme of themes) {
    for (const tint of [undefined, blueTint, tintOf(presets[0].primary, presets[0].accent)]) {
      assert.equal(digest(officeStream(roster, theme, tint)), today.office[theme], `office ${theme}`);
      assert.equal(digest(closeupStream(theme, tint)), today.closeup[theme], `close-up ${theme}`);
    }
  }
});

const tintedGolden: Record<string, { office: Record<"night" | "day", string>; closeup: Record<"night" | "day", string> }> = {
  violet: { office: { night: "af92705a83b31567", day: "70dd71273e26b2e5" }, closeup: { night: "5d441d5b35a6636e", day: "d9aff472ccdbb39d" } },
  purple: { office: { night: "63c4adf1dc5e8bf3", day: "7a8606a345d8910a" }, closeup: { night: "0bb42a567bf9c38f", day: "46acdd304a25bc43" } },
  black: { office: { night: "2df884b89fabe509", day: "c8b230b173cc0c9f" }, closeup: { night: "d4de39020a78d796", day: "3fa70e387c7a2132" } },
  graphite: { office: { night: "360b6fa286916834", day: "0f540b18b6024cb3" }, closeup: { night: "414a10ce3f8e87b7", day: "19aea6ae8e8939c6" } },
  laguna: { office: { night: "f2805941497c2dcf", day: "2f87cd69a4730046" }, closeup: { night: "a8abed0796a55225", day: "9d1a2f15556a3a75" } },
};

test("every other preset draws its own office and close-up, pinned call for call, night and day", () => {
  assert.deepEqual(Object.keys(tintedGolden), presets.slice(1).map((preset) => preset.id));
  for (const { preset, tint } of tinted.slice(1)) {
    for (const theme of themes) {
      const office = digest(officeStream(roster, theme, tint));
      const closeup = digest(closeupStream(theme, tint));
      assert.notEqual(office, today.office[theme], `${preset.name} ${theme} is drawn as Blue`);
      assert.equal(office, tintedGolden[preset.id].office[theme], `office ${preset.name} ${theme}`);
      assert.equal(closeup, tintedGolden[preset.id].closeup[theme], `close-up ${preset.name} ${theme}`);
    }
  }
});

test("no preset reaches a person: every figure's atlas is drawn as it is in Blue", () => {
  for (const { preset, tint } of tinted) {
    for (const theme of themes) assert.equal(digest(figureStream(roster, theme, tint)), today.figures, `${preset.name} ${theme}`);
  }
});

const hex = (colour: string): Hex => parseHex(colour) ?? assert.fail(`not a colour: ${colour}`);

function coloursOf(art: Art): string[] {
  const { palette, ground, floors, walks, shades, tables, rug } = art;
  return themes.flatMap((theme) => [...Object.values(palette[theme]), ...ground[theme], ...floors.flatMap((floor) => floor[theme]), ...walks.flatMap((walk) => [...walk[theme], walk.kerb[theme]]), ...shades.brick[theme], ...shades.navy[theme], ...tables.map((table) => table[theme]), ...rug[theme]]);
}

test("a tint keeps the lightness of every colour of the office, so light stays light and dark stays dark", () => {
  const before = coloursOf(showPack.art);
  for (const { preset, art } of tinted) {
    coloursOf(art).forEach((colour, at) => assert.ok(Math.abs(lchOf(hex(colour)).l - lchOf(hex(before[at])).l) < 0.02, `${preset.name}: ${before[at]} became ${colour}`));
  }
});

const oklab = (colour: string): [number, number, number] => {
  const { l, c, h } = lchOf(hex(colour));
  return [l, c * Math.cos((h * Math.PI) / 180), c * Math.sin((h * Math.PI) / 180)];
};

test("warm rooms stay warm in every preset: a washed floor moves only a little, and a clearly coloured one keeps its hue within 20 degrees and most of its colour", () => {
  const warm = showPack.art.floors.filter((floor) => showPack.art.wash.rooms.includes(floor.room));
  assert.ok(warm.length >= 4);
  for (const { preset, art } of tinted) {
    for (const floor of warm) {
      const after = art.floors.find((candidate) => candidate.room === floor.room)!;
      for (const theme of themes) {
        floor[theme].forEach((colour, at) => {
          const moved = Math.hypot(...oklab(colour).map((value, axis) => value - oklab(after[theme][at])[axis]));
          assert.ok(moved < 0.04, `${preset.name} ${floor.room} ${theme}: ${colour} became ${after[theme][at]}, ${moved.toFixed(3)} apart`);
          const was = lchOf(hex(colour));
          const now = lchOf(hex(after[theme][at]));
          if (was.c < 0.06) return;
          const turn = Math.abs(((now.h - was.h + 540) % 360) - 180);
          assert.ok(turn < 20 && now.c > was.c * 0.7, `${preset.name} ${floor.room} ${theme}: ${colour} became ${after[theme][at]}`);
        });
      }
    }
  }
});

test("statuses and the booths' own colours never move: the state tones, the violet, blue and green booth walls and the sparkle are the same in every preset", () => {
  for (const { preset, art } of tinted) {
    assert.deepEqual(art.tones, showPack.art.tones, preset.name);
    assert.deepEqual(art.tints, showPack.art.tints, preset.name);
    assert.deepEqual(art.sparkle, showPack.art.sparkle, preset.name);
    assert.deepEqual(art.states, showPack.art.states, preset.name);
  }
});

test("a nameplate's title stays readable in every preset and theme: at least 4.5 to 1 against its plate", () => {
  for (const { preset, tint } of tinted) {
    for (const night of [true, false]) {
      const canvas = recordingCanvas({ activeElement: null });
      paintNameplate(asContext(canvas), "Chief of Vibes", 100, 40, 200, 60, night, tint);
      const plate = canvas.calls.find((call) => call.name === "fill")!.fill as string;
      const text = canvas.calls.find((call) => call.name === "fillText")!.fill as string;
      assert.ok(contrast(text, plate) >= 4.5, `${preset.name} ${night ? "night" : "day"}: ${text} on ${plate} is ${contrast(text, plate).toFixed(2)}`);
    }
  }
});

test("the usage stack's boxes stay readable on their cardboard in every preset: every level at least 3 to 1", () => {
  for (const { preset, art } of tinted) {
    for (const [level, colour] of Object.entries(stackColours({ ...showPack, art }))) assert.ok(contrast(colour, CARDBOARD) >= 3, `${preset.name} ${level}: ${colour} is ${contrast(colour, CARDBOARD).toFixed(2)}`);
  }
});

test("the stage's backdrop in the stylesheet falls back to exactly the Blue backdrop, and Blue sets the same colours", () => {
  const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
  const fallbacks = Object.fromEntries([...css.matchAll(/var\((--(?:day|night)-stage-\d), (#[0-9a-f]{6})\)/g)].map((match) => [match[1], match[2]]));
  assert.deepEqual(fallbacks, Object.fromEntries(backdropOf(blueTint)));
  assert.deepEqual(backdropOf(blueTint).map(([, colour]) => colour), [...BACKDROP.day, ...BACKDROP.night]);
});
