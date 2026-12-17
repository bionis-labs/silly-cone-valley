import type { PullRequestInfo } from "../api.ts";
import { chip, h } from "../dom.ts";
import { pullRequestLine, type PullRequestLine } from "../rootsmodel.ts";

export type PullRequestControls = {
  openInBrowser: (info: PullRequestInfo) => void;
  act: (label: string, work: () => Promise<unknown>, done: string, names: { id: string; classes?: string; aria?: string }) => HTMLElement;
  ready: (root: string) => Promise<unknown>;
  merge: (root: string) => Promise<unknown>;
};

export function pullRequestActions(pulls: readonly PullRequestInfo[], controls: PullRequestControls): HTMLElement | null {
  if (pulls.length === 0) return null;
  const several = pulls.length > 1;
  return h("ul", { class: "pull-requests", "aria-label": "Pull requests" }, ...pulls.map((info) => rowOf(pullRequestLine(info, several), info, controls, several)));
}

function rowOf(line: PullRequestLine, info: PullRequestInfo, controls: PullRequestControls, several: boolean): HTMLElement {
  const browser = h("button", { type: "button", id: `pull-open-${info.root}`, "aria-label": line.openLabel }, "Open in browser");
  browser.addEventListener("click", () => controls.openInBrowser(info));
  return h(
    "li",
    { class: "pull-request" },
    several ? h("code", { class: "mono" }, info.root) : null,
    line.status === "" ? null : h("p", { class: "chips" }, chip(line.status, line.tone)),
    h(
      "div",
      { class: "actions" },
      info.phase === "draft" ? controls.act("Open for review", () => controls.ready(info.root), "The pull request is open for review.", { id: `pull-ready-${info.root}`, classes: "primary", aria: line.readyLabel }) : null,
      info.phase === "open" ? controls.act("Merge", () => controls.merge(info.root), "The pull request was merged.", { id: `pull-merge-${info.root}`, classes: "primary", aria: line.mergeLabel }) : null,
      browser,
    ),
  );
}
