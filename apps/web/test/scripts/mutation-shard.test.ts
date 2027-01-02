import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import {
  assign,
  checkShards,
  parseShard,
  readShards,
  writeShard,
} from "../../scripts/mutation-shard.ts";
import type { ShardResult, Targets } from "../../scripts/mutation-shard.ts";

describe(parseShard, () => {
  it.each([
    { raw: "", want: { index: 1, total: 1 } },
    { raw: "1/1", want: { index: 1, total: 1 } },
    { raw: "1/4", want: { index: 1, total: 4 } },
    { raw: "3/4", want: { index: 3, total: 4 } },
    { raw: "4/4", want: { index: 4, total: 4 } },
    { raw: "10/16", want: { index: 10, total: 16 } },
    { raw: "999/999", want: { index: 999, total: 999 } },
  ])("$raw なら $want", ({ raw, want }) => {
    expect(parseShard(raw)).toStrictEqual(want);
  });

  it.each([
    "0/4",
    "5/4",
    "10/4",
    "1/0",
    "0/0",
    "-1/4",
    "1",
    "1/",
    "/4",
    "1/4/4",
    "01/4",
    "1/04",
    "1.5/4",
    " 1/4",
    "1/4\n",
    "a/b",
    "1/1000",
    "1000/1000",
  ])("%j なら止める", (raw) => {
    expect(() => parseShard(raw)).toThrow(
      `MUTATION_SHARD は <番号>/<シャード数>（1/4 など、1 始まり）で渡す（渡された値は ${JSON.stringify(raw)}）`,
    );
  });
});

describe(assign, () => {
  it.each([
    { name: "対象なし", targets: {}, total: 2, want: [[], []] },
    { name: "1 シャード", targets: { a: 1, b: 2 }, total: 1, want: [["b", "a"]] },
    {
      name: "重い順に、いちばん軽いシャードへ",
      targets: { a: 1, b: 5, c: 4, d: 3, e: 2 },
      total: 2,
      want: [
        ["b", "e", "a"],
        ["c", "d"],
      ],
    },
    {
      name: "同じ重さなら、渡した順によらず名前の順に番号の小さいシャードから",
      targets: { d: 1, b: 1, c: 1, a: 1 },
      total: 3,
      want: [["a", "d"], ["b"], ["c"]],
    },
    {
      name: "対象がシャード数より少ない",
      targets: { a: 1, b: 2 },
      total: 4,
      want: [["b"], ["a"], [], []],
    },
    { name: "対象がシャード数と同じ", targets: { a: 1, b: 2 }, total: 2, want: [["b"], ["a"]] },
  ] as { name: string; targets: Targets; total: number; want: string[][] }[])(
    "$name",
    ({ targets, total, want }) => {
      expect(assign(targets, total).map((p) => p.files)).toStrictEqual(want);
    },
  );

  it("シャードごとの重みの合計も返す", () => {
    expect(assign({ a: 1, b: 5, c: 4 }, 2).map((p) => p.load)).toStrictEqual([5, 5]);
  });
});

const targets = { a: 3, b: 2, c: 1 };
const shard = (index: number, mine: string[], rest: Partial<ShardResult> = {}): ShardResult => ({
  index,
  total: 2,
  targets,
  mine,
  ...rest,
});

describe(checkShards, () => {
  it.each([
    { name: "漏れも重なりも無い", shards: [shard(1, ["a"]), shard(2, ["b", "c"])], want: [] },
    {
      name: "担当の無いシャードがある",
      shards: [shard(1, ["a", "b", "c"]), shard(2, [])],
      want: [],
    },
    { name: "結果が無い", shards: [], want: ["シャードの結果が 1 つも無い"] },
    {
      name: "最後のシャードが足りない",
      shards: [shard(1, ["a"])],
      want: ["シャード 2/2 の結果が 0 個ある"],
    },
    {
      name: "最初のシャードが足りない",
      shards: [shard(2, ["a", "b", "c"])],
      want: ["シャード 1/2 の結果が 0 個ある"],
    },
    {
      name: "同じシャードが 2 つ",
      shards: [shard(1, ["a"]), shard(1, ["a"]), shard(2, ["b", "c"])],
      want: ["シャード 1/2 の結果が 2 個ある"],
    },
    {
      name: "シャード数が違う",
      shards: [shard(1, ["a"]), shard(2, ["b", "c"], { total: 3 })],
      want: ["シャードの番号か総数が合わない: 2/3（1 つ目は 1/2）"],
    },
    {
      name: "番号が 0",
      shards: [shard(0, []), shard(1, ["a"]), shard(2, ["b", "c"])],
      want: ["シャードの番号か総数が合わない: 0/2（1 つ目は 0/2）"],
    },
    {
      name: "番号がシャード数を超える",
      shards: [shard(1, ["a"]), shard(2, ["b", "c"]), shard(3, [])],
      want: ["シャードの番号か総数が合わない: 3/2（1 つ目は 1/2）"],
    },
    {
      name: "対象の数・重み・名前が違う",
      shards: [shard(1, ["a"]), shard(2, ["b"], { targets: { a: 3, b: 9, d: 1 } })],
      want: ["シャード 2/2 の対象がシャード 1/2 と違う: b・c・d"],
    },
    {
      name: "担当が漏れる",
      shards: [shard(1, ["a"]), shard(2, ["b"])],
      want: ["c: 0 シャードが担当した（1 シャードのはず）"],
    },
    {
      name: "担当が重なる",
      shards: [shard(1, ["a", "b"]), shard(2, ["b", "c"])],
      want: ["b: 2 シャードが担当した（1 シャードのはず）"],
    },
    {
      name: "対象に無いものを受け持つ",
      shards: [shard(1, ["a", "x"]), shard(2, ["b", "c"])],
      want: ["x: 1 シャードが担当した（0 シャードのはず）"],
    },
  ])("$name", ({ shards, want }) => {
    expect(checkShards(shards)).toStrictEqual(want);
  });
});

