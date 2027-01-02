import type { Page } from "@playwright/test";

import { done, list, openSheet, sheet, test } from "./phone";
import { defaultPlate, expect, expectReady, pick, preview, tabSwitch, warnings } from "./support";

const typed = (page: Page) => sheet(page).getByRole("textbox");

test("数字は下からのシートで選び、3D は上に残る", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("button", { name: "厚さ (mm)" }).tap();
  await openSheet(page, "土台の厚さ");
  await expect(list(page).getByRole("option", { selected: true })).toHaveText("2.6");
  await expect(list(page).getByRole("option", { selected: true })).toBeInViewport();

  await list(page).getByRole("option", { name: "2.8", exact: true }).tap();
  await expectReady(page, { ...defaultPlate, baseMm: 2.8 });
  await expect(preview(page)).toBeInViewport({ ratio: 0.99 });
  await list(page).press("ArrowDown");
  await expectReady(page, { ...defaultPlate, baseMm: 3 });
  await done(page).tap();
  await expect(sheet(page)).toBeHidden();
  await expect(page.getByRole("button", { name: "土台の厚さ 3 mm を変更" })).toBeVisible();
});

test("シートが開ききる前や、スクロールしている途中に押しても、押した値になる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("button", { name: "厚さ (mm)" }).tap();
  const opener = page.getByRole("button", { name: /^土台の厚さ .* を変更$/u });
  await opener.tap();
  // 動く的を狙わず、開く途中のイベントだけを起こす
  await list(page).getByRole("option", { name: "3.0", exact: true }).dispatchEvent("click");
  await expect(sheet(page)).toBeInViewport({ ratio: 1 });
  // 開ききってから位置が決まるのを待つ
  await page.waitForTimeout(500);
  await expect(list(page).getByRole("option", { selected: true })).toHaveText("3.0");
  await expectReady(page, { ...defaultPlate, baseMm: 3 });

  await list(page).getByRole("option", { name: "6.0", exact: true }).dispatchEvent("click");
  await done(page).dispatchEvent("click");
  await expect(sheet(page)).toBeHidden();
  await expect(opener).toHaveAccessibleName("土台の厚さ 6 mm を変更");
  await expectReady(page, { ...defaultPlate, baseMm: 6 });
});

// 開く動きは 300 ms。終わる直前に押すと、押した行へのスクロールと位置合わせが重なりやすい
for (const ms of [250, 270, 285, 300, 320]) {
  test(`シートを開いて ${ms} ms で行を押しても、押した値のまま`, async ({ page }) => {
    await page.goto("/");
    await expectReady(page);
    await page.getByRole("button", { name: "厚さ (mm)" }).tap();
    const opener = page.getByRole("button", { name: /^土台の厚さ .* を変更$/u });
    // 待ち時間がテストとの往復でぶれないよう、ページの中で押す
    await opener.evaluate((button: HTMLElement, wait) => {
      button.click();
      setTimeout(() => {
        const rows = [...document.querySelectorAll<HTMLElement>(".number-sheet [role=option]")];
        rows.find((row) => row.textContent?.trim() === "3.0")?.click();
      }, wait);
    }, ms);
    await expectReady(page, { ...defaultPlate, baseMm: 3 });
    // ずれて止まれば、このあいだに値が変わる
    await page.waitForTimeout(1000);
    await expect(opener).toHaveAccessibleName("土台の厚さ 3 mm を変更");
    const offset = await list(page).evaluate((e) => {
      const row = e.querySelector("[aria-selected=true]")?.getBoundingClientRect();
      const box = e.getBoundingClientRect();
      return row && row.top + row.height / 2 - (box.top + box.height / 2);
    });
    expect(Math.abs(offset ?? Number.NaN)).toBeLessThan(2);
  });
}

test("シートを指でスクロールしても選べる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("button", { name: "厚さ (mm)" }).tap();
  await openSheet(page, "土台の厚さ");
  // 2 行（88 px）スクロールする
  await list(page).dispatchEvent("touchstart");
  await list(page).evaluate((e) => e.scrollBy(0, 88));
  await expect(list(page).getByRole("option", { selected: true })).toHaveText("3.0");
  await expectReady(page, { ...defaultPlate, baseMm: 3 });
});

test("シートでも打ち込め、範囲の外は断り、外を押して閉じると元の値のまま", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await tabSwitch(page).press("Space");
  await pick(page, "サイズ", "自由");
  await openSheet(page, "縦");
  await sheet(page).getByRole("button", { name: "キーボードで入力" }).tap();
  await typed(page).fill("171");
  await expect(sheet(page).getByText("20〜170 mm で入力してください")).toBeVisible();
  await done(page).tap();
  await expect(sheet(page)).toBeVisible();

  await typed(page).fill("150");
  await page.touchscreen.tap(195, 100);
  await expect(sheet(page)).toBeHidden();
  await expect(page.getByRole("button", { name: "縦 160 mm を変更" })).toBeVisible();

  await openSheet(page, "縦");
  await sheet(page).getByRole("button", { name: "キーボードで入力" }).tap();
  await typed(page).fill("170");
  await done(page).tap();
  await expect(sheet(page)).toBeHidden();
  // タブの 10 mm を足した大きさ
  await expectReady(page, { ...defaultPlate, heightMm: 180 });
  await expect(warnings(page)).toHaveCount(0);
});

test("3D は、下までスクロールしても上に残る", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("region", { name: "出力" }).scrollIntoViewIfNeeded();
  await expect(preview(page)).toBeInViewport({ ratio: 0.99 });
});
