import { execFileSync } from "node:child_process";
import { existsSync, readdirSync, rmSync } from "node:fs";
import { join } from "node:path";

const outDir = join(import.meta.dirname, "dist");

const runtimeSource = () => {
  try {
    const dir = execFileSync("go", ["list", "-m", "-f", "{{.Dir}}", "github.com/wailsapp/wails/v3"], {
      cwd: import.meta.dirname,
      encoding: "utf8",
    }).trim();
    return join(dir, "internal", "runtime", "desktop", "@wailsio", "runtime", "src");
  } catch {
    throw new Error("The Wails runtime source was not found: `go list -m github.com/wailsapp/wails/v3` failed. Install Go and run the build inside the repository.");
  }
};

const keepPlaceholder = {
  name: "keep-placeholder",
  apply: "build" as const,
  buildStart() {
    if (!existsSync(outDir)) return;
    for (const entry of readdirSync(outDir)) {
      if (entry !== ".gitkeep") rmSync(join(outDir, entry), { recursive: true, force: true });
    }
  },
};

export default {
  root: import.meta.dirname,
  plugins: [keepPlaceholder],
  resolve: { alias: { "@wailsio/runtime": runtimeSource() } },
  build: { outDir, emptyOutDir: false },
};
