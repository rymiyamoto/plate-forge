import {
  chooseLogo,
  defaultPlate,
  enter,
  expect,
  expectReady,
  expectStill,
  field,
  goodSvg,
  logoSize,
  openFields,
  option,
  pick,
  preview,
  previewName,
  stillPreview,
  test,
  warningTexts,
  warnings,
} from "./support";

test("開くとコアが読み込まれ、既定の寸法の土台を描く", async ({ page }) => {
  const response = await page.goto("/");
  // 違反が 0 件なのは、配信が CSP を付けているときだけ意味がある
  expect(response?.headers()["content-security-policy"]).toContain("style-src 'self';");
  await expectReady(page);
  await openFields(page);
  for (const [key, value] of [
    ["widthMm", "160"],
    ["heightMm", "160"],
    ["baseMm", "2.6"],
    ["raiseMm", "1.6"],
    ["layerMm", "0.20"],
    ["firstLayerMm", "0.20"],
  ] as const) {
    await expect(field(page, key)).toHaveValue(value);
  }
  await expect(warnings(page)).toHaveCount(0);
  await expect(page.getByText("準備しています")).toHaveCount(0);
});

test("寸法を変えると描き直す", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await openFields(page);
  const before = await stillPreview(page);
  await enter(field(page, "widthMm"), "60");
  await expect(preview(page)).toHaveAccessibleName(previewName({ ...defaultPlate, widthMm: 60 }));
  const after = await stillPreview(page);
  expect(after.equals(before)).toBe(false);
});

test("サイズを選ぶと横と縦が変わり、自由にすると今の寸法から直せる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await expect(option(page, "サイズ", "大")).toBeChecked();
  for (const { label, mm } of [
    { label: "小", mm: 100 },
    { label: "大", mm: 160 },
    { label: "中", mm: 130 },
  ]) {
    await pick(page, "サイズ", label);
    await expectReady(page, { ...defaultPlate, widthMm: mm, heightMm: mm });
    await expect(page.getByText(`横 ${mm} × 縦 ${mm} mm`)).toBeVisible();
    await expect(field(page, "widthMm")).toHaveCount(0);
  }
  await pick(page, "サイズ", "自由");
  await expect(field(page, "widthMm")).toHaveValue("130");
  await enter(field(page, "widthMm"), "160");
  await enter(field(page, "heightMm"), "160");
  await expectReady(page);
  // 大と同じ寸法でも、自由のまま
  await expect(option(page, "サイズ", "自由")).toBeChecked();

  // 矢印キーでも選べる
  await option(page, "サイズ", "自由").focus();
  await page.keyboard.press("ArrowLeft");
  await expect(option(page, "サイズ", "大")).toBeChecked();
});

test("3D の色を選んでも、形と視点は変わらない", async ({ page }) => {
  await page.goto("/");
  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  const before = await stillPreview(page);
  const raised = page.getByRole("radiogroup", { name: "ロゴ・文字の色" });
  await raised.getByRole("radio", { name: "赤" }).press("Space");
  const red = await stillPreview(page);
  expect(red.equals(before)).toBe(false);
  await raised.getByRole("radio", { name: "青" }).press("Space");
  const blue = await stillPreview(page);
  expect(blue.equals(before)).toBe(true);
  await expectReady(page, defaultPlate, logoSize);
});

test("3D を動かしても、「視点をリセット」を押すと最初の絵に戻る", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  const before = await stillPreview(page);
  const box = await preview(page).boundingBox();
  if (!box) {
    throw new Error("3D が見えない");
  }
  const x = box.x + box.width / 2;
  const y = box.y + box.height / 2;
  // 左は回す、右はずらす
  for (const button of ["left", "right"] as const) {
    await page.mouse.move(x, y);
    await page.mouse.down({ button });
    await page.mouse.move(x + 80, y + 40, { steps: 5 });
    await page.mouse.up({ button });
  }
  await page.mouse.wheel(0, 300);
  const moved = await stillPreview(page);
  expect(moved.equals(before)).toBe(false);
  await page.getByRole("button", { name: "視点をリセット" }).click();
  const after = await stillPreview(page);
  expect(after.equals(before)).toBe(true);
});

test("低い画面でも、開いた直後と、3D が上に貼り付いたあとに「視点をリセット」が見えている", async ({
  page,
}) => {
  await page.setViewportSize({ width: 844, height: 390 });
  await page.goto("/");
  await expectReady(page);
  const reset = page.getByRole("button", { name: "視点をリセット" });
  const top = () => preview(page).evaluate((e) => Math.round(e.getBoundingClientRect().top));
  const bar = await top();
  expect(bar).toBeGreaterThan(0);
  // click は見える所まで送ってから押すので、押せるかでは確かめられない
  await expect(reset).toBeInViewport({ ratio: 1 });
  await page.evaluate((y) => {
    window.scrollTo(0, y);
  }, bar);
  await expect.poll(top).toBe(0);
  await expect(reset).toBeInViewport({ ratio: 1 });
});

