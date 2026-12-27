import type { Page } from "@playwright/test";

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
  noise,
  openFields,
  option,
  pick,
  preview,
  previewName,
  shape,
  staleNote,
  stalePreviewName,
  stillPreview,
  test,
  warningTexts,
  warnings,
  wrap,
} from "./support";

const noLogo = "";

const logoStatus = (page: Page) => page.getByRole("complementary").locator(".name");

test("SVG を選ぶとロゴが 2 つ目の部品になり、寸法を変えても残り、外すと土台だけに戻る", async ({
  page,
}) => {
  await page.goto("/");
  await expectReady(page);
  await expect(logoStatus(page)).toHaveText(noLogo);
  const plain = await stillPreview(page);

  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  await expect(logoStatus(page)).toHaveText("ring.svg");
  await expect(warnings(page)).toHaveCount(0);
  const withLogo = await stillPreview(page);
  expect(withLogo.equals(plain)).toBe(false);

  await openFields(page);
  // 余白は短い辺の 1 割ずつなので、幅 170 mm では 138 × 128 mm に収まる 138 × 69 mm
  await enter(field(page, "widthMm"), "170");
  await expectReady(page, { ...defaultPlate, widthMm: 170 }, "138 × 69 × 1.6");
  await enter(field(page, "raiseMm"), "2");
  await expectReady(page, { ...defaultPlate, widthMm: 170 }, "138 × 69 × 2");
  await enter(field(page, "raiseMm"), "1.6");
  await enter(field(page, "widthMm"), "160");
  await expectReady(page, defaultPlate, logoSize);

  await page.getByRole("button", { name: "画像を削除" }).click();
  await expectReady(page);
  await expect(logoStatus(page)).toHaveText(noLogo);
  await expect(page.getByRole("button", { name: "画像を削除" })).toHaveCount(0);
  await expect(chooseButton(page)).toBeFocused();
  // 視点を戻していないので、選ぶ前と同じ絵になる
  const after = await stillPreview(page);
  expect(after.equals(plain)).toBe(true);
});

test("盛り上げが 0 mm なら、ロゴが出ないことを知らせる", async ({ page }) => {
  await page.goto("/");
  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);

  await openFields(page);
  await enter(field(page, "raiseMm"), "0");
  await expectReady(page);
  await expect(warnings(page)).toHaveText([warningTexts.notRaised]);

  await enter(field(page, "raiseMm"), "0.1");
  await expectReady(page, defaultPlate, "128 × 64 × 0.1");
  await expect(warnings(page)).toHaveText([warningTexts.raiseBelowLayer]);
  await expect(
    page.getByText(
      "ロゴ・文字の厚さが積層ピッチより薄く、1 層も印刷されず、この行でも一時停止しないことがあります",
    ),
  ).toBeVisible();
});

test("壊れた SVG は直し方を示し、同じ名前の直した SVG を選ぶと戻る", async ({
  page,
  expectedErrors,
}) => {
  expectedErrors.push(/generate: invalid svg: line 4: is not closed @/u, /not an SVG/u);
  await page.goto("/");
  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);

  await chooseLogo(page, "ring.svg", goodSvg.replace("</svg>", ""));
  const alert = page.getByRole("alert");
  await expect(alert).toHaveText(
    "SVG を読み込めませんでした ファイルが破損している可能性がありますもう一度書き出してから選択してください",
  );
  await expect(page.getByText(staleNote)).toBeVisible();
  await expect(preview(page)).toHaveAccessibleName(stalePreviewName(defaultPlate, logoSize));

  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  await expect(page.getByText(staleNote)).toHaveCount(0);

  await chooseLogo(page, "photo.svg", "\u0089PNG");
  await expect(alert).toContainText("SVG 形式のファイルではないようです");
  await page.getByRole("button", { name: "画像を削除" }).click();
  await expectReady(page);
});

test("線だけの図形は省いたことを知らせ、残りの形でロゴを作る", async ({ page }) => {
  await page.goto("/");
  const line = `<path fill="none" stroke="#000" d="M0 0L200 100"/>`;
  await chooseLogo(page, "line.svg", wrap(shape + line));
  await expectReady(page, defaultPlate, logoSize);
  await expect(warnings(page)).toHaveText([warningTexts.strokeOnly]);
});

test("白い背景は盛り上げず、警告も出さずに、残りの形でロゴを作る", async ({ page }) => {
  await page.goto("/");
  const background = `<rect width="200" height="100" fill="white"/>`;
  await chooseLogo(page, "background.svg", wrap(background + shape));
  await expectReady(page, defaultPlate, logoSize);
  await expect(warnings(page)).toHaveCount(0);
});

const [paper, box] = framed.rects;

