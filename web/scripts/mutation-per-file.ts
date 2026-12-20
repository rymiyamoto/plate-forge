// Stryker の break は流した範囲の合計で判定するので、ファイルごとにも break を下回らないかを確かめる。
// スコアの式は Stryker と同じ（検出 / (検出 + 生き残り + 未到達)、Ignored と型・実行のエラーは数えない）
import { readFileSync, realpathSync } from "node:fs";

import config from "../stryker.config.ts";

export interface Report {
  files: Record<string, { mutants: { status: string }[] }>;
}

// break を下回るファイルの説明を返す。空なら通す
export function belowBreak(report: Report, min: number): string[] {
  const errors: string[] = [];
  for (const [file, { mutants }] of Object.entries(report.files)) {
    const count = (...statuses: string[]) =>
      mutants.filter((m) => statuses.includes(m.status)).length;
    const detected = count("Killed", "Timeout");
    const valid = detected + count("Survived", "NoCoverage");
    if (valid === 0) {
      continue;
    }
    const score = (detected / valid) * 100;
    if (score < min) {
      errors.push(`${file}: ${score.toFixed(2)} が break の ${min} を下回る`);
    }
  }
  return errors;
}

// シンボリックリンク越しに呼ばれても入口と分かるよう、実体のパスで比べる
const [, entry] = process.argv;
if (entry && realpathSync(entry) === realpathSync(import.meta.filename)) {
  const report = JSON.parse(
    readFileSync(new URL("../reports/mutation/mutation.json", import.meta.url), "utf8"),
  ) as Report;
  const errors = belowBreak(report, config.thresholds.break);
  for (const e of errors) {
    console.error(e);
  }
  process.exitCode = errors.length > 0 ? 1 : 0;
}