describe("シャードの結果のファイル", () => {
  let dir: string;

  beforeEach(() => {
    dir = mkdtempSync(path.join(tmpdir(), "mutation-shard-"));
  });

  afterEach(() => {
    rmSync(dir, { recursive: true, force: true });
  });

  it("無いディレクトリも作って書き、番号の順に読む", () => {
    const out = path.join(dir, "deep/out");
    const shards = [2, 10, 1].map((index) => shard(index, ["a"], { total: 10 }));
    for (const s of shards) {
      writeShard(out, s);
    }
    expect(JSON.parse(readFileSync(path.join(out, "web-shard-10.json"), "utf8"))).toStrictEqual(
      shards[1],
    );
    expect(readShards(out)).toStrictEqual({
      shards: [shards[2], shards[0], shards[1]],
      problems: [],
    });
  });

  it("ほかの名前のファイルは読まない", () => {
    for (const name of [
      "web-shard-1.json.bak",
      "shard-1.json",
      "x-web-shard-1.json",
      "web-shard-1xjson",
    ]) {
      writeFileSync(path.join(dir, name), "{");
    }
    expect(readShards(dir)).toStrictEqual({ shards: [], problems: [] });
  });

  it("置き場所が無ければ問題として返す", () => {
    const { shards, problems } = readShards(path.join(dir, "none"));
    expect(shards).toStrictEqual([]);
    expect(problems).toStrictEqual([
      expect.stringMatching(/^シャードの結果の置き場所を読めない: ENOENT/u),
    ]);
  });

  const good = shard(1, ["a"]);

  it.each([
    { name: "null", raw: null },
    { name: "配列", raw: [good] },
    { name: "番号が無い", raw: { ...good, index: undefined } },
    { name: "番号が整数でない", raw: { ...good, index: 1.5 } },
    { name: "シャード数が文字列", raw: { ...good, total: "2" } },
    { name: "対象が無い", raw: { ...good, targets: undefined } },
    { name: "対象が配列", raw: { ...good, targets: [1] } },
    { name: "対象の重みに文字列が混ざる", raw: { ...good, targets: { a: 1, b: "2" } } },
    { name: "担当が無い", raw: { ...good, mine: undefined } },
    { name: "担当に数が混ざる", raw: { ...good, mine: ["a", 1] } },
  ])("$name なら形が違うとし、残りのシャードは返す", ({ raw }) => {
    writeFileSync(path.join(dir, "web-shard-1.json"), JSON.stringify(raw));
    writeShard(dir, shard(2, []));
    expect(readShards(dir)).toStrictEqual({
      shards: [shard(2, [])],
      problems: ["web-shard-1.json の形が違う"],
    });
  });

  it("JSON でない・開けないものは理由を返し、残りのシャードは返す", () => {
    writeFileSync(path.join(dir, "web-shard-1.json"), "{");
    mkdirSync(path.join(dir, "web-shard-3.json"));
    writeShard(dir, shard(2, []));
    const { shards, problems } = readShards(dir);
    expect(shards).toStrictEqual([shard(2, [])]);
    expect(problems).toStrictEqual([
      expect.stringMatching(/^web-shard-1\.json を読めない: \S/u),
      expect.stringMatching(/^web-shard-3\.json を読めない: EISDIR/u),
    ]);
  });
});
