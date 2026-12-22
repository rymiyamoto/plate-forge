import { computed, onScopeDispose, ref, shallowRef } from "vue";
import type { ComputedRef, Ref, ShallowRef } from "vue";

import { createCoreClient } from "../core/coreClient";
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
  generate: (params: PlateParams) => void;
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
  const resultJSON = ref<string>();
  const latestJSON = ref<string>();
  const failedJSON = ref<string>();
  // panic やタイムアウトによる失敗。同じ入力でも次は通りうるので、再試行を出す
  const crashed = ref(false);
  // 再試行を押してから、その結果か失敗が届くまで。別の入力を送るか fatal になったら下ろす
  const retrying = ref(false);
  // fatal のあいだは要求が送られず失敗の文が消えないので、別の入力に変えたら出さない
  const error = computed(() => {
    if (retrying.value || (fatal.value && failedJSON.value !== latestJSON.value)) {
      return;
    }
    return lastError.value;
  });
  const stale = computed(
    () =>
      (Boolean(lastError.value) && failedJSON.value === latestJSON.value) ||
      (Boolean(fatal.value) && resultJSON.value !== latestJSON.value),
  );
  const retryable = computed(
    () =>
      Boolean(fatal.value) ||
      (crashed.value &&
        !busy.value &&
        Boolean(lastError.value) &&
        failedJSON.value === latestJSON.value),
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
    result(paramsJSON, r) {
      busy.value = false;
      lastError.value = undefined;
      retrying.value = false;
      result.value = r;
      resultJSON.value = paramsJSON;
    },
    inputError(paramsJSON, message) {
      busy.value = false;
      failedJSON.value = paramsJSON;
      lastError.value = message;
      crashed.value = false;
      retrying.value = false;
    },
    crashed(paramsJSON, message) {
      failedJSON.value = paramsJSON;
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

  function generate(params: PlateParams) {
    const paramsJSON = JSON.stringify(params);
    latestJSON.value = paramsJSON;
    retrying.value = false;
    client.send(paramsJSON);
  }

  function retry() {
    if (fatal.value) {
      client.start();
      return;
    }
    if (!retryable.value || latestJSON.value === undefined) {
      return;
    }
    crashed.value = false;
    retrying.value = true;
    client.resend(latestJSON.value);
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
