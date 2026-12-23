import { ref, shallowRef } from "vue";
import type { Ref, ShallowRef } from "vue";

// packages/core/adapter/svg の maxBytes と合わせる
export const maxSvgBytes = 10 * 1024 * 1024;

export interface LogoFile {
  name: string;
  bytes: Uint8Array;
}

export interface Logo {
  logo: ShallowRef<LogoFile | undefined>;
  // 読んでいるファイルの名前
  reading: Ref<string | undefined>;
  error: Ref<string | undefined>;
  select: (file: File) => Promise<void>;
  clear: () => void;
}

function sizeError(file: File): string | undefined {
  // コアは空のバイト列を「ロゴなし」として扱うので、選んだのに何も出ないままになる
  if (file.size === 0) {
    return `${file.name} は空のファイルです。書き出し直してから選んでください`;
  }
  if (file.size > maxSvgBytes) {
    return `${file.name} は大きすぎます（上限は ${maxSvgBytes / 1024 / 1024} MiB）。埋め込んだ画像や編集用のデータを除いて書き出してください`;
  }
  return undefined;
}

// 読めなかったときは、前に選んだロゴをそのまま使う
export function useLogo(): Logo {
  const logo = shallowRef<LogoFile>();
  const reading = ref<string>();
  const error = ref<string>();
  let lastAction = 0;

  // 読み込みは追い越しうるので、返した関数で、ほかの操作が後から来ていないかを確かめる
  function begin(): () => boolean {
    const action = ++lastAction;
    reading.value = undefined;
    error.value = undefined;
    return () => action === lastAction;
  }

  async function select(file: File) {
    const isLatest = begin();
    error.value = sizeError(file);
    if (error.value) {
      return;
    }
    reading.value = file.name;
    try {
      const bytes = new Uint8Array(await file.arrayBuffer());
      if (isLatest()) {
        logo.value = { name: file.name, bytes };
        reading.value = undefined;
      }
    } catch (error_) {
      if (isLatest()) {
        error.value = `${file.name} を読み込めませんでした。移動や削除をしていないかを確かめて、選び直してください（${String(error_)}）`;
        reading.value = undefined;
      }
    }
  }

  function clear() {
    begin();
    logo.value = undefined;
  }

  return { logo, reading, error, select, clear };
}
