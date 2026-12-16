import { iconPath, type PixelIcon } from "./pixelart.ts";

export const maskedIcons = ["dot", "bang", "check", "close", "alert", "chevronRight", "chevronDown", "arrowDown"] as const satisfies readonly PixelIcon[];

const kebab = (name: string): string => name.replace(/[A-Z]/g, (letter) => `-${letter.toLowerCase()}`);

const encode = (svg: string): string => svg.replaceAll("<", "%3C").replaceAll(">", "%3E").replaceAll("#", "%23");

export const maskUrl = (name: PixelIcon): string =>
  `url("data:image/svg+xml,${encode(`<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 12 12' shape-rendering='crispEdges'><path d='${iconPath(name)}'/></svg>`)}")`;

export function maskSheet(): string {
  return `:root {\n${maskedIcons.map((name) => `  --px-${kebab(name)}: ${maskUrl(name)};`).join("\n")}\n}\n`;
}
