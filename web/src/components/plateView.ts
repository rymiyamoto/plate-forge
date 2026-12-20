import * as THREE from "three";

// フィラメントの番号（1 始まり）ごとの表示色
export const filamentColors: Readonly<Record<number, number>> = { 1: 0xf2f2f2, 2: 0x2b6cb0 };
export const unknownFilamentColor = 0x888888;

export function partColor(filament: number): number {
  return filamentColors[filament] ?? unknownFilamentColor;
}

// 斜め上（-Y と +Z のあいだ）から、外接球が縦の画角にちょうど収まる距離で見る
export function framing(
  box: THREE.Box3,
  fovDeg: number,
): { position: THREE.Vector3; target: THREE.Vector3 } | undefined {
  if (box.isEmpty()) {
    return undefined;
  }
  const sphere = box.getBoundingSphere(new THREE.Sphere());
  const dist = sphere.radius / Math.sin(THREE.MathUtils.degToRad(fovDeg / 2));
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
