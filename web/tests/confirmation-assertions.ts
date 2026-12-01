import {
  expect,
  type Locator,
  type Page,
  type Request,
  type Route,
} from "@playwright/test";

export async function checkConfirmation(
  page: Page,
  opener: Locator,
  dialog: Locator,
  confirmName: string,
  matches: (request: Request) => boolean,
) {
  let requests = 0;
  const release = Promise.withResolvers<void>();
  const mutationRoute = async (route: Route) => {
    if (!matches(route.request())) return route.fallback();
    requests++;
    await release.promise;
    await route.fallback();
  };
  const endpoint = "**/api/v1/**";
  await page.route(endpoint, mutationRoute);
  const progress = opener.locator("xpath=following-sibling::*[1]");
  const checkIdle = async () => {
    await expect(opener).toHaveAttribute("aria-busy", "false");
    expect(
      await opener.evaluate(
        (element) => getComputedStyle(element, "::after").animationName,
      ),
    ).toBe("none");
    await expect(progress).toBeEmpty();
    expect(requests).toBe(0);
  };
  try {
    await opener.press("Enter");
    await expect(dialog.getByRole("button", { name: "Cancel" })).toBeFocused();
    await checkIdle();
    await opener.evaluate((element: HTMLButtonElement) => element.click());
    await expect(page.getByRole("dialog")).toHaveCount(1);
    await page.keyboard.press("Escape");
    await expect(dialog).toHaveCount(0);
    await expect(opener).toBeFocused();
    await checkIdle();

    await opener.press("Space");
    await expect(dialog).toBeVisible();
    await checkIdle();
    await dialog.getByRole("button", { name: "Cancel" }).press("Enter");
    await expect(dialog).toHaveCount(0);
    await expect(opener).toBeFocused();
    await checkIdle();

    await opener.press("Enter");
    await expect(dialog).toBeVisible();
    await checkIdle();
    await dialog
      .getByRole("button", { name: confirmName, exact: true })
      .press("Enter");
    await expect(dialog).toHaveCount(0);
    await expect.poll(() => requests).toBe(1);
    await expect(opener).toBeFocused();
    await expect(opener).toHaveAttribute("aria-busy", "true");
    expect(
      await opener.evaluate(
        (element) => getComputedStyle(element, "::after").content,
      ),
    ).toBe('""');
    await expect(progress).toHaveText("Working…");
    await opener.evaluate((element: HTMLButtonElement) => element.click());
    expect(requests).toBe(1);
  } finally {
    release.resolve();
    await page.unroute(endpoint, mutationRoute);
  }
}
