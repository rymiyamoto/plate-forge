import { test as base, expect } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";

export interface Plate {
  widthMm: number;
  heightMm: number;
  baseMm: number;
}

// packages/core/domain/params/params.go の Default。画面の初期値がずれたら落とす
export const defaultPlate: Plate = { widthMm: 170, heightMm: 100, baseMm: 2.6 };

export const fieldLabels = {
  widthMm: "横 (mm)",
  heightMm: "縦 (mm)",
  baseMm: "土台の厚さ (mm)",
  raiseMm: "盛り上げ (mm)",
  layerMm: "積層ピッチ (mm)",
  firstLayerMm: "初層の高さ (mm)",
} as const;

export const warningTexts = {
  exceedsBed:
    "プレートが A1 mini のベッド（180 mm）より大きいです。スタンド用のタブを付けるときは、縦に 10 mm を足した大きさで見ます",
  baseTooThin: "土台の厚さが推奨の 2.4〜3.0 mm より薄いです",
  baseTooThick: "土台の厚さが推奨の 2.4〜3.0 mm より厚いです",
  logoNotRaised:
    "盛り上げが 0 mm なので、ロゴは出ません。0.1 mm 以上で画面に出ますが、刷るには層の高さより厚くしてください（目安は 1.6 mm）",
  baseOffLayers:
    "土台の厚さが層の境目にそろわないので、色の境目がずれます。土台の厚さから初層の高さを引いた値が、積層ピッチで割り切れるようにしてください（例: 初層もピッチも 0.2 mm なら 2.4・2.6・2.8 mm）",
  baseBelowFirstLayer:
    "土台が初層より薄いので、色の境目がずれます。土台の厚さを初層の高さ以上にしてください",
  raiseBelowLayer:
    "盛り上げが積層ピッチより薄いので、ロゴが 1 層も刷られないことがあります。盛り上げを積層ピッチ以上にしてください（目安は 1.6 mm）",
  tabTooThick:
    "スタンド用のタブが厚く、台座のスロット（5.0 mm）に入らない見込みです。土台の厚さと盛り上げの合計を 4.0〜4.8 mm にしてください",
  tabTooLoose:
    "スタンド用のタブが薄く、台座のスロット（5.0 mm）に差してもぐらつく見込みです。土台の厚さと盛り上げの合計を 4.0〜4.8 mm にしてください",
  strokeOnly:
    "線だけの図形と、白い塗りに付いた線は省きました。線をアウトライン化して（塗りのパスにして）ください",
} as const;

export const staleNote = "前の入力の結果を表示しています";

// ロゴの大きさ（mm）。例 "150 × 75 × 1.6"
export function previewName(p: Plate, logo?: string): string {
  const plate = `土台・フィラメント 1: ${p.widthMm} × ${p.heightMm} × ${p.baseMm} mm`;
  return `プレートのプレビュー（${plate}${logo ? `、ロゴ・フィラメント 2: ${logo} mm` : ""}）`;
}

export function stalePreviewName(p: Plate, logo?: string): string {
  return `${previewName(p, logo)}（前の入力の結果）`;
}

export function field(page: Page, key: keyof typeof fieldLabels): Locator {
  return page.getByRole("spinbutton", { name: fieldLabels[key], exact: true });
}

export function preview(page: Page): Locator {
  return page.getByRole("img", { name: /^プレートのプレビュー/u });
}

// 版の数字は見ず、読み込み中の表示が版に置き換わったことを見る
export async function expectReady(
  page: Page,
  plate: Plate = defaultPlate,
  logo?: string,
): Promise<void> {
  await expect(page.getByText(/core \d+\.\d+\.\d+/u)).toBeVisible();
  await expect(preview(page)).toHaveAccessibleName(previewName(plate, logo));
  await expect(page.getByRole("alert")).toHaveCount(0);
}

// 円弧とベジェの輪郭に、丸い穴と曲がった穴が 1 つずつ。外側は 160 × 80 なので、
// 既定のプレート（余白を除いて 150 × 80 mm）では 150 × 75 mm になる
export const shape = `<path fill="#2b6cb0" fill-rule="evenodd" d="M60 10A40 40 0 0 0 60 90H140A40 40 0 0 0 140 10Z
  M60 30A20 20 0 0 1 60 70A20 20 0 0 1 60 30Z M100 60C115 20 135 80 155 40C160 75 120 85 100 60Z"/>`;
export const wrap = (body: string): string =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100">\n${body}\n</svg>`;
export const goodSvg = wrap(shape);
export const logoSize = "150 × 75 × 1.6";
export const chooseButton = (page: Page): Locator =>
  page.getByRole("button", { name: "ファイルを選ぶ" });
export async function chooseLogo(page: Page, name: string, svg: string | Buffer): Promise<void> {
  const opened = page.waitForEvent("filechooser");
  // キーボードだけでも選べる
  await chooseButton(page).press("Enter");
  const chooser = await opened;
  await chooser.setFiles({ name, mimeType: "image/svg+xml", buffer: Buffer.from(svg) });
}

// ブラウザへ出たエラー（Worker の console も page に届く）を、そのテストの失敗にする。
// コアの失敗を試すテストでも、失敗は画面で知らせ、コンソールのエラーにはならない
export const test = base.extend<{ browserErrors: string[] }>({
  browserErrors: [
    async ({ page }, use) => {
      const errors: string[] = [];
      page.on("console", (m) => {
        if (m.type() === "error") {
          errors.push(`${m.text()} @ ${m.location().url}`);
        }
      });
      page.on("pageerror", (e) => errors.push(e.message));
      await use(errors);
      expect(errors).toStrictEqual([]);
    },
    { auto: true },
  ],
});

export { expect } from "@playwright/test";
