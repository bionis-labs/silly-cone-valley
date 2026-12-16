import { h } from "../dom.ts";
import type { Details } from "../floornav.ts";
import type { PixelIcon } from "../pixelart.ts";
import { hrefOf } from "../router.ts";
import { pixelIcon } from "./ui.ts";

export type ShortcutHooks = { stop: (runId: string, name: string) => void; chat: (personaId: string) => void; monitor: (personaId: string) => void };

export type Surface = "bar" | "details";

type Item = { label: string; icon: PixelIcon; href?: string; run?: () => void; off?: true };

const iconOf = (href: string): PixelIcon => {
  if (href.startsWith("#/rooms/")) return "room";
  if (href.startsWith("#/tasks/")) return "tasks";
  return href.endsWith("/profile") ? "profile" : "chat";
};

const slotOf = (details: Details, icon: PixelIcon): Item => {
  const link = details.links.find((candidate) => iconOf(candidate.href) === icon);
  const label = link?.label ?? { tasks: "Open the task", room: "Open a war room" }[icon as "tasks" | "room"] ?? "";
  return link === undefined ? { label, icon, off: true } : { label: link.label, icon, href: link.href };
};

const watchItem = (details: Details): Item => {
  const name = details.name;
  if (details.runId !== null) return { label: `Watch ${name}'s run`, icon: "activity", href: hrefOf.run(details.runId) };
  if (details.latestRunId !== null) return { label: `Open ${name}'s latest run`, icon: "activity", href: hrefOf.run(details.latestRunId) };
  return { label: `Watch ${name}'s run`, icon: "activity", off: true };
};

export function shortcutItems(details: Details, surface: Surface, hooks: ShortcutHooks): Item[] {
  const name = details.name;
  const stop: Item = details.runId === null ? { label: `Stop ${name}'s current run`, icon: "stop", off: true } : { label: `Stop ${name}'s current run`, icon: "stop", run: () => hooks.stop(details.runId!, name) };
  const items = [slotOf(details, "profile"), slotOf(details, "chat"), slotOf(details, "tasks"), slotOf(details, "room")];
  const monitor: Item = { label: `Open ${name}'s monitor`, icon: "monitor", run: () => hooks.monitor(details.personaId) };
  const watch = watchItem(details);
  if (surface === "bar") return [...items.filter((item) => item.off === undefined), monitor, ...(watch.off === undefined ? [watch] : []), ...(details.runId === null ? [] : [stop])];
  return [
    ...items,
    monitor,
    watch,
    { label: `Open ${name}'s notes`, icon: "records", href: hrefOf.profile(details.personaId, "memory") },
    stop,
  ];
}

export function shortcutNodes(details: Details, surface: Surface, hooks: ShortcutHooks): HTMLElement[] {
  return shortcutItems(details, surface, hooks).map((item) => {
    const face = [pixelIcon(item.icon), h("span", { class: "visually-hidden" }, item.label)];
    const attrs = { class: "link-button quiet floor-details-link", title: item.label, "data-label": item.label, "data-tip": surface === "bar" ? "side" : "above" };
    if (item.href !== undefined && item.icon === "chat" && item.href === hrefOf.persona(details.personaId)) {
      const link = h("a", { ...attrs, href: item.href }, ...face);
      link.addEventListener("click", (event) => {
        if (event.metaKey || event.ctrlKey || event.shiftKey || event.button === 1) return;
        event.preventDefault();
        hooks.chat(details.personaId);
      });
      return link;
    }
    if (item.href !== undefined) return h("a", { ...attrs, href: item.href }, ...face);
    return h("button", { ...attrs, type: "button", disabled: item.off !== undefined, onclick: item.run }, ...face);
  });
}
