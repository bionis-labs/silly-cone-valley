import { h, type Child } from "../dom.ts";
import { pixelIcon } from "./ui.ts";

export type FormDialog = {
  readonly dialog: HTMLDialogElement;
  open(opener: HTMLElement, focus: () => void): void;
  close(): void;
};

export function formDialog(id: string, title: string, wide: boolean, ...body: Child[]): FormDialog {
  const heading = h("h2", { id: `${id}-title`, tabindex: -1 }, title);
  const closeButton = h("button", { type: "button", class: "dialog-close", "aria-label": `Close: ${title}` }, pixelIcon("close"));
  const dialog = h(
    "dialog",
    { id, class: wide ? "move-dialog form-dialog form-dialog-wide" : "move-dialog form-dialog", "aria-labelledby": heading.id },
    h("div", { class: "dialog-head" }, heading, closeButton),
    ...body,
  ) as HTMLDialogElement;
  let opener: HTMLElement | null = null;
  closeButton.addEventListener("click", () => dialog.close());
  dialog.addEventListener("close", () => {
    const back = opener;
    opener = null;
    if (back !== null) window.setTimeout(() => back.focus(), 0);
  });
  return {
    dialog,
    open(by, focus) {
      opener = by;
      dialog.showModal();
      focus();
    },
    close: () => dialog.close(),
  };
}
