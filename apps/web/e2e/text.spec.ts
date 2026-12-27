import type { Page, Route } from "@playwright/test";

import {
  button,
  download,
  expectRanges,
  failFirstExport,
  gcode,
  line,
  pickPrinter,
  read3mf,
  readStl,
} from "./files";
import {
  chooseLogo,
  enter,
  expect,
  expectReady,
  field,
  goodSvg,
  mediumPlate,
  openFields,
  pick,
  preview,
  previewName,
  test,
  warningTexts,
  warnings,
} from "./support";

const fonts = [
  { label: "M PLUS Rounded 1c", url: "/fonts/MPLUSRounded1c-Bold-1.060.ttf" },
  { label: "Zen Maru Gothic", url: "/fonts/ZenMaruGothic-Bold-1.001.ttf" },
  { label: "Noto Sans JP", url: "/fonts/NotoSansJP-Bold-2.004.otf" },
];
const sample = "あいう漢字ABC";
const loading = "フォントを読み込んでいます…";

const editor = (page: Page) => page.getByRole("textbox", { name: "文字", exact: true });
const fontSelect = (page: Page) => page.getByRole("combobox", { name: "フォント" });
const size = (page: Page) => page.getByRole("spinbutton", { name: "文字の大きさ (mm)" });

// 寸法は字形で決まるので、厚さだけを見る
const withText = /文字・フィラメント 2: [\d.]+ × [\d.]+ × 1\.6 mm）$/u;

function recordFonts(page: Page): string[] {
  const urls: string[] = [];
  page.on("request", (r) => {
    const { pathname } = new URL(r.url());
    if (/^\/fonts\/.*\.(?:ttf|otf)$/u.test(pathname)) {
      urls.push(pathname);
    }
  });
  return urls;
}

async function expectBlocked(page: Page) {
  for (const format of ["3mf", "stl"] as const) {
    await pickPrinter(page, format);
    await expect(button(page, format)).toHaveAttribute("aria-disabled", "true");
  }
  await expect(line(page)).toHaveCount(0);
}

async function expectSavable(page: Page) {
  await pickPrinter(page, "stl");
  await expect(button(page, "stl")).toHaveAttribute("aria-disabled", "false");
}

test("文字だけのプレートを、STL と 3MF で保存する", async ({ page }) => {
  const requested = recordFonts(page);
  await page.goto("/");
  // STL と 3MF で大きさをそろえる
  await pick(page, "サイズ", "中");
  await expectReady(page, mediumPlate);
  // 文字がなければ、フォントと大きさは出ない
  await expect(size(page)).toHaveCount(0);
  await expect(fontSelect(page)).toHaveCount(0);
  expect(requested).toStrictEqual([]);

  await editor(page).fill(`${sample}\n2 行目`);
  await expect(preview(page)).toHaveAccessibleName(withText);
  await enter(size(page), "9");
  await expectSavable(page);
  await expect(warnings(page)).toHaveCount(0);
  await expect(line(page)).toHaveText(gcode("2.7", "2.9"));
  expect(requested).toStrictEqual([fonts[0]?.url]);

  const stl = await download(page, "stl");
  expect(stl.name).toBe("plate.stl");
  const { facets, ranges } = readStl(stl.data);
  expect(facets).toBeGreaterThan(1000);
  expectRanges(ranges, [
    [-65, 65],
    [-65, 65],
    [0, 4.2],
  ]);
  const threemf = await download(page, "3mf");
  expect(threemf.name).toBe("plate.3mf");
  expect(read3mf(threemf.data)).toStrictEqual({ facets: [12, facets - 12], extruders: ["1", "2"] });
  await expect(page.getByRole("alert")).toHaveCount(0);

  await editor(page).fill("");
  await expect(preview(page)).toHaveAccessibleName(previewName(mediumPlate));
});

test("ロゴと文字は同じフィラメントで、部品を分けて保存する", async ({ page }) => {
  await page.goto("/");
  await pick(page, "サイズ", "中");
  await chooseLogo(page, "ring.svg", goodSvg);
  await editor(page).fill(sample);
  await expect(preview(page)).toHaveAccessibleName(
    /ロゴ・フィラメント 2: .*、文字・フィラメント 2: /u,
  );
  await expect(line(page)).toHaveText(gcode("2.7", "2.9"));
  const threemf = await download(page, "3mf");
  expect(threemf.name).toBe("ring.3mf");
  const { facets, extruders } = read3mf(threemf.data);
  expect(extruders).toStrictEqual(["1", "2", "2"]);
  const stl = await download(page, "stl");
  expect(readStl(stl.data).facets).toBe(facets.reduce((sum, n) => sum + n, 0));
});

test("3 本のフォントは、どれも漢字まで読めて字形が違い、選んだときに 1 度だけ取りに行く", async ({
  page,
}) => {
  const requested = recordFonts(page);
  await page.goto("/");
  await editor(page).fill(sample);
  const counts = new Map<string, number>();
  for (const { label } of [...fonts, ...fonts]) {
    // 中の input は選んだ名前の下に隠れているので、枠を押す
    await page.locator(".el-select").click();
    await page.getByRole("option", { name: label, exact: true }).click();
    await expect(preview(page)).toHaveAccessibleName(withText);
    await expectSavable(page);
    // 字形のない文字の警告もない
    await expect(warnings(page)).toHaveCount(0);
    await expect(page.getByRole("alert")).toHaveCount(0);
    const { data } = await download(page, "stl");
    const { facets } = readStl(data);
    expect(counts.get(label) ?? facets).toBe(facets);
    counts.set(label, facets);
  }
  expect(new Set(counts.values()).size).toBe(fonts.length);
  expect(requested).toStrictEqual(fonts.map(({ url }) => url));
});

