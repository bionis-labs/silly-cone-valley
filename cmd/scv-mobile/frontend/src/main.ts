import { mountConnections } from "../../../../frontend/src/views/remoteconnections.ts";
import { wailsApi } from "./api.ts";

const connections = mountConnections({
  root: document.getElementById("app")!,
  region: document.getElementById("announce")!,
  api: wailsApi,
  fragment: location.hash,
});
history.replaceState(null, "", location.pathname);
window.addEventListener("hashchange", () => {
  connections.dropped(location.hash);
  history.replaceState(null, "", location.pathname);
});
