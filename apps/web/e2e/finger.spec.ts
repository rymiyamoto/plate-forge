import type { CDPSession, Page } from "@playwright/test";

import { done, list, openSheet, sheet, test } from "./phone";
import { expect, expectReady } from "./support";

// 本物の指の動きを送れるのは CDP だけなので、Chromium でだけ流す。
// 作り物のイベントでは、慣性も、ブラウザのスクロールや拡大も起きない
interface Point {
  x: number;
  y: number;
}
const touch = (cdp: CDPSession, type: "touchStart" | "touchMove" | "touchEnd", points: Point[]) =>
  cdp.send("Input.dispatchTouchEvent", { type, touchPoints: points });

const closers = [
  { name: "完了", point: (page: Page) => done(page).boundingBox() },
  { name: "外側", point: () => Promise.resolve({ x: 195, y: 60, width: 0, height: 0 }) },
];
for (const { name, point } of closers) {
  test(`はじいてすぐ「${name}」で閉じても、あとから値が変わらない`, async ({ page }) => {
    await page.goto("/");
    await expectReady(page);
    await page.getByRole("button", { name: "厚さ (mm)" }).tap();
    await openSheet(page, "土台の厚さ");
    // 開ききってから位置が決まるのを待つ
    await page.waitForTimeout(500);
    const box = await list(page).boundingBox();
    const at = await point(page);
    if (!box || !at) {
      throw new Error("シートが見えない");
    }
    const x = box.x + box.width / 2;
    const y = box.y + box.height / 2;
    const cdp = await page.context().newCDPSession(page);
    await touch(cdp, "touchStart", [{ x, y }]);
    for (const moved of [33, 66, 100]) {
      await touch(cdp, "touchMove", [{ x, y: y - moved }]);
      await page.waitForTimeout(8);
    }
    await touch(cdp, "touchEnd", []);
    await page.waitForTimeout(50);
    await page.touchscreen.tap(at.x + at.width / 2, at.y + at.height / 2);
    const opener = page.getByRole("button", { name: /^土台の厚さ .* を変更$/u });
    await expect(sheet(page)).toBeHidden();
    const closed = await opener.getAttribute("aria-label");
    // 送れていなければ、このテストは何も確かめていない
    expect(closed).not.toBe("土台の厚さ 2.6 mm を変更");
    expect(closed).not.toBe("土台の厚さ 1 mm を変更");
    await page.waitForTimeout(1000);
    await expect(opener).toHaveAccessibleName(closed ?? "");
  });
}
