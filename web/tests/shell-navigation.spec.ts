import { expect, test, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

function gate() {
  let release!: () => void;
  const wait = new Promise<void>((resolve) => (release = resolve));
  return { wait, release };
}

async function screenshot(page: Page, name: string) {
  const directory = process.env.KYRIN_SHELL_SCREENSHOTS;
  if (directory)
    await page.screenshot({ path: directory + "/" + name + ".png" });
}

for (const path of ["/login", "/receive"]) {
  test(`localized Menu and keyboard disclosure on ${path}`, async ({
    page,
  }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    await page.goto(path);
    await expect(page.locator("h1")).toBeVisible();
    const menu = page.locator("#menu");
    const navigation = page.locator("#primary-navigation");
    const language = page.locator("#language");
    await expect(menu).toHaveAccessibleName("Menu");
    await expect(menu).toHaveAttribute("aria-controls", "primary-navigation");
    await expect(menu).toHaveAttribute("aria-expanded", "false");
    await expect(navigation).toBeHidden();
    await menu.press("Enter");
    await expect(menu).toHaveAccessibleName("Menu");
    await expect(menu).toHaveAttribute("aria-expanded", "true");
    await expect(
      navigation.getByRole("button", { name: "Inbox" }),
    ).toBeFocused();
    await language.selectOption("zh-CN");
    await expect(menu).toHaveAccessibleName("导航");
    await expect(menu).toHaveAttribute("aria-expanded", "true");
    await expect(navigation).toBeVisible();
    const openScan = await new AxeBuilder({ page })
      .withRules(["label-content-name-mismatch"])
      .analyze();
    expect(openScan.violations).toEqual([]);
    await screenshot(page, path.slice(1) + "-zh-menu-open");
    await page.keyboard.press("Escape");
    await expect(menu).toBeFocused();
    await expect(menu).toHaveAccessibleName("导航");
    await expect(menu).toHaveAttribute("aria-expanded", "false");
    const closedScan = await new AxeBuilder({ page })
      .withRules(["label-content-name-mismatch"])
      .analyze();
    expect(closedScan.violations).toEqual([]);
    await page.keyboard.press("Space");
    await expect(navigation.getByRole("button").first()).toBeFocused();
    await navigation.locator('[data-view="share"]').press("Enter");
    await expect(menu).toHaveAttribute("aria-expanded", "false");
    await expect(navigation).toBeHidden();
    await expect(page.locator("main")).toBeFocused();
  });
}

for (const height of [640, 500]) {
  test(`desktop rail stays readable and keyboard scrollable at 1024 × ${height}`, async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1024, height });
    await page.goto("/receive");
    await expect(page.locator("h1")).toBeVisible();
    const rail = page.getByRole("navigation", { name: "Main" });
    await page.getByRole("link", { name: "Skip to content" }).focus();
    await page.keyboard.press("Tab");
    await expect(rail).toBeFocused();
    await page.keyboard.press("End");
    const label = rail.getByText("Connected instance");
    const origin = rail.locator("#instance-origin");
    await expect(label).toBeInViewport();
    await expect(origin).toBeInViewport();
    const contrast = await rail.evaluate((navigation) => {
      function luminance(color: string) {
        const rgb = color
          .match(/[\d.]+/g)!
          .slice(0, 3)
          .map((part) => {
            const channel = Number(part) / 255;
            return channel <= 0.04045
              ? channel / 12.92
              : ((channel + 0.055) / 1.055) ** 2.4;
          });
        return rgb[0] * 0.2126 + rgb[1] * 0.7152 + rgb[2] * 0.0722;
      }
      const background = luminance(
        getComputedStyle(navigation).backgroundColor,
      );
      return [
        ...navigation.querySelectorAll(
          ".instance-info span, .instance-info code",
        ),
      ].map((node) => {
        const foreground = luminance(getComputedStyle(node).color);
        return (
          (Math.max(foreground, background) + 0.05) /
          (Math.min(foreground, background) + 0.05)
        );
      });
    });
    expect(contrast).toHaveLength(2);
    for (const ratio of contrast) expect(ratio).toBeGreaterThanOrEqual(4.5);
    await rail.getByRole("button", { name: "About" }).focus();
    await expect(rail.getByRole("button", { name: "About" })).toBeInViewport();
    expect(
      await rail.evaluate(
        (element) =>
          getComputedStyle(element.querySelector(":focus-visible")!)
            .outlineStyle,
      ),
    ).toBe("solid");
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBe(1024);
    const scan = await new AxeBuilder({ page })
      .withRules(["color-contrast", "landmark-unique"])
      .analyze();
    expect(scan.violations).toEqual([]);
    await screenshot(page, "receive-rail-1024x" + height);
    await rail.hover();
    await page.mouse.wheel(0, -800);
    await expect
      .poll(() => rail.evaluate((element) => element.scrollTop))
      .toBe(0);
    await page.mouse.wheel(0, 800);
    await expect(origin).toBeInViewport();
  });
}

