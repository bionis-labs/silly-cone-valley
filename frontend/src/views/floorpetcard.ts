import { h } from "../dom.ts";
import type { FloorView } from "../floormodel.ts";
import { officeOf } from "../flooroffice.ts";
import { pathFinder } from "../floorpath.ts";
import { groundOf, restingWords, type Ground } from "../floorpetlife.ts";
import { walkOf } from "../floorwalk.ts";
import type { Pack } from "../pack.ts";
import { animalWord, type PetChoice } from "../petmodel.ts";
import { petDesksOf } from "./floorpetrun.ts";

const grounds = new WeakMap<Pack, Ground>();

function groundFor(pack: Pack): Ground {
  const found = grounds.get(pack);
  if (found !== undefined) return found;
  const office = officeOf(pack);
  const made = groundOf(pack, walkOf(office), pathFinder(office));
  grounds.set(pack, made);
  return made;
}

export type PetCard = { element: HTMLElement; show: (name: string | null, words: string | null) => void };

export function createPetCard(pat: () => void): PetCard {
  const heading = h("h2", { tabindex: "-1" });
  const words = h("p", { class: "floor-pet-now" });
  const element = h("section", { class: "floor-signs floor-pet", "aria-label": "Office pet" }, heading, words, h("p", { class: "floor-popup-links" }, h("button", { type: "button", onclick: pat }, "Pet it")));
  return {
    element,
    show(name, now) {
      heading.textContent = name ?? "";
      words.textContent = now ?? "";
    },
  };
}

export type PetSign = { element: HTMLElement; render: (view: FloorView, choice: PetChoice) => void };

export function createPetSign(pack: Pack, level: "h2" | "h3" = "h3"): PetSign {
  const line = h("p", { class: "floor-pet-line" });
  const element = h("section", { class: "floor-signs floor-pet-sign", "aria-label": "Office pet", hidden: true }, h(level, { tabindex: "-1" }, "Office pet"), line);
  return {
    element,
    render(view, choice) {
      element.hidden = choice.kind === "none";
      if (choice.kind === "none") return;
      const resting = restingWords(petDesksOf(view), groundFor(pack));
      line.textContent = `${choice.name}, ${animalWord(choice.kind)}, ${resting === "" ? "wandering the office" : resting}.`;
    },
  };
}
