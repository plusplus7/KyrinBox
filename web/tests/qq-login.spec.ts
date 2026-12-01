import { test, expect, type Page } from "@playwright/test";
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

const qqImagePath = "/site-assets/qq-login.png";
const providerIDs = ["github", "google", "qq"] as const;
const originalOrder = providerIDs.map(providerPath);
const imageOrder = ["qq", "github", "google"].map(providerPath);

function providerPath(provider: string) {
  return "/api/v1/auth/" + provider + "/start";
}

function providerLink(page: Page, provider: string) {
  return page.locator(`.provider-actions a[href="${providerPath(provider)}"]`);
}

function expectProviderOrder(page: Page, order: readonly string[]) {
  return expect.poll(() =>
    page.locator(".provider-actions a").evaluateAll((links) =>
      links.map((link) => link.getAttribute("href")),
    ),
  ).toEqual(order);
}

async function syntheticMark(page: Page, width = 230) {
  const png = await page.evaluate((width) => {
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = 48;
    canvas.getContext("2d")!.fillRect(10, 10, 30, 20);
    return canvas.toDataURL().split(",")[1];
  }, width);
  return Buffer.from(png, "base64");
}

function mockProviders(
  page: Page,
  providers: readonly string[] = providerIDs,
  markAvailable = true,
) {
  return page.route("**/api/v1/session", async (route) => {
    const response = await route.fetch();
    await route.fulfill({
      json: { ...(await response.json()), providers, qq_mark_available: markAvailable },
    });
  });
}

for (const mark of ["available", "missing", "error", "wrong-size", "absent", "disabled"] as const) {
  test(`site QQ image ${mark} keeps one accessible entry and the expected provider order`, async ({ page }) => {
    const providers = mark === "disabled" ? ["github", "google"] : providerIDs;
    await mockProviders(page, providers, mark !== "absent");
    const png = await syntheticMark(page, mark === "wrong-size" ? 229 : 230);
    let requestCount = 0;
    await page.route("**" + qqImagePath, (route) => {
      requestCount++;
      if (mark === "missing") return route.fulfill({ status: 404 });
      if (mark === "error") return route.abort();
      return route.fulfill({ contentType: "image/png", body: png });
    });
    await page.setViewportSize({ width: 375, height: 844 });
    await page.goto("/login");
    await expectProviderOrder(page, mark === "available" ? imageOrder : providers.map(providerPath));
    const qq = providerLink(page, "qq");
    if (mark === "disabled") {
      await expect(qq).toHaveCount(0);
      expect(requestCount).toBe(0);
      return;
    }
    if (mark === "absent") {
      expect(requestCount).toBe(0);
    } else {
      await expect.poll(() => requestCount).toBe(1);
    }
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    await expect(qq).toHaveAccessibleName("Continue with QQ");
    await expect(qq).toHaveAttribute("href", providerPath("qq"));
    if (mark === "available") {
      await expect(qq.locator("img")).toHaveAttribute("src", qqImagePath);
      await expect(qq.locator("img")).toHaveAttribute("alt", "");
      const bounds = (await qq.boundingBox())!;
      expect([bounds.width, bounds.height]).toEqual([230, 48]);
      expect(bounds.y + bounds.height).toBeLessThan(844);
    } else {
      await expect(qq.locator("img")).toHaveCount(0);
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(375);

    const language = page.getByRole("combobox", { name: "界面语言 / Language", exact: true });
    for (const [locale, name] of [["zh-CN", "使用 QQ 登录"], ["en", "Continue with QQ"]]) {
      await language.selectOption(locale);
      await expect(page.locator("html")).toHaveAttribute("lang", locale);
      await expect(qq).toHaveAccessibleName(name);
      await expect(qq).toHaveAttribute("href", providerPath("qq"));
      if (mark === "available") await expect(qq.locator("img")).toBeVisible();
    }
    await expectProviderOrder(page, mark === "available" ? imageOrder : originalOrder);
    expect((await new AxeBuilder({ page }).include(".account-panel").analyze()).violations).toEqual([]);
    await page.route("**" + providerPath("qq"), (route) =>
      route.fulfill({ body: "synthetic authorization endpoint" }),
    );
    await qq.focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/api\/v1\/auth\/qq\/start$/);
  });
}

for (const focusedProvider of providerIDs) {
  for (const key of ["Tab", "Shift+Tab"] as const) {
    test(`late QQ image preserves ${key} traversal from ${focusedProvider}`, async ({ page, browserName }) => {
      // macOS WebKit uses Option+Tab for navigation through links with its default preferences.
      const pressTab = (shortcut: string) =>
        page.keyboard.press(browserName === "webkit" && process.platform === "darwin"
          ? "Alt+" + shortcut
          : shortcut);
      await mockProviders(page);
      const png = await syntheticMark(page);
      const imageReady = Promise.withResolvers<void>();
      await page.route("**" + qqImagePath, async (route) => {
        await imageReady.promise;
        await route.fulfill({ contentType: "image/png", body: png });
      });
      try {
        await page.goto("/login", { waitUntil: "domcontentloaded" });
        await expectProviderOrder(page, originalOrder);
        const qq = providerLink(page, "qq");
        await expect(qq).toHaveAccessibleName("Continue with QQ");
        const focusedLink = providerLink(page, focusedProvider);
        await focusedLink.focus();
        imageReady.resolve();
        await expect(qq.locator("img")).toBeVisible();
        await expectProviderOrder(page, originalOrder);
        await expect(focusedLink).toBeFocused();
        await expect(qq).toHaveAccessibleName("Continue with QQ");

        const index = providerIDs.indexOf(focusedProvider);
        const remaining = key === "Tab"
          ? providerIDs.slice(index + 1)
          : providerIDs.slice(0, index).reverse();
        for (const provider of remaining) {
          await pressTab(key);
          await expect(providerLink(page, provider)).toBeFocused();
          await expectProviderOrder(page, originalOrder);
        }
        await pressTab(key);
        await expectProviderOrder(page, imageOrder);

        // Walk back across the group in its new order.
        const reentryKey = key === "Tab" ? "Shift+Tab" : "Tab";
        const reentryOrder = key === "Tab" ? ["google", "github", "qq"] : ["qq", "github", "google"];
        for (const provider of reentryOrder) {
          await pressTab(reentryKey);
          await expect(providerLink(page, provider)).toBeFocused();
        }
      } finally {
        imageReady.resolve();
      }
    });
  }
}