test("desktop Receive and Share have distinguishable landmarks", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto("/receive");
  await expect(page.getByRole("navigation", { name: "Main" })).toHaveCount(1);
  await expect(
    page.getByRole("complementary", { name: "Before you collect" }),
  ).toBeVisible();
  const scan = () =>
    new AxeBuilder({ page }).withRules(["landmark-unique"]).analyze();
  expect((await scan()).violations).toEqual([]);
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await expect(
    page.getByRole("complementary", { name: "How delivery works" }),
  ).toBeVisible();
  expect((await scan()).violations).toEqual([]);
});

for (const authenticated of [false, true]) {
  test(`session progress and retry recover ${authenticated ? "the fixture inbox" : "signed-out Account"}`, async ({
    page,
    context,
  }) => {
    if (authenticated)
      expect((await context.request.get("/test/login")).ok()).toBe(true);
    const pending = [gate(), gate()];
    let calls = 0;
    await page.route("**/api/v1/session", async (route) => {
      const attempt = calls++;
      await pending[attempt].wait;
      if (attempt === 0)
        await route.fulfill({ status: 503, body: "unavailable" });
      else await route.continue();
    });
    await page.goto("/");
    const progress = page.locator("#app .loading-state");
    const announcement = page.locator("#load-announcement");
    await expect(progress).toHaveText("Checking session…");
    await expect(progress).toBeVisible();
    await expect(announcement).toHaveAttribute("aria-live", "polite");
    await expect(announcement).toHaveText("Checking session…");
    await screenshot(
      page,
      authenticated ? "session-pending" : "signed-out-session-pending",
    );
    pending[0].release();
    const failure = page.getByRole("alert");
    await expect(progress).toHaveCount(0);
    await expect(announcement).toBeEmpty();
    await expect(failure).toHaveText("Could not check your session.");
    await expect(page.getByRole("heading", { name: "Account" })).toHaveCount(0);
    await screenshot(
      page,
      authenticated ? "session-error" : "signed-out-session-error",
    );
    await page.getByRole("button", { name: "Retry" }).press("Enter");
    await expect(progress).toBeVisible();
    await expect(failure).toHaveCount(0);
    await expect(page.locator("main")).toBeFocused();
    pending[1].release();
    await expect(
      page.getByRole("heading", {
        name: authenticated ? "Encrypted inbox" : "Account",
        exact: true,
      }),
    ).toBeVisible();
    await expect(progress).toHaveCount(0);
    await expect(failure).toHaveCount(0);
    expect(calls).toBe(2);
  });
}

test("a departed startup response cannot replace public navigation", async ({
  page,
  context,
}) => {
  expect((await context.request.get("/test/login")).ok()).toBe(true);
  const pending = gate();
  await page.route("**/api/v1/session", async (route) => {
    await pending.wait;
    await route.continue();
  });
  await page.goto("/");
  await expect(page.locator("#app .loading-state")).toBeVisible();
  await page.getByRole("button", { name: "About", exact: true }).click();
  const response = page.waitForResponse("**/api/v1/session");
  pending.release();
  await (await response).finished();
  await expect(page.locator("#app")).toHaveAttribute("data-view", "about");
  await expect(page.locator("#app .loading-state")).toHaveCount(0);
  await expect(page.locator("#load-announcement")).toBeEmpty();
  await page.getByRole("button", { name: "Account" }).click();
  await expect(
    page.getByRole("heading", { name: "Account connected" }),
  ).toBeVisible();
});

