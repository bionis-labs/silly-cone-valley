import { exchangeToken, isSessionEnded } from "./api.ts";

export type SessionOutcome = "ready" | "ended";

function launchToken(): string | null {
  return new URLSearchParams(location.hash.slice(1)).get("t");
}

export const carriesLaunchToken = (hash: string): boolean => (new URLSearchParams(hash.slice(1)).get("t") ?? "") !== "";

function clearFragment() {
  history.replaceState(null, "", location.pathname + location.search);
}

export async function establishSession(): Promise<SessionOutcome> {
  const token = launchToken();
  if (!token) return "ready";
  try {
    await exchangeToken(token);
  } catch (error) {
    if (!isSessionEnded(error)) throw error;
    clearFragment();
    return "ended";
  }
  clearFragment();
  return "ready";
}
