const doc = document.documentElement;
const body = document.body;
const SVG = "http://www.w3.org/2000/svg";
const $$ = (selector, from = document) => [...from.querySelectorAll(selector)];

function node(tag, attrs = {}, ...children) {
  const element = tag.startsWith("svg:") ? document.createElementNS(SVG, tag.slice(4)) : document.createElement(tag);
  for (const [name, value] of Object.entries(attrs)) element.setAttribute(name, value);
  element.append(...children);
  return element;
}

const primary = parseHex(body.dataset.primary) ?? blue.primary;
const accent = parseHex(body.dataset.accent) ?? blue.accent;
for (const theme of ["day", "night"]) {
  const tokens = derive(primary, accent, theme);
  for (const name of tokenNames) doc.style.setProperty(`--${theme}-${cssToken[name]}`, tokens[name]);
}

const glyph = (name) => node("svg:svg", { class: "px-icon", viewBox: "0 0 12 12", "aria-hidden": "true", focusable: "false" }, node("svg:path", { d: iconPath(name in pixelIcons ? name : "records") }));

function digits(element, text = element.textContent.trim()) {
  const parts = text.split(/(\d+)/).filter(Boolean);
  const drawn = parts.map((part) => {
    if (!/^\d+$/.test(part)) return node("span", { "aria-hidden": "true" }, part);
    const cell = digitsOf(0).width + 1;
    const path = [...part].map((character, at) => `<path transform="translate(${at * cell} 0)" d="${digitsOf(Number(character)).path}"/>`).join("");
    const svg = node("svg:svg", { class: "px-digits", viewBox: `0 0 ${part.length * cell - 1} 5`, "aria-hidden": "true", focusable: "false" });
    svg.innerHTML = path;
    return svg;
  });
  element.replaceChildren(node("span", { class: "px-number" }, text), ...drawn);
}

$$("[data-demo]").forEach((demo) => {
  const lines = demo.innerHTML.replace(/^\s*\n/, "").trimEnd().split("\n");
  const indent = Math.min(...lines.filter((line) => line.trim()).map((line) => line.length - line.trimStart().length));
  const code = node("code", {}, lines.map((line) => line.slice(indent)).join("\n"));
  demo.after(node("details", {}, node("summary", {}, "Markup"), node("pre", { class: "command", tabindex: "0" }, code)));
});

$$("[data-digits]").forEach((element) => digits(element));
$$(".alert").forEach((alert) => alert.prepend(glyph("alert")));
$$(".empty-panel[data-icon]").forEach((panel) => panel.prepend(glyph(panel.dataset.icon)));

$$(".stepper-item").forEach((item) => {
  const state = item.dataset.state === "current" ? "current" : item.dataset.state;
  if (state === "current") item.setAttribute("aria-current", "step");
  const mark = node("span", { class: "stepper-mark", "aria-hidden": "true" });
  const at = [...item.parentElement.children].indexOf(item) + 1;
  if (state === "done") mark.append(glyph("check"));
  else {
    digits(mark, String(at));
    mark.firstChild.remove();
  }
  item.prepend(mark);
  if (state === "done") item.append(node("span", { class: "px-number" }, " (done)"));
});

$$("table.table").forEach((table) => {
  if (!table.parentElement.classList.contains("table-box")) {
    const box = node("div", { class: "table-box" });
    table.replaceWith(box);
    box.append(table);
  }
  const heads = $$("thead th", table).map((th) => th.textContent.trim());
  $$("tbody tr", table).forEach((row) => [...row.children].forEach((cell, at) => heads[at] && cell.setAttribute("data-label", heads[at])));
});

const themes = ["auto", "light", "dark"];
const themeNames = { auto: "Match system", light: "Daylight", dark: "Night" };
const stored = doc.dataset.theme ?? "auto";
const picker = node(
  "div",
  { class: "theme-pick seg", role: "group", "aria-label": "Theme" },
  ...themes.map((theme) => {
    const button = node("button", { type: "button", "aria-pressed": String(theme === stored), "data-theme-set": theme }, themeNames[theme]);
    button.addEventListener("click", () => {
      if (theme === "auto") delete doc.dataset.theme;
      else doc.dataset.theme = theme;
      try {
        localStorage.setItem("scv-docs-theme", theme);
      } catch {}
      $$("[data-theme-set]").forEach((other) => other.setAttribute("aria-pressed", String(other === button)));
    });
    return button;
  }),
);
document.querySelector("main").prepend(picker);

const cone = ["....##....", "....##....", "...####...", "...#..#...", "..######..", "..#....#..", ".########.", ".########.", "##########", "##########"];
const rail = document.querySelector("[data-rail]");
const sections = $$("main > section[id][data-label]");
const links = sections.map((section) => node("a", { href: `#${section.id}` }, glyph(section.dataset.icon ?? "records"), node("span", { class: "nav-label" }, section.dataset.label)));
const brand = node(
  "div",
  { class: "brand" },
  node("svg:svg", { class: "logo", viewBox: "0 0 10 10", "aria-hidden": "true", focusable: "false" }, node("svg:path", { d: pixelPath(cone) })),
);
const toggle = node("button", { type: "button", class: "nav-toggle", "aria-expanded": "false" }, glyph("more"), "Sections");
rail.dataset.menu = "closed";
toggle.addEventListener("click", () => {
  const open = rail.dataset.menu !== "open";
  rail.dataset.menu = open ? "open" : "closed";
  toggle.setAttribute("aria-expanded", String(open));
});
const list = node("ul", { class: "nav" }, ...links.map((link) => node("li", {}, link)));
list.addEventListener("click", () => {
  rail.dataset.menu = "closed";
  toggle.setAttribute("aria-expanded", "false");
});
rail.append(brand, toggle, node("nav", { "aria-label": "Sections" }, list));

