import { describe, expect, it } from "vitest";

import { quickFixes } from "../../src/content/quickFixes";
import { defaultParams } from "../../src/model/plate";
import type { PlateParams } from "../../src/model/plate";

const base = (mm: number) => ({ label: `土台を ${mm} mm に変更`, change: { baseMm: mm } });
const raise = { label: "ロゴ・文字の厚さを 1.6 mm に変更", change: { raiseMm: 1.6 } };
const height = (mm: number) => ({ label: `縦を ${mm} mm に変更`, change: { heightMm: mm } });
const medium = { label: "サイズを 130 × 130 mm に変更", change: { widthMm: 130, heightMm: 130 } };

describe(quickFixes, () => {
  it.each<{ codes: string[]; params?: Partial<PlateParams>; want: unknown[] }>([
    { codes: [], want: [] },
    { codes: ["svg_text", "unknown"], want: [] },
    { codes: ["base_too_thin"], want: [base(2.6)] },
    { codes: ["base_too_thick"], want: [base(2.6)] },
    { codes: ["base_off_layers"], want: [base(2.6)] },
    { codes: ["base_below_first_layer"], want: [base(2.6)] },
    { codes: ["tab_too_thick"], want: [base(2.6)] },
    { codes: ["tab_too_loose"], want: [base(2.6)] },
    { codes: ["raise_below_layer"], want: [raise] },
    { codes: ["not_raised"], want: [raise] },
    { codes: ["not_raised", "base_too_thin", "base_off_layers"], want: [base(2.6), raise] },
    { codes: ["no_tower_space"], want: [medium] },
    {
      codes: ["exceeds_bed", "no_tower_space"],
      params: { heightMm: 171, tab: true },
      want: [height(170), medium],
    },
    // 縦だけが直せる
    { codes: ["exceeds_bed"], params: { heightMm: 180 }, want: [] },
    { codes: ["exceeds_bed"], params: { heightMm: 181 }, want: [height(180)] },
    { codes: ["exceeds_bed"], params: { heightMm: 170, tab: true }, want: [] },
    { codes: ["exceeds_bed"], params: { heightMm: 171, tab: true }, want: [height(170)] },
    { codes: [], params: { heightMm: 171, tab: true }, want: [] },
  ])("$codes、$params なら $want", ({ codes, params, want }) => {
    expect(quickFixes(codes, { ...defaultParams, ...params })).toStrictEqual(want);
  });

  // 層の境目は、初層にピッチを足していった高さ
  it.each([
    { firstLayerMm: 0.2, layerMm: 0.2, want: 2.6 },
    { firstLayerMm: 0.3, layerMm: 0.2, want: 2.5 },
    { firstLayerMm: 0.3, layerMm: 0.3, want: 2.7 },
    { firstLayerMm: 0.2, layerMm: 0.44, want: 2.4 },
    { firstLayerMm: 0.4, layerMm: 0.6, want: 2.8 },
    { firstLayerMm: 0.5, layerMm: 0.6, want: 2.9 },
    { firstLayerMm: 0.1, layerMm: 0.58, want: 3 },
    { firstLayerMm: 0.08, layerMm: 0.6, want: undefined },
  ])(
    "初層 $firstLayerMm・ピッチ $layerMm なら、土台の候補は $want",
    ({ firstLayerMm, layerMm, want }) => {
      expect(
        quickFixes(["base_off_layers"], { ...defaultParams, firstLayerMm, layerMm }),
      ).toStrictEqual(want === undefined ? [] : [base(want)]);
    },
  );
});
