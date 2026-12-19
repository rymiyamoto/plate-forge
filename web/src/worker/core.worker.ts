/// <reference lib="webworker" />
// Runs the Go core (TinyGo WASM) off the main thread.
// This is a classic worker so that TinyGo's wasm_exec.js can be loaded as-is with
// importScripts. Bundling it breaks its Node.js detection (it patches `require`).
import type { GenerateResult, PlatePart, WorkerRequest, WorkerResponse } from "../core/types";

interface CoreApi {
  generate(paramsJSON: string, svg?: Uint8Array): GenerateResult | { error: string };
  version(): string;
}

declare const self: DedicatedWorkerGlobalScope & { plateForge?: CoreApi };

// Both files are copied to web/public/wasm/ by `make wasm`.
const wasmExecUrl = "/wasm/wasm_exec.js";
const wasmUrl = "/wasm/core.wasm";

function post(msg: WorkerResponse, transfer: Transferable[] = []) {
  self.postMessage(msg, transfer);
}

async function load(): Promise<CoreApi> {
  self.importScripts(wasmExecUrl);
  const go = new Go();
  const { instance } = await WebAssembly.instantiateStreaming(fetch(wasmUrl), go.importObject);
  // main() blocks forever (select {}), so do not await run().
  void go.run(instance);
  if (!self.plateForge) throw new Error("core did not register plateForge");
  return self.plateForge;
}

const ready = load();

ready.then(
  (core) => post({ type: "ready", version: core.version() }),
  (err: unknown) => post({ type: "error", message: `WASM の読み込みに失敗しました: ${String(err)}` }),
);

self.onmessage = async (ev: MessageEvent<WorkerRequest>) => {
  const req = ev.data;
  const core = await ready;
  if (req.type !== "generate") return;
  const res = core.generate(JSON.stringify(req.params), req.svg);
  if ("error" in res) {
    post({ type: "error", id: req.id, message: res.error });
    return;
  }
  const parts: PlatePart[] = res.parts.map((p) => ({ ...p }));
  post(
    { type: "result", id: req.id, result: { parts, warnings: res.warnings } },
    parts.map((p) => p.positions.buffer),
  );
};
