import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

test("an unconfigured instance offers no fake QQ login button", async ({
  page,
}) => {
  await page.goto("/login");
  await expect(
    page.getByRole("heading", {
      name: "Sign in to this instance",
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Continue with QQ", exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("link", { name: "Continue with QQ", exact: true }),
  ).toHaveCount(0);
});

test("generic QQ link completes authorization, welcome and logout", async ({
  baseURL,
  page,
  context,
}) => {
  await context.addCookies([
    {
      name: "__Host-fixture_qq",
      value: "1",
      url: baseURL!,
      secure: true,
      httpOnly: true,
      sameSite: "Lax",
    },
  ]);
  await page.route("https://q.qlogo.cn/**", (route) =>
    route.fulfill({
      status: 200,
      contentType: "image/png",
      body: Buffer.from(
        "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aCuoAAAAASUVORK5CYII=",
        "base64",
      ),
    }),
  );
  await page.goto("/login");
  const entry = page.getByRole("link", { name: "Continue with QQ", exact: true });
  await expect(entry).toBeVisible();
  await expect(entry).toHaveAttribute("href", "/api/v1/auth/qq/start");
  await expect(entry.locator("img")).toHaveCount(0);
  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 844 });
    const bounds = await entry.boundingBox();
    expect(bounds!.y + bounds!.height).toBeLessThan(844);
    expect(bounds!.width).toBeGreaterThan(0);
    expect(bounds!.height).toBeGreaterThan(0);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
    expect(
      (await new AxeBuilder({ page }).include(".account-panel").analyze())
        .violations,
    ).toEqual([]);
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
  await entry.focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/test\/qq-authorize\?/);
  const authorization = new URL(page.url());
  expect(authorization.searchParams.get("client_id")).toBe("1000000000");
  expect(authorization.searchParams.get("state")).toBeTruthy();
  expect(authorization.searchParams.get("redirect_uri")).toBe(
    baseURL + "/api/v1/auth/qq/callback",
  );
  await page
    .getByRole("button", { name: "Authorize public QQ fixture", exact: true })
    .click();
  await expect(page).toHaveURL(/\/welcome$/);
  await expect(
    page.getByRole("heading", { name: "Welcome to KyrinBox", exact: true }),
  ).toBeVisible();
  await expect(page.getByText("<QQ 测试用户>", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("img", { name: "QQ profile photo", exact: true }),
  ).toHaveAttribute("src", "https://q.qlogo.cn/qqapp/1000000000/FIXTURE/40");
  await page
    .getByRole("combobox", { name: "界面语言 / Language", exact: true })
    .selectOption("zh-CN");
  await expect(
    page.getByRole("heading", { name: "欢迎使用 KyrinBox", exact: true }),
  ).toBeVisible();
  await expect(page.getByText("<QQ 测试用户>", { exact: true })).toBeVisible();
  await page
    .getByRole("combobox", { name: "界面语言 / Language", exact: true })
    .selectOption("en");
  await page.getByRole("button", { name: "Account", exact: true }).click();
  await expect(page.getByText("<QQ 测试用户>", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(
    page.getByRole("link", { name: "Continue with QQ", exact: true }),
  ).toBeVisible();
  await expect(page.getByText("<QQ 测试用户>", { exact: true })).toHaveCount(0);
  await page
    .getByRole("combobox", { name: "界面语言 / Language", exact: true })
    .selectOption("zh-CN");
  await expect(page.getByRole("link", { name: "使用 QQ 登录", exact: true }))
    .toHaveAttribute("href", "/api/v1/auth/qq/start");
  const session = await (await context.request.get("/api/v1/session")).json();
  expect(session.account).toBe("");
  expect(session.profile).toBeUndefined();
});

test("login URL preserves other configured provider links", async ({
  page,
}) => {
  await page.route("**/api/v1/session", async (route) => {
    const response = await route.fetch();
    await route.fulfill({
      json: { ...(await response.json()), providers: ["google", "github"] },
    });
  });
  await page.goto("/login");
  await expect(
    page.getByRole("link", { name: "Continue with Google", exact: true }),
  ).toHaveAttribute("href", "/api/v1/auth/google/start");
  await expect(
    page.getByRole("link", { name: "Continue with GitHub", exact: true }),
  ).toHaveAttribute("href", "/api/v1/auth/github/start");
  await expect(
    page.getByRole("button", { name: "Continue with QQ", exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("link", { name: "Continue with QQ", exact: true }),
  ).toHaveCount(0);
});

for (const mark of ["available", "missing", "disabled"] as const) {
  test(`site QQ image ${mark} keeps one accessible entry and the expected provider order`, async ({ page }) => {
    const providers = mark === "disabled" ? ["github", "google"] : ["github", "google", "qq"];
    await page.route("**/api/v1/session", async (route) => {
      const response = await route.fetch();
      await route.fulfill({ json: { ...(await response.json()), providers, qq_mark_available: true } });
    });
    const png = await page.evaluate(() => {
      const canvas = document.createElement("canvas");
      canvas.width = 230;
      canvas.height = 48;
      canvas.getContext("2d")!.fillRect(10, 10, 30, 20);
      return canvas.toDataURL().split(",")[1];
    });
    let requestCount = 0;
    await page.route("**/site-assets/qq-login.png", (route) => {
      requestCount++;
      return mark === "available"
        ? route.fulfill({ contentType: "image/png", body: Buffer.from(png, "base64") })
        : route.fulfill({ status: 404 });
    });
    await page.setViewportSize({ width: 375, height: 844 });
    await page.goto("/login");
    const links = page.locator(".provider-actions a");
    const ordered = mark === "available" ? ["qq", "github", "google"] : providers;
    await expect.poll(() => links.evaluateAll((nodes) =>
      nodes.map((node) => node.getAttribute("href")!.split("/").at(-2)),
    )).toEqual(ordered);
    const qq = page.locator('a[href="/api/v1/auth/qq/start"]');
    if (mark === "disabled") {
      await expect(qq).toHaveCount(0);
      expect(requestCount).toBe(0);
      return;
    }
    await expect.poll(() => requestCount).toBe(1);
    if (mark === "available") {
      await expect(qq).toHaveAccessibleName("QQ登录");
      await expect(qq.locator("img")).toHaveAttribute("src", "/site-assets/qq-login.png");
      const bounds = (await qq.boundingBox())!;
      expect([bounds.width, bounds.height]).toEqual([230, 48]);
    } else {
      await expect(qq).toHaveAccessibleName("Continue with QQ");
      await expect(qq.locator("img")).toHaveCount(0);
    }
    await page.getByRole("combobox", { name: "界面语言 / Language", exact: true }).selectOption("zh-CN");
    await expect(qq).toHaveAccessibleName(mark === "available" ? "QQ登录" : "使用 QQ 登录");
    if (mark === "available") await expect(qq.locator("img")).toBeVisible();
    expect((await new AxeBuilder({ page }).include(".account-panel").analyze()).violations).toEqual([]);
    await page.route("**/api/v1/auth/qq/start", (route) =>
      route.fulfill({ body: "synthetic authorization endpoint" }),
    );
    await qq.focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/api\/v1\/auth\/qq\/start$/);
  });
}
