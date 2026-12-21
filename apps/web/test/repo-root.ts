import { existsSync, readFileSync } from "node:fs";
import path from "node:path";

// Stryker はテストを apps/web/.stryker-tmp/sandbox-*/ に写して流すので、相対の段数で最上位を決められない。
// 上へたどって、Makefile と packages/core/go.mod がそろう所を最上位とする
export function readRepoFile(name: string): string {
  let dir = import.meta.dirname;
  while (!(
    existsSync(path.join(dir, "Makefile")) && existsSync(path.join(dir, "packages/core/go.mod"))
  )) {
    const up = path.dirname(dir);
    if (up === dir) {
      throw new Error("リポジトリの最上位が見つからない");
    }
    dir = up;
  }
  return readFileSync(path.join(dir, name), "utf8");
}
