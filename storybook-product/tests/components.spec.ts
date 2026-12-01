import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const locales = [
  {
    lang: "en",
    create: "Create",
    working: "Working…",
    saved: "Text saved.",
    failed: "The example request failed.",
    device: "Device name",
    remember: "Remember this device",
    help: "Use a name you recognize.",
    invalid: "Enter a device name.",
    delete: "Delete globally",
    title: "Delete entry globally",
    description:
      "Delete this encrypted entry for every device? Downloaded copies cannot be erased.",
    cancel: "Cancel",
    deleted: "Entry deleted globally.",
    loading: "Loading devices…",
    empty: "No public keys yet",
    retry: "Retry",
    loaded: "Devices loaded.",
  },
  {
    lang: "zh-CN",
    create: "新建",
    working: "正在处理…",
    saved: "文本已保存。",
    failed: "示例请求失败。",
    device: "设备名称",
    remember: "记住此设备",
    help: "请使用你能识别的名称。",
    invalid: "请输入设备名称。",
    delete: "从所有设备删除",
    title: "全局删除条目",
    description: "确定为所有设备删除此加密条目？已下载的副本无法清除。",
    cancel: "取消",
    deleted: "条目已从所有设备删除。",
    loading: "正在加载设备…",
    empty: "还没有公钥",
    retry: "重试",
    loaded: "设备已加载。",
  },
] as const;

test.beforeEach(async ({ context, baseURL }) => {
  await context.route("**/*", (route) =>
    new URL(route.request().url()).origin === baseURL
      ? route.continue()
      : route.abort(),
  );
});

async function openStory(page: Page, id: string, lang: string) {
  await page.goto(
    `/iframe.html?id=${id}&viewMode=story&globals=locale:${lang}`,
  );
  await expect(page.locator("main")).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", lang);
}

async function checkAxe(page: Page, scope = "main") {
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
  const { violations } = await new AxeBuilder({ page })
    .include(scope)
    .analyze();
  expect(violations).toEqual([]);
}

test("the static preview loads production fonts and control styles", async ({
  page,
}) => {
  const fonts = ["ibm-plex-sans", "ibm-plex-mono"];
  const loaded = fonts.map((file) =>
    page.waitForResponse(
      (response) =>
        new URL(response.url()).pathname.startsWith("/assets/" + file) &&
        response.url().endsWith(".woff2"),
    ),
  );
  await openStory(page, "components-button--variants", "en");
  const create = page.getByRole("button", { name: "Create" });
  await expect(create).toHaveCSS("background-color", "rgb(8, 105, 112)");
  await create.hover();
  await expect(create).toHaveCSS("background-color", "rgb(7, 85, 91)");
  await page.mouse.down();
  await expect(create).toHaveCSS("filter", "brightness(0.94)");
  await page.mouse.up();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("button", { name: "Manage devices" })).toHaveCSS(
    "outline-style",
    "solid",
  );
  const fontFaces = await page.evaluate(async () => {
    const faces = await Promise.all([
      document.fonts.load('16px "Plex Sans"'),
      document.fonts.load('16px "Plex Mono"'),
    ]);
    return faces.flat().map((font) => font.status);
  });
  expect(fontFaces).toEqual(["loaded", "loaded"]);
  for (const response of await Promise.all(loaded)) {
    expect(response.ok()).toBe(true);
    expect(response.headers()["content-type"]).toContain("woff2");
  }
  const link = page.getByRole("link", { name: "Back to inbox" });
  await expect(link).toHaveAttribute("href", "#inbox");
  await link.focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/#inbox$/);
});

