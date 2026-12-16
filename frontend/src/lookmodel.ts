import { LOOK, type Look } from "./voxel.js";

export const maxAccessories = 8;

export type ColourKey = "skin" | "hair" | "hair2" | "beard" | "beard2" | "shirt" | "accent" | "under" | "pants" | "shoes" | "frame";
export type ChoiceKey = "style" | "outfit" | "pattern" | "bottom" | "hairSplit" | "beardSplit";
export type Option = { value: string; label: string };
export type OptionGroup = { label: string; options: Option[] };

export type Draft = { colours: Record<ColourKey, string>; choices: Record<ChoiceKey, string>; acc: string[]; accColours: Record<string, string> };

export type ColourSpec = {
  key: ColourKey;
  label: string;
  optional: boolean;
  palette: string[];
  fallback: (draft: Draft) => string;
};

export type ChoiceSpec = { key: ChoiceKey; label: string; groups: OptionGroup[] };

export type FieldSpec = { kind: "choice"; key: ChoiceKey } | { kind: "colour"; key: ColourKey };

export type LookFieldset = { id: string; legend: string; fields: FieldSpec[]; accessories: boolean };

const choiceDefaults: Record<Exclude<ChoiceKey, "style">, string> = { outfit: "tee", pattern: "none", bottom: "pants", hairSplit: "fb", beardSplit: "lr" };

const pair = ([value, label]: [string, string]): Option => ({ value, label });

const styleGroups = (): OptionGroup[] => {
  const groups: OptionGroup[] = [];
  for (const [value, label, group] of LOOK.styles) {
    const found = groups.find((candidate) => candidate.label === group);
    if (found) found.options.push({ value, label });
    else groups.push({ label: group, options: [{ value, label }] });
  }
  return groups;
};

export const choiceSpecs: Record<ChoiceKey, ChoiceSpec> = {
  style: { key: "style", label: "Hair style", groups: styleGroups() },
  outfit: { key: "outfit", label: "Outfit", groups: [{ label: "Outfits", options: LOOK.outfits.map(pair) }] },
  pattern: { key: "pattern", label: "Pattern", groups: [{ label: "Patterns", options: LOOK.patterns.map(pair) }] },
  bottom: { key: "bottom", label: "Bottom", groups: [{ label: "Bottoms", options: LOOK.bottoms.map(pair) }] },
  hairSplit: { key: "hairSplit", label: "How the two hair colours mix", groups: [{ label: "Splits", options: LOOK.splits.map(([value, label]) => ({ value, label })) }] },
  beardSplit: { key: "beardSplit", label: "How the two beard colours mix", groups: [{ label: "Splits", options: LOOK.splits.map(([value, , label]) => ({ value, label })) }] },
};

export const colourSpecs: Record<ColourKey, ColourSpec> = {
  skin: { key: "skin", label: "Skin colour", optional: false, palette: LOOK.skins, fallback: () => LOOK.skins[0] },
  hair: { key: "hair", label: "Hair colour", optional: false, palette: LOOK.hairs, fallback: () => LOOK.hairs[0] },
  hair2: { key: "hair2", label: "Second hair colour", optional: true, palette: LOOK.hairs, fallback: (draft) => draft.colours.hair },
  beard: { key: "beard", label: "Beard colour", optional: true, palette: LOOK.hairs, fallback: (draft) => draft.colours.hair },
  beard2: { key: "beard2", label: "Second beard colour", optional: true, palette: LOOK.hairs, fallback: (draft) => colourShown(draft, "beard") },
  shirt: { key: "shirt", label: "Shirt colour", optional: false, palette: LOOK.shirts, fallback: () => LOOK.shirts[0] },
  accent: { key: "accent", label: "Accent colour", optional: true, palette: LOOK.accents, fallback: () => LOOK.defaults.accent },
  under: { key: "under", label: "Under-layer colour", optional: true, palette: LOOK.unders, fallback: () => LOOK.defaults.under },
  pants: { key: "pants", label: "Trousers colour", optional: true, palette: LOOK.pants, fallback: () => LOOK.defaults.pants },
  shoes: { key: "shoes", label: "Shoe colour", optional: true, palette: LOOK.shoes, fallback: () => LOOK.defaults.shoes },
  frame: { key: "frame", label: "Frame colour", optional: true, palette: LOOK.frames, fallback: () => LOOK.frames[0] },
};

