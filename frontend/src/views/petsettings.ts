import { h } from "../dom.ts";
import { catColours, defaultNames, dogColours, kindChoices, maxPetName, petNameProblem, type Animal } from "../petmodel.ts";
import type { PrefStore, Prefs } from "../prefs.ts";

export type PetSettings = { node: HTMLElement; sync: (prefs: Prefs) => void };

export function createPetSettings(prefs: PrefStore): PetSettings {
  const kinds = kindChoices.map((choice) => ({ choice, input: h("input", { type: "radio", id: `settings-pet-${choice.value}`, name: "pet", value: choice.value }) }));
  for (const { choice, input } of kinds) input.addEventListener("change", () => void (input.checked && prefs.set({ pet: choice.value })));
  const kindSet = h("fieldset", { class: "choices seg" }, h("legend", { class: "field-label" }, "Office pet"), ...kinds.map(({ choice, input }) => h("label", { class: "choice", for: input.id }, input, choice.label)));

  const colourRadios = (animal: Animal) => {
    const list = animal === "cat" ? catColours : dogColours;
    return list.map((colour) => {
      const input = h("input", { type: "radio", id: `settings-pet-colour-${animal}-${colour.id}`, name: `pet-colour-${animal}`, value: colour.id });
      input.addEventListener("change", () => void (input.checked && prefs.set(animal === "cat" ? { catColour: colour.id as Prefs["catColour"] } : { dogColour: colour.id as Prefs["dogColour"] })));
      const swatch = h("span", { class: "pet-swatch", "aria-hidden": "true" });
      swatch.style.background = colour.swatch;
      return { colour, input, node: h("label", { class: "choice", for: input.id }, input, swatch, colour.label) };
    });
  };
  const cats = colourRadios("cat");
  const dogs = colourRadios("dog");
  const catSet = h("fieldset", { class: "choices", "data-pet": "cat" }, h("legend", { class: "field-label" }, "Cat colour"), ...cats.map(({ node }) => node));
  const dogSet = h("fieldset", { class: "choices", "data-pet": "dog" }, h("legend", { class: "field-label" }, "Dog colour"), ...dogs.map(({ node }) => node));

  const problem = h("p", { class: "field-error", id: "settings-pet-name-problem", role: "alert", hidden: true });
  const name = h("input", { type: "text", id: "settings-pet-name", maxlength: String(maxPetName * 4), autocomplete: "off", spellcheck: "false", "aria-describedby": "settings-pet-name-problem" });
  name.addEventListener("input", () => {
    const fault = petNameProblem(name.value);
    problem.hidden = fault === null;
    problem.textContent = fault ?? "";
    name.setAttribute("aria-invalid", String(fault !== null));
    if (fault === null) prefs.set({ petName: name.value.trim() });
  });
  const nameLine = h("div", { class: "setting" }, h("label", { class: "field-label", for: "settings-pet-name" }, "Its name"), name, problem);

  const node = h("div", { class: "setting-group", id: "settings-pet" }, kindSet, catSet, dogSet, nameLine);
  return {
    node,
    sync(current) {
      for (const { choice, input } of kinds) input.checked = choice.value === current.pet;
      for (const { colour, input } of cats) input.checked = colour.id === current.catColour;
      for (const { colour, input } of dogs) input.checked = colour.id === current.dogColour;
      catSet.hidden = current.pet !== "cat";
      dogSet.hidden = current.pet !== "dog";
      nameLine.hidden = current.pet === "none";
      name.placeholder = current.pet === "none" ? "" : defaultNames[current.pet];
      if (document.activeElement !== name && petNameProblem(name.value) === null) name.value = current.petName;
    },
  };
}
