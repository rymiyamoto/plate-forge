import { vi } from "vitest";

interface Options {
  width: number;
  height: number;
  png?: Uint8Array<ArrayBuffer>;
  // 失敗させるところ
  fail?: "decode" | "context" | "encode";
}

// Node にない createImageBitmap と OffscreenCanvas を置き換え、呼ばれた順に記録する
export function fakeCanvas({
  width,
  height,
  png = new Uint8Array([1]),
  fail,
}: Options): unknown[][] {
  const calls: unknown[][] = [];
  const bitmap = { width, height, close: () => calls.push(["close"]) };
  const context = {
    imageSmoothingQuality: "low",
    drawImage: (image: unknown, ...rect: number[]) =>
      calls.push(["draw", image === bitmap, context.imageSmoothingQuality, ...rect]),
  };
  vi.stubGlobal("createImageBitmap", async (image: Blob, options: unknown) => {
    calls.push(["decode", image.type, [...new Uint8Array(await image.arrayBuffer())], options]);
    if (fail === "decode") {
      throw new DOMException("壊れている", "InvalidStateError");
    }
    return bitmap;
  });
  vi.stubGlobal(
    "OffscreenCanvas",
    class {
      constructor(...size: number[]) {
        calls.push(["canvas", ...size]);
      }
      getContext(kind: string) {
        return fail === "context" || kind !== "2d" ? null : context;
      }
      convertToBlob(options: unknown) {
        calls.push(["encode", options]);
        return fail === "encode"
          ? Promise.reject(new DOMException("書き出せない", "EncodingError"))
          : Promise.resolve(new Blob([png]));
      }
    },
  );
  return calls;
}