export const lookFieldsets: LookFieldset[] = [
  {
    id: "head",
    legend: "Head",
    fields: [
      { kind: "colour", key: "skin" },
      { kind: "choice", key: "style" },
      { kind: "colour", key: "hair" },
      { kind: "colour", key: "hair2" },
      { kind: "choice", key: "hairSplit" },
      { kind: "colour", key: "beard" },
      { kind: "colour", key: "beard2" },
      { kind: "choice", key: "beardSplit" },
    ],
    accessories: false,
  },
  {
    id: "clothes",
    legend: "Clothes",
    fields: [
      { kind: "choice", key: "outfit" },
      { kind: "choice", key: "pattern" },
      { kind: "colour", key: "shirt" },
      { kind: "colour", key: "accent" },
      { kind: "colour", key: "under" },
    ],
    accessories: false,
  },
  {
    id: "legs",
    legend: "Legs and feet",
    fields: [
      { kind: "choice", key: "bottom" },
      { kind: "colour", key: "pants" },
      { kind: "colour", key: "shoes" },
    ],
    accessories: false,
  },
  { id: "extras", legend: "Accessories", fields: [{ kind: "colour", key: "frame" }], accessories: true },
];

export const accessoryGroups: OptionGroup[] = [
  { label: "Glasses", options: LOOK.glasses.map(pair) },
  { label: "Face", options: LOOK.faces.map(pair) },
  { label: "Extras", options: LOOK.extras.map(pair) },
  { label: "Fun", options: LOOK.fun.map(pair) },
];

const accessoryLabels = new Map(accessoryGroups.flatMap((group) => group.options.map((option) => [option.value, option.label] as const)));
const accessoryOrder = [...accessoryLabels.keys()];
const rankOf = (id: string): number => {
  const at = accessoryOrder.indexOf(id);
  return at < 0 ? accessoryOrder.length : at;
};
const inPiecesOrder = (ids: string[]): string[] => [...ids].sort((a, b) => rankOf(a) - rankOf(b));

export const colourKeys = Object.keys(colourSpecs) as ColourKey[];
const optionalColours = colourKeys.filter((key) => colourSpecs[key].optional);

export const isColourable = (id: string): boolean => LOOK.accDefaults[id] !== undefined;

const knownChoice = (key: ChoiceKey, value: string | undefined, fallback: string): string => (value !== undefined && choiceSpecs[key].groups.some((group) => group.options.some((option) => option.value === value)) ? value : fallback);

export function draftOf(look: Look): Draft {
  const acc = inPiecesOrder(look.acc.filter((id) => accessoryLabels.has(id)));
  const colours = Object.fromEntries(colourKeys.map((key) => [key, look[key] ?? ""])) as Record<ColourKey, string>;
  return {
    colours,
    choices: {
      style: knownChoice("style", look.style, "bald"),
      outfit: knownChoice("outfit", look.outfit, choiceDefaults.outfit),
      pattern: knownChoice("pattern", look.pattern, choiceDefaults.pattern),
      bottom: knownChoice("bottom", look.bottom, choiceDefaults.bottom),
      hairSplit: knownChoice("hairSplit", look.hair_split, choiceDefaults.hairSplit),
      beardSplit: knownChoice("beardSplit", look.beard_split, choiceDefaults.beardSplit),
    },
    acc,
    accColours: Object.fromEntries(Object.entries(look.acc_colours ?? {}).filter(([id]) => acc.includes(id) && isColourable(id))),
  };
}

export function lookOfDraft(draft: Draft): Look {
  const look: Look = { skin: draft.colours.skin, hair: draft.colours.hair, style: draft.choices.style, shirt: draft.colours.shirt, acc: inPiecesOrder(draft.acc) };
  for (const key of optionalColours) if (draft.colours[key] !== "") look[key] = draft.colours[key];
  for (const key of ["outfit", "pattern", "bottom"] as const) if (draft.choices[key] !== choiceDefaults[key]) look[key] = draft.choices[key];
  if (draft.colours.hair2 !== "" && draft.choices.hairSplit !== choiceDefaults.hairSplit) look.hair_split = draft.choices.hairSplit;
  if (draft.colours.beard2 !== "" && draft.choices.beardSplit !== choiceDefaults.beardSplit) look.beard_split = draft.choices.beardSplit;
  const picked = draft.acc.filter((id) => draft.accColours[id] !== undefined);
  if (picked.length > 0) look.acc_colours = Object.fromEntries(picked.map((id) => [id, draft.accColours[id]]));
  return look;
}

export const canonical = (look: Look): Look => lookOfDraft(draftOf(look));

export const isDirty = (draft: Draft, baseline: Look): boolean => JSON.stringify(lookOfDraft(draft)) !== JSON.stringify(canonical(baseline));

export const colourShown = (draft: Draft, key: ColourKey): string => {
  const own = draft.colours[key];
  return own !== "" ? own : colourSpecs[key].fallback(draft);
};

