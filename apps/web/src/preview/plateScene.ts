import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";

import type { PlatePart } from "../model/plate";
import type { PlateColors } from "../model/plateColor";
import { bedMm } from "../model/plateRange";
import { reducedMotion } from "../model/reducedMotion";
import { createDimensions, plateExtent } from "./dimensions";
import type { Dimensions } from "./dimensions";
import { aspect, framing, partColor } from "./plateView";
import type { SceneColors } from "./sceneColors";

export interface PlateScene {
  canvas: HTMLCanvasElement;
  show: (parts: PlatePart[], colors: PlateColors) => void;
  // 形と視点は変えずに、色だけを塗り直す
  paint: (colors: PlateColors) => void;
  // 形と視点は変えずに、背景・方眼・寸法・輪郭線の色を替える
  recolor: (sceneColors: SceneColors) => void;
  // いまの部品と画面の縦横比に合わせた、最初の向きと距離に戻す
  resetView: () => void;
  resize: (width: number, height: number) => void;
  render: () => void;
  dispose: () => void;
}

// 輪郭線を引く、面と面の角度の下限（度）
const edgeAngle = 30;
// プレートの大きさを変えるときの動きの長さ
const growMs = 250;

// WebGL を使えなければ投げる
export function createPlateScene(pixelRatio: number, initialColors: SceneColors): PlateScene {
  let sceneColors = initialColors;
  const renderer = new THREE.WebGLRenderer({ antialias: true });
  renderer.setPixelRatio(pixelRatio);

  const scene = new THREE.Scene();
  scene.background = new THREE.Color(sceneColors.background);
  // コアは Z が上。y と z を入れ替えると鏡映になるので、座標は変えずカメラの上を Z にする
  const camera = new THREE.PerspectiveCamera(40, 1, 1, 5000);
  camera.up.set(0, 0, 1);
  // 部品が届くまでの視点と光の向きは見た目の調整で、値を固定するテストは仕様を表さない
  // Stryker disable next-line UnaryOperator,CallExpression
  camera.position.set(0, -220, 200);
  scene.add(new THREE.HemisphereLight(0xffffff, 0x8899aa, 2));
  const sun = new THREE.DirectionalLight(0xffffff, 1.5);
  // Stryker disable next-line UnaryOperator,CallExpression
  sun.position.set(100, -150, 300);
  scene.add(sun);
  let bed = createBed(sceneColors);
  scene.add(bed);
  const meshes = new THREE.Group();
  scene.add(meshes);
  let growing: number | undefined;
  let shown: PlatePart[] = [];
  let dimensions: Dimensions | undefined;
  let edges: THREE.LineSegments | undefined;

  const controls = new OrbitControls(camera, renderer.domElement);
  controls.addEventListener("change", render);
  // パラメータを変えるたびに視点を戻さない
  let framed = false;

  function render() {
    renderer.render(scene, camera);
  }

  // 先に捨てると、three.js が同じシェーダーを作り直し、そのたびに画面が止まる。次の部品を描いてから捨てる
  let retired: { dispose: () => void }[] = [];
  function discard() {
    for (const item of retired) {
      item.dispose();
    }
    retired = [];
  }

  function frame() {
    const box = new THREE.Box3().setFromObject(meshes);
    if (dimensions) {
      box.union(dimensions.box);
    }
    const view = framing(box, camera.fov, camera.aspect);
    if (!view) {
      return;
    }
    camera.position.copy(view.position);
    controls.target.copy(view.target);
    controls.update();
    framed = true;
  }

  function clear() {
    for (const m of meshes.children as THREE.Mesh[]) {
      retired.push(m.geometry, m.material as THREE.Material);
    }
    meshes.clear();
    undecorate();
  }

  function undecorate() {
    if (dimensions) {
      scene.remove(dimensions.group);
      retired.push(dimensions);
      dimensions = undefined;
    }
    if (edges) {
      scene.remove(edges);
      retired.push(edges.geometry, edges.material as THREE.Material);
      edges = undefined;
    }
  }

  // 部品と視点の計算に混ざらないよう、部品のグループの外に足す
  function decorate() {
    dimensions = createDimensions(shown, sceneColors);
    if (dimensions) {
      scene.add(dimensions.group);
    }
    const base = (meshes.children as THREE.Mesh[]).find((m) => m.name === "base");
    if (base && sceneColors.baseEdge) {
      edges = new THREE.LineSegments(
        new THREE.EdgesGeometry(base.geometry, edgeAngle),
        new THREE.LineBasicMaterial({ color: sceneColors.baseEdge }),
      );
      scene.add(edges);
    }
  }

  // 部品に合わせて、寸法と輪郭線も同じ割合で伸び縮みさせる
  function stretch(x: number, y: number) {
    for (const object of [meshes, dimensions?.group, edges]) {
      object?.scale.set(x, y, 1);
    }
  }

  // 前の大きさから次の大きさへ、なめらかに変える
  function grow(before: PlatePart[], after: PlatePart[]) {
    const from = plateExtent(before);
    const to = plateExtent(after);
    if (growing !== undefined) {
      cancelAnimationFrame(growing);
      growing = undefined;
    }
    // 伸び縮みの途中なら、いま見えている大きさから続ける
    const x = from && to ? (from.halfWidth * meshes.scale.x) / to.halfWidth : 1;
    const y = from && to ? (from.halfHeight * meshes.scale.y) / to.halfHeight : 1;
    if ((x === 1 && y === 1) || reducedMotion()) {
      stretch(1, 1);
      return;
    }
    stretch(x, y);
    let start: number | undefined;
    const step = (now: number) => {
      start ??= now;
      const progress = Math.min((now - start) / growMs, 1);
      const left = (1 - progress) ** 3;
      stretch(1 + (x - 1) * left, 1 + (y - 1) * left);
      growing = progress < 1 ? requestAnimationFrame(step) : undefined;
      render();
    };
    growing = requestAnimationFrame(step);
  }

  function resetView() {
    // 伸び縮みの途中でも、終わったときの大きさに合わせる
    const { x, y } = meshes.scale;
    stretch(1, 1);
    frame();
    stretch(x, y);
    render();
  }

  function recolor(next: SceneColors) {
    sceneColors = next;
    scene.background = new THREE.Color(sceneColors.background);
    scene.remove(bed);
    retired.push(bed);
    bed = createBed(sceneColors);
    scene.add(bed);
    undecorate();
    decorate();
    // 伸び縮みの途中で作り直しても、部品とずれないようにする
    stretch(meshes.scale.x, meshes.scale.y);
    render();
    discard();
  }

  function paint(colors: PlateColors) {
    for (const m of meshes.children as THREE.Mesh[]) {
      const { filament } = m.userData as { filament: number };
      (m.material as THREE.MeshStandardMaterial).color.set(partColor(filament, colors));
    }
    render();
  }

  function show(parts: PlatePart[], colors: PlateColors) {
    clear();
    for (const part of parts) {
      const geometry = new THREE.BufferGeometry();
      geometry.setAttribute("position", new THREE.BufferAttribute(part.positions, 3));
      geometry.computeVertexNormals();
      const mesh = new THREE.Mesh(geometry, new THREE.MeshStandardMaterial({ roughness: 0.7 }));
      mesh.name = part.name;
      mesh.userData = { filament: part.filament };
      meshes.add(mesh);
    }
    const before = shown;
    shown = parts;
    decorate();
    grow(before, parts);
    if (!framed) {
      frame();
    }
    paint(colors);
    discard();
  }

  function resize(width: number, height: number) {
    renderer.setSize(width, height);
    camera.aspect = aspect(width, height);
    camera.updateProjectionMatrix();
    render();
  }

  function dispose() {
    if (growing !== undefined) {
      cancelAnimationFrame(growing);
    }
    controls.dispose();
    clear();
    discard();
    bed.dispose();
    renderer.dispose();
  }

  return { canvas: renderer.domElement, show, paint, recolor, resetView, resize, render, dispose };
}

function createBed({ bedAxis, bedGrid }: SceneColors): THREE.GridHelper {
  const bed = new THREE.GridHelper(bedMm, bedMm / 10, bedAxis, bedGrid);
  // XZ 平面に敷かれるので、Z が上のコアに合わせて回す
  bed.rotation.x = Math.PI / 2;
  return bed;
}
