import { defineConfig } from "vite";

export default defineConfig({
  base: "/assets/public/",
  build: {
    outDir: "dist-public",
    emptyOutDir: true,
    manifest: true,
    cssCodeSplit: false,
    rollupOptions: {
      input: "src/public/main.ts",
    },
  },
});
