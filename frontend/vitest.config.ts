import { defineConfig } from "vitest/config";
import path from "node:path";

export default defineConfig({
  resolve: { alias: { "@": path.resolve(__dirname, "src") } },
  test: {
    environment: "node",
    include: ["src/**/*.test.ts", "src/**/*.test.tsx"],
    testTimeout: 30000,
    // The Pact test files all write the one pact file finder-frontend-finder-backend.json. Running the
    // files one after the other keeps two workers from merging into it at the same time.
    fileParallelism: false,
  },
});
