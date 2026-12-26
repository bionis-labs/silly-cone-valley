import assert from "node:assert/strict";
import { test } from "node:test";

import type { ShareFile } from "../sharemodel.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { openLightbox } from "./lightbox.ts";

const page = installPage();

const picture = (n: number, name: string): ShareFile => ({ n, name, kind: "image", media: "image/png", size: 712_800, table: false, url: `/shared/s1/${n}/${name}` });
const three = [picture(1, "quote.png"), picture(2, "blocks.png"), picture(3, "chat.png")];

function open(pictures: readonly ShareFile[], at: number, save: ((file: ShareFile) => Promise<string>) | null = null) {
  page.reset({});
  const opener = new TestElement("button", page.fake);
  page.body.append(opener);
  openLightbox(pictures, at, opener as unknown as HTMLElement, save);
  const dialog = page.body.find("dialog")[0]!;
  const image = () => dialog.find("img")[0]!;
  const title = () => dialog.find("h2")[0]!.textContent;
  const press = (key: string) => dialog.fire("keydown", { key });
  return { dialog, opener, image, title, press };
}

test("it opens modally on the picture that was clicked, with its name, place in the set and size", () => {
  const { dialog, image, title } = open(three, 1);
  assert.equal(dialog.open, true);
  assert.equal(image().getAttribute("src"), "/shared/s1/2/blocks.png");
  assert.equal(title(), "blocks.png (2 of 3)");
  assert.match(dialog.textContent, /Image, 712.8 KB/);
});

test("the arrow keys and the arrow buttons step through the pictures and wrap at both ends", () => {
  const { dialog, image, title, press } = open(three, 0);
  press("ArrowRight");
  assert.equal(title(), "blocks.png (2 of 3)");
  press("ArrowLeft");
  press("ArrowLeft");
  assert.equal(image().getAttribute("src"), "/shared/s1/3/chat.png");
  const next = dialog.find("button").find((button) => button.getAttribute("data-way") === "next")!;
  next.fire("click");
  assert.equal(title(), "quote.png (1 of 3)");
  const previous = dialog.find("button").find((button) => button.getAttribute("data-way") === "previous")!;
  previous.fire("click");
  assert.equal(title(), "chat.png (3 of 3)");
});

test("one picture alone has no arrows and ignores the arrow keys", () => {
  const { dialog, title, press } = open([three[0]!], 0);
  assert.equal(dialog.find("button").filter((button) => button.className === "lightbox-step").length, 0);
  press("ArrowRight");
  assert.equal(title(), "quote.png");
});

test("a web page opens in the same sandboxed frame as its preview, filling the view, with the same download and close", async () => {
  const report: ShareFile = { n: 4, name: "report.html", kind: "html", media: "text/html", size: 2_300, table: false, url: "/shared/s1/4/report.html" };
  const saved: string[] = [];
  const { dialog, opener, title } = open([report], 0, async (file) => (saved.push(file.name), file.name));
  const frame = dialog.find("iframe")[0]!;
  assert.equal(title(), "report.html");
  assert.equal(frame.className, "lightbox-page");
  assert.equal(frame.getAttribute("src"), "/shared/s1/4/report.html?frame=1");
  assert.equal(frame.getAttribute("sandbox"), "allow-scripts allow-forms allow-popups allow-modals");
  assert.equal(dialog.find("img").length, 0);
  dialog.find("button").find((button) => button.className === "lightbox-save")!.fire("click");
  await page.settle();
  assert.deepEqual(saved, ["report.html"]);
  const close = dialog.find("button").find((button) => button.className === "lightbox-close")!;
  assert.equal(close.getAttribute("aria-label"), "Close the page");
  close.fire("click");
  await page.settle();
  assert.equal(page.body.find("dialog").length, 0);
  assert.equal(page.fake.activeElement, opener);
});

test("the X closes it", () => {
  const { dialog } = open(three, 0);
  dialog.find("button").find((button) => button.className === "lightbox-close")!.fire("click");
  assert.equal(dialog.open, false);
});

test("Download saves the picture on screen through the engine and says where it went", async () => {
  const saved: string[] = [];
  const { dialog, press } = open(three, 0, async (file) => {
    saved.push(file.name);
    return `${file.name.replace(".png", "")} (1).png`;
  });
  press("ArrowRight");
  dialog.find("button").find((button) => button.className === "lightbox-save")!.fire("click");
  await page.settle();
  assert.deepEqual(saved, ["blocks.png"]);
  assert.match(page.region.textContent, /Saved blocks \(1\)\.png to your Downloads folder/);
});

test("a failed save says so and the button works again", async () => {
  let tries = 0;
  const { dialog } = open(three, 0, async () => {
    tries += 1;
    throw new Error("The disk is full.");
  });
  const download = dialog.find("button").find((button) => button.className === "lightbox-save")!;
  download.fire("click");
  await page.settle();
  assert.match(page.region.textContent, /Could not save quote\.png/);
  assert.equal(download.getAttribute("aria-disabled"), null);
  download.fire("click");
  await page.settle();
  assert.equal(tries, 2);
});

test("without a way to save through the engine the button is a plain download link for the picture on screen", () => {
  const { dialog, press } = open(three, 0, null);
  press("ArrowRight");
  const link = dialog.find("a").find((node) => node.className.includes("lightbox-save"))!;
  assert.equal(link.getAttribute("href"), "/shared/s1/2/blocks.png?download=1");
  assert.equal(link.getAttribute("download"), "blocks.png");
});
