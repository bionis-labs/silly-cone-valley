import assert from "node:assert/strict";
import { test } from "node:test";

import { pageHand, type Pointed } from "./pagehand.ts";

type Node = Pointed & { child: (tag: string, attributes?: Record<string, string>, disabled?: boolean) => Node };

function node(tag: string, attributes: Record<string, string> = {}, parentElement: Pointed | null = null, disabled = false): Node {
  const made: Node = {
    localName: tag,
    parentElement,
    disabled,
    getAttribute: (name) => attributes[name] ?? null,
    child: (childTag, childAttributes = {}, childDisabled = false) => node(childTag, childAttributes, made, childDisabled),
  };
  return made;
}

const html = node("html", { "data-hands": "on" });
const body = html.child("body");
const main = body.child("main");
const hand = (target: Pointed | null, pressed = false) => {
  const found = pageHand(target, pressed);
  return found.kind === "hand" ? found.state : found.kind;
};

test("plain page: the pointing hand, and the clicking hand while the button is down", () => {
  assert.equal(hand(main.child("p")), "point-auto");
  assert.equal(hand(main.child("p").child("span")), "point-auto");
  assert.equal(hand(html), "point-auto");
  assert.equal(hand(null), "point-auto");
  assert.equal(hand(main.child("a"), false), "point-auto", "an anchor with no address goes nowhere");
  assert.equal(hand(main.child("p"), true), "click");
});

test("anything that can be clicked gets the hovering hand, also through its icon or text, and the clicking hand while pressed", () => {
  const rail = body.child("nav", { class: "rail" });
  const clickable: [string, Pointed][] = [
    ["a rail link", rail.child("a", { href: "#/floor" })],
    ["the icon inside a rail link", rail.child("a", { href: "#/floor" }).child("svg").child("rect")],
    ["a button", main.child("button", { type: "button" })],
    ["the label of a button", main.child("button").child("span")],
    ["a disclosure", main.child("details").child("summary")],
    ["a label", main.child("label", { for: "settings-hands" })],
    ["a checkbox", main.child("input", { type: "checkbox" })],
    ["a switch", main.child("input", { type: "checkbox", role: "switch" })],
    ["a radio", main.child("input", { type: "RADIO" })],
    ["a colour picker", main.child("input", { type: "color" })],
    ["a range", main.child("input", { type: "range" })],
    ["a file picker", main.child("input", { type: "file" })],
    ["a submit input", main.child("input", { type: "submit" })],
    ["a role=button element", main.child("div", { role: "button" })],
    ["a tab", main.child("div", { role: "tab" })],
  ];
  for (const [name, target] of clickable) {
    assert.equal(hand(target), "hover-pointer", name);
    assert.equal(hand(target, true), "click", `${name}, pressed`);
  }
});

const markOf = (target: Pointed | null, pressed = false, corner = false) => {
  const found = pageHand(target, pressed, corner);
  return found.kind === "hand" ? found.mark : found.kind;
};

test("text fields and text areas keep the pointing hand and add an I-beam at the fingertip, pressed or not", () => {
  const form = main.child("form");
  const text: [string, Pointed][] = [
    ["an input with no type", form.child("input")],
    ["a text input", form.child("input", { type: "text" })],
    ["a search box", form.child("input", { type: "search" })],
    ["an email field", form.child("input", { type: "email" })],
    ["a password field", form.child("input", { type: "password" })],
    ["a number field", form.child("input", { type: "number" })],
    ["a date field", form.child("input", { type: "date" })],
    ["a text area", form.child("textarea")],
    ["an editable block", form.child("div", { contenteditable: "true" })],
    ["a plain-text editable block", form.child("div", { contenteditable: "plaintext-only" })],
    ["a text field inside a label", form.child("label").child("input", { type: "text" })],
  ];
  for (const [name, target] of text) {
    assert.equal(hand(target), "hover-pointer", name);
    assert.equal(markOf(target), "ibeam", name);
    assert.equal(hand(target, true), "hover-pointer", `${name}, pressed`);
    assert.equal(markOf(target, true), "ibeam", `${name}, pressed`);
  }
  assert.equal(markOf(form.child("div", { contenteditable: "false" })), "none");
});

