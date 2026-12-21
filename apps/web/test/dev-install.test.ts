import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  symlinkSync,
  utimesSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { main, staleReason } from "../scripts/dev-install.ts";
import type { Run } from "../scripts/sys.ts";
import type { Env } from "../scripts/ui.ts";
import { printer } from "../scripts/ui.ts";

let root: string;

beforeEach(() => {
  root = mkdtempSync(path.join(tmpdir(), "dev-install-"));
});

afterEach(() => {
  rmSync(root, { recursive: true, force: true });
});

const lock = "apps/web/package-lock.json";
const installed = "apps/web/node_modules/.package-lock.json";

// 時刻は秒。undefined なら作らない
function arrange(lockAt: number | undefined, installedAt?: number) {
  mkdirSync(path.join(root, "apps/web/node_modules"), { recursive: true });
  for (const [f, at] of [
    [lock, lockAt],
    [installed, installedAt],
  ] as const) {
    if (at !== undefined) {
      writeFileSync(path.join(root, f), "{}");
      utimesSync(path.join(root, f), at, at);
    }
  }
}

describe(staleReason, () => {
  // package-lock.json が入れた時刻より前・同じ・後（1 ミリ秒の差も見る）
  it.each([
    { name: "入れた後に変わっていない", lockAt: 1000, installedAt: 2000, want: undefined },
    { name: "同じ時刻", lockAt: 2000, installedAt: 2000, want: undefined },
    { name: "1 ミリ秒前", lockAt: 1999.999, installedAt: 2000, want: undefined },
    {
      name: "1 ミリ秒後",
      lockAt: 2000.001,
      installedAt: 2000,
      want: `${lock} が入れた後に変わった`,
    },
    {
      name: "入れた後に変わった",
      lockAt: 3000,
      installedAt: 2000,
      want: `${lock} が入れた後に変わった`,
    },
    {
      name: "まだ入れていない",
      lockAt: 1000,
      installedAt: undefined,
      want: `${installed} が無い（まだ入れていない）`,
    },
  ])("$name", ({ lockAt, installedAt, want }) => {
    arrange(lockAt, installedAt);
    expect(staleReason(root)).toBe(want);
  });

  it("入れた印がディレクトリなら入れていないとみなす", () => {
    arrange(1000);
    mkdirSync(path.join(root, installed));
    expect(staleReason(root)).toBe(`${installed} が無い（まだ入れていない）`);
  });

  it("package-lock.json が無ければ止める", () => {
    arrange(undefined, 1000);
    expect(() => staleReason(root)).toThrow(`${lock} が無い`);
  });
});

const passed: Run = { ok: true, out: "" };

function deps(result = passed) {
  const calls: { argv: string[]; env: Env }[] = [];
  const out: string[] = [];
  const err: string[] = [];
  return {
    calls,
    out,
    err,
    d: {
      root,
      env: { PATH: "/bin" },
      exec: (argv: string[], env: Env) => {
        calls.push({ argv, env });
        return result;
      },
      printer: printer(
        (s) => out.push(s),
        (s) => err.push(s),
        false,
      ),
    },
  };
}

const install = ["make", "web-install"];

describe(main, () => {
  it("コマンドが無ければ使い方を出して 2 で終わる", () => {
    const t = deps();
    expect(main([], t.d)).toBe(2);
    expect(t.calls).toStrictEqual([]);
    expect(t.err).toStrictEqual([
      "NG 使い方: node apps/web/scripts/dev-install.ts <入れるコマンド...>\n",
    ]);
  });

  it("新しければ入れ直さない", () => {
    arrange(1000, 2000);
    const t = deps();
    expect(main(install, t.d)).toBe(0);
    expect(t.calls).toStrictEqual([]);
    expect(t.out).toStrictEqual([
      "[1/2] OK apps/web/node_modules がシンボリックリンクでない\n",
      "[2/2] OK 依存は package-lock.json のとおり入っている\n",
    ]);
  });

  it.each([
    { name: "古い", lockAt: 3000, installedAt: 2000 },
    { name: "入れていない", lockAt: 1000, installedAt: undefined },
  ])("$name なら渡したコマンドを環境ごと流す", ({ lockAt, installedAt }) => {
    arrange(lockAt, installedAt);
    const t = deps();
    expect(main(install, t.d)).toBe(0);
    expect(t.calls).toStrictEqual([{ argv: install, env: { PATH: "/bin" } }]);
    expect(t.out.slice(1)).toStrictEqual([
      `入れ直す: ${staleReason(root)}\n`,
      "[2/2] OK 依存を入れ直す\n",
    ]);
  });

  it("入れ直しが落ちたら 1 で終わる", () => {
    arrange(3000, 2000);
    const t = deps({ ok: false, why: "make が終了コード 2 で終わった" });
    expect(main(install, t.d)).toBe(1);
    expect(t.out.at(-1)).toBe("[2/2] NG 依存を入れ直す\n");
    expect(t.err).toStrictEqual(["      make が終了コード 2 で終わった\n"]);
  });

  it("package-lock.json が無ければ入れずに 1 で終わる", () => {
    arrange(undefined, 1000);
    const t = deps();
    expect(main(install, t.d)).toBe(1);
    expect(t.calls).toStrictEqual([]);
    expect(t.out.at(-1)).toBe("[2/2] NG 依存が package-lock.json のとおりか確かめる\n");
    expect(t.err).toStrictEqual([`      ${lock} が無い\n`]);
  });

  it.each([
    { name: "node_modules", link: "apps/web/node_modules" },
    { name: "apps/web", link: "apps/web" },
  ])("$name がシンボリックリンクなら、入れずに止める", ({ link }) => {
    mkdirSync(path.join(root, "elsewhere/node_modules"), { recursive: true });
    mkdirSync(path.dirname(path.join(root, link)), { recursive: true });
    symlinkSync(
      path.join(root, link === "apps/web" ? "elsewhere" : "elsewhere/node_modules"),
      path.join(root, link),
    );
    const t = deps();
    expect(main(install, t.d)).toBe(1);
    expect(t.calls).toStrictEqual([]);
    expect(t.err).toStrictEqual([`      ${link} がシンボリックリンク\n`]);
    expect(existsSync(path.join(root, "elsewhere/node_modules"))).toBe(true);
  });
});
