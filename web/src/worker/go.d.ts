// wasm_exec.js（TinyGo か標準 Go の）が importScripts で globalThis に置くクラス
declare class Go {
  importObject: WebAssembly.Imports;
  // main が終わるか、標準 Go のビルドで panic すると true になる
  exited: boolean;
  run(instance: WebAssembly.Instance): Promise<unknown>;
}
