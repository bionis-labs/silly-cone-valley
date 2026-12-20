import { itemOfFile, type DropItem } from "../dropmodel.ts";
import { h } from "../dom.ts";
import { give, heldFor, said } from "./givefiles.ts";
import { openFilePicker } from "./folderpicker.ts";
import { pixelIcon } from "../pixelsvg.ts";

export const attachWords = {
  name: "Attach files",
  fromPhone: "From this phone",
  fromComputer: "From the computer",
  cancel: "Cancel",
} as const;

export type AttachOptions = { phone: boolean; nameOf: () => string };

export function createAttach(personaId: string, options: AttachOptions) {
  const button = h("button", { type: "button", class: "attach-button", "aria-label": attachWords.name, title: attachWords.name, "aria-haspopup": "dialog" }, pixelIcon("paperclip"));
  const input = h("input", { type: "file", multiple: true, hidden: true, tabindex: "-1", "aria-hidden": "true" });

  function given(items: DropItem[]) {
    if (items.length === 0) return;
    give(personaId, items);
    said(options.nameOf(), heldFor(personaId).length);
  }

  const fromComputer = async () => {
    const items = await openFilePicker("", button);
    if (items !== null) given(items);
  };

  input.addEventListener("change", () => {
    given(Array.from(input.files ?? []).map((file) => ({ ...itemOfFile(file, false), file })));
    input.value = "";
  });

  function chooseSource() {
    const heading = h("h2", { id: `attach-${personaId}-h`, tabindex: "-1" }, attachWords.name);
    const phone = h("button", { type: "button", class: "primary" }, attachWords.fromPhone);
    const computer = h("button", { type: "button" }, attachWords.fromComputer);
    const cancel = h("button", { type: "button", class: "quiet" }, attachWords.cancel);
    const dialog = h("dialog", { class: "move-dialog attach-dialog", "aria-labelledby": heading.id }, heading, h("div", { class: "attach-sources" }, phone, computer), h("div", { class: "actions" }, cancel));
    phone.addEventListener("click", () => {
      input.click();
      dialog.close();
    });
    computer.addEventListener("click", () => {
      dialog.close();
      void fromComputer();
    });
    cancel.addEventListener("click", () => dialog.close());
    dialog.addEventListener("close", () => {
      dialog.remove();
      window.setTimeout(() => button.focus(), 0);
    });
    document.body.append(dialog);
    dialog.showModal();
    phone.focus();
  }

  button.addEventListener("click", () => (options.phone ? chooseSource() : void fromComputer()));
  return { nodes: options.phone ? [button, input] : [button], button };
}
