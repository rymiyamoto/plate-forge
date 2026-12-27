import { test as base, expect } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";

export interface Plate {
  widthMm: number;
  heightMm: number;
  baseMm: number;
}

// packages/core/domain/params/params.go の Default。画面の初期値がずれたら落とす
export const defaultPlate: Plate = { widthMm: 160, heightMm: 160, baseMm: 2.6 };

// 多色に切り替えたとき、サイズを自分で選んでいなければこの大きさになる
export const mediumPlate: Plate = { ...defaultPlate, widthMm: 130, heightMm: 130 };

export const fieldLabels = {
  widthMm: "横 (mm)",
  heightMm: "縦 (mm)",
  baseMm: "土台の厚さ (mm)",
  raiseMm: "ロゴ・文字の厚さ (mm)",
  layerMm: "積層ピッチ (mm)",
  firstLayerMm: "1層目の高さ (mm)",
} as const;

// 知らせの見出し。直し方は「詳細を表示」を押すまで出ない
export const warningTexts = {
  exceedsBed: "プレートが A1 mini のベッド（180 mm）より大きいです",
  baseTooThin: "土台の厚さが推奨の 2.4〜3.0 mm より薄いです",
  baseTooThick: "土台の厚さが推奨の 2.4〜3.0 mm より厚いです",
  notRaised: "ロゴ・文字の厚さが 0 mm のため、ロゴや文字は表示されません",
  baseOffLayers: "土台の厚さが層の境目と合わないため、色の境目がずれます",
  raiseBelowLayer: "ロゴ・文字の厚さが積層ピッチより薄いため、1 層も印刷されないことがあります",
  tabTooThick: "プレートのタブが厚く、スタンドの差し込み口（3.4 mm）に入らない可能性があります",
  tabTooLoose:
    "プレートのタブが薄く、スタンドの差し込み口（3.4 mm）に差してもぐらつく可能性があります",
  noTowerSpace: "プライムタワーを置く空きがないため、Bambu Studio でオフにしてください",
  imageTones: "2 色以上か濃淡のある画像です",
  strokeOnly: "線だけの図形と、白い塗りに付いた線は除外しました",
} as const;

export const staleNote = "変更前の内容を表示しています";

// ロゴの大きさ（mm）。例 "128 × 64 × 1.6"
export function previewName(p: Plate, logo?: string): string {
  const plate = `土台・フィラメント 1: ${p.widthMm} × ${p.heightMm} × ${p.baseMm} mm`;
  return `プレートのプレビュー（${plate}${logo ? `、ロゴ・フィラメント 2: ${logo} mm` : ""}）`;
}

export function stalePreviewName(p: Plate, logo?: string): string {
  return `${previewName(p, logo)}（変更前の内容）`;
}

export function field(page: Page, key: keyof typeof fieldLabels): Locator {
  return page.getByRole("spinbutton", { name: fieldLabels[key], exact: true });
}

export const option = (page: Page, group: string, label: string): Locator =>
  page
    .getByRole("radiogroup", { name: group, exact: true })
    .getByRole("radio", { name: new RegExp(`^${label}`, "u") });

const isTouch = (page: Page): Promise<boolean> =>
  page.evaluate(() => matchMedia("(pointer: coarse)").matches);

// スマホの画面では指で、ほかではマウスで押す
export async function press(target: Locator): Promise<void> {
  await ((await isTouch(target.page())) ? target.tap() : target.click());
}

// 並んだ選択肢から選ぶ。ラジオボタンは隠れていて押せないので、見えている文字を押す
export async function pick(page: Page, group: string, label: string): Promise<void> {
  await press(
    page
      .getByRole("radiogroup", { name: group, exact: true })
      .locator("label")
      .filter({ hasText: new RegExp(`^\\s*${label}`, "u") }),
  );
  await expect(option(page, group, label)).toBeChecked();
}

// 横と縦は「自由」を選ぶまで、ほかは見出しを開くまで出ない
export async function openFields(page: Page): Promise<void> {
  await pick(page, "サイズ", "自由");
  for (const name of ["厚さ (mm)", "積層の設定 (mm)"]) {
    await page.getByRole("button", { name, exact: true }).click();
  }
  await expect(field(page, "firstLayerMm")).toBeVisible();
}

// 数字は、Enter か欄を離れたときに決まる
export async function enter(input: Locator, text: string): Promise<void> {
  await input.fill(text);
  await input.press("Enter");
}

// 3D に重ねて出る注意
export const warnings = (page: Page): Locator =>
  page.getByRole("main").locator(".warning").getByRole("listitem");

export const tabSwitch = (page: Page): Locator =>
  page.getByRole("switch", { name: "スタンドを付ける" });

export function preview(page: Page): Locator {
  return page.getByRole("img", { name: /^プレートのプレビュー/u });
}

// 動きは長くても 0.5 秒なので、終わらなければ期限で落ちる
export async function expectStill(page: Page): Promise<void> {
  await expect.poll(() => page.evaluate(() => document.getAnimations().length)).toBe(0);
}

// 動きが終わってからの 3D の絵。3D の伸び縮みは requestAnimationFrame で描き、getAnimations に出ないので、
// 1 コマあけて撮った 2 枚が同じになるまで待つ
export async function stillPreview(page: Page): Promise<Buffer> {
  // 重なるボタンの角は、明暗を替えて戻すだけでも色がわずかに変わる。style で隠すと CSP 違反になるので塗りつぶす
  const hidden = { mask: [page.getByRole("button", { name: "視点をリセット" })] };
  let shot: Buffer = Buffer.alloc(0);
  await expect(async () => {
    await expectStill(page);
    const before = await preview(page).screenshot(hidden);
    await page.evaluate(async () => {
      const next = Promise.withResolvers();
      requestAnimationFrame(next.resolve);
      await next.promise;
    });
    shot = await preview(page).screenshot(hidden);
    expect(shot.equals(before)).toBe(true);
  }).toPass({ timeout: 10_000 });
  return shot;
}

