import { isRouteHash } from "./router.ts";
import { carriesLaunchToken } from "./session.ts";

export type HashAction = "reconnect" | "route" | "ignore";

const fragmentOf = (url: string): string => {
  const at = url.indexOf("#");
  return at < 0 ? "" : url.slice(at);
};

export function hashAction(newURL: string): HashAction {
  const fragment = fragmentOf(newURL);
  if (carriesLaunchToken(fragment)) return "reconnect";
  return isRouteHash(fragment) ? "route" : "ignore";
}
