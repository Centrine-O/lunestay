import { defineConfig, devices } from "@playwright/test";

/**
 * The e2e suite drives a real browser against a running stack: Next, the Go
 * API, Postgres, Redis and a mail inbox. Nothing is stubbed, so a pass means
 * a person could actually do this.
 */
export default defineConfig({
  testDir: "./e2e",
  timeout: 60_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  workers: 1,
  reporter: process.env.CI ? "list" : "line",
  use: {
    baseURL: process.env.APP_BASE_URL ?? "http://localhost:3000",
    trace: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
