import type { Meta, StoryObj } from "@storybook/html-vite";
import { button, buttonLink } from "../src/components/button";
import { setFeedback } from "../src/components/feedback";
import { bilingual, setText } from "../src/i18n";
import {
  attemptCount,
  canvas,
  exampleRequest,
  group,
  requestFailed,
} from "./examples";

const meta = { title: "Components/Button" } satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

export const Variants: Story = {
  render() {
    const { root } = canvas(bilingual("Button variants", "按钮样式"));
    const controls = group(root, "story-row");
    const status = document.createElement("p");
    const action = () =>
      setFeedback(
        status,
        bilingual("Example action activated.", "已触发示例操作。"),
      );
    button(controls, bilingual("Save changes", "保存更改"), { action });
    button(controls, bilingual("Preview changes", "预览更改"), { variant: "secondary", action });
    button(controls, bilingual("Remove sample", "移除示例"), { variant: "danger", action });
    button(controls, bilingual("Show details", "显示详情"), { variant: "text-action", action });
    button(controls, bilingual("Unavailable action", "操作不可用"), {
      action,
    }).disabled = true;
    buttonLink(controls, bilingual("Jump to example", "跳转到示例"), "#example", "secondary");
    const target = document.createElement("h2");
    target.id = "example";
    target.tabIndex = -1;
    setText(target, bilingual("Example destination", "示例目标位置"));
    root.append(status, target);
    return root;
  },
};

export const AsyncAction: Story = {
  render() {
    const { root } = canvas(bilingual("Asynchronous action", "异步操作"));
    const actions = group(root, "story-row");
    const status = document.createElement("p");
    root.append(status);
    const count = attemptCount(root);
    const request = exampleRequest(root, true);
    button(actions, bilingual("Save changes", "保存更改"), {
      onStart: () => setFeedback(status, ""),
      async action(control) {
        count();
        if ((await request()) === "disable") control.disabled = true;
        setFeedback(status, bilingual("Changes saved.", "更改已保存。"));
      },
      onError: () => setFeedback(status, requestFailed, "error"),
    });
    return root;
  },
};
