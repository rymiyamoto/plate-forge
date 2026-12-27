import {
  chmodSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { printer } from "../../scripts/ui.ts";
import { dirs, files, guarded, main, wasmDir } from "../../scripts/web-clean.ts";
import { readRepoFile } from "../support/repo-root.ts";

let root: string;

beforeEach(() => {
  root = mkdtempSync(path.join(tmpdir(), "web-clean-"));
});

afterEach(() => {
  chmodSync(root, 0o755);
  rmSync(root, { recursive: true, force: true });
});

function put(...rels: string[]) {
  for (const rel of rels) {
    mkdirSync(path.dirname(path.join(root, rel)), { recursive: true });
    writeFileSync(path.join(root, rel), "");
  }
}

const exists = (rel: string) => existsSync(path.join(root, rel));

function run() {
  const out: string[] = [];
  const err: string[] = [];
  const code = main(
    root,
    printer(
      (s) => out.push(s),
      (s) => err.push(s),
      false,
    ),
  );
  return { code, out, err };
}

describe(main, () => {
  it("成果物と結果を消し、空になったディレクトリも消す", () => {
    put(...files, ...dirs.map((d) => `${d}/x`));
    const r = run();
    expect(r.code).toBe(0);
    expect([...files, ...dirs].filter((p) => exists(p))).toStrictEqual([]);
    expect(["apps/web/public", "apps/web/.cloudflare"].map((p) => exists(p))).toStrictEqual([
      false,
      false,
    ]);
    expect(r.out).toStrictEqual([
      "[1/3] OK 消す場所にシンボリックリンクが無い\n",
      "[2/3] OK 成果物と結果を消す\n",
      "[3/3] OK 空になったディレクトリを消す\n",
      "OK web の成果物と Stryker・Playwright の結果を消した\n",
    ]);
  });

  it.each([
    "apps/web/public/wasm/core.wasm",
    "apps/web/public/wasm/wasm_exec.js",
    "apps/web/public/wasm/wasm_exec.js.tmp",
    "apps/web/.cloudflare/output/x",
    "apps/web/.cloudflare/types/x",
    "apps/web/reports/x",
    "apps/web/.stryker-tmp/x",
    "apps/web/test-results/x",
    "apps/web/playwright-report/x",
    "apps/web/blob-report/x",
  ])("%s を消す", (rel) => {
    put(rel);
    expect(run().code).toBe(0);
    expect(exists(rel)).toBe(false);
  });

  it("消すもの以外と、開発サーバーのデータは残す", () => {
    put(
      ...files,
      "apps/web/public/wasm/other.bin",
      "apps/web/public/favicon.png",
      "apps/web/.cloudflare/state/db",
      "apps/web/src/a.ts",
    );
    expect(run().code).toBe(0);
    expect(
      [
        "apps/web/public/wasm/other.bin",
        "apps/web/public/favicon.png",
        "apps/web/.cloudflare/state/db",
        "apps/web/src/a.ts",
      ].map((p) => exists(p)),
    ).toStrictEqual([true, true, true, true]);
  });

  it("消す WASM の置き場所は Makefile の WASM_DIR_WEB と同じ", () => {
    const mk = readRepoFile("Makefile");
    const defined = [...mk.matchAll(/^override WASM_DIR_WEB := (?<dir>.*)$/gmu)].map(
      (m) => m.groups?.dir,
    );
    expect(defined).toStrictEqual([wasmDir]);
  });

  it("途中が通常のファイルなら、何も消さずに止める", () => {
    put("apps/web/public/wasm/core.wasm", "apps/web/.cloudflare");
    const r = run();
    expect(r.code).toBe(1);
    expect(exists("apps/web/public/wasm/core.wasm")).toBe(true);
    expect(r.err).toStrictEqual([
      expect.stringMatching(/^ {6}apps\/web\/\.cloudflare\/output を調べられない: ENOTDIR/u),
      expect.stringMatching(/^ {6}apps\/web\/\.cloudflare\/types を調べられない: ENOTDIR/u),
    ]);
  });

  it("何も無くても通す", () => {
    expect(run().code).toBe(0);
  });

  it.each([...guarded, "apps/web", "apps/web/public", "apps/web/.cloudflare/output"])(
    "%s がシンボリックリンクなら、何も消さずに止める",
    (link) => {
      put("elsewhere/keep", "apps/web/reports/r");
      mkdirSync(path.dirname(path.join(root, link)), { recursive: true });
      rmSync(path.join(root, link), { recursive: true, force: true });
      symlinkSync(path.join(root, "elsewhere"), path.join(root, link));
      const r = run();
      expect(r.code).toBe(1);
      expect(exists("elsewhere/keep")).toBe(true);
      expect(r.out).toStrictEqual(["[1/3] NG 消す場所にシンボリックリンクが無い\n"]);
      expect(r.err).toContain(`      ${link} がシンボリックリンク\n`);
    },
  );

  it("空になったディレクトリを消せなければ 1 で終わる", () => {
    mkdirSync(path.join(root, "apps/web/public/wasm"), { recursive: true });
    chmodSync(path.join(root, "apps/web/public"), 0o555);
    const r = run();
    chmodSync(path.join(root, "apps/web/public"), 0o755);
    expect(r.code).toBe(1);
    expect(r.out.at(-1)).toBe("[3/3] NG 空になったディレクトリを消す\n");
    expect(r.err[0]).toMatch(/^ {6}EACCES/u);
  });

  it("消せなければ 1 で終わる", () => {
    put("apps/web/reports/r");
    chmodSync(path.join(root, "apps/web"), 0o555);
    const r = run();
    chmodSync(path.join(root, "apps/web"), 0o755);
    expect(r.code).toBe(1);
    expect(r.out.at(-1)).toBe("[2/3] NG 成果物と結果を消す\n");
  });
});
