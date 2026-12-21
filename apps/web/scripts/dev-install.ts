// make dev の前半。web の依存が入っていないか古ければ、渡したコマンド（make web-install）で入れ直す。
// 使い方: node apps/web/scripts/dev-install.ts <入れるコマンド...>（リポジトリの最上位で流す）
import { realpathSync, statSync } from "node:fs";
import path from "node:path";

import { execIn, symlinkOn } from "./sys.ts";
import type { Exec } from "./sys.ts";
import { stdPrinter } from "./ui.ts";
import type { Env, Printer } from "./ui.ts";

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

export interface Deps {
  root: string;
  env: Env;
  exec: Exec;
  printer: Printer;
}

const exitUsage = 2;

export function main(install: string[], d: Deps): number {
  if (install.length === 0) {
    d.printer.fail("使い方: node apps/web/scripts/dev-install.ts <入れるコマンド...>");
    return exitUsage;
  }
  const steps = d.printer.steps(2);
  // npm ci はリンク先を消し、Vite は中にキャッシュを書くので、リンクなら止める
  const link = symlinkOn(d.root, modules);
  if (
    !steps.report(
      `${modules} がシンボリックリンクでない`,
      link === undefined ? [] : [`${link} がシンボリックリンク`],
    )
  ) {
    return 1;
  }
  let why: string | undefined;
  try {
    why = staleReason(d.root);
  } catch (error) {
    steps.report("依存が package-lock.json のとおりか確かめる", [(error as Error).message]);
    return 1;
  }
  if (why === undefined) {
    steps.report("依存は package-lock.json のとおり入っている", []);
    return 0;
  }
  d.printer.say(`入れ直す: ${why}`);
  const r = d.exec(install, d.env);
  return steps.report("依存を入れ直す", r.ok ? [] : [r.why]) ? 0 : 1;
}

// シンボリックリンク越しに呼ばれても入口と分かるよう、実体のパスで比べる
const [, entry, ...args] = process.argv;
if (entry && realpathSync(entry) === realpathSync(import.meta.filename)) {
  // oxlint-disable-next-line node/no-process-env -- 入れるコマンド（make）に make の環境をそのまま引き継ぐ
  const { env } = process;
  const root = process.cwd();
  process.exitCode = main(args, { root, env, exec: execIn(root), printer: stdPrinter(env) });
}
