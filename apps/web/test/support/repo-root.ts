import { existsSync, globSync, readFileSync } from "node:fs";
import path from "node:path";
import { runInThisContext } from "node:vm";

// Stryker はテストを apps/web/.stryker-tmp/sandbox-*/ にコピーして実行するので、相対の段数で最上位を決められない。
// 上へたどって、Makefile と packages/core/go.mod がそろう所を最上位とする
function repoRoot(): string {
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
  return dir;
}

export function readRepoFile(name: string): string {
  return readFileSync(path.join(repoRoot(), name), "utf8");
}

// 画面が <script> で読むものを、読み込んだときと同じくグローバルスコープで動かす
export function runRepoScript(name: string): void {
  runInThisContext(readRepoFile(name), { filename: name });
}

export function readRepoBytes(name: string): Uint8Array<ArrayBuffer> {
  return new Uint8Array(readFileSync(path.join(repoRoot(), name)));
}

export function findRepoFiles(pattern: string): string[] {
  return globSync(pattern, { cwd: repoRoot() });
}
