// 図の 1 列の幅と、図形を収める四角の一辺。SVG の単位
export const columnWidth = 76;
export const boxSize = 72;

// 大（160 mm）までは縮尺を変えない。小・中・大で、CD と文庫本でなくプレートの大きさが変わって見える
const fixedScaleMm = 160;

const cdMm = 120;
// A6
const bookMm = { width: 105, height: 148 };

export interface ScaleItem {
  name: string;
  // 単位は mm
  size: string;
  // 列の中央に置き、下の端をそろえる。描けなければ無い
  shape?: { x: number; y: number; width: number; height: number; radius: number };
}

interface Outline {
  width: number;
  height: number;
  radius?: number;
}

// 欄が空なら "" が渡ってくる
const drawable = (mm: number): boolean => Number.isFinite(mm) && mm > 0;

export function scaleItems(widthMm: number, heightMm: number): ScaleItem[] {
  const hasPlate = drawable(widthMm) && drawable(heightMm);
  const scale = boxSize / Math.max(fixedScaleMm, ...(hasPlate ? [widthMm, heightMm] : []));
  const place = (column: number, { width, height, radius = 0 }: Outline) => ({
    x: (column + 0.5) * columnWidth - (width * scale) / 2,
    y: boxSize - height * scale,
    width: width * scale,
    height: height * scale,
    radius: radius * scale,
  });
  return [
    hasPlate
      ? {
          name: "プレート",
          size: `${widthMm} × ${heightMm}`,
          shape: place(0, { width: widthMm, height: heightMm }),
        }
      : { name: "プレート", size: "—" },
    {
      name: "CD",
      size: `直径 ${cdMm}`,
      shape: place(1, { width: cdMm, height: cdMm, radius: cdMm / 2 }),
    },
    {
      name: "文庫本",
      size: `${bookMm.width} × ${bookMm.height}`,
      shape: place(2, bookMm),
    },
  ];
}
