export const looseEscape = (event: KeyboardEvent, modalOpen: boolean): boolean => {
  if (event.key !== "Escape" || event.defaultPrevented || event.isComposing || modalOpen) return false;
  const target = event.target as HTMLElement | null;
  return !(target !== null && (target.isContentEditable === true || target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.tagName === "SELECT"));
};

export function escapeFromAnywhere(doc: Document, close: () => boolean): () => void {
  const listener = (event: KeyboardEvent) => {
    if (looseEscape(event, doc.querySelector("dialog[open]") !== null) && close()) event.preventDefault();
  };
  doc.addEventListener("keydown", listener, { capture: true });
  return () => doc.removeEventListener("keydown", listener, { capture: true });
}
