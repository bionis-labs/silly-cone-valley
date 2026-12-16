import { fetchCityFile, messageOf } from "../api.ts";
import type { Building } from "../citymodel.ts";
import { pathOf } from "../citymodel.ts";
import { h } from "../dom.ts";
import { visible } from "../format.ts";
import { parseSharedFile } from "../sharemodel.ts";
import { formDialog } from "./formdialog.ts";
import { createFilePanel } from "./sharefile.ts";

export function openCityFile(projectId: string, building: Building, opener: HTMLElement) {
  const panel = h("div", { class: "share-panel city-file-panel", tabindex: -1 }, h("p", { class: "hint", role: "status" }, "Opening the file…"));
  const frame = formDialog("city-file", visible(building.name), true, h("p", { class: "mono city-popup-path" }, h("bdi", {}, visible(pathOf(building)))), panel);
  document.body.append(frame.dialog);
  frame.dialog.addEventListener("close", () => window.setTimeout(() => frame.dialog.remove(), 0));
  frame.open(opener, () => frame.dialog.querySelector<HTMLElement>("h2")?.focus());
  void (async () => {
    try {
      const file = parseSharedFile(await fetchCityFile(projectId, building.root, building.path));
      if (file === null) throw new Error("The engine sent a file this page cannot read.");
      await createFilePanel(panel).show(file);
    } catch (error) {
      panel.replaceChildren(h("p", { class: "field-error", role: "alert" }, `This file could not be opened. ${messageOf(error)}`));
    }
  })();
}
