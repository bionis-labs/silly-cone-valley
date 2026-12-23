import { messageOf, setPersonaRuntime } from "../api.ts";
import { announce, h } from "../dom.ts";
import { runtimeReady, runtimeStatus } from "../firstrunmodel.ts";
import { runtimeInfoOf, runtimeLabel } from "../runtimemodel.ts";
import { runtimeProgram, runtimeUpdateText } from "../settingsmodel.ts";
import type { Store } from "../store.ts";
import { renderRuntimeBanner } from "./runtime.ts";

export function createRuntimeBlock(store: Store, kind: string, onReady: () => void, options: { heading?: "h2" | "h3"; program?: boolean } = {}) {
  const label = runtimeLabel(kind);
  const status = h("p", { class: "step-status" });
  const notice = h("div", { "data-notice": "runtime" });
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const useForHost = h("button", { type: "button", hidden: true });
  const program = h("span", { class: "mono" });
  const updated = h("dd", {});
  const updatedName = h("dt", {}, "Last update check");
  const programRow = h("dl", { class: "facts", hidden: options.program !== true }, h("dt", {}, `${label} program`), h("dd", {}, program, h("span", { class: "row-meta" }, " Set with ", h("code", {}, runtimeInfoOf(kind).envVar), ". The version is the one the latest check found.")), updatedName, updated);
  const node = h("div", { class: "setup-runtime", "data-runtime": kind }, h(options.heading ?? "h2", {}, label), status, programRow, notice, h("div", { class: "actions" }, useForHost), problem);

  useForHost.addEventListener("click", async () => {
    useForHost.disabled = true;
    problem.hidden = true;
    try {
      await setPersonaRuntime(store.hostId(), kind);
      announce(`${store.hostName()} runs on ${label} from the next run.`);
    } catch (error) {
      problem.textContent = messageOf(error);
      problem.hidden = false;
    }
    useForHost.disabled = false;
  });

  function render() {
    const facts = store.setupFacts;
    status.textContent = runtimeStatus(facts, kind);
    program.textContent = runtimeProgram(store.desk?.runtimes[kind]);
    const updateText = runtimeUpdateText(store.desk?.runtimes[kind]);
    updated.textContent = updateText;
    updated.hidden = updatedName.hidden = updateText === "";
    renderRuntimeBanner(notice, store, kind, onReady, true);
    const hostId = store.hostId();
    const onKind = hostId !== "" && (store.roster.find((persona) => persona.id === hostId)?.runtime || "claude") === kind;
    useForHost.hidden = !runtimeReady(facts, kind) || hostId === "" || onKind;
    useForHost.textContent = `Run ${store.hostName()} on ${label}`;
    if (runtimeReady(facts, kind) && onKind) status.textContent = `${runtimeStatus(facts, kind)} ${store.hostName()} runs on it.`;
  }
  return { node, render };
}
