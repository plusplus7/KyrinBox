import { bilingual, setText, type Copy } from "../i18n";
import { button, type ButtonVariant } from "./button";

type Confirmation = {
  opener: HTMLElement;
  title: Copy;
  description: Copy;
  confirmLabel: Copy;
  variant?: ButtonVariant;
  fallback?: () => HTMLElement | null;
};

let sequence = 0;

export class Modal {
  private finish?: (accepted: boolean, restore: boolean) => void;

  constructor(private readonly host: HTMLElement) {}

  dismiss() {
    this.finish?.(false, false);
  }

  confirm(options: Confirmation): Promise<boolean> {
    if (this.finish || !this.host.isConnected || !options.opener.isConnected)
      return Promise.resolve(false);

    const doc = this.host.ownerDocument;
    const id = "confirmation-" + ++sequence;
    const dialog = doc.createElement("dialog");
    dialog.className = "confirmation-dialog";
    const title = doc.createElement("h2");
    title.id = id + "-title";
    setText(title, options.title);
    const description = doc.createElement("p");
    description.id = id + "-description";
    setText(description, options.description);
    dialog.setAttribute("aria-labelledby", title.id);
    dialog.setAttribute("aria-describedby", description.id);
    const actions = doc.createElement("div");
    actions.className = "confirmation-actions";
    dialog.append(title, description, actions);
    const updateDescriptionTabStop = () => {
      description.tabIndex =
        description.scrollHeight > description.clientHeight ? 0 : -1;
    };
    const resize = new ResizeObserver(() => {
      if (description.isConnected) updateDescriptionTabStop();
      else resize.disconnect();
    });

    return new Promise((resolve) => {
      const finish = (accepted: boolean, restore = true) => {
        if (this.finish !== finish) return;
        this.finish = undefined;
        resize.disconnect();
        // Removing the host dialog without closing skips the
        // native focus restoration when the host is being dismissed.
        if (restore) dialog.close();
        dialog.remove();
        if (restore) {
          const target = options.opener.isConnected
            ? options.opener
            : options.fallback?.();
          if (target?.isConnected) target.focus({ preventScroll: true });
        }
        resolve(accepted && options.opener.isConnected);
      };
      this.finish = finish;
      const cancel = button(actions, bilingual("Cancel", "取消"), {
        variant: "secondary",
        action: () => finish(false),
      });
      cancel.autofocus = true;
      const confirm = button(actions, options.confirmLabel, {
        variant: options.variant ?? "danger",
        action: () => finish(true),
      });
      dialog.addEventListener("cancel", (event) => {
        event.preventDefault();
        finish(false);
      });
      dialog.addEventListener("close", () => finish(false));
      dialog.addEventListener("keydown", (event) => {
        if (event.key === "Escape") event.stopPropagation();
        if (event.key !== "Tab") return;
        // Keep the actions reachable even when the browser or OS excludes
        // native buttons from its default Tab order. Include scrollable copy.
        event.preventDefault();
        const stops =
          description.tabIndex === 0
            ? [description, cancel, confirm]
            : [cancel, confirm];
        const index = stops.findIndex((stop) => stop === doc.activeElement);
        const step = event.shiftKey ? -1 : 1;
        const from = index < 0 && event.shiftKey ? 0 : index;
        stops[(from + step + stops.length) % stops.length].focus();
      });
      this.host.append(dialog);
      dialog.showModal();
      updateDescriptionTabStop();
      resize.observe(description);
      cancel.focus({ preventScroll: true });
    });
  }
}
