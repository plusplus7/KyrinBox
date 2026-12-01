import {
  m,
  errorMessage,
  InterfaceError,
  setText,
  setAttributeText,
  initializeLanguage,
  pruneTranslations,
  type Copy,
  type Message,
} from "./i18n";
import { LocalCrypto } from "./crypto";
import { icon, pageHeading, formatSize, formatDate } from "./ui";
import {
  bindButton,
  button as createButton,
  buttonLink,
  type Action,
  type PrepareAction,
  type ButtonVariant,
} from "./components/button";
import {
  area,
  choice,
  field,
  labeledField,
  setFieldError,
  clearFieldError,
} from "./components/input";
import { emptyState, loadingState, setFeedback } from "./components/feedback";
import { Modal } from "./components/modal";
initializeLanguage();
const crypto = new LocalCrypto();
const app = document.querySelector<HTMLDivElement>("#app")!;
const status = document.querySelector<HTMLDivElement>("#status")!;
const loadAnnouncement = document.querySelector("#load-announcement")!;
const main = document.querySelector<HTMLElement>("main")!;
const modal = new Modal(app);
type Session = {
  account: string;
  csrf_token: string;
  profile?: { provider: string; nickname: string; avatar_url: string };
};
let session: Session | undefined;
let sessionChecked = false;
let qqMarkAvailable = false;
let providers: string[] = ["google", "github"];
let pin: any;
let imported: { fingerprint: string; public_key: string } | undefined;
let currentView = "";
let generation = 0;
let navigationGeneration = 0;
let receivedFragment = "";
let pendingApproval = "";
try {
  receivedFragment = decodeURIComponent(location.hash.slice(1));
} catch {}
if (location.hash) history.replaceState(null, "", location.pathname);
if (receivedFragment.startsWith("login=")) {
  pendingApproval = receivedFragment.slice(6);
  receivedFragment = "";
}
function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  text?: Copy,
  parent: HTMLElement = app,
) {
  const e = document.createElement(tag);
  if (text !== undefined) setText(e, text);
  parent.append(e);
  return e;
}
function message(value: Copy, tone: "success" | "error" = "success") {
  setFeedback(status, value, tone);
}
function failureCopy(e: unknown) {
  return e instanceof InterfaceError
    ? e.copy
    : e instanceof Error
      ? errorMessage(e.message)
      : m("Operation failed. Try again.");
}
function error(e: unknown) {
  message(failureCopy(e), "error");
}
function button(
  text: Copy,
  action: Action | { prepare: PrepareAction },
  parent: HTMLElement = app,
  variant: ButtonVariant = "primary",
) {
  return createButton(parent, text, {
    variant,
    ...(typeof action === "function" ? { action } : action),
    onStart: () => message(""),
    onError: error,
  });
}
function copyButton(
  text: Copy,
  value: () => string,
  parent: HTMLElement,
  variant: ButtonVariant = "secondary",
  success = m("Copied to clipboard."),
  unavailable = "Copy is unavailable. Select the text and copy it manually.",
) {
  return button(
    text,
    async () => {
      if (!navigator.clipboard) throw new Error(unavailable);
      await navigator.clipboard.writeText(value());
      if (parent.isConnected) message(success);
    },
    parent,
    variant,
  );
}
function note(text: Copy, parent: HTMLElement = app, kind = "") {
  const p = el("p", text, parent);
  p.className = kind;
  return p;
}
function startLoad(copy: Copy) {
  // The live announcement sits outside the busy view.
  const loading = loadingState(app, copy);
  loading.setAttribute("aria-hidden", "true");
  setText(loadAnnouncement, copy);
  return () => {
    if (loading.isConnected) setText(loadAnnouncement, "");
    loading.remove();
  };
}
function loadFailure(copy: Copy, retry: () => void) {
  app.setAttribute("aria-busy", "false");
  const feedback = el("p");
  setFeedback(feedback, copy, "error");
  feedback.setAttribute("role", "alert");
  feedback.removeAttribute("aria-live");
  button(m("Retry"), retry, app, "secondary").dataset.loadRetry = "";
}
function locked() {
  modal.dismiss();
  crypto.lock();
  imported = undefined;
  document
    .querySelectorAll("textarea,input[type=password],input[type=file]")
    .forEach((e) => {
      (e as HTMLInputElement).value = "";
    });
}
function clear() {
  generation++;
  locked();
  app.replaceChildren();
  pruneTranslations();
  setText(loadAnnouncement, "");
  message("");
}
class ApiError extends InterfaceError {
  constructor(
    readonly status: number,
    copy: Message,
  ) {
    super(copy);
  }
}
async function api(
  path: string,
  method = "GET",
  body?: unknown,
  extra: Record<string, string> = {},
  rawResponse = false,
) {
  const headers: Record<string, string> = { ...extra };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (method !== "GET" && session) headers["X-CSRF-Token"] = session.csrf_token;
  const r = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: "same-origin",
    redirect: "error",
    cache: "no-store",
  });
  if (!r.ok)
    throw new ApiError(
      r.status,
      r.status === 507
        ? m(
            "Storage quota reached. Delete unused ciphertext or ask the instance operator to increase capacity.",
          )
        : r.status === 409
          ? m(
              "Roster changed. Refresh and verify the current device roster before publishing.",
            )
          : r.status === 401
            ? m("Sign in to manage your account.")
            : r.status === 404
              ? m(
                  "Resource unavailable. It may have been consumed, expired, or deleted.",
                )
              : m("Request rejected ({status}).", { status: r.status }),
    );
  if (rawResponse) return r;
  if (r.status === 204) return undefined;
  const raw = await r.text();
  return raw ? JSON.parse(raw) : undefined;
}
async function metadata(path: string): Promise<any[]> {
  const values: any[] = [];
  const seen = new Set<string>();
  let cursor = "";
  for (let page = 0; page < 1024; page++) {
    const response: Response = await api(
      path,
      "GET",
      undefined,
      cursor ? { "X-Kyrin-Cursor": cursor } : {},
      true,
    );
    const items = await response.json();
    if (!Array.isArray(items)) throw new Error("Invalid metadata response.");
    values.push(...items);
    cursor = response.headers.get("X-Kyrin-Next-Cursor") || "";
    if (!cursor) return values;
    if (seen.has(cursor))
      throw new Error(
        "Metadata pagination repeated a cursor. Refresh the page.",
      );
    seen.add(cursor);
  }
  throw new Error(
    "Metadata listing exceeds the browser limit. Use the CLI to manage this account.",
  );
}
async function signed(path: string, method = "GET", body?: unknown) {
  if (!imported)
    throw new Error("Import a matching private key locally first.");
  const operation = generation;
  const raw = body === undefined ? "" : JSON.stringify(body);
  const body_digest = await crypto.call({ op: "digest", text: raw });
  const challenge = await api("/api/v1/device-challenges", "POST", {
    method,
    path,
    body_digest,
  });
  if (operation !== generation || !imported) throw new Error("Locked");
  if (
    !session ||
    challenge.version !== 1 ||
    challenge.instance !== location.origin ||
    challenge.account !== session.account ||
    challenge.method !== method ||
    challenge.path !== path ||
    challenge.body_digest !== body_digest ||
    typeof challenge.challenge !== "string" ||
    !challenge.challenge
  )
    throw new Error("Device challenge scope mismatch.");
  const proof = await crypto.call({ op: "sign", request: challenge });
  if (operation !== generation || !imported) throw new Error("Locked");
  return api(path, method, body, {
    "X-Kyrin-Fingerprint": proof.fingerprint,
    "X-Kyrin-Challenge": challenge.challenge,
    "X-Kyrin-Signature": proof.signature,
  });
}
async function verifyEntry(
  encrypted: any,
  selectedID: string,
  verifiedRoster?: any,
  isCurrent?: () => boolean,
) {
  if (
    encrypted.body?.id !== selectedID ||
    encrypted.body?.instance !== location.origin
  )
    throw new Error("Selected entry binding mismatch.");
  const trusted = verifiedRoster || (await verifyRoster(isCurrent));
  if (isCurrent && !isCurrent()) return;
  await crypto.call({
    op: "verify-publication",
    ...encrypted,
    roster: trusted,
    pin,
    fingerprint: imported?.fingerprint,
    envelope: encrypted.envelopes?.[imported?.fingerprint || ""],
  });
}
function requireSession() {
  if (session) return true;
  login();
  return false;
}
async function getRoster() {
  const r = await api("/api/v1/devices");
  if (r.instance !== location.origin || r.account !== session?.account)
    throw new Error("Roster account or instance mismatch.");
  return r;
}
async function verifyRoster(isCurrent = () => true) {
  const operation = generation;
  const current = await getRoster();
  if (operation !== generation || !isCurrent()) throw new Error("Locked");
  const verified = await crypto.call({ op: "verify", roster: current, pin });
  if (operation !== generation || !isCurrent()) throw new Error("Locked");
  pin = verified;
  return current;
}
function showOAuthProfile(parent: HTMLElement) {
  const profile = session?.profile;
  if (profile?.provider !== "qq") return;
  const row = el("div", undefined, parent);
  row.className = "oauth-profile";
  try {
    const avatar = new URL(profile.avatar_url);
    if (
      avatar.protocol === "https:" &&
      ["q.qlogo.cn", "qzapp.qlogo.cn", "thirdqq.qlogo.cn"].includes(
        avatar.hostname,
      ) &&
      !avatar.username &&
      !avatar.password &&
      !avatar.port
    ) {
      const image = el("img", undefined, row);
      image.src = avatar.href;
      image.width = 48;
      image.height = 48;
      image.referrerPolicy = "no-referrer";
      setAttributeText(image, "alt", m("QQ profile photo"));
    }
  } catch {}
  const identity = el("div", undefined, row);
  el("strong", profile.nickname, identity);
  note(m("Signed in with QQ"), identity, "muted");
}
function welcome() {
  if (!requireSession()) return;
  pageHeading(app, m("Welcome to KyrinBox"));
  const panel = el("section");
  panel.className = "workflow-panel account-panel";
  showOAuthProfile(panel);
  note(
    m(
      "Your account is ready. Add your device's SSH public key to start receiving encrypted text.",
    ),
    panel,
  );
  const actions = el("div", undefined, panel);
  actions.className = "row";
  button(m("Manage devices"), () => navigate("devices"), actions);
  button(m("Open inbox"), () => navigate("inbox"), actions, "secondary");
}
function login() {
  pageHeading(app, m("Account"));
  const layout = el("div");
  layout.className = "account-layout";
  const account = el("section", undefined, layout);
  account.className = "workflow-panel account-panel";
  el(
    "h2",
    session ? m("Account connected") : m("Sign in to this instance"),
    account,
  );
  if (session) {
    showOAuthProfile(account);
    note(m("Account ID"), account, "muted compact-label");
    el("code", session.account, account).className = "account-id";
    button(
      m("Sign out"),
      async () => {
        locked();
        pin = undefined;
        await api("/api/v1/logout", "POST", {});
        session = undefined;
        await navigate("login");
      },
      account,
      "secondary",
    );
    if (!pendingApproval) return;
    const terminal = el("section", undefined, layout);
    terminal.className = "workflow-panel terminal-approval";
    el("h2", m("Connect a terminal"), terminal).prepend(icon("terminal"));
    note(
      m("Approve only the terminal request you started yourself."),
      terminal,
    );
    const code = field(m("Terminal approval code"), terminal, "text", {
      help: m("Only approve a login you started yourself."),
    });
    code.className = "terminal-code";
    code.autocomplete = "off";
    code.spellcheck = false;
    code.value = pendingApproval;
    button(
      m("Approve terminal login"),
      async () => {
        if (!code.value.trim()) {
          setFieldError(
            code,
            m("Enter the approval code shown by your terminal."),
          );
          return;
        }
        await api("/api/v1/login/approve", "POST", {
          approval_code: code.value.trim(),
        });
        code.value = "";
        pendingApproval = "";
        message(m("Terminal login approved."));
      },
      terminal,
    );
    return;
  }
  if (pendingApproval)
    note(
      m(
        "Terminal approval code: {code}. After signing in, paste this code on the Account screen to approve your terminal.",
        { code: pendingApproval },
      ),
      account,
      "warning",
    );
  const providerActions = el("div", undefined, account);
  providerActions.className = "provider-actions";
  for (const provider of providers) {
    const label = m("Continue with {provider}", {
      provider: provider === "qq" ? "QQ" : provider === "google" ? "Google" : "GitHub",
    });
    const link = buttonLink(
      providerActions,
      label,
      "/api/v1/auth/" + provider + "/start",
    );
    if (provider === "qq" && qqMarkAvailable) {
      const image = new Image(230, 48);
      image.alt = "";
      image.addEventListener("load", () => {
        if (!link.isConnected || image.naturalWidth !== 230 || image.naturalHeight !== 48)
          return;
        link.className = "qq-login";
        setAttributeText(link, "aria-label", label);
        link.replaceChildren(image);
        if (!providerActions.contains(document.activeElement)) {
          providerActions.prepend(link);
          return;
        }

        // Keep the current Tab sequence until focus leaves the provider links.
        const reorderAfterDeparture = (event: FocusEvent) => {
          if (event.relatedTarget instanceof Node && providerActions.contains(event.relatedTarget))
            return;
          // Focus may still be in transit when focusout fires.
          setTimeout(() => {
            if (providerActions.contains(document.activeElement)) return;
            providerActions.removeEventListener("focusout", reorderAfterDeparture);
            if (link.isConnected) providerActions.prepend(link);
          }, 0);
        };
        providerActions.addEventListener("focusout", reorderAfterDeparture);
      }, { once: true });
      image.src = "/site-assets/qq-login.png";
    }
  }
  if (!providers.length)
    note(
      m(
        "Account sign-in is not configured on this instance. Anonymous sharing remains available.",
      ),
      account,
      "warning",
    );
  button(
    m("Share without an account"),
    () => navigate("share"),
    account,
    "secondary",
  );
}
async function inbox() {
  if (!requireSession()) return;
  const operation = generation;
  pageHeading(app, m("Encrypted inbox"));
  const actions = el("div");
  actions.className = "library-actions";
  button(m("New text"), () => navigate("new-text"), actions, "secondary");
  const tabs = el("div");
  tabs.className = "library-tabs";
  tabs.setAttribute("role", "tablist");
  setAttributeText(tabs, "aria-label", m("Inbox collections"));
  const list = el("section");
  list.className = "library-panel";
  list.id = "inbox-entries";
  list.setAttribute("role", "tabpanel");
  list.setAttribute("aria-labelledby", "entries-tab");
  const owned = el("section");
  owned.className = "owned-shares library-panel";
  owned.id = "inbox-shares";
  owned.hidden = true;
  owned.setAttribute("role", "tabpanel");
  owned.setAttribute("aria-labelledby", "shares-tab");
  const tabButtons: HTMLButtonElement[] = [];
  function selectCollection(index: number) {
    tabButtons.forEach((tab, i) => {
      tab.setAttribute("aria-selected", String(i === index));
      tab.tabIndex = i === index ? 0 : -1;
    });
    list.hidden = index !== 0;
    owned.hidden = index !== 1;
  }
  for (const [i, text] of [m("Text entries"), m("One-time shares")].entries()) {
    // Keep the native tab activation and roving keyboard behavior in the view.
    const tab = el("button", text, tabs);
    tab.type = "button";
    tab.className = "collection-tab";
    tab.onclick = () => {
      message("");
      selectCollection(i);
    };
    tab.id = i === 0 ? "entries-tab" : "shares-tab";
    tab.setAttribute("role", "tab");
    tab.setAttribute("aria-controls", i === 0 ? list.id : owned.id);
    tab.onkeydown = (event) => {
      let next = i;
      if (event.key === "ArrowRight" || event.key === "ArrowLeft") next = 1 - i;
      else if (event.key === "Home") next = 0;
      else if (event.key === "End") next = 1;
      else return;
      event.preventDefault();
      selectCollection(next);
      tabButtons[next].focus();
    };
    tabButtons.push(tab);
  }
  selectCollection(0);
  const listHeading = el("div", undefined, list);
  listHeading.className = "collection-heading";
  const entriesHeading = el("h2", m("Entries"), listHeading);
  entriesHeading.tabIndex = -1;
  const count = note(m("Permanent storage"), listHeading);
  const ledger = el("div", undefined, list);
  ledger.className = "entry-ledger";
  const entryActions = new Map<string, HTMLButtonElement>();
  let entriesVersion = 0;
  async function listEntries() {
    const version = ++entriesVersion;
    entryActions.clear();
    ledger.setAttribute("aria-busy", "true");
    ledger.replaceChildren();
    loadingState(ledger, m("Loading encrypted entries…"));
    try {
      const entries = await metadata("/api/v1/entries");
      if (operation !== generation || version !== entriesVersion) return;
      ledger.replaceChildren();
      setText(
        count,
        m(
          entries.length === 1
            ? "{count} entry · No expiry"
            : "{count} entries · No expiry",
          { count: entries.length },
        ),
      );
      if (!entries.length) {
        emptyState(
          ledger,
          m("No saved text yet"),
          m("Choose New text to add an entry."),
        );
        return;
      }
      const table = el("table", undefined, ledger);
      setAttributeText(table, "aria-label", m("Encrypted entries"));
      const head = el("tr", undefined, el("thead", undefined, table));
      [m("Entry / created"), m("Size"), m("Publication"), m("Actions")].forEach(
        (s) => {
          const th = el("th", s, head);
          th.scope = "col";
        },
      );
      const body = el("tbody", undefined, table);
      for (const entry of entries) {
        const row = el("tr", undefined, body);
        const meta = el("td", undefined, row);
        el("code", entry.id, meta);
        const date = el("time", formatDate(String(entry.created_at)), meta);
        date.className = "entry-date";
        date.dateTime = String(entry.created_at);
        date.title = String(entry.created_at);
        const size = el("td", formatSize(entry.size), row);
        setAttributeText(size, "data-label", m("Size"));
        size.className = "entry-size";
        const publication = el("td", undefined, row);
        setAttributeText(publication, "data-label", m("Publication"));
        const signed = entry.provenance === "signed-device";
        const provenance = el(
          "span",
          signed ? m("Device-signed") : m("Account upload · unsigned"),
          publication,
        );
        provenance.className = "provenance" + (signed ? " signed" : "");
        provenance.prepend(icon(signed ? "check" : "file"));
        const actions = el("td", undefined, row);
        const actionRow = el("div", undefined, actions);
        actionRow.className = "entry-actions";
        button(
          m("Unlock locally"),
          () => navigate("decrypt", { entryID: entry.id }),
          actionRow,
          "secondary",
        );
        const remove = button(
          m("Delete globally"),
          {
            prepare: async (opener) => {
              if (
                !(await modal.confirm({
                  opener,
                  title: m("Delete entry globally"),
                  description: m(
                    "Delete this encrypted entry for every device? Downloaded copies cannot be erased.",
                  ),
                  confirmLabel: m("Delete globally"),
                  fallback: () => entriesHeading,
                })) ||
                operation !== generation
              )
                return;
              return async () => {
                const ids = entries.map((listed) => listed.id);
                const index = ids.indexOf(entry.id);
                try {
                  await api(
                    "/api/v1/entries/" + encodeURIComponent(entry.id),
                    "DELETE",
                  );
                } catch (e) {
                  if (operation === generation) {
                    error(e);
                    if (
                      !opener.isConnected &&
                      document.activeElement === document.body
                    )
                      entriesHeading.focus();
                  }
                  return;
                }
                if (operation !== generation) return;
                if (document.activeElement === opener)
                  entriesHeading.focus({ preventScroll: true });
                const version = entriesVersion + 1;
                try {
                  await listEntries();
                } catch (e) {
                  if (operation === generation)
                    message(
                      m(
                        "Entry deleted, but the list could not be refreshed. {detail}",
                        {
                          detail: failureCopy(e),
                        },
                      ),
                      "error",
                    );
                  return;
                }
                if (operation === generation && version === entriesVersion) {
                  if (document.activeElement === entriesHeading)
                    (
                      entryActions.get(ids[index + 1]) ??
                      entryActions.get(ids[index - 1]) ??
                      entriesHeading
                    ).focus();
                  message(m("Entry deleted globally."));
                }
              };
            },
          },
          actionRow,
          "danger",
        );
        entryActions.set(entry.id, remove);
      }
    } catch (e) {
      if (operation !== generation || version !== entriesVersion) return;
      ledger.replaceChildren();
      emptyState(
        ledger,
        m("Entries could not be loaded"),
        m(
          "Check the connection to your instance, then open Inbox to try again.",
        ),
        true,
      );
      throw e;
    } finally {
      if (version === entriesVersion) ledger.setAttribute("aria-busy", "false");
    }
  }
  async function listShares() {
    owned.replaceChildren();
    loadingState(owned, m("Loading shares…"));
    try {
      const shares = await metadata("/api/v1/shares");
      if (operation !== generation) return;
      owned.replaceChildren();
      el("h2", m("Your one-time shares"), owned);
      if (!shares.length) emptyState(owned, m("No one-time shares."));
      for (const share of shares) {
        const row = el("div", undefined, owned);
        row.className = "owned-share";
        const meta = el("div", undefined, row);
        el("code", share.id, meta);
        note(
          m("Expires {date} · {size}", {
            date: formatDate(share.expires_at),
            size: formatSize(share.size),
          }),
          meta,
          "muted",
        );
        button(
          m("Delete share"),
          async () => {
            await api(
              "/api/v1/shares/" + encodeURIComponent(share.id),
              "DELETE",
            );
            if (operation !== generation) return;
            try {
              await listShares();
            } catch (e) {
              if (operation === generation) error(e);
            }
          },
          row,
          "danger",
        );
      }
    } catch (e) {
      if (operation === generation) {
        owned.replaceChildren();
        emptyState(
          owned,
          m("Shares could not be loaded"),
          m(
            "Check the connection to your instance, then open Inbox to try again.",
          ),
          true,
        );
      }
      throw e;
    }
  }
  const results = await Promise.allSettled([listEntries(), listShares()]);
  for (const result of results)
    if (result.status === "rejected") throw result.reason;
}
async function newText() {
  if (!requireSession()) return;
  const operation = generation;
  const heading = pageHeading(app, m("New text"));
  const upload = el("section");
  upload.className = "text-composer";
  const text = area(m("Text to save"), upload, {
    help: m("UTF-8 text, up to 1 MiB."),
  });
  text.rows = 10;
  text.className = "permanent-text-input";
  const controls = el("div", undefined, upload);
  controls.className = "upload-controls";
  const fileGroup = el("div", undefined, controls);
  const file = field(m("UTF-8 text file"), fileGroup, "file");
  file.accept = ".txt,text/plain";
  let fileRead: Promise<void> | undefined;
  let version = 0;
  let emptyFile = false;
  const send = button(
    m("Encrypt and upload"),
    async () => {
      try {
        await fileRead;
      } catch {
        file.focus();
        return;
      }
      if (operation !== generation) return;
      const content = text.value;
      if (!content && !emptyFile) {
        setFieldError(text, m("Enter text or choose a UTF-8 text file."));
        return;
      }
      if (new TextEncoder().encode(content).length > 1048576) {
        setFieldError(text, m("Text must be at most 1 MiB."));
        return;
      }
      text.disabled = true;
      file.disabled = true;
      try {
        const r = await verifyRoster();
        if (operation !== generation || !heading.isConnected) return;
        const encrypted = await crypto.call({
          op: "encrypt",
          roster: r,
          pin,
          text: content,
        });
        if (operation !== generation || !heading.isConnected) return;
        await api("/api/v1/entries", "POST", encrypted);
        if (operation !== generation || !heading.isConnected) return;
        text.value = "";
        file.value = "";
        await navigate("inbox");
        message(m("Text saved."));
      } finally {
        text.disabled = false;
        file.disabled = false;
      }
    },
    controls,
  );
  send.prepend(icon("lock"));
  text.oninput = () => {
    version++;
    fileRead = undefined;
    emptyFile = false;
    file.value = "";
    clearFieldError(file);
    send.disabled = false;
  };
  file.onchange = () => {
    const selected = file.files?.[0];
    if (!selected) {
      version++;
      fileRead = undefined;
      emptyFile = false;
      send.disabled = false;
      return;
    }
    const current = ++version;
    send.disabled = true;
    fileRead = (async () => {
      try {
        if (selected.size > 1048576)
          throw new Error("Text must be at most 1 MiB.");
        let decoded;
        try {
          decoded = new TextDecoder("utf-8", { fatal: true }).decode(
            await selected.arrayBuffer(),
          );
        } catch {
          throw new InterfaceError(m("Choose a valid UTF-8 text file."));
        }
        if (
          operation !== generation ||
          !heading.isConnected ||
          current !== version
        )
          return;
        text.value = decoded;
        clearFieldError(text);
        emptyFile = selected.size === 0;
      } finally {
        if (
          operation === generation &&
          heading.isConnected &&
          current === version
        )
          send.disabled = false;
      }
    })();
    void fileRead.catch((e) => {
      if (
        operation === generation &&
        heading.isConnected &&
        current === version
      )
        setFieldError(file, failureCopy(e));
    });
  };
  button(m("Back to inbox"), () => navigate("inbox"), app, "text-action");
}
function about() {
  pageHeading(app, m("About"));
  const background = el("article");
  background.className = "technical-background";
  el("h2", m("Technical background"), background);
  for (const [title, paragraphs] of [
    [
      m("Account access"),
      [
        m(
          "Manage your devices and encrypted entries. Signing in does not unlock their contents.",
        ),
        m(
          "This account can manage metadata, devices and deletion. Your SSH keys are still required to read encrypted text.",
        ),
      ],
    ],
    [
      m("Encryption and keys"),
      [
        m("Your keys stay on your devices."),
        m(
          "Text is encrypted locally with AES-256-GCM. A separate age envelope protects the content key for each receiving SSH public key.",
        ),
        m(
          "Supported keys: Ed25519 and RSA of at least 2048 bits. An encrypted private key still needs its existing passphrase.",
        ),
      ],
    ],
    [
      m("Receiving public keys"),
      [
        m(
          "The account owner adds public keys in the browser. New keys receive future text immediately; an old authorized key must explicitly grant selected history.",
        ),
        m(
          "Future recipients are trusted through your account and this website. A compromised account or server could add a receiving key for new text.",
        ),
      ],
    ],
    [
      m("Storage and retention"),
      [
        m(
          "Permanent inbox entries remain until you delete them. One-time shares expire after 72 hours and can be collected once, after the sender has gone offline.",
        ),
        m(
          "The relay stores ciphertext and operational metadata. It cannot recover a lost SSH private key or a lost share receipt.",
        ),
      ],
    ],
  ] as [Copy, Copy[]][]) {
    const section = el("section", undefined, background);
    el("h3", title, section);
    for (const paragraph of paragraphs) note(paragraph, section);
  }
}
async function devices() {
  if (!requireSession()) return;
  const operation = generation;
  const heading = pageHeading(app, m("Devices"));
  let loaded;
  try {
    const finishLoad = startLoad(m("Loading devices…"));
    loaded = await verifyRoster().finally(finishLoad);
  } catch (e) {
    if (operation === generation && heading.isConnected)
      loadFailure(
        m("Could not load devices. {detail}", { detail: failureCopy(e) }),
        () => {
          void navigate("devices", {
            focusDestination: (view) =>
              view.querySelector<HTMLElement>(
                "[data-roster-heading], [data-load-retry]",
              ),
          });
        },
      );
    return;
  }
  if (operation !== generation || !heading.isConnected) return;
  const layout = el("div");
  layout.className = "workflow-split device-layout";
  const management = el("section", undefined, layout);
  const title = el("div", undefined, management);
  title.className = "collection-heading";
  const rosterHeading = el("h2", m("Registered devices"), title);
  rosterHeading.tabIndex = -1;
  rosterHeading.dataset.rosterHeading = "";
  async function refreshDevices(success: Copy, fingerprint?: string) {
    if (!heading.isConnected) return;
    const nextNavigation = navigationGeneration + 1;
    await navigate("devices", {
      focusDestination: (view) => {
        const device =
          fingerprint &&
          Array.from(
            view.querySelectorAll<HTMLElement>("[data-device-heading]"),
          ).find(
            (candidate) => candidate.dataset.deviceHeading === fingerprint,
          );
        return (
          device ||
          view.querySelector<HTMLElement>(
            "[data-roster-heading], [data-load-retry]",
          ) ||
          status
        );
      },
    });
    if (
      nextNavigation === navigationGeneration &&
      app.querySelector("[data-roster-heading]")
    )
      message(success);
  }
  note(
    m(loaded.devices.length === 1 ? "{count} device" : "{count} devices", {
      count: loaded.devices.length,
    }),
    title,
  );
  const ledger = el("div", undefined, management);
  ledger.className = "device-ledger";
  if (!loaded.devices.length)
    emptyState(
      ledger,
      m("No public keys yet"),
      m("Add a public key to receive new text on that device."),
    );
  for (const device of loaded.devices) {
    const row = el("section", undefined, ledger);
    row.className = "card device-record";
    const head = el("div", undefined, row);
    head.className = "device-heading";
    const nameHeading = el("h3", device.name || m("Unnamed device"), head);
    nameHeading.tabIndex = -1;
    nameHeading.dataset.deviceHeading = device.fingerprint;
    const labels: Record<string, Copy> = {
      active: m("Active"),
      revoked: m("Revoked"),
      pending: m("Pending"),
    };
    const state = el("span", labels[device.state] || device.state, head);
    state.className = "badge device-status";
    state.dataset.state = device.state;
    el("code", device.fingerprint, row).className = "fingerprint";
    const publicKey = el("details", undefined, row);
    publicKey.className = "public-key";
    el("summary", m("Public key"), publicKey);
    el("pre", device.public_key, publicKey);
    copyButton(m("Copy public key"), () => device.public_key, publicKey);
    const edit = el("div", undefined, row);
    edit.className = "device-edit";
    const nameGroup = el("div", undefined, edit);
    const name = field(m("Device name"), nameGroup);
    name.value = device.name;
    name.maxLength = 200;
    const actions = el("div", undefined, edit);
    actions.className = "row";
    button(
      m("Rename"),
      async () => {
        await api(
          "/api/v1/devices/" + encodeURIComponent(device.fingerprint),
          "PATCH",
          { name: name.value },
        );
        if (!heading.isConnected) return;
        setText(nameHeading, name.value || m("Unnamed device"));
        message(m("Device renamed."));
      },
      actions,
      "secondary",
    );
    if (device.state !== "revoked")
      button(
        m("Revoke device"),
        {
          prepare: async (opener) => {
            if (
              !(await modal.confirm({
                opener,
                title: m("Revoke device"),
                description: m(
                  "Revoke this device? Future access is denied; existing copies remain readable.",
                ),
                confirmLabel: m("Revoke device"),
              })) ||
              operation !== generation
            )
              return;
            return async () => {
              await api(
                "/api/v1/devices/" + encodeURIComponent(device.fingerprint),
                "DELETE",
              );
              if (pin)
                pin = {
                  ...pin,
                  revoked: [
                    ...new Set([...(pin.revoked || []), device.fingerprint]),
                  ],
                };
              await refreshDevices(m("Device revoked."), device.fingerprint);
            };
          },
        },
        actions,
        "danger",
      );
  }
  const registration = el("section", undefined, layout);
  registration.className = "workflow-panel key-registration";
  el("h2", m("Add a device"), registration);
  const name = field(m("Device name"), registration);
  name.maxLength = 200;
  name.autocomplete = "off";
  const publicKey = area(m("SSH public key"), registration, {
    help: m("Paste one public key. Never paste a private key."),
  });
  publicKey.rows = 4;
  publicKey.maxLength = 16384;
  publicKey.autocomplete = "off";
  publicKey.autocapitalize = "off";
  setAttributeText(
    publicKey,
    "placeholder",
    m("ssh-ed25519 AAAA… or ssh-rsa AAAA…"),
  );
  const fingerprint = el("output", "", registration);
  fingerprint.className = "fingerprint key-preview";
  fingerprint.setAttribute("aria-live", "polite");
  let previewVersion = 0;
  publicKey.onblur = async () => {
    const version = ++previewVersion;
    const selected = publicKey.value;
    if (!selected.trim()) {
      fingerprint.textContent = "";
      return;
    }
    try {
      const checked = await crypto.call({
        op: "public-key",
        public_key: selected,
      });
      if (
        operation !== generation ||
        !heading.isConnected ||
        previewVersion !== version ||
        publicKey.value !== selected
      )
        return;
      fingerprint.textContent = checked.fingerprint;
    } catch {
      if (heading.isConnected && previewVersion === version)
        fingerprint.textContent = "";
    }
  };
  button(
    m("Add public key"),
    async () => {
      const selected = publicKey.value;
      const deviceName = name.value.trim();
      clearFieldError(publicKey);
      clearFieldError(name);
      if (!deviceName) {
        setFieldError(name, m("Enter a device name."));
        return;
      }
      let checked;
      try {
        checked = await crypto.call({
          op: "public-key",
          public_key: selected,
        });
      } catch (e) {
        if (operation === generation && publicKey.value === selected)
          setFieldError(publicKey, failureCopy(e));
        return;
      }
      if (operation !== generation || publicKey.value !== selected) return;
      fingerprint.textContent = checked.fingerprint;
      await api("/api/v1/devices", "POST", {
        public_key: checked.public_key,
        name: deviceName,
      });
      if (operation !== generation || !heading.isConnected) return;
      await refreshDevices(m("Public key added."));
    },
    registration,
  );
  if (loaded.devices.some((device: any) => device.state !== "revoked")) {
    const danger = el("details");
    danger.className = "danger-zone";
    el("summary", m("Reset device trust"), danger);
    note(
      m(
        "Use this only when all active keys are lost. Reset starts a future-only epoch; old history remains locked without its original keys.",
      ),
      danger,
      "warning",
    );
    const reset = field(m("Type RESET to start a new trust epoch"), danger);
    button(
      m("Reset trust for future entries"),
      {
        prepare: async (opener) => {
          if (reset.value !== "RESET") {
            setFieldError(reset, m("Type RESET to confirm."));
            return;
          }
          if (
            !(await modal.confirm({
              opener,
              title: m("Reset trust for future entries"),
              description: m(
                "All old history remains locked without old keys. Start a future-only trust epoch?",
              ),
              confirmLabel: m("Reset trust for future entries"),
            })) ||
            operation !== generation
          )
            return;
          return async () => {
            await api("/api/v1/devices/reset", "POST", { confirm: true });
            pin = undefined;
            await refreshDevices(m("Device trust reset for future entries."));
          };
        },
      },
      danger,
      "danger",
    );
  }
}
async function decrypt(entryID?: string) {
  if (!requireSession()) return;
  const viewSession = session;
  // Verify public observations before exposing import controls: importing a key
  // replaces the crypto worker and must not cancel construction of this view.
  const r = await verifyRoster();
  const heading = pageHeading(app, m("Temporary local decryption"));
  const layout = el("div");
  layout.className = "decryption-layout";
  const section = el("section", undefined, layout);
  section.className = "workflow-panel key-panel";
  el("h2", m("Unlock a local key"), section);
  note(
    m(
      "Use the installed CLI by default. Import here only on a browser and instance you trust.",
    ),
    section,
  );
  note(
    m(
      "This page and its server-supplied JavaScript can read any key you import. A malicious or compromised page can steal that key. Keys and passphrases are never intentionally persisted. Lock, navigation and logout clear displayed text and terminate the crypto worker; browser memory zeroization is not guaranteed.",
    ),
    section,
    "warning",
  );
  const acknowledge = choice(
    m("I understand the browser trust requirement"),
    section,
  );
  const key = field(m("SSH private key file"), section, "file");
  const pass = field(m("Private key passphrase"), section, "password");
  pass.autocomplete = "off";
  const state = el("p", m("Locked"), section);
  state.className = "key-state";
  let clearPreview = () => {};
  let refreshGrantLabels = () => {};
  button(
    m("Import key locally"),
    async () => {
      if (!acknowledge.checked) {
        setFieldError(
          acknowledge,
          m("Read and acknowledge the browser trust requirement."),
        );
        return;
      }
      if (!key.files?.length) {
        setFieldError(key, m("Choose an SSH private key file."));
        return;
      }
      if (key.files[0].size > 65536) {
        setFieldError(key, m("Private key file is too large."));
        return;
      }
      const operation = ++generation;
      const selected = key.files[0];
      const passphrase = pass.value;
      key.value = "";
      pass.value = "";
      imported = undefined;
      clearPreview();
      refreshGrantLabels();
      crypto.lock();
      setText(state, m("Locked"));
      try {
        const privateText = await selected.text();
        if (operation !== generation) return;
        const identity = await crypto.call({
          op: "import",
          private: privateText,
          passphrase,
        });
        if (operation !== generation) return;
        imported = identity;
        refreshGrantLabels();
        setText(
          state,
          m("Unlocked locally · {fingerprint}", {
            fingerprint: identity.fingerprint,
          }),
        );
      } catch (e) {
        if (operation !== generation) return;
        crypto.lock();
        throw e;
      }
    },
    section,
  );
  const viewer = el("section", undefined, layout);
  viewer.className = "workflow-panel entry-preview";
  el("h2", m("Read an encrypted entry"), viewer);
  const loading = loadingState(viewer, m("Loading encrypted entries…"));
  const entries = await metadata("/api/v1/entries").finally(() =>
    loading.remove(),
  );
  if (!heading.isConnected) return;
  if (!entries.length)
    emptyState(
      viewer,
      m("No encrypted entries"),
      m("Send text to your inbox before opening it here."),
    );
  const select = document.createElement("select");
  const placeholder = el("option", m("Choose an encrypted entry"), select);
  placeholder.value = "";
  placeholder.disabled = true;
  for (const e of entries) {
    const option = el(
      "option",
      m("{id} · {provenance}", { id: e.id, provenance: m(e.provenance) }),
      select,
    );
    option.value = e.id;
  }
  select.value = entryID ?? entries[0]?.id ?? "";
  if (select.selectedIndex === -1) select.value = "";
  refreshGrantLabels = () => {
    for (const option of Array.from(select.options)) {
      const entry = entries.find((e) => e.id === option.value);
      if (entry)
        setText(
          option,
          m("{id} · {provenance} · {availability}", {
            id: entry.id,
            provenance: m(entry.provenance),
            availability: m(
              imported
                ? entry.recipients?.includes(imported.fingerprint)
                  ? "grant available"
                  : "locked history"
                : "locked",
            ),
          }),
        );
    }
  };
  refreshGrantLabels();
  const availability = document.createElement("p");
  availability.className = "muted";
  availability.setAttribute("aria-live", "polite");
  availability.setAttribute("aria-atomic", "true");
  labeledField(viewer, m("Encrypted entry"), select, {
    describedBy: availability,
  });
  viewer.append(availability);
  const importHint = m(
    "Import a matching active device key to see whether this history has a grant.",
  );
  if (select.value) setText(availability, importHint);
  const preview = area(m("Decrypted text"), viewer);
  preview.className = "plaintext-preview";
  preview.readOnly = true;
  let selectionVersion = 0;
  const decryptAction = el("div", undefined, viewer);
  let decryptEntry = makeDecryptButton();
  decryptEntry.disabled = !select.value;

  function unavailable(focusChooser: boolean) {
    selectionVersion++;
    preview.value = "";
    select.value = "";
    decryptEntry.disabled = true;
    availability.classList.add("field-error");
    setText(
      availability,
      m(
        select.options.length > 1
          ? "This entry is unavailable. Choose another encrypted entry."
          : "This entry is unavailable.",
      ),
    );
    if (focusChooser) select.focus();
  }
  function resetPendingDecrypt() {
    // Free the current selection to decrypt while a superseded read settles.
    if (decryptEntry.getAttribute("aria-busy") === "true") {
      decryptAction.replaceChildren();
      decryptEntry = makeDecryptButton();
    }
    decryptEntry.disabled = !select.value;
  }
  clearPreview = () => {
    preview.value = "";
    resetPendingDecrypt();
    if (select.value) setText(availability, importHint);
  };
  select.onchange = () => {
    selectionVersion++;
    preview.value = "";
    resetPendingDecrypt();
    message("");
    availability.classList.remove("field-error");
    setText(availability, m("Locked until explicitly decrypted."));
  };
  function makeDecryptButton() {
    return button(
      m("Decrypt selected entry locally"),
      async (opener) => {
        const selectedID = select.value;
        const entry = entries.find((e) => e.id === selectedID);
        const key = imported;
        if (!entry) return;
        preview.value = "";
        if (!key) throw new Error("Import a matching key locally first.");
        if (!entry.recipients?.includes(key.fingerprint)) {
          setText(
            availability,
            m(
              "Locked history — this device has no grant. Use an authorized old device to re-share this entry.",
            ),
          );
          return;
        }
        const operation = generation;
        const version = selectionVersion;
        const isCurrent = () =>
          operation === generation &&
          viewSession === session &&
          version === selectionVersion &&
          select.value === selectedID;
        let encrypted;
        try {
          encrypted = await signed(
            "/api/v1/entries/" + encodeURIComponent(selectedID),
          );
        } catch (e) {
          if (!isCurrent()) return;
          if (e instanceof ApiError && (e.status === 403 || e.status === 404)) {
            const focusChooser = document.activeElement === opener;
            select.selectedOptions[0]?.remove();
            unavailable(focusChooser);
            return;
          }
          throw e;
        }
        if (!isCurrent()) return;
        let plaintext: string;
        try {
          await verifyEntry(encrypted, selectedID, undefined, isCurrent);
          if (!isCurrent()) return;
          const envelope = encrypted.envelopes[key.fingerprint];
          if (!envelope)
            throw new Error("Locked history: no envelope for this key.");
          plaintext = await crypto.call({
            op: "decrypt",
            body: encrypted.body,
            envelope,
          });
        } catch (e) {
          if (!isCurrent()) return;
          throw e;
        }
        if (!isCurrent()) return;
        preview.value = plaintext;
        setText(
          availability,
          m(
            encrypted.provenance === "signed-device"
              ? "Decrypted locally. Device-signed publication."
              : "Decrypted locally. Unsigned account publication; no device sender authentication.",
          ),
        );
      },
      decryptAction,
    );
  }
  const history = el("section", undefined, viewer);
  history.className = "history-grants";
  el("h2", m("Grant selected history"), history);
  note(
    m(
      "An authorized old device can explicitly re-share only this selected entry. Newly paired keys cannot decrypt earlier history automatically.",
    ),
    history,
  );
  const target = document.createElement("select");
  if (!heading.isConnected) return;
  for (const d of r.devices.filter((d: any) => d.state === "active")) {
    const o = el("option", d.name + " · " + d.fingerprint, target);
    o.value = d.fingerprint;
  }
  labeledField(history, m("Recipient device"), target);
  button(
    m("Grant selected entry to device"),
    {
      prepare: async (opener) => {
        if (!imported)
          throw new Error("Import an authorized old device key first.");
        const operation = generation;
        const selectedID = select.value;
        const selectedTarget = target.value;
        if (!selectedID) {
          setFieldError(select, m("Select an entry."));
          return;
        }
        const r = await verifyRoster();
        if (
          operation !== generation ||
          select.value !== selectedID ||
          target.value !== selectedTarget
        )
          return;
        const d = r.devices.find(
          (d: any) => d.fingerprint === selectedTarget && d.state === "active",
        );
        if (!d) throw new Error("Target device is no longer active.");
        if (
          !(await modal.confirm({
            opener,
            title: m("Grant selected history"),
            description: m(
              "Grant only the selected entry {id} to the active device {fingerprint}?",
              { id: selectedID, fingerprint: d.fingerprint },
            ),
            confirmLabel: m("Grant selected entry to device"),
            variant: "primary",
          })) ||
          operation !== generation ||
          select.value !== selectedID ||
          target.value !== selectedTarget
        )
          return;
        return async () => {
          const encrypted = await signed(
            "/api/v1/entries/" + encodeURIComponent(selectedID),
          );
          await verifyEntry(encrypted, selectedID, r);
          if (operation !== generation) return;
          if (!imported) throw new Error("Locked");
          const envelope = encrypted.envelopes[imported.fingerprint];
          if (!envelope)
            throw new Error("This key has no grant for the selected history.");
          const grant = await crypto.call({
            op: "grant",
            roster: r,
            pin,
            fingerprint: d.fingerprint,
            body: encrypted.body,
            envelope,
            public_key: d.public_key,
          });
          if (operation !== generation) return;
          await signed(
            "/api/v1/entries/" + encodeURIComponent(selectedID) + "/grants",
            "POST",
            {
              fingerprint: d.fingerprint,
              envelope: grant.envelope,
              proof: grant.proof,
              epoch: r.epoch,
              roster_revision: r.revision,
            },
          );
          if (operation === generation)
            message(
              m("Selected history grant saved; encrypted body unchanged."),
            );
        };
      },
    },
    history,
    "secondary",
  );
  if (entryID !== undefined && !select.value) {
    // The view is ready. Release busy before updating its live region.
    app.setAttribute("aria-busy", "false");
    unavailable(
      document.activeElement === main ||
        document.activeElement === document.body,
    );
  }
}
async function share() {
  pageHeading(app, m("One-time encrypted share"));
  const operation = generation;
  const workspace = el("div");
  workspace.className = "share-workspace";
  const editor = el("div", undefined, workspace);
  editor.className = "share-editor";
  const surface = el("div", undefined, editor);
  surface.className = "editor-surface";
  const heading = el("div", undefined, surface);
  heading.className = "editor-heading";
  const meta = document.createElement("div");
  meta.className = "editor-meta";
  el("span", m("Encrypted on this device"), meta);
  const count = el("span", m("0 bytes / 1 MiB"), meta);
  const text = area(m("Share text"), surface, {
    labelParent: heading,
    describedBy: count,
  });
  text.className = "share-input";
  setAttributeText(
    text,
    "placeholder",
    m("Paste a note, a command, or a snippet of text…"),
  );
  el("span", m("Plain text · UTF-8"), heading);
  surface.append(meta);
  text.oninput = () => {
    const bytes = new TextEncoder().encode(text.value).length;
    setText(count, m("{bytes} bytes / 1 MiB", { bytes }));
    count.dataset.invalid = String(bytes > 1048576);
    if (bytes > 1048576)
      setFieldError(text, m("Text must be at most 1 MiB."), false);
    else clearFieldError(text);
  };
  const actions = el("div", undefined, editor);
  actions.className = "share-actions";
  const create = button(
    m("Encrypt and create share"),
    async () => {
      if (new TextEncoder().encode(text.value).length > 1048576) {
        setFieldError(text, m("Text must be at most 1 MiB."));
        return;
      }
      const result = await crypto.call({
        op: "share-create",
        origin: location.origin,
        text: text.value,
      });
      if (operation !== generation) return;
      await api("/api/v1/shares", "POST", result.upload);
      if (operation !== generation) return;
      text.value = "";
      text.oninput!(new Event("input"));
      resultBox.replaceChildren();
      workspace.hidden = true;
      el("h2", m("Share ready"), resultBox).prepend(icon("check"));
      note(
        m(
          "Save the full receipt now. Anyone with it can collect this share once. The server cannot recover it.",
        ),
        resultBox,
      );
      const resultLayout = el("div", undefined, resultBox);
      resultLayout.className = "receipt-layout";
      const fields = el("div", undefined, resultLayout);
      fields.className = "receipt-fields";
      const receipt = area(m("Full receipt"), fields);
      receipt.value = result.receipt;
      receipt.readOnly = true;
      const link = field(m("Receipt link"), fields);
      link.value = result.link;
      link.readOnly = true;
      const copyRow = el("div", undefined, fields);
      copyRow.className = "copy-row";
      const copied = m(
        "Receipt copied. Share it only through a trusted channel.",
      );
      const unavailable =
        "Copy is unavailable. Select and copy the receipt above.";
      copyButton(
        m("Copy full receipt"),
        () => receipt.value,
        copyRow,
        "primary",
        copied,
        unavailable,
      );
      copyButton(
        m("Copy link"),
        () => link.value,
        copyRow,
        "secondary",
        copied,
        unavailable,
      );
      button(
        m("Create another share"),
        () => {
          workspace.hidden = false;
          text.focus();
        },
        copyRow,
        "text-action",
      );
      const qrArea = el("div", undefined, resultLayout);
      qrArea.className = "qr-area";
      const cancellation = el("details", undefined, resultBox);
      cancellation.className = "cancellation";
      el("summary", m("Keep a cancellation credential"), cancellation);
      const deletion = field(m("Anonymous deletion credential"), cancellation);
      deletion.value = result.delete_credential;
      deletion.readOnly = true;
      note(
        m(
          "Save this separate credential if you may need to cancel the share after leaving this page.",
        ),
        cancellation,
        "muted",
      );
      button(
        m("Cancel this share"),
        async () => {
          const r = await fetch(
            "/api/v1/shares/" + encodeURIComponent(result.upload.id),
            {
              method: "DELETE",
              headers: { Authorization: "Bearer " + deletion.value },
              credentials: "omit",
              redirect: "error",
            },
          );
          if (!r.ok) throw new Error("Share unavailable.");
          if (operation !== generation || !cancellation.isConnected) return;
          resultBox.replaceChildren();
          workspace.hidden = false;
          text.focus();
          message(m("Share cancelled."));
        },
        cancellation,
        "danger",
      );
      message(
        m(
          "Share encrypted and saved. Copy the receipt before leaving this page.",
        ),
      );
      resultBox.focus();
      try {
        const qr = await crypto.call({ op: "qr", receipt: result.receipt });
        if (operation !== generation) return;
        const image = el("img", undefined, qrArea);
        image.className = "qr";
        setAttributeText(
          image,
          "alt",
          m("QR code containing the full secret receipt link"),
        );
        image.src = "data:image/png;base64," + qr;
        note(m("Same receipt. Scan on another device."), qrArea);
      } catch {
        if (operation === generation)
          note(
            m("QR unavailable. Use the full receipt or link instead."),
            qrArea,
            "muted",
          );
      }
    },
    actions,
  );
  create.prepend(icon("lock"));
  note(m("Expires after 72 hours. Can be claimed once."), actions);
  const notes = el("aside", undefined, workspace);
  notes.className = "delivery-notes";
  el("h2", m("How delivery works"), notes).id = "delivery-notes-title";
  notes.setAttribute("aria-labelledby", "delivery-notes-title");
  const steps = el("ol", undefined, notes);
  for (const [title, description] of [
    [
      m("Pass on the receipt"),
      m(
        "Send all 12 words, the full link or the QR through a trusted channel.",
      ),
    ],
    [
      m("Collect once"),
      m(
        "The recipient decrypts locally. Interrupted delivery can lose the share.",
      ),
    ],
  ]) {
    const li = el("li", undefined, steps);
    el("strong", title, li);
    el("span", description, li);
  }
  const resultBox = el("section");
  resultBox.className = "share-result";
  resultBox.tabIndex = -1;
  setAttributeText(resultBox, "aria-label", m("Share ready"));
}
async function receive() {
  pageHeading(
    app,
    m("Receive an encrypted share"),
    m(
      "Use the full receipt to collect text once. Opening this page does not consume the share.",
    ),
  );
  const layout = el("div");
  layout.className = "workflow-split receive-layout";
  const inputPanel = el("section", undefined, layout);
  inputPanel.className = "workflow-panel receipt-panel";
  el("h2", m("Enter your receipt"), inputPanel);
  const receipt = area(m("Full receipt or receipt link"), inputPanel, {
    help: m("Keep the server address, share ID and all twelve words together."),
  });
  receipt.className = "receipt-input";
  setAttributeText(
    receipt,
    "placeholder",
    m("Paste the complete word receipt or /receive# link"),
  );
  receipt.value = receivedFragment;
  receivedFragment = "";
  const foreignPanel = el("details", undefined, inputPanel);
  foreignPanel.className = "foreign-confirmation";
  el("summary", m("Receipt from another instance?"), foreignPanel);
  const destination = note(
    m("Confirm the destination shown after the receipt is checked."),
    foreignPanel,
    "muted",
  );
  const foreign = choice(
    m(
      "I confirm contacting the foreign receipt instance without account credentials",
    ),
    foreignPanel,
  );
  note(
    m(
      "One claim only. An interrupted delivery can permanently lose the share; claims are never retried automatically.",
    ),
    inputPanel,
    "warning claim-warning",
  );
  let consumed = false;
  const output = el("section");
  output.className = "receive-result";
  output.tabIndex = -1;
  const consume = button(
    m("Consume and decrypt once"),
    async () => {
      if (consumed)
        throw new Error(
          "This claim was already attempted. No automatic retry is available.",
        );
      const operation = generation;
      const secret = receipt.value.trim();
      receipt.disabled = true;
      try {
        let r;
        try {
          r = await crypto.call({ op: "receipt", receipt: secret });
        } catch (e) {
          if (operation !== generation) return;
          receipt.disabled = false;
          setFieldError(receipt, failureCopy(e));
          return;
        }
        if (operation !== generation) return;
        if (r.origin !== location.origin && !foreign.checked) {
          setText(
            destination,
            m("Destination: {origin}", { origin: r.origin }),
          );
          foreignPanel.open = true;
          foreign.focus();
          throw new InterfaceError(
            m(
              "Receipt points to {origin}. Confirm the foreign instance before contacting it.",
              { origin: r.origin },
            ),
          );
        }
        consumed = true;
        receipt.value = "";
        const response = await fetch(
          r.origin + "/api/v1/shares/" + encodeURIComponent(r.id) + "/claim",
          {
            method: "POST",
            headers: { Authorization: "Bearer " + r.credential },
            credentials: "omit",
            cache: "no-store",
            redirect: "error",
          },
        );
        if (operation !== generation) return;
        if (!response.ok)
          throw new Error(
            "Share unavailable. It may be consumed, expired, or deleted.",
          );
        const bytes = new Uint8Array(await response.arrayBuffer());
        if (operation !== generation) return;
        if (bytes.length > 2 * 1048576)
          throw new Error("Share ciphertext is too large.");
        let binary = "";
        for (let i = 0; i < bytes.length; i++)
          binary += String.fromCharCode(bytes[i]);
        const text = await crypto.call({
          op: "share-open",
          receipt: secret,
          ciphertext: btoa(binary),
        });
        if (operation !== generation) return;
        layout.hidden = true;
        output.replaceChildren();
        el("h2", m("Collected and decrypted"), output).prepend(icon("check"));
        note(
          m(
            "Save this text now. This receipt cannot be used to collect it again.",
          ),
          output,
        );
        const preview = area(m("Decrypted text"), output);
        preview.value = text;
        preview.readOnly = true;
        const actions = el("div", undefined, output);
        actions.className = "result-actions";
        copyButton(
          m("Copy decrypted text"),
          () => preview.value,
          actions,
          "primary",
        );
        button(
          m("Receive another share"),
          () => navigate("receive"),
          actions,
          "secondary",
        );
        message(
          m(
            "Consumed and decrypted locally. Save your text now. No retry is possible.",
          ),
        );
        output.focus();
      } finally {
        receipt.disabled = false;
        if (consumed) {
          if (document.activeElement === consume && inputPanel.isConnected)
            receipt.focus();
          consume.disabled = true;
        }
      }
    },
    inputPanel,
  );
  consume.prepend(icon("receive"));
  const notes = el("aside", undefined, layout);
  notes.className = "workflow-notes";
  el("h2", m("Before you collect"), notes).id = "receive-notes-title";
  notes.setAttribute("aria-labelledby", "receive-notes-title");
  for (const [title, text] of [
    [
      m("Opening is safe"),
      m(
        "Links and previews do not consume a share. You choose when to collect it.",
      ),
    ],
    [
      m("Consuming is final"),
      m(
        "The relay releases ciphertext at most once. A failed delivery may lose it.",
      ),
    ],
    [
      m("Save the result"),
      m(
        "Decryption happens here. Locking or leaving clears the displayed text.",
      ),
    ],
  ]) {
    const item = el("div", undefined, notes);
    item.className = "access-rule";
    el("h3", title, item);
    note(text, item);
  }
  receipt.oninput = () => {
    consumed = false;
    consume.disabled = false;
    foreign.checked = false;
    foreignPanel.open = false;
    setText(
      destination,
      m("Confirm the destination shown after the receipt is checked."),
    );
    output.replaceChildren();
    message("");
  };
}
async function navigate(
  view: string,
  options: {
    focusDestination?: (view: HTMLElement) => HTMLElement | null;
    entryID?: string;
  } = {},
) {
  const { focusDestination, entryID } = options;
  const protectedView = [
    "inbox",
    "new-text",
    "devices",
    "decrypt",
    "welcome",
  ].includes(view);
  // Receive uses a receipt credential and can start without an account session.
  // Share creation includes same-origin cookies and needs CSRF for an account session.
  const checkingSession =
    !sessionChecked && (protectedView || view === "login" || view === "share");
  if (!checkingSession && !session && protectedView) view = "login";
  const previousFocus = document.activeElement;
  if (
    previousFocus === menu ||
    previousFocus?.closest("nav") ||
    app.contains(previousFocus)
  )
    main.focus({ preventScroll: true });
  clear();
  const token = ++navigationGeneration;
  currentView = view;
  app.dataset.view = view;
  app.setAttribute("aria-busy", "true");
  const names: Record<string, Copy> = {
    inbox: m("Inbox"),
    "new-text": m("New text"),
    about: m("About"),
    devices: m("Devices"),
    decrypt: m("Local decryption"),
    share: m("One-time share"),
    receive: m("Receive a share"),
    login: m("Account"),
    welcome: m("Welcome to KyrinBox"),
  };
  setText(document.querySelector("#view-label")!, names[view] || m("Inbox"));
  setText(
    document.querySelector("title")!,
    m("{view} · KyrinBox", { view: names[view] || m("Inbox") }),
  );
  setMenu(false);
  document.querySelectorAll<HTMLButtonElement>("nav button").forEach((b) => {
    if (b.dataset.view === view) b.setAttribute("aria-current", "page");
    else b.removeAttribute("aria-current");
  });
  try {
    if (checkingSession) {
      const finishLoad = startLoad(m("Checking session…"));
      try {
        const data = await lookupSession().finally(finishLoad);
        if (token !== navigationGeneration) return;
        providers = data.providers.filter((provider) =>
          ["google", "github", "qq"].includes(provider),
        );
        qqMarkAvailable = data.qq_mark_available === true;
        session = data.account ? data : undefined;
        sessionChecked = true;
      } catch {
        if (token === navigationGeneration)
          loadFailure(m("Could not check your session."), () => {
            void navigate(view, options);
          });
        return;
      }
      await navigate(view, options);
    } else if (view === "login") login();
    else if (view === "welcome") welcome();
    else if (view === "about") about();
    else if (view === "new-text") await newText();
    else if (view === "share") await share();
    else if (view === "receive") await receive();
    else if (view === "devices") await devices();
    else if (view === "decrypt") await decrypt(entryID);
    else await inbox();
  } catch (e) {
    if (token === navigationGeneration) error(e);
  } finally {
    if (token === navigationGeneration) {
      app.setAttribute("aria-busy", "false");
      const focused = document.activeElement;
      if (focusDestination && (focused === document.body || focused === main)) {
        focusDestination(app)?.focus();
      } else if (
        !focused ||
        focused === document.body ||
        focused.closest("nav") ||
        focused === menu
      ) {
        main.focus({ preventScroll: true });
      }
    }
  }
}
async function lookupSession(): Promise<Session & { providers: string[]; qq_mark_available?: boolean }> {
  const data = await api("/api/v1/session");
  if (
    typeof data?.account !== "string" ||
    typeof data.csrf_token !== "string" ||
    !Array.isArray(data.providers)
  )
    throw new Error("Invalid session response");
  return data;
}
const menu = document.querySelector<HTMLButtonElement>("#menu")!;
function setMenu(open: boolean) {
  document.querySelector<HTMLElement>("#primary-navigation")!.dataset.open =
    String(open);
  menu.setAttribute("aria-expanded", String(open));
}
menu.prepend(icon("menu"));
menu.onclick = () => {
  const open = menu.getAttribute("aria-expanded") !== "true";
  setMenu(open);
  if (open) document.querySelector<HTMLButtonElement>("nav button")!.focus();
};
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && menu.getAttribute("aria-expanded") === "true") {
    setMenu(false);
    menu.focus();
  }
});
document.querySelector(".brand-mark")!.append(icon("box"));
document.querySelector("#lock")!.prepend(icon("lock"));
setText(document.querySelector("#instance-origin")!, location.host);
document
  .querySelectorAll<HTMLButtonElement>("nav button")
  .forEach((b) => b.prepend(icon(b.dataset.view!)));
