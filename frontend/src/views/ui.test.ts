import assert from "node:assert/strict";
import { test } from "node:test";

import { h } from "../dom.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { alertBox, emptyState, moreActions, pageHead, pixelDigits, pixelIcon, sectionHead, showCount, showHeadNumbers, skeleton, stepper, titleWithCount, toast } from "./ui.ts";

const page = installPage();

const asTest = (node: Element): TestElement => node as unknown as TestElement;

test("pixel icons and digits are drawings only: hidden, not focusable, crisp", () => {
  for (const svg of [pixelIcon("inbox"), pixelDigits(12)].map(asTest)) {
    assert.equal(svg.tag, "svg");
    assert.equal(svg.getAttribute("aria-hidden"), "true");
    assert.equal(svg.getAttribute("focusable"), "false");
    assert.equal(svg.getAttribute("shape-rendering"), "crispEdges");
  }
  assert.equal(asTest(pixelDigits(12)).getAttribute("viewBox"), "0 0 7 5");
});

test("a count hides at zero, keeps the number as text for a screen reader, and ticks only when the number changes", () => {
  const count = asTest(h("span", { class: "count" }));
  const element = count as unknown as HTMLElement;
  showCount(element, 0, "0 waiting");
  assert.equal(count.hidden, true);
  assert.equal(count.dataset.tick, undefined);
  showCount(element, 3, "3 waiting");
  assert.equal(count.hidden, false);
  assert.equal(count.getAttribute("aria-label"), "3 waiting");
  assert.equal(count.find("span").find((span) => span.className === "px-number")!.textContent, "3");
  assert.equal(count.dataset.tick, "a");
  showCount(element, 3, "3 waiting");
  assert.equal(count.dataset.tick, "a", "the same number does not tick again");
  showCount(element, 4, "4 waiting");
  assert.equal(count.dataset.tick, "b");
});

test("the first number a count shows does not tick, so a page load is still", () => {
  const count = asTest(h("span", { class: "count" }));
  showCount(count as unknown as HTMLElement, 5, "5 waiting");
  assert.equal(count.dataset.tick, undefined);
});

test("a page head has one focusable h1, an optional purpose, numbers as a description list and actions", () => {
  const head = asTest(pageHead({ title: "Inbox", purpose: "What needs you.", numbers: [{ label: "Waiting", value: 2 }], actions: [h("button", { type: "button" }, "Refresh")] }));
  assert.equal(head.tag, "header");
  assert.deepEqual(head.find("h1").map((node) => [node.textContent, node.getAttribute("tabindex")]), [["Inbox", "-1"]]);
  assert.equal(head.find("p")[0].textContent, "What needs you.");
  assert.deepEqual(head.find("dt").map((node) => node.textContent), ["Waiting"]);
  assert.equal(head.find("dd")[0].textContent, "2");
  assert.equal(head.find("button")[0].textContent, "Refresh");
  assert.deepEqual(asTest(pageHead({ title: "Bare" })).find("p"), []);
});

test("a stepper is an ordered list that marks the current step and says which are done", () => {
  const steps = asTest(stepper("Setup steps", [{ label: "Welcome", state: "done" }, { label: "Add a project", state: "current" }, { label: "You are set", state: "next" }]));
  assert.equal(steps.tag, "ol");
  assert.equal(steps.getAttribute("aria-label"), "Setup steps");
  const items = steps.find("li");
  assert.deepEqual(items.map((item) => item.getAttribute("aria-current")), [null, "step", null]);
  assert.deepEqual(items.map((item) => item.textContent), ["Welcome, done", "Add a project", "You are set"]);
});

test("empty, alert and loading states carry words, not only pictures", () => {
  const empty = asTest(emptyState({ icon: "inbox", title: "Nothing needs you", body: "Questions show up here." }));
  assert.equal(empty.textContent, "Nothing needs youQuestions show up here.");
  const alert = asTest(alertBox("danger", "The engine stopped", "Start it again."));
  assert.equal(alert.getAttribute("data-tone"), "danger");
  assert.equal(alert.textContent, "The engine stoppedStart it again.");
  const loading = asTest(skeleton(3, "Loading the inbox"));
  assert.equal(loading.getAttribute("role"), "status");
  assert.equal(loading.getAttribute("aria-label"), "Loading the inbox");
  assert.equal(loading.find("span").length, 3);
});

