import { verifyLog } from "../api.ts";
import { buttonFor, failureText, logChecker, logCheckIntro, logCheckLimits, logCheckRunningText, stateOf, type LogCheckState } from "../auditmodel.ts";
import { h } from "../dom.ts";

export function mountLogCheck(): { node: HTMLElement; close: () => void } {
  const checker = logChecker((key) => verifyLog(key));
  const button = h("button", { type: "button", id: "verify-log", class: "primary" }, "Verify the log");
  const result = h("p", { class: "log-result" });
  const when = h("p", { class: "row-meta" });
  const status = h("div", { class: "log-status", role: "status" }, result, when);
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const node = h(
    "section",
    { class: "panel log-check", "aria-labelledby": "log-check-title" },
    h("h2", { id: "log-check-title" }, "The event log"),
    h("p", { class: "row-meta" }, logCheckIntro),
    h("div", { class: "actions" }, button),
    status,
    problem,
    h("p", { class: "hint" }, logCheckLimits),
  );
  let closed = false;
  let state: LogCheckState = { kind: "fresh" };

  function render() {
    const look = buttonFor(checker.phase, state);
    button.textContent = look.label;
    button.setAttribute("aria-disabled", String(look.busy));
    button.setAttribute("aria-busy", String(look.busy));
    const line = state.kind === "intact" || state.kind === "broken" || state.kind === "busy" ? state.line : "";
    result.textContent = look.busy ? logCheckRunningText : line;
    result.className = state.kind === "broken" ? "log-result bad" : "log-result";
    when.textContent = state.kind === "intact" || state.kind === "broken" ? state.time : "";
    problem.hidden = state.kind !== "failed";
    problem.textContent = state.kind === "failed" ? failureText(state.error) : "";
  }

  async function verify() {
    const pending = checker.click();
    if (checker.phase === "checking") {
      state = { kind: "fresh" };
      render();
    }
    const outcome = await pending;
    if (closed || outcome.kind === "ignored") return;
    state = stateOf(outcome);
    render();
  }

  button.addEventListener("click", () => void verify());
  render();
  return {
    node,
    close: () => {
      closed = true;
    },
  };
}
