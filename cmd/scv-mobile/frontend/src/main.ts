import { wailsApi } from "./api.ts";
import { mountConnections } from "./connections.ts";

const connections = mountConnections({
  root: document.getElementById("app")!,
  region: document.getElementById("announce")!,
  api: wailsApi,
  copy: (text) => navigator.clipboard.writeText(text),
  fragment: location.hash,
});
history.replaceState(null, "", location.pathname);
window.addEventListener("hashchange", () => {
  connections.dropped(location.hash);
  history.replaceState(null, "", location.pathname);
});
