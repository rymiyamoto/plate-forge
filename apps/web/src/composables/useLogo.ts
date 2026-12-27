import { ref, shallowRef } from "vue";
import type { Ref, ShallowRef } from "vue";

import { logFailure } from "../model/logFailure";
import type { Message } from "../model/message";
import { logoFormat } from "./logoFormat";
import {
  convertToPng,
  jpegSize,
  maxDecodePixels,
  maxDecodeSide,
  maxPixels,
  pixels,
  pngSize,
} from "./logoImage";
import { svgToUtf8 } from "./svgEncoding";

// packages/core/adapter/svg の maxBytes と合わせる。コアは PNG を画素の数だけで断るので、変換した PNG は超えてよい
export const maxFileBytes = 10 * 1024 * 1024;

export interface LogoFile {
  name: string;
  bytes: Uint8Array;
}

export interface Logo {
  logo: ShallowRef<LogoFile | undefined>;
  // 読んでいるファイルの名前
  reading: Ref<string | undefined>;
  error: ShallowRef<Message | undefined>;
  select: (file: File) => Promise<void>;
  clear: () => void;
}

function sizeError(name: string, size: number): Message | undefined {
  // コアは空のバイト列を「ロゴなし」として扱うので、選んだのに何も出ないままになる
  if (size === 0) {
    return { title: `${name} は空のファイルです`, details: ["書き出し直してから選んでください"] };
  }
  if (size > maxFileBytes) {
    return {
      title: `${name} は大きすぎます（上限は ${maxFileBytes / 1024 / 1024} MiB）`,
      details: [
        "画像（SVG に埋め込んだものも）を縮めるか、編集用のデータを除いて書き出してください",
      ],
    };
  }
  return undefined;
}

type Loaded = { bytes: Uint8Array } | { error: Message };

function loadSvg(name: string, raw: Uint8Array): Loaded {
  const bytes = svgToUtf8(raw);
  if (!bytes) {
    return {
      error: {
        title: `${name} の文字（UTF-16）を読めません`,
        details: ["ファイルが壊れているか、途中で切れています", "書き出し直してから選んでください"],
      },
    };
  }
  // UTF-8 に直すと、BOM だけなら空になり、日本語が多ければ大きくなる
  const error = sizeError(name, bytes.byteLength);
  return error ? { error } : { bytes };
}

function unreadable(name: string, cause: unknown): Loaded {
  logFailure("画像を読めませんでした", cause);
  return {
    error: {
      title: `${name} の画像を読めませんでした`,
      details: [
        "ファイルが壊れているか、画像が大きすぎます",
        "書き出し直すか、縮めてから選んでください",
      ],
    },
  };
}

async function loadImage(
  name: string,
  raw: Uint8Array<ArrayBuffer>,
  format: "png" | "jpeg",
): Promise<Loaded> {
  const size = format === "png" ? pngSize(raw) : jpegSize(raw);
  // canvas を通すと、読み出しに雑音を足すブラウザがあるので、小さい PNG はそのまま渡す。
  // 寸法の読めない PNG を断るのもコアに任せる
  if (format === "png" && (!size || pixels(size) <= maxPixels)) {
    return { bytes: raw };
  }
  if (!size) {
    return unreadable(name, "寸法を読めません");
  }
  // 小さなファイルでも数億画素にでき、展開するとタブがメモリ不足で落ちうる
  if (pixels(size) > maxDecodePixels) {
    return {
      error: {
        title: `${name} の画像は大きすぎます（${size.width} × ${size.height} 画素）`,
        details: [
          `上限は、${maxDecodeSide} × ${maxDecodeSide} 画素に相当する画素数です`,
          "縮めてから選んでください",
        ],
      },
    };
  }
  try {
    return { bytes: await convertToPng(new Blob([raw], { type: `image/${format}` })) };
  } catch (error) {
    return unreadable(name, error);
  }
}

// 読めなかったときは、前に選んだロゴをそのまま使う
export function useLogo(): Logo {
  const logo = shallowRef<LogoFile>();
  const reading = ref<string>();
  const error = shallowRef<Message>();
  let lastAction = 0;

  // 読み込みと変換は追い越しうるので、返した関数で、ほかの操作が後から来ていないかを確かめる
  function begin(): () => boolean {
    const action = ++lastAction;
    reading.value = undefined;
    error.value = undefined;
    return () => action === lastAction;
  }

  function finish(name: string, loaded: Loaded) {
    reading.value = undefined;
    if ("error" in loaded) {
      error.value = loaded.error;
    } else {
      logo.value = { name, bytes: loaded.bytes };
    }
  }

  async function select(file: File) {
    const { name } = file;
    const isLatest = begin();
    error.value = sizeError(name, file.size);
    if (error.value) {
      return;
    }
    reading.value = name;
    let raw: Uint8Array<ArrayBuffer>;
    try {
      raw = new Uint8Array(await file.arrayBuffer());
    } catch (error_) {
      logFailure("ファイルを読み込めませんでした", error_);
      if (isLatest()) {
        finish(name, {
          error: {
            title: `${name} を読み込めませんでした`,
            details: ["移動や削除をしていないかを確かめて、選び直してください"],
          },
        });
      }
      return;
    }
    if (!isLatest()) {
      return;
    }
    const format = logoFormat(raw);
    if (format === undefined) {
      finish(name, {
        error: {
          title: `${name} は読めない形式です`,
          details: ["SVG・PNG・JPG のどれかで書き出したファイルを選んでください"],
        },
      });
    } else if (format === "svg") {
      finish(name, loadSvg(name, raw));
    } else {
      const loaded = await loadImage(name, raw, format);
      if (isLatest()) {
        finish(name, loaded);
      }
    }
  }

  function clear() {
    begin();
    logo.value = undefined;
  }

  return { logo, reading, error, select, clear };
}
