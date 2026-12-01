import config from "./playwright.config";

export default process.env.KYRIN_TEST_BROWSER === "webkit"
  ? { ...config, use: { ...config.use, browserName: "webkit", launchOptions: {} } }
  : config;
