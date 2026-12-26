import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";

import type { PlatePart } from "../model/plate";
import { createDimensions } from "./dimensions";
import type { Dimensions } from "./dimensions";
import { aspect, framing, partColor } from "./plateView";

// A1 mini（mm）
const bedMm = 180;

export interface PlateScene {
  canvas: HTMLCanvasElement;
  show: (parts: PlatePart[]) => void;
  resize: (width: number, height: number) => void;
  render: () => void;
  dispose: () => void;
}

// WebGL を使えなければ投げる
export function createPlateScene(pixelRatio: number): PlateScene {
  const renderer = new THREE.WebGLRenderer({ antialias: true });
  renderer.setPixelRatio(pixelRatio);

  const scene = new THREE.Scene();
  scene.background = new THREE.Color(0xe9edf2);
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
  // XZ 平面に敷かれるので、Z が上のコアに合わせて回す
  const bed = new THREE.GridHelper(bedMm, bedMm / 10, 0x8c959f, 0xc8d1da);
  bed.rotation.x = Math.PI / 2;
  scene.add(bed);
  const meshes = new THREE.Group();
  scene.add(meshes);
  let dimensions: Dimensions | undefined;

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
    if (dimensions) {
      scene.remove(dimensions.group);
      dimensions.dispose();
      dimensions = undefined;
    }
  }

  function show(parts: PlatePart[]) {
    clear();
    for (const part of parts) {
      const geometry = new THREE.BufferGeometry();
      geometry.setAttribute("position", new THREE.BufferAttribute(part.positions, 3));
      geometry.computeVertexNormals();
      const material = new THREE.MeshStandardMaterial({
        color: partColor(part.filament),
        roughness: 0.7,
      });
      const mesh = new THREE.Mesh(geometry, material);
      mesh.name = part.name;
      meshes.add(mesh);
    }
    dimensions = createDimensions(parts);
    if (dimensions) {
      scene.add(dimensions.group);
    }
    if (!framed) {
      frame();
    }
    render();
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

  return { canvas: renderer.domElement, show, resize, render, dispose };
}
