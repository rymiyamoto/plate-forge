// Stryker の break は流した範囲の合計で判定し、変異が 0 件だとスコアが NaN のまま通るので、
// 0 件でないこと・ファイルごとにも break を下回らないことを確かめる。
// スコアの式は Stryker と同じ（検出 / (検出 + 生き残り + 未到達)、Ignored と型・実行のエラーは数えない）
import { readFileSync, realpathSync } from "node:fs";

import { canary, ignoreStatic, incremental, listed, minScore } from "../stryker.config.ts";

interface Mutant {
  status?: string;
  statusReason?: string;
  // モジュールの読み込み時に動いた変異。テスト中にも動いたものも含む
  static?: boolean;
}

export interface Report {
  files: Record<string, { mutants: Mutant[] }>;
}

export interface Checked {
  errors: string[];
  // 落とさずに知らせるもの
  notes: string[];
}

const detectedStatuses = ["Killed", "Timeout"];
const undetectedStatuses = ["Survived", "NoCoverage"];
// スコアに数えない状態。版上げで知らない状態が増えたら、数え方を決めるまで落とす
const invalidStatuses = ["Ignored", "CompileError", "RuntimeError"];

// ignoreStatic で流れなかった変異に Stryker が付ける理由（@stryker-mutator/core の mutant-test-planner.js）。
// 無効化コメントで外した変異も状態は同じ Ignored なので、理由で見分ける。
// 版上げで文言が変わると、static だけのファイルを変えた差分版が落ちて気づく
const staticReason = 'Static mutant (and "ignoreStatic" was enabled)';

// ignoreStatic のときに点に数えない変異。static でもテスト中にも動いたものは、そのテストだけで流れる。
// 読み込み時の動きを確かめるテストが流れずに生き残ることがあり、殺せたものだけ数えると点が甘くなるので、結果によらず外す
function uncountedStatic(m: Mutant): boolean {
  return (
    m.static === true &&
    (m.status === "Ignored"
      ? m.statusReason === staticReason
      : [...detectedStatuses, ...undetectedStatuses].includes(m.status ?? ""))
  );
}

// 丸め上げて break ちょうどに見えないよう、小数 2 桁で切り捨てる。浮動小数の誤差を避けて件数の整数で割る
function floor2(detected: number, valid: number): string {
  const hundredths = Math.floor((detected * 10_000) / valid);
  return `${Math.floor(hundredths / 100)}.${String(hundredths % 100).padStart(2, "0")}`;
}

export interface Mode {
  // 差分版で流したファイルの一覧。全体を流したときは渡さない
  files?: string[] | undefined;
  // web 全体を流した差分版で変えた src。変異をすべて外したら files と同じく落とす
  changed?: string[];
  // Stryker に渡した ignoreStatic
  ignoreStatic?: boolean;
  // 前の結果を使って流した
  reused?: boolean;
}

function missingCanary(report: Report): string[] {
  return canary in report.files
    ? []
    : [
        `${canary} がレポートに無い。どのファイルにも当たっていないか、${canary} が消えた・名前が変わった・変異が 0 件になった。` +
          "除外の設定、置き場所のパスの glob の記号、stryker.config.ts の canary を確かめる",
      ];
}

const withoutMutants = (report: Report, files: string[]): string[] =>
  files.filter((f) => !(f in report.files)).map((f) => `${f}: 変異が 0 件`);

