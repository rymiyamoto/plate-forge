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

import { exitStale, main, staleReason } from "../../scripts/dev-install.ts";
import { printer } from "../../scripts/ui.ts";
import { readRepoFile } from "../support/repo-root.ts";
import { childTestTimeout, runChild } from "./child.ts";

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

  it("npm ci が入れ終えたときに書くファイルがディレクトリなら入れていないとみなす", () => {
    arrange(1000);
    mkdirSync(path.join(root, installed));
    expect(staleReason(root)).toBe(`${installed} が無い（まだ入れていない）`);
  });

  it("package-lock.json が無ければ止める", () => {
    arrange(undefined, 1000);
    expect(() => staleReason(root)).toThrow(`${lock} が無い`);
  });
});

function run(args: string[] = []) {
  const out: string[] = [];
  const err: string[] = [];
  const code = main(
    args,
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
  it("引数があれば使い方を出して 2 で終わる", () => {
    arrange(1000, 2000);
    const r = run(["make"]);
    expect(r.code).toBe(2);
    expect(r.err).toStrictEqual(["NG 使い方: node apps/web/scripts/dev-install.ts（引数なし）\n"]);
    expect(r.out).toStrictEqual([]);
  });

  it("新しければ 0 で終わる", () => {
    arrange(1000, 2000);
    expect(run()).toStrictEqual({
      code: 0,
      out: [
        "[1/2] OK apps/web/node_modules がシンボリックリンクでない\n",
        "[2/2] OK 依存は package-lock.json のとおり入っている\n",
      ],
      err: [],
    });
  });

  it.each([
    { name: "古い", lockAt: 3000, installedAt: 2000, why: `${lock} が入れた後に変わった` },
    {
      name: "入れていない",
      lockAt: 1000,
      installedAt: undefined,
      why: `${installed} が無い（まだ入れていない）`,
    },
  ])(
    "$name なら理由を出し、make に入れ直させる終了コードで終わる",
    ({ lockAt, installedAt, why }) => {
      arrange(lockAt, installedAt);
      const r = run();
      expect(r.code).toBe(exitStale);
      expect(r.out.slice(1)).toStrictEqual([
        "[2/2] OK 依存が package-lock.json と合わないので入れ直す\n",
        `理由: ${why}\n`,
      ]);
    },
  );

  // Makefile の dev のレシピから終了コードで分ける所を取り出し、dev-install.ts と make をモックに差し替えて実行する。
  // モックの make は web-install のときだけ install で終わる
  it.each([
    { code: 0, install: 0, status: 0, out: "make web-dev\n" },
    { code: 1, install: 0, status: 1, out: "" },
    { code: 2, install: 0, status: 2, out: "" },
    { code: exitStale, install: 0, status: 0, out: "make web-install\nmake web-dev\n" },
    { code: exitStale, install: 5, status: 5, out: "make web-install\n" },
    { code: 4, install: 0, status: 4, out: "" },
  ])(
    "Makefile の dev は、dev-install.ts が $code で、web-install が $install で終わると $status で終わり、$out を出力する",
    ({ code, install, status, out }) => {
      const recipe =
        /^dev:\n(?<body>(?:\t.*\n)+)/mu.exec(readRepoFile("Makefile"))?.groups?.body ?? "";
      const joined = recipe.replaceAll("\\\n\t", " ");
      const branch = /\{ rc=0;.*$/mu.exec(joined)?.[0] ?? "";
      expect(branch).toContain("$(NODE) apps/web/scripts/dev-install.ts");
      const sh = branch
        .replace("$(NODE) apps/web/scripts/dev-install.ts", "node_dev_install")
        .replaceAll("$(MAKE)", "fake_make")
        .replaceAll("$$", "$");
      const fakes = [
        `node_dev_install() { return ${code}; }`,
        `fake_make() { echo make "$1"; [ "$1" != web-install ] || return ${install}; }`,
      ].join("; ");
      const r = runChild("/bin/sh", ["-c", `${fakes}; ${sh}`]);
      expect({ status: r.status, out: r.stdout }).toStrictEqual({ status, out });
    },
    childTestTimeout,
  );

  it("package-lock.json が無ければ 1 で終わる", () => {
    arrange(undefined, 1000);
    const r = run();
    expect(r.code).toBe(1);
    expect(r.out.at(-1)).toBe("[2/2] NG 依存が package-lock.json のとおりか確かめる\n");
    expect(r.err).toStrictEqual([`      ${lock} が無い\n`]);
  });

  it.each([
    { name: "node_modules", link: "apps/web/node_modules" },
    { name: "apps/web", link: "apps/web" },
  ])("$name がシンボリックリンクなら止める", ({ link }) => {
    mkdirSync(path.join(root, "elsewhere/node_modules"), { recursive: true });
    mkdirSync(path.dirname(path.join(root, link)), { recursive: true });
    symlinkSync(
      path.join(root, link === "apps/web" ? "elsewhere" : "elsewhere/node_modules"),
      path.join(root, link),
    );
    const r = run();
    expect(r.code).toBe(1);
    expect(r.err).toStrictEqual([`      ${link} がシンボリックリンク\n`]);
    expect(existsSync(path.join(root, "elsewhere/node_modules"))).toBe(true);
  });

  it("途中が通常のファイルなら、調べられないとして止める", () => {
    writeFileSync(path.join(root, "apps"), "");
    const r = run();
    expect(r.code).toBe(1);
    expect(r.err[0]).toMatch(/^ {6}apps\/web を調べられない: ENOTDIR/u);
  });
});
