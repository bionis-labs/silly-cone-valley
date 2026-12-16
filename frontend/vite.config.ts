import { existsSync, readdirSync, rmSync } from "node:fs";
import { join } from "node:path";
import { defineConfig } from "vite";

const enginePort = process.env.SCV_ENGINE_PORT;
const engine = `http://127.0.0.1:${enginePort}`;

const proxyToEngine = {
  target: engine,
  changeOrigin: true,
  configure: (proxy: { on: (event: "proxyReq", handler: (request: { setHeader: (name: string, value: string) => void }) => void) => void }) => {
    proxy.on("proxyReq", (request) => request.setHeader("origin", engine));
  },
};

const outDir = process.env.SCV_FRONTEND_OUT || join(import.meta.dirname, "dist");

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

export default defineConfig({
  plugins: [keepPlaceholder],
  build: { outDir, emptyOutDir: false, rollupOptions: { input: { index: join(import.meta.dirname, "index.html"), mini: join(import.meta.dirname, "mini.html"), mobile: join(import.meta.dirname, "mobile.html") } } },
  server: {
    host: "127.0.0.1",
    port: Number(process.env.SCV_DEV_PORT) || 9245,
    strictPort: true,
    proxy: enginePort ? { "/api": proxyToEngine, "/auth": proxyToEngine } : undefined,
  },
});
