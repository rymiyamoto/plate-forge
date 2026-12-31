import { ref, shallowRef } from "vue";
import type { Ref, ShallowRef } from "vue";

import { logoFormat } from "../files/logoFormat";
import {
  convertToPng,
  jpegSize,
  maxDecodePixels,
  maxDecodeSide,
  maxPixels,
  pixels,
  pngSize,
} from "../files/logoImage";
import type { LostReason, SavedLogo } from "../files/savedInputs";
import { svgToUtf8 } from "../files/svgEncoding";
import { logFailure } from "../model/logFailure";
import type { Message } from "../model/message";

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
  // エラーだけを消し、選んであるロゴは残す
  dismiss: () => void;
}

function sizeError(name: string, size: number): Message | undefined {
  // コアは空のバイト列を「ロゴなし」として扱うので、選んだのに何も出ないままになる
  if (size === 0) {
    return {
      title: `${name} は空のファイルです`,
      details: ["もう一度書き出してから選択してください"],
    };
  }
  if (size > maxFileBytes) {
    return {
      title: `${name} は大きすぎます（上限は ${maxFileBytes / 1024 / 1024} MiB）`,
      details: [
        "画像（SVG に埋め込んだ画像を含む）を縮小するか、編集用のデータを除いて書き出してください",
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
        title: `${name} の文字コード（UTF-16）を読み込めません`,
        details: [
          "ファイルが破損している可能性があります",
          "もう一度書き出してから選択してください",
        ],
      },
    };
  }
  // UTF-8 に直すと、BOM だけなら空になり、日本語が多ければ大きくなる
  const error = sizeError(name, bytes.byteLength);
  return error ? { error } : { bytes };
}

function unreadable(name: string, cause: unknown): Loaded {
  logFailure("画像を読み込めませんでした", cause);
  return {
    error: {
      title: `${name} の画像を読み込めませんでした`,
      details: [
        "ファイルが破損しているか、画像が大きすぎます",
        "もう一度書き出すか、縮小してから選択してください",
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
        title: `${name} の画像は大きすぎます（${size.width} × ${size.height} ピクセル）`,
        details: [
          `上限は ${maxDecodeSide} × ${maxDecodeSide} ピクセル相当です`,
          "縮小してから選択してください",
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

const lostErrors: Record<LostReason, (name: string) => Message> = {
  large: (name) => ({
    title: `${name} を復元できませんでした`,
    details: [
      "画像のファイルサイズが大きいと、ページの再読み込み後に復元できません",
      "もう一度選択してください",
    ],
  }),
  halted: (name) => ({
    title: `${name} の処理が完了しなかったため、画像の選択を解除しました`,
    details: [
      "画像が複雑すぎるか、大きすぎる可能性があります",
      "もう一度選択しても解決しない場合は、別の画像を選択してください",
    ],
  }),
};

// 再読み込みの前に選んでいたロゴ（saved）があれば、それから始める
export function useLogo(saved?: SavedLogo): Logo {
  const logo = shallowRef<LogoFile>();
  const reading = ref<string>();
  const error = shallowRef<Message>();
  if (saved && "bytes" in saved) {
    logo.value = saved;
  } else if (saved) {
    error.value = lostErrors[saved.lost](saved.name);
  }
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

  // 読めなかったときは、前に選んだロゴをそのまま使う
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
            details: ["ファイルが移動・削除されていないか確認して、もう一度選択してください"],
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
          title: `${name} は対応していない形式です`,
          details: ["SVG・PNG・JPG のいずれかのファイルを選択してください"],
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

  function dismiss() {
    error.value = undefined;
  }

  return { logo, reading, error, select, clear, dismiss };
}
