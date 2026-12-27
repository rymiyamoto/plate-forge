import { readSceneColors } from "../../src/preview/sceneColors";
import type { SceneColors } from "../../src/preview/sceneColors";
import { readRepoFile } from "./repo-root.ts";

// 3D の色は style.css から読むので、本物を当てる。Element Plus の @import は 3D に要らず、happy-dom は読めない
export function applyStyle(scheme: "light" | "dark"): SceneColors {
  document.documentElement.classList.toggle("dark", scheme === "dark");
  // class を変えただけでは、happy-dom は前に計算した値を返すので、style ごと入れ直す
  const style = document.createElement("style");
  style.textContent = readRepoFile("apps/web/src/style.css").replaceAll(/@import[^;]*;/gu, "");
  document.head.replaceChildren(style);
  return readSceneColors();
}
