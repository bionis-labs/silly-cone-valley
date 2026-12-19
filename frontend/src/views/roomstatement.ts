import { ApiError, inputMessage, type RoomStatement } from "../api.ts";
import { bdi, h } from "../dom.ts";
import { timeOfDay } from "../format.ts";
import { speakerOf } from "../roommodel.ts";

export function roomFailure(error: unknown): string {
  if (error instanceof ApiError && error.code === "conflict") return "The war room changed while you were looking at it. It is shown again now, so try again if it still applies.";
  return inputMessage(error);
}

export function statementNode(said: RoomStatement): HTMLElement {
  const speaker = speakerOf(said);
  return h(
    "li",
    { class: speaker.mine ? "msg owner" : "msg assistant", "data-part": said.part },
    h("p", { class: "who" }, speaker.mine ? "You" : bdi(said.name), speaker.detail, said.at ? " " : null, said.at ? h("time", { datetime: said.at }, timeOfDay(said.at)) : null),
    h("p", { class: "said" }, said.text),
    said.rationale === "" ? null : h("p", { class: "row-meta" }, `Why: ${said.rationale}`),
    said.refs.length === 0 ? null : h("p", { class: "row-meta mono" }, `Cites: ${said.refs.join(", ")}`),
  );
}
