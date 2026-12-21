import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { EASE_IN, EASE_OUT, MOTION, PIXEL } from "./views/motion.ts";

const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");

type Rule = { selector: string; body: string; media: string };

const squash = (text: string) => text.trim().replace(/\s+/g, " ");

function rulesIn(text: string, media = ""): Rule[] {
  const found: Rule[] = [];
  let at = 0;
  while (at < text.length) {
    const open = text.indexOf("{", at);
    if (open < 0) break;
    let depth = 0;
    let close = open;
    for (; close < text.length; close++) {
      if (text[close] === "{") depth++;
      if (text[close] === "}" && --depth === 0) break;
    }
    const selector = squash(text.slice(at, open));
    const body = text.slice(open + 1, close);
    if (selector.startsWith("@media")) found.push(...rulesIn(body, squash(selector.slice("@media".length))));
    else found.push({ selector, body: squash(body), media });
    at = close + 1;
  }
  return found;
}

const rules = rulesIn(css);
const root = rules.find((rule) => rule.selector === ":root" && rule.body.includes("--t-micro:"))!;
const keyframes = new Map(rules.filter((rule) => rule.selector.startsWith("@keyframes ")).map((rule) => [rule.selector.slice("@keyframes ".length), rule.body]));
const animated = rules.filter((rule) => !rule.selector.startsWith("@") && /\banimation:/.test(rule.body) && !/animation: none/.test(rule.body));

const NO_PREFERENCE = "(prefers-reduced-motion: no-preference)";
const FULL = ':root[data-motion="full"]';

function splitTop(value: string): string[] {
  const parts: string[] = [];
  let depth = 0;
  let start = 0;
  for (let at = 0; at < value.length; at++) {
    if (value[at] === "(") depth++;
    if (value[at] === ")") depth--;
    if (value[at] === "," && depth === 0) {
      parts.push(value.slice(start, at).trim());
      start = at + 1;
    }
  }
  return [...parts, value.slice(start).trim()];
}

const declared = (name: string): string => root.body.match(new RegExp(`${name}: ([^;]+);`))?.[1] ?? "";

type Animation = { name: string; ms: number; timing: string; count: number };

function animationsOf(rule: Rule): Animation[] {
  const value = rule.body.match(/animation: ([^;]+);/)![1];
  return splitTop(value).map((one) => {
    const [name, duration, timing, ...rest] = one.split(" ");
    const count = rest.find((word) => word !== "forwards") ?? "1";
    const token = duration.match(/^var\((--t-[a-z]+)\)$/);
    assert.ok(token !== null, `${rule.selector}: ${name} takes its duration from a --t- token, not ${duration}`);
    return { name, ms: Number.parseInt(declared(token[1]), 10), timing, count: count === "infinite" ? Infinity : Number(count) };
  });
}

test("the motion tokens in the stylesheet are the ones the page's script animates with", () => {
  const tokens = Object.fromEntries([...root.body.matchAll(/--t-([a-z]+): (\d+)ms;/g)].map((match) => [match[1], Number(match[2])]));
  assert.deepEqual(tokens, MOTION);
  assert.equal(declared("--ease-out"), EASE_OUT);
  assert.equal(declared("--ease-in"), EASE_IN);
  assert.equal(declared("--pixel"), PIXEL);
});

test("every animation's duration and easing is a token and its keyframes exist", () => {
  assert.ok(animated.length >= 40);
  for (const rule of animated)
    for (const { name, timing } of animationsOf(rule)) {
      assert.ok(keyframes.has(name), `${rule.selector}: @keyframes ${name}`);
      assert.match(timing, /^(var\(--(ease-out|ease-in|pixel|pixel-3|pixel-8)\)|ease-in-out)$/, `${rule.selector}: ${timing}`);
    }
});

test("every animation runs only where reduced motion is not asked for or the owner chose Full, and each has its twin with the same declarations", () => {
  for (const rule of animated) {
    const guarded = rule.media.startsWith(NO_PREFERENCE);
    const full = rule.selector.split(",").every((part) => part.trim().startsWith(FULL));
    assert.ok(guarded !== full, `${rule.selector} in "${rule.media}"`);
    const twinMedia = guarded ? squash(rule.media.slice(NO_PREFERENCE.length).replace(/^ and /, "")) : `${NO_PREFERENCE}${rule.media === "" ? "" : ` and ${rule.media}`}`;
    const twinSelector = guarded
      ? rule.selector
          .split(", ")
          .map((part) => `${FULL} ${part}`)
          .join(", ")
      : rule.selector
          .split(", ")
          .map((part) => part.slice(FULL.length + 1))
          .join(", ");
    assert.ok(
      animated.some((other) => other.selector === twinSelector && other.media === twinMedia && other.body === rule.body),
      `${rule.selector} in "${rule.media}" has a twin ${twinSelector} in "${twinMedia}"`,
    );
  }
});

test("nothing loops fast enough to flash: a loop cycles at least a second, a repeat at least a third of one", () => {
  for (const rule of animated)
    for (const { name, ms, count } of animationsOf(rule)) {
      if (count === Infinity) assert.ok(ms >= 1000, `${rule.selector}: ${name} loops every ${ms} ms`);
      if (count > 1) assert.ok(ms >= 333, `${rule.selector}: ${name} repeats every ${ms} ms`);
      if (count !== Infinity) assert.ok(count <= 3, `${rule.selector}: ${name} plays ${count} times`);
    }
});

test("keyframes move only what the compositor or a repaint handles, never the layout, except the dock making room for the Floor and giving it back, and the notice row opening and closing", () => {
  const allowed = new Set(["opacity", "translate", "scale", "transform", "box-shadow", "background-position", "background-color", "border-color", "--press"]);
  const layout = new Map([["dock-room", "grid-template-columns"], ["dock-room-out", "grid-template-columns"], ["notice-in", "grid-template-rows margin-block-end"], ["notice-out", "grid-template-rows margin-block-end"]]);
  assert.ok(keyframes.size >= 20);
  for (const [name, body] of keyframes)
    for (const [, property] of body.matchAll(/([\w-]+):/g)) assert.ok(allowed.has(property) || (layout.get(name) ?? "").split(" ").includes(property), `@keyframes ${name} animates ${property}`);
});

test("an owner's Reduced also quiets the dialog backdrop, and the press offset animates as a length", () => {
  const reduced = rules.find((rule) => rule.selector.includes(':root[data-motion="reduced"] *'))!;
  assert.match(reduced.selector, /:root\[data-motion="reduced"\] ::backdrop/);
  assert.ok(rules.some((rule) => rule.selector === "@property --press" && /syntax: "<length>";/.test(rule.body)));
});
