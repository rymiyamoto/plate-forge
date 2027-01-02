// node smoke.mjs <wasm_exec.js> <core.wasm>。wasm_exec.js はビルドした Go（TinyGo か標準 Go）に合ったものを渡す
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { resolve } from "node:path";
import { crc32 } from "node:zlib";

import { dataURI, pngOf } from "./png.mjs";
import { ttfOf } from "./ttf.mjs";

const [execJs, wasmPath] = process.argv.slice(2);
if (!execJs || !wasmPath) {
  console.error("usage: node smoke.mjs <wasm_exec.js> <core.wasm>");
  process.exit(2);
}

createRequire(import.meta.url)(resolve(execJs));
const wasm = readFileSync(wasmPath);
async function load() {
  delete globalThis.plateForge;
  const go = new globalThis.Go();
  const { instance } = await WebAssembly.instantiate(wasm, go.importObject);
  go.run(instance);
  for (let i = 0; i < 100 && !globalThis.plateForge; i++) {
    await new Promise((r) => setTimeout(r, 10));
  }
  const pf = globalThis.plateForge;
  assert.ok(pf, "plateForge が置かれていない");
  // 書き出す名前は TinyGo が memory、標準 Go が mem
  const memory = instance.exports.memory ?? instance.exports.mem;
  assert.ok(memory instanceof WebAssembly.Memory, "WASM のメモリが見つからない");
  return { pf, memory };
}
const { pf, memory } = await load();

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

// 閉じたメッシュの範囲と体積。どの辺も、逆向きの辺が同じ数だけあれば閉じている
function measure(positions) {
  const vertices = [];
  for (let i = 0; i < positions.length; i += 3) {
    vertices.push(Array.from(positions.slice(i, i + 3)));
  }
  const edges = new Map();
  let volume = 0;
  for (let i = 0; i < vertices.length; i += 3) {
    const [a, b, c] = vertices.slice(i, i + 3);
    for (const [from, to] of [[a, b], [b, c], [c, a]]) {
      const [key, step] = `${from}` < `${to}` ? [`${from} ${to}`, 1] : [`${to} ${from}`, -1];
      edges.set(key, (edges.get(key) ?? 0) + step);
    }
    volume +=
      (a[0] * (b[1] * c[2] - b[2] * c[1]) + a[1] * (b[2] * c[0] - b[0] * c[2]) + a[2] * (b[0] * c[1] - b[1] * c[0])) / 6;
  }
  const axes = [0, 1, 2].map((k) => vertices.map((v) => v[k]));
  return {
    closed: [...edges.values()].every((n) => n === 0),
    min: axes.map((v) => v.reduce((x, y) => Math.min(x, y))),
    max: axes.map((v) => v.reduce((x, y) => Math.max(x, y))),
    volume,
  };
}

// minTriangles は、点の多い形が粗くならずに通ったことを見るため
function expectLogo(part, { min, max, volume, tolerance, minTriangles = 0 }) {
  assert.equal(part.name, "logo");
  assert.equal(part.filament, 2);
  assert.ok(part.positions.length / 9 >= minTriangles, `三角形が ${part.positions.length / 9} 枚しかない`);
  expectSolid(part.positions, { min, max, volume, tolerance });
}

function expectSolid(positions, { min, max, volume, tolerance = 1e-5 }) {
  assert.ok(positions instanceof Float32Array);
  assert.equal(positions.length % 9, 0);
  const got = measure(positions);
  assert.ok(got.closed, "メッシュが閉じていない");
  assert.deepEqual([got.min, got.max], [min.map(Math.fround), max.map(Math.fround)]);
  assert.ok(Math.abs(got.volume - volume) < volume * tolerance, `体積が ${got.volume}（期待は ${volume}）`);
}