export const withColour = (draft: Draft, key: ColourKey, value: string): Draft => ({ ...draft, colours: { ...draft.colours, [key]: value.toLowerCase() } });

export const withoutColour = (draft: Draft, key: ColourKey): Draft => ({ ...draft, colours: { ...draft.colours, [key]: "" } });

export const withChoice = (draft: Draft, key: ChoiceKey, value: string): Draft => ({ ...draft, choices: { ...draft.choices, [key]: value } });

export function withAccessory(draft: Draft, id: string, on: boolean): Draft {
  if (!on) {
    const { [id]: _dropped, ...accColours } = draft.accColours;
    return { ...draft, acc: draft.acc.filter((current) => current !== id), accColours };
  }
  if (draft.acc.includes(id) || draft.acc.length >= maxAccessories) return draft;
  return { ...draft, acc: inPiecesOrder([...draft.acc, id]) };
}

export const accessoryFull = (draft: Draft): boolean => draft.acc.length >= maxAccessories;

export const swatchLabel = (spec: ColourSpec, index: number): string => `${spec.label} ${index + 1} of ${spec.palette.length}, ${spec.palette[index]}`;

export function nextSwatch(index: number, key: string, count: number): number | null {
  switch (key) {
    case "ArrowRight":
    case "ArrowDown":
      return (index + 1) % count;
    case "ArrowLeft":
    case "ArrowUp":
      return (index - 1 + count) % count;
    case "Home":
      return 0;
    case "End":
      return count - 1;
    default:
      return null;
  }
}

export function colourStatus(draft: Draft, key: ColourKey): string {
  const spec = colourSpecs[key];
  const own = draft.colours[key];
  if (own !== "") return own;
  return spec.optional ? "Not set." : colourShown(draft, key);
}

export const accessoryCount = (draft: Draft): string => `${draft.acc.length} of ${maxAccessories} accessories`;

export const accessoryFullHint = `You can pick up to ${maxAccessories}. Untick one to pick another.`;

export function describeLook(look: Look): string {
  const label = (key: ChoiceKey, value: string) => choiceSpecs[key].groups.flatMap((group) => group.options).find((option) => option.value === value)?.label ?? value;
  const parts = [
    `${label("style", look.style)} hair`,
    `outfit ${label("outfit", look.outfit ?? choiceDefaults.outfit)}`,
    `pattern ${label("pattern", look.pattern ?? choiceDefaults.pattern)}`,
    `bottom ${label("bottom", look.bottom ?? choiceDefaults.bottom)}`,
    `skin ${look.skin}, hair ${look.hair}, shirt ${look.shirt}`,
    look.acc.length === 0 ? "no accessories" : `accessories ${look.acc.map((id) => accessoryLabels.get(id) ?? id).join(", ")}`,
  ];
  return `${parts.join("; ")}.`;
}

export type LookWords = { clear: string; unset: string; back: string; cleared: (name: string) => string; set: string };

export const lookWords = (custom: boolean): LookWords =>
  custom
    ? { clear: "Use the plain look", unset: "Using the plain look. Change a piece to give it its own.", back: "Using the plain look.", cleared: (name) => `${name} now has the plain look.`, set: "Saved." }
    : { clear: "Use the show's look", unset: "Using the show's look. Change a piece to give them their own.", back: "Using the show's look.", cleared: (name) => `${name} is back to the show's look.`, set: "Using the look you gave them. Use the show's look to go back." };

export const ownerLookWords: LookWords = { clear: "Use the plain look", unset: "Using the plain look. Change a piece to make it yours.", back: "Using the plain look.", cleared: () => "You have the plain look again.", set: "Saved. Use the plain look to go back." };

export type LookStatus = { dirty: boolean; canSave: boolean; canClear: boolean; text: string };

export function lookStatus(draft: Draft, saved: Look | undefined, baseline: Look, words: LookWords): LookStatus {
  const dirty = isDirty(draft, baseline);
  if (dirty) return { dirty, canSave: true, canClear: saved !== undefined, text: "Unsaved changes." };
  return { dirty, canSave: false, canClear: saved !== undefined, text: saved === undefined ? words.unset : words.set };
}

export const withAccessoryColour = (draft: Draft, id: string, value: string): Draft => (draft.acc.includes(id) && isColourable(id) ? { ...draft, accColours: { ...draft.accColours, [id]: value.toLowerCase() } } : draft);

export function accessoryColourShown(draft: Draft, id: string): string {
  const own = draft.accColours[id];
  if (own !== undefined) return own;
  const base = LOOK.accDefaults[id];
  if (base === "hair") return draft.colours.hair;
  if (base === "accent") return colourShown(draft, "accent");
  return base ?? "#000000";
}
