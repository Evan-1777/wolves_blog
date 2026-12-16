import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  base: "./",
  build: {
    outDir: "dist-admin",
    emptyOutDir: true,
    manifest: true,
    rollupOptions: {
      input: "src/admin/main.tsx",
    },
  },
});
