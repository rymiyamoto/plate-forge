import { computed, reactive, ref, watch } from "vue";
import type { ComputedRef, Ref } from "vue";

import { defaultFont } from "../model/font";
import type { FontId } from "../model/font";
import { defaultParams } from "../model/plate";
import type { PlateParams } from "../model/plate";
import { coreText } from "../model/text";
import { useCore } from "./useCore";
import type { Core } from "./useCore";
import { useFont } from "./useFont";
import type { FontLoader } from "./useFont";
import { useLogo } from "./useLogo";
import type { Logo } from "./useLogo";

export interface Plate {
  params: PlateParams;
  fontId: Ref<FontId>;
  // 空白でも目に見えない文字でもない文字がある
  hasText: ComputedRef<boolean>;
  logo: Logo;
  font: FontLoader;
  core: Core;
}

// 画面の入力をまとめて持ち、変わるたびに生成する
export function usePlate(): Plate {
  const params = reactive<PlateParams>({ ...defaultParams });
  const fontId = ref<FontId>(defaultFont);
  const hasText = computed(() => coreText(params.text) !== "");
  const core = useCore();
  const logo = useLogo();
  // 数 MB あるので、文字を入れるまで取りに行かない
  const font = useFont(() => (hasText.value ? fontId.value : undefined));

  // 文字がないあいだは、文字の大きさを変えても生成しない
  const used = computed(() =>
    JSON.stringify(hasText.value ? params : { ...params, text: "", textMm: 0 }),
  );
  watch(
    [used, logo.logo, font.font],
    () => core.generate(params, logo.logo.value?.bytes, font.font.value),
    { immediate: true },
  );

  return { params, fontId, hasText, logo, font, core };
}
