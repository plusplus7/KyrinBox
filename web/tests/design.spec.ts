import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

test("phone navigation is labelled, keyboard reachable and closes after selection", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  const toggle = page.getByRole("button", { name: "Menu" });
  await expect(toggle).toBeVisible();
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await toggle.focus();
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("button", { name: "Inbox", exact: true }),
  ).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(
    page.getByRole("button", { name: "New text", exact: true }),
  ).toBeFocused();
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "One-time encrypted share" }),
  ).toBeVisible();
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(page.locator("main")).toBeFocused();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
});

test("share creation exposes progress, counts UTF-8 bytes and copies the full receipt locally", async ({
  page,
  context,
}) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await page.getByLabel("Share text").fill("你好\n");
  await expect(
    page.getByText("7 bytes / 1 MiB", { exact: true }),
  ).toBeVisible();
  await page.route("**/api/v1/shares", async (route) => {
    if (route.request().method() === "POST") {
      await new Promise((resolve) => setTimeout(resolve, 600));
    }
    await route.continue();
  });
  const create = page.getByRole("button", { name: "Encrypt and create share" });
  await create.click();
  await expect(create).toHaveAttribute("aria-busy", "true");
  await expect(create).toBeDisabled();
  await expect(
    page.getByRole("heading", { name: "Share ready" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Create another share" }),
  ).toBeVisible();
  const receipt = await page
    .getByLabel("Full receipt", { exact: true })
    .inputValue();
  await page.getByRole("button", { name: "Copy full receipt" }).click();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(
    receipt,
  );
  await expect(page.getByRole("status")).toHaveAttribute(
    "data-tone",
    "success",
  );
});

test("share success puts the receipt first and provides an explicit next composition", async ({
  page,
}) => {
  await page.goto("/");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await page.getByLabel("Share text").fill("public UI verification fixture");
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  await expect(
    page.getByRole("heading", { name: "Share ready" }),
  ).toBeVisible();
  await expect(page.getByLabel("Share text")).toBeHidden();
  const box = await page
    .getByLabel("Full receipt", { exact: true })
    .boundingBox();
  expect(box?.y).toBeLessThan(600);
  await page.getByRole("button", { name: "Create another share" }).click();
  await expect(page.getByLabel("Share text")).toBeVisible();
  await expect(page.getByLabel("Share text")).toBeFocused();
  await expect(page.getByLabel("Full receipt", { exact: true })).toBeVisible();
});

test("selected screens pass automated accessibility checks and skip link preserves a draft", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  await expect(page.getByText("fixture-entry", { exact: true })).toBeVisible();
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 });
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
      .analyze();
    expect(results.violations).toEqual([]);
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await page.getByLabel("Share text").fill("draft survives skip link");
  await page.getByRole("link", { name: "Skip to content" }).focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("main")).toBeFocused();
  await expect(page.getByLabel("Share text")).toHaveValue(
    "draft survives skip link",
  );
  expect(await page.evaluate(() => location.hash)).toBe("");
  await page.emulateMedia({ reducedMotion: "reduce" });
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
    .analyze();
  expect(results.violations).toEqual([]);
});

test("cancelling a completed share restores the editor and keyboard focus", async ({
  page,
}) => {
  await page.goto("/");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await page.getByLabel("Share text").fill("disposable cancellation fixture");
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  await expect(
    page.getByRole("heading", { name: "Share ready" }),
  ).toBeVisible();
  await page
    .getByText("Keep a cancellation credential", { exact: true })
    .click();
  await page.getByRole("button", { name: "Cancel this share" }).click();
  await expect(page.getByRole("status")).toContainText("Share cancelled");
  await expect(page.getByLabel("Share text")).toBeVisible();
  await expect(page.getByLabel("Share text")).toBeFocused();
  await expect(
    page.getByRole("button", { name: "Encrypt and create share" }),
  ).toBeEnabled();
});

for (const scenario of [
  {
    view: "Devices",
    endpoint: "devices",
    label: "SSH public key",
  },
  { view: "Local decryption", endpoint: "entries", label: "Encrypted entry" },
  { view: "Local decryption", endpoint: "devices", label: "Recipient device" },
]) {
  test(`late ${scenario.view} ${scenario.endpoint} response cannot append controls after navigation`, async ({
    page,
    context,
  }) => {
    await context.request.get("/test/login");
    await page.goto("/");
    await expect(
      page.getByText("fixture-entry", { exact: true }),
    ).toBeVisible();
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route(`**/api/v1/${scenario.endpoint}`, async (route) => {
      await held;
      await route.continue();
    });
    const requested = page.waitForRequest(`**/api/v1/${scenario.endpoint}`);
    await page
      .getByRole("button", { name: scenario.view, exact: true })
      .click();
    await requested;
    await page
      .getByRole("button", { name: "One-time share", exact: true })
      .click();
    await expect(
      page.getByRole("heading", { name: "One-time encrypted share" }),
    ).toBeVisible();
    const response = page.waitForResponse(
      (response) =>
        response.url().endsWith(`/api/v1/${scenario.endpoint}`) &&
        !response.headers()["x-kyrin-next-cursor"],
    );
    release();
    await (await response).finished();
    await page.evaluate(
      () =>
        new Promise((resolve) =>
          requestAnimationFrame(() => requestAnimationFrame(resolve)),
        ),
    );
    await expect(page.getByLabel(scenario.label, { exact: true })).toHaveCount(
      0,
    );
    await expect(page.getByLabel("Share text")).toBeVisible();
  });
}

