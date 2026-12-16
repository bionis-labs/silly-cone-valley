import { showCount } from "./ui.ts";

export function createNavMenu(rail: HTMLElement, button: HTMLElement, count: HTMLElement) {
  let open = false;

  function set(next: boolean) {
    open = next;
    rail.dataset.menu = next ? "open" : "closed";
    button.setAttribute("aria-expanded", String(next));
  }

  button.addEventListener("click", () => set(!open));
  rail.addEventListener("keydown", (event) => {
    const key = event as KeyboardEvent;
    if (key.key !== "Escape" || key.isComposing || !open) return;
    event.preventDefault();
    set(false);
    button.focus({ preventScroll: true });
  });
  set(false);

  return {
    close: () => set(false),
    setCount: (waiting: number) => showCount(count, waiting, `${waiting} waiting`),
  };
}
