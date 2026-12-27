// 画面には直し方だけを出すので、原因調べに要る中身はコンソールに残す。
// ログは不具合の報告に貼られうるので、ロゴや文字の中身とファイル名は渡さない
export function logFailure(what: string, cause: unknown): void {
  // oxlint-disable-next-line eslint/no-console -- 上のとおり、コンソールに残すのが役目
  console.error(`${what}:`, cause);
}
