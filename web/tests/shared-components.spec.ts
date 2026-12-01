import { expect, test } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { checkConfirmation } from "./confirmation-assertions";

test("entry confirmation wraps focus, cancels with Escape and restores the opener", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  const opener = page.getByRole("button", { name: "Delete globally" }).first();
  let deletes = 0;
  page.on("request", (request) => {
    if (request.method() === "DELETE") deletes++;
  });
  await opener.focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Delete entry globally" });
  await expect(dialog).toHaveAccessibleDescription(
    "Delete this encrypted entry for every device? Downloaded copies cannot be erased.",
  );
  const cancel = dialog.getByRole("button", { name: "Cancel" });
  const confirm = dialog.getByRole("button", { name: "Delete globally" });
  await expect(cancel).toBeFocused();
  for (const [key, target] of [
    ["Shift+Tab", confirm],
    ["Shift+Tab", cancel],
    ["Tab", confirm],
    ["Tab", cancel],
  ] as const) {
    await page.keyboard.press(key);
    await expect(target).toBeFocused();
  }
  expect(
    (await new AxeBuilder({ page }).include("dialog").analyze()).violations,
  ).toEqual([]);
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(opener).toBeFocused();
  expect(deletes).toBe(0);
});

test("invalid text is associated with its field and clears on correction", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  await page.locator("nav").getByRole("button", { name: "New text" }).click();
  await page.getByRole("button", { name: "Encrypt and upload" }).click();
  const input = page.getByLabel("Text to save");
  await expect(input).toBeFocused();
  await expect(input).toHaveAttribute("aria-invalid", "true");
  await expect(input).toHaveAccessibleDescription(
    /UTF-8 text, up to 1 MiB.*Enter text or choose a UTF-8 text file/,
  );
  await input.fill("corrected");
  await expect(input).not.toHaveAttribute("aria-invalid");
  await expect(input).toHaveAccessibleDescription("UTF-8 text, up to 1 MiB.");
});

test("route teardown dismisses an open confirmation without authorizing it", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  const opener = page.getByRole("button", { name: "Delete globally" }).first();
  let deletes = 0;
  page.on("request", (request) => {
    if (request.method() === "DELETE") deletes++;
  });
  await opener.click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.evaluate(() => history.pushState(null, "", "/receive"));
  await page.evaluate(() => dispatchEvent(new PopStateEvent("popstate")));
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByRole("main")).toBeFocused();
  await expect(
    page.getByRole("heading", { name: "Receive an encrypted share" }),
  ).toBeVisible();
  expect(deletes).toBe(0);
});

for (const scenario of [
  { name: "next row", ids: ["before", "selected", "after"], focus: "after" },
  { name: "previous row", ids: ["before", "selected"], focus: "before" },
  { name: "empty heading", ids: ["selected"] },
  {
    name: "request failure",
    ids: ["selected"],
    focus: "selected",
    fail: "delete",
  },
  { name: "refresh failure", ids: ["selected"], fail: "refresh" },
]) {
  test(`entry deletion recovers focus for ${scenario.name}`, async ({
    page,
    context,
  }) => {
    await context.request.get("/test/login");
    let deletes = 0;
    let entries = scenario.ids.map((id) => ({
      id,
      size: 10,
      created_at: "2026-11-30T00:00:00Z",
      provenance: "unsigned-account",
    }));
    await page.route("**/api/v1/entries", (route) =>
      deletes && scenario.fail === "refresh"
        ? route.fulfill({ status: 503 })
        : route.fulfill({ json: entries }),
    );
    await page.route("**/api/v1/entries/selected", (route) => {
      expect(route.request().method()).toBe("DELETE");
      deletes++;
      if (scenario.fail === "delete") return route.fulfill({ status: 503 });
      entries = entries.filter((entry) => entry.id !== "selected");
      return route.fulfill({ status: 204 });
    });
    const rowAction = (id: string) =>
      page
        .getByRole("row")
        .filter({ has: page.getByText(id, { exact: true }) })
        .getByRole("button", { name: "Delete globally" });
    await page.goto("/");
    await checkConfirmation(
      page,
      rowAction("selected"),
      page.getByRole("dialog"),
      "Delete globally",
      (request) =>
        request.method() === "DELETE" &&
        request.url().endsWith("/entries/selected"),
    );
    if (scenario.fail) {
      await expect(page.locator("#status")).toContainText(
        scenario.fail === "refresh"
          ? "Entry deleted, but the list could not be refreshed."
          : "503",
      );
    }
    if (scenario.focus) await expect(rowAction(scenario.focus)).toBeFocused();
    else
      await expect(
        page.getByRole("heading", { name: "Entries", exact: true }),
      ).toBeFocused();
    if (scenario.fail !== "delete")
      await expect(rowAction("selected")).toHaveCount(0);
    expect(deletes).toBe(1);
  });
}