// logo を渡さなければ、土台だけのはず
function expectParts(r, wantWarnings, wantFirstVertex, logo) {
  assert.equal(r.error, undefined, `error: ${r.error}`);
  assert.equal(r.parts.length, logo ? 2 : 1);
  assert.equal(r.parts[0].name, "base");
  assert.equal(r.parts[0].filament, 1);
  assert.ok(r.parts[0].positions instanceof Float32Array);
  assert.equal(r.parts[0].positions.length, 12 * 9);
  assert.deepEqual(Array.from(r.parts[0].positions.slice(0, 3)), wantFirstVertex);
  assert.deepEqual(Array.from(r.warnings), wantWarnings);
  if (logo) {
    expectLogo(r.parts[1], logo);
  }
  // 土台の厚さと層の高さは、どの例でも既定のまま
  const gcode = "{if layer_z > 2.7 and layer_z < 2.9}M400 U1{endif}";
  assert.deepEqual(r.colorChange, logo && { heightMm: 2.8, gcode });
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
const svgOf = (body) => new TextEncoder().encode(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">${body}</svg>`);
const square = '<rect x="10" y="10" width="20" height="20"/>';
// 形を見る例は、既定の大きさによらないよう 100×100 mm にそろえる
const small = (extra = {}) => JSON.stringify({ widthMm: 100, heightMm: 100, ...extra });
// 土台は 2.6 mm、盛り上げは 1.6 mm。余白は四方に 10 mm なので、正方形は 1 辺 80 mm になる
const squareLogo = { min: [-40, -40, 2.6], max: [40, 40, 4.2], volume: 80 * 80 * 1.6 };
// 1 辺 100 の四角に、半径 2 の丸い穴を 20×20 個あける
const holes = Array.from(
  { length: 400 },
  (_, i) => `M${(i % 20) * 5 + 0.5} ${Math.floor(i / 20) * 5 + 2.5}a2 2 0 1 0 4 0a2 2 0 1 0 -4 0Z`,
);
// square と同じ所が黒い、1 辺 20 画素の絵
const squareImage = pngOf(20, 20, (x, y) => (x >= 2 && x < 6 && y >= 2 && y < 6 ? 0 : 255));
const okCases = [
  { name: "既定値", args: ["{}"], warnings: [], first: [-80, -80, 0] },
  { name: "一部の項目だけ", args: ['{"widthMm":120}'], warnings: [], first: [-60, -80, 0] },
  { name: "幅が最小", args: [small({ widthMm: 0.1 })], warnings: [], first: [-0.05, -50, 0] },
  { name: "幅が中ほど", args: [small({ widthMm: 500 })], warnings: ["exceeds_bed"], first: [-250, -50, 0] },
  { name: "幅が最大", args: [small({ widthMm: 1000 })], warnings: ["exceeds_bed"], first: [-500, -50, 0] },
  { name: "警告", args: [small({ widthMm: 200, baseMm: 2 })], warnings: ["exceeds_bed", "base_too_thin"], first: [-100, -50, 0] },
  { name: "ロゴに null", args: [small(), null], warnings: [], first: [-50, -50, 0] },
  { name: "ロゴに長さ 0 の Uint8Array", args: [small(), new Uint8Array(0)], warnings: [], first: [-50, -50, 0] },
  { name: "ロゴに転送済みの Uint8Array", args: [small(), transferred()], warnings: [], first: [-50, -50, 0] },
  { name: "ロゴに undefined", args: [small(), undefined], warnings: [], first: [-50, -50, 0] },
  { name: "塗りの四角", args: [small(), svgOf(square)], warnings: [], first: [-50, -50, 0], logo: squareLogo },
  {
    name: "画像の黒い所",
    args: [small(), svgOf(`<image width="100" height="100" href="${dataURI(squareImage)}"/>`)],
    warnings: [],
    first: [-50, -50, 0],
    logo: squareLogo,
  },
  { name: "PNG", args: [small(), squareImage], warnings: [], first: [-50, -50, 0], logo: squareLogo },
  {
    name: "黒い背景に、白い四角の PNG",
    args: [small(), pngOf(20, 20, (x, y) => (x >= 2 && x < 6 && y >= 2 && y < 6 ? 255 : 0))],
    warnings: [],
    first: [-50, -50, 0],
    logo: squareLogo,
  },
  {
    name: "背景と違う色で分けた PNG",
    args: [small({ logoArea: "different" }), squareImage],
    warnings: [],
    first: [-50, -50, 0],
    logo: squareLogo,
  },
  {
    name: "濃淡のある PNG",
    args: [small(), pngOf(20, 20, (x) => (x < 10 ? 0 : 100))],
    warnings: ["image_tones"],
    first: [-50, -50, 0],
    logo: squareLogo,
  },
  {
    name: "黒い所が細かすぎる PNG",
    args: [small(), pngOf(20, 20, (x, y) => (x === 9 && y === 9 ? 0 : 255))],
    warnings: ["image_no_shapes"],
    first: [-50, -50, 0],
  },
  {
    name: "読めない画像",
    args: [small(), svgOf(`<image width="100" height="100" href="a.png"/>${square}`)],
    warnings: ["svg_image"],
    first: [-50, -50, 0],
    logo: squareLogo,
  },
  {
    name: "幅いっぱいになる横長の四角",
    args: [small({ widthMm: 170 }), svgOf('<rect width="100" height="10"/>')],
    warnings: [],
    first: [-85, -50, 0],
    logo: { min: [-75, -7.5, 2.6], max: [75, 7.5, 4.2], volume: 150 * 15 * 1.6 },
  },
  {
    name: "穴あき",
    args: [small(), svgOf('<path fill-rule="evenodd" d="M0 0H80V80H0ZM20 20H60V60H20Z"/>')],
    warnings: [],
    first: [-50, -50, 0],
    logo: { ...squareLogo, volume: (80 * 80 - 40 * 40) * 1.6 },
  },
  {
    // 土台のままの白の上に、穴を白で描いた「ロ」の形。白の余白は大きさに入らない
    name: "白い背景に、穴のある文字",
    args: [
      small(),
      svgOf(
        '<rect width="100" height="100" fill="#fff"/><path d="M10 10H50V50H10Z"/><path fill="#fefefe" d="M20 20H40V40H20Z"/>',
      ),
    ],
    warnings: [],
    first: [-50, -50, 0],
    logo: { ...squareLogo, volume: (80 * 80 - 40 * 40) * 1.6 },
  },
  {
    name: "丸い穴が 400 個",
    args: [small(), svgOf(`<path fill-rule="evenodd" d="M0 0H100V100H0Z${holes.join("")}"/>`)],
    warnings: [],
    first: [-50, -50, 0],
    // 円は折れ線になるので、体積は少しずれる
    logo: { ...squareLogo, volume: (80 * 80 - 400 * Math.PI * 1.6 ** 2) * 1.6, tolerance: 0.005, minTriangles: 20_000 },
  },
  {
    name: "viewBox からはみ出した分は切り取る",
    args: [small(), svgOf('<rect x="50" y="0" width="500" height="50"/>')],
    warnings: [],
    first: [-50, -50, 0],
    logo: squareLogo,
  },
  {
    name: "読めないものがある SVG",
    args: [small({ widthMm: 200 }), svgOf(`${square}<text>a</text>`)],
    warnings: ["exceeds_bed", "svg_text"],
    first: [-100, -50, 0],
    logo: squareLogo,
  },
  {
    name: "盛り上げが積層ピッチより薄い",
    args: [small({ raiseMm: 0.1 }), svgOf(square)],
    warnings: ["raise_below_layer"],
    first: [-50, -50, 0],
    logo: { min: [-40, -40, 2.6], max: [40, 40, 2.7], volume: 80 * 80 * 0.1 },
  },
  { name: "盛り上げが 0", args: [small({ raiseMm: 0 }), svgOf(square)], warnings: [], first: [-50, -50, 0] },
  { name: "図形のない SVG", args: [small(), svgOf("")], warnings: ["svg_no_shapes"], first: [-50, -50, 0] },
  {
    name: "文字だけの SVG",
    args: [small(), svgOf("<text>a</text>")],
    warnings: ["svg_text", "svg_no_shapes"],
    first: [-50, -50, 0],
  },
  {
    name: "図形が viewBox の外にしかない SVG",
    args: [small(), svgOf('<rect x="100" width="20" height="20"/>')],
    warnings: ["svg_no_shapes"],
    first: [-50, -50, 0],
  },
];
for (const { name, args, warnings, first, logo } of okCases) {
  check(name, () => expectParts(pf.generate(...args), warnings, first.map(Math.fround), logo));
}

// 100×100 mm のプレートに、下辺の中央から -Y へ伸びる 80×10 のタブが付く。タブは土台の厚さで、盛り上げに左右されない
const tabbedBase = { name: "base", filament: 1, min: [-50, -60, 0], max: [50, 50, 2.6], volume: (100 * 100 + 80 * 10) * 2.6 };
const tabCases = [
  { name: "タブ", args: [small({ tab: true })], warnings: [], parts: [tabbedBase] },
  {
    name: "ロゴとタブ",
    args: [small({ tab: true }), svgOf(square)],
    warnings: [],
    parts: [tabbedBase, { name: "logo", filament: 2, ...squareLogo }],
  },
  {
    name: "幅がタブと同じ",
    args: [small({ tab: true, widthMm: 80 })],
    warnings: [],
    parts: [{ ...tabbedBase, min: [-40, -60, 0], max: [40, 50, 2.6], volume: 80 * 110 * 2.6 }],
  },
  { name: "盛り上げが 0 のタブ", args: [small({ tab: true, raiseMm: 0 })], warnings: [], parts: [tabbedBase] },
  {
    name: "薄すぎるタブ",
    args: [small({ tab: true, baseMm: 2.3 })],
    warnings: ["base_too_thin", "tab_too_loose"],
    parts: [{ ...tabbedBase, max: [50, 50, 2.3], volume: (100 * 100 + 80 * 10) * 2.3 }],
  },
  {
    name: "厚すぎるタブ",
    args: [small({ tab: true, baseMm: 3.3 })],
    warnings: ["base_too_thick", "tab_too_thick"],
    parts: [{ ...tabbedBase, max: [50, 50, 3.3], volume: (100 * 100 + 80 * 10) * 3.3 }],
  },
];
for (const { name, args, warnings, parts } of tabCases) {
  check(name, () => {
    const r = pf.generate(...args);
    assert.equal(r.error, undefined, `error: ${r.error}`);
    assert.deepEqual(Array.from(r.warnings), warnings);
    assert.deepEqual(
      r.parts.map((p) => [p.name, p.filament]),
      parts.map((p) => [p.name, p.filament]),
    );
    parts.forEach((want, i) => expectSolid(r.parts[i].positions, want));
    assert.equal(r.colorChange !== undefined, parts.some((p) => p.name === "logo"));
  });
}

// 「□」は 1 em の正方形、「回」はそれに穴をあけたもの、「o」は曲線の輪
const ring = (lo, hi, off) => [[lo, lo, off], [lo, hi, off], [hi, hi, off], [hi, lo, off]];
const font = ttfOf([
  { char: "o", advance: 1000, contours: [ring(0, 1000, true)] },
  { char: "□", advance: 1000, contours: [ring(0, 1000)] },
  { char: "回", advance: 1000, contours: [ring(0, 1000), ring(250, 750).reverse()] },
]);
check("フォントなしの文字はエラー", () => expectError(pf.generate('{"text":"□"}'), /^generate: invalid font: no font is set$/));
check("フォントなしの書き出しもエラー", () =>
  expectError(pf.export("stl", '{"text":"□"}'), /^generate: invalid font: no font is set$/));
check("setFont", () => assert.deepEqual(pf.setFont(font), {}));
const setFontErrorCases = [
  { name: "引数なし", args: [], pattern: /^generate: font \(Uint8Array\) is required$/ },
  { name: "null", args: [null], pattern: /^generate: font must be a Uint8Array$/ },
  { name: "空", args: [new Uint8Array(0)], pattern: /^generate: invalid font: / },
  { name: "SVG", args: [svgOf(square)], pattern: /^generate: invalid font: / },
  { name: "途中で切れたフォント", args: [font.slice(0, -40)], pattern: /^generate: invalid font: / },
];
for (const { name, args, pattern } of setFontErrorCases) {
  check(`setFont のエラー: ${name}`, () => expectError(pf.setFont(...args), pattern));
}

// 以下は、上のエラーのあとも前のフォントが残っていることの確認を兼ねる
const flatBase = { name: "base", filament: 1, min: [-50, -50, 0], max: [50, 50, 2.6], volume: 100 * 100 * 2.6 };
const textCases = [
  {
    name: "文字だけ",
    args: [small({ text: "□□" })],
    warnings: [],
    parts: [flatBase, { name: "text", min: [-10, -5, 2.6], max: [10, 5, 4.2], volume: 20 * 10 * 1.6 }],
  },
  {
    // 80×80 mm の中に、65 mm の正方形・5 mm の間・10 mm の文字が並ぶ
    name: "ロゴと文字",
    args: [small({ text: "回", textMm: 10 }), svgOf(square)],
    warnings: [],
    parts: [
      flatBase,
      { name: "logo", min: [-32.5, -25, 2.6], max: [32.5, 40, 4.2], volume: 65 * 65 * 1.6 },
      { name: "text", min: [-5, -40, 2.6], max: [5, -30, 4.2], volume: (10 * 10 - 5 * 5) * 1.6 },
    ],
  },
  {
    // 2 行目は字下げの分だけ右へずれる。円に近い輪の広さは、囲む四角の 5/6 で、
    // 折れ線にすると、全体の体積が 0.15% ほど減る
    name: "曲線のある 2 行",
    args: [small({ text: "o\r\n\t□", textMm: 20 })],
    warnings: [],
    parts: [
      flatBase,
      { name: "text", min: [-12.5, -22.5, 2.6], max: [12.5, 22.5, 4.2], volume: (5 / 6 + 1) * 20 * 20 * 1.6, tolerance: 0.002 },
    ],
  },
  {
    name: "縮めて小さくなり、読めない文字もある",
    args: [small({ text: `${"回".repeat(20)}\u{1f600}` })],
    warnings: ["text_shrunk", "text_too_small", "text_missing_glyphs"],
    parts: [flatBase, { name: "text", min: [-40, -2, 2.6], max: [40, 2, 4.2], volume: 20 * (4 * 4 - 2 * 2) * 1.6 }],
  },
  {
    name: "文字とタブ",
    args: [small({ text: "□□", tab: true })],
    warnings: [],
    parts: [tabbedBase, { name: "text", min: [-10, -5, 2.6], max: [10, 5, 4.2], volume: 20 * 10 * 1.6 }],
  },
  {
    name: "ロゴと文字とタブ",
    args: [small({ text: "回", textMm: 10, tab: true }), svgOf(square)],
    warnings: [],
    parts: [
      tabbedBase,
      { name: "logo", min: [-32.5, -25, 2.6], max: [32.5, 40, 4.2], volume: 65 * 65 * 1.6 },
      { name: "text", min: [-5, -40, 2.6], max: [5, -30, 4.2], volume: (10 * 10 - 5 * 5) * 1.6 },
    ],
  },
  { name: "字形のない文字だけ", args: [small({ text: "x" })], warnings: ["text_missing_glyphs"], parts: [flatBase] },
  { name: "空白だけ", args: [small({ text: " \n" })], warnings: [], parts: [flatBase] },
];
for (const { name, args, warnings, parts } of textCases) {
  check(`文字: ${name}`, () => {
    const r = pf.generate(...args);
    assert.equal(r.error, undefined, `error: ${r.error}`);
    assert.deepEqual(Array.from(r.warnings), warnings);
    assert.deepEqual(
      r.parts.map((p) => [p.name, p.filament]),
      parts.map((p) => [p.name, p.filament ?? 2]),
    );
    parts.forEach((want, i) => expectSolid(r.parts[i].positions, want));
    const gcode = "{if layer_z > 2.7 and layer_z < 2.9}M400 U1{endif}";
    assert.deepEqual(r.colorChange, parts.length > 1 ? { heightMm: 2.8, gcode } : undefined);
  });
}

function exported(format, args) {
  const r = pf.export(format, ...args);
  assert.equal(r.error, undefined, `error: ${r.error}`);
  assert.ok(r.data instanceof Uint8Array);
  // positions と同じ理由で、ビューであってはいけない
  assert.ok(r.data.buffer !== memory.buffer, "data.buffer が WASM のメモリと同じ");
  assert.equal(r.data.byteOffset, 0);
  assert.equal(r.data.buffer.byteLength, r.data.length);
  return r.data;
}

// 三角形の頂点の、部品の順の並び
function readSTL(data) {
  const view = new DataView(data.buffer);
  const facets = view.getUint32(80, true);
  assert.equal(data.length, 84 + 50 * facets);
  return Float32Array.from({ length: facets * 9 }, (_, i) =>
    view.getFloat32(84 + 50 * Math.floor(i / 9) + 12 + 4 * (i % 9), true),
  );
}

// 無圧縮の zip を終端とセントラルディレクトリからたどり、セントラルディレクトリとローカルヘッダーが中身に合うかを確かめる
function readZip(data) {
  const zip = Buffer.from(data.buffer);
  const end = zip.length - 22;
  assert.equal(zip.toString("latin1", end, end + 4), "PK\x05\x06");
  const count = zip.readUInt16LE(end + 10);
  const start = zip.readUInt32LE(end + 16);
  assert.equal(start + zip.readUInt32LE(end + 12), end, "セントラルディレクトリの長さと場所");
  const files = new Map();
  let entry = start;
  let local = 0;
  for (let i = 0; i < count; i++) {
    assert.equal(zip.toString("latin1", entry, entry + 4), "PK\x01\x02");
    assert.equal(zip.readUInt32LE(entry + 42), local, "ローカルヘッダーの場所");
    assert.equal(zip.toString("latin1", local, local + 4), "PK\x03\x04");
    const nameLength = zip.readUInt16LE(entry + 28);
    // バージョンから名前の長さまでは、どちらのヘッダーにも同じ並びで入る
    assert.deepEqual(zip.subarray(local + 4, local + 30), zip.subarray(entry + 6, entry + 32));
    const name = zip.toString("latin1", entry + 46, entry + 46 + nameLength);
    assert.equal(zip.toString("latin1", local + 30, local + 30 + nameLength), name);
    const size = zip.readUInt32LE(entry + 24);
    assert.equal(zip.readUInt32LE(entry + 20), size, `${name} の圧縮後の長さ`);
    const body = zip.subarray(local + 30 + nameLength, local + 30 + nameLength + size);
    assert.equal(crc32(body), zip.readUInt32LE(entry + 16), `${name} の CRC`);
    files.set(name, body.toString("latin1"));
    entry += 46 + nameLength;
    local += 30 + nameLength + size;
  }
  assert.equal(entry, end);
  assert.equal(local, start);
  return files;
}

function read3MF(data) {
  const files = readZip(data);
  assert.deepEqual(
    [...files.keys()],
    ["[Content_Types].xml", "_rels/.rels", "3D/3dmodel.model", "Metadata/model_settings.config"],
  );
  const positions = [...files.get("3D/3dmodel.model").matchAll(/<mesh>.*?<\/mesh>/gs)].flatMap(([mesh]) => {
    const vertices = [...mesh.matchAll(/<vertex x="(.*?)" y="(.*?)" z="(.*?)"\/>/g)].map((m) => m.slice(1).map(Number));
    const triangles = [...mesh.matchAll(/<triangle v1="(.*?)" v2="(.*?)" v3="(.*?)"\/>/g)];
    return triangles.flatMap((m) => m.slice(1).flatMap((n) => vertices[n]));
  });
  const settings = files.get("Metadata/model_settings.config");
  const extruders = [...settings.matchAll(/<part id="(\d+)".*?key="extruder" value="(\d+)"/gs)].map((m) => m.slice(1).map(Number));
  return { positions: Float32Array.from(positions), extruders };
}

const exportCases = [
  { name: "土台だけ", args: ["{}"], extruders: [[1, 1]] },
  { name: "丸い穴が 400 個のロゴ", args: okCases.find((c) => c.name === "丸い穴が 400 個").args, extruders: [[1, 1], [2, 2]] },
  { name: "文字だけ", args: ['{"text":"回o"}'], extruders: [[1, 1], [2, 2]] },
  { name: "ロゴと文字", args: ['{"text":"回o"}', svgOf(square)], extruders: [[1, 1], [2, 2], [3, 2]] },
];
for (const { name, args, extruders } of exportCases) {
  check(`書き出し: ${name}`, () => {
    const positions = pf.generate(...args).parts.flatMap((p) => Array.from(p.positions));
    const want = Float32Array.from(positions);
    assert.ok(Buffer.from(readSTL(exported("stl", args)).buffer).equals(Buffer.from(want.buffer)), "STL の三角形が違う");
    const got = read3MF(exported("3mf", args));
    assert.ok(Buffer.from(got.positions.buffer).equals(Buffer.from(want.buffer)), "3MF の三角形が違う");
    assert.deepEqual(got.extruders, extruders);
  });
}

// 体積（mm³）は、断面の積分で出した値
for (const { heightMm, back, volume } of [
  { heightMm: 100, back: 28, volume: 24848 },
  { heightMm: 170, back: 42.5, volume: 27052 },
]) {
  check(`書き出し: 縦 ${heightMm} mm のプレートの台座`, () => {
    const positions = readSTL(exported("stand", [JSON.stringify({ tab: true, heightMm })]));
    expectSolid(positions, { min: [-47.5, -12, 0], max: [47.5, back, 12.5], volume, tolerance: 1e-3 });
  });
}
check("書き出し: 台座は、縦のほかの寸法・文字・ロゴによらず同じ形になる", () => {
  const data = exported("stand", ['{"tab":true}']);
  assert.deepEqual(exported("stand", ['{"widthMm":60,"text":"□"}', svgOf(square)]), data);
});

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
  assert.deepEqual(Array.from(moved.slice(0, 3)), [-80, -80, 0]);
});

