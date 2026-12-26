import * as THREE from "three";

import type { PlatePart } from "../model/plate";

// packages/core/domain/plate の部品の名前
export const partLabels: Readonly<Record<string, string>> = {
  base: "土台",
  logo: "ロゴ",
  text: "文字",
};

// 頂点は float32 なので、0.01 mm に丸めて 2.5999999 を 2.6 と言う
export function mm(v: number): string {
  return String(Math.round(v * 100) / 100);
}

// 読み上げと e2e で形を確かめられるよう、描いた寸法を言葉にする。古い結果は画面の案内と同じく言い添える
export function plateLabel(parts: PlatePart[], stale: boolean): string {
  if (parts.length === 0) {
    return "プレートのプレビュー（まだ形がありません）";
  }
  const items = parts.map((part) => {
    const size = new THREE.Box3().setFromArray(part.positions).getSize(new THREE.Vector3());
    return `${partLabels[part.name] ?? part.name}・フィラメント ${part.filament}: ${mm(size.x)} × ${mm(size.y)} × ${mm(size.z)} mm`;
  });
  return `プレートのプレビュー（${items.join("、")}）${stale ? "（前の入力の結果）" : ""}`;
}
