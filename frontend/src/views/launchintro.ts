import { introSeen, markIntroSeen, motionAllowed, sitePrefs, type PrefStore } from "../prefs.ts";
import { BAND_LAYERS, CAP_FROM, LAYERS, layoutOf, TEXT_CELLS, VOXELS, Y_SQUASH, Z_STEP, type IntroFrame, type IntroHost, type IntroSurface } from "../launchintro.ts";

export function paintCone(ctx: CanvasRenderingContext2D, frame: Pick<IntroFrame, "slabs" | "squash">, voxel: number, left: number, top: number, colour: (name: string) => string) {
  const rise = voxel * Z_STEP;
  const thickness = (z: number) => rise * (z >= CAP_FROM ? frame.squash : 1);
  const below = (z: number) => Array.from({ length: z }, (_, k) => thickness(k)).reduce((sum, value) => sum + value, 0);
  const total = LAYERS * rise;
  const flat = voxel * Y_SQUASH;
  for (const { z, lift } of frame.slabs) {
    const band = BAND_LAYERS.includes(z);
    const topColour = colour(band ? "--logo-band-lit" : "--logo-cone-lit");
    const frontColour = colour(band ? "--logo-band-dark" : "--logo-cone-dark");
    const height = Math.round(thickness(z));
    const base = top + total - below(z) - thickness(z) - lift * voxel;
    for (const cell of VOXELS[z]) {
      const x = left + cell.x * voxel;
      const y = Math.round(base + cell.y * flat);
      ctx.fillStyle = topColour;
      ctx.fillRect(x, y, voxel, Math.ceil(flat));
      if (cell.front) {
        ctx.fillStyle = frontColour;
        ctx.fillRect(x, y + Math.ceil(flat), voxel, height);
      }
    }
  }
}

function surfaceOf(root: HTMLElement): IntroSurface {
  const overlay = document.createElement("div");
  overlay.className = "launch-intro";
  overlay.setAttribute("aria-hidden", "true");
  const canvas = document.createElement("canvas");
  overlay.append(canvas);
  root.append(overlay);
  const ctx = canvas.getContext("2d")!;
  const colour = (name: string) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return {
    paint(frame: IntroFrame) {
      const ratio = window.devicePixelRatio || 1;
      const width = Math.round(window.innerWidth * ratio);
      const height = Math.round(window.innerHeight * ratio);
      if (canvas.width !== width || canvas.height !== height) Object.assign(canvas, { width, height });
      const layout = layoutOf(width, height);
      ctx.clearRect(0, 0, width, height);
      paintCone(ctx, frame, layout.voxel, layout.coneLeft, layout.coneTop, colour);
      if (frame.sparkle !== null) {
        ctx.fillStyle = colour("--accent");
        const { x, y, arm } = frame.sparkle;
        const cx = layout.coneLeft + Math.round(x * layout.voxel);
        const cy = layout.coneTop + Math.round(y * layout.voxel);
        const half = Math.max(1, Math.floor(layout.voxel / 4));
        ctx.fillRect(cx, cy, half, half);
        for (let step = 1; step <= arm; step += 1) {
          const reach = step * half;
          for (const [dx, dy] of [[1, 0], [-1, 0], [0, 1], [0, -1]]) ctx.fillRect(cx + dx * reach, cy + dy * reach, half, half);
        }
      }
      for (const dot of TEXT_CELLS) {
        if (dot.x >= frame.textColumns) continue;
        ctx.fillStyle = colour(dot.hyphen ? "--logo-hyphen" : "--text");
        ctx.fillRect(layout.textLeft + dot.x * layout.cell, layout.textTop + dot.y * layout.cell, layout.cell, layout.cell);
      }
      overlay.style.opacity = String(frame.alpha);
    },
    remove: () => overlay.remove(),
  };
}

export function browserIntro(prefs: PrefStore = sitePrefs, root: HTMLElement = document.body): IntroHost {
  return {
    allowed: () => motionAllowed(prefs.get().motion, window.matchMedia("(prefers-reduced-motion: reduce)").matches),
    visible: () => !document.hidden,
    onVisible(run) {
      const check = () => {
        if (!document.hidden) run();
      };
      document.addEventListener("visibilitychange", check);
      window.addEventListener("focus", check);
      return () => {
        document.removeEventListener("visibilitychange", check);
        window.removeEventListener("focus", check);
      };
    },
    seen: () => introSeen(),
    markSeen: () => markIntroSeen(),
    now: () => performance.now(),
    next: (run) => requestAnimationFrame(run),
    stop: (id) => cancelAnimationFrame(id),
    show: () => surfaceOf(root),
    onSkip(run) {
      const skip = () => run();
      window.addEventListener("keydown", skip, true);
      window.addEventListener("pointerdown", skip, true);
      return () => {
        window.removeEventListener("keydown", skip, true);
        window.removeEventListener("pointerdown", skip, true);
      };
    },
  };
}
