// 画面が描かれる前に、最初の明暗を決める。CSP がインラインの script を止めるので、ファイルに分けて head で読む。
// 判断は src/composables/useColorScheme.ts とそろえる（test/composables/useColorScheme.test.ts）
{
  let saved;
  try {
    saved = localStorage.getItem("color-scheme");
  } catch {
    // ブラウザの設定で読めなければ、端末の設定に従う
  }
  const dark =
    saved === "dark" || (saved !== "light" && matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.classList.toggle("dark", dark);
  document.querySelector('meta[name="color-scheme"]').content = dark ? "dark" : "light";
}
