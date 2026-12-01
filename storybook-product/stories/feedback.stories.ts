import type { Meta, StoryObj } from "@storybook/html-vite";
import { button } from "../../web/src/components/button";
import {
  emptyState,
  loadingState,
  setFeedback,
} from "../../web/src/components/feedback";
import { field, setFieldError } from "../../web/src/components/input";
import { m, setText } from "../../web/src/i18n";
import {
  bilingual,
  exampleRequest,
  fixture,
  group,
  requestFailed,
  validationCopy,
} from "./fixtures";

const meta = { title: "Components/Feedback" } satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

export const Collection: Story = {
  render() {
    const { root } = fixture(m("Devices"));
    const status = document.createElement("p");
    root.append(status);
    const heading = document.createElement("h2");
    setText(heading, m("Registered devices"));
    root.append(heading);
    const body = document.createElement("div");
    root.append(body);
    const request = exampleRequest(root);
    const load = () => {
      body.replaceChildren();
      setFeedback(status, "");
      const loading = loadingState(body, m("Loading devices…"));
      void request().then(
        () => {
          loading.remove();
          emptyState(
            body,
            m("No public keys yet"),
            m("Add a public key to receive new text on that device."),
          );
          setFeedback(status, bilingual("Devices loaded.", "设备已加载。"));
        },
        () => {
          loading.remove();
          emptyState(
            body,
            bilingual("Devices could not be loaded", "无法加载设备"),
            bilingual("Try loading them again.", "请重新加载。"),
            true,
          );
          setFeedback(status, requestFailed, "error");
          button(body, bilingual("Retry", "重试"), {
            variant: "secondary",
            action: load,
          }).focus();
        },
      );
    };
    load();
    return root;
  },
};

export const InlineError: Story = {
  render() {
    const { root } = fixture(m("Add a device"));
    const validation = validationCopy();
    const name = field(m("Device name"), group(root, "story-field"), "text", {
      help: validation.help,
    });
    setFieldError(name, validation.error, false);
    return root;
  },
};
