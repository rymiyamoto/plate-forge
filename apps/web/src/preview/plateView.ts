import * as THREE from "three";

import type { PlateColors } from "../model/plateColor";

export const unknownFilamentColor = "#888888";

// フィラメントの番号（1 始まり）ごとの表示色。1 が土台、2 が盛り上げ
export function partColor(filament: number, { base, raised }: PlateColors): string {
  return { 1: base, 2: raised }[filament] ?? unknownFilamentColor;
}

// 斜め上（-Y と +Z のあいだ）から、外接球が縦と横の狭いほうの画角にちょうど収まる距離で見る
export function framing(
  box: THREE.Box3,
  fovDeg: number,
  // 幅 / 高さ。大きさがまだ決まらないあいだは 0
  aspectRatio: number,
): { position: THREE.Vector3; target: THREE.Vector3 } | undefined {
  if (box.isEmpty()) {
    return undefined;
  }
  const sphere = box.getBoundingSphere(new THREE.Sphere());
  const vertical = THREE.MathUtils.degToRad(fovDeg / 2);
  const half =
    aspectRatio > 0 ? Math.atan(Math.tan(vertical) * Math.min(aspectRatio, 1)) : vertical;
  const dist = sphere.radius / Math.sin(half);
  const dir = new THREE.Vector3(0, -1, 1).normalize();
  return {
    position: sphere.center.clone().addScaledVector(dir, dist),
    target: sphere.center.clone(),
  };
}

// 隠れていて高さが 0 の要素でも割らない
export function aspect(width: number, height: number): number {
  return width / Math.max(height, 1);
}
