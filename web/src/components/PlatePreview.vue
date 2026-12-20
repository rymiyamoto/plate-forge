<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import type { PlatePart } from "../core/types";

const { parts, stale = false } = defineProps<{ parts: PlatePart[]; stale?: boolean }>();

const filamentColors: Record<number, number> = { 1: 0xf2f2f2, 2: 0x2b6cb0 };
// A1 mini（mm）
const bedMm = 180;

const container = ref<HTMLDivElement>();
const webglError = ref<string>();
const contextLost = ref(false);
// 数秒で戻る想定の数倍待っても戻らなければ、再読み込みを勧める
const contextLostHintMs = 10_000;
const contextLostLong = ref(false);
let contextLostTimer: ReturnType<typeof setTimeout> | undefined;

const scene = new THREE.Scene();
scene.background = new THREE.Color(0xe9edf2);
// コアは Z が上。y と z を入れ替えると鏡映になるので、座標は変えずカメラの上を Z にする
const camera = new THREE.PerspectiveCamera(40, 1, 1, 5000);
camera.up.set(0, 0, 1);
camera.position.set(0, -220, 200);
scene.add(new THREE.HemisphereLight(0xffffff, 0x8899aa, 2));
const sun = new THREE.DirectionalLight(0xffffff, 1.5);
sun.position.set(100, -150, 300);
scene.add(sun);
// XZ 平面に敷かれるので、Z が上のコアに合わせて回す
const bed = new THREE.GridHelper(bedMm, bedMm / 10, 0x8c959f, 0xc8d1da);
bed.rotation.x = Math.PI / 2;
scene.add(bed);
const meshes = new THREE.Group();
scene.add(meshes);

let renderer: THREE.WebGLRenderer | undefined;
let controls: OrbitControls | undefined;
let observer: ResizeObserver | undefined;
// パラメータを変えるたびに視点を戻さない
let framed = false;

function render() {
  renderer?.render(scene, camera);
}

function frame() {
  const box = new THREE.Box3().setFromObject(meshes);
  if (box.isEmpty()) {
    return;
  }
  const sphere = box.getBoundingSphere(new THREE.Sphere());
  const dist = sphere.radius / Math.sin(THREE.MathUtils.degToRad(camera.fov / 2));
  const dir = new THREE.Vector3(0, -1, 1).normalize();
  camera.position.copy(sphere.center).addScaledVector(dir, dist);
  controls?.target.copy(sphere.center);
  controls?.update();
  framed = true;
}

// 頂点は float32 なので、0.01 mm に丸めて 2.5999999 を 2.6 と言う
function mm(v: number): string {
  return String(Math.round(v * 100) / 100);
}

// 読み上げと e2e で形を確かめられるよう、描いた寸法を言葉にする。古い結果は画面の案内と同じく言い添える
function summarize(next: PlatePart[], old: boolean): string {
  if (next.length === 0) {
    return "プレートのプレビュー（まだ形がありません）";
  }
  const items = next.map((part) => {
    const size = new THREE.Box3().setFromArray(part.positions).getSize(new THREE.Vector3());
    return `フィラメント ${part.filament}: ${mm(size.x)} × ${mm(size.y)} × ${mm(size.z)} mm`;
  });
  return `プレートのプレビュー（${items.join("、")}）${old ? "（前の入力の結果）" : ""}`;
}

function rebuild(next: PlatePart[]) {
  for (const m of meshes.children as THREE.Mesh[]) {
    m.geometry.dispose();
    (m.material as THREE.Material).dispose();
  }
  meshes.clear();
  for (const part of next) {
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
  if (!framed) {
    frame();
  }
  label(next);
  render();
}

function label(next: PlatePart[]) {
  renderer?.domElement.setAttribute("aria-label", summarize(next, stale));
}

function onContextLost() {
  contextLost.value = true;
  clearTimeout(contextLostTimer);
  contextLostTimer = setTimeout(() => (contextLostLong.value = true), contextLostHintMs);
}

// three.js は状態を作り直すが描き直さない（three.js のリスナーが先に呼ばれる）
function onContextRestored() {
  contextLost.value = false;
  contextLostLong.value = false;
  clearTimeout(contextLostTimer);
  render();
}

function resize() {
  const el = container.value;
  if (!el || !renderer) {
    return;
  }
  const { clientWidth: w, clientHeight: h } = el;
  renderer.setSize(w, h);
  camera.aspect = w / Math.max(h, 1);
  camera.updateProjectionMatrix();
  render();
}

onMounted(() => {
  const el = container.value;
  // マウントの後なのでテンプレートの ref は入っている。型の上で undefined を外す
  if (!el) {
    return;
  }
  try {
    renderer = new THREE.WebGLRenderer({ antialias: true });
  } catch (error) {
    webglError.value = `3D の表示（WebGL）を使えません: ${error instanceof Error ? error.message : String(error)}`;
    return;
  }
  renderer.setPixelRatio(window.devicePixelRatio);
  renderer.domElement.setAttribute("role", "img");
  el.append(renderer.domElement);
  renderer.domElement.addEventListener("webglcontextlost", onContextLost);
  renderer.domElement.addEventListener("webglcontextrestored", onContextRestored);
  controls = new OrbitControls(camera, renderer.domElement);
  controls.addEventListener("change", render);
  observer = new ResizeObserver(resize);
  observer.observe(el);
  resize();
  rebuild(parts);
});

watch(() => parts, rebuild);
watch(
  () => stale,
  () => label(parts),
);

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
      <template v-if="contextLostLong"
      >3D の表示が使えなくなり、戻りません。ページを再読み込みしてください</template>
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
