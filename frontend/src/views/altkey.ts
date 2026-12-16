export function watchAlt(changed: (held: boolean) => void): () => void {
  const down = (event: KeyboardEvent) => {
    if (event.key === "Alt") changed(true);
  };
  const up = (event: KeyboardEvent) => {
    if (event.key === "Alt") changed(false);
  };
  const lost = () => changed(false);
  window.addEventListener("keydown", down);
  window.addEventListener("keyup", up);
  window.addEventListener("blur", lost);
  return () => {
    window.removeEventListener("keydown", down);
    window.removeEventListener("keyup", up);
    window.removeEventListener("blur", lost);
  };
}