// 定義や輪郭の持ち方が悪いと、TinyGo の GC だけが極端に遅くなり、メモリも膨らむ。標準の Go では分からない。
// 時間の上限は、今かかる 1 秒足らずと、悪いときの十数秒以上の間に置いた
const mark = pngOf(8, 8, () => 0);
const dots = pngOf(480, 480, (x, y) => (x % 4 < 2 && y % 4 < 2 ? 0 : 255));
const times = (n, body) => svgOf(square + Array.from({ length: n }, (_, i) => body(i)).join(""));
const extra = Array.from({ length: 20 }, (_, i) => ` data-${i}="${i}"`).join("");
const heavyCases = [
  {
    name: "id 付きの画像が 6,000 個",
    logo: times(6000, (i) => `<image id="i${i}" x="${i % 90}" width="8" height="8" href="${dataURI(mark)}"${extra}/>`),
    warnings: [],
  },
  {
    name: "画像 1 枚の pattern が 6,000 個",
    logo: times(6000, (i) => {
      const image = `<image width="8" height="8" href="${dataURI(mark)}"/>`;
      const pattern = `<pattern id="p${i}" width="1" height="1"${extra}>${image}</pattern>`;
      return `${pattern}<rect width="8" height="8" fill="url(#p${i})"/>`;
    }),
    warnings: [],
  },
  {
    name: "点の多い画像が 60 個",
    logo: times(60, (i) => `<image id="i${i}" href="${dataURI(dots)}"/>`),
    warnings: ["svg_image_too_large"],
  },
  {
    // 直接置くときも pattern の中でも点が足りない画像を、交互に使う。読み直すのは 1 回だけ
    name: "点の足りない画像を 1,000 回",
    logo: times(1000, (i) => {
      const image = i < 20 ? `<image x="200" href="${dataURI(dots)}"/>` : '<use href="#a"/>';
      const tile = `<pattern id="p${i}" width="1" height="1">${image}</pattern><rect width="8" height="8" fill="url(#p${i})"/>`;
      return tile + (i < 5 ? `<image id="${"dcbea"[i]}" href="${dataURI(dots)}"/>` : '<use href="#a"/>');
    }),
    warnings: ["svg_image_too_large"],
  },
  {
    name: "画素の数が上限の PNG",
    logo: pngOf(4096, 4096, (x, y) => (Math.hypot(x - 2048, y - 2048) % 400 < 200 ? 0 : 255)),
    warnings: [],
  },
];
for (const { name, logo, warnings } of heavyCases) {
  // WASM のメモリは縮まないので、前の例の分が残らないように作り直す
  const { pf, memory } = await load();
  check(name, () => {
    const start = performance.now();
    const r = pf.generate("{}", logo);
    const seconds = (performance.now() - start) / 1000;
    assert.equal(r.error, undefined);
    assert.deepEqual(Array.from(r.warnings), warnings);
    assert.ok(seconds < 10, `${seconds.toFixed(1)} 秒かかった`);
    const size = memory.buffer.byteLength / 2 ** 20;
    assert.ok(size <= 512, `メモリが ${size} MiB になった`);
  });
}