export async function expectReady(
  page: Page,
  plate: Plate = defaultPlate,
  logo?: string,
): Promise<void> {
  await expect(preview(page)).toHaveAccessibleName(previewName(plate, logo));
  await expect(page.getByRole("alert")).toHaveCount(0);
}

// 円弧とベジェの輪郭に、丸い穴と曲がった穴が 1 つずつ。外側は 160 × 80 なので、
// 既定のプレート（余白を除いて 128 × 128 mm）では 128 × 64 mm になる
export const shape = `<path fill="#2b6cb0" fill-rule="evenodd" d="M60 10A40 40 0 0 0 60 90H140A40 40 0 0 0 140 10Z
  M60 30A20 20 0 0 1 60 70A20 20 0 0 1 60 30Z M100 60C115 20 135 80 155 40C160 75 120 85 100 60Z"/>`;
export const wrap = (body: string): string =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100">\n${body}\n</svg>`;
export const goodSvg = wrap(shape);
export const logoSize = "128 × 64 × 1.6";
export const mediumLogoSize = "104 × 52 × 1.6";
export const chooseButton = (page: Page): Locator =>
  page.getByRole("button", { name: /^(?:ファイルを選択|画像を変更)/u });
export async function chooseLogo(page: Page, name: string, logo: string | Buffer): Promise<void> {
  const opened = page.waitForEvent("filechooser");
  // パソコンでは、キーボードだけでも選べる
  await ((await isTouch(page)) ? chooseButton(page).tap() : chooseButton(page).press("Enter"));
  const chooser = await opened;
  await chooser.setFiles({
    name,
    // 画面は中身だけを見る
    mimeType: "application/octet-stream",
    buffer: Buffer.from(logo),
  });
}

interface Drawing {
  type: "image/png" | "image/jpeg";
  size: [width: number, height: number];
  // 塗りの色と四角。順に重ねる
  rects: [color: string, x: number, y: number, width: number, height: number][];
}

export async function draw(page: Page, drawing: Drawing): Promise<Buffer> {
  const url = await page.evaluate(({ type, size: [width, height], rects }) => {
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const context = canvas.getContext("2d");
    if (!context) {
      throw new Error("no 2d context");
    }
    for (const [color, ...rect] of rects) {
      context.fillStyle = color;
      context.fillRect(...rect);
    }
    return canvas.toDataURL(type, 0.9);
  }, drawing);
  return Buffer.from(url.slice(url.indexOf(",") + 1), "base64");
}

// 写真の代わりの雑音。種を決め、いつも同じ絵にする
export async function noise(page: Page): Promise<Buffer> {
  const url = await page.evaluate(() => {
    const canvas = document.createElement("canvas");
    canvas.width = 1024;
    canvas.height = 1024;
    const context = canvas.getContext("2d");
    if (!context) {
      throw new Error("no 2d context");
    }
    const image = context.createImageData(canvas.width, canvas.height);
    let seed = 1;
    for (let i = 0; i < image.data.length; i += 4) {
      seed = (seed * 48_271) % 2_147_483_647;
      image.data.fill(seed % 256, i, i + 3);
      image.data[i + 3] = 255;
    }
    context.putImageData(image, 0, 0);
    return canvas.toDataURL("image/png");
  });
  return Buffer.from(url.slice(url.indexOf(",") + 1), "base64");
}

// 白い紙に黒い四角。辺を JPEG のブロック（16 画素）の境に置き、色のにじみで寸法が動かないようにする
export const framed = {
  size: [480, 320],
  rects: [
    ["white", 0, 0, 480, 320],
    ["black", 80, 80, 320, 160],
  ],
} satisfies Omit<Drawing, "type">;

// ブラウザへ出たエラー（Worker の console も page に届く）を、そのテストの失敗にする。
// わざと失敗させるテストは、出るはずのものを expectedErrors に足す。足したのに出なければ、それも失敗にする
export const test = base.extend<{ browserErrors: string[]; expectedErrors: RegExp[] }>({
  // oxlint-disable-next-line eslint/no-empty-pattern -- Playwright は第 1 引数の分割代入から使う fixture を読む
  expectedErrors: async ({}, use) => {
    await use([]);
  },
  browserErrors: [
    async ({ page, expectedErrors }, use) => {
      const errors: string[] = [];
      page.on("console", (m) => {
        if (m.type() === "error") {
          errors.push(`${m.text()} @ ${m.location().url}`);
        }
      });
      page.on("pageerror", (e) => errors.push(e.message));
      // CSP に止められたものも、コンソールを通して失敗にする
      await page.addInitScript(() => {
        document.addEventListener("securitypolicyviolation", (e) => {
          // oxlint-disable-next-line eslint/no-console -- 上のとおり、テストに届ける道がコンソールしかない
          console.error(`CSP: ${e.violatedDirective} ${e.blockedURI}`);
        });
      });
      await use(errors);
      expect(errors.filter((e) => !expectedErrors.some((re) => re.test(e)))).toStrictEqual([]);
      expect(expectedErrors.filter((re) => !errors.some((e) => re.test(e)))).toStrictEqual([]);
    },
    { auto: true },
  ],
});

export { expect } from "@playwright/test";
