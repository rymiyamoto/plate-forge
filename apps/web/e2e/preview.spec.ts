import type { Page } from "@playwright/test";

import {
  defaultPlate,
  expect,
  expectReady,
  field,
  preview,
  previewName,
  staleNote,
  stalePreviewName,
  test,
  warningTexts,
} from "./support";
import type { Plate, fieldLabels } from "./support";

test("開くとコアが読み込まれ、既定の寸法の土台を描く", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  for (const [key, value] of [
    ["widthMm", "160"],
    ["heightMm", "160"],
    ["baseMm", "2.6"],
    ["raiseMm", "1.6"],
    ["layerMm", "0.2"],
    ["firstLayerMm", "0.2"],
  ] as const) {
    await expect(field(page, key)).toHaveValue(value);
  }
  await expect(page.getByRole("listitem")).toHaveCount(0);
  await expect(page.getByText("読み込み中")).toHaveCount(0);
});

test("寸法を変えると描き直す", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  const before = await preview(page).screenshot();
  await field(page, "widthMm").fill("60");
  await expect(preview(page)).toHaveAccessibleName(previewName({ ...defaultPlate, widthMm: 60 }));
  expect(await preview(page).screenshot()).not.toStrictEqual(before);
});

const sizeRadio = (page: Page, name: RegExp) => page.getByRole("radio", { name });

test("プレートの大きさを選ぶと横と縦が変わり、数字を直すと選択が外れる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await expect(sizeRadio(page, /^大 160 × 160 mm/u)).toBeChecked();
  for (const { name, mm } of [
    { name: /^小 100 × 100 mm/u, mm: 100 },
    { name: /^中 130 × 130 mm/u, mm: 130 },
    { name: /^大 160 × 160 mm/u, mm: 160 },
  ]) {
    await sizeRadio(page, name).check();
    await expect(field(page, "widthMm")).toHaveValue(String(mm));
    await expect(field(page, "heightMm")).toHaveValue(String(mm));
    await expectReady(page, { ...defaultPlate, widthMm: mm, heightMm: mm });
    await expect(page.getByRole("listitem")).toHaveCount(0);
  }

  const figure = (names: string) =>
    page.getByRole("img", { name: `${names}を同じ縮尺で並べた図`, exact: true });
  await expect(figure("プレート・CD・文庫本")).toBeVisible();
  await field(page, "widthMm").fill("");
  await expect(page.getByRole("radio", { checked: true })).toHaveCount(0);
  await expect(figure("CD・文庫本")).toBeVisible();
  // 矢印キーでも選べる
  await sizeRadio(page, /^小/u).focus();
  await page.keyboard.press("ArrowDown");
  await expect(sizeRadio(page, /^中/u)).toBeChecked();
  await expectReady(page, { ...defaultPlate, widthMm: 130, heightMm: 130 });
});

interface Row {
  name: string;
  key: keyof typeof fieldLabels;
  value: string;
  // 受け付けたときは形と警告、受け付けないときはコアのエラーの文
  want: { plate: Partial<Plate>; warnings: string[] } | { error: string };
}