for (const { name, file, drawing, want } of [
  { name: "PNG", file: "a.png", drawing: { ...framed, type: "image/png" }, want: [] },
  { name: "JPG", file: "a.jpg", drawing: { ...framed, type: "image/jpeg" }, want: [] },
  {
    name: "背景が透明な PNG",
    file: "a.png",
    drawing: { type: "image/png", size: framed.size, rects: [box] },
    want: [],
  },
  {
    name: "黄色い JPG",
    file: "a.jpeg",
    drawing: { type: "image/jpeg", size: framed.size, rects: [paper, ["#fd0", 80, 80, 320, 160]] },
    want: [],
  },
  {
    name: "黄色い地に黒の PNG",
    file: "a.png",
    drawing: {
      type: "image/png",
      size: framed.size,
      rects: [paper, ["#fd0", 80, 80, 320, 160], ["black", 160, 112, 160, 96]],
    },
    want: [warningTexts.imageTones],
  },
  {
    name: "縮めて読む大きな PNG",
    file: "a.png",
    drawing: {
      type: "image/png",
      size: [4096, 4096],
      rects: [
        ["white", 0, 0, 4096, 4096],
        ["black", 1024, 1536, 2048, 1024],
      ],
    },
    want: [],
  },
  {
    name: "縮めて読む、背景が透明な PNG",
    file: "a.png",
    drawing: { type: "image/png", size: [4096, 4096], rects: [["white", 1024, 1536, 2048, 1024]] },
    want: [],
  },
] satisfies {
  name: string;
  file: string;
  drawing: Parameters<typeof draw>[1];
  want: string[];
}[]) {
  test(`${name}からロゴを作る`, async ({ page }) => {
    await page.goto("/");
    await chooseLogo(page, file, await draw(page, drawing));
    await expectReady(page, defaultPlate, logoSize);
    await expect(logoStatus(page)).toHaveText(file);
    await expect(warnings(page)).toHaveText(want);
  });
}

test("紺の地の多色の絵は、背景と違う色を盛り上げ、見方を切り替えられる", async ({ page }) => {
  await page.goto("/");
  const group = "ロゴにする部分";
  const area = page.getByRole("radiogroup", { name: group, exact: true });
  await expectReady(page);
  await expect(area).toHaveCount(0);

  const [width, height] = framed.size;
  const drawing = await draw(page, {
    type: "image/png",
    size: framed.size,
    rects: [
      ["#1b2a41", 0, 0, width, height],
      ["#e85d4a", 80, 80, 140, 160],
      ["#9aa0a6", 260, 80, 140, 160],
    ],
  });
  await chooseLogo(page, "a.png", drawing);
  await expectReady(page, defaultPlate, logoSize);
  await expect(option(page, group, "自動")).toBeChecked();
  await expect(warnings(page)).toHaveText([warningTexts.imageTones]);

  // 背景ごと盛り上がり、絵の全体の 3:2 になる
  await pick(page, group, "濃い部分");
  await expectReady(page, defaultPlate, "128 × 85.33 × 1.6");
  await pick(page, group, "背景以外");
  await expectReady(page, defaultPlate, logoSize);

  await pick(page, group, "濃い部分");
  await chooseLogo(page, "b.png", drawing);
  await expectReady(page, defaultPlate, logoSize);
  await expect(option(page, group, "自動")).toBeChecked();
  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  await expect(area).toHaveCount(0);
});

// 右へ 90 度回して見せる指定（EXIF の Orientation が 6）を、JPEG の先頭に足す
function turned(jpeg: Buffer): Buffer {
  const exif = Buffer.from(
    "45786966000049492a0008000000010012010300010000000600000000000000",
    "hex",
  );
  const marker = Buffer.from([0xff, 0xe1, 0, exif.length + 2]);
  return Buffer.concat([jpeg.subarray(0, 2), marker, exif, jpeg.subarray(2)]);
}

test("JPG の向きを、ブラウザの表示にそろえる", async ({ page }) => {
  await page.goto("/");
  const portrait = await draw(page, {
    type: "image/jpeg",
    size: [320, 480],
    rects: [
      ["white", 0, 0, 320, 480],
      ["black", 80, 80, 160, 320],
    ],
  });
  await chooseLogo(page, "upright.jpg", portrait);
  await expectReady(page, defaultPlate, "64 × 128 × 1.6");
  await chooseLogo(page, "turned.jpg", turned(portrait));
  await expectReady(page, defaultPlate, logoSize);
});

