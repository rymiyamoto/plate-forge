import { computed, onScopeDispose, shallowReactive, watch } from "vue";
import type { ComputedRef } from "vue";

import { fetchFont } from "../files/fontFile";
import { fonts } from "../model/font";
import type { FontId } from "../model/font";
import { logFailure } from "../model/logFailure";
import type { Message } from "../model/message";

export interface FontLoader {
  // 今選んでいるフォントの中身。同じフォントなら、いつも同じ配列
  font: ComputedRef<Uint8Array | undefined>;
  loading: ComputedRef<boolean>;
  error: ComputedRef<Message | undefined>;
  retry: () => void;
}

// wanted は選んでいるフォント。要らないあいだは undefined にすると取りに行かない。
// 結果はフォントごとに分けて持つので、遅れて届いても今の選択とは混ざらない
export function useFont(wanted: () => FontId | undefined): FontLoader {
  const loaded = shallowReactive(new Map<FontId, Uint8Array>());
  const errors = shallowReactive(new Map<FontId, Message>());
  const inFlight = new Map<FontId, AbortController>();

  async function load(id: FontId) {
    if (loaded.has(id) || inFlight.has(id)) {
      return;
    }
    // 違う中身が返ったときも長くキャッシュに残るので、失敗のあとはキャッシュを読まない
    const cache = errors.delete(id) ? "reload" : "default";
    const abort = new AbortController();
    inFlight.set(id, abort);
    const font = fonts[id];
    try {
      loaded.set(id, await fetchFont(font, cache, abort));
    } catch (error_) {
      // 中断したときに投げられる値は、ブラウザによっては中断の理由と違う
      const cause: unknown = abort.signal.aborted ? abort.signal.reason : error_;
      logFailure("フォントを読み込めませんでした", cause);
      errors.set(id, {
        title: `${font.label} を読み込めませんでした`,
        details: [
          "読み込みが完了するまで、文字は表示されず、保存もできません",
          "通信を確認して再試行してください",
          "解決しない場合は、ページを再読み込みするか、別のフォントを選択してください",
          "文字を削除すると、文字なしで保存できます",
        ],
      });
    } finally {
      inFlight.delete(id);
    }
  }

  function retry() {
    const id = wanted();
    if (id) {
      load(id);
    }
  }

  watch(wanted, retry, { immediate: true });
  onScopeDispose(() => {
    for (const abort of inFlight.values()) {
      abort.abort();
    }
  });

  const pick = <T>(map: Map<FontId, T>) => {
    const id = wanted();
    return id && map.get(id);
  };
  const font = computed(() => pick(loaded));
  const error = computed(() => pick(errors));
  const loading = computed(() => Boolean(wanted()) && !font.value && !error.value);

  return { font, loading, error, retry };
}
