const be16 = (...values) => values.flatMap((v) => [(v >> 8) & 255, v & 255]);
const be32 = (...values) => values.flatMap((v) => be16(v >>> 16, v));

function glyf(contours) {
  if (contours.length === 0) {
    return [];
  }
  const points = contours.flat();
  let end = -1;
  const ends = contours.map((c) => (end += c.length));
  const deltas = (axis) => points.map((p, i) => p[axis] - (points[i - 1]?.[axis] ?? 0));
  const out = [
    ...be16(contours.length, 0, 0, 0, 0),
    ...be16(...ends),
    ...be16(0), // 命令なし
    ...points.map(([, , off]) => (off ? 0 : 1)),
    ...be16(...deltas(0)),
    ...be16(...deltas(1)),
  ];
  return [...out, ...Array(-out.length & 3).fill(0)];
}

// 1 em が 1000 の TTF。glyphs は文字の順に並べた { char, advance, contours } で、輪は [x, y, 制御点か] の並び。
// 番号 0（.notdef）は空
export function ttfOf(glyphs) {
  const all = [{ advance: 500, contours: [] }, ...glyphs];
  const shapes = all.map((g) => glyf(g.contours));
  const offsets = [0];
  for (const shape of shapes) {
    offsets.push(offsets.at(-1) + shape.length);
  }
  const groups = glyphs.flatMap((g, i) => be32(g.char.codePointAt(0), g.char.codePointAt(0), i + 1));
  const head = Array(54).fill(0);
  head.splice(18, 2, ...be16(1000));
  head[51] = 1; // loca は 32 ビット
  const tables = {
    cmap: [...be16(0, 1, 3, 10), ...be32(12), ...be16(12, 0), ...be32(16 + groups.length, 0, glyphs.length), ...groups],
    glyf: shapes.flat(),
    head,
    hhea: [...Array(34).fill(0), ...be16(all.length)],
    hmtx: all.flatMap((g) => be16(g.advance, 0)),
    loca: be32(...offsets),
    maxp: [...be32(0x10000), ...be16(all.length), ...Array(26).fill(0)],
    post: [...be32(0x30000), ...Array(28).fill(0)],
  };
  const names = Object.keys(tables);
  const directory = [...be32(0x10000), ...be16(names.length, 0, 0, 0)];
  const start = directory.length + 16 * names.length;
  const body = [];
  for (const name of names) {
    directory.push(...Buffer.from(name), ...be32(0, start + body.length, tables[name].length));
    body.push(...tables[name], ...Array(-tables[name].length & 3).fill(0));
  }
  return Uint8Array.from([...directory, ...body]);
}