test("読めない画像は理由を示し、前のロゴを残す", async ({ page, expectedErrors }) => {
  expectedErrors.push(/寸法を読めません/u);
  await page.goto("/");
  await chooseLogo(page, "a.png", await draw(page, { ...framed, type: "image/png" }));
  await expectReady(page, defaultPlate, logoSize);
  for (const { file, logo, error } of [
    {
      file: "b.jpg",
      logo: "\u00FF\u00D8\u00FF\u00E0",
      error: "b.jpg の画像を読み込めませんでした",
    },
    { file: "c.png", logo: "GIF89a", error: "c.png は対応していない形式です" },
  ]) {
    await chooseLogo(page, file, Buffer.from(logo, "latin1"));
    await expect(page.getByRole("alert")).toContainText(error);
    await expect(logoStatus(page)).toHaveText("a.png");
    await expect(preview(page)).toHaveAccessibleName(previewName(defaultPlate, logoSize));
  }
});

test("ファイルは小さくても画素が多すぎる画像は、展開せずに理由を示して断る", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  const png = await draw(page, { ...framed, type: "image/png" });
  // 寸法（IHDR）だけを書き換える。展開に回ると、壊れた画像としての別の文になる
  png.writeUInt32BE(8193, 16);
  png.writeUInt32BE(8192, 20);
  await chooseLogo(page, "huge.png", png);
  await expect(page.getByRole("alert")).toContainText(
    "huge.png の画像は大きすぎます（8193 × 8192 ピクセル）",
  );
  await expect(logoStatus(page)).toHaveText(noLogo);
});

test("写真のように細かい画像は、直し方だけを示し、内部の文を出さない", async ({
  page,
  expectedErrors,
}) => {
  expectedErrors.push(/image is too complex to trace/u);
  await page.goto("/");
  await expectReady(page);
  await chooseLogo(page, "photo.png", await noise(page));
  await expect(page.getByRole("alert")).toHaveText(
    "画像を読み込めませんでした 画像が細かすぎます写真ではなく、白黒のはっきりした画像を選択するか、画像を縮小してください",
  );
});

test("埋め込んだ PNG を模様にした図形は、黒い所だけでロゴを作る", async ({ page }) => {
  await page.goto("/");
  const png = await draw(page, { ...framed, type: "image/png" });
  const image = `<rect width="180" height="100" fill="url(#p)"/><defs>
    <pattern id="p" width="1" height="1" viewBox="0 0 480 320"><use href="#i"/></pattern>
    <image id="i" width="480" height="320" href="data:image/png;base64,${png.toString("base64")}"/></defs>`;
  await chooseLogo(page, "image.svg", wrap(image));
  await expectReady(page, defaultPlate, logoSize);
  await expect(warnings(page)).toHaveCount(0);
});

const utf16Svg = Buffer.from(`\uFEFF<?xml version="1.0" encoding="UTF-16"?>${goodSvg}`, "utf16le");

for (const { name, svg } of [
  { name: "LE", svg: utf16Svg },
  { name: "BE", svg: Buffer.from(utf16Svg).swap16() },
]) {
  test(`UTF-16（${name}）で書き出した SVG でもロゴを作る`, async ({ page }) => {
    await page.goto("/");
    await chooseLogo(page, "utf16.svg", svg);
    await expectReady(page, defaultPlate, logoSize);
  });
}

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

// 640 px 以下は縦に並べる
for (const { width, height } of [
  { width: 320, height: 568 },
  { width: 375, height: 667 },
  { width: 640, height: 400 },
  { width: 641, height: 400 },
]) {
  test(`幅 ${width} px で、横にはみ出さない`, async ({ page, expectedErrors }) => {
    expectedErrors.push(/generate: invalid svg: line \d+: is not closed @/u);
    const overflow = () =>
      page.evaluate(() => {
        const { scrollWidth, clientWidth } = document.documentElement;
        return scrollWidth - clientWidth;
      });
    await page.setViewportSize({ width, height });
    await page.goto("/");
    await expectReady(page);
    expect(await overflow()).toBe(0);

    // 切れ目のない長い名前と、警告
    const name = `${"a".repeat(100)}.svg`;
    await chooseLogo(page, name, wrap(`${shape}<text>a</text><style/>`));
    await expectReady(page, defaultPlate, logoSize);
    await expect(warnings(page)).toHaveCount(2);
    expect(await overflow()).toBe(0);

    await chooseLogo(page, name, goodSvg.replace("</svg>", ""));
    await expect(page.getByRole("alert")).toBeVisible();
    expect(await overflow()).toBe(0);
  });
}

test("画面とコアに入るソフトウェアの著作権表示を開ける", async ({ page }) => {
  await page.goto("/");
  const opened = page.waitForEvent("popup");
  await page.getByRole("button", { name: "ヘルプ", exact: true }).click();
  await page.getByRole("link", { name: "使用しているソフトウェアのライセンス" }).click();
  const licenses = await opened;
  for (const text of [
    "Yuxi (Evan) You",
    "© 2010-2026 three.js authors",
    "The TinyGo Authors",
    "Element Plus",
  ]) {
    await expect(licenses.getByText(text)).toBeVisible();
  }
});
