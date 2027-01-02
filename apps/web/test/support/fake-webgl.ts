import type * as THREE from "three";
import type { OrbitControls } from "three/addons/controls/OrbitControls.js";
import { vi } from "vitest";

// vi.mock を補助にまとめると、three を先に読むテストでは本物のまま残る。vi.mock はテストのファイルごとに書き、
// 中身だけをここから読む
export const gl = {
  // 投げる値。undefined なら作れる
  fail: undefined as unknown,
  options: undefined as unknown,
  render: vi.fn<() => void>(),
  setSize: vi.fn<(w: number, h: number) => void>(),
  setPixelRatio: vi.fn<(r: number) => void>(),
  dispose: vi.fn<() => void>(),
  scene: undefined as THREE.Scene | undefined,
  camera: undefined as THREE.PerspectiveCamera | undefined,
  controls: undefined as
    | {
        dispatchEvent: (e: { type: "change" }) => void;
        dispose: () => void;
        target: THREE.Vector3;
        update: () => void;
      }
    | undefined,
  observed: [] as Element[],
  disconnected: 0,
  resize: undefined as (() => void) | undefined,
};

// happy-dom には WebGL がないので、描画するところだけモックにする
export function fakeThree(three: typeof THREE): typeof THREE {
  class WebGLRenderer {
    domElement = document.createElement("canvas");
    constructor(options: unknown) {
      if (gl.fail !== undefined) {
        throw gl.fail;
      }
      gl.options = options;
    }
    setPixelRatio(r: number) {
      gl.setPixelRatio(r);
    }
    setSize(w: number, h: number) {
      gl.setSize(w, h);
    }
    render(scene: THREE.Scene, camera: THREE.PerspectiveCamera) {
      gl.scene = scene;
      gl.camera = camera;
      gl.render();
    }
    dispose() {
      gl.dispose();
    }
  }
  return { ...three, WebGLRenderer: WebGLRenderer as unknown as typeof three.WebGLRenderer };
}

interface ControlsModule {
  OrbitControls: typeof OrbitControls;
}

export function fakeControls(mod: ControlsModule): ControlsModule {
  class FakeControls extends mod.OrbitControls {
    constructor(...args: ConstructorParameters<typeof OrbitControls>) {
      super(...args);
      gl.controls = this as unknown as typeof gl.controls;
    }
  }
  return { OrbitControls: FakeControls as typeof OrbitControls };
}
