import { computed, reactive, ref, watch } from "vue";
import type { ComputedRef, Ref } from "vue";

import { logoFormat } from "../files/logoFormat";
import { defaultFont } from "../model/font";
import type { FontId } from "../model/font";
import { defaultParams } from "../model/plate";
import type { PlateParams } from "../model/plate";
import { initialSize } from "../model/plateSize";
import { coreText } from "../model/text";
import { useCore } from "./useCore";
import type { Core } from "./useCore";
import { useFont } from "./useFont";
import type { FontLoader } from "./useFont";
import { useLogo } from "./useLogo";
import type { Logo } from "./useLogo";

export interface Plate {
  // 変えるときは change を通す
  params: Readonly<PlateParams>;
  change: (values: Partial<PlateParams>) => void;
  // 多色（AMS）のプリンターで刷る
  ams: Readonly<Ref<boolean>>;
  setAms: (ams: boolean) => void;
  fontId: Ref<FontId>;
  // 空白でも目に見えない文字でもない文字がある
  hasText: ComputedRef<boolean>;
  logo: Logo;
  // PNG か JPG のロゴがあり、ロゴにする部分（params.logoArea）を選べる
  areaSelectable: ComputedRef<boolean>;
  font: FontLoader;
  core: Core;
}

// 画面の入力をまとめて持ち、変わるたびに生成する
export function usePlate(): Plate {
  const params = reactive<PlateParams>({ ...defaultParams });
  const ams = ref(false);
  // 自分で選んだサイズは、プリンターを切り替えても変えない
  let sizeChosen = false;
  const fontId = ref<FontId>(defaultFont);
  const hasText = computed(() => coreText(params.text) !== "");
  const core = useCore();
  const logo = useLogo();
  // 数 MB あるので、文字を入れるまで取りに行かない
  const font = useFont(() => (hasText.value ? fontId.value : undefined));

  const areaSelectable = computed(() => {
    const bytes = logo.logo.value?.bytes;
    return bytes !== undefined && logoFormat(bytes) !== "svg";
  });
  // 前の絵に合わせた選び方を、次の絵に引き継がない。生成が 1 回で済むよう、下の watch より先に置く
  watch(logo.logo, () => {
    params.logoArea = defaultParams.logoArea;
  });

  // 文字がないあいだは、文字の大きさを変えても生成しない
  const used = computed(() =>
    JSON.stringify(hasText.value ? params : { ...params, text: "", textMm: 0 }),
  );
  watch(
    [used, logo.logo, font.font],
    () => core.generate(params, logo.logo.value?.bytes, font.font.value),
    { immediate: true },
  );

  function change(values: Partial<PlateParams>) {
    if (values.widthMm !== undefined || values.heightMm !== undefined) {
      sizeChosen = true;
    }
    Object.assign(params, values);
  }

  function setAms(value: boolean) {
    ams.value = value;
    if (!sizeChosen) {
      const { mm } = initialSize(value);
      Object.assign(params, { widthMm: mm, heightMm: mm });
    }
  }

  return { params, change, ams, setAms, fontId, hasText, logo, areaSelectable, font, core };
}
