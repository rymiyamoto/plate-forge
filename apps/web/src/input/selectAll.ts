// 押したらすぐ打ち替えられるよう、いまの数字を選んだ状態にする。
// 欄の余白を押すと、ElInput は input でなく外側の枠を渡してくる
export function selectAll(event: FocusEvent): void {
  const input = (event.target as Element).closest(".el-input")?.querySelector("input");
  input?.select();
  // 離したときにカーソルが移って選択が外れるので、選び直す
  input?.addEventListener("click", () => input.select(), { once: true });
}
