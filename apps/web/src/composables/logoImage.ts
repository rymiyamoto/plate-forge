export interface Size {
  width: number;
  height: number;
}

// コアが 1 枚を 1 秒ほどで読める大きさ。プレートの上では 0.1 mm より細かく、縮めても形は変わらない
export const maxPixels = 2048 * 2048;

// Safari の canvas の一辺の上限
const maxSide = 16_384;

export function fitPixels({ width, height }: Size): Size {
  const scale = Math.min(
    1,
    Math.sqrt(maxPixels / (width * height)),
    maxSide / Math.max(width, height),
  );
  return {
    width: Math.max(1, Math.floor(width * scale)),
    height: Math.max(1, Math.floor(height * scale)),
  };
}

// 先頭のチャンク（IHDR）の寸法。切れていれば画素数を 0 とみなし、断るのはコアに任せる
export function pngPixels(png: Uint8Array<ArrayBuffer>): number {
  const [widthAt, heightAt, end] = [16, 20, 24];
  if (png.byteLength < end) {
    return 0;
  }
  const view = new DataView(png.buffer);
  return view.getUint32(widthAt) * view.getUint32(heightAt);
}

// JPEG の向き（EXIF）を直し、maxPixels に収まる PNG にする。透明な所は残る
export async function convertToPng(image: Blob): Promise<Uint8Array> {
  const bitmap = await createImageBitmap(image, { imageOrientation: "from-image" });
  try {
    const { width, height } = fitPixels(bitmap);
    const canvas = new OffscreenCanvas(width, height);
    const context = canvas.getContext("2d");
    if (!context) {
      throw new Error("canvas を使えません");
    }
    context.imageSmoothingQuality = "high";
    context.drawImage(bitmap, 0, 0, width, height);
    const png = await canvas.convertToBlob({ type: "image/png" });
    return new Uint8Array(await png.arrayBuffer());
  } finally {
    bitmap.close();
  }
}
