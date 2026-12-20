// wasm_exec.js が globalThis に置く
declare class Go {
  importObject: WebAssembly.Imports;
  exited: boolean;
  run(instance: WebAssembly.Instance): Promise<unknown>;
}
