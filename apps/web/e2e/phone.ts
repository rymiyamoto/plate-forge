import type { Locator, Page } from "@playwright/test";

import { test as base, expect, preview } from "./support";

// スマホの画面で開く。iPhone の project は、Safari の上下のバーを除いた device の広さをそのまま使う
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

interface Size {
  width: number;
  height: number;
}

// 3D に映った赤い土台の幅と高さ（CSS の px）
export async function redSize(page: Page): Promise<Size> {
  const png = [...(await preview(page).screenshot({ scale: "css" }))];
  return page.evaluate(async (bytes) => {
    const image = await createImageBitmap(new Blob([new Uint8Array(bytes)]));
    const context = new OffscreenCanvas(image.width, image.height).getContext("2d");
    if (!context) {
      throw new Error("no 2d context");
    }
    context.drawImage(image, 0, 0);
    const { data } = context.getImageData(0, 0, image.width, image.height);
    let [left, right, top, bottom] = [Infinity, -Infinity, Infinity, -Infinity];
    for (let i = 0; i < data.length; i += 4) {
      const [r = 0, g = 0, b = 0] = data.subarray(i, i + 3);
      if (r > 2 * g && r > 2 * b) {
        const x = (i / 4) % image.width;
        const y = Math.floor(i / 4 / image.width);
        left = Math.min(left, x);
        right = Math.max(right, x);
        top = Math.min(top, y);
        bottom = Math.max(bottom, y);
      }
    }
    return { width: right - left + 1, height: bottom - top + 1 };
  }, png);
}

// 土台を赤くし、3D に赤が映ったときの大きさを返す
export async function showRed(page: Page): Promise<Size> {
  await page.getByRole("radiogroup", { name: "土台の色" }).getByTitle("赤").tap();
  let size: Size = { width: 0, height: 0 };
  await expect(async () => {
    size = await redSize(page);
    expect(size.width).toBeGreaterThan(50);
  }).toPass();
  return size;
}
