import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { checkFolders } from "../../scripts/check-folders.ts";

let root: string;

beforeEach(() => {
  root = mkdtempSync(path.join(tmpdir(), "check-folders-"));
});

afterEach(() => {
  rmSync(root, { recursive: true, force: true });
});

function arrange(files: string[]) {
  for (const f of ["src/components/A.vue", "src/composables/useA.ts", "test/a.test.ts", ...files]) {
    mkdirSync(path.dirname(path.join(root, f)), { recursive: true });
    writeFileSync(path.join(root, f), "");
  }
}

const component = (f: string) => `${f}: src/components に置けるのは画面の部品（.vue）だけ`;
const composable = (f: string) =>
  `${f}: src/composables に置けるのは画面の状態と操作（useCore.ts のような use で始まる名前の .ts）だけ`;
const guide =
  "画面の部品は src/components、use で始まるものは src/composables、文言や表示するものは src/content、入力の扱いは src/input、ファイルの読み書きは src/files、どの層からも使う型と値は src/model に置く";
const orphan = (file: string, target: string) =>
  `${file}: 対象の ${target}.ts か ${target}.vue が無い`;
const testGuide =
  "テストは、対象の src/<フォルダ>/<名前> に合わせて test/<フォルダ>/<名前>.test.ts に置く。scripts のテストは test/scripts、テストの補助は test/support、対象が 1 つに決まらないものは test の直下に置く";

describe(checkFolders, () => {
  it.each([
    { name: "決まりどおり", files: [] },
    { name: "入れ子のフォルダの .vue", files: ["src/components/form/B.vue"] },
    { name: "入れ子のフォルダの use*.ts", files: ["src/composables/core/useB2.ts"] },
    { name: "名前が .ts で終わるフォルダ", files: ["src/components/x.ts/B.vue"] },
    { name: "ほかのフォルダは見ない", files: ["src/content/a.ts", "src/a.css"] },
    {
      name: "Finder が作るファイル",
      files: ["src/components/.DS_Store", "src/composables/core/.DS_Store", "test/core/.DS_Store"],
    },
    { name: "対象が .vue のテスト", files: ["test/components/A.test.ts"] },
    { name: "対象が .ts のテスト", files: ["test/composables/useA.test.ts"] },
    {
      name: "入れ子のフォルダのテスト",
      files: ["src/core/deep/a.worker.ts", "test/core/deep/a.worker.test.ts"],
    },
    {
      name: "対象と比べないフォルダ",
      files: ["test/scripts/a.test.ts", "test/scripts/a.ts", "test/support/a.ts"],
    },
  ])("$name なら通す", ({ files }) => {
    arrange(files);
    expect(checkFolders(root)).toStrictEqual([]);
  });

  it.each([
    "src/components/a.ts",
    "src/components/useA.ts",
    "src/components/form/a.ts",
    "src/components/a.css",
    "src/components/a.vue.ts",
    "src/components/avue",
    "src/components/.a.ts",
  ])("%s は止める", (file) => {
    arrange([file]);
    expect(checkFolders(root)).toStrictEqual([component(file), guide]);
  });

  it.each([
    "src/composables/a.ts",
    "src/composables/core/a.ts",
    "src/composables/B.vue",
    "src/composables/use.ts",
    "src/composables/user.ts",
    "src/composables/reuseA.ts",
    "src/composables/useA.css",
    "src/composables/useA.tsx",
    "src/composables/useA.test.ts",
    "src/composables/useAxts",
  ])("%s は止める（composables）", (file) => {
    arrange([file]);
    expect(checkFolders(root)).toStrictEqual([composable(file), guide]);
  });

  it.each([
    { name: "対象が無い", file: "test/core/a.test.ts", target: "src/core/a" },
    { name: "対象が別のフォルダにある", file: "test/core/A.test.ts", target: "src/core/A" },
    { name: "対象のフォルダより浅い", file: "test/core/b.test.ts", target: "src/core/b" },
    { name: "テストでない", file: "test/composables/useA.ts", target: "src/composables/useA.ts" },
    {
      name: "名前が scripts で始まる別のフォルダ",
      file: "test/scripts2/a.test.ts",
      target: "src/scripts2/a",
    },
    { name: "入れ子の support", file: "test/core/support/a.ts", target: "src/core/support/a.ts" },
  ])("テストの置き場所が合わなければ止める（$name）", ({ file, target }) => {
    arrange(["src/core/deep/b.ts", "src/core/a.css", file]);
    expect(checkFolders(root)).toStrictEqual([orphan(file, target), testGuide]);
  });

  it("テストの問題は、src の問題のあとに名前の順で並べる", () => {
    arrange(["src/components/a.ts", "test/core/z.test.ts", "test/core/b/c.test.ts"]);
    expect(checkFolders(root)).toStrictEqual([
      component("src/components/a.ts"),
      guide,
      orphan("test/core/b/c.test.ts", "src/core/b/c"),
      orphan("test/core/z.test.ts", "src/core/z"),
      testGuide,
    ]);
  });

  it("すべての問題を名前の順に並べ、案内は最後に 1 回だけ出す", () => {
    arrange([
      "src/components/z.ts",
      "src/components/b/c.ts",
      "src/components/a.ts",
      "src/composables/a.ts",
    ]);
    expect(checkFolders(root)).toStrictEqual([
      component("src/components/a.ts"),
      component("src/components/b/c.ts"),
      component("src/components/z.ts"),
      composable("src/composables/a.ts"),
      guide,
    ]);
  });

  it.each(["src/components", "src/composables", "test"])("%s が無ければ止める", (dir) => {
    arrange([]);
    rmSync(path.join(root, dir), { recursive: true });
    expect(() => checkFolders(root)).toThrow("ENOENT");
  });
});
