import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

test("language switches in place, preserves drafts and receipts, and remembers only locale", async ({
  page,
}) => {
  await page.goto("/");
  const language = page.getByRole("combobox", {
    name: "界面语言 / Language",
    exact: true,
  });
  await language.selectOption("zh-CN");
  await expect(page.locator("html")).toHaveAttribute("lang", "zh-CN");
  await page.getByRole("button", { name: "一次性分享", exact: true }).click();
  const draft = "Inbox\n不要翻译这段用户文本 / raw user text";
  await page.getByLabel("分享文本", { exact: true }).fill(draft);
  const requests: string[] = [];
  page.on("request", (request) =>
    requests.push(request.method() + " " + request.url()),
  );
  const before = requests.length;
  await language.selectOption("en");
  await expect(page.getByLabel("Share text", { exact: true })).toHaveValue(
    draft,
  );
  expect(requests.length).toBe(before);
  await page.getByRole("button", { name: "Encrypt and create share" }).click();
  const receipt = await page
    .getByLabel("Full receipt", { exact: true })
    .inputValue();
  await language.selectOption("zh-CN");
  await expect(page.getByLabel("完整领取码", { exact: true })).toHaveValue(
    receipt,
  );
  await expect(page.getByRole("heading", { name: "分享已就绪" })).toBeVisible();
  expect(await page.evaluate(() => Object.keys(localStorage))).toEqual([
    "kyrin.locale",
  ]);
  await page.reload();
  await expect(language).toHaveValue("zh-CN");
  await expect(page.locator("html")).toHaveAttribute("lang", "zh-CN");
});

test("Chinese receive errors are translated and update when language changes", async ({
  page,
}) => {
  await page.goto("/");
  const language = page.getByRole("combobox", {
    name: "界面语言 / Language",
    exact: true,
  });
  await language.selectOption("zh-CN");
  await page.getByRole("button", { name: "领取分享", exact: true }).click();
  await page
    .getByLabel("完整领取码或领取链接", { exact: true })
    .fill("malformed");
  await page
    .getByRole("button", { name: "领取并解密一次", exact: true })
    .click();
  await expect(
    page.getByLabel(/完整领取码或领取链接|Full receipt or receipt link/),
  ).toHaveAccessibleDescription(/领取码格式无效/);
  await language.selectOption("en");
  await expect(
    page.getByLabel(/完整领取码或领取链接|Full receipt or receipt link/),
  ).toHaveAccessibleDescription(/invalid receipt format/);
});

test("Chinese screens and language control remain accessible without phone overflow", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  await page.setViewportSize({ width: 375, height: 900 });
  await page.goto("/");
  await page
    .getByRole("combobox", { name: "界面语言 / Language", exact: true })
    .selectOption("zh-CN");
  for (const [nav, heading] of [
    ["收件箱", "加密收件箱"],
    ["设备", "设备"],
    ["本地解密", "临时本地解密"],
    ["一次性分享", "一次性加密分享"],
    ["领取分享", "领取加密分享"],
    ["账号", "账号"],
    ["新建文本", "新建文本"],
    ["关于", "关于"],
  ]) {
    if (
      !(await page
        .locator("nav")
        .getByRole("button", { name: nav, exact: true })
        .isVisible())
    )
      await page.getByRole("button", { name: "导航", exact: true }).click();
    await page
      .locator("nav")
      .getByRole("button", { name: nav, exact: true })
      .click();
    await expect(
      page.getByRole("heading", { name: heading, exact: true }),
    ).toBeVisible();
    await expect(page.locator("#app")).toHaveAttribute("aria-busy", "false");
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
      nav,
    ).toBe(true);
    await expect(
      page.getByRole("combobox", { name: "界面语言 / Language", exact: true }),
    ).toBeVisible();
  }
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
});

