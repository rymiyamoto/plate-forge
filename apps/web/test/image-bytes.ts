// 寸法までの PNG
export function pngOf(width: number, height: number, type = "IHDR"): Uint8Array<ArrayBuffer> {
  const bytes = Buffer.alloc(24);
  bytes.write("\u0089PNG\r\n\u001A\n", "latin1");
  bytes.write(type, 12, "latin1");
  bytes.writeUInt32BE(width, 16);
  bytes.writeUInt32BE(height, 20);
  return new Uint8Array(bytes);
}

export function segment(marker: number, body: readonly number[] | Uint8Array): number[] {
  const length = body.length + 2;
  return [0xff, marker, Math.floor(length / 256), length % 256, ...body];
}

export function frame(width: number, height: number, marker = 0xc0): number[] {
  const size = Buffer.alloc(4);
  size.writeUInt16BE(height, 0);
  size.writeUInt16BE(width, 2);
  return segment(marker, [8, ...size, 1, 1, 0x11, 0]);
}

export const cutJpeg = (...parts: number[][]): Uint8Array<ArrayBuffer> =>
  new Uint8Array([0xff, 0xd8, ...parts.flat()]);

// 画素のデータの始まりまでの JPEG
export const jpegOf = (...parts: number[][]): Uint8Array<ArrayBuffer> =>
  cutJpeg(...parts, segment(0xda, []));
