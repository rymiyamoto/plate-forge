import { execFileSync } from "node:child_process";
import {
  chmodSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { execIn, gitIn, linkProblem, removeEmptyDirs, withoutGitEnv } from "../../scripts/sys.ts";
import { childTestTimeout, runChild } from "./child.ts";

let root: string;

beforeEach(() => {
  root = mkdtempSync(path.join(tmpdir(), "sys-"));
});

afterEach(() => {
  rmSync(root, { recursive: true, force: true });
});

describe(withoutGitEnv, () => {
  it.each([
    { name: "空", env: {}, want: {} },
    { name: "GIT_ が無い", env: { PATH: "/bin", HOME: "/h" }, want: { PATH: "/bin", HOME: "/h" } },
    {
      name: "GIT_ で始まるものだけ外す",
      env: {
        GIT_DIR: "/x",
        GIT_INDEX_FILE: "/i",
        GIT_CONFIG_COUNT: "1",
        PATH: "/bin",
        MY_GIT_X: "1",
        GIT: "g",
      },
      want: { PATH: "/bin", MY_GIT_X: "1", GIT: "g" },
    },
  ])("$name", ({ env, want }) => {
    expect(withoutGitEnv(env)).toStrictEqual(want);
  });
});

// テストを実行する環境の git の設定（署名など）に左右されないようにする
// oxlint-disable-next-line node/no-process-env -- git を探す PATH だけを引き継ぐ
const isolated = () => ({ PATH: process.env.PATH, HOME: root, GIT_CONFIG_NOSYSTEM: "1" });

function gitRepo() {
  const env = isolated();
  const git = (...args: string[]) => execFileSync("git", args, { cwd: root, env });
  git("init", "-q", "-b", "main");
  writeFileSync(path.join(root, "a.txt"), "a");
  git("add", "a.txt");
  git("-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "a");
  return env;
}

describe(gitIn, () => {
  it("引き継いだ GIT_DIR に引きずられず、root のリポジトリを読む", () => {
    const env = gitRepo();
    const r = gitIn(root, { ...env, GIT_DIR: path.join(root, "nowhere"), GIT_WORK_TREE: "/" })([
      "ls-files",
      "-z",
    ]);
    expect(r).toStrictEqual({ ok: true, out: "a.txt\0" });
  });

  it("落ちたら終了コードと git の理由を返す", () => {
    gitRepo();
    const r = gitIn(root, isolated())(["rev-parse", "--verify", "no-such-ref"]);
    expect(r.ok).toBe(false);
    expect(!r.ok && r.why).toMatch(/^git が終了コード 128 で終わった: fatal: \S[^\n]*\S$/u);
  });

  it("落ちたら終了コードと、git が書いた理由を分けても返す", () => {
    gitRepo();
    const r = gitIn(root, isolated())(["rev-parse", "--verify", "--quiet", "no-such-ref"]);
    expect(r).toStrictEqual({
      ok: false,
      why: "git が終了コード 1 で終わった",
      status: 1,
      said: "",
    });
  });

  it("signal で止まったら、終了コードを付けずに返す", () => {
    const fake = path.join(root, "killed-git");
    writeFileSync(fake, "#!/bin/sh\nkill -TERM $$\n");
    chmodSync(fake, 0o755);
    expect(gitIn(root, isolated(), fake)([])).toStrictEqual({
      ok: false,
      why: `${fake} が SIGTERM で止まった`,
      said: "",
    });
  });

  it("既定の 1 MiB を超える出力も読む", () => {
    const fake = path.join(root, "big-git");
    // 2 MiB
    writeFileSync(fake, "#!/bin/sh\nhead -c 2097152 /dev/zero | tr '\\000' a\n");
    chmodSync(fake, 0o755);
    const r = gitIn(root, isolated(), fake)([]);
    expect(r).toStrictEqual({ ok: true, out: "a".repeat(2_097_152) });
  });

  it("見つかっても起動できなければ、そのときの理由を返す", () => {
    const r = gitIn(root, isolated(), root)(["status"]);
    expect(r.ok).toBe(false);
    expect(!r.ok && r.why).toMatch(/EACCES/u);
  });

  it("git が見つからなければそう返す", () => {
    const r = gitIn(root, isolated(), path.join(root, "no-git"))(["status"]);
    expect(r).toStrictEqual({
      ok: false,
      why: `${path.join(root, "no-git")} が見つからない`,
      said: "",
    });
  });

  it.each([
    {
      name: "UTF-8 でない",
      bytes: String.raw`\377`,
      want: { ok: false, why: "git の出力が UTF-8 として読めない" },
    },
    { name: "UTF-8 の日本語", bytes: String.raw`\343\201\202`, want: { ok: true, out: "あ" } },
    { name: "空", bytes: "", want: { ok: true, out: "" } },
  ])("出力が $name", ({ bytes, want }) => {
    const fake = path.join(root, "fake-git");
    writeFileSync(fake, `#!/bin/sh\nprintf '${bytes}'\n`);
    chmodSync(fake, 0o755);
    expect(gitIn(root, isolated(), fake)([])).toStrictEqual(want);
  });
});

describe(execIn, () => {
  it.each([
    { name: "0 で終わる", code: "process.exit(0)", want: { ok: true, out: "" } },
    {
      name: "1 で終わる",
      code: "process.exit(1)",
      want: { ok: false, why: `${process.execPath} が終了コード 1 で終わった` },
    },
    {
      name: "signal で止まる",
      code: "process.kill(process.pid, 'SIGTERM')",
      want: { ok: false, why: `${process.execPath} が SIGTERM で止まった` },
    },
  ])("$name", ({ code, want }) => {
    expect(execIn(root)([process.execPath, "-e", code], {})).toStrictEqual(want);
  });

  it("root で動かし、渡した環境だけを渡す", () => {
    const code =
      "require('fs').writeFileSync('out.json', JSON.stringify([process.cwd(), process.env.X, process.env.HOME ?? null]))";
    expect(execIn(root)([process.execPath, "-e", code], { X: "1" }).ok).toBe(true);
    expect(JSON.parse(readFileSync(path.join(root, "out.json"), "utf8"))).toStrictEqual([
      realpathSync(root),
      "1",
      null,
    ]);
  });

  it(
    "子の出力は取り込まずに、そのまま自分の標準出力・標準エラーに流す",
    () => {
      const sys = new URL("../../scripts/sys.ts", import.meta.url).href;
      const child = `process.stdout.write("out"); process.stderr.write("err")`;
      const code = `const [sys, child] = process.argv.slice(1);
        import(sys).then((m) => m.execIn(".")([process.execPath, "-e", child], {}))`;
      const r = runChild(process.execPath, ["-e", code, sys, child], { cwd: root });
      expect({ out: r.stdout, err: r.stderr }).toStrictEqual({ out: "out", err: "err" });
    },
    childTestTimeout,
  );

  it("見つからないコマンドはそう返す", () => {
    expect(execIn(root)(["./no-such-command"], {})).toStrictEqual({
      ok: false,
      why: "./no-such-command が見つからない",
    });
  });
});

describe(linkProblem, () => {
  // 先頭・途中・最後がリンク、リンクなし、途中から無い
  it.each([
    { name: "リンクが無い", rel: "a/b/c", link: undefined, want: undefined },
    { name: "まだ無いパス", rel: "x/y/z", link: undefined, want: undefined },
    { name: "先頭がリンク", rel: "l/b/c", link: "l", want: "l がシンボリックリンク" },
    { name: "途中がリンク", rel: "a/l/c", link: "a/l", want: "a/l がシンボリックリンク" },
    { name: "最後がリンク", rel: "a/b/l", link: "a/b/l", want: "a/b/l がシンボリックリンク" },
    { name: "1 段でリンク", rel: "l", link: "l", want: "l がシンボリックリンク" },
  ])("$name", ({ rel, link, want }) => {
    mkdirSync(path.join(root, "a/b/c"), { recursive: true });
    if (link !== undefined) {
      symlinkSync(path.join(root, "a/b/c"), path.join(root, link));
    }
    expect(linkProblem(root, rel)).toBe(want);
  });

  it("リンク切れもリンクとして見つける", () => {
    symlinkSync(path.join(root, "gone"), path.join(root, "l"));
    expect(linkProblem(root, "l/x")).toBe("l がシンボリックリンク");
  });

  it("途中が通常のファイルなら、調べられないとして返す", () => {
    writeFileSync(path.join(root, "f"), "");
    expect(linkProblem(root, "f/x/y")).toMatch(/^f\/x を調べられない: ENOTDIR/u);
  });
});

describe(removeEmptyDirs, () => {
  it("並べた順に、空になったディレクトリだけを消す", () => {
    mkdirSync(path.join(root, "p/w"), { recursive: true });
    mkdirSync(path.join(root, "q/keep"), { recursive: true });
    mkdirSync(path.join(root, "r"), { recursive: true });
    writeFileSync(path.join(root, "r/f"), "");
    writeFileSync(path.join(root, "file"), "");
    removeEmptyDirs(root, ["p/w", "p", "q", "r", "none", "file"]);
    expect(["p", "q/keep", "r/f", "file"].map((p) => existsSync(path.join(root, p)))).toStrictEqual(
      [false, true, true, true],
    );
  });
});
