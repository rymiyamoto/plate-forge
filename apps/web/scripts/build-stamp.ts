// ヘルプの一番下に出す、ビルドした日とコミット。vite.config.ts が画面に埋め込む
import type { Git } from "./sys.ts";

const jstOffsetMs = 9 * 60 * 60 * 1000;

// 実行する環境の TZ によらず、日本時間の日付（YYYY-MM-DD）にする
export function dateInJapan(at: Date): string {
  return new Date(at.getTime() + jstOffsetMs).toISOString().slice(0, 10);
}

export function buildStamp(git: Git, at: Date): string {
  // タグの名前が出ないよう、すべてのタグを外して SHA だけにする
  const r = git(["describe", "--always", "--dirty", "--abbrev=7", "--exclude=*"]);
  if (!r.ok) {
    throw new Error(`画面に出すコミットを git から取れない: ${r.why}`);
  }
  return `${dateInJapan(at)}（${r.out.trim()}）`;
}
