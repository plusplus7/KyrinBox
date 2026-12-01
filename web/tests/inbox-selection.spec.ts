import { expect, test, type BrowserContext, type Page } from "@playwright/test";

const labels = {
  en: {
    unlock: "Unlock locally",
    chooser: "Encrypted entry",
    locked: "unsigned-account · locked",
    granted: "unsigned-account · grant available",
    acknowledge: "I understand the browser trust requirement",
    key: "SSH private key file",
    passphrase: "Private key passphrase",
    importKey: "Import key locally",
    unlocked: "Unlocked locally",
    decrypt: "Decrypt selected entry locally",
    preview: "Decrypted text",
    unavailable: "This entry is unavailable. Choose another encrypted entry.",
    choose: "Choose an encrypted entry",
    selected: "Locked until explicitly decrypted.",
    decrypted:
      "Decrypted locally. Unsigned account publication; no device sender authentication.",
  },
  "zh-CN": {
    unlock: "本地解锁",
    chooser: "加密条目",
    locked: "账号上传（无设备签名） · 已锁定",
    granted: "账号上传（无设备签名） · 已有阅读授权",
    acknowledge: "我已了解浏览器信任风险",
    key: "SSH 私钥文件",
    passphrase: "私钥口令",
    importKey: "在本地导入密钥",
    unlocked: "已在本地解锁",
    decrypt: "在本地解密所选条目",
    preview: "解密后的文本",
    unavailable: "此条目不可用。请选择其他加密条目。",
    choose: "请选择加密条目",
    selected: "在主动解密前保持锁定。",
    decrypted:
      "已在本地解密。此条目为无设备签名的账号上传，无法验证发送设备身份。",
  },
};
type Locale = keyof typeof labels;
type Fixture = {
  account: string;
  fingerprint: string;
  private: string;
  passphrase: string;
};
const entryA = "bravo-entry";
const entryB = "charlie-entry";
const plaintext = (id: string) => `Synthetic plaintext for ${id}\n世界`;

async function fixture(context: BrowserContext): Promise<Fixture> {
  const response = await context.request.get("/test/inbox-selection");
  expect(response.ok()).toBe(true);
  return response.json();
}

function controls(page: Page, locale: Locale) {
  const copy = labels[locale];
  return {
    copy,
    chooser: page.getByRole("combobox", { name: copy.chooser, exact: true }),
    decrypt: page.getByRole("button", { name: copy.decrypt, exact: true }),
    preview: page.getByRole("textbox", { name: copy.preview, exact: true }),
    status: page.locator(".entry-preview [aria-live=polite][aria-atomic=true]"),
  };
}

function rowAction(page: Page, locale: Locale, id: string) {
  return page
    .getByRole("row")
    .filter({
      has: page.getByRole("cell", { name: new RegExp("^" + id) }),
    })
    .getByRole("button", { name: labels[locale].unlock, exact: true });
}

async function importKey(page: Page, locale: Locale, key: Fixture) {
  const copy = labels[locale];
  await page.getByLabel(copy.acknowledge, { exact: true }).check();
  await page.getByLabel(copy.key, { exact: true }).setInputFiles({
    name: "synthetic-inbox-selection.key",
    mimeType: "text/plain",
    buffer: Buffer.from(key.private),
  });
  await page.getByLabel(copy.passphrase, { exact: true }).fill(key.passphrase);
  await page.getByRole("button", { name: copy.importKey, exact: true }).click();
  await expect(
    page.getByText(copy.unlocked + " · " + key.fingerprint, { exact: true }),
  ).toBeVisible();
}

