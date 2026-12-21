import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

// make から呼ぶ入口として、別のプロセスで流したときの終了コードと出力を確かめる。
// 標準出力・標準エラーはパイプなので、色と絵文字を外した形になる
const script = (name: string) => fileURLToPath(new URL(`../scripts/${name}`, import.meta.url));

let cwd: string;

beforeEach(() => {
  cwd = mkdtempSync(path.join(tmpdir(), "script-entry-"));
});

afterEach(() => {
  rmSync(cwd, { recursive: true, force: true });
});

describe("スクリプトの入口", () => {
  it.each([
    {
      name: "web-clean.ts（引数なし）",
      args: ["web-clean.ts"],
      status: 0,
      out: "[1/3] OK 消す場所にシンボリックリンクが無い\n[2/3] OK 成果物と結果を消す\n[3/3] OK 空になったディレクトリを消す\nOK web の成果物と Stryker・Playwright の結果を消した\n",
      err: "",
    },
    {
      name: "web-clean.ts に引数",
      args: ["web-clean.ts", "x"],
      status: 2,
      out: "",
      err: "NG 使い方: node apps/web/scripts/web-clean.ts（引数なし）\n",
    },
    {
      name: "web-mutation.ts に引数なし",
      args: ["web-mutation.ts"],
      status: 2,
      out: "",
      err: "NG 使い方: node apps/web/scripts/web-mutation.ts <all|diff> <npm のコマンド...>\n",
    },
    {
      name: "web-mutation.ts の差分で MUTATION_BASE が無い",
      args: ["web-mutation.ts", "diff", "npm"],
      status: 1,
      out: "",
      err: "NG MUTATION_BASE が空\n",
    },
    {
      name: "dev-install.ts に引数",
      args: ["dev-install.ts", "make"],
      status: 2,
      out: "",
      err: "NG 使い方: node apps/web/scripts/dev-install.ts（引数なし）\n",
    },
    {
      name: "dev-install.ts でまだ入れていない",
      args: ["dev-install.ts"],
      status: 3,
      out: "[1/2] OK apps/web/node_modules がシンボリックリンクでない\n[2/2] OK 依存が package-lock.json と合わないので入れ直す\n理由: apps/web/node_modules/.package-lock.json が無い（まだ入れていない）\n",
      err: "",
    },
  ])("$name なら $status で終わる", ({ args, status, out, err }) => {
    const [name = "", ...rest] = args;
    const r = spawnSync(process.execPath, [script(name), ...rest], {
      cwd,
      encoding: "utf8",
      env: { PATH: "/usr/bin:/bin" },
    });
    expect({ status: r.status, out: r.stdout, err: r.stderr }).toStrictEqual({ status, out, err });
  });
});