export function check(
  report: Report,
  min: number,
  { files, changed = [], ignoreStatic: withoutStatic = false, reused = false }: Mode = {},
): Checked {
  const errors: string[] = [];
  const notes: string[] = [];
  let totalDetected = 0;
  let total = 0;
  let skipped = false;
  // 前の結果を使うと、流す一覧に無いファイルの前の結果もレポートに載る
  const inScope = files && new Set([...files, canary]);
  for (const [file, { mutants }] of Object.entries(report.files)) {
    if (inScope?.has(file) === false) {
      continue;
    }
    const unknown = mutants
      .map((m) => m.status ?? "（状態なし）")
      .filter((s) => ![...detectedStatuses, ...undetectedStatuses, ...invalidStatuses].includes(s));
    if (unknown.length > 0) {
      errors.push(
        `${file}: 知らない状態 ${[...new Set(unknown)].join("・")} があり、数え方が決まらない`,
      );
      skipped = true;
      continue;
    }
    const counted = withoutStatic ? mutants.filter((m) => !uncountedStatic(m)) : mutants;
    const statics = mutants.length - counted.length;
    const count = (statuses: string[]) =>
      counted.filter((m) => statuses.includes(m.status ?? "")).length;
    const detected = count(detectedStatuses);
    const valid = detected + count(undetectedStatuses);
    totalDetected += detected;
    total += valid;
    if (statics > 0) {
      notes.push(
        `${file}: static な変異 ${statics} 件は点に数えない（毎晩の全体で確かめる）。ほかの有効な変異は ${valid} 件`,
      );
    }
    if (valid === 0) {
      // static は毎晩の全体では数えるので門から外れていない。レポートに載っているので、canary でも当たったと分かる。
      // ほかの変異をコメントで外していれば、static があっても外したファイルとして扱う
      if (statics > 0 && count(["Ignored"]) === 0) {
        continue;
      }
      // 無効化のコメントなどで外したファイル。前は有効だったかは分からないので、差分版で流したものだけ落とす。
      // 無効化の書式そのものをコメントの頭に書くと、Stryker が効かせてこのファイルの変異が外れる
      const invalid = `${file}: 変異が 0 件（すべて無効）`;
      if (files === undefined && !changed.includes(file)) {
        notes.push(invalid);
      } else if (file === canary) {
        errors.push(
          `${invalid}。canary は変異を持っていないと当たったか確かめられないので、stryker.config.ts の canary を確かめる`,
        );
      } else {
        errors.push(
          `${invalid}。差分のファイルの変異をすべて外すと門から外れるので、外す理由を見直す`,
        );
      }
      continue;
    }
    if ((detected / valid) * 100 < min) {
      errors.push(
        `${file}: ${floor2(detected, valid)}（${detected}/${valid}）が break の ${min} を下回る`,
      );
    }
  }
  // Stryker の break を切っているので、合計もここで確かめる
  if (withoutStatic && !skipped && total > 0 && (totalDetected / total) * 100 < min) {
    errors.push(
      `合計: ${floor2(totalDetected, total)}（${totalDetected}/${total}）が break の ${min} を下回る`,
    );
  }
  if (files === undefined) {
    // 知らない状態で飛ばしたファイルがあれば、0 件はそのせいなので設定の案内は出さない
    if (total === 0 && !skipped) {
      errors.push("変異が 0 件。mutate や除外の設定と、置き場所のパスの glob の記号を確かめる");
    }
    // どのファイルにも当たらなくても前の結果が載って 0 件にならないので、必ず流し直す canary で見分ける
    if (reused) {
      errors.push(...missingCanary(report));
    }
    notes.push(...withoutMutants(report, changed));
    return { errors, notes };
  }
  // Stryker は変異が 0 件のファイルをレポートに載せないので、当たらなかったのと見分けるために canary を足して流している
  const missing = missingCanary(report);
  if (missing.length > 0) {
    errors.push(...missing);
    return { errors, notes };
  }
  notes.push(...withoutMutants(report, files));
  return { errors, notes };
}

// シンボリックリンク越しに呼ばれても入口と分かるよう、実体のパスで比べる
const [, entry, ...changed] = process.argv;
if (entry && realpathSync(entry) === realpathSync(import.meta.filename)) {
  const report = JSON.parse(
    readFileSync(new URL("../reports/mutation/mutation.json", import.meta.url), "utf8"),
  ) as Report;
  const { errors, notes } = check(report, minScore, {
    files: listed,
    changed,
    ignoreStatic,
    reused: incremental === "reuse",
  });
  for (const line of [...notes, ...errors]) {
    console.error(line);
  }
  process.exitCode = errors.length > 0 ? 1 : 0;
}
