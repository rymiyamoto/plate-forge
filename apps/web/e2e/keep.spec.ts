import { download } from "./files";
import {
  chooseButton,
  chooseLogo,
  defaultPlate,
  draw,
  enter,
  expect,
  expectReady,
  field,
  framed,
  goodSvg,
  logoSize,
  openFields,
  option,
  pick,
  preview,
  previewName,
  tabSwitch,
  test,
} from "./support";

test("再読み込みしても、入力と画像が戻り、同じファイルを保存する", async ({ page, context }) => {
  await page.goto("/");
  const image = await draw(page, { type: "image/png", ...framed });
  await chooseLogo(page, "紙.png", image);
  await pick(page, "ロゴにする部分", "濃い部分");
  await page.getByRole("textbox", { name: "文字", exact: true }).fill("あ");
  await page.getByRole("radiogroup", { name: "土台の色" }).getByTitle("黒").click();
  await tabSwitch(page).press("Space");
  await openFields(page);
  await enter(field(page, "widthMm"), "150");
  await enter(field(page, "raiseMm"), "2");
  // タブの 10 mm が縦に足される
  await expect(preview(page)).toHaveAccessibleName(/1: 150 × 170 × 2\.6 mm、.*60 × 2 mm、文字/u);
  const before = await download(page, "stl");
  const name = (await preview(page).getAttribute("aria-label")) ?? "";

  await page.reload();
  await expect(preview(page)).toHaveAccessibleName(name);
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(page.getByRole("complementary").locator(".name")).toHaveText("紙.png");
  await expect(option(page, "ロゴにする部分", "濃い部分")).toBeChecked();
  await expect(page.getByRole("textbox", { name: "文字", exact: true })).toHaveValue("あ");
  await expect(option(page, "土台の色", "黒")).toBeChecked();
  await expect(tabSwitch(page)).toBeChecked();
  await expect(field(page, "widthMm")).toHaveValue("150");
  const after = await download(page, "stl");
  expect(after.name).toBe(before.name);
  expect(after.data.equals(before.data)).toBe(true);

  // 残すのは同じタブだけ
  const other = await context.newPage();
  await other.goto("/");
  await expectReady(other);
  await expect(other.getByRole("complementary").locator(".name")).toHaveText("");
});

test("残せない大きさの画像は、再読み込みのあとに選び直すよう知らせる", async ({ page }) => {
  // コメントで、ブラウザの上限（約 5 MiB）を超えさせる
  const large = goodSvg.replace("</svg>", `<!--${"a".repeat(6 * 1024 * 1024)}--></svg>`);
  await page.goto("/");
  await chooseLogo(page, "前.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  await chooseLogo(page, "ring.svg", large);
  await expect(page.getByRole("button", { name: "ring.stl を保存" })).toBeEnabled();
  await pick(page, "サイズ", "小");

  await page.reload();
  await expect(preview(page)).toHaveAccessibleName(
    previewName({ ...defaultPlate, widthMm: 100, heightMm: 100 }),
  );
  const alert = page.getByRole("complementary").getByRole("alert");
  const notRestored =
    "ring.svg を復元できませんでした 画像のファイルサイズが大きいと、ページの再読み込み後に復元できませんもう一度選択してください";
  await expect(alert).toHaveText(notRestored);

  await page.reload();
  await expect(alert).toHaveText(notRestored);
  await alert.getByRole("button", { name: "お知らせを閉じる" }).press("Enter");
  await expect(alert).toHaveCount(0);
  await expect(chooseButton(page)).toBeFocused();
  const small = { ...defaultPlate, widthMm: 100, heightMm: 100 };
  await page.reload();
  await expectReady(page, small);

  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, small, "80 × 40 × 1.6");
});

test("処理の途中で 2 回止まった画像は外し、選び直せる", async ({ page }) => {
  await page.goto("/");
  await chooseLogo(page, "ring.svg", goodSvg);
  await pick(page, "サイズ", "小");
  const small = { ...defaultPlate, widthMm: 100, heightMm: 100 };
  const smallLogo = "80 × 40 × 1.6";
  await expectReady(page, small, smallLogo);

  await page.evaluate(() => sessionStorage.setItem("unfinished", "2"));
  await page.reload();
  await expect(preview(page)).toHaveAccessibleName(previewName(small));
  const alert = page.getByRole("complementary").getByRole("alert");
  await expect(alert).toHaveText(
    "ring.svg の処理が完了しなかったため、画像の選択を解除しました 画像が複雑すぎるか、大きすぎる可能性がありますもう一度選択しても解決しない場合は、別の画像を選択してください",
  );

  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, small, smallLogo);
  await page.reload();
  await expectReady(page, small, smallLogo);
});
