import { defineConfig } from "@playwright/test";

// Browser E2E tests (Wave 1, Definition of Done item 3). They drive the real site served by the finder,
// so the stack must be running first: see aidlc-docs/construction/runbook.md and manual-test-guide.md.
//   E2E_BASE_URL        default http://127.0.0.1:8090
//   E2E_ADMIN_USER      the first admin (FINDER_BOOTSTRAP_ADMIN_USER in deploy/finder.env)
//   E2E_ADMIN_PASSWORD  its password. Never commit it.
// The admin needs access_admin on project bcas (manual-test-guide.md section 4).
export default defineConfig({
  testDir: "e2e",
  testMatch: "**/*.e2e.ts",
  outputDir: "e2e-results",
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: [["list"], ["html", { open: "never", outputFolder: "playwright-report" }]],
  use: {
    baseURL: process.env.E2E_BASE_URL ?? "http://127.0.0.1:8090",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
});
