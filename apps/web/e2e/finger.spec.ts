import type { CDPSession, Locator, Page } from "@playwright/test";

import { done, list, openSheet, redSize, sheet, showRed, test } from "./phone";
import { expect, expectReady, preview } from "./support";

// 本物の指の動きを送れるのは CDP だけなので、Chromium でだけ実行する。
// 合成したイベントでは、慣性も、ブラウザのスクロールや拡大も起きない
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
    // スクロールできていなければ、このテストは何も確かめていない
    expect(closed).not.toBe("土台の厚さ 2.6 mm を変更");
    expect(closed).not.toBe("土台の厚さ 1 mm を変更");
    await page.waitForTimeout(1000);
    await expect(opener).toHaveAccessibleName(closed ?? "");
  });
}

// 始めから終わりまで、少しずつ動かして離す
async function drag(page: Page, from: Point[], to: Point[]): Promise<void> {
  const cdp = await page.context().newCDPSession(page);
  const steps = 10;
  await touch(cdp, "touchStart", from);
  for (let i = 1; i <= steps; i++) {
    const points = from.map((p, n) => {
      const end = to[n] ?? p;
      return { x: p.x + ((end.x - p.x) * i) / steps, y: p.y + ((end.y - p.y) * i) / steps };
    });
    await touch(cdp, "touchMove", points);
  }
  await touch(cdp, "touchEnd", []);
  await cdp.detach();
}

async function middle(target: Locator): Promise<Point> {
  const box = await target.boundingBox();
  if (!box) {
    throw new Error("見えない");
  }
  return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
}

const pageMoves = (page: Page) =>
  page.evaluate(() => ({ scroll: window.scrollY, zoom: window.visualViewport?.scale }));

// 指の位置は 3D の中央から（px）。倍率は、触る前の土台の幅と高さに対するもの
const gestures = [
  {
    name: "1 本の指で横になぞると、横に回る",
    from: [{ x: -18, y: 0 }],
    to: [{ x: 18, y: 0 }],
    width: [1.2, 1.6],
    height: [1.1, 1.6],
  },
  {
    // ページの先頭では下になぞってもスクロールしないので、ページが動く不具合に気づけるよう上になぞる
    name: "1 本の指で上になぞると、真横から見る向きに近づく",
    from: [{ x: 0, y: 12 }],
    to: [{ x: 0, y: -12 }],
    width: [0.8, 1.2],
    height: [0.2, 0.7],
  },
  {
    name: "2 本の指を広げると、大きくなる",
    from: [
      { x: -60, y: 0 },
      { x: 60, y: 0 },
    ],
    to: [
      { x: -75, y: 0 },
      { x: 75, y: 0 },
    ],
    width: [1.15, 1.5],
    height: [1.15, 1.5],
  },
  {
    name: "2 本の指を狭めると、小さくなる",
    from: [
      { x: -80, y: 0 },
      { x: 80, y: 0 },
    ],
    to: [
      { x: -40, y: 0 },
      { x: 40, y: 0 },
    ],
    width: [0.35, 0.6],
    height: [0.35, 0.6],
  },
] as const;

for (const { name, from, to, width, height } of gestures) {
  test(`3D は、${name}。ページは動かない`, async ({ page }) => {
    await page.goto("/");
    await expectReady(page);
    const before = await showRed(page);
    await page.evaluate(() => {
      window.scrollTo(0, 0);
    });
    const center = await middle(preview(page));
    const at = (points: readonly Point[]) =>
      points.map(({ x, y }) => ({ x: center.x + x, y: center.y + y }));
    await drag(page, at(from), at(to));

    await expect
      .poll(async () => {
        const after = await redSize(page);
        const ratios = [
          [after.width / before.width, width],
          [after.height / before.height, height],
        ] as const;
        return ratios.map(([got, [min, max]]) => (got > min && got < max ? "ok" : got));
      })
      .toStrictEqual(["ok", "ok"]);
    expect(await pageMoves(page)).toStrictEqual({ scroll: 0, zoom: 1 });
  });
}

test("3D の外を上へなぞるとページがスクロールし、3D は上に残る", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  const from = await middle(page.getByRole("heading", { name: "画像" }));
  await drag(page, [from], [{ x: from.x, y: from.y - 200 }]);
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(100);
  await expect(preview(page)).toBeInViewport({ ratio: 0.99 });
});
