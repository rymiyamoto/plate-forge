import { onScopeDispose, readonly, ref } from "vue";
import type { Ref } from "vue";

type Scheme = "light" | "dark";

export interface ColorScheme {
  dark: Readonly<Ref<boolean>>;
  toggle: () => void;
}

const key = "color-scheme";
const nameOf = (dark: boolean): Scheme => (dark ? "dark" : "light");

function load(): Scheme | undefined {
  try {
    const saved = localStorage.getItem(key);
    return saved === "light" || saved === "dark" ? saved : undefined;
  } catch {
    return undefined;
  }
}

function save(scheme: Scheme | undefined) {
  try {
    if (scheme === undefined) {
      localStorage.removeItem(key);
    } else {
      localStorage.setItem(key, scheme);
    }
  } catch {
    // 覚えられなくても、このページのあいだは選んだ方で表示する
  }
}

// 開いた瞬間の明暗は public/color-scheme.js が先に決める。判断を変えるときは両方を直す
export function useColorScheme(): ColorScheme {
  const device = matchMedia("(prefers-color-scheme: dark)");
  // 端末の設定に従っているあいだは undefined
  let chosen = load();
  const dark = ref(false);

  function apply() {
    const next = chosen === undefined ? device.matches : chosen === "dark";
    const html = document.documentElement;
    html.classList.add("switching");
    html.classList.toggle("dark", next);
    document.querySelector('meta[name="color-scheme"]')?.setAttribute("content", nameOf(next));
    // 新しい色をここで計算させる。させずに外すと、外した後の計算で transition が始まる
    html.getBoundingClientRect();
    html.classList.remove("switching");
    // 3D は変わった後の CSS の変数を読むので、class より後に知らせる
    dark.value = next;
  }

  function toggle() {
    const next = !dark.value;
    chosen = next === device.matches ? undefined : nameOf(next);
    save(chosen);
    apply();
  }

  apply();
  device.addEventListener("change", apply);
  onScopeDispose(() => device.removeEventListener("change", apply));
  return { dark: readonly(dark), toggle };
}
