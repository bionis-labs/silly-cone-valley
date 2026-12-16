(function () {
  try {
    var state = JSON.parse(window.localStorage.getItem("scv.boot") || "null");
    if (!state || typeof state !== "object") return;
    var root = document.documentElement;
    var attributes = state.attributes || {};
    if (attributes["data-theme"] === "dark" || attributes["data-theme"] === "light") root.setAttribute("data-theme", attributes["data-theme"]);
    if (attributes["data-motion"] === "reduced" || attributes["data-motion"] === "full") root.setAttribute("data-motion", attributes["data-motion"]);
    var properties = state.properties || {};
    for (var name in properties) {
      var value = properties[name];
      if (typeof value !== "string") continue;
      if (/^--(day|night)-[a-z0-9-]+$/.test(name) && /^#[0-9a-f]{6}$/.test(value)) root.style.setProperty(name, value);
      if (name === "--text-scale" && /^[0-9]+(\.[0-9]+)?$/.test(value)) root.style.setProperty(name, value);
    }
  } catch (error) {
    return;
  }
})();
