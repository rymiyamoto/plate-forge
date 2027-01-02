// npm ci は、ロックに余分な依存があっても、欄やバージョンの書き方が package.json と違っても、入るものが足りていれば通る。
// npm にロックを作り直させ、1 行でも変われば食い違いとして止める
import { spawnSync } from "node:child_process";
import { copyFileSync, mkdtempSync, realpathSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

const lock = "package-lock.json";

const guide =
  "package-lock.json が package.json と合わない。npm install --package-lock-only --prefix ./apps/web で作り直す";

// 問題をすべて返す。空なら通す。npm は先頭がコマンド
export function checkLockfile(root: string, npm: string[]): string[] {
  // macOS の一時ディレクトリはシンボリックリンク越しで、そのまま渡すと npm がリンクされたパッケージとしてロックを書き換える
  const dir = realpathSync(mkdtempSync(path.join(tmpdir(), "check-lockfile-")));
  try {
    for (const f of ["package.json", lock, ".npmrc"]) {
      copyFileSync(path.join(root, f), path.join(dir, f));
    }
    // 合っているロックなら取りに行くものは無い。--offline で、公開されたバージョンや待ち期間に結果が左右されないようにする。
    // install スクリプトの承認は npm ci が見るので、ここでは --ignore-scripts で外す。
    // 手元の save=false や dry-run=true が効くと、ロックを書かずに 0 で終わるので、引数で打ち消す。
    // mise の shim は今いる場所でバージョンを選ぶので、cwd は移さずに --prefix で渡す
    const flags = [
      "--prefix",
      dir,
      "--package-lock-only",
      "--offline",
      "--ignore-scripts",
      "--save",
      "--no-dry-run",
    ];
    const [cmd = "", ...args] = [...npm, "install", ...flags];
    const made = spawnSync(cmd, args, { encoding: "utf8" });
    if (made.error) {
      return [made.error.message];
    }
    if (made.status !== 0) {
      return [made.stderr.trimEnd(), guide];
    }
    const diff = spawnSync("diff", ["-u", path.join(root, lock), path.join(dir, lock)], {
      encoding: "utf8",
    });
    if (diff.error) {
      return [diff.error.message];
    }
    if (diff.status !== 0) {
      return [(diff.stdout + diff.stderr).trimEnd(), guide];
    }
    return [];
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

// シンボリックリンク越しに呼ばれても入口と分かるよう、実体のパスで比べる
const [, entry, root = ".", ...npm] = process.argv;
if (entry && realpathSync(entry) === realpathSync(import.meta.filename)) {
  const errors = checkLockfile(root, npm);
  for (const e of errors) {
    console.error(e);
  }
  process.exitCode = errors.length > 0 ? 1 : 0;
}
