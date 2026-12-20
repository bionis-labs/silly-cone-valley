export const LONG_PRESS_MS = 400;
const LONG_PRESS_SLOP = 10;

export function onLongPress(element: HTMLElement, fire: () => void, wait = LONG_PRESS_MS): void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let held = false;
  let startX = 0;
  let startY = 0;
  const cancel = () => {
    clearTimeout(timer);
    timer = undefined;
  };
  const hold = () => {
    cancel();
    if (held) return;
    held = true;
    fire();
  };
  element.addEventListener("pointerdown", (event) => {
    cancel();
    held = false;
    startX = event.clientX;
    startY = event.clientY;
    timer = setTimeout(hold, wait);
  });
  element.addEventListener("pointermove", (event) => {
    if (timer !== undefined && Math.hypot(event.clientX - startX, event.clientY - startY) > LONG_PRESS_SLOP) cancel();
  });
  for (const type of ["pointerup", "pointercancel", "pointerleave"]) element.addEventListener(type, cancel);
  element.addEventListener(
    "click",
    (event) => {
      if (!held) return;
      held = false;
      event.preventDefault();
      event.stopPropagation();
    },
    true,
  );
  element.addEventListener("contextmenu", (event) => {
    event.preventDefault();
    hold();
  });
}
