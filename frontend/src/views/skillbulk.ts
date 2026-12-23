import { fetchBulkProgress, installRecommended, isSessionEnded, messageOf, previewRecommended } from "../api.ts";
import { announce, fillSelect, h } from "../dom.ts";
import { visible } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import {
  bulkDialogTitle,
  bulkNoun,
  bulkNothingText,
  bulkProgressText,
  bulkResultText,
  bulkScopeOptions,
  bulkSummaryText,
  bulkTitle,
  catalogueTitle,
  hashesOf,
  skillProblem,
  totalSizeText,
  type BulkItem,
  type BulkReason,
  type BulkResult,
  type BulkReview,
  type BulkScope,
  type SkillPersona,
} from "../skillsmodel.ts";
import type { Store } from "../store.ts";
import { formDialog } from "./formdialog.ts";

const POLL_MS = 500;

export type Bulk = {
  dialog: HTMLDialogElement;
  start(scope: BulkScope, opener: HTMLElement): Promise<void>;
  busy(): boolean;
  close(): void;
};

export function createBulk(store: Store, options: { id: string; onDone(result: BulkResult): void; onChange(): void }): Bulk {
  const body = h("div", { class: "skill-bulk" });
  const modal = formDialog(options.id, bulkDialogTitle, true, body);
  const attempt = onceKey();
  let working = false;
  let closed = false;
  let abandoned = false;
  let poll: number | null = null;

  modal.dialog.addEventListener("close", () => {
    abandoned = true;
    stopPoll();
  });

  function stopPoll() {
    if (poll !== null) window.clearInterval(poll);
    poll = null;
  }

  function heading(text: string): HTMLElement {
    return h("h3", { id: `${options.id}-state`, tabindex: -1 }, text);
  }

  function focusHeading() {
    (body.querySelector(`#${options.id}-state`) as HTMLElement | null)?.focus({ preventScroll: true });
  }

  function paintProgress(label: "Reading" | "Installing", scope: BulkScope) {
    const bar = h("progress", { class: "skill-bulk-bar", "aria-label": `${label} ${bulkNoun(scope)}`, max: 1, value: 0 }) as HTMLProgressElement;
    const text = h("p", { class: "hint", id: `${options.id}-progress` }, bulkProgressText({ phase: "idle", done: 0, total: 0 }, label));
    body.replaceChildren(heading(`${label} ${bulkNoun(scope)}`), bar, text);
    stopPoll();
    poll = window.setInterval(async () => {
      try {
        const progress = await fetchBulkProgress();
        if (abandoned || closed) return;
        bar.max = Math.max(progress.total, 1);
        bar.value = Math.min(progress.done, bar.max);
        text.textContent = bulkProgressText(progress, label);
      } catch {
        stopPoll();
      }
    }, POLL_MS);
  }

  function reasons(list: BulkReason[], label: string, id: string): HTMLElement {
    return h(
      "div",
      { class: "skill-bulk-reasons", id },
      h("h4", {}, `${label} (${list.length})`),
      h("ul", { class: "rows", "aria-label": label }, ...list.map((entry) => h("li", { class: "skill-row" }, h("div", { class: "skill-main" }, h("p", { class: "skill-title" }, h("code", { class: "mono" }, visible(entry.name))), h("p", { class: "row-meta" }, visible(entry.reason)))))),
    );
  }

  function itemRow(item: BulkItem): HTMLElement {
    return h(
      "li",
      { class: "skill-row", id: `${options.id}-item-${item.name}` },
      h(
        "div",
        { class: "skill-main" },
        h("p", { class: "skill-title" }, h("code", { class: "mono" }, visible(item.name))),
        h("p", {}, visible(item.description)),
        h("p", { class: "row-meta" }, h("code", { class: "mono" }, `${visible(item.source)}@${item.commit.slice(0, 7)}`), ` · ${totalSizeText(item.size)}`),
        ...(item.skipped.length > 0 ? [h("p", { class: "row-meta" }, `Left out: ${item.skipped.map((name) => visible(name)).join("; ")}.`)] : []),
      ),
    );
  }

  function paintProblem(message: string, scope: BulkScope) {
    const close = h("button", { type: "button", class: "primary" }, "Close");
    close.addEventListener("click", () => modal.close());
    body.replaceChildren(heading(scope.scope === "catalogue" ? "The catalogue could not be read" : "The recommended skills could not be read"), h("p", { class: "field-error", role: "alert" }, message), h("div", { class: "actions" }, close));
    focusHeading();
  }

  function paintReview(scope: BulkScope, review: BulkReview) {
    if (review.items.length === 0) {
      const close = h("button", { type: "button", class: "primary" }, "Close");
      close.addEventListener("click", () => modal.close());
      body.replaceChildren(
        heading("Nothing to install"),
        h("p", {}, bulkNothingText(review, scope)),
        ...(review.failed.length > 0 ? [reasons(review.failed, "Could not be read", `${options.id}-failed`)] : []),
        h("div", { class: "actions" }, close),
      );
      announce(bulkNothingText(review, scope));
      focusHeading();
      return;
    }
    const install = h("button", { type: "button", class: "primary", id: `${options.id}-install` }, review.items.length === 1 ? "Install 1 skill" : `Install ${review.items.length} skills`);
    install.disabled = !store.can("skill.install_recommended");
    install.addEventListener("click", () => void run(scope, review));
    const cancel = h("button", { type: "button", class: "quiet", id: `${options.id}-cancel` }, "Cancel");
    cancel.addEventListener("click", () => {
      announce("Nothing was installed.");
      modal.close();
    });
    body.replaceChildren(
      heading("Review before you install"),
      h("p", { id: `${options.id}-summary` }, bulkSummaryText(review)),
      ...(review.failed.length > 0 ? [reasons(review.failed, "Could not be read, so not installed", `${options.id}-failed`)] : []),
      ...(review.left.length > 0 ? [h("details", { class: "skill-bulk-left" }, h("summary", {}, `Not part of this install (${review.left.length})`), reasons(review.left, "Not part of this install", `${options.id}-left`))] : []),
      h("ul", { class: "rows", "aria-label": "Skills that will be installed" }, ...review.items.map(itemRow)),
      h("div", { class: "actions" }, install, cancel),
    );
    announce(`Review ${review.items.length} skills before you install them. Nothing is installed yet.`);
    focusHeading();
  }

  function paintResult(result: BulkResult) {
    const close = h("button", { type: "button", class: "primary", id: `${options.id}-close` }, "Close");
    close.addEventListener("click", () => modal.close());
    body.replaceChildren(
      heading(bulkResultText(result)),
      ...(result.installed.length > 0 ? [h("p", { id: `${options.id}-installed` }, `Installed: ${result.installed.map((name) => visible(name)).join(", ")}.`)] : []),
      ...(result.already.length > 0 ? [h("p", { id: `${options.id}-already` }, `Already there: ${result.already.map((name) => visible(name)).join(", ")}.`)] : []),
      ...(result.failed.length > 0 ? [reasons(result.failed, "Failed", `${options.id}-failed`)] : []),
      h("div", { class: "actions" }, close),
    );
    announce(bulkResultText(result));
    focusHeading();
  }

  async function run(scope: BulkScope, review: BulkReview) {
    if (working) return;
    working = true;
    options.onChange();
    paintProgress("Installing", scope);
    const hashes = hashesOf(review);
    try {
      const result = await installRecommended(scope, hashes, attempt.for(JSON.stringify([scope, hashes])));
      attempt.done();
      stopPoll();
      if (closed) return;
      options.onDone(result);
      if (!abandoned) paintResult(result);
    } catch (error) {
      stopPoll();
      if (closed || isSessionEnded(error)) return;
      if (!abandoned) paintProblem(skillProblem(error, messageOf), scope);
    } finally {
      working = false;
      options.onChange();
    }
  }

  async function start(scope: BulkScope, opener: HTMLElement) {
    if (working) return;
    working = true;
    abandoned = false;
    options.onChange();
    paintProgress("Reading", scope);
    announce(`Reading ${bulkNoun(scope)}. Nothing is installed yet.`);
    modal.open(opener, focusHeading);
    try {
      const review = await previewRecommended(scope);
      stopPoll();
      if (closed || abandoned) return;
      working = false;
      paintReview(scope, review);
    } catch (error) {
      stopPoll();
      if (closed || isSessionEnded(error) || abandoned) return;
      paintProblem(skillProblem(error, messageOf), scope);
    } finally {
      working = false;
      options.onChange();
    }
  }

  return {
    dialog: modal.dialog,
    start,
    busy: () => working,
    close() {
      closed = true;
      stopPoll();
    },
  };
}

