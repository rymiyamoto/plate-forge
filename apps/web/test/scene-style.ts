import { vi } from "vitest";

import { readSceneColors } from "../src/preview/sceneColors";
import type { SceneColors } from "../src/preview/sceneColors";
import { readRepoFile } from "./repo-root.ts";

type Scheme = "light" | "dark";

// 3D の色は style.css から読むので、本物を当てる。Element Plus の @import は 3D に要らず、happy-dom は読めない
export function applyStyle(scheme: Scheme): SceneColors {
  const { happyDOM } = globalThis as unknown as {
    happyDOM: { settings: { device: { prefersColorScheme: string } } };
  };
  happyDOM.settings.device.prefersColorScheme = scheme;
  // 設定を変えただけでは、happy-dom は前に計算した値を返すので、style ごと入れ直す
  const style = document.createElement("style");
  style.textContent = readRepoFile("apps/web/src/style.css").replaceAll(/@import[^;]*;/gu, "");
  document.head.replaceChildren(style);
  return readSceneColors();
}

const watched = (query: string, type: string) =>
  query === "(prefers-color-scheme: dark)" && type === "change";

// 端末の明暗の設定。happy-dom は、設定が変わっても change を知らせない
export function fakeScheme(): { listeners: Set<() => void>; change: (scheme: Scheme) => void } {
  const listeners = new Set<() => void>();
  vi.stubGlobal("matchMedia", (query: string) => ({
    addEventListener: (type: string, listener: () => void) => {
      if (watched(query, type)) {
        listeners.add(listener);
      }
    },
    removeEventListener: (type: string, listener: () => void) => {
      if (watched(query, type)) {
        listeners.delete(listener);
      }
    },
  }));
  return {
    listeners,
    change: (scheme) => {
      applyStyle(scheme);
      for (const listener of listeners) {
        listener();
      }
    },
  };
}
