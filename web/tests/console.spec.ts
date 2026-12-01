import { test, expect } from "@playwright/test";
import { checkConfirmation } from "./confirmation-assertions";
import fs from "node:fs";
import { createCipheriv } from "node:crypto";
import os from "node:os";
import path from "node:path";
import { execFileSync, spawnSync } from "node:child_process";
test("anonymous receipt only consumes after explicit action; secrets stay off network", async ({
  page,
}) => {
  const requests: { url: string; body: string }[] = [];
  page.on("request", (r) =>
    requests.push({ url: r.url(), body: r.postData() || "" }),
  );
  await page.goto("/");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  const secret = "browser private note\n世界\n";
  await page.getByLabel("Share text").fill(secret);
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  const receipt = await page.getByLabel("Full receipt").inputValue();
  const link = await page.getByLabel("Receipt link").inputValue();
  expect(receipt.split(" ")).toHaveLength(4);
  expect(link).toContain("/receive#");
  expect(
    requests.some((r) => r.body.includes(secret) || r.body.includes(receipt)),
  ).toBe(false);
  await page.goto(link);
  await expect(
    page.getByRole("button", { name: "Consume and decrypt once" }),
  ).toBeVisible();
  expect(requests.filter((r) => r.url.endsWith("/claim"))).toHaveLength(0);
  await page.getByRole("button", { name: "Consume and decrypt once" }).click();
  await expect(page.getByLabel("Decrypted text")).toHaveValue(secret);
  const words = receipt.split(" ")[3];
  expect(
    requests.some((r) => r.body.includes(words) || r.url.includes(words)),
  ).toBe(false);
  await page.getByRole("button", { name: "Lock and clear" }).click();
  await expect(page.getByLabel("Decrypted text")).toHaveCount(0);
  expect(
    await page.evaluate(() => [localStorage.length, sessionStorage.length]),
  ).toEqual([0, 0]);
  await page.goto(link);
  await page.getByRole("button", { name: "Consume and decrypt once" }).click();
  await expect(page.getByRole("status")).toContainText("unavailable");
});
test("real WASM imports native fixture and lock rejects decryption", async ({
  page,
}) => {
  await page.goto("/");
  const f = JSON.parse(
    fs.readFileSync("../internal/cryptobox/testdata/interop.json", "utf8"),
  );
  const value = await page.evaluate(async (f) => {
    let worker = new Worker("/assets/worker.js");
    let id = 0;
    const call = (input: any) =>
      new Promise<any>((resolve, reject) => {
        worker.onmessage = (e) =>
          e.data.error
            ? reject(new Error(e.data.error))
            : resolve(e.data.value);
        worker.postMessage({ id: ++id, input });
      });
    const c = {
      call,
      lock() {
        worker.terminate();
        worker = new Worker("/assets/worker.js");
      },
    };
    const imported = await c.call({ op: "import", private: atob(f.Private) });
    const text = await c.call({
      op: "decrypt",
      body: f.Body,
      envelope: f.Envelope,
    });
    c.lock();
    let locked = false;
    try {
      await c.call({ op: "decrypt", body: f.Body, envelope: f.Envelope });
    } catch {
      locked = true;
    }
    return { text, locked, fingerprint: imported.fingerprint };
  }, f);
  expect(value.text).toBe("native to WASM\n原样文本\n");
  expect(value.locked).toBe(true);
  expect(value.fingerprint).toMatch(/^SHA256:/);
});

