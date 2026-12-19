// WASM の入口（globalThis.plateForge）の約束を Node で確かめる。
// 使い方: node smoke.mjs <wasm_exec.js> <core.wasm>
// wasm_exec.js はビルドした Go（TinyGo か標準 Go）に合ったものを渡す
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { resolve } from "node:path";

const [execJs, wasmPath] = process.argv.slice(2);
if (!execJs || !wasmPath) {
  console.error("usage: node smoke.mjs <wasm_exec.js> <core.wasm>");
  process.exit(2);
}

// wasm_exec.js は globalThis.Go を置くだけの CommonJS のスクリプト
createRequire(import.meta.url)(resolve(execJs));
const go = new globalThis.Go();
const { instance } = await WebAssembly.instantiate(readFileSync(wasmPath), go.importObject);
go.run(instance);
// main が plateForge を置くまで待つ
for (let i = 0; i < 100 && !globalThis.plateForge; i++) {
  await new Promise((r) => setTimeout(r, 10));
}
const pf = globalThis.plateForge;
assert.ok(pf, "plateForge が置かれていない");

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
  // 直方体の 12 枚の三角形 × 3 頂点 × xyz
  assert.equal(r.parts[0].positions.length, 12 * 9);
  assert.deepEqual(Array.from(r.parts[0].positions.slice(0, 3)), wantFirstVertex);
  assert.deepEqual(Array.from(r.warnings), wantWarnings);
}

function expectError(r, pattern) {
  assert.equal(r.parts, undefined);
  assert.equal(typeof r.error, "string");
  assert.match(r.error, pattern);
}

check("version", () => assert.equal(typeof pf.version(), "string"));
check("既定値", () => expectParts(pf.generate("{}"), [], [-85, -50, 0]));
check("一部の項目だけ", () => expectParts(pf.generate('{"widthMm":120}'), [], [-60, -50, 0]));
check("警告", () =>
  expectParts(pf.generate('{"widthMm":200,"baseMm":2}'), ["exceeds_bed", "base_too_thin"], [-100, -50, 0]));
check("svg に Uint8Array", () =>
  expectParts(pf.generate("{}", new Uint8Array([60, 115])), ["svg_not_supported"], [-85, -50, 0]));
check("svg に null", () => expectParts(pf.generate("{}", null), [], [-85, -50, 0]));
check("svg に undefined", () => expectParts(pf.generate("{}", undefined), [], [-85, -50, 0]));

check("引数なし", () => expectError(pf.generate(), /paramsJSON/));
check("文字列でない", () => expectError(pf.generate({}), /paramsJSON/));
check("壊れた JSON", () => expectError(pf.generate("{"), /invalid params/));
check("最上位が null", () => expectError(pf.generate("null"), /invalid params/));
check("最上位が配列", () => expectError(pf.generate("[]"), /invalid params/));
check("知らないキー", () => expectError(pf.generate('{"width":10}'), /unknown key/));
check("大文字小文字違い", () => expectError(pf.generate('{"WIDTHMM":10}'), /unknown key/));
check("小文字だけ", () => expectError(pf.generate('{"widthmm":10}'), /unknown key/));
check("重複キー", () => expectError(pf.generate('{"widthMm":1,"widthMm":2}'), /duplicate key/));
check("項目が null（JS の NaN）", () =>
  expectError(pf.generate(JSON.stringify({ widthMm: NaN })), /widthMm must be a number/));
check("後ろの余計なデータ", () => expectError(pf.generate("{} {}"), /unexpected data/));
check("負の値", () => expectError(pf.generate('{"heightMm":-1}'), /heightMm must be between/));
check("巨大な値", () => expectError(pf.generate('{"widthMm":1e39}'), /widthMm must be between/));
check("float64 にも入らない値", () => expectError(pf.generate('{"widthMm":1e400}'), /invalid params/));
check("小さすぎる値", () => expectError(pf.generate('{"widthMm":1e-50}'), /widthMm must be between/));
check("svg に文字列", () => expectError(pf.generate("{}", "<svg/>"), /Uint8Array/));
check("svg に配列", () => expectError(pf.generate("{}", [60, 115]), /Uint8Array/));
check("エラーのあとも使える", () => expectParts(pf.generate("{}"), [], [-85, -50, 0]));

if (failed > 0) {
  console.error(`${failed} 件失敗`);
  process.exit(1);
}
// Go 側の main は戻らないので、明示的に終える
process.exit(0);
