import { defineConfig } from "@playwright/test";
import fs from "node:fs";
const chrome =
  process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ||
  (fs.existsSync("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")
    ? "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
    : undefined);
const port = process.env.KYRIN_TEST_PORT ?? "9443";
const origin = `https://127.0.0.1:${port}`;
export default defineConfig({
  testDir: "./tests",
  timeout: 30000,
  forbidOnly: Boolean(process.env.CI),
  reporter: [["list"], ["html", { open: "never" }]],
  workers: 1,
  use: {
    baseURL: origin,
    serviceWorkers: "block",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    ignoreHTTPSErrors: true,
    launchOptions: { executablePath: chrome },
  },
  webServer: {
    command: (process.env.GO || "go") + " run ./tests/fixture",
    url: origin,
    env: { KYRIN_TEST_PORT: port },
    ignoreHTTPSErrors: true,
    reuseExistingServer: false,
  },
});
