import { h } from "./dom.ts";

const SVG_NS = "http://www.w3.org/2000/svg";
const MARK_SHAPES: ReadonlyArray<readonly [string, string]> = [
  ["body", "M48 56h160v16h-160Z M48 72h160v16h-160Z M64 104h128v16h-128Z M64 120h128v16h-128Z M80 136h96v16h-96Z M80 152h96v16h-96Z M96 168h64v16h-64Z M96 184h64v16h-64Z M112 200h32v16h-32Z M112 216h32v16h-32Z"],
  ["rim", "M16 24h224v16h-224Z M32 40h192v16h-192Z"],
  ["band", "M64 88h128v16h-128Z"],
];

export const connectingText = (name: string | null): string => (name === null ? "Connecting" : `Connecting to ${name}`);

export type ConnectingCover = { node: HTMLElement; show: (name: string | null) => void; hide: () => void };

function mark(): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("class", "cover-mark");
  svg.setAttribute("viewBox", "0 0 256 256");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("focusable", "false");
  svg.setAttribute("shape-rendering", "crispEdges");
  for (const [part, path] of MARK_SHAPES) {
    const shape = document.createElementNS(SVG_NS, "path");
    shape.setAttribute("class", part);
    shape.setAttribute("d", path);
    svg.append(shape);
  }
  return svg;
}

export function createConnectingCover(): ConnectingCover {
  const text = h("p", { class: "cover-text" });
  const node = h("div", { class: "connecting-cover", role: "status", hidden: true }, mark(), text);
  return {
    node,
    show(name) {
      text.textContent = connectingText(name);
      node.hidden = false;
    },
    hide() {
      node.hidden = true;
    },
  };
}
