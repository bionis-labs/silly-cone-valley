#!/usr/bin/env bash
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo="$here/.."
cone="$repo/build/appicon.icon/Assets/cone.svg"
icon_json="$repo/build/appicon.icon/icon.json"
out="${1:-$repo/cmd/scv-mobile/android/icons}"

for required in "$cone" "$icon_json"; do
  if [ ! -f "$required" ]; then
    echo "missing $required" >&2
    exit 2
  fi
done
if ! command -v python3 >/dev/null 2>&1; then
  echo "python3 is needed to draw the icons" >&2
  exit 2
fi

python3 -I - "$cone" "$icon_json" "$out" <<'PY'
import json
import math
import os
import re
import shutil
import struct
import sys
import zlib

cone_path, json_path, out_dir = sys.argv[1:4]

svg = open(cone_path, encoding="utf-8").read()
group = re.search(r'<g transform="translate\(([-\d.]+) ([-\d.]+)\) scale\(([-\d.]+)\)">', svg)
if not group:
    sys.exit("cone.svg has no translate and scale group")
paths = re.findall(r'<path fill="(#[0-9A-Fa-f]{6})" d="([^"]+)"', svg)
if not paths:
    sys.exit("cone.svg has no filled path")


def rects_of(data):
    rects = []
    x = y = x0 = y0 = 0.0
    xs, ys = [], []
    for command, args in re.findall(r"([MmHhVvZz])([-\d.\s]*)", data):
        numbers = [float(n) for n in args.split()]
        if command == "M":
            x, y = numbers[0], numbers[1]
            xs, ys = [x], [y]
        elif command == "h":
            x += numbers[0]
            xs.append(x)
        elif command == "v":
            y += numbers[0]
            ys.append(y)
        elif command in "Zz":
            rects.append((min(xs), min(ys), max(xs) - min(xs), max(ys) - min(ys)))
        else:
            sys.exit("cone.svg uses a path command this script does not draw: " + command)
    return rects


layers = [(colour.upper(), rects_of(data)) for colour, data in paths]
width = max(x + w for _, rs in layers for x, y, w, h in rs)
height = max(y + h for _, rs in layers for x, y, w, h in rs)
CELL = 2
columns, rows = int(width) // CELL, int(height) // CELL
grid = [[None] * columns for _ in range(rows)]
for colour, rs in layers:
    for x, y, w, h in rs:
        for row in range(round(y / CELL), round((y + h) / CELL)):
            for column in range(round(x / CELL), round((x + w) / CELL)):
                grid[row][column] = colour


def runs_of(colour):
    spans = []
    for row in range(rows):
        column = 0
        while column < columns:
            if grid[row][column] != colour:
                column += 1
                continue
            start = column
            while column < columns and grid[row][column] == colour:
                column += 1
            spans.append((start, row, column - start))
    merged = {}
    for start, row, span in spans:
        merged.setdefault((start, span), []).append(row)
    boxes = []
    for (start, span), found in merged.items():
        found.sort()
        first = last = found[0]
        for row in found[1:] + [None]:
            if row is not None and row == last + 1:
                last = row
                continue
            boxes.append((start * CELL, first * CELL, span * CELL, (last - first + 1) * CELL))
            if row is not None:
                first = last = row
    return sorted(boxes, key=lambda b: (b[1], b[0]))


def pathdata(boxes):
    return "".join("M%d,%dh%dv%dh-%dz" % (x, y, w, h, w) for x, y, w, h in boxes)


fill = json.load(open(json_path))["fill"]["solid"]
red, green, blue = (round(float(part) * 255) for part in fill.split(":")[1].split(",")[:3])
background = "#%02X%02X%02X" % (red, green, blue)

CANVAS = 108
RADIUS = 33
farthest = max(
    math.hypot(px - width / 2, py - height / 2)
    for _, rs in layers
    for x, y, w, h in rs
    for px in (x, x + w)
    for py in (y, y + h)
)
scale = round(RADIUS * 0.97 / farthest, 3)
shift_x = round(CANVAS / 2 - width / 2 * scale, 3)
shift_y = round(CANVAS / 2 - height / 2 * scale, 3)

HEAD = (
    '<?xml version="1.0" encoding="utf-8"?>\n'
    '<vector xmlns:android="http://schemas.android.com/apk/res/android"\n'
    '    android:width="108dp"\n'
    '    android:height="108dp"\n'
    '    android:viewportWidth="108"\n'
    '    android:viewportHeight="108">\n'
    '    <group\n'
    '        android:scaleX="%s"\n'
    '        android:scaleY="%s"\n'
    '        android:translateX="%s"\n'
    '        android:translateY="%s">\n' % (scale, scale, shift_x, shift_y)
)
TAIL = "    </group>\n</vector>\n"


