// Declared by TinyGo's wasm_exec.js, which the worker loads with importScripts.
declare class Go {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
}
