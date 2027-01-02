// node gc.mjs <調べる側の wasm_exec.js> <wasm> <標準の Go の wasm_exec.js> <wasm>
// 使用中のメモリを GC が回収すると形が黙って変わるので、同じコードを標準の Go で動かした結果と比べる
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { resolve } from "node:path";
import { isDeepStrictEqual } from "node:util";

import { dataURI, pngOf } from "./png.mjs";
import { ttfOf } from "./ttf.mjs";

async function load(execJs, wasmPath) {
  globalThis.plateForge = undefined;
  createRequire(import.meta.url)(resolve(execJs));
  const go = new globalThis.Go();
  const { instance } = await WebAssembly.instantiate(readFileSync(wasmPath), go.importObject);
  go.run(instance);
  for (let i = 0; i < 100 && !globalThis.plateForge; i++) {
    await new Promise((r) => setTimeout(r, 10));
  }
  assert.ok(globalThis.plateForge, `${wasmPath}: plateForge が置かれていない`);
  return { core: globalThis.plateForge, exports: instance.exports };
}

// 実行するたびに同じ形になるよう、シードを固定した乱数を使う
function svgOf(n, shape) {
  let seed = n;
  const at = (max) => (((seed = (seed * 48271) % 2147483647) / 2147483647) * max).toFixed(1);
  const points = (count) => Array.from({ length: count * 2 }, () => at(1000)).join(" ");
  const body = Array.from({ length: n }, (_, i) => shape(at, points, i)).join("");
  return new TextEncoder().encode(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 1000">${body}</svg>`);
}
const circle = (at) => `<circle cx="${at(1000)}" cy="${at(1000)}" r="${at(9)}"/>`;
const shapes = [
  (_, points) => `<path d="M${points(1)}C${points(3)}Q${points(2)}A30 50 20 0 1 ${points(1)}Z"/>`,
  (at) => `<path fill-rule="evenodd" d="M${at(900)} ${at(900)}h90v90h-90Zm20 45a20 20 0 1 0 40 0a20 20 0 1 0 -40 0Z"/>`,
  (at) => `<g transform="rotate(${at(90)})" style="fill:white"><ellipse cx="${at(1000)}" cy="${at(1000)}" rx="60" ry="30"/></g>`,
  circle,
];
// 縁に階調のある、太さ 6 画素の輪
const ripple = pngOf(200, 200, (x, y) => {
  const off = Math.abs((Math.hypot(x - 99.5, y - 99.5) % 20) - 10);
  return Math.min(Math.max((off - 2.5) * 255, 0), 255);
});
const image = () =>
  `<defs><pattern id="p" width=".5" height=".5" viewBox="0 0 200 200"><image href="${dataURI(ripple)}"/></pattern></defs>` +
  `<circle cx="500" cy="500" r="480" fill="url(#p)"/>`;
// 字形ごとに違う、曲線の輪が 3 つずつ
const letters = Array.from({ length: 12 }, (_, i) => String.fromCodePoint(0x4e00 + i));
const font = ttfOf(
  letters.map((char, i) => {
    let seed = i + 1;
    const at = () => Math.floor(((seed = (seed * 48271) % 2147483647) / 2147483647) * 1000);
    const contours = Array.from({ length: 3 }, () => Array.from({ length: 6 }, (_, k) => [at(), at(), k % 2 === 1]));
    return { char, advance: 1000, contours };
  }),
);
const text = JSON.stringify({ text: `${letters.join("")}\n${letters.toReversed().join("")}` });
const cases = [
  { name: "円が 1 個", logo: svgOf(1, circle) },
  { name: "円が 100 個", logo: svgOf(100, circle) },
  { name: "円が 300 個", logo: svgOf(300, circle) },
  { name: "曲線・穴・白い塗り・円が 40 個ずつ", logo: svgOf(160, (at, points, i) => shapes[i % 4](at, points)) },
  { name: "画像を 4 枚並べた模様", logo: svgOf(1, image) },
  { name: "PNG", logo: ripple },
  { name: "文字が 24 字", params: text },
  { name: "円が 1 個と文字が 24 字", params: text, logo: svgOf(1, circle), parts: 3 },
];

const [execJs, wasm, stdExecJs, stdWasm] = process.argv.slice(2);
const checked = await load(execJs, wasm);
const std = await load(stdExecJs, stdWasm);
const summary = (r) => r.error ?? `三角形 ${r.parts.map((p) => p.positions.length / 9).join("・")} 枚`;
for (const { core } of [checked, std]) {
  assert.deepEqual(core.setFont(font), {});
}
let failed = 0;
for (const { name, params = "{}", logo, parts = 2 } of cases) {
  const want = std.core.generate(params, logo);
  assert.equal(want.parts?.length, parts, `${name}: 標準の Go で部品がそろわない`);
  const got = checked.core.generate(params, logo);
  const files = ["stl", "3mf"].filter((format) => {
    const file = std.core.export(format, params, logo);
    assert.ok(file.data?.length > 0, `${name}: 標準の Go で ${format} ができない`);
    return !isDeepStrictEqual(checked.core.export(format, params, logo), file);
  });
  const same = isDeepStrictEqual(got, want) && files.length === 0;
  failed += same ? 0 : 1;
  console.log(`${same ? "ok  " : "FAIL"} ${name}: ${summary(got)}（標準の Go は ${summary(want)}）${files.map((f) => `・${f} が違う`).join("")}`);
}
const { gcRuns, gcProbe } = checked.exports;
assert.ok(gcRuns && gcProbe, `${wasm}: gcRuns か gcProbe が無い。make wasm-gc で作ったものか確かめる`);
// 差し替えた GC の実装が使われていないと、誤りがあっても通る
const runs = gcRuns();
assert.ok(runs >= 1000, `GC が頻繁に走っていない（${runs} 回）。差し替えた GC の実装が使われているか確かめる`);

const rounds = 1000;
const broken = gcProbe(rounds);
const probeRuns = gcRuns() - runs;
console.log(`${broken === 0 ? "ok  " : "FAIL"} プローブ: ${rounds} 回のうち ${broken} 回壊れた（GC は ${probeRuns} 回）`);
assert.ok(probeRuns >= 100, `プローブの実行中に GC が頻繁に走っていない（${probeRuns} 回）`);
assert.equal(failed, 0, `${failed} 件が標準の Go と違う`);
assert.equal(broken, 0, "プローブの形が壊れた。リンク時のインライン化を止めるフラグ（tools/cmd/wasmtool/build.go の linkFlags）が効いていない");
process.exit(0);
