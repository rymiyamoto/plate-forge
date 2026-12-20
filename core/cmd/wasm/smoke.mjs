// node smoke.mjs <wasm_exec.js> <core.wasm>。wasm_exec.js はビルドした Go（TinyGo か標準 Go）に合ったものを渡す
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { resolve } from "node:path";

const [execJs, wasmPath] = process.argv.slice(2);
if (!execJs || !wasmPath) {
  console.error("usage: node smoke.mjs <wasm_exec.js> <core.wasm>");
  process.exit(2);
}

createRequire(import.meta.url)(resolve(execJs));
const go = new globalThis.Go();
const { instance } = await WebAssembly.instantiate(readFileSync(wasmPath), go.importObject);
go.run(instance);
for (let i = 0; i < 100 && !globalThis.plateForge; i++) {
  await new Promise((r) => setTimeout(r, 10));
}
const pf = globalThis.plateForge;
assert.ok(pf, "plateForge が置かれていない");
// 書き出す名前は TinyGo が memory、標準 Go が mem
const memory = instance.exports.memory ?? instance.exports.mem;
assert.ok(memory instanceof WebAssembly.Memory, "WASM のメモリが見つからない");

let failed = 0;
function check(name, fn) {
  try {
    fn();
    console.log(`ok   ${name}`);
  } catch (e) {
    failed++;
    console.log(`FAIL ${name}\n     ${String(e.message).split("\n").join("\n     ")}`);
  }
}

function expectParts(r, wantWarnings, wantFirstVertex) {
  assert.equal(r.error, undefined, `error: ${r.error}`);
  assert.equal(r.parts.length, 1);
  assert.equal(r.parts[0].name, "base");
  assert.equal(r.parts[0].filament, 1);
  assert.ok(r.parts[0].positions instanceof Float32Array);
  assert.equal(r.parts[0].positions.length, 12 * 9);
  assert.deepEqual(Array.from(r.parts[0].positions.slice(0, 3)), wantFirstVertex);
  assert.deepEqual(Array.from(r.warnings), wantWarnings);
}

function expectError(r, pattern) {
  assert.equal(r.parts, undefined);
  assert.equal(typeof r.error, "string");
  assert.match(r.error, pattern);
  // recover した panic を、期待どおりのエラーとして通さない
  assert.doesNotMatch(r.error, /internal error/);
}

check("version", () => assert.equal(typeof pf.version(), "string"));

const transferred = () => {
  const svg = new Uint8Array([60, 115]);
  structuredClone(svg, { transfer: [svg.buffer] });
  return svg;
};
const okCases = [
  { name: "既定値", args: ["{}"], warnings: [], first: [-85, -50, 0] },
  { name: "一部の項目だけ", args: ['{"widthMm":120}'], warnings: [], first: [-60, -50, 0] },
  { name: "幅が最小", args: ['{"widthMm":0.1}'], warnings: [], first: [-0.05, -50, 0] },
  { name: "幅が中ほど", args: ['{"widthMm":500}'], warnings: ["exceeds_bed"], first: [-250, -50, 0] },
  { name: "幅が最大", args: ['{"widthMm":1000}'], warnings: ["exceeds_bed"], first: [-500, -50, 0] },
  { name: "警告", args: ['{"widthMm":200,"baseMm":2}'], warnings: ["exceeds_bed", "base_too_thin"], first: [-100, -50, 0] },
  { name: "svg に Uint8Array", args: ["{}", new Uint8Array([60, 115])], warnings: ["svg_not_supported"], first: [-85, -50, 0] },
  { name: "svg に 1 バイトの Uint8Array", args: ["{}", new Uint8Array([60])], warnings: ["svg_not_supported"], first: [-85, -50, 0] },
  { name: "svg に null", args: ["{}", null], warnings: [], first: [-85, -50, 0] },
  { name: "svg に長さ 0 の Uint8Array", args: ["{}", new Uint8Array(0)], warnings: [], first: [-85, -50, 0] },
  { name: "svg に送り出し済みの Uint8Array", args: ["{}", transferred()], warnings: [], first: [-85, -50, 0] },
  { name: "svg に undefined", args: ["{}", undefined], warnings: [], first: [-85, -50, 0] },
];
for (const { name, args, warnings, first } of okCases) {
  check(name, () => expectParts(pf.generate(...args), warnings, first.map(Math.fround)));
}

