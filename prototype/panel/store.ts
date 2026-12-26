import { warningMessages } from "../components/warningMessages";
import { coreErrorMessage } from "../components/coreErrorMessage";
import { computed, reactive, ref, watch } from "vue";
import { shown } from "../preview/plateView";
import { usePlate } from "../composables/usePlate";
const q = new URLSearchParams(location.search);
export const plate = usePlate();
plate.params.widthMm = 160;
plate.params.heightMm = 160;
plate.params.text = q.get("text") ?? "";
plate.params.textMm = 18;
export const ui = reactive({ v: q.get("v") ?? "n", look: q.get("look") ?? "ep", note: "", info: "", base: "#f2f2f2", raise: "#2b6cb0", warn: false, size: "l", printer: q.get("printer") ?? "single", tab: q.get("tab") ?? "design", guide: q.has("guide"), fine: q.has("fine") });
const presets: Record<string, number> = { s: 100, m: 130, l: 160 };
watch(() => ui.size, (s) => { const n = presets[s]; if (n) { plate.params.widthMm = n; plate.params.heightMm = n; } });
export const change = computed(() => plate.core.result.value?.colorChange);
export const copied = ref(false);
export const like = computed(() => ({ s: "CD ケースよりひとまわり小さい", m: "CD ケースと同じくらい", l: "CD ケースよりひとまわり大きい" })[ui.size] ?? "好きな大きさを入れられます");

export const failed = computed(() => (plate.core.fatal.value ?? plate.core.error.value) !== undefined);
export const notices = computed(() => {
  const c = plate.core;
  const e = c.fatal.value ?? c.error.value;
  if (e) return [coreErrorMessage(e)];
  return c.stale.value ? [] : (c.result.value?.warnings ?? []).map((w) => warningMessages[w] ?? w);
});
export function save(f: "stl" | "3mf" | "stand") {
  ui.note = `試作なので保存はしません（本物では ${f === "stand" ? "台座の STL" : f.toUpperCase()} をダウンロード）`;
}
export async function copy() {
  try { await navigator.clipboard.writeText(change.value?.gcode ?? ""); ui.note = "コピーしました"; } catch { ui.note = "コピーできませんでした"; }
}
export const areas = { auto: "自動", dark: "濃い部分", different: "背景以外" };
export const sizes = { s: ["小", "100"], m: ["中", "130"], l: ["大", "160"], free: ["自由", ""] } as Record<string, [string, string]>;
export const opts = (o: Record<string, string>) => Object.entries(o).map(([value, label]) => ({ value, label }));
fetch("./sample.png").then((r) => r.blob()).then((b) => plate.logo.select(new File([b], "logo.png", { type: "image/png" })));

export const parts = computed(() => {
  shown[1] = Number.parseInt(ui.base.slice(1), 16);
  shown[2] = Number.parseInt(ui.raise.slice(1), 16);
  return [...(plate.core.result.value?.parts ?? [])];
});
export const ready = computed(() => plate.core.current.value);
export const files = computed(() => {
  const name = plate.logo.logo.value?.name.replace(/\.[^.]*$/u, "") || "plate";
  const ams = ui.printer === "ams";
  return [
    { f: ams ? "3mf" : "stl", name: `${name}.${ams ? "3mf" : "stl"}`, what: "プレート" },
    ...(plate.params.tab ? [{ f: "stand", name: "stand.stl", what: "台座（別に刷る）" }] : []),
  ] as { f: "stl" | "3mf" | "stand"; name: string; what: string }[];
});

// 押したらすぐ打ち替えられるよう、いまの数字を選んだ状態にする
// マウスでは、離したときに選んだ状態が外れるので選び直す
export function pick(e: FocusEvent) {
  const el = e.target as HTMLInputElement;
  el.select();
  el.addEventListener("click", () => el.select(), { once: true });
}

// 土台は、推奨の範囲で層の境目にそろい、元のおすすめ（2.6 mm）にいちばん近い値にする
const goodBase = computed(() => {
  const { firstLayerMm: first, layerMm: pitch } = plate.params;
  const whole = (n: number) => Math.abs(n - Math.round(n)) < 1e-6;
  return [2.6, 2.5, 2.7, 2.4, 2.8, 2.9, 3].find((b) => whole((b - first) / pitch));
});
export const fixes = computed(() => {
  const codes = plate.core.stale.value ? [] : (plate.core.result.value?.warnings ?? []);
  const list: { label: string; run: () => void }[] = [];
  const base = goodBase.value;
  if (base !== undefined && codes.some((c) => c.startsWith("base_") || c.startsWith("tab_too"))) {
    list.push({ label: `土台を ${base} mm にする`, run: () => (plate.params.baseMm = base) });
  }
  if (codes.includes("raise_below_layer")) {
    list.push({ label: "盛り上げを 1.6 mm にする", run: () => (plate.params.raiseMm = 1.6) });
  }
  return list;
});
