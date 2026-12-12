import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// Builds into ../public/dist, which `go build` embeds. Nothing is loaded from a CDN.
export default defineConfig({
  plugins: [react()],
  base: "/",
  build: {
    outDir: "../public/dist",
    emptyOutDir: true,
    sourcemap: false,
    modulePreload: { polyfill: false },
  },
  server: {
    // `npm run dev` next to `terp serve` on :8080
    proxy: { "/api": "http://127.0.0.1:8080" },
  },
});
