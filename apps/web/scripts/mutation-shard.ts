// web のミューテーションテストを複数シャードに分けるときの、割り当てと、シャードごとの結果の突き合わせ。
// 渡し方（MUTATION_SHARD・MUTATION_OUT）は Go の tools/cmd/mutation にそろえる。結果の名前は、同じ MUTATION_OUT を
// 使っても Go の突き合わせが web の結果を読まないように変える
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import path from "node:path";

// total シャードに分けたうちの index 番目（1 始まり）。1/1 は分けない
export interface Shard {
  index: number;
  total: number;
}

export const shardName = ({ index, total }: Shard): string => `${index}/${total}`;

export function parseShard(raw: string): Shard {
  if (raw === "") {
    return { index: 1, total: 1 };
  }
  const { index, total } =
    /^(?<index>[1-9]\d{0,2})\/(?<total>[1-9]\d{0,2})$/u.exec(raw)?.groups ?? {};
  const shard = { index: Number(index), total: Number(total) };
  // 形が違えば NaN になり、比べても真にならない
  if (shard.index <= shard.total) {
    return shard;
  }
  throw new Error(
    `MUTATION_SHARD は <番号>/<シャード数>（1/4 など、1 始まり）で渡す（渡された値は ${JSON.stringify(raw)}）`,
  );
}

// 名前（web からの相対パス）ごとの重み
export type Targets = Record<string, number>;

export interface Part {
  load: number;
  files: string[];
}

// 重いファイルから順に、いちばん軽いシャードへ割り当てる。シャードどうしは割り当てを伝え合わないので、
// 同じ対象からはどのシャードでも同じ答えになるようにする
export function assign(targets: Targets, total: number): Part[] {
  const parts = Array.from({ length: total }, (): Part => ({ load: 0, files: [] }));
  const heaviest = Object.entries(targets);
  heaviest.sort(([a, x], [b, y]) => y - x || (a < b ? -1 : 1));
  for (const [name, weight] of heaviest) {
    const lightest = Math.min(...parts.map((p) => p.load));
    const part = parts.find((p) => p.load === lightest);
    if (part) {
      part.files.push(name);
      part.load += weight;
    }
  }
  return parts;
}

// シャードごとに 1 つ書く。担当は自分で数えた対象から決めるので、数えた対象がシャードによって違うと、
// どのシャードも担当しないファイルが出る。全シャード分を突き合わせて見つける
export interface ShardResult extends Shard {
  // 分ける前の対象のすべて
  targets: Targets;
  mine: string[];
}

export function writeShard(dir: string, result: ShardResult): void {
  mkdirSync(dir, { recursive: true });
  writeFileSync(path.join(dir, `web-shard-${result.index}.json`), JSON.stringify(result));
}

const isObject = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);

function isShardResult(v: unknown): v is ShardResult {
  return (
    isObject(v) &&
    Number.isInteger(v.index) &&
    Number.isInteger(v.total) &&
    isObject(v.targets) &&
    Object.values(v.targets).every((n) => typeof n === "number") &&
    Array.isArray(v.mine) &&
    v.mine.every((f) => typeof f === "string")
  );
}

// 読めないシャードがあっても残りは返す
export function readShards(dir: string): { shards: ShardResult[]; problems: string[] } {
  const shards: ShardResult[] = [];
  const problems: string[] = [];
  let names: string[];
  try {
    names = readdirSync(dir).filter((f) => /^web-shard-.*\.json$/u.test(f));
  } catch (error) {
    return {
      shards,
      problems: [`シャードの結果の置き場所を読めない: ${(error as Error).message}`],
    };
  }
  for (const name of names) {
    try {
      const result: unknown = JSON.parse(readFileSync(path.join(dir, name), "utf8"));
      if (isShardResult(result)) {
        shards.push(result);
      } else {
        problems.push(`${name} の形が違う`);
      }
    } catch (error) {
      problems.push(`${name} を読めない: ${(error as Error).message}`);
    }
  }
  shards.sort((a, b) => a.index - b.index);
  return { shards, problems };
}

// 重みの違う名前。片方にしか無いものも含む
function differing(a: Targets, b: Targets): string[] {
  return Object.keys({ ...a, ...b }).filter((name) => a[name] !== b[name]);
}

// 対象の各ファイルを、ちょうど 1 つのシャードが担当したかを確かめる。担当が通ったかは見ない
export function checkShards(shards: ShardResult[]): string[] {
  const [first] = shards;
  if (first === undefined) {
    return ["シャードの結果が 1 つも無い"];
  }
  const problems: string[] = [];
  for (const s of shards) {
    if (s.index < 1 || s.index > s.total || s.total !== first.total) {
      problems.push(
        `シャードの番号か総数が合わない: ${shardName(s)}（1 つ目は ${shardName(first)}）`,
      );
    }
    const wrong = differing(first.targets, s.targets);
    if (wrong.length > 0) {
      problems.push(
        `シャード ${shardName(s)} の対象がシャード ${shardName(first)} と違う: ${wrong.join("・")}`,
      );
    }
  }
  for (let index = 1; index <= first.total; index++) {
    const found = shards.filter((s) => s.index === index).length;
    if (found !== 1) {
      problems.push(
        `シャード ${shardName({ index, total: first.total })} の結果が ${found} 個ある`,
      );
    }
  }
  // シャードが足りないなど、上で落ちたときの担当の過不足はその結果なので出さない
  return problems.length > 0 ? problems : checkCover(first.targets, shards);
}

function checkCover(targets: Targets, shards: ShardResult[]): string[] {
  const taken = shards.flatMap((s) => s.mine);
  return [...new Set([...Object.keys(targets), ...taken])].flatMap((name) => {
    const want = name in targets ? 1 : 0;
    const got = taken.filter((f) => f === name).length;
    return got === want ? [] : [`${name}: ${got} シャードが担当した（${want} シャードのはず）`];
  });
}
