import type { Locator, Page } from "@playwright/test";

import { test as base, expect } from "./support";

// スマホの画面で開く。iPhone の project は、Safari の上下の帯を除いた device の広さをそのまま使う
export const test = base.extend({
  hasTouch: true,
  isMobile: true,
  viewport: async ({ browserName, viewport }, use) => {
    await use(browserName === "chromium" ? { width: 390, height: 844 } : viewport);
  },
});

export const sheet = (page: Page): Locator => page.getByRole("dialog");
export const list = (page: Page): Locator => sheet(page).getByRole("listbox");
export const done = (page: Page): Locator => sheet(page).getByRole("button", { name: "完了" });

export async function openSheet(page: Page, label: string): Promise<void> {
  await page.getByRole("button", { name: new RegExp(`^${label} .* を変更$`, "u") }).tap();
  await expect(list(page)).toBeVisible();
  // 開く動きの途中は、押す位置が動く
  await expect(sheet(page)).toBeInViewport({ ratio: 1 });
}
