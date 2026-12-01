import type { Preview } from "@storybook/html-vite";
import { setLocale } from "../../web/src/i18n";
import "../../web/src/style.css";
import "./storybook.css";

const preview: Preview = {
  parameters: { layout: "fullscreen" },
  globalTypes: {
    locale: {
      description: "Console language",
      toolbar: {
        icon: "globe",
        items: [
          { value: "en", title: "English" },
          { value: "zh-CN", title: "简体中文" },
        ],
      },
    },
  },
  initialGlobals: { locale: "en" },
  decorators: [
    (story, context) => {
      setLocale(context.globals.locale);
      return story();
    },
  ],
};

export default preview;
