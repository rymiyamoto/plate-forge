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
  // click は見える所までスクロールしてから押すので、押せるかでは確かめられない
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
