import { spawnSync } from "node:child_process";
import type { SpawnSyncOptions, SpawnSyncReturns } from "node:child_process";

// 単位はミリ秒
export const childTimeout = 30_000;
// 同期で待つ間は Vitest の期限が働かず、返ってから既定の 5 秒を超えたとして落ちる。
// childTimeout までに終わった子を落とさないよう、childTimeout で実行するテストの期限はこちらにする
export const childTestTimeout = childTimeout + 5000;

// 落ちた理由に含める標準エラーの長さ。単位は文字
const stderrTail = 1000;

// 期限が無いと、子が固まったときに Vitest も返らない
export function runChild(
  cmd: string,
  args: string[],
  options: Pick<SpawnSyncOptions, "cwd" | "env" | "timeout"> = {},
): SpawnSyncReturns<string> {
  const { timeout = childTimeout } = options;
  const r = spawnSync(cmd, args, { ...options, encoding: "utf8", timeout, killSignal: "SIGKILL" });
  if ((r.error as NodeJS.ErrnoException | undefined)?.code === "ETIMEDOUT") {
    const why = `${[cmd, ...args].join(" ")} が ${timeout / 1000} 秒で終わらないので止めた`;
    const said = r.stderr.trimEnd().slice(-stderrTail);
    throw new Error(said === "" ? why : `${why}: ${said}`);
  }
  if (r.error) {
    throw r.error;
  }
  return r;
}
