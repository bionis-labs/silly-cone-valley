import { readFileSync, writeFileSync } from "node:fs";
import { stripTypeScriptTypes } from "node:module";

const root = new URL("../..", import.meta.url).pathname;
const read = (path) => readFileSync(root + path, "utf8");
const skill = "drivers/skillfs/skills/scv-docs/";

const classes = new Set(
  ("app rail brand logo nav nav-label nav-toggle px-icon px-digits px-number content lede hint crumb section-title section-head section-actions " +
    "tally panel chip chips rows row row-title row-meta figures figure request command mono hash table table-box page-head page-head-text " +
    "page-purpose page-numbers page-number page-actions stepper stepper-item stepper-mark seg choice swatch empty-panel empty-title alert alert-title " +
    "alert-body card card-head card-who card-actions name role actions more-actions more-toggle more-list facts link-button preview-button primary danger quiet quiet-danger end count skip").split(" "),
);

function blocks(css) {
  const out = [];
  let depth = 0;
  let start = 0;
  let open = -1;
  for (let i = 0; i < css.length; i++) {
    const c = css[i];
    if (c === '"' || c === "'") {
      i = css.indexOf(c, i + 1);
    } else if (c === "{") {
      if (depth === 0) open = i;
      depth++;
    } else if (c === "}") {
      depth--;
      if (depth === 0) {
        out.push({ head: css.slice(start, open).trim(), body: css.slice(open + 1, i) });
        start = i + 1;
      }
    }
  }
  return out;
}

function selectors(list) {
  const out = [];
  let depth = 0;
  let last = 0;
  for (let i = 0; i <= list.length; i++) {
    if (list[i] === "(" || list[i] === "[") depth++;
    else if (list[i] === ")" || list[i] === "]") depth--;
    else if (i === list.length || (list[i] === "," && depth === 0)) {
      out.push(list.slice(last, i).trim());
      last = i + 1;
    }
  }
  return out;
}

function wanted(selector) {
  if (selector.includes("#")) return false;
  let bare = selector;
  while (/:not\([^()]*(\([^()]*\))?[^()]*\)/.test(bare)) bare = bare.replace(/:not\([^()]*(\([^()]*\))?[^()]*\)/, "");
  bare = bare.replace(/\[[^\]]*\]/g, "");
  return [...bare.matchAll(/\.([a-zA-Z][\w-]*)/g)].every(([, name]) => classes.has(name));
}

function select(css) {
  const out = [];
  for (const { head, body } of blocks(css)) {
    if (head.startsWith("@keyframes")) continue;
    if (head.startsWith("@media") || head.startsWith("@container")) {
      const inner = select(body);
      if (inner) out.push(`${head} {\n${inner}\n}`);
    } else if (head.startsWith("@")) {
      out.push(`${head} {${body}}`);
    } else {
      const kept = selectors(head).filter(wanted);
      if (kept.length) out.push(`${kept.join(", ")} {${body}}`);
    }
  }
  return out.join("\n");
}

const appCss = read("frontend/public/style.css");
const kept = select(appCss);
const frames = blocks(appCss)
  .filter(({ head }) => head.startsWith("@keyframes") && new RegExp(`animation[^;}]*\\b${head.split(/\s+/)[1]}\\b`).test(kept))
  .map(({ head, body }) => `${head} {${body}}`)
  .join("\n");

const script = (path) => stripTypeScriptTypes(read(path)).replace(/^export /gm, "").replace(/\b(clamp|hexRgb|rgbHex|memo|mixc|lighten|darken)\b/g, "doc_$1").replace(/\n{3,}/g, "\n\n");

const head = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<meta name="generator" content="scv-docs">
<script>try{var t=localStorage.getItem("scv-docs-theme");if(t==="light"||t==="dark")document.documentElement.dataset.theme=t}catch(e){}</script>
<style>
${kept}
${frames}
${read("tools/scv-docs/doc.css")}</style>
`;

const end = `</main>
</div>
</div>
<script>
(() => {
${script("frontend/src/colour.ts")}
${script("frontend/src/pixelart.ts")}
${read("tools/scv-docs/doc.js")}})();
</script>
</body>
</html>
`;

const outputs = { [`${skill}assets/head.html`]: head, [`${skill}assets/end.html`]: end };

if (process.argv.includes("--check")) {
  const stale = Object.entries(outputs).filter(([path, text]) => read(path) !== text);
  if (stale.length) {
    console.error(`scv-docs files are stale: ${stale.map(([path]) => path).join(", ")}. Run node tools/scv-docs/build.mjs`);
    process.exit(1);
  }
} else {
  for (const [path, text] of Object.entries(outputs)) writeFileSync(root + path, text);
}