for (const input of ["keyboard", "touch"] as const) {
  test.describe(input, () => {
    if (input === "touch")
      test.use({
        viewport: { width: 375, height: 812 },
        hasTouch: true,
        isMobile: true,
      });
    for (const locale of ["en", "zh-CN"] as const) {
      test.describe(locale, () => {
        test.use({ locale });
        test(`opens both non-first Inbox rows in ${locale}`, async ({
          page,
          context,
        }) => {
          const key = await fixture(context);
          const { copy, chooser, decrypt, preview, status } = controls(
            page,
            locale,
          );
          const reads: string[] = [];
          page.on("request", (request) => {
            const path = new URL(request.url()).pathname;
            if (
              request.method() === "GET" &&
              path.startsWith("/api/v1/entries/")
            )
              reads.push(path.split("/").at(-1)!);
          });
          for (const [index, id] of [entryA, entryB].entries()) {
            await page.goto("/");
            await expect(page.getByRole("row").nth(index + 2)).toContainText(
              id,
            );
            const unlock = rowAction(page, locale, id);
            if (input === "touch") await unlock.tap();
            else await unlock.press("Enter");
            await expect(chooser).toHaveValue(id);
            await expect(chooser.locator("option:checked")).toHaveText(
              id + " · " + copy.locked,
            );
            await importKey(page, locale, key);
            await expect(chooser).toHaveValue(id);
            await expect(chooser.locator("option:checked")).toHaveText(
              id + " · " + copy.granted,
            );
            await expect(preview).toHaveValue("");
            expect(reads).toEqual([entryA, entryB].slice(0, index));
            if (input === "touch") await decrypt.tap();
            else await decrypt.press("Enter");
            await expect(preview).toHaveValue(plaintext(id));
            await expect(status).toHaveText(copy.decrypted);
            expect(reads).toEqual([entryA, entryB].slice(0, index + 1));
          }
        });
      });
    }
  });
}

for (const locale of ["en", "zh-CN"] as const) {
  test.describe(`unavailable selection in ${locale}`, () => {
    test.use({ locale });
    for (const failure of ["missing at load", "deleted", "denied"] as const) {
      test(failure, async ({ page, context }) => {
        const key = await fixture(context);
        const { copy, chooser, decrypt, preview, status } = controls(
          page,
          locale,
        );
        let deniedStatus: number | undefined;
        await page.goto("/");
        const unlock = rowAction(page, locale, entryA);
        await expect(unlock).toBeVisible();
        if (failure === "missing at load") {
          await page.route("**/api/v1/entries", async (route) => {
            const response = await route.fetch();
            const entries = await response.json();
            await route.fulfill({
              response,
              json: entries.filter(
                (entry: { id: string }) => entry.id !== entryA,
              ),
            });
          });
        }
        await unlock.press("Enter");
        if (failure !== "missing at load") {
          await importKey(page, locale, key);
          await decrypt.press("Enter");
          await expect(preview).toHaveValue(plaintext(entryA));
          if (failure === "deleted") {
            const { csrf_token } = await (
              await context.request.get("/api/v1/session")
            ).json();
            const response = await context.request.delete(
              "/api/v1/entries/" + entryA,
              {
                headers: { "X-CSRF-Token": csrf_token },
              },
            );
            expect(response.status()).toBe(204);
          } else {
            await page.route("**/api/v1/entries/" + entryA, (route) =>
              route.fulfill({ status: 403 }),
            );
          }
          const denied = page.waitForResponse("**/api/v1/entries/" + entryA);
          await decrypt.press("Enter");
          deniedStatus = (await denied).status();
        }
        await expect(status).toBeVisible();
        await expect(status).toHaveText(copy.unavailable);
        await expect(status).toHaveAttribute("aria-live", "polite");
        await expect(chooser).toHaveAccessibleDescription(copy.unavailable);
        await expect(chooser).toHaveValue("");
        await expect(chooser.locator("option:checked")).toHaveText(copy.choose);
        await expect(chooser).toBeFocused();
        await expect(decrypt).toBeDisabled();
        await expect(preview).toHaveValue("");
        if (failure !== "missing at load")
          expect(deniedStatus).toBe(failure === "deleted" ? 404 : 403);
        await page.keyboard.press("c");
        await expect(chooser).toHaveValue(entryB);
        await expect(status).toHaveText(copy.selected);
        await expect(decrypt).toBeEnabled();
        if (failure === "missing at load") await importKey(page, locale, key);
        await decrypt.press("Enter");
        await expect(preview).toHaveValue(plaintext(entryB));
        await expect(status).toHaveText(copy.decrypted);
      });
    }
  });
}

async function holdRead(page: Page, status: 200 | 404) {
  const started = Promise.withResolvers<number>();
  const release = Promise.withResolvers<void>();
  await page.route("**/api/v1/entries/" + entryA, async (route) => {
    const response = await route.fetch();
    started.resolve(response.status());
    await release.promise;
    if (status === 200) await route.fulfill({ response });
    else await route.fulfill({ status });
  });
  return { started: started.promise, release: release.resolve };
}

