import type { Preview } from "@storybook/html-vite";
import { useEffect, useGlobals, useMemo } from "storybook/preview-api";
import { localeRequest, setLocale } from "../src/i18n";
import "../src/style.css";
import "./storybook.css";

const preview: Preview = {
  parameters: { layout: "fullscreen" },
  globalTypes: {
    locale: {
      description: "Preview language",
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
      const [globals, updateGlobals] = useGlobals();
      const { canvasElement, abortSignal, unmappedArgs } = context;
      useEffect(() => {
        function requestLocale(event: Event) {
          if (event.target instanceof HTMLSelectElement)
            updateGlobals({ locale: event.target.value });
        }
        canvasElement.addEventListener(localeRequest, requestLocale);
        return () =>
          canvasElement.removeEventListener(localeRequest, requestLocale);
      }, [canvasElement, updateGlobals]);

      setLocale(globals.locale);
      // Globals rerender the preview. Return the mounted DOM so the HTML
      // renderer leaves native controls and their state in place.
      return useMemo(story, [canvasElement, abortSignal, unmappedArgs]);
    },
  ],
};

export default preview;