test("a select is clickable and every other hand carries a dot where the fingertip points", () => {
  const form = main.child("form");
  assert.equal(hand(form.child("select")), "hover-pointer");
  assert.equal(hand(form.child("select").child("option")), "hover-pointer");
  assert.equal(hand(form.child("select"), true), "click");
  for (const target of [form.child("select"), main.child("button"), main.child("a", { href: "#" })]) assert.equal(markOf(target), "dot");
  for (const target of [main.child("p"), html, null]) assert.equal(markOf(target), "none");
  assert.equal(markOf(main.child("button"), true), "none");
});

test("the corner of a resizable text area is an open hand, a grabbing hand while pressed, with a dot", () => {
  const area = main.child("form").child("textarea");
  assert.equal(hand(area), "hover-pointer");
  assert.equal(pageHand(area, false, true).kind, "hand");
  const open = pageHand(area, false, true);
  const grabbing = pageHand(area, true, true);
  assert.deepEqual([open, grabbing], [{ kind: "hand", state: "hand-open", mark: "dot" }, { kind: "hand", state: "grab", mark: "dot" }]);
});

test("a disabled control or aria-disabled keeps the plain hand with a dot, through its own text too, and never the clicking hand", () => {
  for (const target of [main.child("button", {}, true), main.child("button", {}, true).child("span"), main.child("input", { type: "checkbox" }, true), main.child("button", { "aria-disabled": "true" }), main.child("a", { href: "#", "aria-disabled": "true" }), main.child("textarea", {}, true)]) {
    assert.equal(hand(target), "point-auto");
    assert.equal(hand(target, true), "point-auto");
    assert.equal(markOf(target), "none");
  }
  assert.equal(hand(main.child("button", { "aria-disabled": "false" })), "hover-pointer");
  assert.equal(hand(main.child("div", {}, true)), "point-auto", "only a form control can be disabled");
});

test("the Floor's map draws its own hand while it is on, and the page's hand takes over when it is off", () => {
  const stage = main.child("div", { class: "floor-stage", "data-hand": "on" });
  assert.equal(hand(stage), "own");
  assert.equal(hand(stage.child("button", { class: "floor-tag" })), "own");
  assert.equal(hand(stage.child("canvas"), true), "own");
  const off = main.child("div", { class: "floor-stage", "data-hand": "off" });
  assert.equal(hand(off.child("button")), "hover-pointer");
  assert.equal(hand(off.child("canvas")), "point-auto");
});

test("when the Map names a pose the page draws that hand, so it is never cut at the Map's edge, and an unknown pose leaves the hand to the Map", () => {
  const stage = main.child("div", { class: "floor-stage", "data-hand": "on", "data-hand-state": "hover-pointer" });
  assert.equal(hand(stage), "hover-pointer");
  assert.equal(hand(stage.child("canvas")), "hover-pointer");
  const odd = main.child("div", { class: "floor-stage", "data-hand": "on", "data-hand-state": "wave" });
  assert.equal(hand(odd), "own");
});

test("while a Board card is dragged the hand grabs, over anything", () => {
  const dragging = html.child("body", { "data-board-dragging": "" });
  assert.equal(hand(dragging.child("main").child("button")), "grab");
  assert.equal(hand(dragging.child("main").child("p"), true), "grab");
  assert.equal(hand(dragging), "grab");
});

test("over a framed preview the system cursor is back, because the page no longer hears the mouse in there", () => {
  const panel = body.child("dialog").child("div");
  assert.equal(hand(panel.child("iframe")), "system");
  assert.equal(hand(panel.child("iframe"), true), "system");
  assert.equal(hand(panel), "point-auto");
});

test("a strip that pans by dragging shows the open hand, and the grabbing hand while pressed", () => {
  const strip = main.child("div", { "data-pan": "" });
  assert.equal(hand(strip), "hand-open");
  assert.equal(hand(strip.child("span"), false), "hand-open");
  assert.equal(hand(strip.child("span"), true), "grab");
});

test("on the Map the pointing hand carries the fingertip dot like everywhere else, and the other poses stay plain", () => {
  const stage = main.child("div", { class: "floor-stage", "data-hand": "on", "data-hand-state": "hover-pointer" });
  assert.deepEqual(pageHand(stage, false), { kind: "hand", state: "hover-pointer", mark: "dot" });
  for (const state of ["point-auto", "click", "grab", "hand-open"]) {
    const other = main.child("div", { class: "floor-stage", "data-hand": "on", "data-hand-state": state });
    assert.deepEqual(pageHand(other, false), { kind: "hand", state, mark: "none" });
  }
});