test("early Share navigation waits for session and retains account CSRF", async ({
  page,
  context,
}) => {
  expect(
    (await context.request.get("/test/login?account=shell-early-share")).ok(),
  ).toBe(true);
  const first = gate();
  const second = gate();
  const firstDelivered = gate();
  let calls = 0;
  await page.route("**/api/v1/session", async (route) => {
    if (calls++ === 0) {
      await first.wait;
      await route.fulfill({ status: 503, body: "unavailable" });
      firstDelivered.release();
    } else {
      await second.wait;
      await route.continue();
    }
  });
  await page.goto("/");
  await expect.poll(() => calls).toBe(1);
  await page
    .getByRole("button", { name: "One-time share", exact: true })
    .click();
  await expect.poll(() => calls).toBe(2);
  await expect(page.locator("#load-announcement")).toHaveText(
    "Checking session…",
  );
  await expect(page.getByLabel("Share text")).toHaveCount(0);
  second.release();
  const field = page.getByLabel("Share text");
  await expect(field).toBeVisible();
  first.release();
  await firstDelivered.wait;
  await field.fill("Synthetic account share");
  const posted = page.waitForResponse(
    (item) =>
      item.url().endsWith("/api/v1/shares") &&
      item.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  const upload = await posted;
  expect(Boolean(await upload.request().headerValue("x-csrf-token"))).toBe(
    true,
  );
  expect(upload.status()).toBe(201);
  await expect(
    page.getByRole("heading", { name: "Share ready" }),
  ).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("Devices clears failures on retry and ignores a departed response", async ({
  page,
  context,
}) => {
  expect((await context.request.get("/test/login")).ok()).toBe(true);
  const pending = [gate(), gate(), gate()];
  let calls = 0;
  await page.route("**/api/v1/devices", async (route) => {
    const attempt = calls++;
    await pending[attempt].wait;
    if (attempt === 1) await route.continue();
    else await route.fulfill({ status: 503, body: "unavailable" });
  });
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: "Encrypted inbox" }),
  ).toBeVisible();
  const devices = page.getByRole("button", { name: "Devices", exact: true });
  await devices.click();
  const progress = page.locator("#app .loading-state");
  const announcement = page.locator("#load-announcement");
  const failure = page.getByRole("alert");
  await expect(progress).toBeVisible();
  await expect(announcement).toHaveText("Loading devices…");
  await screenshot(page, "devices-pending");
  pending[0].release();
  await expect(progress).toHaveCount(0);
  await expect(failure).toContainText("Could not load devices.");
  await expect(announcement).toBeEmpty();
  await expect(page.locator("#status")).toBeEmpty();
  await expect(page.locator("#app")).toHaveAttribute("aria-busy", "false");
  await screenshot(page, "devices-error");
  await page.locator("#language").selectOption("zh-CN");
  await expect(failure).toContainText("无法加载设备。");
  await expect(page.getByRole("button", { name: "重试" })).toBeVisible();
  await page.locator("#language").selectOption("en");
  await page.getByRole("button", { name: "Retry" }).press("Space");
  await expect(failure).toHaveCount(0);
  await expect(progress).toBeVisible();
  await expect(page.locator("main")).toBeFocused();
  pending[1].release();
  await expect(
    page.getByRole("heading", { name: "Registered devices" }),
  ).toBeFocused();
  await expect(progress).toHaveCount(0);
  await expect(announcement).toBeEmpty();
  await screenshot(page, "devices-recovered");
  await devices.click();
  await expect(progress).toBeVisible();
  await page.getByRole("button", { name: "About" }).click();
  const response = page.waitForResponse("**/api/v1/devices");
  pending[2].release();
  await (await response).finished();
  await expect(page.locator("#app")).toHaveAttribute("data-view", "about");
  await expect(failure).toHaveCount(0);
  await expect(page.locator("#status")).toBeEmpty();
  expect(calls).toBe(3);
});
