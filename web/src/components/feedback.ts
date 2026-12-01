import { setText, type Copy } from "../i18n";
import { icon } from "../ui";

export function setFeedback(
  element: HTMLElement,
  copy: Copy,
  tone: "success" | "error" = "success",
) {
  element.classList.add("feedback");
  element.dataset.tone = tone;
  element.setAttribute("role", "status");
  element.setAttribute("aria-live", tone === "error" ? "assertive" : "polite");
  element.setAttribute("aria-atomic", "true");
  setText(element, copy);
}

export function loadingState(parent: HTMLElement, copy: Copy) {
  const progress = parent.ownerDocument.createElement("p");
  progress.className = "loading-state";
  progress.setAttribute("aria-live", "polite");
  setText(progress, copy);
  parent.append(progress);
  return progress;
}

export function emptyState(
  parent: HTMLElement,
  title: Copy,
  description?: Copy,
  failed = false,
) {
  const doc = parent.ownerDocument;
  if (description === undefined) {
    const paragraph = doc.createElement("p");
    paragraph.className = "muted";
    setText(paragraph, title);
    parent.append(paragraph);
    return;
  }
  const section = doc.createElement("div");
  section.className = "empty-state";
  if (failed) section.dataset.tone = "error";
  const heading = doc.createElement("h3");
  setText(heading, title);
  const paragraph = doc.createElement("p");
  setText(paragraph, description);
  section.append(icon(failed ? "about" : "inbox"), heading, paragraph);
  parent.append(section);
}
