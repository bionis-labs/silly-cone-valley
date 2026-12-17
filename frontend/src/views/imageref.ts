import { h } from "../dom.ts";
import type { ImageRun } from "../markdown.ts";
import { imageRefUrl, type ShareFile } from "../sharemodel.ts";
import { openLightbox } from "./lightbox.ts";

const nameOf = (alt: string, address: string): string => alt.trim() || (address.split(/[\\/]/).pop() ?? "").trim() || "Picture";

export const imageRefs = (runId: string): ImageRun => {
  const pictures: ShareFile[] = [];
  return (alt, address, fallback) => {
    const src = imageRefUrl(runId, address);
    if (src === null) return null;
    const file: ShareFile = { n: pictures.length + 1, name: nameOf(alt, address), kind: "image", media: "", size: 0, table: false, url: src };
    pictures.push(file);
    const picture = h("img", { class: "md-image", src, alt, loading: "lazy", referrerpolicy: "no-referrer" });
    const open = h("button", { type: "button", class: "md-image-open", "aria-label": `Open ${file.name} full size` }, picture);
    open.addEventListener("click", () => openLightbox(pictures, pictures.indexOf(file), open, null));
    picture.addEventListener("error", () => open.replaceWith(fallback()), { once: true });
    return open;
  };
};
