import type { Page } from "@playwright/test";

import {
  defaultPlate,
  expect,
  expectReady,
  pick,
  preview,
  tabSwitch,
  test,
  warnings,
} from "./support";

test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

const sheet = (page: Page) => page.getByRole("dialog");
const list = (page: Page) => sheet(page).getByRole("listbox");
const done = (page: Page) => sheet(page).getByRole("button", { name: "完了" });
const typed = (page: Page) => sheet(page).getByRole("textbox");

async function openSheet(page: Page, label: string) {
  await page.getByRole("button", { name: new RegExp(`^${label} .* を変える$`, "u") }).tap();
  await expect(list(page)).toBeVisible();
  // 開く動きの途中は、押す位置が動く
  await expect(sheet(page)).toBeInViewport({ ratio: 1 });
}

test("数字は下からのシートで選び、3D は上に残る", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("button", { name: "厚み (mm)" }).tap();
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
  await expect(page.getByRole("button", { name: "土台の厚さ 3 mm を変える" })).toBeVisible();
});

test("シートが開ききる前や、送っている途中に押しても、押した値になる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("button", { name: "厚み (mm)" }).tap();
  const opener = page.getByRole("button", { name: /^土台の厚さ .* を変える$/u });
  await opener.tap();
  // 動く的を狙わず、開く途中の出来事だけを起こす
  await list(page).getByRole("option", { name: "3.0", exact: true }).dispatchEvent("click");
  await expect(sheet(page)).toBeInViewport({ ratio: 1 });
  // 開ききってから位置が決まるのを待つ
  await page.waitForTimeout(500);
  await expect(list(page).getByRole("option", { selected: true })).toHaveText("3.0");
  await expectReady(page, { ...defaultPlate, baseMm: 3 });

  await list(page).getByRole("option", { name: "6.0", exact: true }).dispatchEvent("click");
  await done(page).dispatchEvent("click");
  await expect(sheet(page)).toBeHidden();
  await expect(opener).toHaveAccessibleName("土台の厚さ 6 mm を変える");
  await expectReady(page, { ...defaultPlate, baseMm: 6 });
});

// 開く動きは 300 ms。終わる直前に押すと、押した行への送りと位置合わせが重なりやすい
for (const ms of [250, 270, 285, 300, 320]) {
  test(`シートを開いて ${ms} ms で行を押しても、押した値のまま`, async ({ page }) => {
    await page.goto("/");
    await expectReady(page);
    await page.getByRole("button", { name: "厚み (mm)" }).tap();
    const opener = page.getByRole("button", { name: /^土台の厚さ .* を変える$/u });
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
    await expect(opener).toHaveAccessibleName("土台の厚さ 3 mm を変える");
    const offset = await list(page).evaluate((e) => {
      const row = e.querySelector("[aria-selected=true]")?.getBoundingClientRect();
      const box = e.getBoundingClientRect();
      return row && row.top + row.height / 2 - (box.top + box.height / 2);
    });
    expect(Math.abs(offset ?? Number.NaN)).toBeLessThan(2);
  });
}

test("シートを指で送っても選べる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("button", { name: "厚み (mm)" }).tap();
  await openSheet(page, "土台の厚さ");
  // 2 行（88 px）送る
  await list(page).dispatchEvent("touchstart");
  await list(page).evaluate((e) => e.scrollBy(0, 88));
  await expect(list(page).getByRole("option", { selected: true })).toHaveText("3.0");
  await expectReady(page, { ...defaultPlate, baseMm: 3 });
});

const closers = [
  { name: "完了", point: (page: Page) => done(page).boundingBox() },
  { name: "外側", point: () => Promise.resolve({ x: 195, y: 60, width: 0, height: 0 }) },
];
for (const { name, point } of closers) {
  test(`はじいてすぐ「${name}」で閉じても、あとから値が変わらない`, async ({ page }) => {
    await page.goto("/");
    await expectReady(page);
    await page.getByRole("button", { name: "厚み (mm)" }).tap();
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
    // 慣性は、ブラウザに本物の指の動きを送らないと付かない
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] });
    for (const moved of [33, 66, 100]) {
      await cdp.send("Input.dispatchTouchEvent", {
        type: "touchMove",
        touchPoints: [{ x, y: y - moved }],
      });
      await page.waitForTimeout(8);
    }
    await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
    await page.waitForTimeout(50);
    await page.touchscreen.tap(at.x + at.width / 2, at.y + at.height / 2);
    const opener = page.getByRole("button", { name: /^土台の厚さ .* を変える$/u });
    await expect(sheet(page)).toBeHidden();
    const closed = await opener.getAttribute("aria-label");
    // 送れていなければ、このテストは何も確かめていない
    expect(closed).not.toBe("土台の厚さ 2.6 mm を変える");
    expect(closed).not.toBe("土台の厚さ 1 mm を変える");
    await page.waitForTimeout(1000);
    await expect(opener).toHaveAccessibleName(closed ?? "");
  });
}

test("シートでも打ち込め、範囲の外は断り、外を押して閉じると元の値のまま", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await tabSwitch(page).press("Space");
  await pick(page, "サイズ", "自由");
  await openSheet(page, "縦");
  await sheet(page).getByRole("button", { name: "数字を打って入れる" }).tap();
  await typed(page).fill("171");
  await expect(sheet(page).getByText("20〜170 mm で入れてください")).toBeVisible();
  await done(page).tap();
  await expect(sheet(page)).toBeVisible();

  await typed(page).fill("150");
  await page.touchscreen.tap(195, 100);
  await expect(sheet(page)).toBeHidden();
  await expect(page.getByRole("button", { name: "縦 160 mm を変える" })).toBeVisible();

  await openSheet(page, "縦");
  await sheet(page).getByRole("button", { name: "数字を打って入れる" }).tap();
  await typed(page).fill("170");
  await done(page).tap();
  await expect(sheet(page)).toBeHidden();
  // タブの 10 mm を足した大きさ
  await expectReady(page, { ...defaultPlate, heightMm: 180 });
  await expect(warnings(page)).toHaveCount(0);
});

test("3D は、下まで送っても上に残る", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("region", { name: "できたもの" }).scrollIntoViewIfNeeded();
  await expect(preview(page)).toBeInViewport({ ratio: 0.99 });
});
