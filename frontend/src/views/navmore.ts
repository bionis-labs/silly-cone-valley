export type NavMoreEnv = {
  place: () => void;
  outside: (listener: (target: unknown) => void) => void;
};

export function createNavMore(button: HTMLElement, list: HTMLElement, env: NavMoreEnv) {
  let open = false;

  function set(next: boolean) {
    open = next;
    list.dataset.open = String(next);
    button.setAttribute("aria-expanded", String(next));
    const popover = typeof list.showPopover === "function";
    if (next && popover && !list.matches(":popover-open")) list.showPopover();
    if (next) env.place();
    if (!next && popover && list.matches(":popover-open")) list.hidePopover();
  }

  button.addEventListener("click", () => set(!open));
  list.addEventListener("click", (event) => {
    if ((event.target as HTMLElement | null)?.closest?.("a")) set(false);
  });
  const leave = (event: Event) => {
    const key = event as KeyboardEvent;
    if (key.key !== "Escape" || key.isComposing || !open) return;
    event.preventDefault();
    set(false);
    button.focus({ preventScroll: true });
  };
  list.addEventListener("keydown", leave);
  button.addEventListener("keydown", leave);
  env.outside((target) => {
    if (!open) return;
    const node = target as Node | null;
    if (node !== null && (list.contains(node) || button.contains(node))) return;
    set(false);
  });
  set(false);

  return {
    close: () => set(false),
    mark(current: boolean) {
      if (current) button.setAttribute("data-current", "true");
      else button.removeAttribute("data-current");
    },
  };
}
