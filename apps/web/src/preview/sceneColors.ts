// 3D に使う色。CSS の色の書き方のまま持つ
export interface SceneColors {
  background: string;
  bedAxis: string;
  bedGrid: string;
  dimensionLine: string;
  dimensionInk: string;
  dimensionHalo: string;
}

// 色を style.css の 1 か所に置くため、解決済みの変数を読む
export function readSceneColors(): SceneColors {
  const style = getComputedStyle(document.documentElement);
  const read = (name: string) => style.getPropertyValue(name).trim();
  return {
    background: read("--view"),
    bedAxis: read("--bed-axis"),
    bedGrid: read("--bed-grid"),
    dimensionLine: read("--dimension-line"),
    dimensionInk: read("--dimension-ink"),
    dimensionHalo: read("--dimension-halo"),
  };
}
