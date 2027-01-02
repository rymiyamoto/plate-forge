export type FontId = "mplusRounded1c" | "zenMaruGothic" | "notoSansJp";

export interface Font {
  label: string;
  // 長くキャッシュさせるので、名前にバージョンを入れる（docs/design/fonts.md）
  url: string;
  // バイト
  size: number;
}

export const fonts: Readonly<Record<FontId, Font>> = {
  mplusRounded1c: {
    label: "M PLUS Rounded 1c",
    url: "/fonts/MPLUSRounded1c-Bold-1.060.ttf",
    size: 3_542_384,
  },
  zenMaruGothic: {
    label: "Zen Maru Gothic",
    url: "/fonts/ZenMaruGothic-Bold-1.001.ttf",
    size: 3_779_008,
  },
  notoSansJp: {
    label: "Noto Sans JP",
    url: "/fonts/NotoSansJP-Bold-2.004.otf",
    size: 4_656_448,
  },
};

export const defaultFont: FontId = "mplusRounded1c";