document.querySelector<HTMLAnchorElement>(".skip-link")!.onclick = (event) => {
  event.preventDefault(); // Do not feed a UI anchor into receipt-fragment parsing.
  main.focus();
};
bindButton(document.querySelector<HTMLButtonElement>("#lock")!, {
  action: async () => {
    receivedFragment = "";
    if (
      !sessionChecked &&
      app.querySelector(".loading-state, [data-load-retry]")
    ) {
      locked();
      return;
    }
    const nextNavigation = navigationGeneration + 1;
    await navigate(currentView || "inbox");
    if (nextNavigation === navigationGeneration && !status.textContent)
      message(
        m(
          "Locked. Imported keys, displayed plaintext and receipt references cleared.",
        ),
      );
  },
  onError: error,
});
document.querySelectorAll<HTMLButtonElement>("nav button").forEach(
  (b) =>
    (b.onclick = () => {
      void navigate(b.dataset.view!);
    }),
);
window.addEventListener("pagehide", () => {
  navigationGeneration++;
  generation++;
  locked();
  pin = undefined;
  app.replaceChildren();
  setText(loadAnnouncement, "");
  receivedFragment = "";
});
function locationView() {
  if (pendingApproval || location.pathname === "/login") return "login";
  if (location.pathname === "/welcome") return "welcome";
  if (location.pathname === "/receive") return "receive";
  return "inbox";
}
function locationChanged() {
  receivedFragment = "";
  try {
    receivedFragment = decodeURIComponent(location.hash.slice(1));
  } catch {}
  if (location.hash) history.replaceState(null, "", location.pathname);
  if (receivedFragment.startsWith("login=")) {
    pendingApproval = receivedFragment.slice(6);
    receivedFragment = "";
  }
  void navigate(locationView());
}
window.addEventListener("popstate", locationChanged);
window.addEventListener("hashchange", () => {
  if (location.hash) locationChanged();
});
void navigate(locationView());
