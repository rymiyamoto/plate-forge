// 画面で仕上がりを確認するための色。STL・3MF には入れない
export interface PlateColors {
  base: string;
  raised: string;
}

export const colorChoices = [
  { name: "白", hex: "#f2f2f2" },
  { name: "黒", hex: "#2a2d31" },
  { name: "グレー", hex: "#8f979f" },
  { name: "赤", hex: "#c8372d" },
  { name: "黄", hex: "#e9b824" },
  { name: "緑", hex: "#2f8f5b" },
  { name: "青", hex: "#2b6cb0" },
] as const;

export const defaultColors: PlateColors = { base: "#f2f2f2", raised: "#2b6cb0" };
