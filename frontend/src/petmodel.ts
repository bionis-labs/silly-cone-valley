import { normalTitle, textFault } from "./deskmodel.ts";

export const petKinds = ["none", "cat", "dog"] as const;
export type PetKind = (typeof petKinds)[number];
export type Animal = Exclude<PetKind, "none">;

export const catColours = [
  { id: "orange", label: "Orange tabby", swatch: "#e08a3c" },
  { id: "black", label: "Black", swatch: "#2c2c34" },
  { id: "grey", label: "Grey", swatch: "#8f949e" },
  { id: "white", label: "White", swatch: "#f4f4f1" },
  { id: "cream", label: "Cream", swatch: "#f1dcab" },
] as const;

export const dogColours = [
  { id: "golden", label: "Golden", swatch: "#dba744" },
  { id: "brown", label: "Brown", swatch: "#7d4c2b" },
  { id: "black", label: "Black", swatch: "#2c2c34" },
  { id: "white", label: "White", swatch: "#f4f4f1" },
  { id: "spotted", label: "Spotted", swatch: "#3a3436" },
] as const;

export type CatColour = (typeof catColours)[number]["id"];
export type DogColour = (typeof dogColours)[number]["id"];
export type PetColour = CatColour | DogColour;

export const defaultCatColour: CatColour = "orange";
export const defaultDogColour: DogColour = "golden";
export const defaultNames: Record<Animal, string> = { cat: "Miso", dog: "Pixel" };
export const maxPetName = 24;

export type PetChoice = { kind: "none" } | { kind: "cat"; colour: CatColour; name: string } | { kind: "dog"; colour: DogColour; name: string };
export type PetPrefs = { pet: PetKind; catColour: CatColour; dogColour: DogColour; petName: string };

export const noPet: PetChoice = { kind: "none" };

export const isCatColour = (value: unknown): value is CatColour => catColours.some((colour) => colour.id === value);
export const isDogColour = (value: unknown): value is DogColour => dogColours.some((colour) => colour.id === value);

export const petNameSentences = {
  long: `A name is at most ${maxPetName} characters.`,
  hidden: "A name cannot hold control, hidden, invisible or unassigned characters, other than the joiners inside an emoji.",
  spaces: "A name cannot have two spaces in a row.",
  needs: "A name needs at least one letter or digit.",
} as const;

export function petNameProblem(text: string): string | null {
  const fault = textFault(text, maxPetName);
  return fault === null ? null : petNameSentences[fault];
}

export const petNameOf = (text: string, animal: Animal): string => (petNameProblem(text) === null && normalTitle(text) !== "" ? normalTitle(text) : defaultNames[animal]);

export function choiceOf(prefs: PetPrefs): PetChoice {
  switch (prefs.pet) {
    case "none":
      return noPet;
    case "cat":
      return { kind: "cat", colour: prefs.catColour, name: petNameOf(prefs.petName, "cat") };
    case "dog":
      return { kind: "dog", colour: prefs.dogColour, name: petNameOf(prefs.petName, "dog") };
  }
}

export const animalWord = (animal: Animal): string => (animal === "cat" ? "a cat" : "a dog");

export const choiceKey = (choice: PetChoice): string => (choice.kind === "none" ? "none" : `${choice.kind}|${choice.colour}|${choice.name}`);

export const kindChoices: { value: PetKind; label: string }[] = [
  { value: "none", label: "None" },
  { value: "cat", label: "Cat" },
  { value: "dog", label: "Dog" },
];
