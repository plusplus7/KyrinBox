import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const locales = [
  {
    lang: "en",
    save: "Save changes",
    working: "Working…",
    saved: "Changes saved.",
    failed: "The example request failed.",
    project: "Project name",
    notes: "Notes",
    password: "Passphrase",
    includeNotes: "Include notes",
    file: "Text file",
    final: "Final",
    toolbar: "English",
    help: "Use a name you recognize.",
    invalid: "Enter a project name.",
    delete: "Delete sample",
    title: "Delete this sample?",
    description:
      "The sample will be removed from this list. This action cannot be undone.",
    cancel: "Cancel",
    deleted: "Sample deleted.",
    loading: "Loading items…",
    empty: "No items yet",
    retry: "Retry",
    loaded: "Items loaded.",
  },
  {
    lang: "zh-CN",
    save: "保存更改",
    working: "正在处理…",
    saved: "更改已保存。",
    failed: "示例请求失败。",
    project: "项目名称",
    notes: "备注",
    password: "口令",
    includeNotes: "包含备注",
    file: "文本文件",
    final: "定稿",
    toolbar: "简体中文",
    help: "请使用你能识别的名称。",
    invalid: "请输入项目名称。",
    delete: "删除示例",
    title: "删除此示例？",
    description: "此示例将从列表中移除。此操作无法撤销。",
    cancel: "取消",
    deleted: "示例已删除。",
    loading: "正在加载项目…",
    empty: "暂无项目",
    retry: "重试",
    loaded: "项目已加载。",
  },
] as const;
type TestLocale = (typeof locales)[number];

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