check("positions は WASM のメモリのビューではない", () => {
  const { positions } = pf.generate("{}").parts[0];
  // ビューだと、次の呼び出しやメモリの拡張で中身が変わったり、Worker から転送できなかったりする
  assert.ok(positions.buffer !== memory.buffer, "positions.buffer が WASM のメモリと同じ");
});
check("positions を転送できる", () => {
  const { positions } = pf.generate("{}").parts[0];
  const moved = structuredClone(positions, { transfer: [positions.buffer] });
  assert.equal(positions.length, 0, "転送元が切り離されていない");
  assert.equal(moved.length, 12 * 9);
  assert.deepEqual(Array.from(moved.slice(0, 3)), [-85, -50, 0]);
});

const errorCases = [
  { name: "引数なし", args: [], pattern: /paramsJSON/ },
  { name: "文字列でない", args: [{}], pattern: /paramsJSON/ },
  { name: "壊れた JSON", args: ["{"], pattern: /invalid params/ },
  { name: "最上位が null", args: ["null"], pattern: /invalid params/ },
  { name: "最上位が配列", args: ["[]"], pattern: /invalid params/ },
  { name: "知らないキー", args: ['{"width":10}'], pattern: /unknown key/ },
  { name: "大文字小文字違い", args: ['{"WIDTHMM":10}'], pattern: /unknown key/ },
  { name: "小文字だけ", args: ['{"widthmm":10}'], pattern: /unknown key/ },
  { name: "重複キー", args: ['{"widthMm":1,"widthMm":2}'], pattern: /duplicate key/ },
  {
    name: "項目が null（JS の NaN）",
    args: [JSON.stringify({ widthMm: NaN })],
    pattern: /^generate: invalid params: widthMm must be a number/,
  },
  { name: "後ろの余計なデータ", args: ["{} {}"], pattern: /unexpected data/ },
  { name: "負の値", args: ['{"heightMm":-1}'], pattern: /^generate: invalid params: heightMm must be between/ },
  { name: "幅が最小のすぐ下", args: ['{"widthMm":0.09999999999999999}'], pattern: /^generate: invalid params: widthMm must be between/ },
  { name: "幅が最大のすぐ上", args: ['{"widthMm":1000.0000000000001}'], pattern: /^generate: invalid params: widthMm must be between/ },
  { name: "巨大な値", args: ['{"widthMm":1e39}'], pattern: /^generate: invalid params: widthMm must be between/ },
  { name: "float64 にも入らない値", args: ['{"widthMm":1e400}'], pattern: /invalid params/ },
  { name: "小さすぎる値", args: ['{"widthMm":1e-50}'], pattern: /^generate: invalid params: widthMm must be between/ },
  { name: "svg に文字列", args: ["{}", "<svg/>"], pattern: /must be a Uint8Array/ },
  { name: "svg に配列", args: ["{}", [60, 115]], pattern: /must be a Uint8Array/ },
];
for (const { name, args, pattern } of errorCases) {
  check(name, () => expectError(pf.generate(...args), pattern));
}

check("エラーを返したあとも使える（panic のあとは見ていない）", () => expectParts(pf.generate("{}"), [], [-85, -50, 0]));
// 例外のあとの状態は保証しないので最後に置く（呼び出し側は Worker を作り直す）
check("Uint8Array の検査を通るが読めない svg は例外", () =>
  assert.throws(() => pf.generate("{}", Object.create(Uint8Array.prototype)), TypeError));

if (failed > 0) {
  console.error(`${failed} 件失敗`);
  process.exit(1);
}
