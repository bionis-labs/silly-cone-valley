import { readFileSync, writeFileSync } from "node:fs";
import { deflateSync, crc32 } from "node:zlib";

const root = new URL("..", import.meta.url);
const source = new URL("frontend/public/favicon.svg", root);
const outputs = { template: new URL("drivers/desktop/tray-template.png", root), colour: new URL("drivers/desktop/tray-colour.png", root) };
const CANVAS = 44;
const CELL = 16;
const SCALE = 3;
const STRIPE = new Set(["#C2C2C2", "#FFFFFF"]);

function encode(width, height, rgba) {
  const chunk = (type, body) => {
    const head = Buffer.alloc(8);
    head.writeUInt32BE(body.length, 0);
    head.write(type, 4, "latin1");
    const tail = Buffer.alloc(4);
    tail.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), body])), 0);
    return Buffer.concat([head, body, tail]);
  };
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width, 0);
  header.writeUInt32BE(height, 4);
  header.set([8, 6, 0, 0, 0], 8);
  const rows = Buffer.alloc((width * 4 + 1) * height);
  for (let y = 0; y < height; y++) rgba.copy(rows, y * (width * 4 + 1) + 1, y * width * 4, (y + 1) * width * 4);
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk("IHDR", header), chunk("IDAT", deflateSync(rows, { level: 9 })), chunk("IEND", Buffer.alloc(0))]);
}


const paths = [...readFileSync(source, "utf8").matchAll(/<path fill="(#[0-9A-Fa-f]{6})" d="([^"]+)"/g)];
const cells = new Map();
for (const [, fill, d] of paths) {
  for (const [, x, y, w, h] of d.matchAll(/M(\d+) (\d+)h(\d+)v(\d+)h-\d+Z/g)) {
    for (let cy = +y / CELL; cy < (+y + +h) / CELL; cy++) {
      for (let cx = +x / CELL; cx < (+x + +w) / CELL; cx++) cells.set(`${cx},${cy}`, fill.toUpperCase());
    }
  }
}
const xs = [...cells.keys()].map((key) => +key.split(",")[0]);
const ys = [...cells.keys()].map((key) => +key.split(",")[1]);
const minX = Math.min(...xs);
const minY = Math.min(...ys);
const maxY = Math.max(...ys);
const offsetX = Math.floor((CANVAS - (Math.max(...xs) - minX + 1) * SCALE) / 2);
const offsetY = Math.floor((CANVAS - (Math.max(...ys) - minY + 1) * SCALE) / 2);

const template = Buffer.alloc(CANVAS * CANVAS * 4);
const colour = Buffer.alloc(CANVAS * CANVAS * 4);
for (const [key, fill] of cells) {
  const [cx, cy] = key.split(",").map(Number);
  const rgb = [1, 3, 5].map((i) => parseInt(fill.slice(i, i + 2), 16));
  for (let dy = 0; dy < SCALE; dy++) {
    for (let dx = 0; dx < SCALE; dx++) {
      const at = ((offsetY + (maxY - cy) * SCALE + dy) * CANVAS + offsetX + (cx - minX) * SCALE + dx) * 4;
      colour.set([...rgb, 255], at);
      template.set([0, 0, 0, STRIPE.has(fill) ? 0 : 255], at);
    }
  }
}

writeFileSync(outputs.template, encode(CANVAS, CANVAS, template));
writeFileSync(outputs.colour, encode(CANVAS, CANVAS, colour));
