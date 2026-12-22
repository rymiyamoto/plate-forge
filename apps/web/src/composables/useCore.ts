import { computed, onScopeDispose, ref, shallowRef } from "vue";
import type { ComputedRef, Ref, ShallowRef } from "vue";

import { createCoreClient, sameInput } from "../core/coreClient";
import type { CoreInput } from "../core/protocol";
import type { GenerateResult, PlateParams } from "../model/plate";

export interface Core {
  version: Ref<string | undefined>;
  result: ShallowRef<GenerateResult | undefined>;
  error: ComputedRef<string | undefined>;
  fatal: Ref<string | undefined>;
  stale: ComputedRef<boolean>;
  busy: Ref<boolean>;
  retryable: ComputedRef<boolean>;
  retrying: Ref<boolean>;
  loadedBytes: Ref<number | undefined>;
  generate: (params: PlateParams, svg?: Uint8Array) => void;
  retry: () => void;
}

export function useCore(): Core {
  const version = ref<string>();
  const result = shallowRef<GenerateResult>();
  const lastError = ref<string>();
  // retry まで要求を送らない
  const fatal = ref<string>();
  const busy = ref(false);
  const loadedBytes = ref<number>();
  const resultInput = shallowRef<CoreInput>();
  const latestInput = shallowRef<CoreInput>();
  const failedInput = shallowRef<CoreInput>();
  const failedLatest = computed(() => sameInput(failedInput.value, latestInput.value));
  // panic やタイムアウトによる失敗。同じ入力でも次は通りうるので、再試行を出す
  const crashed = ref(false);
  // 再試行を押してから、その結果か失敗が届くまで。別の入力を送るか fatal になったら下ろす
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
      busy.value = true;
    },
    waiting() {
      busy.value = true;
    },
    result(input, r) {
      busy.value = false;
      lastError.value = undefined;
      retrying.value = false;
      result.value = r;
      resultInput.value = input;
    },
    inputError(input, message) {
      busy.value = false;
      failedInput.value = input;
      lastError.value = message;
      crashed.value = false;
      retrying.value = false;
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
    stopped() {
      busy.value = false;
      loadedBytes.value = undefined;
    },
  });

  function generate(params: PlateParams, svg?: Uint8Array) {
    const paramsJSON = JSON.stringify(params);
    const input = svg ? { paramsJSON, svg } : { paramsJSON };
    latestInput.value = input;
    retrying.value = false;
    client.send(input);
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
    generate,
    retry,
  };
}
