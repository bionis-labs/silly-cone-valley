import { h } from "../dom.ts";
import type { ImageRun } from "../markdown.ts";
import { imageRefUrl } from "../sharemodel.ts";

export const imageRefs = (runId: string): ImageRun => (alt, address, fallback) => {
  const src = imageRefUrl(runId, address);
  if (src === null) return null;
  const picture = h("img", { class: "md-image", src, alt, loading: "lazy", referrerpolicy: "no-referrer" });
  picture.addEventListener("error", () => picture.replaceWith(fallback()), { once: true });
  return picture;
};
