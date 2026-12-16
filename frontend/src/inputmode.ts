export type InputMode = "pointer" | "keys";

export function followInputMode(source: EventTarget, root: { dataset: DOMStringMap }): () => void {
  const toPointer = () => {
    root.dataset.input = "pointer";
  };
  const toKeys = () => {
    root.dataset.input = "keys";
  };
  source.addEventListener("pointerdown", toPointer, true);
  source.addEventListener("keydown", toKeys, true);
  return () => {
    source.removeEventListener("pointerdown", toPointer, true);
    source.removeEventListener("keydown", toKeys, true);
  };
}
