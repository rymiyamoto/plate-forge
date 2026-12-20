// Stryker の break は流した範囲の合計で判定するので、ファイルごとにも break を下回らないかを確かめる。
// スコアの式は Stryker と同じ（検出 / (検出 + 生き残り + 未到達)、Ignored と型・実行のエラーは数えない）
import { readFileSync } from "node:fs";
import config from "../stryker.config.ts";

type Report = { files: Record<string, { mutants: { status: string }[] }> };

const report = JSON.parse(
  readFileSync(new URL("../reports/mutation/mutation.json", import.meta.url), "utf8"),
) as Report;
const min = config.thresholds?.break;
if (typeof min !== "number") throw new Error("stryker.config.ts に thresholds.break がない");
let failed = false;
for (const [file, { mutants }] of Object.entries(report.files)) {
  const count = (...statuses: string[]) =>
    mutants.filter((m) => statuses.includes(m.status)).length;
  const detected = count("Killed", "Timeout");
  const valid = detected + count("Survived", "NoCoverage");
  if (valid === 0) continue;
  const score = (detected / valid) * 100;
  if (score < min) {
    console.error(`${file}: ${score.toFixed(2)} が break の ${min} を下回る`);
    failed = true;
  }
}
if (failed) process.exit(1);
