import { chooseLogo, expect, expectReady, goodSvg, openFields, test } from "./support";

// Windows のように、いつも出て幅を取るスクロールバーにする。Playwright は既定で隠す
test.use({ launchOptions: { ignoreDefaultArgs: ["--hide-scrollbars"] } });

test("スクロールバーが幅を取っても、左の欄から何もはみ出さない", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  // CSP に掛からないよう、style 要素を足さずに当てる
  await page.evaluate(async () => {
    const sheet = new CSSStyleSheet();
    await sheet.replace("::-webkit-scrollbar { width: 15px }");
    document.adoptedStyleSheets.push(sheet);
  });
  const side = page.getByRole("complementary", { name: "プレートの設定" });
  // 欄の中の、右の余白（20px）より右に出ている要素
  const overflowing = () =>
    side.evaluate((el) => {
      const right = el.getBoundingClientRect().left + el.clientWidth - 20;
      return [...el.querySelectorAll("label, button, button span, i, input, textarea")]
        .filter((e) => e.getBoundingClientRect().right > right + 0.5)
        .map(
          (e) => `${e.tagName} ${e.textContent?.trim()} ${e.getBoundingClientRect().right - right}`,
        );
    });

  await openFields(page);
  // 縦に収まると、スクロールバーが出ない
  expect(await side.evaluate((el) => (el as HTMLElement).offsetWidth - el.clientWidth)).toBe(16);
  expect(await overflowing()).toStrictEqual([]);
  await chooseLogo(page, "logo.svg", goodSvg);
  await expect(page.getByRole("button", { name: "画像を削除" })).toBeVisible();
  expect(await overflowing()).toStrictEqual([]);
});
