# コアの構成

`packages/core` は、依存が上から下への一方向になるように層を分ける。逆向きの import と、`cmd/` の外からの `syscall/js` は golangci-lint の depguard（`.golangci.yml`）が落とす。

```
cmd/wasm   JS との入口。変換と生成をつなぐ
  ↓
adapter/   外の形式との変換
  ↓
usecase/   プレートの生成の手順
  ↓
domain/    寸法の決まり、部品、三角形
```

上の層は、すぐ下に限らず下のどの層を使ってもよい。

| 場所 | 役目 |
| --- | --- |
| `domain/params` | 寸法、既定値、範囲の検査と警告 |
| `domain/mesh` | 三角形の組み立て |
| `domain/plate` | フィラメントの番号を付けた部品 |
| `usecase/generate` | 寸法から部品を作る |
| `adapter/paramsjson` | 寸法の JSON の読み取り |
| `adapter/wasmapi` | WASM の入口のうち JS に触れない部分 |
| `cmd/wasm` | `globalThis.plateForge` と Node での確認（smoke.mjs） |

## これから足すもの

- SVG と文字の読み取りは `adapter/svg`・`adapter/font` に置き、どちらも `domain/outline` の輪郭にする。`usecase` は SVG を知らず、入口が変換した輪郭を受け取る
- STL・3MF・色替えの G-code の書き出しは `adapter/stl`・`adapter/threemf`・`adapter/gcode` に置き、`domain/plate` の部品を受け取る
- 共有リンクなどの API は `apps/api` に置き、`domain` と `adapter/paramsjson` で画面と同じ決まりの検査をする
