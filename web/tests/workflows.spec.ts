import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

test("devices expose public-key management and keep reset consequences behind an explicit disclosure", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  await page.getByRole("button", { name: "Devices", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Registered devices", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByLabel("SSH public key", { exact: true }),
  ).toBeVisible();
  await expect(page.getByLabel("Pairing commands")).toHaveCount(0);
  await expect(
    page.getByLabel("Type RESET to start a new trust epoch"),
  ).toBeHidden();
  await page.getByText("Reset device trust", { exact: true }).click();
  await expect(
    page.getByLabel("Type RESET to start a new trust epoch"),
  ).toBeVisible();
});

test("an account with no devices can add its first public key without a terminal", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login?account=first-device-form");
  await page.goto("/");
  await page.getByRole("button", { name: "Devices", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "No public keys yet", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Add public key", exact: true }),
  ).toBeVisible();
  await expect(page.getByLabel("Device confirmation code")).toHaveCount(0);
});

test("normal account access does not require terminal login approval", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  const approvals: string[] = [];
  page.on("request", (r) => {
    if (r.url().endsWith("/login/approve")) approvals.push(r.url());
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Account", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Account connected", exact: true }),
  ).toBeVisible();
  await expect(page.getByLabel("Terminal approval code")).toHaveCount(0);
  expect(approvals).toEqual([]);
});

test("receive prioritizes authenticated text and explicitly starts a new receipt", async ({
  page,
  context,
}) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await page.getByLabel("Share text").fill("public receive workflow\n世界\n");
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  const receipt = await page
    .getByLabel("Full receipt", { exact: true })
    .inputValue();
  await page
    .getByRole("button", { name: "Receive a share", exact: true })
    .click();
  await expect(
    page.getByLabel(
      "I confirm contacting the foreign receipt instance without account credentials",
    ),
  ).toBeHidden();
  await page.getByLabel("Full receipt or receipt link").fill(receipt);
  await page.getByRole("button", { name: "Consume and decrypt once" }).click();
  await expect(
    page.getByRole("heading", { name: "Collected and decrypted" }),
  ).toBeVisible();
  await expect(page.getByLabel("Decrypted text")).toHaveValue(
    "public receive workflow\n世界\n",
  );
  await page.getByRole("button", { name: "Copy decrypted text" }).click();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(
    "public receive workflow\n世界\n",
  );
  await page.getByRole("button", { name: "Receive another share" }).click();
  await expect(page.getByLabel("Full receipt or receipt link")).toHaveValue("");
  await expect(page.getByLabel("Decrypted text")).toHaveCount(0);
});

test("remaining workflows are structured, accessible and reflow on desktop and phone", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 1000 });
    for (const name of [
      "Devices",
      "New text",
      "About",
      "Account",
      "Local decryption",
      "Receive a share",
    ]) {
      const nav = page
        .locator("nav")
        .getByRole("button", { name, exact: true });
      if (!(await nav.isVisible()))
        await page.getByRole("button", { name: "Menu" }).click();
      await nav.click();
      await expect(page.locator("#app")).toHaveAttribute("aria-busy", "false");
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBe(true);
      const result = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
        .analyze();
      expect(result.violations).toEqual([]);
    }
  }
});

test("receipt parsing locks input and uses the same captured receipt for claiming and decryption", async ({
  page,
}) => {
  await page.goto("/");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await page
    .getByLabel("Share text")
    .fill("receipt A is the only decryption target");
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  const value = await page
    .getByLabel("Full receipt", { exact: true })
    .inputValue();
  await page
    .getByRole("button", { name: "Receive a share", exact: true })
    .click();
  await page.evaluate(() => {
    const post = Worker.prototype.postMessage;
    Worker.prototype.postMessage = function (...args: any[]) {
      if (args[0]?.input?.op === "receipt") {
        (window as any).resumeReceipt = () => (post as any).apply(this, args);
        return;
      }
      return (post as any).apply(this, args);
    };
  });
  const receipt = page.getByLabel("Full receipt or receipt link");
  await receipt.fill(value);
  await page.getByRole("button", { name: "Consume and decrypt once" }).click();
  await expect
    .poll(() => page.evaluate(() => Boolean((window as any).resumeReceipt)))
    .toBe(true);
  await expect(receipt).toBeDisabled();
  await page.evaluate(() => {
    document.querySelector<HTMLTextAreaElement>(".receipt-input")!.value =
      "a different draft must not become the decryption secret";
    (window as any).resumeReceipt();
  });
  await expect(page.getByLabel("Decrypted text")).toHaveValue(
    "receipt A is the only decryption target",
  );
});

test("editing a receipt invalidates the previous foreign-instance confirmation", async ({
  baseURL,
  page,
}) => {
  await page.goto("/");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await page
    .getByLabel("Share text")
    .fill("public foreign confirmation fixture");
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  const value = await page
    .getByLabel("Full receipt", { exact: true })
    .inputValue();
  await page
    .getByRole("button", { name: "Receive a share", exact: true })
    .click();
  const receipt = page.getByLabel("Full receipt or receipt link");
  await receipt.fill(value.replace(baseURL!, "https://first.example"));
  await page.getByRole("button", { name: "Consume and decrypt once" }).click();
  const confirmation = page.getByLabel(
    "I confirm contacting the foreign receipt instance without account credentials",
  );
  await confirmation.check();
  await receipt.fill(value.replace(baseURL!, "https://second.example"));
  await expect(confirmation).not.toBeChecked();
  await page.getByRole("button", { name: "Consume and decrypt once" }).click();
  await expect(page.getByRole("status")).toContainText(
    "https://second.example",
  );
});
