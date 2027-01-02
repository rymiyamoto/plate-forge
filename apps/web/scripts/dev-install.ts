// make dev の前半。web の依存が入っていないか古いかを決め、入れ直すべきなら終了コード 3 で知らせる。
// 入れ直しは make が make web-install で実行する。Node から make を起動すると、Node が 0〜2 番より後ろの
// ファイル記述子を子に渡さないので jobserver が切れ、子の make が -j1 に落ちるため。
// 使い方: node apps/web/scripts/dev-install.ts（引数なし。リポジトリの最上位で実行する）
import { realpathSync, statSync } from "node:fs";
import path from "node:path";

import { linkProblem } from "./sys.ts";
import { stdPrinter } from "./ui.ts";
import type { Printer } from "./ui.ts";

const modules = "apps/web/node_modules";
const lock = "apps/web/package-lock.json";
// npm ci は入れ終えたときにこれを書く
const installed = `${modules}/.package-lock.json`;

// 入れ直す理由を返す。要らなければ undefined
export function staleReason(root: string): string | undefined {
  const done = statSync(path.join(root, installed), { bigint: true, throwIfNoEntry: false });
  if (!done?.isFile()) {
    return `${installed} が無い（まだ入れていない）`;
  }
  const want = statSync(path.join(root, lock), { bigint: true, throwIfNoEntry: false });
  if (want === undefined) {
    throw new Error(`${lock} が無い`);
  }
  // 入れた後に依存が変わった（ブランチの切り替えなど）とみなす。find -newer と同じく、同じ時刻なら新しくない
  if (want.mtimeNs > done.mtimeNs) {
    return `${lock} が入れた後に変わった`;
  }
  return undefined;
}

const exitUsage = 2;
// Makefile の dev がこの値を見て make web-install を実行する
export const exitStale = 3;

export function main(args: string[], root: string, printer: Printer): number {
  if (args.length > 0) {
    printer.fail("使い方: node apps/web/scripts/dev-install.ts（引数なし）");
    return exitUsage;
  }
  const steps = printer.steps(2);
  // npm ci はリンク先を消し、Vite は中にキャッシュを書くので、リンクなら止める
  const link = linkProblem(root, modules);
  if (!steps.report(`${modules} がシンボリックリンクでない`, link === undefined ? [] : [link])) {
    return 1;
  }
  let why: string | undefined;
  try {
    why = staleReason(root);
  } catch (error) {
    steps.report("依存が package-lock.json のとおりか確かめる", [(error as Error).message]);
    return 1;
  }
  if (why === undefined) {
    steps.report("依存は package-lock.json のとおり入っている", []);
    return 0;
  }
  steps.report("依存が package-lock.json と合わないので入れ直す", []);
  printer.say(`理由: ${why}`);
  return exitStale;
}

// シンボリックリンク越しに呼ばれても入口と分かるよう、実体のパスで比べる
const [, entry, ...args] = process.argv;
if (entry && realpathSync(entry) === realpathSync(import.meta.filename)) {
  // oxlint-disable-next-line node/no-process-env -- NO_COLOR で飾りを外す
  process.exitCode = main(args, process.cwd(), stdPrinter(process.env));
}