test("browser Chinese default and storage denial still allow switching", async ({
  baseURL,
  browser,
}) => {
  const context = await browser.newContext({
    locale: "zh-CN",
    ignoreHTTPSErrors: true,
  });
  await context.addInitScript(() => {
    Storage.prototype.getItem = () => {
      throw new DOMException("blocked", "SecurityError");
    };
    Storage.prototype.setItem = () => {
      throw new DOMException("blocked", "SecurityError");
    };
  });
  const page = await context.newPage();
  await page.goto(baseURL!);
  await expect(page.locator("html")).toHaveAttribute("lang", "zh-CN");
  await page
    .getByRole("combobox", { name: "界面语言 / Language", exact: true })
    .selectOption("en");
  await expect(
    page.getByRole("heading", { name: "Account", exact: true }),
  ).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await context.close();
});

test("switch preserves selected uploads, literal device names, trusted recipients and an unlocked key", async ({
  page,
  context,
}) => {
  await context.request.get("/test/login");
  const fixture = await (await context.request.get("/test/fixture")).json();
  await page.route("**/api/v1/devices", async (route) => {
    const response = await route.fetch();
    const roster = await response.json();
    roster.devices.find(
      (d: any) => d.fingerprint === fixture.keys[0].fingerprint,
    ).name = "Account";
    await route.fulfill({ json: roster });
  });
  await page.goto("/");
  const language = page.getByRole("combobox", {
    name: "界面语言 / Language",
    exact: true,
  });
  await page
    .locator("nav")
    .getByRole("button", { name: "New text", exact: true })
    .click();
  await page.getByLabel("UTF-8 text file", { exact: true }).setInputFiles({
    name: "literal-name.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("not uploaded"),
  });
  await language.selectOption("zh-CN");
  expect(
    await page
      .getByLabel("UTF-8 文本文件", { exact: true })
      .evaluate((e: HTMLInputElement) => e.files?.[0].name),
  ).toBe("literal-name.txt");
  await page.getByRole("button", { name: "设备", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Account", exact: true }),
  ).toBeVisible();
  const publicKeyDraft = page.getByLabel("SSH 公钥", { exact: true });
  await publicKeyDraft.fill(fixture.keys[0].public);
  await language.selectOption("en");
  await expect(page.getByLabel("SSH public key", { exact: true })).toHaveValue(
    fixture.keys[0].public,
  );
  await page
    .getByRole("button", { name: "Local decryption", exact: true })
    .click();
  await page.getByLabel("I understand the browser trust requirement").check();
  await page.getByLabel("SSH private key file", { exact: true }).setInputFiles({
    name: "public-test-key",
    mimeType: "text/plain",
    buffer: Buffer.from(fixture.keys[0].private),
  });
  await page
    .getByLabel("Private key passphrase", { exact: true })
    .fill("fixture-pass");
  await page
    .getByRole("button", { name: "Import key locally", exact: true })
    .click();
  await expect(
    page.getByText("Unlocked locally · " + fixture.keys[0].fingerprint, {
      exact: true,
    }),
  ).toBeVisible();
  await page
    .getByLabel("Encrypted entry", { exact: true })
    .selectOption("page-104");
  const switched: string[] = [];
  page.on("request", (r) => switched.push(r.url()));
  await language.selectOption("zh-CN");
  await expect(
    page.getByText("已在本地解锁 · " + fixture.keys[0].fingerprint, {
      exact: true,
    }),
  ).toBeVisible();
  expect(switched).toHaveLength(0);
  await page
    .getByRole("button", { name: "在本地解密所选条目", exact: true })
    .click();
  await expect(page.getByLabel("解密后的文本", { exact: true })).toHaveValue(
    "pagination encrypted fixture",
  );
  await language.selectOption("en");
  await expect(page.getByLabel("Decrypted text", { exact: true })).toHaveValue(
    "pagination encrypted fixture",
  );
  expect(await page.evaluate(() => Object.entries(localStorage))).toEqual([
    ["kyrin.locale", "en"],
  ]);
});