export type BulkControl = { node: HTMLElement; render(personas?: readonly Pick<SkillPersona, "role">[]): void };

export function createBulkControl(store: Store, bulk: Bulk): BulkControl {
  const select = h("select", { id: "skills-bulk-scope", "aria-label": "Roles to install for" }) as HTMLSelectElement;
  const button = h("button", { type: "button", id: "skills-bulk-start", "aria-haspopup": "dialog" }, bulkTitle);
  const whole = h("button", { type: "button", id: "skills-bulk-catalogue", "aria-haspopup": "dialog" }, catalogueTitle);
  const node = h("div", { class: "bulk-control", role: "group", "aria-label": bulkTitle }, select, button, whole);
  let chosen: "floor" | "all" = "floor";

  function render(personas: readonly Pick<SkillPersona, "role">[] = store.roster) {
    fillSelect(select, bulkScopeOptions(personas));
    select.value = chosen;
    button.disabled = bulk.busy() || !store.can("skill.preview_recommended");
    whole.disabled = button.disabled;
  }

  select.addEventListener("change", () => {
    chosen = select.value === "all" ? "all" : "floor";
  });
  button.addEventListener("click", () => void bulk.start({ scope: chosen }, button));
  whole.addEventListener("click", () => void bulk.start({ scope: "catalogue" }, whole));
  render();
  return { node, render };
}