test("低くて狭い画面でも、注意が切れず、「視点をリセット」と重ならない", async ({ page }) => {
  await page.setViewportSize({ width: 667, height: 375 });
  await page.goto("/");
  await expectReady(page);
  await openFields(page);
  await enter(field(page, "baseMm"), "2");
  await expect(warnings(page)).toHaveText([warningTexts.baseTooThin]);
  await page.evaluate(() => {
    window.scrollTo(0, 0);
  });
  await expectStill(page);
  await expect(page.getByRole("button", { name: "注意を閉じる" })).toBeInViewport({ ratio: 1 });
  const notices = page.locator(".notices");
  const { scrollWidth, clientWidth } = await notices.evaluate((e) => ({
    scrollWidth: e.scrollWidth,
    clientWidth: e.clientWidth,
  }));
  expect(scrollWidth).toBeLessThanOrEqual(clientWidth);
  const notice = await notices.boundingBox();
  const reset = await page.getByRole("button", { name: "視点をリセット" }).boundingBox();
  if (!notice || !reset) {
    throw new Error("注意かボタンが見えない");
  }
  const apart =
    notice.x + notice.width <= reset.x ||
    reset.x + reset.width <= notice.x ||
    notice.y + notice.height <= reset.y ||
    reset.y + reset.height <= notice.y;
  expect(apart).toBe(true);
});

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

test("注意はたためて、中身が変わるとまた開く", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await openFields(page);
  const base = field(page, "baseMm");
  await enter(base, "2");
  await expect(warnings(page)).toHaveText([warningTexts.baseTooThin]);
  await page.getByRole("button", { name: "注意を閉じる" }).click();
  await expect(warnings(page)).toHaveCount(0);
  await expect(page.getByRole("button", { name: "注意 1 件を開く" })).toBeFocused();
  await enter(base, "2.2");
  await expectReady(page, { ...defaultPlate, baseMm: 2.2 });
  await expect(warnings(page)).toHaveCount(0);
  await enter(base, "4");
  await expect(warnings(page)).toHaveText([warningTexts.baseTooThick]);
});

test("ヘルプの吹き出しは、3D・外側・Esc のどれでも閉じる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  const button = page.getByRole("button", { name: "サイズのヘルプ" });
  const tip = page.getByRole("dialog", { name: "サイズの選び方" });
  for (const close of [
    () => preview(page).click(),
    // 吹き出しの高さは字の高さで変わるので、横に離れた所を押す
    () => page.getByRole("heading", { name: "生成ファイル" }).click(),
    () => page.keyboard.press("Escape"),
  ]) {
    await button.click();
    await expect(tip).toBeVisible();
    await expect(button).toHaveAttribute("aria-expanded", "true");
    await expect(
      tip.getByRole("img", { name: "プレート・CD・文庫本を同じ縮尺で並べた図" }),
    ).toBeVisible();
    await close();
    await expect(tip).toBeHidden();
    await expect(button).toHaveAttribute("aria-expanded", "false");
  }
});

test("ヘルプの項目は、キーボードだけで開閉でき、フォーカスの枠が見える", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("button", { name: "ヘルプ", exact: true }).press("Enter");
  const help = page.getByRole("dialog", { name: "ヘルプ" });
  await help.getByRole("button", { name: "閉じる" }).press("Tab");
  const first = help.getByRole("button", { name: "単色のプリンターでの色替え" });
  await expect(first).toBeFocused();
  await expect(first).toHaveCSS("outline", "2px solid rgb(43, 108, 176)");
  for (const { key, expanded } of [
    { key: "Enter", expanded: "true" },
    { key: "Space", expanded: "false" },
  ]) {
    await page.keyboard.press(key);
    await expect(first).toHaveAttribute("aria-expanded", expanded);
  }
});

test("右上のヘルプから、印刷の案内・問い合わせ先・更新の日を読める", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("button", { name: "ヘルプ", exact: true }).click();
  const help = page.getByRole("dialog", { name: "ヘルプ" });
  await expect(help.getByRole("heading", { name: "お問い合わせ" })).toBeVisible();
  await expect(help.getByText(/^更新 \d{4}-\d{2}-\d{2}（[\da-f]{7,}(?:-dirty)?）$/u)).toBeVisible();
  for (const { title, line } of [
    { title: "プリンターの選び方", line: /A キー（全てをレイアウト）/u },
    { title: "スタンドの印刷方法", line: "使うときは、傾斜の短い側を手前にして置く" },
    { title: "単色のプリンターでの色替え", line: /^印刷が終わったら、追加した行だけを削除する/u },
  ]) {
    await help.getByText(title, { exact: true }).click();
    await expect(help.getByText(line)).toBeVisible();
  }
  await page.keyboard.press("Escape");
  await expect(help).toBeHidden();
  await expect(page.getByRole("button", { name: "ヘルプ", exact: true })).toBeFocused();
});
