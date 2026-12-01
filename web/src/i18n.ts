import { chinese } from "./messages.zh";

export type Locale = "en" | "zh-CN";
export type Message = { render: (locale: Locale) => string };
export type Copy = string | Message;
type Value = string | number | Message;
const preferenceKey = "kyrin.locale";
function valid(value: unknown): value is Locale {
  return value === "en" || value === "zh-CN";
}
function initial(): Locale {
  try {
    const saved = localStorage.getItem(preferenceKey);
    if (valid(saved)) return saved;
  } catch {}
  for (const language of navigator.languages || [navigator.language]) {
    if (/^zh(?:-|$)/i.test(language)) return "zh-CN";
    if (/^en(?:-|$)/i.test(language)) return "en";
  }
  return "en";
}
let locale = initial();
export function m(key: string, values: Record<string, Value> = {}): Message {
  return {
    render: (language) => {
      const pattern =
        language === "zh-CN"
          ? Object.hasOwn(chinese, key)
            ? chinese[key]
            : key
          : key;
      return pattern.replace(/\{(\w+)\}/g, (placeholder, name) => {
        const value = values[name];
        if (value === undefined) return placeholder;
        return typeof value === "object"
          ? value.render(language)
          : typeof value === "number"
            ? new Intl.NumberFormat(language).format(value)
            : value;
      });
    },
  };
}
export function text(value: Copy, language: Locale = locale): string {
  return typeof value === "string" ? value : value.render(language);
}
export function errorMessage(detail: string): Message {
  return Object.hasOwn(chinese, detail) || !detail
    ? m(detail)
    : {
        render: (language) =>
          language === "en"
            ? detail
            : m("Operation failed: {detail}", { detail }).render(language),
      };
}
export class InterfaceError extends Error {
  constructor(readonly copy: Message) {
    super(text(copy));
  }
}

// Weak references avoid retaining detached pages and their form/secret fields.
// Only explicit application-owned messages are bound; raw data is never scanned.
type Binding = { target: WeakRef<Node>; attribute?: string; message: Message };
const bindings = new Set<Binding>();
const ownership = new WeakMap<Node, Map<string, Binding>>();
const textNodes = new WeakMap<Element, Text>();
function apply(target: Node, attribute: string | undefined, message: Message) {
  if (attribute)
    (target as Element).setAttribute(attribute, message.render(locale));
  else target.textContent = message.render(locale);
}
function bind(target: Node, attribute: string | undefined, value: Copy) {
  const key = attribute || "text";
  let owned = ownership.get(target);
  if (!owned) {
    owned = new Map();
    ownership.set(target, owned);
  }
  const previous = owned.get(key);
  if (previous) {
    bindings.delete(previous);
    owned.delete(key);
  }
  if (typeof value === "string") {
    if (attribute) (target as Element).setAttribute(attribute, value);
    else target.textContent = value;
    return;
  }
  const binding = { target: new WeakRef(target), attribute, message: value };
  owned.set(key, binding);
  bindings.add(binding);
  apply(target, attribute, value);
}
export function setText(element: Element, value: Copy) {
  let target = textNodes.get(element);
  if (!target || target.parentNode !== element) {
    target = document.createTextNode("");
    // Preserve icons and other element children; replace only the owned copy.
    for (const child of Array.from(element.childNodes))
      if (child.nodeType === Node.TEXT_NODE) child.remove();
    element.append(target);
    textNodes.set(element, target);
  }
  bind(target, undefined, value);
}
export function setAttributeText(element: Element, name: string, value: Copy) {
  bind(element, name, value);
}
export function pruneTranslations() {
  for (const binding of bindings)
    if (!binding.target.deref()?.isConnected) bindings.delete(binding);
}
export function setLocale(value: string) {
  if (!valid(value)) return;
  locale = value;
  try {
    localStorage.setItem(preferenceKey, value);
  } catch {}
  document.documentElement.lang = value;
  for (const binding of bindings) {
    const target = binding.target.deref();
    if (target?.isConnected) apply(target, binding.attribute, binding.message);
    else bindings.delete(binding);
  }
}
export function initializeLanguage() {
  document.documentElement.lang = locale;
  for (const element of Array.from(
    document.querySelectorAll<HTMLElement>("[data-i18n]"),
  ))
    setText(element, m(element.dataset.i18n!));
  for (const element of Array.from(
    document.querySelectorAll<HTMLElement>("[data-i18n-label]"),
  ))
    setAttributeText(element, "aria-label", m(element.dataset.i18nLabel!));
  const select = document.querySelector<HTMLSelectElement>("#language")!;
  select.value = locale;
  select.onchange = () => {
    setLocale(select.value);
    select.value = locale;
  };
}