def vector(entries):
    body = ""
    for colour, alpha, data in entries:
        extra = "" if alpha == 1 else '\n            android:fillAlpha="%s"' % alpha
        body += (
            "        <path\n"
            '            android:fillColor="%s"%s\n'
            '            android:pathData="%s" />\n' % (colour, extra, data)
        )
    return HEAD + body + TAIL


LID, BODY, BAND = "#FF983A", "#DB771B", "#DBDBDB"
foreground = vector([(colour, 1, data) for colour, data in ((c.upper(), d) for c, d in paths)])
monochrome = vector(
    [("#FFFFFF", 0.4, pathdata(runs_of(BAND))), ("#FFFFFF", 0.7, pathdata(runs_of(BODY))), ("#FFFFFF", 1, pathdata(runs_of(LID)))]
)

ADAPTIVE = (
    '<?xml version="1.0" encoding="utf-8"?>\n'
    '<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">\n'
    '    <background android:drawable="@color/ic_launcher_background" />\n'
    '    <foreground android:drawable="@drawable/ic_launcher_foreground" />\n'
    '    <monochrome android:drawable="@drawable/ic_launcher_monochrome" />\n'
    "</adaptive-icon>\n"
)
COLOUR = (
    '<?xml version="1.0" encoding="utf-8"?>\n'
    "<resources>\n"
    '    <color name="ic_launcher_background">%s</color>\n'
    "</resources>\n" % background
)


def hex_rgb(colour):
    return tuple(int(colour[i : i + 2], 16) for i in (1, 3, 5))


def cell_rects():
    for colour in {c for c, _ in layers}:
        for x, y, w, h in runs_of(colour):
            yield hex_rgb(colour), x, y, w, h


tiles = list(cell_rects())
back = (red, green, blue)


def draw(size, shape):
    unit = 0.6 * size / width
    left = (size - width * unit) / 2
    top = (size - height * unit) / 2
    covered = [0.0] * (size * size)
    mix = [[0.0, 0.0, 0.0] for _ in range(size * size)]
    for colour, x, y, w, h in tiles:
        x0, x1 = left + x * unit, left + (x + w) * unit
        y0, y1 = top + y * unit, top + (y + h) * unit
        for py in range(int(y0), min(size, math.ceil(y1))):
            across_y = min(py + 1, y1) - max(py, y0)
            for px in range(int(x0), min(size, math.ceil(x1))):
                overlap = (min(px + 1, x1) - max(px, x0)) * across_y
                at = py * size + px
                covered[at] += overlap
                for k in range(3):
                    mix[at][k] += overlap * colour[k]
    pixels = bytearray()
    for py in range(size):
        for px in range(size):
            at = py * size + px
            inside = 0
            for sy in range(4):
                for sx in range(4):
                    u = (px + (sx + 0.5) / 4) / size - 0.5
                    v = (py + (sy + 0.5) / 4) / size - 0.5
                    if shape == "circle":
                        inside += u * u + v * v <= 0.25
                    else:
                        corner = 0.18
                        cx = max(abs(u) - (0.5 - corner), 0)
                        cy = max(abs(v) - (0.5 - corner), 0)
                        inside += cx * cx + cy * cy <= corner * corner
            rest = 1 - covered[at]
            pixels += bytes([round(mix[at][k] + rest * back[k]) for k in range(3)] + [round(255 * inside / 16)])
    return pixels


def png(size, pixels):
    def chunk(kind, data):
        body = kind + data
        return struct.pack(">I", len(data)) + body + struct.pack(">I", zlib.crc32(body))

    stride = size * 4
    raw = b"".join(b"\x00" + bytes(pixels[row * stride : (row + 1) * stride]) for row in range(size))
    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0))
        + chunk(b"IDAT", zlib.compress(raw, 9))
        + chunk(b"IEND", b"")
    )


res = os.path.join(out_dir, "res")
shutil.rmtree(res, ignore_errors=True)


def put(relative, data):
    path = os.path.join(res, relative)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "wb" if isinstance(data, bytes) else "w", **({} if isinstance(data, bytes) else {"encoding": "utf-8"})) as handle:
        handle.write(data)


put("values/ic_launcher_background.xml", COLOUR)
put("drawable/ic_launcher_foreground.xml", foreground)
put("drawable/ic_launcher_monochrome.xml", monochrome)
put("mipmap-anydpi-v26/ic_launcher.xml", ADAPTIVE)
put("mipmap-anydpi-v26/ic_launcher_round.xml", ADAPTIVE)
for density, size in (("mdpi", 48), ("hdpi", 72), ("xhdpi", 96), ("xxhdpi", 144), ("xxxhdpi", 192)):
    put("mipmap-%s/ic_launcher.png" % density, png(size, draw(size, "square")))
    put("mipmap-%s/ic_launcher_round.png" % density, png(size, draw(size, "circle")))
PY
echo "icons written to $out/res"