test("account-only upload verifies receiving devices and sends ciphertext without an imported key", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  const fixture = await (await context.request.get("/test/fixture")).json();
  const sent: { url: string; body: string }[] = [];
  page.on("request", (r) =>
    sent.push({ url: r.url(), body: r.postData() || "" }),
  );
  await page.goto("/");
  await expect(page.getByText("fixture-entry", { exact: true })).toBeVisible();
  await expect(page.getByText("page-104", { exact: true })).toBeVisible();
  await expect(
    page.getByText("native encrypted browser preview", { exact: false }),
  ).toHaveCount(0);
  await page
    .locator("nav")
    .getByRole("button", { name: "New text", exact: true })
    .click();
  await page.getByLabel("UTF-8 text file").setInputFiles({
    name: "private-title.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("account-only secret\n秘密\n"),
  });
  await page
    .getByRole("button", { name: "Encrypt and upload", exact: true })
    .click();
  await expect(page.getByRole("status")).toHaveText("Text saved.");
  const upload = JSON.parse(
    sent.find((r) => r.url.endsWith("/entries") && r.body)!.body,
  );
  expect(upload.provenance).toBe("unsigned-account");
  expect(Object.keys(upload.envelopes).sort()).toEqual(
    fixture.keys.map((k: any) => k.fingerprint).sort(),
  );
  expect(
    sent.some(
      (r) =>
        r.body.includes("account-only secret") ||
        r.body.includes("private-title.txt"),
    ),
  ).toBe(false);
  expect(
    await page.evaluate(() => [localStorage.length, sessionStorage.length]),
  ).toEqual([0, 0]);
});
for (const [index, kind] of [
  [0, "Ed25519"],
  [1, "RSA"],
] as const) {
  test(`encrypted ${kind} imports locally, previews native ciphertext, and navigation clears key`, async ({
    page,
    context,
  }) => {
    await context.request.get("/test/login");
    const fixture = await (await context.request.get("/test/fixture")).json();
    const key = fixture.keys[index];
    const sent: string[] = [];
    page.on("request", (r) => sent.push(r.postData() || ""));
    await page.goto("/");
    await page
      .getByRole("button", { name: "Local decryption", exact: true })
      .click();
    await expect(
      page.getByText("This page and its server-supplied JavaScript", {
        exact: false,
      }),
    ).toBeVisible();
    await page.getByLabel("I understand the browser trust requirement").check();
    await page.getByLabel("SSH private key file").setInputFiles({
      name: "id_private",
      mimeType: "text/plain",
      buffer: Buffer.from(key.private),
    });
    await page.getByLabel("Private key passphrase").fill("wrong");
    await page.getByRole("button", { name: "Import key locally" }).click();
    await expect(page.getByRole("status")).toContainText("cannot unlock");
    await expect(page.getByText("Locked", { exact: true })).toBeVisible();
    await page.getByLabel("SSH private key file").setInputFiles({
      name: "id_private",
      mimeType: "text/plain",
      buffer: Buffer.from(key.private),
    });
    await page.getByLabel("Private key passphrase").fill(key.passphrase);
    await page.getByRole("button", { name: "Import key locally" }).click();
    await expect(
      page.getByText("Unlocked locally · " + key.fingerprint, { exact: true }),
    ).toBeVisible({ timeout: 20000 });
    await page
      .getByLabel("Encrypted entry", { exact: true })
      .selectOption("fixture-entry");
    await page
      .getByRole("button", { name: "Decrypt selected entry locally" })
      .click();
    await expect(page.getByLabel("Decrypted text")).toHaveValue(
      "native encrypted browser preview\n世界\n",
      { timeout: 20000 },
    );
    if (index === 1) {
      await expect(
        page.getByRole("option", { name: /locked-history.*locked history/ }),
      ).toHaveCount(1);
      await page
        .getByLabel("Encrypted entry", { exact: true })
        .selectOption("locked-history");
      await page
        .getByRole("button", { name: "Decrypt selected entry locally" })
        .click();
      await expect(
        page.getByText("Locked history — this device has no grant.", {
          exact: false,
        }),
      ).toBeVisible();
      await expect(page.getByLabel("Decrypted text")).toHaveValue("");
    }
    expect(
      sent.some(
        (body) =>
          body.includes(key.private) ||
          body.includes(key.passphrase) ||
          body.includes("native encrypted browser preview"),
      ),
    ).toBe(false);
    await page.getByRole("button", { name: "Devices" }).click();
    await expect(page.getByLabel("Decrypted text")).toHaveCount(0);
    await page
      .getByRole("button", { name: "Local decryption", exact: true })
      .click();
    await expect(page.getByText("Locked", { exact: true })).toBeVisible();
    await page
      .getByRole("button", { name: "Decrypt selected entry locally" })
      .click();
    await expect(page.getByRole("status")).toContainText(
      "Import a matching key",
    );
    expect(
      await page.evaluate(() => [localStorage.length, sessionStorage.length]),
    ).toEqual([0, 0]);
  });
}

