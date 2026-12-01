import { test, expect } from "@playwright/test";

test("technical background is discoverable from a quiet account screen in both languages", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  await expect(
    page.getByRole("tab", { name: "Text entries", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Account", exact: true }).click();
  await expect(
    page.getByText("Your keys stay on your devices.", { exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("heading", { name: "Connect a terminal" }),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "About", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Technical background", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText("Your keys stay on your devices.", { exact: true }),
  ).toBeVisible();
  await page
    .getByRole("combobox", { name: "界面语言 / Language" })
    .selectOption("zh-CN");
  await expect(
    page.getByRole("heading", { name: "技术背景", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "关于", exact: true }),
  ).toHaveAttribute("aria-current", "page");
});

test("inbox foregrounds saved entries and owned shares with creation in a separate view", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await page
    .getByLabel("Share text")
    .fill("disposable owned share for the library");
  const created = page.waitForRequest(
    (request) =>
      request.url().endsWith("/api/v1/shares") && request.method() === "POST",
  );
  await page
    .getByRole("button", { name: "Encrypt and create share", exact: true })
    .click();
  const id = (await created).postDataJSON().id;
  await expect(page.getByLabel("Full receipt", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Inbox", exact: true }).click();
  await expect(page.getByText("fixture-entry", { exact: true })).toBeVisible();
  await page.getByRole("tab", { name: "One-time shares", exact: true }).click();
  await expect(
    page.locator(".owned-share").filter({ hasText: id }),
  ).toHaveCount(1);
  await expect(
    page.locator(".owned-share").filter({ hasText: id }),
  ).toBeVisible();
  await expect(page.getByLabel("UTF-8 text file", { exact: true })).toHaveCount(
    0,
  );
  await page
    .locator("nav")
    .getByRole("button", { name: "New text", exact: true })
    .click();
  await expect(
    page.getByLabel("UTF-8 text file", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Encrypt and upload", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Inbox", exact: true }).click();
  await page.getByRole("tab", { name: "Text entries", exact: true }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(
    page.getByRole("tab", { name: "One-time shares", exact: true }),
  ).toHaveAttribute("aria-selected", "true");
  await expect(
    page.locator(".owned-share").filter({ hasText: id }),
  ).toHaveCount(1);
});

test("a browser owner adds a public key and uploads without terminal setup", async ({
  page,
  context,
}) => {
  const fixture = await (await context.request.get("/test/fixture")).json();
  await context.request.get("/test/login?account=web-public-key-add");
  await page.goto("/");
  await page.getByRole("button", { name: "Devices", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Add a device", exact: true }),
  ).toBeVisible();
  await page.getByLabel("Device name", { exact: true }).fill("New terminal");
  await page
    .getByLabel("SSH public key", { exact: true })
    .fill(fixture.keys[0].public);
  await page
    .getByRole("button", { name: "Add public key", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "New terminal", exact: true }),
  ).toBeVisible();
  await expect(page.locator(".device-status")).toHaveText("Active");
  await expect(
    page.getByLabel("Device confirmation code", { exact: true }),
  ).toHaveCount(0);
  await page
    .locator("nav")
    .getByRole("button", { name: "New text", exact: true })
    .click();
  await page
    .getByLabel("UTF-8 text file", { exact: true })
    .setInputFiles({
      name: "public-fixture.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("public-key upload\n中文\n"),
    });
  await page
    .getByRole("button", { name: "Encrypt and upload", exact: true })
    .click();
  await expect(
    page.getByRole("table", { name: "Encrypted entries", exact: true }),
  ).toBeVisible();
  await expect(page.locator(".entry-ledger tbody tr")).toHaveCount(1);
});

test("private material is rejected locally before public-key registration", async ({
  page,
  context,
}) => {
  const fixture = await (await context.request.get("/test/fixture")).json();
  await context.request.get("/test/login?account=web-reject-private-key");
  const registrations: string[] = [];
  page.on("request", (request) => {
    if (
      request.url().endsWith("/api/v1/devices") &&
      request.method() === "POST"
    )
      registrations.push(request.postData() || "");
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Devices", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Add a device", exact: true }),
  ).toBeVisible();
  await page
    .getByLabel("Device name", { exact: true })
    .fill("Reject private input");
  await page
    .getByLabel("SSH public key", { exact: true })
    .fill(fixture.keys[0].private + fixture.keys[0].public);
  await page
    .getByRole("button", { name: "Add public key", exact: true })
    .click();
  await expect(
    page.getByLabel("SSH public key", { exact: true }),
  ).toHaveAttribute("aria-invalid", "true");
  await expect(
    page.getByLabel("SSH public key", { exact: true }),
  ).toHaveAccessibleDescription(/Never paste a private key.*invalid SSH key/i);
  await expect(
    page.getByLabel("SSH public key", { exact: true }),
  ).toBeFocused();
  expect(registrations).toEqual([]);
  await page
    .getByLabel("SSH public key", { exact: true })
    .fill(fixture.keys[0].public);
  await page
    .getByRole("button", { name: "Add public key", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Reject private input", exact: true }),
  ).toBeVisible();
  expect(registrations).toHaveLength(1);
  expect(registrations[0]).not.toContain("PRIVATE KEY");
});

test("new text accepts pasted text and About navigation clears the imported reading key", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  const fixture = await (await context.request.get("/test/fixture")).json();
  await page.goto("/");
  await page
    .locator("nav")
    .getByRole("button", { name: "New text", exact: true })
    .click();
  await expect(page.getByLabel("Text to save", { exact: true })).toBeVisible();
  await page
    .getByLabel("Text to save", { exact: true })
    .fill("pasted permanent text\n中文\n");
  const publication = page.waitForRequest(
    (request) =>
      request.url().endsWith("/api/v1/entries") && request.method() === "POST",
  );
  await page
    .getByRole("button", { name: "Encrypt and upload", exact: true })
    .click();
  await expect(page.getByRole("status")).toHaveText("Text saved.");
  const id = (await publication).postDataJSON().body.id;
  await page
    .getByRole("button", { name: "Local decryption", exact: true })
    .click();
  await page.getByLabel("I understand the browser trust requirement").check();
  await page
    .getByLabel("SSH private key file", { exact: true })
    .setInputFiles({
      name: "public-test-key",
      mimeType: "text/plain",
      buffer: Buffer.from(fixture.keys[0].private),
    });
  await page
    .getByLabel("Private key passphrase", { exact: true })
    .fill(fixture.keys[0].passphrase);
  await page
    .getByRole("button", { name: "Import key locally", exact: true })
    .click();
  await expect(
    page.getByText("Unlocked locally · " + fixture.keys[0].fingerprint, {
      exact: true,
    }),
  ).toBeVisible();
  await page.getByLabel("Encrypted entry", { exact: true }).selectOption(id);
  await page
    .getByRole("button", {
      name: "Decrypt selected entry locally",
      exact: true,
    })
    .click();
  await expect(page.getByLabel("Decrypted text", { exact: true })).toHaveValue(
    "pasted permanent text\n中文\n",
  );
  await page.getByRole("button", { name: "About", exact: true }).click();
  await expect(page.getByLabel("Decrypted text", { exact: true })).toHaveCount(
    0,
  );
  await page
    .getByRole("button", { name: "Local decryption", exact: true })
    .click();
  await expect(page.getByText("Locked", { exact: true })).toBeVisible();
});

test("leaving new text while recipients load cancels publication", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  await page
    .locator("nav")
    .getByRole("button", { name: "New text", exact: true })
    .click();
  await page
    .getByLabel("Text to save", { exact: true })
    .fill("cancelled draft must stay local");
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/api/v1/devices", async (route) => {
    await held;
    await route.continue();
  });
  const requested = page.waitForRequest("**/api/v1/devices");
  const uploads: string[] = [];
  page.on("request", (r) => {
    if (r.url().endsWith("/entries") && r.method() === "POST")
      uploads.push(r.url());
  });
  const submit = page.getByRole("button", {
    name: "Encrypt and upload",
    exact: true,
  });
  const operation = await submit.elementHandle();
  await submit.click();
  await requested;
  await page.getByRole("button", { name: "About", exact: true }).click();
  release();
  await expect
    .poll(() =>
      operation!.evaluate((element) => element.getAttribute("aria-busy")),
    )
    .toBe("false");
  expect(uploads).toEqual([]);
  await expect(
    page.getByRole("heading", { name: "Technical background", exact: true }),
  ).toBeVisible();
});
