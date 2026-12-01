import type { Meta, StoryObj } from "@storybook/html-vite";
import { button, buttonLink } from "../../web/src/components/button";
import { setFeedback } from "../../web/src/components/feedback";
import { m, setText } from "../../web/src/i18n";
import {
  attemptCount,
  bilingual,
  exampleRequest,
  fixture,
  group,
  requestFailed,
} from "./fixtures";

const meta = { title: "Components/Button" } satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

export const Variants: Story = {
  render() {
    const { root } = fixture(bilingual("Button variants", "按钮样式"));
    const controls = group(root, "story-row");
    const status = document.createElement("p");
    const action = () => setFeedback(status, m("Text saved."));
    button(controls, m("Create"), { action });
    button(controls, m("Manage devices"), { variant: "secondary", action });
    button(controls, m("Delete share"), { variant: "danger", action });
    button(controls, m("About"), { variant: "text-action", action });
    button(controls, bilingual("Unavailable action", "操作不可用"), {
      action,
    }).disabled = true;
    buttonLink(controls, m("Back to inbox"), "#inbox", "secondary");
    const target = document.createElement("h2");
    target.id = "inbox";
    setText(target, m("Inbox collections"));
    root.append(status, target);
    return root;
  },
};

export const AsyncAction: Story = {
  render() {
    const { root } = fixture(bilingual("Asynchronous action", "异步操作"));
    const actions = group(root, "story-row");
    const status = document.createElement("p");
    root.append(status);
    const count = attemptCount(root);
    const request = exampleRequest(root, true);
    button(actions, m("Create"), {
      onStart: () => setFeedback(status, ""),
      async action(control) {
        count();
        if ((await request()) === "disable") control.disabled = true;
        setFeedback(status, m("Text saved."));
      },
      onError: () => setFeedback(status, requestFailed, "error"),
    });
    return root;
  },
};