test("the catalog manager opens a story and switches its preview language", async ({
  page,
}) => {
  await page.goto("/?path=/story/components-input--controls");
  const preview = page.frameLocator("#storybook-preview-iframe");
  await expect(
    preview.getByRole("textbox", { name: "Device name" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Console language" }).click();
  await page.getByText("简体中文", { exact: true }).click();
  await expect(
    preview.getByRole("textbox", { name: "设备名称" }),
  ).toBeVisible();
});

for (const locale of locales) {
  test.describe(locale.lang, () => {
    test("Button guards pending attempts and recovers from completion and failure", async ({
      page,
    }) => {
      await openStory(page, "components-button--async-action", locale.lang);
      const action = page.getByRole("button", { name: locale.create });
      const complete = page.getByTestId("complete");
      const reject = page.getByTestId("reject");
      const attempts = page.getByTestId("attempts");
      const feedback = page.getByRole("status");
      const progress = page.getByText(locale.working, { exact: true });
      await checkAxe(page);
      await page.keyboard.press("Tab");
      await expect(action).toBeFocused();
      await page.keyboard.press("Enter");
      await expect(action).toHaveAttribute("aria-busy", "true");
      await expect(action).toHaveAttribute("aria-disabled", "true");
      await expect(action).toBeFocused();
      await expect(progress).toHaveCount(1);
      await expect(progress).toHaveAttribute("aria-live", "polite");
      await page.keyboard.press("Space");
      await page.mouse.click(...(await centerOf(action)));
      await expect(attempts).toHaveText("1");
      await checkAxe(page);
      await complete.click();
      await expect(feedback).toHaveText(locale.saved);
      await expect(action).toBeEnabled();
      await expect(progress).toHaveCount(0);

      await action.focus();
      await page.keyboard.press("Space");
      await expect(attempts).toHaveText("2");
      await reject.click();
      await expect(feedback).toHaveText(locale.failed);
      await expect(action).toBeEnabled();
      await checkAxe(page);

      await action.click();
      await expect(attempts).toHaveText("3");
      await page.getByTestId("complete-and-disable").click();
      await expect(action).toHaveAttribute("aria-busy", "false");
      await expect(action).toHaveJSProperty("disabled", true);
      await page.mouse.click(...(await centerOf(action)));
      await expect(attempts).toHaveText("3");

      await openStory(page, "components-button--variants", locale.lang);
      await checkAxe(page);
    });

    test("Input associates errors, clears them on correction and keeps native state across locale changes", async ({
      page,
    }) => {
      await openStory(page, "components-input--controls", locale.lang);
      const device = page.getByRole("textbox", { name: locale.device });
      const text = page.getByTestId("text");
      const password = page.getByTestId("password");
      const checkbox = page.getByRole("checkbox");
      const select = page.getByTestId("device-type");
      const file = page.getByTestId("file");

      await expect(device).toHaveAccessibleDescription(locale.help);
      await page.getByTestId("validate").click();
      await expect(device).toBeFocused();
      await expect(device).toHaveAttribute("aria-invalid", "true");
      await expect(device).toHaveAccessibleDescription(
        `${locale.help} ${locale.invalid}`,
      );
      await checkAxe(page);
      await device.fill("Sample device");
      await expect(device).not.toHaveAttribute("aria-invalid");
      await expect(device).toHaveAccessibleDescription(locale.help);
      await expect(page.getByText(locale.invalid)).toBeHidden();
      await expect(password).toHaveAttribute("type", "password");
      await password.fill("synthetic-value");
      await text.fill("draft text");
      await page.getByText(locale.remember, { exact: true }).click();
      await expect(checkbox).toBeChecked();
      await select.selectOption("desktop");
      await file.setInputFiles({
        name: "sample.txt",
        mimeType: "text/plain",
        buffer: Buffer.from("fixture text"),
      });
      await expect(page.getByTestId("read-only")).toHaveJSProperty(
        "readOnly",
        true,
      );
      await expect(page.getByTestId("disabled")).toBeDisabled();

      const other = locales.find(({ lang }) => lang !== locale.lang)!;
      await page.getByTestId("language").selectOption(other.lang);
      await expect(page.locator("html")).toHaveAttribute("lang", other.lang);
      await expect(
        page.getByRole("textbox", { name: other.device }),
      ).toHaveValue("Sample device");
      await expect(password).toHaveValue("synthetic-value");
      await expect(text).toHaveValue("draft text");
      await expect(checkbox).toBeChecked();
      await expect(select).toHaveValue("desktop");
      await expect(file).toHaveValue(/sample\.txt$/);
      await checkAxe(page);

      await openStory(page, "components-feedback--inline-error", locale.lang);
      await expect(device).toHaveAccessibleDescription(
        `${locale.help} ${locale.invalid}`,
      );
      await checkAxe(page);
    });

    test("Modal wraps focus, makes the background inert and restores focus on dismissal", async ({
      page,
    }) => {
      await openStory(page, "components-modal--confirmation", locale.lang);
      const opener = page.getByRole("button", { name: locale.delete });
      const background = page.getByTestId("background");
      const dialog = page.getByRole("dialog", { name: locale.title });
      await opener.focus();
      await page.keyboard.press("Enter");
      await expect(dialog).toHaveAccessibleDescription(locale.description);
      const cancel = dialog.getByRole("button", { name: locale.cancel });
      const confirm = dialog.getByRole("button", { name: locale.delete });
      await expect(cancel).toBeFocused();
      await background.evaluate((element) => element.focus());
      await expect(cancel).toBeFocused();
      await page.mouse.click(...(await centerOf(background)));
      await expect(background).not.toBeFocused();
      await expect(page.locator(".feedback")).toHaveCount(0);
      await cancel.focus();
      for (const [key, target] of [
        ["Shift+Tab", confirm],
        ["Shift+Tab", cancel],
        ["Tab", confirm],
        ["Tab", cancel],
      ] as const) {
        await page.keyboard.press(key);
        await expect(target).toBeFocused();
      }
      await checkAxe(page, "dialog");
      await page.keyboard.press("Escape");
      await expect(dialog).toHaveCount(0);
      await expect(opener).toBeFocused();
      await expect(page.getByTestId("attempts")).toHaveText("0");
      await opener.click();
      await cancel.click();
      await expect(dialog).toHaveCount(0);
      await expect(opener).toBeFocused();
      await expect(page.getByTestId("attempts")).toHaveText("0");

      const removeOpener = page.getByRole("checkbox");
      await removeOpener.check();
      await opener.click();
      await expect(page.getByTestId("opener")).toHaveCount(0);
      await expect(dialog).toBeVisible();
      await cancel.click();
      await expect(page.getByRole("heading", { level: 1 })).toBeFocused();
      await expect(page.getByTestId("attempts")).toHaveText("0");
    });

    test("confirmed actions can fail and be retried with a new confirmation", async ({
      page,
    }) => {
      await openStory(page, "components-modal--confirmation", locale.lang);
      const opener = page.getByTestId("opener");
      const dialog = page.getByRole("dialog");
      const confirm = dialog.getByRole("button", { name: locale.delete });
      const attempts = page.getByTestId("attempts");
      const feedback = page.getByRole("status");
      const progress = opener.locator("xpath=following-sibling::*[1]");
      await opener.click();
      await expect(
        dialog.getByRole("button", { name: locale.cancel }),
      ).toBeFocused();
      await expect(opener).toHaveAttribute("aria-busy", "false");
      await expect(progress).toBeEmpty();
      expect(
        await opener.evaluate(
          (node) => getComputedStyle(node, "::after").animationName,
        ),
      ).toBe("none");
      await opener.evaluate((node: HTMLButtonElement) => node.click());
      await expect(dialog).toHaveCount(1);
      await expect(attempts).toHaveText("0");
      await confirm.click();
      await expect(dialog).toHaveCount(0);
      await expect(opener).toBeFocused();
      await expect(opener).toHaveAttribute("aria-busy", "true");
      await expect(progress).toHaveText(locale.working);
      await expect(attempts).toHaveText("1");
      await opener.evaluate((node: HTMLButtonElement) => node.click());
      await page.getByTestId("reject").click();
      await expect(progress).toBeEmpty();
      await expect(feedback).toHaveText(locale.failed);
      await expect(opener).toBeEnabled();
      await checkAxe(page);
      await opener.click();
      await confirm.focus();
      await page.keyboard.press("Space");
      await page.getByTestId("complete").click();
      await expect(feedback).toHaveText(locale.deleted);
      await expect(attempts).toHaveText("2");
    });

    test("Feedback has one announcement per outcome and a keyboard-reachable retry", async ({
      page,
    }) => {
      await page.setViewportSize({ width: 320, height: 420 });
      await page.emulateMedia({ reducedMotion: "reduce" });
      await openStory(page, "components-feedback--collection", locale.lang);
      const loading = page.getByText(locale.loading, { exact: true });
      const feedback = page.getByRole("status");
      await expect(loading).toHaveAttribute("aria-live", "polite");
      await checkAxe(page);
      await page.getByTestId("reject").click();
      await expect(loading).toHaveCount(0);
      await expect(feedback).toHaveText(locale.failed);
      await expect(feedback).toHaveAttribute("aria-live", "assertive");
      await expect(feedback).toHaveCount(1);
      await expect(feedback).toHaveAttribute("aria-atomic", "true");
      await checkAxe(page);

      const retry = page.getByRole("button", { name: locale.retry });
      await expect(retry).toBeFocused();
      await expect(retry).toHaveCSS("transition-property", "none");
      await page.keyboard.press("Enter");
      await expect(loading).toHaveCount(1);
      await expect(feedback).toBeEmpty();
      await page.getByTestId("complete").click();
      await expect(loading).toHaveCount(0);
      await expect(feedback).toHaveText(locale.loaded);
      await expect(feedback).toHaveAttribute("aria-live", "polite");
      await expect(page.getByText(locale.empty, { exact: true })).toBeVisible();
      await expect(retry).toHaveCount(0);
      expect(
        await page.locator("html").evaluate((element) => element.scrollWidth),
      ).toBe(320);
      await checkAxe(page);
    });

    test("a long Modal stays within a narrow viewport and scrolls to both actions", async ({
      page,
    }) => {
      await page.setViewportSize({ width: 320, height: 250 });
      await openStory(page, "components-modal--long-consequences", locale.lang);
      const dialog = page.getByRole("dialog");
      const cancel = dialog.getByRole("button", { name: locale.cancel });
      await expect(cancel).toBeFocused();
      await expect(cancel).toBeInViewport();
      await page.keyboard.press("Tab");
      await expect(
        dialog.getByRole("button", { name: locale.delete }),
      ).toBeInViewport();
      const { width, height, clientHeight, scrollHeight } =
        await dialog.evaluate((element) => ({
          ...element.getBoundingClientRect().toJSON(),
          clientHeight: element.clientHeight,
          scrollHeight: element.scrollHeight,
        }));
      expect(width).toBeLessThan(320);
      expect(height).toBeLessThan(250);
      expect(scrollHeight).toBeGreaterThan(clientHeight);
      await checkAxe(page, "dialog");
    });
  });
}

async function centerOf(
  locator: ReturnType<Page["locator"]>,
): Promise<[number, number]> {
  const box = (await locator.boundingBox())!;
  return [box.x + box.width / 2, box.y + box.height / 2];
}