test("import during decryption loading completes the same view without a stuck busy state", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  const fixture = await (await context.request.get("/test/fixture")).json();
  await page.goto("/");
  await expect(page.getByText("fixture-entry", { exact: true })).toBeVisible();
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/api/v1/entries", async (route) => {
    await held;
    await route.continue();
  });
  await page
    .getByRole("button", { name: "Local decryption", exact: true })
    .click();
  await page.getByLabel("I understand the browser trust requirement").check();
  await page.getByLabel("SSH private key file").setInputFiles({
    name: "public-test-key",
    mimeType: "text/plain",
    buffer: Buffer.from(fixture.keys[0].private),
  });
  await page
    .getByLabel("Private key passphrase")
    .fill(fixture.keys[0].passphrase);
  const importButton = page.getByRole("button", { name: "Import key locally" });
  await importButton.click();
  await expect(
    page.getByText("Unlocked locally · " + fixture.keys[0].fingerprint, {
      exact: true,
    }),
  ).toBeVisible();
  release();
  await expect(page.getByLabel("Recipient device")).toBeVisible();
  await expect(page.locator("#app")).toHaveAttribute("aria-busy", "false");
  await expect(importButton).toBeFocused();
});

test("inbox explains empty state and exposes loading and failure feedback", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.route("**/api/v1/entries", async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 500));
    await route.fulfill({ json: [] });
  });
  await page.goto("/");
  await expect(
    page.getByText("Loading encrypted entries…", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "No saved text yet" }),
  ).toBeVisible();
  await expect(
    page.getByText("Choose New text to add an entry."),
  ).toBeVisible();
  await page.unroute("**/api/v1/entries");
  await page.route("**/api/v1/entries", (route) =>
    route.fulfill({ status: 503 }),
  );
  await page.getByRole("button", { name: "Inbox", exact: true }).click();
  await expect(page.getByRole("status")).toHaveAttribute("data-tone", "error");
  await expect(page.getByRole("status")).toContainText("503");
  await expect(page.locator("#app")).toHaveAttribute("aria-busy", "false");
});

test("starting a new action clears the previous error while showing actual progress", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  await expect(page.getByText("fixture-entry", { exact: true })).toBeVisible();
  await page
    .locator("nav")
    .getByRole("button", { name: "New text", exact: true })
    .click();
  const send = page.getByRole("button", { name: "Encrypt and upload" });
  await send.click();
  await expect(page.getByLabel("Text to save")).toHaveAccessibleDescription(
    /Enter text or choose a UTF-8 text file/,
  );
  await page.getByLabel("UTF-8 text file").setInputFiles({
    name: "public-test.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("public UX fixture"),
  });
  await page.route("**/api/v1/devices", async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 650));
    await route.fulfill({ status: 503 });
  });
  await send.click();
  await expect(send).toHaveAttribute("aria-busy", "true");
  await expect(page.locator("#status")).toBeEmpty();
  await expect(page.getByRole("status")).toContainText("503");
});

test("pagehide cancels a pending private-file read before it can restart the worker", async ({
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
    const read = File.prototype.text;
    const post = Worker.prototype.postMessage;
    const state = window as any;
    state.privateImportsAfterLeave = 0;
    File.prototype.text = function () {
      if (this.name !== "delayed-private") return read.call(this);
      return new Promise<string>((resolve) => {
        state.finishPrivateRead = () => read.call(this).then(resolve);
      });
    };
    Worker.prototype.postMessage = function (...args: any[]) {
      if (args[0]?.input?.op === "import") state.privateImportsAfterLeave++;
      return (post as any).apply(this, args);
    };
  });
  await page.getByLabel("I understand the browser trust requirement").check();
  await page.getByLabel("SSH private key file").setInputFiles({
    name: "delayed-private",
    mimeType: "text/plain",
    buffer: Buffer.from(fixture.keys[0].private),
  });
  await page
    .getByLabel("Private key passphrase")
    .fill(fixture.keys[0].passphrase);
  await page.getByRole("button", { name: "Import key locally" }).click();
  await expect
    .poll(() => page.evaluate(() => Boolean((window as any).finishPrivateRead)))
    .toBe(true);
  await page.evaluate(async () => {
    window.dispatchEvent(
      new PageTransitionEvent("pagehide", { persisted: true }),
    );
    await (window as any).finishPrivateRead();
    await new Promise((resolve) =>
      requestAnimationFrame(() => requestAnimationFrame(resolve)),
    );
  });
  expect(
    await page.evaluate(() => (window as any).privateImportsAfterLeave),
  ).toBe(0);
  await expect(page.locator("#app")).toBeEmpty();
});

test("populated inbox reflows without page overflow at phone, tablet and zoom widths", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  for (const width of [375, 768, 1024, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/");
    await expect(
      page.getByText("fixture-entry", { exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole("table", { name: "Encrypted entries" }),
    ).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
  }
  await page.setViewportSize({ width: 720, height: 500 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await expect(
    page.getByRole("link", { name: "Skip to content" }),
  ).toHaveAttribute("href", "#main");
});
