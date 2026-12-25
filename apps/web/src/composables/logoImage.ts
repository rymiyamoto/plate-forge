export interface Size {
  width: number;
  height: number;
}

// コアが 1 枚を 1 秒ほどで読める大きさ。プレートの上では 0.1 mm より細かく、縮めても形は変わらない
export const maxPixels = 2048 * 2048;

// 展開すると 1 画素 4 バイトなので 256 MiB。スマホの 48 MP の写真は収まる
export const maxDecodeSide = 8192;
export const maxDecodePixels = maxDecodeSide * maxDecodeSide;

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

export const pixels = ({ width, height }: Size): number => width * height;

// 先頭のチャンクが IHDR でないか、途中で切れていれば undefined
export function pngSize(png: Uint8Array<ArrayBuffer>): Size | undefined {
  const [typeAt, widthAt, heightAt, end] = [12, 16, 20, 24];
  const ihdr = 0x49484452;
  const view = new DataView(png.buffer, png.byteOffset, png.byteLength);
  if (view.byteLength < end || view.getUint32(typeAt) !== ihdr) {
    return undefined;
  }
  return { width: view.getUint32(widthAt), height: view.getUint32(heightAt) };
}

// SOF0〜15 の範囲にある、寸法を持たない DHT・JPG・DAC
const notFrame = new Set([0xc4, 0xc8, 0xcc]);
const isFrame = (marker: number) => marker >= 0xc0 && marker <= 0xcf && !notFrame.has(marker);
// 0xFF の後ろの 0、TEM、RST0〜7 には、長さも中身もない
const isBare = (marker: number) => marker <= 0x01 || (marker >= 0xd0 && marker <= 0xd7);
const [startOfImage, endOfImage, startOfScan] = [0xd8, 0xd9, 0xda];

// 画素のデータ（SOS）より前にある SOF の寸法。読む場所がブラウザとずれると上限をすり抜けるので、
// 区切りの間のごみは libjpeg と同じく読み飛ばし、SOF が 2 つあれば（Safari は後のほうを使う）断る
export function jpegSize(jpeg: Uint8Array<ArrayBuffer>): Size | undefined {
  const view = new DataView(jpeg.buffer, jpeg.byteOffset, jpeg.byteLength);
  const [heightAt, widthAt, frameEnd] = [3, 5, 7];
  let size: Size | undefined;
  let at = jpeg.indexOf(0xff, 2);
  while (at !== -1) {
    // 0xFF はいくつ続いてもよい
    while (jpeg[at] === 0xff) {
      at++;
    }
    const marker = jpeg[at];
    at++;
    if (marker === startOfScan) {
      return size;
    }
    if (marker === undefined || marker === startOfImage || marker === endOfImage) {
      return undefined;
    }
    if (isFrame(marker)) {
      if (size || at + frameEnd > view.byteLength) {
        return undefined;
      }
      size = { width: view.getUint16(at + widthAt), height: view.getUint16(at + heightAt) };
      if (pixels(size) === 0) {
        return undefined;
      }
    }
    if (!isBare(marker)) {
      // 長さは、長さの 2 バイトを含む
      const length = at + 2 <= view.byteLength ? view.getUint16(at) : 0;
      if (length < 2) {
        return undefined;
      }
      at += length;
    }
    at = jpeg.indexOf(0xff, at);
  }
  return undefined;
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
