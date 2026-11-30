import type { Meta, StoryObj } from "@storybook/html-vite";
import { button } from "../src/components/button";
import {
  emptyState,
  loadingState,
  setFeedback,
} from "../src/components/feedback";
import { field, setFieldError } from "../src/components/input";
import { bilingual, setText } from "../src/i18n";
import {
  canvas,
  exampleRequest,
  group,
  requestFailed,
  validationCopy,
} from "./examples";

const meta = { title: "Components/Feedback" } satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

export const Collection: Story = {
  render() {
    const { root } = canvas(bilingual("Collection feedback", "列表反馈"));
    const status = document.createElement("p");
    root.append(status);
    const heading = document.createElement("h2");
    setText(heading, bilingual("Sample items", "示例项目"));
    root.append(heading);
    const body = document.createElement("div");
    root.append(body);
    const request = exampleRequest(root);
    const load = () => {
      body.replaceChildren();
      setFeedback(status, "");
      const loading = loadingState(body, bilingual("Loading items…", "正在加载项目…"));
      void request().then(
        () => {
          loading.remove();
          emptyState(
            body,
            bilingual("No items yet", "暂无项目"),
            bilingual("Items will appear here when added.", "添加项目后会在这里显示。"),
          );
          setFeedback(status, bilingual("Items loaded.", "项目已加载。"));
        },
        () => {
          loading.remove();
          emptyState(
            body,
            bilingual("Items could not be loaded", "无法加载项目"),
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
    const { root } = canvas(bilingual("Inline validation", "行内验证"));
    const validation = validationCopy();
    const name = field(bilingual("Project name", "项目名称"), group(root, "story-field"), "text", {
      help: validation.help,
    });
    setFieldError(name, validation.error, false);
    return root;
  },
};