// 範囲は packages/core/domain/params/params.go（寸法は 0.1〜1000 mm、盛り上げは 0 か 0.1〜1000 mm、
// ベッドは 180 mm、土台の推奨は 2.4〜3.0 mm、積層ピッチと初層は 0.05〜1 mm）
const rows: Row[] = [
  // 横（寸法の範囲とベッド）
  { name: "横が空欄", key: "widthMm", value: "", want: { error: "widthMm must be a number" } },
  {
    name: "横が 0",
    key: "widthMm",
    value: "0",
    want: { error: "widthMm must be between 0.1 and 1000 mm: 0" },
  },
  {
    name: "横が下限より小さい",
    key: "widthMm",
    value: "0.09",
    want: { error: "widthMm must be between 0.1 and 1000 mm: 0.09" },
  },
  {
    name: "横が下限",
    key: "widthMm",
    value: "0.1",
    want: { plate: { widthMm: 0.1 }, warnings: [] },
  },
  {
    name: "横が範囲の中",
    key: "widthMm",
    value: "120",
    want: { plate: { widthMm: 120 }, warnings: [] },
  },
  {
    name: "横がベッドちょうど",
    key: "widthMm",
    value: "180",
    want: { plate: { widthMm: 180 }, warnings: [] },
  },
  {
    name: "横がベッドをわずかに超える",
    key: "widthMm",
    value: "180.1",
    want: { plate: { widthMm: 180.1 }, warnings: [warningTexts.exceedsBed] },
  },
  {
    name: "横がベッドより大きい",
    key: "widthMm",
    value: "181",
    want: { plate: { widthMm: 181 }, warnings: [warningTexts.exceedsBed] },
  },
  {
    name: "横が上限",
    key: "widthMm",
    value: "1000",
    want: { plate: { widthMm: 1000 }, warnings: [warningTexts.exceedsBed] },
  },
  {
    name: "横が上限より大きい",
    key: "widthMm",
    value: "1000.1",
    want: { error: "widthMm must be between 0.1 and 1000 mm: 1000.1" },
  },
  // 縦（横と同じ範囲とベッド）
  { name: "縦が空欄", key: "heightMm", value: "", want: { error: "heightMm must be a number" } },
  {
    name: "縦が 0",
    key: "heightMm",
    value: "0",
    want: { error: "heightMm must be between 0.1 and 1000 mm: 0" },
  },
  {
    name: "縦が下限より小さい",
    key: "heightMm",
    value: "0.09",
    want: { error: "heightMm must be between 0.1 and 1000 mm: 0.09" },
  },
  {
    name: "縦が下限",
    key: "heightMm",
    value: "0.1",
    want: { plate: { heightMm: 0.1 }, warnings: [] },
  },
  {
    name: "縦が範囲の中",
    key: "heightMm",
    value: "50",
    want: { plate: { heightMm: 50 }, warnings: [] },
  },
  {
    name: "縦がベッドちょうど",
    key: "heightMm",
    value: "180",
    want: { plate: { heightMm: 180 }, warnings: [] },
  },
  {
    name: "縦がベッドをわずかに超える",
    key: "heightMm",
    value: "180.1",
    want: { plate: { heightMm: 180.1 }, warnings: [warningTexts.exceedsBed] },
  },
  {
    name: "縦がベッドより大きい",
    key: "heightMm",
    value: "181",
    want: { plate: { heightMm: 181 }, warnings: [warningTexts.exceedsBed] },
  },
  {
    name: "縦が上限",
    key: "heightMm",
    value: "1000",
    want: { plate: { heightMm: 1000 }, warnings: [warningTexts.exceedsBed] },
  },
  {
    name: "縦が上限より大きい",
    key: "heightMm",
    value: "1000.1",
    want: { error: "heightMm must be between 0.1 and 1000 mm: 1000.1" },
  },
  // 土台（寸法の範囲と推奨の範囲）
  {
    name: "土台が下限より小さい",
    key: "baseMm",
    value: "0.09",
    want: { error: "baseMm must be between 0.1 and 1000 mm: 0.09" },
  },
  {
    name: "土台が下限",
    key: "baseMm",
    value: "0.1",
    want: { plate: { baseMm: 0.1 }, warnings: [warningTexts.baseTooThin] },
  },
  {
    name: "土台が推奨より薄い",
    key: "baseMm",
    value: "2.3",
    want: { plate: { baseMm: 2.3 }, warnings: [warningTexts.baseTooThin] },
  },
  {
    name: "土台が推奨の下端",
    key: "baseMm",
    value: "2.4",
    want: { plate: { baseMm: 2.4 }, warnings: [] },
  },
  {
    name: "土台が推奨の中",
    key: "baseMm",
    value: "2.7",
    want: { plate: { baseMm: 2.7 }, warnings: [] },
  },
  {
    name: "土台が推奨の上端",
    key: "baseMm",
    value: "3",
    want: { plate: { baseMm: 3 }, warnings: [] },
  },
  {
    name: "土台が推奨より厚い",
    key: "baseMm",
    value: "3.1",
    want: { plate: { baseMm: 3.1 }, warnings: [warningTexts.baseTooThick] },
  },
  {
    name: "土台が上限",
    key: "baseMm",
    value: "1000",
    want: { plate: { baseMm: 1000 }, warnings: [warningTexts.baseTooThick] },
  },
  {
    name: "土台が上限より大きい",
    key: "baseMm",
    value: "1000.1",
    want: { error: "baseMm must be between 0.1 and 1000 mm: 1000.1" },
  },
  // 盛り上げ（0 か寸法の範囲。ロゴがないと形に出ない）
  { name: "盛り上げなし", key: "raiseMm", value: "0", want: { plate: {}, warnings: [] } },
  {
    name: "盛り上げが 0 と下限のあいだ",
    key: "raiseMm",
    value: "0.05",
    want: { error: "raiseMm must be 0 or between 0.1 and 1000 mm: 0.05" },
  },
  { name: "盛り上げが下限", key: "raiseMm", value: "0.1", want: { plate: {}, warnings: [] } },
  { name: "盛り上げが範囲の中", key: "raiseMm", value: "50", want: { plate: {}, warnings: [] } },
  { name: "盛り上げが上限", key: "raiseMm", value: "1000", want: { plate: {}, warnings: [] } },
  {
    name: "盛り上げが上限より大きい",
    key: "raiseMm",
    value: "1000.1",
    want: { error: "raiseMm must be 0 or between 0.1 and 1000 mm: 1000.1" },
  },
  // 積層ピッチと初層の高さ（0.05〜1 mm。ロゴがないと形にも警告にも出ない）
  {
    name: "積層ピッチが空欄",
    key: "layerMm",
    value: "",
    want: { error: "layerMm must be a number" },
  },
  {
    name: "積層ピッチが下限より小さい",
    key: "layerMm",
    value: "0.04",
    want: { error: "layerMm must be between 0.05 and 1 mm: 0.04" },
  },
  { name: "積層ピッチが下限", key: "layerMm", value: "0.05", want: { plate: {}, warnings: [] } },
  {
    name: "積層ピッチが範囲の中",
    key: "layerMm",
    value: "0.28",
    want: { plate: {}, warnings: [] },
  },
  { name: "積層ピッチが上限", key: "layerMm", value: "1", want: { plate: {}, warnings: [] } },
  {
    name: "積層ピッチが上限より大きい",
    key: "layerMm",
    value: "1.01",
    want: { error: "layerMm must be between 0.05 and 1 mm: 1.01" },
  },
  {
    name: "初層が空欄",
    key: "firstLayerMm",
    value: "",
    want: { error: "firstLayerMm must be a number" },
  },
  {
    name: "初層が下限より小さい",
    key: "firstLayerMm",
    value: "0.04",
    want: { error: "firstLayerMm must be between 0.05 and 1 mm: 0.04" },
  },
  { name: "初層が下限", key: "firstLayerMm", value: "0.05", want: { plate: {}, warnings: [] } },
  { name: "初層が範囲の中", key: "firstLayerMm", value: "0.28", want: { plate: {}, warnings: [] } },
  { name: "初層が上限", key: "firstLayerMm", value: "1", want: { plate: {}, warnings: [] } },
  {
    name: "初層が上限より大きい",
    key: "firstLayerMm",
    value: "1.01",
    want: { error: "firstLayerMm must be between 0.05 and 1 mm: 1.01" },
  },
];

