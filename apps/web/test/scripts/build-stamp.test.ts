import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { buildStamp, dateInJapan } from "../../scripts/build-stamp.ts";
import { gitIn } from "../../scripts/sys.ts";

describe(dateInJapan, () => {
  it.each([
    { name: "日付が変わる直前", at: "2026-12-27T14:59:59.999Z", want: "2026-12-27" },
    { name: "日付が変わる時刻", at: "2026-12-27T15:00:00Z", want: "2026-12-28" },
    { name: "UTC の日付が変わる直前", at: "2026-12-27T23:59:59Z", want: "2026-12-28" },
    { name: "UTC の日付が変わる時刻", at: "2026-12-28T00:00:00Z", want: "2026-12-28" },
    { name: "年が変わる直前", at: "2026-12-31T14:59:59Z", want: "2026-12-31" },
    { name: "年が変わる時刻", at: "2026-12-31T15:00:00Z", want: "2027-01-01" },
    { name: "うるう日になる時刻", at: "2028-02-28T15:00:00Z", want: "2028-02-29" },
  ])("$name（$at）は $want", ({ at, want }) => {
    expect(dateInJapan(new Date(at))).toBe(want);
  });
});

describe(buildStamp, () => {
  let root: string;

  beforeEach(() => {
    root = mkdtempSync(path.join(tmpdir(), "build-stamp-"));
  });

  afterEach(() => {
    rmSync(root, { recursive: true, force: true });
  });

  // テストを実行する環境の git の設定（署名など）に左右されないようにする
  // oxlint-disable-next-line node/no-process-env -- git を探す PATH だけを引き継ぐ
  const env = () => ({ PATH: process.env.PATH, HOME: root, GIT_CONFIG_NOSYSTEM: "1" });
  const run = (cwd: string, ...args: string[]) =>
    execFileSync("git", args, { cwd, env: env(), encoding: "utf8" });
  const identity = ["-c", "user.name=t", "-c", "user.email=t@example.com"];
  const commit = (cwd: string) => {
    writeFileSync(path.join(cwd, "a.txt"), "a");
    run(cwd, "add", "a.txt");
    run(cwd, ...identity, "commit", "-q", "--allow-empty", "-m", "a");
  };
  const at = new Date("2026-12-27T00:00:00Z");

  it.each([
    { name: "コミットしたまま", change: () => {}, mark: "" },
    {
      name: "HEAD にタグがある",
      change: (dir: string) => run(dir, ...identity, "tag", "-a", "v1.0.0", "-m", "v1.0.0"),
      mark: "",
    },
    {
      name: "追跡していないファイルがある",
      change: (dir: string) => writeFileSync(path.join(dir, "new.txt"), "b"),
      mark: "",
    },
    {
      name: "コミットしていない変更がある",
      change: (dir: string) => writeFileSync(path.join(dir, "a.txt"), "changed"),
      mark: "-dirty",
    },
  ])("$name なら、SHA の後ろに付くのは「$mark」", ({ change, mark }) => {
    run(root, "init", "-q");
    commit(root);
    change(root);
    const sha = run(root, "rev-parse", "HEAD").slice(0, 7);
    expect(buildStamp(gitIn(root, env()), at)).toBe(`2026-12-27（${sha}${mark}）`);
  });

  it("履歴が 1 件だけの clone でも取れる", () => {
    const origin = path.join(root, "origin");
    const shallow = path.join(root, "shallow");
    run(root, "init", "-q", origin);
    commit(origin);
    commit(origin);
    run(root, "clone", "-q", "--depth=1", pathToFileURL(origin).href, shallow);
    expect(run(shallow, "rev-list", "--count", "HEAD").trim()).toBe("1");
    const sha = run(origin, "rev-parse", "HEAD").slice(0, 7);
    expect(buildStamp(gitIn(shallow, env()), at)).toBe(`2026-12-27（${sha}）`);
  });

  it("git から取れなければ、理由を付けて止める", () => {
    expect(() => buildStamp(gitIn(root, env()), at)).toThrow(
      /^画面に出すコミットを git から取れない: .*not a git repository/u,
    );
  });
});
