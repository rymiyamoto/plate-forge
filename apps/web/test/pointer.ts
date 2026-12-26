import { vi } from "vitest";

// 指で触る端末か、マウスのパソコンかを決める
export function stubPointer(touch: boolean): void {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: touch && query === "(pointer: coarse)",
    // Element Plus が、動きを減らす設定の変わり目を見る
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
}
