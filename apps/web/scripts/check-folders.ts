// oxlint の組み込みの規則は、ファイルの置き場所を案内つきで止められず、.ts・.vue 以外も見ないので、ここで確かめる
import { readdirSync, realpathSync } from "node:fs";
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
  "テストは、対象の src/<フォルダ>/<名前> に合わせて test/<フォルダ>/<名前>.test.ts に置く。scripts のテストと、それだけが使う補助は test/scripts、" +
  "ほかの補助は test/support、同じ名前の対象が無く、1 つに決まらないものは test の直下に置く";

// 補助と、入口をまとめて見るものなど、同じ名前の対象が無いテストを置ける場所
const free = /^test\/(?:scripts|support)\//u;

function filesIn(root: string, dir: string): string[] {
  const files = readdirSync(path.join(root, dir), { recursive: true, withFileTypes: true })
    .filter((e) => !e.isDirectory() && e.name !== ignored)
    .map((e) => path.relative(root, path.join(e.parentPath, e.name)));
  files.sort();
  return files;
}

function checkTests(root: string): string[] {
  // 対象ごとの、テストを置く場所
  const homes = [...filesIn(root, "src"), ...filesIn(root, "scripts")]
    .filter((f) => /\.(?:ts|vue)$/u.test(f))
    .map((f) => `test/${f.replace(/^src\//u, "").replace(/\.\w+$/u, "")}.test.ts`);
  const errors = filesIn(root, "test").flatMap((f) => {
    const dir = path.dirname(f);
    const top = dir === "test";
    if (!f.endsWith(".test.ts")) {
      const where = top ? "test の直下に" : `${dir} に`;
      return free.test(f) ? [] : [`${f}: ${where}置けるのは .test.ts だけ`];
    }
    if (homes.includes(f)) {
      return [];
    }
    const right = homes.filter((h) => path.basename(h) === path.basename(f));
    if (right.length > 0) {
      return [`${f}: 対象に合わせて ${right.join(" か ")} に置く`];
    }
    return top || free.test(f) ? [] : [`${f}: 同じ名前の対象が src にも scripts にも無い`];
  });
  return errors.length > 0 ? [...errors, testGuide] : [];
}

// 問題をすべて返す。空なら通す
export function checkFolders(root: string): string[] {
  const errors = folders.flatMap(({ dir, only, fits }) => {
    const misplaced = filesIn(root, dir).filter((f) => !fits.test(path.basename(f)));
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
