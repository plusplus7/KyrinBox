import { setText, type Copy } from "../i18n";

type Control = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;
type FieldOptions = {
  labelParent?: HTMLElement;
  help?: Copy;
  describedBy?: HTMLElement;
  clearErrorWhen?: (value: string) => boolean;
};

let sequence = 0;
const fields = new WeakMap<
  Control,
  { help?: string; error: HTMLParagraphElement }
>();

export function labeledField<T extends Control>(
  parent: HTMLElement,
  label: Copy,
  control: T,
  options: FieldOptions = {},
): T {
  const doc = parent.ownerDocument;
  control.id ||= "field-" + ++sequence;
  const caption = doc.createElement("label");
  caption.htmlFor = control.id;
  setText(caption, label);
  (options.labelParent ?? parent).append(caption);
  parent.append(control);
  if (control instanceof HTMLInputElement && control.type === "checkbox")
    caption.before(control);

  let description = options.describedBy;
  if (options.help !== undefined) {
    const hint = doc.createElement("p");
    hint.className = "muted";
    setText(hint, options.help);
    parent.append(hint);
    description = hint;
  }
  if (description) {
    description.id ||= control.id + "-help";
    control.setAttribute("aria-describedby", description.id);
  }
  const error = doc.createElement("p");
  error.className = "field-error";
  error.id = control.id + "-error";
  error.hidden = true;
  parent.append(error);
  fields.set(control, { help: description?.id, error });
  control.addEventListener("input", () => {
    if (options.clearErrorWhen?.(control.value) ?? true) clearFieldError(control);
  });
  return control;
}

export function field(
  label: Copy,
  parent: HTMLElement,
  type = "text",
  options?: FieldOptions,
) {
  const control = parent.ownerDocument.createElement("input");
  control.type = type;
  return labeledField(parent, label, control, options);
}

export function area(label: Copy, parent: HTMLElement, options?: FieldOptions) {
  const control = parent.ownerDocument.createElement("textarea");
  control.spellcheck = false;
  return labeledField(parent, label, control, options);
}

export function choice(label: Copy, parent: HTMLElement) {
  const row = parent.ownerDocument.createElement("div");
  row.className = "choice";
  parent.append(row);
  return field(label, row, "checkbox");
}

export function setFieldError(control: Control, value: Copy, focus = true) {
  const field = fields.get(control)!;
  setText(field.error, value);
  field.error.hidden = false;
  control.setAttribute("aria-invalid", "true");
  control.setAttribute(
    "aria-describedby",
    [field.help, field.error.id].filter(Boolean).join(" "),
  );
  if (focus) control.focus();
}

export function clearFieldError(control: Control) {
  const field = fields.get(control)!;
  if (field.error.hidden) return;
  field.error.hidden = true;
  setText(field.error, "");
  control.removeAttribute("aria-invalid");
  if (field.help) control.setAttribute("aria-describedby", field.help);
  else control.removeAttribute("aria-describedby");
}
