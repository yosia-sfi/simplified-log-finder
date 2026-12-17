import { defineConfig } from "@playwright/test";

// Browser tests against a mocked backend (Wave 2, RQ-05 path). No stack, no database, no Loki:
// Vite serves the site and every /api call is answered from the frontend's own pact (e2e/support/pactStub.ts).
// Run `npm run test:e2e:mocked`, which writes the pact first.
// The browser runs in New York time on purpose: every time on screen must still be WIB (Req 8).
const port = 5174;
export default defineConfig({
  testDir: "e2e",
  testMatch: "**/*.mocked.ts",
  outputDir: "e2e-results-mocked",
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: [["list"], ["html", { open: "never", outputFolder: "playwright-report-mocked" }]],
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    timezoneId: "America/New_York",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  webServer: {
    command: `npx vite --host 127.0.0.1 --port ${port} --strictPort`,
    url: `http://127.0.0.1:${port}/signin`,
    reuseExistingServer: !process.env.CI,
    timeout: 60_000,
  },
});