for (const reply of [200, 404] as const) {
  for (const afterB of [false, true]) {
    test(`stale ${reply} reply leaves B intact ${afterB ? "after" : "before"} B decrypts`, async ({
      page,
      context,
    }) => {
      const key = await fixture(context);
      const { copy, chooser, decrypt, preview, status } = controls(page, "en");
      await page.goto("/");
      await rowAction(page, "en", entryA).press("Enter");
      await importKey(page, "en", key);
      const held = await holdRead(page, reply);
      try {
        const oldButton = await decrypt.elementHandle();
        await decrypt.press("Enter");
        expect(await held.started).toBe(200);
        await chooser.focus();
        await page.keyboard.press("c");
        await expect(chooser).toHaveValue(entryB);
        await expect(status).toHaveText(copy.selected);
        if (afterB) {
          await decrypt.press("Enter");
          await expect(preview).toHaveValue(plaintext(entryB));
        }
        const focused = afterB ? decrypt : chooser;
        await expect(focused).toBeFocused();
        const stale = page.waitForResponse("**/api/v1/entries/" + entryA);
        held.release();
        expect((await stale).status()).toBe(reply);
        // Wait for the old action's response handler and button cleanup.
        await expect
          .poll(() => oldButton!.getAttribute("aria-busy"))
          .toBe("false");
        await expect(focused).toBeFocused();
        await expect(chooser).toHaveValue(entryB);
        await expect(status).toHaveText(
          afterB ? copy.decrypted : copy.selected,
        );
        await expect(preview).toHaveValue(afterB ? plaintext(entryB) : "");
        if (!afterB) {
          await decrypt.press("Enter");
          await expect(preview).toHaveValue(plaintext(entryB));
        }
      } finally {
        held.release();
      }
    });
  }
}

for (const destination of ["Inbox", "Account"] as const) {
  test(`a stale read stays isolated after navigating to ${destination}`, async ({
    page,
    context,
  }) => {
    const key = await fixture(context);
    const { copy, chooser, decrypt, preview, status } = controls(page, "en");
    await page.goto("/");
    await rowAction(page, "en", entryA).press("Enter");
    await importKey(page, "en", key);
    const held = await holdRead(page, destination === "Inbox" ? 200 : 404);
    try {
      const opener = await decrypt.elementHandle();
      await decrypt.press("Enter");
      expect(await held.started).toBe(200);
      await page
        .getByRole("navigation")
        .getByRole("button", { name: destination, exact: true })
        .press("Enter");
      const nav = page.getByRole("main");
      if (destination === "Inbox") {
        await rowAction(page, "en", entryB).press("Enter");
        await importKey(page, "en", key);
        await decrypt.press("Enter");
        await expect(preview).toHaveValue(plaintext(entryB));
      } else {
        const logout = page.waitForResponse("**/api/v1/logout");
        await page
          .getByRole("button", { name: "Sign out", exact: true })
          .press("Enter");
        expect((await logout).status()).toBe(204);
        await expect(
          page.getByRole("heading", { name: "Sign in to this instance" }),
        ).toBeVisible();
        expect(
          (await (await context.request.get("/api/v1/session")).json()).account,
        ).toBe("");
      }
      const stale = page.waitForResponse("**/api/v1/entries/" + entryA);
      held.release();
      await stale;
      await expect.poll(() => opener!.getAttribute("aria-busy")).toBe("false");
      await expect(page.locator("#status")).toBeEmpty();
      if (destination === "Inbox") {
        await expect(decrypt).toBeFocused();
        await expect(chooser).toHaveValue(entryB);
        await expect(status).toHaveText(copy.decrypted);
        await expect(preview).toHaveValue(plaintext(entryB));
      } else {
        await expect(nav).toBeFocused();
        await expect(preview).toHaveCount(0);
        const next = await fixture(context);
        expect(next.account).not.toBe(key.account);
        await page.reload();
        await rowAction(page, "en", entryB).press("Enter");
        await expect(chooser).toHaveValue(entryB);
        await expect(preview).toHaveValue("");
        await importKey(page, "en", next);
        await decrypt.press("Enter");
        await expect(preview).toHaveValue(plaintext(entryB));
      }
    } finally {
      held.release();
    }
  });
}
