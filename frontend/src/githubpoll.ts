import type { Store } from "./store.ts";

export const GITHUB_POLL_MS = 20_000;

type Watched = Pick<Store, "connection" | "refreshGithub">;
type Page = Pick<Document, "visibilityState" | "addEventListener">;

export function startGithubPoll(store: Watched, page: Page, every: (run: () => void, ms: number) => void) {
  const read = () => {
    if (page.visibilityState !== "hidden" && store.connection === "live") void store.refreshGithub();
  };
  every(read, GITHUB_POLL_MS);
  page.addEventListener("visibilitychange", read);
}
