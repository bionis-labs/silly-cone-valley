import type { Persona } from "./api.ts";

export const maxTitle = 40;
export const maxProps = 4;

export const propChoices = [
  { id: "plant", label: "Plant" },
  { id: "mug", label: "Mug" },
  { id: "lamp", label: "Desk lamp" },
  { id: "figurine", label: "Figurine" },
  { id: "frame", label: "Photo frame" },
  { id: "stickers", label: "Stickers" },
  { id: "books", label: "Books" },
] as const;

export type PropId = (typeof propChoices)[number]["id"];

export const propIds: readonly PropId[] = propChoices.map((choice) => choice.id);

export const isPropId = (id: string): id is PropId => (propIds as readonly string[]).includes(id);

export const propLabel = (id: PropId): string => propChoices.find((choice) => choice.id === id)?.label ?? id;

export function knownProps(ids: readonly string[] | undefined): PropId[] {
  const wanted = new Set(ids ?? []);
  return propIds.filter((id) => wanted.has(id)).slice(0, maxProps);
}

export const titleSentences = {
  plain: "A title must be plain text.",
  long: "A title is at most 40 characters.",
  hidden: "A title cannot hold control, hidden, invisible or unassigned characters, other than the joiners inside an emoji.",
  spaces: "A title cannot have two spaces in a row.",
  needs: "A title needs at least one letter or digit.",
} as const;

const SPACE = /^[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+|[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+$/g;

const HIDDEN = /[\p{C}\p{Zl}\p{Zp}\p{Zs}\p{Bidi_Control}\p{Variation_Selector}\p{Default_Ignorable_Code_Point}\u2800\ufffc\u{16fe4}\u{1d159}\u23ce\ufffd]/u;

const EMOJI = /^[\p{So}\u{1f3fb}-\u{1f3ff}]$/u;
const SELECTOR = "\ufe0f";
const JOINER = "\u200d";

const emoji = (char: string | undefined): boolean => char !== undefined && EMOJI.test(char);

function emojiJoint(chars: string[], i: number): boolean {
  if (chars[i] === SELECTOR) return emoji(chars[i - 1]);
  if (chars[i] !== JOINER) return false;
  const after = emoji(chars[i - 1]) || (chars[i - 1] === SELECTOR && emojiJoint(chars, i - 1));
  return after && emoji(chars[i + 1]);
}

export const normalTitle = (text: string): string => text.normalize("NFC").replace(SPACE, "");

export const titleLength = (text: string): number => [...normalTitle(text)].length;

export type TextFault = "long" | "hidden" | "spaces" | "needs";

export function textFault(text: string, max: number): TextFault | null {
  const title = normalTitle(text);
  if (title === "") return null;
  const chars = [...title];
  if (chars.length > max) return "long";
  let counted = 0;
  let previous = "";
  for (const [i, char] of chars.entries()) {
    if (char !== " " && HIDDEN.test(char) && !emojiJoint(chars, i)) return "hidden";
    if (char === " " && previous === " ") return "spaces";
    if (/[\p{L}\p{Nd}]/u.test(char)) counted++;
    previous = char;
  }
  return counted === 0 ? "needs" : null;
}

export function titleProblem(text: string): string | null {
  const fault = textFault(text, maxTitle);
  return fault === null ? null : titleSentences[fault];
}

export function titleCounter(text: string): string {
  const count = titleLength(text);
  return count > maxTitle ? `${count} of ${maxTitle}, ${count - maxTitle} too many` : `${count} of ${maxTitle}`;
}

export type DeskDraft = { title: string; props: PropId[] };

type Dressed = Pick<Persona, "title" | "props">;

export const draftOf = (persona: Dressed): DeskDraft => ({ title: persona.title ?? "", props: knownProps(persona.props) });

export const withTitleText = (draft: DeskDraft, title: string): DeskDraft => ({ ...draft, title });

export const propsFull = (draft: DeskDraft): boolean => draft.props.length >= maxProps;

export function withProp(draft: DeskDraft, id: PropId, on: boolean): DeskDraft {
  if (on === draft.props.includes(id)) return draft;
  if (on && propsFull(draft)) return draft;
  return { ...draft, props: propIds.filter((candidate) => (candidate === id ? on : draft.props.includes(candidate))) };
}

const sameProps = (draft: readonly string[], stored: readonly string[] | undefined): boolean => {
  const kept = stored ?? [];
  return draft.length === kept.length && draft.every((id, index) => id === kept[index]);
};

export const titleChanged = (draft: DeskDraft, persona: Dressed): boolean => normalTitle(draft.title) !== (persona.title ?? "");

export const propsChanged = (draft: DeskDraft, persona: Dressed): boolean => !sameProps(draft.props, knownProps(persona.props));

export const isDirty = (draft: DeskDraft, persona: Dressed): boolean => titleChanged(draft, persona) || propsChanged(draft, persona);

export const hasDressing = (persona: Dressed): boolean => (persona.title ?? "") !== "" || (persona.props ?? []).length > 0;

export type SavePlan = { title?: string | null; props?: string[] | null };

export function savePlan(draft: DeskDraft, persona: Dressed): SavePlan {
  const plan: SavePlan = {};
  if (titleChanged(draft, persona)) {
    const title = normalTitle(draft.title);
    plan.title = title === "" ? null : title;
  }
  if (propsChanged(draft, persona)) plan.props = draft.props.length === 0 ? null : [...draft.props];
  return plan;
}

export const propCount = (draft: DeskDraft): string => `${draft.props.length} of ${maxProps} props`;

export const propsFullHint = "That is the most a desk holds. Untick one to pick another.";

export type DeskStatus = { canSave: boolean; canClear: boolean; problem: string | null; text: string };

export function deskStatus(draft: DeskDraft, persona: Dressed): DeskStatus {
  const problem = titleProblem(draft.title);
  const dirty = isDirty(draft, persona);
  const canClear = hasDressing(persona);
  if (problem !== null) return { canSave: false, canClear, problem, text: "Fix the title to save." };
  if (dirty) return { canSave: true, canClear, problem: null, text: "Not saved yet." };
  if (!hasDressing(persona)) return { canSave: false, canClear, problem: null, text: "No title and no props yet." };
  return { canSave: false, canClear, problem: null, text: `Saved: ${describeDesk(persona)}.` };
}

export function describeDesk(persona: Dressed): string {
  const props = knownProps(persona.props);
  const parts = [(persona.title ?? "") === "" ? "no title" : `title ${persona.title}`, props.length === 0 ? "no props" : `${props.length} ${props.length === 1 ? "prop" : "props"} (${props.map(propLabel).join(", ").toLowerCase()})`];
  return parts.join(", ");
}

export const deskWords = {
  set: "Saved.",
  cleared: "Cleared.",
  saved: (name: string): string => `Saved the title and props for ${name}.`,
  removed: (name: string): string => `Cleared the title and props for ${name}.`,
  intro: (name: string): string => `The title goes on ${name}'s nameplate and the props sit on the desk on the Floor. The title is for you: it is never sent to a model. Nothing changes until you save.`,
};