test("ライセンスの文を開ける", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "ヘルプ", exact: true }).click();
  for (const { label } of fonts) {
    const href = await page
      .getByRole("link", { name: `${label} のライセンス` })
      .getAttribute("href");
    const res = await page.request.get(href ?? "");
    expect(await res.text()).toContain("SIL OPEN FONT LICENSE Version 1.1");
  }
});

const failures = [
  {
    name: "途中で切れたもの",
    response: { status: 200, contentType: "font/ttf", body: Buffer.from([0, 1, 0, 0]) },
    reason: /4 バイトで切れています/u,
  },
  {
    // SPA のフォールバック。長いキャッシュが付いて残る
    name: "代わりの index.html",
    response: {
      status: 200,
      contentType: "text/html",
      headers: { "Cache-Control": "public, max-age=31536000, immutable" },
      body: "<!doctype html><html></html>",
    },
    reason: /フォントではないものが返りました/u,
  },
];

for (const { name, response, reason } of failures) {
  test(`フォントの取得の失敗: ${name}なら保存を止め、文字を消すか再試行すると戻る`, async ({
    page,
    expectedErrors,
  }) => {
    expectedErrors.push(reason);
    await page.route("**/fonts/*.ttf", (route) => route.fulfill(response));
    await page.goto("/");
    await chooseLogo(page, "ring.svg", goodSvg);
    await expect(line(page)).toBeVisible();
    await editor(page).fill(sample);
    const alert = page.getByRole("alert");
    const failed = "M PLUS Rounded 1c を読み込めませんでした";
    await expect(alert).toContainText(failed);
    await expect(alert).not.toContainText(reason);
    await expectBlocked(page);

    await editor(page).fill("");
    await expect(alert).toHaveCount(0);
    await expectSavable(page);
    await expect(line(page)).toBeVisible();

    await editor(page).fill(sample);
    await expect(alert).toContainText(failed);
    await page.unroute("**/fonts/*.ttf");
    await page.getByRole("button", { name: "再試行" }).click();
    await expect(preview(page)).toHaveAccessibleName(withText);
    await expect(alert).toHaveCount(0);
    await expectSavable(page);
  });
}

test("フォントが届くまでは、読み込み中と出して保存を止める", async ({ page }) => {
  const held: Route[] = [];
  await page.route("**/fonts/*.ttf", (route) => {
    held.push(route);
  });
  await page.goto("/");
  await expectReady(page);
  await editor(page).fill(sample);
  await expect(page.getByText(loading)).toBeVisible();
  await expect.poll(() => held.length).toBe(1);
  await expectBlocked(page);
  await Promise.all(held.map((route) => route.continue()));
  await expect(preview(page)).toHaveAccessibleName(withText);
  await expect(page.getByText(loading)).toHaveCount(0);
  await expectSavable(page);
});

test("書き出し中にコアが落ちても、作り直したコアにフォントを渡し直す", async ({
  page,
  expectedErrors,
}) => {
  expectedErrors.push(/e2e で起こした障害/u);
  let loads = 0;
  await page.route("**/wasm/wasm_exec.js", async (route) => {
    const res = await route.fetch();
    const script = loads++ === 0 ? failFirstExport : "";
    await route.fulfill({ response: res, body: (await res.text()) + script });
  });
  const requested = recordFonts(page);
  await page.goto("/");
  await editor(page).fill(sample);
  await expect(preview(page)).toHaveAccessibleName(withText);
  await button(page, "stl").click();
  await expect(page.getByRole("alert")).toContainText("ファイルを書き出せませんでした");
  const { data } = await download(page, "stl");
  expect(readStl(data).facets).toBeGreaterThan(1000);
  expect(loads).toBe(2);
  expect(requested).toHaveLength(1);
});

test("異体字の指定は、普通の字形で盛り上げて知らせる", async ({ page }) => {
  await page.goto("/");
  await editor(page).fill("葛城");
  await expect(preview(page)).toHaveAccessibleName(withText);
  await expectSavable(page);
  const plain = await download(page, "stl");
  await editor(page).fill("葛\u{E0100}城");
  await expect(warnings(page)).toHaveText([/^異体字の指定は反映できない/u]);
  await expectSavable(page);
  const varied = await download(page, "stl");
  expect(varied.data.equals(plain.data)).toBe(true);
});

test("刷れない文字と大きさ、長すぎる文字を知らせる", async ({ page }) => {
  await page.goto("/");
  await editor(page).fill("漢字😀");
  await expect(warnings(page)).toHaveText([/^選択したフォントにない文字は除外しました/u]);
  await editor(page).fill("漢字");
  await expect(warnings(page)).toHaveCount(0);
  // コアは縮めた後の大きさで見るので、画面の下限の 6 mm でも、入りきらなければ警告が出る
  for (const { mm, want } of [
    { mm: "6", want: [] },
    { mm: "60", want: [] },
  ]) {
    await enter(size(page), mm);
    await expect(warnings(page)).toHaveText(want);
  }
  for (const mm of ["5", "61"]) {
    await size(page).fill(mm);
    await expect(page.getByText("6〜60 mm で入力してください")).toBeVisible();
  }
  await enter(size(page), "60");
  await editor(page).fill("漢字漢字");
  await expect(warnings(page)).toHaveText([/文字を縮小しました/u]);
  await openFields(page);
  await enter(field(page, "raiseMm"), "0");
  await expect(warnings(page)).toHaveText([/文字を縮小しました/u, warningTexts.notRaised]);

  await editor(page).fill("字".repeat(201));
  await expect(page.getByRole("alert")).toHaveText(/200 文字以内/u);
  await editor(page).fill("字".repeat(200));
  await expect(page.getByRole("alert")).toHaveCount(0);
});
