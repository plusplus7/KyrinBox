import { button } from "../../web/src/components/button";
import { m, setText, type Message } from "../../web/src/i18n";

export function bilingual(en: string, zh: string): Message {
  return { render: (locale) => (locale === "zh-CN" ? zh : en) };
}

export const requestFailed = bilingual(
  "The example request failed.",
  "示例请求失败。",
);

export function fixture(title: Message) {
  const root = document.createElement("main");
  root.className = "story-fixture";
  const heading = document.createElement("h1");
  setText(heading, title);
  root.append(heading);
  return { root, heading };
}

export function group(parent: HTMLElement, className: string) {
  const container = document.createElement("div");
  container.className = className;
  parent.append(container);
  return container;
}

// Settle the synthetic operation explicitly so preview states can be inspected
// and tests need no server stubs, timers, or sleeps.
export function exampleRequest(
  parent: HTMLElement,
  allowPermanentDisable = false,
) {
  const controls = group(parent, "story-row");
  controls.hidden = true;
  let settle: ((result: "success" | "error" | "disable") => void) | undefined;

  function option(
    id: string,
    label: Message,
    result: "success" | "error" | "disable",
  ) {
    const control = button(controls, label, {
      variant: "secondary",
      action: () => settle?.(result),
    });
    control.dataset.testid = id;
  }
  option(
    "complete",
    bilingual("Complete example request", "完成示例请求"),
    "success",
  );
  option(
    "reject",
    bilingual("Fail example request", "使示例请求失败"),
    "error",
  );
  if (allowPermanentDisable)
    option(
      "complete-and-disable",
      bilingual("Complete and disable action", "完成并禁用操作"),
      "disable",
    );

  return () =>
    new Promise<"success" | "disable">((resolve, reject) => {
      controls.hidden = false;
      settle = (result) => {
        controls.hidden = true;
        settle = undefined;
        if (result === "error") reject(new Error("Synthetic example failure"));
        else resolve(result);
      };
    });
}

export function attemptCount(parent: HTMLElement) {
  const paragraph = document.createElement("p");
  setText(paragraph, bilingual("Example requests: ", "示例请求数："));
  const value = document.createElement("span");
  value.dataset.testid = "attempts";
  value.textContent = "0";
  paragraph.append(value);
  parent.append(paragraph);
  let count = 0;
  return () => {
    value.textContent = String(++count);
  };
}

export function validationCopy() {
  return {
    help: bilingual("Use a name you recognize.", "请使用你能识别的名称。"),
    error: m("Enter a device name."),
  };
}
