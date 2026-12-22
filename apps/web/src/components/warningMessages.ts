// コアが返す警告のコードごとの文言。無いコードは、画面がそのまま出す
export const warningMessages: Record<string, string> = {
  exceeds_bed: "プレートが A1 mini のベッド（180 mm）より大きいです",
  base_too_thin: "土台の厚さが推奨の 2.4〜3.0 mm より薄いです",
  base_too_thick: "土台の厚さが推奨の 2.4〜3.0 mm より厚いです",
  svg_not_supported: "ロゴ（SVG）の押し出しにはまだ対応していないため、土台だけを作りました",
};
