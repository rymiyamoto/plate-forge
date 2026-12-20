// Stryker の break は流した範囲の合計で判定し、変異が 0 件だとスコアが NaN のまま通るので、
// 0 件でないこと・ファイルごとにも break を下回らないことを確かめる。
// スコアの式は Stryker と同じ（検出 / (検出 + 生き残り + 未到達)、Ignored と型・実行のエラーは数えない）
import { readFileSync, realpathSync } from "node:fs";

import config, { canary, listed } from "../stryker.config.ts";

export interface Report {
  files: Record<string, { mutants: { status: string }[] }>;
}

export interface Checked {
  errors: string[];
  // 変異が 0 件で通した差分のファイル
  empty: string[];
}

// 丸め上げて break ちょうどに見えないよう、小数 2 桁で切り捨てる。浮動小数の誤差を避けて件数の整数で割る
function floor2(detected: number, valid: number): string {
  const hundredths = Math.floor((detected * 10_000) / valid);
  return `${Math.floor(hundredths / 100)}.${String(hundredths % 100).padStart(2, "0")}`;
}

// files は差分版で流したファイル。undefined なら全体を流した
export function check(report: Report, min: number, files?: string[]): Checked {
  const errors: string[] = [];
  let total = 0;
  for (const [file, { mutants }] of Object.entries(report.files)) {
    const count = (...statuses: string[]) =>
      mutants.filter((m) => statuses.includes(m.status)).length;
    const detected = count("Killed", "Timeout");
    const valid = detected + count("Survived", "NoCoverage");
    total += valid;
    if (valid === 0) {
      continue;
    }
    const score = (detected / valid) * 100;
    if (score < min) {
      errors.push(
        `${file}: ${floor2(detected, valid)}（${detected}/${valid}）が break の ${min} を下回る`,
      );
    }
  }
  if (files === undefined) {
    if (total === 0) {
      errors.push("変異が 0 件。mutate や除外の設定と、置き場所のパスの glob の記号を確かめる");
    }
    return { errors, empty: [] };
  }
  // Stryker は変異が 0 件のファイルをレポートに載せないので、当たらなかったのと見分けるために canary を足して流している
  if (!(canary in report.files)) {
    errors.push(
      `${canary} がレポートに無い。どのファイルにも当たっていないか、${canary} が消えた・名前が変わった・変異が 0 件になった。` +
        "除外の設定、置き場所のパスの glob の記号、stryker.config.ts の canary を確かめる",
    );
    return { errors, empty: [] };
  }
  return { errors, empty: files.filter((f) => !(f in report.files)) };
}

// シンボリックリンク越しに呼ばれても入口と分かるよう、実体のパスで比べる
const [, entry] = process.argv;
if (entry && realpathSync(entry) === realpathSync(import.meta.filename)) {
  const report = JSON.parse(
    readFileSync(new URL("../reports/mutation/mutation.json", import.meta.url), "utf8"),
  ) as Report;
  const { errors, empty } = check(report, config.thresholds.break, listed);
  for (const f of empty) {
    console.error(`${f}: 変異が 0 件`);
  }
  for (const e of errors) {
    console.error(e);
  }
  process.exitCode = errors.length > 0 ? 1 : 0;
}
