<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import type { PlatePart } from "../core/types";

// stale: 今の入力の結果を表示できていない（parts は前の入力の結果か、作り直せなかった結果。useCore の stale を参照）
const props = defineProps<{ parts: PlatePart[]; stale?: boolean }>();

// フィラメント番号ごとのプレビューの色
const filamentColors: Record<number, number> = { 1: 0xf2f2f2, 2: 0x2b6cb0 };
// A1 mini のベッド（mm）。プレートの大きさの目安として格子を敷く
const bedMm = 180;

const container = ref<HTMLDivElement>();
const webglError = ref<string>();
// WebGL のコンテキストが失われているあいだ（GPU のリセットやタブの多さでブラウザが取り上げる）。戻るまで描けない
const contextLost = ref(false);
// 失われてからこの時間（ms）戻らなければ、再読み込みを勧める。
// ブラウザは GPU を作り直せばふつう数秒で戻す想定で、その数倍待っても戻らなければ、戻らないものとみなす
const contextLostHintMs = 10_000;
const contextLostLong = ref(false);
let contextLostTimer: ReturnType<typeof setTimeout> | undefined;

const scene = new THREE.Scene();
scene.background = new THREE.Color(0xe9edf2);
// コアは mm・Z が上（スライサーと同じ）なので、カメラの上も Z にする。
// y と z を入れ替えると鏡映になって表裏が逆になるので、座標は変えない
const camera = new THREE.PerspectiveCamera(40, 1, 1, 5000);
camera.up.set(0, 0, 1);
camera.position.set(0, -220, 200);
scene.add(new THREE.HemisphereLight(0xffffff, 0x8899aa, 2));
const sun = new THREE.DirectionalLight(0xffffff, 1.5);
sun.position.set(100, -150, 300);
scene.add(sun);
// GridHelper は XZ 平面に敷かれるので、X 軸まわりに回して XY 平面（z=0）にする
const bed = new THREE.GridHelper(bedMm, bedMm / 10, 0x8c959f, 0xc8d1da);
bed.rotation.x = Math.PI / 2;
scene.add(bed);
const meshes = new THREE.Group();
scene.add(meshes);

let renderer: THREE.WebGLRenderer | undefined;
let controls: OrbitControls | undefined;
let observer: ResizeObserver | undefined;
// 最初に描いたときだけカメラを合わせ、パラメータを変えるたびに視点を戻さない
let framed = false;

function render() {
  renderer?.render(scene, camera);
}

function frame() {
  const box = new THREE.Box3().setFromObject(meshes);
  if (box.isEmpty()) return;
  const sphere = box.getBoundingSphere(new THREE.Sphere());
  const dist = sphere.radius / Math.sin(THREE.MathUtils.degToRad(camera.fov / 2));
  const dir = new THREE.Vector3(0, -1, 1).normalize();
  camera.position.copy(sphere.center).addScaledVector(dir, dist);
  controls?.target.copy(sphere.center);
  controls?.update();
  framed = true;
}

function rebuild(parts: PlatePart[]) {
  for (const m of meshes.children as THREE.Mesh[]) {
    m.geometry.dispose();
    (m.material as THREE.Material).dispose();
  }
  meshes.clear();
  for (const part of parts) {
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute("position", new THREE.BufferAttribute(part.positions, 3));
    geometry.computeVertexNormals();
    const material = new THREE.MeshStandardMaterial({
      color: filamentColors[part.filament] ?? 0x888888,
      roughness: 0.7,
    });
    const mesh = new THREE.Mesh(geometry, material);
    mesh.name = part.name;
    meshes.add(mesh);
  }
  if (!framed) frame();
  render();
}

function onContextLost() {
  contextLost.value = true;
  clearTimeout(contextLostTimer);
  contextLostTimer = setTimeout(() => (contextLostLong.value = true), contextLostHintMs);
}

// three.js は戻ったときに自分の状態を作り直すが、描き直しはしないので、ここで描く
// （three.js のリスナーが先に登録されているので、こちらはその後に呼ばれる）
function onContextRestored() {
  contextLost.value = false;
  contextLostLong.value = false;
  clearTimeout(contextLostTimer);
  render();
}

function resize() {
  const el = container.value;
  if (!el || !renderer) return;
  const { clientWidth: w, clientHeight: h } = el;
  renderer.setSize(w, h);
  camera.aspect = w / Math.max(h, 1);
  camera.updateProjectionMatrix();
  render();
}

onMounted(() => {
  const el = container.value!;
  try {
    renderer = new THREE.WebGLRenderer({ antialias: true });
  } catch (e) {
    webglError.value = `3D の表示（WebGL）を使えません: ${e instanceof Error ? e.message : String(e)}`;
    return;
  }
  renderer.setPixelRatio(window.devicePixelRatio);
  el.appendChild(renderer.domElement);
  renderer.domElement.addEventListener("webglcontextlost", onContextLost);
  renderer.domElement.addEventListener("webglcontextrestored", onContextRestored);
  controls = new OrbitControls(camera, renderer.domElement);
  controls.addEventListener("change", render);
  observer = new ResizeObserver(resize);
  observer.observe(el);
  resize();
  rebuild(props.parts);
});

watch(() => props.parts, rebuild);

onBeforeUnmount(() => {
  observer?.disconnect();
  clearTimeout(contextLostTimer);
  renderer?.domElement.removeEventListener("webglcontextlost", onContextLost);
  renderer?.domElement.removeEventListener("webglcontextrestored", onContextRestored);
  controls?.dispose();
  rebuild([]);
  bed.dispose();
  renderer?.dispose();
});
</script>

<template>
  <div ref="container" class="preview" :class="{ stale: stale && parts.length > 0 }">
    <p v-if="webglError" class="error" role="alert">{{ webglError }}</p>
    <p v-else-if="contextLost" class="stale-note">
      <template v-if="contextLostLong">3D の表示が使えなくなり、戻りません。ページを再読み込みしてください</template>
      <template v-else>3D の表示が一時的に使えなくなりました。戻るのを待っています</template>
    </p>
    <p v-else-if="stale && parts.length > 0" class="stale-note">前の入力の結果を表示しています</p>
  </div>
</template>

<style scoped>
.preview {
  position: relative;
  width: 100%;
  height: 100%;
  min-height: 320px;
  overflow: hidden;
}
.preview.stale :deep(canvas) {
  opacity: 0.35;
  filter: grayscale(1);
}
.stale-note {
  position: absolute;
  top: 12px;
  left: 12px;
  margin: 0;
  padding: 4px 8px;
  background: #fff8c5;
  border: 1px solid #d4a72c;
  border-radius: 4px;
  font-size: 0.875rem;
}
.error {
  color: #cf222e;
  padding: 16px;
}
</style>
