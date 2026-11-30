export type Locale = "en" | "zh-CN";
export type Message = { render: (locale: Locale) => string };
export type Copy = string | Message;

let locale: Locale = "en";
let localeSelect: WeakRef<HTMLSelectElement> | undefined;

export const localeRequest = "catalog-locale-request";

export function bilingual(en: string, zh: string): Message {
  return { render: (language) => (language === "zh-CN" ? zh : en) };
}

// Bind only authored copy. Weak references let detached stories be collected.
type Binding = { target: WeakRef<Text>; message: Message };
const bindings = new Set<Binding>();
const textNodes = new WeakMap<Element, Text>();
const ownership = new WeakMap<Text, Binding>();

export function setText(element: Element, value: Copy) {
  let target = textNodes.get(element);
  if (!target || target.parentNode !== element) {
    target = element.ownerDocument.createTextNode("");
    // Replace owned copy without removing icons or other element children.
    for (const child of Array.from(element.childNodes))
      if (child.nodeType === Node.TEXT_NODE) child.remove();
    element.append(target);
    textNodes.set(element, target);
  }

  const previous = ownership.get(target);
  if (previous) {
    bindings.delete(previous);
    ownership.delete(target);
  }

  if (typeof value === "string") {
    target.data = value;
    return;
  }

  const binding = { target: new WeakRef(target), message: value };
  ownership.set(target, binding);
  bindings.add(binding);
  target.data = value.render(locale);
}

export function bindLocaleSelect(select: HTMLSelectElement) {
  localeSelect = new WeakRef(select);
  select.value = locale;
  select.addEventListener("change", () => {
    select.dispatchEvent(new Event(localeRequest, { bubbles: true }));
  });
}

export function setLocale(value: unknown) {
  if (value !== "en" && value !== "zh-CN") return;
  locale = value;
  document.documentElement.lang = value;
  const select = localeSelect?.deref();
  if (select?.isConnected) select.value = value;
  for (const binding of bindings) {
    const target = binding.target.deref();
    if (target?.isConnected) target.data = binding.message.render(value);
    else bindings.delete(binding);
  }
}
