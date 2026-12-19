const fs = require('fs');
const [,, execJs, wasmPath, fontPath] = process.argv;
require(execJs);
(async () => {
  const go = new Go();
  const t0 = performance.now();
  const { instance } = await WebAssembly.instantiate(fs.readFileSync(wasmPath), go.importObject);
  go.run(instance);
  const tInit = performance.now() - t0;
  const font = new Uint8Array(fs.readFileSync(fontPath));
  const text = 'プレートForge 漢字テスト';
  const times = [];
  let r;
  for (let i = 0; i < 10; i++) { const t = performance.now(); r = pfGenerate(text, font); times.push(performance.now() - t); }
  times.sort((a, b) => a - b);
  const mem = (instance.exports.mem || instance.exports.memory).buffer.byteLength;
  console.log(JSON.stringify({ wasm: wasmPath.split('/').pop(), initMs: +tInit.toFixed(1), first: +times[0].toFixed(1), median: +times[5].toFixed(1), max: +times[9].toFixed(1), tris: r.tris, memMB: +(mem/1048576).toFixed(1) }));
  process.exit(0);
})();
