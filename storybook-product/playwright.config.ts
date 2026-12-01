import { defineConfig } from "@playwright/test";

const port = Number(process.env.KYRIN_STORYBOOK_TEST_PORT ?? 6106);
const baseURL = `http://127.0.0.1:${port}`;

export default defineConfig({
  testDir: "./tests",
  forbidOnly: Boolean(process.env.CI),
  workers: 1,
  retries: 0,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL,
    browserName: "chromium",
    serviceWorkers: "block",
    locale: "en-US",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  webServer: {
    command: `npm run preview -- --port ${port} --strictPort`,
    url: `${baseURL}/iframe.html`,
    reuseExistingServer: false,
  },
});
