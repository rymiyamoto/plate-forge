import { defaultPlate, enter, expect, expectReady, field, openFields, test } from "./support";

// 範囲は src/model/plateRange.ts。項目ごとの細かい境目は test/input/readNumber.test.ts で見る
const rows = [
  { key: "widthMm", under: "19", min: "20", max: "180", over: "181", range: "20〜180" },
  { key: "heightMm", under: "19", min: "20", max: "180", over: "181", range: "20〜180" },
  { key: "baseMm", under: "0.9", min: "1.0", max: "6.0", over: "6.1", range: "1〜6" },
] as const;

for (const { key, under, min, max, over, range } of rows) {
  test(`入力の検査: ${key} は ${range} mm だけを受け付け、ほかは理由を出して元に戻す`, async ({
    page,
  }) => {
    await page.goto("/");
    await expectReady(page);
    await openFields(page);
    const input = field(page, key);
    for (const { good, bad } of [
      { good: min, bad: under },
      { good: max, bad: over },
    ]) {
      const want = { ...defaultPlate, [key]: Number(good) };
      await enter(input, good);
      await expectReady(page, want);
      for (const { typed, problem } of [
        { typed: bad, problem: `${range} mm で入力してください` },
        { typed: "", problem: "数字を入力してください" },
        { typed: "abc", problem: "数字だけを入力してください" },
      ]) {
        await input.fill(typed);
        await expect(input).toHaveAccessibleDescription(problem);
        await expect(page.getByText(problem)).toBeVisible();
      }
      await input.blur();
      await expect(input).toHaveValue(good);
      await expect(input).toHaveAccessibleDescription("");
      await expectReady(page, want);
    }
  });
}

test("1 文字ずつ打っても、途中の桁を値にしない", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await openFields(page);
  for (const { key, typed, problem, kept } of [
    { key: "widthMm", typed: "200", problem: "20〜180 mm で入力してください", kept: "160" },
    { key: "baseMm", typed: "65", problem: "1〜6 mm で入力してください", kept: "2.6" },
    { key: "baseMm", typed: "3.05", problem: "小数点以下は 1 桁までです", kept: "2.6" },
  ] as const) {
    const input = field(page, key);
    await input.click();
    await input.pressSequentially(typed);
    await expect(input).toHaveAccessibleDescription(problem);
    // Enter では、打った文字と理由を残す
    await input.press("Enter");
    await expect(input).toHaveValue(typed);
    await expect(input).toHaveAccessibleDescription(problem);
    await input.blur();
    await expect(input).toHaveValue(kept);
    await expectReady(page);
  }
  const width = field(page, "widthMm");
  await width.click();
  await width.pressSequentially("120");
  await expectReady(page);
  await width.blur();
  await expectReady(page, { ...defaultPlate, widthMm: 120 });
});

test("全角で打っても受け付ける", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await openFields(page);
  await enter(field(page, "baseMm"), "２．８");
  await expectReady(page, { ...defaultPlate, baseMm: 2.8 });
});
