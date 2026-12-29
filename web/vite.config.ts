import { readFileSync } from "node:fs";
import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  define: {
    __APP_VERSION__: JSON.stringify(readFileSync(path.resolve(import.meta.dirname, "../VERSION"), "utf8").trim()),
  },
  resolve: {
    alias: [
      { find: "@", replacement: path.resolve(import.meta.dirname, "./src") },
      // The reader of receipts needs the CPU alone: the default build, for GPUs too, is twice the size.
      { find: /^onnxruntime-web$/, replacement: "onnxruntime-web/wasm" },
    ],
  },
  worker: { format: "es" },
  build: {
    // Every supported browser has modulepreload; skips a script on the static home page.
    modulePreload: { polyfill: false },
    rolldownOptions: {
      // home.html is prerendered by scripts/prerender.mjs after the build.
      input: {
        index: path.resolve(import.meta.dirname, "index.html"),
        home: path.resolve(import.meta.dirname, "home.html"),
      },
    },
  },
  server: {
    // Keep the browser's Host: the API refuses mutations, and the socket, whose Origin differs. ws: the socket too.
    // /mcp and /.well-known: AI agents.
    proxy: {
      "/api": { target: "http://localhost:8080", changeOrigin: false, ws: true },
      "/mcp": { target: "http://localhost:8080", changeOrigin: false },
      "/.well-known": { target: "http://localhost:8080", changeOrigin: false },
    },
  },
});
