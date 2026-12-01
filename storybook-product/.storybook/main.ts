import { fileURLToPath } from "node:url";
import type { StorybookConfig } from "@storybook/html-vite";
import { mergeConfig } from "vite";

const fontDir = fileURLToPath(new URL("../../web/src/fonts/", import.meta.url));

const config: StorybookConfig = {
  framework: "@storybook/html-vite",
  stories: ["../stories/*.stories.ts"],
  // Project metadata includes timestamps that change on every build.
  core: { disableTelemetry: true, disableProjectJson: true },
  staticDirs: ["OFL-sans.txt", "OFL-mono.txt"].map((file) => ({
    from: `${fontDir}${file}`,
    to: `/assets/licenses/${file}`,
  })),
  viteFinal: (config) =>
    mergeConfig(config, {
      // Resolve the console's absolute font URLs to source assets in this build.
      resolve: {
        alias: [
          { find: /^\/assets\/fonts\/(.+)$/, replacement: `${fontDir}$1` },
        ],
      },
    }),
};

export default config;
