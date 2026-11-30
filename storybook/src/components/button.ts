import { bilingual, setText, type Copy } from "../i18n";

export type ButtonVariant = "primary" | "secondary" | "danger" | "text-action";
export type Action = (button: HTMLButtonElement) => void | Promise<void>;
export type PrepareAction = (
  button: HTMLButtonElement,
) => Promise<Action | void>;
type ButtonAction =
  | { action: Action; prepare?: never }
  | { action?: never; prepare: PrepareAction };
type ActionOptions = ButtonAction & {
  onStart?: () => void;
  onError?: (error: unknown) => void;
};

function style(control: HTMLElement, variant: ButtonVariant) {
  control.classList.add("button");
  if (variant !== "primary") control.classList.add(variant);
}

export function bindButton(button: HTMLButtonElement, options: ActionOptions) {
  button.type = "button";
  const progress = button.ownerDocument.createElement("span");
  progress.className = "control-announcement";
  progress.setAttribute("aria-live", "polite");
  button.after(progress);
  button.setAttribute("aria-busy", "false");
  let running = false;
  button.addEventListener("click", async () => {
    if (
      running ||
      button.disabled ||
      button.getAttribute("aria-disabled") === "true"
    )
      return;
    running = true;
    try {
      options.onStart?.();
      // Keep the activation guard while preparing or awaiting consent.
      const action = options.prepare
        ? await options.prepare(button)
        : options.action;
      const work = action?.(button);
      if (work) {
        button.setAttribute("aria-busy", "true");
        button.setAttribute("aria-disabled", "true");
        setText(progress, bilingual("Working…", "正在处理…"));
        await work;
      }
    } catch (error) {
      if (button.isConnected) options.onError?.(error);
    } finally {
      running = false;
      button.setAttribute("aria-busy", "false");
      button.removeAttribute("aria-disabled");
      setText(progress, "");
    }
  });
  return button;
}

export function button(
  parent: HTMLElement,
  label: Copy,
  options: ActionOptions & { variant?: ButtonVariant },
) {
  const control = parent.ownerDocument.createElement("button");
  style(control, options.variant ?? "primary");
  setText(control, label);
  parent.append(control);
  return bindButton(control, options);
}

export function buttonLink(
  parent: HTMLElement,
  label: Copy,
  href: string,
  variant: ButtonVariant = "primary",
) {
  const link = parent.ownerDocument.createElement("a");
  style(link, variant);
  setText(link, label);
  link.href = href;
  parent.append(link);
  return link;
}
