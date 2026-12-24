import { HAND_STATES, type HandState } from "./floorhand.ts";

export type Pointed = { readonly localName: string; getAttribute: (name: string) => string | null; readonly parentElement: Pointed | null; readonly disabled?: boolean };

export type Mark = "dot" | "ibeam" | "none";

export type PageHand = { kind: "hand"; state: HandState; mark: Mark } | { kind: "own" } | { kind: "system" };

type Spot = "plain" | "clickable" | "text" | "inert";

const clickInputs = new Set(["checkbox", "radio", "button", "submit", "reset", "color", "file", "image", "range"]);
const clickRoles = new Set(["button", "link", "tab", "menuitem", "menuitemcheckbox", "menuitemradio", "option", "switch", "checkbox", "radio"]);
const disableable = new Set(["button", "input", "select", "textarea", "fieldset"]);

const editable = (node: Pointed): boolean => ["", "true", "plaintext-only"].includes(node.getAttribute("contenteditable") ?? "false");

function spotOf(node: Pointed): Spot | null {
  const tag = node.localName;
  if (node.getAttribute("data-comment-line") !== null) return "plain";
  if ((disableable.has(tag) && node.disabled === true) || node.getAttribute("aria-disabled") === "true") return "inert";
  if (tag === "textarea" || editable(node)) return "text";
  if (tag === "input" && !clickInputs.has((node.getAttribute("type") ?? "text").toLowerCase())) return "text";
  if (tag === "select" || tag === "button" || tag === "summary" || tag === "label" || tag === "input" || (tag === "a" && node.getAttribute("href") !== null)) return "clickable";
  return clickRoles.has(node.getAttribute("role") ?? "") ? "clickable" : null;
}

export function pageHand(target: Pointed | null, pressed: boolean, corner = false): PageHand {
  if (target?.localName === "iframe") return { kind: "system" };
  let spot: Spot | null = null;
  for (let node = target; node !== null; node = node.parentElement) {
    if (node.getAttribute("data-hand") === "on") {
      const state = HAND_STATES.find((known) => known === node.getAttribute("data-hand-state"));
      return state === undefined ? { kind: "own" } : { kind: "hand", state, mark: state === "hover-pointer" ? "dot" : "none" };
    }
    if (node.getAttribute("data-pan") !== null) return { kind: "hand", state: pressed ? "grab" : "hand-open", mark: "dot" };
    if (node.getAttribute("data-board-dragging") !== null) return { kind: "hand", state: "grab", mark: "none" };
    spot ??= spotOf(node);
  }
  if (corner) return { kind: "hand", state: pressed ? "grab" : "hand-open", mark: "dot" };
  if (spot === "text") return { kind: "hand", state: "hover-pointer", mark: "ibeam" };
  if (pressed && spot !== "inert") return { kind: "hand", state: "click", mark: "none" };
  return spot === "clickable" ? { kind: "hand", state: "hover-pointer", mark: "dot" } : { kind: "hand", state: "point-auto", mark: "none" };
}