test("foreign receipt requires confirmation and never forwards the account cookie", async ({
  baseURL,
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await page.getByLabel("Share text").fill("foreign fixture");
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  const receipt = (await page.getByLabel("Full receipt").inputValue()).replace(
    baseURL!,
    "https://127.0.0.1:9444",
  );
  const outgoing: any[] = [];
  await page.route("https://127.0.0.1:9444/**", async (route) => {
    const request = route.request();
    outgoing.push({
      method: request.method(),
      headers: await request.allHeaders(),
    });
    await route.fulfill({
      status: request.method() === "OPTIONS" ? 204 : 404,
      headers: {
        "Access-Control-Allow-Origin": baseURL!,
        "Access-Control-Allow-Methods": "POST",
        "Access-Control-Allow-Headers": "authorization",
      },
    });
  });
  await page
    .getByRole("button", { name: "Receive a share", exact: true })
    .click();
  await page.getByLabel("Full receipt or receipt link").fill(receipt);
  await page.getByRole("button", { name: "Consume and decrypt once" }).click();
  await expect(page.getByRole("status")).toContainText(
    "Confirm the foreign instance",
  );
  expect(outgoing).toHaveLength(0);
  await page
    .getByLabel(
      "I confirm contacting the foreign receipt instance without account credentials",
    )
    .check();
  await page.getByRole("button", { name: "Consume and decrypt once" }).click();
  await expect(page.getByRole("status")).toContainText("unavailable");
  expect(outgoing.filter((r) => r.method === "POST")).toHaveLength(1);
  expect(outgoing.some((r) => r.headers.cookie)).toBe(false);
});

async function importOldKey(page: any, context: any) {
  await context.request.get("/test/login");
  const fixture = await (await context.request.get("/test/fixture")).json();
  await page.goto("/");
  await page
    .getByRole("button", { name: "Local decryption", exact: true })
    .click();
  await page.getByLabel("I understand the browser trust requirement").check();
  await page.getByLabel("SSH private key file").setInputFiles({
    name: "old",
    mimeType: "text/plain",
    buffer: Buffer.from(fixture.keys[0].private),
  });
  await page.getByLabel("Private key passphrase").fill("fixture-pass");
  await page.getByRole("button", { name: "Import key locally" }).click();
  await expect(
    page.getByText("Unlocked locally · " + fixture.keys[0].fingerprint, {
      exact: true,
    }),
  ).toBeVisible();
  return fixture;
}
test("browser refuses challenge scope substitution before signing", async ({
  page,
  context,
}) => {
  await importOldKey(page, context);
  await page
    .getByLabel("Encrypted entry", { exact: true })
    .selectOption("fixture-entry");
  let field = "path";
  await page.route("**/api/v1/device-challenges", async (route) => {
    const response = await route.fetch();
    const challenge = await response.json();
    challenge[field] = (
      {
        version: 2,
        instance: "https://foreign.example",
        account: "another-account",
        method: "DELETE",
        path: "/api/v1/entries/swap-entry",
        body_digest: "0".repeat(64),
      } as any
    )[field];
    await route.fulfill({ response, json: challenge });
  });
  let signedReads = 0;
  page.on("request", (request) => {
    if (
      request.method() === "GET" &&
      request.url().endsWith("/api/v1/entries/fixture-entry")
    )
      signedReads++;
  });
  for (field of [
    "version",
    "instance",
    "account",
    "method",
    "path",
    "body_digest",
  ]) {
    await page
      .getByRole("button", { name: "Decrypt selected entry locally" })
      .click();
    await expect(page.getByRole("status")).toContainText(
      "challenge scope mismatch",
    );
  }
  expect(signedReads).toBe(0);
  await expect(page.getByLabel("Decrypted text")).toHaveValue("");
});
test("swapped valid body is rejected before preview or selected-history grant", async ({
  page,
  context,
}) => {
  const fixture = await importOldKey(page, context);
  const swapped = await (
    await context.request.get("/test/swapped-entry")
  ).json();
  await page.route("**/api/v1/entries/fixture-entry", (route) =>
    route.fulfill({ json: swapped }),
  );
  let grants = 0;
  page.on("request", (r) => {
    if (r.url().endsWith("/grants")) grants++;
  });
  await page
    .getByLabel("Encrypted entry", { exact: true })
    .selectOption("fixture-entry");
  await page
    .getByRole("button", { name: "Decrypt selected entry locally" })
    .click();
  await expect(page.getByRole("status")).toContainText(
    "Selected entry binding mismatch",
  );
  await expect(page.getByLabel("Decrypted text")).toHaveValue("");
  await page
    .getByLabel("Recipient device")
    .selectOption(fixture.keys[1].fingerprint);
  await page
    .getByRole("button", { name: "Grant selected entry to device" })
    .click();
  await page
    .getByRole("dialog", { name: "Grant selected history" })
    .getByRole("button", { name: "Grant selected entry to device" })
    .click();
  await expect(page.getByRole("status")).toContainText(
    "Selected entry binding mismatch",
  );
  expect(grants).toBe(0);
});

test("old device explicitly grants selected history and management can rename, delete, revoke and logout", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  const fixture = await (await context.request.get("/test/fixture")).json();
  await page.goto("/");
  await page
    .getByRole("button", { name: "Local decryption", exact: true })
    .click();
  await page.getByLabel("I understand the browser trust requirement").check();
  await page.getByLabel("SSH private key file").setInputFiles({
    name: "old",
    mimeType: "text/plain",
    buffer: Buffer.from(fixture.keys[0].private),
  });
  await page.getByLabel("Private key passphrase").fill("fixture-pass");
  await page.getByRole("button", { name: "Import key locally" }).click();
  await expect(
    page.getByText("Unlocked locally · " + fixture.keys[0].fingerprint, {
      exact: true,
    }),
  ).toBeVisible();
  await page
    .getByLabel("Encrypted entry", { exact: true })
    .selectOption("locked-history");
  await page
    .getByLabel("Recipient device")
    .selectOption(fixture.keys[1].fingerprint);
  const grantName = "Grant selected entry to device";
  const grantOpener = page
    .locator(".history-grants")
    .getByRole("button", { name: grantName });
  await checkConfirmation(
    page,
    grantOpener,
    page.getByRole("dialog", { name: "Grant selected history" }),
    grantName,
    (request) =>
      request.method() === "POST" &&
      request.url().endsWith("/entries/locked-history/grants"),
  );
  await expect(page.getByRole("status")).toContainText("grant saved");
  await expect(grantOpener).toHaveAttribute("aria-busy", "false");
  await page.reload();
  await page
    .getByRole("button", { name: "Local decryption", exact: true })
    .click();
  await page.getByLabel("I understand the browser trust requirement").check();
  await page.getByLabel("SSH private key file").setInputFiles({
    name: "new",
    mimeType: "text/plain",
    buffer: Buffer.from(fixture.keys[1].private),
  });
  await page.getByLabel("Private key passphrase").fill("fixture-pass");
  await page.getByRole("button", { name: "Import key locally" }).click();
  await expect(
    page.getByText("Unlocked locally · " + fixture.keys[1].fingerprint, {
      exact: true,
    }),
  ).toBeVisible();
  await page
    .getByLabel("Encrypted entry", { exact: true })
    .selectOption("locked-history");
  await page
    .getByRole("button", { name: "Decrypt selected entry locally" })
    .click();
  await expect(page.getByLabel("Decrypted text")).toHaveValue(
    "old history fixture\n",
  );
  await page.getByRole("button", { name: "Inbox", exact: true }).click();
  const history = page
    .getByRole("row")
    .filter({ has: page.getByText("locked-history", { exact: true }) });
  await history.getByRole("button", { name: "Delete globally" }).click();
  await page
    .getByRole("dialog", { name: "Delete entry globally" })
    .getByRole("button", { name: "Delete globally" })
    .click();
  await expect(page.getByText("locked-history", { exact: true })).toHaveCount(
    0,
  );
  await page.getByRole("button", { name: "Devices" }).click();
  const rsaCard = page.locator("section.card").filter({
    has: page.getByText(fixture.keys[1].fingerprint, { exact: true }),
  });
  await rsaCard.getByLabel("Device name").fill("Renamed RSA");
  await rsaCard.getByRole("button", { name: "Rename", exact: true }).click();
  await expect(page.getByRole("status")).toContainText("renamed");
  const staleRoster = await (
    await context.request.get("/api/v1/devices")
  ).json();
  await page.route("**/api/v1/devices", (route) =>
    route.fulfill({ json: staleRoster }),
  );
  const previousDeviceRow = await rsaCard.elementHandle();
  await checkConfirmation(
    page,
    rsaCard.getByRole("button", { name: "Revoke device" }),
    page.getByRole("dialog", { name: "Revoke device" }),
    "Revoke device",
    (request) =>
      request.method() === "DELETE" &&
      request.url().includes("/api/v1/devices/"),
  );
  // Rename now updates its heading immediately; wait for revoke's actual rerender.
  await expect
    .poll(() => previousDeviceRow!.evaluate((row) => row.isConnected))
    .toBe(false);
  await expect(page.getByRole("alert")).toContainText(
    /revocation|revoked|rollback/,
  );
  await expect(page.getByRole("heading", { name: "Renamed RSA" })).toHaveCount(
    0,
  );
  await page
    .locator("nav")
    .getByRole("button", { name: "New text", exact: true })
    .click();
  await page.getByLabel("UTF-8 text file").setInputFiles({
    name: "stale.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("must not encrypt to revoked key"),
  });
  await page
    .getByRole("button", { name: "Encrypt and upload", exact: true })
    .click();
  await expect(page.getByRole("status")).toContainText(
    /revocation|revoked|rollback/,
  );
  await page.unroute("**/api/v1/devices");
  await page.getByRole("button", { name: "Devices" }).click();
  await expect(
    page.getByRole("heading", { name: "Renamed RSA" }),
  ).toBeVisible();
  await expect(
    page
      .locator("section.card")
      .filter({ has: page.getByRole("heading", { name: "Renamed RSA" }) })
      .getByText("Revoked", { exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Account", exact: true }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(
    page.getByText("Account sign-in is not configured", { exact: false }),
  ).toBeVisible();
  await expect(page.getByLabel("Decrypted text")).toHaveCount(0);
  expect(
    await page.evaluate(() => [localStorage.length, sessionStorage.length]),
  ).toEqual([0, 0]);
});

test("real CLI and browser exchange full receipts in both directions", async ({
  baseURL,
  page,
  context,
}) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "kyrin-browser-cli-"));
  try {
    const cert = await (await context.request.get("/test/cert")).text();
    fs.writeFileSync(path.join(dir, "ca.pem"), cert, { mode: 0o600 });
    const binary = path.join(dir, "kyrin");
    execFileSync(process.env.GO || "go", [
      "build",
      "-o",
      binary,
      "../cmd/kyrin",
    ]);
    const args = ["--server", baseURL!, "--config", path.join(dir, "config")];
    const env = { ...process.env, SSL_CERT_FILE: path.join(dir, "ca.pem") };
    await page.goto("/");
    await page
      .getByRole("button", { name: "One-time share", exact: true })
      .click();
    await page.getByLabel("Share text").fill("browser to CLI\n原样\n");
    await page
      .getByRole("button", { name: "Encrypt and create share" })
      .click();
    const receipt = await page.getByLabel("Full receipt").inputValue();
    fs.writeFileSync(path.join(dir, "receipt"), receipt, { mode: 0o600 });
    const claimed = spawnSync(
      binary,
      [...args, "claim", "--receipt-file", path.join(dir, "receipt")],
      { encoding: "utf8", env },
    );
    expect(claimed.status, claimed.stderr).toBe(0);
    expect(claimed.stdout).toBe("browser to CLI\n原样\n");
    const shared = spawnSync(binary, [...args, "share", "--link"], {
      input: "CLI to browser\n保持换行\n",
      encoding: "utf8",
      env,
    });
    expect(shared.status, shared.stderr).toBe(0);
    expect(shared.stdout.trim()).toContain("/receive#");
    await page.goto(shared.stdout.trim());
    await page
      .getByRole("button", { name: "Consume and decrypt once" })
      .click();
    await expect(page.getByLabel("Decrypted text")).toHaveValue(
      "CLI to browser\n保持换行\n",
    );
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test("lock cancels an in-flight private-file read before any new import can run", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  const fixture = await (await context.request.get("/test/fixture")).json();
  await page.goto("/");
  await page
    .getByRole("button", { name: "Local decryption", exact: true })
    .click();
  await page.evaluate(() => {
    const nativeText = File.prototype.text;
    const nativePost = Worker.prototype.postMessage;
    const w = window as any;
    w.importAttempts = 0;
    File.prototype.text = function () {
      if (this.name !== "delayed-private") return nativeText.call(this);
      return new Promise<string>((resolve) => {
        w.resumePrivateRead = () => nativeText.call(this).then(resolve);
      });
    };
    Worker.prototype.postMessage = function (...args: any[]) {
      if (args[0]?.input?.op === "import") w.importAttempts++;
      return (nativePost as any).apply(this, args);
    };
  });
  await page.getByLabel("I understand the browser trust requirement").check();
  await page.getByLabel("SSH private key file").setInputFiles({
    name: "delayed-private",
    mimeType: "text/plain",
    buffer: Buffer.from(fixture.keys[0].private),
  });
  await page.getByLabel("Private key passphrase").fill("fixture-pass");
  await page.getByRole("button", { name: "Import key locally" }).click();
  await expect
    .poll(() => page.evaluate(() => Boolean((window as any).resumePrivateRead)))
    .toBe(true);
  await page.getByRole("button", { name: "Lock and clear" }).click();
  await expect(page.getByText("Locked", { exact: true })).toBeVisible();
  await page.evaluate(() => (window as any).resumePrivateRead());
  expect(await page.evaluate(() => (window as any).importAttempts)).toBe(0);
  await page
    .getByRole("button", { name: "Decrypt selected entry locally" })
    .click();
  await expect(page.getByRole("status")).toContainText("Import a matching key");
});

test("headless approval fragment opens explicit account approval without consuming on page load", async ({
  page,
  context,
}) => {
  const login = await (
    await context.request.post("/api/v1/login/start")
  ).json();
  await context.request.get("/test/login");
  await page.goto("/#login=" + login.approval_code);
  await expect(page.getByLabel("Terminal approval code")).toHaveValue(
    login.approval_code,
  );
  const session = await (await context.request.get("/api/v1/session")).json();
  const pending = await context.request.post("/api/v1/login/poll", {
    data: { id: login.id, poll_secret: login.poll_secret },
    headers: { "X-CSRF-Token": session.csrf_token },
  });
  expect(pending.status()).toBe(202);
  await page.getByRole("button", { name: "Approve terminal login" }).click();
  await expect(page.getByRole("status")).toContainText("approved");
  const redeemed = await context.request.post("/api/v1/login/poll", {
    data: { id: login.id, poll_secret: login.poll_secret },
    headers: { "X-CSRF-Token": session.csrf_token },
  });
  expect(redeemed.status()).toBe(200);
  expect((await redeemed.json()).credential).toBeTruthy();
});

test("production worker requires the C++ OpenSSL WASM body backend", async ({
  page,
}) => {
  await page.goto("/");
  const backend = await page.evaluate(
    () =>
      new Promise<any>((resolve) => {
        const worker = new Worker("/assets/worker.js");
        worker.onmessage = (event) => {
          worker.terminate();
          resolve(event.data);
        };
        worker.postMessage({ id: 1, input: { op: "backend" } });
      }),
  );
  expect(backend).toEqual({ id: 1, value: "cpp-openssl-wasm" });
});

test("missing C++ body module fails closed before private key import", async ({
  page,
}) => {
  await page.route("**/assets/kyrin-core.wasm", (route) => route.abort());
  await page.goto("/");
  const result = await page.evaluate(
    () =>
      new Promise<any>((resolve) => {
        const worker = new Worker("/assets/worker.js");
        worker.onmessage = (event) => {
          worker.terminate();
          resolve(event.data);
        };
        worker.postMessage({ id: 1, input: { op: "backend" } });
      }),
  );
  expect(result.error).toContain("Local crypto unavailable");
  expect(result.value).toBeUndefined();
});

test("C++ WASM matches reference AES-256-GCM and rejects tampering at boundaries", async ({
  page,
}) => {
  const vectors = [0, 1, 15, 16, 17, 1024, 1048576].map((size) => {
    const key = Buffer.alloc(32, 0x31),
      nonce = Buffer.alloc(12, 0x42),
      aad = Buffer.from("instance+id binding");
    const plain = Buffer.alloc(size, 0x53);
    const cipher = createCipheriv("aes-256-gcm", key, nonce);
    cipher.setAAD(aad);
    const sealed = Buffer.concat([
      cipher.update(plain),
      cipher.final(),
      cipher.getAuthTag(),
    ]);
    return {
      key: [...key],
      nonce: [...nonce],
      aad: [...aad],
      plain: [...plain],
      sealed: [...sealed],
    };
  });
  await page.goto("/");
  const outcomes = await page.evaluate(async (vectors) => {
    const worker = new Worker("/test/core-vectors.js");
    const call = (encrypt: boolean, v: any, input: number[]) =>
      new Promise<any>((resolve) => {
        worker.onmessage = ({ data }) => resolve(data);
        worker.postMessage({
          encrypt,
          key: new Uint8Array(v.key),
          nonce: new Uint8Array(v.nonce),
          aad: new Uint8Array(v.aad),
          input: new Uint8Array(input),
        });
      });
    const outcomes = [];
    for (const v of vectors) {
      const enc = await call(true, v, v.plain);
      const dec = await call(false, v, v.sealed);
      const bad = [...v.sealed];
      bad[bad.length - 1] ^= 1;
      const rejected = await call(false, v, bad);
      outcomes.push({
        encrypted:
          !enc.error &&
          enc.result.every((b: number, i: number) => b === v.sealed[i]) &&
          enc.result.length === v.sealed.length,
        decrypted:
          !dec.error &&
          dec.result.every((b: number, i: number) => b === v.plain[i]) &&
          dec.result.length === v.plain.length,
        rejected: rejected.result === null,
      });
    }
    worker.terminate();
    return outcomes;
  }, vectors);
  expect(outcomes).toEqual(
    vectors.map(() => ({ encrypted: true, decrypted: true, rejected: true })),
  );
});
