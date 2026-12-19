import { inputMessage, openRoom, type RoomDetail } from "../api.ts";
import { h } from "../dom.ts";
import { onceKey } from "../idempotency.ts";
import { openProblem, pickablePersonas } from "../roommodel.ts";
import type { Store } from "../store.ts";
import { toast } from "./ui.ts";

export type RoomFormOptions = { personaId: string; onOpened: (room: RoomDetail) => void; onCancel: () => void };
export type RoomForm = { form: HTMLFormElement; fill: () => void };

export function createRoomForm(store: Store, options: RoomFormOptions): RoomForm {
  const key = onceKey();
  let sending = false;
  const first = h("select", { id: "room-first" });
  const second = h("select", { id: "room-second" });
  const topic = h("input", { id: "room-topic", maxlength: 200, autocomplete: "off", placeholder: "For example: who owns the rate limiter" });
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const submit = h("button", { type: "submit", class: "primary", id: "room-open" }, "Open the war room");
  const cancel = h("button", { type: "button", class: "quiet", id: "room-cancel" }, "Cancel");
  cancel.addEventListener("click", options.onCancel);
  const hint = h("p", { class: "hint", hidden: true }, "A war room needs two personas besides the host. Add more to the team first.");
  const field = (label: string, id: string, control: HTMLElement) => h("div", { class: "room-field" }, h("label", { class: "field-label", for: id }, label), control);
  const form = h(
    "form",
    { class: "panel start room-new" },
    hint,
    h("fieldset", { class: "room-group" }, h("legend", {}, "Who argues"), h("div", { class: "room-pair" }, field("First persona, speaks first", "room-first", first), field("Second persona", "room-second", second))),
    h("fieldset", { class: "room-group" }, h("legend", {}, "What about"), field("Topic, one line", "room-topic", topic)),
    problem,
    h("div", { class: "actions" }, submit, cancel),
  );

  let shown = "";
  function fill() {
    const personas = pickablePersonas(store.roster);
    const signature = JSON.stringify(personas);
    hint.hidden = personas.length >= 2;
    if (signature === shown) return;
    shown = signature;
    const chosen = [first.value || options.personaId, second.value];
    for (const [select, label, value] of [[first, "Pick a persona", chosen[0]], [second, "Pick a persona", chosen[1]]] as const) {
      select.replaceChildren(h("option", { value: "" }, label), ...personas.map((persona) => h("option", { value: persona.id }, `${persona.name}, ${persona.role}`)));
      select.value = personas.some((persona) => persona.id === value) ? value : "";
    }
  }

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (sending) return;
    const text = topic.value.trim();
    const wrong = openProblem(first.value, second.value, text);
    problem.textContent = wrong;
    problem.hidden = wrong === "";
    if (wrong !== "") {
      const target = first.value === "" ? first : second.value === "" || second.value === first.value ? second : topic;
      target.focus({ preventScroll: true });
      return;
    }
    sending = true;
    submit.disabled = true;
    try {
      const room = await openRoom([first.value, second.value], text, key.for(`${first.value}|${second.value}|${text}`));
      key.done();
      toast("War room opened.");
      options.onOpened(room);
    } catch (error) {
      problem.textContent = inputMessage(error);
      problem.hidden = false;
    }
    sending = false;
    submit.disabled = false;
  });

  fill();
  return { form, fill };
}