test("a section heading reads its count in words and draws it in pixels, and redraws only when it changes", () => {
  const { head, heading } = sectionHead("Requests from Claude Code", { id: "requests-title", count: 2, actions: [h("button", { type: "button" }, "Open all")] });
  const node = asTest(heading);
  assert.equal(node.tag, "h2");
  assert.equal(node.id, "requests-title");
  assert.equal(node.textContent, "Requests from Claude Code (2)");
  assert.equal(node.find("svg").length, 1);
  assert.equal(asTest(head).find("button")[0].textContent, "Open all");
  const drawn = node.find("span")[0];
  titleWithCount(heading, "Requests from Claude Code", 2);
  assert.equal(node.find("span")[0], drawn, "the same count keeps its nodes");
  titleWithCount(heading, "Requests from Claude Code", 0);
  assert.equal(node.textContent, "Requests from Claude Code");
  assert.equal(node.find("svg").length, 0);
});

test("the numbers of a page head change in place and hide when there are none", () => {
  const head = pageHead({ title: "Inbox", numbers: [{ label: "Waiting", value: 1 }] });
  showHeadNumbers(head, [{ label: "Waiting", value: 4 }]);
  const list = asTest(head).find("dl")[0];
  assert.equal(list.find("dd")[0].textContent, "4");
  assert.equal(list.hidden, false);
  assert.equal(list.find("dd")[0].getAttribute("data-tick"), null, "the first numbers a page shows do not tick");
  showHeadNumbers(head, [{ label: "Waiting", value: 5 }, { label: "Done", value: 2 }]);
  assert.deepEqual(list.find("dd").map((dd) => dd.getAttribute("data-tick")), ["", null], "only the number that changed ticks");
  showHeadNumbers(head, []);
  assert.equal(list.hidden, true);
});

const shelf = () => {
  page.reset({});
  const toasts = asTest(h("div", { id: "toasts" }));
  page.body.append(toasts);
  return toasts;
};

test("a toast is announced once, shows its words, and keeps at most three", async () => {
  const toasts = shelf();
  toast("Allowed once for Dinesh.", { tone: "info" });
  await page.settle();
  assert.equal(page.region.textContent, "Allowed once for Dinesh.");
  for (const text of ["two", "three", "four"]) toast(text, { tone: "problem" });
  assert.deepEqual(toasts.find("p").map((node) => node.textContent), ["two", "three", "four"]);
});

test("a confirmation toast leaves by itself; a problem or a toast with an action stays until dismissed", async () => {
  const toasts = shelf();
  toast("Saved.");
  toast("The engine refused it.", { tone: "problem" });
  let undone = 0;
  toast("Sent home.", { action: { label: "Hire back", run: () => undone++ } });
  await page.settle();
  assert.deepEqual(toasts.find("p").map((node) => node.textContent), ["The engine refused it.", "Sent home."]);
  const action = toasts.find("button").find((button) => button.textContent === "Hire back")!;
  action.fire("click");
  assert.equal(undone, 1);
  assert.deepEqual(toasts.find("p").map((node) => node.textContent), ["The engine refused it."]);
  const close = toasts.find("button").find((button) => button.getAttribute("aria-label") === "Dismiss")!;
  close.fire("click");
  assert.equal(toasts.find("p").length, 0);
});

test("dismissing a toast that holds focus gives focus to the page", () => {
  const toasts = shelf();
  const main = asTest(h("main", { id: "main", tabindex: -1 }));
  page.body.append(main);
  toast("The engine refused it.", { tone: "problem" });
  const close = toasts.find("button")[0];
  close.focus();
  close.fire("click");
  assert.equal(page.fake.activeElement, main);
});

test("without a shelf a toast is still announced", async () => {
  page.reset({});
  assert.equal(toast("Saved."), null);
  await page.settle();
  assert.equal(page.region.textContent, "Saved.");
});

test("a more menu closes on Escape and returns focus to its toggle, and closes after a choice", () => {
  let chosen = 0;
  const item = h("button", { type: "button", onclick: () => chosen++ }, "Cancel the task");
  const menu = asTest(moreActions("More actions", [item]));
  const toggle = menu.find("summary")[0];
  assert.equal(toggle.textContent, "More actions");
  menu.setAttribute("open", "");
  menu.fire("keydown", { key: "Escape" });
  assert.equal(menu.getAttribute("open"), null);
  assert.equal(page.fake.activeElement, toggle);
  menu.setAttribute("open", "");
  asTest(item).fire("click");
  assert.equal(chosen, 1);
  assert.equal(menu.getAttribute("open"), null);
});
