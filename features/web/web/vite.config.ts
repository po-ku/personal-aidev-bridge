import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  build: {
    outDir: "dist",
    emptyOutDir: true,
    // Mermaid is lazy-loaded as separate (large) chunks; the initial bundle split is
    // verified by the web integration test, so the generic size warning is noise.
    chunkSizeWarningLimit: 4000,
  },
  test: {
    globals: true,
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
  },
});
