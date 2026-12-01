import { expect, test, type Page } from "@playwright/test";

async function publish(page: Page, text: string) {
  const output = page.getByLabel("Full receipt", { exact: true });
  const previous = (await output.count()) ? await output.elementHandle() : null;
  await page.getByLabel("Share text").fill(text);
  const posted = page.waitForResponse(
    (response) =>
      response.url().endsWith("/api/v1/shares") &&
      response.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  const response = await posted;
  expect(response.status()).toBe(201);
  if (previous) await previous.waitForElementState("hidden");
  const qr = page.getByRole("img", {
    name: "QR code containing the full secret receipt link",
  });
  await expect(qr).toBeVisible();
  return {
    id: response.request().postDataJSON().id as string,
    receipt: await page
      .getByLabel("Full receipt", { exact: true })
      .inputValue(),
    url: await page.getByLabel("Receipt link", { exact: true }).inputValue(),
    qr: await qr.getAttribute("src"),
  };
}

async function openCancellation(page: Page) {
  await page
    .getByText("Keep a cancellation credential", { exact: true })
    .click();
  return page.getByRole("button", { name: "Cancel this share" });
}

for (const session of ["503", "unresolved"]) {
  test(`direct receipt works with a ${session} session endpoint`, async ({
    page,
    context,
  }) => {
    const text = "Synthetic receipt for " + session;
    await page.goto("/");
    await page
      .getByRole("button", { name: "One-time share", exact: true })
      .click();
    const { url, receipt } = await publish(page, text);
    expect((await context.request.get("/test/login")).ok()).toBe(true);
    let sessions = 0;
    const held = Promise.withResolvers<void>();
    let claims = 0;
    await page.route("**/api/v1/session", async (route) => {
      sessions++;
      if (session === "unresolved") await held.promise;
      await route.fulfill({ status: 503 });
    });
    await page.route("**/api/v1/shares/*/claim", async (route) => {
      claims++;
      const request = route.request();
      expect(request.method()).toBe("POST");
      expect(await request.headerValue("cookie")).toBeNull();
      expect(await request.headerValue("x-csrf-token")).toBeNull();
      expect(
        (await request.headerValue("authorization"))?.startsWith("Bearer "),
      ).toBe(true);
      await route.continue();
    });
    try {
      await page.goto(url);
      await expect(page.getByLabel("Full receipt or receipt link")).toHaveValue(
        receipt,
      );
      expect(new URL(page.url()).hash).toBe("");
      expect(claims).toBe(0);
      expect(sessions).toBe(0);
      const failed =
        session === "503"
          ? page.waitForResponse((response) =>
              response.url().endsWith("/api/v1/session"),
            )
          : undefined;
      // Probe the account service independently without coupling the receipt UI to it.
      await page.evaluate(() => {
        void fetch("/api/v1/session").catch(() => {});
      });
      await expect.poll(() => sessions).toBe(1);
      if (failed) expect((await failed).status()).toBe(503);
      await page
        .getByRole("button", { name: "Consume and decrypt once" })
        .press("Enter");
      await expect(page.getByLabel("Decrypted text")).toHaveValue(text);
      expect(claims).toBe(1);
    } finally {
      held.resolve();
    }
  });
}

test("a pending cancellation only completes against its original share result", async ({
  page,
}) => {
  await page.goto("/");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  const shareA = await publish(page, "Synthetic share A");
  const release = Promise.withResolvers<void>();
  const canceled: string[] = [];
  await page.route("**/api/v1/shares/*", async (route) => {
    if (route.request().method() !== "DELETE") return route.continue();
    canceled.push(new URL(route.request().url()).pathname.split("/").at(-1)!);
    await release.promise;
    await route.continue();
  });
  const cancelA = await openCancellation(page);
  const opener = await cancelA.elementHandle();
  await cancelA.press("Enter");
  await expect.poll(() => canceled).toEqual([shareA.id]);
  await expect(cancelA).toHaveAttribute("aria-busy", "true");
  try {
    await page.getByRole("button", { name: "Create another share" }).click();
    const shareB = await publish(page, "Synthetic share B");
    expect(shareB.id).not.toBe(shareA.id);
    const result = page.locator(".share-result");
    await expect(result).toBeFocused();
    const canceledA = page.waitForResponse(
      (response) => response.request().method() === "DELETE",
    );
    release.resolve();
    expect((await canceledA).status()).toBe(204);
    await expect.poll(() => opener!.getAttribute("aria-busy")).toBe("false");
    await expect(result).toBeFocused();
    await expect(page.getByLabel("Full receipt", { exact: true })).toHaveValue(
      shareB.receipt,
    );
    await expect(page.getByLabel("Receipt link", { exact: true })).toHaveValue(
      shareB.url,
    );
    await expect(result.locator("img")).toHaveAttribute("src", shareB.qr!);
    await expect(page.getByLabel("Share text")).toBeHidden();
    await expect(page.locator("#status")).toContainText(
      "Share encrypted and saved",
    );
    expect(canceled).toEqual([shareA.id]);

    await page.goto(shareB.url);
    await page
      .getByRole("button", { name: "Consume and decrypt once" })
      .click();
    await expect(page.getByLabel("Decrypted text")).toHaveValue(
      "Synthetic share B",
    );
  } finally {
    release.resolve();
  }
});

test("cancellation failure preserves the current result for an explicit retry", async ({
  page,
}) => {
  await page.goto("/");
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  const share = await publish(page, "Synthetic retry share");
  let attempts = 0;
  await page.route("**/api/v1/shares/" + share.id, (route) =>
    ++attempts === 1 ? route.fulfill({ status: 503 }) : route.continue(),
  );
  const cancel = await openCancellation(page);
  await cancel.press("Enter");
  await expect(page.locator("#status")).toContainText("Share unavailable");
  await expect(cancel).toBeFocused();
  await expect(cancel).toBeEnabled();
  await expect(page.getByLabel("Full receipt", { exact: true })).toHaveValue(
    share.receipt,
  );
  await expect(page.locator(".share-result img")).toHaveAttribute(
    "src",
    share.qr!,
  );
  expect(attempts).toBe(1);
  await cancel.press("Space");
  await expect(page.locator("#status")).toContainText("Share cancelled");
  await expect(page.getByLabel("Share text")).toBeFocused();
  await expect(page.getByLabel("Full receipt", { exact: true })).toHaveCount(0);
  expect(attempts).toBe(2);
});