test("the static preview loads locally bundled fonts and control styles", async ({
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
  const save = page.getByRole("button", { name: "Save changes" });
  await expect(save).toHaveCSS("background-color", "rgb(8, 105, 112)");
  await save.hover();
  await expect(save).toHaveCSS("background-color", "rgb(7, 85, 91)");
  await page.mouse.down();
  await expect(save).toHaveCSS("filter", "brightness(0.94)");
  await page.mouse.up();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("button", { name: "Preview changes" })).toHaveCSS(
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
  const link = page.getByRole("link", { name: "Jump to example" });
  await expect(link).toHaveAttribute("href", "#example");
  await link.focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/#example$/);
  await expect(
    page.getByRole("heading", { name: "Example destination" }),
  ).toBeFocused();
});

test("the manager toolbar and canvas translate the mounted form in both directions", async ({
  page,
}) => {
  await page.goto("/?path=/story/components-input--controls");
  const preview = page.frameLocator("#storybook-preview-iframe");
  const project = preview.getByRole("textbox", { name: locales[0].project });
  const form = await preview.locator("main").elementHandle();
  const toolbar = page.getByRole("button", { name: "Preview language" });
  const language = preview.getByTestId("language");
  await project.fill("Sample project");
  await preview.getByTestId("text").fill("Draft notes");
  await preview.getByTestId("password").fill("synthetic-value");
  await preview.getByRole("checkbox").check();
  await preview.getByTestId("document-status").selectOption("final");
  await preview.getByTestId("file").setInputFiles({
    name: "sample.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("sample file"),
  });

  async function switchToolbar(locale: TestLocale) {
    await toolbar.click();
    await page.getByText(locale.toolbar, { exact: true }).click();
  }

  async function expectForm(locale: TestLocale, value: string, invalid = false) {
    await expect(preview.locator("html")).toHaveAttribute("lang", locale.lang);
    expect(await form.evaluate((element) => element.isConnected)).toBe(true);
    const name = preview.getByRole("textbox", { name: locale.project });
    await expect(name).toHaveValue(value);
    await expect(name).toHaveAccessibleDescription(
      invalid ? `${locale.help} ${locale.invalid}` : locale.help,
    );
    if (invalid) {
      await expect(name).toHaveAttribute("aria-invalid", "true");
      await expect(
        preview.getByText(locale.invalid, { exact: true }),
      ).toBeVisible();
    }
    await expect(
      preview.getByRole("textbox", { name: locale.notes }),
    ).toHaveValue("Draft notes");
    const password = preview.getByLabel(locale.password);
    await expect(password).toHaveAttribute("type", "password");
    await expect(password).toHaveValue("synthetic-value");
    await expect(
      preview.getByRole("checkbox", { name: locale.includeNotes }),
    ).toBeChecked();
    const select = preview.getByTestId("document-status");
    await expect(select).toHaveValue("final");
    await expect(
      select.getByRole("option", { name: locale.final }),
    ).toHaveJSProperty("selected", true);
    await expect(preview.getByLabel(locale.file)).toHaveValue(/sample\.txt$/);
    await expect(language).toHaveValue(locale.lang);
    await expect(toolbar).toContainText(locale.toolbar);
  }

  const [en, zh] = locales;
  await switchToolbar(zh);
  await expectForm(zh, "Sample project");
  await switchToolbar(en);
  await expectForm(en, "Sample project");
  await project.fill("");
  await preview.getByTestId("validate").click();
  await switchToolbar(zh);
  await expectForm(zh, "", true);
  await language.selectOption(en.lang);
  await expectForm(en, "", true);
  await language.selectOption(zh.lang);
  await expectForm(zh, "", true);
  await switchToolbar(en);
  await expectForm(en, "", true);
});

for (const locale of locales) {
  test.describe(locale.lang, () => {
    test("Button guards pending attempts and recovers from completion and failure", async ({
      page,
    }) => {
      await openStory(page, "components-button--async-action", locale.lang);
      const action = page.getByRole("button", { name: locale.save });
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
      const project = page.getByRole("textbox", { name: locale.project });
      const text = page.getByTestId("text");
      const password = page.getByTestId("password");
      const checkbox = page.getByRole("checkbox");
      const select = page.getByTestId("document-status");
      const file = page.getByTestId("file");

      await expect(project).toHaveAccessibleDescription(locale.help);
      await page.getByTestId("validate").click();
      await expect(project).toBeFocused();
      await expect(project).toHaveAttribute("aria-invalid", "true");
      await expect(project).toHaveAccessibleDescription(
        `${locale.help} ${locale.invalid}`,
      );
      await project.press("Space");
      await expect(project).toHaveValue(" ");
      await expect(project).toHaveAttribute("aria-invalid", "true");
      await expect(project).toHaveAccessibleDescription(
        `${locale.help} ${locale.invalid}`,
      );
      await expect(page.getByText(locale.invalid, { exact: true })).toBeVisible();
      await checkAxe(page);
      await project.fill(" Sample project ");
      await expect(project).not.toHaveAttribute("aria-invalid");
      await expect(project).toHaveAccessibleDescription(locale.help);
      await expect(page.getByText(locale.invalid)).toBeHidden();
      await expect(password).toHaveAttribute("type", "password");
      await password.fill("synthetic-value");
      await text.fill("draft text");
      await page.getByText(locale.includeNotes, { exact: true }).click();
      await expect(checkbox).toBeChecked();
      await select.selectOption("final");
      await file.setInputFiles({
        name: "sample.txt",
        mimeType: "text/plain",
        buffer: Buffer.from("sample text"),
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
        page.getByRole("textbox", { name: other.project }),
      ).toHaveValue(" Sample project ");
      await expect(password).toHaveValue("synthetic-value");
      await expect(text).toHaveValue("draft text");
      await expect(checkbox).toBeChecked();
      await expect(select).toHaveValue("final");
      await expect(file).toHaveValue(/sample\.txt$/);
      await checkAxe(page);

      await openStory(page, "components-feedback--inline-error", locale.lang);
      await expect(project).toHaveAccessibleDescription(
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

    // Confirm with the opener removed before exercising retry on a fresh story.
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
      await page.getByRole("checkbox").check();
      await opener.click();
      await expect(opener).toHaveCount(0);
      await confirm.click();
      await expect(dialog).toHaveCount(0);
      await expect(page.getByRole("heading", { level: 1 })).toBeFocused();
      await expect(attempts).toHaveText("0");

      await openStory(page, "components-modal--confirmation", locale.lang);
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

    test("a narrow long Modal keeps its title, opening consequence and actions visible", async ({
      page,
    }) => {
      await page.setViewportSize({ width: 320, height: 250 });
      await openStory(page, "components-modal--long-consequences", locale.lang);
      const dialog = page.getByRole("dialog");
      const title = dialog.getByRole("heading", { name: locale.title });
      const description = dialog.getByText(locale.description, { exact: false });
      const cancel = dialog.getByRole("button", { name: locale.cancel });
      const confirm = dialog.getByRole("button", { name: locale.delete });
      await expect(cancel).toBeFocused();
      await expect(cancel).toBeInViewport({ ratio: 1 });
      await expect(title).toBeInViewport({ ratio: 1 });
      await expect(confirm).toBeInViewport({ ratio: 1 });
      expect(
        await description.evaluate((element) => {
          const opening = document.createRange();
          opening.setStart(element.firstChild!, 0);
          opening.setEnd(element.firstChild!, 12);
          const text = opening.getBoundingClientRect();
          const scrollArea = element.getBoundingClientRect();
          return (
            element.scrollTop === 0 &&
            text.top >= scrollArea.top &&
            text.bottom <= scrollArea.bottom &&
            text.bottom <= window.innerHeight
          );
        }),
      ).toBe(true);
      await page.keyboard.press("Shift+Tab");
      await expect(description).toBeFocused();
      await page.keyboard.press("End");
      await expect
        .poll(() =>
          description.evaluate(
            (element) =>
              element.scrollTop > 0 &&
              element.scrollTop + element.clientHeight >= element.scrollHeight - 1,
          ),
        )
        .toBe(true);
      await expect(title).toBeInViewport({ ratio: 1 });
      await page.keyboard.press("Tab");
      await expect(cancel).toBeFocused();
      await page.keyboard.press("Tab");
      await expect(confirm).toBeFocused();
      await checkAxe(page, "dialog");
      await page.keyboard.press("Escape");
      await expect(dialog).toHaveCount(0);
      await expect(page.getByTestId("opener")).toBeFocused();
      await expect(page.getByTestId("attempts")).toHaveText("0");
    });
  });
}

async function centerOf(
  locator: ReturnType<Page["locator"]>,
): Promise<[number, number]> {
  const box = (await locator.boundingBox())!;
  return [box.x + box.width / 2, box.y + box.height / 2];
}
