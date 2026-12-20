import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { createEngineSection } from "./enginesettings.ts";
import { createGithubSection } from "./githubsettings.ts";
import { createLaneSection } from "./lanesettings.ts";
import { createNotifySection } from "./notifysettings.ts";
import { createPairedPhones } from "./pairedphones.ts";
import { settingsSection } from "./ui.ts";
import { createWeatherSection } from "./weathersettings.ts";

export type MobileSettings = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileSettings(store: Store): MobileSettings {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Settings");
  const back = h("a", { class: "mobile-back", href: routeHref("more") }, "Back to More");
  const github = createGithubSection(store);
  const lane = createLaneSection(store);
  const notifications = createNotifySection(null);
  const weather = createWeatherSection(store);
  const engine = createEngineSection(store, { editableOnly: true });
  const paired = createPairedPhones(store);
  const phones = settingsSection("settings-phones", "Phones", paired.node);
  phones.hidden = true;
  let phonesLoaded = false;
  const node = h(
    "section",
    { class: "mobile-screen mobile-settings", "aria-labelledby": "mobile-title" },
    h("div", { class: "mobile-talk-head" }, back, heading),
    h("div", { class: "settings-sections" }, github.node, lane.node, notifications.node, weather.node, phones, engine.node),
  );
  void store.refreshGithub();
  void store.refreshWeather();
  return {
    node,
    render() {
      github.render();
      lane.render();
      weather.render();
      engine.render();
      const listed = store.can("snapshot.phones");
      phones.hidden = !listed;
      if (listed && !phonesLoaded) {
        phonesLoaded = true;
        void paired.load();
      }
    },
    stop() {
      notifications.stop();
      engine.stop();
    },
  };
}
