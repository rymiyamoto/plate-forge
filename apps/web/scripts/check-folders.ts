// oxlint の組み込みの規則は、ファイルの置き場所を案内つきで止められず、.ts・.vue 以外も見ないので、ここで確かめる
import { existsSync, readdirSync, realpathSync } from "node:fs";
import path from "node:path";

const folders = [
  { dir: "src/components", only: "画面の部品（.vue）", fits: /\.vue$/u },
  {
    dir: "src/composables",
    only: "画面の状態と操作（useCore.ts のような use で始まる名前の .ts）",
    fits: /^use[A-Z][A-Za-z0-9]*\.ts$/u,
  },
];

// macOS の Finder が勝手に作り、git は無視する
const ignored = ".DS_Store";

const guide =
  "画面の部品は src/components、use で始まるものは src/composables、文言や表示するものは src/content、" +
  "入力の扱いは src/input、ファイルの読み書きは src/files、どの層からも使う型と値は src/model に置く";

const testGuide =
  "テストは、対象の src/<フォルダ>/<名前> に合わせて test/<フォルダ>/<名前>.test.ts に置く。scripts のテストは test/scripts、" +
  "テストの補助は test/support、対象が 1 つに決まらないものは test の直下に置く";

// scripts のテストには、入口をまとめて見るものなど、対象が 1 つでないものがある
const unmatchedTests = /^(?:scripts|support)\//u;

function checkTests(root: string): string[] {
  const dir = path.join(root, "test");
  const orphans = readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((e) => !e.isDirectory() && e.name !== ignored && e.parentPath !== dir)
    .map((e) => path.relative(dir, path.join(e.parentPath, e.name)))
    .filter((f) => !unmatchedTests.test(f))
    .map((f) => ({ file: `test/${f}`, target: `src/${f.replace(/\.test\.ts$/u, "")}` }))
    .filter(({ target }) => ![".ts", ".vue"].some((x) => existsSync(path.join(root, target + x))))
    .map(({ file, target }) => `${file}: 対象の ${target}.ts か ${target}.vue が無い`);
  orphans.sort();
  return orphans.length > 0 ? [...orphans, testGuide] : [];
}

// 問題をすべて返す。空なら通す
export function checkFolders(root: string): string[] {
  const errors = folders.flatMap(({ dir, only, fits }) => {
    const misplaced = readdirSync(path.join(root, dir), { recursive: true, withFileTypes: true })
      .filter((e) => !e.isDirectory() && e.name !== ignored && !fits.test(e.name))
      .map((e) => path.relative(root, path.join(e.parentPath, e.name)));
    misplaced.sort();
    return misplaced.map((f) => `${f}: ${dir} に置けるのは${only}だけ`);
  });
  return [...(errors.length > 0 ? [...errors, guide] : []), ...checkTests(root)];
}

// シンボリックリンク越しに呼ばれても入口と分かるよう、実体のパスで比べる
const [, entry, root = "."] = process.argv;
if (entry && realpathSync(entry) === realpathSync(import.meta.filename)) {
  const errors = checkFolders(root);
  for (const e of errors) {
    console.error(e);
  }
  process.exitCode = errors.length > 0 ? 1 : 0;
}
