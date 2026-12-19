<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import type { PlatePart } from "../core/types";

const props = defineProps<{ parts: PlatePart[] }>();

/** Preview colour per filament number. */
const filamentColors: Record<number, number> = { 1: 0xf2f2f2, 2: 0x2b6cb0 };

const container = ref<HTMLDivElement>();
const scene = new THREE.Scene();
scene.background = new THREE.Color(0xe9edf2);
// The core works in mm with Z up, like the slicer.
const camera = new THREE.PerspectiveCamera(40, 1, 1, 5000);
camera.up.set(0, 0, 1);
camera.position.set(0, -220, 200);
scene.add(new THREE.HemisphereLight(0xffffff, 0x8899aa, 2));
const sun = new THREE.DirectionalLight(0xffffff, 1.5);
sun.position.set(100, -150, 300);
scene.add(sun);
const meshes = new THREE.Group();
scene.add(meshes);

let renderer: THREE.WebGLRenderer | undefined;
let controls: OrbitControls | undefined;
let observer: ResizeObserver | undefined;

function render() {
  renderer?.render(scene, camera);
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
  renderer = new THREE.WebGLRenderer({ antialias: true });
  renderer.setPixelRatio(window.devicePixelRatio);
  el.appendChild(renderer.domElement);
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
  controls?.dispose();
  rebuild([]);
  renderer?.dispose();
});
</script>

<template>
  <div ref="container" class="preview" />
</template>

<style scoped>
.preview {
  width: 100%;
  height: 100%;
  min-height: 320px;
}
</style>
