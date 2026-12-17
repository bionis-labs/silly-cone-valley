import { h } from "../dom.ts";

export type NavPart = { readonly id: string; readonly title: string; readonly parts?: readonly NavPart[] };

export type SectionNav = { node: HTMLElement; watch: (root: HTMLElement) => () => void };

export function sectionNav(label: string, href: string, parts: readonly NavPart[]): SectionNav {
  const links = new Map<string, HTMLElement>();
  const mark = (id: string) => {
    for (const [key, link] of links) {
      if (key === id) link.setAttribute("aria-current", "true");
      else link.removeAttribute("aria-current");
    }
  };
  const item = (part: NavPart, top: boolean): HTMLElement => {
    const link = h("a", { href, "data-section": part.id }, part.title);
    link.addEventListener("click", (event) => {
      event.preventDefault();
      const heading = document.getElementById(part.id);
      heading?.scrollIntoView({ block: "start" });
      heading?.focus({ preventScroll: true });
      if (top) mark(part.id);
    });
    if (top) links.set(part.id, link);
    const inner = part.parts ?? [];
    return h("li", {}, link, inner.length === 0 ? null : h("ul", {}, ...inner.map((child) => item(child, false))));
  };
  const node = h("nav", { class: "settings-nav", "aria-label": label }, h("ul", {}, ...parts.map((part) => item(part, true))));
  mark(parts[0]?.id ?? "");
  return {
    node,
    watch(root) {
      if (typeof IntersectionObserver === "undefined") return () => {};
      const seen = new IntersectionObserver(
        (entries) => {
          const top = entries.filter((entry) => entry.isIntersecting).map((entry) => entry.target.getAttribute("aria-labelledby") ?? "")[0];
          if (top && links.has(top)) mark(top);
        },
        { rootMargin: "0px 0px -70% 0px" },
      );
      for (const section of root.querySelectorAll("section[aria-labelledby]")) seen.observe(section);
      return () => seen.disconnect();
    },
  };
}
