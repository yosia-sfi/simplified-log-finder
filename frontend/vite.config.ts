import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import path from "node:path";

// FINDER_BACKEND is where `npm run dev` proxies /api. Inside Docker Compose it is the finder service.
const backend = process.env.FINDER_BACKEND ?? "http://127.0.0.1:8090";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: { alias: { "@": path.resolve(__dirname, "src") } },
  server: {
    host: true,
    proxy: { "/api": backend, "/healthz": backend },
  },
});