function markCurrent() {
  if (!sections.length) return;
  const line = window.innerHeight * 0.3;
  const atEnd = window.innerHeight + window.scrollY >= doc.scrollHeight - 2;
  let current = atEnd ? sections.length - 1 : 0;
  if (!atEnd && window.scrollY > 8) sections.forEach((section, at) => section.getBoundingClientRect().top <= line && (current = at));
  links.forEach((link, at) => (at === current ? link.setAttribute("aria-current", "page") : link.removeAttribute("aria-current")));
}
window.addEventListener("scroll", markCurrent, { passive: true });
markCurrent();

const U = 20;
const SIDE = 3.6;
const GAP = 1.4;
const EDGE = 1.6;
const PLATE = 8;
const NS = (tag, attrs, ...children) => node(`svg:${tag}`, attrs, ...children);

function cuboid(i, j, w, d, z, height) {
  const p = (a, b, c) => `${((a - b) * U).toFixed(1)},${(((a + b) * U) / 2 - c).toFixed(1)}`;
  return {
    top: [p(i, j, z + height), p(i + w, j, z + height), p(i + w, j + d, z + height), p(i, j + d, z + height)].join(" "),
    left: [p(i, j + d, z), p(i + w, j + d, z), p(i + w, j + d, z + height), p(i, j + d, z + height)].join(" "),
    right: [p(i + w, j, z), p(i + w, j + d, z), p(i + w, j + d, z + height), p(i + w, j, z + height)].join(" "),
    middle: [(i + w / 2 - j - d / 2) * U, ((i + w / 2 + j + d / 2) * U) / 2 - z - height],
  };
}

const faces = (box) => [NS("polygon", { class: "lf", points: box.left }), NS("polygon", { class: "rt", points: box.right }), NS("polygon", { class: "tp", points: box.top })];

function wrap(text, room) {
  const lines = [""];
  for (const word of text.split(/\s+/)) {
    const last = lines.length - 1;
    if (lines[last] && `${lines[last]} ${word}`.length > room) lines.push(word);
    else lines[last] = `${lines[last]} ${word}`.trim();
  }
  return lines;
}

const ownText = (item) => [...item.childNodes].filter((child) => child.nodeType === 3).map((child) => child.textContent).join(" ").trim();

function drawIso(figure) {
  const layers = $$(":scope > ul > li", figure).map((item) => ({
    name: ownText(item),
    note: item.dataset.note ?? "",
    blocks: $$(":scope > ul > li", item).map((block) => ({ name: ownText(block), state: block.dataset.state ?? "built", size: Number(block.dataset.size ?? 2) })),
  }));
  if (!layers.length) return;
  const svg = NS("svg", { "aria-hidden": "true", focusable: "false" });
  const pitch = SIDE + GAP;
  let cursor = 0;
  let left = 0;
  let right = 0;
  for (const layer of layers) {
    const columns = Math.ceil(Math.sqrt(layer.blocks.length * 1.8)) || 1;
    const rows = Math.ceil(layer.blocks.length / columns) || 1;
    const width = columns * pitch - GAP + 2 * EDGE;
    const depth = rows * pitch - GAP + 2 * EDGE;
    const heights = layer.blocks.map((block) => (block.state === "planned" ? 14 : 10 + Math.min(5, Math.max(1, block.size)) * 10));
    const tall = Math.max(10, ...heights);
    const middle = ((width - depth) / 2) * U;
    const group = NS("g", { transform: `translate(${-middle} ${cursor + 52 + tall + PLATE})` });
    group.append(NS("g", { class: "plate" }, ...faces(cuboid(0, 0, width, depth, 0, PLATE))));
    group.append(NS("text", { class: "layer-name", x: middle, y: -tall - PLATE - 28 }, layer.name));
    group.append(NS("text", { class: "layer-note", x: middle, y: -tall - PLATE - 10 }, layer.note));
    layer.blocks.forEach((block, at) => {
      const box = cuboid(EDGE + (at % columns) * pitch, EDGE + Math.floor(at / columns) * pitch, SIDE, SIDE, PLATE, heights[at]);
      const lines = wrap(block.name, 12);
      const label = NS("text", { class: "label" });
      lines.forEach((line, n) => label.append(NS("tspan", { x: box.middle[0], y: box.middle[1] + 4 + (n - (lines.length - 1) / 2) * 13 }, line)));
      group.append(NS("g", { class: "blk", "data-state": block.state }, ...faces(box), label));
    });
    svg.append(group);
    left = Math.max(left, depth * U + middle);
    right = Math.max(right, width * U - middle);
    cursor += 52 + tall + PLATE + ((width + depth) * U) / 2 + 36;
  }
  const half = Math.max(left, right, 240) + 20;
  svg.setAttribute("viewBox", `${-half} 0 ${half * 2} ${Math.round(cursor)}`);
  svg.style.maxWidth = `${half * 2}px`;
  figure.prepend(svg);
  figure.dataset.drawn = "";
}

$$("figure.iso").forEach(drawIso);
