import * as THREE from "three";

import type { PlatePart } from "../model/plate";
import { mm } from "./plateLabel";
import type { SceneColors } from "./sceneColors";

// 部品の寸法（mm）。プレートの中心が原点
interface PlateExtent {
  halfWidth: number;
  halfHeight: number;
  // 土台の上面の高さ
  top: number;
  // タブも含めた右端。プレートの幅がタブより狭いと、プレートの右端より外になる
  right: number;
}

// タブは -Y にだけ伸びるので、+Y の端から、タブを除いた寸法が分かる
export function plateExtent(parts: PlatePart[]): PlateExtent | undefined {
  const positions = parts.find((p) => p.name === "base")?.positions;
  if (!positions?.length) {
    return undefined;
  }
  const { max } = new THREE.Box3().setFromArray(positions);
  const upper = positions.filter((_, i) => positions[i - (i % 3) + 1] === max.y);
  const { x: halfWidth } = new THREE.Box3().setFromArray(upper).max;
  return { halfWidth, halfHeight: max.y, top: max.z, right: max.x };
}

// 大のプレート（160 mm）での長さ（mm）。これより大きいプレートでは、同じ割合で広げる
const referenceMm = 160;
const lineGap = 8;
const tickHalf = 3;
const textHeight = 16;
const textGap = 3;

export interface Dimensions {
  group: THREE.Group;
  // 数字がどちらを向いても収まる範囲
  box: THREE.Box3;
  dispose: () => void;
}

// プレートの奥に横、右に縦の寸法を出す。手前にはタブが伸びる
export function createDimensions(parts: PlatePart[], colors: SceneColors): Dimensions | undefined {
  const extent = plateExtent(parts);
  if (!extent) {
    return undefined;
  }
  const { halfWidth, halfHeight, top, right } = extent;
  const unit = Math.max(1, (2 * Math.max(halfWidth, halfHeight)) / referenceMm);
  const lineX = right + lineGap * unit;
  const lineY = halfHeight + lineGap * unit;
  const tick = tickHalf * unit;
  // prettier-ignore
  const lines = new Float32Array([
    -halfWidth, lineY, top, halfWidth, lineY, top,
    -halfWidth, lineY - tick, top, -halfWidth, lineY + tick, top,
    halfWidth, lineY - tick, top, halfWidth, lineY + tick, top,
    lineX, -halfHeight, top, lineX, halfHeight, top,
    lineX - tick, -halfHeight, top, lineX + tick, -halfHeight, top,
    lineX - tick, halfHeight, top, lineX + tick, halfHeight, top,
  ]);
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute("position", new THREE.BufferAttribute(lines, 3));
  const material = new THREE.LineBasicMaterial({ color: colors.dimensionLine });
  const group = new THREE.Group();
  group.add(new THREE.LineSegments(geometry, material));
  const box = new THREE.Box3().setFromArray(lines);
  const sprites: THREE.Sprite[] = [];

  // 横から見ても線と重ならないよう、数字の幅の半分だけ線から離す
  function addText(text: string, place: (offset: number) => [x: number, y: number]) {
    const sprite = textSprite(text, textHeight * unit, colors);
    if (!sprite) {
      return;
    }
    const { x: width, y: height } = sprite.scale;
    sprite.position.set(...place(textGap * unit + width / 2), top);
    box.union(
      new THREE.Box3().setFromCenterAndSize(
        sprite.position,
        new THREE.Vector3(width, width, height),
      ),
    );
    group.add(sprite);
    sprites.push(sprite);
  }
  addText(`${mm(2 * halfWidth)} mm`, (offset) => [0, lineY + offset]);
  addText(`${mm(2 * halfHeight)} mm`, (offset) => [lineX + offset, 0]);

  function dispose() {
    geometry.dispose();
    material.dispose();
    for (const { material: textMaterial } of sprites) {
      textMaterial.map?.dispose();
      textMaterial.dispose();
    }
  }

  return { group, box, dispose };
}

// 文字のテクスチャの大きさ（画素）
const canvasHeight = 96;
const fontSize = 72;
const haloWidth = 12;
const font = `600 ${fontSize}px system-ui, sans-serif`;

// いつもこちらを向く文字。2D の描画を使えなければ、数字だけをあきらめる
function textSprite(
  text: string,
  height: number,
  { dimensionInk, dimensionHalo }: SceneColors,
): THREE.Sprite | undefined {
  const canvas = document.createElement("canvas");
  const context = canvas.getContext("2d");
  if (!context) {
    return undefined;
  }
  context.font = font;
  canvas.width = Math.ceil(context.measureText(text).width) + 2 * haloWidth;
  canvas.height = canvasHeight;
  // 大きさを変えると、描画の設定が既定に戻る
  context.font = font;
  context.textAlign = "center";
  context.textBaseline = "middle";
  context.lineJoin = "round";
  context.lineWidth = haloWidth;
  context.strokeStyle = dimensionHalo;
  context.fillStyle = dimensionInk;
  context.strokeText(text, canvas.width / 2, canvas.height / 2);
  context.fillText(text, canvas.width / 2, canvas.height / 2);
  const map = new THREE.CanvasTexture(canvas);
  map.colorSpace = THREE.SRGBColorSpace;
  // 視点によってプレートの陰に入っても読めるよう、奥行きを見ずに最後に描く
  const sprite = new THREE.Sprite(new THREE.SpriteMaterial({ map, depthTest: false }));
  sprite.renderOrder = 1;
  sprite.scale.set((height * canvas.width) / canvas.height, height, 1);
  return sprite;
}
