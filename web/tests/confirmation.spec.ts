import { test, expect } from "@playwright/test";

async function compose(page: any, text: string) {
  await page
    .locator("nav")
    .getByRole("button", { name: "New text", exact: true })
    .click();
  await page.getByLabel("UTF-8 text file", { exact: true }).setInputFiles({
    name: "private-label.txt",
    mimeType: "text/plain",
    buffer: Buffer.from(text),
  });
  await page
    .getByRole("button", { name: "Encrypt and upload", exact: true })
    .click();
}

test("account-managed recipients work without terminal confirmation and publication stays ciphertext-only", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  const sent: { url: string; body: string }[] = [];
  page.on("request", (r) =>
    sent.push({ url: r.url(), body: r.postData() || "" }),
  );
  await page.goto("/");
  await compose(page, "account roster private text");
  await expect(page.getByRole("status")).toHaveText("Text saved.");
  expect(sent.filter((r) => r.url.endsWith("/entries") && r.body)).toHaveLength(
    1,
  );
  expect(
    sent.some(
      (r) =>
        r.body.includes("account roster private text") ||
        r.body.includes("private-label.txt"),
    ),
  ).toBe(false);
  await page.getByRole("button", { name: "Devices", exact: true }).click();
  await expect(page.getByLabel("Device confirmation code")).toHaveCount(0);
  await expect(
    page.getByRole("heading", { name: "Confirm your account root" }),
  ).toHaveCount(0);
  expect(
    await page.evaluate(() => [localStorage.length, sessionStorage.length]),
  ).toEqual([0, 0]);
});

test("wrong-scope or conflicting receiving keys cannot publish after an observed roster", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.goto("/");
  await compose(page, "initial observation");
  await expect(page.getByRole("status")).toHaveText("Text saved.");
  let mutation = "account";
  await page.route("**/api/v1/devices", async (route) => {
    const response = await route.fetch();
    const roster = await response.json();
    if (mutation === "account") roster.account = "different-account";
    else if (mutation === "fingerprint")
      roster.devices[0].fingerprint = "SHA256:substituted";
    else roster.revision = 0;
    await route.fulfill({ json: roster });
  });
  const uploads: string[] = [];
  page.on("request", (r) => {
    if (r.url().endsWith("/entries") && r.method() === "POST")
      uploads.push(r.url());
  });
  for (mutation of ["account", "fingerprint", "rollback"]) {
    await compose(page, "must not publish under " + mutation);
    await expect(page.getByRole("status")).toHaveAttribute(
      "data-tone",
      "error",
    );
  }
  expect(uploads).toEqual([]);
});

for (const view of ["Devices", "Local decryption"]) {
  test(`${view} preserves an observed revocation before later publication`, async ({
    page,
    context,
  }) => {
    await context.request.get(
      `/test/login?account=observe-${view.replaceAll(" ", "-")}`,
    );
    const fixture = await (await context.request.get("/test/fixture")).json();
    const session = await (await context.request.get("/api/v1/session")).json();
    for (const [index, key] of fixture.keys.entries()) {
      const added = await context.request.post("/api/v1/devices", {
        headers: { "X-CSRF-Token": session.csrf_token },
        data: { public_key: key.public, name: `observed-${index}` },
      });
      expect(added.status()).toBe(201);
    }
    const stale = await (await context.request.get("/api/v1/devices")).json();
    const revoked = fixture.keys[1].fingerprint;
    const response = await context.request.delete(
      `/api/v1/devices/${encodeURIComponent(revoked)}`,
      {
        headers: { "X-CSRF-Token": session.csrf_token },
      },
    );
    expect(response.status()).toBe(204);
    await page.goto("/");
    await page.getByRole("button", { name: view, exact: true }).click();
    if (view === "Devices") {
      await expect(
        page
          .locator("section.card")
          .filter({
            has: page.getByText(revoked, { exact: true }),
          })
          .getByText("Revoked", { exact: true }),
      ).toBeVisible();
    } else {
      await expect(
        page.getByLabel("Recipient device", { exact: true }).locator("option"),
      ).toHaveCount(1);
    }
    await page.route("**/api/v1/devices", (route) =>
      route.fulfill({ json: stale }),
    );
    const uploads: string[] = [];
    page.on("request", (request) => {
      if (
        request.url().endsWith("/api/v1/entries") &&
        request.method() === "POST"
      )
        uploads.push(request.url());
    });
    await compose(
      page,
      "must reject a roster older than the one already displayed",
    );
    await expect(page.getByRole("status")).toHaveAttribute(
      "data-tone",
      "error",
    );
    expect(uploads).toEqual([]);
  });
}
