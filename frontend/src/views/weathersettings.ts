import { messageOf, setWeather } from "../api.ts";
import { announce, h } from "../dom.ts";
import { outsideOf, outsideText } from "../floorweather.ts";
import type { Store } from "../store.ts";
import { settingsSection, toast } from "./ui.ts";

export const weatherStatus = (store: Pick<Store, "weather">): string => {
  const wire = store.weather;
  if (wire === null || !wire.set) return "Off.";
  const outside = outsideOf(wire);
  return outside === null ? "Could not look up the weather just now." : `${outsideText(outside)}, ${outside.place}.`;
};

export function createWeatherSection(store: Store, scope: string): { node: HTMLElement; render: () => void } {
  const input = h("input", { type: "text", id: "settings-weather-place", maxlength: "80", autocomplete: "off", spellcheck: "false", "aria-describedby": "settings-weather-status" });
  const save = h("button", { type: "submit", "data-kind": "primary" }, "Save");
  const off = h("button", { type: "button" }, "Turn off");
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const status = h("p", { class: "row-meta", id: "settings-weather-status" });
  let busy = false;

  async function send(place: string | null) {
    if (busy) return;
    busy = true;
    save.disabled = off.disabled = true;
    problem.hidden = true;
    try {
      await setWeather(place);
      await store.refreshWeather();
      if (place === null) input.value = "";
      toast(place === null ? "Weather off." : `Weather on for ${place}.`);
    } catch (error) {
      problem.textContent = messageOf(error);
      problem.hidden = false;
      announce(problem.textContent);
    } finally {
      busy = false;
      render();
    }
  }

  const form = h(
    "form",
    { class: "setting" },
    h("label", { class: "field-label", for: "settings-weather-place" }, "City, or latitude and longitude"),
    h("div", { class: "actions" }, input, save, off),
    problem,
    status,
  );
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const place = input.value.trim();
    void send(place === "" ? null : place);
  });
  off.addEventListener("click", () => void send(null));

  function render() {
    const wire = store.weather;
    if (document.activeElement !== input && wire?.set) input.value = wire.place;
    status.textContent = weatherStatus(store);
    save.disabled = busy;
    off.disabled = busy || wire === null || !wire.set;
  }

  const node = settingsSection("settings-weather", "Weather", scope, h("p", { class: "hint" }, "Shows the sky outside the Floor's windows. The place is sent to open-meteo.com and nothing else leaves the app."), form);
  render();
  return { node, render };
}