for (const { name, key, value, want } of rows) {
  test(`入力の検査: ${name}${value === "" ? "" : `（${value}）`}`, async ({ page }) => {
    await page.goto("/");
    await expectReady(page);
    // 結果が既定と変わらない行でも応答を待てるよう、どの欄でも受け付けない値で先にエラーを出しておく
    await field(page, key).fill("-1");
    await expect(page.getByRole("alert")).toContainText(`${key} must be`);
    await expect(page.getByText(staleNote)).toBeVisible();
    await expect(preview(page)).toHaveAccessibleName(stalePreviewName(defaultPlate));

    await field(page, key).fill(value);
    if ("error" in want) {
      await expect(page.getByRole("alert")).toContainText(
        `generate: invalid params: ${want.error}`,
      );
      await expect(page.getByText(staleNote)).toBeVisible();
      await expect(preview(page)).toHaveAccessibleName(stalePreviewName(defaultPlate));
      await expect(page.getByRole("listitem")).toHaveCount(0);
      // 入力の誤りは同じ入力で再試行しても変わらないので、再試行を出さない
      await expect(page.getByRole("button", { name: "再試行" })).toHaveCount(0);
      return;
    }
    await expectReady(page, { ...defaultPlate, ...want.plate });
    await expect(page.getByText(staleNote)).toHaveCount(0);
    await expect(page.getByRole("listitem")).toHaveText(want.warnings);
  });
}

test("受け付けない値を正しい値に戻すと、エラーが消えて描き直す", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  const widthError = "widthMm must be between 0.1 and 1000 mm: 0";
  await field(page, "widthMm").fill("0");
  await expect(page.getByRole("alert")).toContainText(widthError);
  await field(page, "heightMm").fill("50");
  await expect(page.getByRole("alert")).toContainText(widthError);
  await expect(page.getByText(staleNote)).toBeVisible();
  await expect(preview(page)).toHaveAccessibleName(stalePreviewName(defaultPlate));
  await field(page, "widthMm").fill("120");
  await expectReady(page, { ...defaultPlate, widthMm: 120, heightMm: 50 });
  await expect(page.getByText(staleNote)).toHaveCount(0);
});

test("警告の出ていた結果が古くなったら、警告も消す", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await field(page, "widthMm").fill("181");
  await expectReady(page, { ...defaultPlate, widthMm: 181 });
  await expect(page.getByRole("listitem")).toHaveText([warningTexts.exceedsBed]);
  await field(page, "heightMm").fill("0");
  await expect(page.getByRole("alert")).toContainText(
    "heightMm must be between 0.1 and 1000 mm: 0",
  );
  await expect(preview(page)).toHaveAccessibleName(
    stalePreviewName({ ...defaultPlate, widthMm: 181 }),
  );
  await expect(page.getByRole("listitem")).toHaveCount(0);
});