// 1 本の長い輪郭。大きい配列の中を指す値が多いと、TinyGo の GC は 1 回に何秒もかかる。GC が輪郭の途中に当たるよう続けて作る
const spiral = pngOf(1000, 1000, (x, y) => {
  const [dx, dy] = [x - 500, y - 500];
  const r = Math.hypot(dx, dy);
  const gap = 24;
  const turn = r / gap - Math.atan2(dy, dx) / (2 * Math.PI);
  const off = Math.abs(turn - Math.round(turn)) * gap;
  return r > 480 ? 255 : 255 * Math.min(Math.max(off - 5.5, 0), 1);
});
{
  const { pf } = await load();
  for (let i = 1; i <= 4; i++) {
    check(`渦巻きの画像を続けて ${i} 回目`, () => {
      const start = performance.now();
      const r = pf.generate("{}", spiral);
      const seconds = (performance.now() - start) / 1000;
      assert.equal(r.error, undefined);
      // 手元では 0.3 秒ほど
      assert.ok(seconds < 4, `${seconds.toFixed(1)} 秒かかった`);
    });
  }
}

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
  { name: "タブが真偽でない", args: ['{"tab":1}'], pattern: /^generate: invalid params: tab must be true or false/ },
  { name: "タブが null", args: ['{"tab":null}'], pattern: /^generate: invalid params: tab must be true or false, got null/ },
  { name: "文字が文字列でない", args: ['{"text":1}'], pattern: /^generate: invalid params: text must be a string/ },
  { name: "長すぎる文字", args: [JSON.stringify({ text: "□".repeat(201) })], pattern: /^generate: invalid params: text must be at most/ },
  { name: "文字の大きさが最小のすぐ下", args: ['{"textMm":0.99}'], pattern: /^generate: invalid params: textMm must be between/ },
  { name: "後ろの余計なデータ", args: ["{} {}"], pattern: /unexpected data/ },
  { name: "負の値", args: ['{"heightMm":-1}'], pattern: /^generate: invalid params: heightMm must be between/ },
  { name: "幅が最小のすぐ下", args: ['{"widthMm":0.09999999999999999}'], pattern: /^generate: invalid params: widthMm must be between/ },
  { name: "幅が最大のすぐ上", args: ['{"widthMm":1000.0000000000001}'], pattern: /^generate: invalid params: widthMm must be between/ },
  { name: "巨大な値", args: ['{"widthMm":1e39}'], pattern: /^generate: invalid params: widthMm must be between/ },
  { name: "float64 にも入らない値", args: ['{"widthMm":1e400}'], pattern: /invalid params/ },
  { name: "小さすぎる値", args: ['{"widthMm":1e-50}'], pattern: /^generate: invalid params: widthMm must be between/ },
  { name: "ロゴに文字列", args: ["{}", "<svg/>"], pattern: /must be a Uint8Array/ },
  { name: "ロゴに 1 バイトの Uint8Array", args: ["{}", new Uint8Array([60])], pattern: /^generate: invalid svg: / },
  { name: "閉じていない SVG", args: ["{}", new TextEncoder().encode("<svg>")], pattern: /^generate: invalid svg: / },
  { name: "SVG でない XML", args: ["{}", new TextEncoder().encode("<html/>")], pattern: /^generate: invalid svg: / },
  { name: "途中で切れた PNG", args: ["{}", squareImage.slice(0, -1)], pattern: /^generate: invalid image: / },
  { name: "ロゴに配列", args: ["{}", [60, 115]], pattern: /must be a Uint8Array/ },
];
for (const { name, args, pattern } of errorCases) {
  check(name, () => expectError(pf.generate(...args), pattern));
}
const exportErrorCases = [
  { name: "引数なし", args: [], pattern: /^generate: format \(string\) is required/ },
  { name: "形式が文字列でない", args: [1, "{}"], pattern: /^generate: format \(string\) is required/ },
  { name: "知らない形式", args: ["obj", "{}"], pattern: /^generate: unknown format "obj"/ },
  { name: "寸法なし", args: ["stl"], pattern: /^generate: paramsJSON/ },
  { name: "誤った寸法", args: ["3mf", '{"layerMm":0}'], pattern: /^generate: invalid params: layerMm must be between/ },
  { name: "台座でも誤った寸法", args: ["stand", '{"widthMm":0}'], pattern: /^generate: invalid params: widthMm must be between/ },
  { name: "読めない SVG", args: ["stl", "{}", new Uint8Array([60])], pattern: /^generate: invalid svg: / },
  { name: "ロゴに文字列", args: ["stl", "{}", "<svg/>"], pattern: /must be a Uint8Array/ },
];
for (const { name, args, pattern } of exportErrorCases) {
  check(`書き出しのエラー: ${name}`, () => {
    const r = pf.export(...args);
    assert.equal(r.data, undefined);
    expectError(r, pattern);
  });
}

check("エラーを返したあとも使える（panic のあとは見ていない）", () => expectParts(pf.generate("{}"), [], [-80, -80, 0]));
// 例外のあとの状態は保証しないので最後に置く（呼び出し側は Worker を作り直す）
check("Uint8Array の検査を通るが読めない svg は例外", () =>
  assert.throws(() => pf.generate("{}", Object.create(Uint8Array.prototype)), TypeError));

if (failed > 0) {
  console.error(`${failed} 件失敗`);
  process.exit(1);
}
