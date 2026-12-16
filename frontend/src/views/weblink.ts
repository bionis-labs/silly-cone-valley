import { ApiError, messageOf, openWebLink } from "../api.ts";
import { announce, h } from "../dom.ts";
import { onceKey } from "../idempotency.ts";
import type { LinkRun } from "../markdown.ts";
import { webHostOf } from "../sourcemodel.ts";

function linkFailureText(error: unknown): string {
  if (error instanceof ApiError && error.code === "open_unavailable") return "The engine could not open your browser. Copy the address and open it there.";
  if (error instanceof ApiError && error.code === "invalid") return "That address cannot be opened from here.";
  return messageOf(error);
}

export const webLinks: LinkRun = (label, address) => {
  const host = webHostOf(address);
  if (host === null) return null;
  const attempt = onceKey();
  let busy = false;
  const problem = h("span", { class: "md-open-problem", role: "alert" });
  const link = h("button", { type: "button", class: "md-open" }, ...label);
  link.setAttribute("aria-label", `${link.textContent}, opens ${host}`);
  link.addEventListener("click", async () => {
    if (busy) return;
    busy = true;
    link.setAttribute("aria-disabled", "true");
    try {
      await openWebLink(address, attempt.for(address));
      attempt.done();
      problem.remove();
      announce(`Sent ${host} to your browser.`);
    } catch (error) {
      problem.textContent = ` ${linkFailureText(error)}`;
      link.parentElement?.append(problem);
    } finally {
      busy = false;
      link.removeAttribute("aria-disabled");
    }
  });
  return link;
};
