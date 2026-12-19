import type { RecordDetail } from "../api.ts";
import { changesButtonLabel } from "../changesmodel.ts";
import { bdi, h } from "../dom.ts";
import { dateTime, shortHash } from "../format.ts";
import { authorLabel, historyView, revisionSubject } from "../recordsmodel.ts";
import type { Store } from "../store.ts";
import { changesButtonId, changesPanel, changesPanelId } from "./changes.ts";
import type { ChangesView } from "./changescontrol.ts";

export function historyNode(detail: Pick<RecordDetail, "history" | "history_problem">, store: Pick<Store, "nameOf">, changes: ChangesView): HTMLElement {
  const view = historyView(detail);
  const nameOf = (id: string) => store.nameOf(id);
  return h(
    "section",
    { "aria-labelledby": "record-history" },
    h("h2", { id: "record-history" }, "History"),
    view.kind === "list"
      ? h(
          "ol",
          { class: "history record-history" },
          ...detail.history.map((rev, index) => {
            const open = changes.state?.commit === rev.commit;
            const button = h(
              "button",
              { type: "button", class: "changes-open", id: changesButtonId(index), "aria-expanded": String(open), "aria-controls": open ? changesPanelId : undefined, "aria-label": changesButtonLabel(rev) },
              "Changes",
            );
            button.addEventListener("click", () => changes.toggle(rev.commit));
            const subject = revisionSubject(rev);
            return h(
              "li",
              {},
              h("time", { datetime: rev.at }, dateTime(rev.at)),
              h("span", { class: "rev-what", title: subject }, h("strong", {}, bdi(authorLabel(rev.author, nameOf))), ": ", bdi(subject)),
              h("code", { class: "mono" }, shortHash(rev.commit)),
              button,
              open && changes.state !== null ? changesPanel(changes.state, changes.diff, changes) : null,
            );
          }),
        )
      : h("p", { class: "hint" }, view.text),
  );
}
