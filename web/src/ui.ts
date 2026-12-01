// Presentation primitives: no state, network access or secret persistence.
import { m, setText, type Copy } from "./i18n";
export function icon(name: string): SVGSVGElement {
  const paths: Record<string, string> = {
    "new-text": "M10 3v14 M3 10h14",
    about: "M10 9v6 M10 5v1 M10 1a9 9 0 1 0 0 18 9 9 0 0 0 0-18",
    inbox: "M3 4h14v12H3z M3 11h4l1 2h4l1-2h4",
    devices: "M2 3h11v9H2z M5 16h6 M8 12v4 M15 8h3v9h-5v-3",
    decrypt: "M4 9h12v8H4z M6 9V6a4 4 0 0 1 8 0 M10 12v2",
    share: "M3 10h11 M10 6l4 4-4 4 M3 5V3h14v14H3v-2",
    receive: "M10 2v10 M6 8l4 4 4-4 M3 13v4h14v-4",
    login: "M13 6a3 3 0 1 1-6 0 3 3 0 0 1 6 0 M4 17v-2a6 4 0 0 1 12 0v2",
    lock: "M4 9h12v8H4z M6 9V6a4 4 0 0 1 8 0v3 M10 12v2",
    terminal: "M2 3h16v14H2z M5 7l3 3-3 3 M10 13h5",
    file: "M4 2h7l5 5v11H4z M11 2v5h5 M7 11h6 M7 14h4",
    check: "M4 10l4 4 8-9",
    menu: "M3 5h14 M3 10h14 M3 15h14",
    box: "M2 5l8-3 8 3v11l-8 3-8-3z M2 5l8 3 8-3 M10 8v11",
  };
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  for (const [key, value] of Object.entries({
    viewBox: "0 0 20 20",
    fill: "none",
    stroke: "currentColor",
    "stroke-width": "1.5",
    "stroke-linecap": "round",
    "stroke-linejoin": "round",
    "aria-hidden": "true",
  }))
    svg.setAttribute(key, value);
  svg.classList.add("icon");
  const path = document.createElementNS(svg.namespaceURI, "path");
  path.setAttribute("d", paths[name] || paths.file);
  svg.append(path);
  return svg;
}
export function pageHeading(
  parent: HTMLElement,
  title: Copy,
  description?: Copy,
) {
  const header = document.createElement("div");
  header.className = "page-heading";
  const h1 = document.createElement("h1");
  setText(h1, title);
  header.append(h1);
  if (description !== undefined) {
    const p = document.createElement("p");
    setText(p, description);
    header.append(p);
  }
  parent.append(header);
  return header;
}
export function formatSize(bytes: number): Copy {
  if (bytes < 1024) return m("{bytes} bytes", { bytes });
  return `${(bytes / 1024 ** (bytes >= 1048576 ? 2 : 1)).toFixed(1)} ${bytes >= 1048576 ? "MiB" : "KiB"}`;
}
export function formatDate(value: string): Copy {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return {
    render: (locale) =>
      new Intl.DateTimeFormat(locale, {
        month: "short",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      }).format(date),
  };
}
