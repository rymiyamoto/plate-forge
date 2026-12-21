// make web-clean の中身。web の成果物と Stryker・Playwright の結果を消す。
// 使い方: node apps/web/scripts/web-clean.ts（リポジトリの最上位で流す）。
// 開発サーバーのローカルのデータ（apps/web/.cloudflare/state）は作り直せないことがあるので残す
import { realpathSync, rmSync } from "node:fs";
import path from "node:path";

import { removeEmptyDirs, symlinkOn } from "./sys.ts";
import { stdPrinter } from "./ui.ts";
import type { Printer } from "./ui.ts";

// make wasm の WASM_DIR_WEB
const wasmDir = "apps/web/public/wasm";
export const files = [
  `${wasmDir}/core.wasm`,
  `${wasmDir}/wasm_exec.js`,
  `${wasmDir}/wasm_exec.js.tmp`,
];
export const dirs = [
  "apps/web/.cloudflare/output",
  "apps/web/.cloudflare/types",
  "apps/web/reports",
  "apps/web/.stryker-tmp",
  "apps/web/test-results",
  "apps/web/playwright-report",
  "apps/web/blob-report",
];
// 消した後に空なら消す。深いものから
export const emptyDirs = [wasmDir, "apps/web/public", "apps/web/.cloudflare"];
// 消す先かその途中がリンクだと、リンクの先を消してしまう
export const guarded = [wasmDir, ...dirs];

export function main(root: string, printer: Printer): number {
  const steps = printer.steps(3);
  const links = [...new Set(guarded.map((g) => symlinkOn(root, g)).filter((l) => l !== undefined))];
  if (
    !steps.report(
      "消す場所にシンボリックリンクが無い",
      links.map((l) => `${l} がシンボリックリンク`),
    )
  ) {
    return 1;
  }
  try {
    for (const f of files) {
      rmSync(path.join(root, f), { force: true });
    }
    for (const d of dirs) {
      rmSync(path.join(root, d), { recursive: true, force: true });
    }
  } catch (error) {
    steps.report("成果物と結果を消す", [(error as Error).message]);
    return 1;
  }
  steps.report("成果物と結果を消す", []);
  try {
    removeEmptyDirs(root, emptyDirs);
  } catch (error) {
    steps.report("空になったディレクトリを消す", [(error as Error).message]);
    return 1;
  }
  steps.report("空になったディレクトリを消す", []);
  printer.succeed("web の成果物と Stryker・Playwright の結果を消した");
  return 0;
}

// シンボリックリンク越しに呼ばれても入口と分かるよう、実体のパスで比べる
const [, entry, ...args] = process.argv;
if (entry && realpathSync(entry) === realpathSync(import.meta.filename)) {
  // oxlint-disable-next-line node/no-process-env -- NO_COLOR で飾りを外す
  const { env } = process;
  const printer = stdPrinter(env);
  if (args.length > 0) {
    printer.fail("使い方: node apps/web/scripts/web-clean.ts（引数なし）");
    process.exitCode = 2;
  } else {
    process.exitCode = main(process.cwd(), printer);
  }
}
