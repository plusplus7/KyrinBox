import type { Meta, StoryObj } from "@storybook/html-vite";
import { button } from "../src/components/button";
import { setFeedback } from "../src/components/feedback";
import { choice } from "../src/components/input";
import { Modal } from "../src/components/modal";
import { bilingual, type Message } from "../src/i18n";
import {
  attemptCount,
  canvas,
  exampleRequest,
  group,
  requestFailed,
} from "./examples";

const meta = { title: "Components/Modal" } satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

function confirmation(description: Message, initiallyOpen = false) {
  const { root, heading } = canvas(bilingual("Confirmation actions", "确认操作"));
  heading.tabIndex = -1;
  const row = group(root, "story-row");
  const modal = new Modal(root);
  const remove = choice(
    bilingual(
      "Remove the opener while the dialog is open",
      "对话框打开时移除触发按钮",
    ),
    root,
  );
  const status = document.createElement("p");
  root.append(status);
  const count = attemptCount(root);
  const request = exampleRequest(root);

  const opener = button(row, bilingual("Delete sample", "删除示例"), {
    variant: "danger",
    async prepare(control) {
      const answer = modal.confirm({
        opener: control,
        title: bilingual("Delete this sample?", "删除此示例？"),
        description,
        confirmLabel: bilingual("Delete sample", "删除示例"),
        fallback: () => heading,
      });
      if (remove.checked) {
        const announcement = control.nextElementSibling;
        control.remove();
        announcement?.remove();
      }
      if (!(await answer)) return;
      return async () => {
        setFeedback(status, "");
        count();
        await request();
        setFeedback(status, bilingual("Sample deleted.", "示例已删除。"));
      };
    },
    onError: () => setFeedback(status, requestFailed, "error"),
  });
  opener.dataset.testid = "opener";
  // This action sits outside the dialog so native inertness can be exercised.
  button(row, bilingual("Background action", "背景操作"), {
    variant: "secondary",
    action: () =>
      setFeedback(
        status,
        bilingual("Background selected.", "已选择背景操作。"),
      ),
  }).dataset.testid = "background";
  if (initiallyOpen) requestAnimationFrame(() => opener.click());
  return root;
}

const consequences = bilingual(
  "The sample will be removed from this list. This action cannot be undone.",
  "此示例将从列表中移除。此操作无法撤销。",
);

export const Confirmation: Story = {
  render: () => confirmation(consequences),
};

export const LongConsequences: Story = {
  render: () =>
    confirmation(
      bilingual(
        "The sample will be removed from this list. This action cannot be undone. Any draft notes attached to the sample will be cleared. If you want to keep a note, copy it before you continue. Choose Cancel to return to the example and review your changes. After you confirm, the example will show a progress message until the action finishes.",
        "此示例将从列表中移除。此操作无法撤销。随示例保存的草稿备注也会被清除。如果你想保留备注，请先复制内容再继续。选择取消可返回示例并检查你的更改。确认后，示例会显示进度提示，直到操作完成。",
      ),
      true,
    ),
};
