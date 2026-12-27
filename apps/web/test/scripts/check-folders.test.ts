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
  for (const f of [
    "src/components/A.vue",
    "src/composables/useA.ts",
    "scripts/run.ts",
    "test/many.test.ts",
    ...files,
  ]) {
    mkdirSync(path.dirname(path.join(root, f)), { recursive: true });
    writeFileSync(path.join(root, f), "");
  }
}

const component = (f: string) => `${f}: src/components に置けるのは画面の部品（.vue）だけ`;
const composable = (f: string) =>
  `${f}: src/composables に置けるのは画面の状態と操作（useCore.ts のような use で始まる名前の .ts）だけ`;
const guide =
  "画面の部品は src/components、use で始まるものは src/composables、文言や表示するものは src/content、入力の扱いは src/input、ファイルの読み書きは src/files、どの層からも使う型と値は src/model に置く";
const orphan = (f: string) => `${f}: 同じ名前の対象が src にも scripts にも無い`;
const testGuide =
  "テストは、対象の src/<フォルダ>/<名前> に合わせて test/<フォルダ>/<名前>.test.ts に置く。scripts のテストと、それだけが使う補助は test/scripts、ほかの補助は test/support、同じ名前の対象が無く、1 つに決まらないものは test の直下に置く";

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
    { name: "対象が src の直下のテスト", files: ["src/App.vue", "test/App.test.ts"] },
    { name: "対象が scripts のテスト", files: ["test/scripts/run.test.ts"] },
    {
      name: "同じ名前の対象が 2 つあるテスト",
      files: ["src/core/run.ts", "test/core/run.test.ts", "test/scripts/run.test.ts"],
    },
    { name: "対象が .ts・.vue でない直下のテスト", files: ["src/style.css", "test/style.test.ts"] },
    {
      name: "同じ名前の対象が無い scripts・support のテスト",
      files: ["test/scripts/entry.test.ts", "test/support/fake.test.ts"],
    },
    {
      name: "scripts・support の補助",
      files: ["test/scripts/run.ts", "test/support/useA.ts"],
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
    { file: "test/A.test.ts", want: "test/components/A.test.ts" },
    { file: "test/scripts/A.test.ts", want: "test/components/A.test.ts" },
    { file: "test/support/useA.test.ts", want: "test/composables/useA.test.ts" },
    { file: "test/core/A.test.ts", want: "test/components/A.test.ts" },
    { file: "test/core/b.test.ts", want: "test/core/deep/b.test.ts" },
    { file: "test/run.test.ts", want: "test/scripts/run.test.ts" },
    { file: "test/support/run.test.ts", want: "test/scripts/run.test.ts" },
    { file: "test/core/run.test.ts", want: "test/scripts/run.test.ts" },
    { file: "test/core/App.test.ts", want: "test/App.test.ts" },
    { file: "test/two.test.ts", want: "test/core/two.test.ts か test/model/two.test.ts" },
  ])("置き間違えた $file は、置く場所を示して止める", ({ file, want }) => {
    arrange(["src/App.vue", "src/core/deep/b.ts", "src/core/two.ts", "src/model/two.ts", file]);
    expect(checkFolders(root)).toStrictEqual([`${file}: 対象に合わせて ${want} に置く`, testGuide]);
  });

  it.each(["test/core/a.test.ts", "test/scripts2/a.test.ts", "test/core/scripts/a.test.ts"])(
    "対象の無い %s は止める",
    (file) => {
      arrange(["src/core/a.css", file]);
      expect(checkFolders(root)).toStrictEqual([orphan(file), testGuide]);
    },
  );

  it.each([
    { file: "test/a.ts", where: "test の直下に" },
    { file: "test/composables/useA.ts", where: "test/composables に" },
    { file: "test/core/support/a.ts", where: "test/core/support に" },
    { file: "test/components/A.spec.ts", where: "test/components に" },
  ])("テストでない $file は止める", ({ file, where }) => {
    arrange([file]);
    expect(checkFolders(root)).toStrictEqual([
      `${file}: ${where}置けるのは .test.ts だけ`,
      testGuide,
    ]);
  });

  it("テストの問題は、src の問題のあとに名前の順で並べる", () => {
    arrange(["src/components/a.ts", "test/core/z.test.ts", "test/core/b/c.test.ts"]);
    expect(checkFolders(root)).toStrictEqual([
      component("src/components/a.ts"),
      guide,
      orphan("test/core/b/c.test.ts"),
      orphan("test/core/z.test.ts"),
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

  it.each(["src/components", "src/composables", "scripts", "test"])(
    "%s が無ければ止める",
    (dir) => {
      arrange([]);
      rmSync(path.join(root, dir), { recursive: true });
      expect(() => checkFolders(root)).toThrow("ENOENT");
    },
  );
});
