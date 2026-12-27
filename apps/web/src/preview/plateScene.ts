import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";

import type { PlatePart } from "../model/plate";
import type { PlateColors } from "../model/plateColor";
import { bedMm } from "../model/plateRange";
import { createDimensions } from "./dimensions";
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
  resize: (width: number, height: number) => void;
  render: () => void;
  dispose: () => void;
}

// 輪郭線を引く、面と面の角度の下限（度）
const edgeAngle = 30;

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
      m.geometry.dispose();
      (m.material as THREE.Material).dispose();
    }
    meshes.clear();
    undecorate();
  }

  function undecorate() {
    if (dimensions) {
      scene.remove(dimensions.group);
      dimensions.dispose();
      dimensions = undefined;
    }
    if (edges) {
      scene.remove(edges);
      edges.geometry.dispose();
      (edges.material as THREE.Material).dispose();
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

  function recolor(next: SceneColors) {
    sceneColors = next;
    scene.background = new THREE.Color(sceneColors.background);
    scene.remove(bed);
    bed.dispose();
    bed = createBed(sceneColors);
    scene.add(bed);
    undecorate();
    decorate();
    render();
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
    shown = parts;
    decorate();
    if (!framed) {
      frame();
    }
    paint(colors);
  }

  function resize(width: number, height: number) {
    renderer.setSize(width, height);
    camera.aspect = aspect(width, height);
    camera.updateProjectionMatrix();
    render();
  }

  function dispose() {
    controls.dispose();
    clear();
    bed.dispose();
    renderer.dispose();
  }

  return { canvas: renderer.domElement, show, paint, recolor, resize, render, dispose };
}

function createBed({ bedAxis, bedGrid }: SceneColors): THREE.GridHelper {
  const bed = new THREE.GridHelper(bedMm, bedMm / 10, bedAxis, bedGrid);
  // XZ 平面に敷かれるので、Z が上のコアに合わせて回す
  bed.rotation.x = Math.PI / 2;
  return bed;
}