test("trust reset requires RESET and explicit confirmation on a disposable account", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login?account=shared-reset");
  const fixture = await (await context.request.get("/test/fixture")).json();
  await page.goto("/");
  await page.locator("nav").getByRole("button", { name: "Devices" }).click();
  await page.getByLabel("Device name").fill("Disposable reset device");
  await page.getByLabel("SSH public key").fill(fixture.keys[0].public);
  await page.getByRole("button", { name: "Add public key" }).click();
  await page.getByText("Reset device trust", { exact: true }).click();
  const reset = page.getByLabel("Type RESET to start a new trust epoch");
  const opener = page.locator(".danger-zone").getByRole("button", {
    name: "Reset trust for future entries",
  });
  const requests: unknown[] = [];
  page.on("request", (request) => {
    if (request.url().endsWith("/devices/reset"))
      requests.push(request.postDataJSON());
  });
  await opener.click();
  await expect(reset).toBeFocused();
  await expect(reset).toHaveAttribute("aria-invalid", "true");
  await reset.fill("RESET");
  const dialog = page.getByRole("dialog", {
    name: "Reset trust for future entries",
  });
  await opener.click();
  await expect(dialog).toHaveAccessibleDescription(/future-only trust epoch/);
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(opener).toBeFocused();
  expect(requests).toEqual([]);
  await checkConfirmation(
    page,
    opener,
    dialog,
    "Reset trust for future entries",
    (request) =>
      request.method() === "POST" && request.url().endsWith("/devices/reset"),
  );
  await expect(
    page.getByRole("heading", { name: "Registered devices" }),
  ).toBeFocused();
  await expect(opener).toHaveCount(0);
  expect(requests).toEqual([{ confirm: true }]);
});

test("a failed pending action stays focused and guards repeated activation", async ({
  page,
}) => {
  await page.goto("/");
  await page
    .locator("nav")
    .getByRole("button", { name: "One-time share" })
    .click();
  await page.getByLabel("Share text").fill("synthetic pending fixture");
  let release!: () => void;
  const delayed = new Promise<void>((resolve) => {
    release = resolve;
  });
  let requests = 0;
  await page.route("**/api/v1/shares", async (route) => {
    requests++;
    await delayed;
    await route.fulfill({ status: 503 });
  });
  const create = page.getByRole("button", { name: "Encrypt and create share" });
  await create.focus();
  await page.keyboard.press("Enter");
  await expect(create).toHaveAttribute("aria-busy", "true");
  await expect(create).not.toHaveAttribute("disabled");
  await expect(create).toBeFocused();
  await expect(page.locator(".share-actions [aria-live]")).toHaveText(
    "Working…",
  );
  await page.keyboard.press("Space");
  await create.evaluate((button: HTMLButtonElement) => button.click());
  release();
  await expect(page.locator("#status")).toContainText("503");
  await expect(create).toBeEnabled();
  await expect(create).toBeFocused();
  await expect(page.locator(".share-actions [aria-live]")).toBeEmpty();
  expect(requests).toBe(1);
});

test("a failed one-time claim stays disabled after the request settles", async ({
  page,
}) => {
  await page.goto("/");
  await page
    .locator("nav")
    .getByRole("button", { name: "One-time share" })
    .click();
  await page.getByLabel("Share text").fill("synthetic claim fixture");
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  const receipt = await page
    .getByLabel("Full receipt", { exact: true })
    .inputValue();
  await page
    .locator("nav")
    .getByRole("button", { name: "Receive a share" })
    .click();
  await page.getByLabel("Full receipt or receipt link").fill(receipt);
  let claims = 0;
  await page.route("**/api/v1/shares/*/claim", (route) => {
    claims++;
    return route.fulfill({ status: 503 });
  });
  const consume = page.getByRole("button", {
    name: "Consume and decrypt once",
  });
  await consume.focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#status")).toContainText("Share unavailable");
  await expect(consume).toHaveAttribute("disabled");
  await expect(consume).toHaveAttribute("aria-busy", "false");
  await expect(page.getByLabel("Full receipt or receipt link")).toBeFocused();
  await consume.evaluate((button: HTMLButtonElement) => button.click());
  expect(claims).toBe(1);
});

test("owned share deletion retains the direct action and can recover from a rejected request", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login?account=shared-owned-delete");
  await page.goto("/");
  await page
    .locator("nav")
    .getByRole("button", { name: "One-time share" })
    .click();
  await page.getByLabel("Share text").fill("synthetic owned share");
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  await expect(
    page.getByRole("heading", { name: "Share ready" }),
  ).toBeVisible();
  await page.locator("nav").getByRole("button", { name: "Inbox" }).click();
  await page.getByRole("tab", { name: "One-time shares" }).click();
  let deletes = 0;
  await page.route("**/api/v1/shares/*", (route) => {
    if (route.request().method() !== "DELETE") return route.continue();
    deletes++;
    return deletes === 1 ? route.fulfill({ status: 503 }) : route.continue();
  });
  const remove = page.getByRole("button", { name: "Delete share" });
  await remove.press("Enter");
  await expect(page.locator("#status")).toContainText("503");
  await expect(remove).toBeFocused();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(deletes).toBe(1);
  await remove.click();
  await expect(page.getByText("No one-time shares.")).toBeVisible();
  expect(deletes).toBe(2);
});
