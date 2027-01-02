import { computed, onScopeDispose, ref, shallowRef } from "vue";
import type { ComputedRef, Ref, ShallowRef } from "vue";

import { createCoreClient, sameInput } from "../core/coreClient";
import type { CoreInput } from "../core/protocol";
import { beginGeneration, endGeneration } from "../files/savedInputs";
import { exportFileName, saveFile } from "../files/saveFile";
import { logFailure } from "../model/logFailure";
import type { Message } from "../model/message";
import type { ExportFormat, GenerateResult, PlateParams } from "../model/plate";
import { coreText } from "../model/text";

export interface Core {
  version: Ref<string | undefined>;
  result: ShallowRef<GenerateResult | undefined>;
  error: ComputedRef<Message | undefined>;
  fatal: ShallowRef<Message | undefined>;
  stale: ComputedRef<boolean>;
  busy: Ref<boolean>;
  retryable: ComputedRef<boolean>;
  retrying: Ref<boolean>;
  loadedBytes: Ref<number | undefined>;
  // 文字があるのにフォントがなく、文字を抜いて生成している
  textOmitted: Ref<boolean>;
  // 結果が、いまの入力から作ったもの
  current: ComputedRef<boolean>;
  exportable: ComputedRef<boolean>;
  // 書き出しているファイルの名前
  exporting: Ref<string | undefined>;
  exportError: ShallowRef<Message | undefined>;
  exportFile: (format: ExportFormat, logoName?: string) => void;
  generate: (params: PlateParams, logo?: Uint8Array, font?: Uint8Array) => void;
  retry: () => void;
}

export function useCore(): Core {
  const version = ref<string>();
  const result = shallowRef<GenerateResult>();
  const lastError = shallowRef<Message>();
  // retry まで要求を送らない
  const fatal = shallowRef<Message>();
  const busy = ref(false);
  const loadedBytes = ref<number>();
  const resultInput = shallowRef<CoreInput>();
  const latestInput = shallowRef<CoreInput>();
  const failedInput = shallowRef<CoreInput>();
  const failedLatest = computed(() => sameInput(failedInput.value, latestInput.value));
  // panic やタイムアウトによる失敗。同じ入力でも次は通りうるので、再試行を出す
  const crashed = ref(false);
  // 再試行を押してから、その結果か失敗が届くまで。別の入力を送るか fatal になったら解除する
  const retrying = ref(false);
  // fatal のあいだは要求が送られず失敗の文が消えないので、別の入力に変えたら出さない
  const error = computed(() => {
    if (retrying.value || (fatal.value && !failedLatest.value)) {
      return;
    }
    return lastError.value;
  });
  const stale = computed(
    () =>
      (Boolean(lastError.value) && failedLatest.value) ||
      (Boolean(fatal.value) && !sameInput(resultInput.value, latestInput.value)),
  );
  const retryable = computed(
    () =>
      Boolean(fatal.value) ||
      (crashed.value && !busy.value && Boolean(lastError.value) && failedLatest.value),
  );

  const textOmitted = ref(false);
  // 生成が終わったときに残す、終わらなかった生成の回数
  let unfinished = 0;
  // 文字を抜いた結果も最新とみなさず、文字のないファイルを保存させない
  const current = computed(
    () =>
      result.value !== undefined &&
      !textOmitted.value &&
      sameInput(resultInput.value, latestInput.value) &&
      !busy.value &&
      !stale.value,
  );
  const exporting = ref<string>();
  const exportError = shallowRef<Message>();
  const exportable = computed(() => current.value && !fatal.value && !exporting.value);

  const client = createCoreClient({
    starting() {
      fatal.value = undefined;
    },
    progress(loaded) {
      loadedBytes.value = loaded;
    },
    ready(v) {
      loadedBytes.value = undefined;
      version.value = v;
    },
    sent() {
      const before = beginGeneration();
      // 文字を抜いた生成のあとには、文字を入れた生成が続く。そこで落ちる画像も数えられるよう、消さずに元の回数に戻す
      unfinished = textOmitted.value ? before : 0;
      busy.value = true;
    },
    waiting() {
      busy.value = true;
    },
    dropped() {
      busy.value = false;
    },
    result(input, r) {
      endGeneration(unfinished);
      busy.value = false;
      lastError.value = undefined;
      retrying.value = false;
      result.value = r;
      resultInput.value = input;
    },
    inputError(input, message) {
      endGeneration(unfinished);
      busy.value = false;
      failedInput.value = input;
      lastError.value = message;
      crashed.value = false;
      retrying.value = false;
    },
    exported(job, data) {
      exporting.value = undefined;
      // 投げたままにすると、コアの失敗とみなして止めてしまう
      try {
        saveFile(job.fileName, data);
      } catch (error_) {
        logFailure("ファイルを保存できませんでした", error_);
        exportError.value = {
          title: "ファイルを保存できませんでした",
          details: ["もう一度保存してください"],
        };
      }
    },
    exportFailed(message) {
      exporting.value = undefined;
      exportError.value = message;
    },
    crashed(input, message) {
      failedInput.value = input;
      lastError.value = message;
      crashed.value = true;
      retrying.value = false;
    },
    fatal(message) {
      retrying.value = false;
      fatal.value = message;
    },
    // 途中で落ちたときも時間切れも、ここを通る
    stopped() {
      endGeneration(unfinished);
      busy.value = false;
      loadedBytes.value = undefined;
    },
  });

  function generate(params: PlateParams, logo?: Uint8Array, font?: Uint8Array) {
    const { text: typed, textMm, ...size } = params;
    const text = coreText(typed);
    const input: CoreInput = {
      paramsJSON: JSON.stringify(text && font ? { ...size, text, textMm } : size),
      ...(logo && { logo }),
      ...(text && font && { font }),
    };
    textOmitted.value = Boolean(text) && !font;
    latestInput.value = input;
    retrying.value = false;
    exportError.value = undefined;
    client.send(input);
  }

  function exportFile(format: ExportFormat, logoName?: string) {
    if (!exportable.value || !latestInput.value) {
      return;
    }
    exportError.value = undefined;
    const fileName = exportFileName(logoName, format);
    exporting.value = fileName;
    client.exportFile({ input: latestInput.value, format, fileName });
  }

  function retry() {
    if (fatal.value) {
      client.start();
      return;
    }
    if (!retryable.value || !latestInput.value) {
      return;
    }
    crashed.value = false;
    retrying.value = true;
    client.resend(latestInput.value);
  }

  client.start();
  onScopeDispose(client.stop);

  return {
    version,
    result,
    error,
    fatal,
    stale,
    busy,
    retryable,
    retrying,
    loadedBytes,
    textOmitted,
    current,
    exportable,
    exporting,
    exportError,
    exportFile,
    generate,
    retry,
  };
}
