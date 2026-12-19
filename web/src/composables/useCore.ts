import { ref, shallowRef } from "vue";
import type { GenerateResult, PlateParams, WorkerResponse } from "../core/types";

/** Talks to the core Web Worker. Only the latest request's result is kept. */
export function useCore() {
  const worker = new Worker(new URL("../worker/core.worker.ts", import.meta.url));
  const version = ref<string>();
  const result = shallowRef<GenerateResult>();
  const error = ref<string>();
  const busy = ref(false);
  let lastId = 0;

  worker.onmessage = (ev: MessageEvent<WorkerResponse>) => {
    const msg = ev.data;
    switch (msg.type) {
      case "ready":
        version.value = msg.version;
        break;
      case "result":
        if (msg.id !== lastId) return;
        busy.value = false;
        error.value = undefined;
        result.value = msg.result;
        break;
      case "error":
        if (msg.id !== undefined && msg.id !== lastId) return;
        busy.value = false;
        error.value = msg.message;
        break;
    }
  };

  function generate(params: PlateParams, svg?: Uint8Array) {
    busy.value = true;
    worker.postMessage({ type: "generate", id: ++lastId, params: { ...params }, svg });
  }

  return { version, result, error, busy, generate, terminate: () => worker.terminate() };
}
