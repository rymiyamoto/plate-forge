import type { Page } from "@playwright/test";

import { download, expectRanges, read3mf, readStl } from "./files";
import { done, list, openSheet, sheet, showRed, test } from "./phone";
import {
  chooseLogo,
  defaultPlate,
  expect,
  expectReady,
  expectStill,
  goodSvg,
  logoSize,
  pick,
  preview,
  warnings,
} from "./support";

// 横にはみ出すと、ページが横に動くか、縮んで表示される
async function expectFits(page: Page): Promise<void> {
  const width = page.viewportSize()?.width;
  await expect
    .poll(() =>
      page.evaluate(() => [document.documentElement.scrollWidth, Math.round(window.innerWidth)]),
    )
    .toStrictEqual([width, width]);
}

test("指だけで、ロゴと文字を入れて寸法を変え、STL と 3MF を保存できる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await expectFits(page);

  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  const editor = page.getByRole("textbox", { name: "文字", exact: true });
  await editor.tap();
  await expect(editor).toBeFocused();
  await page.keyboard.insertText("あいう");
  await expect(preview(page)).toHaveAccessibleName(/、ロゴ・.*、文字・フィラメント 2: /u);
  await expectFits(page);

  await pick(page, "サイズ", "中");
  await page.getByRole("button", { name: "厚さ (mm)" }).tap();
  await openSheet(page, "土台の厚さ");
  await list(page).getByRole("option", { name: "2.8", exact: true }).tap();
  await done(page).tap();
  await expect(sheet(page)).toBeHidden();
  await expect(preview(page)).toHaveAccessibleName(
    /（土台・フィラメント 1: 130 × 130 × 2\.8 mm、/u,
  );
  await expectFits(page);

  const stl = await download(page, "stl");
  expect(stl.name).toBe("ring.stl");
  const { facets, ranges } = readStl(stl.data);
  expectRanges(ranges, [
    [-65, 65],
    [-65, 65],
    [0, 4.4],
  ]);
  const threemf = await download(page, "3mf");
  expect(threemf.name).toBe("ring.3mf");
  const parts = read3mf(threemf.data);
  // 土台・ロゴ・文字
  expect(parts.extruders).toStrictEqual(["1", "2", "2"]);
  expect(parts.facets[0]).toBe(12);
  expect(parts.facets.reduce((sum, n) => sum + n, 0)).toBe(facets);
  await expect(warnings(page)).toHaveCount(0);
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expectFits(page);
});

test("指で選んだ色が、3D に反映される", async ({ page, browserName, expectedErrors }) => {
  if (browserName === "webkit") {
    // Playwright は WebKit の画面を撮る前に style 要素を差し込み（1.66）、CSP に止められる
    expectedErrors.push(/^Refused to apply a stylesheet/u, /^CSP: style-src-elem inline @/u);
  }
  await page.goto("/");
  await expectReady(page);
  const { width } = await showRed(page);
  expect(width).toBeLessThan(page.viewportSize()?.width ?? 0);
});

test("指でヘルプを開いて読み、閉じられる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("button", { name: "ヘルプ", exact: true }).tap();
  const help = page.getByRole("dialog", { name: "ヘルプ" });
  await expect(help).toBeInViewport({ ratio: 1 });
  await expectFits(page);
  await help.getByText("スタンドの印刷方法", { exact: true }).tap();
  await expect(help.getByText("使うときは、傾斜の短い側を手前にして置く")).toBeInViewport();
  await help.getByRole("button", { name: "閉じる" }).tap();
  await expect(help).toBeHidden();
  await expectFits(page);
});

// 項目を押し、開閉が終わるまでに高さが途中の値になった項目と、その値（全体の高さに対する割合）を返す。
// 動きは始まったその場で半分の所に止め、測ってから終わらせるので、コマ落ちに左右されない
function heightsBetween(page: Page, title: string): Promise<Record<string, number[]>> {
  return page.evaluate(async (pressed) => {
    const items = [...document.querySelectorAll(".help-drawer .el-collapse-item")].map((item) => {
      const head = item.querySelector<HTMLElement>("[role=button]");
      const body = item.querySelector<HTMLElement>("[role=region]");
      if (!head || !body) {
        throw new Error("項目の見出しか中身が無い");
      }
      return { title: head.textContent, head, body };
    });
    const found: Record<string, number[]> = {};
    const deadline = performance.now() + 10_000;
    items.find((i) => i.title === pressed)?.head.click();
    // Vue は次の microtask で画面に反映し、Element Plus は開く動きをその中で頼んだ rAF で始める。
    // 反映を待ってから rAF を頼むと、同じコマの中で動きの直後に測れる
    await Promise.resolve();
    do {
      if (performance.now() > deadline) {
        throw new Error("開閉が終わらない");
      }
      for (const { title: name, body } of items) {
        const moves = body.getAnimations();
        for (const move of moves) {
          move.pause();
          move.currentTime = Number(move.effect?.getComputedTiming().duration) / 2;
        }
        const ratio = body.getBoundingClientRect().height / body.scrollHeight;
        if (ratio > 0 && ratio < 1) {
          (found[name] ??= []).push(Math.round(ratio * 10) / 10);
        }
        for (const move of moves) {
          move.finish();
        }
      }
      const next = Promise.withResolvers();
      requestAnimationFrame(next.resolve);
      await next.promise;
      // Element Plus は、開閉のあいだだけ max-height を直に付ける
    } while (items.some(({ body }) => body.style.maxHeight !== ""));
    return found;
  }, title);
}

for (const { name, reducedMotion, between } of [
  { name: "ヘルプの項目は、高さを滑らかに変えて開閉する", reducedMotion: null, between: [0.5] },
  {
    name: "動きを減らす設定なら、ヘルプの項目は一度に開閉する",
    reducedMotion: "reduce",
    between: undefined,
  },
] as const) {
  test(name, async ({ page }) => {
    await page.emulateMedia({ reducedMotion });
    await page.goto("/");
    await expectReady(page);
    await page.getByRole("button", { name: "ヘルプ", exact: true }).tap();
    const help = page.getByRole("dialog", { name: "ヘルプ" });
    await expect(help).toBeInViewport({ ratio: 1 });
    const [about, stand] = ["このツールについて", "スタンドの印刷方法"];
    for (const { moved, opened } of [
      { moved: [stand, about], opened: [stand] },
      { moved: [stand], opened: [] },
    ]) {
      await expectStill(page);
      expect(await heightsBetween(page, stand)).toStrictEqual(
        between ? Object.fromEntries(moved.map((title) => [title, between])) : {},
      );
      await expect(help.getByRole("button", { expanded: true })).toHaveText(opened);
      await expect(help.getByRole("region")).toHaveCount(opened.length);
    }
  });
}

test("指で明暗を切り替えられる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  const scheme = page.getByRole("switch", { name: "ダークモード" });
  // 色は src/style.css の変数の値
  for (const { checked, color } of [
    { checked: true, color: "rgb(15, 19, 24)" },
    { checked: false, color: "rgb(233, 237, 242)" },
  ]) {
    await scheme.tap();
    await expect(scheme).toBeChecked({ checked });
    await expect(page.locator("html")).toHaveCSS("background-color", color);
    await expectReady(page);
  }
});
