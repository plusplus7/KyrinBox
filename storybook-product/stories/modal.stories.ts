import type { Meta, StoryObj } from "@storybook/html-vite";
import { button } from "../../web/src/components/button";
import { setFeedback } from "../../web/src/components/feedback";
import { choice } from "../../web/src/components/input";
import { Modal } from "../../web/src/components/modal";
import { m, type Message } from "../../web/src/i18n";
import {
  attemptCount,
  bilingual,
  exampleRequest,
  fixture,
  group,
  requestFailed,
} from "./fixtures";

const meta = { title: "Components/Modal" } satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

function confirmation(description: Message, initiallyOpen = false) {
  const { root, heading } = fixture(bilingual("Entry actions", "条目操作"));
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

  const opener = button(row, m("Delete globally"), {
    variant: "danger",
    async prepare(control) {
      const answer = modal.confirm({
        opener: control,
        title: m("Delete entry globally"),
        description,
        confirmLabel: m("Delete globally"),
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
        setFeedback(status, m("Entry deleted globally."));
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

export const Confirmation: Story = {
  render: () =>
    confirmation(
      m(
        "Delete this encrypted entry for every device? Downloaded copies cannot be erased.",
      ),
    ),
};

export const LongConsequences: Story = {
  render: () =>
    confirmation(
      m("{first} {second} {third}", {
        first: m(
          "Delete this encrypted entry for every device? Downloaded copies cannot be erased.",
        ),
        second: m(
          "The relay stores ciphertext and operational metadata. It cannot recover a lost SSH key or a lost share receipt.",
        ),
        third: m(
          "The account owner adds public keys in the browser. New keys receive future text immediately; an old authorized key must explicitly grant selected history.",
        ),
      }),
      true,
    ),
};
