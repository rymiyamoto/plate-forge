import { mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { checkLockfile } from "../../scripts/check-lockfile.ts";

// npm を起動するので、既定の 5 秒では混んだ CI で足りないことがある。単位はミリ秒
const timeout = 30_000;

let root: string;
let tmp: string;

beforeEach(() => {
  root = mkdtempSync(path.join(tmpdir(), "lockfile-root-"));
  tmp = mkdtempSync(path.join(tmpdir(), "lockfile-tmp-"));
  vi.stubEnv("TMPDIR", tmp);
  // 手元のキャッシュにあるバージョンで解決されないよう、空の場所にする
  vi.stubEnv("npm_config_cache", path.join(root, "cache"));
});

afterEach(() => {
  vi.unstubAllEnvs();
  rmSync(root, { recursive: true, force: true });
  rmSync(tmp, { recursive: true, force: true });
});

const manifest = {
  name: "x",
  dependencies: { a: "1.0.0", b: "1.0.0" },
  devDependencies: { c: "1.0.0" },
};

const installed = (name: string, more = {}) => ({
  version: "1.0.0",
  resolved: `https://registry.npmjs.org/${name}/-/${name}-1.0.0.tgz`,
  integrity: "sha512-AAAA",
  ...more,
});

const lockOf = (top: object, a = {}) =>
  `${JSON.stringify(
    {
      name: "x",
      lockfileVersion: 3,
      requires: true,
      packages: {
        "": top,
        "node_modules/a": installed("a", a),
        "node_modules/b": installed("b"),
        "node_modules/c": installed("c", { dev: true }),
      },
    },
    null,
    2,
  )}\n`;

function arrange(lock: string, pkg: object = manifest, npmrc = "") {
  writeFileSync(path.join(root, "package.json"), JSON.stringify(pkg));
  writeFileSync(path.join(root, "package-lock.json"), lock);
  writeFileSync(path.join(root, ".npmrc"), `strict-allow-scripts=true\n${npmrc}`);
}

const { name, dependencies, devDependencies } = manifest;
const extra = lockOf({ ...manifest, dependencies: { ...dependencies, c: "1.0.0" } });
const guide = expect.stringContaining("npm install --package-lock-only") as string;
const says = (s: string) => [expect.stringContaining(s) as string, guide];
const extraFound = says('-        "c": "1.0.0"');

describe(checkLockfile, () => {
  it.each<{
    name: string;
    lock: string;
    pkg?: object;
    npmrc?: string;
    env?: Record<string, string>;
    want: string[];
  }>([
    { name: "同じなら通す", lock: lockOf(manifest), want: [] },
    {
      name: "承認していない install スクリプトがあっても、同じなら通す",
      lock: lockOf(manifest, { hasInstallScript: true }),
      want: [],
    },
    {
      name: "ロックに余分な依存",
      lock: extra,
      want: extraFound,
    },
    {
      name: "ロックに依存が足りない",
      lock: lockOf({ ...manifest, dependencies: { a: "1.0.0" } }),
      want: says('+        "b": "1.0.0"'),
    },
    {
      name: "ロックのバージョンの書き方が違う",
      lock: lockOf({ ...manifest, dependencies: { a: "1.0.0", b: "^1.0.0" } }),
      want: says('-        "b": "^1.0.0"'),
    },
    {
      name: "ロックで別の欄にある",
      lock: lockOf({
        name,
        dependencies: { a: "1.0.0" },
        devDependencies: { b: "1.0.0", ...devDependencies },
      }),
      want: says('+        "b": "1.0.0"'),
    },
    {
      name: "ロックに欄が無い",
      lock: lockOf({ name, dependencies }),
      want: says('+      "devDependencies": {'),
    },
    {
      name: "package.json に欄が無い",
      lock: lockOf(manifest),
      pkg: { name, dependencies },
      want: says('-      "devDependencies": {'),
    },
    {
      name: "package.json で上げたバージョンがロックに入っていない",
      lock: lockOf(manifest),
      pkg: { ...manifest, dependencies: { a: "1.0.0", b: "2.0.0" } },
      want: says("ENOTCACHED"),
    },
    { name: "ロックが壊れている", lock: "{", want: says("ENOTCACHED") },
    { name: "ロックが空", lock: "", want: says("ENOTCACHED") },
    {
      name: ".npmrc の save=false（npm がロックを書かずに 0 で終わる）でも、余分な依存を見つける",
      lock: extra,
      npmrc: "save=false\n",
      want: extraFound,
    },
    {
      name: ".npmrc の dry-run=true（npm がロックを書かずに 0 で終わる）でも、余分な依存を見つける",
      lock: extra,
      npmrc: "dry-run=true\n",
      want: extraFound,
    },
    {
      name: "環境変数の save=false（npm がロックを書かずに 0 で終わる）でも、余分な依存を見つける",
      lock: extra,
      env: { npm_config_save: "false" },
      want: extraFound,
    },
    {
      name: "環境変数の dry-run=true（npm がロックを書かずに 0 で終わる）でも、余分な依存を見つける",
      lock: extra,
      env: { npm_config_dry_run: "true" },
      want: extraFound,
    },
  ])(
    "$name",
    ({ lock, pkg, npmrc, env = {}, want }) => {
      arrange(lock, pkg, npmrc);
      for (const [key, value] of Object.entries(env)) {
        vi.stubEnv(key, value);
      }
      expect(checkLockfile(root, ["npm"])).toStrictEqual(want);
      expect(readFileSync(path.join(root, "package-lock.json"), "utf8")).toBe(lock);
      // npm と Node も一時ディレクトリにキャッシュを残すことがある
      expect(readdirSync(tmp).filter((f) => f.startsWith("check-lockfile-"))).toStrictEqual([]);
    },
    timeout,
  );

  it.each([
    { name: "npm が無い", npm: ["/no/such/npm"], want: "spawnSync /no/such/npm ENOENT" },
    { name: "diff が無い", npm: ["/bin/sh", "-c", ":"], want: "spawnSync diff ENOENT" },
  ])("$name なら通さない", ({ npm, want }) => {
    arrange(lockOf(manifest));
    vi.stubEnv("PATH", "/no/such");
    expect(checkLockfile(root, npm)).toStrictEqual([want]);
  });
});
