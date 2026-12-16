import { defineConfig } from "vite";

export default defineConfig({
  base: "/assets/public/",
  build: {
    outDir: "dist-public",
    emptyOutDir: true,
    cssCodeSplit: false,
    rollupOptions: {
      input: "src/public/main.ts",
      output: {
        entryFileNames: "public.js",
        chunkFileNames: "chunks/[name]-[hash].js",
        assetFileNames: (assetInfo) => {
          if (assetInfo.name?.endsWith(".css")) {
            return "public.css";
          }
          return "assets/[name]-[hash][extname]";
        },
      },
    },
  },
});
