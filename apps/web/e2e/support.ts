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
} as const;

export const warningTexts = {
  exceedsBed: "プレートが A1 mini のベッド（180 mm）より大きいです",
  baseTooThin: "土台の厚さが推奨の 2.4〜3.0 mm より薄いです",
  baseTooThick: "土台の厚さが推奨の 2.4〜3.0 mm より厚いです",
  logoNotRaised:
    "盛り上げが 0 mm なので、ロゴは出ません。0.1 mm 以上で画面に出ますが、刷るには層の高さより厚くしてください（目安は 1.6 mm）",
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
