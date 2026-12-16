const editable = "input, textarea, [contenteditable]:not([contenteditable=\"false\"])";

export function suppressNativeMenu(doc: Document) {
  doc.addEventListener("contextmenu", (event) => {
    const target = event.target as Element | null;
    if (target?.closest?.(editable)) return;
    event.preventDefault();
  });
}
