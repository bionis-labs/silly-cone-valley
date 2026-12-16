import { digitsOf, iconPath, type PixelIcon } from "./pixelart.ts";

const SVG_NS = "http://www.w3.org/2000/svg";

export function pixelSvg(className: string, viewBox: string, path: string): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("class", className);
  svg.setAttribute("viewBox", viewBox);
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("focusable", "false");
  svg.setAttribute("shape-rendering", "crispEdges");
  const shape = document.createElementNS(SVG_NS, "path");
  shape.setAttribute("d", path);
  svg.append(shape);
  return svg;
}

export const pixelIcon = (name: PixelIcon): SVGSVGElement => pixelSvg("px-icon", "0 0 12 12", iconPath(name));

export function pixelDigits(count: number): SVGSVGElement {
  const { path, width } = digitsOf(count);
  return pixelSvg("px-digits", `0 0 ${width} 5`, path);
}
