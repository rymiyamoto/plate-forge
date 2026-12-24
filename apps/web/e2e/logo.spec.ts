import type { Page } from "@playwright/test";

import {
  defaultPlate,
  expect,
  expectReady,
  field,
  preview,
  staleNote,
  stalePreviewName,
  test,
  warningTexts,
} from "./support";

// 円弧とベジェの輪郭に、丸い穴と曲がった穴が 1 つずつ。外側は 160 × 80 なので、
// 既定のプレート（余白を除いて 150 × 80 mm）では 150 × 75 mm になる
const shape = `<path fill="#2b6cb0" fill-rule="evenodd" d="M60 10A40 40 0 0 0 60 90H140A40 40 0 0 0 140 10Z
  M60 30A20 20 0 0 1 60 70A20 20 0 0 1 60 30Z M100 60C115 20 135 80 155 40C160 75 120 85 100 60Z"/>`;
const wrap = (body: string) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100">\n${body}\n</svg>`;
const goodSvg = wrap(shape);
const logoSize = "150 × 75 × 1.6";
const noLogo = "選んでいません（土台だけ）";

const chooseButton = (page: Page) => page.getByRole("button", { name: "ファイルを選ぶ" });
const logoStatus = (page: Page) => page.getByRole("status");

async function chooseLogo(page: Page, name: string, svg: string | Buffer) {
  const opened = page.waitForEvent("filechooser");
  // キーボードだけでも選べる
  await chooseButton(page).press("Enter");
  const chooser = await opened;
  await chooser.setFiles({ name, mimeType: "image/svg+xml", buffer: Buffer.from(svg) });
}

test("SVG を選ぶとロゴが 2 つ目の部品になり、寸法を変えても残り、外すと土台だけに戻る", async ({
  page,
}) => {
  await page.goto("/");
  await expectReady(page);
  await expect(logoStatus(page)).toHaveText(noLogo);
  const plain = await preview(page).screenshot();

  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  await expect(logoStatus(page)).toHaveText("ring.svg");
  await expect(page.getByRole("listitem")).toHaveCount(0);
  expect(await preview(page).screenshot()).not.toStrictEqual(plain);

  // 余白は短い辺の 1 割ずつなので、幅 100 mm では 80 × 80 mm に収まる 80 × 40 mm
  await field(page, "widthMm").fill("100");
  await expectReady(page, { ...defaultPlate, widthMm: 100 }, "80 × 40 × 1.6");
  await field(page, "raiseMm").fill("2");
  await expectReady(page, { ...defaultPlate, widthMm: 100 }, "80 × 40 × 2");
  await field(page, "raiseMm").fill("1.6");
  await field(page, "widthMm").fill("170");
  await expectReady(page, defaultPlate, logoSize);

  await page.getByRole("button", { name: "ロゴを外す" }).click();
  await expectReady(page);
  await expect(logoStatus(page)).toHaveText(noLogo);
  await expect(page.getByRole("button", { name: "ロゴを外す" })).toHaveCount(0);
  await expect(chooseButton(page)).toBeFocused();
  // 視点を戻していないので、選ぶ前と同じ絵になる
  expect(await preview(page).screenshot()).toStrictEqual(plain);
});

test("壊れた SVG は理由と場所を示し、同じ名前の直した SVG を選ぶと戻る", async ({ page }) => {
  await page.goto("/");
  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);

  await chooseLogo(page, "ring.svg", goodSvg.replace("</svg>", ""));
  const alert = page.getByRole("alert");
  await expect(alert).toHaveText(
    "SVG を読めませんでした。ファイルが壊れているか、途中で切れています。書き出し直してください（詳細: line 4: <svg> is not closed）",
  );
  await expect(page.getByText(staleNote)).toBeVisible();
  await expect(preview(page)).toHaveAccessibleName(stalePreviewName(defaultPlate, logoSize));

  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  await expect(page.getByText(staleNote)).toHaveCount(0);

  await chooseLogo(page, "photo.svg", "\u0089PNG");
  await expect(alert).toContainText("SVG ではないファイルのようです");
  await page.getByRole("button", { name: "ロゴを外す" }).click();
  await expectReady(page);
});

test("線だけの図形は省いたことを知らせ、残りの形でロゴを作る", async ({ page }) => {
  await page.goto("/");
  const line = `<path fill="none" stroke="#000" d="M0 0L200 100"/>`;
  await chooseLogo(page, "line.svg", wrap(shape + line));
  await expectReady(page, defaultPlate, logoSize);
  await expect(page.getByRole("listitem")).toHaveText([warningTexts.strokeOnly]);
});

test("白い背景は盛り上げず、警告も出さずに、残りの形でロゴを作る", async ({ page }) => {
  await page.goto("/");
  const background = `<rect width="200" height="100" fill="white"/>`;
  await chooseLogo(page, "background.svg", wrap(background + shape));
  await expectReady(page, defaultPlate, logoSize);
  await expect(page.getByRole("listitem")).toHaveCount(0);
});

// 上限は packages/core/adapter/svg の 10 MiB。上限ちょうどはコアも受け付ける
const maxBytes = 10 * 1024 * 1024;

for (const { name, size, error } of [
  { name: "上限ちょうどは読む", size: maxBytes, error: undefined },
  { name: "上限を 1 バイト超えると断る", size: maxBytes + 1, error: "big.svg は大きすぎます" },
  { name: "空のファイルは断る", size: 0, error: "big.svg は空のファイルです" },
]) {
  test(`ファイルの大きさ: ${name}`, async ({ page }) => {
    await page.goto("/");
    await expectReady(page);
    await chooseLogo(page, "big.svg", goodSvg.padEnd(size, " ").slice(0, size));
    if (error === undefined) {
      await expectReady(page, defaultPlate, logoSize);
      return;
    }
    await expect(page.getByRole("alert")).toContainText(error);
    await expect(logoStatus(page)).toHaveText(noLogo);
    await expect(page.getByText(staleNote)).toHaveCount(0);
  });
}

test("画面とコアに入るソフトウェアの著作権表示を開ける", async ({ page }) => {
  await page.goto("/");
  const opened = page.waitForEvent("popup");
  await page.getByRole("link", { name: "使っているソフトウェアのライセンス" }).click();
  const licenses = await opened;
  for (const text of ["Yuxi (Evan) You", "© 2010-2026 three.js authors", "The TinyGo Authors"]) {
    await expect(licenses.getByText(text)).toBeVisible();
  }
});
